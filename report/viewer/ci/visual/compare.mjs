// SPDX-License-Identifier: Apache-2.0
// Compare two drawings of the page screenshots (docs/visual-goldens.md): the
// base commit's and the head's. A changed, added or removed page fails unless a
// declaration file the change adds names it; a declared page that did not
// change fails too (--nightly: not that one). Writes <out>/index.html with the
// before, after and diff pictures of every changed page.
//
//   node ci/visual/compare.mjs --base DIR --head DIR --out DIR [--nightly] [--since REV] [DECLARATION...]
//
// --since REV: the declarations this checkout adds since REV, committed or not.
import { execFileSync } from "node:child_process";
import { copyFileSync, existsSync, mkdirSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { compareImages } from "../../js-tests/pngPixels.js";
import { CHANNEL_DELTA, MAX_DIFFERING } from "./tolerance.js";

const pages = (dir) => readdirSync(dir).filter((f) => f.endsWith(".png")).map((f) => f.slice(0, -4));

/** The page names a declaration file lists: one per line; blank lines and # comments are not names. */
export const declaredIn = (text) =>
  text.split("\n").map((l) => l.replace(/#.*/u, "").trim()).filter((l) => l !== "");

/** Every page whose drawing differs: "changed", "added" or "removed". */
export function changedPages(base, head) {
  const before = new Set(pages(base)), after = new Set(pages(head));
  // A side that drew nothing is a broken run, never "every page removed".
  if (before.size === 0 || after.size === 0)
    throw new Error(`no drawing in ${before.size === 0 ? base : head}`);
  const changed = new Map();
  for (const key of [...new Set([...before, ...after])].sort()) {
    if (!before.has(key)) changed.set(key, { kind: "added" });
    else if (!after.has(key)) changed.set(key, { kind: "removed" });
    else {
      const x = readFileSync(join(base, `${key}.png`)), y = readFileSync(join(head, `${key}.png`));
      if (x.equals(y)) continue;
      const c = compareImages(x, y, { channelDelta: CHANNEL_DELTA });
      if (!c.sameSize || c.differing > MAX_DIFFERING) changed.set(key, { kind: "changed", diff: c.diff });
    }
  }
  return changed;
}

/** The declaration files a checkout adds since `rev`: in a commit, in the index or untracked. */
export function declarationsSince(rev, cwd = process.cwd()) {
  const git = (at, ...args) => execFileSync("git", args, { cwd: at, encoding: "utf8" }).split("\n").filter((l) => l !== "");
  const root = git(cwd, "rev-parse", "--show-toplevel")[0];
  const path = "report/viewer/ci/visual/changes/*.txt";
  return [...new Set([
    ...git(root, "diff", "--no-renames", "--diff-filter=A", "--name-only", rev, "--", path),
    ...git(root, "ls-files", "--others", "--exclude-standard", "--", path),
  ])].map((f) => join(root, f));
}

export function compare({ base, head, out, declarations = [], nightly = false }) {
  const declared = new Set(declarations.flatMap((f) => declaredIn(readFileSync(f, "utf8"))));
  const changed = changedPages(base, head);
  const undeclared = [...changed.keys()].filter((k) => !declared.has(k));
  const unchanged = nightly ? [] : [...declared].filter((k) => !changed.has(k)).sort();
  mkdirSync(out, { recursive: true });
  const rows = [];
  for (const [key, c] of changed) {
    const cells = [["before", base], ["after", head]].map(([side, dir]) => {
      const from = join(dir, `${key}.png`);
      if (!existsSync(from)) return "<td>(none)</td>";
      copyFileSync(from, join(out, `${key}.${side}.png`));
      return `<td><a href="${key}.${side}.png"><img src="${key}.${side}.png" alt="${side}"></a></td>`;
    });
    if (c.diff !== undefined) writeFileSync(join(out, `${key}.diff.png`), c.diff);
    cells.push(c.diff === undefined ? "<td>(none)</td>" : `<td><a href="${key}.diff.png"><img src="${key}.diff.png" alt="diff"></a></td>`);
    rows.push(`<tr><th>${key}<br>${c.kind}${declared.has(key) ? ", declared" : ", NOT DECLARED"}</th>${cells.join("")}</tr>`);
  }
  writeFileSync(
    join(out, "index.html"),
    `<!doctype html><meta charset="utf-8"><title>Changed pages</title>
<style>body{font-family:system-ui,sans-serif}table{border-collapse:collapse}td,th{border:1px solid #ccc;padding:8px;vertical-align:top;text-align:left}img{width:360px}</style>
<h1>${changed.size} changed page${changed.size === 1 ? "" : "s"}</h1>
${unchanged.length ? `<p>Declared but unchanged: ${unchanged.join(", ").replace(/[<&]/gu, "")}</p>` : ""}
<table><tr><th>Page</th><th>Before</th><th>After</th><th>Difference</th></tr>
${rows.join("\n")}
</table>
`,
  );
  const problems = [
    ...undeclared.map((k) => `${k}: ${changed.get(k).kind} and not declared in ci/visual/changes/`),
    ...unchanged.map((k) => `${k}: declared but it did not change`),
  ];
  return { changed: [...changed.keys()], problems };
}

if (process.argv[1] !== undefined && import.meta.url === pathToFileURL(process.argv[1]).href) {
  const args = process.argv.slice(2), options = { declarations: [] };
  while (args.length > 0) {
    const a = args.shift();
    if (a === "--nightly") options.nightly = true;
    else if (a === "--since") options.declarations.push(...declarationsSince(args.shift()));
    else if (a === "--base" || a === "--head" || a === "--out") options[a.slice(2)] = args.shift();
    else options.declarations.push(a);
  }
  if (!options.base || !options.head || !options.out) {
    console.error("usage: compare.mjs --base DIR --head DIR --out DIR [--nightly] [--since REV] [DECLARATION...]");
    process.exit(2);
  }
  const { changed, problems } = compare(options);
  console.log(`visual compare: ${changed.length} changed page(s); ${join(options.out, "index.html")}`);
  for (const p of problems) console.log(`  ${p}`);
  process.exit(problems.length > 0 ? 1 : 0);
}
