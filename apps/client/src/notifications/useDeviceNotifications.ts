/**
 * Whether this device gets notifications, and turning that on and off.
 * The instance keeps the registration; this device only remembers that it
 * made one, so the screen can say so after a restart.
 */
import { deletePushRegistration, getPushConfig, type Client } from "@nexus-chat/api-client";
import { useCallback, useEffect, useState } from "react";

import { useConnection } from "../connection/ConnectionContext";
import { pushSupported, subscribeDevice, unsubscribeDevice } from "../platform/pushDevice";
import type { SecureStorage } from "../storage/storage";
import type { EnableOutcome } from "./types";

const enabledKey = "nexus.push.enabled";

/** This device's notifications, as a screen shows them. */
export interface DeviceNotifications {
  /** undefined while loading. */
  enabled: boolean | undefined;
  supported: boolean;
  busy: boolean;
  /** How the last attempt to turn them on ended, when it did not work. */
  problem: Exclude<EnableOutcome, "enabled"> | undefined;
  enable: () => void;
  disable: () => void;
}

/** Subscribes this device and remembers that it did. */
async function turnOn(client: Client, storage: SecureStorage): Promise<EnableOutcome> {
  const config = (await getPushConfig({ client })).data;
  const outcome = config === undefined ? "failed" : await subscribeDevice({ client, config, storage });
  if (outcome === "enabled") {
    await storage.set(enabledKey, "true");
  }
  return outcome;
}

/** Removes this device's registration; the instance tells the relay. */
async function turnOff(client: Client, storage: SecureStorage): Promise<void> {
  await deletePushRegistration({ client });
  await unsubscribeDevice({ storage });
  await storage.remove(enabledKey);
}

/** Whether this device remembers turning notifications on; undefined while reading. */
function useStoredFlag(storage: SecureStorage): [boolean | undefined, (enabled: boolean) => void] {
  const [enabled, setEnabled] = useState<boolean>();
  useEffect(() => {
    let current = true;
    void storage.get(enabledKey).then((stored) => {
      if (current) {
        setEnabled(stored === "true");
      }
    });
    return () => {
      current = false;
    };
  }, [storage]);
  return [enabled, setEnabled];
}

/** Turns notifications on this device on and off. */
export function useDeviceNotifications(): DeviceNotifications {
  const { client, storage } = useConnection();
  const [enabled, setEnabled] = useStoredFlag(storage);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState<DeviceNotifications["problem"]>();
  const enable = useCallback(() => {
    if (client === undefined) {
      return;
    }
    setBusy(true);
    setProblem(undefined);
    void turnOn(client, storage)
      .then((outcome) => {
        if (outcome === "enabled") {
          setEnabled(true);
        } else {
          setProblem(outcome);
        }
      })
      .finally(() => {
        setBusy(false);
      });
  }, [client, storage, setEnabled]);
  const disable = useCallback(() => {
    if (client === undefined) {
      return;
    }
    setBusy(true);
    void turnOff(client, storage)
      .then(() => {
        setEnabled(false);
      })
      .finally(() => {
        setBusy(false);
      });
  }, [client, storage, setEnabled]);
  return { enabled, supported: pushSupported(), busy, problem, enable, disable };
}
