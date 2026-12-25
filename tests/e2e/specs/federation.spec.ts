/**
 * Two instances that federate (tests/federation/run.sh): Ruth's home is
 * other.test, where she runs a server; Alba's home is home.test. Alba
 * joins Ruth's server with its invite link, through her own instance,
 * reads the history from before she came, and the two chat, react and send
 * files, end-to-end encrypted across the instances, and call each other through
 * other.test's LiveKit. Then Ruth bans her. Kai (home.test) and Noor
 * (other.test) become friends across the instances and message each other
 * in a DM that Noor's instance hosts.
 */
import { readFile } from "node:fs/promises";

import { expect, test, type Page } from "@playwright/test";

import { expectAccessible } from "../src/accessibility.js";
import { react, requestFriend, sendMessage, shown, writeDownRecoveryPhrase } from "../src/messaging.js";
import { expectHome, field, fillAccount } from "../src/screens.js";
import { makeServer, openChannel } from "../src/servers.js";
import { settings } from "../src/settings.js";
import { expectCameraOf, expectCarried } from "../src/voice.js";

test.describe.configure({ mode: "serial" });

const { homeUrl, otherUrl, homeToken, otherToken } = settings.federation;

const people = {
  homeAdmin: {
    username: "admin",
    displayName: "Home Admin",
    email: "admin@home.test",
    password: "home admin password",
  },
  otherAdmin: {
    username: "admin",
    displayName: "Other Admin",
    email: "admin@other.test",
    password: "other admin password",
  },
  alba: {
    username: "alba",
    displayName: "Alba Visitor",
    email: "alba@home.test",
    password: "alba visiting password",
  },
  ruth: {
    username: "ruth",
    displayName: "Ruth Host",
    email: "ruth@other.test",
    password: "ruth hosting password",
  },
  kai: {
    username: "kai",
    displayName: "Kai Home",
    email: "kai@home.test",
    password: "kai at home password",
  },
  noor: {
    username: "noor",
    displayName: "Noor Other",
    email: "noor@other.test",
    password: "noor elsewhere password",
  },
};

type Person = (typeof people)[keyof typeof people];

/** Sets a fresh instance up through its setup wizard. */
async function setUp(
  page: Page,
  instance: { url: string; token: string; name: string },
  admin: Person,
): Promise<void> {
  const { url, token, name } = instance;
  expect(token, "the setup tokens must be set").not.toBe("");
  await page.goto(`${url}/`);
  await expect(page.getByTestId("setup-submit")).toBeVisible({ timeout: 30_000 });
  await expect(page.getByTestId("setup-http-warning")).toHaveCount(0); // a secure context
  await field(page, "Setup token").fill(token);
  await fillAccount(page, admin);
  await field(page, "Instance name").fill(name);
  await page.getByTestId("mode-open").click();
  await page.getByTestId("setup-submit").click();
  await expect(page.getByTestId("setup-go-login")).toBeVisible();
}

/** Signs `person` up on the instance at `url`, on a fresh device. */
async function signUp(page: Page, url: string, person: Person): Promise<void> {
  await page.goto(`${url}/`);
  await shown(page, "go-register").click();
  await fillAccount(page, person);
  await shown(page, "register-submit").click();
  await expectHome(page, person);
  await writeDownRecoveryPhrase(page);
}

/** Makes an invite link from the open server and returns it whole. */
async function inviteLink(page: Page): Promise<string> {
  await shown(page, "server-invites").click();
  await shown(page, "invite-create").click();
  const link = await shown(page, "invite-link").innerText({ timeout: 30_000 });
  await shown(page, "invites-back").click();
  return link.trim();
}

/** Expects `text` in the open channel. */
async function expectMessage(page: Page, text: string): Promise<void> {
  await expect(page.getByText(text, { exact: true }).filter({ visible: true })).toBeVisible({
    timeout: 60_000,
  });
}

test("both instances are set up", async ({ browser }) => {
  const [home, other] = await Promise.all([browser.newPage(), browser.newPage()]);
  await setUp(home, { url: homeUrl, token: homeToken, name: "Home" }, people.homeAdmin);
  await setUp(other, { url: otherUrl, token: otherToken, name: "Other" }, people.otherAdmin);
});

test("people of two instances share a server, end to end encrypted, until one is banned", async ({
  browser,
}) => {
  test.setTimeout(300_000);
  const contexts = await Promise.all([browser.newContext(), browser.newContext()]);
  const [alba, ruth] = await Promise.all(contexts.map((context) => context.newPage()));
  if (alba === undefined || ruth === undefined) {
    throw new Error("could not open the devices");
  }
  await signUp(ruth, otherUrl, people.ruth);
  await signUp(alba, homeUrl, people.alba);

  await joinAcross(alba, ruth);
  await chatAcross(alba, ruth);
  await sendFile(alba, ruth, "from-home.bin");
  await sendFile(ruth, alba, "from-other.bin");
  await shown(ruth, "channel-back").click();
  await shown(alba, "channel-back").click();
  await callAcross(alba, ruth);
  await ban(ruth, people.alba.displayName, "End of the test");
  // Alba's own instance hears of the ban and her server list drops it.
  await alba.goto(`${homeUrl}/servers`);
  await expect(alba.getByText(/not in any server yet/).filter({ visible: true })).toBeVisible({
    timeout: 60_000,
  });
  await Promise.all(contexts.map((context) => context.close()));
});

test("people of two instances become friends and message each other in a DM", async ({ browser }) => {
  test.setTimeout(300_000);
  const contexts = await Promise.all([browser.newContext(), browser.newContext()]);
  const [kai, noor] = await Promise.all(contexts.map((context) => context.newPage()));
  if (kai === undefined || noor === undefined) {
    throw new Error("could not open the devices");
  }
  await signUp(noor, otherUrl, people.noor);
  await signUp(kai, homeUrl, people.kai);

  // Kai asks Noor by her address; her instance shows the request as from kai@home.test.
  await requestFriend(kai, "noor@other.test");
  await expect(kai.getByText(/^Request sent to/).filter({ visible: true })).toBeVisible({ timeout: 30_000 });
  await shown(noor, "open-friends").click();
  await shown(noor, "accept-kai@home.test").click();
  await expectAccessible(noor);
  // Noor starts the DM, so other.test hosts it, once home.test says Kai takes DMs from her.
  await shown(noor, "message-kai@home.test").click();
  await expect(
    noor.getByText(/Messages here are end-to-end encrypted/).filter({ visible: true }),
  ).toBeVisible({
    timeout: 60_000,
  });
  await sendMessage(noor, "Hello across instances");

  // Kai's messages list it under other.test, and messaging Noor opens that DM.
  await kai.goto(`${homeUrl}/conversations`);
  await expect(kai.getByText(/On .?other\.test/).filter({ visible: true })).toBeVisible({ timeout: 60_000 });
  await expectAccessible(kai);
  await kai.goto(`${homeUrl}/friends`);
  await shown(kai, "message-noor@other.test").click();
  await expectMessage(kai, "Hello across instances");
  await sendMessage(kai, "Hi from home");
  await expectMessage(noor, "Hi from home");
  await Promise.all(contexts.map((context) => context.close()));
});

/** Ruth makes a server on other.test; Alba joins it from home.test with its link. */
async function joinAcross(alba: Page, ruth: Page): Promise<void> {
  await makeServer(ruth, "Across");
  await openChannel(ruth, "general");
  await sendMessage(ruth, "Before you came");
  await shown(ruth, "channel-back").click();
  const link = await inviteLink(ruth);
  expect(link).toMatch(/^https:\/\/other\.test\/invite\//);
  // Alba pastes the link in her own instance's app, which joins through it.
  await alba.goto(`${homeUrl}/join`);
  await shown(alba, "invite-code").fill(link);
  await shown(alba, "invite-look-up").click();
  await expect(alba.getByText(/On .?other\.test/).filter({ visible: true })).toBeVisible({ timeout: 30_000 });
  await expectAccessible(alba);
  await shown(alba, "invite-join").click();
  await expect(alba.getByRole("heading", { name: "Across" }).filter({ visible: true })).toBeVisible({
    timeout: 30_000,
  });
}

/** Alba reads the history, and the two chat and react across the instances. */
async function chatAcross(alba: Page, ruth: Page): Promise<void> {
  await openChannel(alba, "general");
  await expectMessage(alba, "Before you came");
  await sendMessage(alba, "Hello from home");
  await openChannel(ruth, "general");
  await expectMessage(ruth, "Hello from home");
  await expect(ruth.getByText(people.alba.displayName).filter({ visible: true }).first()).toBeVisible();

  await react(ruth, "Hello from home", "👍");
  await expect(
    alba.getByRole("button", { name: /^👍 1, from .*Ruth Host/ }).filter({ visible: true }),
  ).toBeVisible({
    timeout: 60_000,
  });
  await sendMessage(ruth, "Welcome over");
  await expectMessage(alba, "Welcome over");
  await expectAccessible(alba);
}

/**
 * `from` posts a file in the channel both have open, and `to` saves it
 * whole. It is over 1 MiB, more than instances hold in memory between them.
 */
async function sendFile(from: Page, to: Page, name: string): Promise<void> {
  const content = Buffer.alloc(3 * 1024 * 1024, name);
  const chooser = from.waitForEvent("filechooser");
  await shown(from, "attach-file").click();
  await (await chooser).setFiles({ name, mimeType: "application/octet-stream", buffer: content });
  await expect(from.getByText(new RegExp(name)).filter({ visible: true }).first()).toBeVisible();
  await shown(from, "composer-send").click();
  const received = to.getByRole("button", { name: new RegExp(name) }).filter({ visible: true });
  await expect(received).toBeVisible({ timeout: 60_000 });
  const download = to.waitForEvent("download");
  await received.click();
  const saved = await readFile(await (await download).path());
  expect(saved.equals(content), "the whole file arrived").toBe(true);
}

/** Opens the open server's voice channel `name` and joins its call. */
async function joinVoiceChannel(page: Page, name: string): Promise<void> {
  await page
    .getByRole("button", { name: new RegExp(`^\u2068?${name}\u2069? \\(voice\\)`) })
    .filter({ visible: true })
    .first()
    .click();
  await shown(page, "call-join").click();
  await expect(shown(page, "call-status")).toHaveText(/^Connected/, { timeout: 60_000 });
}

/**
 * The two call each other in the server's voice channel, through
 * other.test's LiveKit, end to end encrypted with the channel's keys.
 */
async function callAcross(alba: Page, ruth: Page): Promise<void> {
  await joinVoiceChannel(alba, "General");
  await joinVoiceChannel(ruth, "General");
  await expectCarried(alba, "through the server");
  await expectCarried(ruth, "through the server");
  await shown(ruth, "call-camera").click();
  await expectCameraOf(alba, people.ruth.displayName);
  await shown(alba, "call-camera").click();
  await expectCameraOf(ruth, people.alba.displayName);
  await expectAccessible(alba);
  await shown(alba, "call-leave").click();
  await shown(ruth, "call-leave").click();
  await shown(ruth, "voice-back").click();
}

/** From the open server, bans the member called `name`. */
async function ban(page: Page, name: string, reason: string): Promise<void> {
  await shown(page, "server-settings").click();
  await shown(page, "manage-members").click();
  // The Members screen's own row, not the settings screen's transfer list.
  await page
    .getByTestId(/^member-/)
    .filter({ hasText: name, visible: true })
    .first()
    .click();
  await shown(page, "member-reason").fill(reason);
  await shown(page, "member-ban").click();
  await shown(page, "member-ban-confirm").click();
  await expect(page.getByText(new RegExp(name)).filter({ visible: true })).toHaveCount(0, {
    timeout: 30_000,
  });
}
