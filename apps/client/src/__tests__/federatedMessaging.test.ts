/**
 * End-to-end encryption with a member of another instance (ADR 0019):
 * Ada's home is chat.example.com; Grace's is other.example, which hosts the
 * group. Ada's device uses its one identity and key packages from home,
 * and other.example serves them for Ada's account there (`ada@chat.example.com`),
 * as the server's remote accounts do.
 */
import sodium from "libsodium-wrappers-sumo";

import { remoteMessagingApi, blobPrefix } from "../federation/remoteApi";
import type { MessagingApi } from "../messaging/engine/api";
import { type Messenger } from "../messaging/messenger";
import { startMessenger } from "../messaging/messengerStart";
import { createMemoryDatabase } from "../storage/localDatabase";
import { FakeInstance } from "../testing/fakeDelivery";

jest.setTimeout(60_000);

const ada = { id: "home-ada", username: "ada" };
const adaThere = { id: "other-ada", username: "ada@chat.example.com" };
const grace = { id: "other-grace", username: "grace" };
const group = "federated-dm";

async function messengerAt(
  instance: FakeInstance,
  user: typeof ada,
  domain: string,
  api = instance.api(user.id, `${user.username}-laptop`),
): Promise<Messenger> {
  await sodium.ready;
  const start = await startMessenger({
    api,
    database: createMemoryDatabase(),
    user,
    where: { domain, deviceId: `${user.username}-laptop` },
    instanceKey: instance.instanceKey,
  });
  if (start.status !== "ready") {
    throw new Error("expected a ready messenger");
  }
  return start.messenger;
}

/** other.example's API, which serves Ada's remote account from her home. */
function hosting(remote: FakeInstance, home: FakeInstance, userId: string, deviceId: string): MessagingApi {
  const local = remote.api(userId, deviceId);
  const homeApi = home.api(ada.id, "relay");
  return {
    ...local,
    getIdentity: (id) => (id === adaThere.id ? homeApi.getIdentity(ada.id) : local.getIdentity(id)),
    claimKeyPackages: (id) =>
      id === adaThere.id ? homeApi.claimKeyPackages(ada.id) : local.claimKeyPackages(id),
  };
}

async function world(): Promise<{
  home: FakeInstance;
  adaHome: Messenger;
  adaThere: Messenger;
  grace: Messenger;
}> {
  const home = new FakeInstance();
  const remote = new FakeInstance();
  const adaHome = await messengerAt(home, ada, "chat.example.com");
  const graceMessenger = await messengerAt(
    remote,
    grace,
    "other.example",
    hosting(remote, home, grace.id, "grace-laptop"),
  );
  const relayed = remoteMessagingApi(
    adaHome.context.api,
    hosting(remote, home, adaThere.id, "ada-laptop"),
    "other.example",
  );
  const adaRemote = adaHome.sibling(relayed, "other.example", remote.instanceKey);
  adaRemote.learn([adaThere]);
  remote.addConversation(group);
  const members = [adaThere, grace];
  await graceMessenger.open(group, members);
  await adaRemote.open(group, members);
  return { home, adaHome, adaThere: adaRemote, grace: graceMessenger };
}

describe("a group on another instance", () => {
  it("carries messages both ways between the instances' members", async () => {
    const { adaThere: adaRemote, grace: graceMessenger } = await world();
    await adaRemote.send(group, { kind: "text", text: "hello from home" });
    await graceMessenger.sync(group);
    await graceMessenger.send(group, { kind: "text", text: "hello from other.example" });
    await adaRemote.sync(group);

    const seen = await graceMessenger.messages(group);
    expect(seen.map((message) => [message.sender.split("/")[0], message.payload])).toEqual([
      ["@ada@chat.example.com", { kind: "text", text: "hello from home" }],
      ["@grace@other.example", { kind: "text", text: "hello from other.example" }],
    ]);
    expect((await adaRemote.messages(group)).map((message) => message.payload)).toEqual(
      seen.map((m) => m.payload),
    );
  });

  it("keeps its history keys at home, apart from the home instance's own", async () => {
    const { adaHome, adaThere: adaRemote } = await world();
    await adaRemote.send(group, { kind: "text", text: "kept" });
    const blobs = (await adaHome.context.api.getBackup()).blobs;
    expect(blobs.some((name) => name.startsWith(blobPrefix("other.example")))).toBe(true);
    const seenThere = (await adaRemote.context.api.getBackup()).blobs;
    expect(seenThere.every((name) => !name.startsWith("r."))).toBe(true);
    expect(seenThere.length).toBeGreaterThan(0);
  });
});

describe("blobPrefix", () => {
  it("keeps to the characters blob names allow", () => {
    expect(blobPrefix("other.example")).toBe("r.other.example.");
    expect(blobPrefix("x_y:443")).toBe("r.x_y_443.");
    expect(blobPrefix("other.example")).toMatch(/^[a-z0-9][a-z0-9_.-]*$/);
  });
});
