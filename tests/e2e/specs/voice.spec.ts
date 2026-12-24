/**
 * The release gate's call test (spec §7.4): two people call each other in
 * their DM, one turns the camera on and the other sees it, end-to-end
 * encrypted. The admin then sends every call through LiveKit while the
 * call goes on, and the picture keeps coming over the new transport.
 * Runs after the web project, which created the admin.
 */
import { expect, test, type Page } from "@playwright/test";

import { expectAccessible } from "../src/accessibility.js";
import { becomeFriends, shown, signUpForMessaging } from "../src/messaging.js";
import { logIn } from "../src/screens.js";
import { accounts } from "../src/settings.js";
import { expectCameraOf, expectCarried, joinConversationCall } from "../src/voice.js";

/** The admin opens the Admin panel, where calls are set up. */
async function openAdmin(page: Page): Promise<void> {
  await page.goto("/");
  await logIn(page, accounts.admin);
  await page.getByTestId("go-admin").click();
}

/** On the Admin panel, sets how calls connect: 0 is Auto, 1 always through the server, 2 always direct. */
async function setVoiceMode(page: Page, option: 0 | 1 | 2): Promise<void> {
  await shown(page, `voice-mode-${String(option)}`).click();
  await expect(shown(page, `voice-mode-${String(option)}`)).toHaveText(/^✓/);
}

test("two people call each other, end to end encrypted, in every voice mode", async ({ browser }) => {
  test.setTimeout(300_000);
  const contexts = await Promise.all([browser.newContext(), browser.newContext(), browser.newContext()]);
  const [pia, kai, admin] = await Promise.all(contexts.map((context) => context.newPage()));
  if (pia === undefined || kai === undefined || admin === undefined) {
    throw new Error("could not open the devices");
  }
  await signUpForMessaging(pia, accounts.pia);
  await signUpForMessaging(kai, accounts.kai);
  await becomeFriends({ page: pia, account: accounts.pia }, { page: kai, account: accounts.kai });

  await joinConversationCall(pia);
  await joinConversationCall(kai);
  await expectCarried(pia, "directly between you");
  await shown(pia, "call-camera").click();
  await expectCameraOf(kai, accounts.pia.displayName);
  await expectAccessible(kai);

  // Moving every call to LiveKit takes this one along, without leaving it.
  await openAdmin(admin);
  await setVoiceMode(admin, 1);
  await expectCarried(pia, "through the server");
  await expectCarried(kai, "through the server");
  await expectCameraOf(kai, accounts.pia.displayName);

  await shown(kai, "call-leave").click();
  await expect(shown(kai, "call-join")).toBeVisible();
  await shown(pia, "call-leave").click();
  await expect(shown(pia, "call-join")).toBeVisible();

  // Always direct: a new call goes peer to peer whatever its size.
  await setVoiceMode(admin, 2);
  await joinConversationCall(kai);
  await joinConversationCall(pia);
  await expectCarried(kai, "directly between you");
  await shown(kai, "call-camera").click();
  await expectCameraOf(pia, accounts.kai.displayName);
  await shown(kai, "call-leave").click();
  await shown(pia, "call-leave").click();
  await setVoiceMode(admin, 0);
  await Promise.all(contexts.map((context) => context.close()));
});
