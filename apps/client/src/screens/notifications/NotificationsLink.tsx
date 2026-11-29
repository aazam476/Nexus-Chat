import type { NotificationScopeKind } from "@nexus-chat/api-client";
import { Link } from "@nexus-chat/ui";
import { router } from "expo-router";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

/** Opens the notification settings for a DM or group, server, channel or thread. */
export function NotificationsLink({
  kind,
  scopeId,
}: {
  kind: NotificationScopeKind;
  scopeId: string;
}): ReactNode {
  const { t } = useTranslation();
  return (
    <Link
      label={t("notifications.link")}
      onPress={() => {
        router.push({ pathname: "/notifications", params: { kind, id: scopeId } });
      }}
      testID="open-notifications"
    />
  );
}
