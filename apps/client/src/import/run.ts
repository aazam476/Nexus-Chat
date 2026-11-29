/**
 * Sends an imported history into a new server (ADR 0018). Everything is
 * done by this device: it creates the server and its channels, then sends
 * each message end-to-end encrypted like any other, with the original
 * author and time as a label. The instance never sees the export.
 */
import type { Client } from "@nexus-chat/api-client";

import type { Messenger } from "../messaging/messenger";
import { payloadLimits, type Payload } from "../messaging/payload";
import { addChannel } from "../servers/manageActions";
import { makeServer } from "../servers/serverActions";
import { loadServer, type LoadedServer } from "../servers/useServers";
import type { ImportedChannel, ImportedMessage, ImportedWorkspace } from "./model";

/** How far an import has come. */
export interface ImportProgress {
  sent: number;
  total: number;
}

/** What an import needs. */
export interface ImportRun {
  client: Client;
  messenger: Messenger;
  workspace: ImportedWorkspace;
  /** The new server's description, in the user's language. */
  description: string;
  onProgress: (progress: ImportProgress) => void;
  /** Stops the import between messages; what was sent stays. */
  signal?: AbortSignal;
}

/** Why an import stopped before the end. */
export class ImportFailure extends Error {
  constructor(
    readonly step: "server" | "channel" | "send",
    readonly serverId?: string,
  ) {
    super(`the import stopped while creating the ${step}`);
    this.name = "ImportFailure";
  }
}

/** Splits text into pieces a message can hold, at line breaks where it can. */
export function pieces(text: string, limit: number = payloadLimits.textLength): string[] {
  const parts: string[] = [];
  let rest = text;
  while (rest.length > limit) {
    const cut = rest.lastIndexOf("\n", limit);
    const at = cut > limit / 2 ? cut : limit;
    parts.push(rest.slice(0, at));
    rest = rest.slice(at).replace(/^\n/, "");
  }
  return rest === "" ? parts : [...parts, rest];
}

/** Runs an import and returns the new server's ID; stopping early returns it too. */
export async function runImport(run: ImportRun): Promise<string> {
  const made = await makeServer(run.client, run.workspace.name, run.description);
  if (!made.ok) {
    throw new ImportFailure("server");
  }
  const serverId = made.id;
  const channelIds = await createChannels(run.client, serverId, run.workspace.channels);
  const server = await loadServer(run.client, serverId);
  if (server === undefined) {
    throw new ImportFailure("channel", serverId);
  }
  await openAll(run.messenger, server);
  const total = run.workspace.channels.reduce((sum, channel) => sum + channel.messages.length, 0);
  const progress = { sent: 0, total };
  for (const [index, channel] of run.workspace.channels.entries()) {
    const channelId = channelIds[index] ?? "";
    const audience = server.audiences.find((candidate) => candidate.channelIds.includes(channelId));
    if (audience === undefined) {
      throw new ImportFailure("channel", serverId);
    }
    const send = (payload: Payload, thread?: string) =>
      run.messenger.sendInChannel(audience, channelId, payload, thread);
    if (!(await sendChannel(run, channel, send, progress))) {
      break;
    }
  }
  return serverId;
}

/** Creates a text channel for each imported channel, reusing #general for one called that. */
async function createChannels(
  client: Client,
  serverId: string,
  channels: ImportedChannel[],
): Promise<string[]> {
  const server = await loadServer(client, serverId);
  const existing = server?.details.channels ?? [];
  const category = existing.find((channel) => channel.kind === "category")?.id;
  const ids: string[] = [];
  for (const channel of channels) {
    const same = existing.find((known) => known.kind === "text" && known.name === channel.name);
    const made =
      same === undefined
        ? await addChannel(client, serverId, {
            kind: "text",
            name: channel.name,
            ...(channel.topic === "" ? {} : { topic: channel.topic }),
            ...(category === undefined ? {} : { parentId: category }),
          })
        : { ok: true as const, id: same.id };
    if (!made.ok) {
      throw new ImportFailure("channel", serverId);
    }
    ids.push(made.id);
  }
  return ids;
}

async function openAll(messenger: Messenger, server: LoadedServer): Promise<void> {
  const people = server.members.map((member) => member.user);
  for (const audience of server.audiences) {
    await messenger.openAudience(audience, people);
  }
}

type Send = (payload: Payload, thread?: string) => Promise<string>;

/** Sends one channel's messages in order; false when the import was stopped. */
async function sendChannel(
  run: ImportRun,
  channel: ImportedChannel,
  send: Send,
  progress: ImportProgress,
): Promise<boolean> {
  const sentIds = new Map<string, string>();
  for (const message of channel.messages) {
    if (run.signal?.aborted === true) {
      return false;
    }
    const root = message.thread === undefined ? undefined : sentIds.get(message.thread);
    const id = await sendMessage(run.workspace.source, message, send, root);
    sentIds.set(message.key, id);
    progress.sent += 1;
    run.onProgress({ ...progress });
  }
  return true;
}

/** Sends one message, in pieces if it is long; returns the first piece's ID. */
async function sendMessage(
  source: ImportedWorkspace["source"],
  message: ImportedMessage,
  send: Send,
  thread: string | undefined,
): Promise<string> {
  const imported = {
    source,
    author: message.author.slice(0, payloadLimits.authorLength),
    sentAt: message.sentAt,
  };
  let first: string | undefined;
  for (const text of pieces(message.text)) {
    const id = await send({ kind: "text", text, imported }, thread);
    first ??= id;
  }
  return first ?? "";
}
