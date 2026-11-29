import { fireEvent, screen, waitFor } from "@testing-library/react-native";
import * as Notifications from "expo-notifications";

import Admin from "../../app/admin";
import NotificationsScreen from "../../app/notifications";
import { relaySecretKey } from "../platform/pushDevice";
import { NotificationSettings } from "../screens/home/NotificationSettings";
import { fakeServer, type FakeServer } from "../testing/fakeServer";
import { ada, fakeConnection, renderWithApp } from "../testing/renderWithApp";

jest.mock("expo-notifications", () => ({
  requestPermissionsAsync: jest.fn(),
  getDevicePushTokenAsync: jest.fn(),
}));
jest.mock("expo-constants", () => ({
  __esModule: true,
  default: {
    expoConfig: { ios: { bundleIdentifier: "org.nexuschat.app" }, android: { package: "org.nexuschat.app" } },
  },
}));

const permissions = jest.mocked(Notifications.requestPermissionsAsync);
const token = jest.mocked(Notifications.getDevicePushTokenAsync);
const requestsTo = (server: FakeServer, method: string, path: string) =>
  server.requests.filter((request) => request.method === method && request.path === path);
const config = {
  mode: "official",
  relayUrl: "https://relay.example",
  instancePushKey: "KEY",
  vapidPublicKey: "VAPID",
};

async function open(ui: React.ReactElement, answers: (server: FakeServer) => void, user = ada) {
  const server = fakeServer();
  answers(server);
  const connection = await renderWithApp(ui, fakeConnection(server, { user }));
  return { server, connection };
}

describe("notification settings", () => {
  let relay: jest.SpiedFunction<typeof fetch>;
  beforeEach(() => {
    relay = jest
      .spyOn(globalThis, "fetch")
      .mockResolvedValue(
        new Response(JSON.stringify({ handle: "h_phone", secret: "s_phone" }), { status: 201 }),
      );
    permissions.mockResolvedValue({ granted: true } as Notifications.NotificationPermissionsStatus);
    token.mockResolvedValue({ type: "ios", data: "apns-token" });
  });
  afterEach(() => {
    relay.mockRestore();
  });

  it("change do not disturb and previews", async () => {
    const { server } = await open(<NotificationSettings />, (fake) => {
      fake.answer("GET /api/v1/notifications/preferences", {
        status: 200,
        body: { dnd: false, showPreview: true },
      });
      fake.answer("PUT /api/v1/notifications/preferences", { status: 204 });
    });
    await fireEvent.press(await screen.findByTestId("notifications-dnd-0"));
    await waitFor(() => {
      expect(requestsTo(server, "PUT", "/api/v1/notifications/preferences")[0]?.body).toEqual({
        dnd: true,
        showPreview: true,
      });
    });
    await fireEvent.press(screen.getByTestId("notifications-preview-1"));
    await waitFor(() => {
      expect(requestsTo(server, "PUT", "/api/v1/notifications/preferences")[1]?.body).toEqual({
        dnd: false,
        showPreview: false,
      });
    });
  });

  it("turn on notifications through the relay, giving the instance only the handle", async () => {
    const { server, connection } = await open(<NotificationSettings />, (fake) => {
      fake.answer("GET /api/v1/push/config", { status: 200, body: config });
      fake.answer("PUT /api/v1/push/registration", { status: 204 });
      fake.answer("DELETE /api/v1/push/registration", { status: 204 });
    });
    expect(await screen.findByText("Notifications are off for this device.")).toBeOnTheScreen();
    await fireEvent.press(screen.getByTestId("device-notifications"));
    expect(await screen.findByText("Notifications are on for this device.")).toBeOnTheScreen();

    expect(relay).toHaveBeenCalledWith(
      "https://relay.example/v1/handles",
      expect.objectContaining({ method: "POST" }),
    );
    const init = relay.mock.calls[0]?.[1];
    const sent = JSON.parse(typeof init?.body === "string" ? init.body : "{}") as Record<string, string>;
    expect(sent).toEqual({
      platform: "apns",
      push_token: "apns-token",
      instance_public_key: "KEY",
      app_id: "org.nexuschat.app",
    });
    expect(requestsTo(server, "PUT", "/api/v1/push/registration")[0]?.body).toEqual({
      kind: "relay",
      handle: "h_phone",
    });
    expect(await connection.storage.get(relaySecretKey)).toBe("s_phone");

    await fireEvent.press(screen.getByTestId("device-notifications"));
    expect(await screen.findByText("Notifications are off for this device.")).toBeOnTheScreen();
    expect(requestsTo(server, "DELETE", "/api/v1/push/registration")).toHaveLength(1);
    expect(await connection.storage.get(relaySecretKey)).toBeUndefined();
  });

  it.each([
    ["the user says no", "denied", config, /^Notifications are blocked/],
    ["there is no relay", "", { ...config, relayUrl: undefined }, /^The instance's admin has not set up/],
    ["the relay refuses", "relay", config, /could not be turned on/],
    ["there is no device token", "token", config, /could not be turned on/],
  ])("explain why notifications could not be turned on when %s", async (_, failure, answer, message) => {
    if (failure === "denied") {
      permissions.mockResolvedValue({ granted: false } as Notifications.NotificationPermissionsStatus);
    } else if (failure === "relay") {
      relay.mockResolvedValue(new Response("{}", { status: 403 }));
    } else if (failure === "token") {
      token.mockRejectedValue(new Error("no FCM"));
    }
    await open(<NotificationSettings />, (fake) => {
      fake.answer("GET /api/v1/push/config", { status: 200, body: answer });
    });
    await fireEvent.press(await screen.findByTestId("device-notifications"));
    expect(await screen.findByText(message)).toBeOnTheScreen();
  });
});

describe("notifications for one conversation, server, channel or thread", () => {
  afterEach(() => {
    (globalThis as { mockSearchParams?: object }).mockSearchParams = undefined;
  });

  it("choose the level and mute for a while", async () => {
    (globalThis as { mockSearchParams?: object }).mockSearchParams = { kind: "server", id: "server-1" };
    const { server } = await open(<NotificationsScreen />, (fake) => {
      fake.answer("GET /api/v1/notifications/scopes", { status: 200, body: { scopes: [] } });
      fake.answer("PUT /api/v1/notifications/scopes/server/server-1", { status: 204 });
      fake.answer("DELETE /api/v1/notifications/scopes/server/server-1", { status: 204 });
    });
    expect(await screen.findByText("Notifications for this server")).toBeOnTheScreen();
    await fireEvent.press(await screen.findByTestId("notification-level-2"));
    await waitFor(() => {
      expect(requestsTo(server, "PUT", "/api/v1/notifications/scopes/server/server-1")[0]?.body).toEqual({
        level: "nothing",
      });
    });

    server.answer("GET /api/v1/notifications/scopes", {
      status: 200,
      body: {
        scopes: [{ kind: "server", scopeId: "server-1", level: "all", mutedUntil: "2999-01-01T00:00:00Z" }],
      },
    });
    await fireEvent.press(screen.getByTestId("notification-mute-2"));
    await waitFor(() => {
      const body = requestsTo(server, "PUT", "/api/v1/notifications/scopes/server/server-1")[1]?.body as {
        mutedUntil?: string;
      };
      expect(Date.parse(body.mutedUntil ?? "") - Date.now()).toBeGreaterThan(7 * 3_600_000);
    });
    expect(await screen.findByText(/^Muted until/)).toBeOnTheScreen();
    await fireEvent.press(screen.getByTestId("notification-mute-0"));
    await waitFor(() => {
      expect(requestsTo(server, "DELETE", "/api/v1/notifications/scopes/server/server-1")).toHaveLength(1);
    });
  });

  it("say when the link was wrong", async () => {
    (globalThis as { mockSearchParams?: object }).mockSearchParams = { kind: "planet", id: "x" };
    await open(<NotificationsScreen />, () => undefined);
    expect(await screen.findByText("These notification settings could not be found.")).toBeOnTheScreen();
  });
});

describe("the admin's push settings", () => {
  it("show the relay's answer and change the mode", async () => {
    const { server } = await open(
      <Admin />,
      (fake) => {
        fake.answer("GET /api/v1/admin/push", {
          status: 200,
          body: {
            mode: "official",
            relay: { state: "blocked", reason: "Sent spam", url: "https://relay.example" },
          },
        });
        fake.answer("PUT /api/v1/admin/push", { status: 204 });
      },
      { ...ada, isInstanceAdmin: true },
    );
    expect(
      await screen.findByText("The push relay's operator blocked this instance: Sent spam"),
    ).toBeOnTheScreen();
    await fireEvent.press(screen.getByTestId("push-mode-1"));
    await waitFor(() => {
      expect(requestsTo(server, "PUT", "/api/v1/admin/push")[0]?.body).toEqual({ mode: "self_hosted" });
    });
  });
});
