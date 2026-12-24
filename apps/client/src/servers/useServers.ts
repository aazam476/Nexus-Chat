/**
 * The user's servers for the screens. Each server is loaded with its
 * members, and the groups of its channels' audiences are opened on this
 * device in the background, so a channel can be read and written as soon
 * as it is shown. Everything reloads when the gateway says the server
 * changed (`server_update`), which is also when this user may have gained
 * or lost a channel.
 */
import {
  getServer,
  listServerMembers,
  listServers,
  type Client,
  type Server,
  type ServerDetails,
  type ServerMember,
} from "@nexus-chat/api-client";
import { useCallback, useEffect, useState } from "react";

import { useConnection } from "../connection/ConnectionContext";
import type { Audience } from "../messaging/engine/channels";
import { messengerOf, useMessaging } from "../messaging/MessagingContext";
import type { Messenger } from "../messaging/messenger";
import { useGatewayEvents } from "../realtime/GatewayContext";
import { useInstances } from "../federation/InstancesContext";
import { audiencesOf } from "./audiences";

/** One server as this user sees it, with its members and audiences. */
export interface LoadedServer {
  details: ServerDetails;
  members: ServerMember[];
  audiences: Audience[];
}

/** The server a gateway event names, if it is a server_update. */
function changedServer(event: { type: string; data: unknown }): string | undefined {
  if (event.type !== "server_update") {
    return undefined;
  }
  const serverId = (event.data as { serverId?: unknown } | null)?.serverId;
  return typeof serverId === "string" ? serverId : undefined;
}

/** Loads a server, or undefined when the user is not (or no longer) in it. */
export async function loadServer(client: Client, serverId: string): Promise<LoadedServer | undefined> {
  const [details, members] = await Promise.all([
    getServer({ client, path: { serverId } }),
    listServerMembers({ client, path: { serverId } }),
  ]);
  if (details.data === undefined || members.data === undefined) {
    return undefined;
  }
  return { details: details.data, members: members.data, audiences: audiencesOf(details.data, members.data) };
}

/** Opens every audience of the server on this device, in the background. */
export function openAudiences(messenger: Messenger, server: LoadedServer): void {
  const people = server.members.map((member) => member.user);
  for (const audience of server.audiences) {
    messenger.openAudience(audience, people).catch(() => undefined);
  }
}

/** A server in the user's list; `domain` names the instance it is on, if it is another one. */
export type ListedServer = Server & { domain?: string };

/** Where a list of servers comes from: an instance's client and messenger. */
interface Source {
  client: Client;
  messenger: Messenger;
  domain?: string;
}

/** Lists one instance's servers and opens their audiences; undefined when it cannot. */
async function listFrom(source: Source): Promise<ListedServer[] | undefined> {
  const result = await listServers({ client: source.client });
  if (result.data === undefined) {
    return undefined;
  }
  const domain = source.domain;
  void (async () => {
    for (const server of result.data) {
      // Opening a group is harmless even if the screen has gone meanwhile.
      const loaded = await loadServer(source.client, server.id);
      if (loaded !== undefined) {
        openAudiences(source.messenger, loaded);
      }
    }
  })().catch(() => undefined);
  return domain === undefined ? result.data : result.data.map((server) => ({ ...server, domain }));
}

/** Records which instance each listed server of another instance is on. */
function noteAll(
  lists: (ListedServer[] | undefined)[],
  noteServers: (domain: string, ids: string[]) => void,
): void {
  for (const server of lists.flat()) {
    if (server?.domain !== undefined) {
      noteServers(server.domain, [server.id]);
    }
  }
}

/** The servers the user is in, on every instance, or undefined while the home instance's load. */
export function useServers(): { servers: ListedServer[] | undefined; reload: () => void } {
  const { client } = useConnection();
  const messenger = messengerOf(useMessaging());
  const { instances, noteServers } = useInstances();
  const [servers, setServers] = useState<ListedServer[]>();
  const [version, setVersion] = useState(0);
  const reload = useCallback(() => {
    setVersion((count) => count + 1);
  }, []);
  useGatewayEvents((event) => {
    if (changedServer(event) !== undefined) {
      reload();
    }
  });
  useEffect(() => {
    if (client === undefined || messenger === undefined) {
      return;
    }
    let current = true;
    const sources: Source[] = [{ client, messenger }, ...instances];
    void Promise.all(sources.map((source) => listFrom(source).catch(() => undefined))).then((lists) => {
      const [home, ...others] = lists;
      if (current && home !== undefined) {
        noteAll(others, noteServers);
        setServers([...home, ...others.flatMap((list) => list ?? [])]);
      }
    });
    return () => {
      current = false;
    };
  }, [client, messenger, instances, noteServers, version]);
  return { servers, reload };
}

/** One server for its screens: loaded, kept up to date, or gone (null) once the user leaves it. */
export function useServer(serverId: string): { server: LoadedServer | null | undefined; reload: () => void } {
  const { client } = useConnection();
  const messenger = messengerOf(useMessaging());
  const [server, setServer] = useState<LoadedServer | null>();
  const [version, setVersion] = useState(0);
  const reload = useCallback(() => {
    setVersion((count) => count + 1);
  }, []);
  useGatewayEvents((event) => {
    if (changedServer(event) === serverId) {
      reload();
    }
  });
  useEffect(() => {
    if (client === undefined) {
      return;
    }
    let current = true;
    void loadServer(client, serverId).then((loaded) => {
      if (current) {
        setServer(loaded ?? null);
        if (loaded !== undefined && messenger !== undefined) {
          openAudiences(messenger, loaded);
        }
      }
    });
    return () => {
      current = false;
    };
  }, [client, messenger, serverId, version]);
  return { server, reload };
}
