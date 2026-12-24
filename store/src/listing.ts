/**
 * The one source for every store listing (listing.json): the app's words,
 * links, categories, and what data leaves the device for the developer.
 */

/** What a piece of collected data is used for, in the stores' shared terms. */
export type Purpose = "appFunctionality";

/** One kind of data the developer receives. */
export interface CollectedData {
  /** The stores' category for it. */
  kind: "deviceId";
  /** What exactly, in plain words. */
  what: string;
  /** Who receives it. */
  who: string;
  purpose: Purpose;
  linkedToUser: boolean;
  tracking: boolean;
  /** Whether the app works without it. */
  optional: boolean;
  /** Whether it is deleted on request (here: when the device signs out). */
  deletable: boolean;
  why: string;
}

/** listing.json. */
export interface Listing {
  name: string;
  subtitle: string;
  /** One line, as Flathub and the Microsoft Store show it. */
  summary: string;
  /** Google Play's short description. */
  shortDescription: string;
  promotionalText: string;
  /** Paragraphs; the first two read as prose, the rest as features. */
  description: string[];
  keywords: string[];
  categories: { apple: string; google: string; microsoft: string; freedesktop: string[] };
  urls: { homepage: string; support: string; privacy: string; source: string };
  license: string;
  developer: string;
  contentRating: string;
  data: CollectedData[];
  notCollected: string;
}

/** Each store's limit on a field, in characters. */
export const limits = {
  name: 30,
  subtitle: 30,
  summary: 35,
  promotionalText: 170,
  description: 4000,
  /** App Store keywords, joined with commas. */
  keywords: 100,
  shortDescription: 80,
} as const;

/** The description as one text, paragraphs apart. */
export function fullDescription(listing: Listing): string {
  return listing.description.join("\n\n");
}

/** The App Store's keyword field: comma-separated, no spaces. */
export function keywordField(listing: Listing): string {
  return listing.keywords.join(",");
}

/** How many characters a store counts in `text`: user-perceived ones (graphemes). */
export function characters(text: string): number {
  return Array.from(new Intl.Segmenter("en", { granularity: "grapheme" }).segment(text)).length;
}

/** Everything in the listing that a store would refuse; empty when it is fine. */
export function problems(listing: Listing): string[] {
  const found: string[] = [];
  const check = (field: string, text: string, limit: number): void => {
    if (text.trim() === "") {
      found.push(`${field} is empty`);
    } else if (characters(text) > limit) {
      found.push(`${field} is ${String(characters(text))} characters; the limit is ${String(limit)}`);
    }
  };
  check("name", listing.name, limits.name);
  check("subtitle", listing.subtitle, limits.subtitle);
  check("summary", listing.summary, limits.summary);
  check("shortDescription", listing.shortDescription, limits.shortDescription);
  check("promotionalText", listing.promotionalText, limits.promotionalText);
  check("description", fullDescription(listing), limits.description);
  check("keywords", keywordField(listing), limits.keywords);
  for (const [field, url] of Object.entries(listing.urls)) {
    if (!url.startsWith("https://")) {
      found.push(`urls.${field} must be an https:// address`);
    }
  }
  for (const item of listing.data) {
    if (item.tracking) {
      found.push(`${item.kind} is marked as tracking; the app does not track`);
    }
  }
  return found;
}
