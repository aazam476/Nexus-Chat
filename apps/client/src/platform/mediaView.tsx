/**
 * Call media on phones. Video draws in the native WebRTC view. Sound plays
 * through the native audio stack without any element, so CallAudio only
 * sets each track's volume, and silences everything while deafened.
 * Speaking rings come from LiveKit's own speaker detection on phones, which
 * the call state does not carry yet, so tiles show no ring there.
 */
import { MediaStream, RTCView, type MediaStreamTrack as NativeTrack } from "@livekit/react-native-webrtc";
import { useEffect, useMemo, type ReactNode } from "react";

import type { RemoteTrack } from "../voice/media";

/** Props of {@link VideoView}. */
export interface VideoViewProps {
  track: MediaStreamTrack;
  label: string;
  /** Shows the user's own camera as in a mirror. */
  mirrored?: boolean;
}

/** A participant's video. */
export function VideoView({ track, label, mirrored = false }: VideoViewProps): ReactNode {
  // On phones every track comes from the native stack, whatever the shared types say.
  const url = useMemo(() => new MediaStream([track as unknown as NativeTrack]).toURL(), [track]);
  return (
    <RTCView
      streamURL={url}
      mirror={mirrored}
      objectFit="cover"
      accessible
      accessibilityLabel={label}
      style={{ width: "100%", aspectRatio: 16 / 9 }}
    />
  );
}

/** Props of {@link CallAudio}. */
export interface CallAudioProps {
  tracks: readonly RemoteTrack[];
  volumes: ReadonlyMap<string, number>;
  /** Plays nothing while the user is deafened. */
  deaf: boolean;
}

/** A native audio track's volume, from 0 to 10 where 1 is as sent. */
interface NativeAudioTrack {
  _setVolume?: (volume: number) => void;
}

/** Sets the volume of each participant's sound; it plays by itself. */
export function CallAudio({ tracks, volumes, deaf }: CallAudioProps): ReactNode {
  useEffect(() => {
    for (const { userId, source, track } of tracks) {
      if (source === "microphone" || source === "screenAudio") {
        (track as NativeAudioTrack)._setVolume?.(deaf ? 0 : (volumes.get(userId) ?? 1));
      }
    }
  }, [tracks, volumes, deaf]);
  return null;
}

/** Who is speaking, among the tracks given by user. */
export function useSpeaking(_tracks: ReadonlyMap<string, MediaStreamTrack>): ReadonlySet<string> {
  return useMemo(() => new Set<string>(), []);
}
