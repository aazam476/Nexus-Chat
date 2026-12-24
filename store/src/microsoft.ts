/** The Microsoft Store: the listing fields Partner Center asks for. */
import type { Files } from "./files.ts";
import type { Listing } from "./listing.ts";

/** Partner Center allows 7 search terms and 20 features of up to 200 characters. */
export const searchTermLimit = 7;

/** The listing fields, under microsoft/. */
export function microsoftListing(listing: Listing): Files {
  const [about = "", more = "", ...features] = listing.description;
  const fields = {
    "en-us": {
      title: listing.name,
      shortDescription: listing.summary,
      description: [about, more].join("\n\n"),
      features: features.slice(0, 20).map((feature) => feature.slice(0, 200)),
      searchTerms: listing.keywords.slice(0, searchTermLimit),
      category: listing.categories.microsoft,
      websiteUrl: listing.urls.homepage,
      supportUrl: listing.urls.support,
      privacyPolicyUrl: listing.urls.privacy,
      copyrightAndTrademark: `© ${listing.developer}`,
    },
  };
  return new Map([["generated/microsoft/listing.json", `${JSON.stringify(fields, null, 2)}\n`]]);
}
