import { strToU8, zipSync } from "fflate";

import { decodePayload, encodePayload } from "../messaging/payload";
import { ImportError, type ImportedWorkspace } from "../import/model";
import { readExport, type PickedFile } from "../import/read";
import { pieces } from "../import/run";
import { slackText } from "../import/slack";

const file = (name: string, text: string): PickedFile => ({ name, bytes: strToU8(text) });
const problemOf = (files: PickedFile[]): string => {
  try {
    readExport(files);
    return "read";
  } catch (error) {
    return error instanceof ImportError ? error.problem : "other";
  }
};

function slackZip(extra: Record<string, unknown> = {}): PickedFile {
  const json = (value: unknown) => strToU8(JSON.stringify(value));
  return {
    name: "Acme Slack export Nov 2026.zip",
    bytes: zipSync({
      "users.json": json([
        { id: "U1", name: "ada", profile: { display_name: "Ada" } },
        { id: "U2", name: "grace", real_name: "Grace Hopper", profile: {} },
      ]),
      "channels.json": json([
        { id: "C1", name: "general", topic: { value: "Company-wide" } },
        { id: "C2", name: "empty", topic: { value: "" }, purpose: { value: "Nothing here" } },
      ]),
      "general/2026-11-02.json": json([
        { type: "message", user: "U2", text: "Second day", ts: "1793750400.000100" },
      ]),
      "general/2026-11-01.json": json([
        {
          type: "message",
          subtype: "channel_join",
          user: "U1",
          text: "<@U1> has joined",
          ts: "1793664000.000001",
        },
        {
          type: "message",
          user: "U1",
          text: "Hi <@U2>, see <https://example.com|the doc> &amp; <#C2|empty>",
          ts: "1793664000.000200",
        },
        {
          type: "message",
          user: "U2",
          text: "Thanks!",
          ts: "1793664060.000300",
          thread_ts: "1793664000.000200",
        },
        {
          type: "message",
          username: "deploybot",
          text: "",
          ts: "1793664100.000400",
          files: [{ name: "build.log" }],
        },
      ]),
      "README.txt": strToU8("not read"),
      ...extra,
    }),
  };
}

describe("reading exports", () => {
  it("reads a Slack workspace export with names, links and threads", () => {
    const workspace = readExport([slackZip()]);

    expect(workspace.source).toBe("slack");
    expect(workspace.name).toBe("Acme Slack export Nov 2026");
    expect(workspace.channels).toHaveLength(1);
    const general = workspace.channels[0];
    expect(general?.name).toBe("general");
    expect(general?.topic).toBe("Company-wide");
    expect(general?.messages.map((message) => [message.author, message.text, message.thread])).toEqual([
      ["Ada", "Hi @Grace Hopper, see [the doc](https://example.com) & #empty", undefined],
      ["Grace Hopper", "Thanks!", "1793664000.000200"],
      ["deploybot", "[build.log]", undefined],
      ["Grace Hopper", "Second day", undefined],
    ]);
    expect(general?.messages[0]?.sentAt).toBe("2026-11-03T00:00:00.000Z");
  });

  it("reads a Mattermost bulk export, with replies and without direct messages", () => {
    const lines = [
      { type: "version", version: 1 },
      { type: "team", team: { name: "acme", display_name: "Acme Corp" } },
      {
        type: "channel",
        channel: { team: "acme", name: "town-square", display_name: "Town Square", header: "Hello" },
      },
      { type: "user", user: { username: "ada", first_name: "Ada", last_name: "Lovelace" } },
      { type: "user", user: { username: "grace", nickname: "Amazing Grace" } },
      {
        type: "post",
        post: {
          team: "acme",
          channel: "town-square",
          user: "ada",
          message: "First post",
          create_at: 1793664000000,
          replies: [
            { user: "grace", message: "A reply", create_at: 1793664060000 },
            { user: "grace", message: "" },
          ],
        },
      },
      {
        type: "post",
        post: { team: "acme", channel: "elsewhere", user: "ada", message: "lost", create_at: 1 },
      },
      {
        type: "direct_post",
        direct_post: { channel_members: ["ada", "grace"], user: "ada", message: "private" },
      },
    ];
    const workspace = readExport([
      file("export.jsonl", lines.map((line) => JSON.stringify(line)).join("\n")),
    ]);

    expect(workspace).toMatchObject({ source: "mattermost", name: "Acme Corp" });
    expect(workspace.channels[0]).toMatchObject({ name: "Town Square", topic: "Hello" });
    const messages = workspace.channels[0]?.messages ?? [];
    expect(messages.map((message) => [message.author, message.text])).toEqual([
      ["Ada Lovelace", "First post"],
      ["Amazing Grace", "A reply"],
    ]);
    expect(messages[1]?.thread).toBe(messages[0]?.key);

    const zipped = {
      name: "mattermost.zip",
      bytes: zipSync({ "data/import.jsonl": strToU8(lines.map((line) => JSON.stringify(line)).join("\n")) }),
    };
    expect(readExport([zipped]).channels).toHaveLength(1);
  });

  it("reads Matrix rooms exported from Element, applying edits", () => {
    const room = (name: string, body: string) =>
      JSON.stringify({
        room_name: name,
        topic: "Room topic",
        messages: [
          {
            type: "m.room.member",
            sender: "@ada:example.org",
            state_key: "@ada:example.org",
            content: { displayname: "Ada" },
          },
          {
            type: "m.room.message",
            sender: "@ada:example.org",
            event_id: "$1",
            origin_server_ts: 1793664000000,
            content: { msgtype: "m.text", body },
          },
          {
            type: "m.room.message",
            sender: "@bob:matrix.org",
            event_id: "$2",
            origin_server_ts: 1793664060000,
            content: {
              msgtype: "m.emote",
              body: "waves",
              "m.relates_to": { rel_type: "m.thread", event_id: "$1" },
            },
          },
          {
            type: "m.room.message",
            sender: "@ada:example.org",
            event_id: "$3",
            origin_server_ts: 1793664120000,
            content: {
              body: "* fixed",
              "m.new_content": { body: `${body} (edited)` },
              "m.relates_to": { rel_type: "m.replace", event_id: "$1" },
            },
          },
          {
            type: "m.room.message",
            sender: "@x:y",
            event_id: "$4",
            origin_server_ts: 1793664180000,
            content: {},
          },
        ],
      });

    const one = readExport([file("general.json", room("General", "Hello"))]);
    expect(one).toMatchObject({ source: "matrix", name: "General" });
    expect(
      one.channels[0]?.messages.map((message) => [message.author, message.text, message.thread]),
    ).toEqual([
      ["Ada", "Hello (edited)", undefined],
      ["bob", "*waves*", "$1"],
    ]);
    const two = readExport([file("a.json", room("A", "x")), file("b.json", room("B", "y"))]);
    expect(two.name).toBe("Matrix");
    expect(two.channels.map((channel) => channel.name)).toEqual(["A", "B"]);
  });

  it("says why an export cannot be read", () => {
    expect(problemOf([])).toBe("empty");
    expect(problemOf([file("notes.txt", "hello")])).toBe("unrecognized");
    expect(problemOf([file("other.zip", "")])).toBe("unrecognized");
    expect(problemOf([{ name: "x.zip", bytes: zipSync({ "a.json": strToU8("[]") }) }])).toBe("unrecognized");
    expect(
      problemOf([{ name: "broken.zip", bytes: new Uint8Array([0x50, 0x4b, 0x03, 0x04, 1, 2, 3]) }]),
    ).toBe("invalid");
    expect(problemOf([slackZip({ "users.json": strToU8("{") })])).toBe("invalid");
    expect(problemOf([file("room.json", JSON.stringify({ room_name: "Quiet", messages: [] }))])).toBe(
      "empty",
    );
    const many = Array.from({ length: 501 }, (_, index) =>
      file(
        `${String(index)}.json`,
        JSON.stringify({
          room_name: `R${String(index)}`,
          messages: [
            {
              type: "m.room.message",
              sender: "@a:b",
              event_id: "$1",
              origin_server_ts: 1,
              content: { body: "x" },
            },
          ],
        }),
      ),
    );
    expect(problemOf(many)).toBe("too_large");
  });
});

describe("helpers", () => {
  it("turns Slack markup into Markdown", () => {
    const users = new Map([["U1", "Ada"]]);
    expect(slackText("<!here> <@U9|someone> <https://a.example> 1 &lt; 2", users)).toBe(
      "@here @U9 https://a.example 1 < 2",
    );
    expect(slackText("<@U1>", users)).toBe("@Ada");
  });

  it("splits long text at line breaks where it can", () => {
    expect(pieces("short")).toEqual(["short"]);
    expect(pieces("aaaa\nbbbb\ncc", 10)).toEqual(["aaaa\nbbbb", "cc"]);
    expect(pieces("x".repeat(25), 10)).toEqual(["x".repeat(10), "x".repeat(10), "x".repeat(5)]);
    expect(pieces("")).toEqual([]);
  });

  it("carries the original author and time in the message, and refuses a bad label", () => {
    const imported = { source: "slack" as const, author: "Ada", sentAt: "2026-11-01T00:00:00.000Z" };
    const id = "0195f0e0-0000-7000-8000-000000000001";
    const bytes = encodePayload({ id, payload: { kind: "text", text: "Hi", imported } });
    expect(decodePayload(bytes)?.payload).toEqual({ kind: "text", text: "Hi", imported });
    for (const bad of [
      { ...imported, source: "irc" },
      { ...imported, author: "" },
      { ...imported, sentAt: "yesterday" },
      "slack",
    ]) {
      const forged = new TextEncoder().encode(
        JSON.stringify({ v: 1, id, kind: "text", text: "Hi", imported: bad }),
      );
      expect(decodePayload(forged)).toBeUndefined();
    }
  });
});

export type { ImportedWorkspace };
