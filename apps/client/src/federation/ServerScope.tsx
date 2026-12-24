/**
 * Server screens on any instance. Under a server's routes, the connection
 * and messaging are the hosting instance's when the server is on another
 * instance: its relayed client, the user's account there (`name@home`)
 * and its messenger. Every server screen works unchanged that way.
 */
import { createContext, use, useMemo, type ReactNode } from "react";

import { ConnectionContext, useConnection } from "../connection/ConnectionContext";
import type { Connection } from "../connection/useConnectionState";
import { MessagingContext, useMessaging } from "../messaging/MessagingContext";
import type { Messaging } from "../messaging/useMessagingState";
import { useInstances } from "./InstancesContext";
import type { RemoteInstance } from "./remoteInstance";

/**
 * The other instance the screens inside are about; undefined for the home
 * instance. Tests provide a value directly.
 */
export const ScopeContext = createContext<RemoteInstance | undefined>(undefined);

/** The connection as seen from another instance's server. */
export function scopedConnection(home: Connection, instance: RemoteInstance): Connection {
  return {
    ...home,
    client: instance.client,
    address: `https://${instance.domain}`,
    instance: { info: instance.info, setupRequired: false, domainFromEnvironment: true },
    user: instance.user,
  };
}

/** Props of {@link ServerScope}. */
export interface ServerScopeProps {
  serverId: string;
  /** Shown while it is not yet known which instance the server is on. */
  fallback: ReactNode;
  children: ReactNode;
}

/** The screens of one server, with the connection of the instance it is on. */
export function ServerScope({ serverId, fallback, children }: ServerScopeProps): ReactNode {
  const home = useConnection();
  const messaging = useMessaging();
  const { loading, instances, domainOf } = useInstances();
  const domain = domainOf(serverId);
  const instance = instances.find((each) => each.domain === domain);
  const connection = useMemo(
    () => (instance === undefined ? undefined : scopedConnection(home, instance)),
    [home, instance],
  );
  const scopedMessaging = useMemo<Messaging | undefined>(
    () =>
      instance === undefined ? undefined : { ...messaging, status: "ready", messenger: instance.messenger },
    [messaging, instance],
  );
  if (connection === undefined || scopedMessaging === undefined) {
    // Not known yet (still loading) is shown as waiting; unknown afterwards is the home instance's.
    return loading && domain === undefined ? fallback : children;
  }
  return (
    <ScopeContext value={instance}>
      <ConnectionContext value={connection}>
        <MessagingContext value={scopedMessaging}>{children}</MessagingContext>
      </ConnectionContext>
    </ScopeContext>
  );
}

/** The other instance the current screen is about, if any. */
export function useScopedInstance(): RemoteInstance | undefined {
  return use(ScopeContext);
}
