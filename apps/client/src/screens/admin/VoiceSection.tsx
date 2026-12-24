import { getVoiceSettings, updateVoiceSettings, type VoicePolicy } from "@nexus-chat/api-client";
import { Button, Heading, Stack, Text } from "@nexus-chat/ui";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { OptionPicker } from "../../components/OptionPicker";
import { useConnection } from "../../connection/ConnectionContext";
import { useLoaded } from "../../hooks/useLoaded";

const modes: readonly VoicePolicy["mode"][] = ["auto", "sfu", "p2p"];
/** The smallest and largest number of people a direct call may hold. */
export const capRange = { min: 2, max: 8 } as const;

/** How calls are carried: directly between people up to a cap, through LiveKit, or a mix (ADR 0009). */
export function VoiceSection(): ReactNode {
  const { t } = useTranslation();
  const { client } = useConnection();
  const settings = useLoaded(async (api) => (await getVoiceSettings({ client: api })).data, "voice");
  const value = settings.value;
  const save = (change: Partial<VoicePolicy>): void => {
    if (client !== undefined && value !== undefined) {
      void updateVoiceSettings({ client, body: { mode: value.mode, p2pCap: value.p2pCap, ...change } }).then(
        settings.reload,
      );
    }
  };
  return (
    <Stack gap="sm">
      <Heading level={2}>{t("admin.voice.title")}</Heading>
      <Text tone="muted">{t("admin.voice.intro")}</Text>
      {value === undefined ? null : (
        <>
          <OptionPicker
            label={t("admin.voice.how")}
            options={modes.map((mode) => ({ value: mode, label: t(`admin.voice.mode.${mode}`) }))}
            value={value.mode}
            onChange={(mode) => {
              save({ mode });
            }}
            testID="voice-mode"
          />
          {value.mode === "sfu" ? null : <CapPicker cap={value.p2pCap} save={save} />}
          {value.turnHealthy ? null : (
            <Text tone="danger" testID="voice-turn-down">
              {t("admin.voice.turnDown")}
            </Text>
          )}
        </>
      )}
    </Stack>
  );
}

function CapPicker({ cap, save }: { cap: number; save: (change: Partial<VoicePolicy>) => void }): ReactNode {
  const { t } = useTranslation();
  return (
    <Stack gap="xs" direction="row">
      <Button
        label={t("admin.voice.fewer")}
        variant="secondary"
        disabled={cap <= capRange.min}
        onPress={() => {
          save({ p2pCap: cap - 1 });
        }}
        testID="voice-cap-fewer"
      />
      <Text testID="voice-cap">{t("admin.voice.cap", { count: cap })}</Text>
      <Button
        label={t("admin.voice.more")}
        variant="secondary"
        disabled={cap >= capRange.max}
        onPress={() => {
          save({ p2pCap: cap + 1 });
        }}
        testID="voice-cap-more"
      />
    </Stack>
  );
}
