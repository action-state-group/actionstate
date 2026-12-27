// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The core on a receipt page (capsule-viewer#489, row 3 of section 7 of
// docs/design/receipt-view-model.md): one check list, drawn by the core,
// with capsulectl's answers in it and attributed; the one witness line the
// core's; the ladder once per page; the receipt pack's record words; the
// checked section as a card; and no record time on a copy made for someone
// else (#482, Sherlock2's u239). A page with no receipt module is unchanged.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { receiptModules, renderReceipt } from "../src/receipt.js";
import { VERIFICATION_BANNER_LINES } from "@action-state-group/agent-action-capsule";
import {
  drawApprovalNotes,
  drawYouChose,
  OWN_COPY_NO_WITNESS_RECEIPT_LINE,
  WITNESS_NOT_CHECKED_LINE,
} from "../src/evidence-graph-view.js";
import {
  DEFAULT_PACKS,
  readWordingPack,
} from "../src/contract-report-wording.js";
import { RECEIPT_RECORD_PACK } from "../src/receipt-core-words.generated.js";

type Obj = Record<string, unknown>;
const data = (name: string): string =>
  readFileSync(
    resolve(process.cwd(), "..", "tests", "testdata", "deal-v1", name),
    "utf8",
  );
const json = (name: string): Obj => JSON.parse(data(name)) as Obj;
const v1Entry = (report: Obj): Obj =>
  (report["extensions"] as Obj[]).find((e) => e["kind"] === "x-deal-v1")!;
const WITHHELD_BANNER =
  "The witness check was made; this page has no witness receipt to show for it.";
const WITHHELD_LINE = "Witness check made, no receipt shown.";
const withWitness = (report: Obj, witnessed: unknown): Obj => {
  v1Entry(report)["witnessed"] = witnessed;
  return report;
};
const VERIFIED = {
  status: "verified",
  witness: "W",
  at: "2026-11-25T14:41:19Z",
};

async function page(
  copy: string,
  report: Obj | undefined,
  options: {
    depth?: "L0" | "L2";
    carrier?: "page" | "report";
    guestRun?: boolean;
    youChose?: readonly string[];
    approvalNotes?: readonly string[];
    trust?: { copy: "shared" };
  } = {},
): Promise<HTMLElement> {
  const registry = createPresentationRegistry();
  for (const module of receiptModules()) registry.register(module);
  const root = document.createElement("main");
  if (options.carrier !== undefined) {
    const carrier = document.createElement("div");
    carrier.setAttribute("data-receipt-carrier", options.carrier);
    carrier.append(root);
    document.body.append(carrier);
  } else document.body.append(root);
  await renderEvidenceGraph(json(`${copy}.bundle.json`), root, undefined, {
    depth: options.depth ?? "L2",
    registry,
    ...(report === undefined ? {} : { verifierReport: report }),
    ...(options.guestRun === true ? { guestRun: true } : {}),
    ...(options.youChose === undefined ? {} : { youChose: options.youChose }),
    ...(options.approvalNotes === undefined
      ? {}
      : { approvalNotes: options.approvalNotes }),
    ...(options.trust === undefined ? {} : { trust: options.trust }),
  });
  return root;
}
const core = (root: HTMLElement): HTMLElement =>
  root.querySelector<HTMLElement>('[data-region="L2-core"]')!;
const headings = (node: ParentNode): (string | null)[] =>
  [...node.querySelectorAll("h4")].map((h) => h.textContent);

describe("one check list, drawn by the core, on a receipt page", () => {
  it("says each check once: the trust rows and the ladder, no 'Checked on this page' or 'Reported by the verifier' list (#693 step 5)", async () => {
    const root = await page("keep-copy", json("keep-copy.verify.json"));
    const section = core(root);
    expect(headings(section)).not.toContain("The ten checks");
    expect(headings(section)).not.toContain("Checked on this page");
    expect(headings(section)).not.toContain("Reported by the verifier");
    expect(headings(section)).not.toContain("Verification");
    expect(section.querySelector('[data-checks="page"]')).toBeNull();
    expect(section.querySelector('[data-checks="capsulectl"]')).toBeNull();
    // The ladder is the one place a check's status and its command are.
    expect(section.querySelector("[data-page-ladder]")).not.toBeNull();
    expect(
      section
        .querySelector('li[data-rung="3"]')
        ?.getAttribute("data-rung-status"),
    ).toBe("PASS");
    // The module's own checklist is the reader's, in plain words with its counts (the v14/v11 mocks, #682); the core's
    // list stays the checker's, in Technical details.
    expect(root.querySelector(".cv-rcpt-proof")).not.toBeNull();
    expect(root.querySelector('[data-cv="verification-details"]')).toBeNull();
    expect(root.querySelector("[data-trust-legend]")).not.toBeNull();
    // The panel's own summary stays, and so does the banner's count, which
    // is the section's.
    expect(root.querySelector("[data-proof]")?.getAttribute("data-proof")).toBe(
      "passed",
    );
    // A deal receipt's banner carries no count (#682): the check list counts what ran and who ran it. The section's own line in
    // Technical details says no count of the numbered checks either, a second tally in the refused "N of M" form (#1027).
    const summary = root.querySelector("[data-verify-summary]")?.textContent;
    expect(summary).toBe("");
    // The v15 section (#693) needs no title of its own over it: Technical details is the disclosure around it.
    expect(
      root.querySelector("[data-checked] > summary, [data-checked] > h4"),
    ).toBeNull();
    expect(root.querySelector("[data-technical-details]")).not.toBeNull();
  });

  it("a withheld verifier answer for a test this page also ran leaves the page's own rung as it is (#693 step 5)", async () => {
    const report = json("keep-copy.verify.json");
    (report["producer_signatures"] as Obj)["status"] = "withheld";
    const root = await page("keep-copy", report);
    // No list says "the verifier did not run this test": the page ran it, and rung 3 says so.
    expect(core(root).querySelector('[data-checks="capsulectl"]')).toBeNull();
    expect(
      core(root)
        .querySelector('li[data-rung="3"]')
        ?.getAttribute("data-rung-status"),
    ).toBe("PASS");
  });

  it("the module's link opens the core's list", async () => {
    const root = await page(
      "keep-copy",
      withWitness(json("keep-copy.verify.json"), VERIFIED),
      { depth: "L0" },
    );
    // The card sits in the module's Technical details as a section (#549); the link opens that disclosure.
    const checked = root.querySelector<HTMLElement>("[data-checked]")!;
    const outer = checked.closest("details")!;
    expect(checked.tagName).toBe("SECTION");
    outer.open = false;
    root
      .querySelector<HTMLElement>(
        '[data-trust-row="witnesses"] a[data-cites-core="witness"]',
      )!
      .click();
    expect(outer.open).toBe(true);
  });

  it("with no report, the core lists no capsulectl answers", async () => {
    const root = await page("keep-copy", undefined);
    const section = core(root);
    expect(section.querySelector('[data-checks="capsulectl"]')).toBeNull();
    expect(section.querySelector('[data-checks="page"]')).toBeNull();
    // An x-deal-v1 copy with no report: the module says it can't check it (#405).
    expect(
      root.querySelector('[data-cannot-check-reason="report_rule"]'),
    ).not.toBeNull();
  });

  it("a receipt drawn on its own, with no core, keeps its own list", async () => {
    const host = document.createElement("div");
    await renderReceipt(json("keep-copy.bundle.json"), host, {
      verifierReport: json("keep-copy.verify.json"),
      depth: "L2",
    });
    // Nine rows (the absent witness time-stamp is the strip's circle alone), and no fact line for the holder's own copy's absent
    // countersignature: the strip says each once (hand run 0.36.0, F1).
    expect(host.querySelectorAll("[data-trust-row]")).toHaveLength(9);
    expect(
      host.querySelectorAll('[data-trust-fact="countersigned"]'),
    ).toHaveLength(0);
    expect(host.querySelector("[data-cites-core]")).toBeNull();
    expect(host.querySelector('[data-rung="witness"]')).not.toBeNull();
  });
});

describe("the one witness line is the core's", () => {
  it("verified: under the banner and in the list, no self-witnessed line, and the stamp links to it", async () => {
    const root = await page(
      "keep-copy",
      withWitness(json("keep-copy.verify.json"), VERIFIED),
    );
    // No witness notice above the headline on a receipt (#682): the Witnessed circle's tip and the list's row say it.
    expect(root.querySelector("[data-witness-notice]")).toBeNull();
    // The file's own log and the holder's book are two things: the banner's details say which is which (#1374).
    const detail = root.querySelector("[data-banner-detail]")!.textContent;
    expect(detail).toContain(
      "The witness's receipt is in your own book, not in this file. \u201cWitnessed\u201d below is your book's time-stamp, as your verifier checked it.",
    );
    expect(detail).not.toContain("only its producer vouches for it");
    // The ball and its words stand before the trust line, and no trust seal character is drawn beside the receipt's own (#1285).
    expect(root.querySelectorAll("[data-trust-glyph]")).toHaveLength(1);
    expect(root.querySelector("[data-trust-word]")).not.toBeNull();
    expect(root.querySelector("[data-trust-seal]")).toBeNull();
    expect(
      root.querySelector('[data-tip-for="witnesses"]')?.textContent,
    ).toMatch(/Witness time-stamp: .+ at /u);
    const section = core(root);
    expect(section.querySelector('[data-witness="self"]')).toBeNull();
    // Said once in L2, as the note of the ladder's rung 7 (#693 step 5; Codex, #493).
    const said = (text: string): number =>
      [...section.querySelectorAll("[data-witness-line]")].filter((n) =>
        n.textContent?.includes(text),
      ).length;
    // The core's line in Technical details says who checked it (#790 item 4, #693 step 5).
    expect(said("checked by your verifier on your own book")).toBe(1);
    expect(
      section
        .querySelector("[data-witness-line]")
        ?.getAttribute("data-witness-line"),
    ).toBe("pass");
    const stamp = root.querySelector('[data-stamp="time_stamped"]')!;
    expect(stamp.getAttribute("data-stamp-state")).toBe("filled");
    expect(
      stamp.querySelector('a[data-cites-core="witness"]')?.getAttribute("href"),
    ).toBe(`#${root.querySelector("[data-checked]")!.id}`);
    // The rung 7 note is that one line; no check-list row says it again.
    expect(
      section.querySelector(
        'ul[data-checks="capsulectl"] [data-check="capsulectl-witnesses"]',
      ),
    ).toBeNull();
    expect(root.querySelector('[data-rung="witness"]')).toBeNull();
  });

  it("failed and withheld are said in capsulectl's voice, and the stamp and the list agree", async () => {
    for (const [witnessed, stampState, rowStatus, line] of [
      [
        { status: "failed", reason: "x" },
        "failed",
        "fail",
        "Your verifier could not confirm the time-stamp on your own book.",
      ],
      [{ status: "withheld" }, "open", "withheld", WITHHELD_LINE],
    ] as const) {
      const root = await page(
        "keep-copy",
        withWitness(json("keep-copy.verify.json"), witnessed),
      );
      const section = core(root);
      const row = section.querySelector("[data-witness-line]");
      expect(row?.textContent).toContain(line);
      // Said once in L2, on rung 7 (Codex, #493; #693 step 5).
      expect(
        [...section.querySelectorAll("[data-witness-line]")].filter((n) =>
          n.textContent?.includes(line),
        ),
      ).toHaveLength(1);
      // A withheld answer is not "self-witnessed": the page says it did not check (hand run of #1444, point 3).
      expect(
        section.querySelector(
          `[data-witness="${witnessed.status === "withheld" ? "not-checked" : "self"}"]`,
        ),
      ).not.toBeNull();
      expect(
        section
          .querySelector("[data-witness-line]")
          ?.getAttribute("data-witness-line"),
      ).toBe(rowStatus);
      // A withheld time-stamp has no Checks row (the strip's circle says it once, hand run 0.36.0 F1): its circle is "not_checked".
      const stampRow = root.querySelector('[data-stamp="time_stamped"]');
      expect(
        stampRow !== null
          ? stampRow.getAttribute("data-stamp-state")
          : root
                .querySelector('[data-badge="witnesses"]')
                ?.getAttribute("data-badge-state") === "not_checked"
            ? "open"
            : null,
      ).toBe(stampState);
      expect(
        root.querySelector('[data-witness-notice="book-witnessed"]'),
      ).toBeNull();
    }
  });

  it("malformed or absent: no book line, the file's notice under the banner", async () => {
    for (const witnessed of [
      undefined,
      { status: "verified", witness: "W" },
      { status: "verified", witness: "W", at: "t" },
      { status: "other" },
    ]) {
      const report = json("keep-copy.verify.json");
      if (witnessed !== undefined) withWitness(report, witnessed);
      const root = await page("keep-copy", report);
      expect(root.querySelector("[data-witness-line] [data-time]")).toBeNull();
      expect(root.textContent).not.toContain("your own book");
      // The file's own notice no longer stands above a receipt's headline (#682); the Witnessed row says it was not checked.
      expect(
        root.querySelector('[data-witness-notice="file-no-receipt"]'),
      ).toBeNull();
      expect(
        root.querySelector('[data-tip-for="witnesses"]')?.textContent,
      ).toContain("not checked here");
      expect(root.textContent).not.toContain("Time-stamped by");
    }
  });

  // The hand run of #1419: "No outside witness has vouched" above a green stamp contradicts it.
  it("on the holder's own receipt a stamp their verifier checked is said at the top and in the row, as checked by it and not by the page", async () => {
    const own = await page(
      "keep-copy",
      withWitness(json("keep-copy.verify.json"), VERIFIED),
    );
    expect(own.querySelector("[data-verify]")!.textContent).toBe(
      VERIFICATION_BANNER_LINES.witnessCheckedByVerifier,
    );
    expect(own.textContent).not.toContain("No outside witness has vouched");
    // The line under it says where the receipt is, and "checked", as the row does.
    expect(own.textContent).not.toContain("as your verifier reported it");
    expect(
      own.querySelector('[data-trust-row="witnesses"]')!.textContent,
    ).toMatch(/checked by your verifier at .*, not by this page/u);
  });

  // Hand run 0.36.0, N1: the verifier was given no witness directory, so it reported the book's witness check as withheld.
  it("a stamp the verifier did not check is said as not checked here at the top, never as no witness having vouched", async () => {
    const own = await page(
      "keep-copy",
      withWitness(json("keep-copy.verify.json"), { status: "withheld" }),
    );
    const top = own.querySelector("[data-verify]")!.textContent;
    // The verifier did make the check, so the banner says that; "not checked here" is for a report with no answer (#1463).
    expect(top).toBe(WITHHELD_BANNER);
    expect(own.textContent).not.toContain("No outside witness has vouched");
    expect(own.textContent).not.toContain("only its producer vouches");
  });

  // #1463: a withheld answer names its reason, on the banner, rung 7 and the Witnessed row, as the verifier's own words.
  it("a withheld answer with a reason says the check was made and why, everywhere the witness is said", async () => {
    const reason = "no witness receipt is held for this checkpoint yet";
    const own = await page(
      "keep-copy",
      withWitness(json("keep-copy.verify.json"), {
        status: "withheld",
        reason,
      }),
      { depth: "L2" },
    );
    // The banner and rung 7 say the check was made, then the report's reason word for word (Sherlock2, Buzz b5a2e2fe).
    expect(own.querySelector("[data-verify]")!.textContent).toBe(
      `${WITHHELD_BANNER} Reason: ${reason}`,
    );
    expect(own.querySelector('[data-rung="7"]')!.textContent).toContain(
      `Witness check made, no receipt shown: ${reason}`,
    );
    const row = own.querySelector('[data-trust-row="witnesses"]')!;
    expect(row.textContent).toContain(
      `witness check made, no receipt shown: ${reason}`,
    );
    expect(row.textContent).not.toContain("this copy carries no witness");
    // The link is the leading words only; the report's reason follows it as text (Sherlock2, #1465 H4).
    const cite = row.querySelector("a[data-cites-core]");
    expect(cite?.textContent).toBe(
      "Witness time-stamp: witness check made, no receipt shown",
    );
    expect(cite?.textContent).not.toContain(reason);
    // Neither the row's state word nor the badge's say "not checked here" of a check that was made (review round 1).
    expect(row.textContent).not.toContain("not checked here");
    expect(row.textContent).toContain("witness check made, no receipt shown");
    expect(
      own.querySelector('[data-badge="witnesses"]')!.textContent,
    ).not.toContain("not checked here");
    // The reason is the report's own value, drawn from its source.
    expect(row.querySelector("[data-src]")).not.toBeNull();
  });

  // #1462: a time-stamp that went through the host's log says so, with the report's own fork and bounds words.
  it("a time-stamp through the host's log says it was the host's log, and what the report says of forks and coverage", async () => {
    const via = "host log";
    const fork = "none: the host's own check, which is not independent";
    const bounds =
      "the log entries up to this checkpoint, not the checkpoint itself";
    for (const prefix of [false, true]) {
      const own = await page(
        "keep-copy",
        withWitness(json("keep-copy.verify.json"), {
          ...VERIFIED,
          via,
          fork_detection: fork,
          ...(prefix ? { at_bounds: bounds } : {}),
        }),
        { depth: "L2" },
      );
      const rung = own.querySelector('[data-rung="7"]')!.textContent ?? "";
      expect(rung).toContain(
        "The witness registered the host's log, not your own book directly.",
      );
      expect(rung.includes("on your own book")).toBe(false);
      expect(rung).toContain(
        `Fork check, as your verifier reported it: ${fork}.`,
      );
      expect(
        rung.includes(
          `This receipt covers only ${bounds}; later entries are not covered.`,
        ),
      ).toBe(prefix);
      const row =
        own.querySelector('[data-trust-row="witnesses"]')!.textContent ?? "";
      expect(row).toContain("host's log");
      // The banner says the same, in Sherlock2's words (Buzz 08e5e680), with or without bounds.
      expect(own.querySelector("[data-verify]")!.textContent).toBe(
        "A witness registered the host's log, not your own book directly.",
      );
      expect(own.querySelector("[data-banner-detail]")!.textContent).toContain(
        "Witnessed below is the host log's time-stamp, as your verifier checked it; what it covers is stated there.",
      );
      // The line at the bottom says the host log's time-stamp too, not the book's (hand run H1).
      expect(own.textContent).toContain(
        "The host log's time-stamp shows it existed by then",
      );
      expect(own.textContent).not.toContain("Your book's time-stamp shows");
      // The drawer does not say the witness stamped the own book directly (review round 1).
      expect(row).toContain("not for your own book directly");
      expect(row).not.toContain("on your own book");
      expect(row).toContain(fork);
      expect(row.includes(bounds)).toBe(prefix);
    }
    // No via: the plain own-book wording stays, with none of the host's.
    const plain = await page(
      "keep-copy",
      withWitness(json("keep-copy.verify.json"), VERIFIED),
      { depth: "L2" },
    );
    expect(plain.textContent).not.toContain("host's log");
    expect(plain.querySelector("[data-verify]")!.textContent).not.toContain(
      "registered the host's log",
    );
  });

  // `deal report --html` with no --witness-directory leaves the field out of the verifier's report altogether.
  it("a verifier report with no witness answer at all is said as not checked here on the holder's own page", async () => {
    const own = await page(
      "keep-copy",
      withWitness(json("keep-copy.verify.json"), undefined),
    );
    // An x-deal-v1 own copy says what the file carries and where the page did not look (#3457).
    expect(own.querySelector("[data-verify]")!.textContent).toBe(
      OWN_COPY_NO_WITNESS_RECEIPT_LINE,
    );
    expect(own.textContent).not.toContain("only its producer vouches");
    // The same report on a page carrier is the file as a recipient has it: its own statement about the file stands.
    const carried = await page(
      "keep-copy",
      withWitness(json("keep-copy.verify.json"), undefined),
      { carrier: "page" },
    );
    expect(carried.textContent).not.toContain(WITNESS_NOT_CHECKED_LINE);
  });

  // Hand run of #1444, point 3: Technical details must not assert an absence the page did not check either.
  it("technical details say the witness was not checked where the verifier gave no answer, and keep the absence where the page checked", async () => {
    for (const witnessed of [undefined, { status: "withheld" }]) {
      const own = await page(
        "keep-copy",
        withWitness(json("keep-copy.verify.json"), witnessed),
        { depth: "L2" },
      );
      const text = own.textContent ?? "";
      expect(text).not.toContain("self-witnessed");
      expect(text).not.toContain("only its producer vouches");
      const rung = own.querySelector('[data-rung="7"]')!;
      expect(rung.getAttribute("data-rung-status")).toBe("NOT_CHECKED");
      // No answer at all says the page did not check; a withheld one is said in capsulectl's voice (#693 step 5).
      expect(rung.textContent).toContain(
        witnessed === undefined
          ? OWN_COPY_NO_WITNESS_RECEIPT_LINE
          : WITHHELD_LINE,
      );
      // Only the line that also says the page did not look in your records speaks of the file's receipts (#3457).
      if (witnessed !== undefined)
        expect(rung.textContent).not.toContain("carries no witness receipt");
    }
    // No report at all, and a copy carried as a page: the page checked the file and found no receipt.
    for (const root of [
      await page("keep-copy", undefined, { depth: "L2" }),
      await page(
        "keep-copy",
        withWitness(json("keep-copy.verify.json"), undefined),
        { carrier: "page", depth: "L2" },
      ),
    ]) {
      const rung = root.querySelector('[data-rung="7"]')!;
      expect(rung.getAttribute("data-rung-status")).toBe("NOT_PRESENT");
      expect(root.textContent).toContain(
        "self-witnessed: no transparency-service receipt",
      );
    }
  });

  // The hosted ARD demo's guest receipt (evidencebook-skills demo/ard/receipt.py): the guest's own keep copy of a
  // guest run, its stamp checked by their verifier.
  it("a guest run's own receipt with a checked stamp takes the same sentence", async () => {
    const root = await page(
      "keep-copy",
      withWitness(json("keep-copy.verify.json"), VERIFIED),
      { guestRun: true },
    );
    expect(root.querySelector("[data-verify]")!.textContent).toBe(
      VERIFICATION_BANNER_LINES.witnessCheckedByVerifier,
    );
  });

  it("every other receipt keeps the words for no witness: no stamp, a page or report copy, the other side's", async () => {
    const others = [
      await page(
        "keep-copy",
        withWitness(json("keep-copy.verify.json"), undefined),
      ),
      await page(
        "keep-copy",
        withWitness(json("keep-copy.verify.json"), VERIFIED),
        { carrier: "page" },
      ),
      await page(
        "counterparty-copy",
        withWitness(json("counterparty-copy.verify.json"), VERIFIED),
      ),
    ];
    for (const root of others)
      expect(root.textContent).not.toContain(
        VERIFICATION_BANNER_LINES.witnessCheckedByVerifier,
      );
  });

  it('a stamped witness row never reads ✓ passed beside "this page can\'t check it" (#823)', async () => {
    const stamped = await page(
      "keep-copy",
      withWitness(json("keep-copy.verify.json"), VERIFIED),
    );
    const row = stamped.querySelector('[data-trust-row="witnesses"]')!;
    expect(row.getAttribute("data-state")).toBe("passed");
    // The opened body says who checked it and what someone sent the file cannot do (the sense of rung.book_witnessed.deal_v1).
    expect(row.textContent).toContain(
      "Your verifier checked this time-stamp on your own book.",
    );
    expect(row.textContent).toContain(
      "someone you send this file to can't check it from the file",
    );
    expect(row.textContent).not.toContain("this page can't check it");
    // A row not checked keeps its own sentence.
    const none = await page(
      "keep-copy",
      withWitness(json("keep-copy.verify.json"), undefined),
    );
    expect(none.querySelector('[data-trust-row="witnesses"]')).toBeNull();
    const notChecked = none.querySelector('[data-badge="witnesses"]')!;
    expect(notChecked.getAttribute("data-badge-state")).not.toBe("passed");
    expect(notChecked.textContent).not.toContain(
      "Your verifier checked this time-stamp",
    );
  });

  it("a keep copy shown as a page or in a report never shows the holder's time", async () => {
    for (const carrier of ["page", "report"] as const) {
      const root = await page(
        "keep-copy",
        withWitness(json("keep-copy.verify.json"), VERIFIED),
        { carrier },
      );
      expect(root.querySelector("[data-witness-line] [data-time]")).toBeNull();
      expect(root.textContent).not.toContain("your own book");
      expect(root.textContent).not.toContain("Time-stamped by");
    }
  });

  it("a counterparty's copy never shows a witness time", async () => {
    const root = await page(
      "counterparty-copy",
      withWitness(json("counterparty-copy.verify.json"), VERIFIED),
    );
    expect(root.querySelector("[data-witness-line] [data-time]")).toBeNull();
    expect(root.textContent).not.toContain("your own book");
    expect(root.textContent).not.toContain("Time-stamped by");
  });
});

describe("the ladder once per page, in the receipt pack's words", () => {
  it("one ladder over every record, none in a record's own view", async () => {
    const root = await page(
      "counterparty-copy",
      json("counterparty-copy.verify.json"),
    );
    for (const d of root.querySelectorAll("details")) {
      (d as HTMLDetailsElement).open = true;
      d.dispatchEvent(new Event("toggle"));
    }
    const ladders = root.querySelectorAll('[data-l3="ladder"]');
    expect(ladders).toHaveLength(1);
    expect(ladders[0]!.closest("[data-page-ladder]")).not.toBeNull();
    expect(root.querySelectorAll('[data-l3="foot"]')).toHaveLength(1);
    const records = root.querySelectorAll("[data-record-page]");
    expect(records.length).toBeGreaterThan(1);
    for (const record of records)
      expect(record.querySelector('[data-l3="ladder"]')).toBeNull();
    const n = records.length;
    const rung1 = ladders[0]!.querySelector('[data-rung="1"]')!;
    // The copy shows a step from a record that is not among its own, so the row says whose it counts (#3754).
    expect(rung1.textContent).toContain(`PASS ${n} of your ${n}`);
  });

  it("keeps each rung's own note, with the records it is about", async () => {
    const root = await page(
      "counterparty-copy",
      json("counterparty-copy.verify.json"),
    );
    const ladder = root.querySelector("[data-page-ladder]")!;
    // Rung 2 notes how many committed members each record disclosed; rung 6
    // why this page does not run it.
    expect(
      ladder.querySelectorAll('[data-rung="2"] [data-rung-note]').length,
    ).toBeGreaterThan(0);
    expect(
      ladder.querySelector('[data-rung="6"] [data-rung-note]')?.textContent,
    ).toBe(
      "this page does not run it: a bundle carries no earlier head to compare against",
    );
  });

  it("says no contract report's Result words on a receipt", async () => {
    const root = await page("keep-copy", json("keep-copy.verify.json"));
    const text = root.textContent ?? "";
    expect(text).not.toContain("record of the month");
    expect(text).not.toContain("the other party's signature over the Result");
    // One name for the witness check on the page: the module's proof rows
    // are not drawn beside the core, and since #494 they use its noun too.
    expect(text).not.toContain("Outside time-stamp");
    expect(text).toContain("Witness time-stamp");
    const rung11 = root.querySelector('[data-l3="ladder"] [data-rung="11"]')!;
    expect(rung11.textContent).toContain(
      "a countersigner's signature over this file",
    );
    // Nobody countersigned this file, so the page does not say one did (#1346).
    expect(rung11.textContent).not.toContain(
      "A countersigner signed this file's records",
    );
  });

  it("the receipt pack's record words are generic record keys, with the same placeholders", () => {
    const pack = readWordingPack(JSON.parse(RECEIPT_RECORD_PACK.pack));
    const generic = DEFAULT_PACKS.generic.entries;
    const slots = (text: string): string[] =>
      [...text.matchAll(/\{(\w+)\}/gu)].map((m) => m[1]!).sort();
    expect(Object.keys(pack.entries).length).toBeGreaterThan(0);
    for (const [key, text] of Object.entries(pack.entries)) {
      // The core names no command on rows 5, 10 and 11 (#1218); a receipt's host does.
      if (/^record\.rung\.(5|10|11)\.check$/u.test(key)) {
        expect(slots(text), key).toEqual([]);
        continue;
      }
      expect(Object.hasOwn(generic, key), key).toBe(true);
      expect(slots(text), key).toEqual(slots(generic[key]!));
    }
  });

  it("the checked section is a card", async () => {
    const root = await page("keep-copy", json("keep-copy.verify.json"));
    expect(root.querySelector("[data-checked]")?.classList).toContain(
      "cv-checked--card",
    );
  });
});

describe("no record time on a copy made for someone else (#482, u239)", () => {
  // Every record time the counterparty copy's records carry.
  const times = (): string[] => {
    const out = new Set<string>();
    const walk = (value: unknown): void => {
      if (typeof value === "string") {
        if (/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?Z$/u.test(value))
          out.add(value);
      } else if (Array.isArray(value)) value.forEach(walk);
      else if (value !== null && typeof value === "object")
        Object.values(value).forEach(walk);
    };
    const bundle = json("counterparty-copy.bundle.json");
    walk(bundle["records"]);
    walk(bundle["disclosures"]);
    return [...out];
  };

  it("the core's record views show none, and say why", async () => {
    const root = await page(
      "counterparty-copy",
      json("counterparty-copy.verify.json"),
    );
    // Open every lazily built record body.
    for (const d of root.querySelectorAll("details")) {
      (d as HTMLDetailsElement).open = true;
      d.dispatchEvent(new Event("toggle"));
    }
    const text = core(root).textContent ?? "";
    const found = times();
    expect(found.length).toBeGreaterThan(0);
    for (const time of found) expect(text).not.toContain(time);
    expect(text).not.toContain('"timestamp"');
    expect(text).not.toContain("seal time");
    expect(
      core(root).querySelector('[data-times="withheld"]')?.textContent,
    ).toBe(
      "Record times are shown only on the holder's own copy. This copy was made for someone else, so the record views here leave them out.",
    );
    expect(core(root).querySelector('[data-exact="as-parsed"]')).toBeNull();
    // The digest check is said of the content as recorded, never of the
    // content shown without its times (Codex, #493).
    expect(text).not.toContain(
      "The content shown matches the digest the record commits to.",
    );
    const said = core(root).querySelectorAll(
      '[data-content-check="digest-times-withheld"]',
    );
    expect(said.length).toBeGreaterThan(0);
    for (const line of said)
      expect(line.textContent).toBe(
        "The content as recorded matches the digest the record commits to. It is shown here with its record times left out, so what is shown is not exactly what the digest covers.",
      );
    expect(
      core(root).querySelector('[data-exact="times-withheld"]'),
    ).not.toBeNull();
  });

  it("the holder's own copy keeps them", async () => {
    const root = await page("keep-copy", json("keep-copy.verify.json"));
    for (const d of root.querySelectorAll("details")) {
      (d as HTMLDetailsElement).open = true;
      d.dispatchEvent(new Event("toggle"));
    }
    expect(core(root).textContent).toContain("seal time");
    expect(core(root).querySelector('[data-times="withheld"]')).toBeNull();
  });
});

describe("a page with no receipt module", () => {
  it("ends on Technical details with one page ladder, and no receipt card (#693)", async () => {
    const root = document.createElement("main");
    document.body.append(root);
    // The default registry carries no receipt module.
    await renderEvidenceGraph(
      json("counterparty-copy.bundle.json"),
      root,
      undefined,
      { depth: "L2", verifierReport: json("counterparty-copy.verify.json") },
    );
    for (const d of root.querySelectorAll("details")) {
      (d as HTMLDetailsElement).open = true;
      d.dispatchEvent(new Event("toggle"));
    }
    expect(headings(root)).not.toContain("The ten checks");
    expect(
      root.querySelectorAll("[data-technical-details] [data-page-ladder]"),
    ).toHaveLength(1);
    const records = root.querySelectorAll("[data-record-page]");
    expect(records.length).toBeGreaterThan(0);
    for (const record of records)
      expect(record.querySelector('[data-l3="ladder"]')).toBeNull();
    expect(root.querySelector(".cv-checked--card")).toBeNull();
    expect(root.querySelector('[data-checks="capsulectl"]')).toBeNull();
    expect(
      root
        .querySelector('[data-region="L2-core"]')
        ?.hasAttribute("data-checked-id"),
    ).toBe(false);
  });
});

describe("every receipt kind this viewer ships takes the core's receipt page", () => {
  it("a provider receipt too (Codex, #493)", async () => {
    const receipt = (name: string): Obj =>
      JSON.parse(
        readFileSync(
          resolve(process.cwd(), "..", "tests", "testdata", "receipt", name),
          "utf8",
        ),
      ) as Obj;
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    const root = document.createElement("main");
    document.body.append(root);
    await renderEvidenceGraph(
      receipt("mesh-provider-selected.bundle.json"),
      root,
      undefined,
      {
        depth: "L2",
        // The provider receipt is drawn for its holder only.
        audience: "keep",
        registry,
        verifierReport: receipt("mesh-provider-selected.verify.json"),
      },
    );
    expect(
      root.querySelector(
        '[data-receipt-module="capsuleviewer.receipt.provider/v0"]',
      ),
    ).not.toBeNull();
    expect(headings(root)).not.toContain("The ten checks");
    expect(root.querySelector("[data-page-ladder]")).not.toBeNull();
    // Its ladder is section 1 of the shared Technical details (#693): every rung a closed row.
    const rows = [
      ...root.querySelectorAll<HTMLDetailsElement>(
        "[data-page-ladder] details.td-rung",
      ),
    ];
    expect(rows.length).toBe(11);
    expect(rows.filter((d) => d.open)).toEqual([]);
    expect(
      root.querySelector('[data-level="L2"] [data-technical-details]'),
    ).not.toBeNull();
    expect(root.textContent).not.toContain("record of the month");
  });
});

// The receipt draws deal.proof.producer_signatures only in the verifier's list, when its answer failed: the words are
// Sherlock2's plain ones (capsule-viewer#913), and the row stays the verifier's failed answer.
describe("a failed producer-signature answer on a receipt (#913)", () => {
  it("says it in plain words, attributed to the verifier, still failed", async () => {
    const report = json("keep-copy.verify.json");
    (report["producer_signatures"] as Obj)["status"] = "fail";
    const root = await page("keep-copy", report);
    const row = core(root).querySelector<HTMLElement>(
      '[data-checks="capsulectl"] [data-check="capsulectl-producer_signatures"]',
    );
    expect(row?.dataset["checkStatus"]).toBe("fail");
    // The label never stands alone on a failed check: the status and the verifier's attribution follow it.
    expect(row?.textContent).toMatch(
      /^Each step is signed by the key that made it: failed, as the verifier reported it\. /u,
    );
    expect(row?.textContent).not.toContain("agent's device");
  });
});

describe("the record words on a mesh payment receipt (#1372)", () => {
  it("rung 10 says the payment's records, and a deal receipt keeps the deal's", async () => {
    const mesh = async (name: string): Promise<Obj> =>
      JSON.parse(
        readFileSync(
          resolve(import.meta.dirname, "../../tests/testdata/receipt", name),
          "utf8",
        ),
      ) as Obj;
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    const root = document.createElement("main");
    document.body.append(root);
    await renderEvidenceGraph(
      await mesh("mesh-payer-selected.bundle.json"),
      root,
      undefined,
      {
        depth: "L2",
        registry,
        verifierReport: await mesh("mesh-payer-selected.verify.json"),
      },
    );
    for (const d of root.querySelectorAll("details")) {
      d.open = true;
      d.dispatchEvent(new Event("toggle"));
    }
    expect(root.textContent).toContain("this payment's own records");
    expect(root.textContent).not.toContain("the deal's own records");
    const deal = await page("keep-copy", json("keep-copy.verify.json"));
    for (const d of deal.querySelectorAll("details")) {
      d.open = true;
      d.dispatchEvent(new Event("toggle"));
    }
    expect(deal.textContent).not.toContain("this payment's own records");
  });
});

// capsule-viewer#1438: the holder's own receipt says what they chose, from evidencebook's you_chose array.
describe("what the holder chose, on their own receipt (#1438)", () => {
  const CHOSE = "you chose Buy <b>anyway</b>";
  const lines = (root: HTMLElement): string[] =>
    [...root.querySelectorAll("[data-you-chose-line]")].map(
      (l) => l.textContent ?? "",
    );
  it("draws one line for each answer under the headline, as text, on the holder's own page", async () => {
    const own = await page("keep-copy", json("keep-copy.verify.json"), {
      youChose: [CHOSE, "you chose Hold"],
    });
    expect(lines(own).map((l) => l.split(" (no act")[0])).toEqual([
      CHOSE,
      "you chose Hold",
    ]);
    expect(own.querySelector("[data-you-chose] b")).toBeNull();
    const headline = own.querySelector("[data-headline]")!;
    expect(headline.nextElementSibling).toBe(
      own.querySelector("[data-you-chose]"),
    );
  });
  it("says no act or payment is sealed only from the page's own state, never from the list", async () => {
    const own = await page("keep-copy", json("keep-copy.verify.json"), {
      youChose: [CHOSE],
    });
    const notStarted =
      own.querySelector<HTMLElement>("[data-headline]")!.dataset["topLine"] ===
      "state.not_started";
    expect(lines(own)[0]!.endsWith("(no act or payment sealed yet)")).toBe(
      notStarted,
    );
  });
  it("draws nothing for an empty list, a missing one or a copy shown to others", async () => {
    for (const youChose of [undefined, [] as string[]]) {
      const own = await page("keep-copy", json("keep-copy.verify.json"), {
        ...(youChose === undefined ? {} : { youChose }),
      });
      expect(own.querySelector("[data-you-chose]")).toBeNull();
    }
    for (const carrier of ["page", "report"] as const) {
      const shown = await page("keep-copy", json("keep-copy.verify.json"), {
        carrier,
        youChose: [CHOSE],
      });
      expect(shown.querySelector("[data-you-chose]")).toBeNull();
      expect(shown.textContent).not.toContain("you chose");
    }
  });
  it("a page still on Not started says no act or payment is sealed yet beside the choice, and a page past it does not", () => {
    const own = { dealV1: true, ownPage: true, shared: false } as never;
    for (const [line, said] of [
      ["state.not_started", true],
      ["settled", false],
    ] as const) {
      const root = document.createElement("main");
      const headline = document.createElement("h2");
      headline.dataset["headline"] = "";
      headline.dataset["topLine"] = line;
      root.append(headline);
      drawYouChose(root, own, [CHOSE]);
      expect(lines(root)).toEqual([
        said ? `${CHOSE} (no act or payment sealed yet)` : CHOSE,
      ]);
    }
  });
  it("a no on the own page still on Not started says 'You said no' and that nothing is recorded; a page past it, or a shared copy, does not", () => {
    const own = { dealV1: true, ownPage: true, shared: false } as never;
    const shared = { dealV1: true, ownPage: true, shared: true } as never;
    const drawn = (line: string, receipt: never, said: boolean | undefined) => {
      const root = document.createElement("main");
      const headline = document.createElement("h2");
      headline.dataset["headline"] = "";
      headline.dataset["topLine"] = line;
      headline.textContent = "Not started";
      root.append(headline);
      drawYouChose(root, receipt, [CHOSE], said);
      return { headline: headline.textContent, lines: lines(root) };
    };
    expect(drawn("state.not_started", own, true)).toEqual({
      headline: "You said no",
      lines: ["No order or payment is recorded."],
    });
    // The answer is not a no: the producer's own line, as before.
    expect(drawn("state.not_started", own, undefined)).toEqual({
      headline: "Not started",
      lines: [`${CHOSE} (no act or payment sealed yet)`],
    });
    // A page past Not started keeps its state (a later yes removes the no).
    expect(drawn("settled", own, true)).toEqual({
      headline: "Not started",
      lines: [CHOSE],
    });
    // A shared copy shows none of it.
    expect(drawn("state.not_started", shared, true).lines).toEqual([]);
  });
  it("draws nothing for an explicitly shared copy, whatever list it is given", async () => {
    const shared = await page("keep-copy", json("keep-copy.verify.json"), {
      youChose: [CHOSE],
      trust: { copy: "shared" },
    });
    expect(shared.querySelector("[data-you-chose]")).toBeNull();
  });
  it("never says on an explicitly shared copy that sellers can match the buyer (#3567)", async () => {
    const own = await page("keep-copy", json("keep-copy.verify.json"), {});
    expect(own.querySelector('[data-else="same-keys"]')).not.toBeNull();
    const shared = await page("keep-copy", json("keep-copy.verify.json"), {
      trust: { copy: "shared" },
    });
    expect(shared.textContent).not.toContain("Sellers you deal with");
  });
});

// capsule-viewer#1466 (Sherlock2's ruling, 2026-12-13): the payer's mesh payment receipt carries the deal's own
// records only, by rule, so a step its report cites that is outside the file reads "not carried in this receipt (by
// design)", never "NOT PRESENT"; and the closure line says it checked links between records. A copy whose own links
// lead nowhere keeps NOT PRESENT.
describe("a step the payer's report cites that this receipt does not carry (#1466)", () => {
  const mesh = (name: string): Obj =>
    JSON.parse(
      readFileSync(
        resolve(import.meta.dirname, "../../tests/testdata/receipt", name),
        "utf8",
      ),
    ) as Obj;
  const draw = async (bundle: Obj): Promise<HTMLElement> => {
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    const root = document.createElement("main");
    document.body.append(root);
    await renderEvidenceGraph(bundle, root, undefined, {
      depth: "L2",
      registry,
      verifierReport: mesh("mesh-payer-selected.verify.json"),
    });
    for (const d of root.querySelectorAll("details")) {
      d.open = true;
      d.dispatchEvent(new Event("toggle"));
    }
    return root;
  };
  const text = (root: HTMLElement): string =>
    (root.textContent ?? "").replace(/\s+/gu, " ");

  it("reads not carried by design, with no NOT PRESENT beside a cited step", async () => {
    const root = await draw(mesh("mesh-payer-selected.bundle.json"));
    expect(
      root.querySelectorAll("[data-by-design]").length,
    ).toBeGreaterThanOrEqual(4);
    expect(text(root)).toContain("not carried in this receipt (by design)");
    for (const item of root.querySelectorAll("[data-by-design]"))
      expect(item.textContent).not.toContain("NOT PRESENT");
    // Nowhere on the payer's page, the opening step and the Audit records table included, a step the copy leaves out by
    // design reads NOT PRESENT (the standing tester's hand run of this PR, F1 and F2).
    expect(text(root)).not.toContain("NOT PRESENT");
    expect(text(root)).not.toContain("no place in a log was supplied");
    // every cited step of every Why list, however it was built
    for (const li of root.querySelectorAll("[data-item] ol > li"))
      expect(li.textContent, li.outerHTML).not.toContain("NOT PRESENT");
  });

  // The plugin seals terms.price_minor + currency "BTC" on a mesh deal's baseline: the amount invoiced when the deal was
  // agreed (capsule-viewer#1466, Sherlock2's wording), never "Price" in the payer's "Why". Sealing terms into the
  // fixture breaks its disclosure hashes (disclosure_mismatch), so this checks the label's route: the pack's words, and
  // the core choosing them for a mesh payment and "Price" otherwise.
  it("a mesh payment's baseline amount is labelled the amount invoiced when the deal was agreed", () => {
    const pack = JSON.parse(
      readFileSync(
        resolve(import.meta.dirname, "../../go/receipt/wording-en.json"),
        "utf8",
      ),
    ) as { entries: Record<string, string> };
    expect(pack.entries["fact.price.payment"]).toBe(
      "Amount invoiced when the deal was agreed",
    );
    expect(pack.entries["fact.price"]).toBe("Price");
    const core = readFileSync(
      resolve(import.meta.dirname, "../../go/receipt/receipt_core.js"),
      "utf8",
    );
    expect(core).toContain('this.dealWord("fact.price")');
  });

  it("at closure_depth 0 the closure line says linked records were not followed, never included (verified) (#2502)", async () => {
    const bundle = mesh("mesh-payer-selected.bundle.json");
    expect((bundle["completeness"] as Obj)["closure_depth"]).toBe(0);
    const root = await draw(bundle);
    expect(text(root)).toContain("Linked records were not followed");
    expect(text(root)).not.toContain("included (verified)");
    // The verifier's numbered-check tally agrees with the strip: the closure walk is not a pass at depth 0.
    expect(text(root)).toContain("8 of 10 checks passed, 2 not run");
    expect(text(root)).not.toContain("9 of 10 checks passed");
    expect(text(root)).toContain("Payment receiptIncomplete");
    expect(text(root)).not.toContain("Payment receiptVerified");
    expect(text(root)).not.toContain("Every record another record links to");
    // Passed checks no longer count the closure one: it is not checked here.
    expect(text(root)).toMatch(/\b[23] passed · 2 not checked here/);
  });

  it("a copy whose records do not verify draws no cited step, so no by-design words stand beside it", async () => {
    const bundle = mesh("mesh-payer-selected.bundle.json");
    (bundle["completeness"] as Obj)["records_mode"] = "partial";
    const root = await draw(bundle);
    expect(text(root)).toContain("This bundle did not verify");
    expect(root.querySelector("[data-by-design]")).toBeNull();
    expect(text(root)).not.toContain("not carried in this receipt (by design)");
  });
});

describe("approvalNotes: the producer's notes under the heading (#2706)", () => {
  const NOTES = [
    "Admitted under your retail rules.",
    "You approved these rules in chat <b>yes</b>.",
  ];
  const draw = (
    receipt: unknown,
    notes: unknown,
    topLine = "settled",
  ): { root: HTMLElement; texts: (string | null)[] } => {
    const root = document.createElement("main");
    const headline = document.createElement("h2");
    headline.dataset["headline"] = "";
    headline.dataset["topLine"] = topLine;
    root.append(headline);
    drawApprovalNotes(root, receipt as never, notes);
    return {
      root,
      texts: [...root.querySelectorAll("[data-approval-note]")].map(
        (e) => e.textContent,
      ),
    };
  };
  it("draws each string in order as text, on own and shared copies", () => {
    for (const shared of [false, true]) {
      const { root, texts } = draw({ dealV1: true, shared }, NOTES);
      expect(texts).toEqual(NOTES);
      expect(root.querySelector("b")).toBeNull();
      expect(root.querySelector("[data-headline]")?.nextElementSibling).toBe(
        root.querySelector("[data-approval-notes]"),
      );
    }
  });
  it("the drawn page carries them after the choices, on the own and a shared copy, and a page without the option is unchanged", async () => {
    for (const trust of [undefined, { copy: "shared" }] as const) {
      const root = await page("keep-copy", json("keep-copy.verify.json"), {
        approvalNotes: NOTES,
        youChose: ["you chose Buy anyway"],
        ...(trust === undefined ? {} : { trust }),
      });
      expect(
        [...root.querySelectorAll("[data-approval-note]")].map(
          (e) => e.textContent,
        ),
      ).toEqual(NOTES);
      const headline = root.querySelector("[data-headline]")!;
      const chose = root.querySelector("[data-you-chose]");
      if (trust === undefined) {
        expect(headline.nextElementSibling).toBe(chose);
        expect(chose?.nextElementSibling).toBe(
          root.querySelector("[data-approval-notes]"),
        );
      }
    }
    const plain = await page("keep-copy", json("keep-copy.verify.json"), {});
    expect(plain.querySelector("[data-approval-notes]")).toBeNull();
  });
  it("comes after the terms pack line where one is drawn", () => {
    const root = document.createElement("main");
    const headline = document.createElement("h2");
    headline.dataset["headline"] = "";
    const pack = document.createElement("p");
    pack.dataset["termsPack"] = "";
    root.append(headline, pack);
    drawApprovalNotes(root, { dealV1: true } as never, NOTES);
    expect(pack.nextElementSibling).toBe(
      root.querySelector("[data-approval-notes]"),
    );
  });
  it("draws nothing without notes, for blank or non-string entries, a failed first screen or another page", () => {
    const own = { dealV1: true };
    for (const notes of [undefined, [], ["", "  ", 3, null], "a note"]) {
      expect(
        draw(own, notes).root.querySelector("[data-approval-notes]"),
      ).toBeNull();
    }
    expect(draw(own, NOTES, "failed").texts).toEqual([]);
    expect(draw({ dealV1: false }, NOTES).texts).toEqual([]);
    expect(draw(undefined, NOTES).texts).toEqual([]);
  });
});
