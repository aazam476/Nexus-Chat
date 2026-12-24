import { act, screen } from "@testing-library/react-native";

import { DesktopCallShell } from "../desktop/DesktopCallShell";
import { setMuteShortcut, type DesktopState } from "../desktop/callShell";
import { CallControls } from "../screens/voice/CallControls";
import { fakeVoice, liveCall, renderWithVoice } from "../testing/fakeVoice";

const desktop = globalThis as { nexusDesktop?: unknown };

/** A stand-in for the shell's bridge: what the app told it, and its mute handler; `shortcut` is null when another app holds it. */
function fakeShell(shortcut: string | null = "Ctrl+Shift+M") {
  const told: DesktopState[] = [];
  const shell = {
    told,
    toggle: undefined as (() => void) | undefined,
    setDesktopState: (state: DesktopState) => {
      told.push(state);
      return Promise.resolve(state.call === undefined || shortcut === null ? undefined : shortcut);
    },
    onToggleMute: (next: (() => void) | undefined) => {
      shell.toggle = next;
    },
  };
  desktop.nexusDesktop = shell;
  return shell;
}

afterEach(() => {
  delete desktop.nexusDesktop;
  setMuteShortcut(undefined);
});

describe("the desktop tray and mute shortcut", () => {
  it("tells the shell the tray's words, and the call's state while there is one", async () => {
    const shell = fakeShell();
    await renderWithVoice(<DesktopCallShell />, fakeVoice());
    expect(shell.told.at(-1)).toEqual({
      labels: {
        tooltip: "Nexus Chat",
        open: "Open Nexus Chat",
        mute: "Mute",
        unmute: "Unmute",
        quit: "Quit Nexus Chat",
      },
    });
  });

  it("mutes and unmutes when the shell asks, as the call's own button would", async () => {
    const shell = fakeShell();
    const voice = fakeVoice(liveCall());
    await renderWithVoice(<DesktopCallShell />, voice);
    expect(shell.told.at(-1)?.call).toEqual({ muted: false });
    await act(async () => {
      shell.toggle?.();
      await Promise.resolve();
    });
    expect(voice.setSelf).toHaveBeenCalledWith({ mute: true });
  });

  it("does nothing when the user may not speak or is deafened", async () => {
    for (const change of [
      { may: { ...liveCall().may, speak: false } },
      { self: { ...liveCall().self, deaf: true } },
    ]) {
      const shell = fakeShell();
      const voice = fakeVoice(liveCall(change));
      await renderWithVoice(<DesktopCallShell />, voice);
      shell.toggle?.();
      expect(voice.setSelf).not.toHaveBeenCalled();
      await screen.unmount();
      expect(shell.toggle).toBeUndefined();
    }
  });

  it("shows the shortcut beside the call's controls while the shell holds it", async () => {
    fakeShell("⌘⇧M");
    await renderWithVoice(
      <>
        <DesktopCallShell />
        <CallControls call={liveCall()} />
      </>,
      fakeVoice(liveCall()),
    );
    expect(await screen.findByText("⌘⇧M mutes or unmutes you from any app.")).toBeOnTheScreen();
  });

  it("shows no shortcut when another app holds it, or outside the desktop app", async () => {
    fakeShell(null);
    await renderWithVoice(
      <>
        <DesktopCallShell />
        <CallControls call={liveCall()} />
      </>,
      fakeVoice(liveCall()),
    );
    expect(screen.queryByTestId("call-mute-shortcut")).toBeNull();
    await screen.unmount();
    delete desktop.nexusDesktop;
    await renderWithVoice(<DesktopCallShell />, fakeVoice(liveCall()));
    expect(screen.queryByTestId("call-mute-shortcut")).toBeNull();
  });
});
