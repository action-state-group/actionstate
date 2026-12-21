// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom

// What the History pages say about sharing (#1391), whose checks a card shows (#872), what an owner row opens to
// (#685), and "About this file" and the not-counted reasons (#1352 F10, F12).

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";

import * as browser from "../src/browser.js";
import {
  buildHistoryView,
  renderHistoryView,
  sha256Hex,
} from "../src/history-view.js";

type Json = Record<string, unknown>;
const cases = (
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "vectors", "history-view", "cases.json"),
      "utf8",
    ),
  ) as { cases: Record<string, Json> }
).cases;
const vector = (name: string): Json => structuredClone(cases[name]!);

function page(input: Json): HTMLElement {
  const div = document.createElement("div");
  expect(renderHistoryView(input, div)).toBe(true);
  return div;
}
const text = (e: Element | null): string => e?.textContent ?? "";
const refusal = (input: Json): string => {
  const built = buildHistoryView(input);
  return built.ok ? "" : built.reasons.join("\n");
};

const SUMMARY = "With anyone who asks: a summary of its checkpoints";
function shares(sharing: Json): string[] {
  const input = vector("mesh-witnessed");
  input["sharing"] = sharing;
  return [...page(input).querySelectorAll('[data-history="shares"] li')].map(
    text,
  );
}

describe("what this node shares (#1391)", () => {
  it("says a setting limited to requesters who sign", () => {
    const lines = shares({
      standard_history: "signed_requesters",
      exchange_corroboration: "signed_requesters",
    });
    expect(lines).toContain(
      "With any node that signs its request: the Service History, how many exchanges it served in each closed week.",
    );
    expect(lines).toContain(
      "With any node that signs its request and asks by an exchange's id: whether this node holds its half (ids and digests only).",
    );
    expect(lines.join(" ")).not.toContain("With anyone: the Service History");
    expect(lines.join(" ")).not.toContain("With any node that asks by");
  });

  it("draws the checkpoint summary only when a stranger is answered checkpoints", () => {
    const summary = (sharing: Json) =>
      shares(sharing).filter((l) => l.startsWith(SUMMARY)).length;
    // No stated list keeps the line (Sherlock2).
    expect(summary({})).toBe(1);
    expect(summary({ stranger_safe: ["checkpoints"] })).toBe(1);
    expect(summary({ stranger_safe: ["history_card/2"] })).toBe(0);
    expect(summary({ stranger_safe: [] })).toBe(0);
    expect(shares({ stranger_safe: [] })).toContain(
      "Nothing goes to a stranger.",
    );
    expect(shares({ stranger_safe: ["checkpoints"] })).toContain(
      "Nothing else goes to a stranger.",
    );
    expect(
      shares({ stranger_safe: ["checkpoints", "history_card/1"] }),
    ).toContain("With anyone who asks, even a stranger: the History Card.");
  });

  it("says a rule of the node may refuse what a stranger asks for", () => {
    const lines = shares({
      stranger_safe: ["checkpoints", "history_card/1"],
      stranger_may_be_refused: true,
    });
    expect(lines).toContain(
      "A stranger may ask for: a summary of its checkpoints, the History Card. A rule of this node may still refuse a request.",
    );
    expect(lines.join(" ")).not.toContain("With anyone who asks");
  });

  it("refuses a may-refuse mark with nothing listed, or one that is not true", () => {
    for (const sharing of [
      { stranger_may_be_refused: true },
      { stranger_safe: [], stranger_may_be_refused: true },
      { stranger_safe: ["checkpoints"], stranger_may_be_refused: false },
    ]) {
      const input = vector("mesh-witnessed");
      input["sharing"] = sharing;
      expect(refusal(input)).toContain("stranger_may_be_refused");
    }
  });

  it("says a verdict given when asked in its own words, not as one sent", () => {
    const lines = shares({ adjudications: "when_asked" });
    expect(lines).toContain(
      "If this node asks a referee to compare two answers, it gives the verdict to a node judged when that node asks.",
    );
    expect(lines.join(" ")).not.toContain(
      "its verdict goes to the node judged",
    );
  });
});

const check = (p: HTMLElement, k: string): string =>
  text(p.querySelector(`[data-check-row="${k}"] .cvh-trust-sub`));
const checked = (name: string, extra: Json): Json => {
  const input = vector(name);
  input["checked"] = { where: "builder", by: "capsulectl verify", ...extra };
  return input;
};

describe("a received card checked by the reader's own agent (#872 item 3)", () => {
  it("shows the signature and witness checks as the reader's verifier's answer, and counts them", () => {
    const p = page(checked("card-theirs", { readers_own: true }));
    expect(check(p, "signature")).toBe("your verifier's answer");
    expect(check(p, "witnessed")).toBe(
      "Checked by your verifier, not by this page",
    );
    // The badge says the same fact with the same mark (#1299).
    const badge = p.querySelector('[data-badge="witnessed"]')!;
    expect(badge.getAttribute("data-state")).toBe("passed");
    expect(text(badge)).toContain("Checked by your verifier");
    expect(text(p.querySelector('[data-history="ran"]'))).toBe(
      "✓ 2 passed · 0 not checked here (from this page's own record)",
    );
    expect(p.querySelector('[data-check-row="signed"]')).toBeNull();
    expect(p.querySelector('[data-check-row="countersigned"]')).toBeNull();
  });

  it("keeps a forwarded card's checks reported by whoever ran them", () => {
    const p = page(checked("card-theirs", {}));
    expect(check(p, "signature")).toBe(
      "reported by capsulectl verify, not checked here",
    );
    expect(text(p.querySelector('[data-history="ran"]'))).not.toContain("✓");
  });

  it("never turns a check that failed or did not run into a pass, and counts a failed one as failed", () => {
    for (const [answer, state, ran] of [
      [
        "fail",
        "failed",
        "✓ 1 passed · 1 failed · 0 not checked here (from this page's own record)",
      ],
      [
        "withheld",
        "not-checked",
        "✓ 1 passed · 1 not checked here (from this page's own record)",
      ],
    ] as const) {
      const input = checked("card-theirs", { readers_own: true });
      const verify = (input["machine"] as Json)["verify"] as Json;
      (verify["checks"] as Json)["witnesses"] = answer;
      delete verify["witness"];
      const p = page(input);
      expect(check(p, "signature")).toBe("your verifier's answer");
      expect(
        p
          .querySelector('[data-check-row="witnessed"]')
          ?.getAttribute("data-state"),
      ).toBe(state);
      expect(text(p.querySelector('[data-history="ran"]'))).toBe(ran);
    }
  });

  it("is refused on the holder's own page and when it is not true", () => {
    expect(refusal(checked("card-yours", { readers_own: true }))).toContain(
      "readers_own",
    );
    expect(refusal(checked("card-theirs", { readers_own: false }))).toContain(
      "readers_own",
    );
  });
});

const rowsOf = (input: Json): Json[] => input["rows"] as Json[];
const ruledRow = (p: HTMLElement): HTMLElement =>
  p.querySelector<HTMLElement>('.cvh-deal[data-result^="ruled"]')!;

describe("what an owner page's rows open to (#685)", () => {
  it("opens a ruled deal with no receipt to the ruling, the record and when the other side signed", () => {
    const row = ruledRow(page(vector("owner-deals-v5")));
    const open = row.querySelector("details.cvh-deal-open")!;
    expect(open.hasAttribute("open")).toBe(false);
    expect(text(open)).toContain("Your side recorded the ruling against you.");
    expect(text(open)).toMatch(/record [0-9a-f]{12}…/u);
    expect(text(open)).toContain("Other side signed the agreement · ");
    expect(row.querySelector('a[data-history="receipt"]')).toBeNull();
    expect(text(open)).not.toContain("receipt");
  });

  it("links the receipt, once, where the input names one", () => {
    const input = vector("owner-deals-v5");
    rowsOf(input)[0]!["receipt"] = "receipt-1.html";
    const row = ruledRow(page(input));
    const links = row.querySelectorAll('a[data-history="receipt"]');
    expect(links).toHaveLength(1);
    expect(links[0]!.closest("details.cvh-deal-open")).not.toBeNull();
    expect(text(links[0]!)).toBe("Open this deal's receipt");
  });

  it("says a ruling for the holder as one", () => {
    const input = vector("owner-deals-v5");
    rowsOf(input)[0]!["result"] = "ruled_for_holder";
    expect(text(ruledRow(page(input)))).toContain(
      "Your side recorded the ruling for you.",
    );
  });

  it("leaves the signing time out when the row has none", () => {
    const input = vector("owner-deals-v5");
    delete rowsOf(input)[0]!["both_sides_signed"];
    const row = ruledRow(page(input));
    expect(row.querySelector('[data-history="other-signed"]')).toBeNull();
  });

  it("says under each trust row what it does not prove", () => {
    const p = page(vector("owner-deals-v5"));
    const trust = (id: string) =>
      text(p.querySelector(`[data-trust-row="${id}"] details`));
    expect(trust("signed")).toContain(
      "Doesn't prove: that they agree with the outcome on your side's line.",
    );
    expect(trust("witnessed")).toContain(
      "Doesn't prove: when each deal happened, only that its record existed by the time of the stamp.",
    );
    expect(trust("deal_report")).toContain(
      "This page reads each deal's outcome; it doesn't re-run each deal's own checks.",
    );
  });
});

describe("a trust row that did not pass (#685)", () => {
  it("claims nothing about what it does or does not prove", () => {
    for (const status of ["fail", "not_run"]) {
      const input = vector("owner-deals-v5");
      for (const c of input["checks"] as Json[])
        if (c["id"] === "witness") {
          c["status"] = status;
          if (status === "not_run") {
            delete c["by"];
            delete c["at"];
          }
        }
      for (const row of rowsOf(input))
        row["witness"] = { state: status === "fail" ? "failed" : "none" };
      const p = page(input);
      expect(
        p
          .querySelector('[data-trust-row="witnessed"]')
          ?.getAttribute("data-state"),
      ).toMatch(/^(failed|not-checked)$/u);
      expect(
        text(p.querySelector('[data-trust-row="witnessed"]')),
      ).not.toContain("only that its record existed");
    }
  });
});

// Both pages that draw "About this file": the shaped page and the bundle module's.
async function modulePage(bundle: string): Promise<HTMLElement> {
  browser.registerPresentation(browser.historyViewModule);
  const root = document.createElement("main");
  document.body.append(root);
  await browser.renderEvidenceGraph(
    JSON.parse(
      readFileSync(
        resolve(process.cwd(), "..", "tests", "testdata", bundle),
        "utf8",
      ),
    ) as unknown,
    root,
  );
  return root;
}

function expectReadableAbout(p: HTMLElement): void {
  const ids = [...p.querySelectorAll(".cvh-deal-ids code")].map(text);
  expect(ids.length).toBeGreaterThan(1);
  // What a reader copies: the ids with a separator between them.
  expect(text(p.querySelector(".cvh-deal-ids"))).toBe(ids.join(", "));
  const raw = [...p.querySelectorAll("details.cvh-raw")];
  expect(raw).toHaveLength(2);
  for (const d of raw) expect(d.hasAttribute("open")).toBe(false);
  const [kind, key] = raw as [Element, Element];
  expect(text(kind.previousElementSibling)).toMatch(
    /^History card, format [1-5]$/u,
  );
  expect(text(kind.querySelector("code"))).toMatch(
    /^standard_history\/[1-5]$/u,
  );
  const full = text(key.querySelector("code"));
  expect(full).toMatch(/^[0-9a-f]{64}$/u);
  expect(text(key.previousElementSibling)).toBe(
    `${full.slice(0, 8)}…${full.slice(-4)}`,
  );
}

describe("About this file (#1352 F10)", () => {
  it("reads in words on the shaped page, with each raw value to open", () => {
    expectReadableAbout(page(vector("card-yours")));
  });

  it("reads the same on the bundle module's page", async () => {
    const root = await modulePage("standard-history/person-own.bundle.json");
    expectReadableAbout(root);
    root.remove();
  });
});

describe("a deal the card does not count says why (#1352 F12)", () => {
  const reasons = (name: string): string[] =>
    [
      ...page(vector(name)).querySelectorAll('[data-history="not-counted"]'),
    ].map(text);

  it("names the window, the shop-purchase rule or the missing time-stamp", () => {
    expect([...reasons("card-yours")].sort()).toEqual([
      "Not counted yet: waiting for a time-stamp.",
      "Not counted: a shop purchase paid up front.",
      "Not counted: outside the window.",
    ]);
  });

  it("never says Not counted with no reason", () => {
    for (const name of Object.keys(cases).filter((n) => n.startsWith("card-")))
      expect(reasons(name)).not.toContain("Not counted.");
  });
});

describe("the Countersigned stamp with nothing checked (#1378)", () => {
  const stamp = (input: Json): string =>
    text(
      page(input).querySelector(
        '[data-badge="countersigned"] .cvh-stamp-state',
      ),
    );

  it("says there is none when the card carries none", () => {
    expect(stamp(vector("card-theirs"))).toBe(
      "○ No countersignature in this card",
    );
  });

  const received = (countersignatures: unknown): Json => {
    const input = vector("card-theirs");
    const machine = input["machine"] as Json;
    const bundle = JSON.parse(machine["text"] as string) as Json;
    bundle["countersignatures"] = countersignatures;
    const changed = JSON.stringify(bundle);
    machine["text"] = changed;
    (machine["verify"] as Json)["bundle_digest"] = sha256Hex(changed);
    return input;
  };

  it("says not checked here when a received card's bundle carries one", () => {
    expect(stamp(received([{}]))).toBe("○ Not checked here");
  });

  it("reads anything but a non-empty list as none", () => {
    for (const value of [[], null, {}])
      expect(stamp(received(value))).toBe("○ No countersignature in this card");
  });

  it("says not checked here when the card carries one nobody checked", () => {
    const input = vector("card-yours-partial-stamps");
    for (const d of Object.values(input["deals"] as Record<string, Json>))
      d["countersigned"] = { state: "not_checked" };
    expect(stamp(input)).toBe("○ Not checked here");
  });
});
