// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * A receipt says a ruling is final only when the History card would count it as final (standard-history-v0 section 16.1,
 * evidencebook#2557), never by the signed mark alone: a ruling marked final is provisional while the page's time is at or
 * before its challenge_by, and while a challenge made in time is undecided (x-deal-v1 has no record that decides one).
 * An untimed or late challenge never counts, as deal_standard_history3.go finality7 has it.
 */
import { describe, expect, it } from "vitest";
import { RECEIPT_CORE } from "../src/receipt-core.generated.js";
import { ARD_RUN } from "./helpers/receipt-deal-v1-pages.js";

type Obj = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any
const core = RECEIPT_CORE as {
  createModule(
    kind: string,
    env: object,
  ): {
    buildModel(context: unknown): Promise<Obj>;
    render(model: unknown, host: object): void;
  };
};

const BY = "2026-01-10T00:00:00Z";
const BEFORE = "2026-01-09T00:00:00Z";
const AFTER = "2026-01-11T00:00:00Z";

/** The ruled run's model with *edit* applied, drawn on the holder's own page; the whole page's text. */
async function drawn(edit: (m: Obj, ruling: Obj, row: Obj) => void) {
  const f = ARD_RUN.find((x) => x.name === "ard-run/kestrel-ruled");
  if (f === undefined) throw new Error("no fixture kestrel-ruled");
  const bundle = f.bundle() as Obj;
  const mod = core.createModule("deal", {
    verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
    assurance: () => ({
      bundle_digest: "ab".repeat(32),
      witnesses: "withheld",
      countersignatures: [],
      report_checked: "pass",
    }),
  });
  const m = await mod.buildModel({
    bundle,
    records: (bundle["records"] as Obj[]).map((r) => r["capsule_id"]),
    resolvedDisclosures: new Map(),
    root: null,
    completeness: { memberships: {} },
  });
  const step = m["sealed_steps"].find((s: Obj) => s.ruling);
  const row = m["rows"].find((r: Obj) => r.ruling !== null);
  edit(m, step, row);
  const host = {
    L0: document.createElement("div"),
    L1: document.createElement("div"),
    L2: document.createElement("div"),
    depth: "L2",
  };
  mod.render(m, host);
  return (host.L0.textContent + " " + host.L2.textContent).replace(
    /\s+/gu,
    " ",
  );
}

/** A challenge record of the ruling, made at *time* (null: no time held in this copy), shaped like the ruling's own step. */
const challenge = (
  m: Obj,
  row: Obj,
  time: string | null,
  hidden = false,
): Obj => {
  const base = structuredClone(m["sealed_steps"].find((s: Obj) => s.ruling));
  const step: Obj = {
    ...base,
    record: "challenge-" + String(time),
    ruling: null,
    recourse: null,
    names: null,
    kind: { value: "dispute", src: base.kind.src },
    dispute: {
      value: {
        kind: "challenge",
        row: row.id,
        forum: null,
        adjudicator: null,
        ruling_digest: base.payload_digest,
        ruling_record: null,
      },
      src: base.kind.src,
    },
    // A shared copy draws no step time (time null) but keeps the record's own, which the finality is worked out from.
    time: time === null || hidden ? null : { value: time, src: base.kind.src },
  };
  if (hidden)
    Object.defineProperty(step, "at_raw", { value: time, enumerable: false });
  return step;
};

const FINAL_LINE = /Final ruling on /u;
const PROVISIONAL_LINE = /Provisional ruling on /u;

/** Set the ruling's window and the page's time on the model. */
const window_ =
  (by: string | null, asOf: string, ...challenges: (string | null)[]) =>
  (m: Obj, step: Obj, row: Obj) => {
    // The report's row and the ruling record state the same deadline.
    row.challenge_by = by;
    step.ruling.value.challenge_by = by;
    m["as_of"] = asOf;
    for (const t of challenges) m["sealed_steps"].push(challenge(m, row, t));
  };

describe("the receipt says final only where the History card would (#2557)", () => {
  it("a ruling marked final with its challenge window still open is provisional, on the step line, the drawer and the row", async () => {
    const text = await drawn(window_(BY, BEFORE));
    expect(text).toMatch(PROVISIONAL_LINE);
    expect(text).not.toMatch(FINAL_LINE);
    expect(text).toMatch(
      /Adjudicated: not met, against the seller, provisional/u,
    );
    expect(text).toMatch(/Provisional ruling: not met, against the seller/u);
    expect(text).not.toMatch(/Adjudicated: [^·]*, final/u);
  });

  it("a provisional ruling is not called ruled anywhere: headline, state tile, problems and the term's status say provisionally ruled", async () => {
    const text = await drawn(window_(BY, BEFORE));
    expect(text).toMatch(/Provisionally ruled: Delivery not met/u);
    expect(text).toMatch(/Provisionally ruled\s*Not met/u);
    expect(text).toMatch(/provisionally ruled not met, against the seller/u);
    expect(text).not.toMatch(/(?<!ly )\bRuled: /u);
    expect(text).not.toMatch(/(?<!ly )[Rr]uled not met/u);
  });

  it("a final ruling is still called ruled", async () => {
    const text = await drawn(window_(BY, AFTER));
    expect(text).toMatch(/Ruled: Delivery not met/u);
    expect(text).not.toMatch(/[Pp]rovisionally ruled/u);
  });

  it("at the deadline itself the ruling is still provisional (the card's time at challenge_by)", async () => {
    const text = await drawn(window_(BY, BY));
    expect(text).toMatch(PROVISIONAL_LINE);
    expect(text).not.toMatch(FINAL_LINE);
  });

  it("the window passed with no challenge: final", async () => {
    const text = await drawn(window_(BY, AFTER));
    expect(text).toMatch(FINAL_LINE);
    expect(text).not.toMatch(PROVISIONAL_LINE);
    expect(text).toMatch(/Adjudicated: not met, against the seller, final/u);
  });

  it("a ruling that states no challenge_by has no window and is final", async () => {
    const text = await drawn(window_(null, BEFORE));
    expect(text).toMatch(FINAL_LINE);
    expect(text).not.toMatch(PROVISIONAL_LINE);
  });

  it("the page's time unknown: a deadline cannot have passed, so provisional", async () => {
    const text = await drawn(window_(BY, ""));
    expect(text).toMatch(PROVISIONAL_LINE);
    expect(text).not.toMatch(FINAL_LINE);
  });

  it("a challenge made in time and undecided keeps the ruling provisional after the deadline", async () => {
    const text = await drawn(window_(BY, AFTER, BEFORE));
    expect(text).toMatch(PROVISIONAL_LINE);
    expect(text).not.toMatch(FINAL_LINE);
  });

  it("a challenge made after the deadline, one with no time held, or one not yet made at the page's time does not make it provisional", async () => {
    for (const t of ["2026-01-10T12:00:00Z", null]) {
      const text = await drawn(window_(BY, "2026-01-12T00:00:00Z", t));
      expect(text).toMatch(FINAL_LINE);
      expect(text).not.toMatch(PROVISIONAL_LINE);
    }
  });

  it("a challenge of another ruling does not count", async () => {
    const text = await drawn((m, step, row) => {
      window_(BY, AFTER)(m, step, row);
      const other = challenge(m, row, BEFORE);
      other.dispute.value.ruling_digest = "cd".repeat(32);
      m["sealed_steps"].push(other);
    });
    expect(text).toMatch(FINAL_LINE);
  });

  it("a ruling not marked final stays provisional whatever the window", async () => {
    const text = await drawn((m, step, row) => {
      window_(BY, AFTER)(m, step, row);
      step.ruling.value.final = false;
      row.ruling.final = false;
    });
    expect(text).toMatch(PROVISIONAL_LINE);
    expect(text).not.toMatch(FINAL_LINE);
  });

  it("a shared copy, which draws no challenge time, still says provisional for a challenge made in time", async () => {
    const text = await drawn((m, step, row) => {
      window_(BY, AFTER)(m, step, row);
      m["sealed_steps"].push(challenge(m, row, BEFORE, true));
    });
    expect(text).toMatch(PROVISIONAL_LINE);
    expect(text).not.toMatch(FINAL_LINE);
  });

  it("an adjudicator's copy, which lists no rows, reads the deadline from the ruling record itself", async () => {
    const adjudicator = (asOf: string) => (m: Obj, step: Obj) => {
      m["rows_state"] = "withheld";
      m["rows"] = [];
      m["as_of"] = asOf;
      step.ruling.value.challenge_by = BY;
    };
    const open = await drawn(adjudicator(BEFORE));
    expect(open).toMatch(PROVISIONAL_LINE);
    expect(open).not.toMatch(FINAL_LINE);
    const passed = await drawn(adjudicator(AFTER));
    expect(passed).toMatch(FINAL_LINE);
  });

  it("the signed mark is kept: a provisional display leaves the Challenge row as it was", async () => {
    const open = await drawn(window_(BY, BEFORE));
    const passed = await drawn(window_(BY, AFTER));
    expect(open).toMatch(/Challenge the ruling/u);
    expect(passed).not.toMatch(/Challenge the ruling[^.]*until/u);
  });
});

describe("the receipt reads the finality the report states (#2593)", () => {
  /** The report's own finality for its ruling, over a window the derivation would read the other way. */
  const stated =
    (finality: string | null, by: string, asOf: string) =>
    (m: Obj, step: Obj, row: Obj) => {
      window_(by, asOf)(m, step, row);
      row.ruling.finality = finality;
    };

  it("a report that says final is final, though the challenge the page holds, made in time by its own stated time, would keep it provisional", async () => {
    // The challenge's own time is early but the card counted it witnessed late: the report's statement is the card's.
    const text = await drawn((m, step, row) => {
      stated("final", BY, AFTER)(m, step, row);
      m["sealed_steps"].push(challenge(m, row, BEFORE));
    });
    expect(text).toMatch(FINAL_LINE);
    expect(text).not.toMatch(PROVISIONAL_LINE);
    expect(text).toMatch(/Ruled: Delivery not met/u);
    expect(text).not.toMatch(/[Pp]rovisionally ruled/u);
  });

  it("a report that says provisional is provisional, though the page's window has passed with no challenge", async () => {
    const text = await drawn(stated("provisional", BY, AFTER));
    expect(text).toMatch(PROVISIONAL_LINE);
    expect(text).not.toMatch(FINAL_LINE);
    expect(text).toMatch(/Provisionally ruled: Delivery not met/u);
  });

  it("a report without the member (an older one) keeps the derivation", async () => {
    const open = await drawn(stated(null, BY, BEFORE));
    expect(open).toMatch(PROVISIONAL_LINE);
    const passed = await drawn(stated(null, BY, AFTER));
    expect(passed).toMatch(FINAL_LINE);
  });

  it("an adjudicator's copy, which lists no rows and so states nothing, keeps the derivation", async () => {
    const adjudicator = (asOf: string) => (m: Obj, step: Obj) => {
      m["rows_state"] = "withheld";
      m["rows"] = [];
      m["as_of"] = asOf;
      step.ruling.value.challenge_by = BY;
    };
    expect(await drawn(adjudicator(BEFORE))).toMatch(PROVISIONAL_LINE);
    expect(await drawn(adjudicator(AFTER))).toMatch(FINAL_LINE);
  });
});

describe("the receipt declines a report whose finality is impossible (#2593)", () => {
  /** The ruled run's report with its ruling's member and the report's as_of edited before the model is built. */
  async function built(edit: (report: Obj, ruling: Obj) => void): Promise<Obj> {
    const f = ARD_RUN.find((x) => x.name === "ard-run/kestrel-ruled");
    if (f === undefined) throw new Error("no fixture kestrel-ruled");
    const bundle = f.bundle() as Obj;
    const report = bundle["extensions"]["x-deal-report/v0"]["agent_input"];
    const ruling = report["rows"].find((r: Obj) => r.ruling !== null).ruling;
    edit(report, ruling);
    const mod = core.createModule("deal", {
      verification: () => ({
        verifier: "test",
        outcome: "verified",
        checks: [],
      }),
      assurance: () => ({
        bundle_digest: "ab".repeat(32),
        witnesses: "withheld",
        countersignatures: [],
        report_checked: "pass",
      }),
    });
    return mod.buildModel({
      bundle,
      records: (bundle["records"] as Obj[]).map((r) => r["capsule_id"]),
      resolvedDisclosures: new Map(),
      root: null,
      completeness: { memberships: {} },
    });
  }
  const say =
    (finality: string, by: string | null, asOf: string) =>
    (report: Obj, ruling: Obj) => {
      report["as_of"] = asOf;
      ruling["finality"] = finality;
      if (by === null) delete ruling["challenge_by"];
      else ruling["challenge_by"] = by;
    };

  it("final after its challenge_by is read as stated", async () => {
    const m = await built(say("final", BY, AFTER));
    expect(m["rows"].find((r: Obj) => r.ruling !== null).ruling.finality).toBe(
      "final",
    );
  });

  it("final at or before challenge_by, or with an as_of that is no UTC time, is declined", async () => {
    await expect(built(say("final", BY, BEFORE))).rejects.toThrow(
      /challenge_by/u,
    );
    await expect(built(say("final", BY, BY))).rejects.toThrow(/challenge_by/u);
    await expect(built(say("final", BY, "zzz"))).rejects.toThrow(
      /challenge_by/u,
    );
  });

  it("another word, or final on a ruling not marked final, is declined", async () => {
    await expect(built(say("open", null, AFTER))).rejects.toThrow(/finality/u);
    await expect(
      built((report, ruling) => {
        say("final", null, AFTER)(report, ruling);
        ruling["final"] = false;
      }),
    ).rejects.toThrow();
  });
});
