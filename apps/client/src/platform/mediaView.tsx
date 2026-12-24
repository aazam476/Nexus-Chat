/**
 * Call media on phones, which cannot join calls yet (see callMedia.ts):
 * nothing plays and no video shows, so tiles show the avatar.
 */
import { useMemo, type ReactNode } from "react";

import type { RemoteTrack } from "../voice/media";

/** Props of {@link VideoView}. */
export interface VideoViewProps {
  track: MediaStreamTrack;
  label: string;
  /** Shows the user's own camera as in a mirror. */
  mirrored?: boolean;
}

/** A participant's video. */
export function VideoView(_props: VideoViewProps): ReactNode {
  return null;
}

/** Props of {@link CallAudio}. */
export interface CallAudioProps {
  tracks: readonly RemoteTrack[];
  volumes: ReadonlyMap<string, number>;
  /** Plays nothing while the user is deafened. */
  deaf: boolean;
}

/** Plays the call's sound. */
export function CallAudio(_props: CallAudioProps): ReactNode {
  return null;
}

/** Who is speaking, among the tracks given by user. */
export function useSpeaking(_tracks: ReadonlyMap<string, MediaStreamTrack>): ReadonlySet<string> {
  return useMemo(() => new Set<string>(), []);
}
