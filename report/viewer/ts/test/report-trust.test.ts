// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// "How you can trust this report" (capsule-viewer#556, step C): the trust
// section every contract-report grouping draws, and the judge-calibration
// section that sits above it. The states come from one checks list, a check
// is shown passed only when this page's verifier ran it, the line under the statement
// follows the copy (private: the reader's zone, named; shared: UTC; a page
// that ran no script claims no check), and the core strip stays first in its region.

import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import type { BundleVerificationResult } from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import {
  contractReportWords,
  DEFAULT_WORDS,
} from "../src/contract-report-wording.js";
import {
  CHECK_STATES,
  checkedLine,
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
  none: "○ none in this file",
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

  it("maps the witness status to the five states", () => {
    expect(states("verified")).toBe("passed");
    expect(states("invalid")).toBe("failed");
    expect(states("not-checked")).toBe("reported");
    // No receipt in the file reads "none in this file", not a check left undone (Sherlock2, #1454 F3).
    expect(states("absent")).toBe("none");
    expect(states(undefined)).toBe("not-checked");
  });

  it("reads a file that carries a witness chain this page does not check as not checked, never none (a parent log's)", () => {
    const state = trustChecks(
      [
        line("judge"),
        line("witness", { witness: "absent", witnessEvidenceCarried: true }),
        line("verifier"),
      ],
      verifiedWith("valid"),
      W,
    ).find((c) => c.key === "witness")!.state;
    expect(state).toBe("not-checked");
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

describe("a host pack that copied an earlier locked line", () => {
  it("still loads, and the page says today's words", async () => {
    const copied = JSON.parse(
      readFileSync(
        resolve(process.cwd(), "src/wording/contract-report-outcomes.en.json"),
        "utf8",
      ),
    ) as { entries: Record<string, string> };
    copied.entries["prov.witness.about"] = "The checkpoint: {facts}.";
    copied.entries["front.cal.h"] = "Our blind checks";
    const pack = JSON.stringify(copied);
    const words = await contractReportWords("lines", {
      pack,
      sha256: createHash("sha256").update(pack).digest("hex"),
    });
    expect(words.t("prov.witness.about", { facts: "size 1" })).toBe(
      "Checkpoint: size 1.",
    );
    // The pack was taken, not refused: its own heading is used.
    expect(words.t("front.cal.h")).toBe("Our blind checks");
  });
});

describe("the line under a report's trust statement (#1299)", () => {
  const at = new Date("2026-11-28T18:30:00Z");

  it("says the seals are unchanged and signed only when this page's check passed", () => {
    expect(checkedLine("passed", { checkedAt: at })).toContain(
      "Checked by this page",
    );
    expect(checkedLine("passed")).toBe(
      "This report's sealed results are unchanged and signed by the keys named in it. Not that the judgement was right, that items outside its scope were met, or who owns each key.",
    );
  });

  it("a page whose verifier did not run claims no check, whatever time the host gives", () => {
    const text = checkedLine("not-run", { checkedAt: at })!;
    expect(text.startsWith("This page has not checked the seals.")).toBe(true);
    expect(text).not.toContain("Checked by this page");
  });

  it("adds nothing to a statement that already says the check failed or did not finish", () => {
    expect(checkedLine("unfinished", { checkedAt: at })).toBeUndefined();
  });

  it("a shared copy says once what it leaves out, after any line, and prints named UTC (D1, #1170)", () => {
    const note = "This copy leaves out names, payees and contact.";
    for (const check of ["passed", "not-run", "unfinished"] as const) {
      const text = checkedLine(check, { checkedAt: at, copy: "shared" })!;
      expect(text.endsWith(note)).toBe(true);
      expect(text.split(note)).toHaveLength(2);
    }
    // A report is made to send: its shared copy says named UTC in any browser zone.
    const said = checkedLine("passed", { checkedAt: at, copy: "shared" })!;
    expect(said).toContain("Checked by this page Nov 28, 2026, 18:30 UTC");
    // A case-set copy says what it carries (#2416 A), by its own carried count.
    const says = (carried: "none" | "some" | "all") =>
      checkedLine("passed", {
        checkedAt: at,
        copy: "shared",
        caseSet: true,
        carried,
      });
    expect(says("none")).toContain(
      "leaves out the conversation text, and with it the names and contact details",
    );
    expect(says("all")).toContain(
      "keeps the conversation text as it was judged, including any names and contact details",
    );
    expect(says("some")).toContain(
      "keeps the conversation text of some cases and leaves it out for the rest",
    );
    expect(says("all")).not.toContain("names, payees and contact");
    // A report over cases takes no deal sentence, whatever its layout (#3241).
    const over = checkedLine("passed", {
      checkedAt: at,
      copy: "shared",
      cases: true,
      carried: "none",
    });
    expect(over).toContain("leaves out the conversation text");
    expect(
      checkedLine("passed", { checkedAt: at, copy: "shared", cases: true }),
    ).not.toContain("leaves out");
    // A report over no case keeps the old note, with a stray day or not.
    expect(
      checkedLine("passed", {
        checkedAt: at,
        copy: "shared",
        cases: false,
        caseSet: true,
      }),
    ).toContain("names, payees and contact");
    // A page that is not a case set keeps the old note.
    expect(
      checkedLine("passed", { checkedAt: at, copy: "shared", carried: "all" }),
    ).toContain("names, payees and contact");
    // A case-set page says the time is this copy's own (#2416 I); others keep the line.
    expect(
      checkedLine("passed", {
        checkedAt: new Date("2026-11-28T18:30:00Z"),
        copy: "shared",
        caseSet: true,
      }),
    ).toMatch(/^This copy was checked by this page Nov 28, 2026, 18:30 UTC:/u);
  });

  it("a shared report's checked line is the same text in a UTC and an Asia/Tokyo browser; a private one differs (D1, #1170)", () => {
    // 22:47 UTC is already the next day in Tokyo, so a line that used the
    // reader's zone cannot read the same in both.
    const late = new Date("2026-12-04T22:47:00Z");
    const zone = process.env["TZ"];
    const lineIn = (tz: string, copy: "private" | "shared"): string => {
      process.env["TZ"] = tz;
      return checkedLine("passed", { checkedAt: late, copy })!;
    };
    try {
      const utc = lineIn("UTC", "shared");
      expect(utc).toContain("Checked by this page Dec 4, 2026, 22:47 UTC:");
      expect(lineIn("Asia/Tokyo", "shared")).toBe(utc);
      const own = lineIn("Asia/Tokyo", "private");
      expect(own).not.toContain(" UTC:");
      expect(own).toMatch(/GMT\+9/u);
    } finally {
      if (zone === undefined) delete process.env["TZ"];
      else process.env["TZ"] = zone;
    }
  });

  it("a private copy names the reader's zone", () => {
    // Intl names the zone ("UTC", "CST", "GMT+1", ...): a time is never bare.
    expect(copyTime(at, "private")).toMatch(/[A-Za-z]{3,}|GMT[+-]\d/u);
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
  it("draws the heading, pills and rows from one list, and the core strip stays first in its region", async () => {
    const root = await page(file);
    const strip = root.querySelector<HTMLElement>("[data-core-strip]")!;
    // The strip opens its own region, after the banner (#1282).
    expect(root.querySelector('[data-region="L0-strip"]')!.firstChild).toBe(
      strip,
    );
    const section = root.querySelector('[data-section="trust"]')!;
    expect(section.querySelector("h2")!.textContent).toBe(
      "How you can trust this report",
    );
    // No tally of rows by state: each row says its own checks, and the counts line is their sum (#1457 F5).
    expect(section.querySelector(".trust-pill")).toBeNull();
    const line = root.querySelector<HTMLElement>(
      '[data-section="check-counts"]',
    )!;
    for (const key of ["passed", "failed", "notChecked"]) {
      // The records row says the two lines; the witness and judge rows their own check.
      const word = key === "notChecked" ? "not checked" : key;
      const inLines = [...section.querySelectorAll("[data-count-line]")].reduce(
        (n, said) =>
          n +
          Number(
            new RegExp(`(\\d+) ${word}`, "u").exec(said.textContent!)?.[1] ?? 0,
          ),
        0,
      );
      const sum = [
        ...section.querySelectorAll<HTMLElement>(".trust-counts"),
      ].reduce((n, said) => n + Number(said.dataset[key]), inLines);
      expect(String(sum)).toBe(line.dataset[key]);
    }
    // A row that did not pass counts its own check, not the records row for it.
    for (const row of section.querySelectorAll(
      '[data-trust-row="witness-receipts"], [data-trust-row="judge"]',
    )) {
      const state =
        row.querySelector<HTMLElement>(".trust-state")!.dataset.state;
      const said = row.querySelector<HTMLElement>(".trust-counts")!.dataset;
      if (state !== "passed")
        expect(Number(said.notChecked) + Number(said.failed)).toBeGreaterThan(
          0,
        );
    }
    // The four state words are the issue's, nothing else marks a state.
    for (const word of section.querySelectorAll(".trust-state"))
      expect(Object.values(STATE_WORDS)).toContain(word.textContent);
  });

  it("says what the reported chip means once, and only where a row shows it (#2995 B)", async () => {
    const root = await page(file);
    const section = root.querySelector('[data-section="trust"]')!;
    const shown = [...section.querySelectorAll("p.trust-text")].filter(
      (p) =>
        p.textContent ===
        "Reported, not checked here: the report states it, and this page did not check it.",
    );
    const reported = section.querySelector(
      '.trust-state[data-state="reported"]',
    );
    expect(shown).toHaveLength(reported === null ? 0 : 1);
  });

  it("shows nothing passed that this page did not run (V12): no strict result, no passed row", async () => {
    const root = await page(file);
    const records = root.querySelector(
      '[data-trust-row="producer-signatures"] .trust-state',
    )!;
    expect(records.getAttribute("data-state")).not.toBe("passed");
  });

  it("claims no check under the statement when the check could not finish (these fixtures' records are unsigned)", async () => {
    const own = await page(file);
    expect(own.querySelector("[data-banner-checked]")).toBeNull();
    const shared = await page(file, {
      checkedAt: new Date("2026-11-28T18:30:00Z"),
      copy: "shared",
    });
    expect(shared.querySelector("[data-banner-checked]")!.textContent).toBe(
      "This copy leaves out names, payees and contact.",
    );
    expect(shared.querySelector(".trust-close")).toBeNull();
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
    expect(cal.textContent).toContain("No blind check sealed in this file.");
    expect(cal.textContent).not.toMatch(/human|a person/iu);
  });

  it("holds the file's keys and hashes in Technical details' About rows only, never in the trust section (#693)", async () => {
    const root = await page(file);
    expect(
      root.querySelectorAll(
        "[data-technical-details] [data-about] [data-anchor]",
      ).length,
    ).toBeGreaterThan(0);
    expect(
      root.querySelectorAll('[data-section="trust"] [data-anchor]'),
    ).toHaveLength(0);
    // The old "Check this report yourself" card and the trust section's row are gone.
    expect(
      root.querySelectorAll('[data-section="check-yourself"]'),
    ).toHaveLength(0);
    expect(root.querySelectorAll('[data-trust-extra="yourself"]')).toHaveLength(
      0,
    );
  });

  it("the strip prints its time in the copy's zone, named, never the bundle's bare ISO text (D1, #593)", async () => {
    const sharedKicker = (await page(file, { copy: "shared" })).querySelector(
      "[data-core-kicker]",
    )!.textContent!;
    // A shared copy's time is named UTC (Steven D1, evidencebook#1170).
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
    // The first screen holds no hash; its evidence fold is the technical
    // receipt (actionstate#3307), so the page proper is what is walked.
    expect(root.querySelector(".cv-first")?.textContent ?? "").not.toMatch(
      /[0-9a-f]{16}/u,
    );
    const walker = document.createTreeWalker(
      root.querySelector(".cv-first-body") ?? root,
      NodeFilter.SHOW_TEXT,
    );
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

  it("with a host verifier hint, one 'Re-check this file' line carries the command, in Technical details, and nothing else names a tool (#600, #693)", async () => {
    const { bundle } = await sealEvidenceBundle(fixture(file));
    const root = document.createElement("main");
    const hint = "capsulectl verify --bundle <file>";
    await renderEvidenceGraph(bundle, root, undefined, { verifierHint: hint });
    const lines = root.querySelectorAll("[data-recheck]");
    expect(lines).toHaveLength(1);
    expect(lines[0]!.closest("[data-technical-details]")).not.toBeNull();
    expect(lines[0]!.querySelector("b")!.textContent).toBe(
      "Re-check this file:",
    );
    expect(root.querySelectorAll("[data-verifier-hint]")).toHaveLength(1);
    expect(root.querySelector("[data-verifier-hint]")!.textContent).toBe(hint);
    expect(root.querySelectorAll('[data-section="for-checkers"]')).toHaveLength(
      0,
    );
    // Nothing in the trust section names a tool.
    const trust = root.querySelector('[data-section="trust"]')!;
    expect(trust.textContent).not.toMatch(
      /capsulectl|agent-action-capsule|capsule-viewer/u,
    );
  });

  it("with no host hint, no re-check line is drawn, and 'Verified by' still says who ran the checks (#600, #693)", async () => {
    const root = await page(file);
    expect(root.querySelectorAll("[data-recheck]")).toHaveLength(0);
    expect(root.querySelectorAll("[data-verifier-hint]")).toHaveLength(0);
    const about = root.querySelector("[data-technical-details] [data-about]")!;
    expect(
      [...about.querySelectorAll("dt")].map((dt) => dt.textContent),
    ).toContain("Verified by");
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

it("some test report has a reported row, so the chip's meaning is exercised", async () => {
  const root = await page("compliance-bundle.json");
  expect(
    root.querySelector('.trust-state[data-state="reported"]'),
  ).not.toBeNull();
});
