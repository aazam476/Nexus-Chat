import type { CurrentUser } from "@nexus-chat/api-client";
import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import { Text } from "react-native";

import { InstancesContext, type Instances } from "../federation/InstancesContext";
import type { RemoteInstance } from "../federation/remoteInstance";
import { ScopeContext } from "../federation/ServerScope";
import { fakePlatform, participant, place, platformWorld, room, sessionWith } from "../testing/fakeCall";
import { fakeSockets, nth } from "../testing/fakeSocket";
import { messengersInDm, serverWith } from "../testing/messengers";
import {
  ada as adaUser,
  exampleInstance,
  fakeConnection,
  fakeMessaging,
  renderWithApp,
} from "../testing/renderWithApp";
import type { CallPlatform } from "../voice/platform";
import { useVoice, VoiceProvider } from "../voice/VoiceContext";

jest.setTimeout(60_000);

const domain = "other.example";
const none = "none";

function Probe({ id }: { id: string }): React.ReactNode {
  const voice = useVoice();
  return (
    <>
      <Text testID={`${id}-status`}>
        {voice.call === undefined ? none : `${voice.call.room} ${voice.call.status}`}
      </Text>
      <Text testID={`${id}-join`} onPress={() => void voice.join(place)} />
      <Text testID={`${id}-mute`} onPress={() => void voice.setSelf({ mute: true })} />
    </>
  );
}

/** A platform that records the address each controller's transports use. */
function recording(platform: CallPlatform, addresses: string[]): CallPlatform {
  return {
    ...platform,
    transports: (context) => {
      addresses.push(context.address);
      return platform.transports(context);
    },
  };
}

async function setUp() {
  const sockets = fakeSockets();
  const { ada, grace } = await messengersInDm();
  const home = serverWith([]);
  home.answer("POST /api/v1/voice/join", { status: 200, body: sessionWith([participant(adaUser.id, 1)]) });
  home.answer("POST /api/v1/voice/leave", { status: 204 });
  const other = serverWith([]);
  const remoteUser: CurrentUser = { ...adaUser, id: "ada-there", username: "ada@chat.example.com" };
  other.answer("POST /api/v1/voice/join", {
    status: 200,
    body: sessionWith([participant(remoteUser.id, 1)], "sfu"),
  });
  other.answer("POST /api/v1/voice/leave", { status: 204 });
  other.answer("PUT /api/v1/voice/state", {
    status: 200,
    body: { mute: true, deaf: false, video: false, screen: false },
  });
  const instance: RemoteInstance = {
    domain,
    client: other.client,
    info: exampleInstance,
    user: remoteUser,
    messenger: grace,
  };
  const instances: Instances = {
    loading: false,
    instances: [instance],
    domainOf: () => domain,
    open: () => Promise.resolve(instance),
    noteServers: () => undefined,
  };
  const world = platformWorld(remoteUser.id);
  const addresses: string[] = [];
  await renderWithApp(
    <InstancesContext value={instances}>
      <VoiceProvider platform={recording(fakePlatform(world), addresses)}>
        <Probe id="home" />
        <ScopeContext value={instance}>
          <Probe id="there" />
        </ScopeContext>
      </VoiceProvider>
    </InstancesContext>,
    fakeConnection(home, { user: adaUser, sessionToken: "token" }),
    fakeMessaging({ status: "ready", messenger: ada }),
  );
  return { sockets, home, other, world, addresses };
}

describe("calls on servers of other instances", () => {
  it("join through that instance, by LiveKit relayed by the home instance", async () => {
    const { sockets, home, other, world, addresses } = await setUp();
    expect(addresses).toEqual([
      "https://chat.example.com",
      "https://chat.example.com/federated/other.example",
    ]);

    await fireEvent.press(screen.getByTestId("there-join"));
    await waitFor(() => {
      expect(screen.getByTestId("home-status")).toHaveTextContent(`${room} connected`);
    });
    const join = other.requests.find((request) => request.path === "/api/v1/voice/join");
    expect(join?.body).toEqual({ room, liveKitOnly: true });
    expect(home.requests.some((request) => request.path === "/api/v1/voice/join")).toBe(false);
    expect(world.transports.map((transport) => transport.kind)).toEqual(["sfu"]);

    // That instance's voice events reach this call; the home instance's do not.
    await act(async () => {
      nth(sockets, 0).receive({
        type: "voice_state",
        seq: 1,
        data: { room, transport: "sfu", participants: [participant("ada", 1), participant("lin", 2)] },
      });
      nth(sockets, 0).receive({
        type: "federated_event",
        seq: 2,
        data: {
          domain,
          type: "voice_state",
          data: {
            room,
            transport: "sfu",
            participants: [participant("ada-there", 1), participant("ruth", 2)],
          },
        },
      });
      await Promise.resolve();
    });
    expect(world.transports[0]?.others).toEqual(["ruth"]);

    await fireEvent.press(screen.getByTestId("home-mute"));
    await waitFor(() => {
      expect(other.requests.some((request) => request.path === "/api/v1/voice/state")).toBe(true);
    });
  });

  it("leave a call on another instance before joining one at home", async () => {
    const { home, other } = await setUp();
    await fireEvent.press(screen.getByTestId("there-join"));
    await waitFor(() => {
      expect(screen.getByTestId("there-status")).toHaveTextContent(`${room} connected`);
    });

    await fireEvent.press(screen.getByTestId("home-join"));
    await waitFor(() => {
      expect(home.requests.some((request) => request.path === "/api/v1/voice/join")).toBe(true);
    });
    expect(other.requests.some((request) => request.path === "/api/v1/voice/leave")).toBe(true);
    await waitFor(() => {
      expect(screen.getByTestId("home-status")).toHaveTextContent(`${room} connected`);
    });
  });
});
