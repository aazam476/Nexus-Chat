/**
 * The desktop shell's screen sharing (apps/desktop/src/capture.ts): when a
 * call shares a screen, the shell lists the screens and windows the OS
 * offers and asks the app which one, through this bridge.
 */

/** A screen or window the shell offers to share. */
export interface CaptureSource {
  id: string;
  name: string;
  kind: "screen" | "window";
  /** A small picture of it, as a data URL; empty when the OS gives none. */
  thumbnail: string;
}

/** The user's choice; undefined when they cancel. */
export type CaptureChoice = { id: string; audio: boolean } | undefined;

/** The app's picker, which the shell asks. */
export type SourceChooser = (sources: CaptureSource[], audioAvailable: boolean) => Promise<CaptureChoice>;

/** The part of the desktop bridge (apps/desktop/src/preload.ts) the picker uses. */
export interface DesktopCapture {
  setSourceChooser: (chooser: SourceChooser | undefined) => void;
}

/** The desktop shell's capture bridge, when the app runs in it. */
export function desktopCapture(): DesktopCapture | undefined {
  const bridge = (globalThis as { nexusDesktop?: Partial<DesktopCapture> }).nexusDesktop;
  return typeof bridge?.setSourceChooser === "function" ? (bridge as DesktopCapture) : undefined;
}
