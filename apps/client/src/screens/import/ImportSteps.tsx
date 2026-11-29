import { Button, Stack, Text, TextField } from "@nexus-chat/ui";
import { router } from "expo-router";
import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { ErrorMessage } from "../../components/ErrorMessage";
import { isolate } from "../../i18n/bidi";
import type { ImportedWorkspace } from "../../import/model";
import type { Import, ImportState } from "../../import/useImport";

/** How many channels the review lists by name before summing up the rest. */
const listedChannels = 12;

/** Choosing the export, and why the last one could not be read. */
export function ChooseExport({
  flow,
  problem,
}: {
  flow: Import;
  problem: ImportState & { step: "choose" };
}): ReactNode {
  const { t } = useTranslation();
  return (
    <Stack gap="sm">
      <Button
        label={t("import.choose")}
        onPress={flow.choose}
        disabled={!flow.ready}
        testID="import-choose"
      />
      {flow.ready ? null : <Text tone="muted">{t("import.needsMessaging")}</Text>}
      <ErrorMessage
        message={problem.problem === undefined ? undefined : { key: `import.problem.${problem.problem}` }}
      />
    </Stack>
  );
}

/** What the export holds: how much, and its channels by name. */
function ExportSummary({ workspace }: { workspace: ImportedWorkspace }): ReactNode {
  const { t } = useTranslation();
  const messages = workspace.channels.reduce((total, channel) => total + channel.messages.length, 0);
  const shown = workspace.channels.slice(0, listedChannels);
  return (
    <>
      <Text>
        {t(`import.found.${workspace.source}`, {
          channels: t(workspace.source === "matrix" ? "import.roomCount" : "import.channelCount", {
            count: workspace.channels.length,
          }),
          messages: t("import.messageCount", { count: messages }),
        })}
      </Text>
      {shown.map((channel, index) => (
        <Text key={`${String(index)}-${channel.name}`} tone="muted">
          {t("import.channelLine", { name: isolate(channel.name), count: channel.messages.length })}
        </Text>
      ))}
      {workspace.channels.length > listedChannels ? (
        <Text tone="muted">
          {t("import.moreChannels", { count: workspace.channels.length - listedChannels })}
        </Text>
      ) : null}
    </>
  );
}

/** What the export holds, the new server's name, and starting. */
export function ReviewExport({ flow, workspace }: { flow: Import; workspace: ImportedWorkspace }): ReactNode {
  const { t } = useTranslation();
  const [name, setName] = useState(workspace.name.slice(0, 100));
  return (
    <Stack gap="sm">
      <ExportSummary workspace={workspace} />
      <TextField
        label={t("import.serverName")}
        value={name}
        onChangeText={setName}
        testID="import-server-name"
      />
      <Text tone="muted">{t("import.labelNote")}</Text>
      <Button
        label={t("import.start")}
        onPress={() => {
          flow.start(name);
        }}
        testID="import-start"
      />
    </Stack>
  );
}

/** Messages sent so far, and stopping. */
export function SendingExport({
  flow,
  sent,
  total,
}: {
  flow: Import;
  sent: number;
  total: number;
}): ReactNode {
  const { t } = useTranslation();
  return (
    <Stack gap="sm">
      <Text live testID="import-progress">
        {total === 0 ? t("import.preparing") : t("import.progress", { sent, total })}
      </Text>
      <Text tone="muted">{t("import.keepOpen")}</Text>
      <Button label={t("import.stop")} variant="secondary" onPress={flow.stop} testID="import-stop" />
    </Stack>
  );
}

/** The result, and the way to the new server. */
export function ImportDone({ result }: { result: ImportState & { step: "done" } }): ReactNode {
  const { t } = useTranslation();
  const message = result.failed ? "import.failedPartway" : result.stopped ? "import.stopped" : "import.done";
  return (
    <Stack gap="sm">
      <Text live tone={result.failed ? "danger" : "default"}>
        {t(message)}
      </Text>
      <Button
        label={t("import.openServer")}
        onPress={() => {
          router.replace({ pathname: "/server/[id]", params: { id: result.serverId } });
        }}
        testID="import-open-server"
      />
    </Stack>
  );
}
