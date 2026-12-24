/**
 * What a call sends and receives, whichever way its media travels: through
 * LiveKit (SFU) or straight between the participants (a P2P mesh).
 */
import type { CallKey } from "@nexus-chat/crypto";

import type { Quality } from "./quality";

/** What a track carries. */
export type Source = "microphone" | "camera" | "screen" | "screenAudio";

/** The tracks this device sends; a missing one is not sent. */
export type LocalMedia = Partial<Record<Source, MediaStreamTrack>>;

/** A track another participant sends. */
export interface RemoteTrack {
  userId: string;
  source: Source;
  track: MediaStreamTrack;
}

/** How a transport reports what it receives. */
export interface TransportEvents {
  /** Every track now received, whenever that changes. */
  tracks: (tracks: RemoteTrack[]) => void;
  /** The media of a participant could not be connected, or was lost. */
  failed: (userId: string | undefined) => void;
  /** How well a participant's media gets through, whenever that changes. */
  quality: (userId: string, quality: Quality) => void;
}

/** One way of carrying a call's media. */
export interface MediaTransport {
  connect(): Promise<void>;
  /** Encrypts what follows with `key`; frames name the key they were sealed with. */
  setKey(key: CallKey): Promise<void>;
  /** Sends exactly `media`, replacing what was sent before. */
  publish(media: LocalMedia): Promise<void>;
  /** The other participants in the call now. */
  participants(userIds: readonly string[]): void;
  /** A signalling message another participant relayed through the gateway. */
  signal(from: string, data: unknown): void;
  close(): void;
}
