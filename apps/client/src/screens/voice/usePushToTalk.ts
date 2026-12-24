/**
 * Push to talk: while it is on, the microphone sends only while the user
 * holds the talk key (the backquote key on a keyboard). It needs no
 * server round trip: the microphone track is only switched off.
 */
import { useCallback, useEffect, useState } from "react";

/** The key held to talk. */
export const talkKey = "Backquote";

/** Whether push to talk is on, and a way to turn it on or off. */
export function usePushToTalk(setTalking: (talking: boolean) => void): {
  enabled: boolean;
  toggle: () => void;
} {
  const [enabled, setEnabled] = useState(false);
  useEffect(() => {
    setTalking(!enabled);
    const target = globalThis as Partial<Pick<Window, "addEventListener" | "removeEventListener">>;
    if (!enabled || target.addEventListener === undefined) {
      return undefined;
    }
    const down = (event: KeyboardEvent): void => {
      if (event.code === talkKey) {
        setTalking(true);
      }
    };
    const up = (event: KeyboardEvent): void => {
      if (event.code === talkKey) {
        setTalking(false);
      }
    };
    target.addEventListener("keydown", down);
    target.addEventListener("keyup", up);
    return () => {
      target.removeEventListener?.("keydown", down);
      target.removeEventListener?.("keyup", up);
      setTalking(true);
    };
  }, [enabled, setTalking]);
  const toggle = useCallback(() => {
    setEnabled((current) => !current);
  }, []);
  return { enabled, toggle };
}
