# Store listings and privacy labels

Every store's listing and privacy answers come from one file,
`listing.json`: the app's words, links and categories, and the one kind of
data that reaches the developer. Change it there, then:

```bash
pnpm --filter @nexus-chat/store generate
```

CI regenerates the files and fails if the committed ones differ, and the
generator refuses a listing that breaks a store's limits (name and
subtitle 30 characters, App Store keywords 100, Play short description
80, descriptions 4,000; counted as the stores count characters).

## What is generated

| File                                                   | For                                                                                                        |
| ------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------- |
| `generated/apple/en-US/*.txt`                          | App Store Connect, for the iPhone and iPad app and the Mac App Store build, in fastlane `deliver`'s layout |
| `generated/google/en-US/*.txt`                         | Google Play, in fastlane `supply`'s layout                                                                 |
| `generated/microsoft/listing.json`                     | The Microsoft Store listing fields in Partner Center                                                       |
| `generated/flathub/org.nexuschat.desktop.metainfo.xml` | Flathub and every AppStream catalog on Linux; passes `appstreamcli validate --strict`                      |
| `generated/privacy/apple-app-privacy.json`             | The App Privacy answers ("privacy nutrition label") in App Store Connect                                   |
| `generated/privacy/google-data-safety.json`            | The Data safety answers in the Play Console                                                                |
| `PRIVACY.md`                                           | The privacy policy every store links to                                                                    |

## What the labels say

The developer receives one thing: the device's push notification token,
held by the Nexus Chat push relay with an opaque handle and no account
details, deleted when the device signs out, and used only to deliver
end-to-end encrypted notifications ([push design](../docs/push-notifications.md)).
It is labelled a device ID, for app functionality, not linked to the
user, not used for tracking, and optional. Accounts and encrypted
messages live on the instance the user chooses, which the developer does
not run for them. The apps contain no analytics, advertising or tracking.

## Building for the stores

- **Desktop** (`apps/desktop/electron-builder.yml`): CI builds every
  package unsigned on each push. Signed builds need the certificates
  listed in the [desktop README](../apps/desktop/README.md#package-it).
- **Phones** ([ADR 0011](../docs/adr/0011-mobile-build-pipeline.md)): the
  release workflow builds a signed Android App Bundle and iOS archive with
  `eas build --local` when the repository variable `MOBILE_RELEASE` is
  `enabled` and the release environment holds `EXPO_TOKEN` and
  `EAS_PROJECT_ID`, with the signing credentials kept by EAS for the
  project.

## Not done yet

- Uploading to the stores (TestFlight, Play internal testing, Microsoft
  Store flights, the Mac App Store, Flathub) is not automated; the
  release workflow keeps the signed builds as artifacts.
- Screenshots for the listings are not generated yet; Flathub and every
  store need them.
- The listing is in English only.
- The Mac App Store build's sandbox has not been tried on a Mac
  ([platform support](../docs/platform-support.md) §1).
