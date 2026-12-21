// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The History view's card page (capsule-viewer#384): drawn from the signed
// object it carries, bound to capsulectl verify's answer by the bundle digest,
// in the receipt's look and words, with the reader's own times when scripted.
import { amountText } from "../src/history-view.js";
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { jcs } from "@action-state-group/agent-action-capsule";
import { describe, expect, it } from "vitest";
import {
  HISTORY_VIEW_WORDING,
  type HistoryCardInput,
  buildHistoryView,
  historyViewHtml,
  renderHistoryView,
  sha256Hex,
} from "../src/history-view.js";
import { kestrelPage } from "./history-view-card-disputes-input.js";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
const root = join(here, "..", "..");
const readJson = (path: string): Json =>
  JSON.parse(readFileSync(join(root, path), "utf8")) as Json;
const cases = (
  readJson("vectors/history-view/cases.json") as { cases: Record<string, Json> }
).cases;
const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v)) as T;
const words = HISTORY_VIEW_WORDING.entries as Record<string, string>;

function page(input: unknown, options?: { localTime?: boolean }): HTMLElement {
  const div = document.createElement("div");
  expect(renderHistoryView(input, div, undefined, options)).toBe(true);
  return div;
}

/** A real capsulectl card bundle as its canonical text, with capsulectl verify's real answer. */
function realCard(bundle: string, verify: string): Json {
  const doc = readJson(bundle);
  const text = new TextDecoder().decode(jcs(doc));
  const out = readJson(verify) as Record<string, { status: string }> & {
    bundle_digest: string;
    verdict: string;
  };
  return {
    view: "history-view/v0",
    kind: "deal",
    surface: "neutral",
    reader: "recipient",
    holder: { name: "Rowan" },
    audience: { kind: "shared" },
    built_at: "2026-11-27T03:15:00Z",
    checked: { where: "builder", by: "capsulectl verify" },
    rows: [],
    checks: [],
    machine: {
      file: "rowan-card.json",
      text,
      verify: {
        verdict: out.verdict,
        bundle_digest: out.bundle_digest,
        checks: Object.fromEntries(
          [
            "producer_signatures",
            "interval_coverage",
            "graph_closure",
            "per_record_membership",
            "checkpoint",
            "witnesses",
          ].map((k) => [k, (out[k] as { status: string }).status]),
        ),
      },
    },
  };
}

describe("the card page's object", () => {
  it("sha256Hex is SHA-256 of the UTF-8 text", () => {
    for (const s of [
      "",
      "abc",
      "é…✓ 🦭",
      "x".repeat(55),
      "y".repeat(56),
      "z".repeat(64),
      "q".repeat(1000),
    ])
      expect(sha256Hex(s)).toBe(
        createHash("sha256").update(s, "utf8").digest("hex"),
      );
  });

  it("takes a real capsulectl card with capsulectl verify's real answer for it", () => {
    const input = realCard(
      "tests/testdata/standard-history/person-shared.bundle.json",
      "tests/testdata/standard-history/verify/person-shared.json",
    );
    const p = page(input);
    expect(p.querySelector('[data-history="top-line"]')?.textContent).toMatch(
      /^\d+ of \d+ counted deals? met /u,
    );
    expect(p.querySelectorAll('[data-history="row"]')).toHaveLength(0);
    expect(p.querySelector('[data-history="hero"]')?.textContent).toContain(
      "As Rowan reported.",
    );
  });

  it("refuses a bundle changed after capsulectl verify answered for it", () => {
    const input = realCard(
      "tests/testdata/standard-history/person-shared.bundle.json",
      "tests/testdata/standard-history/verify/person-shared.json",
    );
    const machine = input["machine"] as Json;
    machine["text"] = (machine["text"] as string).replace('"of":', '"of" :');
    const built = buildHistoryView(input);
    expect(built.ok).toBe(false);
  });

  it("refuses a real own copy shown as a card someone was sent", () => {
    const input = realCard(
      "tests/testdata/standard-history/person-own.bundle.json",
      "tests/testdata/standard-history/verify/person-own.json",
    );
    const built = buildHistoryView(input);
    expect(built.ok ? [] : built.reasons).toEqual([
      "input.machine.text: carries the holder's deal entries; a card someone was sent never does",
    ]);
  });

  it("the download is the object's own bytes, and the command names the downloaded file", () => {
    const input = cases["card-theirs"] as Json;
    const p = page(input);
    const a = p.querySelector('a[data-history="download"]');
    const href = a?.getAttribute("href") ?? "";
    const prefix = "data:application/json;charset=utf-8,";
    expect(href.startsWith(prefix)).toBe(true);
    expect(decodeURIComponent(href.slice(prefix.length))).toBe(
      (input["machine"] as Json)["text"],
    );
    expect(a?.getAttribute("download")).toBe("alder-history-card.json");
    expect(
      p.querySelector('[data-verify-command="download"]')?.textContent,
    ).toBe("capsulectl verify --bundle alder-history-card.json");
  });
});

describe("the shared layer order and trust line (capsule-viewer#448)", () => {
  const shared = (
    JSON.parse(
      readFileSync(
        join(here, "..", "src", "wording", "dealing.en.json"),
        "utf8",
      ),
    ) as {
      trust: string[];
      technical: string[];
      entries: Record<string, string>;
    }
  ).entries;
  const order = (p: HTMLElement): string[] =>
    [...p.querySelectorAll("[data-history]")]
      .map((e) => e.getAttribute("data-history")!)
      .filter((k) =>
        [
          "hero",
          "rows",
          "trust",
          "does-not-show",
          "technical",
          "footer",
        ].includes(k),
      );

  it("verdict (the counts line), facts (the deals), trust, what this does not show, then Technical details and the footer", () => {
    for (const name of ["card-yours", "card-theirs"]) {
      const p = page(cases[name]);
      const got = order(p);
      // The trust line and its gloss sit inside Technical details, under the one closing paragraph (#713 step 8b, v3).
      expect(got.filter((k) => k !== "rows")).toEqual([
        "hero",
        "does-not-show",
        "technical",
        "trust",
        "footer",
      ]);
      if (name === "card-yours") expect(got.indexOf("rows")).toBe(1);
      expect(
        p.querySelector('[data-history="does-not-show"] h2')?.textContent,
      ).toBe(shared["layer.caveats"]);
    }
  });

  it("Technical details is the one disclosure: the signer and the checks are inside it, collapsed", () => {
    const p = page(cases["card-yours"]);
    const outer = p.querySelectorAll('details[data-history="technical"]');
    expect(outer).toHaveLength(1);
    expect(outer[0]!.querySelector("summary")?.textContent).toBe(
      shared["layer.technical"],
    );
    expect((outer[0] as HTMLDetailsElement).open).toBe(false);
    expect(outer[0]!.querySelector('[data-history="signed"]')).not.toBeNull();
    expect(outer[0]!.querySelector('[data-history="proof"]')).not.toBeNull();
    // The one disclosure outside the shared section; its own rows (rungs, records) open inside it (#693).
    expect(
      [...p.querySelectorAll("details")].filter(
        (d) => !d.closest("[data-technical-details]"),
      ),
    ).toHaveLength(1);
    expect(
      outer[0]!.querySelector("[data-technical-details] h3")?.textContent,
    ).toContain("How it was checked");
  });

  it("the trust line answers the four questions in the pack's order; a not-as-offered count warns in the verdict only", () => {
    const p = page(cases["card-yours"]);
    const answers = [
      ...p.querySelectorAll('[data-history="trust"] [data-trust]'),
    ];
    expect(answers.map((a) => a.getAttribute("data-trust"))).toEqual([
      "rewritten",
      "same_story",
      "as_offered",
      "stands_behind",
    ]);
    // 5 of this card's 11 deals did not go as agreed.
    expect(answers[2]!.textContent).toBe("5 deals didn't go as agreed");
    expect(answers[3]!.textContent).toBe(
      shared["trust.stands_behind.not_met.owner"],
    );
    // The headline already says the count ("5 not met"), so the hero draws no second as-offered warning (hand run 0.36.0, F4).
    expect(p.querySelector('[data-warning="as_offered"]')).toBeNull();
    expect(p.querySelector('[data-history="hero"]')!.textContent).not.toContain(
      "didn't go as agreed",
    );
    // A card whose deals all went as agreed answers "Every deal went as agreed" and warns nothing; a card sent to someone says the holder's signature.
    const theirs = page(cases["card-theirs"]);
    expect(
      theirs.querySelector('[data-trust="stands_behind"]')?.textContent,
    ).toBe(shared["trust.stands_behind.not_met"]);
  });

  const withChecks = (name: string, edit: (checks: Json, v: Json) => void) => {
    const input = clone(cases[name]) as Json;
    const v = (input["machine"] as Json)["verify"] as Json;
    edit(v["checks"] as Json, v);
    return page(input);
  };
  const answer = (p: HTMLElement, q: string) =>
    p.querySelector(`[data-history="trust"] [data-trust="${q}"]`)?.textContent;

  it("one gloss on Sealed and Checkpointed, under the trust line", () => {
    const p = page(cases["card-yours"]);
    expect(p.querySelector('[data-history="trust-gloss"]')?.textContent).toBe(
      shared["trust.rewritten.gloss"],
    );
    expect(p.querySelectorAll('[data-history="trust-gloss"]')).toHaveLength(1);
  });

  it("the checkpoint answer: pass is unchanged since logged, fail warns, withheld or omitted is not checked, never not yet checkpointed", () => {
    const first = (status: string | undefined) =>
      withChecks("card-theirs", (c) => {
        if (status === undefined) delete c["checkpoint"];
        else c["checkpoint"] = status;
      });
    expect(answer(first("pass"), "rewritten")).toBe(
      shared["trust.rewritten.met"],
    );
    const failed = first("fail");
    expect(answer(failed, "rewritten")).toBe(shared["trust.rewritten.not_met"]);
    expect(failed.querySelector('[data-warning="rewritten"]')).not.toBeNull();
    for (const s of ["withheld", undefined]) {
      const p = first(s);
      expect(answer(p, "rewritten"), String(s)).toBe(
        shared["trust.rewritten.not_checked"],
      );
      expect(p.querySelector('[data-warning="rewritten"]')).toBeNull();
      expect(p.textContent).not.toContain(
        shared["trust.rewritten.not_checkpointed"],
      );
    }
  });

  it("'Confirmed by them' needs the card to have verified; a disagreement is said first and warns", () => {
    // A card whose every deal carries the other side's stamp, verified: confirmed.
    const stamped = (verified: boolean, disagree: boolean): HTMLElement => {
      const input = clone(cases["card-yours"]) as Json;
      const machine = input["machine"] as Json;
      const doc = JSON.parse(machine["text"] as string) as {
        extensions: Record<
          string,
          {
            deals: {
              happened: string;
              rows?: { owed_by: string; status: string }[];
            }[];
          }
        >;
      };
      const deals = doc.extensions["x-standard-history/v0"]!.deals;
      for (const d of deals) d.happened = "stamped_by_both";
      if (disagree)
        deals[0]!.rows = [{ owed_by: "holder", status: "in_disagreement" }];
      const text = new TextDecoder().decode(jcs(doc));
      machine["text"] = text;
      const v = machine["verify"] as Json;
      v["bundle_digest"] = sha256Hex(text);
      if (!verified) (v["checks"] as Json)["producer_signatures"] = "withheld";
      const built = buildHistoryView(input);
      if (!built.ok) throw new Error(JSON.stringify(built.reasons));
      return page(input);
    };
    expect(answer(stamped(true, false), "same_story")).toBe(
      shared["trust.same_story.met"],
    );
    // The card's own say-so is not enough without capsulectl verify's pass.
    expect(answer(stamped(false, false), "same_story")).toBe(
      shared["trust.same_story.not_checked"],
    );
    // A term in disagreement is said first, and warns in the verdict.
    const d = stamped(true, true);
    expect(answer(d, "same_story")).toBe(shared["trust.same_story.not_met"]);
    expect(d.querySelector('[data-warning="same_story"]')).not.toBeNull();
    // "Both sides signed" is about the agreement's signatures, not its outcome: a term in disagreement leaves it reported,
    // and an unverified card leaves it not checked.
    const badge = (p: HTMLElement, k: string) =>
      p.querySelector(`[data-badge="${k}"]`)?.getAttribute("data-state");
    expect(badge(d, "signed")).toBe("reported");
    expect(badge(stamped(false, false), "signed")).toBe("not-checked");
  });

  // The warning is not drawn (the headline says the count, hand run 0.36.0 F4); the answer in the verdict layer is.
  it("the as-offered answer counts the deals that didn't go as agreed, and says one deal in the singular (u711, #913)", () => {
    const tally = (outcomes: Json): HTMLElement => {
      const input = clone(cases["card-theirs"]) as Json;
      delete input["sample"];
      delete input["sample_outcomes"];
      const machine = input["machine"] as Json;
      const doc = JSON.parse(machine["text"] as string) as {
        disclosures: Record<string, { agent_input: Json }>;
      };
      const x = Object.values(doc.disclosures)[0]!.agent_input;
      x["outcomes"] = outcomes;
      delete x["not_counted"];
      const text = new TextDecoder().decode(jcs(doc));
      machine["text"] = text;
      ((machine["verify"] as Json)["bundle_digest"] as string) =
        sha256Hex(text);
      const built = buildHistoryView(input);
      if (!built.ok) throw new Error(JSON.stringify(built.reasons));
      return page(input);
    };
    const said = (p: HTMLElement): [string | undefined, string | undefined] => [
      answer(p, "as_offered"),
      p.querySelector('[data-warning="as_offered"]')?.textContent ?? undefined,
    ];
    expect(
      said(tally({ of: 3, held: 1, did_not_hold: 2, undecided: 0 })),
    ).toEqual(["2 deals didn't go as agreed", undefined]);
    expect(
      said(tally({ of: 3, held: 2, did_not_hold: 1, undecided: 0 })),
    ).toEqual(["1 deal didn't go as agreed", undefined]);
    expect(
      said(tally({ of: 1, held: 0, did_not_hold: 1, undecided: 0 })),
    ).toEqual(["1 deal didn't go as agreed", undefined]);
    expect(
      said(tally({ of: 3, held: 3, did_not_hold: 0, undecided: 0 })),
    ).toEqual(["Every deal went as agreed", undefined]);
    expect(
      said(tally({ of: 1, held: 1, did_not_hold: 0, undecided: 0 })),
    ).toEqual(["The deal went as agreed", undefined]);
  });

  it("an empty tally says 'No term came due' only when nothing was left out of it (deals waiting for a time-stamp are not counted)", () => {
    const tally = (waiting: number): HTMLElement => {
      const input = clone(cases["card-theirs"]) as Json;
      // No sample deals here: this test is about the card's own tally.
      delete input["sample"];
      delete input["sample_outcomes"];
      const machine = input["machine"] as Json;
      const doc = JSON.parse(machine["text"] as string) as {
        disclosures: Record<string, { agent_input: Json }>;
      };
      const x = Object.values(doc.disclosures)[0]!.agent_input;
      x["outcomes"] = { of: 0, held: 0, did_not_hold: 0, undecided: 0 };
      if (waiting > 0) x["not_counted"] = { no_witness_time: waiting };
      else delete x["not_counted"];
      const text = new TextDecoder().decode(jcs(doc));
      machine["text"] = text;
      ((machine["verify"] as Json)["bundle_digest"] as string) =
        sha256Hex(text);
      const built = buildHistoryView(input);
      if (!built.ok) throw new Error(JSON.stringify(built.reasons));
      return page(input);
    };
    expect(answer(tally(0), "as_offered")).toBe(
      shared["trust.as_offered.none_due"],
    );
    const left = tally(2);
    expect(answer(left, "as_offered")).toBe(shared["trust.as_offered.open"]);
    expect(left.querySelector("[data-warning]")).toBeNull();
  });

  it("the signer's answer names a signature only when its check passed", () => {
    const pass = withChecks("card-theirs", (c) => {
      c["producer_signatures"] = "pass";
    });
    expect(answer(pass, "stands_behind")).toBe(
      shared["trust.stands_behind.not_met"],
    );
    const unchecked = withChecks("card-theirs", (c) => {
      c["producer_signatures"] = "withheld";
    });
    expect(answer(unchecked, "stands_behind")).toBe(
      shared["trust.stands_behind.signature_not_checked"],
    );
  });

  it("a failed card draws no trust line and no warning", () => {
    const p = page(cases["card-theirs-failed"]);
    expect(p.querySelector('[data-history="trust"]')).toBeNull();
    expect(p.querySelector("[data-warning]")).toBeNull();
  });

  it("History's own pack holds none of the shared words", () => {
    const own = Object.values(words);
    for (const key of [
      "layer.caveats",
      "layer.technical",
      "trust.rewritten.met",
      "trust.as_offered.not_met",
      "trust.stands_behind.not_met.owner",
    ])
      expect(own, key).not.toContain(shared[key]);
  });
});

describe("#556 H1: X1 and V9", () => {
  // The first deal's rows replaced; the card is re-sealed over its new bytes, as the tests above do.
  const withRows = (rows: Json[]): HTMLElement => {
    const input = clone(cases["card-yours"]) as Json;
    const machine = input["machine"] as Json;
    const doc = JSON.parse(machine["text"] as string) as {
      extensions: Record<string, { deals: { rows?: Json[] }[] }>;
    };
    doc.extensions["x-standard-history/v0"]!.deals[0]!.rows = rows;
    const text = new TextDecoder().decode(jcs(doc));
    machine["text"] = text;
    ((machine["verify"] as Json)["bundle_digest"] as string) = sha256Hex(text);
    const built = buildHistoryView(input);
    if (!built.ok) throw new Error(JSON.stringify(built.reasons));
    return page(input, { localTime: false });
  };

  for (const owed_by of ["holder", "counterparty"])
    for (const value of ["met", "not_met"])
      it(`X1: a waiting term owed by the ${owed_by}, value ${value}, is labelled with its own side's term; the statement names neither side and is not "waiting"`, () => {
        const p = withRows([{ owed_by, status: "waiting", value }]);
        const lines = [...p.querySelectorAll(".cvh-row-detail")].map(
          (e) => e.textContent ?? "",
        );
        // The deal's own entry is drawn with the sentence alone (the other deals in this card keep their own rows).
        // #597: the clause carries its term's label, so it does not read as part of the term before it; the statement
        // after the label still names neither side.
        const label =
          owed_by === "holder" ? "Your side's term" : "Their side's term";
        const said = value === "met" ? "met" : "not met";
        expect(lines).toContain(
          `${label}: one side says ${said}; the other side hasn't answered yet`,
        );
        // Not even the card's other waiting row says "waiting" or names a side for the statement.
        expect(lines.join("\n")).not.toMatch(/waiting for the other side/iu);
      });

  it("#597: the owner headline and the tiles use the same outcome words, met and not met", () => {
    for (const name of ["card-yours", "card-yours-sample"]) {
      const p = page(cases[name]);
      const head = p.querySelector('[data-history="top-line"]')?.textContent;
      const n = (k: string) =>
        p.querySelector(`[data-tile="${k}"] .cvh-tile-n`)?.textContent;
      expect(head, name).toContain(`${n("did_not_hold")} not met`);
      expect(
        p.querySelector('[data-tile="did_not_hold"]')?.textContent,
      ).toMatch(/Not met$/u);
      expect(head, name).not.toMatch(/went as agreed|didn't go/u);
    }
  });

  it("#937: a card someone was sent says its counts in Steven's words (u704, u706); the owner's card does not", () => {
    const top = (input: unknown) =>
      page(input).querySelector('[data-history="top-line"]')?.textContent;
    // Kestrel's 11 deals: 10 met, 1 did not (the signed file's own totals, #2422 H5), with the numerator and the denominator.
    expect(top(kestrelPage())).toBe(
      "10 of 11 counted deals met their terms, 1 didn't go as agreed.",
    );
    // The page's sample count and split change nothing about the headline: samples are labelled, not subtracted.
    expect(
      top({
        ...kestrelPage(),
        sample: 1,
        sample_outcomes: { held: 0, did_not_hold: 1, undecided: 0 },
      }),
    ).toBe("10 of 11 counted deals met their terms, 1 didn't go as agreed.");
    expect(top(cases["card-theirs"])).toBe(
      "1 of 11 counted deals met their terms, 5 didn't go as agreed, 5 not final yet.",
    );
    // A thin counted history says so instead of a sweeping line (H1).
    expect(top(cases["card-theirs-v1-unwitnessed"])).toBe(
      "3 of 5 counted deals met their terms, 1 didn't go as agreed, 1 not final yet. Limited history: fewer than 10 counted deals.",
    );
    for (const name of ["card-yours", "card-yours-v1", "card-yours-sample"])
      expect(top(cases[name]), name).not.toMatch(/as agreed/u);
    // The owner's card says the same numerator and denominator in the tiles' words, whatever sample split the page gives.
    const own = (sample: number, held: number) => ({
      ...(clone(cases["card-yours-v1"]) as Json),
      sample,
      sample_outcomes: { held, did_not_hold: 1, undecided: 1 },
    });
    const expected =
      "3 of 5 counted deals met their terms, 1 not met, 1 not final yet. Limited history: fewer than 10 counted deals.";
    expect(top(own(2, 0))).toBe(expected);
    expect(top(own(4, 2))).toBe(expected);
  });

  it('#597: a deal row never says "Not final yet"; that is a count label, and the row names why it is open', () => {
    for (const name of ["card-yours", "card-yours-v1", "card-theirs"]) {
      const rows = [...page(cases[name]).querySelectorAll(".cvh-row")].map(
        (e) => e.textContent ?? "",
      );
      for (const r of rows) expect(r, name).not.toContain("Not final yet");
    }
    const lines = [
      ...page(cases["card-yours"]).querySelectorAll(".cvh-row"),
    ].map((e) => e.textContent ?? "");
    expect(lines.some((l) => l.includes("Still open to dispute"))).toBe(true);
    // A deal with agreed terms and one that never came due says so, not that a term is "not due yet".
    expect(lines.some((l) => l.includes("Some terms never came due"))).toBe(
      true,
    );
  });

  it("#597: a side with two waiting terms numbers each label instead of repeating one", () => {
    const p = withRows([
      { owed_by: "counterparty", status: "waiting", value: "not_met" },
      { owed_by: "counterparty", status: "waiting", value: "met" },
    ]);
    const lines = [...p.querySelectorAll(".cvh-row-detail")].map(
      (e) => e.textContent ?? "",
    );
    expect(lines).toContain(
      "Their side's term 1: one side says not met; the other side hasn't answered yet; Their side's term 2: one side says met; the other side hasn't answered yet",
    );
  });

  it("H5: with the sample deals' split, the headline and tiles are the signed file's own totals; one labelled line says the file does not mark the samples", () => {
    const p = page(cases["card-theirs"]);
    const n = (k: string) =>
      p.querySelector(`[data-tile="${k}"] .cvh-tile-n`)?.textContent;
    expect([
      n("counted"),
      n("held"),
      n("did_not_hold"),
      n("undecided"),
    ]).toEqual(["11", "1", "5", "5"]);
    expect(p.querySelector('[data-tile="sample"]')).toBeNull();
    expect(p.querySelector('[data-history="sample"]')?.textContent).toBe(
      "10 of these 11 deals are sample data. The signed file does not mark which.",
    );
    expect(p.querySelector('[data-stamp="sample"]')?.textContent).toBe(
      "Includes sample data · Limited history",
    );
  });

  it("H4: with a sample count and no split, the totals are still the file's and the line draws no count", () => {
    const p = page(cases["card-theirs-sample-unsplit"]);
    expect(p.querySelector('[data-history="top-line"]')?.textContent).toBe(
      "1 of 11 counted deals met their terms, 5 didn't go as agreed, 5 not final yet.",
    );
    expect(
      p.querySelector('[data-tile="counted"] .cvh-tile-n')?.textContent,
    ).toBe("11");
    expect(p.querySelector('[data-history="sample"]')?.textContent).toBe(
      "This history may include sample data. The signed file does not mark which deals.",
    );
    expect(p.querySelector('[data-stamp="sample"]')).not.toBeNull();
  });

  it("H4: no sample input, no sample line and no label; a count above the file's total is refused with a split", () => {
    const none = clone(cases["card-theirs"]) as Json;
    delete none["sample"];
    delete none["sample_outcomes"];
    expect(page(none).querySelector('[data-history="sample"]')).toBeNull();
    expect(page(none).querySelector('[data-stamp="sample"]')).toBeNull();
    expect(
      page(none).querySelector('[data-tile="counted"] .cvh-tile-n')
        ?.textContent,
    ).toBe("11");
    const one = clone(cases["card-theirs"]) as Json;
    one["sample"] = 1;
    one["sample_outcomes"] = { held: 0, did_not_hold: 1, undecided: 0 };
    expect(
      page(one).querySelector('[data-history="sample"]')?.textContent,
    ).toBe(
      "1 of these 11 deals is sample data. The signed file does not mark which.",
    );
    const over = clone(cases["card-theirs"]) as Json;
    over["sample"] = 12;
    over["sample_outcomes"] = { held: 2, did_not_hold: 5, undecided: 5 };
    expect(buildHistoryView(over).ok).toBe(false);
    // A bare count above the file's total draws no count at all.
    const bare = clone(cases["card-theirs"]) as Json;
    bare["sample"] = 12;
    delete bare["sample_outcomes"];
    expect(
      page(bare).querySelector('[data-history="sample"]')?.textContent,
    ).toBe(
      "This history may include sample data. The signed file does not mark which deals.",
    );
  });

  it("V9 markup: rows are marked, a row the card does not count says so, and a marked count equals the counted rows", () => {
    const p = page(cases["card-yours"]);
    const rows = [...p.querySelectorAll("[data-row]")];
    expect(rows.length).toBeGreaterThan(0);
    const notCounted = rows.filter((r) => r.hasAttribute("data-sample"));
    // card-yours lists one deal outside its window and others the card leaves out (SH 11.2).
    expect(notCounted.length).toBeGreaterThan(0);
    // Each with its reason (#1352 F12).
    for (const r of notCounted)
      expect(r.textContent).toMatch(
        /\bNot counted(: [^.]+\.| yet: waiting for a time-stamp\.)/u,
      );
    for (const r of rows.filter((r) => !r.hasAttribute("data-sample")))
      expect(r.textContent).not.toContain("Not counted");
    const head = p.querySelector("[data-headline]");
    expect(head?.getAttribute("data-outcome")).toBe("not met");
    const count = head?.getAttribute("data-headline-count");
    if (count !== null && count !== undefined)
      expect(Number(count)).toBe(rows.length - notCounted.length);
  });

  it("V9 markup: a card time this view reads but the card's strict reading refuses still draws, its rows counted", () => {
    const changed = (edit: (ext: Json) => void): HTMLElement => {
      const input = clone(cases["card-yours"]) as Json;
      const machine = input["machine"] as Json;
      const doc = JSON.parse(machine["text"] as string) as Json;
      edit((doc["extensions"] as Json)["x-standard-history/v0"] as Json);
      const text = new TextDecoder().decode(jcs(doc));
      machine["text"] = text;
      ((machine["verify"] as Json)["bundle_digest"] as string) =
        sha256Hex(text);
      return page(input);
    };
    // An offset on a deal's agreed time (the view's parseInstant accepts it; the card's cardTime throws).
    const offset = changed((ext) => {
      ((ext["deals"] as Json[])[0] as Json)["agreed_at"] =
        "2026-09-02T10:00:00+00:00";
    });
    expect(offset.querySelectorAll("[data-row]")).not.toHaveLength(0);
    // A fraction on the as-of anchor.
    const fraction = changed((ext) => {
      (ext["as_of"] as Json)["anchor_time"] = "2026-11-27T03:12:00.5Z";
    });
    expect(fraction.querySelectorAll("[data-row]")).not.toHaveLength(0);
    expect(fraction.querySelector("[data-sample]")).toBeNull();
  });

  it("V6: each badge's state equals its trust row's state, both from one list", () => {
    for (const name of ["card-yours", "card-theirs", "card-theirs-failed"]) {
      const p = page(cases[name]);
      for (const k of ["signed", "witnessed", "countersigned"]) {
        const b = p.querySelector(`[data-badge="${k}"]`);
        if (b === null) continue; // a failed card draws no badges
        // A witness the reader's own verifier checked wears the Checks row's tick; the technical row keeps what
        // this page ran (#1299).
        const own =
          k === "witnessed" && b.getAttribute("data-state") === "passed";
        const row = p.querySelector(
          own ? `[data-check-row="${k}"]` : `[data-trust-row="${k}"]`,
        );
        expect(row, `${name} ${k}`).not.toBeNull();
        expect(b.getAttribute("data-state"), `${name} ${k}`).toBe(
          row!.getAttribute("data-state"),
        );
      }
    }
  });

  it("the header, as-of bar and trust heading follow the issue's layout, in both modes", () => {
    const own = page(cases["card-yours"]);
    expect(own.querySelector("h1")?.textContent).toBe("History · Maya");
    expect(own.querySelector('[data-history="as-of"]')?.textContent).toMatch(
      /^Your copy as of .* · A newer copy may show more\.$/u,
    );
    const theirs = page(cases["card-theirs"]);
    expect(theirs.querySelector('[data-audience="shared"]')?.textContent).toBe(
      "Copy made for you",
    );
    for (const p of [own, theirs]) {
      const h2 = [...p.querySelectorAll("h2")].map((e) => e.textContent);
      expect(h2).toContain("How you can trust this history");
      expect(
        [...p.querySelectorAll("[data-badge]")].map((e) => e.textContent),
      ).toEqual([
        expect.stringContaining("Both sides signed"),
        expect.stringContaining("Witnessed"),
        expect.stringContaining("Countersigned"),
      ]);
    }
  });
});

describe("the two perspectives", () => {
  it("their card: counts only, no rows, no stamps, the seal by its counts, as its holder reported", () => {
    const p = page(cases["card-theirs"]);
    expect(p.querySelector("h1")?.textContent).toBe(
      "History · Alder Print Co.",
    );
    // H1 and H5: the headline is the signed file's totals with the numerator and the denominator; the sample count is one
    // labelled line, not a tile.
    expect(p.querySelector('[data-history="top-line"]')?.textContent).toBe(
      "1 of 11 counted deals met their terms, 5 didn't go as agreed, 5 not final yet.",
    );
    expect(p.textContent).toContain("As Alder Print Co. reported.");
    expect(p.querySelector('[data-tile="sample"]')).toBeNull();
    expect(
      [
        ...p.querySelectorAll(
          '[data-tile]:not([data-tile="sample"]) .cvh-tile-n',
        ),
      ].map((e) => e.textContent),
    ).toEqual(["11", "1", "5", "5"]);
    expect(p.querySelectorAll('[data-history="row"], .cvh-stamp')).toHaveLength(
      0,
    );
    // Ethan's order of 2026-12-01: a card someone was sent wears the seal its counts give, and no other; H8 (#2422) draws
    // it small, below the figures.
    expect(
      [...p.querySelectorAll("svg[data-seal]")].map((s) =>
        s.getAttribute("data-seal"),
      ),
    ).toEqual(["not_as_agreed"]);
    expect(
      p.querySelector('[data-history="mascot"] svg[data-seal]'),
    ).not.toBeNull();
    expect(p.textContent).not.toMatch(/did not hold/u);
  });

  it("your History: one row per deal entry, newest first, PRIVATE, from the same look", () => {
    const input = cases["card-yours"] as Json;
    const p = page(input);
    expect(p.querySelector("h1")?.textContent).toBe("History · Maya");
    expect(p.querySelector('[data-audience="private"]')?.textContent).toBe(
      "Your private copy",
    );
    const text = (input["machine"] as Json)["text"] as string;
    const deals = (
      JSON.parse(text) as {
        extensions: Record<string, { deals: { agreed_at: string }[] }>;
      }
    ).extensions["x-standard-history/v0"]!.deals;
    const rows = p.querySelectorAll('[data-history="row"]');
    expect(rows).toHaveLength(deals.length);
    const times = [...rows].map(
      (r) => r.querySelector("time")?.getAttribute("datetime") ?? "",
    );
    expect([...times].sort().reverse()).toEqual(times);
    // Same layout parts as their card: header, hero, proof, does-not-show, signed, technical, footer.
    const parts = (e: HTMLElement) =>
      [
        "header",
        "hero",
        "proof",
        "does-not-show",
        "signed",
        "technical",
        "footer",
      ].map((k) => e.querySelector(`[data-history="${k}"]`) !== null);
    expect(parts(p)).toEqual(parts(page(cases["card-theirs"])));
  });

  it("a ruled not-met deal draws the seal and says it in words; no row draws the Done seal", () => {
    const p = page(cases["card-yours"]);
    const sealed = [...p.querySelectorAll('[data-history="row"]')].filter((r) =>
      r.querySelector("svg"),
    );
    expect(sealed.length).toBeGreaterThan(0);
    for (const r of sealed) {
      expect(r.getAttribute("data-deal-state")).toBe("not_as_agreed");
      expect(r.textContent).toContain("Didn't go as agreed");
      const svg = r.querySelector("svg")!;
      expect(svg.namespaceURI).toBe("http://www.w3.org/2000/svg");
      expect(svg.getAttribute("aria-hidden")).toBe("true");
    }
    expect(p.querySelector('[data-seal="done"]')).toBeNull();
  });

  it("a row whose terms are all agreed and met draws the Done seal only with the holder's settle record (#677)", () => {
    const input = structuredClone(cases["card-yours"]) as Json;
    const without = page(input);
    expect(without.querySelector('[data-seal="done"]')).toBeNull();
    const digest = "ab".repeat(32);
    const deals = input["deals"] as Record<string, Json>;
    const machine = JSON.parse((input["machine"] as { text: string }).text) as {
      extensions: Record<string, { deals: { deal: string }[] }>;
    };
    for (const { deal: id } of machine.extensions["x-standard-history/v0"]!
      .deals)
      deals[id] = {
        ...(deals[id] ?? {}),
        settle: { record: `record-${id}`, digest },
      };
    const p = page(input);
    const done = [...p.querySelectorAll('[data-history="row"]')].filter(
      (r) => r.getAttribute("data-deal-state") === "done",
    );
    expect(done.length).toBeGreaterThan(0);
    for (const r of done) {
      expect(r.querySelector('svg[data-seal="done"]')).not.toBeNull();
      expect(r.textContent).toContain(
        "Recorded as settled, and both sides say the same",
      );
      // The mood rests on the terms: a row with a ruled or open term does not take it.
      expect(r.textContent).not.toContain("Didn't go as agreed");
    }
    // A ruled not-met row keeps its own seal whatever the settle record says.
    for (const r of p.querySelectorAll('[data-deal-state="not_as_agreed"]'))
      expect(r.querySelector('svg[data-seal="not_as_agreed"]')).not.toBeNull();
    // Rows that are neither draw no seal.
    for (const r of p.querySelectorAll('[data-deal-state="plain"]'))
      expect(r.querySelector("svg")).toBeNull();
  });

  it("refuses a settle member that is not a record and a SHA-256", () => {
    for (const bad of [
      { record: "r" },
      { record: "r", digest: "AB".repeat(32) },
      { record: "", digest: "ab".repeat(32) },
      { record: "r", digest: "ab".repeat(32), settled: true },
      true,
    ]) {
      const input = structuredClone(cases["card-yours"]) as Json;
      const deals = input["deals"] as Record<string, Json>;
      deals[Object.keys(deals)[0]!]!["settle"] = bad as Json;
      expect(buildHistoryView(input).ok).toBe(false);
    }
  });

  it("a page with no mood draws no seal in its hero; a failed one frowns", () => {
    const hero = (input: Json) =>
      page(input).querySelector('[data-history="hero"]')!;
    expect(hero(cases["card-yours"] as Json).querySelector("svg")).toBeNull();
  });

  it("stamps: Both sides signed only from the row's own record, COUNTERSIGNED never from the other side's half (#481)", () => {
    const p = page(cases["card-yours"], { localTime: false });
    const rows = [...p.querySelectorAll('[data-history="row"]')];
    const stampOf = (r: Element, i: number) =>
      r.querySelectorAll(".cvh-stamp")[i]!;
    // Three round stamps, in this order; RECORDED is no stamp.
    for (const r of rows)
      expect(
        [...r.querySelectorAll(".cvh-stamp-name")].map((n) => n.textContent),
      ).toEqual(["Both sides signed", "Witnessed", "Countersigned"]);
    const withHalf = rows.filter(
      (r) => stampOf(r, 0).getAttribute("data-state") === "filled",
    );
    expect(withHalf.length).toBeGreaterThan(0);
    for (const r of withHalf) {
      // The card's own say-so, not a check this page ran: a ring, never filled.
      expect(stampOf(r, 0).getAttribute("data-shape")).toBe("reported");
      expect(stampOf(r, 0).getAttribute("data-filled")).toBe("no");
      expect(stampOf(r, 0).textContent).toBe(
        "Both sides signedReported, not checked hereBoth sides signed: Their signed agreement is in your records: the agreement, not its outcome.",
      );
      if (!r.textContent?.includes("Ledger Notary"))
        expect(stampOf(r, 2).getAttribute("data-filled")).toBe("no");
    }
    const lines = rows.map((r) => stampOf(r, 0).textContent);
    expect(lines).toContain(
      "Both sides signedBoth sides signed: No signed agreement from the other side in your records",
    );
    expect(p.textContent).not.toContain("RECORDED");
    expect(p.textContent).not.toContain(
      "the other party signed this record too",
    );
  });

  it("Both sides signed needs the card's checks to have passed, as the trust line's \"Confirmed by them\" does (#481)", () => {
    const input = clone(cases["card-yours"]) as Json;
    const verify = (input["machine"] as Json)["verify"] as Json;
    const bothStamps = (i: Json) =>
      [...page(i).querySelectorAll('[data-history="row"]')].map((r) =>
        r.querySelectorAll(".cvh-stamp")[0]!.getAttribute("data-state"),
      );
    expect(bothStamps(input)).toContain("filled");
    (verify["checks"] as Json)["per_record_membership"] = "fail";
    const states = bothStamps(input);
    expect(states).not.toContain("filled");
    expect(new Set(states)).toEqual(new Set(["not_checked"]));
  });

  it("a shared card also wears the round SHARED stamp; the private copy has none (#481)", () => {
    const shared = page(cases["card-theirs"]);
    const stamp = shared.querySelector(".cvh-shared-stamp")!;
    expect(stamp.getAttribute("data-stamp")).toBe("shared");
    expect(stamp.textContent).toBe("SHARED");
    // The tag keeps its words beside the stamp.
    expect(
      shared.querySelector('.cvh-tag[data-audience="shared"]')!.textContent,
    ).toBe(words["card.tag.shared"]);
    expect(
      page(cases["card-yours"]).querySelector(".cvh-shared-stamp"),
    ).toBeNull();
  });

  it("an empty History and a failed card say so, with no counts", () => {
    expect(
      page(cases["card-yours-empty"]).querySelector('[data-history="top-line"]')
        ?.textContent,
    ).toBe("No deals yet.");
    const failed = page(cases["card-theirs-failed"]);
    expect(failed.querySelector('[data-history="top-line"]')?.textContent).toBe(
      words["card.failed"],
    );
    expect(
      failed.querySelector("[data-proof]")?.getAttribute("data-proof"),
    ).toBe("failed");
  });
});

describe("caller text stays text", () => {
  it("an item with markup and quotes is drawn as text", () => {
    const input = clone(cases["card-yours"]) as Json;
    const deals = input["deals"] as Record<string, Json>;
    const id = Object.keys(deals)[0]!;
    deals[id]!["item"] = `"><script>alert(1)</script> & <b>`;
    const html = historyViewHtml(input);
    expect(html).not.toContain("<script>");
    expect(html).toContain("&quot;&gt;&lt;script&gt;".replace("&quot;", '"'));
    const p = page(input);
    // The shared section's legend has its own bold labels.
    expect(
      [...p.querySelectorAll("script, b")].filter(
        (e) => !e.closest(".l3-foot"),
      ),
    ).toEqual([]);
  });

  it("an amount or time cannot carry markup into an attribute", () => {
    const input = clone(cases["card-yours"]) as Json;
    const deals = input["deals"] as Record<string, Json>;
    const id = Object.keys(deals)[0]!;
    deals[id]!["recorded"] = {
      state: "passed",
      at: '2026-11-27T03:12:00Z"><x',
    };
    expect(buildHistoryView(input).ok).toBe(false);
  });
});

describe("times", () => {
  // Sherlock2, #1536 (ops u390): the saved mesh page is made to send, so a scripted render keeps UTC and says so once.
  it.each(["mesh-service-history", "mesh-witnessed"])(
    "%s: a scripted render keeps every time in UTC and says so once",
    (name) => {
      const input = cases[name];
      const local = page(input);
      expect(
        [...local.querySelectorAll('[data-history="times"]')].map(
          (e) => e.textContent,
        ),
      ).toEqual(["Times are in UTC."]);
      // The scripted page is the static page: nothing was put in the reader's zone.
      const stamps = (e: HTMLElement): (string | null)[] =>
        [...e.querySelectorAll("time, data[data-derive='minute']")].map(
          (n) => n.textContent,
        );
      expect(stamps(local).length).toBeGreaterThan(0);
      expect(stamps(local)).toEqual(stamps(page(input, { localTime: false })));
      expect(local.textContent).toMatch(/\d UTC/u);
    },
  );

  it("static pages say UTC; a scripted page rewrites each time into the reader's zone and says so", () => {
    const input = cases["card-yours"];
    const utc = page(input, { localTime: false });
    expect(utc.querySelector('[data-history="times"]')?.textContent).toBe(
      "Times are in UTC.",
    );
    const local = page(input);
    expect(local.querySelector('[data-history="times"]')?.textContent).toBe(
      "Times are in your time zone.",
    );
    const fmt = new Intl.DateTimeFormat(undefined, {
      year: "numeric",
      month: "short",
      day: "numeric",
      hour: "numeric",
      minute: "2-digit",
      timeZoneName: "short",
    });
    const times = [...local.querySelectorAll("time[data-time]")];
    expect(times.length).toBeGreaterThan(0);
    for (const t of times)
      expect(t.textContent).toBe(
        fmt.format(new Date(t.getAttribute("datetime")!)),
      );
  });

  it("pages without card times are not touched by the scripted rewrite", () => {
    const input = cases["muse-owner"];
    const div = document.createElement("div");
    renderHistoryView(
      input,
      div,
      readJson("vectors/history-view/overlay.json"),
    );
    // Each DOM draw numbers its Technical details ids and record group (#693).
    expect(div.innerHTML.replace(/-i\d+(?=")/gu, "")).toBe(
      historyViewHtml(input, readJson("vectors/history-view/overlay.json")),
    );
  });
});

describe("one source with the receipt", () => {
  const receipt = readFileSync(
    join(root, "go/receipt/receipt_core.js"),
    "utf8",
  );
  const receiptWords = readJson("go/receipt/wording-en.json") as {
    entries?: Record<string, string>;
  } & Record<string, unknown>;
  const rw = (receiptWords.entries ?? receiptWords) as Record<string, string>;

  it("says what the receipt says where it means the same", () => {
    const same: [string, string][] = [
      // card.tag.private and card.tag.shared left this list in #556 H1: the History's tags now read as the issue's
      // header says; the receipt's R1 step brings its own to the same words.
      ["card.stamp.both_sides", "deal.stamp.both_sides"],
      ["card.stamp.time_stamped", "deal.stamp.time_stamped"],
      ["card.stamp.time_stamped.open", "deal.stamp.time_stamped.open"],
      [
        "card.stamp.time_stamped.not_checked",
        "deal.stamp.time_stamped.not_checked",
      ],
      ["card.stamp.time_stamped.failed", "deal.stamp.time_stamped.failed"],
      ["card.stamp.countersigned", "deal.stamp.countersigned"],
      ["card.stamp.countersigned.open", "deal.stamp.countersigned.open"],
      [
        "card.stamp.countersigned.not_checked",
        "deal.stamp.countersigned.not_checked",
      ],
      ["card.stamp.countersigned.failed", "deal.stamp.countersigned.failed"],
      ["card.proof.heading", "deal.section.proof"],
      ["card.proof.producer_signatures", "deal.proof.producer_signatures"],
      ["card.proof.interval_coverage", "deal.proof.interval_coverage"],
      ["card.proof.graph_closure", "deal.proof.graph_closure"],
      ["card.proof.checkpoint", "deal.proof.checkpoint"],
      ["card.proof.witness.failed", "deal.proof.witness.failed"],
      ["card.proof.status.pass", "deal.proof.status.pass"],
      ["card.proof.status.fail", "deal.proof.status.fail"],
      // The card reads a missing or unrun check as "not checked here" in both the badge and its row (#631); the
      // receipt's "not in this copy" words are the receipt's own until it moves to the same four states.
      ["card.check.title", "deal.check.title"],
      // The receipt glosses its stamp, proof ledes and "Expect" line for a buyer (#543); the History card's own
      // explanations are its module's (#506), so those seven are not held equal until the card moves to them.
      // "What this does not show" is the shared layer word now (layer.caveats in the dealing pack); the History
      // card moves to it with the rest of #448, so the two are not held equal until then.
      ["card.not_proven.who.owner", "deal.not_proven.who"],
      ["card.footer.local", "deal.footer.times"],
      ["card.row.ruled", "deal.top.ruled_not_met"],
      ["card.row.in_dispute", "deal.top.in_dispute"],
      ["card.row.in_disagreement", "deal.top.in_disagreement"],
      ["card.row.not_due", "deal.top.all.not_due"],
      ["card.row.not_reached", "deal.top.all.not_reached"],
      ["card.seal.not_as_agreed", "deal.seal.not_as_agreed"],
    ];
    for (const [ours, theirs] of same)
      expect([ours, words[ours]]).toEqual([ours, rw[theirs]]);
  });
});

describe("round 1 of the review", () => {
  it("amounts: msat below a sat stays msat, whole sats read as sat, other assets as decimals", () => {
    const btc = (value: string) =>
      amountText({ value, code: "BTC", scale: 11 });
    expect([
      btc("0"),
      btc("1"),
      btc("999"),
      btc("1000"),
      btc("1001"),
      btc("2000000"),
    ]).toEqual([
      "0 sat",
      "1 msat",
      "999 msat",
      "1 sat",
      "1,001 msat",
      "2,000 sat",
    ]);
    expect(amountText({ value: "1", code: "BTC", scale: 8 })).toBe("1 sat");
    expect(amountText({ value: "1999", code: "USD", scale: 2 })).toBe(
      "19.99 USD",
    );
    const caip = "eip155:1/erc20:0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48";
    expect(amountText({ value: "5", code: caip, scale: 30 })).toBe(
      `0.${"0".repeat(29)}5 ${caip}`,
    );
  });

  it("a CAIP-19 amount with a large scale does not refuse the page", () => {
    const input = clone(cases["card-yours"]) as Json;
    const deals = input["deals"] as Record<string, Json>;
    deals[Object.keys(deals)[0]!]!["amount"] = {
      value: "5",
      assetCode: "eip155:1/erc20:0xa0b86991c6218b36c1d19d4a2e9eb0ce3606eb48",
      assetScale: 200,
    };
    expect(buildHistoryView(input).ok).toBe(true);
  });

  it("a stamp covering part of the steps says how far and is not drawn filled", () => {
    // The card-yours-partial-stamps vector (capsule-viewer#610): one deal whose
    // Witnessed and Countersigned slots passed through step 2 of 4.
    const input = cases["card-yours-partial-stamps"] as Json;
    const row = [
      ...page(input, { localTime: false }).querySelectorAll(
        '[data-history="row"]',
      ),
    ].find((r) => r.textContent?.includes("Countersigned through"))!;
    // The two slots that cover only some steps are rings, never filled (#481).
    const stamps = [...row.querySelectorAll(".cvh-stamp")].slice(1);
    expect(stamps.map((s) => s.getAttribute("data-filled"))).toEqual([
      "no",
      "no",
    ]);
    expect(stamps.map((s) => s.getAttribute("data-state"))).toEqual([
      "partial",
      "partial",
    ]);
    expect(stamps.map((s) => s.getAttribute("data-shape"))).toEqual([
      "partial",
      "partial",
    ]);
    expect(stamps.map((s) => s.textContent)).toEqual([
      "WitnessedWitnessed: Action State's witness · Time-stamped through step 2 of 4 (from this page's own record) · Nov 27, 2026, 03:13 UTC",
      "CountersignedReported, not checked hereCountersigned: Ledger Notary signed this record too · Countersigned through step 2 of 4 (from this page's own record) · Nov 27, 2026, 03:14 UTC",
    ]);
    // The committed golden shows the same two rings, so a regenerated page
    // cannot silently lose them.
    const golden = readFileSync(
      join(here, "goldens", "history-view", "card-yours-partial-stamps.html"),
      "utf8",
    );
    expect(golden).toContain("Time-stamped through step 2 of 4");
    expect(golden).toContain("Countersigned through step 2 of 4");
  });

  it("a term's words follow its value; final met terms read as went as agreed", () => {
    const text =
      page(cases["card-yours"], { localTime: false }).textContent ?? "";
    expect(text).toContain("not met, not contested");
    expect(text).toContain("both say it was not met");
    const input = clone(cases["card-yours"]) as Json;
    const machine = input["machine"] as Json;
    const doc = JSON.parse(machine["text"] as string) as Json;
    const block = (doc["extensions"] as Json)["x-standard-history/v0"] as {
      deals: Json[];
    };
    block.deals = [
      {
        ...block.deals[0],
        rows: [
          { owed_by: "holder", status: "uncontested", value: "met" },
          {
            owed_by: "counterparty",
            status: "ruled",
            value: "met",
            remedy: "none",
          },
        ],
      },
    ];
    machine["text"] = new TextDecoder().decode(jcs(doc));
    (machine["verify"] as Json)["bundle_digest"] = sha256Hex(
      machine["text"] as string,
    );
    delete input["deals"];
    const row = page(input).querySelector('[data-history="row-line"]');
    expect(row?.textContent).toBe("Met: every term ended as met");
  });

  it("what the signature shows is said only when its check passed", () => {
    const note = (producer: string) => {
      const input = clone(cases["card-theirs"]) as Json;
      const v = (input["machine"] as Json)["verify"] as Json;
      (v["checks"] as Json)["producer_signatures"] = producer;
      if (producer === "fail") v["verdict"] = "INVALID";
      return page(input).querySelector("[data-signature]")?.textContent;
    };
    expect(note("pass")).toBe(words["card.signed.note"]);
    expect(note("fail")).toBe(words["card.signed.failed"]);
    expect(note("withheld")).toBe(words["card.signed.unchecked"]);
  });

  it("the signed panel says Signed by only when the signature check passed", () => {
    const panel = (producer: string) => {
      const input = clone(cases["card-theirs"]) as Json;
      const v = (input["machine"] as Json)["verify"] as Json;
      (v["checks"] as Json)["producer_signatures"] = producer;
      if (producer === "fail") v["verdict"] = "INVALID";
      return page(input, { localTime: false }).querySelector(
        '[data-history="signed"]',
      )?.textContent;
    };
    expect(panel("pass")).toBe(
      `Who signed this cardSigned by key 5b0d2c1f…00ff, the key you know as Alder Print Co. · Nov 27, 2026, 03:12 UTC${words["card.signed.note"]}`,
    );
    expect(panel("fail")).toBe(
      `Who signed this cardThis card names its signer as key 5b0d2c1f…00ff, the key you know as Alder Print Co. · Nov 27, 2026, 03:12 UTC${words["card.signed.failed"]}`,
    );
    expect(panel("withheld")).toBe(
      `Who signed this cardThis card names its signer as key 5b0d2c1f…00ff, the key you know as Alder Print Co. · Nov 27, 2026, 03:12 UTC${words["card.signed.unchecked"]}`,
    );
  });

  it("each term's words in full: a ruling keeps its status word once", () => {
    const lines = [
      ...page(cases["card-yours"], { localTime: false }).querySelectorAll(
        ".cvh-row-detail",
      ),
    ].map((e) => e.textContent ?? "");
    expect(lines).toContain("Your side's term: ruled, not met");
    expect(lines).toContain(
      "Your side's term: ruled, not met; Their side's term: no statement",
    );
    expect(lines).toContain(
      "Your side's term: both say it was not met, so far; Their side's term: one side says not met; the other side hasn't answered yet",
    );
    // X1: a `waiting` term names neither side and never says "waiting for the other side".
    expect(lines.join("\n")).not.toContain("waiting for the other side");
    expect(lines.join("\n")).not.toMatch(/: , |not met, not met/u);
  });

  it("a failed witness check is not summed up as every test passing", () => {
    const p = page(cases["card-yours-v1"]);
    expect(p.querySelector("[data-proof]")?.getAttribute("data-proof")).toBe(
      "failed",
    );
  });

  it("a card whose outcomes carry a member SH does not have is refused", () => {
    const input = clone(cases["card-theirs"]) as Json;
    const machine = input["machine"] as Json;
    const doc = JSON.parse(machine["text"] as string) as Json;
    const root = (doc["records"] as Json[])[0]!;
    const card = (
      (doc["disclosures"] as Json)[root["capsule_id"] as string] as Json
    )["agent_input"] as Json;
    (card["outcomes"] as Json)["percent_held"] = 50;
    machine["text"] = new TextDecoder().decode(jcs(doc));
    (machine["verify"] as Json)["bundle_digest"] = sha256Hex(
      machine["text"] as string,
    );
    const built = buildHistoryView(input);
    expect(built.ok ? [] : built.reasons).toEqual([
      "input.machine.text: its card's outcomes carry a member SH §4 does not have",
    ]);
  });

  it("the exported type describes both perspectives", () => {
    const theirs: HistoryCardInput = cases[
      "card-theirs"
    ] as unknown as HistoryCardInput;
    const yours: HistoryCardInput = {
      ...(cases["card-yours"] as unknown as HistoryCardInput),
      deals: {
        "deal-301": {
          item: "Badges",
          receipt: "r.html",
          recorded: { state: "none" },
          settle: { record: "settle-301", digest: "ab".repeat(32) },
        },
      },
    };
    expect(buildHistoryView(theirs).ok).toBe(true);
    expect(buildHistoryView(yours).ok).toBe(true);
  });
});

// A received card's Technical details in plain words (capsule-viewer#913): the trust summary row and the producer
// signature row read as Sherlock2 confirmed them, with every answer's state as before.
describe("a received card's Technical details in plain words (#913)", () => {
  it("words the summary row and the signature row as confirmed, states unchanged", () => {
    const div = page(clone(cases["card-theirs-listed-and-named"]));
    const technical = div.querySelector<HTMLDetailsElement>(
      'details[data-history="technical"]',
    );
    expect(technical).not.toBeNull();
    technical!.open = true;
    const segments = [
      ...technical!.querySelectorAll<HTMLElement>(
        '[data-history="trust"] > [data-trust]',
      ),
    ].map((s) => [s.dataset["trust"], s.dataset["trustState"], s.textContent]);
    expect(segments).toEqual([
      ["rewritten", "met", "Unchanged since it was logged"],
      ["same_story", "neutral", "Other side's records not checked here"],
      ["as_offered", "not_met", "5 deals didn't go as agreed"],
      ["stands_behind", "neutral", "Only the sender signed it"],
    ]);
    const row = technical!.querySelector<HTMLElement>(
      '[data-check="producer_signatures"]',
    );
    expect(row?.dataset["state"]).toBe("reported");
    expect(row?.dataset["checkStatus"]).toBe("reported");
    expect(row?.textContent).toContain(
      "Each step is signed by the key that made it",
    );
    expect(div.textContent).not.toMatch(
      /Sealed and checkpointed|Their copy not checked|Not as offered|Only the holder's signature|agent's device/u,
    );
  });
});
