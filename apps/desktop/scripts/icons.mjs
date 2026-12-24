/**
 * Renders the PNG icons in assets/ from their SVG sources with Chromium
 * (Playwright's), so the pictures stay crisp at every size:
 *
 *   node apps/desktop/scripts/icons.mjs
 *
 * The PNGs are committed; run this again after changing an SVG. Playwright
 * comes from the end-to-end tests' workspace; NEXUS_E2E_CHROMIUM names
 * another Chromium, as for those tests.
 */
import { readFile } from "node:fs/promises";
import { createRequire } from "node:module";
import path from "node:path";
import { fileURLToPath } from "node:url";

const here = path.dirname(fileURLToPath(import.meta.url));
const assets = path.join(here, "..", "assets");
const { chromium } = createRequire(path.join(here, "..", "..", "..", "tests", "e2e", "package.json"))(
  "@playwright/test",
);

/** Each PNG: its source and its size in pixels. */
const outputs = [
  { source: "icon.svg", file: "icon.png", size: 512 },
  { source: "icon.svg", file: "icon-32.png", size: 32 },
  { source: "icon.svg", file: "icon-16.png", size: 16 },
  { source: "tray-template.svg", file: "trayTemplate.png", size: 16 },
  { source: "tray-template.svg", file: "trayTemplate@2x.png", size: 32 },
];

const browser = await chromium.launch({ executablePath: process.env.NEXUS_E2E_CHROMIUM });
const page = await browser.newPage();
for (const { source, file, size } of outputs) {
  const svg = await readFile(path.join(assets, source), "utf8");
  await page.setViewportSize({ width: size, height: size });
  await page.setContent(
    `<html><body style="margin:0;background:transparent">${svg.replace("<svg ", `<svg width="${String(size)}" height="${String(size)}" `)}</body></html>`,
  );
  await page.locator("svg").screenshot({ path: path.join(assets, file), omitBackground: true });
}
await browser.close();
