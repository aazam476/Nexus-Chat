import { useEffect, useMemo, useRef, type ReactNode } from "react";
import { useTranslation } from "react-i18next";

import { useVoice } from "../voice/VoiceContext";
import { desktopCallShell, setMuteShortcut, type DesktopState } from "./callShell";

/**
 * Keeps the desktop shell's tray and mute shortcut in step with the call:
 * the shell shows mute or unmute while a call is on, and choosing it (or
 * pressing the shortcut) mutes or unmutes here, as the call's own button
 * would. Renders nothing; does nothing outside the desktop app.
 */
export function DesktopCallShell(): ReactNode {
  const { t } = useTranslation();
  const voice = useVoice();
  const shell = useMemo(() => desktopCallShell(), []);
  const voiceRef = useRef(voice);
  useEffect(() => {
    voiceRef.current = voice;
  });
  const muted = voice.call?.self.mute;
  useEffect(() => {
    if (shell === undefined) {
      return;
    }
    const state: DesktopState = {
      labels: {
        tooltip: t("tray.tooltip"),
        open: t("tray.open"),
        mute: t("tray.mute"),
        unmute: t("tray.unmute"),
        quit: t("tray.quit"),
      },
      ...(muted === undefined ? {} : { call: { muted } }),
    };
    void shell.setDesktopState(state).then(setMuteShortcut, () => {
      setMuteShortcut(undefined);
    });
  }, [shell, t, muted]);
  useEffect(() => {
    shell?.onToggleMute(() => {
      const { call, setSelf } = voiceRef.current;
      if (call !== undefined && call.may.speak && !call.self.deaf) {
        void setSelf({ mute: !call.self.mute });
      }
    });
    return () => shell?.onToggleMute(undefined);
  }, [shell]);
  return null;
}
