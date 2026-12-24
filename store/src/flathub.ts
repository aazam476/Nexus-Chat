/** Flathub (and every AppStream catalog on Linux): the app's metainfo file. */
import type { Files } from "./files.ts";
import type { Listing } from "./listing.ts";

/** The desktop app's ID, as electron-builder.yml names it. */
export const desktopAppId = "org.nexuschat.desktop";

function escape(text: string): string {
  return text.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, "&quot;");
}

/** The description: the first two paragraphs as prose, the rest as a list. */
function description(listing: Listing): string {
  const [about = "", more = "", ...features] = listing.description;
  return `  <description>
    <p>${escape(about)}</p>
    <p>${escape(more)}</p>
    <ul>
${features.map((feature) => `      <li>${escape(feature)}</li>`).join("\n")}
    </ul>
  </description>`;
}

/**
 * The metainfo XML: the first two paragraphs as prose, the rest as a list
 * of features. The content rating says users talk to each other freely
 * (OARS "social-chat" intense) and nothing else.
 */
export function flathubMetainfo(listing: Listing, version: string, releasedOn: string): Files {
  const xml = `<?xml version="1.0" encoding="UTF-8"?>
<!-- Generated from store/listing.json by store/src/generate.ts; do not edit. -->
<component type="desktop-application">
  <id>${desktopAppId}</id>
  <metadata_license>CC0-1.0</metadata_license>
  <project_license>${escape(listing.license)}</project_license>
  <name>${escape(listing.name)}</name>
  <summary>${escape(listing.summary)}</summary>
  <developer id="org.nexuschat">
    <name>${escape(listing.developer)}</name>
  </developer>
${description(listing)}
  <launchable type="desktop-id">nexus-chat.desktop</launchable>
  <url type="homepage">${escape(listing.urls.homepage)}</url>
  <url type="bugtracker">${escape(listing.urls.support)}</url>
  <url type="vcs-browser">${escape(listing.urls.source)}</url>
  <categories>
${listing.categories.freedesktop.map((category) => `    <category>${escape(category)}</category>`).join("\n")}
  </categories>
  <keywords>
${listing.keywords.map((keyword) => `    <keyword>${escape(keyword)}</keyword>`).join("\n")}
  </keywords>
  <branding>
    <color type="primary" scheme_preference="light">#3A4BD0</color>
    <color type="primary" scheme_preference="dark">#8E9AFF</color>
  </branding>
  <content_rating type="oars-1.1">
    <content_attribute id="social-chat">intense</content_attribute>
    <content_attribute id="social-audio">intense</content_attribute>
  </content_rating>
  <releases>
    <release version="${escape(version)}" date="${escape(releasedOn)}"/>
  </releases>
</component>
`;
  return new Map([[`generated/flathub/${desktopAppId}.metainfo.xml`, xml]]);
}
