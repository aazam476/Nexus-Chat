/**
 * Writes every store's listing and privacy labels from listing.json:
 *
 *   pnpm generate              # in store/: write the files
 *   pnpm generate -- --check   # fail if any file is out of date
 *
 * Only wiring: the decisions live in generate.ts and the store modules.
 */
import { mkdir, readFile, writeFile } from "node:fs/promises";
import path from "node:path";
import { argv, exit } from "node:process";
import { fileURLToPath } from "node:url";

import { allFiles, staleFiles } from "./generate.ts";
import { problems, type Listing } from "./listing.ts";

async function main(): Promise<void> {
  const root = path.join(path.dirname(fileURLToPath(import.meta.url)), "..");
  const listing = JSON.parse(await readFile(path.join(root, "listing.json"), "utf8")) as Listing;
  const desktop = JSON.parse(await readFile(path.join(root, "../apps/desktop/package.json"), "utf8")) as {
    version: string;
  };
  const found = problems(listing);
  if (found.length > 0) {
    console.error(found.join("\n"));
    exit(1);
  }
  const files = allFiles(listing, desktop.version);
  if (argv.includes("--check")) {
    const stale = await staleFiles(root, files);
    if (stale.length > 0) {
      console.error(`Out of date; run the generator: ${stale.join(", ")}`);
      exit(1);
    }
    return;
  }
  for (const [file, text] of files) {
    await mkdir(path.dirname(path.join(root, file)), { recursive: true });
    await writeFile(path.join(root, file), text);
  }
}

await main();
