/**
 * What the desktop shell lets pages capture (spec §7.2, M11): only the
 * app's own pages may use the microphone, the camera, the screen and
 * notifications, and only after the app has asked; a provider's sign-in
 * window or any other page gets nothing. Sharing a screen or a window goes
 * through the app's own picker, which the shell fills with what the OS
 * offers.
 */
import { isAppAddress } from "./navigation";

/** The permissions an app page may be given. */
const appPermissions = new Set(["media", "display-capture", "notifications", "fullscreen"]);

/** Whether a page at `url` may have `permission`; media only for audio and video. */
export function permissionAllowed(
  permission: string,
  url: string,
  mediaTypes: readonly string[] = [],
): boolean {
  if (!isAppAddress(url) || !appPermissions.has(permission)) {
    return false;
  }
  return permission !== "media" || mediaTypes.every((type) => type === "audio" || type === "video");
}

/** A screen or window the OS offers to share, as the shell describes it to the picker. */
export interface CaptureSource {
  id: string;
  name: string;
  kind: "screen" | "window";
  /** A small picture of it, as a data URL; empty when the OS gives none. */
  thumbnail: string;
}

/** What the picker answers: the chosen source and whether to share its sound. */
export interface CaptureChoice {
  id: string;
  audio: boolean;
}

/** The part of Electron's DesktopCapturerSource this reads. */
export interface OfferedSource {
  id: string;
  name: string;
  thumbnail: { isEmpty(): boolean; toDataURL(): string };
}

/** The sources for the picker: screens first, then windows, each kind in the OS's order. */
export function describeSources(sources: readonly OfferedSource[]): CaptureSource[] {
  const described = sources.map((source): CaptureSource => ({
    id: source.id,
    name: source.name,
    kind: source.id.startsWith("screen:") ? "screen" : "window",
    thumbnail: source.thumbnail.isEmpty() ? "" : source.thumbnail.toDataURL(),
  }));
  return [
    ...described.filter((each) => each.kind === "screen"),
    ...described.filter((each) => each.kind === "window"),
  ];
}

/**
 * Whether the OS lets the app capture a screen's sound: Windows always,
 * macOS from 13 through ScreenCaptureKit; Linux (PipeWire) not yet.
 */
export function systemAudioAvailable(platform: string, release: string): boolean {
  if (platform === "win32") {
    return true;
  }
  return platform === "darwin" && Number.parseInt(release, 10) >= 22; // Darwin 22 is macOS 13
}

/** The answer to the page's request: the source, its sound if wanted and offered, or nothing. */
export function captureAnswer<Source extends { id: string }>(
  sources: readonly Source[],
  choice: unknown,
  audioAvailable: boolean,
): { video?: Source; audio?: "loopback" } {
  const picked = choice as Partial<CaptureChoice> | null | undefined;
  const video = sources.find((source) => source.id === picked?.id);
  if (video === undefined) {
    return {};
  }
  return picked?.audio === true && audioAvailable ? { video, audio: "loopback" } : { video };
}

/**
 * The OS's sources, asked again a couple of times when it offers none:
 * the first request after start can come back empty while the capturer
 * starts (X11 on Linux).
 */
export async function offeredSources<Source>(
  get: () => Promise<Source[]>,
  wait: (milliseconds: number) => Promise<void>,
  attempts = 3,
): Promise<Source[]> {
  for (let attempt = 1; ; attempt += 1) {
    const sources = await get();
    if (sources.length > 0 || attempt >= attempts) {
      return sources;
    }
    await wait(200 * attempt);
  }
}

/** `callback`, called at most once; later calls do nothing. */
export function once<Argument>(callback: (argument: Argument) => void): (argument: Argument) => void {
  let called = false;
  return (argument) => {
    if (!called) {
      called = true;
      callback(argument);
    }
  };
}
