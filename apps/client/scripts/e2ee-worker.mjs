// Copies LiveKit's E2EE worker into the web build's public files, where the
// app loads it from (src/platform/callMedia.web.ts): Metro cannot bundle
// workers. The copy is not committed; it is made before every web start
// and export, so it always matches the installed livekit-client.
import { copyFileSync } from "node:fs";
import { createRequire } from "node:module";
import { fileURLToPath } from "node:url";

const require = createRequire(import.meta.url);
const source = require.resolve("livekit-client/e2ee-worker");
const target = fileURLToPath(new URL("../public/livekit-e2ee-worker.js", import.meta.url));
copyFileSync(source, target);
