package voice

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/server/internal/accounts"
	"github.com/aazam476/nexus-chat/apps/server/internal/api"
	"github.com/aazam476/nexus-chat/apps/server/internal/auth/session"
	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/apiresponse"
)

// errNoPrincipal means a handler that needs a session ran without one: a
// wiring bug, since the session middleware runs first.
var errNoPrincipal = errors.New("no session in the request context")

// errBadRoom is the 400 for a room name that is not channel:<id> or
// conversation:<id>.
var errBadRoom = errors.New(`room is "channel:<id>" or "conversation:<id>"`)

// AdminSettings reads and changes the admin's voice policy.
type AdminSettings interface {
	Voice(ctx context.Context) (instanceconfig.VoicePolicy, error)
	SetVoice(ctx context.Context, policy instanceconfig.VoicePolicy) error
}

// Handler serves the voice API.
type Handler struct {
	service  *Service
	settings AdminSettings
	users    accounts.UserReader
}

// NewHandler returns a Handler; users is used to check instance admins.
func NewHandler(service *Service, settings AdminSettings, users accounts.UserReader) *Handler {
	return &Handler{service: service, settings: settings, users: users}
}

func me(ctx context.Context) (uuid.UUID, error) {
	principal, ok := session.PrincipalFrom(ctx)
	if !ok {
		return uuid.Nil, errNoPrincipal
	}
	return principal.UserID, nil
}

func apiRoom(snapshot Snapshot) api.VoiceRoom {
	room := api.VoiceRoom{Room: snapshot.Room.String(), ServerId: snapshot.ServerID, Participants: []api.VoiceParticipant{}}
	if snapshot.Transport != "" {
		transport := api.VoiceTransport(snapshot.Transport)
		room.Transport = &transport
	}
	for _, state := range snapshot.Participants {
		room.Participants = append(room.Participants, api.VoiceParticipant{
			UserId: state.UserID, SelfMute: state.SelfMute, SelfDeaf: state.SelfDeaf, ServerMute: state.ServerMute,
			ServerDeaf: state.ServerDeaf, Video: state.Video, Screen: state.Screen, JoinedAt: state.JoinedAt,
		})
	}
	return room
}

func apiSession(session Session) api.VoiceSession {
	may := session.May
	response := api.VoiceSession{Room: apiRoom(session.Snapshot), May: api.VoicePermissions{
		Speak: may.Speak, Video: may.Video, Screen: may.Screen, Mute: may.Mute, Deafen: may.Deafen, Move: may.Move,
	}}
	if session.LiveKitToken != "" {
		response.LiveKit = &struct {
			Path  string `json:"path"`
			Token string `json:"token"`
		}{Path: LiveKitPath, Token: session.LiveKitToken}
	}
	if session.TURN != nil {
		response.Turn = &struct {
			Credential string `json:"credential"`
			Port       int    `json:"port"`
			Username   string `json:"username"`
		}{Credential: session.TURN.Password, Port: CoturnPort, Username: session.TURN.Username}
	}
	return response
}

// JoinVoice answers POST /api/v1/voice/join.
func (handler *Handler) JoinVoice(ctx context.Context, request api.JoinVoiceRequestObject) (api.JoinVoiceResponseObject, error) {
	userID, err := me(ctx)
	if err != nil {
		return nil, err
	}
	room, ok := ParseRoomID(request.Body.Room)
	if !ok {
		return api.JoinVoice400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse(apiresponse.Error("invalid", errBadRoom))}, nil
	}
	device := Device{LiveKitOnly: request.Body.LiveKitOnly != nil && *request.Body.LiveKitOnly}
	session, err := handler.service.JoinFrom(ctx, room, userID, device)
	switch {
	case err == nil:
		return api.JoinVoice200JSONResponse(apiSession(session)), nil
	case errors.Is(err, ErrForbidden):
		return api.JoinVoice403JSONResponse(apiresponse.Error("missing_permission", err)), nil
	case errors.Is(err, ErrNotFound):
		return api.JoinVoice404JSONResponse(apiresponse.Error("not_found", err)), nil
	case errors.Is(err, ErrFull):
		return api.JoinVoice409JSONResponse(apiresponse.Error("call_full", err)), nil
	case errors.Is(err, ErrDirectOnly):
		return api.JoinVoice409JSONResponse(apiresponse.Error("call_direct_only", err)), nil
	}
	return nil, err
}

// RejoinVoice answers POST /api/v1/voice/rejoin.
func (handler *Handler) RejoinVoice(ctx context.Context, _ api.RejoinVoiceRequestObject) (api.RejoinVoiceResponseObject, error) {
	userID, err := me(ctx)
	if err != nil {
		return nil, err
	}
	session, err := handler.service.Rejoin(ctx, userID)
	if errors.Is(err, ErrNotInRoom) {
		return api.RejoinVoice409JSONResponse(apiresponse.Error("not_in_call", err)), nil
	}
	if err != nil {
		return nil, err
	}
	return api.RejoinVoice200JSONResponse(apiSession(session)), nil
}

// LeaveVoice answers POST /api/v1/voice/leave.
func (handler *Handler) LeaveVoice(ctx context.Context, _ api.LeaveVoiceRequestObject) (api.LeaveVoiceResponseObject, error) {
	userID, err := me(ctx)
	if err != nil {
		return nil, err
	}
	handler.service.Leave(ctx, userID)
	return api.LeaveVoice204Response{}, nil
}

// SetVoiceState answers PUT /api/v1/voice/state.
func (handler *Handler) SetVoiceState(ctx context.Context, request api.SetVoiceStateRequestObject) (api.SetVoiceStateResponseObject, error) {
	userID, err := me(ctx)
	if err != nil {
		return nil, err
	}
	body := request.Body
	snapshot, err := handler.service.SetSelf(ctx, userID, SelfState{Mute: body.Mute, Deaf: body.Deaf, Video: body.Video, Screen: body.Screen})
	switch {
	case err == nil:
		return api.SetVoiceState200JSONResponse(apiRoom(snapshot)), nil
	case errors.Is(err, ErrForbidden):
		return api.SetVoiceState403JSONResponse(apiresponse.Error("missing_permission", err)), nil
	case errors.Is(err, ErrNotInRoom), errors.Is(err, ErrNotFound):
		return api.SetVoiceState409JSONResponse(apiresponse.Error("not_in_call", ErrNotInRoom)), nil
	}
	return nil, err
}

// GetVoiceRoom answers GET /api/v1/voice/rooms/{room}.
func (handler *Handler) GetVoiceRoom(ctx context.Context, request api.GetVoiceRoomRequestObject) (api.GetVoiceRoomResponseObject, error) {
	userID, err := me(ctx)
	if err != nil {
		return nil, err
	}
	room, ok := ParseRoomID(request.Room)
	if !ok {
		return api.GetVoiceRoom400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse(apiresponse.Error("invalid", errBadRoom))}, nil
	}
	snapshot, err := handler.service.Room(ctx, room, userID)
	if errors.Is(err, ErrNotFound) {
		return api.GetVoiceRoom404JSONResponse(apiresponse.Error("not_found", err)), nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetVoiceRoom200JSONResponse(apiRoom(snapshot)), nil
}

// ListServerVoiceRooms answers GET /api/v1/servers/{serverId}/voice.
func (handler *Handler) ListServerVoiceRooms(ctx context.Context, request api.ListServerVoiceRoomsRequestObject) (api.ListServerVoiceRoomsResponseObject, error) {
	userID, err := me(ctx)
	if err != nil {
		return nil, err
	}
	snapshots, err := handler.service.VisibleServerRooms(ctx, request.ServerId, userID)
	if errors.Is(err, ErrNotFound) {
		return api.ListServerVoiceRooms404JSONResponse(apiresponse.Error("not_found", err)), nil
	}
	if err != nil {
		return nil, err
	}
	rooms := api.VoiceRooms{Rooms: []api.VoiceRoom{}}
	for _, snapshot := range snapshots {
		rooms.Rooms = append(rooms.Rooms, apiRoom(snapshot))
	}
	return api.ListServerVoiceRooms200JSONResponse(rooms), nil
}
