import { Button, Heading, Stack, Text } from "@nexus-chat/ui";
import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { useConnection } from "../../connection/ConnectionContext";
import { exportArchive, exportFileName } from "../../dataExport/archive";
import { collectExport, type MessageSource } from "../../dataExport/collect";
import { messengerOf, useMessaging } from "../../messaging/MessagingContext";
import { saveReceivedFile } from "../../platform/files";

type ExportState =
  | { step: "idle" }
  | { step: "working"; done: number; total: number }
  | { step: "saved" }
  | { step: "failed" };

const nothingDecrypted: MessageSource = { messages: () => Promise.resolve([]) };

/** What the export section says under its button. */
function ExportStatus({ state }: { state: ExportState }): ReactNode {
  const { t } = useTranslation();
  switch (state.step) {
    case "working":
      return (
        <Text live testID="export-progress">
          {state.total === 0
            ? t("account.export.starting")
            : t("account.export.progress", { done: state.done, total: state.total })}
        </Text>
      );
    case "saved":
      return <Text live>{t("account.export.saved")}</Text>;
    case "failed":
      return (
        <Text tone="danger" live>
          {t("account.export.failed")}
        </Text>
      );
    default:
      return null;
  }
}

/** Runs the export and reports how far it has got. */
function useExport(): { state: ExportState; start: () => void; messagesReady: boolean } {
  const { client } = useConnection();
  const messenger = messengerOf(useMessaging());
  const [state, setState] = useState<ExportState>({ step: "idle" });
  const start = (): void => {
    if (client === undefined) {
      return;
    }
    setState({ step: "working", done: 0, total: 0 });
    void collectExport(client, messenger ?? nothingDecrypted, (done, total) => {
      setState({ step: "working", done, total });
    })
      .then((contents) =>
        saveReceivedFile(
          exportFileName(contents.exportedAt),
          "application/zip",
          new Uint8Array(exportArchive(contents)),
        ),
      )
      .then(() => {
        setState({ step: "saved" });
      })
      .catch(() => {
        setState({ step: "failed" });
      });
  };
  return { state, start, messagesReady: messenger !== undefined };
}

/** Taking a copy of the account and every message this device can read, built on the device. */
export function ExportSection(): ReactNode {
  const { t } = useTranslation();
  const { state, start, messagesReady } = useExport();
  return (
    <Stack gap="sm">
      <Heading level={2}>{t("account.export.title")}</Heading>
      <Text tone="muted">{t("account.export.explain")}</Text>
      {messagesReady ? null : <Text tone="muted">{t("account.export.noMessages")}</Text>}
      <Button
        label={t("account.export.start")}
        variant="secondary"
        busy={state.step === "working"}
        onPress={start}
        testID="export-start"
      />
      <ExportStatus state={state} />
    </Stack>
  );
}
