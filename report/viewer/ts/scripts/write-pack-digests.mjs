// SPDX-License-Identifier: BSD-3-Clause
// Rewrites DEFAULT_PACK_SHA256 in src/contract-report-wording.ts from the
// bytes of the default wording packs, the digests contract-report.test.ts and
// generic-report.test.ts check. Run by scripts/regen-goldens.sh before any
// build or golden writer that reads the digests. The table is replaced whole,
// so a rebase conflict inside it needs no hand edit: leave the markers, run
// this. A conflict marker anywhere else in the file is the author's to
// resolve, and fails here. Prints "changed" or "unchanged"; exits 1 when the
// table is not where it expects.
import { createHash } from "node:crypto";
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";

const root = resolve(import.meta.dirname, "..");
const FILES = {
  lines: "contract-report-outcomes.en.json",
  groups: "contract-report-eu-ai-act.en.json",
  generic: "contract-report-generic.en.json",
};

const target = resolve(root, "src", "contract-report-wording.ts");
const before = readFileSync(target, "utf8");
const table =
  /(export const DEFAULT_PACK_SHA256:[\s\S]*?Object\.freeze\(\{\n)([\s\S]*?)(\n\}\);)/u.exec(
    before,
  );
if (table === null) {
  console.error("write-pack-digests: DEFAULT_PACK_SHA256 not found");
  process.exit(1);
}
const rows = Object.entries(FILES)
  .map(([grouping, file]) => {
    const bytes = readFileSync(resolve(root, "src", "wording", file));
    return `  ${grouping}: "${createHash("sha256").update(bytes).digest("hex")}",`;
  })
  .join("\n");
const after = before.replace(table[0], `${table[1]}${rows}${table[3]}`);
if (/^(?:<{7}|={7}|>{7})/mu.test(after)) {
  console.error(
    "write-pack-digests: a conflict marker outside DEFAULT_PACK_SHA256; resolve it first",
  );
  process.exit(1);
}
if (after === before) {
  console.log("unchanged");
} else {
  writeFileSync(target, after);
  console.log("changed");
}
