# Accessibility

Nexus Chat aims for WCAG 2.1 AA on every platform. Machines check what they
can on every push; a person goes through the checklist below before each
release, because screen readers, keyboards and large text are only really
tested by using them.

## What is checked automatically

- **axe-core** runs on every screen of the visual suite
  (`tests/e2e/src/accessibility.ts`), in each fixture set, width and theme,
  and in the release gate's flows. Any serious or critical WCAG 2.1 A or
  AA violation fails the build.
- **Contrast**: every text and control color pair in `packages/ui` is
  checked against AA in both themes (`packages/ui/src/tokens.test.ts`).
- **Primitives**: `packages/ui` sets roles, labels, focus rings on web and
  44×44 point touch targets in one place per component, with tests
  (ADR 0017).
- **Worst cases**: the visual suite renders every screen with very long
  names, right-to-left text, emoji and huge counts at 320, 390 and 1280
  pixels wide.
- **Strings**: no literal UI text outside `locales/`, so every label can be
  translated and read out.

## The manual checklist

Go through it on the release candidate. Use a fresh account on a test
instance with HTTPS, plus a second account to talk to.

### Platforms and tools

| Platform     | Screen reader                                                  | Also check                                               |
| ------------ | -------------------------------------------------------------- | -------------------------------------------------------- |
| Web (Chrome) | NVDA on Windows                                                | Keyboard only; 200% and 400% browser zoom                |
| Web (Safari) | VoiceOver macOS                                                | Reduce motion on                                         |
| Desktop app  | Narrator or NVDA on Windows, VoiceOver on macOS, Orca on Linux | Keyboard only; the tray; Ctrl+Shift+M                    |
| iOS          | VoiceOver                                                      | Larger Text at the largest size; Reduce Motion           |
| Android      | TalkBack                                                       | Font size and display size at maximum; remove animations |

### Flows

For each flow, on each platform above:

1. **First run**: choose an instance, run setup on a new instance, register,
   verify the email, save the recovery phrase, restore on a second device.
2. **Log in** with a password, then with a passkey, then with an
   authenticator code and a backup code.
3. **Messages**: open a DM, send text, a reply, a reaction and an
   attachment; edit and delete a message; jump to the first unread.
4. **Servers**: create a server, a channel and a role; invite the second
   account; open a thread; search messages.
5. **Calls**: join a voice channel, mute and unmute, turn the camera on,
   share a screen through the picker, leave.
6. **Moderation**: report a message; as the server owner, resolve it, ban and
   unban; open the audit log.
7. **Settings**: notification settings and per-server mutes; the Admin
   panel; export my data; schedule and cancel the account's deletion; give a
   server away.

### What to check in every flow

- **Screen reader**: every control is reached and announced with a name, a
  role and its state (selected, checked, busy). Headings read as headings.
  Errors, "Saved", progress and new messages are announced without moving
  focus. Nothing is announced twice, and decorative images are skipped.
- **Keyboard only**: every action works with Tab, Shift+Tab, Enter, Space
  and the arrow keys. Focus is always visible, follows reading order,
  never gets trapped, and lands somewhere sensible after a dialog or a
  confirmation closes.
- **Large text**: at 200% (and the largest phone setting) nothing is cut
  off, overlaps or needs scrolling in two directions; buttons grow with
  their labels.
- **Zoom and reflow**: at 400% browser zoom, or a 320-pixel-wide window,
  content reflows into one column.
- **Reduced motion**: with the system setting on, nothing slides, scales or
  bounces; fades that explain a change may stay.
- **Color**: no meaning depends on color alone. Warnings start with
  "Warning:", the selected option has a mark, and in calls who is speaking
  and who is muted is shown in text or an icon as well as color.
- **Touch targets**: on phones, every control is at least 44×44 points and
  can be hit without touching a neighbor.
- **Right to left**: with the device in Arabic or Hebrew, layouts mirror and
  mixed-direction names stay readable.

File each problem as an issue with the platform, the screen reader or
setting, the steps and what was announced or shown.

## Results

| Release      | Date        | Who | Platforms covered | Open issues |
| ------------ | ----------- | --- | ----------------- | ----------- |
| 0.1.0-beta.1 | not yet run |     |                   |             |

Before 0.1.0-beta.1 only the automated checks above have run: no person
has yet gone through this checklist with a screen reader, and the phone
apps have not run on a device. Known gaps: on phones the call screen has no
speaking ring yet, and threads open full screen on wide screens instead of
beside the channel.
