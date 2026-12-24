/**
 * Who is speaking, from how loud each audio track is: a participant counts
 * as speaking from the moment their level passes the threshold until it has
 * stayed below it for a short while, so the ring does not flicker between
 * words.
 */

/** The level, from 0 to 1, at which someone counts as speaking. */
export const speakingLevel = 0.04;
/** How long someone still counts as speaking after their level drops. */
export const speakingHoldMs = 400;

/** The root mean square of time-domain samples centred on 128, from 0 to 1. */
export function levelOf(samples: Uint8Array): number {
  if (samples.length === 0) {
    return 0;
  }
  let sum = 0;
  for (const sample of samples) {
    const centred = (sample - 128) / 128;
    sum += centred * centred;
  }
  return Math.sqrt(sum / samples.length);
}

/** Tracks when each participant last spoke. */
export class SpeakingTracker {
  private readonly lastLoud = new Map<string, number>();

  /** Notes a participant's level at `now`. */
  note(userId: string, level: number, now: number): void {
    if (level >= speakingLevel) {
      this.lastLoud.set(userId, now);
    }
  }

  /** Who is speaking at `now`. */
  speaking(now: number): Set<string> {
    const out = new Set<string>();
    for (const [userId, at] of this.lastLoud) {
      if (now - at <= speakingHoldMs) {
        out.add(userId);
      }
    }
    return out;
  }
}
