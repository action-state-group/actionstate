// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The owner's History page in the v5 layout (capsule-viewer#681): the headline, tiles, order and sample row come from
// each row's `result` and `sample`; Countersigned fills only from a real countersigner; a check the builder ran never
// ticks; the checklist counts each check once; and a page whose rows name neither draws as before.
import { readFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import {
  buildHistoryView,
  historyViewHtml,
  renderHistoryView,
} from "../src/history-view.js";
import { unmarkHtml } from "./helpers/unmark-html.js";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
const cases = (
  JSON.parse(
    readFileSync(join(here, "../../vectors/history-view/cases.json"), "utf8"),
  ) as { cases: Record<string, Json> }
).cases;
const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v)) as T;
const run = (): Json => clone(cases["owner-deals-run"] as Json);
const rowsOf = (input: Json): Json[] => input["rows"] as Json[];

/** The page's text, one string, marks left out. */
function textOf(input: Json): string {
  const div = document.createElement("div");
  div.innerHTML = unmarkHtml(historyViewHtml(input));
  return (div.textContent ?? "").replace(/\s+/gu, " ");
}
const pageOf = (input: Json): HTMLElement => {
  const div = document.createElement("div");
  div.innerHTML = unmarkHtml(historyViewHtml(input));
  return div;
};

describe("the owner page in the v5 layout (#681)", () => {
  it("opens with the real deals' one count and result, and lists the sample deals in the same list, marked", () => {
    const page = pageOf(run());
    expect(page.querySelector("[data-headline]")?.textContent).toBe(
      "1 deal: ruled against you",
    );
    expect(page.querySelector(".cvh-hero-note")?.textContent).toBe(
      "Plus 10 sample deals, marked below and not counted",
    );
    const tiles = [...page.querySelectorAll("[data-tile]")].map((t) =>
      t.getAttribute("data-tile"),
    );
    expect(tiles).toEqual(["deals", "ruled"]);
    // the ruled deal first; the ten samples are rows of the same list, each marked "sample" and not counted
    const rows = [...page.querySelectorAll('[data-history="rows"] > li')];
    expect(rows).toHaveLength(11);
    expect(rows[0]!.getAttribute("data-result")).toBe("ruled_not_met");
    expect(rows[0]!.hasAttribute("data-sample")).toBe(false);
    const samples = rows.slice(1);
    expect(samples.every((r) => r.hasAttribute("data-sample"))).toBe(true);
    expect(
      samples.every(
        (r) =>
          r.querySelector(".cvh-sample-tag")?.textContent ===
          "sample · not counted",
      ),
    ).toBe(true);
    expect(page.textContent).not.toMatch(/\brun\b/iu);
  });

  it("says no outcome where a row names no result, and never claims all met", () => {
    const input = run();
    delete rowsOf(input)[3]!["result"];
    const page = pageOf(input);
    expect(page.querySelector(".cvh-hero-note")?.textContent).toBe(
      "Plus 10 sample deals, marked below and not counted",
    );
    expect(page.textContent).not.toContain("all met");
    const unknown = run();
    delete rowsOf(unknown)[0]!["result"];
    const p2 = pageOf(unknown);
    expect(p2.querySelector("[data-headline]")?.textContent).toBe("1 deal");
    expect(p2.querySelector('[data-tile="ruled"]')).toBeNull();
  });

  it("counts mixed results by kind, in the page's words", () => {
    const page = pageOf(cases["owner-deals-mixed"] as Json);
    expect(page.querySelector("[data-headline]")?.textContent).toBe(
      "3 deals: 1 ruled against you, 1 still open, 1 can't be judged from the record",
    );
    expect(page.querySelector(".cvh-hero-note")?.textContent).toBe(
      "Plus 1 sample deal, marked below and not counted",
    );
  });

  it("never says Countersigned is met where no countersigner signed", () => {
    const text = textOf(run());
    expect(text).toContain("Countersigned ○ not checked here");
    expect(text).not.toContain("Countersigned ✓");
    expect(text).not.toContain("11 of 11 Countersigned");
    expect(text).not.toContain("Countersign ed");
    const page = pageOf(run());
    expect(
      page
        .querySelector('[data-badge="countersigned"]')
        ?.getAttribute("data-state"),
    ).toBe("not-checked");
  });

  it("fills Countersigned from the countersigner's own slot only", () => {
    const input = run();
    for (const row of rowsOf(input))
      row["second_signature"] = {
        state: "passed",
        by: "the countersigner",
        at: "2026-11-30T02:20:00Z",
      };
    (input["checks"] as Json[]).find((c) => c["id"] === "second_signature")![
      "status"
    ] = "pass";
    const page = pageOf(input);
    // the builder ran that check, so the badge is "reported", not a tick
    expect(
      page
        .querySelector('[data-badge="countersigned"]')
        ?.getAttribute("data-state"),
    ).toBe("reported");
  });

  it("draws a partly countersigned book as passed for the deals that are (evidencebook-skills#641)", () => {
    const input = run();
    const row = rowsOf(input).filter((r) => r["sample"] !== true)[0]!;
    row["second_signature"] = {
      state: "passed",
      by: "the countersigner",
      at: "2026-11-30T02:20:00Z",
    };
    const check = (input["checks"] as Json[]).find(
      (c) => c["id"] === "second_signature",
    )!;
    check["status"] = "pass";
    check["by"] = "capsulectl";
    check["at"] = "2026-11-30T02:30:05Z";
    const page = pageOf(input);
    const n = rowsOf(input).length;
    expect(
      page
        .querySelector('[data-badge="countersigned"]')
        ?.getAttribute("data-state"),
    ).toBe("passed");
    // Sherlock2's wording: the state stays passed, the count is in the badge, and the deals without one are said
    expect(
      page.querySelector('[data-badge="countersigned"]')?.textContent,
    ).toBe(`Countersigned ✓ 1 of ${n}`);
    expect(
      page.querySelector('[data-trust-row="countersigned"] .cvh-trust-sub')
        ?.textContent,
    ).toMatch(
      new RegExp(
        `^✓ passed · Another key also signed 1 of ${n} deals: checked by your verifier at .+\\. The other ${n - 1} deals weren't signed by another key\\.$`,
        "u",
      ),
    );
    // a deal whose countersignature was not checked is never said to have none
    const mixed = clone(input);
    rowsOf(mixed).forEach((r, i) => {
      if (i > 0) r["second_signature"] = { state: "not_checked" };
    });
    expect(
      pageOf(mixed).querySelector(
        '[data-trust-row="countersigned"] .cvh-trust-sub',
      )?.textContent,
    ).not.toContain("weren't signed");
    // none countersigned stays not checked
    const none = run();
    expect(
      pageOf(none)
        .querySelector('[data-badge="countersigned"]')
        ?.getAttribute("data-state"),
    ).toBe("not-checked");
  });

  it("a check the builder ran never ticks, and counts under not checked here", () => {
    const page = pageOf(run());
    const states = [...page.querySelectorAll(".cvh-trust-rows > li")].map(
      (li) => li.getAttribute("data-state"),
    );
    expect(states).not.toContain("passed");
    const tally = [...page.querySelectorAll(".cvh-tally li")].map(
      (li) => li.textContent,
    );
    expect(tally).toEqual([
      "0 of this page's checks passed",
      "○ 4 not checked here",
      "0 failed",
    ]);
  });

  it("lists each check the input gives, once and in its order, beside no duplicate badge row", () => {
    const page = pageOf(run());
    const ids = [...page.querySelectorAll(".cvh-trust-rows > li")].map((li) =>
      li.getAttribute("data-trust-row"),
    );
    // the badge rows carry their check's status: one line per check, and the badge reads the same state
    expect(ids).toEqual([
      "signed",
      "witnessed",
      "countersigned",
      "deal_report",
    ]);
    const statuses = [...page.querySelectorAll(".cvh-trust-rows > li")].map(
      (li) => li.getAttribute("data-status"),
    );
    expect(statuses).toEqual(["pass", "pass", "not_run", "not_run"]);
  });

  it("says every time in UTC on the static page, and says so", () => {
    const text = textOf(run());
    expect(text).toContain("Times are in UTC.");
    expect(text).toMatch(/\d{2}:\d{2} UTC/u);
  });

  it("gives a sample deal's result, outcome words and last step in its list", () => {
    const input = run();
    const sample = rowsOf(input)[1]!;
    sample["result"] = "not_met";
    sample["outcome"] = "Delivery incomplete";
    sample["last_at"] = "2026-11-30T01:59:00Z";
    const first = pageOf(input).querySelector("[data-sample]")?.textContent;
    expect(first).toContain("Not met");
    expect(first).toContain("Delivery incomplete");
    expect(first).toContain("Last step");
  });

  it("puts every time, the sentences' included, in the reader's own zone on a scripted page", () => {
    const container = document.createElement("div");
    document.body.append(container);
    const input = run();
    expect(renderHistoryView(input, container)).toBe(true);
    const text = container.textContent ?? "";
    // the reader's zone, whatever it is (UTC included): the formatter's own text, never the R6 UTC form
    const local = new Intl.DateTimeFormat(undefined, {
      year: "numeric",
      month: "short",
      day: "numeric",
      hour: "numeric",
      minute: "2-digit",
      timeZoneName: "short",
    }).format(new Date(input["built_at"] as string));
    expect(text).toContain(local);
    // every <time> reads as the formatter's text for its own instant, whatever the reader's zone is
    const fmt = new Intl.DateTimeFormat(undefined, {
      year: "numeric",
      month: "short",
      day: "numeric",
      hour: "numeric",
      minute: "2-digit",
      timeZoneName: "short",
    });
    const times = [...container.querySelectorAll("time[datetime]")];
    expect(times.length).toBeGreaterThan(0);
    for (const t of times)
      expect(t.textContent).toBe(
        fmt.format(new Date(t.getAttribute("datetime") as string)),
      );
    expect(text).toContain("Times are in your time zone.");
    container.remove();
  });

  it("keeps the last step of an open deal, drops it on a ruled one, and keeps a sample deal's own words", () => {
    const ruled = pageOf(run());
    expect(ruled.querySelector("[data-row]")?.textContent).not.toContain(
      "Last step",
    );
    expect(
      pageOf(cases["owner-deals-buyer"] as Json).querySelector("[data-row]")
        ?.textContent,
    ).not.toContain("Last step");
    const open = run();
    rowsOf(open)[0]!["result"] = "open";
    expect(pageOf(open).querySelector("[data-row]")?.textContent).toContain(
      "Last step",
    );
    const input = run();
    const sample = rowsOf(input)[1]!;
    delete sample["result"];
    sample["outcome"] = "Paid in full";
    expect(pageOf(input).querySelector("[data-sample]")?.textContent).toContain(
      "Paid in full",
    );
  });

  it("draws a deal ruled against the holder as one red line, and a deal ruled for them as 'Ruled for you'", () => {
    const against = pageOf(run()).querySelector("[data-row]")!;
    expect(against.querySelector(".cvh-deal-what")?.textContent).toBe(
      "Delivery ruled not met",
    );
    expect(against.querySelector(".cvh-deal-detail")).toBeNull();
    const buyer = pageOf(cases["owner-deals-buyer"] as Json);
    expect(buyer.querySelector("[data-headline]")?.textContent).toBe(
      "2 deals: 1 ruled for you, 1 still open",
    );
    const first = buyer.querySelector("[data-row]")!;
    expect(first.getAttribute("data-result")).toBe("ruled_for_holder");
    expect(first.querySelector(".cvh-deal-what")?.textContent).toBe(
      "Ruled for you",
    );
    // no frown for a ruling in the holder's favour (a deal is still open, so the seal waits), and no tile for it
    expect(
      buyer.querySelector(".cvh-seal-art")?.getAttribute("data-seal"),
    ).toBe("waiting");
    expect(
      [...buyer.querySelectorAll("[data-tile]")].map((t) =>
        t.getAttribute("data-tile"),
      ),
    ).toEqual(["deals", "ruled"]);
    expect(
      buyer.querySelector('[data-tile="ruled"] .cvh-tile-n')?.textContent,
    ).toBe("0");
  });

  it("orders ruled deals first, against the holder before those for them", () => {
    const input = run();
    const rows = rowsOf(input);
    rows[0]!["result"] = "ruled_for_holder";
    rows[1]!["sample"] = false;
    rows[1]!["result"] = "ruled_not_met";
    const order = [...pageOf(input).querySelectorAll("[data-row]")].map((r) =>
      r.getAttribute("data-result"),
    );
    expect(order.slice(0, 2)).toEqual(["ruled_not_met", "ruled_for_holder"]);
  });

  it("shows no tick beside zero passed, and zero failed in the neutral colour", () => {
    const page = pageOf(run());
    const pills = [...page.querySelectorAll(".cvh-tally li")];
    expect(pills[0]!.textContent).toBe("0 of this page's checks passed");
    expect(pills[0]!.hasAttribute("data-zero")).toBe(true);
    expect(pills[2]!.hasAttribute("data-zero")).toBe(true);
  });

  it("lists the checks as a title and a grey line, and folds the sealed records into one row", () => {
    const page = pageOf(run());
    const first = page.querySelector(".cvh-trust-rows > li")!;
    expect(first.querySelector(".cvh-trust-title")?.textContent).toBe(
      "Other side signed each deal's agreement",
    );
    expect(first.querySelector(".cvh-trust-sub")?.textContent).toBe(
      "◐ reported, not checked here · 11 of 11 · not its outcome",
    );
    // no row carries a countersignature: nothing is left to check
    expect(
      page.querySelector('[data-trust-row="countersigned"] .cvh-trust-sub')
        ?.textContent,
    ).toBe("○ none · 0 of 11");
    expect(page.querySelector(".cvh-trust-block .cvh-note")?.textContent).toBe(
      "Every check in plain words, and who ran it.",
    );
    const records = page.querySelectorAll(".cvh-records");
    expect(records).toHaveLength(1);
    expect(records[0]!.querySelector("summary")?.textContent).toContain(
      "Every sealed record11 records · fingerprints",
    );
    expect(page.textContent).not.toContain("capsulectl");
  });

  it("says a part-covered or failed slot row by row, which the badge counts whole", () => {
    const input = run();
    rowsOf(input)[0]!["witness"] = {
      state: "passed",
      at: "2026-11-30T02:30:00Z",
      through: { k: 2, n: 4 },
    };
    rowsOf(input)[1]!["second_signature"] = { state: "failed" };
    const items = [
      ...pageOf(input).querySelectorAll('[data-history="coverage"] li'),
    ].map((li) => li.textContent);
    expect(items).toHaveLength(2);
    expect(items[0]).toContain("Witnessed through step 2 of 4");
    expect(items[1]).toContain("Countersigned Didn't verify");
  });

  it("keeps a picked selection's own page: no v5 layout, and the owner-only members are refused", () => {
    const input = run();
    input["picked"] = true;
    const built = buildHistoryView(input);
    expect(built.ok).toBe(false);
  });

  it("draws rows that name neither result nor sample as the plain list, as before", () => {
    const input = run();
    for (const row of rowsOf(input)) {
      delete row["result"];
      delete row["sample"];
    }
    const page = pageOf(input);
    expect(page.querySelector(".cvh-outcome")).toBeNull();
    expect(page.querySelectorAll('[data-history="rows"] > li')).toHaveLength(
      11,
    );
  });

  it("refuses the owner-only members on a page made to send", () => {
    const input = run();
    input["reader"] = "recipient";
    input["audience"] = { kind: "shared", for: "Ada" };
    const built = buildHistoryView(input);
    expect(built.ok).toBe(false);
  });
});

describe("the owner page's hero seal reads the real deals' own results (#690)", () => {
  const withResults = (...results: (string | undefined)[]): Json => {
    const input = run();
    const real = rowsOf(input).filter((r) => r["sample"] !== true);
    const tpl = real[0]!;
    const rows = rowsOf(input).filter((r) => r["sample"] === true);
    results.forEach((result, i) => {
      const r = clone(tpl);
      if (result === undefined) delete r["result"];
      else r["result"] = result;
      r["record"] = `rec-seal-${i}`;
      rows.push(r);
    });
    input["rows"] = rows;
    return input;
  };
  const sealOf = (input: Json): string | null =>
    pageOf(input)
      .querySelector(".cvh-outcome .cvh-seal-art")
      ?.getAttribute("data-seal") ?? null;
  const srOf = (input: Json): string | undefined =>
    pageOf(input).querySelector(".cvh-outcome .cvh-sr")?.textContent ??
    undefined;

  it("frowns on a deal ruled not met, whatever else is open", () => {
    expect(sealOf(withResults("ruled_not_met"))).toBe("not_as_agreed");
    expect(sealOf(withResults("met", "open", "ruled_not_met"))).toBe(
      "not_as_agreed",
    );
  });
  it("waits while a deal is open, or stated not met with no ruling", () => {
    expect(sealOf(withResults("met", "open"))).toBe("waiting");
    expect(sealOf(withResults("ruled_for_holder", "open"))).toBe("waiting");
    expect(sealOf(withResults("not_met"))).toBe("waiting");
    expect(srOf(withResults("open"))).toBe(
      "Still open: not every deal is settled yet",
    );
  });
  it("is Done when every real deal is met or ruled for the holder", () => {
    expect(sealOf(withResults("met", "met", "ruled_for_holder"))).toBe("done");
    expect(srOf(withResults("met"))).toBe("Every deal went as agreed");
  });
  it("draws no seal when a deal cannot be evaluated or names no result", () => {
    expect(sealOf(withResults("met", "not_evaluable"))).toBeNull();
    expect(sealOf(withResults("met", undefined))).toBeNull();
  });
  it("the sample deals never set the mood", () => {
    // ten sample deals, all met, and one real deal still open: Waiting, never Done
    expect(sealOf(withResults("open"))).toBe("waiting");
  });
});
