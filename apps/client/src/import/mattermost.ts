/**
 * Mattermost's bulk export (`mmctl export create`, or the JSONL inside its
 * ZIP): one JSON object per line, each with a `type`. Teams, channels, users
 * and posts with their replies are read; direct messages are left out, as
 * they belong to the people in them.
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

/** Whether a line looks like the start of a Mattermost bulk export. */
export function isMattermostExport(text: string): boolean {
  return field(parseJson(text.split("\n", 1)[0] ?? ""), "type") === "version";
}

interface Lines {
  team: string;
  channels: Map<string, ImportedChannel>;
  users: Map<string, string>;
}

/** Reads a Mattermost bulk export. */
export function readMattermost(text: string, fallbackName: string): ImportedWorkspace {
  const lines: Lines = { team: "", channels: new Map(), users: new Map() };
  const posts: unknown[] = [];
  for (const line of text.split("\n")) {
    const record = parseJson(line);
    const type = field(record, "type");
    if (type === "post") {
      posts.push(member(record, "post"));
    } else {
      readDefinition(lines, type, member(record, type));
    }
  }
  for (const post of posts) {
    readPost(lines, post);
  }
  return finish({
    source: "mattermost",
    name: lines.team || fallbackName,
    channels: [...lines.channels.values()],
  });
}

function readDefinition(lines: Lines, type: string, value: unknown): void {
  if (type === "team" && lines.team === "") {
    lines.team = field(value, "display_name") || field(value, "name");
  } else if (type === "channel") {
    const name = field(value, "display_name") || field(value, "name");
    lines.channels.set(channelKey(value), {
      name: channelName(name, "mattermost"),
      topic: field(value, "header") || field(value, "purpose"),
      messages: [],
    });
  } else if (type === "user") {
    const full = `${field(value, "first_name")} ${field(value, "last_name")}`.trim();
    lines.users.set(field(value, "username"), field(value, "nickname") || full || field(value, "username"));
  }
}

const channelKey = (value: unknown): string => `${field(value, "team")}/${field(value, "name")}`;

function readPost(lines: Lines, post: unknown): void {
  const channel = lines.channels.get(`${field(post, "team")}/${field(post, "channel")}`);
  const root = message(lines, post, undefined);
  if (channel === undefined || root === undefined) {
    return;
  }
  channel.messages.push(root);
  const replies = member(post, "replies");
  for (const reply of Array.isArray(replies) ? replies : []) {
    const read = message(lines, reply, root.key);
    if (read !== undefined) {
      channel.messages.push(read);
    }
  }
}

function message(lines: Lines, post: unknown, thread: string | undefined): ImportedMessage | undefined {
  const createdAt = member(post, "create_at");
  const text = field(post, "message");
  if (typeof createdAt !== "number" || text === "") {
    return undefined;
  }
  const user = field(post, "user");
  return {
    key: `${user}:${String(createdAt)}`,
    author: lines.users.get(user) ?? (user || "Mattermost"),
    sentAt: new Date(createdAt).toISOString(),
    text,
    ...(thread === undefined ? {} : { thread }),
  };
}
