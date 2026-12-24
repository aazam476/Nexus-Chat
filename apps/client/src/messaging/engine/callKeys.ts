/**
 * What a call needs from the MLS group of its conversation
 * (docs/e2ee-design.md §9): the media key of the current epoch, and an
 * empty commit that moves the group to a new epoch when someone leaves the
 * call, so the key they held stops opening what follows.
 */
import { callKey, loadGroup, saveGroup, updateKeys, type CallKey } from "@nexus-chat/crypto";

import { utf8 } from "./bytes";
import { loadState, saveState, type EngineContext } from "./context";

/** The media key of the call in `room`, or none while this device is not in the group. */
export async function currentCallKey(
  context: EngineContext,
  conversationId: string,
  room: string,
): Promise<CallKey | undefined> {
  const { group } = await loadState(context, conversationId);
  return group === undefined ? undefined : callKey(group, utf8(room));
}

/**
 * Commits an empty update to the group. Returns whether it was accepted:
 * when another member's commit came first, the group has moved to a new
 * epoch anyway, and the next sync applies it.
 */
export async function refreshKeys(context: EngineContext, conversationId: string): Promise<boolean> {
  const state = await loadState(context, conversationId);
  if (state.group === undefined) {
    return false;
  }
  // Commit on a copy: a rejected commit must leave the saved group usable.
  const update = await updateKeys(loadGroup(saveGroup(state.group), context.check));
  const outcome = await context.api.submitCommit(conversationId, update);
  if (outcome.accepted) {
    await saveState(context, conversationId, { ...state, group: update.group });
  }
  return outcome.accepted;
}
