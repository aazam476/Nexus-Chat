/**
 * Call media in browsers: video in a <video> element, sound in hidden
 * <audio> elements at each participant's chosen volume, and speaking
 * rings from the level of each audio track.
 */
import { useEffect, useRef, useState, type ReactNode } from "react";

import { levelOf, SpeakingTracker } from "../voice/speaking";
import type { CallAudioProps, VideoViewProps } from "./mediaView";

export type { CallAudioProps, VideoViewProps } from "./mediaView";

/** A participant's video. */
export function VideoView({ track, label, mirrored = false }: VideoViewProps): ReactNode {
  const ref = useRef<HTMLVideoElement>(null);
  useEffect(() => {
    const element = ref.current;
    if (element !== null) {
      element.srcObject = new MediaStream([track]);
    }
    return () => {
      if (element !== null) {
        element.srcObject = null;
      }
    };
  }, [track]);
  return (
    <video
      ref={ref}
      autoPlay
      playsInline
      muted
      aria-label={label}
      style={{
        width: "100%",
        aspectRatio: "16 / 9",
        objectFit: "cover",
        borderRadius: 8,
        backgroundColor: "#000",
        ...(mirrored ? { transform: "scaleX(-1)" } : {}),
      }}
    />
  );
}

function Sound({
  track,
  volume,
  muted,
}: {
  track: MediaStreamTrack;
  volume: number;
  muted: boolean;
}): ReactNode {
  const ref = useRef<HTMLAudioElement>(null);
  useEffect(() => {
    const element = ref.current;
    if (element !== null) {
      element.srcObject = new MediaStream([track]);
      void element.play().catch(() => undefined);
    }
  }, [track]);
  useEffect(() => {
    if (ref.current !== null) {
      ref.current.volume = volume;
      ref.current.muted = muted;
    }
  }, [volume, muted]);
  return <audio ref={ref} autoPlay hidden />;
}

/** Plays the call's sound. */
export function CallAudio({ tracks, volumes, deaf }: CallAudioProps): ReactNode {
  return tracks
    .filter((track) => track.source === "microphone" || track.source === "screenAudio")
    .map((track) => (
      <Sound key={track.track.id} track={track.track} volume={volumes.get(track.userId) ?? 1} muted={deaf} />
    ));
}

/** Who is speaking, among the tracks given by user. */
export function useSpeaking(tracks: ReadonlyMap<string, MediaStreamTrack>): ReadonlySet<string> {
  const [speaking, setSpeaking] = useState<ReadonlySet<string>>(() => new Set());
  useEffect(() => {
    if (tracks.size === 0 || typeof AudioContext === "undefined") {
      return undefined;
    }
    const context = new AudioContext();
    const tracker = new SpeakingTracker();
    const analysers = [...tracks].map(([userId, track]) => {
      const analyser = context.createAnalyser();
      analyser.fftSize = 512;
      context.createMediaStreamSource(new MediaStream([track])).connect(analyser);
      return { userId, analyser, samples: new Uint8Array(analyser.fftSize) };
    });
    const timer = setInterval(() => {
      const now = Date.now();
      for (const { userId, analyser, samples } of analysers) {
        analyser.getByteTimeDomainData(samples);
        tracker.note(userId, levelOf(samples), now);
      }
      setSpeaking(tracker.speaking(now));
    }, 150);
    return () => {
      clearInterval(timer);
      void context.close();
    };
  }, [tracks]);
  return speaking;
}
