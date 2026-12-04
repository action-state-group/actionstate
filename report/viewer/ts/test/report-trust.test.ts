// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// "How you can trust this report" (capsule-viewer#556, step C): the trust
// section every contract-report grouping draws, and the judge-calibration
// section that sits above it. The states come from one checks list, a check
// is shown passed only when this page's verifier ran it, the closing line
// follows the copy (private: the reader's zone, named; shared: UTC; a page
// that ran no script claims no check), and the core strip stays first.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import type { BundleVerificationResult } from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "../src/browser.js";
import { DEFAULT_WORDS } from "../src/contract-report-wording.js";
import {
  CHECK_STATES,
  closingLine,
  copyTime,
  recordsState,
  trustChecks,
} from "../src/report-trust.js";
import type { ProvenanceLine } from "../src/report-provenance.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

const W = DEFAULT_WORDS.lines;
const STATE_WORDS: Record<string, string> = {
  passed: "✓ passed",
  reported: "◐ reported, not checked here",
  "not-checked": "○ not checked here",
  failed: "✗ failed",
};

const claimResult = (status: "pass" | "withheld" | "fail") => ({
  status,
  findings: [],
});

/** Only the members `recordsState` reads: the strict verifier's verdict and claims. */
function verifiedWith(
  strict: "none" | "valid" | "invalid",
  claims: readonly ("pass" | "fail" | "withheld")[] = ["pass", "pass", "pass"],
): BundleVerificationResult {
  return {
    ...(strict === "none"
      ? {}
      : {
          strict: {
            verdict: strict === "valid" ? "VALID" : "INVALID",
            claims: claims.map((status, i) => ({
              name: `claim-${i}`,
              status,
              findings: [],
            })),
          },
        }),
  } as unknown as BundleVerificationResult;
}

const line = (
  key: ProvenanceLine["key"],
  extra: Partial<ProvenanceLine> = {},
): ProvenanceLine => ({
  key,
  label: key,
  text: `${key} text`,
  brief: key,
  state: "stated",
  ...extra,
});

describe("the records check", () => {
  it("is passed only when the strict verifier ran and every one of its claims passed", () => {
    expect(recordsState(verifiedWith("valid"))).toBe("passed");
  });
  it("is not checked when this runtime ran no strict check, never passed", () => {
    expect(recordsState(verifiedWith("none"))).toBe("not-checked");
    expect(recordsState(verifiedWith("valid", []))).toBe("not-checked");
  });
  it("is failed when any claim failed, whichever it is (an invalid record signature, a checkpoint that does not authenticate)", () => {
    expect(recordsState(verifiedWith("valid", ["pass", "fail", "pass"]))).toBe(
      "failed",
    );
  });
  it("does not read the overall verdict: INVALID with every record claim passing is a failed witness, which the witness row says", () => {
    expect(recordsState(verifiedWith("invalid", ["pass"]))).toBe("passed");
  });
  it("is not checked when a claim is withheld, such as unsigned records, and never passed", () => {
    expect(
      recordsState(verifiedWith("valid", ["pass", "withheld", "pass"])),
    ).toBe("not-checked");
  });
});

describe("the checks list", () => {
  const states = (witness: ProvenanceLine["witness"]) =>
    trustChecks(
      [
        line("judge"),
        line("witness", witness === undefined ? {} : { witness }),
        line("verifier"),
      ],
      verifiedWith("valid"),
      W,
    ).find((c) => c.key === "witness")!.state;

  it("maps the witness status to the four states", () => {
    expect(states("verified")).toBe("passed");
    expect(states("invalid")).toBe("failed");
    expect(states("not-checked")).toBe("reported");
    expect(states("absent")).toBe("not-checked");
    expect(states(undefined)).toBe("not-checked");
  });

  it("shows a judge the bundle states as reported, never passed", () => {
    const judge = (state: ProvenanceLine["state"]) =>
      trustChecks(
        [line("judge", { state }), line("verifier")],
        verifiedWith("valid"),
        W,
      ).find((c) => c.key === "judge")!.state;
    expect(judge("stated")).toBe("reported");
    expect(judge("mixed")).toBe("reported");
    expect(judge("withheld")).toBe("not-checked");
    expect(judge("not-stated")).toBe("not-checked");
  });

  it("names the code that ran the records check in that row", () => {
    const records = trustChecks(
      [line("verifier", { text: "this page's code ran it" })],
      verifiedWith("valid"),
      W,
    ).find((c) => c.key === "records")!;
    expect(records.state).toBe("passed");
    expect(records.ran!.text).toBe("this page's code ran it");
  });
});

describe("the records row's sentence", () => {
  const textFor = (v: BundleVerificationResult): string =>
    trustChecks([line("verifier")], v, W).find((c) => c.key === "records")!
      .text;
  it("says the page did not check the records only when no strict check ran", () => {
    expect(textFor(verifiedWith("none"))).toContain(
      "did not check the records",
    );
  });
  it("says a check could not be completed when the strict verifier ran and withheld a claim", () => {
    const text = textFor(verifiedWith("valid", ["pass", "withheld"]));
    expect(text).toContain("could not finish at least one check");
    expect(text).not.toContain("did not check the records");
  });
});

describe("the closing line", () => {
  const at = new Date("2026-11-28T18:30:00Z");

  it("states the sealed results as unchanged and signed only when the records check passed", () => {
    const sealed = "sealed results are unchanged and signed";
    expect(closingLine(W, {}, "passed")).toContain(sealed);
    expect(closingLine(W, { checkedAt: at }, "passed")).toContain(sealed);
    for (const state of ["not-checked", "reported", "failed"] as const)
      for (const options of [
        {},
        { checkedAt: at },
        { copy: "shared" as const },
      ]) {
        const text = closingLine(W, options, state);
        // The line a not-checked page prints says what a check WOULD show.
        expect(text.startsWith("This report's sealed results"), state).toBe(
          false,
        );
      }
  });

  it("no line for an unfinished or absent check predicts how the check would turn out", () => {
    for (const partial of [false, true])
      for (const options of [{}, { copy: "shared" as const }]) {
        const text = closingLine(W, options, "not-checked", partial);
        expect(text).not.toMatch(/would show/u);
        if (!partial) expect(text).toContain("shows whether");
      }
  });

  it("a page that did not check the records says so and points at the check it could run", () => {
    const text = closingLine(W, { checkedAt: at }, "not-checked");
    expect(text.startsWith("This page did not check the records.")).toBe(true);
    expect(text).toContain("Check it yourself");
    expect(text).not.toContain("Checked by this page");
  });

  it("a verifier that ran but could not finish says so: it does not show the records unchanged, and says what a full check would show", () => {
    for (const options of [
      {},
      { checkedAt: at },
      { copy: "shared" as const },
    ]) {
      const text = closingLine(W, options, "not-checked", true);
      expect(text.startsWith("This page could not finish its check")).toBe(
        true,
      );
      expect(text).toContain("could not finish its check of the records");
      expect(text).toContain("does not show them as unchanged or signed");
      expect(text).not.toContain("did not check the records");
    }
  });

  it("the closing line and the records row agree on a withheld claim", () => {
    const [records] = trustChecks(
      [line("verifier")],
      verifiedWith("valid", ["pass", "withheld"]),
      W,
    );
    expect(records!.partial).toBe(true);
    const none = trustChecks([line("verifier")], verifiedWith("none"), W)[0]!;
    expect(none.partial).toBeUndefined();
  });

  it("a page whose check failed says the results may have been changed, never the passed line", () => {
    const text = closingLine(W, { checkedAt: at }, "failed");
    expect(text).toContain("may have been changed");
    expect(text).not.toContain("unchanged and signed");
  });

  it("a passed check names its time: a shared copy prints UTC", () => {
    const text = closingLine(W, { checkedAt: at, copy: "shared" }, "passed");
    expect(text).toContain("Checked by this page");
    expect(text).toContain("UTC");
    expect(text).toContain("18:30");
    expect(text).toContain("leaves out names, payees and contact");
    // Both shared lines limit the same claims: the checked line plus the tail.
    const body = closingLine(W, { checkedAt: at }, "passed").split(": ")[1]!;
    expect(
      text.endsWith(`${body} ${W.t("front.trust.close.shared-tail")}`),
    ).toBe(true);
  });

  it("a shared copy that did not pass says what it leaves out too", () => {
    for (const state of ["not-checked", "failed"] as const)
      expect(closingLine(W, { copy: "shared" }, state)).toContain(
        "leaves out names, payees and contact",
      );
  });

  it("a private copy names the reader's zone", () => {
    const text = copyTime(at, "private");
    // Intl names the zone ("UTC", "CST", "GMT+1", ...): a time is never bare.
    expect(text).toMatch(/[A-Za-z]{3,}|GMT[+-]\d/u);
    expect(closingLine(W, { checkedAt: at }, "passed")).toContain(
      "Checked by this page",
    );
  });
});

// ---- the section on real pages, drawn by the full host --------------------

function fixture(name: string): Obj {
  return JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;
}

async function page(
  file: string,
  trust?: { checkedAt?: Date; copy?: "private" | "shared" },
): Promise<HTMLElement> {
  const { bundle } = await sealEvidenceBundle(fixture(file));
  const root = document.createElement("main");
  await renderEvidenceGraph(
    bundle,
    root,
    undefined,
    trust === undefined ? {} : { trust },
  );
  return root;
}

describe.each([
  ["outcome", "outcome-report-bundle.json"],
  ["eu", "compliance-bundle.json"],
])("the %s report", (_name, file) => {
  it("draws the heading, pills and rows from one list, and the core strip stays first", async () => {
    const root = await page(file);
    const strip = root.querySelector<HTMLElement>("[data-core-strip]")!;
    expect(root.querySelector('[data-region="L0"]')!.firstChild).toBe(strip);
    const section = root.querySelector('[data-section="trust"]')!;
    expect(section.querySelector("h2")!.textContent).toBe(
      "How you can trust this report",
    );
    // V6: every pill's count equals the rows in that state.
    for (const state of CHECK_STATES) {
      const rows = section.querySelectorAll(
        `.trust-state[data-state="${state}"]`,
      ).length;
      const pill = section.querySelector(`.trust-pill[data-state="${state}"]`);
      if (rows === 0) expect(pill).toBeNull();
      else {
        const [mark, ...word] = STATE_WORDS[state]!.split(" ");
        expect(pill!.textContent).toBe(`${mark} ${rows} ${word.join(" ")}`);
      }
    }
    // The four state words are the issue's, nothing else marks a state.
    for (const word of section.querySelectorAll(".trust-state"))
      expect(Object.values(STATE_WORDS)).toContain(word.textContent);
  });

  it("shows nothing passed that this page did not run (V12): no strict result, no passed row", async () => {
    const root = await page(file);
    const records = root.querySelector(
      '[data-trust-row="producer-signatures"] .trust-state',
    )!;
    expect(records.getAttribute("data-state")).not.toBe("passed");
  });

  it("ends on the records row's state, never on the host's say-so alone (these fixtures' records are unsigned: the verifier ran and could not finish)", async () => {
    for (const trust of [
      undefined,
      { checkedAt: new Date("2026-11-28T18:30:00Z"), copy: "shared" as const },
    ]) {
      const root = await page(file, trust);
      const close = root.querySelector(".trust-close")!;
      expect(close.getAttribute("data-close")).toBe("partial");
      expect(close.textContent!.startsWith("This page could not finish")).toBe(
        true,
      );
      expect(close.textContent).not.toContain("Checked by this page");
    }
  });

  it("puts the judge-calibration section above the trust section, with no blind check sealed said plainly", async () => {
    const root = await page(file);
    const l1 = root.querySelector<HTMLElement>('[data-region="L1"]')!;
    const cal = l1.querySelector('[data-section="human-checks"]')!;
    const trust = l1.querySelector('[data-section="trust"]')!;
    expect(cal).not.toBeNull();
    expect(
      cal.compareDocumentPosition(trust) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
    expect(cal.textContent).toContain("No blind check sealed in this bundle.");
    expect(cal.textContent).not.toMatch(/human|a person/iu);
  });

  it("holds keys and hashes only in the trust section's own rows (the check-it-yourself row)", async () => {
    const root = await page(file);
    const anchors = root.querySelectorAll(
      '[data-section="trust"] [data-anchor]',
    );
    expect(anchors.length).toBeGreaterThan(0);
    // The old L2 "check yourself" card is gone: the trust row is its only place.
    expect(
      root.querySelectorAll('[data-section="check-yourself"]').length,
    ).toBe(1);
  });

  it("ends on the closing line: it is the last text on the page, after the core's verification section, outside the trust section (#593)", async () => {
    const root = await page(file);
    const close = root.querySelector(".trust-close")!;
    expect(close.closest('[data-section="trust"]')).toBeNull();
    const texts: Text[] = [];
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n !== null; n = walker.nextNode())
      if (
        n.parentElement!.closest("style, script") === null &&
        n.textContent!.trim() !== ""
      )
        texts.push(n as Text);
    expect(close.contains(texts[texts.length - 1]!)).toBe(true);
    const checked = root.querySelector("[data-checked]")!;
    expect(
      checked.compareDocumentPosition(close) & Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("the runtime stamps the time it ran its checks when the host gives none, and keeps a Date the host gives (#595)", async () => {
    expect(
      (await page(file))
        .querySelector(".trust-close")!
        .hasAttribute("data-timed"),
    ).toBe(true);
    const at = new Date("2026-11-28T18:30:00Z");
    expect(
      (await page(file, { checkedAt: at }))
        .querySelector(".trust-close")!
        .hasAttribute("data-timed"),
    ).toBe(true);
  });

  it("the strip prints its time in the copy's zone, named, never the bundle's bare ISO text (D1, #593)", async () => {
    const sharedKicker = (await page(file, { copy: "shared" })).querySelector(
      "[data-core-kicker]",
    )!.textContent!;
    expect(sharedKicker).toMatch(
      /generated [A-Z][a-z]{2} \d{1,2}, \d{4}, \d\d:\d\d UTC/u,
    );
    const privateKicker = (await page(file)).querySelector(
      "[data-core-kicker]",
    )!.textContent!;
    expect(privateKicker).toMatch(/generated .* [A-Z]{2,5}|GMT[+-]\d+/u);
    for (const text of [sharedKicker, privateKicker])
      expect(text).not.toMatch(/\d{4}-\d{2}-\d{2}T\d{2}:\d{2}/u);
  });

  it("draws no hash above the trust section, every toggle open (#594, V5)", async () => {
    const root = await page(file);
    for (let i = 0; i < 4; i++)
      for (const d of root.querySelectorAll("details")) {
        d.open = true;
        d.dispatchEvent(new Event("toggle"));
      }
    const trust = root.querySelector('[data-section="trust"]')!;
    const above: string[] = [];
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n !== null; n = walker.nextNode()) {
      if (n.parentElement!.closest("style, script") !== null) continue;
      if (
        trust.contains(n) ||
        trust.compareDocumentPosition(n) & Node.DOCUMENT_POSITION_FOLLOWING
      )
        break;
      above.push(n.textContent ?? "");
    }
    const m = /(?=[0-9]*[a-f])[0-9a-f]{16,}/u.exec(above.join(" "));
    expect(
      m === null
        ? ""
        : above.join(" ").slice(Math.max(0, m.index - 120), m.index + 30),
    ).toBe("");
  });

  it("with a host verifier hint, 'For checkers' sits in the 'Check it yourself' row: tool line, then the command, then who ran the checks; the core draws no second copy (#600)", async () => {
    const { bundle } = await sealEvidenceBundle(fixture(file));
    const root = document.createElement("main");
    const hint = "capsulectl verify --bundle <file>";
    await renderEvidenceGraph(bundle, root, undefined, { verifierHint: hint });
    const blocks = root.querySelectorAll('[data-section="for-checkers"]');
    expect(blocks).toHaveLength(1);
    const block = blocks[0]!;
    expect(block.closest('[data-trust-extra="yourself"]')).not.toBeNull();
    expect(
      [...block.children].slice(0, 3).map((c) => [c.tagName, c.textContent]),
    ).toEqual([
      ["H4", "For checkers"],
      ["P", "The verifier is capsulectl, the command that checks this file."],
      ["PRE", hint],
    ]);
    expect(root.querySelectorAll("[data-verifier-hint]")).toHaveLength(1);
    // Nothing in the trust section before "For checkers" names a tool.
    const trust = root.querySelector('[data-section="trust"]')!;
    const before: string[] = [];
    const walker = document.createTreeWalker(trust, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n !== null; n = walker.nextNode()) {
      if (block.contains(n)) break;
      before.push(n.textContent ?? "");
    }
    expect(before.join(" ")).not.toMatch(
      /capsulectl|agent-action-capsule|capsule-viewer/u,
    );
  });

  it("with no host hint, 'Check it yourself' still says who ran the checks under 'For checkers', with no tool line or command, and the core adds none (#600)", async () => {
    const root = await page(file);
    const blocks = root.querySelectorAll('[data-section="for-checkers"]');
    expect(blocks).toHaveLength(1);
    expect(blocks[0]!.closest('[data-trust-extra="yourself"]')).not.toBeNull();
    expect(blocks[0]!.querySelector("pre")).toBeNull();
    expect(blocks[0]!.querySelector('[data-prov="verifier"]')).not.toBeNull();
    expect(root.querySelectorAll("[data-verifier-hint]")).toHaveLength(0);
  });

  it("two pages in one document each keep their own hint (the core's copy is decided per page)", async () => {
    const { bundle } = await sealEvidenceBundle(fixture(file));
    const host = document.createElement("div");
    document.body.append(host);
    try {
      const a = document.createElement("main");
      const b = document.createElement("main");
      host.append(a, b);
      for (const root of [a, b])
        await renderEvidenceGraph(bundle, root, undefined, {
          verifierHint: "capsulectl verify --bundle <file>",
        });
      for (const root of [a, b])
        expect(root.querySelectorAll("[data-verifier-hint]")).toHaveLength(1);
    } finally {
      host.remove();
    }
  });
});
