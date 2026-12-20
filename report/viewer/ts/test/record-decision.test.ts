// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// capsule-viewer#1322: a producer's wording pack describes a record's
// disclosed output. The record page shows the members the pack names as
// labelled lines, each label marked as the producer's, never as checked; a
// member it does not name is drawn raw and marked; the page never guesses.
// The record is the fictitious claim C-1042 of capsule-examples otel/DEMO.md.

import { createHash } from "node:crypto";
import { expect, it } from "vitest";
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import { contractReportWords } from "../src/contract-report-wording.js";
import { renderEvidenceGraph } from "../src/browser.js";
import { fillForNoScript } from "../src/report-levels.js";
import { renderRecordPage } from "../src/record-page.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

const DECISION = {
  claim_id: "C-1042",
  decision: "approved",
  payout: "1250.00",
  reason: "within policy limit",
  reviewers: ["rule engine", "second check"],
  policy_id: "P-77",
};

async function page(
  entries: Record<string, string> | undefined,
  output: unknown = DECISION,
  timesWithheld = false,
): Promise<HTMLElement> {
  const { bundle } = await sealEvidenceBundle({
    root: "dec",
    records: [{ capsule_id: "dec", action_type: "decide" }],
    disclosures: {
      dec: { agent_input: { claim_id: "C-1042" }, agent_output: output },
    },
  } as Obj);
  const context = await buildVerifiedBundleContext(bundle);
  const wording =
    entries === undefined
      ? undefined
      : (() => {
          const pack = JSON.stringify({
            wording_pack_version: "aac.wording-pack/v0",
            id: "test/decision@1",
            locale: "en",
            entries: { "layout.grouping": "generic", ...entries },
          });
          return {
            pack,
            sha256: createHash("sha256").update(pack).digest("hex"),
          };
        })();
  const words = await contractReportWords("generic", wording);
  const capsuleId = [...context.recordIndex.keys()][0]!;
  const root = document.createElement("main");
  root.append(
    renderRecordPage(
      {
        context,
        capsuleId,
        stamps: [],
        result: undefined,
        voice: "shared",
        timesWithheld,
      },
      words,
    ),
  );
  return root;
}

const PACK = {
  "record.payload.decision.label": "Outcome",
  "record.payload.reason.label": "Why",
  "record.payload.payout.label": "Payout (USD)",
  "record.payload.payout.format": "amount",
  "record.payload.reviewers.label": "Checked by",
  "record.payload.reviewers.format": "list",
};

const lines = (root: HTMLElement) =>
  [...root.querySelectorAll<HTMLElement>('[data-l3="decision"] dl > dt')].map(
    (dt) => ({
      label: dt.textContent,
      producer: dt.querySelector('i[data-source="producer"]') !== null,
      value: (dt.nextElementSibling as HTMLElement).textContent,
      raw: dt.nextElementSibling!.querySelector('[data-tag="raw"]') !== null,
    }),
  );

it("shows the members the pack names as labelled lines, marked as the producer's words", async () => {
  const root = await page(PACK);
  const shown = lines(root);
  const by = (label: string) => shown.find((l) => l.label === label)!;
  expect(by("Outcome")).toMatchObject({ producer: true, raw: false });
  expect(by("Outcome").value).toBe("approved");
  expect(by("Why").value).toBe("within policy limit");
  // An amount keeps its sealed decimal text: never parsed or rounded.
  expect(by("Payout (USD)").value).toBe("1250.00");
  expect(by("Checked by").value).toBe("rule engine, second check");
  expect(root.querySelector('[data-l3="decision"]')!.textContent).toContain(
    "did not check",
  );
});

it("draws a member the pack does not name raw, marked as not described by the producer; never a guessed label", async () => {
  const shown = lines(await page(PACK));
  for (const key of ["claim_id", "policy_id"]) {
    const line = shown.find((l) => l.label === key)!;
    expect(line.producer).toBe(false);
    expect(line.raw).toBe(true);
  }
  expect(shown.find((l) => l.label === "claim_id")!.value).toContain("C-1042");
  expect(shown.filter((l) => l.raw)).toHaveLength(2);
});

it("keeps the full payload one click away", async () => {
  const root = await page(PACK);
  const full = root.querySelector('[data-l3="decision"] details pre')!;
  expect(JSON.parse(full.textContent!)).toEqual(DECISION);
});

it("draws nothing new when no pack names a member of the payload", async () => {
  expect(
    (await page(undefined)).querySelector('[data-l3="decision"]'),
  ).toBeNull();
  expect(
    (await page({ "record.payload.unrelated.label": "X" })).querySelector(
      '[data-l3="decision"]',
    ),
  ).toBeNull();
});

it("leaves the integrity ladder unchanged beside the decision lines", async () => {
  const withPack = await page(PACK);
  const without = await page(undefined);
  const rungs = (r: HTMLElement) =>
    [...r.querySelectorAll<HTMLElement>("tr[data-rung]")].map(
      (tr) => `${tr.dataset.rung}:${tr.dataset.rungStatus}`,
    );
  expect(rungs(withPack)).toEqual(rungs(without));
  expect(rungs(withPack).length).toBeGreaterThan(0);
});

it("a payload that is not an object draws no decision lines", async () => {
  expect(
    (await page(PACK, "approved")).querySelector('[data-l3="decision"]'),
  ).toBeNull();
});

it("a pack that rewords the lines saying the labels are the producer's own and unchecked is refused, so no label is drawn as verified", async () => {
  for (const key of [
    "record.decision.title",
    "record.decision.raw",
    "record.decision.producer",
    "record.decision.full",
  ]) {
    const root = await page({ ...PACK, [key]: "Verified" });
    expect(root.querySelector('[data-l3="decision"]'), key).toBeNull();
    expect(root.textContent, key).not.toContain("Verified");
  }
});

it("draws a member the pack does not name as sealed, whatever format the pack gives it", async () => {
  const shown = lines(
    await page({
      "record.payload.decision.label": "Outcome",
      "record.payload.reviewers.format": "list",
    }),
  );
  const reviewers = shown.find((l) => l.label === "reviewers")!;
  expect(reviewers.raw).toBe(true);
  expect(reviewers.value).toContain('["rule engine","second check"]');
});

it("draws labels and values as text, never as markup", async () => {
  const root = await page(
    { "record.payload.decision.label": "<img src=x onerror=1>" },
    { decision: "<b>approved</b>" },
  );
  expect(
    root.querySelector('[data-l3="decision"] img, [data-l3="decision"] b'),
  ).toBeNull();
  expect(root.querySelector('[data-l3="decision"]')!.textContent).toContain(
    "<b>approved</b>",
  );
});

it("a shared copy leaves a record's own times out of the lines and the full payload", async () => {
  const output = { ...DECISION, committed_at: "2026-12-12T10:00:00Z" };
  const kept = await page(PACK, output);
  expect(kept.querySelector('[data-l3="decision"]')!.textContent).toContain(
    "2026-12-12T10:00:00Z",
  );
  const withheld = await page(PACK, output, true);
  const card = withheld.querySelector('[data-l3="decision"]')!;
  expect(card.textContent).not.toContain("2026-12-12T10:00:00Z");
  // The fold no longer claims to be exactly what was sealed.
  expect(card.querySelector("summary")!.textContent).toBe(
    "The full payload, with this copy's record times left out",
  );
  expect(kept.querySelector('[data-l3="decision"] summary')!.textContent).toBe(
    "The full payload, as sealed",
  );
});

it("the record page holds the full payload in its fold; a page whose record body already shows it draws no second copy", async () => {
  const marked = { ...DECISION, reason: "the one payload marker" };
  const copies = (root: HTMLElement) =>
    [...root.querySelectorAll("pre")].filter((p) =>
      p.textContent!.includes("the one payload marker"),
    );
  // The standalone record page: the fold is its only full view.
  const alone = await page(PACK, marked);
  expect(copies(alone)).toHaveLength(1);
  expect(copies(alone)[0]!.closest(".l3-full")).not.toBeNull();
  // The report page: the record body shows agent_output in full, once.
  const { bundle } = await sealEvidenceBundle({
    root: "dec",
    records: [{ capsule_id: "dec", action_type: "decide" }],
    disclosures: {
      dec: { agent_input: { claim_id: "C-1042" }, agent_output: marked },
    },
  } as Obj);
  const pack = JSON.stringify({
    wording_pack_version: "aac.wording-pack/v0",
    id: "test/decision@1",
    locale: "en",
    entries: { "layout.grouping": "generic", ...PACK },
  });
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root, undefined, {
    depth: "L2",
    wording: { pack, sha256: createHash("sha256").update(pack).digest("hex") },
  });
  // Records are built as they are opened; the static page builds them all.
  fillForNoScript(root);
  expect(root.querySelector('[data-l3="decision"]')).not.toBeNull();
  expect(copies(root)).toHaveLength(1);
  expect(copies(root)[0]!.closest(".l3-full")).toBeNull();
});

it("a report page whose record body draws only a conversation keeps the card's full-payload fold", async () => {
  const chat = {
    ...DECISION,
    agent_interaction: { messages: [{ role: "user", content: "hello" }] },
  };
  const { bundle } = await sealEvidenceBundle({
    root: "dec",
    records: [{ capsule_id: "dec", action_type: "decide" }],
    disclosures: {
      dec: { agent_input: { claim_id: "C-1042" }, agent_output: chat },
    },
  } as Obj);
  const pack = JSON.stringify({
    wording_pack_version: "aac.wording-pack/v0",
    id: "test/decision@1",
    locale: "en",
    entries: { "layout.grouping": "generic", ...PACK },
  });
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root, undefined, {
    depth: "L2",
    wording: { pack, sha256: createHash("sha256").update(pack).digest("hex") },
  });
  fillForNoScript(root);
  expect(root.querySelector('[data-l3="decision"] .l3-full')).not.toBeNull();
});
