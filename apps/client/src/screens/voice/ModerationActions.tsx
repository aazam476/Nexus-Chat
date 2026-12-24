import {
  moderateVoiceMember,
  type ServerChannel,
  type VoiceModeration,
  type VoiceParticipant,
} from "@nexus-chat/api-client";
import { Button, Stack, Text } from "@nexus-chat/ui";
import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { useConnection } from "../../connection/ConnectionContext";
import { isolate } from "../../i18n/bidi";

/** Props of {@link ModerationActions}. */
export interface ModerationActionsProps {
  serverId: string;
  participant: VoiceParticipant;
  name: string;
  may: { mute: boolean; deafen: boolean; move: boolean };
  /** The voice channels they can be moved to. */
  channels: readonly ServerChannel[];
}

/** Sends one moderation change, and whether the last one failed. */
function useModerate(
  serverId: string,
  userId: string,
): { apply: (body: VoiceModeration) => void; failed: boolean } {
  const { client } = useConnection();
  const [failed, setFailed] = useState(false);
  const apply = (body: VoiceModeration): void => {
    if (client !== undefined) {
      void moderateVoiceMember({ client, path: { serverId, userId }, body }).then(({ error }) => {
        setFailed(error !== undefined);
      });
    }
  };
  return { apply, failed };
}

/** The channels to move someone to, once the moderator asked to move them. */
function MoveChoices(props: {
  userId: string;
  channels: readonly ServerChannel[];
  move: (channelId: string) => void;
}): ReactNode {
  const { t } = useTranslation();
  return props.channels.map((channel) => (
    <Button
      key={channel.id}
      label={t("voice.moveTo", { channel: isolate(channel.name) })}
      variant="secondary"
      onPress={() => {
        props.move(channel.id);
      }}
      testID={`move-${props.userId}-${channel.id}`}
    />
  ));
}

/** Props of {@link ToggleAction}. */
interface ToggleActionProps {
  /** Whether the moderator may do this. */
  shown: boolean;
  /** The button's text, and what screen readers say with the person's name. */
  label: string;
  accessibilityLabel: string;
  onPress: () => void;
  testID: string;
}

function ToggleAction({ shown, label, accessibilityLabel, onPress, testID }: ToggleActionProps): ReactNode {
  return shown ? (
    <Button
      label={label}
      accessibilityLabel={accessibilityLabel}
      variant="secondary"
      onPress={onPress}
      testID={testID}
    />
  ) : null;
}

/** Props of {@link ModerationButtons}. */
interface ModerationButtonsProps extends Omit<ModerationActionsProps, "serverId"> {
  apply: (change: VoiceModeration) => void;
  toggleMoving: () => void;
}

function ModerationButtons({
  participant,
  name,
  may,
  channels,
  apply,
  toggleMoving,
}: ModerationButtonsProps): ReactNode {
  const { t } = useTranslation();
  const [{ userId, serverMute, serverDeaf }, who] = [participant, { name: isolate(name) }];
  return (
    <Stack gap="xs" direction="row">
      <ToggleAction
        shown={may.mute}
        label={serverMute ? t("voice.allowSpeaking") : t("voice.serverMute")}
        accessibilityLabel={serverMute ? t("voice.allowSpeakingFor", who) : t("voice.serverMuteFor", who)}
        onPress={() => {
          apply({ serverMute: !serverMute });
        }}
        testID={`server-mute-${userId}`}
      />
      <ToggleAction
        shown={may.deafen}
        label={serverDeaf ? t("voice.allowHearing") : t("voice.serverDeafen")}
        accessibilityLabel={serverDeaf ? t("voice.allowHearingFor", who) : t("voice.serverDeafenFor", who)}
        onPress={() => {
          apply({ serverDeaf: !serverDeaf });
        }}
        testID={`server-deafen-${userId}`}
      />
      <ToggleAction
        shown={may.move && channels.length > 0}
        label={t("voice.move")}
        accessibilityLabel={t("voice.moveFor", who)}
        onPress={toggleMoving}
        testID={`move-${userId}`}
      />
    </Stack>
  );
}

/** Server mute, deafen and move for one participant, as the moderator's permissions allow. */
export function ModerationActions(props: ModerationActionsProps): ReactNode {
  const { t } = useTranslation();
  const { serverId, participant, channels } = props;
  const { apply, failed } = useModerate(serverId, participant.userId);
  const [moving, setMoving] = useState(false);
  return (
    <Stack gap="xs">
      <ModerationButtons
        {...props}
        apply={apply}
        toggleMoving={() => {
          setMoving(!moving);
        }}
      />
      {moving ? (
        <MoveChoices
          userId={participant.userId}
          channels={channels}
          move={(channelId) => {
            setMoving(false);
            apply({ moveTo: channelId });
          }}
        />
      ) : null}
      {failed ? (
        <Text tone="danger" live>
          {t("voice.moderationFailed")}
        </Text>
      ) : null}
    </Stack>
  );
}
