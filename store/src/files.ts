/** Generated files: each path under store/generated (or store/ itself) and its text. */
export type Files = Map<string, string>;

/** Text ending in exactly one newline, as the stores' upload tools expect. */
export function line(text: string): string {
  return `${text.trimEnd()}\n`;
}
