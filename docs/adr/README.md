# Architecture Decision Records

Each record lists the alternatives considered, the decision, and its
consequences. "Proposed [REVIEW]" means it is waiting for maintainer approval.

| #                                                 | Title                                                     | Status            |
| ------------------------------------------------- | --------------------------------------------------------- | ----------------- |
| [0001](0001-repository-and-tooling.md)            | Repository layout and tooling                             | Accepted          |
| [0002](0002-mls-library.md)                       | MLS library for React Native and web                      | Accepted          |
| [0003](0003-history-sharing.md)                   | History for new members and new devices                   | Proposed [REVIEW] |
| [0004](0004-password-handling.md)                 | Password handling: Argon2id now, OPAQUE later             | Proposed [REVIEW] |
| [0005](0005-federation.md)                        | Federation model and server-to-server authentication      | Proposed [REVIEW] |
| [0006](0006-push-relay.md)                        | Push relay protocol, payload, limits, hosting             | Proposed [REVIEW] |
| [0007](0007-search.md)                            | Search beyond on-device indexing                          | Proposed [REVIEW] |
| [0008](0008-server-address-syntax.md)             | Server address syntax                                     | Proposed [REVIEW] |
| [0009](0009-voice-transport.md)                   | Voice transport modes and Auto switching                  | Proposed [REVIEW] |
| [0010](0010-abuse-reports.md)                     | Verifiable user reports                                   | Proposed [REVIEW] |
| [0011](0011-mobile-build-pipeline.md)             | Mobile build and submit pipeline                          | Proposed          |
| [0012](0012-websocket-and-realtime-state.md)      | WebSocket library and in-memory state                     | Proposed          |
| [0013](0013-device-storage.md)                    | Encrypted storage on devices                              | Accepted          |
| [0014](0014-attachment-limits-and-compression.md) | Attachment size limits and lossy compression              | Accepted          |
| [0015](0015-container-deployment.md)              | Container images and deployment layout                    | Accepted          |
| [0016](0016-oidc-sign-in.md)                      | Sign-in with OAuth 2.0 / OpenID Connect providers         | Accepted          |
| [0017](0017-client-ui-foundation.md)              | Client UI foundation                                      | Accepted          |
| [0018](0018-chat-imports.md)                      | Importing chat history from Slack, Mattermost and Matrix  | Proposed [REVIEW] |
| [0019](0019-federation-implementation.md)         | Federation: remote members and acting on another instance | Proposed [REVIEW] |
| [0020](0020-desktop-talk-key.md)                  | The desktop app's global mute key                         | Proposed [REVIEW] |

New records use the next number and the same headings: Context, Options,
Decision, Consequences.
