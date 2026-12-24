package httpserver

// federatedOperations are the operations another instance may perform for
// one of its users through POST /federation/v1/act (ADR 0019): what a
// member does in a hosted server, and in a DM hosted here. Accounts,
// sessions, devices, keys of their own, starting DMs, administration and
// creating servers stay with the user's home instance. An operation
// missing here fails closed.
var federatedOperations = map[string]bool{ //nolint:gochecknoglobals // constant lookup table
	// Servers and membership.
	"ListServers": true, "GetServer": true, "UpdateServer": true, "DeleteServer": true, "PreviewInvite": true,
	"JoinServer": true, "LeaveServer": true, "ListServerMembers": true, "GetServerIcon": true,
	"SetServerIcon": true, "RemoveServerIcon": true,
	// Moderation.
	"KickServerMember": true, "TimeoutServerMember": true, "EndServerMemberTimeout": true,
	"ListServerBans": true, "BanServerMember": true, "UnbanServerMember": true, "ListServerAuditLog": true,
	"SubmitReport": true, "ListServerReports": true, "ResolveServerReport": true, "EscalateServerReport": true,
	// Roles, channels and invites.
	"GiveServerRole": true, "TakeServerRole": true, "CreateServerRole": true, "UpdateServerRole": true,
	"DeleteServerRole": true, "OrderServerRoles": true, "CreateServerChannel": true, "UpdateServerChannel": true,
	"DeleteServerChannel": true, "OrderServerChannels": true, "SetChannelOverride": true, "ClearChannelOverride": true,
	"ListServerInvites": true, "CreateServerInvite": true, "RevokeServerInvite": true,
	// Messages, threads, reactions (messages too), read state and emoji.
	"GetMlsGroupState": true, "SubmitMlsCommit": true, "ListMlsMessages": true, "SendMlsMessage": true,
	"SendChannelMessage": true, "DeleteChannelMessage": true, "GetChannelArchivedMessage": true,
	"ListChannelArchive": true, "ListChannelThreads": true, "ListThreadArchive": true, "FollowThread": true,
	"UnfollowThread": true, "MarkChannelRead": true, "ListChannelReadStates": true,
	"ListServerEmoji": true, "AddServerEmoji": true, "RemoveServerEmoji": true, "GetEmoji": true,
	"UploadAttachment": true, "DownloadAttachment": true,
	// Other members' public keys and profiles, to add them to MLS groups,
	// and the remote account itself, so the device knows its ID there.
	"GetCurrentUser": true, "GetUserProfile": true, "GetAvatar": true, "GetIdentity": true, "ClaimKeyPackages": true,
	// DMs and group DMs hosted here that the user is in, which this
	// instance's users started; starting one stays with the user's home.
	"ListConversations": true, "GetConversation": true, "LeaveConversation": true, "GetConversationIcon": true,
	"MarkConversationRead": true, "ListReadStates": true, "GetArchivedMessage": true, "ListArchivedMessages": true,
	// Voice.
	"JoinVoice": true, "RejoinVoice": true, "LeaveVoice": true, "SetVoiceState": true, "GetVoiceRoom": true,
	"ListServerVoiceRooms": true, "ModerateVoiceMember": true,
	"GetInstanceInfo": true,
}
