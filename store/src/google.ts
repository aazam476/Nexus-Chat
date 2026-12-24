/** Google Play: the listing in fastlane's `supply` layout, and the Data safety answers. */
import { line, type Files } from "./files.ts";
import { fullDescription, type CollectedData, type Listing } from "./listing.ts";

const dataTypes: Record<CollectedData["kind"], { category: string; type: string }> = {
  deviceId: { category: "Device or other IDs", type: "Device or other IDs" },
};

const purposes: Record<CollectedData["purpose"], string> = {
  appFunctionality: "App functionality",
};

/** The listing texts, under google/en-US. */
export function googleListing(listing: Listing): Files {
  const folder = "generated/google/en-US";
  return new Map([
    [`${folder}/title.txt`, line(listing.name)],
    [`${folder}/short_description.txt`, line(listing.shortDescription)],
    [`${folder}/full_description.txt`, line(fullDescription(listing))],
  ]);
}

/** The Data safety answers for the Play Console. */
export function googleDataSafety(listing: Listing): Files {
  const answers = {
    collectsOrSharesData: listing.data.length > 0,
    encryptedInTransit: true,
    usersCanRequestDeletion: listing.data.every((item) => item.deletable),
    dataTypes: listing.data.map((item) => ({
      ...dataTypes[item.kind],
      collected: true,
      shared: false,
      processedEphemerally: false,
      required: !item.optional,
      purposes: [purposes[item.purpose]],
    })),
  };
  return new Map([["generated/privacy/google-data-safety.json", `${JSON.stringify(answers, null, 2)}\n`]]);
}
