/**
 * Matrix rooms exported from Element (Room info → Export chat → JSON): one
 * file per room, with its messages and the membership events that carry
 * display names. Edits replace the text they edit; redacted messages and
 * other events are left out.
 */
import {
  channelName,
  field,
  finish,
  member,
  parseJson,
  type ImportedChannel,
  type ImportedMessage,
  type ImportedWorkspace,
} from "./model";

/** Whether a parsed file looks like an Element room export. */
export function isMatrixExport(value: unknown): boolean {
  return Array.isArray(member(value, "messages")) && field(value, "room_name") !== "";
}

/** Reads one or more Element room exports, one channel per room. */
export function readMatrix(rooms: unknown[]): ImportedWorkspace {
  const channels = rooms.map(readRoom);
  const name = rooms.length === 1 ? field(rooms[0], "room_name") : "Matrix";
  return finish({ source: "matrix", name, channels });
}

/** The display name of a Matrix ID, or its local part: "\@ada:example.org" → "ada". */
function localPart(userId: string): string {
  const match = /^@([^:]+):/.exec(userId);
  return match?.[1] ?? userId;
}

function readRoom(room: unknown): ImportedChannel {
  const events = member(room, "messages");
  const list = Array.isArray(events) ? events : [];
  const names = new Map<string, string>();
  for (const event of list) {
    if (field(event, "type") === "m.room.member") {
      const shown = field(member(event, "content"), "displayname");
      if (shown !== "") {
        names.set(field(event, "state_key") || field(event, "sender"), shown);
      }
    }
  }
  const messages = new Map<string, ImportedMessage>();
  for (const event of list) {
    readEvent(event, messages, names);
  }
  return {
    name: channelName(field(room, "room_name"), "matrix"),
    topic: field(room, "topic"),
    messages: [...messages.values()],
  };
}

function readEvent(event: unknown, messages: Map<string, ImportedMessage>, names: Map<string, string>): void {
  const content = member(event, "content");
  const relation = member(content, "m.relates_to");
  const timestamp = member(event, "origin_server_ts");
  const body = field(content, "body");
  if (field(event, "type") !== "m.room.message" || typeof timestamp !== "number" || body === "") {
    return;
  }
  if (field(relation, "rel_type") === "m.replace") {
    const edited = messages.get(field(relation, "event_id"));
    const text = field(member(content, "m.new_content"), "body");
    if (edited !== undefined && text !== "") {
      edited.text = text;
    }
    return;
  }
  const sender = field(event, "sender");
  const thread = field(relation, "rel_type") === "m.thread" ? field(relation, "event_id") : "";
  const key = field(event, "event_id");
  messages.set(key, {
    key,
    author: names.get(sender) ?? localPart(sender),
    sentAt: new Date(timestamp).toISOString(),
    text: field(content, "msgtype") === "m.emote" ? `*${body}*` : body,
    ...(thread === "" ? {} : { thread }),
  });
}

/** Parses a room export file, or undefined. */
export function parseRoom(text: string): unknown {
  return parseJson(text);
}
