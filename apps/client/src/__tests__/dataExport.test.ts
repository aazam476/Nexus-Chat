import { strFromU8, unzipSync } from "fflate";

import { exportArchive, exportFileName, placeFileName, type ExportPlace } from "../dataExport/archive";
import { collectExport } from "../dataExport/collect";
import type { DecryptedMessage } from "../messaging/engine/sync";
import type { Payload } from "../messaging/payload";
import { fakeServer } from "../testing/fakeServer";

const ada = { id: "0195f0e0-0000-7000-8000-000000000001", username: "ada", displayName: "Ada" };
const bob = { id: "0195f0e0-0000-7000-8000-000000000002", username: "bob", displayName: "Bob" };
const message = (n: number, payload: Payload, sender = "@ada@chat.example/laptop"): DecryptedMessage => ({
  id: `m${String(n)}`,
  sender,
  payload,
  sentAt: new Date(Date.UTC(2026, 11, 1, 12, n)).toISOString(),
});
const attachment = {
  id: "upload",
  name: "plan.pdf",
  mimeType: "application/pdf",
  size: 2048,
  scheme: "aes-256-gcm",
  key: "secret-key",
  ciphertextSha256: "hash",
};

function read(bytes: Uint8Array): Record<string, unknown> {
  const files = unzipSync(bytes);
  return Object.fromEntries(
    Object.entries(files).map(([name, data]) => [
      name,
      name.endsWith(".json") ? (JSON.parse(strFromU8(data)) as unknown) : strFromU8(data),
    ]),
  );
}

describe("the data export", () => {
  it("collects the account and every place's messages, then zips them without attachment keys", async () => {
    const server = fakeServer();
    server.answer("GET /api/v1/users/me", { status: 200, body: { ...ada, email: "ada@example.com" } });
    server.answer("GET /api/v1/friends", { status: 200, body: [bob] });
    server.answer("GET /api/v1/conversations", {
      status: 200,
      body: [
        { id: "dm1", kind: "dm", members: [ada, bob] },
        { id: "group1", kind: "group", name: "Plans", members: [ada, bob] },
      ],
    });
    server.answer("GET /api/v1/servers", { status: 200, body: [{ id: "s1", name: "Book club" }] });
    server.answer("GET /api/v1/servers/s1", {
      status: 200,
      body: {
        server: { id: "s1", name: "Book club" },
        roles: [],
        myRoleIds: [],
        permissions: [],
        channels: [
          { id: "c1", kind: "text", name: "general" },
          { id: "v1", kind: "voice", name: "Lounge" },
        ],
      },
    });
    const held: Record<string, DecryptedMessage[]> = {
      dm1: [
        message(1, { kind: "text", text: "hello", attachments: [attachment] }),
        message(2, { kind: "edit", target: "m1", text: "hello there" }),
        message(3, { kind: "text", text: "gone" }, "@bob@chat.example/phone"),
        message(4, { kind: "delete", target: "m3" }, "@bob@chat.example/phone"),
      ],
      c1: [message(5, { kind: "text", text: "welcome" })],
    };
    const source = {
      messages: (id: string): Promise<DecryptedMessage[]> =>
        id === "group1" ? Promise.reject(new Error("not on this device")) : Promise.resolve(held[id] ?? []),
    };
    const progress: string[] = [];
    const contents = await collectExport(
      server.client,
      source,
      (done, total) => progress.push(`${String(done)}/${String(total)}`),
      () => new Date(Date.UTC(2026, 11, 24)),
    );

    expect(progress).toEqual(["0/3", "1/3", "2/3", "3/3"]);
    expect(contents.places.map((place) => [place.kind, place.title])).toEqual([
      ["conversation", "@bob"],
      ["conversation", "Plans"],
      ["channel", "Book club / #general"],
    ]);
    expect(contents.account.privacy).toBeNull();

    const files = read(exportArchive(contents));
    expect(Object.keys(files).sort()).toEqual([
      "README.txt",
      "account.json",
      "messages/channel-book-club-general-c1.json",
      "messages/conversation-bob-dm1.json",
      "messages/conversation-plans-group1.json",
    ]);
    expect(files["account.json"]).toMatchObject({
      exportedAt: "2026-12-24T00:00:00.000Z",
      user: { username: "ada" },
    });
    const dm = files["messages/conversation-bob-dm1.json"] as { messages: Record<string, unknown>[] };
    expect(dm.messages).toEqual([
      expect.objectContaining({
        id: "m1",
        text: "hello there",
        edited: true,
        attachments: [{ name: "plan.pdf", mimeType: "application/pdf", size: 2048 }],
      }),
      expect.objectContaining({ id: "m3", text: "", deleted: true }),
    ]);
    expect(JSON.stringify(files)).not.toContain("secret-key");
    expect(exportFileName(contents.exportedAt)).toBe("nexus-chat-export-2026-12-24.zip");
  });

  it("names files safely, whatever the title", () => {
    const place = (title: string): ExportPlace => ({ kind: "conversation", id: "x", title, items: [] });
    expect(placeFileName(place("Ünïcode / ../etc"))).toBe("messages/conversation-unicode-etc-x.json");
    expect(placeFileName(place("💬💬"))).toBe("messages/conversation-untitled-x.json");
    expect(placeFileName(place("日本語のチャット"))).toBe("messages/conversation-日本語のチャット-x.json");
  });

  it("goes on when the instance cannot be reached", async () => {
    const throwing = fakeServer();
    const failing = {
      ...throwing.client,
      get: () => Promise.reject(new Error("offline")),
    } as typeof throwing.client;
    const contents = await collectExport(failing, { messages: () => Promise.resolve([]) }, () => undefined);
    expect(contents.places).toEqual([]);
    expect(contents.account.user).toBeNull();
  });
});
