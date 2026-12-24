import {
  addMembers,
  createGroup,
  createMember,
  joinFromWelcome,
  receive,
  updateKeys,
  type Group,
} from "../mls/engine.js";
import { historyKey } from "../history/archive.js";
import { callKey } from "./callKey.js";

const text = (value: string): Uint8Array => new TextEncoder().encode(value);

async function twoMembers(): Promise<[Group, Group]> {
  const ada = await createMember(text("@ada@example.com/d1"));
  const grace = await createMember(text("@grace@example.com/d1"));
  const added = await addMembers(await createGroup(text("g"), ada), [grace.keyPackage]);
  return [added.group, await joinFromWelcome(added.welcome ?? new Uint8Array(), grace)];
}

describe("call keys", () => {
  it("are the same for every member of the call's group", async () => {
    const [ada, grace] = await twoMembers();
    const room = text("channel:0195");

    const mine = await callKey(ada, room);

    expect(mine.key).toHaveLength(32);
    expect(mine.epoch).toBe(1n);
    expect(await callKey(grace, room)).toEqual(mine);
  });

  it("differ per call and from the history key", async () => {
    const [ada] = await twoMembers();
    const room = text("channel:0195");

    const { key } = await callKey(ada, room);

    expect((await callKey(ada, text("channel:0196"))).key).not.toEqual(key);
    expect(await historyKey(ada, room)).not.toEqual(key);
  });

  it("change when someone commits an empty update, for everyone", async () => {
    const [ada, grace] = await twoMembers();
    const room = text("conversation:0195");
    const before = await callKey(ada, room);

    const update = await updateKeys(ada);
    const received = await receive(grace, update.commit);
    const after = await callKey(update.group, room);

    expect(after.epoch).toBe(2n);
    expect(after.key).not.toEqual(before.key);
    expect(received.kind).toBe("commit");
    if (received.kind === "commit") {
      expect(await callKey(received.group, room)).toEqual(after);
    }
  });
});
