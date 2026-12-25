# Dependencies

Every runtime dependency has a one-line justification here or in an ADR
(spec §0.3). Versions are pinned exactly in `go.mod` and `package.json`;
Dependabot proposes updates weekly, except for `ts-mls`, whose patch has
to be checked and moved by hand with each release.

## Go: shipped in the server binary

| Module                        | Version | License | Why                                                                                      |
| ----------------------------- | ------- | ------- | ---------------------------------------------------------------------------------------- |
| `github.com/jackc/pgx/v5`     | v5.12.0 | MIT     | PostgreSQL driver and connection pool required by the spec; fastest maintained Go driver |
| `github.com/pressly/goose/v3` | v3.29.0 | MIT     | Migrations embedded in the binary and applied on start, as the spec requires             |

| `golang.org/x/crypto` | v0.60.0 | BSD-3-Clause | Argon2id password hashing (`argon2`), from the Go project |
| `golang.org/x/time` | v0.16.0 | BSD-3-Clause | Token-bucket rate limiting (`rate`), from the Go project |
| `github.com/google/uuid` | v1.6.0 | BSD-3-Clause | UUIDv7 identifiers; also the UUID type used by the generated API code |
| `github.com/oapi-codegen/runtime` | v1.8.0 | Apache-2.0 | Small runtime support library required by the code `oapi-codegen` generates |
| `github.com/coreos/go-oidc/v3` | v3.21.0 | Apache-2.0 | OIDC discovery and ID token verification for provider sign-in ([ADR 0016](adr/0016-oidc-sign-in.md)); brings `go-jose/v4` (Apache-2.0) |
| `golang.org/x/oauth2` | v0.37.0 | BSD-3-Clause | Authorization code exchange with PKCE for provider sign-in, from the Go project |
| `github.com/coder/websocket` | v1.8.15 | ISC | The WebSocket gateway ([ADR 0012](adr/0012-websocket-and-realtime-state.md)); `context`-based, no dependencies |
| `golang.org/x/image` | v0.47.0 | BSD-3-Clause | WebP decoding and high-quality resizing of profile pictures, from the Go project |
| `golang.org/x/sync` | v0.25.0 | BSD-3-Clause | A weighted semaphore that bounds how many uploaded pictures are decoded at once |
| `golang.org/x/net` | v0.64.0 | BSD-3-Clause | The HTML tokenizer (`html`) that reads a page's title and Open Graph tags for the link preview proxy, from the Go project |
| `github.com/pquerna/otp` | v1.5.0 | Apache-2.0 | TOTP (RFC 6238) enrollment URIs and code checks for two-factor login |
| `github.com/go-webauthn/webauthn` | v0.18.2 | BSD-3-Clause | WebAuthn ceremonies for passkeys and security keys; the maintained Go implementation, verifies attestation and assertions |
| `github.com/SherClockHolmes/webpush-go` | v1.4.0 | MIT | Web Push (RFC 8030) with payload encryption (RFC 8291) and VAPID (RFC 8292) for browser and UnifiedPush notifications |
| `github.com/yaronf/httpsign` | v0.6.5 | Apache-2.0 | Signs push relay requests (RFC 9421) through `libs/httpsignature`; brings `dunglas/httpsfv` (BSD-3-Clause) and `lestrrat-go/jwx` (MIT) |

Their own dependencies (`pgpassfile`, `pgservicefile`, `puddle`,
`interpolate`, `go-retry`, `multierr`,
`golang.org/x/text`) come with them and are covered by the license check.

## Bundled data

| Data                                                                                  | License | Why                                                                                                        |
| ------------------------------------------------------------------------------------- | ------- | ---------------------------------------------------------------------------------------------------------- |
| Common breached passwords (from SecLists `Pwdb_top-1000000.txt`, 10+ characters only) | MIT     | Breached-password check required by spec §4.1; see `apps/server/internal/auth/password/breached/README.md` |

## Container images

| Image                               | Pinned version                     | Why                                                               |
| ----------------------------------- | ---------------------------------- | ----------------------------------------------------------------- |
| `gcr.io/distroless/static-debian13` | by digest                          | Base of our images ([ADR 0015](adr/0015-container-deployment.md)) |
| `golang`                            | 1.27.5-trixie, by digest           | Build stage only                                                  |
| `postgres`                          | 18.6-alpine, by digest             | The database the spec requires                                    |
| `livekit/livekit-server`            | v1.13.11, by digest                | SFU and built-in TURN (spec §2)                                   |
| `coturn/coturn`                     | 4.18.0, by digest                  | TURN for P2P mode (`--profile p2p`)                               |
| `caddy`, `nginx`, `traefik`         | 2.11.9, 1.30.6, v3.7.17, by digest | Release-gate tests of the reverse-proxy examples only             |

## Go: shipped in the push relay binary

The relay shares `pgx`, `goose`, `golang.org/x/time`, `google/uuid` and
`oapi-codegen/runtime` with the server (same reasons as above), plus:

| Module                         | Version | License      | Why                                                                                                                                                                   |
| ------------------------------ | ------- | ------------ | --------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `github.com/yaronf/httpsign`   | v0.6.5  | Apache-2.0   | RFC 9421 HTTP message signatures and RFC 9530 content digests, used through `libs/httpsignature`; brings `dunglas/httpsfv` (BSD-3-Clause) and `lestrrat-go/jwx` (MIT) |
| `github.com/golang-jwt/jwt/v5` | v5.3.1  | MIT          | Signs the ES256 provider token APNs requires                                                                                                                          |
| `golang.org/x/oauth2`          | v0.37.0 | BSD-3-Clause | The service-account (JWT bearer) token flow FCM requires (`oauth2/jwt`), from the Go project                                                                          |

## Go: tests and build tools (not shipped)

| Module                                                             | Version  | License         | Why                                                                                                                                          |
| ------------------------------------------------------------------ | -------- | --------------- | -------------------------------------------------------------------------------------------------------------------------------------------- |
| `github.com/stretchr/testify`                                      | v1.12.1  | MIT             | Assertions, as the code standards specify                                                                                                    |
| `github.com/testcontainers/testcontainers-go`                      | v0.45.0  | MIT             | Starts PostgreSQL for database and contract tests                                                                                            |
| `github.com/getkin/kin-openapi`                                    | v0.153.0 | MIT             | Contract tests validate responses against `openapi.yaml`                                                                                     |
| `github.com/fxamacker/cbor/v2`                                     | v2.9.4   | MIT             | Builds WebAuthn authenticator responses in the passkey tests                                                                                 |
| `github.com/oapi-codegen/oapi-codegen/v2`                          | v2.8.2   | Apache-2.0      | Generates server interfaces from the OpenAPI file (Go `tool`)                                                                                |
| `github.com/sqlc-dev/sqlc`                                         | v1.31.1  | MIT             | Compiles SQL queries to typed Go (Go `tool`)                                                                                                 |
| golangci-lint, gobco, gremlins, go-licenses, govulncheck, gitleaks | see CI   | GPL-free        | Lint, branch coverage, mutation testing, license and vulnerability checks; installed in CI, not in `go.mod`                                  |
| `golang.org/x/pkgsite`                                             | v0.8.0   | BSD-3-Clause    | The Go documentation site (`scripts/docs-site.sh`); its dependencies are Go project and Google BSD modules; installed in CI, not in `go.mod` |
| Maestro CLI, Android emulator runner action                        | see CI   | Apache-2.0, MIT | Mobile end-to-end flows on an Android emulator; CI only (Maestro is downloaded and checksum-verified)                                        |

## TypeScript: `@nexus-chat/api-client`

No runtime dependencies: the generated client uses the platform `fetch`.

| Package (dev)                    | Version                 | License | Why                                                                                                 |
| -------------------------------- | ----------------------- | ------- | --------------------------------------------------------------------------------------------------- |
| `@hey-api/openapi-ts`            | 0.99.0                  | MIT     | Generates the client from `openapi.yaml`; supports TypeScript 6 (`openapi-typescript` does not yet) |
| `jest`, `ts-jest`, `@types/jest` | 30.5.2, 29.4.15, 30.0.0 | MIT     | Test runner required by the spec                                                                    |

## TypeScript: `@nexus-chat/client` and `@nexus-chat/ui`

Versions are the ones Expo SDK 58 is tested with (from `expo`'s own list of
compatible native modules), so the app builds on iOS, Android and the web.

| Package                                                                                      | Version                        | License    | Why                                                                                                                                                                                                                                                           |
| -------------------------------------------------------------------------------------------- | ------------------------------ | ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `@op-engineering/op-sqlite`                                                                  | 19.0.5                         | MIT        | The encrypted database on iOS and Android, built with SQLCipher and FTS5 (`"op-sqlite"` in package.json; ADR 0013)                                                                                                                                            |
| `expo-crypto`                                                                                | 58.0.7                         | MIT        | Random bytes for the database key on native, where Hermes has no WebCrypto                                                                                                                                                                                    |
| `react-native-quick-crypto`, `react-native-nitro-modules`, `react-native-quick-base64`       | 1.1.9, 0.37.2, 3.0.1           | MIT        | WebCrypto on iOS and Android, where Hermes has none: Ed25519, X25519, AES-GCM, HKDF and SHA-2 in native code (OpenSSL) for MLS, HPKE and attachments (ADR 0002); the other two are its required native bridge and Base64 module                               |
| `expo-image-picker`                                                                          | 58.0.10                        | MIT        | Choosing a photo from the library for group DM icons, profile pictures and image attachments; the system picker, so no broad storage permission                                                                                                               |
| `expo-document-picker`                                                                       | 58.0.4                         | MIT        | Choosing any file to attach, through the system's document picker                                                                                                                                                                                             |
| `expo-file-system`                                                                           | 58.0.13                        | MIT        | Reading a picked file to encrypt it, and writing a received file after decrypting it, on iOS and Android; already part of Expo                                                                                                                                |
| `expo-image-manipulator`                                                                     | 58.0.16                        | MIT        | Making image thumbnails and reading image dimensions on the sender's device before encryption (spec §4.5)                                                                                                                                                     |
| `expo-sharing`                                                                               | 58.0.22                        | MIT        | Opening or saving a received file through the system share sheet on iOS and Android                                                                                                                                                                           |
| `expo-network`                                                                               | 58.0.4                         | MIT        | Tells whether the phone is on mobile data, where photos are compressed by default (ADR 0014)                                                                                                                                                                  |
| `expo-notifications`                                                                         | 58.1.10                        | MIT        | The device's APNs or FCM token for notifications through the push relay (docs/push-notifications.md §2.2); only the relay sees it                                                                                                                             |
| `livekit-client`                                                                             | 2.26.3                         | Apache-2.0 | Calls through the instance's LiveKit server, and its frame-encryption worker, which also encrypts direct (P2P) calls with the MLS call key (ADR 0009, e2ee-design §9). `scripts/e2ee-worker.mjs` copies the worker from the pinned package into the web build |
| `@livekit/react-native`                                                                      | 3.2.0                          | Apache-2.0 | Calls on phones: LiveKit's React Native SDK, whose native frame cryptor encrypts every frame with the MLS call key (e2ee-design §9)                                                                                                                           |
| `@livekit/react-native-webrtc`                                                               | 150.2.0                        | MIT        | The native WebRTC stack under it: microphone, camera, screen and the video view on iOS and Android                                                                                                                                                            |
| `@livekit/react-native-expo-plugin`                                                          | 1.2.0                          | Apache-2.0 | Expo config plugin that sets up LiveKit's native SDK, and Android's screen-share foreground service                                                                                                                                                           |
| `@config-plugins/react-native-webrtc`                                                        | 15.0.2                         | MIT        | Expo config plugin for WebRTC's camera and microphone permissions                                                                                                                                                                                             |
| `fflate`                                                                                     | 0.8.4                          | MIT        | Reads Slack and Mattermost export ZIPs on the device for imports (ADR 0018); small and dependency-free                                                                                                                                                        |
| `fast-check` (dev)                                                                           | 4.10.2                         | MIT        | Property-based tests for the Markdown parser and message payloads (spec §7.1)                                                                                                                                                                                 |
| `expo`, `expo-router`, `expo-constants`, `expo-linking`, `expo-status-bar`, `expo-system-ui` | 58.0.x                         | MIT        | The app framework and file-based navigation the spec names (spec §2)                                                                                                                                                                                          |
| `react`, `react-dom`, `react-native`, `react-native-web`                                     | 19.3.0, 19.3.0, 0.88.1, 0.21.4 | MIT        | React Native, and its web renderer for the web build                                                                                                                                                                                                          |
| `react-native-reanimated`, `react-native-worklets`                                           | 4.7.1, 0.13.0                  | MIT        | Animations on the UI thread (ADR 0017)                                                                                                                                                                                                                        |
| `react-native-gesture-handler`, `react-native-screens`, `react-native-safe-area-context`     | 3.3.0, 4.30.1, 5.11.1          | MIT        | Native gestures, native screen containers and notch-safe layouts, required by Expo Router                                                                                                                                                                     |
| `expo-secure-store`                                                                          | 58.0.2                         | MIT        | Keychain / Keystore storage for the session on iOS and Android (spec §5.3)                                                                                                                                                                                    |
| `expo-web-browser`                                                                           | 58.0.7                         | MIT        | The in-app browser session for provider sign-in on mobile (ADR 0016)                                                                                                                                                                                          |
| `i18next`, `react-i18next`                                                                   | 26.7.2, 17.1.13                | MIT        | Every user-facing string comes from translation files (spec §4.13); the newest majors were released the day before and are left to settle                                                                                                                     |

| Package (dev)                                              | Version         | License    | Why                                                                                                             |
| ---------------------------------------------------------- | --------------- | ---------- | --------------------------------------------------------------------------------------------------------------- |
| `jest-expo`, `@testing-library/react-native`               | 58.0.14, 14.1.0 | MIT        | Component and hook tests in React Native's environment (spec §7.1)                                              |
| `fake-indexeddb`                                           | 6.2.7           | Apache-2.0 | Tests the web storage without a browser                                                                         |
| `@eslint-react/eslint-plugin`, `eslint-plugin-react-hooks` | 5.28.8, 7.1.1   | MIT        | React and hooks rules                                                                                           |
| `eslint-plugin-react-native-a11y`                          | 3.5.1           | MIT        | Accessibility rules for React Native (spec §7.2); its peer range predates ESLint 10 but its rules run unchanged |
| `eslint-plugin-i18next`                                    | 6.1.5           | ISC        | Rejects text written directly into screens (spec §4.13)                                                         |

## TypeScript: `@nexus-chat/crypto`

| Package                                            | Version             | License | Why                                                                                                                                                                                                                                                                                                                  |
| -------------------------------------------------- | ------------------- | ------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `ts-mls`                                           | 1.6.4 (patched)     | MIT     | MLS (RFC 9420) on every platform (ADR 0002); `patches/ts-mls@1.6.4.patch` fixes issue #858 and caches subtree hashes                                                                                                                                                                                                 |
| `@noble/curves`, `@noble/ciphers`, `@noble/hashes` | 2.0.1, 2.1.1, 2.0.1 | MIT     | Loaded by ts-mls where WebCrypto lacks an algorithm; versions are the exact ones ts-mls pins (`@noble/hashes` matches `@noble/curves`). `@noble/hashes` also hashes attachment streams piece by piece, which WebCrypto cannot                                                                                        |
| `libsodium-wrappers-sumo`                          | 0.8.4               | ISC     | libsodium for web, desktop and Node: secretstream for attachments over 64 MiB now; Argon2id (`crypto_pwhash`, only in the sumo build), `crypto_kx` and Ed25519 for key backup and device linking next (e2ee-design.md §1). React Native uses `react-native-libsodium` (same API), added with the native storage work |
| `@scure/bip39`                                     | 2.4.0               | MIT     | The BIP-39 English word list and checksum for the 24-word recovery phrase (e2ee-design.md §5); by the author of `@noble/*`, and it brings its own `@noble/hashes` 2.4.0                                                                                                                                              |

| Package (dev)                                           | Version        | License    | Why                                                               |
| ------------------------------------------------------- | -------------- | ---------- | ----------------------------------------------------------------- |
| `@hpke/chacha20poly1305`, `@hpke/dhkem-x448`            | 1.8.0, 1.8.0   | MIT        | Let the interop vectors run ciphersuites 3–7, which we do not use |
| `jest`, `ts-jest`, `@types/jest`, `@types/node`         | see package    | MIT        | Tests                                                             |
| `@stryker-mutator/core`, `@stryker-mutator/jest-runner` | 10.1.1, 10.1.1 | Apache-2.0 | Mutation testing of `packages/crypto` (spec §7.1: ≥ 70%)          |
| `fast-check`                                            | 4.10.2         | MIT        | Property-based round-trip tests (spec §7.1)                       |

## TypeScript: `@nexus-chat/desktop`

The desktop app ships Electron and the client's web build; it has no other
runtime dependencies.

| Package                          | Version                 | License | Why                                                                                                                                        |
| -------------------------------- | ----------------------- | ------- | ------------------------------------------------------------------------------------------------------------------------------------------ |
| `electron`                       | 45.2.3                  | MIT     | The desktop shell the spec names (spec §2); its install script downloads the Electron binary and checks it against the release's checksums |
| `@types/node`                    | 26.6.6                  | MIT     | Node.js types for the main process (dev)                                                                                                   |
| `electron-builder`               | 26.18.0                 | MIT     | Builds the store and download packages (dmg, Mac App Store, NSIS, MSIX, AppImage, deb, Flatpak) from one config (dev)                      |
| `jest`, `ts-jest`, `@types/jest` | 30.5.2, 29.4.15, 30.0.0 | MIT     | Test runner required by the spec (dev)                                                                                                     |

## TypeScript: `@nexus-chat/e2e` (dev only)

| Package                | Version | License    | Why                                                                        |
| ---------------------- | ------- | ---------- | -------------------------------------------------------------------------- |
| `@playwright/test`     | 1.65.0  | Apache-2.0 | Browser and Electron end-to-end tests the spec names (spec §7.2)           |
| `@axe-core/playwright` | 4.14.0  | MPL-2.0    | axe-core accessibility checks on every screen (spec §7.2), used unmodified |
| `@types/node`          | 26.6.6  | MIT        | Node.js types for the test code                                            |

The release gate also runs the OWASP ZAP baseline scan from the
`ghcr.io/zaproxy/zaproxy` image (Apache-2.0), pinned by digest in
`scripts/release-gate.sh`; its accepted findings are listed with reasons in
`scripts/zap/rules.tsv`.

## TypeScript: workspace tooling (dev only)

`typescript` 6.0.3, `eslint` 10.14.0, `typescript-eslint` 8.72.1,
`@eslint/js`, `eslint-plugin-jsdoc` (BSD-3-Clause), `eslint-plugin-tsdoc`,
`globals`, `prettier` 3.9.10, `turbo` 2.11.10 and
`license-checker-rseidelsohn` (BSD-3-Clause). All MIT unless noted.

**Why TypeScript 6.0.3 rather than 7.0.2:** TypeScript 7 is the new native
compiler and does not yet provide the JavaScript API that typed ESLint rules
(`typescript-eslint`, which supports `<6.1`) and `ts-jest` (`<7`) depend on.
Using two compilers would mean two sets of type errors. We move to 7 when
both tools support it.

## Security and compatibility overrides

Declared in `pnpm-workspace.yaml`. Each one is removed once the parent package
ships the fix.

| Override                                                  | Reason                                                                                       |
| --------------------------------------------------------- | -------------------------------------------------------------------------------------------- |
| `js-yaml` 4.x → 4.3.2                                     | Three high-severity CPU-exhaustion advisories, reached through `@hey-api/openapi-ts`         |
| `eslint-plugin-tsdoc` → `@typescript-eslint/utils` 8.72.1 | The plugin pins a version that predates TypeScript 6 support                                 |
| `cross-spawn` 7.x → 7.1.2                                 | Critical command-injection advisory (Windows), reached through Expo's CLI                    |
| `ws` 7.x → 7.5.16, 8.x → 8.23.4                           | High-severity memory-exhaustion advisory, reached through Expo's CLI and Metro               |
| `parse5` 7.x → 8.1.1                                      | High-severity advisory, reached through jsdom for Jest; 8 is the first fixed major           |
| `tar` < 8.0.2 → 8.2.0                                     | High-severity extraction advisories, reached through the license checker's pacote            |
| `glob` 9–14.0.5 → 14.0.6                                  | Two moderate advisories, reached through Jest, Expo's CLI and the license checker            |
| `minimatch` 7–11.0.7 → 11.0.22                            | Two moderate advisories, reached through ESLint, Jest, Stryker and electron-builder          |
| `node-forge` < 1.4.4 → 1.4.5                              | Low-severity advisory, reached through Expo's CLI                                            |
| `postcss-selector-parser` 7.x → 7.1.8                     | Moderate CPU-exhaustion advisory, reached through the license checker                        |
| `qs` < 6.16.1 → 6.17.2                                    | Four moderate denial-of-service advisories, reached through Stryker                          |
| `semver` 7.x → 7.8.6                                      | Moderate CPU-exhaustion advisory, reached through electron-builder and `@hey-api/openapi-ts` |
| `terser` 5.x → 5.51.4                                     | Moderate source-disclosure advisory, reached through Metro                                   |

`pnpm audit` reports no known vulnerability with these overrides in place
(December 2026). None of the packages in the table ships in an app or image.

## Allowed licenses

The license check (`scripts/check-licenses.sh`) allows: Apache-2.0, MIT,
BSD-2-Clause, BSD-3-Clause, ISC, MPL-2.0 (unmodified use), 0BSD, Unlicense
and CC0-1.0. For JavaScript tooling it also allows these permissive
licenses, which appear only in development dependencies:

- BlueOak-1.0.0: a permissive license similar to MIT
- Python-2.0: the PSF license of `argparse`, a permissive license
- CC-BY-3.0 and CC-BY-4.0: data files (SPDX license lists, browser data)
  that require attribution only
- WTFPL: `truncate-utf8-bytes`, which electron-builder uses to shorten
  file names while packaging the desktop app; a permissive license with no
  conditions, and the package is not in the app

GPL, LGPL and AGPL are never allowed, including when compiled into a
package whose own metadata says otherwise (ADR 0020 found one such case). CI proves the check works by running it
against `scripts/license-fixtures/gpl-dependency`, which must fail.
