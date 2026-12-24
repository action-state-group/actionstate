// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// capsule-viewer#828: a case-set Result's claims cite the case's case_bundle
// record, sealed headers-only, so the clause reports (and the judge pin they
// carry) are not in the page. Each judged claim states the pin itself
// (`x-judge-pin`, evidencebook-skills#749's run_case_set.py); the core strip's
// mock-judge mark and the "Judged by" line read it, as the producer's own
// statement, only where no report names a pin, and only when its digest
// recomputes from its components.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { jsonDigest } from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { fillForNoScript } from "../src/report-levels.js";
import { CASE_BUNDLE_ID } from "./helpers/case-bundle.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

const fixture = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

const MOCK_MODEL = "jev-1.13.0 (mock backend, no model read the conversation)";
const pinBody = (model: string): Obj => ({
  model_id: model,
  prompt_digest: "aa".repeat(32),
  axes_digest: "bb".repeat(32),
});
const digestOf = (pin: Obj): Promise<string> =>
  jsonDigest({
    model_id: pin.model_id,
    model_version: null,
    sampling_params: null,
    prompt_digest: pin.prompt_digest,
    axes_digest: pin.axes_digest,
  });

/** What each claim of the case set states, by its position in the Result. */
type Stated = "mock" | "live" | "mismatch" | "none";

/**
 * The outcome-report fixture made case-set shaped: every claim cites only a
 * `case_bundle` record (headers only), so no report is in the page, and
 * states the pin `stated[i]` names. A claim stated "none" is recomputed (a
 * recomputed claim carries no pin).
 */
async function caseSetSource(
  stated: (i: number) => Stated,
  tiers?: (i: number) => "judged" | "recomputed",
): Promise<Obj> {
  const source = fixture("outcome-report-bundle.json");
  const disclosures = source.disclosures as Obj;
  (source.records as Obj[]).push({ capsule_id: CASE_BUNDLE_ID });
  disclosures[CASE_BUNDLE_ID] = {
    agent_input: {
      v: 1,
      record_type: "case_bundle",
      statement: {
        record_version: "case_bundle/v1",
        case: "c",
        payloads: "none",
      },
    },
  };
  const doc = (disclosures.result as Obj).agent_input as Obj;
  const claims = doc.claims as Obj[];
  for (const [i, claim] of claims.entries()) {
    const ref = { digest_alg: "SHA-256", digest: CASE_BUNDLE_ID };
    claim.evidence = [ref];
    (claim.presentation as Obj).evidence = [ref];
    if (tiers !== undefined) claim.tier = tiers(i);
    const kind = stated(i);
    if (kind === "none") continue;
    const pin = pinBody(kind === "mock" ? MOCK_MODEL : "judge-model-1.2.3");
    claim["x-judge-pin"] = {
      pin_digest: kind === "mismatch" ? "cc".repeat(32) : await digestOf(pin),
      pin,
    };
  }
  return source;
}

async function render(source: Obj): Promise<HTMLElement> {
  const { bundle } = await sealEvidenceBundle(source);
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root);
  return root;
}

const marks = (root: HTMLElement): NodeListOf<HTMLElement> =>
  root.querySelectorAll<HTMLElement>('[data-section="mock-judge"]');
const judgeLine = (root: HTMLElement): string =>
  root.querySelector<HTMLElement>('[data-trust-row="judge"]')?.textContent ??
  "";

describe("a case-set Result's claims state the judge pin themselves", () => {
  it("claims stating a mock model id draw the mock-judge mark, first in the strip, once", async () => {
    const root = await render(await caseSetSource(() => "mock"));
    expect(marks(root)).toHaveLength(1);
    expect(marks(root)[0]!.textContent).toBe(
      "Verdicts are from a mock judge and are placeholders.",
    );
    const strip = marks(root)[0]!.closest<HTMLElement>("[data-core-strip]")!;
    expect(strip.parentElement!.firstElementChild).toBe(strip);
    expect(judgeLine(root)).toContain("mock backend");
    // the producer's statement, not a read of the withheld reports
    expect(judgeLine(root)).toContain("the Result's producer states");
  });

  it("claims stating a live model id draw no mark and name the model as the producer's", async () => {
    const root = await render(await caseSetSource(() => "live"));
    expect(marks(root)).toHaveLength(0);
    expect(judgeLine(root)).toContain("judge-model-1.2.3");
    expect(judgeLine(root)).toContain("the Result's producer states");
  });

  it("mixed mock, live and recomputed claims: the mark shows (any mock pin), each pin is counted, a recomputed claim is not read as judged", async () => {
    const kinds: Stated[] = ["mock", "live", "none", "mock", "live", "none"];
    const root = await render(
      await caseSetSource(
        (i) => kinds[i % kinds.length]!,
        (i) => (kinds[i % kinds.length] === "none" ? "recomputed" : "judged"),
      ),
    );
    expect(marks(root)).toHaveLength(1);
    const line = judgeLine(root);
    expect(line).toContain("mock backend");
    expect(line).toContain("judge-model-1.2.3");
    // the recomputed claims carry no pin and are left unnamed, not counted as judged
    expect(line).toContain("judge not stated for 150 of 450 results");
  });

  it("a recomputed claim that carries a pin is never read as judged by it", async () => {
    const root = await render(
      await caseSetSource(
        () => "mock",
        () => "recomputed",
      ),
    );
    expect(marks(root)).toHaveLength(0);
    expect(judgeLine(root)).not.toContain("mock backend");
  });

  it("a case's proofs give the producer's pin for a judged claim, never for a recomputed one (#1193)", async () => {
    const PRODUCER =
      "stated by the Result's producer on this conversation's claims";
    const judged = await render(await caseSetSource(() => "live"));
    fillForNoScript(judged);
    expect(judged.textContent).toContain(PRODUCER);
    document.body.replaceChildren();
    const recomputed = await render(
      await caseSetSource(
        () => "live",
        () => "recomputed",
      ),
    );
    fillForNoScript(recomputed);
    expect(recomputed.textContent).not.toContain(PRODUCER);
  });

  it("a pin whose digest does not match its body names no model and draws no mark", async () => {
    const root = await render(await caseSetSource(() => "mismatch"));
    expect(marks(root)).toHaveLength(0);
    expect(judgeLine(root)).not.toContain("mock backend");
    expect(judgeLine(root)).toContain(
      "model not shown (the model the reports state does not recompute to the pin)",
    );
  });

  it("claims stating no pin keep the reports withheld, as before", async () => {
    const root = await render(await caseSetSource(() => "none"));
    expect(marks(root)).toHaveLength(0);
    expect(judgeLine(root)).not.toContain("the Result's producer states");
  });
});

describe("a Result whose reports are disclosed is unchanged", () => {
  it("the reports' own pins win over an x-judge-pin on the claims", async () => {
    const plain = await render(fixture("outcome-report-bundle.json"));
    const source = fixture("outcome-report-bundle.json");
    const doc = ((source.disclosures as Obj).result as Obj).agent_input as Obj;
    const pin = pinBody(MOCK_MODEL);
    for (const claim of doc.claims as Obj[])
      claim["x-judge-pin"] = { pin_digest: await digestOf(pin), pin };
    const stated = await render(source);
    expect(stated.querySelectorAll('[data-section="mock-judge"]')).toHaveLength(
      plain.querySelectorAll('[data-section="mock-judge"]').length,
    );
    expect(judgeLine(stated)).toBe(judgeLine(plain));
  });
});

describe("a disclosed report that names no pin", () => {
  it("does not say its report is absent when the claim states a pin", async () => {
    const source = fixture("outcome-report-bundle.json");
    const doc = ((source.disclosures as Obj).result as Obj).agent_input as Obj;
    const pin = pinBody("judge-model-1.2.3");
    const disclosures = source.disclosures as Obj;
    for (const claim of doc.claims as Obj[]) {
      const report = (
        disclosures[
          ((claim.evidence as Obj[])[0] as Obj).digest as string
        ] as Obj
      ).agent_input as Obj;
      delete report.judge_pin_digest;
      delete report.judge_pin;
      claim["x-judge-pin"] = { pin_digest: await digestOf(pin), pin };
    }
    const root = await render(source);
    expect(judgeLine(root)).toContain("the Result's producer states");
    expect(judgeLine(root)).not.toContain("not in this bundle");
  });
});

// #2995 B: a rule's own line says the verdict is a placeholder where the pin it
// rests on is the producer's statement of a mock, its report not in the page.
it("a rule judged by a producer-stated mock pin reads as a placeholder, never as a judge's finding", async () => {
  const root = await render(await caseSetSource(() => "mock"));
  for (const conv of root.querySelectorAll<HTMLElement>(".conv[data-case]")) {
    if (conv instanceof HTMLDetailsElement) {
      conv.open = true;
      conv.dispatchEvent(new Event("toggle"));
    }
  }
  await new Promise((r) => setTimeout(r, 0));
  const said = [...root.querySelectorAll(".vhelp")].map((e) => e.textContent);
  expect(said.length).toBeGreaterThan(0);
  expect(said.some((t) => t!.startsWith("A placeholder verdict."))).toBe(true);
  expect(said.filter((t) => t!.startsWith("The judge"))).toEqual([]);
});
