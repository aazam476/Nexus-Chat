import { act, fireEvent, screen, waitFor } from "@testing-library/react-native";
import type { Conversation } from "@nexus-chat/api-client";
import { router } from "expo-router";
import type { ReactNode } from "react";
import { Text } from "react-native";

import ConversationScreen from "../../app/conversation/[id]";
import Conversations from "../../app/conversations";
import FriendsScreen from "../../app/friends";
import { addressOf } from "../federation/address";
import { existingDirectMessage } from "../federation/existingDirectMessage";
import { InstancesProvider, useInstances } from "../federation/InstancesContext";
import { relayedClient, type RemoteInstance } from "../federation/remoteInstance";
import { isolate } from "../i18n/bidi";
import { createMessagingApi } from "../messaging/engine/serverApi";
import type { Messenger } from "../messaging/messenger";
import { FakeInstance } from "../testing/fakeDelivery";
import { fakeServer, type FakeServer } from "../testing/fakeServer";
import { fakeSockets, nth } from "../testing/fakeSocket";
import { grace, readyMessenger } from "../testing/messengers";
import { ada, exampleInstance, fakeConnection, fakeMessaging, renderWithApp } from "../testing/renderWithApp";

jest.setTimeout(60_000);

const relay = "/federated/other.example/api/v1";
const adaThere = { ...ada, id: "0195f0e0-0000-7000-8000-00000000ad00", username: "ada@chat.example.com" };

/** The DM Grace started on her instance, as other.example lists it. */
const theirDm: Conversation = {
  id: "0195f0e0-0000-7000-8000-0000000d0001",
  kind: "dm",
  mlsGroupId: "AAAAAAAAAAAAAAAAAAAAAQ==",
  createdAt: "2026-12-20T12:00:00Z",
  members: [{ id: adaThere.id, username: adaThere.username, displayName: ada.displayName }, grace],
};

/** The home instance; it relays to other.example, which hosts `theirDm`. */
function federatedServer(domains: string[] = ["other.example"]): FakeServer {
  const server = fakeServer();
  server.answer("GET /api/v1/users/me/instances", { status: 200, body: { domains } });
  server.answer("GET /api/v1/conversations", { status: 200, body: [] });
  server.answer(`GET ${relay}/instance`, {
    status: 200,
    body: { ...exampleInstance, domain: "other.example" },
  });
  server.answer(`GET ${relay}/users/me`, { status: 200, body: adaThere });
  server.answer(`GET ${relay}/conversations`, { status: 200, body: [theirDm] });
  server.answer(`GET ${relay}/read-states`, { status: 200, body: [] });
  return server;
}

async function render(ui: ReactNode, server: FakeServer, messenger: Messenger): Promise<void> {
  await renderWithApp(
    <InstancesProvider messenger={messenger} createApi={createMessagingApi} fetch={server.fetch}>
      {ui}
    </InstancesProvider>,
    fakeConnection(server, { user: ada, sessionToken: "token" }),
    fakeMessaging({ status: "ready", messenger }),
  );
}

async function adaMessenger(): Promise<Messenger> {
  return readyMessenger(new FakeInstance(), ada, "ada-laptop");
}

/** The domains of the instances opened so far. */
function Opened(): ReactNode {
  const { instances } = useInstances();
  return <Text testID="opened">{instances.map((each) => each.domain).join(",")}</Text>;
}

describe("DMs on other instances", () => {
  it("are listed under their instance and open in its scope", async () => {
    await render(<Conversations />, federatedServer(), await adaMessenger());
    expect(await screen.findByText(`On ${isolate("other.example")}`)).toBeOnTheScreen();
    await fireEvent.press(screen.getByText(isolate("Grace")));
    expect(router.push).toHaveBeenCalledWith({
      pathname: "/conversation/[id]",
      params: { id: theirDm.id, instance: "other.example" },
    });
  });

  it("open the instance when someone there starts one", async () => {
    const sockets = fakeSockets();
    const server = federatedServer([]);
    await render(<Opened />, server, await adaMessenger());
    expect(screen.getByTestId("opened")).toHaveTextContent("");
    await act(() => {
      // Another instance's frame, and a malformed one, open nothing.
      nth(sockets, 0).receive({
        type: "federated_event",
        seq: 1,
        data: { domain: "far.example", type: "instances_update", data: { domain: "far.example" } },
      });
      nth(sockets, 0).receive({ type: "instances_update", seq: 2, data: { domain: 7 } });
      nth(sockets, 0).receive({ type: "instances_update", seq: 3, data: { domain: "other.example" } });
    });
    await waitFor(() => {
      expect(screen.getByTestId("opened")).toHaveTextContent("other.example");
    });
    expect(server.requests.some((request) => request.path.startsWith("/federated/far.example"))).toBe(false);
  });
});

describe("an existing DM on the other user's instance", () => {
  /** other.example as opened through the home instance's relay. */
  function other(server: FakeServer): RemoteInstance[] {
    const client = relayedClient(
      { address: "https://chat.example.com", token: () => "token", fetch: server.fetch },
      "other.example",
    );
    return [{ domain: "other.example", client, user: adaThere } as RemoteInstance];
  }

  it("is found by the other user's address there", async () => {
    const instances = other(federatedServer());
    await expect(
      existingDirectMessage(instances, "grace@other.example", "chat.example.com"),
    ).resolves.toEqual({
      id: theirDm.id,
      instance: "other.example",
    });
    expect(addressOf("grace", "other.example")).toBe(addressOf("grace@other.example", "chat.example.com"));
  });

  it("is not found for someone else, or when the instance does not answer", async () => {
    const server = federatedServer();
    const instances = other(server);
    await expect(
      existingDirectMessage(instances, "alan@other.example", "chat.example.com"),
    ).resolves.toBeUndefined();
    // The user's own account there is in every DM, and is not the other person.
    await expect(existingDirectMessage(instances, "ada", "chat.example.com")).resolves.toBeUndefined();
    server.answer(`GET ${relay}/conversations`, { status: 502, body: { code: "home_unreachable" } });
    await expect(
      existingDirectMessage(instances, "grace@other.example", "chat.example.com"),
    ).resolves.toBeUndefined();
  });
});

describe("messaging a friend on another instance", () => {
  it("opens the DM their instance hosts rather than a new one", async () => {
    const server = federatedServer();
    const friend = { id: "id-grace", username: "grace@other.example", displayName: "Grace" };
    server.answer("GET /api/v1/friends", {
      status: 200,
      body: { friends: [{ user: friend, since: "2026-12-20T12:00:00Z" }], incoming: [], outgoing: [] },
    });
    await render(<FriendsScreen />, server, await adaMessenger());
    await waitFor(() => {
      expect(server.requests.some((request) => request.path === `${relay}/users/me`)).toBe(true);
    });
    await fireEvent.press(await screen.findByTestId("message-grace@other.example"));
    await waitFor(() => {
      expect(router.push).toHaveBeenCalledWith({
        pathname: "/conversation/[id]",
        params: { id: theirDm.id, instance: "other.example" },
      });
    });
    expect(server.requests.some((request) => request.path === "/api/v1/conversations/dms")).toBe(false);
  });

  it("starts one at home when their instance hosts none", async () => {
    const server = federatedServer();
    server.answer(`GET ${relay}/conversations`, { status: 200, body: [] });
    const friend = { id: "id-grace", username: "grace@other.example", displayName: "Grace" };
    server.answer("GET /api/v1/friends", {
      status: 200,
      body: { friends: [{ user: friend, since: "2026-12-20T12:00:00Z" }], incoming: [], outgoing: [] },
    });
    server.answer("POST /api/v1/conversations/dms", { status: 201, body: { ...theirDm, id: "home-dm" } });
    await render(<FriendsScreen />, server, await adaMessenger());
    await fireEvent.press(await screen.findByTestId("message-grace@other.example"));
    await waitFor(() => {
      expect(router.push).toHaveBeenCalledWith({ pathname: "/conversation/[id]", params: { id: "home-dm" } });
    });
  });
});

describe("a DM's screen on another instance", () => {
  const params = globalThis as { mockSearchParams?: object };
  afterEach(() => {
    params.mockSearchParams = undefined;
  });

  it("uses the instance the route names", async () => {
    params.mockSearchParams = { id: theirDm.id, instance: "other.example" };
    const server = federatedServer();
    server.answer(`GET ${relay}/conversations/${theirDm.id}`, { status: 200, body: theirDm });
    await render(<ConversationScreen />, server, await adaMessenger());
    await waitFor(() => {
      expect(server.requests.some((request) => request.path === `${relay}/conversations/${theirDm.id}`)).toBe(
        true,
      );
    });
    expect(server.requests.some((request) => request.path === `/api/v1/conversations/${theirDm.id}`)).toBe(
      false,
    );
  });

  it("waits when that instance cannot be opened", async () => {
    params.mockSearchParams = { id: theirDm.id, instance: "far.example" };
    await render(<ConversationScreen />, federatedServer(), await adaMessenger());
    expect(await screen.findByText(/Opening the instance/)).toBeOnTheScreen();
  });
});
