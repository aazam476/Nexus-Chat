import { closeHides, parseDesktopState, shortcutLabel, trayIconFile, trayItems } from "./tray";

const labels = { tooltip: "Nexus Chat", open: "Open", mute: "Mute", unmute: "Unmute", quit: "Quit" };

describe("parseDesktopState", () => {
  it("takes the labels and the call", () => {
    expect(parseDesktopState({ labels })).toEqual({ labels });
    expect(parseDesktopState({ labels, call: null })).toEqual({ labels });
    expect(parseDesktopState({ labels, call: { muted: true } })).toEqual({ labels, call: { muted: true } });
  });

  it("cuts long labels", () => {
    const parsed = parseDesktopState({ labels: { ...labels, open: "o".repeat(500) } });
    expect(parsed?.labels.open).toHaveLength(100);
  });

  it("ignores anything else", () => {
    for (const value of [
      undefined,
      null,
      "state",
      {},
      { labels: null },
      { labels: { ...labels, quit: "" } },
      { labels: { ...labels, mute: 3 } },
      { labels, call: { muted: "yes" } },
      { labels, call: 1 },
    ]) {
      expect(parseDesktopState(value)).toBeUndefined();
    }
  });
});

describe("trayItems", () => {
  it("offers mute only during a call, saying what it does next", () => {
    expect(trayItems({ labels }).map((item) => item.action)).toEqual(["open", "quit"]);
    expect(trayItems({ labels, call: { muted: false } })).toEqual([
      { label: "Open", action: "open" },
      { label: "Mute", action: "toggle-mute" },
      { label: "Quit", action: "quit" },
    ]);
    expect(trayItems({ labels, call: { muted: true } })[1]?.label).toBe("Unmute");
  });
});

describe("platform choices", () => {
  it("names the shortcut as the keyboard does", () => {
    expect(shortcutLabel("darwin")).toBe("⌘⇧M");
    expect(shortcutLabel("win32")).toBe("Ctrl+Shift+M");
  });

  it("hides to the tray on Windows and macOS, unless quitting", () => {
    expect(closeHides("win32", false)).toBe(true);
    expect(closeHides("darwin", false)).toBe(true);
    expect(closeHides("linux", false)).toBe(false);
    expect(closeHides("win32", true)).toBe(false);
  });

  it("uses a template image on macOS", () => {
    expect(trayIconFile("darwin")).toBe("trayTemplate.png");
    expect(trayIconFile("linux")).toBe("icon-32.png");
  });
});
