/** A listing for the tests, read from the real listing.json so they check it too. */
import { readFileSync } from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";

import type { Listing } from "./listing.ts";

/** The store folder. */
export const root = path.join(path.dirname(fileURLToPath(import.meta.url)), "..");

/** listing.json, parsed. */
export function realListing(): Listing {
  return JSON.parse(readFileSync(path.join(root, "listing.json"), "utf8")) as Listing;
}
