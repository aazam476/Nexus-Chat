import type { VoiceParticipant } from "@nexus-chat/api-client";
import { Avatar, Button, Stack, Text, radius, spacing, useTheme } from "@nexus-chat/ui";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";
import { View, type ViewStyle } from "react-native";

import { isolate } from "../../i18n/bidi";
import { VideoView } from "../../platform/mediaView";
import type { Quality } from "../../voice/quality";

/** Props of {@link ParticipantTile}. */
export interface ParticipantTileProps {
  participant: VoiceParticipant;
  name: string;
  isSelf: boolean;
  speaking: boolean;
  camera?: MediaStreamTrack | undefined;
  /** How loud they play here, from 0 to 1; only for others. */
  volume?: number;
  onVolume?: (volume: number) => void;
  /** Moderator actions, shown under the tile. */
  actions?: ReactNode;
  /** How well their media gets through, once measured. */
  quality?: Quality | undefined;
}

/** What a participant's state is, in words, so it never rests on an icon or color alone. */
export function participantStatus(
  participant: VoiceParticipant,
  t: (key: string) => string,
  quality: Quality = "good",
): string[] {
  const words: string[] = quality === "good" ? [] : [t(`voice.quality.${quality}`)];
  if (participant.serverDeaf) {
    words.push(t("voice.serverDeafened"));
  } else if (participant.selfDeaf) {
    words.push(t("voice.deafened"));
  }
  if (participant.serverMute) {
    words.push(t("voice.serverMuted"));
  } else if (participant.selfMute && !participant.selfDeaf) {
    words.push(t("voice.muted"));
  }
  if (participant.video) {
    words.push(t("voice.cameraOn"));
  }
  if (participant.screen) {
    words.push(t("voice.sharing"));
  }
  return words;
}

const volumeStep = 0.1;

/** Quieter and louder, in steps of a tenth, with the volume in words between them. */
function VolumeControls(props: {
  userId: string;
  name: string;
  volume: number;
  onVolume: (volume: number) => void;
}): ReactNode {
  const { userId, name, volume, onVolume } = props;
  const { t } = useTranslation();
  return (
    <Stack gap="xs" direction="row">
      <Button
        label={t("voice.quieter")}
        accessibilityLabel={t("voice.quieterFor", { name: isolate(name) })}
        variant="secondary"
        disabled={volume <= 0}
        onPress={() => {
          onVolume(Math.max(0, volume - volumeStep));
        }}
        testID={`quieter-${userId}`}
      />
      <Text>{t("voice.volume", { percent: Math.round(volume * 100) })}</Text>
      <Button
        label={t("voice.louder")}
        accessibilityLabel={t("voice.louderFor", { name: isolate(name) })}
        variant="secondary"
        disabled={volume >= 1}
        onPress={() => {
          onVolume(Math.min(1, volume + volumeStep));
        }}
        testID={`louder-${userId}`}
      />
    </Stack>
  );
}

/** The tile's frame, which takes the primary color while its participant speaks. */
function useTileStyle(speaking: boolean): ViewStyle {
  const { colors } = useTheme();
  return {
    flexBasis: 220,
    flexGrow: 1,
    maxWidth: 480,
    minWidth: 0,
    padding: spacing.sm,
    borderRadius: radius.card,
    borderWidth: 3,
    borderColor: speaking ? colors.primary : colors.border,
    backgroundColor: colors.surface,
  };
}

/** One person in a call: their video or avatar, their name and state, and a ring while they speak. */
export function ParticipantTile(props: ParticipantTileProps): ReactNode {
  const { participant, name, isSelf, speaking, camera, volume, onVolume, actions, quality } = props;
  const { t } = useTranslation();
  const style = useTileStyle(speaking);
  const status = participantStatus(participant, t, quality);
  const label = isSelf ? t("voice.you", { name: isolate(name) }) : isolate(name);
  return (
    <View
      style={style}
      accessible
      accessibilityLabel={[label, speaking ? t("voice.speaking") : "", ...status].filter(Boolean).join(", ")}
      testID={`participant-${participant.userId}`}
    >
      <Stack gap="xs">
        {camera === undefined ? (
          <Avatar name={name} size={56} />
        ) : (
          <VideoView track={camera} label={t("voice.cameraOf", { name: isolate(name) })} mirrored={isSelf} />
        )}
        <Text>{label}</Text>
        {status.length > 0 ? <Text tone="muted">{status.join(" · ")}</Text> : null}
        {speaking ? <Text tone="muted">{t("voice.speaking")}</Text> : null}
        {!isSelf && volume !== undefined && onVolume !== undefined ? (
          <VolumeControls userId={participant.userId} name={name} volume={volume} onVolume={onVolume} />
        ) : null}
        {actions}
      </Stack>
    </View>
  );
}
