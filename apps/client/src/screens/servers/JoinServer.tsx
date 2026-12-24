import type { Client, InvitePreview } from "@nexus-chat/api-client";
import { Button, Stack, Text, TextField } from "@nexus-chat/ui";
import { router } from "expo-router";
import { useCallback, useEffect, useState, type ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { useConnection } from "../../connection/ConnectionContext";
import { instanceOfLink } from "../../federation/address";
import { useInstances } from "../../federation/InstancesContext";
import { isolate } from "../../i18n/bidi";
import { acceptInvite, inviteCodeOf, lookUpInvite, serverErrorText } from "../../servers/serverActions";
import { ServerIcon } from "./ServerIcon";

/** The other instance an invite's server is on, if it is on another one. */
function OnInstance({ domain }: { domain: string | undefined }): ReactNode {
  const { t } = useTranslation();
  return domain === undefined ? null : (
    <Text tone="muted">{t("servers.onInstance", { domain: isolate(domain) })}</Text>
  );
}

/** What the invite leads to, and the button that joins. */
function Invitation({ looked }: { looked: Found }): ReactNode {
  const { t } = useTranslation();
  const { preview, code, client, domain } = looked;
  const { noteServers } = useInstances();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string>();
  const name = isolate(preview.server.name);
  const join = (): void => {
    setBusy(true);
    void acceptInvite(client, code).then((result) => {
      setBusy(false);
      if (!result.ok) {
        setError(serverErrorText(result.code, t));
        return;
      }
      if (domain !== undefined) {
        noteServers(domain, [result.id]);
      }
      router.replace({ pathname: "/server/[id]", params: { id: result.id } });
    });
  };
  return (
    <Stack gap="sm">
      <ServerIcon server={preview.server} size={64} {...(domain === undefined ? {} : { domain })} />
      <Text>{t("servers.invitedTo", { name })}</Text>
      <OnInstance domain={domain} />
      {preview.server.description === "" ? null : (
        <Text tone="muted">{isolate(preview.server.description)}</Text>
      )}
      <Text tone="muted">{t("servers.members", { count: preview.members })}</Text>
      {error === undefined ? null : (
        <Text tone="danger" live>
          {error}
        </Text>
      )}
      <Button label={t("servers.joinButton", { name })} onPress={join} busy={busy} testID="invite-join" />
    </Stack>
  );
}

/** A valid invite: its code, where it leads, and the client of the instance it is on. */
interface Found {
  code: string;
  preview: InvitePreview;
  client: Client;
  /** The other instance the server is on; undefined for this one. */
  domain?: string;
}

/** What was looked up: a valid invite, an invalid one, or an instance that cannot be used. */
type Looked = Found | { code: string; preview: undefined; unreachable?: boolean };

/** The client for an invite: this instance's, or the one its link names. */
function useInviteClient(): (typed: string) => Promise<{ client: Client; domain?: string } | undefined> {
  const { client, instance } = useConnection();
  const { open } = useInstances();
  return useCallback(
    async (typed) => {
      const domain = instanceOfLink(typed);
      if (domain === undefined || domain === instance?.info.domain) {
        return client === undefined ? undefined : { client };
      }
      const remote = await open(domain);
      return remote === undefined ? undefined : { client: remote.client, domain };
    },
    [client, instance, open],
  );
}

/** Looks invites up; the code the screen opened with is looked up at once. */
function useInviteLookup(initialCode: string): {
  looked: Looked | undefined;
  lookUp: (typed: string) => void;
} {
  const clientFor = useInviteClient();
  const [looked, setLooked] = useState<Looked>();
  const lookUp = useCallback(
    (typed: string): void => {
      const code = inviteCodeOf(typed);
      void clientFor(typed).then(async (found) => {
        if (found === undefined) {
          setLooked({ code, preview: undefined, unreachable: true });
          return;
        }
        const preview = await lookUpInvite(found.client, code);
        setLooked(preview === undefined ? { code, preview } : { code, preview, ...found });
      });
    },
    [clientFor],
  );
  useEffect(() => {
    if (initialCode !== "") {
      lookUp(initialCode);
    }
  }, [initialCode, lookUp]);
  return { looked, lookUp };
}

/** The result of a look-up: what the invite leads to, or that it is not valid. */
function LookUpResult({ looked }: { looked: Looked | undefined }): ReactNode {
  const { t } = useTranslation();
  if (looked === undefined) {
    return null;
  }
  if (looked.preview === undefined) {
    return (
      <Text tone="danger" live>
        {t(
          "unreachable" in looked && looked.unreachable === true
            ? "servers.instanceUnreachable"
            : "servers.errors.invite_invalid",
        )}
      </Text>
    );
  }
  return <Invitation looked={looked} />;
}

/**
 * Joining by invite: the code or link, what it leads to, and joining. An
 * invite link opens this with its code filled in.
 */
export function JoinServer({ initialCode = "" }: { initialCode?: string }): ReactNode {
  const { t } = useTranslation();
  const [text, setText] = useState(initialCode);
  const { looked, lookUp } = useInviteLookup(initialCode);
  return (
    <Stack gap="sm">
      <TextField
        label={t("servers.inviteField")}
        value={text}
        onChangeText={setText}
        autoCapitalize="none"
        onSubmitEditing={() => {
          lookUp(text);
        }}
        testID="invite-code"
      />
      <Button
        label={t("servers.lookUp")}
        variant="secondary"
        onPress={() => {
          lookUp(text);
        }}
        disabled={text.trim() === ""}
        testID="invite-look-up"
      />
      <LookUpResult looked={looked} />
    </Stack>
  );
}
