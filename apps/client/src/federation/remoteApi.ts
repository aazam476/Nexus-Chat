/**
 * The messaging API of a messenger for servers on another instance
 * (ADR 0019). Groups, messages, archives and other members' keys are that
 * instance's, reached through the home instance's relay. The device's own
 * keys stay at home: its identity and key packages are published there
 * only, and its backup blobs are kept there under a prefix per instance,
 * so the two messengers never overwrite each other's.
 */
import type { MessagingApi } from "../messaging/engine/api";

/** The backup blob prefix for an instance's messenger; blob names allow `[a-z0-9_.-]`. */
export function blobPrefix(domain: string): string {
  return `r.${domain.replace(/[^a-z0-9.-]/g, "_")}.`;
}

/** The API for a messenger of `domain`, from the home API and the relayed one. */
export function remoteMessagingApi(home: MessagingApi, remote: MessagingApi, domain: string): MessagingApi {
  const prefix = blobPrefix(domain);
  return {
    ...remote,
    publishIdentity: (identity) => home.publishIdentity(identity),
    keyPackageStock: () => home.keyPackageStock(),
    uploadKeyPackages: (oneTime, lastResort) => home.uploadKeyPackages(oneTime, lastResort),
    putWrappedKey: (method, wrapped) => home.putWrappedKey(method, wrapped),
    putBlob: (name, data) => home.putBlob(prefix + name, data),
    getBlob: (name) => home.getBlob(prefix + name),
    getBackup: async () => {
      const backup = await home.getBackup();
      const blobs = backup.blobs
        .filter((name) => name.startsWith(prefix))
        .map((name) => name.slice(prefix.length));
      return { ...backup, blobs };
    },
  };
}
