/** Every store's listing and privacy labels from listing.json (run by cli.ts). */
import { readFile } from "node:fs/promises";
import path from "node:path";

import { appleListing, applePrivacy } from "./apple.ts";
import type { Files } from "./files.ts";
import { flathubMetainfo } from "./flathub.ts";
import { googleDataSafety, googleListing } from "./google.ts";
import type { Listing } from "./listing.ts";
import { microsoftListing } from "./microsoft.ts";
import { privacyPolicy } from "./policy.ts";

/** The first release's date, for Flathub's release list. */
export const releasedOn = "2026-12-25";

/** Every generated file for the listing and the desktop app's version. */
export function allFiles(listing: Listing, version: string): Files {
  return new Map([
    ...appleListing(listing),
    ...applePrivacy(listing),
    ...googleListing(listing),
    ...googleDataSafety(listing),
    ...microsoftListing(listing),
    ...flathubMetainfo(listing, version, releasedOn),
    ...privacyPolicy(listing),
  ]);
}

/** The files whose text on disk differs from `files` (missing ones included). */
export async function staleFiles(root: string, files: Files): Promise<string[]> {
  const stale: string[] = [];
  for (const [file, text] of files) {
    const current = await readFile(path.join(root, file), "utf8").catch(() => undefined);
    if (current !== text) {
      stale.push(file);
    }
  }
  return stale;
}
