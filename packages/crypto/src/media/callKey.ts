/**
 * The media key of a call (docs/e2ee-design.md §9): every participant
 * derives it from the conversation's MLS group, so the transport (LiveKit
 * or a P2P mesh) never learns it.
 *
 *   callKey(epoch) = MLS-Exporter("nexus-chat media v1", callId, 32)
 *
 * The key changes with every epoch. When someone leaves a call, the others
 * commit an empty update, which starts a new epoch, so the leaver's key
 * stops working for what follows. The epoch travels with the key: frames
 * name the key they were sealed with by its index, so a frame from just
 * before a change still opens.
 */
import { epoch, type Group } from "../mls/engine.js";
import { exportSecret } from "../mls/memberKeys.js";

const mediaLabel = "nexus-chat media v1";

/** A call's key for one epoch. */
export interface CallKey {
  key: Uint8Array;
  epoch: bigint;
}

/** The key for the call named `callId` (its room name) in the group's current epoch. */
export async function callKey(group: Group, callId: Uint8Array): Promise<CallKey> {
  return { key: await exportSecret(group, mediaLabel, callId, 32), epoch: epoch(group) };
}
