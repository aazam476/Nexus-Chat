import { Heading, Link, Screen, Stack, Text } from "@nexus-chat/ui";
import { router } from "expo-router";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { HttpsWarning } from "../src/components/HttpsWarning";
import { useImport } from "../src/import/useImport";
import { ChooseExport, ImportDone, ReviewExport, SendingExport } from "../src/screens/import/ImportSteps";

/**
 * Importing a Slack, Mattermost or Matrix history into a new server
 * (ADR 0018). This device reads the export and sends every message
 * encrypted; the instance never sees the file.
 */
export default function ImportScreen(): ReactNode {
  const { t } = useTranslation();
  const flow = useImport();
  const { state } = flow;
  return (
    <Screen>
      <HttpsWarning />
      <Stack gap="sm">
        <Link
          label={t("import.back")}
          onPress={() => {
            router.back();
          }}
          testID="import-back"
        />
        <Heading>{t("import.title")}</Heading>
        <Text tone="muted">{t("import.intro")}</Text>
      </Stack>
      {state.step === "choose" ? <ChooseExport flow={flow} problem={state} /> : null}
      {state.step === "review" ? <ReviewExport flow={flow} workspace={state.workspace} /> : null}
      {state.step === "sending" ? (
        <SendingExport flow={flow} sent={state.progress.sent} total={state.progress.total} />
      ) : null}
      {state.step === "done" ? <ImportDone result={state} /> : null}
    </Screen>
  );
}
