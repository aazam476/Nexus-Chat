/**
 * The call controllers of this device: one for the home instance and one
 * for each other instance the user has servers on (ADR 0019). A call on
 * another instance's server uses that instance's relayed client, the
 * user's account there and its messenger (whose audience groups give the
 * call keys). It always goes through that instance's LiveKit, whose
 * signalling the home instance relays: the direct (P2P) mesh's signals
 * travel over the home instance's gateway, which cannot reach devices on
 * another instance. Controllers are kept while
 * their parts stay the same, so a call survives another instance opening.
 */
import { getServer, type Client, type CurrentUser } from "@nexus-chat/api-client";
import { useEffect, useMemo, useState } from "react";

import { useConnection } from "../connection/ConnectionContext";
import { useInstances } from "../federation/InstancesContext";
import { messengerOf, useMessaging } from "../messaging/MessagingContext";
import type { Messenger } from "../messaging/messenger";
import { useSendVoiceSignal } from "../realtime/GatewayContext";
import { createVoiceApi } from "./api";
import type { CallDependencies, CallState } from "./callState";
import { CallController } from "./controller";
import type { CallPlatform } from "./platform";
import { parseRoom, type CallPlace } from "./room";

/** Where calls of one instance go: "" for the home instance, else its domain. */
export interface CallSource {
  key: string;
  client: Client;
  address: string;
  user: CurrentUser;
  messenger: Messenger;
  /** Calls through LiveKit only (another instance's). */
  liveKitOnly: boolean;
}

/** The place of a room the user was moved to: a channel of the server the call is in, or a DM. */
async function placeOf(
  client: Client,
  room: string,
  current: CallPlace | undefined,
): Promise<CallPlace | undefined> {
  const parsed = parseRoom(room);
  if (parsed?.kind === "conversation") {
    return { kind: "conversation", conversationId: parsed.id };
  }
  if (parsed === undefined || current?.kind !== "channel") {
    return undefined;
  }
  const { data } = await getServer({ client, path: { serverId: current.serverId } });
  const channel = data?.channels.find((candidate) => candidate.id === parsed.id);
  return channel?.audienceId === undefined
    ? undefined
    : { kind: "channel", serverId: current.serverId, channelId: channel.id, audienceId: channel.audienceId };
}

/** The home instance and every other opened instance, as call sources. */
export function useCallSources(): CallSource[] {
  const { client, address, user } = useConnection();
  const messenger = messengerOf(useMessaging());
  const { instances } = useInstances();
  return useMemo(() => {
    if (client === undefined || address === undefined || user === undefined || messenger === undefined) {
      return [];
    }
    const home: CallSource = { key: "", client, address, user, messenger, liveKitOnly: false };
    const others = instances.map((instance): CallSource => ({
      key: instance.domain,
      client: instance.client,
      // Through the home instance, which relays LiveKit's signalling.
      address: `${address.replace(/\/$/, "")}/federated/${instance.domain}`,
      user: instance.user,
      messenger: instance.messenger,
      liveKitOnly: true,
    }));
    return [home, ...others];
  }, [client, address, user, messenger, instances]);
}

interface Made {
  source: CallSource;
  controller: CallController;
}

/** Whether two sources would make the same controller. */
function same(first: CallSource, second: CallSource): boolean {
  return (
    first.client === second.client &&
    first.address === second.address &&
    first.user.id === second.user.id &&
    first.messenger === second.messenger &&
    first.liveKitOnly === second.liveKitOnly
  );
}

/** A controller for `source`'s calls. */
function makeController(
  source: CallSource,
  parts: {
    platform: CallPlatform;
    sendSignal: CallDependencies["sendSignal"];
    onChange: (key: string, state: CallState | undefined) => void;
  },
): CallController {
  const { platform, sendSignal, onChange } = parts;
  const controller: CallController = new CallController(
    {
      selfId: source.user.id,
      api: createVoiceApi(source.client, source.liveKitOnly || platform.liveKitOnly === true),
      keys: source.messenger,
      devices: platform.devices,
      transports: platform.transports({ address: source.address, selfId: source.user.id }),
      sendSignal,
      resolvePlace: (room) => placeOf(source.client, room, controller.current?.place),
    },
    (state) => {
      onChange(source.key, state);
    },
  );
  return controller;
}

/** A controller per source, each reporting its call through `onChange`. */
export function useCallControllers(
  platform: CallPlatform | undefined,
  onChange: (key: string, state: CallState | undefined) => void,
): ReadonlyMap<string, CallController> {
  const sources = useCallSources();
  const sendSignal = useSendVoiceSignal();
  const [made] = useState(() => new Map<string, Made>());
  const controllers = useMemo(() => {
    const current = new Map<string, CallController>();
    if (platform === undefined) {
      return current;
    }
    for (const source of sources) {
      const kept = made.get(source.key);
      if (kept !== undefined && same(kept.source, source)) {
        current.set(source.key, kept.controller);
        continue;
      }
      void kept?.controller.leave();
      const controller = makeController(source, { platform, sendSignal, onChange });
      made.set(source.key, { source, controller });
      current.set(source.key, controller);
    }
    return current;
  }, [platform, sources, sendSignal, onChange, made]);
  useEffect(
    () => () => {
      for (const { controller } of made.values()) {
        void controller.leave();
      }
      made.clear();
    },
    [made],
  );
  return controllers;
}
