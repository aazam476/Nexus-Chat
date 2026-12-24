/**
 * Calls for every screen: one call at a time on this device, which stays
 * connected while the user moves between screens. The provider starts a
 * call controller once the user is signed in and messaging is ready, and
 * hands it the gateway's voice events.
 */
import { getServer, type Client, type VoiceSelfState } from "@nexus-chat/api-client";
import { createContext, use, useCallback, useEffect, useMemo, useState, type ReactNode } from "react";

import { useConnection } from "../connection/ConnectionContext";
import { messengerOf, useMessaging } from "../messaging/MessagingContext";
import { callPlatform } from "../platform/callMedia";
import { CallAudio } from "../platform/mediaView";
import { useGatewayEvents, useSendVoiceSignal } from "../realtime/GatewayContext";
import { createVoiceApi } from "./api";
import type { CallState } from "./callState";
import { CallController } from "./controller";
import type { CallPlatform } from "./platform";
import { parseRoom, type CallPlace } from "./room";

/** Calls as the screens use them. */
export interface Voice {
  /** Whether this device can join calls. */
  supported: boolean;
  call: CallState | undefined;
  join: (place: CallPlace) => Promise<void>;
  leave: () => Promise<void>;
  setSelf: (change: Partial<VoiceSelfState>) => Promise<void>;
  setTalking: (talking: boolean) => void;
  switchDevice: (kind: "microphone" | "camera", deviceId: string) => Promise<void>;
  listDevices: () => Promise<MediaDeviceInfo[]>;
  /** How loud each participant plays here, from 0 to 1. */
  volumes: ReadonlyMap<string, number>;
  setVolume: (userId: string, volume: number) => void;
}

/** Calls; tests provide a value directly. */
export const VoiceContext = createContext<Voice | undefined>(undefined);

/** Props of {@link VoiceProvider}. */
export interface VoiceProviderProps {
  /** The platform's devices and transports; the device's own by default. */
  platform?: CallPlatform | undefined;
  children: ReactNode;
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

function useController(platform: CallPlatform | undefined, onChange: (state: CallState | undefined) => void) {
  const { client, address, user } = useConnection();
  const messenger = messengerOf(useMessaging());
  const sendSignal = useSendVoiceSignal();
  const controller = useMemo(() => {
    if (
      platform === undefined ||
      client === undefined ||
      address === undefined ||
      user === undefined ||
      messenger === undefined
    ) {
      return undefined;
    }
    const made: CallController = new CallController(
      {
        selfId: user.id,
        api: createVoiceApi(client, platform.liveKitOnly === true),
        keys: messenger,
        devices: platform.devices,
        transports: platform.transports({ address, selfId: user.id }),
        sendSignal,
        resolvePlace: (room) => placeOf(client, room, made.current?.place),
      },
      onChange,
    );
    return made;
  }, [platform, client, address, user, messenger, sendSignal, onChange]);
  useEffect(
    () => () => {
      void controller?.leave();
    },
    [controller],
  );
  return controller;
}

/** Holds this device's call for everything inside it. */
export function VoiceProvider({ platform = defaultPlatform(), children }: VoiceProviderProps): ReactNode {
  const [call, setCall] = useState<CallState | undefined>();
  const [volumes, setVolumes] = useState<ReadonlyMap<string, number>>(() => new Map());
  const controller = useController(platform, setCall);
  useGatewayEvents((event) => {
    controller?.event(event);
  });
  const setVolume = useCallback((userId: string, volume: number) => {
    setVolumes((current) => new Map(current).set(userId, Math.min(1, Math.max(0, volume))));
  }, []);
  const value = useMemo<Voice>(
    () => ({
      supported: controller !== undefined,
      call,
      join: (place) => controller?.join(place) ?? Promise.resolve(),
      leave: () => controller?.leave() ?? Promise.resolve(),
      setSelf: (change) => controller?.setSelf(change) ?? Promise.resolve(),
      setTalking: (talking) => controller?.setTalking(talking),
      switchDevice: (kind, deviceId) => controller?.switchDevice(kind, deviceId) ?? Promise.resolve(),
      listDevices: () => platform?.listDevices() ?? Promise.resolve([]),
      volumes,
      setVolume,
    }),
    [controller, call, platform, volumes, setVolume],
  );
  const selfId = useConnection().user?.id;
  const deaf =
    call !== undefined &&
    (call.self.deaf || call.participants.some((person) => person.userId === selfId && person.serverDeaf));
  return (
    <VoiceContext value={value}>
      {call === undefined ? null : <CallAudio tracks={call.tracks} volumes={volumes} deaf={deaf} />}
      {children}
    </VoiceContext>
  );
}

let platformOnce: { value: CallPlatform | undefined } | undefined;

function defaultPlatform(): CallPlatform | undefined {
  platformOnce ??= { value: callPlatform() };
  return platformOnce.value;
}

/** Calls; only inside a {@link VoiceProvider}. */
export function useVoice(): Voice {
  const voice = use(VoiceContext);
  if (voice === undefined) {
    throw new Error("useVoice needs a VoiceProvider");
  }
  return voice;
}
