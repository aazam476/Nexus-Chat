# Nexus Chat — Federation Protocol (v1)

Status: Phase 0 design. Decisions in [ADR 0005](adr/0005-federation.md) and
[ADR 0008](adr/0008-server-address-syntax.md) need review. **[REVIEW]**

## 1. Model: home-hosted

- Every **user** has a home instance, which holds their account, devices,
  key packages, backups and push handles.
- Every **server** has a home instance, which stores its structure,
  permissions, and encrypted messages, and acts as the MLS delivery service
  for its groups.
- A **remote user's** home instance authenticates the user and relays their
  traffic to the hosting instance. Devices only ever talk to their own home
  instance. The single exception is voice media, which goes straight to the
  hosting instance's LiveKit or TURN using a token issued through federation.
- No room replication. If the hosting instance is down, its servers are
  unavailable. Users' DMs and other servers keep working.

DMs between users on different instances are hosted by the instance of the
user who started the DM.

## 2. Addresses

| Kind   | Syntax                                                            | Example               |
| ------ | ----------------------------------------------------------------- | --------------------- |
| User   | `@username@domain`                                                | `@alice@example.com`  |
| Server | `+name@domain` (recommended) or `name@domain` (spec) **[REVIEW]** | `+gaming@example.com` |

The server name is a per-instance unique slug (`[a-z0-9_.-]{2,32}`) that the
owner picks, separate from the display name. See
[ADR 0008](adr/0008-server-address-syntax.md) for why the `+` prefix is
recommended.

## 3. Discovery

`GET https://example.com/.well-known/nexus-chat`

```json
{
  "protocol": "nexus-chat-federation",
  "versions": ["1"],
  "api_base": "https://chat.example.com/federation/v1",
  "client_base": "https://chat.example.com",
  "keys": [
    {
      "keyid": "2026-11-ed25519-1",
      "alg": "ed25519",
      "public_key": "base64url…",
      "not_after": "2027-11-01T00:00:00Z"
    }
  ],
  "voice": { "livekit_url": "wss://chat.example.com/livekit" }
}
```

- `example.com` may delegate to another host (`api_base` on a different
  host), so `@alice@example.com` works while the instance runs at
  `chat.example.com`. The same document is also served at the instance's own
  host.
- Cached for its `Cache-Control` lifetime, at most 24 h. Keys are re-fetched
  immediately if an unknown `keyid` arrives.
- Fetched only over HTTPS with a valid public certificate. No HTTP
  fallback, and no redirects: `api_base` is the only way to point elsewhere.

Requests to other instances go only to public addresses, checked after the
name is resolved, and never follow a redirect. Any domain can say where its
API is, and what it answers goes back to the user who asked, so it could
otherwise have an instance read its own network for it. An instance whose
peers are on a private network says so with
`FEDERATION_ALLOW_PRIVATE_ADDRESSES`.

## 4. Server-to-server authentication

**HTTP Message Signatures (RFC 9421)** with Ed25519 (`alg="ed25519"`), via
`github.com/yaronf/httpsign` (Apache-2.0) ([ADR 0005](adr/0005-federation.md)).

Every federation request signs:
`("@method" "@authority" "@path" "@query" "content-digest" "nexus-origin" "nexus-actor" "nexus-request-id")`
with parameters `created` (at most 5 minutes from the verifier's clock),
`keyid` and `nonce`.

- `Content-Digest` (RFC 9530) uses `sha-256`. The signature is checked
  before any of the body is read. A body is at most 16 MiB, except a file
  sent with `act` (§5), which is checked against its digest as it arrives.
- `Nexus-Origin: example.com` names the sending instance; the verifier
  looks up its keys via discovery.
- Responses are not signed: TLS vouches for them (ADR 0019).
- Replay protection: `nonce` + `created` are remembered for 10 minutes.
- Key rotation: a new key appears in discovery at least 24 h before it is
  used; old keys stay published until `not_after`.

The allow/deny policy is checked **before** signature verification, so a
denied instance costs no crypto work.

## 5. Acting on behalf of a user

Requests that act for a user carry `Nexus-Actor: @alice@home.com`. The
hosting instance trusts the home instance to vouch for its own users only:
`Nexus-Actor`'s domain must equal `Nexus-Origin`.

A device reaches a server hosted elsewhere through its own instance, at
`/federated/{domain}/api/v1/...` with its usual session token (ADR 0019).
The home instance relays the request as `POST /act` with
`Nexus-Actor` set to the device's user. The inner request is in the signed
query: `method`, `path` (`/api/v1/...`, with its own query), `device` (the
device's ID on the home instance) and `content_type`. The body is the inner
request's body. The hosting instance serves it through its own API as the
user's remote account and answers with the inner response as it is. Only
the operations of a member in a hosted server, and of a member of a DM or
group DM hosted there (listing them, reading, sending, read state,
leaving), are open there; account, session, key upload, admin operations
and starting or adding to a DM answer `403 not_federated`. Outgoing requests obey the admin's federation policy
too, so a blocked instance is never contacted.

Files pass through as they are, encrypted, in both directions. One a device
sends waits on the home instance's disk until all of it is there, because
the signature covers its digest, and goes on from there. It may be no larger
than the home instance's own attachment limit allows, and the hosting
instance then applies its own. The hosting instance keeps nothing of a file
whose digest turns out wrong. An answer may take as long as it keeps
arriving; when it breaks off, so does the device's connection, so a file cut
short never looks whole.

Devices find the instances their user has servers or DMs on at
`GET /api/v1/users/me/instances` on the home instance, which lists the
domains its relay has acted for and those hosting a DM the user is in. For each one, the app opens a relayed
client, reads the instance (`GET /api/v1/instance`, for its domain and
signing key) and the user's account there (`GET /api/v1/users/me`, as
`name@home`), lists its servers beside the home instance's, and shows a
server's screens with that client and account. Joining with an invite link
of another instance (`https://other.example/invite/…`) adds that instance.
Its `federated_event` frames are handled as the events they carry, marked
with their domain. The device uses one identity and one set of key
packages, published at home only. A messenger per instance keeps that
instance's MLS groups, and keeps its history keys in the home key backup
under the blob prefix `r.{domain}.`, so the instances' backups never
overwrite each other.

Calls in a server on another instance go through that instance's LiveKit,
with a call controller per instance on the device and that instance's
channel keys. They never use the direct (P2P) mesh, whose signals travel
over the home instance's gateway, which does not reach devices elsewhere;
the device joins with `liveKitOnly`. LiveKit's signalling goes through the
home instance too, at `/federated/{domain}/livekit/rtc...`: the web app may
only connect to its own instance (its Content-Security-Policy), and
browsers cannot send a session token with a WebSocket. That relay takes
`GET` only, needs no session (the LiveKit token in the query is what
authenticates, at the other instance), reaches only instances the
federation policy allows, refuses escaped paths and dot segments, and
forwards no credentials of the home instance. Since it can be opened as a
link, nothing the other instance answers may act as a page of the home
instance: the relay passes on a WebSocket and only the headers that open
it, and for LiveKit's `validate` address the status and at most 4 KiB of
plain text. Anything else is an error. Media goes straight to the other
instance's LiveKit.

## 6. Endpoints (v1)

All under `api_base`, JSON bodies, idempotent by `Nexus-Request-Id`.

| Method & path                               | Direction              | Purpose                                                                                  |
| ------------------------------------------- | ---------------------- | ---------------------------------------------------------------------------------------- |
| `GET /users/{username}`                     | any → home             | Public profile, UMK public key                                                           |
| `GET /users/{username}/devices`             | any → home             | Device list with certificates                                                            |
| `POST /users/{username}/key-packages:claim` | hosting → home         | Claim one key package per device                                                         |
| `GET /servers/{name}`                       | any → hosting          | Public server info (if discoverable)                                                     |
| `POST /servers/{name}/join`                 | home → hosting         | Join via invite code or public join                                                      |
| `POST /servers/{name}/leave`                | home → hosting         | Leave                                                                                    |
| `POST /conversations/{id}/messages`         | home → hosting         | Submit MLS message + archive copy for a remote user                                      |
| `POST /conversations/{id}/commits`          | home → hosting         | Submit commit/external commit + GroupInfo                                                |
| `GET /conversations/{id}/group-info`        | home → hosting         | For external joins                                                                       |
| `GET /conversations/{id}/archive?before=…`  | home → hosting         | Fetch archive copies (history)                                                           |
| `POST /events`                              | hosting → home         | Batched events for the home's users (messages, membership, moderation, typing, presence) |
| `POST /voice/token`                         | home → hosting         | LiveKit token or TURN credentials for a remote member                                    |
| `POST /attachments/{id}:download-url`       | home → hosting         | Short-lived signed URL for ciphertext download                                           |
| `POST /users/{username}/deleted`            | home → all known peers | Account deletion: drop data                                                              |
| `POST /reports`                             | home → hosting         | User report about content in a hosted server                                             |
| `POST /users/{username}/relationship`       | home → home            | A user's friend request, accept, decline, unfriend, block or unblock towards `username`  |
| `POST /users/{username}/direct-messages`    | hosting → home         | May the signing user start a DM with `username`, or add them to a group DM?              |

In v1, `GET /users/{username}/identity` takes the place of `/devices`: it
returns the published identity (`master_public_key`,
`self_signing_public_key`, `self_signing_signature`, base64), and devices
prove themselves with the certificate in their MLS credential
([e2ee-design.md](e2ee-design.md) §2). `GET /users/{username}` returns
`username`, `display_name` and `bio`. The key-package claim returns a list
of `device_id`, `key_package` (base64) and `last_resort`, and is limited per
claiming instance like claims by users. The per-action endpoints of the
table that `POST /act` covers are not built in v1 (ADR 0019).

Friend requests, friendships and blocks between users of two instances
are kept on both. Each instance has a remote account for the other side's
user, and every change one of its users makes is sent to the other user's
home as `POST /users/{username}/relationship`, signed for that user, with
`{"action": "request" | "accept" | "delete" | "remove" | "block" |
"unblock"}`. The receiver applies it as the sender's remote account, under
its own user's privacy settings, and answers `{"relationship": ...}`, the
sender's relationship afterwards, or an error code (`not_allowed`,
`already_friends`, `already_requested`, `not_found`, `rate_limited`). A
request, accept, decline or unfriend is sent first and done only if the
other side agrees, so a request their settings refuse is refused here too;
a block holds at once whether or not the other side hears of it. Users
send requests to `name@domain`; the app answers `502 peer_unreachable`
when that instance does not answer.

A DM or group DM with another instance's user is hosted by the instance of
the user who starts it, like a server. Before it creates one, or adds that
user to a group DM, the hosting instance asks the user's home with
`POST /users/{username}/direct-messages`, signed for the user starting it.
The home answers under its own user's "who can DM me" setting and blocks:
`204` when allowed, `403 not_allowed` when not. When allowed, the home
records that its user takes part in the hosting instance, so that
instance's events for the DM reach them, and sends their devices
`instances_update` (`{ "domain" }`), on which the app opens that instance
and lists its DMs beside the home instance's. The DM's MLS group, its
messages and its archive copies stay on the hosting instance; the remote
member's devices reach it through their home's relay, and claim key
packages and identities through federation as server members do. The app
answers `502 peer_unreachable` when the user's home does not answer.

When an account is deleted ([privacy.md](privacy.md)), its home instance
sends `POST /users/{username}/deleted` with an empty JSON body, signed by
the instance, to every instance it knows: those with a remote account
there and those its users have used servers on. The receiver deletes the
remote account `username@sender`, with its memberships, friendships and
blocks, and answers `204` whether or not it knew the user, so the sender
can resend. The sender retries failures with growing waits, up to a day
apart, for 30 days.

Permissions are always enforced by the hosting instance. The home instance
also enforces its own policy (for example, a suspended user is blocked
locally).

## 7. Message flow

```mermaid
sequenceDiagram
  autonumber
  participant D as alice's device
  participant H as home.com
  participant O as other.com
  participant L as other.com local members
  participant R as third.com (bob's home)
  D->>H: POST /api/v1/conversations/{id}/messages
  H->>O: signed POST /federation/v1/conversations/{id}/messages (Nexus-Actor @alice@home.com)
  O->>O: verify, check SEND_MESSAGES, store, assign timestamp
  O-->>H: 201 + franking receipt (signed response)
  H-->>D: 201
  O->>L: gateway events
  O->>R: signed POST /federation/v1/events (batch)
  R->>R: deliver to bob's devices, push via third.com's relay handle
```

## 8. Delivery guarantees and failure modes

| Failure                                   | Behaviour                                                                                                                                                                                                      |
| ----------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Hosting instance unreachable              | Home instance queues the user's request (durable, in Postgres) and retries with exponential backoff (1 s → 1 h cap) for 72 h, then marks it failed and tells the device. The UI shows the message as "pending" |
| Home instance unreachable (for `/events`) | Hosting instance queues per destination, same backoff, 72 h. Older events are dropped and the home instance resyncs with `GET /conversations/{id}/events?after=` once it is back                               |
| Out-of-order events                       | Each event carries a per-(hosting, conversation) sequence number; gaps trigger a resync fetch                                                                                                                  |
| Epoch conflict                            | `409 epoch_conflict` passed back to the device, which re-syncs and retries                                                                                                                                     |
| Signature invalid / unknown key           | `401`; the receiver re-fetches discovery once, then rejects                                                                                                                                                    |
| Instance denied by policy                 | `403 federation_denied`; the sender stops retrying                                                                                                                                                             |
| Domain change (§3.4 of the spec)          | The instance publishes a signed `moved_to` in its old discovery document for 90 days. Peers update stored addresses after confirming the new domain's discovery lists the old key                              |
| Clock skew                                | `created` must be within ±5 min; responses include `Date` so admins can see skew in logs                                                                                                                       |

## 9. Abuse controls

- Policy: off (default) / allowlist / open, plus a denylist.
- Per-peer rate limits on all endpoints, and a per-peer cap on queued
  outbound events.
- A hosting instance can ban a remote user or an entire remote instance
  from a server.

## 10. Versioning

Discovery lists supported versions. Paths are versioned (`/federation/v1`).
Unknown JSON fields are ignored; removing fields requires a new version.

## 11. Testing

`tests/federation/run.sh <server image>` runs two instances, `home.test`
and `other.test`, in Docker Compose (`tests/federation/compose.yml`), each
with its own database, a certificate from a throwaway test CA and that CA
trusted for federation (`FEDERATION_CA_FILE`), plus a LiveKit for
`other.test`. A real browser then signs up a user on each
(`tests/e2e/specs/federation.spec.ts`): the `other.test` user makes a
server and writes in it; the `home.test` user joins it with its invite
link through their own instance, reads the history from before they came,
chats and reacts with the owner, end-to-end encrypted, calls them in the
server's voice channel (both cameras, through the relayed LiveKit), and is
then banned, after which the server is gone from their list. Two more
users then become friends across the instances (the request sent to
`name@other.test`) and write to each other in a DM that the `other.test`
user starts, so `other.test` hosts it; the `home.test` user sees it listed
under `other.test` and messaging their friend opens that same DM. CI runs
it on every push, with the image it just built.

The Go tests cover unsigned and forged requests, an instance acting for
users of another, replay, key rotation, the federation policy (incoming and
outgoing), the act allowlist, the relays, and the events outbox's retries
with backoff while a peer is unreachable. Fuzz tests feed arbitrary input
to what other instances and devices control: act requests, event batches,
relay paths, `Nexus-Actor`, discovery documents and their `Cache-Control`.
