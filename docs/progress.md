# Progress

Updated at the end of every milestone. The plan is in
[roadmap.md](roadmap.md).

## Done

### Phase 0: Research and design

Architecture, threat model, E2EE, federation and push designs, roadmap,
platform support research, and ADRs 0001–0013. Decisions marked
**[REVIEW]** are still waiting for maintainer approval.

### M0: Foundation

- pnpm + Turborepo workspace, Go workspace (`go.work`) with `apps/server`
  and `apps/push-relay`.
- Server: configuration from the environment, first-boot secret
  generation (token signing, federation, push relay, VAPID, LiveKit, TURN),
  PostgreSQL via pgx, embedded goose migrations, the first sqlc store,
  `/healthz` and `/readyz` generated from `openapi.yaml`, graceful shutdown,
  request logging without sensitive data.
- Push relay: configuration and `/healthz`.
- `@nexus-chat/api-client`, generated from the same OpenAPI file.
- Tests: unit tests, database tests (Testcontainers or
  `NEXUS_TEST_DATABASE_URL`), and black-box contract tests that run the real
  binary and validate responses against the OpenAPI file.
  Coverage at completion: server 92.9% statements / 85.7% branches; push
  relay 93.8% / 90.0%; api-client 100%.
- CI: lint and format (golangci-lint, ESLint, Prettier), type check, tests
  with `-race`, coverage gates, generated-code drift check, license checks
  with a GPL self-test, govulncheck, `pnpm audit`, gitleaks, CodeQL,
  Dependabot.
- Contributor docs: README, CONTRIBUTING, code standards, getting started,
  SECURITY, Code of Conduct, per-app READMEs, dependency register.

### Decisions approved after Phase 0

- Desktop notifications arrive over the app's live connection (no Web Push
  in Electron).
- One MLS group per channel audience.
- Membership changes through signed directives.
- Attachments above 64 MiB with streaming encryption, per-server limits, and
  optional sender-side lossy compression (ADR 0014).

Still open: the remaining §10 items (MLS library, history sharing, password
handling, federation, push relay details, search, server address syntax,
voice switching, reports, Mac App Store limits). Work continues on the
recommended options; M2 uses Argon2id, which is the spec's baseline.

### M1: Deployable instance

- `docker compose up -d` with only `.env` (two required values) brings up
  server, PostgreSQL and LiveKit; `--profile p2p` adds coturn. LiveKit and
  coturn configs are generated from first-boot secrets.
- Setup: one-time token in the logs, `POST /api/v1/setup` creates the first
  admin (Argon2id) and saves name, domain and registration mode in one
  transaction; rate limited per client IP.
- HTTPS from certificate files in `DATA_DIR/tls`: validated (key, chain,
  validity, domain), hot-reloaded, expiry warnings at 30/7/1 days.
- `TRUSTED_PROXIES`: real client IP and scheme behind proxies.
- Images: distroless, privilege drop after taking ownership of `/data`,
  built-in healthcheck; release workflow with multi-arch builds, SBOM and
  provenance attestations, keyless cosign signatures; Trivy gate.
- Release gate in CI: clean install from `docker-compose.yml` and
  `.env.example`, on localhost and behind Caddy, Nginx and Traefik (each
  example in `docs/self-hosting.md` is the tested file).
- Coverage at completion: server 95.6% statements / 91.7% branches.

### M2: Accounts and client shell

- Sessions: hashed 256-bit tokens, sliding 90-day expiry, list and revoke,
  default-deny authentication checked against the OpenAPI contract.
- Password login with per-IP rate limits, progressive per-account delays
  and timing-equalized unknown accounts; breached-password check (bundled
  SecLists list, MIT).
- Registration (open, invite-only, closed) with admin-managed invites;
  email verification and password reset through an SMTP mailer with
  embedded templates; reset logs out every session.
- Second factors: TOTP apps (secrets encrypted at rest, replay-proof),
  ten single-use backup codes, FIDO2 security keys, and passwordless
  passkey login (go-webauthn, tested end to end with a software
  authenticator). An MFA challenge allows exactly one attempt.
- Admin APIs: upload, inspect and remove the HTTPS certificate (validated
  before anything is saved, served at once); SMTP settings (the password is
  never returned, and stored AES-256-GCM encrypted with its own key) and a
  rate-limited test email to the admin's own address.
- Public `GET /api/v1/instance`: name, registration mode and whether the
  connection is secure, which drives the client's HTTPS warning.

- Sign-in with OpenID Connect providers configured by the admin (ADR 0016):
  authorization code with PKCE and nonce, completion bound to the client
  that started the flow (no login or link CSRF), sign-up following the
  registration mode, linking and unlinking, client secrets encrypted.

- Profiles: display name and bio, profile pictures (PNG, JPEG, WebP, GIF up
  to 8 MB, cropped and resized to 512×512, re-encoded so no metadata such
  as GPS positions survives, animated GIFs kept animated), status and
  custom status with expiry.
- WebSocket gateway (`docs/realtime-protocol.md`): identify, heartbeats
  that re-check the session, resume with replay of the last 500 events,
  presence with automatic idle, frame limits; fuzz-tested frame parser.

- Client (ADR 0017): the Expo app with Expo Router, `packages/ui` (tokens
  checked for WCAG AA contrast in both themes, motion constants with
  reduced motion, accessible primitives), translations from `locales/`,
  the instance picker, setup wizard, sign-up, password login with second
  factor, passkey login on web, provider sign-in (web redirect and mobile
  in-app browser), the HTTPS warning, and a home screen with status and
  live presence over the gateway. The session is kept in the Keychain or
  Keystore on mobile and in IndexedDB under a non-extractable WebCrypto key
  on web. The server serves the web build with a strict Content Security
  Policy.

- Desktop shell (`apps/desktop`, Electron): the web build served from a
  secure `app://` origin with a strict Content Security Policy, a
  sandboxed window that can only navigate within the app (links open in
  the system browser), all permission requests refused, and provider
  sign-in in its own window, returning to `nexuschat://oidc-return`.

- Browser release gate (`tests/e2e`, Playwright): setup wizard → admin →
  second user → live status on a second device → reload and logout, plus
  the desktop app, with axe-core on every screen (no serious or critical
  violations). It runs in the release gate over localhost and through
  Caddy, Nginx and Traefik, where Chromium trusts the test certificate's
  key so the page stays a secure context. An OWASP ZAP baseline scan runs
  against the set-up instance; it led to `connect-src 'self'`,
  Permissions-Policy, Cross-Origin-Embedder-Policy and
  Cross-Origin-Resource-Policy headers.

- Certificate expiry emails: 30, 7 and 1 days before the HTTPS certificate
  expires, `ADMIN_EMAIL` gets an email through the instance's SMTP
  settings, once per threshold and certificate, even across restarts.

- Recent re-authentication: removing an authenticator app or a security
  key or passkey, replacing backup codes, adding a passkey or security key,
  and linking or unlinking a provider need the session to have logged in,
  or confirmed its password (`POST /api/v1/auth/reauthenticate`), within
  the last 10 minutes, so a stolen session cannot add its own way back in.
  Account deletion uses the same check.

- Mutation testing with gremlins in CI on every authentication package:
  89–100% of mutants caught, against a 70% minimum (ADR 0001).

- Admin panel in the client: the HTTPS certificate (status, names, issuer,
  expiry, a warning banner from 30 days before expiry, install by pasting
  the PEM files, removal after a confirmation) and the email settings (the
  saved password is never shown; a test email goes to the admin), under
  the plain-HTTP warning. The release gate opens it and runs axe on it.

- Worst-case UI (code standards §8.5): permanent demo, worst-case and
  right-to-left fixtures (`tests/fixtures`) used by component tests and by
  Playwright visual checks of every screen in both themes at 320, 390 and
  1280px, with layout checks (no clipped text, sideways scrolling or
  overlapping controls), axe, and pixel snapshots taken in the pinned
  Playwright image. Running them found and fixed: the custom status was
  never shown or settable, and changing status would have cleared it;
  wrapped button labels were left-aligned; certificate names ran together
  in one paragraph; names in sentences lacked bidirectional isolation.

- Motion pass for the milestone (code standards §8.5): finding
  opportunities, removing motion and planning improvements. Nothing needed
  removing (only the press scale and the platform's screen transitions
  move). Added: links dim while pressed (120ms); errors, confirmations
  and new form steps fade in (150ms and 200ms, opacity only, so reduced
  motion keeps them); a busy button shows its spinner only after 250ms, so
  fast requests no longer flash one. Rejected: motion on the status and
  option pickers (frequent, and the check mark already shows the choice),
  on the HTTPS and expiry warnings (they must be read at once), and on
  keyboard focus. The final animation review skill is not available in
  this environment; the changes were reviewed against the same rules by
  hand, and press feel still needs a check on a real device.
- Maestro flows (`apps/client/.maestro`): setup wizard, wrong password,
  login and logout, and sign-up, run in CI on an Android emulator against
  a fresh instance with the release APK. The same flows run on the iOS
  Simulator once the macOS build pipeline exists (M11), since iOS builds
  need macOS runners.

### M3: Crypto core [REVIEW]

- `packages/crypto` with the MLS engine on ts-mls 1.6.4: create a group,
  add and remove devices, join from a Welcome, refresh keys, encrypt and
  decrypt, at 100% branch coverage.
- All 148 mlswg passive-client interop vectors pass in CI (pinned commit,
  checksum-verified download); issue #858 has a regression test and a
  one-character patch; CI checks reviewed and unreviewed advisories
  against the pinned version.
- Server key-package directory (`internal/keypackages`): each device (for
  now, each session) uploads one-time key packages and one last-resort
  package (`POST /api/v1/key-packages`), sees its stock and when to refill
  (`GET`), and others claim one per device of a user
  (`POST /api/v1/users/{userId}/key-packages/claim`), with one-time ones
  used up and the last resort kept. The server stays MLS-free and checks
  only the header (MLS 1.0, key package, ciphersuite 0x0001) and size.
  Claims are rate-limited per claiming user; packages go with the session.
- Attachment encryption (`attachments/attachments.ts`): a fresh key per
  file; one-shot AES-256-GCM (WebCrypto) up to 64 MiB, libsodium
  secretstream in 1 MiB pieces above, read and written as streams. Cut-off,
  reordered, extended or changed files are refused, and the ciphertext
  SHA-256 is checked. Tink's streaming format was dropped: there is no
  maintained JavaScript implementation (ADR 0014).
- Identity keys (`identity/identity.ts`): master and self-signing keys,
  device certificates over `@user@instance/deviceId` and the device's MLS
  signature key, chain checks, self-signing key rotation, and the safety
  number. Every group checks credentials (`identity/credential.ts`): a
  device is admitted, and a Welcome accepted, only if each member's
  certificate chains to its user's trusted identity.
- Published identities on the server (`internal/identities`, migration
  00011): `PUT /api/v1/identity` stores a user's master and self-signing
  public keys after checking the master key's Ed25519 signature (the same
  statement the client signs; a test checks a signature made by the
  TypeScript code). A new self-signing key under the same master key is
  accepted as is; a new master key needs a recent login.
  `GET /api/v1/users/{userId}/identity` returns it. The package is under the
  100% branch and mutation gates. Pinning on first contact is client work.
- Key-backup storage (`internal/keybackup`, migration 00012):
  `GET /api/v1/key-backup` returns the user's salt (made on first use),
  wrapped backup keys and blob list; `PUT`/`DELETE` on
  `/api/v1/key-backup/wrapped-keys/{method}` turn unlock methods on and off
  (recent login required); `/api/v1/key-backup/blobs/{name}` stores sealed
  blobs (1 MiB each, 10,000 per user). An email password reset deletes the
  password copy in the same statement that sets the new password. Under
  the 100% branch and mutation gates.
- Every request body is now capped at 16 MiB (`MaximumRequestBody`).
- History keys and archive copies (`history/archive.ts`): the history key
  is the MLS exporter over the channel and epoch; an archive copy seals the
  plaintext with it (AES-256-GCM) together with the sender's credential,
  MLS signature key and labelled signature, so it can be checked without
  that epoch's tree. History bundles (`history/bundle.ts`) carry a
  channel's keys to new members (ADR 0003's recommended design, built
  while the ADR is still Proposed).
- Encrypted device database (ADR 0013, `apps/client/src/storage`): records
  by collection and ID in SQLCipher (op-sqlite, key in the Keychain or
  Keystore) on native, and AES-GCM-sealed IndexedDB records on web, bound
  to their place. The desktop app wraps the data key with `safeStorage`
  (only for the app's own pages; declined where Linux has no keyring).
- Mutation testing of `packages/crypto` with Stryker (CI job "Mutation
  testing (crypto)", break at 70%): 90.9% of 640 mutants caught. The
  interop vectors are left out of mutation runs, since they test ts-mls.
- Property-based round-trips (fast-check) for the length-prefixed layout,
  device credentials, history bundles, and attachment streams split at
  random points on both sides.
- Key backup (`backup/backup.ts`): a random backup key seals named blobs
  (XChaCha20-Poly1305) and is wrapped under each unlock method: a 24-word
  recovery phrase (BIP-39, 256 bits, HKDF with the user's salt), the
  password (Argon2id, 3 passes, 256 MiB by default and never under 64 MiB,
  then HKDF with the backup context), or a passkey's PRF output. The
  additional data names each blob and method, so copies can't be swapped.
  Server storage and the signup screens come next.
- Device linking (`linking/linking.ts`): `crypto_kx` between the two
  devices, started from a QR code or through the server with a commitment
  to the new device's key; a 6×4-digit comparison code over both keys; and
  sealed transfers each way. Tests cover a relay in the middle. The server
  relay and the screens come with the device list.
- Performance at 10–2,000 devices is in ADR 0002. The M3 review kept
  ts-mls (ADR 0002 accepted): the patch now caches subtree hashes, which
  makes applying a commit about 27% cheaper at 1,000–2,000 devices, and
  very large channels batch membership changes. Still to do: reuse
  imported WebCrypto keys, and measure on a mid-range Android phone.

### M4: DMs and E2EE messaging

- Friends, blocks and privacy (`internal/social`, migration 00013):
  friend requests (send, accept, decline, cancel; requesting someone who
  requested you accepts theirs), removing friends, blocking (ends any
  friendship and request, stops requests and DMs both ways, not revealed
  to the blocked user), and who may DM you (everyone / friends / friends
  and server members, the default) or friend-request you (everyone, the
  default / server members / nobody). Friend requests are rate-limited per
  sender. Both users' devices get a `relationship_update` event.
- DMs and group DMs (`internal/conversations`, migration 00014): one DM
  per pair of users, created only if the other's privacy setting allows
  and neither blocked the other (an existing DM stays readable after a
  block, but nobody can send); group DMs of 3 to 25 members with a name,
  adding members, leaving and renaming. Each conversation is one MLS group
  whose ID the server picks. GROUP_DM_MAX_MEMBERS (3 to 100, default 25)
  sets the largest group DM; group icons are processed like profile
  pictures and served at random, cacheable addresses.
- The MLS delivery service (`internal/delivery`, migration 00015): one
  commit per epoch (first wins, others get `wrong_epoch` or
  `epoch_conflict`), with the GroupInfo kept for external joins; welcomes;
  application messages with their archive copies (duplicate message IDs
  refused); fetching live copies by ID and archive copies by time; and a
  membership directive, signed with the instance key, when someone leaves
  a group DM. The server reads only the cleartext MLS header
  (`mlsheader`, fuzz-tested, checked against messages from ts-mls). Devices
  hear about changes through `conversation_update` and `mls_messages`.
- Message payloads (`apps/client/src/messaging/payload.ts`): one
  versioned JSON object per MLS message; text (with replies, attachments
  and a link preview), edits, deletions and reactions name the message
  they act on. Malformed or unknown payloads are dropped, with every
  attachment field checked.
- The Markdown subset (`messaging/markdown.ts`): bold, italic,
  strikethrough, spoilers, inline and fenced code, quotes, safe links
  (http, https, mailto only) and mentions, with flanking rules so `2 * 3`
  stays text, a nesting limit, and property tests that it never throws.
- The client messaging engine (`apps/client/src/messaging/engine`):
  - identity setup: a new account's first device creates the identity
    keys, publishes them and backs them up under a 24-word recovery
    phrase (shown once); a later device restores from the phrase;
  - this device's MLS signature key, certified by the self-signing key,
    and a stock of 50 key packages kept on the server;
  - trust on first use: each user's master key is pinned, and a changed
    one is flagged rather than trusted until accepted;
  - conversations: the first device creates the group and adds every
    other member device; others join by Welcome, or by external commit
    when the group is already running; sync applies commits, Welcomes,
    messages and signed removal directives in order; sends carry an
    archive copy and retry once after catching up on a stale epoch.
    Tested end to end with real MLS against an in-memory delivery service
    that follows the server's rules, plus the HTTP adapter against a fake
    server.
- Decrypted messages and the device's own sends are kept in the
  encrypted device database, in the same pass that moves the
  conversation's cursor; each signed-in account gets its own part of the
  database.
- The messenger (`messaging/messenger.ts`) and `MessagingProvider`: they
  set up the identity and device keys once a user is logged in (the
  device is its session), run each conversation's work one step at a
  time, and apply new messages when the gateway sends `mls_messages`. A
  new recovery phrase stays on the device until the user confirms it by
  typing back three of its words.
- Screens: the recovery phrase (shown, then checked), restoring on a new
  device, the conversation list, a conversation (Markdown, replies,
  reactions, edits, deletes, a warning with "trust the new identity" when
  a member's identity changed), and friends (requests both ways, removing,
  starting a DM). Home leads to them, or to the recovery step first.
- Typing indicators: a device sends `typing` while its user types (at
  most every 3 seconds); the gateway relays it, at most every 2.5 seconds
  per connection and conversation, as `typing_start` to the other members,
  and only from someone who may send there. The conversation shows "Grace
  is typing…" for 6 seconds, or until her message arrives.
- Read state: the server keeps each member's read position (the
  delivery ID of the last message they saw) and counts the messages from
  others after it, so every device agrees. The list shows unread counts;
  a conversation marks where new messages begin, offers "Jump to first
  unread", and marks everything shown as read.
- Mentions: typing `@` and part of a name suggests the conversation's
  members (by username or display name), and choosing one writes `<@id>`;
  every device shows it as `@Display Name`, with mentions of the user (or
  `@everyone` and `@here`) highlighted. The conversation list shows an
  "@N" badge for unread messages from others that mention the user,
  counted on the device, since the server cannot read messages.
- Group DMs in the app: "New group" picks two or more friends (up to the
  instance's limit) and an optional name; group settings rename the
  group, set or remove its icon (the system photo picker,
  `expo-image-picker`), add friends while there is room, and leave after
  a second press.
- Attachments: devices encrypt each file (AES-256-GCM up to 64 MiB, the
  libsodium secretstream above) and upload only ciphertext to
  `POST /api/v1/conversations/{id}/attachments`, which checks the
  declared size against the instance limit before reading, streams to
  disk, and refuses a file of any other length. The key, hash, name, size,
  dimensions and an encrypted 320-pixel thumbnail (made on the sender's
  device) travel in the MLS message. The Admin panel sets the limit (1 MiB
  to 4 GiB, 25 MiB by default). The composer attaches photos, videos and
  any file; messages show image thumbnails and open files through the
  Optional lossy compression (ADR 0014):
  photos (JPEG, HEIC, WebP, and PNG without transparency) also get a WebP
  copy at quality 82 and at most 2560 pixels, made on the device, which is
  sent instead unless the user picks "Send original quality" or the copy is
  not smaller; animations and transparent images are sent as they are.
  Location and other metadata are taken out of every photo, originals
  included (JPEG, PNG and WebP losslessly; HEIC originals become
  full-quality JPEG). A setting on the home screen chooses the default:
  compress on mobile data (the default; never in browsers and the desktop
  app), always, or never. Videos are sent in original quality for now, and
  the composer says so.
- Link previews: the sender's device previews the first web link of a
  message (Open Graph, then Twitter, then the page title), uploads its
  image as an encrypted attachment and puts the preview in the message;
  recipients never fetch the link, and a preview whose link is not in the
  message is not shown. Phones fetch the link themselves and the desktop
  app fetches it in its main process. A plain browser uses the instance's
  preview proxy (`GET /api/v1/link-previews`), which refuses private and
  local addresses at connect time, caps sizes, redirects and time, and is
  off until the admin turns it on; the composer then says the instance
  sees the link. Making a preview never holds a message up more than four
  seconds, and a message goes out without one if it fails.
- Native crypto on iOS and Android: Hermes has no WebCrypto, so the app's
  entry installs `react-native-quick-crypto` (OpenSSL) as `crypto` before
  anything else loads, giving MLS, HPKE and attachments native Ed25519,
  X25519, AES-GCM, HKDF and SHA-2. Hermes also has no WebAssembly, so on
  iOS and Android Metro resolves libsodium to its CommonJS build, which
  carries libsodium's plain JavaScript fallback (the ES module build is
  WebAssembly only); browsers and the desktop app keep WebAssembly. The
  Android end-to-end flow now checks
  that a new user's device sets up encryption and shows the recovery
  phrase.
- WebSocket fuzzing: besides the frame parser, a fuzz target sends an
  identified gateway connection sequences of arbitrary frames (heartbeats,
  activity, typing, repeated identify and unknown types) and checks it
  still answers a heartbeat or closes with a documented code, never an
  internal error or a hang. CI fuzzes it on every run.
- History on a user's new device (ADR 0003, case 1): every device keeps
  the history key of each epoch it passes through and adds it to the key
  backup, one sealed blob per conversation (`history.<id>`). A device
  restored from the recovery phrase reads the archive copies it missed with
  those keys the first time it opens each conversation, checking each
  sender as for live messages.
- Two bugs the browser flow found and fixed: the Content Security Policy
  blocked libsodium's WebAssembly (now `'wasm-unsafe-eval'`, which allows
  WebAssembly but not JavaScript eval), so encryption could not be set up
  in browsers or the desktop app; and a device that synced a conversation
  before it knew its members dropped the Welcome and joined a second time,
  leaving a duplicate leaf that blocked every later join.
- The release gate now has two people sign up, write down their recovery
  phrases, become friends and message each other live (with typing, a
  reply and a reaction), and
  a second device of one of them restores from the phrase and reads the
  conversation.
- Visual checks of the conversation list and a conversation, in every
  dataset, theme and width: the fake instance can now act as a delivery
  service (`tests/e2e/src/fakeMessaging.ts`), so the browser sets up
  encryption for real, writes down its phrase and sends the dataset's
  messages. They found and fixed: long conversation names cut to one line
  (list rows now wrap; previews are shortened to 100 characters instead),
  and two WCAG 2.5.3 label-in-name failures (rows are now named by what
  they show, and a hidden spoiler shows the word "Spoiler" rather than
  keeping its text, hidden, in the page).
- `packages/crypto` saves and loads group and member state for the
  device database, joins by external commit, and returns a GroupInfo with
  every commit.
- Two M3 items moved here, since they need the key-setup screens and the
  native crypto stack. The E2E "signup → recovery phrase → second device"
  now runs in the release gate (above). The RFC 9420 vectors now also run
  on Hermes: CI's Android test build has a self-test screen (present only
  when `EXPO_PUBLIC_NEXUS_VECTORS_URL` is set at build time) that fetches
  the pinned vector files from the CI machine and runs every
  passive-client case with the same runner as the Node tests
  (`packages/crypto/src/mls/vectors.ts`); the Maestro flow `4-vectors`
  waits for all of them to pass.

### M5 to M12: Servers, search, moderation, push, calls, federation, desktop and account lifecycle

Every milestone of [roadmap.md](roadmap.md) is built. The parts that are
not finished are under [Known issues](#known-issues).

- Permission resolution (`apps/server/internal/permissions`), the one
  module that decides what a member may do: the 27 permissions of spec
  §4.4, `@everyone` and roles, `ADMINISTRATOR` and the owner, channel
  overrides for `@everyone`, roles and members, `VIEW_CHANNEL` gating,
  timeouts, and role order for managing others. The algorithm, a worked
  example and who enforces what are in [permissions.md](permissions.md).
  Every combination of the deciding layers (1,944 cases) is checked
  against the rule written the other way round, with property tests on
  top; the package is in the 100% branch and mutation-tested list.
- Servers on the server side (`apps/server/internal/servers`, API tag
  `servers`): creating a server (with `@everyone`, a text and a voice
  category, #general and General), settings including the server's own
  attachment limit and "compress media by default", leaving and deleting;
  categories, text and voice channels with topics and drag-and-drop order;
  roles with colours, permissions and order; channel overrides for roles
  and members; giving and taking roles; and invite links with optional
  expiry and use limits. Every check goes through the permission module:
  nobody grants a permission they lack or acts on a role at or above
  their own, and rearranging channels needs seeing every channel. Members
  hear about changes through the `server_update` gateway event. The
  "friends and server members" privacy choices now count shared servers.
- Channel audiences on the server: each text channel is encrypted in the
  MLS group of everyone who can see it, and channels with the same audience
  share one group. The server works the groups out again after every
  change (joins, leaves, roles, overrides, new channels) in one locked
  transaction, adds people to the groups they may now join, and publishes
  removal directives for those who lost a channel. Channel messages go
  through their own endpoint, which checks `SEND_MESSAGES` there and tags
  each copy with its channel; a channel's archive spans every group it has
  been in.
- Channels in the messaging engine: a device joins an audience's group,
  sends in its channels, and syncs it once for all of them. Each message
  carries its channel inside the encryption, and one whose server tag names
  another channel is dropped. History keys are kept per channel, by group
  and epoch, in the device and the key backup. When someone new joins, a
  member device sends a history bundle for each channel whose permissions
  let them read earlier messages (worked out on the device with the same
  rules as the server), unless another member's came first; the newcomer
  then reads that history from the channel's archive.
- Server screens: the server list (from Home), creating a server, joining
  with an invite code or link (`/invite/<code>` links open the app on the
  invite), a server's channels under their categories, a text channel with
  the same messages, replies, reactions and attachments as a DM, inviting
  people with links that expire and run out, and leaving. The app keeps the
  groups of every server's channels open, remembers which groups are
  channels across restarts, and reloads a server when the gateway says it
  changed. The release gate's browser test makes a server, posts in it,
  and has someone join by invite and read that earlier message from the
  history bundle. Voice channels show who is in their call and open it (M9).
- Managing a server in the app: its icon (processed and served like group
  icons), name, description and "compress photos by default"; deleting it;
  adding, renaming, moving and deleting channels and categories; each
  channel's permission overrides for roles and people, three ways (allow,
  inherit, deny); roles with their colors, permissions and order; and
  giving members roles. The screens only offer what the server will allow:
  roles below the user's own, and permissions they hold themselves.
- Dragging channels and roles into order: a held row lifts and follows the
  finger or mouse on the UI thread, and drops into place among the others,
  a channel into the category above it and a category with its channels.
  The new order shows at once and goes back if the server refuses it.
  Roles never pass one the user may not manage. "Move up" and "move down"
  buttons stay for keyboards and screen readers. The release gate's
  browser test drags a channel to the top, and the other member's list
  follows.
- Custom emoji on the server side: members with `MANAGE_EMOJI` add PNG,
  GIF or WebP pictures of up to 256 KB, named `[a-z0-9_]{2,32}`, at most
  100 per server. The server scales them down to fit 128×128, keeping their
  shape, and encodes them again without metadata (WebP becomes PNG, GIFs
  stay animated). They are public assets under random IDs, cacheable
  forever at `/api/v1/emoji/{id}`, and deleting a server deletes them and
  its icon.
- Custom emoji in the app: a server's Emoji settings list, add and remove
  them. In a channel, typing `:` and part of a name suggests them, and
  messages carry `<:name:id>`, drawn as the picture (larger when a line is
  only emoji) and read out as `:name:`; a picture that cannot load shows
  the name. Messages can be reacted to with them, the first few offered
  directly and the rest behind "More emoji". Only members with
  `USE_CUSTOM_EMOJI` in the channel are offered them. The release gate's
  browser test uploads one and has the other member see it, and the visual
  checks cover the Emoji settings.
- Threads: any channel message can carry a thread. Replies travel in the
  channel's audience group like its other messages, and name the message
  they reply on both inside the encryption and on the server's copies,
  which devices check against each other. The server checks the root is a
  message of the channel, needs `SEND_IN_THREADS` to reply and
  `CREATE_THREADS` to start one, counts replies, serves each thread's own
  archive, and keeps who follows it: repliers follow automatically, and the
  root's sender when the thread starts. In the app, a channel leaves replies
  out and shows "N replies" under their message; "Reply in thread" and that
  link open the thread full screen, with the root, its replies, its own
  composer and a follow button. Channel unread counts leave replies out.
  The release gate's browser test replies in a thread and has the other
  member open it.
- Load smoke test (spec §7.2, `tests/load/smoke.js`, `scripts/load-smoke.sh`):
  a seed tool puts 500 users with sessions into one server, and k6 holds a
  gateway connection for each while the owner posts in #general on a fixed
  schedule; each listener times every message from when it was due. The
  run fails unless the 95th percentile is under 300 ms and at least 99% of
  deliveries arrive. In CI it runs on the standard 4-vCPU runner, with
  PostgreSQL and k6 on the same machine; locally that measured a p95 of
  about 28 ms with every delivery arriving.
- Message search on the device (M6, docs/search.md): an index in the
  device's encrypted database, in chunks by conversation or channel and
  month, kept in step with arriving messages, edits and deletions. Words
  match by their start, in any script (accents folded; Chinese, Japanese
  and Korean in pairs of characters), with filters for sender, place,
  attachments and how recent. The search screen opens from Home or from a
  conversation's or channel's "Search here". It covers the last 90 days;
  "Search older messages here" indexes the rest, resuming after
  interruptions and, on phones, waiting for Wi-Fi and charging unless the
  user goes ahead. The user's devices share their index chunks through the
  key backup, sealed under the backup key, and the desktop app indexes
  every conversation's whole history for the others. The release gate's
  browser test searches on a restored device.
- Name search on the server (M6, `GET /api/v1/search`): the user's servers,
  the channels they can see and the people they share a server with, by
  name. The search screen asks the server only once the user chooses
  "Also find servers, channels and people by name".
- Visual checks of the server screens (the list, a server, its settings,
  and the channel, role and member settings) with demo, worst-case and
  right-to-left servers, in both themes and at every checked width.
- Typing and unread counts in channels: `typing` can name a channel, and
  reaches everyone who can see it when the typist may send there. Each member's read
  position is kept per channel; the channel list shows unread counts, the
  channel screen marks what it shows as read and jumps to the first unread
  message, and `read_update` tells the user's other devices.
- Moderation (M7, [moderation.md](moderation.md)): the audit log; kick,
  ban (deleting up to 7 days of messages) and timeout; moderators deleting
  messages, which devices drop on a directive the instance signed; and
  verifiable reports (ADR 0010), which moderators' devices check before
  showing them as verified. Tests show forged, reworded, misattributed and
  mismatched reports are rejected.
- The instance admin panel: suspending and reinstating accounts (every
  sign-in path refuses a suspended account), who else is an admin,
  deleting servers, sign-up mode, the federation allow and block lists
  (stored for M10), where reports go, the instance's numbers, and the
  reports for the admins.
- Screens for all of it: moderating a member, a server's reports, bans
  and audit log, reporting a message and deleting someone's message for
  everyone, and the admin panel's accounts, servers and reports pages,
  with worst-case visual checks. The release gate's browser test reports
  a message, verifies and resolves it, kicks the reporter and reads the
  kick in the audit log, and an admin suspends an account that then
  cannot sign in. The new screens add no motion of their own; the
  animation passes found nothing to add or remove on lists and forms
  used this rarely.
- The push relay (M8, `apps/push-relay`, [push-notifications.md](push-notifications.md)):
  instance registration with a proof signature and the domain's published
  key, device handles bound to one instance (tokens encrypted, handles and
  secrets stored only as hashes), signed push batches with a result per
  push, per-handle, per-instance and per-address limits, APNs and FCM
  senders, cleanup of rejected and unused handles, and the operator
  blocklist commands. The test suite covers a wrong-instance signature, a
  forged handle, a deleted handle, a blocked instance, rate limits and the
  federation example. The request-signing profile (RFC 9421) lives in
  `libs/httpsignature`, shared with the server, with 100% branch coverage,
  mutation testing and a fuzz test.
- Push notifications on the instance: the push key and Web Push key in
  `/.well-known/nexus-chat`, automatic registration with the relay, device
  registrations (relay handles and Web Push subscriptions), pushes for
  members who are away carrying the encrypted archive copy or a fetch
  pointer, do not disturb and per-DM, server, channel and thread levels and
  mutes, the admin's push mode with the relay's status, and deletion of
  relay handles when a device logs out.
- Notifications in the app: turning them on per device (the push relay on
  phones, Web Push in browsers), do not disturb and previews, per-DM,
  server, channel and thread levels and mutes, and the Admin panel's push
  mode and relay status, with worst-case visual checks. The new screens
  add no motion; the animation pass found nothing to add to settings used
  this rarely.
- Importing chat history (ADR 0018, Proposed): a Slack workspace export,
  a Mattermost bulk export, or Matrix rooms exported from Element become a
  new server. The device reads the export and sends every message
  end-to-end encrypted, labelled with its original author and time, with
  threads kept; the instance never sees the file. Direct messages and
  attachments are not imported.
- Voice on the server (M9, ADR 0009): who is in each voice channel and DM
  call, the transport choice (Auto moves a mesh to LiveKit past the P2P
  cap or three video senders; P2P mode refuses joins over the cap; without
  coturn every call uses LiveKit), LiveKit tokens whose publish rights
  follow permissions and server mutes, coturn credentials, server mute,
  deafen and move, P2P signalling and voice events over the gateway,
  LiveKit's signalling at `/livekit`, and the admin's voice mode.
- Calls in the app (M9): voice channels and DM and group DM calls, with
  voice, camera and screen share (with its audio). Media is end-to-end
  encrypted with a key exported from the conversation's or channel's MLS
  group (e2ee-design §9), through LiveKit's frame-encryption worker on
  both transports; voice channels now have an MLS group like text
  channels. The call moves between a P2P mesh and LiveKit without
  dropping, rekeys when someone leaves, and follows moves. Each tile says
  in words who is speaking, muted, deafened, on camera or sharing; the
  user can set each person's volume, use push to talk (hold the backquote
  key), pick the microphone and camera, and moderators can server-mute,
  deafen and move people. The Admin panel sets the voice mode and the
  direct-call limit, and warns when coturn is down. Tiles say when
  someone's connection is weak or lost. Changing the voice mode moves live
  mesh calls to LiveKit. The phone apps join through LiveKit with its
  native frame cryptor (see Known issues). The release gate has two
  browsers call in all three voice modes, across a live move to LiveKit,
  with decrypted video arriving each time.

- Federation (M10, ADR 0019, Proposed): instances discover each other at
  `/.well-known/nexus-chat`, sign every request (RFC 9421) and obey the
  admin's allow and block lists. A user joins and uses a server on another
  instance through their home instance's relay (`/federated/{domain}`),
  which turns each request into a signed act as the user; the hosting
  instance serves it as their remote account (`name@home`) and sends
  their events back through an outbox. The app lists other instances'
  servers and DMs beside the home ones, joins with another instance's
  invite link, and calls there through LiveKit. Friend requests, accepts,
  declines, unfriending and blocks reach users on other instances
  (`name@domain`), and DMs and group DMs with them are hosted by the
  instance of the user who starts them, after that user's home allows it
  under their privacy settings. The two-instance suite runs both
  instances, with browsers on each.

- Desktop calls (M11): the shell grants the microphone, camera,
  notifications and screen capture to the app's own pages only, and
  refuses every other request. Sharing a screen opens the app's own
  picker, with screens first, then windows, a picture of each, and the
  window's sound on offer where the OS can capture it (Windows, and macOS
  13 or later). The release gate's desktop test shares a screen through
  the picker and cancels it. A tray offers open, mute or unmute during a
  call, and quit; during a call Ctrl+Shift+M (⌘⇧M) mutes or unmutes from
  any app (ADR 0020, Proposed: a toggle, because holding a key outside
  the window needs a keyboard hook, and the hooks available are LGPL or
  unverifiable binaries).

- Store distribution (M11): `apps/desktop/electron-builder.yml` builds
  dmg, zip and Mac App Store packages, NSIS and MSIX on Windows, and
  AppImage, deb and Flatpak on Linux; CI builds them all unsigned on each
  push. The release workflow builds signed phone apps with
  `eas build --local` (ADR 0011) once signing is set up. `store/`
  generates every store's listing, the App Store and Play privacy
  labels, the Flathub metainfo and the privacy policy from one
  `listing.json`, and CI fails when they are stale. Uploads to the
  stores, listing screenshots and the Mac App Store sandbox check on a
  Mac are not done.

- Your data (M12): from "Your data and account" the app builds a ZIP of
  the account and every message the device can read, on the device
  ([privacy.md](privacy.md)), and schedules or cancels the account's
  deletion after a 30-day grace period. Deletion is refused while the
  account owns servers or is the instance's only admin; the owner gives a
  server away from its settings. Both need the password, or a fresh
  login for accounts without one. When the purge runs, other instances
  that knew the account are told to delete their copies.

- Release gates (M12): ZAP runs in CI's release gate over localhost and
  Trivy in the release workflow, which also runs both release-gate runs
  before publishing anything. The Go packages' documentation is a pkgsite
  site (`scripts/docs-site.sh`), and CI checks that every package's page
  renders. The manual accessibility checklist is in
  [accessibility.md](accessibility.md).

## Next

- **Beta 0.1.0-beta.1**: the desktop app's version is `0.1.0-beta.1` and
  the release notes are in [releases/0.1.0-beta.1.md](releases/0.1.0-beta.1.md).
  Pushing the tag `v0.1.0-beta.1` publishes the signed images as
  `0.1.0-beta.1` and `beta`.
- Before or during the beta: a person runs the
  [accessibility checklist](accessibility.md), and the phone apps run on
  real devices.

## Known issues

- Phone calls are built but have not run on a phone: there is no device or
  simulator here, and the native side is only tested against a stand-in for
  LiveKit's native modules. Phones join every call through LiveKit, since
  direct-call frame encryption between phones and browsers is not yet shown
  to interoperate (e2ee-design.md §9); the interop spike needs two real
  devices. On phones there are no speaking rings yet, and on iOS a screen
  share covers the app itself only (sharing other apps needs a broadcast
  extension).

- Federation gaps (ADR 0019): the hosting instance's answers to relayed
  acts are not signed in v1, so the home instance trusts its TLS
  connection for them; calls on another instance always use LiveKit; a
  block sent to another instance is best effort and not retried if that
  instance is down; `name@` this instance's own domain is not mapped to
  the local user; a server deep-linked before the instance list loads
  opens as the home instance's; and DMs hosted on another instance are
  not yet in on-device search.

- Threads open full screen on every device. On wide screens the spec puts
  them in a side panel next to the channel; that comes with the desktop
  layout work.
- Pushes are not decrypted on the device yet: browsers and phones show
  "New message" without the text. Decrypting them needs the iOS
  Notification Service Extension, the Android data-message handler and
  history keys reachable from the browser's service worker
  ([push-notifications.md §8](push-notifications.md)).

- The mobile end-to-end flows (Maestro) cover setup, login and sign-up,
  but not messaging or servers yet: setting up encryption asks for
  randomly chosen words of the recovery phrase, which a flow cannot read
  off the screen. The browser release gate covers those steps meanwhile.

- When an account is purged, its devices are removed from the instance but
  not from the MLS groups of its conversations and channels: members' apps
  see the deleted devices until the group's next membership change, and
  are not sent a membership update. Attachments the account uploaded stay,
  with no uploader. (The account can no longer log in or receive
  anything.)

- The macOS build uses `0.1.0-beta.1` as its short version, which the Mac
  App Store does not accept; submitting there needs `mas.bundleShortVersion`
  set to a plain version such as `0.1.0`.

- Video compression (ADR 0014) is not built yet: it needs the platforms'
  own encoders (AVFoundation, Media3 Transformer, WebCodecs). Until then,
  videos are sent in original quality and the composer says so, as the ADR
  allows where no encoder is available.

- **Left out by the maintainer's decision (November 2026):** publishing to
  the App Store, Mac App Store, Google Play, Microsoft Store and Flathub;
  deploying the hosted official push relay; signing images with cosign; and
  running Maestro on the iOS Simulator (needs macOS runners). The build
  pipelines are written so these can be switched on with the publisher's
  accounts and keys, but they are not run.

- Moderate and low `pnpm audit` findings remain in development-only tools
  (`glob`, `minimatch`, `deepmerge`); see
  [dependencies.md](dependencies.md#security-and-compatibility-overrides).
- The license check's self-test covers the JavaScript checker; the Go
  checker uses the same allowlist logic from `go-licenses` but has no GPL
  fixture of its own, because that would need a GPL module in `go.mod`.
- Fuzz and property-based tests start with the first untrusted-input
  parsers (M2/M4); there are none yet.
