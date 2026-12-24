/**
 * Calls for every screen: one call at a time on this device, which stays
 * connected while the user moves between screens. The provider starts a
 * call controller per instance once the user is signed in and messaging is
 * ready (voice/controllers.ts), and hands each its instance's gateway
 * voice events.
 */
import type { VoiceSelfState } from "@nexus-chat/api-client";
import { createContext, use, useCallback, useMemo, useState, type ReactNode } from "react";

import { useScopedInstance } from "../federation/ServerScope";
import { callPlatform } from "../platform/callMedia";
import { CallAudio } from "../platform/mediaView";
import { useGatewayEvents } from "../realtime/GatewayContext";
import type { CallState } from "./callState";
import type { CallController } from "./controller";
import { useCallControllers, useCallSources } from "./controllers";
import type { CallPlatform } from "./platform";
import type { CallPlace } from "./room";

/** Calls as the screens use them. */
export interface Voice {
  /** Whether this device can join calls. */
  supported: boolean;
  call: CallState | undefined;
  join: (place: CallPlace) => Promise<void>;
  /** Joins a call on the instance `key` names: "" for home, else its domain. */
  joinOn?: (key: string, place: CallPlace) => Promise<void>;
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

/** The call, from whichever instance's controller has one. */
function useCalls(): {
  call: CallState | undefined;
  key: string | undefined;
  onChange: (key: string, state: CallState | undefined) => void;
} {
  const [calls, setCalls] = useState<ReadonlyMap<string, CallState>>(() => new Map());
  const onChange = useCallback((key: string, state: CallState | undefined) => {
    setCalls((current) => {
      const next = new Map(current);
      if (state === undefined) {
        next.delete(key);
      } else {
        next.set(key, state);
      }
      return next;
    });
  }, []);
  const [entry] = calls;
  return { call: entry?.[1], key: entry?.[0], onChange };
}

/** Calls through the controller of the instance `key` names ("" for home), leaving any other call first. */
function useCallActions(
  controllers: ReadonlyMap<string, CallController>,
  active: string | undefined,
): Pick<Voice, "join" | "leave" | "setSelf" | "setTalking" | "switchDevice"> & {
  joinOn: (key: string, place: CallPlace) => Promise<void>;
} {
  return useMemo(() => {
    const current = (): CallController | undefined => controllers.get(active ?? "");
    const joinOn = async (key: string, place: CallPlace): Promise<void> => {
      if (active !== undefined && active !== key) {
        await controllers.get(active)?.leave();
      }
      await controllers.get(key)?.join(place);
    };
    return {
      joinOn,
      join: (place) => joinOn("", place),
      leave: () => current()?.leave() ?? Promise.resolve(),
      setSelf: (change) => current()?.setSelf(change) ?? Promise.resolve(),
      setTalking: (talking) => current()?.setTalking(talking),
      switchDevice: (kind, deviceId) => current()?.switchDevice(kind, deviceId) ?? Promise.resolve(),
    };
  }, [controllers, active]);
}

/** Holds this device's call for everything inside it. */
export function VoiceProvider({ platform = defaultPlatform(), children }: VoiceProviderProps): ReactNode {
  const { call, key, onChange } = useCalls();
  const [volumes, setVolumes] = useState<ReadonlyMap<string, number>>(() => new Map());
  const controllers = useCallControllers(platform, onChange);
  useGatewayEvents((event) => {
    controllers.get(event.domain ?? "")?.event(event);
  });
  const setVolume = useCallback((userId: string, volume: number) => {
    setVolumes((current) => new Map(current).set(userId, Math.min(1, Math.max(0, volume))));
  }, []);
  const actions = useCallActions(controllers, key);
  const value = useMemo<Voice>(
    () => ({
      supported: controllers.has(""),
      call,
      ...actions,
      listDevices: () => platform?.listDevices() ?? Promise.resolve([]),
      volumes,
      setVolume,
    }),
    [controllers, call, actions, platform, volumes, setVolume],
  );
  const selfId = useCallSources().find((source) => source.key === key)?.user.id;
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

/**
 * Calls; only inside a {@link VoiceProvider}. On the screens of a server
 * on another instance, joining joins that instance's call.
 */
export function useVoice(): Voice {
  const voice = use(VoiceContext);
  const scoped = useScopedInstance();
  if (voice === undefined) {
    throw new Error("useVoice needs a VoiceProvider");
  }
  const { joinOn } = voice;
  if (scoped === undefined || joinOn === undefined) {
    return voice;
  }
  return { ...voice, join: (place) => joinOn(scoped.domain, place) };
}
