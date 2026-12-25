/**
 * The data export's ZIP file (docs/privacy.md): account.json, one JSON
 * file per conversation and channel under messages/, and a README. Built
 * on the device from what it holds, so the instance never sees it.
 */
import { strToU8, zipSync } from "fflate";

import type { TimelineItem } from "../messaging/timeline";

/** One conversation or channel's messages. */
export interface ExportPlace {
  kind: "conversation" | "channel";
  id: string;
  /** What the app calls it: the people in a DM, or "Server / #channel". */
  title: string;
  items: TimelineItem[];
}

/** Everything the export holds. */
export interface ExportContents {
  exportedAt: string;
  /** The account as the instance returns it to its owner. */
  account: Record<string, unknown>;
  places: ExportPlace[];
}

/** A message as the export writes it: no attachment keys, so it unlocks nothing. */
function exportedMessage(item: TimelineItem): Record<string, unknown> {
  return {
    id: item.id,
    sender: item.sender,
    sentAt: item.sentAt,
    text: item.deleted ? "" : item.text,
    edited: item.edited,
    deleted: item.deleted,
    replyTo: item.replyTo,
    thread: item.thread,
    attachments: item.attachments.map(({ name, mimeType, size }) => ({ name, mimeType, size })),
    link: item.preview?.url,
    reactions: item.reactions,
    importedFrom: item.imported,
  };
}

/** A file name from the title, kept short and safe on every system, unique by ID. */
export function placeFileName(place: ExportPlace): string {
  const readable = place.title
    .normalize("NFKD")
    .replace(/\p{M}+/gu, "")
    .replace(/[^\p{L}\p{N}]+/gu, "-")
    .replace(/^-+|-+$/g, "")
    .slice(0, 60)
    .toLowerCase();
  return `messages/${place.kind}-${readable === "" ? "untitled" : readable}-${place.id}.json`;
}

const readme = `Nexus Chat data export

account.json  Your profile, settings, friends, blocks, servers and
              conversations, as your instance returns them to you.
messages/     One file per conversation and channel, with every message
              the device that made this export could decrypt. Messages
              from before it joined, or that its key backup does not
              cover, are not included. Attachments are listed by name,
              type and size; the files themselves are not included.

Each message has its sender (@name@instance), when it was sent, its text,
whether it was edited or deleted, what it replies to, its thread, its
reactions, and for imported messages their original author and time.
`;

const json = (value: unknown): Uint8Array => strToU8(`${JSON.stringify(value, null, 2)}\n`);

/** The export as ZIP bytes. */
export function exportArchive(contents: ExportContents): Uint8Array {
  const files: Record<string, Uint8Array> = {
    "README.txt": strToU8(readme),
    "account.json": json({ exportedAt: contents.exportedAt, ...contents.account }),
  };
  for (const place of contents.places) {
    files[placeFileName(place)] = json({
      kind: place.kind,
      id: place.id,
      title: place.title,
      messages: place.items.map(exportedMessage),
    });
  }
  return zipSync(files, { level: 6 });
}

/** The export's file name, with the day it was made. */
export function exportFileName(exportedAt: string): string {
  return `nexus-chat-export-${exportedAt.slice(0, 10)}.zip`;
}
