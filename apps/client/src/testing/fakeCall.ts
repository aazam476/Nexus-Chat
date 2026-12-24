/** Fakes for call tests: a transport that records what it was told, and the controller's dependencies. */
import type { VoiceParticipant, VoiceRoom, VoiceSelfState, VoiceSession } from "@nexus-chat/api-client";
import type { CallKey } from "@nexus-chat/crypto";

import type { VoiceSignal } from "../realtime/gatewayClient";
import { VoiceError } from "../voice/api";
import type { CallDependencies } from "../voice/callState";
import type { LocalMedia, MediaTransport, TransportEvents } from "../voice/media";
import type { CallPlatform } from "../voice/platform";
import type { CallPlace } from "../voice/room";
import { FakeTrack } from "./fakeWebRtc";

/** A transport that records what it was told. */
export class FakeTransport implements MediaTransport {
  readonly keys: CallKey[] = [];
  readonly published: LocalMedia[] = [];
  readonly signals: { from: string; data: unknown }[] = [];
  others: readonly string[] = [];
  connected = false;
  closed = false;

  constructor(
    readonly kind: "p2p" | "sfu",
    readonly events: TransportEvents,
    readonly send?: (to: string, data: unknown) => void,
  ) {}

  connect(): Promise<void> {
    this.connected = true;
    return Promise.resolve();
  }

  setKey(key: CallKey): Promise<void> {
    this.keys.push(key);
    return Promise.resolve();
  }

  publish(media: LocalMedia): Promise<void> {
    this.published.push(media);
    return Promise.resolve();
  }

  participants(userIds: readonly string[]): void {
    this.others = userIds;
  }

  signal(from: string, data: unknown): void {
    this.signals.push({ from, data });
  }

  close(): void {
    this.closed = true;
  }
}

/** The room of the fake DM call. */
export const room = "conversation:dm";
/** The place of the fake DM call. */
export const place: CallPlace = { kind: "conversation", conversationId: "dm" };

/** A participant in the call, joined `order` seconds into it. */
export function participant(
  userId: string,
  order: number,
  change: Partial<VoiceParticipant> = {},
): VoiceParticipant {
  return {
    userId,
    selfMute: false,
    selfDeaf: false,
    serverMute: false,
    serverDeaf: false,
    video: false,
    screen: false,
    joinedAt: new Date(Date.UTC(2026, 0, 1, 0, 0, order)).toISOString(),
    ...change,
  };
}

const everything = { speak: true, video: true, screen: true, mute: false, deafen: false, move: false };

/** A session in `room` with these participants. */
export function sessionWith(
  participants: VoiceParticipant[],
  transport: "p2p" | "sfu" = "p2p",
): VoiceSession {
  const voiceRoom: VoiceRoom = { room, transport, participants };
  return transport === "sfu"
    ? { room: voiceRoom, may: everything, liveKit: { path: "/livekit", token: "jwt" } }
    : { room: voiceRoom, may: everything, turn: { username: "u", credential: "c", port: 3479 } };
}

/** Everything the fake dependencies were asked to do, and how they answer. */
export interface CallWorld {
  transports: FakeTransport[];
  signals: VoiceSignal[];
  states: VoiceSelfState[];
  refreshed: string[];
  joined: string[];
  left: number;
  tracks: FakeTrack[];
  session: VoiceSession;
  rejoinSession: VoiceSession | undefined;
  joinError: string | undefined;
  keyMissing: boolean;
  places: Map<string, CallPlace>;
  epoch: bigint;
  listeners: Set<(conversationId: string) => void>;
  /** Moves the group to a new epoch and tells the controller. */
  newEpoch: (conversationId?: string) => void;
}

function newWorld(selfId: string): CallWorld {
  const world: CallWorld = {
    transports: [],
    signals: [],
    states: [],
    refreshed: [],
    joined: [],
    left: 0,
    tracks: [],
    session: sessionWith([participant(selfId, 1)]),
    rejoinSession: undefined,
    joinError: undefined,
    keyMissing: false,
    places: new Map(),
    epoch: 1n,
    listeners: new Set(),
    newEpoch: (conversationId = "dm") => {
      world.epoch++;
      for (const listener of world.listeners) {
        listener(conversationId);
      }
    },
  };
  return world;
}

function fakeApi(world: CallWorld): CallDependencies["api"] {
  return {
    join: (joinedRoom) => {
      world.joined.push(joinedRoom);
      return world.joinError === undefined
        ? Promise.resolve(world.session)
        : Promise.reject(new VoiceError(world.joinError));
    },
    rejoin: () => Promise.resolve(world.rejoinSession ?? world.session),
    leave: () => {
      world.left++;
      return Promise.resolve();
    },
    setState: (state) => {
      world.states.push(state);
      return Promise.resolve();
    },
  };
}

function fakeKeys(world: CallWorld): CallDependencies["keys"] {
  return {
    callKey: () =>
      Promise.resolve(
        world.keyMissing ? undefined : { key: new Uint8Array([Number(world.epoch)]), epoch: world.epoch },
      ),
    refreshKeys: (conversationId) => {
      world.refreshed.push(conversationId);
      return Promise.resolve();
    },
    subscribe: (listener) => {
      world.listeners.add(listener);
      return () => world.listeners.delete(listener);
    },
  };
}

function fakeDevices(world: CallWorld): CallDependencies["devices"] {
  const track = (kind: "audio" | "video"): Promise<MediaStreamTrack> => {
    const made = new FakeTrack(kind);
    world.tracks.push(made);
    return Promise.resolve(made as unknown as MediaStreamTrack);
  };
  return {
    microphone: () => track("audio"),
    camera: () => track("video"),
    screen: async () => ({ video: await track("video"), audio: await track("audio") }),
  };
}

function fakeTransports(world: CallWorld): CallDependencies["transports"] {
  const made = (transport: FakeTransport): FakeTransport => {
    world.transports.push(transport);
    return transport;
  };
  return {
    mesh: (_session, events, send) => made(new FakeTransport("p2p", events, send)),
    sfu: (_session, events) => made(new FakeTransport("sfu", events)),
  };
}

/** A platform whose devices and transports are the fakes, recording into `world`. */
export function fakePlatform(world: CallWorld): CallPlatform {
  return {
    devices: fakeDevices(world),
    listDevices: () => Promise.resolve([]),
    transports: () => fakeTransports(world),
  };
}

/** A fresh world for a fake platform, with Ada alone in the call. */
export function platformWorld(selfId = "ada"): CallWorld {
  return newWorld(selfId);
}

/** The controller's dependencies, with everything it did recorded. */
export function callWorld(selfId = "ada"): { world: CallWorld; dependencies: CallDependencies } {
  const world = newWorld(selfId);
  const dependencies: CallDependencies = {
    selfId,
    api: fakeApi(world),
    keys: fakeKeys(world),
    devices: fakeDevices(world),
    transports: fakeTransports(world),
    sendSignal: (signal) => world.signals.push(signal),
    resolvePlace: (target) => Promise.resolve(world.places.get(target)),
  };
  return { world, dependencies };
}
