// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// A monthly outcome report with calibration claims draws its own layout
// through contract-report/v1, the human checks in their own section
// (capsule-viewer#1417).
import { expect, it } from "vitest";
import { sha256Hex } from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { calibrationBundle, SUMMARY } from "./helpers/calibration-bundle.js";

type Obj = Record<string, unknown>;

const paired = (ref: string): string =>
  `${ref.slice(0, ref.lastIndexOf("@"))}-calibration@1`;
const optIn = (source: Obj): void => {
  (source.extensions as Obj)["contract-report/v1"] = {};
};

async function draw(
  bundle: Obj,
  wording?: { pack: string; sha256: string },
): Promise<HTMLElement> {
  const root = document.createElement("main");
  await renderEvidenceGraph(
    bundle,
    root,
    undefined,
    wording === undefined ? {} : { wording },
  );
  return root;
}

const lineCounts = (root: HTMLElement): string[] =>
  [
    ...root.querySelectorAll<HTMLElement>(
      '[data-rows="report-lines"] [data-line]',
    ),
  ].map((line) => `${line.dataset.line}: ${line.textContent}`);

it("paired calibration claims keep the lines card, drawn once in the human checks and in no row count", async () => {
  const older = await draw(await calibrationBundle(SUMMARY, undefined, paired));
  const root = await draw(
    await calibrationBundle(SUMMARY, undefined, paired, optIn),
  );
  expect(root.querySelector('[data-notice="card-unfit"]')).toBeNull();
  expect(root.querySelector('[data-page="outcome-report"]')).not.toBeNull();
  const sections = root.querySelectorAll('[data-section="human-checks"]');
  expect(sections.length).toBe(1);
  expect(
    sections[0]!.querySelector('table[data-calibration="read"]'),
  ).not.toBeNull();
  expect(lineCounts(root).length).toBeGreaterThan(0);
  expect(lineCounts(root)).toEqual(lineCounts(older));
});

it("the pack's row words still apply beside paired calibration claims", async () => {
  const pack = JSON.stringify({
    wording_pack_version: "aac.wording-pack/v0",
    id: "test/pack@1",
    locale: "en",
    entries: {
      "row.policy_compliance.confirmed_before_acting.label": "ROW-1417",
    },
  });
  const root = await draw(
    await calibrationBundle(SUMMARY, undefined, paired, optIn),
    { pack, sha256: await sha256Hex(new TextEncoder().encode(pack)) },
  );
  expect(root.textContent).toContain("ROW-1417");
});

it("a calibration claim of another contract still draws the generic Result page", async () => {
  const root = await draw(
    await calibrationBundle(
      SUMMARY,
      undefined,
      () => "other-calibration@1",
      optIn,
    ),
  );
  expect(root.querySelector('[data-notice="card-unfit"]')).not.toBeNull();
  expect(root.querySelector('[data-page="result"]')).not.toBeNull();
});

it("a calibration claim the library fails is never drawn as read, even when it cites a valid summary", async () => {
  const root = await draw(
    await calibrationBundle(SUMMARY, undefined, paired, (source) => {
      optIn(source);
      const doc = (
        ((source.disclosures as Obj).result as Obj).agent_input as Obj
      ).claims as Obj[];
      const claim = doc.find((c) => c.type === "calibration")!;
      // A cited record this bundle does not carry fails the claim.
      (claim.evidence as Obj[]).push({
        digest_alg: "SHA-256",
        digest: "f".repeat(64),
      });
    }),
  );
  const section = root.querySelector('[data-section="human-checks"]')!;
  expect(section.querySelector('table[data-calibration="read"]')).toBeNull();
  expect(section.querySelector('[data-calibration="unread"]')).not.toBeNull();
});
