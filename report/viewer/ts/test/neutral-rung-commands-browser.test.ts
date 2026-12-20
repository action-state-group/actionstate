// SPDX-License-Identifier: Apache-2.0
// The core names no host's command on a rung row (capsule-viewer#1218, #532):
// no default contract-report pack says capsulectl, a row with no command draws
// none on either ladder builder, and a host's wording pack still supplies one.
// In a browser at phone and desktop width.
import { createHash } from "node:crypto";
import {
  existsSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { pathToFileURL } from "node:url";
import { build } from "esbuild";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import {
  DEFAULT_PACKS,
  wordingProblems,
} from "../src/contract-report-wording.js";
import { emitEvidenceGraphHtml } from "../src/emitter.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

const executablePath = [
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/google-chrome-stable",
  "/usr/bin/chromium",
  "/usr/bin/chromium-browser",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

const NONE = [5, 10, 11];
const NOTE =
  "ENVELOPE is this record's signature, decoded from hex. Make PEM from this record's key_id. The command checks the signature only: it does not tell you the envelope belongs to this record. The capsule_id it prints must equal the one row 1 recomputes; if they differ, the check fails.";
const THREE_HOST = "example-host check-3 \\\n  --capsule capsule.json";
const HOST_PACK = JSON.stringify({
  wording_pack_version: "aac.wording-pack/v0",
  id: "test/host-commands@1",
  locale: "en",
  entries: {
    ...Object.fromEntries(
      NONE.map((n) => [`record.rung.${n}.check`, `example-host check-${n}`]),
    ),
    "record.rung.3.check": THREE_HOST,
  },
});
const HOST = {
  pack: HOST_PACK,
  sha256: createHash("sha256").update(HOST_PACK).digest("hex"),
};

const bundle = JSON.parse(
  readFileSync(
    resolve(process.cwd(), "test", "testdata", "week-bundle.json"),
    "utf8",
  ),
) as unknown;

it("no entry of a default contract-report pack names capsulectl", () => {
  for (const [grouping, pack] of Object.entries(DEFAULT_PACKS))
    for (const [key, text] of Object.entries(pack.entries))
      expect(text, `${grouping} ${key}`).not.toMatch(/capsulectl/iu);
});

it("a host's rung command takes no placeholder", () => {
  const pack = {
    id: "test/host@1",
    locale: "en",
    entries: { "record.rung.5.check": "example-host verify {path}" },
  };
  expect(wordingProblems(pack, DEFAULT_PACKS.generic)).toEqual([
    "test/host@1: record.rung.5.check is a command: it takes no placeholder",
  ]);
});

// Both builders on one page: the page's own Technical details ladder, and the
// ladder table of one record's page.
const ENTRY = `
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "./browser.js";
import { contractReportWords } from "./contract-report-wording.js";
import { renderRecordPage, RECORD_PAGE_CSS } from "./record-page.js";
export async function draw(bundle, root, wording) {
  await renderEvidenceGraph(bundle, root, undefined, wording ? { wording } : {});
  const context = await buildVerifiedBundleContext(bundle);
  const capsuleId = context.recordIndex.keys().next().value;
  const style = document.createElement("style");
  style.textContent = RECORD_PAGE_CSS;
  const table = renderRecordPage(
    { context, capsuleId, stamps: [], result: undefined, voice: "shared" },
    await contractReportWords("generic", wording),
  );
  table.id = "one-record";
  document.body.append(style, table);
  document.body.dataset.drawn = "";
}
`;

const READ = `(() => {
  document.querySelectorAll("details").forEach((d) => (d.open = true));
  const seen = (e) => e && e.getClientRects().length ? e.innerText : null;
  const of = (rows, cell) => Object.fromEntries([...document.querySelectorAll(rows)].map((r) => [r.dataset.rung, seen(r.querySelector(cell))]));
  return {
    details: of("[data-technical-details] li[data-rung]", "[data-rung-check]"),
    table: of("#one-record tr[data-rung]", ".l3-cmd"),
    note: seen(document.querySelector("[data-technical-details] [data-rung-check-note]")),
    overflow: document.documentElement.scrollWidth - document.documentElement.clientWidth,
  };
})()`;

type Read = {
  details: Record<string, string | null>;
  table: Record<string, string | null>;
  note: string | null;
  overflow: number;
};

describe.skipIf(executablePath === undefined)(
  "rung commands on a plain bundle page, in a browser (#1218)",
  () => {
    let browser: Browser;
    let directory: string;

    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-1218-"));
      const built = await build({
        stdin: {
          contents: ENTRY,
          resolveDir: resolve(process.cwd(), "src"),
          loader: "js",
        },
        bundle: true,
        format: "iife",
        globalName: "Rungs",
        write: false,
      });
      for (const [name, wording] of [
        ["bare", undefined],
        ["host", HOST],
      ] as const)
        writeFileSync(
          join(directory, `${name}.html`),
          emitEvidenceGraphHtml(bundle, built.outputFiles[0]!.text, {
            bootstrap: `Rungs.draw(window.__BUNDLE__, document.getElementById("app"), ${JSON.stringify(wording ?? null)} ?? undefined);`,
          }),
        );
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
    });

    afterAll(async () => {
      await browser?.close();
      if (directory !== undefined)
        rmSync(directory, { recursive: true, force: true });
    });

    const read = async (name: string, width: number): Promise<Read> => {
      const page = await browser.newPage({
        viewport: { width, height: 900 },
      });
      try {
        await page.goto(pathToFileURL(join(directory, `${name}.html`)).href);
        await page.waitForSelector("body[data-drawn]", { state: "attached" });
        return (await page.evaluate(READ)) as Read;
      } finally {
        await page.close();
      }
    };

    for (const width of [393, 1280]) {
      it(`with no host pack rows 5, 10 and 11 give no command at ${width} px`, async () => {
        const seen = await read("bare", width);
        for (const n of NONE) {
          expect(seen.details, `rung ${n}`).toHaveProperty(`${n}`, null);
          expect(seen.table[`${n}`] ?? "", `rung ${n}`).toBe("");
        }
        // Row 3's command comes with what it does not check (Sherlock2's words).
        const three = "agent-action-capsule verify --transparent ENVELOPE";
        expect(seen.details["3"]).toBe(`${three} --issuer-key PEM`);
        expect(seen.table["3"]).toContain(`${three} --issuer-key PEM`);
        expect(seen.table["3"]).toContain(NOTE);
        expect(seen.note).toBe(NOTE);
        // The rows the neutral reference CLI covers still name it.
        expect(seen.details["1"]).toContain("agent-action-capsule verify");
        expect(seen.table["1"]).toContain("agent-action-capsule verify");
        expect(seen.overflow).toBeLessThanOrEqual(0);
      });

      it(`a host pack's commands are shown at ${width} px`, async () => {
        const seen = await read("host", width);
        for (const n of NONE) {
          expect(seen.details[`${n}`]).toBe(`example-host check-${n}`);
          expect(seen.table[`${n}`]).toBe(`example-host check-${n}`);
        }
        expect(seen.details["3"]).toBe(THREE_HOST);
        // The table cell collapses the continuation's indent, which a shell ignores.
        expect(seen.table["3"]).toBe(THREE_HOST.replace("\n  ", "\n"));
        expect(seen.note).toBeNull();
      });
    }
  },
);
