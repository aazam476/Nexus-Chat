/**
 * Which other instance the current screens are about, for any code that
 * needs to know without the scope's own dependencies.
 */
import { router } from "expo-router";
import { createContext, use } from "react";

import type { RemoteInstance } from "./remoteInstance";

/**
 * The other instance the screens inside are about; undefined for the home
 * instance. Tests provide a value directly.
 */
export const ScopeContext = createContext<RemoteInstance | undefined>(undefined);

/** The other instance the current screen is about, if any. */
export function useScopedInstance(): RemoteInstance | undefined {
  return use(ScopeContext);
}

/** The route parameter naming the current instance: none for the home instance. */
export function instanceParam(instance: RemoteInstance | undefined): { instance?: string } {
  return instance === undefined ? {} : { instance: instance.domain };
}

/** Opens a DM's (or group DM's settings) screen on the current instance. */
export function useOpenHere(): (pathname: "/conversation/[id]" | "/group/[id]", id: string) => void {
  const scoped = useScopedInstance();
  return (pathname, id) => {
    router.push({ pathname, params: { id, ...instanceParam(scoped) } });
  };
}
