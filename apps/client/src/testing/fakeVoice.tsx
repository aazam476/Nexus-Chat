/** Fakes for the call screens' tests: a voice value whose actions are mocks, and a live call. */
import type { CurrentUser, ServerChannel } from "@nexus-chat/api-client";
import type { ReactElement } from "react";

import type { CallState } from "../voice/callState";
import type { Voice } from "../voice/VoiceContext";
import { participant } from "./fakeCall";
import { fakeServer, type FakeServer } from "./fakeServer";
import { FakeTrack } from "./fakeWebRtc";
import { fakeConnection, renderWithApp } from "./renderWithApp";

const names: Record<string, string> = { ada: "Ada", grace: "Grace Hopper", sam: "Sam" };
/** Each participant's name, or "Someone". */
export const nameOf = (userId: string): string => names[userId] ?? "Someone";
/** The Lounge voice channel. */
export const channelPlace = {
  kind: "channel" as const,
  serverId: "s1",
  channelId: "lounge",
  audienceId: "a1",
};

/** Calls whose actions are mocks, in `call`. */
export function fakeVoice(call?: CallState, supported = true): Voice {
  return {
    supported,
    call,
    join: jest.fn().mockResolvedValue(undefined),
    leave: jest.fn().mockResolvedValue(undefined),
    setSelf: jest.fn().mockResolvedValue(undefined),
    setTalking: jest.fn(),
    switchDevice: jest.fn().mockResolvedValue(undefined),
    listDevices: jest.fn().mockResolvedValue([
      { deviceId: "mic-1", kind: "audioinput", label: "USB headset", groupId: "g" },
      { deviceId: "cam-1", kind: "videoinput", label: "", groupId: "g" },
      { deviceId: "out-1", kind: "audiooutput", label: "Speakers", groupId: "g" },
    ]),
    volumes: new Map([["grace", 0.5]]),
    setVolume: jest.fn(),
  };
}

const all = { speak: true, video: true, screen: true, mute: true, deafen: true, move: true };

/** Ada in a call with Grace and Sam, with every permission; `change` changes any part. */
export function liveCall(change: Partial<CallState> = {}): CallState {
  return {
    place: channelPlace,
    room: "channel:lounge",
    participants: [
      participant("ada", 1, { video: true }),
      participant("grace", 2, { selfMute: true, screen: true }),
      participant("sam", 3, { serverMute: true, serverDeaf: true }),
    ],
    transport: "sfu",
    may: all,
    self: { mute: false, deaf: false, video: true, screen: false },
    tracks: [
      { userId: "grace", source: "screen", track: new FakeTrack("video") as unknown as MediaStreamTrack },
      { userId: "grace", source: "microphone", track: new FakeTrack() as unknown as MediaStreamTrack },
    ],
    local: { camera: new FakeTrack("video") as unknown as MediaStreamTrack },
    status: "connected",
    quality: { grace: "poor", sam: "lost" },
    ...change,
  };
}

/** Renders `ui` signed in as Ada, with `voice`. */
export async function renderWithVoice(
  ui: ReactElement,
  voice: Voice,
  server: FakeServer = fakeServer(),
): Promise<void> {
  await renderWithApp(ui, fakeConnection(server, { user: adaUser }), undefined, voice);
}

/** Ada, by the short ID the call tests use. */
export const adaUser: CurrentUser = {
  id: "ada",
  username: "ada",
  displayName: "Ada",
  email: "ada@example.com",
  emailVerified: true,
  isInstanceAdmin: false,
  bio: "",
  status: "online",
};

/** Two voice channels. */
export const voiceChannels: ServerChannel[] = [
  {
    id: "lounge",
    kind: "voice" as const,
    name: "Lounge",
    topic: "",
    position: 0,
    overrides: [],
    permissions: [],
  },
  {
    id: "stage",
    kind: "voice" as const,
    name: "Stage",
    topic: "",
    position: 1,
    overrides: [],
    permissions: [],
  },
];
