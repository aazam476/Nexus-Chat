import type { NotificationLevel, NotificationScopeKind } from "@nexus-chat/api-client";
import { Stack, Text } from "@nexus-chat/ui";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { OptionPicker } from "../../components/OptionPicker";
import {
  muteHours,
  useScopeNotifications,
  type ScopeNotifications,
} from "../../notifications/useScopeNotifications";

const levels: readonly NotificationLevel[] = ["all", "mentions", "nothing"];

/** Which messages notify here, and muting for a while. */
export function ScopeNotificationsSection({
  kind,
  scopeId,
}: {
  kind: NotificationScopeKind;
  scopeId: string;
}): ReactNode {
  const { t } = useTranslation();
  const scope = useScopeNotifications(kind, scopeId);
  if (scope.level === undefined) {
    return <Text tone="muted">{t("notifications.loading")}</Text>;
  }
  return (
    <Stack gap="md">
      <OptionPicker
        label={t("notifications.which")}
        options={levels.map((level) => ({ value: level, label: t(`notifications.level.${level}`) }))}
        value={scope.level}
        onChange={scope.setLevel}
        testID="notification-level"
      />
      <Text tone="muted">{t("notifications.mentionsNote")}</Text>
      <MutePicker scope={scope} />
    </Stack>
  );
}

/** Muting for some hours, and until when it lasts. */
function MutePicker({ scope }: { scope: ScopeNotifications }): ReactNode {
  const { t, i18n } = useTranslation();
  const muted = scope.mutedUntil;
  return (
    <Stack gap="sm">
      <OptionPicker
        label={t("notifications.mute")}
        options={[0, ...muteHours].map((hours) => ({
          value: hours,
          label: hours === 0 ? t("notifications.notMuted") : t("notifications.muteFor", { count: hours }),
        }))}
        value={muted === undefined ? 0 : -1}
        onChange={scope.mute}
        testID="notification-mute"
      />
      {muted === undefined ? null : (
        <Text>
          {t("notifications.mutedUntil", {
            time: muted.toLocaleString(i18n.language, { dateStyle: "medium", timeStyle: "short" }),
          })}
        </Text>
      )}
    </Stack>
  );
}
