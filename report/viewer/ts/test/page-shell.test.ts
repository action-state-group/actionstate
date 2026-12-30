// SPDX-License-Identifier: BSD-3-Clause
// The page shell every presentation module sits in (capsule-viewer#60): its
// width and padding, the verification pill at the top, and the verification
// page folded into one "How this page was checked" section.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { JSDOM } from "jsdom";
import { describe, expect, it } from "vitest";
import {
  VERIFICATION_BANNER_LINES,
  bundleVerified,
  buildVerificationPageModel,
  verifyBundle,
} from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "../src/browser.js";
import {
  CHECKED_SECTION_TITLE,
  checkedSummaryLine,
  withUnanchoredChecks,
  closureNotFollowed,
  moveClosureToNotChecked,
  SUMMARY_NOT_VERIFIED,
} from "../src/evidence-graph-view.js";

const dom = new JSDOM();
globalThis.document = dom.window.document;
globalThis.HTMLElement = dom.window.HTMLElement;

type Obj = Record<string, unknown>;

const bundle = (): Obj =>
  JSON.parse(
    readFileSync(
      resolve(
        process.cwd(),
        "test",
        "testdata",
        "result-root-bundle.sealed.json",
      ),
      "utf8",
    ),
  ) as Obj;

const shell = readFileSync(
  resolve(process.cwd(), "src", "emitter-shell.html"),
  "utf8",
);

async function render(input: Obj): Promise<HTMLElement> {
  const root = document.createElement("main");
  await renderEvidenceGraph(input, root);
  return root;
}

describe("the page shell", () => {
  it("puts the banner pill above everything else, in the contract's words for the state", async () => {
    // Nothing in this bundle is signed, so its checks pass but some were
    // not run: incomplete, never verified (presentation contract 6.2).
    const root = await render(bundle());
    // On a Result page the banner follows L0 (#605); the bar is still the
    // first thing of the banner, with its details line right after it.
    const bar = root.querySelector<HTMLElement>(".cv-shell-bar")!;
    expect(bar.className).toBe("cv-shell-bar cv-incomplete");
    const pill = bar.querySelector<HTMLElement>("[data-verify]")!;
    expect(pill.dataset.verify).toBe("incomplete");
    expect(pill.dataset.verdict).toBe("incomplete");
    expect(pill.className).toBe("cv-pill");
    expect([
      VERIFICATION_BANNER_LINES.incomplete,
      VERIFICATION_BANNER_LINES.incompleteNoList,
    ]).toContain(pill.textContent);
    // The details line names what was not run, right after the bar.
    const detail = bar.nextElementSibling as HTMLElement;
    expect(detail.hasAttribute("data-banner-detail")).toBe(true);
    expect(detail.textContent).not.toBe("");
    expect(root.querySelector("[data-uncheckpointed-note]")).toBeNull();
  });

  it("says the verification section's counts beside the pill and links down to that section", async () => {
    const root = await render(bundle());
    // On a Result page the banner follows L0 (#605); the bar is still the
    // first thing of the banner, with its details line right after it.
    const bar = root.querySelector<HTMLElement>(".cv-shell-bar")!;
    const folded =
      root.querySelector<HTMLDetailsElement>("details.cv-checked")!;
    // The first screen's counts line is the one place the page says the counts besides this section: no copy in the banner.
    expect(bar.querySelector("[data-verify-summary]")).toBeNull();
    expect(folded.querySelector(":scope > summary")!.textContent).toContain(
      "11 passed · 0 failed · 3 not checked",
    );
    // Never "N of M" (u672 item 1).
    expect(folded.querySelector(":scope > summary")!.textContent).not.toContain(
      " of ",
    );
    const link = bar.querySelector<HTMLAnchorElement>("a.cv-shell-link")!;
    expect(link.textContent).toBe(CHECKED_SECTION_TITLE);
    expect(link.getAttribute("href")).toBe(`#${folded.id}`);
    document.body.append(root);
    expect(folded.open).toBe(false);
    link.click();
    expect(folded.open).toBe(true);
    root.remove();
  });

  it("folds the verification page into one closed section whose line keeps the counts in view", async () => {
    const root = await render(bundle());
    const folded = root.querySelector('[data-region="L2-core"]')!
      .firstElementChild as HTMLDetailsElement;
    expect(folded.tagName).toBe("DETAILS");
    expect(folded.open).toBe(false);
    expect(
      folded.querySelector(':scope > [data-page="verification"]'),
    ).not.toBeNull();
    expect(folded.querySelector(":scope > summary")!.textContent).toBe(
      `Technical details · 11 passed · 0 failed · 3 not checked`,
    );
  });

  it("opens the section, says the bundle did not verify and keeps the refusal for a bundle that did not verify", async () => {
    const edited = JSON.parse(
      JSON.stringify(bundle()).replace(
        '"verdict":"not_met"',
        '"verdict":"met"',
      ),
    ) as Obj;
    const root = await render(edited);
    const pill = root.querySelector<HTMLElement>("[data-verify]")!;
    expect(pill.dataset.verify).toBe("failed");
    expect(pill.dataset.verdict).toBe("invalid");
    expect(pill.textContent).toBe(VERIFICATION_BANNER_LINES.refused);
    // the bar is the core's red callout on any page, with no report's frame,
    // and says the check section's counts beside the verdict
    const bar = root.firstElementChild as HTMLElement;
    expect(bar.className).toBe("cv-shell-bar cv-failed");
    expect(root.classList.contains("cv-shell-chrome")).toBe(false);
    expect(
      bar.querySelector<HTMLElement>("[data-verify-summary]")!.textContent,
    ).toBe("1 check on this page failed · 5 top-level records");
    expect(
      root.querySelector('[data-refusal="unverified-bundle"]'),
    ).not.toBeNull();
    // presentation contract section 9.1, I1: no L0 or L1 on a failed bundle
    expect(root.querySelector('[data-region="L0"]')).toBeNull();
    expect(root.querySelector('[data-region="L1"]')).toBeNull();
    const folded = root.querySelector('[data-region="L2-core"]')!
      .firstElementChild as HTMLDetailsElement;
    expect(folded.open).toBe(true);
    // The ten numbered checks pass; the edited disclosure fails on its own.
    expect(folded.querySelector("summary")!.textContent).toBe(
      `${CHECKED_SECTION_TITLE} · 1 check on this page failed · 5 top-level records`,
    );
  });

  // Sherlock2, #1534: under an unsigned checkpoint interval coverage and membership are withheld (they ran, and rest on a
  // checkpoint nobody signed); the failed page says so in the words used elsewhere, never "not run".
  it("says which checks hold only against an unauthenticated checkpoint on a page that did not verify", async () => {
    const edited = JSON.parse(
      JSON.stringify(bundle()).replace(
        '"verdict":"not_met"',
        '"verdict":"met"',
      ),
    ) as { checkpoint: { cose?: string } } & Obj;
    delete edited.checkpoint.cose;
    const root = await render(edited);
    const folded = root.querySelector('[data-region="L2-core"]')!
      .firstElementChild as HTMLDetailsElement;
    const line = folded.querySelector("summary")!.textContent;
    expect(line).toContain(
      "2 hold only against a checkpoint this page could not authenticate (Interval coverage, Per-record membership)",
    );
    expect(line).not.toContain("not run");
  });
});

describe("the emitter shell's page styles", () => {
  it("gives every page a width and padding through the theme's own tokens", () => {
    expect(shell).toContain("--aac-page-width: 60rem;");
    expect(shell).toContain("--aac-gutter: 1rem;");
    expect(shell).toContain("padding-block: var(--aac-page-pad-block);");
  });

  it("drops a module's own .cv-page width and padding, and lets a card with its own frame keep it", () => {
    expect(shell).toMatch(
      /#app \.cv-page \{\s*max-width: none;\s*margin: 0;\s*padding: 0;\s*\}/u,
    );
    // A report page is one column, as the design target's .wrap (#942).
    expect(shell).toMatch(
      /#app\.cv-shell-chrome \{\s*box-sizing: border-box;\s*max-width: var\(--aac-report-width\);\s*margin-inline: auto;\s*padding: 0 var\(--aac-report-gutter\);\s*\}/u,
    );
    expect(shell).toMatch(/--aac-report-width: 1080px;/u);
    expect(shell).toMatch(/--aac-report-gutter: 28px;/u);
  });

  it("puts a report on a white page, every box's content at one inner padding", () => {
    expect(shell).toMatch(
      /:where\(body:has\(> #app\.cv-shell-chrome\)\) \{\s*background: var\(--aac-bg\);/u,
    );
    // The callout's 6px left border counts toward the box padding.
    expect(shell).toMatch(
      /#app\.cv-shell-chrome :where\(\.cv-shell-bar\) \{[^}]*padding: 0\.75rem calc\(var\(--aac-report-box\) - 1px\) 0\.75rem\s+calc\(var\(--aac-report-box\) - 5px\);/u,
    );
    // The folded check section is a box like the report's own.
    expect(shell).toMatch(
      /#app\.cv-shell-chrome :where\(details\.cv-checked\) \{[^}]*padding: 18px var\(--aac-report-box\);[^}]*border: 1px solid var\(--aac-line\);/u,
    );
  });

  it("draws a failed bundle's bar as a red callout on every page", () => {
    expect(shell).toMatch(
      /:where\(\.cv-shell-bar\.cv-failed\) \{[^}]*border: 1px solid var\(--aac-bad\);[^}]*background: var\(--aac-bad-bg\);/u,
    );
  });

  it("colours the pill and the section from the theme's tokens", () => {
    expect(shell).toMatch(
      /:where\(\.cv-pill\[data-verify="verified"\]\) \{\s*color: var\(--aac-ok\);\s*background: var\(--aac-ok-bg\);/u,
    );
    expect(shell).toMatch(
      /:where\(details\.cv-checked\) \{[^}]*border-top: 1px solid var\(--aac-line\);/u,
    );
  });

  it("is the Go emitter's shell byte for byte", () => {
    expect(
      readFileSync(
        resolve(process.cwd(), "..", "go", "emitter", "shell.html"),
        "utf8",
      ),
    ).toBe(shell);
  });
});

describe("checkedSummaryLine", () => {
  const checks = (pass: number, fail = 0) => [
    ...Array.from({ length: pass }, () => ({ status: "pass" })),
    ...Array.from({ length: fail }, () => ({ status: "fail" })),
  ];

  it("counts a check that holds only against an unauthenticated checkpoint apart from the passes and names it (#542)", () => {
    const named = [
      ...Array.from({ length: 8 }, (_, i) => ({
        name: `check ${i}`,
        status: "pass",
      })),
      { name: "Interval coverage", status: "unanchored" },
      { name: "Per-record membership", status: "unanchored" },
    ];
    expect(
      checkedSummaryLine(true, {
        checks: named,
        records: [1],
        checkLists: { failed: [], notChecked: [] },
      }),
    ).toBe(
      "8 of 10 checks passed, 2 hold only against a checkpoint this page could not authenticate (Interval coverage, Per-record membership) · 1 top-level record",
    );
  });

  it("moves only a passing checkpoint check with the core's finding out of pass; a failure keeps its status (#542)", () => {
    const ten = (coverage: string) => [
      { name: "Bundle digest", status: "pass", result: "ok" },
      { name: "Interval coverage", status: coverage, result: "ok" },
      { name: "Per-record membership", status: "pass", result: "ok" },
    ];
    const found = { findings: ["checkpoint_unverified"] };
    const none = { findings: [] };
    const moved = withUnanchoredChecks(ten("pass"), {
      intervalCoverage: found,
      perRecordMembership: found,
    });
    expect(moved.map((c) => c.status)).toEqual([
      "shown",
      "unanchored",
      "unanchored",
    ]);
    expect(moved[1]!.result).not.toMatch(/passed|not signed/);
    expect(
      withUnanchoredChecks(ten("fail"), {
        intervalCoverage: found,
        perRecordMembership: none,
      }).map((c) => c.status),
    ).toEqual(["shown", "fail", "pass"]);
  });

  it("reads a passing graph closure as not run at closure_depth 0, and leaves a failure or a walked depth alone (#2502)", () => {
    const none = { findings: [] };
    const claims = { intervalCoverage: none, perRecordMembership: none };
    const row = (status: string) => [
      { name: "Graph closure", status, result: "ok" },
    ];
    expect(
      withUnanchoredChecks(row("pass"), claims, 0).map((c) => c.status),
    ).toEqual(["withheld"]);
    expect(withUnanchoredChecks(row("pass"), claims, 0)[0]!.result).toMatch(
      /^not run/,
    );
    expect(
      withUnanchoredChecks(row("pass"), claims, 1).map((c) => c.status),
    ).toEqual(["pass"]);
    expect(
      withUnanchoredChecks(row("pass"), claims).map((c) => c.status),
    ).toEqual(["pass"]);
    expect(
      withUnanchoredChecks(row("fail"), claims, 0).map((c) => c.status),
    ).toEqual(["fail"]);
  });

  it("moves the closure check from the page's checked list to its not-checked list at closure_depth 0 only (#2502)", () => {
    const lists = {
      page: ["digests", "closure", "range"],
      notChecked: ["signatures"],
      failed: [],
    };
    expect(closureNotFollowed({ completeness: { closure_depth: 0 } })).toBe(
      true,
    );
    expect(closureNotFollowed({ completeness: { closure_depth: 1 } })).toBe(
      false,
    );
    expect(closureNotFollowed({})).toBe(false);
    expect(moveClosureToNotChecked(lists)).toEqual({
      page: ["digests", "range"],
      notChecked: ["signatures", "closure"],
      failed: [],
    });
    // A list without the closure check is returned as it is.
    const without = { page: ["digests"], notChecked: [], failed: [] };
    expect(moveClosureToNotChecked(without)).toBe(without);
  });

  it("moves a withheld check only when its one finding is the unverified checkpoint (agent-action-capsule 0.21.0, #1534)", () => {
    const rows = [
      { name: "Interval coverage", status: "withheld", result: "" },
      { name: "Per-record membership", status: "withheld", result: "" },
    ];
    const moved = withUnanchoredChecks(rows, {
      intervalCoverage: {
        findings: ["selection_not_checkable", "checkpoint_unverified"],
      },
      perRecordMembership: { findings: ["checkpoint_unverified"] },
    });
    // A producer selection's interval cannot be checked at all: it did not run, so it stays withheld.
    expect(moved.map((c) => c.status)).toEqual(["withheld", "unanchored"]);
  });

  it("counts the checks and records and names each signature check not run", () => {
    expect(
      checkedSummaryLine(true, {
        checks: checks(10),
        records: [1, 2, 3, 4, 5, 6, 7],
        checkLists: {
          failed: [],
          notChecked: ["checkpoint-signature", "producer-signatures"],
        },
      }),
    ).toBe(
      "10 of 10 checks passed · 7 top-level records · checkpoint signature and producer signatures not checked here",
    );
  });

  it("counts the closure walk once at closure_depth 0: as the numbered check not run, not again as an other check (#2502)", () => {
    const rows = checks(10).map((c, i) =>
      i === 2 ? { ...c, status: "withheld" } : c,
    );
    expect(
      checkedSummaryLine(true, {
        checks: rows,
        records: [1],
        checkLists: { failed: [], notChecked: ["closure"] },
      }),
    ).toBe("9 of 10 checks passed, 1 not run · 1 top-level record");
  });

  it("names a signature check only from the not-checked list, never one that ran or failed (#118)", () => {
    const summary = (
      verified: boolean,
      lists: { failed: string[]; notChecked: string[] },
    ) =>
      checkedSummaryLine(verified, {
        checks: checks(10),
        records: [1],
        checkLists: lists,
      });
    const ids = [
      "checkpoint-signature",
      "producer-signatures",
      "cited-signers",
      "countersignatures",
    ];
    // Strict mode: the producer signatures ran (in neither list), only the
    // checkpoint's did not.
    expect(
      summary(true, { failed: [], notChecked: ["checkpoint-signature"] }),
    ).toBe(
      "10 of 10 checks passed · 1 top-level record · checkpoint signature not checked here",
    );
    expect(summary(true, { failed: [], notChecked: [] })).toBe(
      "10 of 10 checks passed · 1 top-level record",
    );
    expect(
      summary(true, {
        failed: [],
        notChecked: [
          "checkpoint-signature",
          "producer-signatures",
          "countersignatures",
        ],
      }),
    ).toBe(
      "10 of 10 checks passed · 1 top-level record · checkpoint signature, producer signatures and countersignatures not checked here",
    );
    // A signature check that failed is counted as failed, and said nowhere
    // as not checked, whichever other one is not checked.
    expect(
      summary(false, {
        failed: ["producer-signatures"],
        notChecked: ["checkpoint-signature"],
      }),
    ).toBe(
      "1 check on this page failed · 1 top-level record · checkpoint signature not checked here",
    );
    for (const id of ids) {
      expect(summary(true, { failed: [], notChecked: [] })).not.toMatch(
        /signature/,
      );
      expect(summary(false, { failed: [id], notChecked: [] })).not.toMatch(
        /not checked/,
      );
    }
  });

  it("says how many of the numbered checks did not run, so none reads as failed", () => {
    expect(
      checkedSummaryLine(true, {
        checks: [
          ...checks(8),
          { status: "withheld" },
          { status: "not_checked" },
        ],
        records: [1, 2],
        checkLists: { failed: [], notChecked: [] },
      }),
    ).toBe("8 of 10 checks passed, 2 not run · 2 top-level records");
  });

  // A deal or provider receipt (#1027): no count of the numbered checks when none failed, never "N of M checks passed"
  // (u672 item 1, u332 item 2); the unanchored-checkpoint qualification (#542), the record count and a failure stay.
  it("omitCounts: no pass tally, but the checkpoint qualification, the records and a failure stay", () => {
    const model = (statuses: string[]) => ({
      checks: statuses.map((status, i) => ({ status, name: `Check ${i}` })),
      records: [1, 2, 3],
      checkLists: { failed: [], notChecked: [] },
      omitCounts: true,
    });
    expect(
      checkedSummaryLine(true, model([...Array(9).fill("pass"), "withheld"])),
    ).toBe("3 top-level records");
    expect(
      checkedSummaryLine(
        true,
        model([...Array(8).fill("pass"), "withheld", "unanchored"]),
      ),
    ).toBe(
      "1 holds only against a checkpoint this page could not authenticate (Check 9) · 3 top-level records",
    );
    expect(
      checkedSummaryLine(true, model([...Array(9).fill("pass"), "fail"])),
    ).toBe("1 of 10 checks failed · 3 top-level records");
  });

  it("says one record, and counts other checks not run here", () => {
    expect(
      checkedSummaryLine(true, {
        checks: checks(10),
        records: [1],
        checkLists: { failed: [], notChecked: ["witness-receipts"] },
      }),
    ).toBe(
      "10 of 10 checks passed · 1 top-level record · 1 other check not run here",
    );
  });

  it("leads with what failed, and never says passed for a bundle that did not verify", () => {
    expect(
      checkedSummaryLine(false, {
        checks: checks(8, 2),
        records: [1, 2],
        checkLists: { failed: ["closure"], notChecked: [] },
      }),
    ).toBe("2 of 10 checks failed · 2 top-level records");
    expect(
      checkedSummaryLine(false, {
        checks: checks(10),
        records: [1, 2],
        checkLists: {
          failed: ["disclosures", "countersignatures"],
          notChecked: [],
        },
      }),
    ).toBe("2 checks on this page failed · 2 top-level records");
    // Both kinds of failure are named.
    expect(
      checkedSummaryLine(false, {
        checks: checks(8, 2),
        records: [1, 2],
        checkLists: { failed: ["disclosures"], notChecked: [] },
      }),
    ).toBe(
      "2 of 10 checks failed · 1 check on this page failed · 2 top-level records",
    );
    // A page-list failure on a numbered check's ground is counted once.
    expect(
      checkedSummaryLine(false, {
        checks: checks(8, 2),
        records: [1, 2],
        checkLists: { failed: ["closure", "disclosures"], notChecked: [] },
      }),
    ).toBe(
      "2 of 10 checks failed · 1 check on this page failed · 2 top-level records",
    );
    // Checks that did not run are said with a failure too.
    expect(
      checkedSummaryLine(false, {
        checks: [
          ...checks(7, 1),
          { status: "withheld" },
          { status: "withheld" },
        ],
        records: [1, 2],
        checkLists: { failed: [], notChecked: [] },
      }),
    ).toBe("1 of 10 checks failed, 2 not run · 2 top-level records");
    expect(
      checkedSummaryLine(false, {
        checks: [...checks(8), { status: "withheld" }, { status: "withheld" }],
        records: [1, 2],
        checkLists: { failed: [], notChecked: [] },
      }),
    ).toBe(
      `${SUMMARY_NOT_VERIFIED} · 2 of 10 checks not run · 2 top-level records`,
    );
    // A failure outside both counts (a provenance error, say).
    expect(
      checkedSummaryLine(false, {
        checks: checks(10),
        records: [1, 2],
        checkLists: { failed: [], notChecked: [] },
      }),
    ).toBe(`${SUMMARY_NOT_VERIFIED} · 2 top-level records`);
  });
});

// #118: the summary is pinned to the checks that actually ran. AAC's own
// strict vectors run through the real verifier and AAC's page model; each
// signature check is named in the summary exactly when it is in the model's
// not-checked list, never when it ran or failed.
describe("checkedSummaryLine over the checks actually run (#118)", () => {
  const STRICT = JSON.parse(
    readFileSync(
      resolve(
        process.cwd(),
        "test",
        "testdata",
        "aac-vectors",
        "bundle",
        "strict",
        "vectors.json",
      ),
      "utf8",
    ),
  ) as {
    witness_directory: unknown;
    cases: { id: string; bundle: Record<string, unknown> }[];
  };
  const WORDS: Record<string, string> = {
    "checkpoint-signature": "checkpoint signature",
    "producer-signatures": "producer signatures",
    "cited-signers": "cited signers' signatures",
    countersignatures: "countersignatures",
  };

  for (const c of STRICT.cases) {
    it(`${c.id}: the summary names exactly the signature checks not run`, async () => {
      const bundle = structuredClone(c.bundle);
      const verified = await verifyBundle(bundle, {
        strict: true,
        witnessDirectory: STRICT.witness_directory,
      } as never);
      const model = buildVerificationPageModel(bundle, verified, undefined, {
        strict: verified.strict,
      } as never);
      const line = checkedSummaryLine(bundleVerified(verified), model);
      const lists = model.checkLists;
      for (const [id, words] of Object.entries(WORDS)) {
        const named = line.includes(words);
        expect(named, `${id} in ${line}`).toBe(
          (lists.notChecked as readonly string[]).includes(id),
        );
      }
    });
  }

  it("a strict result whose checkpoint verifier could not load: producer signatures ran, the checkpoint's did not, and the summary says only that", async () => {
    // When AAC cannot load the CLL checkpoint verifier its strict verdict
    // withholds the checkpoint (`checkpoint_verifier_unavailable`) and the
    // proofs resting on it carry `checkpoint_unverified`; the node runtime
    // has the verifier, so that result is made from a node one.
    const c = STRICT.cases[0]!;
    const bundle = structuredClone(c.bundle);
    const run = await verifyBundle(bundle, {
      strict: true,
      witnessDirectory: STRICT.witness_directory,
    } as never);
    const strict = {
      ...run.strict!,
      claims: run.strict!.claims.map((claim) =>
        claim.name === "checkpoint"
          ? {
              ...claim,
              status: "withheld" as const,
              findings: ["checkpoint_verifier_unavailable"],
            }
          : claim.name === "interval_coverage" ||
              claim.name === "per_record_membership"
            ? {
                ...claim,
                status: "withheld" as const,
                findings: ["checkpoint_unverified"],
              }
            : claim,
      ),
    };
    const verified = {
      ...run,
      strict,
      intervalCoverage: {
        ...run.intervalCoverage,
        findings: ["checkpoint_unverified"],
      },
      perRecordMembership: {
        ...run.perRecordMembership,
        findings: ["checkpoint_unverified"],
      },
    };
    const model = buildVerificationPageModel(bundle, verified, undefined, {
      strict,
    } as never);
    expect(model.checkLists.page).toContain("producer-signatures");
    expect(model.checkLists.notChecked).toEqual(["checkpoint-signature"]);
    const line = checkedSummaryLine(bundleVerified(verified), model);
    expect(line).toMatch(/ · checkpoint signature not checked here$/u);
    expect(line).not.toContain("producer");
    expect(line).not.toContain("signatures not checked");
  });
});
