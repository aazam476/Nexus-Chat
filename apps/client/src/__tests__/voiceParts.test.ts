import { createVoiceApi, VoiceError } from "../voice/api";
import { problemOf } from "../voice/callState";
import { keyIndex, passphrase } from "../voice/frameKeys";
import { groupOf, parseRoom, roomName } from "../voice/room";
import { liveKitUrl, SfuTransport, type SfuRoom } from "../voice/sfu";
import { fakeServer } from "../testing/fakeServer";
import { sessionWith, participant } from "../testing/fakeCall";

describe("call places", () => {
  it("name their room and the group that keys it", () => {
    const channel = { kind: "channel" as const, serverId: "s", channelId: "c", audienceId: "a" };
    const dm = { kind: "conversation" as const, conversationId: "d" };

    expect([roomName(channel), groupOf(channel)]).toEqual(["channel:c", "a"]);
    expect([roomName(dm), groupOf(dm)]).toEqual(["conversation:d", "d"]);
    expect(parseRoom("channel:c")).toEqual({ kind: "channel", id: "c" });
    expect(parseRoom("conversation:d")).toEqual({ kind: "conversation", id: "d" });
    expect([parseRoom("server:x"), parseRoom("channel:"), parseRoom("channel:a:b"), parseRoom("")]).toEqual([
      undefined,
      undefined,
      undefined,
      undefined,
    ]);
  });
});

describe("frame keys", () => {
  it("go in the keyring slot of their epoch, as base64", () => {
    expect([keyIndex(0n), keyIndex(15n), keyIndex(16n), keyIndex(33n)]).toEqual([0, 15, 0, 1]);
    expect(passphrase({ key: new Uint8Array([1, 2, 3]), epoch: 1n })).toBe("AQID");
  });

  it("explain what went wrong", () => {
    expect(problemOf(new VoiceError("call_full"))).toBe("call_full");
    expect(problemOf(new DOMException("no", "NotAllowedError"))).toBe("device_denied");
    expect(problemOf(new Error("boom"))).toBe("unavailable");
  });
});

describe("the voice API", () => {
  it("joins, rejoins, sets state and leaves", async () => {
    const server = fakeServer();
    const api = createVoiceApi(server.client);
    const session = sessionWith([participant("ada", 1)]);
    server.answer("POST /api/v1/voice/join", { status: 200, body: session });
    server.answer("POST /api/v1/voice/rejoin", { status: 200, body: session });
    server.answer("PUT /api/v1/voice/state", { status: 200, body: session.room });
    server.answer("POST /api/v1/voice/leave", { status: 204 });

    expect(await api.join("conversation:dm")).toEqual(session);
    expect(await api.rejoin()).toEqual(session);
    await api.setState({ mute: true, deaf: false, video: false, screen: false });
    await api.leave();

    expect(server.requests.map((request) => `${request.method} ${request.path}`)).toEqual([
      "POST /api/v1/voice/join",
      "POST /api/v1/voice/rejoin",
      "PUT /api/v1/voice/state",
      "POST /api/v1/voice/leave",
    ]);
    expect(server.requests[0]?.body).toEqual({ room: "conversation:dm" });
  });

  it("reports the server's error code", async () => {
    const server = fakeServer();
    const api = createVoiceApi(server.client);
    server.answer("POST /api/v1/voice/join", { status: 409, body: { code: "call_full", message: "full" } });
    server.answer("PUT /api/v1/voice/state", { status: 409, body: { code: "not_in_call", message: "no" } });
    server.answer("POST /api/v1/voice/rejoin", { status: 500, body: "oops" });

    await expect(api.join("channel:c")).rejects.toEqual(new VoiceError("call_full"));
    await expect(api.setState({ mute: true, deaf: false, video: false, screen: false })).rejects.toEqual(
      new VoiceError("not_in_call"),
    );
    await expect(api.rejoin()).rejects.toEqual(new VoiceError("unavailable"));
  });
});

describe("an SFU call", () => {
  it("reaches LiveKit through the instance", () => {
    expect(liveKitUrl("https://chat.example.com", "/livekit")).toBe("wss://chat.example.com/livekit");
    expect(liveKitUrl("http://localhost:8080/", "/livekit/")).toBe("ws://localhost:8080/livekit");
    expect(liveKitUrl("https://home.example/federated/other.example", "/livekit")).toBe(
      "wss://home.example/federated/other.example/livekit",
    );
  });

  it("connects, keys and publishes only what changed", async () => {
    const calls: string[] = [];
    const room: SfuRoom = {
      connect: (url, token) => {
        calls.push(`connect ${url} ${token}`);
        return Promise.resolve();
      },
      setKey: (key, index) => {
        calls.push(`key ${key} ${String(index)}`);
        return Promise.resolve();
      },
      publish: (source) => {
        calls.push(`publish ${source}`);
        return Promise.resolve();
      },
      unpublish: (source) => {
        calls.push(`unpublish ${source}`);
        return Promise.resolve();
      },
      disconnect: () => calls.push("disconnect"),
    };
    const transport = new SfuTransport(room, "wss://chat.example.com/livekit", "jwt");
    const microphone = {} as MediaStreamTrack;
    const camera = {} as MediaStreamTrack;

    await transport.connect();
    await transport.setKey({ key: new Uint8Array([1, 2, 3]), epoch: 18n });
    await transport.publish({ microphone });
    await transport.publish({ microphone, camera });
    await transport.publish({ microphone: {} as MediaStreamTrack });
    transport.participants();
    transport.signal();
    transport.close();

    expect(calls).toEqual([
      "connect wss://chat.example.com/livekit jwt",
      "key AQID 2",
      "publish microphone",
      "publish camera",
      "unpublish microphone",
      "publish microphone",
      "unpublish camera",
      "disconnect",
    ]);
  });
});
