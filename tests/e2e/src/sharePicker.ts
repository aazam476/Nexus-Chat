/**
 * The desktop app's screen picker in a plain browser, for the visual
 * checks: a stand-in for the shell's bridge (apps/desktop/src/preload.ts).
 */
import type { Dataset } from "@nexus-chat/fixtures";
import { expect, type Page } from "@playwright/test";

/** A plain 16×9 picture, standing in for the OS's thumbnails. */
const thumbnail =
  "data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAABAAAAAJCAIAAAC0SDtlAAAAE0lEQVR4nGOIyu4hCTGMahgUGgA1rr2RPA2uJgAAAABJRU5ErkJggg==";

/**
 * The desktop app's screen picker, as its shell asks for it
 * (apps/desktop/src/capture.ts): a stand-in for the shell's bridge hands
 * the app screens and windows named after the dataset, some without a
 * picture, with the sound on offer.
 */
export async function openSharePicker(page: Page, dataset: Dataset): Promise<void> {
  await page.addInitScript(() => {
    const shell = globalThis as { nexusDesktop?: unknown; nexusChooser?: unknown };
    shell.nexusDesktop = {
      setSourceChooser: (chooser: unknown) => {
        shell.nexusChooser = chooser;
      },
    };
  });
  await page.goto("/");
  const windows = [
    dataset.servers.name,
    dataset.messaging.groupName,
    ...dataset.servers.textChannels.map((c) => c.name),
  ];
  const sources = [
    { id: "screen:1:0", name: dataset.servers.description, kind: "screen", thumbnail },
    ...windows.map((name, index) => ({
      id: `window:${String(index)}:0`,
      name,
      kind: "window",
      thumbnail: index % 2 === 0 ? thumbnail : "",
    })),
  ];
  await expect
    .poll(() => page.evaluate(() => typeof (globalThis as { nexusChooser?: unknown }).nexusChooser))
    .toBe("function");
  await page.evaluate((offered) => {
    const chooser = (globalThis as { nexusChooser?: (s: unknown, audio: boolean) => Promise<unknown> })
      .nexusChooser;
    void chooser?.(offered, true);
  }, sources);
  await expect(page.getByTestId("share-cancel").filter({ visible: true })).toBeVisible();
}
