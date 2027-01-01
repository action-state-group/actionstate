// The notes a wording pack keeps about itself (the keys _comment and muse_commit), which no page shows.
// scripts/downstream-wording-check.sh skips exactly these keys in the three packs these tests draw.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const here = dirname(fileURLToPath(import.meta.url));

export function wordingNotes(pack: string): string[] {
  const notes: string[] = [];
  JSON.parse(
    readFileSync(join(here, `../../src/wording/${pack}.en.json`), "utf8"),
    (key, value: unknown) => {
      if (
        (key === "_comment" || key === "muse_commit") &&
        typeof value === "string"
      )
        notes.push(value);
      return value;
    },
  );
  return notes;
}
