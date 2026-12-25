/**
 * Opening another instance for this device (ADR 0019): an API client that
 * reaches it through the home instance's relay (`/federated/{domain}`),
 * its public information, the user's account there, and a messenger for
 * its servers that shares this device's keys.
 */
import {
  createApiClient,
  getCurrentUser,
  getInstanceInfo,
  type Client,
  type CurrentUser,
  type InstanceInfo,
} from "@nexus-chat/api-client";

import type { MessagingApi } from "../messaging/engine/api";
import { fromBase64 } from "../messaging/engine/bytes";
import type { Messenger } from "../messaging/messenger";
import { remoteMessagingApi } from "./remoteApi";

/** Another instance as this device uses it. */
export interface RemoteInstance {
  domain: string;
  client: Client;
  info: InstanceInfo;
  /** The user's account on that instance (`name@home`). */
  user: CurrentUser;
  messenger: Messenger;
}

/** What opening an instance needs from the home connection. */
export interface HomeParts {
  address: string;
  token: () => string | undefined;
  messenger: Messenger;
  createApi: (client: Client) => MessagingApi;
  /** The home instance's attachment limit, in plaintext bytes, once it is known. */
  attachmentMaxBytes?: number | undefined;
  /** The fetch to use; the platform's by default (tests pass a fake). */
  fetch?: typeof fetch;
}

/**
 * The client for `domain`, through the home instance at `address`. The
 * relay serves only signed-in devices, so every request carries the
 * session, even one the other instance answers to anyone.
 */
export function relayedClient(home: Pick<HomeParts, "address" | "token" | "fetch">, domain: string): Client {
  const baseUrl = `${home.address.replace(/\/+$/, "")}/federated/${domain}`;
  const send = home.fetch ?? ((request: Request) => globalThis.fetch(request));
  const fetch = (input: RequestInfo | URL, init?: RequestInit): Promise<Response> => {
    const request = new Request(input, init);
    const token = home.token();
    if (token !== undefined) {
      request.headers.set("Authorization", `Bearer ${token}`);
    }
    return send(request);
  };
  return createApiClient({ baseUrl, fetch });
}

/** Opens `domain`, or undefined when it cannot be reached or refuses this user. */
export async function openInstance(home: HomeParts, domain: string): Promise<RemoteInstance | undefined> {
  const client = relayedClient(home, domain);
  const [info, user] = await Promise.all([getInstanceInfo({ client }), getCurrentUser({ client })]);
  if (info.data === undefined || user.data === undefined || info.data.domain !== domain) {
    return undefined;
  }
  const api = remoteMessagingApi(home.messenger.context.api, home.createApi(client), domain);
  const messenger = home.messenger.sibling(api, domain, fromBase64(info.data.signingKey));
  messenger.learn([user.data]);
  return { domain, client, info: throughHome(info.data, home), user: user.data, messenger };
}

/** `info` with the limits of what reaches that instance: files pass through the home instance, under its own limit too. */
function throughHome(info: InstanceInfo, home: Pick<HomeParts, "attachmentMaxBytes">): InstanceInfo {
  const { attachmentMaxBytes } = info.limits;
  const largest = Math.min(attachmentMaxBytes, home.attachmentMaxBytes ?? attachmentMaxBytes);
  return { ...info, limits: { ...info.limits, attachmentMaxBytes: largest } };
}
