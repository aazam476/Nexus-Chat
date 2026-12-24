import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { Text } from "react-native";

import { useServerVoiceRooms } from "../voice/useVoiceRoom";
import { participant, fakePlatform, platformWorld, place, room, sessionWith } from "../testing/fakeCall";
import { fakeSockets, nth } from "../testing/fakeSocket";
import { dm, messengersInDm, serverWith } from "../testing/messengers";
import { ada as adaUser, fakeConnection, fakeMessaging, renderWithApp } from "../testing/renderWithApp";
import { useVoice, VoiceProvider } from "../voice/VoiceContext";

jest.setTimeout(60_000);

const graceId = "grace";
const noCall = "none";

function Probe(): React.ReactNode {
  const voice = useVoice();
  return (
    <>
      <Text testID="status">
        {voice.call === undefined ? noCall : `${voice.call.room} ${voice.call.status}`}
      </Text>
      <Text testID="volume">{String(voice.volumes.get(graceId) ?? 1)}</Text>
      <Text testID="join" onPress={() => void voice.join(place)} />
      <Text testID="leave" onPress={() => void voice.leave()} />
      <Text
        testID="loud"
        onPress={() => {
          voice.setVolume(graceId, 3);
        }}
      />
    </>
  );
}

function Rooms(): React.ReactNode {
  const rooms = useServerVoiceRooms("s1");
  return (
    <Text testID="rooms">
      {[...rooms.values()].map((one) => `${one.room}:${String(one.participants.length)}`).join(",")}
    </Text>
  );
}

describe("the voice provider", () => {
  it("joins and leaves a DM's call, keyed by the DM's group", async () => {
    const sockets = fakeSockets();
    const { ada } = await messengersInDm();
    const server = serverWith([dm]);
    const session = sessionWith([participant(adaUser.id, 1)]);
    server.answer("POST /api/v1/voice/join", { status: 200, body: session });
    server.answer("POST /api/v1/voice/leave", { status: 204 });
    const world = platformWorld(adaUser.id);
    await renderWithApp(
      <VoiceProvider platform={fakePlatform(world)}>
        <Probe />
      </VoiceProvider>,
      fakeConnection(server, { user: adaUser, sessionToken: "token" }),
      fakeMessaging({ status: "ready", messenger: ada }),
    );

    await fireEvent.press(screen.getByTestId("join"));
    await waitFor(() => {
      expect(screen.getByTestId("status")).toHaveTextContent(`${room} connected`);
    });
    expect(world.transports[0]?.keys[0]?.key).toHaveLength(32);

    await act(async () => {
      nth(sockets, 0).receive({
        type: "voice_state",
        seq: 1,
        data: { room, transport: "p2p", participants: [participant(adaUser.id, 1), participant("grace", 2)] },
      });
      await Promise.resolve();
    });
    expect(world.transports[0]?.others).toEqual(["grace"]);

    await fireEvent.press(screen.getByTestId("loud"));
    expect(screen.getByTestId("volume")).toHaveTextContent("1");
    await fireEvent.press(screen.getByTestId("leave"));
    await waitFor(() => {
      expect(screen.getByTestId("status")).toHaveTextContent("none");
    });
    expect(server.requests.some((request) => request.path === "/api/v1/voice/leave")).toBe(true);
  });

  it("cannot call before messaging is ready", async () => {
    const world = platformWorld();
    await renderWithApp(
      <VoiceProvider platform={fakePlatform(world)}>
        <Probe />
      </VoiceProvider>,
    );

    await fireEvent.press(screen.getByTestId("join"));
    await fireEvent.press(screen.getByTestId("leave"));
    expect(screen.getByTestId("status")).toHaveTextContent("none");
    expect(world.transports).toEqual([]);
  });

  it("keeps a server's calls up to date", async () => {
    const sockets = fakeSockets();
    const server = serverWith([]);
    server.answer("GET /api/v1/servers/s1/voice", {
      status: 200,
      body: { rooms: [{ room: "channel:a", serverId: "s1", participants: [participant("grace", 1)] }] },
    });
    await renderWithApp(<Rooms />, fakeConnection(server, { user: adaUser, sessionToken: "token" }));

    await waitFor(() => {
      expect(screen.getByTestId("rooms")).toHaveTextContent("channel:a:1");
    });
    await act(async () => {
      nth(sockets, 0).receive({
        type: "voice_state",
        seq: 1,
        data: { room: "channel:b", serverId: "s1", participants: [participant("sam", 1)] },
      });
      nth(sockets, 0).receive({
        type: "voice_state",
        seq: 2,
        data: { room: "channel:c", serverId: "other", participants: [] },
      });
      await Promise.resolve();
    });
    expect(screen.getByTestId("rooms")).toHaveTextContent("channel:a:1,channel:b:1");
  });
});
