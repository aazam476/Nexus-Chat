import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import { createApiClient, type Client } from "@nexus-chat/api-client";
import { router } from "expo-router";
import type { ReactNode } from "react";
import { Text } from "react-native";

import Join from "../../app/join";
import Servers from "../../app/servers";
import { useConnection } from "../connection/ConnectionContext";
import { InstancesProvider, useInstances } from "../federation/InstancesContext";
import { ServerScope } from "../federation/ServerScope";
import { isolate } from "../i18n/bidi";
import { createMessagingApi } from "../messaging/engine/serverApi";
import { messengerOf, useMessaging } from "../messaging/MessagingContext";
import type { Messenger } from "../messaging/messenger";
import { fakeServer, type FakeServer } from "../testing/fakeServer";
import { readyMessenger } from "../testing/messengers";
import { ada, exampleInstance, fakeConnection, fakeMessaging, renderWithApp } from "../testing/renderWithApp";
import { bookClub } from "../testing/servers";
import { FakeInstance } from "../testing/fakeDelivery";

jest.setTimeout(60_000);

const relay = "/federated/other.example/api/v1";
const remoteServer = { ...bookClub().server, id: "0195f0e0-0000-7000-8000-00000000f0e1", name: "Garden" };
const adaThere = { ...ada, id: "0195f0e0-0000-7000-8000-00000000ad00", username: "ada@chat.example.com" };

/** The home instance, which lists other.example and relays to it. */
function federatedServer(): FakeServer {
  const server = fakeServer();
  server.answer("GET /api/v1/users/me/instances", { status: 200, body: { domains: ["other.example"] } });
  server.answer("GET /api/v1/servers", { status: 200, body: [bookClub().server] });
  server.answer(`GET ${relay}/instance`, {
    status: 200,
    body: { ...exampleInstance, domain: "other.example" },
  });
  server.answer(`GET ${relay}/users/me`, { status: 200, body: adaThere });
  server.answer(`GET ${relay}/servers`, { status: 200, body: [remoteServer] });
  return server;
}

/** Renders `ui` as Ada, with her other instances. */
async function renderFederated(
  ui: ReactNode,
  server: FakeServer,
  messenger: Messenger,
  client: Client = server.client,
): Promise<void> {
  await renderWithApp(
    <InstancesProvider messenger={messenger} createApi={createMessagingApi} fetch={server.fetch}>
      {ui}
    </InstancesProvider>,
    fakeConnection(server, { user: ada, sessionToken: "token", client }),
    fakeMessaging({ status: "ready", messenger }),
  );
}

/** Who and where the screens inside a server's scope are. */
function Probe(): ReactNode {
  const { user, address, instance } = useConnection();
  const messenger = messengerOf(useMessaging());
  return (
    <>
      <Text testID="who">{`${user?.username ?? ""} ${address ?? ""} ${instance?.info.domain ?? ""}`}</Text>
      <Text testID="messenger">{String(messenger !== undefined)}</Text>
    </>
  );
}

/** The scope of `serverId`, once Servers has learnt where it is. */
function ScopeOf({ serverId }: { serverId: string }): ReactNode {
  const { loading } = useInstances();
  return loading ? null : (
    <ServerScope serverId={serverId} fallback={<Text testID="waiting">waiting</Text>}>
      <Probe />
    </ServerScope>
  );
}

async function adaMessenger(): Promise<Messenger> {
  return readyMessenger(new FakeInstance(), ada, "ada-laptop");
}

describe("servers on other instances", () => {
  it("are listed with the instance they are on, and their screens use it", async () => {
    const server = federatedServer();
    await renderFederated(
      <>
        <Servers />
        <ScopeOf serverId={remoteServer.id} />
      </>,
      server,
      await adaMessenger(),
    );
    expect(await screen.findByText(isolate("Garden"))).toBeOnTheScreen();
    expect(screen.getByText(isolate("Book club"))).toBeOnTheScreen();
    expect(screen.getByText(new RegExp(`On ${isolate("other.example")}`))).toBeOnTheScreen();
    await waitFor(() => {
      expect(screen.getByTestId("who")).toHaveTextContent(
        "ada@chat.example.com https://other.example other.example",
      );
    });
    expect(screen.getByTestId("messenger")).toHaveTextContent("true");
    const relayed = server.requests.filter((request) => request.path.startsWith(relay));
    expect(relayed.map((request) => request.path)).toEqual(
      expect.arrayContaining([`${relay}/instance`, `${relay}/users/me`, `${relay}/servers`]),
    );
    expect(
      relayed
        .filter((request) => request.authorization !== "Bearer token")
        .map((r) => [r.path, r.authorization]),
    ).toEqual([]);
  });

  it("leaves a server of the home instance with the home connection", async () => {
    await renderFederated(
      <ScopeOf serverId={bookClub().server.id} />,
      federatedServer(),
      await adaMessenger(),
    );
    await waitFor(() => {
      expect(screen.getByTestId("who")).toHaveTextContent("ada https://chat.example.com chat.example.com");
    });
  });

  it("are joined with an invite link of their instance", async () => {
    const server = federatedServer();
    server.answer(`GET ${relay}/invites/abcdefgh`, {
      status: 200,
      body: { server: remoteServer, members: 3 },
    });
    server.answer(`POST ${relay}/invites/abcdefgh/join`, {
      status: 200,
      body: { serverId: remoteServer.id },
    });
    await renderFederated(<Join />, server, await adaMessenger());
    await fireEvent.changeText(screen.getByTestId("invite-code"), "https://other.example/invite/abcdefgh");
    await fireEvent.press(screen.getByTestId("invite-look-up"));
    expect(await screen.findByText(`You are invited to ${isolate("Garden")}`)).toBeOnTheScreen();
    expect(screen.getByText(`On ${isolate("other.example")}`)).toBeOnTheScreen();
    await fireEvent.press(screen.getByTestId("invite-join"));
    await waitFor(() => {
      expect(router.replace).toHaveBeenCalledWith({
        pathname: "/server/[id]",
        params: { id: remoteServer.id },
      });
    });
  });

  it("say when the invite's instance cannot be reached", async () => {
    const server = federatedServer();
    server.answer(`GET /federated/far.example/api/v1/instance`, {
      status: 502,
      body: { code: "home_unreachable" },
    });
    await renderFederated(<Join />, server, await adaMessenger());
    await fireEvent.changeText(screen.getByTestId("invite-code"), "https://far.example/invite/abcdefgh");
    await fireEvent.press(screen.getByTestId("invite-look-up"));
    expect(await screen.findByText(/can’t be reached from here/)).toBeOnTheScreen();
  });

  it("waits while the instances are opened", async () => {
    const server = federatedServer();
    let release = (): void => undefined;
    const held = new Promise<void>((resolve) => {
      release = resolve;
    });
    const heldFetch: typeof fetch = async (input, init) => {
      await held;
      return server.fetch(input, init);
    };
    const client = createApiClient({ baseUrl: "https://chat.example.com", fetch: heldFetch });
    await renderFederated(
      <ServerScope serverId={remoteServer.id} fallback={<Text testID="waiting">waiting</Text>}>
        <Probe />
      </ServerScope>,
      server,
      await adaMessenger(),
      client,
    );
    expect(screen.getByTestId("waiting")).toBeOnTheScreen();
    release();
    await waitFor(() => {
      expect(screen.getByTestId("who")).toHaveTextContent("ada https://chat.example.com chat.example.com");
    });
  });
});
