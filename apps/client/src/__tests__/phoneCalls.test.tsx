import { render, screen } from "@testing-library/react-native";

import { callPlatform, nativeEncryption } from "../platform/callMedia";
import { CallAudio, VideoView } from "../platform/mediaView";
import { createVoiceApi, VoiceError } from "../voice/api";
import type { RemoteTrack } from "../voice/media";
import { SfuTransport, type SfuRoom } from "../voice/sfu";
import { participant, sessionWith } from "../testing/fakeCall";
import { fakeServer } from "../testing/fakeServer";

// The stand-in for LiveKit's native modules, as jest.setup.js installs it.
const native = jest.requireActual<{
  calls: {
    userMedia: unknown[];
    displayMedia: unknown[];
    sharedKeys: [string, number][];
    audioSession: string[];
    volumes: [string, number][];
    registered: number;
  };
  webrtc: { MediaStreamTrack: new (kind: string) => MediaStreamTrack };
}>("../testing/nativeWebRtc");

const cameraLabel = "Grace's camera";

describe("calls on phones", () => {
  it("register LiveKit's globals once and only call through LiveKit", () => {
    const first = callPlatform();
    const second = callPlatform();

    expect(native.calls.registered).toBe(1);
    expect(first?.liveKitOnly).toBe(true);
    expect(second?.liveKitOnly).toBe(true);
    const transports = first?.transports({ address: "https://chat.example.com", selfId: "ada" });
    expect(() =>
      transports?.mesh(sessionWith([participant("ada", 1)]), {} as never, () => undefined),
    ).toThrow(new VoiceError("call_direct_only"));
    const sfu = transports?.sfu(sessionWith([participant("ada", 1)], "sfu"), {
      tracks: () => undefined,
      failed: () => undefined,
      quality: () => undefined,
    });
    expect(sfu).toBeInstanceOf(SfuTransport);
  });

  it("take the microphone, camera and screen from the native stack", async () => {
    const devices = callPlatform()?.devices;

    const microphone = await devices?.microphone();
    const chosen = await devices?.microphone("headset");
    const camera = await devices?.camera();
    const back = await devices?.camera("back");
    const shared = await devices?.screen();

    expect([microphone?.kind, chosen?.kind, camera?.kind, back?.kind, shared?.video.kind]).toEqual([
      "audio",
      "audio",
      "video",
      "video",
      "video",
    ]);
    expect(native.calls.userMedia).toEqual([
      { audio: true },
      { audio: { deviceId: "headset" } },
      { video: { facingMode: "user" } },
      { video: { deviceId: "back" } },
    ]);
    expect(native.calls.displayMedia).toHaveLength(1);
    expect(await callPlatform()?.listDevices()).toEqual([
      { deviceId: "front", kind: "videoinput", label: "Front camera" },
    ]);
  });

  it("give the native frame cryptor each epoch's call key", async () => {
    const encryption = nativeEncryption();

    await encryption.setKey("key of epoch 3", 3);

    expect(native.calls.sharedKeys).toEqual([["key of epoch 3", 3]]);
    expect(encryption.options).toHaveProperty("e2eeManager");
  });

  it("hold the audio session for as long as a LiveKit call runs", async () => {
    const order: string[] = [];
    const room: SfuRoom = {
      connect: () => {
        order.push("connect");
        return Promise.resolve();
      },
      setKey: () => Promise.resolve(),
      publish: () => Promise.resolve(),
      unpublish: () => Promise.resolve(),
      disconnect: () => order.push("disconnect"),
    };
    const audio = {
      start: () => {
        order.push("start audio");
        return Promise.resolve();
      },
      stop: () => {
        order.push("stop audio");
        return Promise.resolve();
      },
    };
    const transport = new SfuTransport(room, "wss://chat.example.com/livekit", "jwt", audio);

    await transport.connect();
    transport.close();

    expect(order).toEqual(["start audio", "connect", "disconnect", "stop audio"]);
  });

  it("join as a device that needs LiveKit", async () => {
    const server = fakeServer();
    server.answer("POST /api/v1/voice/join", {
      status: 200,
      body: sessionWith([participant("ada", 1)], "sfu"),
    });

    await createVoiceApi(server.client, true).join("conversation:dm");

    expect(server.requests[0]?.body).toEqual({ room: "conversation:dm", liveKitOnly: true });
  });

  it("draw video in the native view, labelled, and set each person's volume", async () => {
    const { MediaStreamTrack } = native.webrtc;
    const video = new MediaStreamTrack("video");
    const voice = new MediaStreamTrack("audio");
    const tracks: RemoteTrack[] = [
      { userId: "grace", source: "microphone", track: voice },
      { userId: "grace", source: "camera", track: video },
    ];
    await render(<VideoView track={video} label={cameraLabel} mirrored />);
    const view = screen.getByLabelText(cameraLabel);
    expect(view.props.streamURL).toBe(`stream:${video.id}`);
    expect(view.props.mirror).toBe(true);

    const { rerender } = await render(
      <CallAudio tracks={tracks} volumes={new Map([["grace", 0.5]])} deaf={false} />,
    );
    await rerender(<CallAudio tracks={tracks} volumes={new Map([["grace", 0.5]])} deaf />);

    expect(native.calls.volumes).toEqual([
      [voice.id, 0.5],
      [voice.id, 0],
    ]);
  });
});
