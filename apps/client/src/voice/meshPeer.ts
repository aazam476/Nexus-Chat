/**
 * One participant's connection in a P2P call, set up with WebRTC's
 * "perfect negotiation": either side may renegotiate (to add a camera, say),
 * and when both offer at once the polite side gives way. Every frame goes
 * through the call's frame encryption, both ways.
 */
import type { FrameCrypto } from "./frameKeys";
import type { LocalMedia, RemoteTrack, Source } from "./media";
import { PeerQuality, type Quality } from "./quality";

/** A signalling message between two peers, relayed by the gateway. */
export interface PeerSignal {
  description?: RTCSessionDescriptionInit;
  candidate?: RTCIceCandidateInit | null;
  /** What each of the sender's streams carries, by stream ID. */
  sources?: Record<string, Source>;
}

/** What a peer needs from the call around it. */
export interface PeerContext {
  selfId: string;
  crypto: FrameCrypto;
  /** The stream this device sends a source in, the same one for every peer. */
  streamFor: (source: Source) => MediaStream;
  send: (to: string, signal: PeerSignal) => void;
  changed: () => void;
  failed: (userId: string) => void;
}

const sources: readonly Source[] = ["microphone", "camera", "screen", "screenAudio"];

/** A P2P call's connection to one other participant. */
export class MeshPeer {
  private makingOffer = false;
  private ignoreOffer = false;
  private queue: Promise<void> = Promise.resolve();
  private readonly senders = new Map<Source, RTCRtpSender>();
  private readonly received = new Map<string, { track: MediaStreamTrack; streamId: string }>();
  private remoteSources: Record<string, Source> = {};
  private readonly meter: PeerQuality;

  constructor(
    private readonly connection: RTCPeerConnection,
    readonly userId: string,
    private readonly context: PeerContext,
  ) {
    this.meter = new PeerQuality(connection);
    connection.onnegotiationneeded = () => {
      void this.offer();
    };
    connection.onicecandidate = ({ candidate }) => {
      this.context.send(userId, { candidate: candidate?.toJSON() ?? null });
    };
    connection.ontrack = (event) => {
      this.receive(event);
    };
    connection.onconnectionstatechange = () => {
      if (connection.connectionState === "failed") {
        connection.restartIce();
        this.context.failed(userId);
      }
    };
  }

  /** The polite side gives way when both offer at once: the one with the larger user ID. */
  private get polite(): boolean {
    return this.context.selfId > this.userId;
  }

  /** How well this peer's media gets through since the last measurement. */
  measure(): Promise<Quality> {
    return this.meter.measure();
  }

  /** The tracks this peer sends, once it said what each carries. */
  tracks(): RemoteTrack[] {
    const out: RemoteTrack[] = [];
    for (const { track, streamId } of this.received.values()) {
      const source = this.remoteSources[streamId];
      if (source !== undefined) {
        out.push({ userId: this.userId, source, track });
      }
    }
    return out;
  }

  /** Handles the peer's signalling messages one at a time, in order. */
  signal(signal: PeerSignal): Promise<void> {
    this.queue = this.queue.then(() => this.apply(signal)).catch(() => undefined);
    return this.queue;
  }

  /** Sends exactly `media` to the peer. */
  async publish(media: LocalMedia): Promise<void> {
    const names: Record<string, Source> = {};
    for (const source of sources) {
      const track = media[source];
      const sender = this.senders.get(source);
      if (track === undefined) {
        if (sender !== undefined) {
          this.connection.removeTrack(sender);
          this.senders.delete(source);
        }
        continue;
      }
      const stream = this.context.streamFor(source);
      names[stream.id] = source;
      if (sender === undefined) {
        const added = this.connection.addTrack(track, stream);
        this.context.crypto.attach(added, {
          kind: "encode",
          participantIdentity: this.context.selfId,
          trackId: track.id,
        });
        this.senders.set(source, added);
      } else {
        await sender.replaceTrack(track);
      }
    }
    this.context.send(this.userId, { sources: names });
  }

  close(): void {
    this.connection.close();
  }

  private async offer(): Promise<void> {
    try {
      this.makingOffer = true;
      await this.connection.setLocalDescription();
      this.context.send(this.userId, { description: this.connection.localDescription?.toJSON() });
    } finally {
      this.makingOffer = false;
    }
  }

  private async apply(signal: PeerSignal): Promise<void> {
    if (signal.sources !== undefined) {
      this.remoteSources = signal.sources;
      this.context.changed();
    }
    const { description, candidate } = signal;
    if (description !== undefined) {
      const collision =
        description.type === "offer" && (this.makingOffer || this.connection.signalingState !== "stable");
      this.ignoreOffer = !this.polite && collision;
      if (this.ignoreOffer) {
        return;
      }
      await this.connection.setRemoteDescription(description);
      if (description.type === "offer") {
        await this.connection.setLocalDescription();
        this.context.send(this.userId, { description: this.connection.localDescription?.toJSON() });
      }
    } else if (candidate !== undefined) {
      await this.connection.addIceCandidate(candidate ?? undefined).catch((error: unknown) => {
        if (!this.ignoreOffer) {
          throw error;
        }
      });
    }
  }

  private receive(event: RTCTrackEvent): void {
    const { track, receiver } = event;
    this.context.crypto.attach(receiver, {
      kind: "decode",
      participantIdentity: this.userId,
      trackId: track.id,
    });
    this.received.set(track.id, { track, streamId: event.streams[0]?.id ?? "" });
    track.onended = () => {
      this.received.delete(track.id);
      this.context.changed();
    };
    event.streams[0]?.addEventListener("removetrack", (removed) => {
      this.received.delete(removed.track.id);
      this.context.changed();
    });
    this.context.changed();
  }
}
