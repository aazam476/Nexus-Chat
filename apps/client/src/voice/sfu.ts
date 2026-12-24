/**
 * A call through LiveKit (ADR 0009), reached through the instance at
 * /livekit. LiveKit forwards frames it cannot read: they are encrypted on
 * this device with the call key.
 */
import type { CallKey } from "@nexus-chat/crypto";

import { keyIndex, passphrase } from "./frameKeys";
import type { LocalMedia, MediaTransport, Source } from "./media";

/** The part of a LiveKit room a call uses. */
export interface SfuRoom {
  connect(url: string, token: string): Promise<void>;
  setKey(passphrase: string, keyIndex: number): Promise<void>;
  publish(source: Source, track: MediaStreamTrack): Promise<void>;
  unpublish(source: Source): Promise<void>;
  disconnect(): void;
}

/**
 * The WebSocket URL of LiveKit at `path` under `address`. The address may
 * itself have a path: another instance's LiveKit is reached through the
 * home instance, at /federated/DOMAIN/livekit (ADR 0019).
 */
export function liveKitUrl(address: string, path: string): string {
  const base = address.endsWith("/") ? address : `${address}/`;
  const url = new URL(path.replace(/^\/+/, ""), base);
  url.protocol = url.protocol === "http:" ? "ws:" : "wss:";
  return url.toString().replace(/\/$/, "");
}

const sources: readonly Source[] = ["microphone", "camera", "screen", "screenAudio"];

/** The phone's audio session, which must be active while a call runs. */
export interface AudioSessionControl {
  start(): Promise<void>;
  stop(): Promise<void>;
}

const noAudioSession: AudioSessionControl = {
  start: () => Promise.resolve(),
  stop: () => Promise.resolve(),
};

/** A call's media through LiveKit. */
export class SfuTransport implements MediaTransport {
  private published: LocalMedia = {};

  constructor(
    private readonly room: SfuRoom,
    private readonly url: string,
    private readonly token: string,
    private readonly audio: AudioSessionControl = noAudioSession,
  ) {}

  async connect(): Promise<void> {
    await this.audio.start();
    await this.room.connect(this.url, this.token);
  }

  setKey(key: CallKey): Promise<void> {
    return this.room.setKey(passphrase(key), keyIndex(key.epoch));
  }

  async publish(media: LocalMedia): Promise<void> {
    for (const source of sources) {
      const before = this.published[source];
      const after = media[source];
      if (before === after) {
        continue;
      }
      if (before !== undefined) {
        await this.room.unpublish(source);
      }
      if (after !== undefined) {
        await this.room.publish(source, after);
      }
    }
    this.published = { ...media };
  }

  // LiveKit tells everyone who is in the room itself, and needs no signalling.
  participants(): void {
    return undefined;
  }

  signal(): void {
    return undefined;
  }

  close(): void {
    this.room.disconnect();
    void this.audio.stop();
  }
}
