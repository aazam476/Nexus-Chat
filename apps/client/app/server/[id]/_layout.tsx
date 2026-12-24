import { Screen, Text } from "@nexus-chat/ui";
import { Stack, useLocalSearchParams } from "expo-router";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { ServerScope } from "../../../src/federation/ServerScope";

/**
 * A server's screens, with the connection of the instance the server is
 * on, so a server on another instance works like one on the user's own.
 */
export default function ServerLayout(): ReactNode {
  const { t } = useTranslation();
  const { id } = useLocalSearchParams<{ id: string }>();
  return (
    <ServerScope
      serverId={id}
      fallback={
        <Screen>
          <Text tone="muted">{t("servers.loadingServer")}</Text>
        </Screen>
      }
    >
      <Stack screenOptions={{ headerShown: false }} />
    </ServerScope>
  );
}
