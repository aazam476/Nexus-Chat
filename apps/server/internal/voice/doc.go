// Package voice runs voice, video and screen share (spec §4.9, ADR 0009):
// who is in which voice channel or call, which transport each room uses,
// and the credentials devices need.
//
// Media never passes through the chat server. A room is either a
// peer-to-peer mesh, where devices exchange signalling through the
// gateway and reach each other directly or through coturn, or a LiveKit
// room, which apps reach through the instance's /livekit path. Media is
// end-to-end encrypted on the devices with keys from the conversation's
// MLS group, so neither LiveKit nor coturn can listen.
//
// The server also writes the media servers' configuration files at
// startup ([WriteMediaConfig]), with keys it generated on first boot.
//
// Start reading at [Service.Join], then [decide].
package voice
