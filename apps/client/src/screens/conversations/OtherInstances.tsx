/**
 * DMs and group DMs hosted on the user's other instances (ADR 0019),
 * listed beside the home instance's, one section per instance.
 */
import { Heading, Stack } from "@nexus-chat/ui";
import type { ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { useConnection } from "../../connection/ConnectionContext";
import { useInstances } from "../../federation/InstancesContext";
import { InstanceScope } from "../../federation/ServerScope";
import { isolate } from "../../i18n/bidi";
import { useConversations } from "../../messaging/useConversations";
import { ConversationList } from "./ConversationList";

/** A section for each other instance hosting a conversation the user is in. */
export function OtherInstancesConversations(): ReactNode {
  const { instances } = useInstances();
  return instances.map((instance) => (
    <InstanceScope key={instance.domain} domain={instance.domain} fallback={null}>
      <InstanceConversations domain={instance.domain} />
    </InstanceScope>
  ));
}

/** The conversations hosted on one instance, if there are any. */
function InstanceConversations({ domain }: { domain: string }): ReactNode {
  const { t } = useTranslation();
  const { user } = useConnection();
  const { conversations } = useConversations();
  if (user === undefined || conversations === undefined || conversations.length === 0) {
    return null;
  }
  return (
    <Stack gap="sm">
      <Heading level={2}>{t("conversations.onInstance", { domain: isolate(domain) })}</Heading>
      <ConversationList conversations={conversations} selfId={user.id} />
    </Stack>
  );
}

/** Keeps the other instances' conversations open, so their messages arrive. */
export function OtherInstancesKeeper(): ReactNode {
  const { instances } = useInstances();
  return instances.map((instance) => (
    <InstanceScope key={instance.domain} domain={instance.domain} fallback={null}>
      <Keeper />
    </InstanceScope>
  ));
}

function Keeper(): ReactNode {
  useConversations();
  return null;
}
