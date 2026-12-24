/**
 * Just enough of WebRTC for call tests: tracks, streams, and peer
 * connections that negotiate through descriptions whose "SDP" lists the
 * tracks each side sends. Connect two with `link`, then pass descriptions
 * and candidates between them as the gateway would.
 */
import type { WorkerLike } from "../voice/frameKeys";
let nextId = 0;

/** A fake MediaStreamTrack. */
export class FakeTrack extends EventTarget {
  readonly id = `track-${String(++nextId)}`;
  enabled = true;
  stopped = false;
  onended: (() => void) | null = null;

  constructor(readonly kind: "audio" | "video" = "audio") {
    super();
  }

  stop(): void {
    this.stopped = true;
  }

  /** Ends the track as the browser does, as when the user stops sharing their screen. */
  end(): void {
    this.dispatchEvent(new Event("ended"));
    this.onended?.();
  }
}

/** A fake MediaStream. */
export class FakeStream extends EventTarget {
  constructor(readonly id = `stream-${String(++nextId)}`) {
    super();
  }
}

/** A fake RTCRtpSender. */
export class FakeSender {
  transform?: unknown;

  constructor(
    public track: FakeTrack | null,
    readonly streamId: string,
  ) {}

  replaceTrack(track: FakeTrack | null): Promise<void> {
    this.track = track;
    return Promise.resolve();
  }
}

/** A fake RTCPeerConnection; `configuration` is what it was made with. */
export class FakeConnection {
  signalingState: RTCSignalingState = "stable";
  connectionState: RTCPeerConnectionState = "new";
  localDescription: { type: RTCSdpType; sdp: string; toJSON: () => RTCSessionDescriptionInit } | null = null;
  readonly senders: FakeSender[] = [];
  readonly candidates: (RTCIceCandidateInit | undefined)[] = [];
  closed = false;
  restarted = 0;
  onnegotiationneeded: (() => void) | null = null;
  onicecandidate: ((event: { candidate: { toJSON: () => RTCIceCandidateInit } | null }) => void) | null =
    null;
  ontrack: ((event: unknown) => void) | null = null;
  onconnectionstatechange: (() => void) | null = null;
  /** What getStats reports, as WebRTC's stats entries. */
  stats: { type: string; [key: string]: unknown }[] = [];
  private readonly seen = new Map<string, { track: FakeTrack; stream: FakeStream }>();

  constructor(readonly configuration: RTCConfiguration) {}

  getStats(): Promise<Map<string, unknown>> {
    return Promise.resolve(new Map(this.stats.map((entry, index) => [String(index), entry])));
  }

  addTrack(track: FakeTrack, stream: FakeStream): FakeSender {
    const sender = new FakeSender(track, stream.id);
    this.senders.push(sender);
    this.negotiate();
    return sender;
  }

  removeTrack(sender: FakeSender): void {
    this.senders.splice(this.senders.indexOf(sender), 1);
    this.negotiate();
  }

  setLocalDescription(): Promise<void> {
    const type: RTCSdpType = this.signalingState === "have-remote-offer" ? "answer" : "offer";
    const sent: { id: string; streamId: string }[] = this.senders.flatMap((sender) =>
      sender.track === null ? [] : [{ id: sender.track.id, streamId: sender.streamId }],
    );
    const sdp = JSON.stringify(sent);
    this.localDescription = { type, sdp, toJSON: () => ({ type, sdp }) };
    this.signalingState = type === "offer" ? "have-local-offer" : "stable";
    return Promise.resolve();
  }

  setRemoteDescription(description: RTCSessionDescriptionInit): Promise<void> {
    this.signalingState = description.type === "offer" ? "have-remote-offer" : "stable";
    this.receive(JSON.parse(description.sdp ?? "[]") as { id: string; streamId: string }[]);
    return Promise.resolve();
  }

  addIceCandidate(candidate?: RTCIceCandidateInit): Promise<void> {
    if (candidate?.candidate === "bad") {
      return Promise.reject(new Error("bad candidate"));
    }
    this.candidates.push(candidate);
    return Promise.resolve();
  }

  /** Reports a local ICE candidate, or the end of them. */
  gather(candidate: string | null): void {
    this.onicecandidate?.({ candidate: candidate === null ? null : { toJSON: () => ({ candidate }) } });
  }

  /** Changes the connection's state, as ICE would. */
  becomes(state: RTCPeerConnectionState): void {
    this.connectionState = state;
    this.onconnectionstatechange?.();
  }

  restartIce(): void {
    this.restarted++;
  }

  close(): void {
    this.closed = true;
  }

  private negotiate(): void {
    queueMicrotask(() => this.onnegotiationneeded?.());
  }

  private receive(sent: { id: string; streamId: string }[]): void {
    for (const { id, streamId } of sent) {
      if (!this.seen.has(id)) {
        const track = Object.assign(new FakeTrack(), { id });
        const stream = new FakeStream(streamId);
        this.seen.set(id, { track, stream });
        this.ontrack?.({ track, streams: [stream], receiver: { transform: undefined } });
      }
    }
    for (const [id, { track, stream }] of this.seen) {
      if (!sent.some((entry) => entry.id === id)) {
        this.seen.delete(id);
        stream.dispatchEvent(Object.assign(new Event("removetrack"), { track }));
      }
    }
  }
}

/** Lets pending microtasks and timers of zero run. */
export async function settle(): Promise<void> {
  for (let round = 0; round < 10; round++) {
    await new Promise((resolve) => setTimeout(resolve, 0));
  }
}

/** A frame-encryption worker that keeps what it was sent. */
export class FakeWorker implements WorkerLike {
  readonly messages: { kind: string; data: Record<string, unknown> }[] = [];
  terminated = false;

  postMessage(message: unknown): void {
    this.messages.push(message as { kind: string; data: Record<string, unknown> });
  }

  terminate(): void {
    this.terminated = true;
  }
}
