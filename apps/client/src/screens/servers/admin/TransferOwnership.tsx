import type { ServerMember } from "@nexus-chat/api-client";
import { Heading, ListRow, Stack, Text, TextField } from "@nexus-chat/ui";
import { useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { giveServer } from "../../../account/accountActions";
import { ConfirmAction } from "../../../components/ConfirmAction";
import { useConnection } from "../../../connection/ConnectionContext";
import { isolate } from "../../../i18n/bidi";

import { MemberAvatar } from "./MemberAvatar";

const known = new Set([
  "invalid_credentials",
  "no_password",
  "reauthentication_required",
  "cannot_own",
  "member_not_found",
]);

/** Props of {@link TransferOwnership}. */
interface TransferOwnershipProps {
  serverId: string;
  serverName: string;
  /** The members who could take over: everyone but the owner. */
  members: readonly ServerMember[];
}

/** What giving the server away has come to. */
interface Transfer {
  busy: boolean;
  outcome?: { ok: boolean; text: string };
  give: (member: ServerMember, password: string) => void;
}

/** Gives the server to a member and says how it went. */
function useTransfer(serverId: string): Transfer {
  const { t } = useTranslation();
  const { client } = useConnection();
  const [busy, setBusy] = useState(false);
  const [outcome, setOutcome] = useState<Transfer["outcome"]>();
  const give = (member: ServerMember, password: string): void => {
    if (client === undefined) {
      return;
    }
    setBusy(true);
    void giveServer(client, serverId, member.user.id, password).then((result) => {
      setBusy(false);
      const name = isolate(member.user.displayName);
      const code = !result.ok && known.has(result.code) ? result.code : "failed";
      setOutcome(
        result.ok
          ? { ok: true, text: t("servers.transfer.done", { name }) }
          : { ok: false, text: t(`servers.transfer.errors.${code}`) },
      );
    });
  };
  return { busy, outcome, give };
}

/** The password and the question once more, for the chosen member. */
function TransferForm(props: { chosen: ServerMember; serverName: string; transfer: Transfer }): ReactNode {
  const { t } = useTranslation();
  const { chosen, serverName, transfer } = props;
  const [password, setPassword] = useState("");
  const name = isolate(chosen.user.displayName);
  return (
    <Stack gap="sm">
      <TextField
        label={t("servers.transfer.password")}
        hint={t("servers.transfer.passwordHint")}
        value={password}
        onChangeText={setPassword}
        secure
        autoComplete="current-password"
        testID="transfer-password"
      />
      <ConfirmAction
        label={t("servers.transfer.start", { name })}
        question={t("servers.transfer.confirm", { name, server: isolate(serverName) })}
        confirmLabel={t("servers.transfer.confirmYes")}
        cancelLabel={t("servers.transfer.confirmNo")}
        busy={transfer.busy}
        onConfirm={() => {
          transfer.give(chosen, password);
        }}
        testID="transfer-start"
      />
    </Stack>
  );
}

/** Giving the server to another member, for its owner. */
export function TransferOwnership({ serverId, serverName, members }: TransferOwnershipProps): ReactNode {
  const { t } = useTranslation();
  const [chosen, setChosen] = useState<ServerMember>();
  const transfer = useTransfer(serverId);
  return (
    <Stack gap="sm">
      <Heading level={2}>{t("servers.transfer.title")}</Heading>
      <Text tone="muted">{t("servers.transfer.explain")}</Text>
      <MemberChoice members={members} chosen={chosen} choose={setChosen} />
      {chosen === undefined ? null : (
        <TransferForm chosen={chosen} serverName={serverName} transfer={transfer} />
      )}
      {transfer.outcome === undefined ? null : (
        <Text tone={transfer.outcome.ok ? "default" : "danger"} live testID="transfer-outcome">
          {transfer.outcome.text}
        </Text>
      )}
    </Stack>
  );
}

/** The members to choose from, with the chosen one marked. */
function MemberChoice(props: {
  members: readonly ServerMember[];
  chosen: ServerMember | undefined;
  choose: (member: ServerMember) => void;
}): ReactNode {
  const { t } = useTranslation();
  const { members, chosen, choose } = props;
  if (members.length === 0) {
    return <Text tone="muted">{t("servers.transfer.nobody")}</Text>;
  }
  return (
    <Stack gap="xs">
      {members.map((member) => {
        const selected = member.user.id === chosen?.user.id;
        return (
          <ListRow
            key={member.user.id}
            title={isolate(member.user.displayName)}
            subtitle={`@${isolate(member.user.username)}`}
            leading={<MemberAvatar user={member.user} />}
            trailing={selected ? <Text>{t("servers.transfer.chosen")}</Text> : undefined}
            emphasized={selected}
            onPress={() => {
              choose(member);
            }}
            testID={`transfer-member-${member.user.id}`}
          />
        );
      })}
    </Stack>
  );
}
