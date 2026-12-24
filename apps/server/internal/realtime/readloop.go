package realtime

import (
	"context"
	"errors"
	"log/slog"
)

// readLoop handles frames after the handshake.
func (connection *connection) readLoop(ctx context.Context, session *gatewaySession, token string) *closeReason {
	limiter := newFrameLimiter()
	loop := &loopState{token: token, throttle: &typingThrottle{}}
	interval := connection.gateway.options.HeartbeatInterval
	timedOut := &closeReason{closeTimedOut, "no heartbeat in time"}
	for {
		frame, reason := connection.read(ctx, interval*3/2, timedOut)
		if reason != nil {
			return reason
		}
		if !limiter.Allow() {
			return &closeReason{closeRateLimited, "too many frames"}
		}
		if reason := connection.route(ctx, session, loop, frame); reason != nil {
			return reason
		}
	}
}

// loopState is what one connection's read loop keeps between frames.
type loopState struct {
	token    string
	throttle *typingThrottle
}

// route sends a frame to the feature that handles it.
func (connection *connection) route(ctx context.Context, session *gatewaySession, loop *loopState, frame clientFrame) *closeReason {
	options := connection.gateway.options
	switch {
	case frame.Type == typeTyping && options.Typing != nil:
		return connection.typing(ctx, session, frame, loop.throttle)
	case frame.Type == typeVoiceSignal && options.Voice != nil:
		return connection.voiceSignal(ctx, session, frame)
	}
	return connection.handle(ctx, session, loop.token, frame)
}

func (connection *connection) handle(ctx context.Context, session *gatewaySession, token string, frame clientFrame) *closeReason {
	switch frame.Type {
	case typeHeartbeat:
		// Re-checking the token here disconnects revoked sessions within
		// one interval, and keeps an active session from expiring.
		_, err := connection.gateway.authenticate(ctx, token)
		if errors.Is(err, errBadToken) {
			return &closeReason{closeBadToken, err.Error()}
		}
		if err != nil {
			connection.logger().ErrorContext(ctx, "gateway heartbeat check failed", slog.Any("error", err))
			return serverError()
		}
		connection.send(ctx, serverFrame{Type: typeHeartbeatAck, ID: frame.ID})
	case typeActivity:
		var data activityData
		if err := decodeData(frame, &data); err != nil {
			return &closeReason{closeMalformed, "malformed activity"}
		}
		connection.gateway.options.Hub.setIdle(session, data.Idle)
	case typeIdentify, typeResume:
		return &closeReason{closeAlreadyReady, "this connection is already identified"}
	default:
		connection.send(ctx, serverFrame{Type: typeError, ID: frame.ID, Data: errorData{Code: "unknown_type", Message: "unknown frame type " + frame.Type}})
	}
	return nil
}
