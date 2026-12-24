import type { ServerChannel } from "@nexus-chat/api-client";
import { Heading, Link, Screen, Stack, Text } from "@nexus-chat/ui";
import { router, useLocalSearchParams } from "expo-router";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { HttpsWarning } from "../../../../src/components/HttpsWarning";
import { useConnection } from "../../../../src/connection/ConnectionContext";
import { isolate } from "../../../../src/i18n/bidi";
import { CallPanel } from "../../../../src/screens/voice/CallPanel";
import { useServer } from "../../../../src/servers/useServers";
import type { CallPlace } from "../../../../src/voice/room";
import { useVoiceRoom } from "../../../../src/voice/useVoiceRoom";

/** Where to join a voice channel's call, once this device has the channel's encryption group. */
function placeOf(serverId: string, channel: ServerChannel): CallPlace | undefined {
  return channel.audienceId === undefined
    ? undefined
    : { kind: "channel", serverId, channelId: channel.id, audienceId: channel.audienceId };
}

/** A voice channel: who is in its call, and the call itself once the user joins. */
export default function VoiceChannelScreen(): ReactNode {
  const { t } = useTranslation();
  const { id, channelId } = useLocalSearchParams<{ id: string; channelId: string }>();
  const { user } = useConnection();
  const { server } = useServer(id);
  const room = useVoiceRoom(`channel:${channelId}`);
  const channel = server?.details.channels.find((candidate) => candidate.id === channelId);
  const nameOf = (userId: string): string =>
    server?.members.find(({ user: { id: memberId } }) => memberId === userId)?.user.displayName ??
    t("voice.someone");
  return (
    <Screen>
      <HttpsWarning />
      <Stack gap="sm">
        <Link label={t("servers.back")} onPress={router.back} testID="voice-back" />
        {channel === undefined ? (
          <Text tone="muted">
            {server === undefined ? t("servers.channelLoading") : t("servers.channelGone")}
          </Text>
        ) : (
          <Heading>{t("servers.voiceChannel", { name: isolate(channel.name) })}</Heading>
        )}
      </Stack>
      {channel === undefined || user === undefined ? null : (
        <CallPanel
          roomId={`channel:${channelId}`}
          place={placeOf(id, channel)}
          room={room}
          selfId={user.id}
          nameOf={nameOf}
          voiceChannels={server?.details.channels.filter((candidate) => candidate.kind === "voice") ?? []}
        />
      )}
    </Screen>
  );
}
