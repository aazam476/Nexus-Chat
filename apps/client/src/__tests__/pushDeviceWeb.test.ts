import { fromBase64Url, toBase64Url } from "../notifications/types";
import { pushSupported, subscribeDevice, unsubscribeDevice, workerPath } from "../platform/pushDevice.web";
import { createMemoryStorage } from "../storage/storage";
import { fakeServer } from "../testing/fakeServer";

const config = { mode: "official" as const, instancePushKey: "KEY", vapidPublicKey: "BAEC" };

interface Browser {
  permission: NotificationPermission;
  subscribe: jest.Mock;
  unsubscribe: jest.Mock;
  register: jest.Mock;
}

/** A browser with service workers and the Push API. */
function browser(permission: NotificationPermission = "granted"): Browser {
  const unsubscribe = jest.fn().mockResolvedValue(true);
  const subscription = {
    endpoint: "https://push.example/sub",
    getKey: (name: string) => new Uint8Array(name === "p256dh" ? [4, 1, 2] : [9, 9]).buffer,
    unsubscribe,
  };
  const subscribe = jest.fn().mockResolvedValue(subscription);
  const registration = {
    pushManager: { subscribe, getSubscription: jest.fn().mockResolvedValue(subscription) },
  };
  const register = jest.fn().mockResolvedValue(registration);
  Object.assign(globalThis, {
    PushManager: function PushManager() {
      return undefined;
    },
    Notification: { requestPermission: jest.fn().mockResolvedValue(permission) },
  });
  Object.defineProperty(globalThis.navigator, "serviceWorker", {
    configurable: true,
    value: {
      register,
      ready: Promise.resolve(registration),
      getRegistration: jest.fn().mockResolvedValue(registration),
    },
  });
  return { permission, subscribe, unsubscribe, register };
}

afterEach(() => {
  delete (globalThis as { PushManager?: unknown }).PushManager;
  delete (globalThis as { Notification?: unknown }).Notification;
  delete (globalThis as { nexusDesktop?: unknown }).nexusDesktop;
  Reflect.deleteProperty(globalThis.navigator, "serviceWorker");
});

describe("Web Push in the browser", () => {
  it("subscribes with the instance's VAPID key and gives the subscription to the instance", async () => {
    const fake = browser();
    const server = fakeServer();
    server.answer("PUT /api/v1/push/registration", { status: 204 });

    const outcome = await subscribeDevice({ client: server.client, config, storage: createMemoryStorage() });

    expect(outcome).toBe("enabled");
    expect(fake.register).toHaveBeenCalledWith(workerPath);
    expect(fake.subscribe).toHaveBeenCalledWith({
      userVisibleOnly: true,
      applicationServerKey: new Uint8Array([4, 1, 2]),
    });
    expect(server.requests.at(-1)?.body).toEqual({
      kind: "webpush",
      endpoint: "https://push.example/sub",
      p256dh: "BAEC",
      auth: "CQk",
    });

    await unsubscribeDevice();
    expect(fake.unsubscribe).toHaveBeenCalled();
  });

  it("says what stopped it", async () => {
    const server = fakeServer();
    expect(await subscribeDevice({ client: server.client, config, storage: createMemoryStorage() })).toBe(
      "unsupported",
    );
    await unsubscribeDevice();

    browser("denied");
    expect(await subscribeDevice({ client: server.client, config, storage: createMemoryStorage() })).toBe(
      "denied",
    );
    expect(
      await subscribeDevice({
        client: server.client,
        config: { ...config, mode: "off" },
        storage: createMemoryStorage(),
      }),
    ).toBe("unavailable");

    browser();
    server.answer("PUT /api/v1/push/registration", {
      status: 409,
      body: { code: "push_unavailable", message: "off" },
    });
    expect(await subscribeDevice({ client: server.client, config, storage: createMemoryStorage() })).toBe(
      "failed",
    );

    const fake = browser();
    fake.subscribe.mockRejectedValue(new Error("no push service"));
    expect(await subscribeDevice({ client: server.client, config, storage: createMemoryStorage() })).toBe(
      "failed",
    );
  });

  it("refuses a subscription without keys", async () => {
    const fake = browser();
    fake.subscribe.mockResolvedValue({ endpoint: "https://push.example/sub", getKey: () => null });
    const server = fakeServer();
    expect(await subscribeDevice({ client: server.client, config, storage: createMemoryStorage() })).toBe(
      "failed",
    );
  });

  it("is not offered in the desktop app, which has no Push API", () => {
    browser();
    expect(pushSupported()).toBe(true);
    (globalThis as { nexusDesktop?: unknown }).nexusDesktop = {};
    expect(pushSupported()).toBe(false);
  });
});

describe("base64url", () => {
  it("round-trips without padding", () => {
    const bytes = new Uint8Array([0xfb, 0xff, 0x00, 0x10]);
    expect(toBase64Url(bytes.buffer)).toBe("-_8AEA");
    expect(fromBase64Url("-_8AEA")).toEqual(bytes);
  });
});
