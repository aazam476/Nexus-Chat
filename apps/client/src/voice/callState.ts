/** What a call needs from the app, and what it shows the screens. */
import type {
  VoiceParticipant,
  VoicePermissions,
  VoiceRoom,
  VoiceSelfState,
  VoiceSession,
} from "@nexus-chat/api-client";
import type { CallKey } from "@nexus-chat/crypto";

import type { VoiceSignal } from "../realtime/gatewayClient";
import { VoiceError, type VoiceApi } from "./api";
import type { Devices } from "./localTracks";
import type { LocalMedia, MediaTransport, RemoteTrack, TransportEvents } from "./media";
import type { Quality } from "./quality";
import type { CallPlace } from "./room";

/** Where calls get their keys: the messenger. */
export interface CallKeys {
  callKey(conversationId: string, room: string): Promise<CallKey | undefined>;
  refreshKeys(conversationId: string): Promise<void>;
  subscribe(listener: (conversationId: string) => void): () => void;
}

/** Builds the transport a session names. */
export interface TransportFactory {
  mesh(
    session: VoiceSession,
    events: TransportEvents,
    send: (to: string, data: unknown) => void,
  ): MediaTransport;
  sfu(session: VoiceSession, events: TransportEvents): MediaTransport;
}

/** What a call needs from the app. */
export interface CallDependencies {
  selfId: string;
  api: VoiceApi;
  keys: CallKeys;
  devices: Devices;
  transports: TransportFactory;
  sendSignal: (signal: VoiceSignal) => void;
  /** The place a room is in, for a move to another channel. */
  resolvePlace: (room: string) => Promise<CallPlace | undefined>;
}

/** A call as the screens show it. */
export interface CallState {
  place: CallPlace;
  room: string;
  participants: VoiceParticipant[];
  transport?: VoiceRoom["transport"];
  may: VoicePermissions;
  self: VoiceSelfState;
  tracks: RemoteTrack[];
  local: LocalMedia;
  status: "connecting" | "connected" | "reconnecting" | "failed";
  /** Each participant's connection, once measured; this device's own under its user ID. */
  quality: Readonly<Record<string, Quality>>;
  /** The error code of the last thing that went wrong, such as "call_full". */
  problem?: string;
}

/** The permissions of a call before the server answered. */
export const nobody: VoicePermissions = {
  speak: false,
  video: false,
  screen: false,
  mute: false,
  deafen: false,
  move: false,
};

/** A call as it starts: connecting, with nothing sent or received yet. */
export function startingState(place: CallPlace, room: string): CallState {
  const self = { mute: false, deaf: false, video: false, screen: false };
  return {
    place,
    room,
    participants: [],
    may: nobody,
    self,
    tracks: [],
    local: {},
    status: "connecting",
    quality: {},
  };
}

/** The error code the screens show for something that went wrong. */
export function problemOf(error: unknown): string {
  if (error instanceof VoiceError) {
    return error.code;
  }
  return error instanceof DOMException && error.name === "NotAllowedError" ? "device_denied" : "unavailable";
}
