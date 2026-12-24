import { MeshTransport, measureEveryMs } from "../voice/mesh";
import { qualityOf } from "../voice/quality";
import { FrameCrypto } from "../voice/frameKeys";
import { FakeConnection, FakeStream, FakeWorker } from "../testing/fakeWebRtc";

describe("a connection's quality", () => {
  it("is lost when disconnected, weak with a long round trip or lost packets, good otherwise", () => {
    expect(qualityOf({ connected: false, received: 100, lost: 0 })).toBe("lost");
    expect(qualityOf({ connected: true, roundTrip: 0.5, received: 100, lost: 0 })).toBe("poor");
    expect(qualityOf({ connected: true, roundTrip: 0.1, received: 90, lost: 10 })).toBe("poor");
    expect(qualityOf({ connected: true, roundTrip: 0.1, received: 99, lost: 1 })).toBe("good");
    expect(qualityOf({ connected: true, received: 0, lost: 0 })).toBe("good");
  });
});

describe("a P2P call's quality", () => {
  it("measures each peer from the change since the last time, and reports changes only", async () => {
    const reported: [string, string][] = [];
    const connections: FakeConnection[] = [];
    const mesh = new MeshTransport({
      selfId: "ada",
      iceServers: [],
      crypto: new FrameCrypto(new FakeWorker(), "ada", (_worker, options) => ({ script: options })),
      events: {
        tracks: () => undefined,
        failed: () => undefined,
        quality: (...change) => reported.push(change),
      },
      sendSignal: () => undefined,
      createConnection: (configuration) => {
        const connection = new FakeConnection(configuration);
        connections.push(connection);
        return connection as unknown as RTCPeerConnection;
      },
      createStream: () => new FakeStream() as unknown as MediaStream,
    });
    await mesh.connect();
    mesh.participants(["grace"]);
    const grace = connections[0];
    if (grace === undefined) {
      throw new Error("no connection to Grace");
    }
    const pair = { type: "candidate-pair", nominated: true, state: "succeeded", currentRoundTripTime: 0.05 };
    grace.connectionState = "connected";
    grace.stats = [pair, { type: "inbound-rtp", packetsReceived: 1000, packetsLost: 0 }];

    await mesh.measure();
    grace.stats = [pair, { type: "inbound-rtp", packetsReceived: 1100, packetsLost: 50 }];
    await mesh.measure();
    await mesh.measure();
    grace.connectionState = "failed";
    await mesh.measure();

    expect(reported).toEqual([
      ["grace", "good"],
      ["grace", "poor"],
      ["grace", "good"],
      ["grace", "lost"],
    ]);
    mesh.close();
  });

  it("measures on a timer while connected, and stops when closed", async () => {
    jest.useFakeTimers();
    const mesh = new MeshTransport({
      selfId: "ada",
      iceServers: [],
      crypto: new FrameCrypto(new FakeWorker(), "ada", (_worker, options) => ({ script: options })),
      events: { tracks: () => undefined, failed: () => undefined, quality: () => undefined },
      sendSignal: () => undefined,
      createConnection: (configuration) => new FakeConnection(configuration) as unknown as RTCPeerConnection,
      createStream: () => new FakeStream() as unknown as MediaStream,
    });
    const measure = jest.spyOn(mesh, "measure");
    await mesh.connect();
    jest.advanceTimersByTime(measureEveryMs * 2);
    expect(measure).toHaveBeenCalledTimes(2);
    mesh.close();
    jest.advanceTimersByTime(measureEveryMs * 2);
    expect(measure).toHaveBeenCalledTimes(2);
    jest.useRealTimers();
  });
});
