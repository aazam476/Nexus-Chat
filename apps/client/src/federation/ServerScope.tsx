/**
 * Screens on any instance. Under a server's routes, or a DM's on another
 * instance, the connection and messaging are the hosting instance's when
 * it is not the home instance: its relayed client, the user's account
 * there (`name@home`) and its messenger. Every screen works unchanged that
 * way.
 */
import { useMemo, type ReactNode } from "react";

import { ConnectionContext, useConnection } from "../connection/ConnectionContext";
import type { Connection } from "../connection/useConnectionState";
import { MessagingContext, useMessaging } from "../messaging/MessagingContext";
import type { Messaging } from "../messaging/useMessagingState";
import { useInstances } from "./InstancesContext";
import type { RemoteInstance } from "./remoteInstance";
import { ScopeContext } from "./scope";

export { ScopeContext, useScopedInstance } from "./scope";

/** The connection as seen from another instance. */
export function scopedConnection(home: Connection, instance: RemoteInstance): Connection {
  return {
    ...home,
    client: instance.client,
    address: `https://${instance.domain}`,
    instance: { info: instance.info, setupRequired: false, domainFromEnvironment: true },
    user: instance.user,
  };
}

/** Props of {@link InstanceScope}. */
export interface InstanceScopeProps {
  /** The instance; undefined for the home instance. */
  domain: string | undefined;
  /** Shown while that instance is being opened. */
  fallback: ReactNode;
  children: ReactNode;
}

/** The screens inside, with the connection of the instance at `domain`. */
export function InstanceScope({ domain, fallback, children }: InstanceScopeProps): ReactNode {
  const home = useConnection();
  const messaging = useMessaging();
  const { instances } = useInstances();
  const instance = domain === undefined ? undefined : instances.find((each) => each.domain === domain);
  const connection = useMemo(
    () => (instance === undefined ? undefined : scopedConnection(home, instance)),
    [home, instance],
  );
  const scopedMessaging = useMemo<Messaging | undefined>(
    () =>
      instance === undefined ? undefined : { ...messaging, status: "ready", messenger: instance.messenger },
    [messaging, instance],
  );
  if (domain === undefined) {
    return children;
  }
  if (connection === undefined || scopedMessaging === undefined) {
    // Opening, or not open because it cannot be reached.
    return fallback;
  }
  return (
    <ScopeContext value={instance}>
      <ConnectionContext value={connection}>
        <MessagingContext value={scopedMessaging}>{children}</MessagingContext>
      </ConnectionContext>
    </ScopeContext>
  );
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
  const { loading, domainOf } = useInstances();
  const domain = domainOf(serverId);
  if (domain === undefined) {
    // Not known yet (still loading) is shown as waiting; unknown afterwards is the home instance's.
    return loading ? fallback : children;
  }
  return (
    <InstanceScope domain={domain} fallback={fallback}>
      {children}
    </InstanceScope>
  );
}
