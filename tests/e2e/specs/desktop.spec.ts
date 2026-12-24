/**
 * The desktop app (spec §7.2) against the instance the web test set up:
 * pick the instance, log in, confirm the page cannot reach Node.js or
 * leave the app, share a screen through the app's own picker, and hold the
 * mute shortcut only during a call. Needs `pnpm --filter @nexus-chat/desktop build` and the
 * client's web build first.
 */
import { _electron as electron, expect, test, type ElectronApplication, type Page } from "@playwright/test";
import { mkdtemp } from "node:fs/promises";
import { createRequire } from "node:module";
import { tmpdir } from "node:os";
import path from "node:path";
import { getuid } from "node:process";
import { fileURLToPath } from "node:url";

import { expectAccessible } from "../src/accessibility.js";
import { field, logIn } from "../src/screens.js";
import { accounts, settings } from "../src/settings.js";

const desktopDirectory = fileURLToPath(new URL("../../../apps/desktop/", import.meta.url));

let app: ElectronApplication;
let appWindow: Page;

test.describe.configure({ mode: "serial" });
test.skip(!settings.desktop, "set NEXUS_E2E_DESKTOP=1 to run the desktop test");

test.beforeAll(async () => {
  // The electron package's main export is the path of its binary.
  const executablePath = createRequire(desktopDirectory)("electron") as string;
  // Chromium's sandbox cannot start as root (containers); CI runs as a normal user.
  const sandbox = getuid?.() === 0 ? ["--no-sandbox"] : [];
  // A new profile each run, so the app starts as on first install.
  const profile = await mkdtemp(path.join(tmpdir(), "nexus-desktop-"));
  app = await electron.launch({
    executablePath,
    args: [...sandbox, `--user-data-dir=${profile}`, desktopDirectory],
  });
  appWindow = await app.firstWindow();
});

test.afterAll(async () => {
  await app.close();
});

test("picks the instance and logs in", async () => {
  await expect(appWindow.getByRole("heading", { name: "Connect to an instance" })).toBeVisible();
  await expectAccessible(appWindow);
  await field(appWindow, "Instance address").fill(settings.baseUrl);
  await appWindow.getByTestId("connect").click();

  await logIn(appWindow, accounts.member);
  expect(appWindow.url()).toBe("app://nexus-chat/home");
});

/** Starts sharing a screen from the page; resolves with the number of video tracks, or the error's name. */
function startSharing(page: Page): Promise<number | string> {
  return page.evaluate(async () => {
    try {
      const stream = await navigator.mediaDevices.getDisplayMedia({ video: true });
      const tracks = stream.getVideoTracks().length;
      for (const track of stream.getTracks()) {
        track.stop();
      }
      return tracks;
    } catch (error) {
      return error instanceof Error ? error.name : "error";
    }
  });
}

test("shares a screen the user picks in the app's own picker", async () => {
  const sharing = startSharing(appWindow);
  await expect(appWindow.getByRole("heading", { name: "Share your screen" })).toBeVisible({
    timeout: 30_000,
  });
  await expect(appWindow.getByRole("heading", { name: "Screens" })).toBeVisible();
  await expectAccessible(appWindow);
  await appWindow
    .getByTestId(/^share-source-screen:/)
    .first()
    .click();
  expect(await sharing).toBe(1);
  await expect(appWindow.getByRole("heading", { name: "Share your screen" })).toHaveCount(0);
  await expect(appWindow.getByTestId("presence")).toBeVisible(); // the app is back as it was
  expect(appWindow.url()).toBe("app://nexus-chat/home");
});

test("shares nothing when the picker is cancelled", async () => {
  const sharing = startSharing(appWindow);
  await appWindow.getByTestId("share-cancel").click({ timeout: 30_000 });
  expect(await sharing).not.toBe(1);
});

/** What the page tells the shell about the tray, as DesktopCallShell does; resolves with the shell's answer. */
function tellShell(page: Page, state: unknown): Promise<string | null> {
  return page.evaluate(async (told) => {
    const bridge = (
      globalThis as { nexusDesktop?: { setDesktopState?: (s: unknown) => Promise<string | undefined> } }
    ).nexusDesktop;
    return (await bridge?.setDesktopState?.(told)) ?? null;
  }, state);
}

test("holds the mute shortcut only during a call, and the tray's mute reaches the page", async () => {
  const labels = { tooltip: "Nexus Chat", open: "Open", mute: "Mute", unmute: "Unmute", quit: "Quit" };
  const held = () =>
    app.evaluate(({ globalShortcut }) => globalShortcut.isRegistered("CommandOrControl+Shift+M"));
  expect(await held()).toBe(false); // signed in, not in a call
  expect(await tellShell(appWindow, { labels, call: { muted: false } })).toBe("Ctrl+Shift+M");
  expect(await held()).toBe(true);

  await appWindow.evaluate(() => {
    const shell = globalThis as {
      nexusDesktop?: { onToggleMute?: (f: () => void) => void };
      toggled?: number;
    };
    shell.toggled = 0;
    shell.nexusDesktop?.onToggleMute?.(() => {
      shell.toggled = (shell.toggled ?? 0) + 1;
    });
  });
  await app.evaluate(({ BrowserWindow }) => {
    BrowserWindow.getAllWindows()[0]?.webContents.send("toggle-mute");
  });
  await expect.poll(() => appWindow.evaluate(() => (globalThis as { toggled?: number }).toggled)).toBe(1);

  expect(await tellShell(appWindow, { labels })).toBeNull();
  expect(await held()).toBe(false);
  expect(await tellShell(appWindow, { labels: { ...labels, quit: "" }, call: { muted: false } })).toBeNull();
  expect(await held()).toBe(false);
  await appWindow.reload(); // hands the app back its own mute handler
});

test("the page has no Node.js and cannot navigate away", async () => {
  expect(await appWindow.evaluate(() => typeof (globalThis as { require?: unknown }).require)).toBe(
    "undefined",
  );
  expect(
    await appWindow.evaluate(
      () =>
        typeof (globalThis as { nexusDesktop?: { signInWithProvider?: unknown } }).nexusDesktop
          ?.signInWithProvider,
    ),
  ).toBe("function");

  await appWindow.evaluate(() => {
    window.location.href = "https://example.com/";
  });
  await appWindow.waitForTimeout(500); // a navigation that is allowed would have started by now
  expect(appWindow.url()).toBe("app://nexus-chat/home");
});
