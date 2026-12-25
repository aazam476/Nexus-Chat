/**
 * The other instances this user has servers or DMs on (ADR 0019), for every
 * screen: each one's relayed client, the user's account there and its
 * messenger, and which instance each known server lives on. They are
 * listed by the home instance (`GET /api/v1/users/me/instances`) once
 * messaging is ready; joining a server elsewhere adds its instance, and
 * so does `instances_update`, when someone there starts a DM. The
 * gateway's `federated_event` frames carry a domain, and new MLS messages
 * for another instance's groups are applied by that instance's messenger.
 */
import { listMyInstances, type Client } from "@nexus-chat/api-client";
import { createContext, use, useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from "react";

import { useConnection } from "../connection/ConnectionContext";
import type { MessagingApi } from "../messaging/engine/api";
import type { Messenger } from "../messaging/messenger";
import { useGatewayEvents } from "../realtime/GatewayContext";
import { openInstance, type HomeParts, type RemoteInstance } from "./remoteInstance";

/** The instances and what can be done with them. */
export interface Instances {
  /** Whether the instances the home instance listed are still being opened. */
  loading: boolean;
  instances: RemoteInstance[];
  /** The instance a server is on; undefined for the home instance's (or an unknown) server. */
  domainOf: (serverId: string) => string | undefined;
  /** Opens an instance (once), or undefined when it cannot be used. */
  open: (domain: string) => Promise<RemoteInstance | undefined>;
  /** Records that these servers are on `domain`. */
  noteServers: (domain: string, serverIds: string[]) => void;
}

const nothing: Instances = {
  loading: false,
  instances: [],
  domainOf: () => undefined,
  open: () => Promise.resolve(undefined),
  noteServers: () => undefined,
};

/** The instances; tests provide a value directly. */
export const InstancesContext = createContext<Instances>(nothing);

/** The ID of the conversation or audience an event is about, if any. */
function conversationOf(data: unknown): string | undefined {
  const id = (data as { conversationId?: unknown } | null)?.conversationId;
  return typeof id === "string" ? id : undefined;
}

/** The domain an `instances_update` event names, if any. */
function domainIn(data: unknown): string | undefined {
  const domain = (data as { domain?: unknown } | null)?.domain;
  return typeof domain === "string" && domain !== "" ? domain : undefined;
}

interface Registry {
  home: Messenger | undefined;
  opened: Map<string, Promise<RemoteInstance | undefined>>;
}

interface Opened {
  home: Messenger | undefined;
  list: RemoteInstance[];
}

/** The opened instances of `home`, with `instance` added or replaced. */
function withInstance(current: Opened, home: Messenger, instance: RemoteInstance): Opened {
  const kept = current.home === home ? current.list.filter((each) => each.domain !== instance.domain) : [];
  return { home, list: [...kept, instance] };
}

/** Where each known server of another instance is, as state, so screens follow what is learnt. */
function useServerDomains(home: Messenger | undefined): {
  domainOf: (serverId: string) => string | undefined;
  noteServers: (domain: string, serverIds: string[]) => void;
} {
  const [known, setKnown] = useState<{ home: Messenger | undefined; map: ReadonlyMap<string, string> }>(
    () => ({
      home,
      map: new Map(),
    }),
  );
  const map = known.home === home ? known.map : undefined;
  const domainOf = useCallback((serverId: string) => map?.get(serverId), [map]);
  const noteServers = useCallback(
    (domain: string, serverIds: string[]) => {
      setKnown((current) => {
        const base = current.home === home ? current.map : new Map<string, string>();
        if (serverIds.every((id) => base.get(id) === domain)) {
          return current;
        }
        return { home, map: new Map([...base, ...serverIds.map((id): [string, string] => [id, domain])]) };
      });
    },
    [home],
  );
  return { domainOf, noteServers };
}

/** A ref that always holds the latest `value`, read when it is needed rather than at render. */
function useLatest<T>(value: T): { current: T } {
  const ref = useRef(value);
  useEffect(() => {
    ref.current = value;
  });
  return ref;
}

/** What opening an instance needs from the home connection, as it is when the instance is opened. */
function useHomeParts(
  home: Messenger | undefined,
  { createApi, fetch }: Pick<InstancesProviderProps, "createApi" | "fetch">,
): () => HomeParts | undefined {
  const { address, sessionToken, instance } = useConnection();
  const tokenRef = useLatest(sessionToken);
  const limitRef = useLatest(instance?.info.limits.attachmentMaxBytes);
  return useCallback(
    () =>
      home === undefined || address === undefined
        ? undefined
        : {
            address,
            token: () => tokenRef.current,
            messenger: home,
            createApi,
            attachmentMaxBytes: limitRef.current,
            ...(fetch === undefined ? {} : { fetch }),
          },
    [home, address, createApi, fetch, tokenRef, limitRef],
  );
}

/**
 * Opening instances, each once, and keeping the ready ones as state; a
 * fresh registry for each home messenger (another user, or a restart).
 */
function useRegistry(
  home: Messenger | undefined,
  props: Pick<InstancesProviderProps, "createApi" | "fetch">,
): {
  instances: RemoteInstance[];
  open: (domain: string) => Promise<RemoteInstance | undefined>;
} {
  const homeParts = useHomeParts(home, props);
  const registry = useMemo<Registry>(() => ({ home, opened: new Map() }), [home]);
  const [state, setState] = useState<Opened>({ home, list: [] });
  const instances = useMemo(() => (state.home === home ? state.list : []), [state, home]);
  const open = useCallback(
    (domain: string): Promise<RemoteInstance | undefined> => {
      const { opened } = registry;
      const known = opened.get(domain);
      const parts = homeParts();
      if (known !== undefined || parts === undefined) {
        return known ?? Promise.resolve(undefined);
      }
      const opening = openInstance(parts, domain)
        .catch(() => undefined)
        .then((instance) => {
          if (instance === undefined) {
            opened.delete(domain); // try again next time
          } else {
            setState((current) => withInstance(current, parts.messenger, instance));
          }
          return instance;
        });
      opened.set(domain, opening);
      return opening;
    },
    [registry, homeParts],
  );
  return { instances, open };
}

/** Props of {@link InstancesProvider}. */
export interface InstancesProviderProps {
  /** The home messenger, which the other instances' messengers share keys with. */
  messenger: Messenger | undefined;
  createApi: (client: Client) => MessagingApi;
  /** The fetch for other instances' clients; the platform's by default (tests pass a fake). */
  fetch?: typeof fetch;
  children: ReactNode;
}

/** Opens the user's other instances and follows their events. */
export function InstancesProvider({
  messenger,
  createApi,
  fetch,
  children,
}: InstancesProviderProps): ReactNode {
  const { domainOf, noteServers } = useServerDomains(messenger);
  const { instances, open } = useRegistry(messenger, {
    createApi,
    ...(fetch === undefined ? {} : { fetch }),
  });
  const loading = useListedInstances(messenger, open);
  useGatewayEvents((event) => {
    const added =
      event.type === "instances_update" && event.domain === undefined ? domainIn(event.data) : undefined;
    if (added !== undefined) {
      void open(added);
    }
    const conversationId = conversationOf(event.data);
    const instance = instances.find((each) => each.domain === event.domain);
    if (event.type === "mls_messages" && instance !== undefined && conversationId !== undefined) {
      instance.messenger.sync(conversationId).catch(() => undefined);
    }
  });
  const value = useMemo<Instances>(
    () => ({ loading: loading && messenger !== undefined, instances, domainOf, open, noteServers }),
    [loading, messenger, instances, domainOf, open, noteServers],
  );
  return <InstancesContext value={value}>{children}</InstancesContext>;
}

/** Opens the instances the home instance lists; true until they are open. */
function useListedInstances(
  messenger: Messenger | undefined,
  open: (domain: string) => Promise<RemoteInstance | undefined>,
): boolean {
  const { client } = useConnection();
  const [loading, setLoading] = useState(true);
  useEffect(() => {
    if (client === undefined || messenger === undefined) {
      return;
    }
    let current = true;
    void listMyInstances({ client })
      .then((answer) => Promise.all((answer.data?.domains ?? []).map(open)))
      .catch(() => undefined)
      .finally(() => {
        if (current) {
          setLoading(false);
        }
      });
    return () => {
      current = false;
    };
  }, [client, messenger, open]);
  return loading;
}

/** The user's other instances. */
export function useInstances(): Instances {
  return use(InstancesContext);
}
