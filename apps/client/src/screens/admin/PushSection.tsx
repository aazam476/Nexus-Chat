import { getPushSettings, updatePushSettings, type PushMode } from "@nexus-chat/api-client";
import { Heading, Stack, Text } from "@nexus-chat/ui";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { OptionPicker } from "../../components/OptionPicker";
import { useConnection } from "../../connection/ConnectionContext";
import { useLoaded } from "../../hooks/useLoaded";

const modes: readonly PushMode[] = ["official", "self_hosted", "off"];

/**
 * How the instance sends notifications, and the push relay's last answer,
 * including a block with the relay operator's reason (spec §4.10).
 */
export function PushSection(): ReactNode {
  const { t } = useTranslation();
  const { client } = useConnection();
  const settings = useLoaded(async (api) => (await getPushSettings({ client: api })).data, "push");
  const value = settings.value;
  return (
    <Stack gap="sm">
      <Heading level={2}>{t("admin.push.title")}</Heading>
      <Text tone="muted">{t("admin.push.intro")}</Text>
      {value === undefined ? null : (
        <>
          <OptionPicker
            label={t("admin.push.how")}
            options={modes.map((mode) => ({ value: mode, label: t(`admin.push.mode.${mode}`) }))}
            value={value.mode}
            onChange={(mode) => {
              if (client !== undefined) {
                void updatePushSettings({ client, body: { mode } }).then(settings.reload);
              }
            }}
            testID="push-mode"
          />
          <Text
            tone={value.relay.state === "blocked" || value.relay.state === "failing" ? "danger" : "muted"}
          >
            {t(`admin.push.relay.${value.relay.state}`, {
              reason: value.relay.reason ?? "",
              url: value.relay.url ?? "",
            })}
          </Text>
        </>
      )}
    </Stack>
  );
}
