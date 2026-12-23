// SPDX-License-Identifier: Apache-2.0
// Bundles src/browser.ts as dist/evidence-graph.iife.js, the in-browser
// renderer an emitted page runs (`npm run emitter:iife`).
import { createHash } from "node:crypto";
import {
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";
import { build } from "esbuild";
import {
  builtCommitSha,
  builtIsRelease,
  pinnedCommitSha,
  releaseStated,
} from "./built-commit.mjs";

const tsRoot = join(dirname(fileURLToPath(import.meta.url)), "..");

/** An installed package's version; its exports map hides package.json, so it is read beside dist/. */
function installed(name) {
  const dist = dirname(fileURLToPath(import.meta.resolve(name)));
  return JSON.parse(readFileSync(join(dist, "..", "package.json"), "utf8"))
    .version;
}

/** A trailing comment naming each npm package in the bundle: `/* bundled-packages: a, @b/c *\/`. */
function bundledPackagesComment(metafile) {
  const names = new Set();
  for (const file of Object.keys(metafile.inputs)) {
    const m = /^node_modules\/((?:@[^/]+\/)?[^/]+)\//u.exec(file);
    if (m) names.add(m[1]);
  }
  return `/* bundled-packages: ${[...names].sort().join(", ")} */\n`;
}

/** The text of runtime-style-hashes.txt, from this tree's stylesheets. */
async function runtimeStyleHashes() {
  // Inside ts/ so the bundle's external packages resolve from ts/node_modules.
  mkdirSync(join(tsRoot, "dist"), { recursive: true });
  const dir = mkdtempSync(join(tsRoot, "dist", ".style-hashes-"));
  try {
    const out = join(dir, "core-runtime-styles.mjs");
    await build({
      entryPoints: [join(tsRoot, "src", "core-runtime-styles.ts")],
      bundle: true,
      format: "esm",
      platform: "node",
      packages: "external",
      outfile: out,
      logLevel: "silent",
    });
    return (await import(pathToFileURL(out).href)).runtimeStyleHashesText();
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
}

async function main() {
  // A report page's "Verified by" line names this package and its verifier
  // at the versions in src/viewer-build.ts. Refuse to bundle a page runtime
  // whose stated versions are not the ones being bundled.
  const stated = readFileSync(join(tsRoot, "src", "viewer-build.ts"), "utf8");
  const own = JSON.parse(readFileSync(join(tsRoot, "package.json"), "utf8"));
  for (const [field, actual] of [
    ["viewer", own.name],
    ["viewerVersion", own.version],
    ["verifierVersion", installed("@action-state-group/agent-action-capsule")],
    ["cllVersion", installed("@action-state-group/cll")],
  ]) {
    const found = new RegExp(`\\b${field}: "([^"]*)"`, "u").exec(stated)?.[1];
    if (found !== actual)
      throw new Error(
        `src/viewer-build.ts states ${field} ${JSON.stringify(found)}, but this build bundles ${JSON.stringify(actual)}`,
      );
  }

  // The "Verified by" line names the exact commit this build was made from,
  // never a release flag. Only this build step can state it: tsc's ESM
  // output (dist/) has no step like this one, so it reads VIEWER_BUILD.commit
  // as not stated.
  const pin = process.env.CAPSULE_VIEWER_PIN_COMMIT;
  const commitSha =
    pin === undefined ? builtCommitSha(tsRoot) : pinnedCommitSha(pin);
  // The version is package.json's; whether this build is that release, or has
  // changes after it, is stated by the release flow (CAPSULE_VIEWER_RELEASE, the
  // company tag comes after the refresh) or, for builds already published, by the
  // release tag ts/v<version>.
  const releaseFlag = releaseStated(
    process.env.CAPSULE_VIEWER_RELEASE,
    own.version,
  );
  const unreleased =
    releaseFlag === "" && !builtIsRelease(tsRoot, commitSha, own.version);

  // Minified: the page carries this runtime in every report, and an
  // unminified one was 2.6 MB of each page (#1284). The bundled package names
  // are listed in a trailing comment, since minifying drops esbuild's
  // "// node_modules/<package>/" markers, which go/pageruntime's test reads to
  // check that every bundled package has a licence notice.
  const page = await build({
    entryPoints: ["src/browser.ts"],
    bundle: true,
    format: "iife",
    globalName: "EvidenceGraph",
    minify: true,
    metafile: true,
    write: false,
    define: {
      __CAPSULE_VIEWER_COMMIT__: JSON.stringify(commitSha),
      __CAPSULE_VIEWER_UNRELEASED__: JSON.stringify(unreleased),
    },
    footer: {
      js: "globalThis.renderEvidenceGraph = EvidenceGraph.renderEvidenceGraph;",
    },
    outfile: "dist/evidence-graph.iife.js",
  });
  // esbuild made dist/ itself when it wrote the file; this write does not.
  mkdirSync(join(tsRoot, "dist"), { recursive: true });
  writeFileSync(
    join(tsRoot, "dist", "evidence-graph.iife.js"),
    `${page.outputFiles[0].text}${bundledPackagesComment(page.metafile)}`,
  );

  // The CSP hash list of the stylesheets this runtime inserts, beside it.
  // go/emitter embeds the committed copy, and only a refresh commits it with
  // the runtime, so the Go emitter's CSP always matches the committed runtime
  // (capsule-viewer#946).
  writeFileSync(
    join(tsRoot, "dist", "runtime-style-hashes.txt"),
    await runtimeStyleHashes(),
  );

  // The History view alone (docs/design/history-view.md section 7): a page
  // that only draws a History embeds this, with no verifier in it.
  await build({
    entryPoints: ["src/history-view.ts"],
    bundle: true,
    format: "iife",
    globalName: "HistoryView",
    outfile: "dist/history-view.iife.js",
  });
  const iife = readFileSync(join(tsRoot, "dist", "history-view.iife.js"));
  writeFileSync(
    join(tsRoot, "dist", "history-view.iife.js.sha256"),
    `${createHash("sha256").update(iife).digest("hex")}  history-view.iife.js\n`,
  );
}

await main();
