/**
 * A P2P call (ADR 0009): every participant connects to every other, with
 * coturn relaying when a direct path fails, and signalling relayed by the
 * gateway. Frames are encrypted with the call key before they leave.
 */
import type { CallKey } from "@nexus-chat/crypto";

import type { FrameCrypto } from "./frameKeys";
import type { LocalMedia, MediaTransport, Source, TransportEvents } from "./media";
import { MeshPeer, type PeerSignal } from "./meshPeer";
import type { Quality } from "./quality";

/** What a mesh needs around it. */
export interface MeshOptions {
  selfId: string;
  iceServers: RTCIceServer[];
  crypto: FrameCrypto;
  events: TransportEvents;
  sendSignal: (to: string, data: PeerSignal) => void;
  createConnection: (configuration: RTCConfiguration) => RTCPeerConnection;
  createStream: () => MediaStream;
}

/** Whether `data` is shaped like a peer signal; the rest of it is checked by WebRTC. */
export function isPeerSignal(data: unknown): data is PeerSignal {
  if (typeof data !== "object" || data === null) {
    return false;
  }
  const { description, candidate, sources } = data as Record<string, unknown>;
  const object = (value: unknown): boolean =>
    value === undefined || (typeof value === "object" && !Array.isArray(value));
  return object(description) && (candidate === null || object(candidate)) && object(sources);
}

/** The ICE servers of a P2P call: coturn on the instance's host, over UDP and TCP. */
export function turnServers(
  address: string,
  turn: { username: string; credential: string; port: number },
): RTCIceServer[] {
  const host = new URL(address).hostname;
  const port = String(turn.port);
  return [
    {
      urls: [`turn:${host}:${port}?transport=udp`, `turn:${host}:${port}?transport=tcp`],
      username: turn.username,
      credential: turn.credential,
    },
  ];
}

/** How often a P2P call measures its connections. */
export const measureEveryMs = 3000;

/** A P2P call's media. */
export class MeshTransport implements MediaTransport {
  private readonly peers = new Map<string, MeshPeer>();
  private readonly streams = new Map<Source, MediaStream>();
  private media: LocalMedia = {};
  private readonly measured = new Map<string, Quality>();
  private timer: ReturnType<typeof setInterval> | undefined;

  constructor(private readonly options: MeshOptions) {}

  connect(): Promise<void> {
    this.timer = setInterval(() => {
      void this.measure();
    }, measureEveryMs);
    return Promise.resolve();
  }

  /** Measures every peer and reports the ones whose quality changed. */
  async measure(): Promise<void> {
    await Promise.all(
      [...this.peers.values()].map(async (peer) => {
        const quality = await peer.measure();
        if (this.measured.get(peer.userId) !== quality && this.peers.get(peer.userId) === peer) {
          this.measured.set(peer.userId, quality);
          this.options.events.quality(peer.userId, quality);
        }
      }),
    );
  }

  setKey(key: CallKey): Promise<void> {
    return this.options.crypto.setKey(key);
  }

  async publish(media: LocalMedia): Promise<void> {
    this.media = media;
    await Promise.all([...this.peers.values()].map((peer) => peer.publish(media)));
  }

  participants(userIds: readonly string[]): void {
    for (const [userId, peer] of this.peers) {
      if (!userIds.includes(userId)) {
        peer.close();
        this.peers.delete(userId);
      }
    }
    for (const userId of userIds) {
      this.peer(userId);
    }
    this.changed();
  }

  signal(from: string, data: unknown): void {
    if (isPeerSignal(data)) {
      void this.peer(from)?.signal(data);
    }
  }

  close(): void {
    clearInterval(this.timer);
    for (const peer of this.peers.values()) {
      peer.close();
    }
    this.peers.clear();
    this.options.crypto.close();
  }

  private peer(userId: string): MeshPeer | undefined {
    if (userId === this.options.selfId) {
      return undefined;
    }
    const known = this.peers.get(userId);
    if (known !== undefined) {
      return known;
    }
    const { crypto, iceServers, selfId, sendSignal, events } = this.options;
    const configuration: RTCConfiguration & { encodedInsertableStreams?: boolean } = { iceServers };
    if (crypto.needsInsertableStreams) {
      configuration.encodedInsertableStreams = true;
    }
    const peer = new MeshPeer(this.options.createConnection(configuration), userId, {
      selfId,
      crypto,
      streamFor: (source) => this.streamFor(source),
      send: sendSignal,
      changed: () => {
        this.changed();
      },
      failed: events.failed,
    });
    this.peers.set(userId, peer);
    void peer.publish(this.media);
    return peer;
  }

  private streamFor(source: Source): MediaStream {
    const known = this.streams.get(source);
    if (known !== undefined) {
      return known;
    }
    const stream = this.options.createStream();
    this.streams.set(source, stream);
    return stream;
  }

  private changed(): void {
    this.options.events.tracks([...this.peers.values()].flatMap((peer) => peer.tracks()));
  }
}
