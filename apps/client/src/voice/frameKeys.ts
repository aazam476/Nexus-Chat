/**
 * Frame encryption for calls (docs/e2ee-design.md §9). Both transports use
 * LiveKit's own encryption worker, so frames are sealed the same way on an
 * SFU and a P2P mesh, and the same way native LiveKit SDKs seal them.
 *
 * The 32-byte call key goes in as a base64 passphrase, which the worker
 * stretches with PBKDF2, the derivation every LiveKit SDK supports. The
 * key's index in the worker's keyring is its epoch modulo the ring's size,
 * so a frame sealed just before an epoch change still opens.
 *
 * The worker's messages are not public API of livekit-client: they are
 * pinned with the package's exact version, and checked when it is updated.
 */
import type { CallKey } from "@nexus-chat/crypto";
import { createKeyMaterialFromString, type KeyProviderOptions } from "livekit-client";

import { toBase64 } from "../messaging/engine/bytes";

/** How the call key's frames are sealed: one key shared by everyone, never ratcheted. */
export const keyProviderOptions: KeyProviderOptions = {
  sharedKey: true,
  ratchetSalt: "LKFrameEncryptionKey",
  ratchetWindowSize: 0,
  failureTolerance: -1,
  keyringSize: 16,
  keySize: 128,
};

/** The keyring slot of an epoch's key. */
export function keyIndex(epoch: bigint): number {
  return Number(epoch % BigInt(keyProviderOptions.keyringSize));
}

/** The passphrase LiveKit derives frame keys from. */
export function passphrase(key: CallKey): string {
  return toBase64(key.key);
}

/** The part of a Worker that frame encryption uses. */
export interface WorkerLike {
  postMessage(message: unknown, transfer?: Transferable[]): void;
  terminate(): void;
}

/** Which way a track's frames go through the worker, and whose they are. */
export interface TransformOptions {
  kind: "encode" | "decode";
  participantIdentity: string;
  trackId: string;
}

/** A sender or receiver whose frames can be transformed, either way browsers offer it. */
export interface Transformable {
  transform?: unknown;
  createEncodedStreams?: () => { readable: ReadableStream; writable: WritableStream };
}

/** Builds an RTCRtpScriptTransform where the browser has it. */
export type ScriptTransformFactory = ((worker: WorkerLike, options: object) => unknown) | undefined;

/** The browser's RTCRtpScriptTransform, if it has one. */
export function browserScriptTransform(): ScriptTransformFactory {
  const constructor = (
    globalThis as { RTCRtpScriptTransform?: new (worker: unknown, options: object) => unknown }
  ).RTCRtpScriptTransform;
  return constructor === undefined ? undefined : (worker, options) => new constructor(worker, options);
}

/** Seals and opens a P2P call's frames with the call key. */
export class FrameCrypto {
  constructor(
    private readonly worker: WorkerLike,
    selfId: string,
    private readonly scriptTransform: ScriptTransformFactory = browserScriptTransform(),
    private readonly material: (passphrase: string) => Promise<CryptoKey> = createKeyMaterialFromString,
  ) {
    worker.postMessage({ kind: "init", data: { keyProviderOptions, loglevel: "warn" } });
    worker.postMessage({ kind: "enable", data: { participantIdentity: selfId, enabled: true, local: true } });
  }

  /** Whether peer connections must be made with encoded insertable streams instead. */
  get needsInsertableStreams(): boolean {
    return this.scriptTransform === undefined;
  }

  async setKey(key: CallKey): Promise<void> {
    const material = await this.material(passphrase(key));
    this.worker.postMessage({
      kind: "setKey",
      data: { key: material, keyIndex: keyIndex(key.epoch), updateCurrentKeyIndex: true, isPublisher: true },
    });
  }

  /** Routes a sender's or receiver's frames through the worker. */
  attach(endpoint: Transformable, options: TransformOptions): void {
    const full = { ...options, hasPacketTrailer: false, encrypted: true };
    if (this.scriptTransform !== undefined) {
      endpoint.transform = this.scriptTransform(this.worker, full);
      return;
    }
    const streams = endpoint.createEncodedStreams?.();
    if (streams === undefined) {
      throw new Error("this browser cannot encrypt call media");
    }
    this.worker.postMessage(
      {
        kind: options.kind,
        data: { ...full, readableStream: streams.readable, writableStream: streams.writable },
      },
      [streams.readable, streams.writable],
    );
  }

  close(): void {
    this.worker.terminate();
  }
}
