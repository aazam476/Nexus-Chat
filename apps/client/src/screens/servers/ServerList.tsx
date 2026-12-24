import { ListRow, Stack, Text } from "@nexus-chat/ui";
import { router } from "expo-router";
import type { ReactNode } from "react";
import type { TFunction } from "i18next";
import { useTranslation } from "react-i18next";

import { isolate } from "../../i18n/bidi";
import type { ListedServer } from "../../servers/useServers";
import { ServerIcon } from "./ServerIcon";

/** A server's description, and the instance it is on when that is another one. */
function subtitleOf(server: ListedServer, t: TFunction): { subtitle?: string } {
  const parts = [
    ...(server.domain === undefined ? [] : [t("servers.onInstance", { domain: isolate(server.domain) })]),
    ...(server.description === "" ? [] : [isolate(server.description)]),
  ];
  return parts.length === 0 ? {} : { subtitle: parts.join(" · ") };
}

/** The user's servers, or why there are none to show. */
export function ServerList({ servers }: { servers: ListedServer[] | undefined }): ReactNode {
  const { t } = useTranslation();
  if (servers === undefined) {
    return <Text tone="muted">{t("servers.loading")}</Text>;
  }
  if (servers.length === 0) {
    return <Text tone="muted">{t("servers.empty")}</Text>;
  }
  return (
    <Stack gap="xs">
      {servers.map((server) => (
        <ListRow
          key={server.id}
          title={isolate(server.name)}
          {...subtitleOf(server, t)}
          leading={
            <ServerIcon server={server} {...(server.domain === undefined ? {} : { domain: server.domain })} />
          }
          onPress={() => {
            router.push({ pathname: "/server/[id]", params: { id: server.id } });
          }}
          testID={`server-${server.id}`}
        />
      ))}
    </Stack>
  );
}
