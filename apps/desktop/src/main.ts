/**
 * The desktop app (spec §2): a window around the bundled web build, served
 * from the `app://nexus-chat` origin so that the browser APIs the app needs
 * (WebCrypto, IndexedDB) treat it as a secure context, with the desktop's
 * own features: the screen and window picker, the tray and push to talk.
 */
import {
  app,
  BrowserWindow,
  desktopCapturer,
  ipcMain,
  net,
  protocol,
  safeStorage,
  session,
  shell,
  webContents,
  type WebContents,
} from "electron";
import { randomUUID } from "node:crypto";
import { release } from "node:os";
import path from "node:path";
import { pathToFileURL } from "node:url";

import {
  captureAnswer,
  describeSources,
  offeredSources,
  once,
  permissionAllowed,
  systemAudioAvailable,
  type CaptureSource,
} from "./capture";
import { appOrigin, contentTypeFor, fileFor } from "./files";
import { protectKey, unprotectKey } from "./keyProtection";
import { fetchPreviewResource } from "./previews";
import { assetsDirectory, handleTray } from "./shellTray";
import {
  contentSecurityPolicy,
  isAppAddress,
  isExternalLink,
  isWebPage,
  providerReturnFragment,
} from "./navigation";

protocol.registerSchemesAsPrivileged([
  { scheme: "app", privileges: { standard: true, secure: true, supportFetchAPI: true } },
]);

/** Where the web build is: next to the app when packaged, or the client's build in development. */
function webDirectory(): string {
  return (
    process.env.NEXUS_WEB_DIR ??
    (app.isPackaged ? path.join(process.resourcesPath, "web") : path.join(__dirname, "../../client/dist"))
  );
}

function serveWebBuild(): void {
  const directory = webDirectory();
  protocol.handle("app", async (request) => {
    const file = fileFor(request.url, directory);
    const response = await net.fetch(pathToFileURL(file).toString());
    return new Response(response.body, {
      headers: { "Content-Type": contentTypeFor(file), "Content-Security-Policy": contentSecurityPolicy },
    });
  });
}

/** The app's window, while it is open. */
let mainWindow: BrowserWindow | undefined;

function createWindow(): BrowserWindow {
  const window = new BrowserWindow({
    title: "Nexus Chat",
    icon: path.join(assetsDirectory, "icon.png"),
    width: 1100,
    height: 760,
    webPreferences: {
      preload: path.join(__dirname, "preload.js"),
      contextIsolation: true,
      sandbox: true,
      nodeIntegration: false,
    },
  });
  window.webContents.setWindowOpenHandler(({ url }) => {
    if (isExternalLink(url)) {
      void shell.openExternal(url);
    }
    return { action: "deny" };
  });
  window.webContents.on("will-navigate", (event, url) => {
    if (!isAppAddress(url)) {
      event.preventDefault();
    }
  });
  window.on("closed", () => {
    mainWindow = undefined;
  });
  mainWindow = window;
  void window.loadURL(`${appOrigin}/`);
  return window;
}

/**
 * Provider sign-in (ADR 0016): the provider opens in its own window, and
 * when the instance redirects it to the return address, the window closes
 * and the fragment goes to the app, which finishes the sign-in.
 */
function handleProviderSignIn(): void {
  ipcMain.handle("provider-sign-in", (event, authorizationUrl: unknown) => {
    if (typeof authorizationUrl !== "string" || !isWebPage(authorizationUrl)) {
      return Promise.resolve(undefined);
    }
    const parent = BrowserWindow.fromWebContents(event.sender) ?? undefined;
    const window = new BrowserWindow({
      parent,
      modal: true,
      width: 520,
      height: 700,
      webPreferences: { sandbox: true, contextIsolation: true },
    });
    return new Promise<string | undefined>((resolve) => {
      const check = (navigation: Electron.Event, url: string): void => {
        const fragment = providerReturnFragment(url);
        if (fragment !== undefined) {
          navigation.preventDefault();
          resolve(fragment);
          window.close();
        }
      };
      window.webContents.on("will-redirect", check);
      window.webContents.on("will-navigate", check);
      window.on("closed", () => {
        resolve(undefined); // closed by the user; a resolved promise ignores a second answer
      });
      void window.loadURL(authorizationUrl);
    });
  });
}

/**
 * Database-key wrapping for the web build (keyProtection.ts). Only the
 * app's own pages may ask; a provider's window never can.
 */
function handleKeyProtection(): void {
  const fromApp = (event: Electron.IpcMainInvokeEvent): boolean => isAppAddress(event.senderFrame?.url ?? "");
  ipcMain.handle("protect-key", (event, key: unknown) => {
    if (!fromApp(event)) {
      throw new Error("only the app may protect keys");
    }
    return protectKey(safeStorage, key);
  });
  ipcMain.handle("unprotect-key", (event, sealed: unknown) => {
    if (!fromApp(event)) {
      throw new Error("only the app may unprotect keys");
    }
    return unprotectKey(safeStorage, sealed);
  });
}

/**
 * Link previews (previews.ts): the app's own pages may ask the shell to
 * fetch a page or image, which it does directly, as a browser would.
 */
function handlePreviews(): void {
  ipcMain.handle("fetch-preview", (event, url: unknown, kind: unknown) => {
    if (!isAppAddress(event.senderFrame?.url ?? "")) {
      throw new Error("only the app may fetch previews");
    }
    return fetchPreviewResource((address, init) => net.fetch(address, init), url, kind);
  });
}

/** Asks the app's page which source to share; undefined when it cannot or the user cancels. */
function askForSource(contents: WebContents, sources: CaptureSource[], audio: boolean): Promise<unknown> {
  const requestId = randomUUID();
  return new Promise((resolve) => {
    const answer = (event: Electron.IpcMainEvent, answered: unknown, choice: unknown): void => {
      if (event.sender === contents && answered === requestId) {
        ipcMain.removeListener("source-chosen", answer);
        resolve(choice);
      }
    };
    ipcMain.on("source-chosen", answer);
    contents.once("destroyed", () => {
      ipcMain.removeListener("source-chosen", answer);
      resolve(undefined);
    });
    contents.send("choose-source", requestId, sources, audio);
  });
}

/**
 * Permissions (capture.ts) and screen sharing: getDisplayMedia from an app
 * page shows the app's own picker with the screens and windows the OS
 * offers, and shares what the user picks.
 */
function handleCapture(): void {
  const { defaultSession } = session;
  defaultSession.setPermissionRequestHandler((contents, permission, callback, details) => {
    const mediaTypes = "mediaTypes" in details ? (details.mediaTypes ?? []) : [];
    callback(permissionAllowed(permission, details.requestingUrl || contents.getURL(), mediaTypes));
  });
  defaultSession.setPermissionCheckHandler((_contents, permission, requestingOrigin) =>
    permissionAllowed(permission, requestingOrigin),
  );
  const audio = systemAudioAvailable(process.platform, release());
  defaultSession.setDisplayMediaRequestHandler((request, reply) => {
    const callback = once(reply); // Electron throws on a second answer, e.g. after the window closed
    const contents = request.frame === null ? undefined : webContents.fromFrame(request.frame);
    if (contents === undefined || !isAppAddress(request.frame?.url ?? "")) {
      callback({});
      return;
    }
    const get = () =>
      desktopCapturer.getSources({ types: ["screen", "window"], thumbnailSize: { width: 320, height: 180 } });
    void offeredSources(get, (milliseconds) => new Promise((resolve) => setTimeout(resolve, milliseconds)))
      .then(async (sources) => {
        const choice = await askForSource(contents, describeSources(sources), audio);
        callback(captureAnswer(sources, choice, audio));
      })
      .catch(() => {
        callback({});
      });
  });
}

void app.whenReady().then(() => {
  handleCapture();
  serveWebBuild();
  handleProviderSignIn();
  handleKeyProtection();
  handlePreviews();
  handleTray(() => mainWindow);
  createWindow();
  app.on("activate", () => {
    if (mainWindow === undefined) {
      createWindow();
    } else {
      mainWindow.show();
    }
  });
});

app.on("window-all-closed", () => {
  if (process.platform !== "darwin") {
    app.quit();
  }
});
