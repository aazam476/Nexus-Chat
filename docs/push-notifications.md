# Nexus Chat — Push Notifications

Status: the relay (§2–3) is built in `apps/push-relay` (milestone M8) as
designed here; the protocol, payload format, rate limits and hosting are
still open for review ([ADR 0006](adr/0006-push-relay.md), Proposed).
**[REVIEW]**

Principle: **no server-side component ever sees plaintext.** The instance has
none to give.

## 1. Delivery paths

| Platform           | Default (store apps)                                                                                                                                                      | Fully self-hosted option                   |
| ------------------ | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------ |
| iOS                | Official relay → APNs                                                                                                                                                     | Not possible with the store app (see §6)   |
| Android            | Official relay → FCM                                                                                                                                                      | UnifiedPush distributor (for example ntfy) |
| Web                | Web Push (VAPID, per instance)                                                                                                                                            | Same: no relay needed                      |
| Desktop (Electron) | The app's own WebSocket while it runs (including minimized to the tray), shown as native OS notifications. macOS (MAS build) can also use APNs through the official relay | Same WebSocket approach; needs no relay    |

**Spec deviation (approved):** spec §4.10 lists Web Push for desktop, but
Electron does not implement the browser Push API, so Web Push can't wake a
closed Electron app. The design above notifies while the app runs, which
covers the usual tray-resident desktop use. Notifying while the app is fully
quit would need APNs (macOS) or WNS (Windows) through the relay, which can be
added after beta if wanted.

## 2. Official relay protocol (v1)

### 2.1 Instance registration (automatic, first boot)

1. The instance generates an Ed25519 key pair (`DATA_DIR/secrets/push-relay.key`).
2. When push mode "official relay" is enabled and `DOMAIN` is set, the
   instance calls `POST /v1/instances` with
   `{domain, public_key, timestamp, proof}`. `proof` is the instance's
   signature over these lines, joined with `\n`:
   `nexus-chat-relay-register`, the domain, the key in unpadded base64url,
   and the timestamp in decimal Unix seconds. The timestamp must be within
   five minutes of the relay's clock.
3. The relay checks that `https://{domain}/.well-known/nexus-chat` lists the
   same push key (`push_key` field, unpadded base64url), so a key cannot be
   registered for a domain it does not control. The fetch follows no
   redirects and refuses domains that resolve to private, loopback or
   link-local addresses, so registrations cannot probe the relay's own
   network. It then stores `{instance_id, domain, public_key}`.
4. Registering the same domain and key again changes nothing. A new key for
   a known domain (after the instance's key changes) replaces the old key
   and deletes the handles bound to it; devices register again. A key
   already registered for another domain is refused.

### 2.2 Device registration (handles)

```mermaid
sequenceDiagram
  participant D as Device
  participant R as Relay
  participant I as Home instance
  D->>I: GET /api/v1/push/relay-info → {relay_url, instance_public_key}
  D->>R: POST /v1/handles {platform, push_token, instance_public_key, app_id}
  R-->>D: {handle}  (opaque, 256-bit random, bound to that instance key)
  D->>I: POST /api/v1/devices/me/push {handle}
```

- The instance never sees the raw push token.
- `app_id` is the bundle ID or package name; the relay serves only the
  official apps (and their beta tracks).
- Devices re-register when the OS rotates the token (`PUT /v1/handles/{handle}`,
  authenticated by a per-handle secret returned at creation, sent as
  `Authorization: Bearer <secret>`).
- The relay keeps only SHA-256 hashes of handles and secrets. Registering
  the same token again for the same instance replaces the older handle.
- The instance must already be registered and not blocked.

### 2.3 Sending

`POST /v1/push`, signed with RFC 9421 (Ed25519 instance key, same profile as
federation: `libs/httpsignature`) and a batch body of at most 500 pushes.
The signature covers `@method`, `@authority`, `@path` and `Content-Digest`
(SHA-256, RFC 9530), carries `created` (at most five minutes off) and
names the key as `keyid`, in unpadded base64url. `priority` is `high`
(wakes the device to show a notification) or `normal` (silent update);
`ttl_seconds` defaults to 3600.

```json
{
  "pushes": [
    {
      "handle": "h_…",
      "priority": "high",
      "collapse_id": "c_…",
      "ttl_seconds": 3600,
      "payload": "base64url…"
    }
  ]
}
```

The relay accepts a push only if the handle exists, is bound to the
requesting instance's key, and that key is neither blocked nor rate limited.
Otherwise it returns a per-item error, so one bad handle doesn't fail the
batch:

| Error                   | Meaning                                                                                                                               |
| ----------------------- | ------------------------------------------------------------------------------------------------------------------------------------- |
| `handle_unknown`        | Never existed or deleted. The instance drops it                                                                                       |
| `handle_wrong_instance` | Bound to another instance. Same response timing as `handle_unknown`, so it cannot be used to probe which instance a handle belongs to |
| `rate_limited`          | With `retry_after`                                                                                                                    |
| `payload_too_large`     | Over the limit in §2.4                                                                                                                |
| `instance_blocked`      | Shown in the Admin panel with the operator's reason                                                                                   |
| `delivery_failed`       | APNs or FCM did not take it for another reason (an outage, for example). The instance may retry later                                 |

The response holds one result per push, in order: `{"accepted": true}`, or
`{"accepted": false, "error": …}` with `retry_after` (seconds) for
`rate_limited` and `reason` for `instance_blocked`. A malformed batch (not
base64url, too many pushes) fails as a whole with 400, since it is a bug in
the instance. An unsigned request gets 401 `unsigned`, a signature that does
not verify 401 `signature_invalid`, and an unregistered key 401
`instance_unknown`.

### 2.4 Payload format

The payload is opaque bytes produced by the instance:

```
payload = version(1 byte = 0x01) || type(1 byte) || body
type 0x01 "message": body = 16-byte message ID || the message's archive copy (history-key AEAD)
type 0x02 "fetch":   body = 16-byte conversation ID || 16-byte message ID
type 0x03 "sync":    body = empty (badge or read-state change)
```

- The size limit is **3,072 bytes** of payload before base64. Base64 makes it
  about 4,096 bytes, the APNs and FCM data limit, with room left for the
  envelope keys. Anything larger is sent as `fetch`.
- The relay maps it to an APNs `mutable-content` alert (so the Notification
  Service Extension runs) with a generic placeholder ("New message") that is
  replaced on device, or to an FCM data-only message.
- The push carries the **archive copy**, not the MLS live copy. Decrypting
  an MLS message advances ratchet state, which must not happen in a separate
  extension process racing the main app. The archive copy needs only the
  read-only history key. On iOS the extension reads history keys from an App
  Group keychain. If decryption fails, it shows "New message" with no content.
- A `fetch` push makes the device call its instance with its normal
  session credentials, within the roughly 30-second extension budget.

### 2.5 Rate limits

| Scope             | Default                                                                          | Notes                                                                                            |
| ----------------- | -------------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------ |
| Per device handle | 30 per minute, 600 per hour (burst 10)                                           | Above APNs and FCM recommended limits for a single conversation burst; collapse IDs merge bursts |
| Per instance      | `max(20, active_handles / 50)` requests/s, burst ×5, capped at 2,000/s           | Scales automatically with the instance's size; no admin steps                                    |
| Registration      | 10 new handles per device IP per hour; 100 instance registrations per IP per day | Prevents mass handle creation                                                                    |
| Payload           | 3,072 bytes                                                                      | §2.4                                                                                             |

Limits are applied with token buckets in memory. Each push in a batch
counts once against its handle and its instance. A `rate_limited` result
(or a 429 for registrations, with `Retry-After`) tells the instance to queue
and coalesce (for example, one `sync` push instead of 30 message pushes).
The per-IP limits read the client address from the load balancer's header
(`CLIENT_IP_HEADER`).

### 2.6 Cleanup

- The instance calls `DELETE /v1/handles/{handle}` (signed) on logout,
  device removal, or account deletion. The device also deletes it directly
  when leaving an instance.
- If APNs returns `410 Unregistered` / `BadDeviceToken`, or FCM returns
  `UNREGISTERED`, the relay deletes the handle immediately.
- Handles unused for 180 days are deleted.

### 2.7 Federation

A remote user's push always comes from their **home** instance, which is the
only instance holding their handle. Example: `@alice@home.com` is in
`+gaming@other.com`. A new message in `gaming` is passed by `other.com` to
`home.com` (`POST /federation/v1/events`), and `home.com` pushes with its
handle. If `other.com` used that handle, the relay would reject it with
`handle_wrong_instance`, because `other.com`'s signing key does not match.

Required relay tests: wrong-instance signature, forged handle, deleted handle,
blocked instance, rate limit, and the federation example above.

## 3. What the relay stores

| Data                                                           | Storage                                                                                      | Retention                                           |
| -------------------------------------------------------------- | -------------------------------------------------------------------------------------------- | --------------------------------------------------- |
| Instance records `{domain, public_key, status}`                | Postgres                                                                                     | Until the operator deletes or blocks the instance   |
| Handles `{handle, instance_key, platform, app_id, push_token}` | Postgres, with `push_token` encrypted (AES-256-GCM, key from the relay's KMS or secret file) | Until cleanup (§2.6)                                |
| Payloads                                                       | **RAM only**: never logged or written to disk, and the host runs without swap                | Dropped after APNs/FCM accepts it or the TTL passes |
| Logs                                                           | Aggregated counters only. No tokens, handles, payloads, or IPs beyond rate-limit memory      | 30 days                                             |

Handles and tokens must persist across restarts; storing them is not storing
content.

## 4. Official relay hosting requirements

- A single small VM or container host (2 vCPU, 2 GB RAM is enough for beta
  scale) plus managed Postgres, in two regions for availability later.
- TLS via the host's load balancer. APNs auth key (`.p8`) and FCM service
  account kept in the host's secret manager.
- Swap disabled, core dumps disabled, logging restricted to counters.
- Health checks and alerting on APNs/FCM error rates.
- Public documentation of what it logs, matching §3.

## 5. Per-user settings

Per server, channel and thread: all messages / mentions only / nothing;
mute for a duration; global do-not-disturb; "show message preview" toggle. The
instance applies these before sending, since it knows mention hints (see the
threat model), except "show preview", which the device applies after
decrypting.

## 6. Self-hosted push

- **Web:** Web Push with per-instance VAPID keys generated at
  first boot. The payload is the same opaque format, additionally encrypted
  per RFC 8291 by the Web Push library.
- **Android:** UnifiedPush. The store app shows a "Use UnifiedPush" option
  when a distributor app (for example ntfy) is installed. The instance posts the
  same opaque payload to the distributor endpoint, encrypted per RFC 8291
  (UnifiedPush's WebPush mode).
- **iOS:** Apple accepts pushes for an app only when they are signed with that
  app publisher's APNs key, so a self-hosting admin cannot push to the store
  app without the official relay. The only fully self-hosted option is to
  build and sign your own copy of the iOS app with your own Apple Developer
  account and APNs key, and run `apps/push-relay` yourself. Without push, the
  iOS app still receives messages whenever it is open.

## 7. The instance's side (`apps/server/internal/push`)

- **Keys.** `GET /.well-known/nexus-chat` publishes `push_key` (the Ed25519
  key that signs relay requests) and `vapid_key` (the Web Push application
  server key). Both are generated at first boot.
- **Registering with the relay.** When the mode is "official relay",
  `PUSH_RELAY_URL` is set and the instance has a domain, it registers at
  startup and then every hour (harmless when already registered). The Admin
  panel shows the relay's last answer: registered, blocked (with the
  operator's reason) or failing (with the error).
- **Devices.** `GET /api/v1/push/config` tells a device what it can use;
  `PUT /api/v1/push/registration` saves its relay handle or Web Push
  subscription, one per session. Logging out deletes the session, and a
  database trigger queues its relay handle for a signed `DELETE` at the
  relay, as does replacing the registration or leaving the relay mode.
  Web Push endpoints must be `https`, and the instance only connects to
  public addresses for them, since any user picks the endpoint.
- **When pushes go out.** For each stored application message, members
  other than the sender get a push unless an app of theirs is open and in
  use, they turned on do not disturb, or their most specific setting for
  the message (thread, then channel, then DM or group, then server) is
  "nothing" or a mute that has not run out. "Mentions only" is left to the
  device: only it can read the message. Pushes are queued in memory and sent
  by a background worker, so sending a message never waits for them.
- **Payload.** The archive copy (format §2.4) when it fits in 3,072 bytes,
  otherwise a `fetch` pointer. A message sent without an archive copy gets
  a `fetch` with an all-zero message ID: fetch the latest.
- **Answers.** A handle the relay no longer knows, and a Web Push
  subscription the push service reports gone (404 or 410), are deleted.

## 8. The app's side (`apps/client/src/notifications`)

- **Turning notifications on** is a button in the user's settings, per
  device. On phones the app asks for permission, sends the APNs or FCM
  token to the relay named in `GET /api/v1/push/config`, keeps the handle's
  secret on the device, and gives the instance only the handle
  (`platform/pushDevice.ts`). In browsers it registers `push-worker.js` and
  subscribes with the instance's VAPID key (`platform/pushDevice.web.ts`).
  The desktop app has no Push API and notifies while it runs (§1).
- **Settings**: do not disturb and "show the message" on the settings
  screen; for each DM or group, server, channel and thread, a
  Notifications link opens all / mentions only / nothing and a mute for 1,
  8 or 24 hours. The Admin panel picks the push mode and shows the relay's
  last answer.
- **Not built yet**: decrypting a push on the device before showing it.
  Browsers show "New message" without the text, since the service worker
  has no access to the history keys. Phones need the iOS Notification
  Service Extension and the Android data-message handler (§2.4), which are
  native code still to be written; until then a phone shows the platform's
  placeholder. "Mentions only" and "show the message" take effect once the
  device decrypts pushes.
