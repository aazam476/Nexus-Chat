/**
 * Deleting an account and giving a server away (docs/privacy.md), as plain
 * functions over the API client. Both need a recent login: the password
 * is confirmed first when the account has one.
 */
import {
  cancelMyAccountDeletion,
  getMyAccountDeletion,
  reauthenticate,
  scheduleMyAccountDeletion,
  transferServerOwnership,
  type AccountDeletion,
  type Client,
  type OwnedServer,
} from "@nexus-chat/api-client";

/** How an account action went: done, or the API's error code, with any servers that block it. */
export type AccountResult<T = undefined> =
  { ok: true; value: T } | { ok: false; code: string; servers?: OwnedServer[] };

interface Answer {
  data?: unknown;
  error?: unknown;
  response?: Response | undefined;
}

function failure(answer: Answer): { ok: false; code: string; servers?: OwnedServer[] } {
  const body = answer.error as { code?: unknown; servers?: OwnedServer[] } | undefined;
  const code = typeof body?.code === "string" ? body.code : "failed";
  return body?.servers === undefined ? { ok: false, code } : { ok: false, code, servers: body.servers };
}

/** Confirms the password, so the next sensitive change counts as a recent login; no password, no check. */
export async function confirmPassword(client: Client, password: string): Promise<AccountResult> {
  if (password === "") {
    return { ok: true, value: undefined };
  }
  const answer = await reauthenticate({ client, body: { password } });
  return answer.response?.ok === true ? { ok: true, value: undefined } : failure(answer);
}

/** When the account will be deleted, or undefined when it is not scheduled. */
export async function scheduledDeletion(client: Client): Promise<AccountResult<AccountDeletion | undefined>> {
  const answer = await getMyAccountDeletion({ client });
  if (answer.response?.ok === true && answer.data !== undefined) {
    return { ok: true, value: answer.data };
  }
  return answer.response?.status === 404 ? { ok: true, value: undefined } : failure(answer);
}

/** Confirms the password, then schedules the deletion. */
export async function deleteAccount(
  client: Client,
  password: string,
): Promise<AccountResult<AccountDeletion>> {
  const confirmed = await confirmPassword(client, password);
  if (!confirmed.ok) {
    return confirmed;
  }
  const answer = await scheduleMyAccountDeletion({ client });
  return answer.response?.ok === true && answer.data !== undefined
    ? { ok: true, value: answer.data }
    : failure(answer);
}

/** Keeps the account. */
export async function keepAccount(client: Client): Promise<AccountResult> {
  const answer = await cancelMyAccountDeletion({ client });
  return answer.response?.ok === true ? { ok: true, value: undefined } : failure(answer);
}

/** Confirms the password, then gives the server to another member. */
export async function giveServer(
  client: Client,
  serverId: string,
  userId: string,
  password: string,
): Promise<AccountResult> {
  const confirmed = await confirmPassword(client, password);
  if (!confirmed.ok) {
    return confirmed;
  }
  const answer = await transferServerOwnership({ client, path: { serverId }, body: { userId } });
  return answer.response?.ok === true ? { ok: true, value: undefined } : failure(answer);
}
