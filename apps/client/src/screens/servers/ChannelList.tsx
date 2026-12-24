import type { ChannelReadState, ServerChannel, VoiceRoom } from "@nexus-chat/api-client";
import { Badge, Heading, ListRow, Stack, Text } from "@nexus-chat/ui";
import { router } from "expo-router";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { isolate } from "../../i18n/bidi";
import { channelSections } from "../../servers/channelTree";

/** Props of {@link ChannelRow}. */
interface ChannelRowProps {
  serverId: string;
  channel: ServerChannel;
  /** Messages from others since the user last read it. */
  unread: number;
  /** How many people are in its call, for a voice channel. */
  inCall: number;
}

/** One channel: a text channel opens with its unread count, a voice channel with who is in its call. */
function ChannelRow({ serverId, channel, unread, inCall }: ChannelRowProps): ReactNode {
  const { t } = useTranslation();
  if (channel.kind === "voice") {
    return (
      <ListRow
        title={t("servers.voiceChannel", { name: isolate(channel.name) })}
        subtitle={inCall === 0 ? t("servers.voiceEmpty") : t("servers.voiceInCall", { count: inCall })}
        onPress={() => {
          router.push({
            pathname: "/server/[id]/voice/[channelId]",
            params: { id: serverId, channelId: channel.id },
          });
        }}
        testID={`channel-${channel.id}`}
      />
    );
  }
  return (
    <ListRow
      title={t("servers.textChannel", { name: isolate(channel.name) })}
      {...(channel.topic === "" ? {} : { subtitle: isolate(channel.topic) })}
      trailing={<Badge count={unread} label={t("conversations.unread", { count: unread })} />}
      emphasized={unread > 0}
      onPress={() => {
        router.push({
          pathname: "/server/[id]/channel/[channelId]",
          params: { id: serverId, channelId: channel.id },
        });
      }}
      testID={`channel-${channel.id}`}
    />
  );
}

/** Props of {@link ChannelList}. */
export interface ChannelListProps {
  serverId: string;
  channels: readonly ServerChannel[];
  /** Each channel's read state, once loaded. */
  reads: ReadonlyMap<string, ChannelReadState> | undefined;
  /** The calls in its voice channels, by room. */
  calls?: ReadonlyMap<string, VoiceRoom>;
}

/** The channels the user can see, under their categories. */
export function ChannelList({ serverId, channels, reads, calls }: ChannelListProps): ReactNode {
  const { t } = useTranslation();
  const sections = channelSections(channels);
  if (sections.every((section) => section.channels.length === 0)) {
    return <Text tone="muted">{t("servers.noChannels")}</Text>;
  }
  return (
    <Stack gap="md">
      {sections.map(({ category, channels: inSection }) =>
        inSection.length === 0 ? null : (
          <Stack gap="xs" key={category?.id ?? "loose"}>
            <Heading level={2}>
              {category === undefined ? t("servers.uncategorized") : isolate(category.name)}
            </Heading>
            {inSection.map((channel) => (
              <ChannelRow
                key={channel.id}
                serverId={serverId}
                channel={channel}
                unread={reads?.get(channel.id)?.unreadCount ?? 0}
                inCall={calls?.get(`channel:${channel.id}`)?.participants.length ?? 0}
              />
            ))}
          </Stack>
        ),
      )}
    </Stack>
  );
}
