# ADR 0020: The desktop app's global mute key

- Status: **Proposed [REVIEW]**
- Date: 2026-12-24

## Context

The roadmap asks for global push to talk in the desktop app: hold a key
to talk while another app has focus. Holding a key needs to see the key
come up as well as go down, outside the app's window. Electron's own
`globalShortcut` reports only a key going down. Seeing every key going
up and down, system-wide, takes a low-level keyboard hook: native code
on each OS, and on macOS the Input Monitoring permission, which the Mac
App Store sandbox grants only once the user allows it.
[platform-support.md](../platform-support.md) §1 named a toggle as the
fallback.

## Options

| Option                                                                                            | Verdict                                                                                                                                                                                                                                                             |
| ------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `uiohook-napi` (keyboard hook, prebuilt N-API module)                                             | Reject. The package says MIT, but its prebuilt modules compile in `libuiohook`, which is LGPL-3.0, statically linked. That is outside the dependency license policy, and the license check would not catch it because it reads the package's own metadata           |
| `node-global-key-listener` (MIT)                                                                  | Reject. It runs prebuilt helper programs (one per OS) that read every keystroke on the system and pass them to the app over a pipe. The programs cannot be checked against their source, and a keylogger running beside an end-to-end encrypted app is a poor trade |
| Our own native hook                                                                               | Reject for now. Three platforms of native code to write, sign and keep up, and on macOS every user has to allow Input Monitoring first                                                                                                                              |
| **`globalShortcut` as a toggle**: during a call, Ctrl+Shift+M (⌘⇧M) mutes or unmutes from any app | **Accept.** No new dependency, no keyboard hook, no permission to ask for, on every OS and store. Hold-to-talk stays inside the window                                                                                                                              |

## Decision (proposed)

- While a call is on, the shell registers Ctrl+Shift+M (⌘⇧M on macOS);
  pressing it mutes or unmutes, as the call's own button does. After the
  call it lets the key go. If another app holds the key, nothing is
  registered and the call screen does not mention it.
- The tray (Windows, macOS, Linux) offers: open the app, mute or unmute
  during a call, and quit. Its words come from the app, in the user's
  language.
- Closing the window hides it to the tray on Windows and macOS. On Linux
  it quits, because some desktops (GNOME) hide tray icons.
- Push to talk (hold the backquote key) works while the app's window has
  focus, as on the web.

## Consequences

- Someone who talks in a call while playing a game presses the key twice
  instead of holding it.
- If a keyboard hook with a compatible license and checkable binaries
  appears, hold-to-talk can be added beside the toggle without changing
  the bridge to the page.
