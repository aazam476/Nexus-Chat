import sodium from "libsodium-wrappers-sumo";

import { type Messenger, type MessengerSetup } from "../messaging/messenger";
import { startMessenger } from "../messaging/messengerStart";
import { createMemoryDatabase } from "../storage/localDatabase";
import { FakeInstance } from "../testing/fakeDelivery";

jest.setTimeout(60_000);

const adaUser = { id: "user-ada", username: "ada" };
const graceUser = { id: "user-grace", username: "grace" };
const room = "conversation:dm";

async function messengerFor(
  instance: FakeInstance,
  user: { id: string; username: string },
): Promise<Messenger> {
  await sodium.ready;
  const setup: MessengerSetup = {
    api: instance.api(user.id, `${user.username}-laptop`),
    database: createMemoryDatabase(),
    user,
    where: { domain: "test", deviceId: `${user.username}-laptop` },
    instanceKey: sodium.crypto_sign_keypair().publicKey,
  };
  const start = await startMessenger(setup);
  if (start.status !== "ready") {
    throw new Error("expected a ready messenger");
  }
  return start.messenger;
}

async function callers(): Promise<[Messenger, Messenger]> {
  const instance = new FakeInstance();
  const ada = await messengerFor(instance, adaUser);
  const grace = await messengerFor(instance, graceUser);
  instance.addConversation("dm");
  await ada.open("dm", [adaUser, graceUser]);
  await grace.open("dm", [adaUser, graceUser]);
  return [ada, grace];
}

describe("call keys", () => {
  it("are none outside the group", async () => {
    const [ada] = await callers();

    expect(await ada.callKey("elsewhere", room)).toBeUndefined();
  });

  it("match on both sides and move to a new epoch for everyone", async () => {
    const [ada, grace] = await callers();
    const before = await ada.callKey("dm", room);
    expect(await grace.callKey("dm", room)).toEqual(before);

    await ada.refreshKeys("dm");
    await grace.sync("dm");
    const after = await ada.callKey("dm", room);

    expect(after?.epoch).toBe((before?.epoch ?? 0n) + 1n);
    expect(after?.key).not.toEqual(before?.key);
    expect(await grace.callKey("dm", room)).toEqual(after);
  });

  it("agree when both sides refresh at once, and messages still flow", async () => {
    const [ada, grace] = await callers();
    const before = await ada.callKey("dm", room);

    await Promise.all([ada.refreshKeys("dm"), grace.refreshKeys("dm")]);
    await ada.sync("dm");
    await grace.sync("dm");
    await ada.send("dm", { kind: "text", text: "still here" });
    await grace.sync("dm");

    const after = await ada.callKey("dm", room);
    expect(after?.epoch).toBe((before?.epoch ?? 0n) + 1n);
    expect(await grace.callKey("dm", room)).toEqual(after);
    expect((await grace.messages("dm")).map((message) => message.payload)).toEqual([
      { kind: "text", text: "still here" },
    ]);
  });
});
