/**
 * The tray and the mute shortcut (ADR 0020). The page tells the shell its
 * labels, in the user's language, and whether a call is on and muted; the
 * shell turns that into the tray's menu and, during a call only, a global
 * shortcut that mutes or unmutes from any app. Electron's shortcuts see a
 * key going down but not coming up, so the shortcut toggles; holding the
 * talk key to talk works inside the window (push to talk).
 */

/** The tray's words, as the page translates them. */
export interface TrayLabels {
  /** The tray's tooltip, e.g. the app's name. */
  tooltip: string;
  open: string;
  mute: string;
  unmute: string;
  quit: string;
}

/** What the page tells the shell. */
export interface DesktopState {
  labels: TrayLabels;
  /** The call the user is in, if any. */
  call?: { muted: boolean };
}

/** What a tray item does when chosen. */
export type TrayAction = "open" | "toggle-mute" | "quit";

/** The global shortcut that mutes or unmutes during a call. */
export const muteShortcut = "CommandOrControl+Shift+M";

const labelKeys = ["tooltip", "open", "mute", "unmute", "quit"] as const;

/** The page's message, when it is one; anything else is ignored. Labels are cut to 100 characters. */
export function parseDesktopState(value: unknown): DesktopState | undefined {
  if (typeof value !== "object" || value === null) {
    return undefined;
  }
  const { labels, call } = value as { labels?: unknown; call?: unknown };
  if (typeof labels !== "object" || labels === null) {
    return undefined;
  }
  const given = labels as Record<string, unknown>;
  const parsed: Partial<TrayLabels> = {};
  for (const key of labelKeys) {
    const label = given[key];
    if (typeof label !== "string" || label.trim() === "") {
      return undefined;
    }
    parsed[key] = label.slice(0, 100);
  }
  if (call === undefined || call === null) {
    return { labels: parsed as TrayLabels };
  }
  const muted = (call as { muted?: unknown }).muted;
  return typeof muted === "boolean" ? { labels: parsed as TrayLabels, call: { muted } } : undefined;
}

/** The tray's menu: open the window, mute or unmute during a call, quit. */
export function trayItems(state: DesktopState): { label: string; action: TrayAction }[] {
  const { labels, call } = state;
  return [
    { label: labels.open, action: "open" },
    ...(call === undefined
      ? []
      : [{ label: call.muted ? labels.unmute : labels.mute, action: "toggle-mute" as const }]),
    { label: labels.quit, action: "quit" },
  ];
}

/** The shortcut as the user's keyboard shows it. */
export function shortcutLabel(platform: NodeJS.Platform): string {
  return platform === "darwin" ? "⌘⇧M" : "Ctrl+Shift+M";
}

/**
 * Whether closing the window hides it to the tray instead of quitting: on
 * Windows and macOS, where the tray (or the Dock) always brings it back.
 * Linux desktops may hide tray icons (GNOME), so there closing quits.
 */
export function closeHides(platform: NodeJS.Platform, quitting: boolean): boolean {
  return !quitting && (platform === "win32" || platform === "darwin");
}

/** The tray picture: a template image on macOS, which tints it, the color icon elsewhere. */
export function trayIconFile(platform: NodeJS.Platform): string {
  return platform === "darwin" ? "trayTemplate.png" : "icon-32.png";
}
