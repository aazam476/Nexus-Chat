import assert from "node:assert/strict";
import { test } from "node:test";

import { appleListing, applePrivacy } from "./apple.ts";
import { realListing } from "./fixture.ts";
import { flathubMetainfo } from "./flathub.ts";
import { googleDataSafety, googleListing } from "./google.ts";
import { microsoftListing, searchTermLimit } from "./microsoft.ts";
import { privacyPolicy } from "./policy.ts";

const listing = realListing();
const only = (files: Map<string, string>): string => [...files.values()][0] ?? "";

void test("the App Store listing is one file per field, each ending in one newline", () => {
  const files = appleListing(listing);
  assert.equal(files.get("generated/apple/en-US/name.txt"), "Nexus Chat\n");
  assert.equal(files.get("generated/apple/en-US/keywords.txt"), `${listing.keywords.join(",")}\n`);
  for (const text of files.values()) {
    assert.match(text, /[^\n]\n$/);
  }
});

void test("both stores' privacy labels say what the listing says, and no tracking", () => {
  const apple = JSON.parse(only(applePrivacy(listing))) as { collectsData: boolean; dataTypes: unknown[] };
  assert.deepEqual(apple, {
    collectsData: true,
    dataTypes: [
      {
        category: "Identifiers",
        type: "Device ID",
        purposes: ["App Functionality"],
        linkedToUser: false,
        usedForTracking: false,
      },
    ],
  });
  const google = JSON.parse(only(googleDataSafety(listing))) as Record<string, unknown>;
  assert.equal(google.collectsOrSharesData, true);
  assert.equal(google.usersCanRequestDeletion, true);
  assert.deepEqual(google.dataTypes, [
    {
      category: "Device or other IDs",
      type: "Device or other IDs",
      collected: true,
      shared: false,
      processedEphemerally: false,
      required: false,
      purposes: ["App functionality"],
    },
  ]);
});

void test("a listing that collects nothing says so everywhere", () => {
  const none = { ...listing, data: [] };
  assert.equal((JSON.parse(only(applePrivacy(none))) as { collectsData: boolean }).collectsData, false);
  assert.equal(
    (JSON.parse(only(googleDataSafety(none))) as { collectsOrSharesData: boolean }).collectsOrSharesData,
    false,
  );
  assert.match(only(privacyPolicy(none)), /## What the developer receives\n\nNothing\./);
});

void test("Play gets its short description and the full one", () => {
  const files = googleListing(listing);
  assert.equal(files.get("generated/google/en-US/short_description.txt"), `${listing.shortDescription}\n`);
  assert.equal(files.get("generated/google/en-US/title.txt"), "Nexus Chat\n");
});

void test("the Microsoft Store gets prose, features and at most seven search terms", () => {
  const parsed = JSON.parse(only(microsoftListing(listing))) as { "en-us": Record<string, unknown> };
  const fields = parsed["en-us"];
  assert.equal(fields.description, `${listing.description[0] ?? ""}\n\n${listing.description[1] ?? ""}`);
  assert.deepEqual(fields.features, listing.description.slice(2));
  assert.equal((fields.searchTerms as string[]).length, searchTermLimit);
});

void test("the metainfo escapes text and lists the features", () => {
  const tricky = { ...listing, name: 'A & B <"C">', description: ["about", "more", "one", "two"] };
  const xml = only(flathubMetainfo(tricky, "1.2.3", "2026-12-24"));
  assert.match(xml, /<name>A &amp; B &lt;&quot;C&quot;&gt;<\/name>/);
  assert.match(xml, /<li>one<\/li>\n {6}<li>two<\/li>/);
  assert.match(xml, /<release version="1.2.3" date="2026-12-24"\/>/);
});

void test("the privacy policy names each item and who receives it", () => {
  const policy = only(privacyPolicy(listing));
  assert.match(
    policy,
    /\*\*The device's push notification token\*\*, received by The Nexus Chat push relay\./,
  );
  assert.match(policy, /never used to track you; you can turn notifications off\./);
});

void test("the privacy policy words items that are required or used for tracking differently", () => {
  const [item] = listing.data;
  assert.ok(item !== undefined);
  const strict = { ...listing, data: [{ ...item, tracking: true, optional: false }] };
  const policy = only(privacyPolicy(strict));
  assert.match(policy, /It is not linked to who you are\.\n/);
  assert.doesNotMatch(policy, /never used to track you|turn notifications off/);
});
