/**
 * A stand-in for LiveKit's native WebRTC and React Native SDK in tests,
 * which run without a phone. Tests read what the app asked of it from
 * `calls`; jest.setup.js installs it in place of both packages.
 */
import { createElement, type ReactNode } from "react";

/** What the app asked of the native stack. */
export const calls = {
  userMedia: [] as unknown[],
  displayMedia: [] as unknown[],
  sharedKeys: [] as [string, number][],
  audioSession: [] as string[],
  volumes: [] as [string, number][],
  registered: 0,
};

/** A native track, which can set its own volume. */
class MediaStreamTrack {
  readonly id: string;

  constructor(readonly kind: string) {
    this.id = `${kind}-${String(calls.userMedia.length + calls.displayMedia.length)}`;
  }

  /** Records the volume the app set. */
  _setVolume(volume: number): void {
    calls.volumes.push([this.id, volume]);
  }
}

/** A native stream, named by a URL the native view draws. */
class MediaStream {
  constructor(private readonly tracks: MediaStreamTrack[] = []) {}

  /** The stream's tracks. */
  getTracks(): MediaStreamTrack[] {
    return this.tracks;
  }

  /** The URL the native view takes. */
  toURL(): string {
    return `stream:${this.tracks.map((track) => track.id).join(",")}`;
  }
}

/** Records the constraints and gives one track of the kind asked for. */
function getUserMedia(constraints: { audio?: unknown }): Promise<MediaStream> {
  calls.userMedia.push(constraints);
  return Promise.resolve(
    new MediaStream([new MediaStreamTrack(constraints.audio === undefined ? "video" : "audio")]),
  );
}

/** Records the constraints and gives one screen track. */
function getDisplayMedia(constraints: unknown): Promise<MediaStream> {
  calls.displayMedia.push(constraints);
  return Promise.resolve(new MediaStream([new MediaStreamTrack("video")]));
}

/** One front camera. */
function enumerateDevices(): Promise<unknown[]> {
  return Promise.resolve([{ deviceId: "front", kind: "videoinput", label: "Front camera" }]);
}

const mediaDevices = { getUserMedia, getDisplayMedia, enumerateDevices };

/** The native video view, as a host element tests can find by its props. */
function RTCView(props: Record<string, unknown>): ReactNode {
  return createElement("RTCView", props);
}

/** LiveKit's native key provider; records the shared keys it is given. */
class RNKeyProvider {
  constructor(readonly options: unknown) {}

  /** Records the key and its keyring slot. */
  setSharedKey(key: string, keyIndex: number): Promise<void> {
    calls.sharedKeys.push([key, keyIndex]);
    return Promise.resolve();
  }
}

/** LiveKit's native E2EE manager: just enough for a Room to accept it. */
class RNE2EEManager {
  readonly isEnabled = true;
  room: unknown;
  private readonly listeners = new Map<string, ((...args: unknown[]) => void)[]>();

  constructor(readonly keyProvider: RNKeyProvider) {}

  /** Keeps a listener, as an event emitter does. */
  on(event: string, listener: (...args: unknown[]) => void): this {
    this.listeners.set(event, [...(this.listeners.get(event) ?? []), listener]);
    return this;
  }

  /** Calls the listeners of `event`. */
  emit(event: string, ...args: unknown[]): boolean {
    const listeners = this.listeners.get(event) ?? [];
    for (const listener of listeners) {
      listener(...args);
    }
    return listeners.length > 0;
  }

  /** Keeps the room it was given. */
  setup(room: unknown): void {
    this.room = room;
  }

  /** Nothing to set up without a phone. */
  setupEngine(): void {
    this.emit("engine");
  }
}

/** Records that the call's audio session started. */
function startAudioSession(): Promise<void> {
  calls.audioSession.push("start");
  return Promise.resolve();
}

/** Records that the call's audio session stopped. */
function stopAudioSession(): Promise<void> {
  calls.audioSession.push("stop");
  return Promise.resolve();
}

/** Records that LiveKit's globals were registered. */
function registerGlobals(): void {
  calls.registered += 1;
}

const AudioSession = { startAudioSession, stopAudioSession };

/** Stands in for LiveKit's native WebRTC package. */
export const webrtc = { MediaStream, MediaStreamTrack, RTCView, mediaDevices };

/** Stands in for LiveKit's React Native SDK. */
export const sdk = { AudioSession, RNE2EEManager, RNKeyProvider, registerGlobals };
