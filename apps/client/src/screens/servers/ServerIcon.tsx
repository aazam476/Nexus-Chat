import type { Server } from "@nexus-chat/api-client";
import { Avatar } from "@nexus-chat/ui";
import type { ReactNode } from "react";

import { useConnection } from "../../connection/ConnectionContext";

/** A server's icon, or its initials; `domain` names the instance it is on, if not the connection's. */
export function ServerIcon({
  server,
  size,
  domain,
}: {
  server: Server;
  size?: number;
  domain?: string;
}): ReactNode {
  const connection = useConnection();
  const address = domain === undefined ? connection.address : `https://${domain}`;
  const image =
    server.iconUrl === undefined || address === undefined ? {} : { imageUrl: `${address}${server.iconUrl}` };
  return <Avatar name={server.name} {...(size === undefined ? {} : { size })} {...image} />;
}
