/**
 * Everything the tests learn from the environment. The release gate
 * (scripts/release-gate.sh) sets these; a developer can point them at a
 * server started from apps/server.
 */
import { env } from "node:process";

/** The settings for one run. */
export const settings = {
  /** The instance, as a browser on this machine reaches it. */
  baseUrl: env.NEXUS_E2E_BASE_URL ?? "http://localhost:8080",
  /** The setup token from the server's logs; the instance must be fresh. */
  setupToken: env.NEXUS_E2E_SETUP_TOKEN ?? "",
  /** The two instances of the federation suite (tests/federation/run.sh) and their setup tokens. */
  federation: {
    homeUrl: env.NEXUS_E2E_HOME_URL ?? "https://home.test",
    otherUrl: env.NEXUS_E2E_OTHER_URL ?? "https://other.test",
    homeToken: env.NEXUS_E2E_HOME_TOKEN ?? "",
    otherToken: env.NEXUS_E2E_OTHER_TOKEN ?? "",
  },
  /** A Chromium to use instead of Playwright's own, if set. */
  chromiumPath: env.NEXUS_E2E_CHROMIUM,
  /** Chromium host resolver rules, so a test domain reaches this machine. */
  hostRules: env.NEXUS_E2E_HOST_RULES,
  /**
   * Base64 SHA-256 of the test certificate authority's public key, which
   * Chromium then trusts. The page stays a secure context, unlike with
   * certificate errors ignored.
   */
  trustedKey: env.NEXUS_E2E_TRUSTED_SPKI,
  /** Whether the desktop test runs; it needs a display and the Electron binary. */
  desktop: env.NEXUS_E2E_DESKTOP === "1",
  /**
   * Parallel browsers. The release gate's tests share one instance and run
   * in order, so they use 1; the visual checks are independent.
   */
  workers: Number(env.NEXUS_E2E_WORKERS ?? "1"),
};

/** Chromium command-line switches for the settings above. */
export function browserArguments(): string[] {
  // A fake camera and microphone, allowed without asking, for the call test.
  const switches: string[] = ["--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream"];
  if (settings.hostRules !== undefined) {
    switches.push(`--host-resolver-rules=${settings.hostRules}`);
  }
  if (settings.trustedKey !== undefined) {
    switches.push(`--ignore-certificate-errors-spki-list=${settings.trustedKey}`);
  }
  return switches;
}

/** The accounts the smoke test creates. */
export const accounts = {
  admin: {
    username: "admin",
    displayName: "Ada Admin",
    email: "admin@example.com",
    password: "release gate password",
  },
  member: {
    username: "grace",
    displayName: "Grace Member",
    email: "grace@example.com",
    password: "second user password",
  },
  // Two people who sign up just to message each other, so each one's
  // first device is the one that sets up their encryption.
  lin: {
    username: "lin",
    displayName: "Lin Writer",
    email: "lin@example.com",
    password: "lin messaging password",
  },
  omar: {
    username: "omar",
    displayName: "Omar Reader",
    email: "omar@example.com",
    password: "omar messaging password",
  },
  // A server's owner and someone who joins it with an invite.
  ruth: {
    username: "ruth",
    displayName: "Ruth Host",
    email: "ruth@example.com",
    password: "ruth server password",
  },
  sami: {
    username: "sami",
    displayName: "Sami Guest",
    email: "sami@example.com",
    password: "sami server password",
  },
  // Two people who call each other.
  pia: {
    username: "pia",
    displayName: "Pia Caller",
    email: "pia@example.com",
    password: "pia calling password",
  },
  kai: {
    username: "kai",
    displayName: "Kai Answerer",
    email: "kai@example.com",
    password: "kai calling password",
  },
};
