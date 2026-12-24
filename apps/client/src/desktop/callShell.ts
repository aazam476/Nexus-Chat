/**
 * The desktop shell's tray and mute shortcut (apps/desktop/src/tray.ts):
 * the app tells the shell the tray's labels and whether a call is on and
 * muted, and the shell asks the app to mute or unmute.
 */
import { useSyncExternalStore } from "react";

/** The tray's words, translated. */
export interface TrayLabels {
  tooltip: string;
  open: string;
  mute: string;
  unmute: string;
  quit: string;
}

/** What the app tells the shell. */
export interface DesktopState {
  labels: TrayLabels;
  call?: { muted: boolean };
}

/** The part of the desktop bridge (apps/desktop/src/preload.ts) the tray uses. */
export interface DesktopCallShell {
  /** Resolves with the mute shortcut as the keyboard shows it while the shell holds it. */
  setDesktopState: (state: DesktopState) => Promise<string | undefined>;
  onToggleMute: (toggle: (() => void) | undefined) => void;
}

/** The desktop shell's tray bridge, when the app runs in it. */
export function desktopCallShell(): DesktopCallShell | undefined {
  const bridge = (globalThis as { nexusDesktop?: Partial<DesktopCallShell> }).nexusDesktop;
  return typeof bridge?.setDesktopState === "function" && typeof bridge.onToggleMute === "function"
    ? (bridge as DesktopCallShell)
    : undefined;
}

let shortcut: string | undefined;
const listeners = new Set<() => void>();

/** Records the shortcut the shell holds now, for the call controls. */
export function setMuteShortcut(next: string | undefined): void {
  if (next !== shortcut) {
    shortcut = next;
    for (const listener of listeners) {
      listener();
    }
  }
}

/** The mute shortcut while the shell holds it (during a call, in the desktop app). */
export function useMuteShortcut(): string | undefined {
  return useSyncExternalStore(
    (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    () => shortcut,
    () => undefined,
  );
}
