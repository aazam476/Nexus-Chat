/**
 * Notifications in browsers: a Web Push subscription (RFC 8030) made with
 * the instance's VAPID key, so no relay is needed (docs/push-notifications.md
 * §6). The service worker in public/push-worker.js shows them. The desktop
 * app has no Push API; it notifies while it runs instead.
 */
import { setPushRegistration } from "@nexus-chat/api-client";

import { fromBase64Url, toBase64Url, type EnableOutcome, type PushSetup } from "../notifications/types";

/** The service worker that shows pushes. */
export const workerPath = "/push-worker.js";

/** Whether this browser has the Push API (the desktop app does not). */
export function pushSupported(): boolean {
  const desktop = (globalThis as { nexusDesktop?: unknown }).nexusDesktop !== undefined;
  return (
    !desktop &&
    typeof navigator !== "undefined" &&
    "serviceWorker" in navigator &&
    typeof globalThis.PushManager !== "undefined" &&
    typeof globalThis.Notification !== "undefined"
  );
}

/** Asks for permission, subscribes, and gives the subscription to the instance. */
export async function subscribeDevice(setup: PushSetup): Promise<EnableOutcome> {
  if (!pushSupported()) {
    return "unsupported";
  }
  if (setup.config.mode === "off") {
    return "unavailable";
  }
  if ((await Notification.requestPermission()) !== "granted") {
    return "denied";
  }
  try {
    await navigator.serviceWorker.register(workerPath);
    const registration = await navigator.serviceWorker.ready;
    const subscription = await registration.pushManager.subscribe({
      userVisibleOnly: true,
      applicationServerKey: fromBase64Url(setup.config.vapidPublicKey),
    });
    const p256dh = subscription.getKey("p256dh");
    const auth = subscription.getKey("auth");
    if (p256dh === null || auth === null) {
      return "failed";
    }
    const saved = await setPushRegistration({
      client: setup.client,
      body: {
        kind: "webpush",
        endpoint: subscription.endpoint,
        p256dh: toBase64Url(p256dh),
        auth: toBase64Url(auth),
      },
    });
    return saved.response?.ok === true ? "enabled" : "failed";
  } catch {
    return "failed";
  }
}

/** Ends the browser's subscription, so its push service drops it too. */
export async function unsubscribeDevice(): Promise<void> {
  if (!pushSupported()) {
    return;
  }
  const registration = await navigator.serviceWorker.getRegistration(workerPath);
  const subscription = await registration?.pushManager.getSubscription();
  await subscription?.unsubscribe();
}
