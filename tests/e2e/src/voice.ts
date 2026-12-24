/** Steps of the call test: joining a call and checking what the other side receives. */
import { expect, type Page } from "@playwright/test";

import { shown } from "./messaging.js";

/** Joins the call of the open conversation, starting it if nobody is in it yet. */
export async function joinConversationCall(page: Page): Promise<void> {
  const call = shown(page, "conversation-call");
  const join = shown(page, "call-join");
  // The call shows by itself once someone is in it; until then the header has a link to it.
  await expect(call.or(join)).toBeVisible({ timeout: 30_000 });
  if (await call.isVisible()) {
    await call.click();
  }
  await join.click();
  await expect(shown(page, "call-status")).toHaveText(/^Connected/, { timeout: 30_000 });
}

/** Waits until the call says it is carried `how`: "directly between you" or "through the server". */
export async function expectCarried(page: Page, how: string): Promise<void> {
  await expect(shown(page, "call-status")).toContainText(how, { timeout: 60_000 });
  await expect(shown(page, "call-status")).toContainText("end-to-end encrypted");
}

/**
 * Waits until `page` plays `name`'s camera: its video has a picture and its
 * time moves on. Frames that did not decrypt would never decode.
 */
export async function expectCameraOf(page: Page, name: string): Promise<void> {
  // The app isolates names for right-to-left text, so the label holds the name with marks around it.
  const video = page
    .locator(`video[aria-label*="${name}"][aria-label$="'s camera"]`)
    .filter({ visible: true });
  await expect
    .poll(
      () =>
        video.first().evaluate(async (element: HTMLVideoElement) => {
          const before = element.currentTime;
          await new Promise((resolve) => setTimeout(resolve, 500));
          return element.videoWidth > 0 && element.currentTime > before;
        }),
      { timeout: 60_000 },
    )
    .toBe(true);
}
