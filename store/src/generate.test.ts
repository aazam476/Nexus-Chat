import assert from "node:assert/strict";
import { mkdtemp, mkdir, readFile, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import path from "node:path";
import { test } from "node:test";

import { realListing, root } from "./fixture.ts";
import { allFiles, staleFiles } from "./generate.ts";

void test("the committed files match listing.json", async () => {
  // The version the generator reads: the desktop app's own.
  const desktop = JSON.parse(await readFile(path.join(root, "../apps/desktop/package.json"), "utf8")) as {
    version: string;
  };
  const files = allFiles(realListing(), desktop.version);
  assert.deepEqual(await staleFiles(root, files), []);
});

void test("finds files that are missing or changed", async () => {
  const directory = await mkdtemp(path.join(tmpdir(), "store-"));
  await mkdir(path.join(directory, "a"));
  await writeFile(path.join(directory, "a/same.txt"), "same\n");
  await writeFile(path.join(directory, "a/changed.txt"), "old\n");
  const files = new Map([
    ["a/same.txt", "same\n"],
    ["a/changed.txt", "new\n"],
    ["a/missing.txt", "here\n"],
  ]);
  assert.deepEqual(await staleFiles(directory, files), ["a/changed.txt", "a/missing.txt"]);
});

void test("the command checks the committed files and passes", async () => {
  const { execFile } = await import("node:child_process");
  const code = await new Promise<number | null>((resolve) => {
    execFile(process.execPath, [path.join(root, "src/cli.ts"), "--check"], (error) => {
      resolve(error === null ? 0 : (error.code as number | null));
    });
  });
  assert.equal(code, 0);
});
