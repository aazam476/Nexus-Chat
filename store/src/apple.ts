/**
 * The App Store (iOS and the Mac App Store share App Store Connect): the
 * listing in fastlane's `deliver` layout, and the App Privacy answers.
 */
import { line, type Files } from "./files.ts";
import { fullDescription, keywordField, type CollectedData, type Listing } from "./listing.ts";

const dataTypes: Record<CollectedData["kind"], { category: string; type: string }> = {
  deviceId: { category: "Identifiers", type: "Device ID" },
};

const purposes: Record<CollectedData["purpose"], string> = {
  appFunctionality: "App Functionality",
};

/** The listing texts, under apple/en-US. */
export function appleListing(listing: Listing): Files {
  const folder = "generated/apple/en-US";
  return new Map([
    [`${folder}/name.txt`, line(listing.name)],
    [`${folder}/subtitle.txt`, line(listing.subtitle)],
    [`${folder}/promotional_text.txt`, line(listing.promotionalText)],
    [`${folder}/description.txt`, line(fullDescription(listing))],
    [`${folder}/keywords.txt`, line(keywordField(listing))],
    [`${folder}/support_url.txt`, line(listing.urls.support)],
    [`${folder}/marketing_url.txt`, line(listing.urls.homepage)],
    [`${folder}/privacy_url.txt`, line(listing.urls.privacy)],
  ]);
}

/** The App Privacy answers ("privacy nutrition label") for App Store Connect. */
export function applePrivacy(listing: Listing): Files {
  const answers = {
    collectsData: listing.data.length > 0,
    dataTypes: listing.data.map((item) => ({
      ...dataTypes[item.kind],
      purposes: [purposes[item.purpose]],
      linkedToUser: item.linkedToUser,
      usedForTracking: item.tracking,
    })),
  };
  return new Map([["generated/privacy/apple-app-privacy.json", `${JSON.stringify(answers, null, 2)}\n`]]);
}
