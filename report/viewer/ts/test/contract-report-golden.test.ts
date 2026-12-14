// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// Golden pages for the outcome and EU AI Act report cards and the generic
// Result page, each under the core strip (core-strip.ts) that opens L0. Each
// case is a sealed fixture rendered twice: as a reader first sees it (every toggle
// closed) and with every toggle opened, every lazily built body built. The
// card's markup must equal the committed golden byte for byte, so a change
// to the cards' code or to their default wording packs shows up here as a
// diff of exactly what a reader would see.
//
// UPDATE_GOLDENS=1 npx vitest run test/contract-report-golden.test.ts
// rewrites the goldens for an intended change; review the diff before
// committing it.

import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import {
  CASES,
  audiencePack,
  inlinePack,
  sealed,
} from "./helpers/contract-report-cases.js";
import { unmarkHtml } from "./helpers/unmark-html.js";
import { FIXED_TRUST } from "./helpers/contract-report-page-vectors.js";

const GOLDENS = resolve(process.cwd(), "test", "goldens", "contract-report");

/** Open every toggle, again and again, until none is left closed (a body can hold toggles of its own). */
function openAll(root: HTMLElement): void {
  for (;;) {
    const closed = [
      ...root.querySelectorAll<HTMLDetailsElement>("details"),
    ].filter((d) => !d.open);
    if (closed.length === 0) return;
    for (const details of closed) {
      details.open = true;
      details.dispatchEvent(new Event("toggle"));
    }
  }
}

function check(name: string, html: string): void {
  const path = resolve(GOLDENS, `${name}.html`);
  if (process.env.UPDATE_GOLDENS === "1") {
    mkdirSync(GOLDENS, { recursive: true });
    writeFileSync(path, `${html}\n`);
    return;
  }
  expect(`${html}\n` === readFileSync(path, "utf8"), `${name}.html`).toBe(true);
}

for (const c of CASES)
  it(`golden: ${c.name}, closed and fully open`, async () => {
    const root = document.createElement("main");
    await renderEvidenceGraph(await sealed(c), root, undefined, {
      // A fixed copy and check time: the goldens are the same on every machine (D1).
      trust: FIXED_TRUST,
      ...(c.audience !== undefined
        ? { wording: audiencePack(c.audience) }
        : c.layer !== undefined
          ? { wording: inlinePack(c.layer) }
          : {}),
    });
    expect(root.querySelector('[data-verify="incomplete"]')).not.toBeNull();
    // an audience pack the page refused would leave the default words in the golden
    expect(root.querySelector('[data-wording="refused"]')).toBeNull();
    // The core strip, then the card in its three host regions (L0, L1, L2):
    // the verification section in L2 is the core's, and no change to the
    // cards' code or words reaches it. The strip is the first node of its
    // region, which follows the banner (#1282).
    const strip = root.querySelector<HTMLElement>("[data-core-strip]")!;
    expect(root.querySelector('[data-region="L0-strip"]')!.firstChild).toBe(
      strip,
    );
    // The card's source marks (#533) are annotations: the golden is the page without them.
    const card = (): string =>
      unmarkHtml(
        [
          strip,
          ...root.querySelectorAll<HTMLElement>(`[data-page="${c.page}"]`),
        ]
          .map((region) => region.outerHTML)
          .join("\n"),
      );
    check(`${c.name}.closed`, card());
    openAll(root);
    check(`${c.name}.open`, card());
  });

// A conversation whose transcript is absent while the reports name its case
// record (`renderChat`'s `chat.absent`): the note says the report ties no
// conversation to the case and points to the case record under Proofs, so
// Proofs must list that record (#962). In the Outcomes golden no claim cites a case
// record, so every conversation is in this state.
it("the Outcomes golden: each absent conversation's note points to a case record Proofs lists, once in its spot check and once in its fold", () => {
  const ABSENT =
    "This report has no transcript for this conversation. Its conversation record is listed under Proofs.";
  const page = document.createElement("div");
  page.innerHTML = readFileSync(resolve(GOLDENS, "outcome.open.html"), "utf8");
  type Obj = Record<string, unknown>;
  const source = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "outcome-report-bundle.json"),
      "utf8",
    ),
  ) as { disclosures: Record<string, { agent_input?: Obj }> };
  const claims = source.disclosures.result!.agent_input!.claims as {
    id: string;
    evidence: { digest: string }[];
  }[];
  /** The one case record every report of conversation `id` names. */
  const caseRecord = (id: string): string => {
    const named = new Set(
      claims
        .filter((c) => c.id.startsWith(`${id}::`))
        .map(
          (c) =>
            source.disclosures[c.evidence[0]!.digest]?.agent_input
              ?.source_capsule_id,
        ),
    );
    expect(named.size, id).toBe(1);
    return [...named][0] as string;
  };
  const count = (el: Element | null): number =>
    [...(el?.querySelectorAll("p.absent") ?? [])].filter(
      (p) => p.textContent === ABSENT,
    ).length;
  const articles = [
    ...page.querySelectorAll<HTMLElement>("details[data-conversation]"),
  ];
  expect(articles.length).toBeGreaterThan(0);
  for (const article of articles) {
    const id = article.dataset.conversation!;
    expect(
      article.querySelectorAll('[data-transcript="absent"]').length,
      id,
    ).toBe(2);
    expect(
      count(article.querySelector('[data-section="spot-check"]')),
      id,
    ).toBe(1);
    expect(
      count(article.querySelector('[data-section="conversation"]')),
      id,
    ).toBe(1);
    expect(count(article), id).toBe(2);
    // Proofs (L2) lists this conversation's case record.
    const proofs = page.querySelector(`[data-proofs-for="${id}"]`);
    const row = [...(proofs?.querySelectorAll("dt") ?? [])].find(
      (dt) => dt.textContent === "Conversation record",
    );
    // The record the reports name for this case, read from the fixture, not
    // from the page: the id renderChat is given (sourceCapsuleId).
    expect(row?.nextElementSibling?.textContent, id).toBe(caseRecord(id));
  }
  // The old words are gone.
  expect(page.textContent).not.toContain("which this report does not disclose");
});

// The Proofs per-case table's probability head names what the number is
// (#1247): a bare "P" above "0.90" told a reader nothing, least of all where
// the row stacks at phone width and the head is the only label beside it.
it("the Outcomes golden: the Proofs table's probability head says what P is, not a bare P", () => {
  const page = document.createElement("div");
  page.innerHTML = readFileSync(resolve(GOLDENS, "outcome.open.html"), "utf8");
  const heads = [...page.querySelectorAll("table.crit.pft th.n")];
  expect(heads.length).toBeGreaterThan(0);
  for (const th of heads)
    expect(th.textContent).toBe("Judge's probability (P)");
});
