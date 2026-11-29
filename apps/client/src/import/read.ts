/**
 * Reads whatever the user picked: a Slack ZIP, a Mattermost JSONL (or ZIP
 * holding one), or one or more Element room exports, and finds out which it
 * is from the contents, not the file name.
 */
import { strFromU8, unzipSync } from "fflate";

import { readMatrix, isMatrixExport } from "./matrix";
import { isMattermostExport, readMattermost } from "./mattermost";
import { ImportError, importLimits, parseJson, type ImportedWorkspace } from "./model";
import { isSlackExport, readSlack } from "./slack";

/** A file the user picked. */
export interface PickedFile {
  name: string;
  bytes: Uint8Array;
}

const zipMagic = [0x50, 0x4b, 0x03, 0x04];

function isZip(bytes: Uint8Array): boolean {
  return zipMagic.every((byte, index) => bytes[index] === byte);
}

/** The text files in a ZIP, by path, refusing one that unpacks too large. */
function unzip(bytes: Uint8Array): Map<string, string> {
  let total = 0;
  let entries: Record<string, Uint8Array>;
  try {
    entries = unzipSync(bytes, {
      filter: (file) => {
        total += file.originalSize;
        return (file.name.endsWith(".json") || file.name.endsWith(".jsonl")) && total <= importLimits.bytes;
      },
    });
  } catch {
    throw new ImportError("invalid");
  }
  if (total > importLimits.bytes) {
    throw new ImportError("too_large");
  }
  return new Map(Object.entries(entries).map(([path, content]) => [path, strFromU8(content)]));
}

/** A name for the server, from the file's name. */
const baseName = (name: string): string => name.replace(/\.[^.]*$/, "").trim() || "Import";

/** Reads the picked files into one workspace. */
export function readExport(files: PickedFile[]): ImportedWorkspace {
  const first = files[0];
  if (first === undefined) {
    throw new ImportError("empty");
  }
  if (files.reduce((total, file) => total + file.bytes.length, 0) > importLimits.bytes) {
    throw new ImportError("too_large");
  }
  if (files.length === 1 && isZip(first.bytes)) {
    return readZip(unzip(first.bytes), baseName(first.name));
  }
  const texts = files.map((file) => strFromU8(file.bytes));
  if (texts.length === 1 && isMattermostExport(texts[0] ?? "")) {
    return readMattermost(texts[0] ?? "", baseName(first.name));
  }
  const rooms = texts.map(parseJson);
  if (rooms.every(isMatrixExport)) {
    return readMatrix(rooms);
  }
  throw new ImportError("unrecognized");
}

function readZip(files: Map<string, string>, name: string): ImportedWorkspace {
  if (isSlackExport(files)) {
    return readSlack(files, name);
  }
  const jsonl = [...files.entries()].find(([path]) => path.endsWith(".jsonl"));
  if (jsonl !== undefined && isMattermostExport(jsonl[1])) {
    return readMattermost(jsonl[1], name);
  }
  throw new ImportError("unrecognized");
}
