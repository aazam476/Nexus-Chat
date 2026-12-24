/**
 * Who is in a call the user is not in (yet): a DM's call, or each voice
 * channel of a server, kept up to date from the gateway's voice_state.
 */
import { getVoiceRoom, listServerVoiceRooms, type VoiceRoom } from "@nexus-chat/api-client";
import { useEffect, useState } from "react";

import { useConnection } from "../connection/ConnectionContext";
import { useGatewayEvents } from "../realtime/GatewayContext";

function isRoom(data: unknown): data is VoiceRoom {
  return typeof data === "object" && data !== null && "room" in data && "participants" in data;
}

/** The call in `room`, or undefined before it loads. */
export function useVoiceRoom(room: string): VoiceRoom | undefined {
  const { client } = useConnection();
  const [state, setState] = useState<VoiceRoom | undefined>();
  useGatewayEvents((event) => {
    if (event.type === "voice_state" && isRoom(event.data) && event.data.room === room) {
      setState(event.data);
    }
  });
  useEffect(() => {
    if (client === undefined) {
      return;
    }
    let current = true;
    void getVoiceRoom({ client, path: { room } }).then(({ data }) => {
      if (current && data !== undefined) {
        setState(data);
      }
    });
    return () => {
      current = false;
    };
  }, [client, room]);
  return state;
}

/** The calls in a server's voice channels, by room. */
export function useServerVoiceRooms(serverId: string): ReadonlyMap<string, VoiceRoom> {
  const { client } = useConnection();
  const [rooms, setRooms] = useState<ReadonlyMap<string, VoiceRoom>>(() => new Map());
  useGatewayEvents((event) => {
    if (event.type === "voice_state" && isRoom(event.data) && event.data.serverId === serverId) {
      const changed = event.data;
      setRooms((current) => new Map(current).set(changed.room, changed));
    }
  });
  useEffect(() => {
    if (client === undefined) {
      return;
    }
    let current = true;
    void listServerVoiceRooms({ client, path: { serverId } }).then(({ data }) => {
      if (current && data !== undefined) {
        setRooms(new Map(data.rooms.map((room) => [room.room, room])));
      }
    });
    return () => {
      current = false;
    };
  }, [client, serverId]);
  return rooms;
}
