/**
 * The LiveKit room behind an SFU call, with frame encryption keyed by the
 * call key (see frameKeys.ts): LiveKit's own E2EE worker seals every frame
 * before it leaves this device.
 */
import {
  BaseKeyProvider,
  ConnectionQuality,
  createKeyMaterialFromString,
  Room,
  RoomEvent,
  Track,
  type E2EEOptions,
} from "livekit-client";

import { keyProviderOptions } from "./frameKeys";
import type { RemoteTrack, Source, TransportEvents } from "./media";
import type { Quality } from "./quality";
import type { SfuRoom } from "./sfu";

/** How a room's frames are encrypted: LiveKit's options, and how the call key reaches them. */
export interface RoomEncryption {
  options: E2EEOptions;
  /** Sets the call key of an epoch, in its keyring slot. */
  setKey(passphrase: string, keyIndex: number): Promise<void>;
}

/** Gives LiveKit the call key of each epoch, in its keyring slot. */
class CallKeyProvider extends BaseKeyProvider {
  constructor() {
    super(keyProviderOptions);
  }

  async setCallKey(passphrase: string, keyIndex: number): Promise<void> {
    this.onSetEncryptionKey(await createKeyMaterialFromString(passphrase), undefined, keyIndex);
  }
}

/** Encryption in LiveKit's E2EE worker, as browsers and the desktop app do it. */
export function workerEncryption(worker: Worker): RoomEncryption {
  const keyProvider = new CallKeyProvider();
  return {
    options: { keyProvider, worker },
    setKey: (passphrase, keyIndex) => keyProvider.setCallKey(passphrase, keyIndex),
  };
}

const liveKitSources: Record<Source, Track.Source> = {
  microphone: Track.Source.Microphone,
  camera: Track.Source.Camera,
  screen: Track.Source.ScreenShare,
  screenAudio: Track.Source.ScreenShareAudio,
};

function sourceOf(source: Track.Source): Source | undefined {
  return (Object.keys(liveKitSources) as Source[]).find((name) => liveKitSources[name] === source);
}

function remoteTracks(room: Room): RemoteTrack[] {
  const out: RemoteTrack[] = [];
  for (const participant of room.remoteParticipants.values()) {
    for (const publication of participant.trackPublications.values()) {
      const source = sourceOf(publication.source);
      const track = publication.track?.mediaStreamTrack;
      if (source !== undefined && track !== undefined && publication.isSubscribed) {
        out.push({ userId: participant.identity, source, track });
      }
    }
  }
  return out;
}

const qualities: Record<ConnectionQuality, Quality> = {
  [ConnectionQuality.Excellent]: "good",
  [ConnectionQuality.Good]: "good",
  [ConnectionQuality.Poor]: "poor",
  [ConnectionQuality.Lost]: "lost",
  [ConnectionQuality.Unknown]: "good",
};

/** A LiveKit room that reports its tracks through `events`, its frames sealed by `encryption`. */
export function liveKitRoom(events: TransportEvents, encryption: RoomEncryption): SfuRoom {
  const room = new Room({ adaptiveStream: true, dynacast: true, e2ee: encryption.options });
  let leaving = false;
  const changed = (): void => {
    events.tracks(remoteTracks(room));
  };
  room
    .on(RoomEvent.TrackSubscribed, changed)
    .on(RoomEvent.TrackUnsubscribed, changed)
    .on(RoomEvent.ParticipantDisconnected, changed)
    .on(RoomEvent.ConnectionQualityChanged, (quality, participant) => {
      events.quality(participant.identity, qualities[quality]);
    })
    .on(RoomEvent.Disconnected, () => {
      if (!leaving) {
        events.failed(undefined);
      }
    });
  return {
    async connect(url, token) {
      await room.setE2EEEnabled(true);
      await room.connect(url, token);
    },
    setKey: (passphrase, keyIndex) => encryption.setKey(passphrase, keyIndex),
    async publish(source, track) {
      await room.localParticipant.publishTrack(track, { source: liveKitSources[source] });
    },
    async unpublish(source) {
      const track = room.localParticipant.getTrackPublication(liveKitSources[source])?.track;
      if (track !== undefined) {
        await room.localParticipant.unpublishTrack(track, false);
      }
    },
    disconnect() {
      leaving = true;
      void room.disconnect();
    },
  };
}
