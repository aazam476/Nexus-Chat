/**
 * Gathers the data export on the device: the account from the instance,
 * and every conversation's and text channel's messages from what this
 * device has decrypted (docs/privacy.md).
 */
import {
  getCurrentUser,
  getNotificationPreferences,
  getPrivacySettings,
  getServer,
  listBlocked,
  listConversations,
  listFriends,
  listNotificationScopes,
  listServers,
  type Client,
  type Conversation,
  type CurrentUser,
  type Server,
} from "@nexus-chat/api-client";

import type { DecryptedMessage } from "../messaging/engine/sync";
import { buildTimeline } from "../messaging/timeline";

import type { ExportContents, ExportPlace } from "./archive";

/** Where the decrypted messages come from: the messenger. */
export interface MessageSource {
  messages(id: string): Promise<DecryptedMessage[]>;
}

/** How far the export has got: places done out of all. */
export type ExportProgress = (done: number, total: number) => void;

/** What one API call returned, or null when it failed, so one gap does not stop the export. */
async function dataOf<T>(call: Promise<{ data?: T }>): Promise<T | null> {
  try {
    return (await call).data ?? null;
  } catch {
    return null;
  }
}

/** The account as the instance returns it to its owner. */
async function account(client: Client): Promise<Record<string, unknown>> {
  const [user, privacy, friends, blocked, notifications, scopes, servers, conversations] = await Promise.all([
    dataOf(getCurrentUser({ client })),
    dataOf(getPrivacySettings({ client })),
    dataOf(listFriends({ client })),
    dataOf(listBlocked({ client })),
    dataOf(getNotificationPreferences({ client })),
    dataOf(listNotificationScopes({ client })),
    dataOf(listServers({ client })),
    dataOf(listConversations({ client })),
  ]);
  return {
    user,
    privacy,
    friends,
    blocked,
    notifications,
    notificationScopes: scopes,
    servers,
    conversations,
  };
}

/** A conversation's title without the app's right-to-left marks. */
function conversationTitle(conversation: Conversation, selfId: string): string {
  if (conversation.name !== undefined && conversation.name !== "") {
    return conversation.name;
  }
  return conversation.members
    .filter((member) => member.id !== selfId)
    .map((member) => `@${member.username}`)
    .join(", ");
}

/** What the account lists that the export reads messages for. */
interface Listed {
  selfId: string;
  conversations: Conversation[];
  servers: Server[];
}

/** Every place to export, before its messages are read. */
async function places(
  client: Client,
  { selfId, conversations, servers }: Listed,
): Promise<Omit<ExportPlace, "items">[]> {
  const found: Omit<ExportPlace, "items">[] = conversations.map((conversation) => ({
    kind: "conversation",
    id: conversation.id,
    title: conversationTitle(conversation, selfId),
  }));
  for (const server of servers) {
    const details = await dataOf(getServer({ client, path: { serverId: server.id } }));
    for (const channel of details?.channels ?? []) {
      if (channel.kind === "text") {
        found.push({ kind: "channel", id: channel.id, title: `${server.name} / #${channel.name}` });
      }
    }
  }
  return found;
}

/** Collects the export; `progress` hears after each place. */
export async function collectExport(
  client: Client,
  source: MessageSource,
  progress: ExportProgress,
  now: () => Date = () => new Date(),
): Promise<ExportContents> {
  const accountData = await account(client);
  const pending = await places(client, {
    selfId: (accountData.user as CurrentUser | null)?.id ?? "",
    conversations: (accountData.conversations as Conversation[] | null) ?? [],
    servers: (accountData.servers as Server[] | null) ?? [],
  });
  const done: ExportPlace[] = [];
  progress(0, pending.length);
  for (const place of pending) {
    const messages = await source.messages(place.id).catch(() => []);
    done.push({ ...place, items: buildTimeline(messages) });
    progress(done.length, pending.length);
  }
  return { exportedAt: now().toISOString(), account: accountData, places: done };
}
