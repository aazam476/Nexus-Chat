/**
 * Notifications on phones (iOS and Android store apps): the device's APNs
 * or FCM token goes to the push relay, which returns a handle bound to this
 * instance; only the handle goes to the instance (docs/push-notifications.md
 * §2.2). The instance never sees the token.
 */
import { setPushRegistration } from "@nexus-chat/api-client";
import Constants from "expo-constants";
import * as Notifications from "expo-notifications";
import { Platform } from "react-native";

import type { EnableOutcome, PushSetup } from "../notifications/types";

/** Where the relay handle's secret is kept, to rotate or delete it later. */
export const relaySecretKey = "nexus.push.relaySecret";

/** Phones can always ask; the answer may still be no. */
export function pushSupported(): boolean {
  return true;
}

/** The app's identifier as the relay knows it: the bundle ID or package name. */
function appId(): string | undefined {
  const config = Constants.expoConfig;
  return Platform.OS === "ios" ? config?.ios?.bundleIdentifier : config?.android?.package;
}

/** Asks for permission, gets the device token, and registers it through the relay. */
export async function subscribeDevice(setup: PushSetup): Promise<EnableOutcome> {
  const relayUrl = setup.config.relayUrl;
  const app = appId();
  if (relayUrl === undefined || app === undefined || setup.config.mode !== "official") {
    return "unavailable";
  }
  const permission = await Notifications.requestPermissionsAsync();
  if (!permission.granted) {
    return "denied";
  }
  try {
    const token = await Notifications.getDevicePushTokenAsync();
    const created = await createHandle(relayUrl, {
      platform: Platform.OS === "ios" ? "apns" : "fcm",
      push_token: String(token.data),
      instance_public_key: setup.config.instancePushKey,
      app_id: app,
    });
    if (created === undefined) {
      return "failed";
    }
    await setup.storage.set(relaySecretKey, created.secret);
    const saved = await setPushRegistration({
      client: setup.client,
      body: { kind: "relay", handle: created.handle },
    });
    return saved.response?.ok === true ? "enabled" : "failed";
  } catch {
    return "failed";
  }
}

/** Asks the relay for a handle; undefined when it says no. */
async function createHandle(
  relayUrl: string,
  body: Record<string, string>,
): Promise<{ handle: string; secret: string } | undefined> {
  const response = await fetch(`${relayUrl}/v1/handles`, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
  });
  if (response.status !== 201) {
    return undefined;
  }
  return (await response.json()) as { handle: string; secret: string };
}

/**
 * Forgets the handle's secret. The instance deletes the handle at the relay
 * itself when the registration goes away.
 */
export async function unsubscribeDevice(setup: Pick<PushSetup, "storage">): Promise<void> {
  await setup.storage.remove(relaySecretKey);
}
