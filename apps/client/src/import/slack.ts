/**
 * Slack's workspace export (Settings → Import/Export Data): a ZIP with
 * users.json, channels.json and one folder per channel holding a JSON file
 * per day. Slack exports public channels only; files are links that need a
 * Slack token, so they are named in the text instead of imported.
 */
import {
  channelName,
  field,
  finish,
  ImportError,
  member,
  parseJson,
  type ImportedChannel,
  type ImportedMessage,
  type ImportedWorkspace,
} from "./model";

/** Message subtypes that are events, not messages. */
const events = new Set([
  "channel_join",
  "channel_leave",
  "channel_topic",
  "channel_purpose",
  "channel_name",
  "channel_archive",
  "channel_unarchive",
  "group_join",
  "group_leave",
  "bot_add",
  "bot_remove",
  "pinned_item",
  "unpinned_item",
]);

/** Whether the files look like a Slack export. */
export function isSlackExport(files: Map<string, string>): boolean {
  return files.has("channels.json") && files.has("users.json");
}

/** Reads a Slack export. */
export function readSlack(files: Map<string, string>, name: string): ImportedWorkspace {
  const users = new Map<string, string>();
  const userList = parseJson(files.get("users.json") ?? "");
  const channelList = parseJson(files.get("channels.json") ?? "");
  if (!Array.isArray(userList) || !Array.isArray(channelList)) {
    throw new ImportError("invalid");
  }
  for (const user of userList) {
    const profile = member(user, "profile");
    const shown =
      field(profile, "display_name") ||
      field(profile, "real_name") ||
      field(user, "real_name") ||
      field(user, "name");
    users.set(field(user, "id"), shown || field(user, "id"));
  }
  const channels = channelList.map((channel) => readChannel(files, channel, users));
  return finish({ source: "slack", name, channels });
}

function readChannel(
  files: Map<string, string>,
  channel: unknown,
  users: Map<string, string>,
): ImportedChannel {
  const folder = field(channel, "name");
  const days = [...files.keys()]
    .filter((path) => path.startsWith(`${folder}/`) && path.endsWith(".json"))
    .sort();
  const messages: ImportedMessage[] = [];
  for (const day of days) {
    const list = parseJson(files.get(day) ?? "");
    for (const message of Array.isArray(list) ? list : []) {
      const read = readMessage(message, users);
      if (read !== undefined) {
        messages.push(read);
      }
    }
  }
  const topic = field(member(channel, "topic"), "value") || field(member(channel, "purpose"), "value");
  return { name: channelName(folder, "slack"), topic: slackText(topic, users), messages };
}

function readMessage(message: unknown, users: Map<string, string>): ImportedMessage | undefined {
  const ts = field(message, "ts");
  const seconds = Number.parseFloat(ts);
  if (
    field(message, "type") !== "message" ||
    events.has(field(message, "subtype")) ||
    Number.isNaN(seconds)
  ) {
    return undefined;
  }
  const files = member(message, "files");
  const names = Array.isArray(files) ? files.map((file) => `[${field(file, "name") || "file"}]`) : [];
  const text = [slackText(field(message, "text"), users), ...names].filter((part) => part !== "").join("\n");
  if (text === "") {
    return undefined;
  }
  const profile = member(message, "user_profile");
  const author =
    users.get(field(message, "user")) ??
    (field(profile, "display_name") || field(profile, "real_name") || field(message, "username") || "Slack");
  const threadTs = field(message, "thread_ts");
  return {
    key: ts,
    author,
    sentAt: new Date(seconds * 1000).toISOString(),
    text,
    ...(threadTs !== "" && threadTs !== ts ? { thread: threadTs } : {}),
  };
}

/** Slack's mrkdwn markup as plain Markdown: mentions, channel links and links with labels. */
export function slackText(text: string, users: Map<string, string>): string {
  return text
    .replace(/<@([A-Z0-9]+)(?:\|[^>]*)?>/g, (_, id: string) => `@${users.get(id) ?? id}`)
    .replace(/<#[A-Z0-9]+\|([^>]*)>/g, (_, channel: string) => `#${channel}`)
    .replace(/<!(here|channel|everyone)(?:\|[^>]*)?>/g, (_, group: string) => `@${group}`)
    .replace(/<(https?:\/\/[^|>]+)\|([^>]+)>/g, (_, url: string, label: string) => `[${label}](${url})`)
    .replace(/<(https?:\/\/[^>]+)>/g, (_, url: string) => url)
    .replace(/&lt;/g, "<")
    .replace(/&gt;/g, ">")
    .replace(/&amp;/g, "&");
}
