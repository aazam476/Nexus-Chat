/**
 * A DM with another instance's user may already exist on their instance,
 * when they started it (ADR 0019); the app opens that one rather than a
 * second one at home.
 */
import { listConversations } from "@nexus-chat/api-client";

import { addressOf } from "./address";
import type { RemoteInstance } from "./remoteInstance";

/** Where a DM is: its ID, and the instance hosting it (none for home). */
export interface DirectMessagePlace {
  id: string;
  instance?: string;
}

/**
 * The DM with `username` (as the home instance at `homeDomain` lists
 * them) hosted on another instance, if there is one.
 */
export async function existingDirectMessage(
  instances: readonly RemoteInstance[],
  username: string,
  homeDomain: string,
): Promise<DirectMessagePlace | undefined> {
  const address = addressOf(username, homeDomain);
  for (const instance of instances) {
    const listed = await listConversations({ client: instance.client }).catch(() => undefined);
    const found = listed?.data?.find(
      (conversation) =>
        conversation.kind === "dm" &&
        conversation.members.some(
          (member) =>
            member.id !== instance.user.id && addressOf(member.username, instance.domain) === address,
        ),
    );
    if (found !== undefined) {
      return { id: found.id, instance: instance.domain };
    }
  }
  return undefined;
}
