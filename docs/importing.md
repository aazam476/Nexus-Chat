# Importing from Slack, Mattermost or Matrix

The **Servers** screen has **Import from Slack, Mattermost or Matrix**. Pick
the export file (or files) and the app shows what it found: the channels and
how many messages each has. Name the new server and start. The design is in
[ADR 0018](adr/0018-chat-imports.md).

Your device does the import. It reads the export, creates the server and its
channels, and sends every message end-to-end encrypted, so the instance never
sees the file. Keep the app open until it finishes; you can stop at any time,
and what was sent stays.

## Getting the export

| From       | How                                                                                                                                                                                         | Pick                      |
| ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------- |
| Slack      | A workspace admin opens **Settings & administration → Workspace settings → Import/Export Data → Export** and downloads the ZIP                                                              | The ZIP                   |
| Mattermost | A system admin runs `mmctl export create`, then `mmctl export download <file>`                                                                                                              | The ZIP, or the `.jsonl`  |
| Matrix     | In Element, each room's **Room info → Export chat**, with format **JSON**, then the messages to include. Repeat for every room; pick all the files at once, and each room becomes a channel | One or more `.json` files |

## What comes across

- Public channels (Slack), the team's open and private channels
  (Mattermost) or the exported rooms (Matrix), with their topics.
- Every message, oldest first, with its original author and date shown as a
  label: "Grace Hopper · 4 May 2019 · from Slack, imported by Ada". You are
  the verified sender, since the original authors have no keys here.
- Threads, as Nexus Chat threads. Matrix edits show the edited text.

## What does not

- Direct messages: they belong to the people in them.
- Files and images: their names appear in the message text.
- Reactions, pins, and who was in each channel. Invite people as usual.
- More than 100,000 messages, 500 channels or 512 MB at once: split the
  export (for example by channel) and import the parts into servers of
  their own.
