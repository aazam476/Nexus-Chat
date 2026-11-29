# ADR 0018: Importing chat history from Slack, Mattermost and Matrix

- Status: Proposed [REVIEW]
- Date: 2026-11-29

## Context

Communities moving to Nexus Chat want their history: a Slack workspace, a
Mattermost team, or Matrix rooms. Every message on Nexus Chat is end-to-end
encrypted (spec §4.3), the instance never holds plaintext, and each message
is verifiably from the device that sent it. An export is plaintext written
by another service, and its authors have no Nexus Chat keys.

The formats are:

- **Slack**: the workspace export ZIP (Settings → Import/Export Data):
  `users.json`, `channels.json` and a JSON file per channel per day. Public
  channels only; files are links that need a Slack token.
- **Mattermost**: the bulk export (`mmctl export create`): JSON lines of
  teams, channels, users and posts with replies, alone or in a ZIP.
- **Matrix**: there is no server-wide export; Element exports one room at a
  time as JSON, with messages and membership events.

## Options

1. **Import on the instance**: upload the export, and the server creates the
   messages. This puts plaintext on the instance, which the design never
   allows, and the server cannot encrypt to anyone's devices.
2. **Import on the user's device**: the app reads the export, creates a new
   server and its channels through the normal API, and sends each message
   end-to-end encrypted like any other, labelled with its original author
   and time.
3. **Create placeholder accounts** for the old authors so messages appear as
   theirs. They would have no keys, so the importer's device would have to
   sign for them, which breaks "a message is verified as its sender's".

## Decision

Option 2.

- Parsing is in `apps/client/src/import` (one module per format); the format
  is found from the files' contents. Large exports are refused above 100,000
  messages, 500 channels or 512 MB, which one device can send in a sitting.
- The app creates the server (named after the export, editable), reuses
  `#general` for a channel of that name, and creates the rest as text
  channels with their topics.
- Each message is a normal `text` payload with an `imported` field:
  `{ source, author, sentAt }`. Devices show the original author and date as
  the byline, followed by "from Slack, imported by <importer>". The
  verified sender stays the importer; the label is the export's claim, not
  proof. Long messages are split at 4,000 characters.
- Threads are kept: Slack `thread_ts`, Mattermost replies and Matrix
  `m.thread` relations become replies in Nexus Chat threads. Matrix edits
  replace the text they edit; joins, leaves and other events are skipped.
- Direct messages are not imported: they belong to the people in them, and
  Slack's standard export does not include them. Attachments are named in
  the text but not imported (Slack's need a Slack token; the others' files
  can be added later).
- Nobody from the old service becomes a member; the importer invites
  people as usual.
- The import can be stopped between messages; what was sent stays.

## Consequences

- The instance never sees the export, and imported history has the same
  protection as everything else.
- Imported messages cannot be verified as their original authors'. The UI
  says so on the import screen and in every imported byline.
- A big import takes as long as sending that many messages from one device,
  and the app must stay open meanwhile.
- New formats (for example Discord or Rocket.Chat) need only a parser that
  produces the same `ImportedWorkspace`.
