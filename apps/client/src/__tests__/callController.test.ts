import { CallController } from "../voice/controller";
import type { CallState } from "../voice/callState";
import { callWorld, participant, place, room, sessionWith } from "../testing/fakeCall";
import { settle } from "../testing/fakeWebRtc";

function started(selfId = "ada") {
  const { world, dependencies } = callWorld(selfId);
  const seen: (CallState | undefined)[] = [];
  const controller = new CallController(dependencies, (state) => seen.push(state));
  return { world, controller, seen };
}

const event = (type: string, data: unknown) => ({ type, seq: 1, data });

describe("a call", () => {
  it("joins, keys the transport with the current epoch and sends the microphone", async () => {
    const { world, controller, seen } = started();
    world.session = sessionWith([participant("ada", 1), participant("grace", 2)]);

    await controller.join(place);

    const [transport] = world.transports;
    expect(world.joined).toEqual([room]);
    expect(transport?.connected).toBe(true);
    expect(transport?.keys.map((key) => key.epoch)).toEqual([1n]);
    expect(transport?.others).toEqual(["grace"]);
    expect(Object.keys(transport?.published.at(-1) ?? {})).toEqual(["microphone"]);
    expect(controller.current).toMatchObject({ status: "connected", transport: "p2p", room });
    expect(seen[0]?.status).toBe("connecting");
  });

  it("relays signals both ways for its own room only", async () => {
    const { world, controller } = started();
    await controller.join(place);
    const [transport] = world.transports;

    transport?.send?.("grace", { candidate: null });
    controller.event(event("voice_signal", { room, from: "grace", data: { sources: {} } }));
    controller.event(event("voice_signal", { room: "conversation:other", from: "grace", data: {} }));
    controller.event(event("something_new", { room }));
    controller.event(event("voice_signal", null));
    await settle();

    expect(world.signals).toEqual([{ room, to: "grace", data: { candidate: null } }]);
    expect(transport?.signals).toEqual([{ from: "grace", data: { sources: {} } }]);
  });

  it("keeps the signals that arrive before its transport is ready", async () => {
    const { world, controller } = started();
    world.session = sessionWith([participant("ada", 1), participant("grace", 2)]);

    // Grace offers as soon as the server lists us, before our join returns.
    const joining = controller.join(place);
    controller.event(
      event("voice_signal", { room, from: "grace", data: { description: { type: "offer" } } }),
    );
    await joining;
    controller.event(event("voice_signal", { room, from: "grace", data: { candidate: null } }));
    await settle();

    expect(world.transports[0]?.signals).toEqual([
      { from: "grace", data: { description: { type: "offer" } } },
      { from: "grace", data: { candidate: null } },
    ]);
  });

  it("moves to LiveKit before closing the mesh", async () => {
    const { world, controller } = started();
    await controller.join(place);
    world.rejoinSession = sessionWith([participant("ada", 1)], "sfu");

    controller.event(event("voice_transport", { room, transport: "sfu" }));
    await settle();

    const [mesh, sfu] = world.transports;
    expect(sfu?.kind).toBe("sfu");
    expect(sfu?.published.at(-1)?.microphone).toBeDefined();
    expect(mesh?.closed).toBe(true);
    expect(controller.current?.transport).toBe("sfu");
  });

  it("shows only the tracks of the transport in use", async () => {
    const { world, controller } = started();
    await controller.join(place);
    const [mesh] = world.transports;
    const track = { userId: "grace", source: "microphone" as const, track: {} as MediaStreamTrack };

    mesh?.events.tracks([track]);
    expect(controller.current?.tracks).toEqual([track]);
    world.rejoinSession = sessionWith([participant("ada", 1)], "sfu");
    controller.event(event("voice_transport", { room, transport: "sfu" }));
    await settle();
    mesh?.events.tracks([track, track]);

    expect(controller.current?.tracks).toEqual([]);
  });

  it("shows each participant's connection quality from the transport in use", async () => {
    const { world, controller } = started();
    await controller.join(place);
    const [mesh] = world.transports;
    expect(controller.current?.quality).toEqual({});

    mesh?.events.quality("grace", "poor");
    mesh?.events.quality("sam", "good");
    world.rejoinSession = sessionWith([participant("ada", 1)], "sfu");
    controller.event(event("voice_transport", { room, transport: "sfu" }));
    await settle();
    mesh?.events.quality("grace", "lost");

    expect(controller.current?.quality).toEqual({ grace: "poor", sam: "good" });
  });

  it("has the longest-present participant refresh the key when someone leaves, and follows new epochs", async () => {
    const { world, controller } = started();
    world.session = sessionWith([participant("ada", 1), participant("grace", 2), participant("sam", 3)]);
    await controller.join(place);
    const [transport] = world.transports;

    controller.event(
      event("voice_state", { room, participants: [participant("ada", 1), participant("sam", 3)] }),
    );
    await settle();
    world.newEpoch();
    world.newEpoch("elsewhere");
    await settle();

    expect(world.refreshed).toEqual(["dm"]);
    expect(transport?.others).toEqual(["sam"]);
    expect(transport?.keys.map((key) => key.epoch)).toEqual([1n, 2n]);
  });

  it("leaves the refresh to whoever has been in the call longest", async () => {
    const { world, controller } = started("sam");
    world.session = sessionWith([participant("ada", 1), participant("grace", 2), participant("sam", 3)]);
    await controller.join(place);

    controller.event(
      event("voice_state", { room, participants: [participant("ada", 1), participant("sam", 3)] }),
    );
    controller.event(event("voice_state", { room, participants: [participant("ada", 1)] }));
    await settle();

    expect(world.refreshed).toEqual([]);
    expect(controller.current?.participants).toHaveLength(2);
  });

  it("stops the microphone at once on a server mute", async () => {
    const { world, controller } = started();
    world.session = sessionWith([participant("ada", 1), participant("grace", 2)]);
    await controller.join(place);
    const [transport] = world.transports;

    controller.event(
      event("voice_state", {
        room,
        participants: [participant("ada", 1, { serverMute: true }), participant("grace", 2)],
      }),
    );
    await settle();

    expect(transport?.published.at(-1)).toEqual({});
    expect(world.tracks[0]?.stopped).toBe(true);
  });

  it("changes mute, deafen, camera and screen, and stops sharing when the browser ends it", async () => {
    const { world, controller } = started();
    await controller.join(place);
    const [transport] = world.transports;

    await controller.setSelf({ video: true, screen: true });
    expect(Object.keys(transport?.published.at(-1) ?? {}).sort()).toEqual([
      "camera",
      "microphone",
      "screen",
      "screenAudio",
    ]);
    world.tracks.find((track) => track.kind === "video" && world.tracks.indexOf(track) === 2)?.end();
    await settle();
    expect(controller.current?.self.screen).toBe(false);

    await controller.setSelf({ deaf: true });
    expect(world.states.at(-1)).toEqual({ mute: true, deaf: true, video: true, screen: false });
    expect(Object.keys(transport?.published.at(-1) ?? {})).toEqual(["camera"]);
  });

  it("switches devices and holds the microphone for push to talk", async () => {
    const { world, controller } = started();
    await controller.join(place);
    const [microphone] = world.tracks;

    controller.setTalking(false);
    expect(microphone?.enabled).toBe(false);
    await controller.switchDevice("microphone", "usb-headset");
    await controller.switchDevice("camera", "front");

    expect(microphone?.stopped).toBe(true);
    expect(world.tracks).toHaveLength(2);
    expect(controller.current?.local.microphone).toBe(world.tracks[1]);
  });

  it("joins the channel it was moved to", async () => {
    const { world, controller } = started();
    await controller.join(place);
    const lounge = { kind: "channel" as const, serverId: "s", channelId: "lounge", audienceId: "a" };
    world.places.set("channel:lounge", lounge);

    controller.event(event("voice_moved", { room: "channel:lounge" }));
    await settle();

    expect(world.joined).toEqual([room, "channel:lounge"]);
    expect(controller.current?.place).toEqual(lounge);
    expect(world.transports[0]?.closed).toBe(true);
  });

  it("ends the call when moved somewhere it does not know", async () => {
    const { world, controller } = started();
    await controller.join(place);

    controller.event(event("voice_moved", { room: "channel:hidden" }));
    await settle();

    expect(controller.current).toBeUndefined();
    expect(world.left).toBe(1);
    expect(world.transports.every((transport) => transport.closed)).toBe(true);
  });

  it("reconnects when LiveKit drops, and reports what went wrong", async () => {
    const { world, controller } = started();
    world.session = sessionWith([participant("ada", 1)], "sfu");
    await controller.join(place);
    world.transports[0]?.events.failed(undefined);
    world.transports[0]?.events.failed("grace");
    await settle();
    expect(world.transports).toHaveLength(2);
    expect(controller.current?.status).toBe("connected");

    world.keyMissing = true;
    world.transports[1]?.events.failed(undefined);
    await settle();
    expect(controller.current).toMatchObject({ status: "reconnecting", problem: "no_call_key" });
    expect(world.transports[2]?.closed).toBe(true);
  });

  it("fails to join a full call, and leaving twice is harmless", async () => {
    const { world, controller } = started();
    world.joinError = "call_full";

    await controller.join(place);
    expect(controller.current).toMatchObject({ status: "failed", problem: "call_full" });
    await controller.leave();
    await controller.leave();
    await controller.setSelf({ mute: true });
    controller.event(event("voice_state", { room }));

    expect(world.left).toBe(1);
    expect(controller.current).toBeUndefined();
  });
});
