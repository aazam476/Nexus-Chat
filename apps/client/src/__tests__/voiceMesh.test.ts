import { FrameCrypto, type WorkerLike } from "../voice/frameKeys";
import type { RemoteTrack } from "../voice/media";
import { isPeerSignal, MeshTransport, turnServers } from "../voice/mesh";
import { FakeConnection, FakeStream, FakeTrack, settle } from "../testing/fakeWebRtc";

class FakeWorker implements WorkerLike {
  readonly messages: { kind: string; data: Record<string, unknown> }[] = [];
  terminated = false;

  postMessage(message: unknown): void {
    this.messages.push(message as { kind: string; data: Record<string, unknown> });
  }

  terminate(): void {
    this.terminated = true;
  }
}

interface Side {
  mesh: MeshTransport;
  connections: FakeConnection[];
  tracks: RemoteTrack[];
  failed: (string | undefined)[];
  worker: FakeWorker;
}

const turn = { username: "1700000000:ada", credential: "secret", port: 3479 };

function side(
  selfId: string,
  deliver: (from: string, to: string, data: unknown) => void,
  insertable = false,
): Side {
  const worker = new FakeWorker();
  const crypto = new FrameCrypto(
    worker,
    selfId,
    insertable ? undefined : (_worker, options) => ({ script: options }),
    () => Promise.resolve({} as CryptoKey),
  );
  const result: Side = {
    mesh: undefined as unknown as MeshTransport,
    connections: [],
    tracks: [],
    failed: [],
    worker,
  };
  result.mesh = new MeshTransport({
    selfId,
    iceServers: turnServers("https://chat.example.com", turn),
    crypto,
    events: {
      tracks: (tracks) => {
        result.tracks = tracks;
      },
      failed: (userId) => result.failed.push(userId),
    },
    sendSignal: (to, data) => {
      deliver(selfId, to, JSON.parse(JSON.stringify(data)) as unknown);
    },
    createConnection: (configuration) => {
      const connection = new FakeConnection(configuration);
      result.connections.push(connection);
      return connection as unknown as RTCPeerConnection;
    },
    createStream: () => new FakeStream() as unknown as MediaStream,
  });
  return result;
}

function call(): { ada: Side; grace: Side } {
  const sides = new Map<string, Side>();
  const deliver = (from: string, to: string, data: unknown): void => {
    queueMicrotask(() => sides.get(to)?.mesh.signal(from, data));
  };
  const ada = side("ada", deliver);
  const grace = side("grace", deliver);
  sides.set("ada", ada).set("grace", grace);
  return { ada, grace };
}

const track = (kind: "audio" | "video" = "audio"): MediaStreamTrack =>
  new FakeTrack(kind) as unknown as MediaStreamTrack;

describe("a P2P call", () => {
  it("uses the instance's coturn over UDP and TCP", () => {
    expect(turnServers("https://chat.example.com:8443", turn)).toEqual([
      {
        urls: ["turn:chat.example.com:3479?transport=udp", "turn:chat.example.com:3479?transport=tcp"],
        username: turn.username,
        credential: turn.credential,
      },
    ]);
  });

  it("connects two participants and carries each one's tracks, encrypted both ways", async () => {
    const { ada, grace } = call();
    const microphone = track();
    await ada.mesh.connect();
    await ada.mesh.publish({ microphone });
    ada.mesh.participants(["ada", "grace"]);
    grace.mesh.participants(["grace", "ada"]);
    await settle();

    expect(grace.tracks.map(({ userId, source }) => ({ userId, source }))).toEqual([
      { userId: "ada", source: "microphone" },
    ]);
    expect(grace.tracks[0]?.track.id).toBe(microphone.id);
    expect(ada.tracks).toEqual([]);
    const sender = ada.connections[0]?.senders[0];
    expect(sender?.transform).toEqual({
      script: {
        kind: "encode",
        participantIdentity: "ada",
        trackId: microphone.id,
        hasPacketTrailer: false,
        encrypted: true,
      },
    });
    expect(ada.connections[0]?.configuration.iceServers).toHaveLength(1);
    expect(ada.worker.messages.map((message) => message.kind)).toEqual(["init", "enable"]);
  });

  it("adds, replaces and removes tracks, and both offering at once still connects", async () => {
    const { ada, grace } = call();
    ada.mesh.participants(["ada", "grace"]);
    grace.mesh.participants(["grace", "ada"]);
    const camera = track("video");
    await Promise.all([ada.mesh.publish({ microphone: track() }), grace.mesh.publish({ camera })]);
    await settle();
    expect(ada.tracks.map((received) => received.source)).toEqual(["camera"]);
    expect(grace.tracks.map((received) => received.source)).toEqual(["microphone"]);

    const replacement = track();
    await ada.mesh.publish({ microphone: replacement, screen: track("video") });
    await settle();
    expect(ada.connections[0]?.senders[0]?.track).toBe(replacement);
    expect(grace.tracks.map((received) => received.source).sort()).toEqual(["microphone", "screen"]);

    await ada.mesh.publish({});
    await settle();
    expect(grace.tracks).toEqual([]);
  });

  it("closes the connection to someone who left, and everything on close", async () => {
    const { ada, grace } = call();
    ada.mesh.participants(["ada", "grace"]);
    grace.mesh.participants(["grace", "ada"]);
    await settle();

    ada.mesh.participants(["ada"]);
    expect(ada.connections[0]?.closed).toBe(true);
    ada.mesh.close();
    grace.mesh.close();
    expect(grace.connections[0]?.closed).toBe(true);
    expect(grace.worker.terminated).toBe(true);
  });

  it("relays candidates, ignores bad signals and restarts ICE when a path fails", async () => {
    const { ada, grace } = call();
    ada.mesh.participants(["ada", "grace"]);
    await settle();
    const connection = ada.connections[0];
    const remote = grace.connections[0];

    connection?.gather("candidate:1");
    connection?.gather(null);
    grace.mesh.signal("ada", { candidate: { candidate: "bad" } });
    grace.mesh.signal("ada", "not a signal");
    grace.mesh.signal("ada", { description: [] });
    grace.mesh.signal("grace", { candidate: null });
    await settle();
    connection?.becomes("connected");
    connection?.becomes("failed");

    expect(remote?.candidates).toEqual([{ candidate: "candidate:1" }, undefined]);
    expect(connection?.restarted).toBe(1);
    expect(ada.failed).toEqual(["grace"]);
  });

  it("says which signals are shaped like signals", () => {
    expect(isPeerSignal({ description: { type: "offer", sdp: "" } })).toBe(true);
    expect(isPeerSignal({ candidate: null })).toBe(true);
    expect(isPeerSignal({ sources: { s: "camera" } })).toBe(true);
    expect(isPeerSignal(null)).toBe(false);
    expect(isPeerSignal({ sources: [] })).toBe(false);
    expect(isPeerSignal({ candidate: "x" })).toBe(false);
  });
});

describe("frame encryption without RTCRtpScriptTransform", () => {
  it("passes encoded streams to the worker, and refuses a browser with neither", async () => {
    const worker = new FakeWorker();
    const crypto = new FrameCrypto(worker, "ada", undefined, () =>
      Promise.resolve({ material: true } as unknown as CryptoKey),
    );
    const readable = {} as ReadableStream;
    const writable = {} as WritableStream;

    expect(crypto.needsInsertableStreams).toBe(true);
    crypto.attach(
      { createEncodedStreams: () => ({ readable, writable }) },
      { kind: "decode", participantIdentity: "grace", trackId: "t" },
    );
    await crypto.setKey({ key: new Uint8Array(32), epoch: 17n });

    expect(worker.messages[2]).toEqual({
      kind: "decode",
      data: {
        kind: "decode",
        participantIdentity: "grace",
        trackId: "t",
        hasPacketTrailer: false,
        encrypted: true,
        readableStream: readable,
        writableStream: writable,
      },
    });
    expect(worker.messages[3]).toEqual({
      kind: "setKey",
      data: { key: { material: true }, keyIndex: 1, updateCurrentKeyIndex: true, isPublisher: true },
    });
    expect(() => {
      crypto.attach({}, { kind: "encode", participantIdentity: "ada", trackId: "t" });
    }).toThrow("cannot encrypt");
  });

  it("asks the mesh for insertable streams", async () => {
    const insertable = side("ada", () => undefined, true);
    insertable.mesh.participants(["ada", "grace"]);
    await settle();

    expect(insertable.connections[0]?.configuration).toMatchObject({ encodedInsertableStreams: true });
  });
});
