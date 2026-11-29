/**
 * A chat history read from another service's export, before it is sent
 * into a new server (ADR 0018). Each parser turns its service's format into
 * this; the importer only knows this shape.
 */
import type { ImportSource } from "../messaging/payload";

/** One message as the export recorded it. */
export interface ImportedMessage {
  /** The message's ID in the export, which thread replies refer to. */
  key: string;
  author: string;
  /** ISO 8601. */
  sentAt: string;
  text: string;
  /** For a reply in a thread: the key of the message the thread is on. */
  thread?: string;
}

/** One channel or room and its messages, oldest first. */
export interface ImportedChannel {
  name: string;
  topic: string;
  messages: ImportedMessage[];
}

/** Everything one export holds. */
export interface ImportedWorkspace {
  source: ImportSource;
  name: string;
  channels: ImportedChannel[];
}

/** Why an export could not be read. */
export type ImportProblem = "unrecognized" | "empty" | "too_large" | "invalid";

/** An export that cannot be imported, and why. */
export class ImportError extends Error {
  constructor(readonly problem: ImportProblem) {
    super(`the export cannot be imported: ${problem}`);
    this.name = "ImportError";
  }
}

/** Limits that keep an import something a device can do in one sitting. */
export const importLimits = {
  /** Uncompressed bytes read from the files. */
  bytes: 512 * 1024 * 1024,
  messages: 100_000,
  channels: 500,
  channelName: 100,
  topic: 1024,
} as const;

/** The channel names the server accepts: 1 to 100 characters, trimmed. */
export function channelName(name: string, fallback: string): string {
  const trimmed = name.trim().slice(0, importLimits.channelName);
  return trimmed === "" ? fallback : trimmed;
}

/** Drops empty channels and refuses an export with nothing in it or too much. */
export function finish(workspace: ImportedWorkspace): ImportedWorkspace {
  const channels = workspace.channels
    .filter((channel) => channel.messages.length > 0)
    .map((channel) => ({
      ...channel,
      topic: channel.topic.slice(0, importLimits.topic),
      messages: [...channel.messages].sort((first, second) => first.sentAt.localeCompare(second.sentAt)),
    }));
  const messages = channels.reduce((total, channel) => total + channel.messages.length, 0);
  if (messages === 0) {
    throw new ImportError("empty");
  }
  if (messages > importLimits.messages || channels.length > importLimits.channels) {
    throw new ImportError("too_large");
  }
  return { ...workspace, channels };
}

/** A JSON value, or undefined when the text is not JSON. */
export function parseJson(text: string): unknown {
  try {
    return JSON.parse(text) as unknown;
  } catch {
    return undefined;
  }
}

/** A string field of an object, or "". */
export function field(value: unknown, name: string): string {
  if (typeof value !== "object" || value === null) {
    return "";
  }
  const found = (value as Record<string, unknown>)[name];
  return typeof found === "string" ? found : "";
}

/** A field of an object, whatever it is. */
export function member(value: unknown, name: string): unknown {
  return typeof value === "object" && value !== null ? (value as Record<string, unknown>)[name] : undefined;
}
