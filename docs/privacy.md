# Your data: export and account deletion

Nexus Chat encrypts messages, files and calls on users' devices, so most
of what a user has is only readable there. This page says what the
instance holds about an account, how a user takes a copy of their data,
and what deleting an account removes.

## What the instance holds

- The account: username, display name, email address, password hash,
  profile (picture, bio, status), 2FA settings, passkeys and linked
  sign-in providers, sessions and devices.
- The social graph: friendships, friend requests, blocks, and privacy
  settings.
- Memberships: servers, roles, DMs and group DMs.
- Encrypted data the instance cannot read: messages (MLS ciphertext and
  archive copies), attachments, the encrypted key backup, key packages and
  the published identity keys.
- Notification preferences and push registrations.

## Deleting an account

Settings → Account → Delete account asks for a recent login (password, or
signing in again) and then schedules the deletion. The account keeps
working for **30 days**, and its owner can cancel at any time in that
period from the same screen. When the period ends, the instance deletes:

- the account, its sessions, devices, key packages, identity and key
  backup;
- its profile picture;
- its friendships, requests, blocks, memberships, roles, read state,
  notification settings and push registrations (the push relay drops the
  device handles too).

Messages the account sent stay in their conversations, encrypted, with no
sender, so the other people in them keep their history. Reports the user
made stay for the moderators, without a reporter.

Two things block a deletion, so nothing is left without an owner:

- **Servers the account owns.** The owner gives each one to another member
  (server settings → Transfer ownership) or deletes it first. If the
  account takes a server back during the grace period, the deletion waits
  until it is given away or deleted.
- **The instance's last admin.** Another account must be made an admin
  first.

### On other instances

When the account is deleted, its instance tells every other instance it
knows to delete their copy of the account (a remote account, with its
memberships there): [federation-protocol.md](federation-protocol.md) §5.
An instance that does not answer is retried for 30 days.

Instances that have stopped federating, or never answer, may keep their
copy; the account's encrypted messages on them were never readable to
them.

## Taking a copy of your data

"Your data and account" → Export my data builds the export on the device, so
the instance never sees the decrypted messages:
[the data export](#the-data-export).

### The data export

The export is a ZIP file with:

- `account.json`: the profile, settings, friends, blocks, servers and
  DMs, as the instance returns them to the account itself;
- `messages/`: one JSON file per conversation and channel, with every
  message this device can decrypt (text, sender, time, edits, replies and
  attachment names); messages from before this device joined, or that its
  key backup does not cover, are not included;
- `README.txt`: what each file is.

Attachments themselves are not included, since they can be large; their
names and sizes are.
