# ADR 0019: How federation is built: remote members and acting on another instance

- Status: **Proposed [REVIEW]**
- Date: 2026-12-24

## Context

[ADR 0005](0005-federation.md) chose the home-hosted model and RFC 9421
signatures. [federation-protocol.md](../federation-protocol.md) §6 lists
one endpoint per remote action: join, leave, messages, commits, GroupInfo,
archive, voice tokens, attachments, reports. Every feature a hosted server
has (channels, threads, reactions, emoji, roles, moderation, voice) would
need its own federation endpoint and its own copy of the permission
checks, and each new feature would need one more.

Two questions decide how much of that is needed:

1. How does the hosting instance know a remote member?
2. How does a remote member's device act on a server it does not host?

## Options

### Remote members

| Option                                                                                                                                   | Verdict                                                                                                                                  |
| ---------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------- |
| **A remote account row**: the hosting instance keeps a row in `users` for each remote member (`ada@home.example`) that can never sign in | **Accept.** Membership, roles, bans, timeouts, mentions, audit entries and permissions work unchanged, because a remote member is a user |
| A separate `remote_members` table beside `server_members`                                                                                | Reject. Every query that joins members to users would need a second path                                                                 |

### Acting on another instance

| Option                                                                                                                                                                                                         | Verdict                                                                                                                                                                            |
| -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **Act as the member**: the home instance relays the device's REST request to one signed federation endpoint, `POST /federation/v1/act`. The hosting instance runs it through its own API as the remote account | **Accept.** One endpoint, and the hosting instance's own handlers and permission checks decide, so nothing is checked twice or drifts. New features federate without new endpoints |
| One endpoint per action (protocol §6 as written)                                                                                                                                                               | Reject for now. The same checks would live in two places, and every feature would wait for its endpoint                                                                            |
| Devices sign in to the hosting instance directly                                                                                                                                                               | Reject (as in ADR 0005). Leaks device IPs and needs remote credentials                                                                                                             |

## Decision (proposed)

- **Remote accounts.** The hosting instance stores a remote member as a
  user with `home_domain` set and the username `name@domain`. Such an
  account has no password, email or sessions. It cannot sign in, and local
  account endpoints refuse it. Its profile, devices and key packages are
  fetched from its home instance when needed (`GET /users/{username}`,
  `/devices`, `POST /key-packages:claim`).
- **Acting.** A device reaches a hosted server through its own instance at
  `/federated/{domain}/api/v1/...`. The home instance checks the device's
  session, then sends the request as `POST /federation/v1/act`, signed, with
  `Nexus-Actor: @name@home`. The hosting instance checks the actor's domain
  equals the origin, finds or creates the remote account, and serves the
  request through its own API router as that account. The router serves
  only an allowlist of routes there: servers, channels, messages, threads,
  reactions, emoji, members, invites, moderation, voice, attachments and
  reports. Account, session, admin and device routes are refused.
- **Events.** Gateway events for remote accounts go into a durable outbox
  per destination instance and leave as signed `POST /federation/v1/events`
  batches, with backoff from 1 s up to 1 h for 72 h. The home instance hands
  them to the user's devices tagged with the hosting instance's domain.
- **Voice media** goes straight to the hosting instance's LiveKit or coturn,
  with the credentials the voice join returns through `act`, as protocol §1
  allows.

The per-action endpoints of protocol §6 that the act endpoint covers are
not built in v1; the rest (users, devices, key packages, events, account
deletion) are.

## Consequences

- The home instance does not see what its users do on other instances
  beyond the requests it relays, which are end-to-end encrypted where they
  carry messages.
- A remote account is only as trustworthy as its home instance: a home can
  act for its own users only, and the hosting instance can block it.
- The allowlist is security-critical. A route left off it fails closed; a
  route wrongly added could let a remote instance act beyond its users'
  rights on hosted servers, but never as a local user, because the act
  endpoint only ever runs as a remote account.
- Responses to `act` are not signed in v1; TLS authenticates the hosting
  instance. Signed responses (protocol §4) come later.
