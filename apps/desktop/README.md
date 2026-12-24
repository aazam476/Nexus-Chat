# Nexus Chat desktop

The Nexus Chat app for Windows, macOS and Linux: the client's web build in
an Electron window, with its own screen picker for calls, a tray, and a
global mute key during calls (ADR 0020). Packaging arrives later in
milestone M11.

## Run it

```bash
pnpm install
pnpm --filter @nexus-chat/api-client build
pnpm --filter @nexus-chat/client build:web
pnpm --filter @nexus-chat/desktop start
```

`NEXUS_WEB_DIR` points the app at another web build.

## How it is put together

- `src/main.ts` serves the web build from `app://nexus-chat`, a secure
  origin, so WebCrypto and IndexedDB work as in a browser. Every response
  carries a Content Security Policy that allows scripts only from the
  bundle.
- The window is sandboxed and context-isolated, without Node.js. It can
  only navigate within the app; links open in the system browser, and only
  `https:`, `http:` and `mailto:` links are handed over.
- `src/capture.ts` decides permissions: the microphone, camera,
  notifications, fullscreen and screen capture go to the app's own pages
  only, and every other request is refused. Sharing a screen asks the page
  to show its picker (`apps/client/src/desktop`) with the screens and
  windows the OS offers, and the window's sound where the OS can capture
  it (Windows, and macOS 13 or later).
- `src/tray.ts` decides the tray's menu (open, mute or unmute during a
  call, quit, in the words the page sends) and holds Ctrl+Shift+M (⌘⇧M)
  only during a call, to mute or unmute from any app. Closing the window
  hides it to the tray on Windows and macOS, and quits on Linux.
  `src/shellTray.ts` wires that to Electron.
- `assets/` holds the icons; `node scripts/icons.mjs` renders the PNGs
  from the SVGs.
- `src/preload.ts` is the only bridge to the page. Its calls include
  `setSourceChooser`, through which the page answers "which screen?", and
  `signInWithProvider`, which opens the provider in its own window and
  hands back the fragment of the redirect to `nexuschat://oidc-return`
  (ADR 0016). The shell, not the page, decides the return address.

## Test it

```bash
pnpm --filter @nexus-chat/desktop test
```

`src/files.ts`, `src/navigation.ts`, `src/capture.ts` and `src/tray.ts` hold every
decision the shell makes and are tested at 100 %. `main.ts`,
`shellTray.ts` and `preload.ts` only wire those decisions to Electron and are exercised by
starting the app, as the release gate's desktop test does.
