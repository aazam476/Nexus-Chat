import assert from "node:assert/strict";
import { test } from "node:test";

import { realListing } from "./fixture.ts";
import { fullDescription, keywordField, problems } from "./listing.ts";

void test("the real listing fits every store's limits", () => {
  assert.deepEqual(problems(realListing()), []);
});

void test("finds empty and long fields, plain links and tracking", () => {
  const listing = realListing();
  const broken = {
    ...listing,
    name: " ",
    subtitle: "s".repeat(31),
    keywords: ["k".repeat(101)],
    urls: { ...listing.urls, support: "http://example.com" },
    data: listing.data.map((item) => ({ ...item, tracking: true })),
  };
  assert.deepEqual(problems(broken), [
    "name is empty",
    "subtitle is 31 characters; the limit is 30",
    "keywords is 101 characters; the limit is 100",
    "urls.support must be an https:// address",
    "deviceId is marked as tracking; the app does not track",
  ]);
});

void test("counts characters, not bytes or UTF-16 units", () => {
  const listing = { ...realListing(), name: "💬".repeat(30) };
  assert.deepEqual(problems(listing), []);
});

void test("joins the description and keywords as the stores expect", () => {
  const listing = { ...realListing(), description: ["One.", "Two."], keywords: ["a", "b"] };
  assert.equal(fullDescription(listing), "One.\n\nTwo.");
  assert.equal(keywordField(listing), "a,b");
});
