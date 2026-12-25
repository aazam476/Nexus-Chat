/**
 * The visual suite's screens and how to reach them: logging in, and every
 * server screen (visual.spec.ts runs them in each variant).
 */
import type { Dataset } from "@nexus-chat/fixtures";
import { expect, type Page } from "@playwright/test";

import type { FakeInstanceOptions } from "./fakeInstance.js";
import { serverId, voiceChannelId } from "./fakeServers.js";
import { matrixRooms } from "./imports.js";
import { shown, writeDownRecoveryPhrase } from "./messaging.js";
import { field } from "./screens.js";

/** A screen and how to get there from a fresh start. */
export interface Screen {
  name: string;
  instance?: FakeInstanceOptions;
  open: (page: Page, dataset: Dataset) => Promise<void>;
}

/** Logs in and waits for the home screen's final layout. */
export async function logIn(page: Page): Promise<void> {
  await page.goto("/");
  await field(page, "Username or email").fill("someone");
  await field(page, "Password").fill("a long password");
  await page.getByTestId("login-submit").click();
  await expect(page.getByTestId("presence")).toBeVisible();
  // Encryption setup finishes after the screen appears; wait for its
  // result and the last control, so the screen has its final layout.
  await expect(page.getByTestId("messaging-next-step")).toBeVisible();
  await expect(page.getByTestId("logout")).toBeVisible();
}

/** Sets encryption up, then opens the servers list. */
async function openServers(page: Page): Promise<void> {
  await logIn(page);
  await writeDownRecoveryPhrase(page);
  await shown(page, "open-servers").click();
  await expect(shown(page, `server-${serverId}`)).toBeVisible();
}

/**
 * Opens the import screen and picks Matrix room exports made from the
 * dataset's channels and messages, so the review lists them.
 */
async function openImport(page: Page, dataset: Dataset): Promise<void> {
  await openServers(page);
  await shown(page, "server-import").click();
  const rooms = matrixRooms(dataset);
  const chooser = page.waitForEvent("filechooser");
  await shown(page, "import-choose").click();
  await (await chooser).setFiles(rooms);
  await expect(shown(page, "import-start")).toBeVisible();
}

/** Opens the server's screen, with its channels and their unread counts. */
async function openServer(page: Page, dataset: Dataset): Promise<void> {
  await openServers(page);
  await shown(page, `server-${serverId}`).click();
  await expect(page.getByText(dataset.servers.textChannels[0]?.topic ?? "").first()).toBeAttached();
  await expect(shown(page, "server-settings")).toBeVisible();
}

/** Opens one part of the server's settings, waiting for `ready` to show. */
function serverSettings(testID: string, ready: (dataset: Dataset) => string): Screen["open"] {
  return async (page, dataset) => {
    await openServer(page, dataset);
    await shown(page, "server-settings").click();
    await shown(page, testID).click();
    await expect(page.getByText(ready(dataset)).filter({ visible: true }).first()).toBeVisible();
  };
}

/**
 * Opens the server's members, waiting for the last one's row: their name
 * alone is not enough, since the settings screen underneath lists them too.
 */
function serverMembers(): Screen["open"] {
  return async (page, dataset) => {
    await openServer(page, dataset);
    await shown(page, "server-settings").click();
    await shown(page, "manage-members").click();
    await expect(shown(page, `member-${dataset.messaging.contacts.at(-1)?.id ?? ""}`)).toBeVisible();
  };
}

/** Every server screen, each on an instance with messaging and servers. */
export const serverScreens = (
  [
    { name: "servers", open: openServers },
    { name: "import", open: openImport },
    { name: "server", open: openServer },
    {
      name: "voice-channel",
      open: async (page, dataset) => {
        await openServer(page, dataset);
        await shown(page, `channel-${voiceChannelId}`).click();
        await expect(shown(page, "call-lobby")).toBeVisible();
      },
    },
    {
      name: "notifications",
      open: async (page, dataset) => {
        await openServer(page, dataset);
        await shown(page, "open-notifications").click();
        await expect(shown(page, "notification-level-0")).toBeVisible();
        await expect(page.getByText(/^Muted until/).filter({ visible: true })).toBeVisible();
      },
    },
    {
      name: "server-settings",
      open: async (page, dataset) => {
        await openServer(page, dataset);
        await shown(page, "server-settings").click();
        await expect(shown(page, "manage-members")).toBeVisible();
        await expect(page.getByText("Transfer ownership").filter({ visible: true })).toBeVisible();
      },
    },
    {
      name: "server-channels",
      open: serverSettings("manage-channels", (data) => data.servers.categories[1]),
    },
    { name: "server-roles", open: serverSettings("manage-roles", () => "@everyone") },
    {
      name: "server-emoji",
      open: serverSettings("manage-emoji", (data) => `:${data.servers.emoji[0] ?? ""}:`),
    },
    {
      name: "server-members",
      open: serverMembers(),
    },
    {
      name: "server-member",
      open: async (page, dataset) => {
        await serverMembers()(page, dataset);
        await page
          .getByTestId(/^member-0195/)
          .filter({ visible: true })
          .last()
          .click();
        await expect(shown(page, "member-ban")).toBeVisible();
      },
    },
    {
      name: "server-reports",
      open: serverSettings(
        "manage-reports",
        () => "This report could not be verified: the server's receipt is missing or altered.",
      ),
    },
    {
      name: "server-bans",
      // Each ban's button: the names alone also show on the settings screen underneath.
      open: serverSettings("manage-bans", () => "Lift the ban"),
    },
    { name: "server-audit-log", open: serverSettings("manage-audit-log", (data) => data.user.displayName) },
  ] satisfies Screen[]
).map((screen): Screen => ({ ...screen, instance: { messaging: true, servers: true } }));
