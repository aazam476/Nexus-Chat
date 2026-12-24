/**
 * Addresses of people (`@name@instance`) on servers of any instance. An
 * instance lists its own users by their username and other instances'
 * users as `name@their-instance` (ADR 0019), so the address of a member
 * depends on which instance listed them.
 */

/** The address of `username` as the instance at `domain` lists them. */
export function addressOf(username: string, domain: string): string {
  return username.includes("@") ? `@${username}` : `@${username}@${domain}`;
}

/** The instance a domain or invite link names, or undefined for none. */
export function instanceOfLink(text: string): string | undefined {
  const match = /^\s*https?:\/\/([^/?#\s]+)\/invite\//i.exec(text);
  return match?.[1]?.toLowerCase().replace(/:\d+$/, "");
}
