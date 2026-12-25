/**
 * Call signals that arrive before this device's transport is ready. A peer
 * already in the call sends its offer as soon as the server lists us, which
 * can be before our join request returns; a dropped offer leaves both sides
 * waiting for each other, so the signals wait here for the new transport.
 */
import type { MediaTransport } from "./media";

/** One relayed signal: who sent it and what it carries. */
export interface RelayedSignal {
  from: string;
  data: unknown;
}

/** Enough for the offers and candidates of a full P2P call; anything beyond is dropped. */
export const heldSignalLimit = 500;

/** Holds signals while a transport is being set up, then hands them to it. */
export class HeldSignals {
  private held: RelayedSignal[] | undefined;

  /** Starts holding, keeping any signals already held. */
  hold(): void {
    this.held ??= [];
  }

  /** Gives the held signals to `transport`, now in use, and stops holding. */
  release(transport: MediaTransport): void {
    const held = this.held ?? [];
    this.held = undefined;
    for (const signal of held) {
      transport.signal(signal.from, signal.data);
    }
  }

  /** Forgets the held signals and stops holding. */
  drop(): void {
    this.held = undefined;
  }

  /** Holds `signal` while a transport is being set up, or else gives it to `transport`. */
  deliver(signal: RelayedSignal, transport: MediaTransport | undefined): void {
    if (this.held === undefined) {
      transport?.signal(signal.from, signal.data);
    } else if (this.held.length < heldSignalLimit) {
      this.held.push(signal);
    }
  }
}
