# Nexus Chat push relay (`apps/push-relay`)

The service the project publisher runs to forward encrypted push payloads
from instances to APNs and FCM. It never sees plaintext: payloads are
opaque bytes the instance made, kept in memory only and dropped once the
platform takes them. The design is in
[docs/push-notifications.md](../../docs/push-notifications.md); the HTTP
contract is [api/openapi.yaml](api/openapi.yaml).

## What it does

- **Instances register** their Ed25519 push key (`POST /v1/instances`).
  The relay checks the proof signature and that the domain's
  `/.well-known/nexus-chat` lists the same key.
- **Devices exchange** their APNs or FCM token for an opaque handle bound
  to one instance (`POST /v1/handles`), and can rotate the token or delete
  the handle with the secret they get back.
- **Instances push** signed batches (`POST /v1/push`, RFC 9421 signatures
  from [libs/httpsignature](../../libs/httpsignature)). A handle bound to
  another instance is refused, so an instance can reach only devices that
  registered with it.
- **Limits** per handle, per instance and per client address, all in
  memory. Tokens Apple or Google reject, and handles unused for 180 days,
  are deleted.
- **The operator blocklist** blocks an instance key or domain:

  ```bash
  nexus-chat-push-relay block domain spam.example "Sent unwanted pushes"
  nexus-chat-push-relay blocks
  nexus-chat-push-relay unblock domain spam.example
  ```

## Configuration

| Variable                   | Required          | Meaning                                                                                                 |
| -------------------------- | ----------------- | ------------------------------------------------------------------------------------------------------- |
| `DATABASE_URL`             | yes               | PostgreSQL connection URL. Migrations run at startup.                                                   |
| `TOKEN_KEY_FILE`           | yes               | File with a base64 32-byte key (`openssl rand -base64 32`) that encrypts stored push tokens.            |
| `APP_IDS`                  | yes               | Apps served, as `apns:<bundle id>` and `fcm:<package name>`, comma-separated.                           |
| `APNS_KEY_FILE`            | with an APNs app  | The `.p8` key from Apple. Set together with `APNS_KEY_ID` and `APNS_TEAM_ID`.                           |
| `APNS_ENVIRONMENT`         | no                | `production` (default) or `sandbox` for development builds.                                             |
| `FCM_SERVICE_ACCOUNT_FILE` | with an FCM app   | The Firebase service account JSON key.                                                                  |
| `CLIENT_IP_HEADER`         | behind a balancer | Header the load balancer puts the client address in (for example `Fly-Client-IP` or `X-Forwarded-For`). |
| `PORT`                     | no                | Listening port, default 8090. TLS is terminated by the load balancer.                                   |
| `LOG_LEVEL`                | no                | `debug`, `info` (default), `warn` or `error`. Logs never contain tokens, handles or payloads.           |

## Run it

```bash
go run ./cmd/nexus-chat-push-relay
```

## Test it

```bash
../../scripts/go-coverage.sh .
```

The database tests use `NEXUS_TEST_DATABASE_URL` if set, or start
PostgreSQL with Testcontainers.

## Read these files first

1. `cmd/nexus-chat-push-relay/serve.go`: how the pieces are wired.
2. `internal/relayhttp/rules_test.go`: the rule "an instance can push only
   to devices that registered with it", as tests.
3. `internal/delivery/service.go`: what happens to each push.
