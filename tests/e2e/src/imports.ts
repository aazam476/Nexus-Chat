/**
 * Export files for the import screen's checks: one Matrix room export per
 * text channel of a dataset, as Element writes them, holding the dataset's
 * messages.
 */
import { fixedNow, type Dataset } from "@nexus-chat/fixtures";

/** A file as Playwright's file chooser takes it. */
export interface ChosenFile {
  name: string;
  mimeType: string;
  buffer: Buffer;
}

/** The dataset's text channels as Element room exports. */
export function matrixRooms(dataset: Dataset): ChosenFile[] {
  const sender = `@${dataset.messaging.contacts[0]?.username ?? "someone"}:matrix.example`;
  return dataset.servers.textChannels.map((channel, index) => ({
    name: `room-${String(index)}.json`,
    mimeType: "application/json",
    buffer: Buffer.from(
      JSON.stringify({
        room_name: channel.name,
        topic: channel.topic,
        messages: dataset.messaging.messages.map((body, order) => ({
          type: "m.room.message",
          sender,
          event_id: `$${String(order)}`,
          origin_server_ts: Date.parse(fixedNow) - (order + 1) * 60_000,
          content: { msgtype: "m.text", body },
        })),
      }),
    ),
  }));
}
