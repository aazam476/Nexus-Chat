import type { AccountDeletion } from "@nexus-chat/api-client";
import { Banner, Button, Heading, Stack, Text, TextField } from "@nexus-chat/ui";
import type { TFunction } from "i18next";
import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { ConfirmAction } from "../../components/ConfirmAction";
import { isolate } from "../../i18n/bidi";

import { useAccountDeletion, type DeletionProblem } from "./useAccountDeletion";

const known = new Set([
  "invalid_credentials",
  "no_password",
  "reauthentication_required",
  "owns_servers",
  "last_admin",
  "rate_limited",
  "login_delayed",
]);

/** A refusal in the user's words. */
export function problemText(problem: DeletionProblem, t: TFunction): string {
  if (!known.has(problem.code)) {
    return t("account.delete.errors.failed");
  }
  return t(`account.delete.errors.${problem.code}`, {
    servers: problem.servers.map((name) => isolate(name)).join(", "),
  });
}

/** The day a deletion happens, in the user's language. */
function dayOf(deletion: AccountDeletion, language: string): string {
  return new Intl.DateTimeFormat(language, { dateStyle: "long" }).format(new Date(deletion.deleteAfter));
}

/** A scheduled deletion, and the way to keep the account. */
function Scheduled({
  deletion,
  busy,
  keep,
}: {
  deletion: AccountDeletion;
  busy: boolean;
  keep: () => void;
}): ReactNode {
  const { t, i18n } = useTranslation();
  return (
    <Stack gap="sm">
      <Banner title={t("account.delete.scheduledTitle")} testID="deletion-scheduled">
        <Text>{t("account.delete.scheduled", { date: dayOf(deletion, i18n.language) })}</Text>
      </Banner>
      <Button label={t("account.delete.keep")} busy={busy} onPress={keep} testID="deletion-keep" />
    </Stack>
  );
}

/** Asking for the deletion: the password, then the question once more. */
function RequestDeletion({
  busy,
  request,
}: {
  busy: boolean;
  request: (password: string) => void;
}): ReactNode {
  const { t } = useTranslation();
  const [password, setPassword] = useState("");
  return (
    <Stack gap="sm">
      <TextField
        label={t("account.delete.password")}
        hint={t("account.delete.passwordHint")}
        value={password}
        onChangeText={setPassword}
        secure
        autoComplete="current-password"
        testID="deletion-password"
      />
      <ConfirmAction
        label={t("account.delete.start")}
        question={t("account.delete.confirm")}
        confirmLabel={t("account.delete.confirmYes")}
        cancelLabel={t("account.delete.confirmNo")}
        busy={busy}
        onConfirm={() => {
          request(password);
        }}
        testID="deletion-start"
      />
    </Stack>
  );
}

/** Deleting the account after the grace period, or keeping it. */
export function DeletionSection(): ReactNode {
  const { t } = useTranslation();
  const deletion = useAccountDeletion();
  return (
    <Stack gap="sm">
      <Heading level={2}>{t("account.delete.title")}</Heading>
      <Text tone="muted">{t("account.delete.explain")}</Text>
      {deletion.loading ? null : deletion.scheduled === undefined ? (
        <RequestDeletion busy={deletion.busy} request={deletion.request} />
      ) : (
        <Scheduled deletion={deletion.scheduled} busy={deletion.busy} keep={deletion.keep} />
      )}
      {deletion.problem === undefined ? null : (
        <Text tone="danger" live testID="deletion-problem">
          {problemText(deletion.problem, t)}
        </Text>
      )}
    </Stack>
  );
}
