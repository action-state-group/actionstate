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
  historyElementToDom,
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

/** The page's text without the shared Technical details section, whose words are the record pages' own (#693). */
const own = (page: Element): string => {
  const copy = page.cloneNode(true) as Element;
  copy.querySelector("[data-technical-details]")?.remove();
  return copy.textContent ?? "";
};

describe("an opened sample row says its result once (#877, Sherlock2 u695)", () => {
  it("a sample row whose outcome word is its result's word draws that word on one line, not two", () => {
    const page = pageOf(run());
    const samples = [...page.querySelectorAll("[data-sample]")];
    expect(samples.length).toBeGreaterThan(0);
    for (const row of samples) {
      const lines = [
        ...row.querySelectorAll(".cvh-deal-what, .cvh-deal-detail"),
      ]
        .map((p) => p.textContent)
        .filter((t) => t === "Met");
      expect(lines).toEqual(["Met"]);
    }
  });
  it("a row whose outcome words differ from its result keeps both lines", () => {
    const input = run();
    const row = rowsOf(input).find((r) => r["sample"] === true)!;
    row["outcome"] = "Delivered on time";
    const page = pageOf(input);
    const shown = page.querySelector("[data-sample]")!;
    expect(shown.textContent).toContain("Delivered on time");
    expect(shown.querySelector(".cvh-deal-what")!.textContent).toBe("Met");
  });
});

describe("a row names the other side and the amount (#713 step 8, #706)", () => {
  const rowWith = (): Json => clone(cases["owner-deals-counterparty"] as Json);
  it("the owner's row shows the counterparty's name and its exact amount on its first line, and a sample row no name", () => {
    const page = pageOf(rowWith());
    const row = page.querySelector('[data-history="rows"] > li')!;
    expect(row.querySelector(".cvh-deal-with")?.textContent).toBe(
      "Alder Print Co.",
    );
    expect(row.querySelector(".cvh-deal-amount")?.textContent?.trim()).toBe(
      "· 2 sat",
    );
    expect(row.querySelector(".cvh-deal-meta")?.textContent).toMatch(
      /^Sold · Alder Print Co\. · .+2 sat$/u,
    );
    const sample = page.querySelector("li.cvh-deal[data-sample]")!;
    expect(sample.querySelector(".cvh-deal-with")).toBeNull();
  });
  it("a page that is not the owner's refuses the member, so a card made to send never carries it", () => {
    const shared = clone(cases["muse-picked-shared"] as Json);
    rowsOf(shared)[0]!["counterparty"] = "Alder Print Co.";
    const built = buildHistoryView(shared, undefined, { static: true });
    expect(built.ok).toBe(false);
    if (!built.ok)
      expect(built.reasons.join("|")).toMatch(/counterparty.*owner/u);
  });
  it("a page whose rows name neither a result nor a sample refuses a counterparty rather than dropping it", () => {
    const input = rowWith();
    for (const r of rowsOf(input)) {
      delete r["result"];
      delete r["sample"];
      delete r["other_side"];
    }
    const built = buildHistoryView(input, undefined, { static: true });
    expect(built.ok).toBe(false);
    if (!built.ok) expect(built.reasons.join("|")).toMatch(/counterparty/u);
  });
  it("two Histories in one document never share an anchor id, and each stamp links to its own page's check row", () => {
    const a = pageOf(rowWith());
    const other = rowWith();
    rowsOf(other)[0]!["record"] = "aaaaaaaaaaaaaaaa";
    const b = pageOf(other);
    const ids = (el: Element): string[] =>
      [...el.querySelectorAll("[data-trust-row][id]")].map((n) => n.id);
    expect(ids(a).length).toBe(3);
    expect(ids(a).some((i) => ids(b).includes(i))).toBe(false);
    for (const page of [a, b])
      for (const link of page.querySelectorAll<HTMLAnchorElement>(
        "a.cvh-stamp-name",
      ))
        expect(
          page.querySelector(`[id="${link.getAttribute("href")!.slice(1)}"]`),
        ).not.toBeNull();
  });
  it("a sample row refuses it (it would be dropped, not shown)", () => {
    const input = rowWith();
    rowsOf(input).find((r) => r["sample"] === true)!["counterparty"] = "X";
    const built = buildHistoryView(input, undefined, { static: true });
    expect(built.ok).toBe(false);
  });
  it("a ruled deal leads with the caller's words and its result small beneath; amount on the right", () => {
    const row = pageOf(rowWith()).querySelector('[data-history="rows"] > li')!;
    expect(row.querySelector(".cvh-deal-what")?.textContent).toBe(
      "Delivery ruled not met",
    );
    expect(row.querySelector(".cvh-deal-detail")?.textContent).toBe(
      "Ruled against you",
    );
  });
});

describe("the owner page's v3 look (#713 step 8)", () => {
  const seals = (el: Element): [string, string][] =>
    [...el.querySelectorAll(":scope > svg.cvh-seal-art")].map((s) => [
      s.getAttribute("data-seal") ?? "",
      s.getAttribute("width") ?? "",
    ]);

  it("the outcome card draws its seal at 96 px with the whiskers, each real deal at 44 px with its own mood, and a sample row no seal", () => {
    const page = pageOf(run());
    const hero = page.querySelector(".cvh-outcome .cvh-hero svg.cvh-seal-art")!;
    expect(hero.getAttribute("width")).toBe("96");
    expect(hero.querySelectorAll('[opacity="0.4"]')).toHaveLength(1);
    const rows = [...page.querySelectorAll('[data-history="rows"] > li')];
    expect(rows.map(seals)).toEqual([[["not_as_agreed", "44"]]]);
    // 44 px: no whiskers on a row's seal
    expect(rows[0]!.querySelectorAll('[opacity="0.4"]')).toHaveLength(0);
    const samples = [...page.querySelectorAll("li.cvh-deal[data-sample]")];
    expect(samples).toHaveLength(10);
    expect(samples.every((r) => seals(r).length === 0)).toBe(true);
  });

  it("a deal draws the mood its result names, and none where the result is unknown or not evaluable", () => {
    const moodFor = (result: string | undefined): string => {
      const input = run();
      const real = rowsOf(input).find((r) => r["sample"] !== true)!;
      if (result === undefined) delete real["result"];
      else real["result"] = result;
      const row = pageOf(input).querySelector('[data-history="rows"] > li')!;
      return seals(row)[0]?.[0] ?? "";
    };
    expect(moodFor("ruled_not_met")).toBe("not_as_agreed");
    expect(moodFor("open")).toBe("waiting");
    expect(moodFor("not_met")).toBe("waiting");
    expect(moodFor("met")).toBe("done");
    expect(moodFor("ruled_for_holder")).toBe("done");
    expect(moodFor("not_evaluable")).toBe("");
    expect(moodFor(undefined)).toBe("");
  });

  it("the paper is the owner page's and the card page's: each root says its layout, and other History pages have none", () => {
    expect(
      pageOf(run()).querySelector(".cv-history")!.getAttribute("data-layout"),
    ).toBe("deals");
    const css = readFileSync(join(here, "../src/history-view.ts"), "utf8");
    expect(css).toMatch(
      /\.cv-history:is\(\[data-layout=deals\],\[data-layout=card\]\)\{[^}]*background:var\(--cv-color-paper\)\}/u,
    );
    expect(css).not.toMatch(
      /\n\.cv-history\{background:var\(--cv-color-paper\)\}/u,
    );
  });

  it("the line between stamps is solid only through the stamps reached, and a gap ends it", () => {
    const joined = (el: Element): boolean[] =>
      [...el.querySelectorAll(".cvh-badge-item")].map((b) =>
        b.classList.contains("cvh-badge-joined"),
      );
    const states = (el: Element): string[] =>
      [...el.querySelectorAll(".cvh-badge-item")].map(
        (b) => b.getAttribute("data-state") ?? "",
      );
    const page = pageOf(run());
    // never joined past a stamp that was not reached; the first stamp has no line before it
    const j = joined(page);
    const st = states(page);
    expect(j[0]).toBe(false);
    st.forEach((_, i) => {
      if (i === 0) return;
      const priorReached = st
        .slice(0, i + 1)
        .every((x) => x === "passed" || x === "reported");
      expect(j[i], `${st.join(",")} at ${i}`).toBe(priorReached);
    });
  });
});

describe("the owner page in the v5 layout (#681)", () => {
  it("opens with the real deals' one count and result, and lists the sample deals in the same list, marked", () => {
    const page = pageOf(run());
    expect(page.querySelector("[data-headline]")?.textContent).toBe(
      "1 deal: ruled against you",
    );
    expect(page.querySelector(".cvh-samples-title")?.textContent).toBe(
      "10 sample deals",
    );
    expect(page.querySelector(".cvh-samples-sub")?.textContent).toBe(
      "Made by the operator earlier · all met · not counted",
    );
    expect(own(page)).not.toMatch(/(?<!re-)\brun\b/iu);
    const tiles = [...page.querySelectorAll("[data-tile]")].map((t) =>
      t.getAttribute("data-tile"),
    );
    expect(tiles).toEqual(["deals", "ruled"]);
    // the ruled deal is the one real row; the ten samples are one chevron card, closed, each row marked "sample" and not counted (#713 step 8)
    const rows = [...page.querySelectorAll('[data-history="rows"] > li')];
    expect(rows).toHaveLength(1);
    expect(rows[0]!.getAttribute("data-result")).toBe("ruled_not_met");
    expect(rows[0]!.hasAttribute("data-sample")).toBe(false);
    const card = page.querySelector<HTMLDetailsElement>(
      'details[data-history="samples"]',
    )!;
    expect(card.open).toBe(false);
    const samples = [...card.querySelectorAll("li.cvh-deal")];
    expect(samples).toHaveLength(10);
    expect(samples.every((r) => r.hasAttribute("data-sample"))).toBe(true);
    expect(
      samples.every(
        (r) =>
          r.querySelector(".cvh-sample-tag")?.textContent ===
          "sample · not counted",
      ),
    ).toBe(true);
    expect(own(page)).not.toMatch(/(?<!re-)\brun\b/iu);
  });

  it("says no outcome where a row names no result, and never claims all met", () => {
    const input = run();
    delete rowsOf(input)[3]!["result"];
    const page = pageOf(input);
    expect(page.querySelector(".cvh-samples-title")?.textContent).toBe(
      "10 sample deals",
    );
    // one sample names no result, so the page does not say they all met
    expect(page.querySelector(".cvh-samples-sub")?.textContent).toBe(
      "Made by the operator earlier · not counted",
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
    expect(page.querySelector(".cvh-samples-title")?.textContent).toBe(
      "1 sample deal",
    );
  });

  it("never says Countersigned is met where no countersigner signed", () => {
    const text = textOf(run());
    expect(text).toContain("Countersigned none");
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
    // two real deals, so one countersigned deal is a part; the samples are not counted (#871)
    const second = rowsOf(input).filter((r) => r["sample"] === true)[0]!;
    second["sample"] = false;
    const page = pageOf(input);
    const n = rowsOf(input).filter((r) => r["sample"] !== true).length;
    expect(n).toBe(2);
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
        `^✓ passed · Another key also signed 1 of ${n} deals\\. The other deal wasn't signed by another key\\.$`,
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
      " · 3 not checked here",
      " · 0 failed",
    ]);
  });

  it("lists each check the input gives once, in its order but for a reported witness first, beside no duplicate badge row", () => {
    const page = pageOf(run());
    const ids = [...page.querySelectorAll(".cvh-trust-rows > li")].map((li) =>
      li.getAttribute("data-trust-row"),
    );
    // the badge rows carry their check's status: one line per check, and the badge reads the same state
    // The witness answer is only reported, so its row sits under the statement (#1299).
    expect(ids).toEqual([
      "witnessed",
      "signed",
      "countersigned",
      "deal_report",
    ]);
    const statuses = [...page.querySelectorAll(".cvh-trust-rows > li")].map(
      (li) => li.getAttribute("data-status"),
    );
    expect(statuses).toEqual(["pass", "pass", "not_run", "not_run"]);
  });

  it('says every time in UTC on the static page, each time carrying its zone (the separate "Times are in UTC" line is cut: Sherlock2, #713 step 8b)', () => {
    const text = textOf(run());
    expect(text).not.toContain("Times are in UTC.");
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
    // its result is small beneath the caller's words (the v3 target's order)
    expect(against.querySelector(".cvh-deal-detail")?.textContent).toBe(
      "Ruled against you",
    );
    const buyer = pageOf(cases["owner-deals-buyer"] as Json);
    expect(buyer.querySelector("[data-headline]")?.textContent).toBe(
      "2 deals: 1 ruled for you, 1 still open",
    );
    const first = buyer.querySelector("[data-row]")!;
    expect(first.getAttribute("data-result")).toBe("ruled_for_holder");
    expect(first.querySelector(".cvh-deal-what")?.textContent).toBe(
      "Delivery ruled not met",
    );
    expect(first.querySelector(".cvh-deal-detail")?.textContent).toBe(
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

  it("lists the checks in the v3 Checks card and folds the sealed records into the Technical details row", () => {
    const page = pageOf(run());
    const first = page.querySelector('[data-trust-row="signed"]')!;
    expect(first.querySelector(".cvh-trust-title")?.textContent).toBe(
      "Other side signed each deal's agreement",
    );
    expect(first.querySelector(".cvh-trust-sub")?.textContent).toBe(
      "◐ reported, not checked here · 1 of 1 · not its outcome",
    );
    // no row carries a countersignature: nothing is left to check
    expect(
      page.querySelector('[data-trust-row="countersigned"] .cvh-trust-sub')
        ?.textContent,
    ).toBe("No countersignature");
    // The v3 Checks card (#713 step 8b): the heading, a neutral strip counting the checks this page ran, one legend line.
    expect(page.querySelector(".cvh-trust-block > h2")?.textContent).toBe(
      "Checks",
    );
    // The one count is the tally strip: what passed of what was counted, with no tick on a zero; "none" is a plain fact line
    // outside it and is not counted (#790, #825).
    expect(page.querySelector('[data-history="tally"]')?.textContent).toMatch(
      /^(✓ )?\d+ of (this page's )?\d*\s*checks? passed · \d+ not checked( here)? · \d+ failed$/u,
    );
    expect(page.querySelector('[data-history="count-fact"]')).toBeNull();
    expect(page.querySelector('[data-history="count"]')).toBeNull();
    expect(page.querySelector('[data-history="ran"]')).toBeNull();
    expect(page.textContent).not.toContain("This page ran");
    expect(page.querySelector('[data-history="legend"]')).not.toBeNull();
    // the closing paragraph sits inside the card
    expect(page.querySelector(".cvh-trust-block .cvh-closing")).not.toBeNull();
    expect(
      page.querySelectorAll("[data-technical-details] details.td-rec"),
    ).toHaveLength(11);
    expect(own(page)).not.toContain("capsulectl");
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

describe("sample deals on the owner page (capsule-viewer#871)", () => {
  const cap = (page: HTMLElement): Element | null =>
    page.querySelector('[data-history="sample-cap"]');
  const withoutSamples = (): Json => {
    const input = run();
    input["rows"] = rowsOf(input).filter((r) => r["sample"] !== true);
    return input;
  };

  it("says the sample deals in one line right under the headline when sample rows exist", () => {
    const page = pageOf(run());
    const headline = page.querySelector("[data-headline]")!;
    expect(headline.nextElementSibling).toBe(cap(page));
    expect(cap(page)?.textContent).toBe(
      "Plus 10 sample deals, listed below and not counted",
    );
    // the line sits in the outcome card, before the tiles and badges
    expect(
      page.querySelector('[data-history="hero"] [data-history="sample-cap"]'),
    ).not.toBeNull();
    expect(page.querySelectorAll('[data-history="sample-cap"]')).toHaveLength(
      1,
    );
  });

  it("says one sample deal in the singular", () => {
    const page = pageOf(cases["owner-deals-mixed"] as Json);
    expect(cap(page)?.textContent).toBe(
      "Plus 1 sample deal, listed below and not counted",
    );
  });

  it("draws no line on a page without sample rows", () => {
    const page = pageOf(withoutSamples());
    expect(page.querySelector("[data-headline]")).not.toBeNull();
    expect(cap(page)).toBeNull();
    expect(page.textContent).not.toContain("not counted");
  });

  it("counts the Backed-by fractions and the Checks lines over the one real deal, not the ten samples", () => {
    const page = pageOf(run());
    const badge = (k: string): string | undefined =>
      page.querySelector(`[data-badge="${k}"]`)?.textContent ?? undefined;
    expect(badge("signed")).toMatch(/1 of 1$/u);
    expect(badge("witnessed")).toMatch(/1 of 1$/u);
    expect(page.textContent).not.toContain("11 of 11");
    expect(
      page.querySelector('[data-trust-row="signed"] .cvh-trust-sub')
        ?.textContent,
    ).toContain("1 of 1");
    expect(
      page.querySelector('[data-trust-row="witnessed"] .cvh-trust-sub')
        ?.textContent,
    ).toContain("1 of 1");
    // the records still hold every sealed record, samples included, and the ten samples keep their rows
    expect(
      page.querySelectorAll("[data-technical-details] details.td-rec"),
    ).toHaveLength(11);
    expect(page.querySelectorAll("li.cvh-deal[data-sample]")).toHaveLength(10);
  });

  it("totals a partly stamped page over the real deals only, however the samples are stamped", () => {
    const input = run();
    for (const r of rowsOf(input).filter((x) => x["sample"] === true))
      r["witness"] = { state: "not_checked" };
    const page = pageOf(input);
    expect(page.querySelector('[data-badge="witnessed"]')?.textContent).toMatch(
      /1 of 1$/u,
    );
  });

  it("a failed countersignature on a sample deal still fails the stamp; it never reads none", () => {
    const input = run();
    rowsOf(input).filter((r) => r["sample"] === true)[0]!["second_signature"] =
      { state: "failed" };
    const page = pageOf(input);
    const badge = page.querySelector('[data-badge="countersigned"]')!;
    expect(badge.getAttribute("data-state")).toBe("failed");
    expect(badge.textContent).not.toContain("none");
  });

  it("draws no 0 of 0 on a page of sample deals only: the sample line carries the page", () => {
    const input = run();
    for (const r of rowsOf(input)) r["sample"] = true;
    const page = pageOf(input);
    expect(cap(page)?.textContent).toBe(
      "Plus 11 sample deals, listed below and not counted",
    );
    expect(page.querySelector('[data-history="badges"]')).toBeNull();
    // a check that failed is still said, with no fraction beside it
    const failing = clone(input);
    const witness = (failing["checks"] as Json[]).find(
      (c) => c["id"] === "witness",
    );
    witness!["status"] = "fail";
    const failed = pageOf(failing);
    expect(
      failed
        .querySelector('[data-trust-row="witness"]')
        ?.getAttribute("data-state"),
    ).toBe("failed");
    expect(failed.textContent).not.toMatch(/\b0 of 0\b/u);
    expect(page.textContent).not.toMatch(/\b0 of 0\b/u);
    expect(page.textContent).not.toMatch(/\b11 of 11\b/u);
  });

  it("an opened Checks row never says more than its mark: a failed check keeps the row's own words (#825)", () => {
    const input = run();
    for (const r of rowsOf(input)) r["sample"] = true;
    const witness = (input["checks"] as Json[]).find(
      (c) => c["id"] === "witness",
    )!;
    witness["status"] = "fail";
    const row = pageOf(input).querySelector('[data-trust-row="witness"]')!;
    expect(row.querySelector(".cvh-check-line")?.textContent).toContain(
      "failed",
    );
  });

  it("a failed stamp says so on its opened tile line and its row line (#918, #825)", () => {
    const input = run();
    (input["checks"] as Json[]).find((c) => c["id"] === "witness")!["status"] =
      "fail";
    const html = historyViewHtml(input);
    const page = document.createElement("div");
    renderHistoryView(input, page);
    const staticPage = document.createElement("div");
    staticPage.innerHTML = html;
    expect(
      staticPage.querySelector('[data-trust-row="witnessed"] .cvh-check-line')
        ?.textContent,
    ).toMatch(/^✗ failed: Witnessed:/u);
    expect(
      page.querySelector('[data-tile-line="witnessed"]')?.textContent,
    ).toMatch(/^✗ failed: Witnessed:/u);
    expect(
      page.querySelector('[data-trust-row="witnessed"] .cvh-check-line')
        ?.textContent,
    ).toMatch(/^✗ failed: Witnessed:/u);
  });

  it("an owner row with no amount or band says so, and says nothing about payment (#815 item 3)", () => {
    const input = run();
    const row = rowsOf(input)[0]!;
    delete row["amount"];
    delete row["amount_is_floor"];
    delete row["band"];
    const text = pageOf(input).querySelector(".cvh-deal-amount")?.textContent;
    expect(text).toBe(" · No amount recorded");
    expect(text).not.toMatch(/paid/iu);
  });

  it("a stamp not checked here reads the mark and the fraction, with one legend naming the mark (#815)", () => {
    const input = run();
    for (const r of rowsOf(input)) r["witness"] = { state: "not_checked" };
    const page = pageOf(input);
    const chip = page.querySelector(
      '[data-badge="witnessed"] .cvh-stamp-state',
    );
    expect(chip?.textContent).toMatch(/^○ \d+ of \d+$/u);
    expect(
      page.querySelector('[data-history="stamp-legend"]')?.textContent,
    ).toBe("○ not checked here");
  });

  it("a tree drawn with buildHistoryView and historyElementToDom opens its tiles as renderHistoryView does (#918)", () => {
    const built = buildHistoryView(run());
    expect(built.ok).toBe(true);
    if (!built.ok) return;
    const host = document.createElement("div");
    document.body.append(host);
    host.append(historyElementToDom(built.tree, document));
    const tile = host.querySelector('[data-badge="witnessed"]') as HTMLElement;
    const line = host.querySelector(
      '[data-tile-line="witnessed"]',
    ) as HTMLElement;
    expect(line.hidden).toBe(true);
    tile.querySelector<HTMLElement>(".cvh-stamp-state")!.click();
    expect(line.hidden).toBe(false);
    expect(tile.querySelector("button")?.getAttribute("aria-expanded")).toBe(
      "true",
    );
    tile.click();
    expect(line.hidden).toBe(true);
    host.remove();
  });

  it("two identical Histories in one document each open only their own tile line, and a detached one opens its own (#918)", () => {
    const line = (root: Element): HTMLElement =>
      root.querySelector<HTMLElement>('[data-tile-line="witnessed"]')!;
    const tile = (root: Element): HTMLElement =>
      root.querySelector<HTMLElement>('[data-badge="witnessed"]')!;
    const first = document.createElement("div");
    const second = document.createElement("div");
    renderHistoryView(run(), first);
    renderHistoryView(run(), second);
    // both in the document: the same ids twice, yet each tile reaches only its own History's line
    document.body.append(first, second);
    tile(second).click();
    expect(line(second).hidden).toBe(false);
    expect(line(first).hidden).toBe(true);
    tile(first).click();
    expect(line(first).hidden).toBe(false);
    tile(second).click();
    expect(line(second).hidden).toBe(true);
    expect(line(first).hidden).toBe(false);
    first.remove();
    second.remove();
    // not attached at all: the line is still found inside its own root
    const detached = document.createElement("div");
    renderHistoryView(run(), detached);
    tile(detached).click();
    expect(line(detached).hidden).toBe(false);
  });

  it("a static page keeps its Backed-by names as links to the check rows; only a scripted page has buttons (#918)", () => {
    const html = historyViewHtml(run());
    expect(html).not.toContain("data-tile-button");
    expect(html).toContain('<a class="cvh-stamp-name" href="#cvh-check-');
    const scripted = document.createElement("div");
    renderHistoryView(run(), scripted);
    expect(scripted.querySelectorAll("button[data-tile-button]")).toHaveLength(
      3,
    );
  });
});

// evidencebook#2597: the holder says the card leaves deals out, so the page claims nothing about all of the holder's deals.
describe("a card that leaves deals out (input.incomplete, #2597)", () => {
  const deals = (name: string, extra: Json = {}): string => {
    const div = document.createElement("div");
    expect(
      renderHistoryView(
        { ...clone(cases[name]!), page: "deals", ...extra },
        div,
      ),
    ).toBe(true);
    return (div.textContent ?? "").replace(/\s+/gu, " ");
  };

  const seal = (name: string, extra: Json = {}): string | null => {
    const div = document.createElement("div");
    renderHistoryView({ ...clone(cases[name]!), page: "deals", ...extra }, div);
    return (
      div
        .querySelector('[data-history="hero"] [data-seal]')
        ?.getAttribute("data-seal") ?? null
    );
  };

  it("draws no Done seal, and keeps the waiting and not-as-agreed seals", () => {
    expect(seal("card-yours-final-terms")).toBe("done");
    expect(seal("card-yours-final-terms", { incomplete: true })).toBeNull();
    expect(seal("card-yours-v1", { incomplete: true })).toBe("waiting");
    expect(seal("card-yours", { incomplete: true })).toBe("not_as_agreed");
  });

  it("counts the card's deals and drops the Done seal line", () => {
    expect(deals("card-yours-final-terms")).toContain(
      "Every deal went as agreed",
    );
    const text = deals("card-yours-final-terms", { incomplete: true });
    expect(text).toContain("1 deal on this card: all met");
    expect(text).not.toContain("Every deal went as agreed");
  });

  it("says several deals on this card, and keeps a waiting or not-as-agreed seal", () => {
    const waiting = deals("card-yours-v1", { incomplete: true });
    expect(waiting).toContain("5 deals on this card:");
    expect(waiting).toContain("Still open: not every deal is settled yet");
    const bad = deals("card-yours", { incomplete: true });
    expect(bad).toContain("11 deals on this card:");
    expect(bad).toContain("Didn't go as agreed");
  });

  it("with no deal counted says none on this card yet, not that there are none", () => {
    const text = deals("card-yours-empty", { incomplete: true });
    expect(text).toContain("No deals on this card yet");
    expect(text).not.toContain("There are no deals in this store yet");
  });

  it("is only the deals page's member, and only true", () => {
    const reasons = (input: Json): readonly string[] => {
      const b = buildHistoryView(input);
      return b.ok ? [] : b.reasons;
    };
    const own = clone(cases["card-yours"]!);
    expect(reasons({ ...own, incomplete: true }).join("\n")).toContain(
      "input.incomplete",
    );
    expect(
      reasons({ ...own, page: "deals", incomplete: false }).join("\n"),
    ).toContain("input.incomplete");
    const theirs = { ...clone(cases["card-theirs"]!), incomplete: true };
    expect(reasons(theirs).join("\n")).toContain("input.incomplete");
  });
});
