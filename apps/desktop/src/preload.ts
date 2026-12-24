/**
 * The only bridge from the web build to the desktop shell. The page runs
 * sandboxed, without Node.js; it can ask for exactly this and nothing
 * else (Electron security checklist, items 2–4).
 */
import { contextBridge, ipcRenderer } from "electron";

/** A screen or window to share, as the shell offers it (capture.ts). */
interface CaptureSource {
  id: string;
  name: string;
  kind: "screen" | "window";
  thumbnail: string;
}

/** The app's picker: given the sources and whether sound can be shared, the user's choice. */
type SourceChooser = (
  sources: CaptureSource[],
  audioAvailable: boolean,
) => Promise<{ id: string; audio: boolean } | undefined>;

let chooser: SourceChooser | undefined;
ipcRenderer.on("choose-source", (_event, requestId: string, sources: CaptureSource[], audio: boolean) => {
  const asked = chooser?.(sources, audio) ?? Promise.resolve(undefined);
  void asked
    .catch(() => undefined)
    .then((choice) => {
      ipcRenderer.send("source-chosen", requestId, choice);
    });
});

let toggleMute: (() => void) | undefined;
ipcRenderer.on("toggle-mute", () => {
  toggleMute?.();
});

contextBridge.exposeInMainWorld("nexusDesktop", {
  /**
   * Tells the shell the tray's labels and the call's state; resolves with
   * the mute shortcut as the keyboard shows it while it works, else undefined.
   */
  setDesktopState: (state: unknown): Promise<string | undefined> =>
    ipcRenderer.invoke("desktop-state", state) as Promise<string | undefined>,
  /** Sets what the tray's mute item and the mute shortcut do, replacing any earlier one. */
  onToggleMute: (next: (() => void) | undefined): void => {
    toggleMute = next;
  },
  /** Sets the picker that sharing a screen asks (the app's own), replacing any earlier one. */
  setSourceChooser: (next: SourceChooser | undefined): void => {
    chooser = next;
  },
  /** Opens the provider in its own window and resolves with the return address's fragment. */
  signInWithProvider: (authorizationUrl: string): Promise<string | undefined> =>
    ipcRenderer.invoke("provider-sign-in", authorizationUrl) as Promise<string | undefined>,
  /** Wraps the database key with the OS secret store; undefined where there is none. */
  protectKey: (key: Uint8Array): Promise<Uint8Array | undefined> =>
    ipcRenderer.invoke("protect-key", key) as Promise<Uint8Array | undefined>,
  /** Unwraps a key that protectKey wrapped. */
  unprotectKey: (sealed: Uint8Array): Promise<Uint8Array> =>
    ipcRenderer.invoke("unprotect-key", sealed) as Promise<Uint8Array>,
  /** Fetches a link preview's page or image directly, so the instance never sees the link. */
  fetchPreview: (
    url: string,
    kind: "page" | "image",
  ): Promise<{ contentType: string; bytes: Uint8Array } | undefined> =>
    ipcRenderer.invoke("fetch-preview", url, kind) as Promise<
      { contentType: string; bytes: Uint8Array } | undefined
    >,
});
