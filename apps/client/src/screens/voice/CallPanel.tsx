import type { ServerChannel, VoiceParticipant, VoiceRoom } from "@nexus-chat/api-client";
import { Button, Heading, Stack, Text } from "@nexus-chat/ui";
import { useMemo, type ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { View } from "react-native";

import { isolate } from "../../i18n/bidi";
import { useSpeaking, VideoView } from "../../platform/mediaView";
import type { CallState } from "../../voice/callState";
import type { CallPlace } from "../../voice/room";
import { useVoice } from "../../voice/VoiceContext";
import { CallControls } from "./CallControls";
import { DevicePicker } from "./DevicePicker";
import { ModerationActions } from "./ModerationActions";
import { ParticipantTile } from "./ParticipantTile";

/** Props of {@link CallPanel}. */
export interface CallPanelProps {
  /** The call's room, such as `channel:…`. */
  roomId: string;
  /** Where to join; undefined while this device cannot join yet. */
  place: CallPlace | undefined;
  /** Who is in the call, while the user is not. */
  room: VoiceRoom | undefined;
  selfId: string;
  nameOf: (userId: string) => string;
  /** The server's voice channels, for moving people; only in a server. */
  voiceChannels?: readonly ServerChannel[];
}

const knownProblems = new Set([
  "call_full",
  "missing_permission",
  "device_denied",
  "no_call_key",
  "not_found",
]);

function problemText(problem: string, t: (key: string) => string): string {
  return t(`voice.problem.${knownProblems.has(problem) ? problem : "other"}`);
}

/** The way into the call, or why there is none on this device. */
function JoinButton({ place, empty }: { place: CallPlace | undefined; empty: boolean }): ReactNode {
  const { t } = useTranslation();
  const voice = useVoice();
  if (!voice.supported) {
    return <Text tone="muted">{t("voice.unsupported")}</Text>;
  }
  if (place === undefined) {
    return <Text tone="muted">{t("voice.preparing")}</Text>;
  }
  return (
    <Button
      label={empty ? t("voice.start") : t("voice.join")}
      variant="primary"
      onPress={() => void voice.join(place)}
      testID="call-join"
    />
  );
}

/** Who is in a call the user is not in, and the way in. */
function Lobby({ place, room, nameOf }: Pick<CallPanelProps, "place" | "room" | "nameOf">): ReactNode {
  const { t } = useTranslation();
  const people = room?.participants ?? [];
  return (
    <Stack gap="sm">
      <Text tone="muted" testID="call-lobby">
        {people.length === 0
          ? t("voice.nobodyHere")
          : t("voice.inCall", {
              names: people.map((person) => isolate(nameOf(person.userId))).join(", "),
              count: people.length,
            })}
      </Text>
      <JoinButton place={place} empty={people.length === 0} />
    </Stack>
  );
}

function useCallMedia(call: CallState, selfId: string) {
  const audio = useMemo(() => {
    const tracks = new Map<string, MediaStreamTrack>();
    for (const track of call.tracks) {
      if (track.source === "microphone") {
        tracks.set(track.userId, track.track);
      }
    }
    if (call.local.microphone !== undefined) {
      tracks.set(selfId, call.local.microphone);
    }
    return tracks;
  }, [call.tracks, call.local.microphone, selfId]);
  const speaking = useSpeaking(audio);
  const cameraOf = (userId: string): MediaStreamTrack | undefined =>
    userId === selfId
      ? call.local.camera
      : call.tracks.find((track) => track.userId === userId && track.source === "camera")?.track;
  const screens = call.tracks.filter((track) => track.source === "screen");
  return { speaking, cameraOf, screens };
}

type LiveProps = { call: CallState } & Omit<CallPanelProps, "place" | "room" | "roomId">;

/** One participant's tile in the live call, with the volume and moderator actions that apply. */
function LiveTile(
  props: LiveProps & {
    participant: VoiceParticipant;
    speaking: boolean;
    camera: MediaStreamTrack | undefined;
  },
): ReactNode {
  const { call, selfId, nameOf, voiceChannels = [], participant, speaking, camera } = props;
  const voice = useVoice();
  const isSelf = participant.userId === selfId;
  const name = nameOf(participant.userId);
  const moderator = call.may.mute || call.may.deafen || call.may.move;
  const elsewhere = voiceChannels.filter((channel) => `channel:${channel.id}` !== call.room);
  return (
    <ParticipantTile
      participant={participant}
      name={name}
      isSelf={isSelf}
      speaking={speaking}
      camera={camera}
      quality={call.quality[participant.userId]}
      volume={voice.volumes.get(participant.userId) ?? 1}
      onVolume={(volume) => {
        voice.setVolume(participant.userId, volume);
      }}
      actions={
        !isSelf && moderator && call.place.kind === "channel" ? (
          <ModerationActions
            serverId={call.place.serverId}
            participant={participant}
            name={name}
            may={call.may}
            channels={elsewhere}
          />
        ) : undefined
      }
    />
  );
}

/** How the call is connected, and what went wrong, if anything. */
function CallStatus({ call }: { call: CallState }): ReactNode {
  const { t } = useTranslation();
  return (
    <>
      <Text tone="muted" live testID="call-status">
        {t(`voice.status.${call.status}`)} ·{" "}
        {t(call.transport === "sfu" ? "voice.viaServer" : "voice.direct")} · {t("voice.encrypted")}
      </Text>
      {call.problem === undefined ? null : (
        <Text tone="danger" live testID="call-problem">
          {problemText(call.problem, t)}
        </Text>
      )}
    </>
  );
}

/** The call the user is in: everyone's tiles, shared screens, and the controls. */
function LiveCall(props: LiveProps): ReactNode {
  const { t } = useTranslation();
  const { call, selfId, nameOf } = props;
  const { speaking, cameraOf, screens } = useCallMedia(call, selfId);
  return (
    <Stack gap="sm">
      <CallStatus call={call} />
      {screens.map((screen) => (
        <VideoView
          key={screen.track.id}
          track={screen.track}
          label={t("voice.screenOf", { name: isolate(nameOf(screen.userId)) })}
        />
      ))}
      <View style={{ flexDirection: "row", flexWrap: "wrap", gap: 8 }}>
        {call.participants.map((participant) => (
          <LiveTile
            key={participant.userId}
            {...props}
            participant={participant}
            speaking={speaking.has(participant.userId)}
            camera={cameraOf(participant.userId)}
          />
        ))}
      </View>
      <CallControls call={call} />
      <DevicePicker />
    </Stack>
  );
}

/** A call's panel: the way in, or the call itself once the user is in it. */
export function CallPanel(props: CallPanelProps): ReactNode {
  const { t } = useTranslation();
  const { call } = useVoice();
  const here = call?.room === props.roomId;
  return (
    <Stack gap="sm">
      <Heading level={2}>{t("voice.call")}</Heading>
      {here ? <LiveCall call={call} {...props} /> : <Lobby {...props} />}
      {call !== undefined && !here ? <Text tone="muted">{t("voice.inOtherCall")}</Text> : null}
    </Stack>
  );
}
