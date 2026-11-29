/**
 * What turning on notifications for this device needs and can end in
 * (docs/push-notifications.md §2.2, §6). Each platform has its own way of
 * getting a push address; see platform/pushDevice.ts and pushDevice.web.ts.
 */
import type { Client, PushConfig } from "@nexus-chat/api-client";

import type { SecureStorage } from "../storage/storage";

/** How turning on notifications ended. */
export type EnableOutcome =
  /** Notifications are on for this device. */
  | "enabled"
  /** The user said no to the system's permission prompt. */
  | "denied"
  /** This device cannot receive pushes (for example the desktop app). */
  | "unsupported"
  /** The instance offers no way this device can use (for example no relay). */
  | "unavailable"
  /** Something failed on the way; trying again may work. */
  | "failed";

/** What the platform code needs to set notifications up. */
export interface PushSetup {
  client: Client;
  config: PushConfig;
  storage: SecureStorage;
}

/** Turns unpadded base64url into bytes. */
export function fromBase64Url(text: string): Uint8Array<ArrayBuffer> {
  const standard = text.replace(/-/g, "+").replace(/_/g, "/");
  const binary = atob(standard + "=".repeat((4 - (standard.length % 4)) % 4));
  return Uint8Array.from(binary, (character) => character.charCodeAt(0));
}

/** Turns bytes into unpadded base64url. */
export function toBase64Url(bytes: ArrayBuffer): string {
  let binary = "";
  for (const byte of new Uint8Array(bytes)) {
    binary += String.fromCharCode(byte);
  }
  return btoa(binary).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");
}
