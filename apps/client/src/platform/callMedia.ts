/**
 * Calls on phones need the native WebRTC stack and LiveKit's native SDK,
 * which the app does not include yet: phones show calls but cannot join
 * them. See docs/progress.md.
 */
import type { CallPlatform } from "../voice/platform";

/** No calls on this platform yet. */
export function callPlatform(): CallPlatform | undefined {
  return undefined;
}
