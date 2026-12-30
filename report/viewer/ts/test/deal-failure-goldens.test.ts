// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * capsule-viewer#557: what a buyer gets from a deal receipt that does not
 * verify. The copies are the buyer-paid fixture with one edit each
 * (tests/testdata/deal-v1/failures/, with capsulectl's own verify answer for
 * each): a step edited after sealing, a step dropped from the log, and the
 * other side's signed agreement with a flipped signature. The page refuses
 * such a copy (docs/design/receipt-view-model.md, the tamper tests), so these
 * are the refusal page with the deal notice above AAC's banner, drawn by the
 * real runtime and checked in as HTML and as 390 and 1280 px screenshots under
 * tests/goldens/. The bad-witness page, which does reach the receipt, is drawn
 * by js-tests/receipt_deal_v1_surface.test.js with the other deal goldens.
 *
 * The HTML is compared without a browser; the PNGs are drawn in Chrome or
 * Chromium and only their width is checked (fonts differ between machines).
 * Regenerate with
 *   npm run goldens:pages    (in ts/)
 */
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
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
  sealedInstant,
} from "../src/evidence-graph-view.js";
import {
  dealAlteredSteps,
  dealFailureCauses,
  dealFailureHeading,
  dealAlteredPaymentStep,
  dealRecordsWord,
  unconfirmedWords,
  valueMismatch,
} from "../src/deal-failure-notice.js";
import { receiptModules } from "../src/receipt.js";
import { launchChromium } from "./helpers/hang-ceiling.js";

type Obj = Record<string, unknown>;
const ROOT = resolve(process.cwd(), "..");
const FAILURES = join(ROOT, "tests", "testdata", "deal-v1", "failures");
const GOLDENS = join(ROOT, "tests", "goldens");
const UPDATE = process.env.UPDATE_GOLDENS === "1";
const json = (path: string): Obj =>
  JSON.parse(readFileSync(path, "utf8")) as Obj;
const OFFER = json(
  join(
    ROOT,
    "tests",
    "testdata",
    "deal-v1",
    "buyer-paid",
    "keep-copy.offer.json",
  ),
);

/** The golden pages: file name, fixture, and the one cause line each must show. */
const PAGES = [
  {
    name: "tampered",
    fixture: "tampered",
    cause: "The contents of step 2 do not match what was sealed.",
  },
  {
    name: "missing-step",
    fixture: "missing-step",
    cause: "A step is missing from the log.",
  },
  {
    name: "failed-countersign",
    fixture: "failed-countersign",
    cause: "The seller's signed agreement didn't verify.",
  },
] as const;
const UNCLEAR = "The steps don't line up: one may be missing or changed.";
const VALUES =
  "Some values shown in this file also do not match what was sealed.";
const PAYMENT =
  "The file says step 2 was the payment. This page's checks did not confirm that.";
const UNCONFIRMED =
  "The file's maker states it holds every record. This page's checks did not confirm that.";

const SHELL_STYLE = /<style>([\s\S]*?)<\/style>/.exec(
  readFileSync(resolve(process.cwd(), "src", "emitter-shell.html"), "utf8"),
)![1]!;

async function draw(fixture: string): Promise<{
  root: HTMLElement;
  html: string;
}> {
  document.head.innerHTML = "";
  document.body.innerHTML = "";
  const registry = createPresentationRegistry();
  for (const module of receiptModules()) registry.register(module);
  const root = document.createElement("div");
  root.id = "app";
  document.body.append(root);
  await renderEvidenceGraph(
    json(join(FAILURES, `${fixture}.bundle.json`)),
    root,
    undefined,
    {
      depth: "L0",
      registry,
      verifierReport: json(join(FAILURES, `${fixture}.verify.json`)),
      dealOffer: OFFER,
    },
  );
  const styles = [...document.head.querySelectorAll("style")]
    .map((e) => e.outerHTML)
    .join("");
  const html = `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>receipt</title><style>${SHELL_STYLE}</style>${styles}</head><body>${root.outerHTML}</body></html>\n`;
  return { root, html };
}

const text = (root: HTMLElement): string => root.textContent ?? "";
const causes = (root: HTMLElement): string[] =>
  [...root.querySelectorAll("[data-deal-failure-cause]")].map(
    (e) => e.textContent ?? "",
  );

describe("a deal receipt that does not verify, as the real page draws it (#557)", () => {
  for (const page of PAGES) {
    it(`${page.name}: the page is refused, and the first screen says the record can't be trusted and why`, async () => {
      const { root } = await draw(page.fixture);
      // The notice is the first thing on the page, above AAC's banner, and the receipt is not drawn.
      const notice = root.firstElementChild as HTMLElement;
      expect(notice.hasAttribute("data-deal-failure")).toBe(true);
      expect(
        notice.querySelector("[data-deal-failure-headline]")?.textContent,
      ).toBe("This record can't be trusted");
      expect(causes(root)).toEqual(
        page.name === "tampered" ? [page.cause, PAYMENT] : [page.cause],
      );
      expect(
        notice.querySelector("[data-deal-failure-next]")?.textContent,
      ).toBe(
        "Get a new copy of this file and open it here. If someone sent it to you, ask them to send it again. If you made it from your own records, make it again.",
      );
      expect(
        notice.querySelector("[data-deal-failure-bought]")?.textContent,
      ).toBe(
        "What was bought is not shown: this file did not verify, so nothing in it can be relied on.",
      );
      expect(root.querySelector("[data-receipt-surface]")).toBeNull();
      expect(text(root)).toContain("did not verify: do not rely on it");
      // No settled word, no Yes, no Done seal, no verified stamp anywhere on the page.
      expect(text(root)).not.toMatch(/Settled|\bYes\b|\bDone\b|Verified/);
      // The only seal is the trust glyph's Uh-oh character (#1285), and the ball says conflicting.
      expect(root.querySelector('[data-seal="done"],[data-mood]')).toBeNull();
      expect(
        [...root.querySelectorAll("[data-seal]")].map((n) =>
          n.getAttribute("data-seal"),
        ),
      ).toEqual(["not_as_agreed"]);
      expect(
        root
          .querySelector("[data-trust-glyph]")
          ?.getAttribute("data-trust-glyph"),
      ).toBe("conflicting");
      expect(
        root.querySelector(
          '[data-stamp-state="filled"],[data-trust-state="met"]',
        ),
      ).toBeNull();
      // Nothing above Technical details names a tool or a command.
      expect(notice.textContent).not.toMatch(/capsulectl|agent-action-capsule/);
    });
  }

  it("the first screen says which receipt and copy this is and when it was made, as the file says (#3985, #3992)", async () => {
    for (const page of PAGES) {
      const { root } = await draw(page.fixture);
      expect(
        [...root.firstElementChild!.children]
          .slice(0, 3)
          .map((e) => e.textContent),
      ).toEqual([
        "Order receipt · your private copy, as the file says · not verified",
        "Copy as of Nov 6, 2026, 09:00 UTC, as the file says.",
        "This record can't be trusted",
      ]);
    }
  });

  it("the trust word and the record count are plain words (#3984)", async () => {
    const { root } = await draw("tampered");
    expect(root.querySelector("[data-trust-word]")?.textContent).toBe(
      "Checks failed",
    );
    expect(root.querySelector("[data-verify-summary]")?.textContent).toContain(
      "3 records in this file, and, as the file says, the other side's signed agreement",
    );
    expect(text(root)).not.toMatch(/Conflicting|top-level/);
  });

  it("'Checked on this page' lists every check the page ran with its result, the failed ones too (#3987)", async () => {
    for (const fixture of ["tampered", "missing-step", "failed-countersign"]) {
      const { root } = await draw(fixture);
      const lines = (which: string): string[] =>
        [...root.querySelectorAll(`ul[data-checks="${which}"] > li`)].map(
          (e) => e.getAttribute("data-check")!,
        );
      const page = [...root.querySelectorAll('ul[data-checks="page"] > li')];
      for (const item of page)
        expect(item.textContent).toMatch(/^(Passed|Failed): \S/);
      const failed = page
        .filter((e) => e.textContent!.startsWith("Failed: "))
        .map((e) => e.getAttribute("data-check"));
      // The overview lifts the failed list, so compare by id.
      expect(failed.sort()).toEqual(
        [
          ...new Set([
            ...lines("failed"),
            ...[...root.querySelectorAll("[data-failed-detail] > li")].map(
              (e) => e.getAttribute("data-check")!,
            ),
          ]),
        ].sort(),
      );
      // Only the verifier's reading failed on the countersign copy: every check this page ran passed.
      expect(failed.length > 0).toBe(fixture !== "failed-countersign");
    }
  });

  it("a stated 'complete' is only the maker's claim where a completeness check failed, and only there (#3983)", async () => {
    const tampered = (await draw("tampered")).root;
    expect(text(tampered)).toContain(UNCONFIRMED);
    expect(text(tampered)).not.toContain("records mode");
    // Only the other side's agreement failed: this file's own records checks passed.
    const half = (await draw("failed-countersign")).root;
    expect(text(half)).not.toContain(UNCONFIRMED);
    expect(text(half)).toContain("records mode");
  });

  it("the words above the headline and about values are said only where the file or the checks bear them out", () => {
    const bundle = (role: string, report: Obj | undefined): Obj => ({
      extensions: {
        "x-deal-v1": {
          book: { agreement: { payload: { body: { role } } } },
        },
        ...(report === undefined
          ? {}
          : { "x-deal-report/v0": { agent_input: report } }),
      },
    });
    const at = (written: string): string => written;
    expect(
      dealFailureHeading(bundle("seller", { audience: "counterparty" }), at),
    ).toEqual({
      title: "Sale receipt, as the file says · not verified",
      asOf: undefined,
    });
    expect(
      dealFailureHeading(bundle("buyer", undefined), at).title,
    ).not.toContain("private copy");
    expect(
      dealFailureHeading(bundle("buyer", { as_of: "x" }), () => undefined).asOf,
    ).toBeUndefined();
    for (const records of [[null], [{}], [{ capsule_id: "" }]])
      expect(
        dealRecordsWord(
          {
            extensions: {
              "x-deal-v1-counterparty-half": { bundle: { records } },
            },
          },
          1,
        ),
      ).toBe("1 record in this file");
    expect(dealRecordsWord({}, 1)).toBe("1 record in this file");
    const causes = (failed: string[], mismatch = true): string[] =>
      dealFailureCauses({
        failed,
        valueMismatch: mismatch,
        halfFailed: false,
        reportFailedOther: false,
        unbound: false,
        role: "buyer",
        alteredSteps: null,
        words: (id) => id,
      });
    expect(causes(["disclosures"])).toEqual([UNCLEAR, VALUES]);
    // The check failed for a field it does not take, say: no mismatch is claimed.
    expect(causes(["disclosures"], false)).toEqual([UNCLEAR]);
    expect(valueMismatch([{ member: "", status: "disclosure_mismatch" }])).toBe(
      false,
    );
    expect(
      valueMismatch([{ member: "agent_input", status: "disclosure_mismatch" }]),
    ).toBe(true);
    expect(causes(["range"])).not.toContain(VALUES);
  });

  it("a witness failure beside another failed check keeps the plain failed headline (#3927)", async () => {
    document.head.innerHTML = "";
    document.body.innerHTML = "";
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    const root = document.createElement("div");
    document.body.append(root);
    const dir = join(ROOT, "tests", "testdata", "deal-v1", "buyer-paid");
    const report = json(join(dir, "keep-copy.verify.json"));
    for (const e of report["extensions"] as Obj[])
      if (e["kind"] === "x-deal-v1") {
        e["witnessed"] = {
          status: "failed",
          witness: "Action State's witness",
        };
      }
    report["producer_signatures"] = { status: "fail", findings: [] };
    await renderEvidenceGraph(
      json(join(dir, "keep-copy.bundle.json")),
      root,
      undefined,
      { depth: "L0", registry, verifierReport: report, dealOffer: OFFER },
    );
    expect(
      root.querySelector('[data-top-line="failed"]')?.textContent,
    ).not.toBe("The time of these records is not confirmed");
    expect(root.textContent).not.toContain(
      "The witness time-stamp failed its check, so no outside party",
    );
  });

  /** The page of one of the fixtures after `change`. */
  async function drawChanged(
    fixture: string,
    change: (bundle: Obj) => void,
  ): Promise<HTMLElement> {
    document.head.innerHTML = "";
    document.body.innerHTML = "";
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    const root = document.createElement("div");
    document.body.append(root);
    // "buyer-paid" is the copy the failed ones are edits of.
    const [dir, name] =
      fixture === "buyer-paid"
        ? [join(FAILURES, "..", "buyer-paid"), "keep-copy"]
        : [FAILURES, fixture];
    const bundle = json(join(dir, `${name}.bundle.json`));
    change(bundle);
    await renderEvidenceGraph(bundle, root, undefined, {
      depth: "L0",
      registry,
      verifierReport: json(join(dir, `${name}.verify.json`)),
      dealOffer: OFFER,
    });
    return root;
  }

  it("says shown values do not match only where a value was compared and differs (#3986)", async () => {
    // These copies' disclosures are the original's: the check could not compare them.
    for (const fixture of ["tampered", "missing-step", "dropped-step"])
      expect(causes((await draw(fixture)).root)).not.toContain(VALUES);
    const altered = await drawChanged("missing-step", (bundle) => {
      const kept = (bundle["records"] as Obj[])[0]!["capsule_id"] as string;
      (
        (bundle["disclosures"] as Record<string, Obj>)[kept]![
          "agent_input"
        ] as Obj
      )["committed_at"] = "2026-09-28T18:00:00Z";
    });
    expect(causes(altered)).toContain(VALUES);
  });

  it("names the other side's agreement only as the file says, and only where records are carried (#3984)", async () => {
    for (const half of [null, {}, { bundle: { records: [] } }])
      expect(
        dealRecordsWord(
          { extensions: { "x-deal-v1-counterparty-half": half } },
          3,
        ),
      ).toBe("3 records in this file");
  });

  it("a date the page cannot read draws no time line and does not break the page", async () => {
    for (const written of [
      "2026-11-6",
      "2026-11-6T09:00:00Z",
      "0000-11-06T09:00:00Z",
      "soon",
      "",
    ]) {
      expect(sealedInstant(written)).toBeUndefined();
      const root = await drawChanged("tampered", (bundle) => {
        (
          (bundle["extensions"] as Record<string, Obj>)["x-deal-report/v0"]![
            "agent_input"
          ] as Obj
        )["as_of"] = written;
      });
      expect(root.querySelector("[data-deal-failure-headline]")).not.toBeNull();
      expect(root.querySelector("[data-deal-failure-as-of]")).toBeNull();
    }
  });

  it("where a completeness check failed, every records mode is the maker's claim and an unknown one is not repeated (#3983)", async () => {
    for (const mode of [
      "complete ",
      "Complete",
      "declared_incomplete",
      "most",
    ]) {
      const root = await drawChanged("missing-step", (bundle) => {
        (bundle["completeness"] as Obj)["records_mode"] = mode;
      });
      expect(text(root)).toContain(unconfirmedWords(mode)!);
      expect(text(root)).not.toContain("records mode");
      expect(text(root)).not.toContain(`"${mode}"`);
      expect(text(root)).not.toContain(UNCONFIRMED);
    }
    expect(unconfirmedWords("complete")).toBe(UNCONFIRMED);
    expect(unconfirmedWords(undefined)).toBeUndefined();
  });

  it("says the one altered step was the payment only as the file says (#4038)", async () => {
    const shown = causes((await draw("tampered")).root);
    expect(shown).toEqual([
      "The contents of step 2 do not match what was sealed.",
      PAYMENT,
    ]);
    // No step is identified.
    for (const fixture of [
      "missing-step",
      "dropped-step",
      "failed-countersign",
    ])
      expect(text((await draw(fixture)).root)).not.toContain("was the payment");
  });

  it("says nothing of a payment where several steps are altered or the altered step is not one (#4038)", async () => {
    const alter = (bundle: Obj, ...at: number[]) => {
      for (const i of at)
        (bundle["records"] as Obj[])[i]!["action_type"] = "changed";
    };
    for (const at of [[0], [2], [1, 2]]) {
      const root = await drawChanged("buyer-paid", (bundle) =>
        alter(bundle, ...at),
      );
      expect(causes(root).length).toBeGreaterThan(0);
      expect(text(root)).not.toContain("was the payment");
    }
  });

  it("reads the payment only where the checks did not confirm it, and never a refund (#4038)", async () => {
    const bundle = json(join(FAILURES, "tampered.bundle.json"));
    const ids = (bundle["records"] as Obj[]).map(
      (r) => r["capsule_id"] as string,
    );
    const records = ids.map((capsuleId, i) => ({
      capsuleId,
      identityOk: i !== 1,
    }));
    const others = [ids[0]!, ids[2]!].map((capsuleId) => ({
      capsuleId,
      member: "agent_input",
      status: "disclosure_match",
    }));
    expect(await dealAlteredPaymentStep(bundle, others, records, [2])).toBe(2);
    // No other record says which deal this is.
    expect(
      await dealAlteredPaymentStep(bundle, [], records, [2]),
    ).toBeUndefined();
    const match = {
      capsuleId: ids[1]!,
      member: "agent_input",
      status: "disclosure_match",
    };
    expect(
      await dealAlteredPaymentStep(bundle, [...others, match], records, [2]),
    ).toBeUndefined();
    for (const steps of [null, [], [1, 2], [3]])
      expect(
        await dealAlteredPaymentStep(bundle, others, records, steps),
      ).toBeUndefined();
    // A leg that reverses another, carried under the name the step commits to.
    const header = (bundle["disclosures"] as Record<string, Obj>)[ids[1]!]![
      "agent_input"
    ] as Obj;
    const payloads = (bundle["extensions"] as Record<string, Obj>)[
      "evidencebook/payloads"
    ]!;
    const block = { record_type: "settle", seq: 2 };
    const own = { ...block, deal_id: header["subject_ref"] };
    for (const carried of [
      { body: { leg: "payer", reverses: {} }, "x-deal-v1": own },
      { body: { leg: "payer", remedy_for: {} }, "x-deal-v1": own },
      // Another step's payment, and a settle record with no leg.
      { body: { leg: "payer" }, "x-deal-v1": { ...own, seq: 3 } },
      { "x-deal-v1": own },
      // Another deal's payment at the same step.
      {
        body: { leg: "payer" },
        "x-deal-v1": { ...own, deal_id: "deal-other" },
      },
    ]) {
      const refund = Buffer.from(JSON.stringify(carried));
      const name = createHash("sha256").update(refund).digest("hex");
      header["payload_commitments"] = [name];
      payloads[name] = refund.toString("base64url");
      expect(
        await dealAlteredPaymentStep(bundle, others, records, [2]),
      ).toBeUndefined();
    }
    // The step's header and payload both name another deal, or none.
    for (const deal of ["deal-other", ""]) {
      header["subject_ref"] = deal;
      const moved = Buffer.from(
        JSON.stringify({
          body: { leg: "payer" },
          "x-deal-v1": { ...block, deal_id: deal },
        }),
      );
      const name = createHash("sha256").update(moved).digest("hex");
      header["payload_commitments"] = [name];
      payloads[name] = moved.toString("base64url");
      expect(
        await dealAlteredPaymentStep(bundle, others, records, [2]),
      ).toBeUndefined();
    }
  });

  it("names no step when the failed record's own step number could mislead (#3924)", async () => {
    const bundle = json(join(FAILURES, "tampered.bundle.json"));
    const records = (bundle["records"] as Obj[]).map((r) => r["capsule_id"]);
    const verified = {
      intervalCoverage: { status: "pass" },
      disclosures: records.map((capsuleId) => ({
        capsuleId: capsuleId as string,
        member: "agent_input",
        status: "disclosure_match",
      })),
    };
    const strict = records.map((capsuleId, i) => ({
      capsuleId: capsuleId as string,
      identityOk: i !== 1,
      signature: "authored",
    }));
    expect(dealAlteredSteps(bundle, verified, strict)).toEqual([2]);
    // The failed record claims another step's number: the answer does not move.
    const lied = structuredClone(bundle);
    (
      (lied["disclosures"] as Record<string, Obj>)[records[1] as string]![
        "agent_input"
      ] as Obj
    )["seq"] = 3;
    expect(dealAlteredSteps(lied, verified, strict)).toEqual([2]);
    expect(
      dealAlteredSteps(
        bundle,
        { ...verified, intervalCoverage: { status: "fail" } },
        strict,
      ),
    ).toBeNull();
    expect(
      dealAlteredSteps(bundle, { ...verified, disclosures: [] }, strict),
    ).toBeNull();
    // A record whose signature does not hold settles nothing.
    expect(
      dealAlteredSteps(
        bundle,
        verified,
        strict.map((r, i) => (i === 0 ? { ...r, signature: "invalid" } : r)),
      ),
    ).toBeNull();
  });

  it("a refused page never says the word proof (#3927)", async () => {
    for (const page of PAGES) {
      const { root } = await draw(page.fixture);
      const shown = root.cloneNode(true) as HTMLElement;
      for (const e of shown.querySelectorAll("style,script")) e.remove();
      expect(shown.textContent).not.toMatch(/\bproof\b/i);
    }
  });

  it("the banner says the finding codes in plain words and the codes move under the checks (#3923)", async () => {
    const { root } = await draw("missing-step");
    const banner = root.querySelector("#app > :not([data-deal-failure])");
    expect(banner).not.toBeNull();
    expect(text(root)).toContain(
      "A step points to another step that is not in this file. This file cannot show that it holds every step.",
    );
    const codes = root.querySelector("[data-deal-failure-codes]");
    expect(codes?.textContent).toContain("range_proof_invalid");
    expect(codes?.closest("#cv-checked, details, section")).not.toBeNull();
    expect(
      root.querySelector("[data-deal-failure]")?.contains(codes ?? null),
    ).toBe(false);
  });

  it("a failed countersignature is said above the ten checks, so they do not read as all passed (#3924)", async () => {
    const { root } = await draw("failed-countersign");
    expect(root.querySelector("[data-check-one-more]")?.textContent).toBe(
      "One more check failed: the other side's signed agreement does not verify.",
    );
  });

  it("the other side's agreement failing is said the same way in the notice and in the verifier's list: the deal report is not blamed", async () => {
    const { root } = await draw("failed-countersign");
    expect(text(root)).toContain(
      "capsulectl deal verify reported that the other side's signed agreement carried in this copy does not verify.",
    );
    expect(text(root)).not.toContain("deal report carried outside the log");
  });

  it("a dropped step the certificate still lists names no cause: closure and membership alone say the steps don't line up, never 'missing'", async () => {
    const { root } = await draw("dropped-step");
    expect(causes(root)).toEqual([UNCLEAR]);
  });

  it("a failed witness time stamp in capsulectl's passing report reaches the receipt through the runtime: the receipt's own failed first screen, not the refusal notice", async () => {
    document.head.innerHTML = "";
    document.body.innerHTML = "";
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    const root = document.createElement("div");
    document.body.append(root);
    const dir = join(ROOT, "tests", "testdata", "deal-v1", "buyer-paid");
    const report = json(join(dir, "keep-copy.verify.json"));
    for (const e of report["extensions"] as Obj[])
      if (e["kind"] === "x-deal-v1")
        e["witnessed"] = {
          status: "failed",
          witness: "Action State's witness",
        };
    await renderEvidenceGraph(
      json(join(dir, "keep-copy.bundle.json")),
      root,
      undefined,
      {
        depth: "L0",
        registry,
        verifierReport: report,
        dealOffer: OFFER,
        approvalNotes: ["You approved these rules in chat."],
      },
    );
    // A failed first screen draws none of the producer's notes (#2706).
    expect(root.querySelector("[data-approval-note]")).toBeNull();
    expect(root.querySelector("[data-deal-failure]")).toBeNull();
    expect(root.querySelector("[data-receipt-surface]")).not.toBeNull();
    expect(root.querySelector('[data-top-line="failed"]')?.textContent).toBe(
      "The time of these records is not confirmed",
    );
    expect(
      root.querySelector('[data-surface="closing"]')?.textContent,
    ).toContain(
      "The signatures and the order of these records passed. The witness time-stamp failed its check, so no outside party confirms when they were sealed.",
    );
    // #3927: the top does not say there is no witness receipt, and the page offers to save a file, not proof.
    expect(text(root)).not.toContain("No witness receipt covers");
    expect(text(root)).toContain(
      "The witness's signature did not verify, so this page cannot say when these records existed.",
    );
    expect(text(root)).toContain("Save this file");
    // A failed time stamp is not an absent one, and nothing on the page takes a passing look (Sherlock2's conditions).
    expect(text(root)).not.toContain("carries no witness time-stamp");
    expect(text(root)).toContain(
      "Witness time-stamp from Action State's witness: didn't verify",
    );
    expect(
      root
        .querySelector("[data-trust-glyph]")
        ?.getAttribute("data-trust-glyph"),
    ).not.toMatch(/sealed|checked/);
    expect(root.querySelector("[data-trust-word]")?.textContent).not.toBe(
      "Checks passed",
    );
    expect(root.querySelector('[data-surface="top"]')?.textContent).not.toMatch(
      /\bVALID\b/,
    );
    expect(text(root)).not.toMatch(
      /proof of (the )?time|proves (the )?time|time is proven/i,
    );
    for (const part of ["top", "action"])
      expect(
        root.querySelector(`[data-surface="${part}"]`)?.textContent,
      ).not.toMatch(/\bproof\b/i);
    expect(
      root.querySelector("[data-top-line]")?.getAttribute("data-top-line"),
    ).toBe("failed");
    expect(
      [...root.querySelectorAll("[data-failure-cause]")].map(
        (e) => e.textContent,
      ),
    ).toEqual([
      "The witness's signature did not verify, so this page cannot say when these records existed.",
    ]);
  });

  it("a deal receipt does not carry a notice another kind of bundle would: a verified copy has none", async () => {
    document.head.innerHTML = "";
    document.body.innerHTML = "";
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    const root = document.createElement("div");
    document.body.append(root);
    const dir = join(ROOT, "tests", "testdata", "deal-v1", "buyer-paid");
    await renderEvidenceGraph(
      json(join(dir, "keep-copy.bundle.json")),
      root,
      undefined,
      {
        depth: "L0",
        registry,
        verifierReport: json(join(dir, "keep-copy.verify.json")),
        dealOffer: OFFER,
      },
    );
    expect(root.querySelector("[data-deal-failure]")).toBeNull();
    expect(root.querySelector("[data-receipt-surface]")).not.toBeNull();
  });

  describe("the checked-in goldens", () => {
    for (const page of PAGES) {
      it(`receipt-deal-v1-${page.name}.html is what the page draws now`, async () => {
        const { html } = await draw(page.fixture);
        const path = join(GOLDENS, `receipt-deal-v1-${page.name}.html`);
        if (UPDATE) writeFileSync(path, html);
        expect(
          existsSync(path),
          `golden ${path} is not committed; run 'npm run goldens:pages' in ts/`,
        ).toBe(true);
        // A plain equality: on a stale page the message is the command, not a diff of two long pages.
        expect(
          readFileSync(path, "utf8") === html,
          `golden ${path} differs from what the page draws now; run 'npm run goldens:pages' in ts/`,
        ).toBe(true);
        expect(html).not.toMatch(/<script|<link|<img|<iframe|\burl\(|@import/i);
      });
    }
  });
});

function chromePath(): string | undefined {
  return [
    process.env.CHROME_PATH,
    process.env.AAC_CHROMIUM_PATH,
    chromium.executablePath(),
    "/usr/bin/google-chrome",
    "/usr/bin/google-chrome-stable",
    "/usr/bin/chromium",
    "/usr/bin/chromium-browser",
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
  ].find((c) => c !== undefined && c !== "" && existsSync(c));
}
const executablePath = chromePath();

// An update without Chromium would leave the PNGs stale (and rewrite any HTML golden beside them), so it stops before any write.
if (UPDATE && executablePath === undefined)
  throw new Error(
    "UPDATE_GOLDENS=1 needs Google Chrome or Chromium (set CHROME_PATH) to redraw the PNGs",
  );

describe.skipIf(executablePath === undefined)(
  "the screenshots of the goldens, in headless Chromium",
  () => {
    let browser: Browser;
    let dir: string;
    beforeAll(async () => {
      dir = mkdtempSync(join(tmpdir(), "cv-557-"));
      browser = await launchChromium({
        executablePath: executablePath!,
        args: ["--use-mock-keychain", "--password-store=basic"],
      });
    });
    afterAll(async () => {
      await browser?.close();
      if (dir) rmSync(dir, { recursive: true, force: true });
    });

    for (const width of [390, 1280]) {
      for (const page of PAGES) {
        it(`${page.name} at ${width}px: the notice is on the first screen, nothing is wider than the screen`, async () => {
          // The page the HTML golden holds, so the PNG is a screenshot of the checked-in page.
          const { html } = await draw(page.fixture);
          const file = join(dir, `${page.name}-${width}.html`);
          writeFileSync(file, html);
          const tab = await browser.newPage({
            viewport: { width, height: 900 },
          });
          try {
            await tab.emulateMedia({ media: "screen" });
            await tab.goto(pathToFileURL(file).href);
            await tab.evaluate("document.fonts.ready.then(() => true)");
            const first = await tab.evaluate(() => {
              const n = document.querySelector("[data-deal-failure]");
              const r = n?.getBoundingClientRect();
              return {
                top: r?.top ?? -1,
                bottom: r?.bottom ?? -1,
                scrollWidth: document.documentElement.scrollWidth,
                innerWidth: window.innerWidth,
              };
            });
            // The whole notice is inside the first screen (900 px high), and the page does not scroll sideways.
            expect(first.top).toBeGreaterThanOrEqual(0);
            expect(first.bottom).toBeLessThanOrEqual(900);
            expect(first.scrollWidth).toBeLessThanOrEqual(first.innerWidth);
            const shot = await tab.screenshot();
            const path = join(
              GOLDENS,
              `receipt-deal-v1-${page.name}-${width}.png`,
            );
            if (UPDATE) writeFileSync(path, shot);
            expect(
              existsSync(path),
              `golden ${path} is not committed; run 'npm run goldens:pages' in ts/`,
            ).toBe(true);
            expect(readFileSync(path).readUInt32BE(16)).toBe(width);
          } finally {
            await tab.close();
          }
        }, 60000);
      }
    }
  },
);
