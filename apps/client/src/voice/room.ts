/**
 * Where a call takes place: a server's voice channel, or a DM or group DM.
 * Its room name is how the server and the gateway refer to it, and the MLS
 * group that carries it gives its media keys (docs/e2ee-design.md §9).
 */

/** A call's place. */
export type CallPlace =
  | { kind: "channel"; serverId: string; channelId: string; audienceId: string }
  | { kind: "conversation"; conversationId: string };

/** The room name the server uses for the place. */
export function roomName(place: CallPlace): string {
  return place.kind === "channel" ? `channel:${place.channelId}` : `conversation:${place.conversationId}`;
}

/** The conversation whose MLS group gives the call's keys. */
export function groupOf(place: CallPlace): string {
  return place.kind === "channel" ? place.audienceId : place.conversationId;
}

/** A room name's kind and ID, or none if it is not one. */
export function parseRoom(room: string): { kind: "channel" | "conversation"; id: string } | undefined {
  const [kind, id, ...rest] = room.split(":");
  if ((kind !== "channel" && kind !== "conversation") || id === undefined || id === "" || rest.length > 0) {
    return undefined;
  }
  return { kind, id };
}
