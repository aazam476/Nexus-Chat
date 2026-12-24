/**
 * Wires the tray and the mute shortcut (tray.ts) to Electron: the page's
 * state comes in over "desktop-state", and choosing mute in the tray or
 * pressing the shortcut sends "toggle-mute" back to the page.
 */
import { app, globalShortcut, ipcMain, Menu, nativeImage, Tray, type BrowserWindow } from "electron";
import path from "node:path";

import { isAppAddress } from "./navigation";
import {
  closeHides,
  muteShortcut,
  parseDesktopState,
  shortcutLabel,
  trayIconFile,
  trayItems,
  type DesktopState,
  type TrayAction,
} from "./tray";

/** Where the icons are: next to the compiled shell (assets/, see scripts/icons.mjs). */
export const assetsDirectory = path.join(__dirname, "..", "assets");

/** The tray, the shortcut and hiding on close, for the app's one window. */
export function handleTray(window: () => BrowserWindow | undefined): void {
  let tray: Tray | undefined;
  const quitting = { now: false };
  const act = trayActions(window, quitting);
  ipcMain.handle("desktop-state", (event, value: unknown) => {
    const state = parseDesktopState(value);
    if (state === undefined || !isAppAddress(event.senderFrame?.url ?? "")) {
      return Promise.resolve(undefined);
    }
    tray ??= createTray(() => {
      act("open");
    });
    showMenu(tray, state, act);
    return Promise.resolve(
      shortcut(state, () => {
        act("toggle-mute");
      }),
    );
  });
  app.on("before-quit", () => {
    quitting.now = true;
  });
  app.on("will-quit", () => {
    globalShortcut.unregisterAll();
  });
  app.on("browser-window-created", (_event, created) => {
    created.on("close", (event) => {
      if (created === window() && tray !== undefined && closeHides(process.platform, quitting.now)) {
        event.preventDefault();
        created.hide();
      }
    });
  });
}

/** What each tray item does. */
function trayActions(
  window: () => BrowserWindow | undefined,
  quitting: { now: boolean },
): (action: TrayAction) => void {
  return (action) => {
    const current = window();
    if (action === "open") {
      current?.show();
      current?.focus();
    } else if (action === "toggle-mute") {
      current?.webContents.send("toggle-mute");
    } else {
      quitting.now = true;
      app.quit();
    }
  };
}

/** The tray's tooltip and menu for the page's state. */
function showMenu(tray: Tray, state: DesktopState, act: (action: TrayAction) => void): void {
  tray.setToolTip(state.labels.tooltip);
  const items = trayItems(state).map((item) => ({
    label: item.label,
    click: () => {
      act(item.action);
    },
  }));
  tray.setContextMenu(Menu.buildFromTemplate(items));
}

function createTray(show: () => void): Tray {
  const icon = nativeImage.createFromPath(path.join(assetsDirectory, trayIconFile(process.platform)));
  const tray = new Tray(icon);
  tray.on("click", show);
  return tray;
}

/**
 * Registers the mute shortcut during a call and drops it after; resolves
 * with how the keyboard shows it, or undefined when there is no call or
 * another app holds it.
 */
function shortcut(state: DesktopState, toggle: () => void): string | undefined {
  if (state.call === undefined) {
    globalShortcut.unregister(muteShortcut);
    return undefined;
  }
  const held = globalShortcut.isRegistered(muteShortcut) || globalShortcut.register(muteShortcut, toggle);
  return held ? shortcutLabel(process.platform) : undefined;
}
