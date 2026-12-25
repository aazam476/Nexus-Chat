import { addressOf, instanceOfLink } from "../federation/address";
import { remoteMessagingApi } from "../federation/remoteApi";
import { openInstance, relayedClient } from "../federation/remoteInstance";
import type { MessagingApi } from "../messaging/engine/api";
import type { Messenger } from "../messaging/messenger";
import { unwrapFederated } from "../realtime/gatewayClient";
import { fakeServer } from "../testing/fakeServer";

describe("addresses on servers of any instance", () => {
  it("are the listing instance's for its own users, and the home's for others", () => {
    expect(addressOf("grace", "other.example")).toBe("@grace@other.example");
    expect(addressOf("ada@chat.example.com", "other.example")).toBe("@ada@chat.example.com");
  });

  it("name the instance of an invite link", () => {
    expect(instanceOfLink("https://Other.Example/invite/abc")).toBe("other.example");
    expect(instanceOfLink("  http://other.example:8443/invite/abc ")).toBe("other.example");
    expect(instanceOfLink("abc")).toBeUndefined();
    expect(instanceOfLink("https://other.example/servers")).toBeUndefined();
  });
});

describe("federated gateway events", () => {
  it("become the event they carry, marked with their instance", () => {
    const frame = {
      type: "federated_event",
      seq: 7,
      data: { domain: "other.example", type: "server_update", data: { serverId: "s" } },
    };
    expect(unwrapFederated(frame)).toEqual({
      type: "server_update",
      seq: 7,
      data: { serverId: "s" },
      domain: "other.example",
    });
  });

  it("leave this instance's events alone and mark malformed ones", () => {
    const own = { type: "server_update", seq: 1, data: {} };
    expect(unwrapFederated(own)).toBe(own);
    expect(unwrapFederated({ type: "federated_event", seq: 2, data: { type: "x" } }).type).toBe(
      "federated_event_invalid",
    );
    expect(unwrapFederated({ type: "federated_event", seq: 3, data: null }).type).toBe(
      "federated_event_invalid",
    );
  });
});

const methods = [
  "getIdentity",
  "publishIdentity",
  "getBackup",
  "putWrappedKey",
  "putBlob",
  "getBlob",
  "keyPackageStock",
  "uploadKeyPackages",
  "claimKeyPackages",
  "groupState",
  "submitCommit",
  "sendMessage",
  "messages",
  "archive",
  "sendChannelMessage",
  "channelArchive",
  "threadArchive",
  "archivedCopy",
  "channelArchivedCopy",
] as const;

/** An API (a plain object, as the real one is) that records which calls reached it. */
function recording(name: string, calls: string[]): MessagingApi {
  const backup = { salt: new Uint8Array(), wrapped: new Map(), blobs: ["r.other.example.a", "b"] };
  return Object.fromEntries(
    methods.map((method) => [
      method,
      (...args: unknown[]) => {
        calls.push(`${name}.${method}${typeof args[0] === "string" ? `(${args[0]})` : ""}`);
        return Promise.resolve(method === "getBackup" ? backup : undefined);
      },
    ]),
  ) as unknown as MessagingApi;
}

describe("the messaging API for another instance", () => {
  it("keeps the device's keys and backups at home, and groups there", async () => {
    const calls: string[] = [];
    const api = remoteMessagingApi(recording("home", calls), recording("there", calls), "other.example");
    await api.publishIdentity({} as never);
    await api.keyPackageStock();
    await api.uploadKeyPackages([]);
    await api.putWrappedKey("password", new Uint8Array());
    await api.putBlob("history", new Uint8Array());
    await api.getBlob("history");
    expect((await api.getBackup()).blobs).toEqual(["a"]);
    await api.getIdentity("someone");
    await api.claimKeyPackages("someone");
    await api.groupState("group");
    expect(calls).toEqual([
      "home.publishIdentity",
      "home.keyPackageStock",
      "home.uploadKeyPackages",
      "home.putWrappedKey(password)",
      "home.putBlob(r.other.example.history)",
      "home.getBlob(r.other.example.history)",
      "home.getBackup",
      "there.getIdentity(someone)",
      "there.claimKeyPackages(someone)",
      "there.groupState(group)",
    ]);
  });
});

describe("the relayed client", () => {
  it("goes through the home instance and always carries the session", async () => {
    const server = fakeServer();
    let token: string | undefined = "token";
    const client = relayedClient(
      { address: "https://chat.example.com/", token: () => token, fetch: server.fetch },
      "other.example",
    );
    await client.get({ url: "/api/v1/instance" });
    token = undefined;
    await client.get({ url: "/api/v1/instance" });
    expect(server.requests.map((request) => [request.path, request.authorization])).toEqual([
      ["/federated/other.example/api/v1/instance", "Bearer token"],
      ["/federated/other.example/api/v1/instance", null],
    ]);
  });
});

describe("opening another instance", () => {
  const theirs = {
    domain: "other.example",
    signingKey: "",
    limits: { groupDmMaxMembers: 25, attachmentMaxBytes: 50 },
  };

  /** Opens other.example from a home whose own attachment limit is `limit`, and returns the limit in use there. */
  async function limitFrom(limit: number | undefined): Promise<number | undefined> {
    const server = fakeServer();
    server.answer("GET /federated/other.example/api/v1/instance", { status: 200, body: theirs });
    server.answer("GET /federated/other.example/api/v1/users/me", { status: 200, body: { id: "me" } });
    const messenger = {
      context: { api: {} },
      sibling: () => ({ learn: () => undefined }),
    } as unknown as Messenger;
    const opened = await openInstance(
      {
        address: "https://chat.example.com",
        token: () => "token",
        messenger,
        createApi: () => ({}) as MessagingApi,
        attachmentMaxBytes: limit,
        fetch: server.fetch,
      },
      "other.example",
    );
    return opened?.info.limits.attachmentMaxBytes;
  }

  it("takes the smaller attachment limit, since files pass through the home instance", async () => {
    expect(await limitFrom(20)).toBe(20);
    expect(await limitFrom(80)).toBe(50);
    expect(await limitFrom(undefined)).toBe(50);
  });
});
