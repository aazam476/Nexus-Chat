import type { NotificationScopeKind } from "@nexus-chat/api-client";
import { Heading, Link, Screen, Stack, Text } from "@nexus-chat/ui";
import { router, useLocalSearchParams } from "expo-router";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { HttpsWarning } from "../src/components/HttpsWarning";
import { ScopeNotificationsSection } from "../src/screens/notifications/ScopeNotificationsSection";

const kinds: readonly NotificationScopeKind[] = ["conversation", "server", "channel", "thread"];

/** Notifications for one DM or group, server, channel or thread. */
export default function NotificationsScreen(): ReactNode {
  const { t } = useTranslation();
  const { kind, id } = useLocalSearchParams<{ kind: string; id: string }>();
  const scopeKind = kinds.find((known) => known === kind);
  return (
    <Screen>
      <HttpsWarning />
      <Stack gap="sm">
        <Link
          label={t("notifications.back")}
          onPress={() => {
            router.back();
          }}
          testID="notifications-back"
        />
        <Heading>
          {scopeKind === undefined ? t("notifications.title") : t(`notifications.heading.${scopeKind}`)}
        </Heading>
      </Stack>
      {scopeKind === undefined ? (
        <Text tone="muted">{t("notifications.unknownScope")}</Text>
      ) : (
        <ScopeNotificationsSection kind={scopeKind} scopeId={id} />
      )}
    </Screen>
  );
}
