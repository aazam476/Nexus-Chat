/** The privacy policy page the stores link to (store/PRIVACY.md), from the same data. */
import type { Files } from "./files.ts";
import type { Listing } from "./listing.ts";

/** The privacy policy, as store/PRIVACY.md. */
export function privacyPolicy(listing: Listing): Files {
  const items = listing.data.map(
    (item) =>
      `- **${item.what}**, received by ${item.who}. ${item.why} It is not linked to who you are` +
      `${item.tracking ? "" : " and is never used to track you"}${item.optional ? "; you can turn notifications off" : ""}.`,
  );
  const text = `<!-- Generated from store/listing.json by store/src/generate.ts; do not edit. -->

# ${listing.name} privacy policy

${listing.name} is end-to-end encrypted: messages, pictures, files and calls
are encrypted on your device, and only the people in the conversation can
read or hear them.

## What the developer receives

${items.length === 0 ? "Nothing." : items.join("\n")}

${listing.notCollected}

## What your instance keeps

Your instance is the server you sign in to. Its operator decides how long
it keeps your account, the encrypted messages it relays, and its logs;
ask them for their own policy. It cannot read your messages.

## No ads, no tracking, no analytics

The apps contain no advertising, analytics or tracking code.

## Questions

Open an issue at ${listing.urls.support}.
`;
  return new Map([["PRIVACY.md", text]]);
}
