/**
 * The user's notification setting for one DM or group, server, channel or
 * thread (spec §4.10): all messages, mentions only or nothing, and an
 * optional mute for a while.
 */
import {
  listNotificationScopes,
  resetNotificationScope,
  setNotificationScope,
  type Client,
  type NotificationLevel,
  type NotificationScopeKind,
} from "@nexus-chat/api-client";
import { useCallback } from "react";

import { useConnection } from "../connection/ConnectionContext";
import { useLoaded } from "../hooks/useLoaded";

/** How long a mute lasts, in hours. */
export const muteHours = [1, 8, 24] as const;

/** One scope's setting, and changing it. */
export interface ScopeNotifications {
  /** undefined while loading. */
  level: NotificationLevel | undefined;
  mutedUntil: Date | undefined;
  setLevel: (level: NotificationLevel) => void;
  /** Mutes for some hours, or unmutes with 0. */
  mute: (hours: number) => void;
}

/** Reads one scope's setting; a mute that has run out is no mute. */
async function loadScope(
  client: Client,
  kind: NotificationScopeKind,
  scopeId: string,
): Promise<{ level: NotificationLevel; mutedUntil: Date | undefined } | undefined> {
  const scopes = (await listNotificationScopes({ client })).data?.scopes;
  if (scopes === undefined) {
    return undefined;
  }
  const scope = scopes.find((stored) => stored.kind === kind && stored.scopeId === scopeId);
  const until = scope?.mutedUntil === undefined ? undefined : new Date(scope.mutedUntil);
  return {
    level: scope?.level ?? "all",
    mutedUntil: until !== undefined && until.getTime() > Date.now() ? until : undefined,
  };
}

/** The setting for one scope. Nothing stored means all messages. */
export function useScopeNotifications(kind: NotificationScopeKind, scopeId: string): ScopeNotifications {
  const { client } = useConnection();
  const loaded = useLoaded(async (api) => loadScope(api, kind, scopeId), `${kind}:${scopeId}`);
  const level = loaded.value?.level;
  const mutedUntil = loaded.value?.mutedUntil;
  const save = useCallback(
    (next: NotificationLevel, muted: Date | undefined) => {
      if (client === undefined) {
        return;
      }
      const path = { kind, scopeId };
      const change =
        next === "all" && muted === undefined
          ? resetNotificationScope({ client, path })
          : setNotificationScope({ client, path, body: { level: next, mutedUntil: muted?.toISOString() } });
      void change.then(loaded.reload);
    },
    [client, kind, scopeId, loaded.reload],
  );
  return {
    level,
    mutedUntil,
    setLevel: (next) => {
      save(next, mutedUntil);
    },
    mute: (hours) => {
      save(level ?? "all", hours === 0 ? undefined : new Date(Date.now() + hours * 3_600_000));
    },
  };
}
