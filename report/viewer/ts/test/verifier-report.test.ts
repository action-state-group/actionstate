// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// capsulectl's own verify report carried into a page for an x-deal-v1 copy
// (#405 route 1): a pass draws the v1 receipt and says capsulectl reported
// it and the page did not check it; a fail refuses the copy; a missing
// report keeps the can't-check line; another bundle's refuses the full page
// (#1135) and keeps that line in the receipt API. Never a pass the report did
// not give.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it, vi } from "vitest";
import {
  VERIFICATION_BANNER_LINES,
  verifyBundle,
} from "@action-state-group/agent-action-capsule";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
  OWN_COPY_NO_WITNESS_RECEIPT_LINE,
} from "../src/evidence-graph-view.js";
import { checkReceipt, receiptModules, renderReceipt } from "../src/receipt.js";
import {
  countersignedStamps,
  REPORTED_CHECKS,
  verifierReportReading,
  withVerifierReport,
} from "../src/verifier-report.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";
import { withoutEd25519 } from "./helpers/without-ed25519.js";

type Obj = Record<string, unknown>;
const data = (name: string): string =>
  readFileSync(
    resolve(process.cwd(), "..", "tests", "testdata", "deal-v1", name),
    "utf8",
  );
const bundle = (): Obj => JSON.parse(data("keep-copy.bundle.json")) as Obj;
const report = (): Obj => JSON.parse(data("keep-copy.verify.json")) as Obj;
const v1Entry = (r: Obj): Obj =>
  (r["extensions"] as Obj[]).find((e) => e["kind"] === "x-deal-v1")!;

// The whole can't-check notice of a deal copy, its command as code (#1211).
const NOTICE =
  "This page can't check this receipt as a deal, so it gives no deal report and no verdict on the deal. The checks shown here don't verify the deal. To check the deal, run capsulectl deal verify --bundle <file> on the receipt file. It needs the capsulectl-deal plugin.";
const expectNotice = (root: HTMLElement): void => {
  const notice = root.querySelector(
    '[data-cannot-check-reason="report_rule"]',
  )!;
  expect(notice.textContent).toBe(NOTICE);
  expect(notice.querySelector("code")?.textContent).toBe(
    "capsulectl deal verify --bundle <file>",
  );
};

// The format the receipt's localTimes writes, in this run's own zone.
const local = (iso: string): string =>
  new Intl.DateTimeFormat(undefined, {
    year: "numeric",
    month: "short",
    day: "numeric",
    hour: "numeric",
    minute: "2-digit",
    timeZoneName: "short",
  }).format(new Date(iso));

// A deadline: the reader's time, then its UTC time in brackets, unless the reader's zone is UTC at that instant, where
// the time is said once (#564).
const deadline = (iso: string): string =>
  new Date(iso).getTimezoneOffset() === 0
    ? local(iso)
    : `${local(iso)} (23:59 UTC)`;

const CAPSULECTL_LINE =
  "This report's text is carried in the file outside the log. capsulectl deal verify reported its signature check as: pass. This page did not check the signature itself.";

describe("capsulectl's report of an x-deal-v1 copy, in the receipt API (#405)", () => {
  it("draws the v1 receipt and says capsulectl reported the check, not the page", async () => {
    expect(
      await checkReceipt(bundle(), { verifierReport: report() }),
    ).toMatchObject({
      kind: "checked",
      module: "capsuleviewer.receipt.deal/v1",
    });
    const host = document.createElement("div");
    await renderReceipt(bundle(), host, {
      verifierReport: report(),
      depth: "L1",
    });
    expect(host.textContent).toContain(CAPSULECTL_LINE);
    expect(host.textContent).not.toContain("This page checked it itself");
  });

  it("without a report, or with another bundle's, keeps the can't-check line", async () => {
    const cannot = { kind: "cannot_check", reason: "report_rule" };
    expect(await checkReceipt(bundle())).toEqual(cannot);
    const other = report();
    other["bundle_digest"] = "0".repeat(64);
    expect(await checkReceipt(bundle(), { verifierReport: other })).toEqual(
      cannot,
    );
    const wrongFormat = report();
    wrongFormat["spec_version"] = "something-else/v1";
    expect(
      await checkReceipt(bundle(), { verifierReport: wrongFormat }),
    ).toEqual(cannot);
    const otherRecords = report();
    otherRecords["record_identity"] = { ["f".repeat(64)]: {} };
    expect(
      await checkReceipt(bundle(), { verifierReport: otherRecords }),
    ).toEqual(cannot);
    expect(
      await checkReceipt(bundle(), { verifierReport: "not a report" }),
    ).toEqual(cannot);
  });

  it("a report that fails reads as not verified, never drawn", async () => {
    const failed = report();
    v1Entry(failed)["status"] = "fail";
    expect(await checkReceipt(bundle(), { verifierReport: failed })).toEqual({
      kind: "did_not_verify",
      line: VERIFICATION_BANNER_LINES.refused,
    });
    const invalid = report();
    invalid["verdict"] = "INVALID";
    expect(
      (await checkReceipt(bundle(), { verifierReport: invalid })).kind,
    ).toBe("did_not_verify");
  });
});

describe("capsulectl's report is relied on only for a verified bundle (#1534)", () => {
  // A bundle whose checkpoint is not signed is the page's own incomplete finding: neither capsulectl's pass nor its fail
  // is adopted, on the receipt entry as on the full page.
  it("ignores a report, passing or failing, bound to a bundle with an unsigned checkpoint", async () => {
    const unsigned = bundle() as { checkpoint: { cose?: string } } & Obj;
    delete unsigned.checkpoint.cose;
    const digest = (await verifyBundle(unsigned)).bundleDigest;
    const cannot = { kind: "cannot_check", reason: "report_rule" };
    for (const status of ["pass", "fail"]) {
      const bound = report();
      bound["bundle_digest"] = digest;
      v1Entry(bound)["status"] = status;
      expect(await checkReceipt(unsigned, { verifierReport: bound })).toEqual(
        cannot,
      );
    }
  });
});

describe("capsulectl's report: which reports are read, and how they fail (#417)", () => {
  const cannot = { kind: "cannot_check", reason: "report_rule" };
  const edited = (edit: (r: Obj) => void): Obj => {
    const r = report();
    edit(r);
    return r;
  };

  it("a report with no standalone x-deal-v1 entry is not read", async () => {
    for (const r of [
      edited((r) => delete r["extensions"]),
      edited((r) => {
        r["extensions"] = "not a list";
      }),
      edited((r) => {
        r["extensions"] = (r["extensions"] as Obj[]).filter(
          (e) => e["kind"] !== "x-deal-v1",
        );
      }),
      edited((r) => {
        v1Entry(r)["report"] = "in_log";
      }),
    ])
      expect(await checkReceipt(bundle(), { verifierReport: r })).toEqual(
        cannot,
      );
  });

  it("an entry that did not pass, whatever it says, refuses the copy", async () => {
    for (const status of ["fail", "not_checked", "withheld", "anything"]) {
      const r = edited((r) => {
        v1Entry(r)["status"] = status;
      });
      expect((await checkReceipt(bundle(), { verifierReport: r })).kind).toBe(
        "did_not_verify",
      );
    }
  });

  it("an x-deal-v1 report is never read for an x-deal-v0 copy", async () => {
    // A v0 copy, with a report forged to its digest that says the v1 report
    // failed: the copy reads as it does with no report at all.
    const v0 = JSON.parse(
      readFileSync(
        resolve(
          process.cwd(),
          "..",
          "tests",
          "testdata",
          "receipt",
          "main-standalone-keep.bundle.json",
        ),
        "utf8",
      ),
    ) as Obj;
    const plain = await checkReceipt(v0);
    const forged = edited((r) => {
      v1Entry(r)["status"] = "fail";
    });
    const { buildVerifiedBundleContext } = await import(
      "@action-state-group/agent-action-capsule"
    );
    forged["bundle_digest"] = (
      await buildVerifiedBundleContext(v0)
    ).verification.bundleDigest;
    forged["record_identity"] = Object.fromEntries(
      (v0["records"] as Obj[]).map((x) => [x["capsule_id"], {}]),
    );
    expect(await checkReceipt(v0, { verifierReport: forged })).toEqual(plain);
  });

  it("a producer selection (INCOMPLETE only for selection_not_checkable) draws, as the Python twin reads it", async () => {
    const r = edited((r) => {
      r["verdict"] = "INCOMPLETE";
      r["interval_coverage"] = {
        status: "withheld",
        findings: ["selection_not_checkable"],
      };
    });
    expect((await checkReceipt(bundle(), { verifierReport: r })).kind).toBe(
      "checked",
    );
    // An older log's selection: the verifier also names the checkpoint's form.
    const older = edited((r) => {
      r["verdict"] = "INCOMPLETE";
      r["interval_coverage"] = {
        status: "withheld",
        findings: ["selection_not_checkable", "checkpoint_earlier_form"],
      };
    });
    expect((await checkReceipt(bundle(), { verifierReport: older })).kind).toBe(
      "checked",
    );
    // Any other INCOMPLETE is still the verdict line's.
    const other = edited((r) => {
      r["verdict"] = "INCOMPLETE";
      r["interval_coverage"] = { status: "withheld", findings: ["other"] };
    });
    expect((await checkReceipt(bundle(), { verifierReport: other })).kind).toBe(
      "did_not_verify",
    );
  });

  it("takes the report as capsulectl prints it (JSON text) too", async () => {
    expect(
      (
        await checkReceipt(bundle(), {
          verifierReport: data("keep-copy.verify.json"),
        })
      ).kind,
    ).toBe("checked");
    expect(
      await checkReceipt(bundle(), { verifierReport: "{ not json" }),
    ).toEqual(cannot);
  });

  it("renderReceipt says a verified half too, a producer selection's included", async () => {
    const HALF =
      "Signed by both sides: this copy carries the other party's signed agreement, recorded in their own book. The verifier reported it as verified; this page did not check it itself. It covers their agreement only, not anything after it.";
    const verified = edited((r) => {
      v1Entry(r)["counterparty_half"] = { status: "verified" };
    });
    const selected = edited((r) => {
      v1Entry(r)["counterparty_half"] = { status: "verified" };
      r["verdict"] = "INCOMPLETE";
      r["interval_coverage"] = {
        status: "withheld",
        findings: ["selection_not_checkable"],
      };
    });
    for (const r of [verified, selected]) {
      const host = document.createElement("div");
      await renderReceipt(bundle(), host, { verifierReport: r, depth: "L2" });
      expect(
        host.querySelector('[data-rung="counterparty-half"]')?.textContent,
      ).toBe(HALF);
    }
  });

  it("a renderReceipt host that held a receipt is emptied when the next report fails", async () => {
    const host = document.createElement("div");
    await renderReceipt(bundle(), host, { verifierReport: report() });
    expect(host.childNodes.length).toBeGreaterThan(0);
    await renderReceipt(bundle(), host, {
      verifierReport: edited((r) => {
        v1Entry(r)["status"] = "fail";
      }),
    });
    expect(host.childNodes.length).toBe(0);
  });
});

describe("capsulectl's report of an x-deal-v1 copy, on a receipt page (#405)", () => {
  async function page(
    verifierReport?: unknown,
    copy: Obj = bundle(),
  ): Promise<HTMLElement> {
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    const root = document.createElement("main");
    document.body.append(root);
    await renderEvidenceGraph(copy, root, undefined, {
      depth: "L2",
      registry,
      ...(verifierReport === undefined ? {} : { verifierReport }),
    });
    return root;
  }

  it("draws the v1 receipt with capsulectl's line", async () => {
    const root = await page(report());
    expect(
      root.querySelector(
        '[data-receipt-module="capsuleviewer.receipt.deal/v1"]',
      ),
    ).not.toBeNull();
    expect(root.textContent).toContain(CAPSULECTL_LINE);
    expect(
      root.querySelector("[data-verify]")?.getAttribute("data-verify"),
    ).not.toBe("failed");
  });

  it("refuses the copy when capsulectl's report fails, and names that", async () => {
    const failed = report();
    v1Entry(failed)["status"] = "fail";
    const root = await page(failed);
    const banner = root.querySelector("[data-verify]");
    expect(banner?.getAttribute("data-verify")).toBe("failed");
    expect(banner?.textContent).toBe(VERIFICATION_BANNER_LINES.refused);
    expect(root.querySelector("[data-receipt-module]")).toBeNull();
    expect(
      root.querySelector('[data-check="deal-report-verifier"]')?.textContent,
    ).toBe(
      "Didn't verify: capsulectl deal verify reported that the deal report carried outside the log did not pass.",
    );
  });

  it("capsulectl's reading has its own heading: nothing under 'Failed on this page' when every page check passed (Sherlock2)", async () => {
    for (const edit of [
      (r: Obj) => {
        v1Entry(r)["status"] = "fail";
      },
      (r: Obj) => {
        r["verdict"] = "INVALID";
      },
    ]) {
      const r = report();
      edit(r);
      const root = await page(r);
      const headings = [...root.querySelectorAll("h4")].map(
        (h) => h.textContent,
      );
      expect(headings).not.toContain("Failed on this page");
      expect(headings).toContain("Reported by the verifier");
      expect(root.querySelectorAll('[data-checks="failed"] li')).toHaveLength(
        0,
      );
      expect(
        root.querySelectorAll('[data-checks="capsulectl"] li'),
      ).toHaveLength(1);
      expect(root.querySelector("summary")?.textContent).not.toContain(
        "on this page failed",
      );
    }
  });

  it("an entry that passed in a bundle capsulectl calls INVALID or INCOMPLETE says that verdict, never that the report failed (Sherlock2)", async () => {
    for (const verdict of ["INVALID", "INCOMPLETE"]) {
      const r = report();
      r["verdict"] = verdict;
      const root = await page(r);
      expect(root.querySelector("[data-receipt-module]")).toBeNull();
      expect(
        root.querySelector('[data-check="deal-report-verdict"]')?.textContent,
      ).toBe(
        `Didn't verify: capsulectl deal verify reported this bundle as ${verdict}.`,
      );
      expect(
        root.querySelector('[data-check="deal-report-verifier"]'),
      ).toBeNull();
    }
  });

  it("a verdict with a $ in it is said as written", async () => {
    const r = report();
    r["verdict"] = "$&$'";
    const root = await page(r);
    expect(
      root.querySelector('[data-check="deal-report-verdict"]')?.textContent,
    ).toBe(
      "Didn't verify: capsulectl deal verify reported this bundle as $&$'.",
    );
  });

  // The page's claims (#1135): the banner chip and the checks summary.
  const claims = (root: HTMLElement) => ({
    state: root.querySelector<HTMLElement>("[data-verify]")?.dataset.verify,
    text: root.textContent ?? "",
  });
  const noPassingClaim = (text: string): void => {
    expect(text).not.toContain("Unchanged since it was sealed");
    expect(text).not.toMatch(/\d+ of \d+ checks passed/);
  };
  const UNBOUND =
    "The check report this page carries does not match this file.";

  it("a value changed in the x-deal-v1 block after the report was written: refused, and the page says the report does not match (#1135)", async () => {
    const changed = bundle();
    const v1 = (changed["extensions"] as Obj)["x-deal-v1"] as Obj;
    v1["changed_after_check"] = "fax sticker";
    for (const given of [report(), JSON.stringify(report())]) {
      const root = await page(given, changed);
      const { state, text } = claims(root);
      expect(state).toBe("failed");
      noPassingClaim(text);
      expect(root.querySelector("[data-verify]")?.textContent).toBe(
        VERIFICATION_BANNER_LINES.refused,
      );
      expect(
        root.querySelector("[data-deal-failure-headline]")?.textContent,
      ).toBe("This record can't be trusted");
      expect(root.querySelector("[data-deal-failure-next]")?.textContent).toBe(
        "Get a new copy of this file and open it here. If someone sent it to you, ask them to send it again. If you made it from your own records, make it again.",
      );
      expect(root.querySelector("[data-receipt-module]")).toBeNull();
      expect(root.querySelector("[data-deal-failure-cause]")?.textContent).toBe(
        UNBOUND,
      );
      expect(
        root.querySelector('[data-check="deal-report-unbound"]'),
      ).not.toBeNull();
      expect(text).not.toContain("The verifier did not pass this file.");
      expect(root.querySelector('[data-checks="capsulectl"]')).toBeNull();
    }
  });

  it("no usable report: the can't-check line, and no passing claim (#1135)", async () => {
    const undigested = report();
    delete undigested["bundle_digest"];
    const empty = report();
    empty["bundle_digest"] = "";
    for (const given of [undefined, undigested, empty, "not json"]) {
      const root = await page(given);
      const { state, text } = claims(root);
      expect(
        root.querySelector('[data-cannot-check-reason="report_rule"]'),
      ).not.toBeNull();
      // The checks ran and passed but no witness covers the log, so the banner is AAC's incomplete with its one witness line (AAC 0.18.0, #1320);
      // the can't-check notice and reason above carry that the deal's checks did not run (#1214).
      expect(state).toBe("incomplete");
      const chip = root.querySelector<HTMLElement>("[data-verify]")!;
      expect(chip.dataset.verdict).toBe("valid");
      expect(chip.textContent).toBe(
        "No outside witness has vouched for this log",
      );
      noPassingClaim(text);
      expect(text).not.toContain(UNBOUND);
      expectNotice(root);
    }
  });

  it("an opened record still shows terms its body discloses, and the notice does not say otherwise (#1211)", async () => {
    const copy = bundle();
    (copy["records"] as Obj[]).push({ capsule_id: "terms" });
    copy["disclosures"] = {
      ...(copy["disclosures"] as Obj),
      terms: { agent_input: { terms: { item: "Walnut desk lamp" } } },
    };
    const root = await page(undefined, (await sealEvidenceBundle(copy)).bundle);
    for (const fold of root.querySelectorAll("details")) {
      fold.open = true;
      fold.dispatchEvent(new window.Event("toggle"));
    }
    await vi.waitFor(() =>
      expect(root.textContent).toContain("Walnut desk lamp"),
    );
    expectNotice(root);
  });

  it("with a not-checked list, the can't-check page's banner points at it (#1214)", async () => {
    const copy = bundle();
    copy["countersignatures"] = [{ type: "x" }];
    const root = await page(undefined, copy);
    const chip = root.querySelector<HTMLElement>("[data-verify]")!;
    expect(chip.dataset.verify).toBe("incomplete");
    // AAC 0.18.0 (#1320): the unwitnessed log's one statement is the banner; the not-checked list is still on the page.
    expect(chip.textContent).toBe(
      "No outside witness has vouched for this log",
    );
    expect(root.textContent).toContain("Not checked on this page");
  });

  it("a can't-check page whose own check is incomplete keeps that banner's detail (#1214)", async () => {
    withoutEd25519();
    const root = await page();
    const chip = root.querySelector<HTMLElement>("[data-verify]")!;
    expect(chip.dataset.verify).toBe("incomplete");
    expect(root.querySelector("[data-banner-detail]")?.textContent).toContain(
      "This page cannot check signatures",
    );
    expect(root.querySelector("[data-cannot-check]")).not.toBeNull();
  });

  // AAC 0.18.0 (#1320, Sherlock2's ruling on the thread of that issue): the banner is verified only when an outside witness checked out on this page, so a
  // matching, passing report still reads incomplete (the page's verdict stays valid) and the file and deal rows are what turn green.
  it("a report that matches and passes reads incomplete with the witness line, never verified (#1135, #1320)", async () => {
    const root = await page(report());
    expect(claims(root).state).toBe("incomplete");
    expect(
      root.querySelector<HTMLElement>("[data-verify]")?.dataset.verdict,
    ).toBe("valid");
    // The report gave no answer for the book's witness check, so the page says it did not check (hand run 0.36.0, N1).
    // Under "Checked in part" it is the line below the top one (#4117).
    expect(root.querySelector("[data-banner-witness-line]")?.textContent).toBe(
      OWN_COPY_NO_WITNESS_RECEIPT_LINE,
    );
  });

  it("a counterparty half capsulectl verified is said, and the countersign line does not read as unsigned", async () => {
    const r = report();
    v1Entry(r)["counterparty_half"] = {
      key: "67d55ab77af8e004",
      status: "verified",
    };
    const root = await page(r);
    expect(
      root.querySelector('[data-rung="counterparty-half"]')?.textContent,
    ).toBe(
      "Signed by both sides: this copy carries the other party's signed agreement, recorded in their own book. The verifier reported it as verified; this page did not check it itself. It covers their agreement only, not anything after it.",
    );
    expect(root.querySelector('[data-rung="countersign"]')?.textContent).toBe(
      "No countersignature in this copy (a separate signature over the whole copy). The other party's own signed agreement is the line above.",
    );
  });

  it("a half capsulectl verified in an entry that did not pass is never said: the copy is refused (Sherlock2)", async () => {
    const r = report();
    v1Entry(r)["counterparty_half"] = { status: "verified" };
    v1Entry(r)["status"] = "fail";
    const root = await page(r);
    expect(root.querySelector('[data-rung="counterparty-half"]')).toBeNull();
    expect(root.querySelector("[data-receipt-module]")).toBeNull();
  });

  it("without a verified half, no half line and the countersign line as before", async () => {
    for (const half of [undefined, { status: "withheld" }, "verified"]) {
      const r = report();
      if (half !== undefined) v1Entry(r)["counterparty_half"] = half;
      const root = await page(r);
      expect(root.querySelector('[data-rung="counterparty-half"]')).toBeNull();
      expect(root.querySelector('[data-rung="countersign"]')?.textContent).toBe(
        "Not countersigned in this copy. Another copy of this deal may carry its own countersignature.",
      );
    }
    // The page never says a half capsulectl did not report: no report, no line.
    const none = await page();
    expect(none.querySelector('[data-rung="counterparty-half"]')).toBeNull();
  });

  it("the holder's own book's witness time, as capsulectl reported it (amended u203), in the core's verification section (#489)", async () => {
    const rung = async (
      witnessed?: unknown,
    ): Promise<string | null | undefined> => {
      const r = report();
      if (witnessed !== undefined) v1Entry(r)["witnessed"] = witnessed;
      const root = await page(r);
      // Beside the core the module draws no witness line of its own.
      expect(root.querySelector('[data-rung="witness"]')).toBeNull();
      // capsulectl's book witness is its row in the core's check list.
      const row = root.querySelector("[data-witness-line]");
      return row?.textContent?.includes("your own book") ||
        row?.textContent?.includes("your book") ||
        row?.textContent?.includes("Witness check made")
        ? row.textContent
        : undefined;
    };
    expect(
      await rung({
        status: "verified",
        witness: "Action State's witness",
        at: "2026-11-25T14:41:19Z",
      }),
    ).toBe(
      // The ladder's rung 7 row is closed, so the witness is named in full where the reader first sees it
      // (the status circle's tip) and this line says "the witness" (#607, #693).
      `Time-stamped by the witness at ${local("2026-11-25T14:41:19Z")}: checked by your verifier on your own book. The witness's receipt is in your book, not in this file, so someone you send this file to can't check it from the file.`,
    );
    expect(await rung({ status: "failed", reason: "x" })).toBe(
      "Your verifier could not confirm the time-stamp on your own book.",
    );
    expect(await rung({ status: "withheld" })).toBe(
      "Witness check made, no receipt shown.",
    );
    // Nothing reported, or not a result: no line, never "Time-stamped".
    for (const w of [
      undefined,
      "verified",
      { status: "verified" },
      { status: "verified", witness: "", at: "t" },
      { status: "other" },
    ])
      expect(await rung(w)).toBeUndefined();
  });

  it("an x-deal-v1 page says the log has no outside witness in AAC's core-text words; the Witnessed circle's tip stays file-scoped (#1320)", async () => {
    for (const r of [report(), undefined]) {
      const root = await page(r);
      // Sherlock2 lifted the earlier "never draws the log line" rule on the #1320 thread: AAC verification-display-v0.md 6.2 fixes this line for an unwitnessed log.
      // With capsulectl's report and no answer for the book's witness check the page says it did not check it (hand run
      // 0.36.0, N1); with no report AAC's own line for an unwitnessed log stands.
      expect(
        root.querySelector(
          r === undefined ? "[data-verify]" : "[data-banner-witness-line]",
        )?.textContent,
      ).toBe(
        r === undefined
          ? "No outside witness has vouched for this log"
          : OWN_COPY_NO_WITNESS_RECEIPT_LINE,
      );
      // A receipt page draws no witness notice above the headline (#682): the Witnessed circle's tip says it was not checked here.
      expect(root.querySelector("[data-witness-notice]")).toBeNull();
      // With capsulectl's report the Witnessed circle's tip says it was not checked here; with none the page draws no row.
      if (r !== undefined)
        expect(
          root.querySelector('[data-tip-for="witnesses"]')?.textContent,
        ).toContain("not checked here");
    }
  });

  it("a counterparty's copy never shows the holder's witness time", async () => {
    const shared = JSON.parse(data("counterparty-copy.bundle.json")) as Obj;
    const r = JSON.parse(data("counterparty-copy.verify.json")) as Obj;
    v1Entry(r)["witnessed"] = { status: "verified", witness: "W", at: "t" };
    const host = document.createElement("div");
    await renderReceipt(shared, host, { verifierReport: r, depth: "L2" });
    expect(
      host.querySelector("[data-receipt-module]") ?? host.firstChild,
    ).not.toBeNull();
    expect(host.textContent).not.toContain("Time-stamped by");
    expect(host.textContent).toContain(
      "No witness result was reported to this page.",
    );
  });

  it("the holder's witness time is never shown on a shared page or report", async () => {
    const r = report();
    v1Entry(r)["witnessed"] = {
      status: "verified",
      witness: "W",
      at: "2026-11-25T14:41:19Z",
    };
    for (const carrier of ["page", "report"] as const) {
      const host = document.createElement("div");
      await renderReceipt(bundle(), host, {
        verifierReport: r,
        carrier,
        depth: "L2",
      });
      expect(host.textContent).not.toContain("Time-stamped by");
    }
    const own = document.createElement("div");
    await renderReceipt(bundle(), own, { verifierReport: r, depth: "L2" });
    // The proof row names the witness first (#607); the page core's line sits in Technical details, not above the headline (#682).
    expect(own.textContent).toContain("Time-stamped by W");
    expect(own.querySelector("[data-witness-notice]")).toBeNull();
  });

  it("one witness line on the holder's own page: the header line is left out there only (#424)", async () => {
    const HEADER =
      "This file carries no witness receipt, so this page could not check a time-stamp itself.";
    const r = report();
    v1Entry(r)["witnessed"] = {
      status: "verified",
      witness: "W",
      at: "2026-11-25T14:41:19Z",
    };
    const own = await page(r);
    expect(own.textContent).not.toContain(HEADER);
    // A receipt page draws no witness notice above the headline (#682): the Witnessed circle's tip says it.
    expect(own.querySelector("[data-witness-notice]")).toBeNull();
    const tip = own.querySelector('[data-tip-for="witnesses"]')?.textContent;
    expect(tip).toContain("on your own book");
    // A real stamp and "no witness receipt" never share the line (evidencebook-skills#505).
    expect(tip).not.toContain("no witness receipt");
    // Failed, withheld or nothing reported: still no notice above the headline; the tip and the row say it.
    for (const w of [{ status: "failed" }, { status: "withheld" }, undefined]) {
      const rr = report();
      if (w !== undefined) v1Entry(rr)["witnessed"] = w;
      const root = await page(rr);
      expect(root.querySelector("[data-witness-notice]")).toBeNull();
      expect(
        root.querySelector('[data-tip-for="witnesses"]')?.textContent,
      ).toMatch(/not checked here|didn't verify|no receipt shown/u);
    }
  });

  it("the header stays wherever the one line is not drawn (#424)", async () => {
    const HEADER =
      "This file carries no witness receipt, so this page could not check a time-stamp itself.";
    for (const w of [
      { status: "verified", witness: "W" },
      { status: "verified", at: "2026-11-25T14:41:19Z" },
      { status: "verified", witness: "W", at: "t" },
      { status: "verified", witness: "W", at: "2026-02-30T10:00:00Z" },
    ]) {
      const r = report();
      v1Entry(r)["witnessed"] = w;
      const root = await page(r);
      // No witness notice above the headline on a receipt page, and no stamp said (#682).
      expect(root.querySelector("[data-witness-notice]")).toBeNull();
      expect(
        root
          .querySelector('[data-stamp="time_stamped"]')
          ?.getAttribute("data-stamp-state"),
      ).not.toBe("filled");
      expect(root.textContent).not.toContain("Time-stamped by");
    }
    // A page drawn as a shared carrier keeps the header.
    const r = report();
    v1Entry(r)["witnessed"] = {
      status: "verified",
      witness: "W",
      at: "2026-11-25T14:41:19Z",
    };
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    const shared = document.createElement("main");
    shared.setAttribute("data-receipt-carrier", "page");
    const root = document.createElement("div");
    shared.append(root);
    document.body.append(shared);
    await renderEvidenceGraph(bundle(), root, undefined, {
      depth: "L2",
      registry,
      verifierReport: r,
    });
    expect(root.querySelector("[data-witness-notice]")).toBeNull();
    expect(root.textContent).not.toContain("Time-stamped by");
  });

  it("the witness line is the core's (#489): no receipt module, the header; a module's render discarded, the core's line stays", async () => {
    const HEADER =
      "This file carries no witness receipt, so this page could not check a time-stamp itself.";
    const r = report();
    v1Entry(r)["witnessed"] = {
      status: "verified",
      witness: "W",
      at: "2026-11-25T14:41:19Z",
    };
    // The default registry: no receipt module, so no line, so the header stays.
    const plain = document.createElement("main");
    document.body.append(plain);
    await renderEvidenceGraph(bundle(), plain, undefined, {
      depth: "L2",
      verifierReport: r,
    });
    expect(plain.textContent).not.toContain("Time-stamped by");
    expect(plain.textContent).toContain(HEADER);
    // A receipt module whose render throws: its output is discarded and the header comes back.
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) {
      if (module.manifest.id === "capsuleviewer.receipt.deal/v1")
        registry.register({
          ...module,
          render: async () => {
            throw new Error("boom");
          },
        });
      else registry.register(module);
    }
    const broken = document.createElement("main");
    document.body.append(broken);
    await renderEvidenceGraph(bundle(), broken, undefined, {
      depth: "L2",
      registry,
      verifierReport: r,
    });
    expect(
      broken.querySelector('[data-witness-notice="book-witnessed"]')
        ?.textContent,
    ).toContain("Time-stamped by W at ");
    expect(broken.textContent).not.toContain(HEADER);
    // A module that draws but breaks the page's frame: discarded after the
    // frame check, and the header comes back too.
    const breaking = createPresentationRegistry();
    for (const module of receiptModules()) {
      if (module.manifest.id === "capsuleviewer.receipt.deal/v1")
        breaking.register({
          ...module,
          render: async (model: unknown, host: unknown, services: unknown) => {
            await (
              module.render as (
                a: unknown,
                b: unknown,
                c: unknown,
              ) => Promise<void>
            )(model, host, services);
            document
              .querySelectorAll("[data-verify]")
              .forEach((n) => n.remove());
          },
        });
      else breaking.register(module);
    }
    const framed = document.createElement("main");
    document.body.append(framed);
    await renderEvidenceGraph(bundle(), framed, undefined, {
      depth: "L2",
      registry: breaking,
      verifierReport: r,
    });
    expect(
      framed.querySelector('[data-witness-notice="book-witnessed"]')
        ?.textContent,
    ).toContain("Time-stamped by W at ");
    expect(framed.textContent).not.toContain(HEADER);
  });

  it("the page's times are the reader's own, one zone each: a deadline says the reader's zone only, as D1 rules (u660, after #423)", async () => {
    const root = await page(report());
    const asOf = root.querySelector("[data-as-of]");
    expect(asOf?.querySelector("[data-time]")?.getAttribute("data-time")).toBe(
      "2026-09-27T18:00:00Z",
    );
    expect(asOf?.textContent).toContain(local("2026-09-27T18:00:00Z"));
    const text = root.textContent ?? "";
    expect(text).toContain(local("2026-11-01T23:59:59Z"));
    expect(text).toContain(local("2026-11-04T23:59:59Z"));
    expect(text).not.toContain(`${local("2026-11-01T23:59:59Z")} (23:59 UTC)`);
    expect(text).not.toContain("2026-11-01T23:59:59Z");
  });

  it("a witnessed result in an entry that did not pass is never said: the copy is refused", async () => {
    const r = report();
    v1Entry(r)["witnessed"] = { status: "verified", witness: "W", at: "t" };
    v1Entry(r)["status"] = "fail";
    const root = await page(r);
    expect(root.textContent).not.toContain("Time-stamped by");
    expect(root.querySelector("[data-receipt-module]")).toBeNull();
  });

  it("the page's own extension rows are its verifier's: one x-deal-v1 row", async () => {
    const root = await page(report());
    expect(
      root.querySelectorAll('[data-extension-id="x-deal-v1"]'),
    ).toHaveLength(1);
  });

  it("without a report draws the can't-check line and Technical details", async () => {
    const root = await page();
    expect(
      root.querySelector('[data-cannot-check-reason="report_rule"]'),
    ).not.toBeNull();
    expect(root.textContent).not.toContain(CAPSULECTL_LINE);
    // No Checks section is drawn, and a refused file gets no count of passed checks (#1135).
    expect(root.querySelector('[data-surface="trust"]')).toBeNull();
    expect(root.querySelector("[data-checked-line]")).toBeNull();
    expect(
      root.querySelector("[data-checked] > summary, [data-checked] > h4")
        ?.textContent,
    ).toBe("Technical details · 1 top-level record");
    expect(root.querySelectorAll("[data-technical-details]")).toHaveLength(1);
  });

  it("a report it can't read keeps the old layout (#693 is the no-report page)", async () => {
    const root = await page("not json");
    expect(root.querySelector("[data-technical-details]")).toBeNull();
  });
});

describe("capsulectl's own check results and the verify command reach the receipt (#382)", () => {
  // The context the receipt module reads, from the real keep copy and its report.
  const contextOf = (b: Obj, r: Obj) =>
    ({
      bundle: b,
      verification: { bundleDigest: r["bundle_digest"], extensions: [] },
    }) as unknown as Parameters<typeof verifierReportReading>[0];
  const entryOf = (ctx: ReturnType<typeof withVerifierReport>): Obj =>
    (ctx.verification.extensions as unknown as Obj[]).find(
      (e) => e["kind"] === "x-deal-v1",
    )!;

  it("carries the page's own lines of the half check when capsulectl reported none and the page reached no overall finding (#708)", async () => {
    const b = bundle(),
      r = report();
    const reading = await verifierReportReading(contextOf(b, r), r);
    const entry = entryOf(
      withVerifierReport(
        contextOf(b, r),
        { ...(reading as object), counterpartyHalf: undefined } as never,
        undefined,
        undefined,
        undefined,
        undefined,
        undefined,
        { signature: "pass", keys: "pass", same: null },
      ),
    );
    expect(entry["counterparty_half"]).toEqual({
      page_lines: { signature: "pass", keys: "pass", same: null },
    });
  });

  it("carries each check capsulectl reported, status and findings, in the x-deal-v1 entry", async () => {
    const b = bundle(),
      r = report();
    const reading = await verifierReportReading(contextOf(b, r), r);
    expect(reading?.kind).toBe("pass");
    const entry = entryOf(
      withVerifierReport(contextOf(b, r), reading as never),
    );
    expect(entry["checks"]).toEqual({
      producer_signatures: { status: "pass", findings: [] },
      interval_coverage: { status: "pass", findings: [] },
      graph_closure: { status: "pass", findings: [] },
      per_record_membership: { status: "pass", findings: [] },
      checkpoint: { status: "pass", findings: [] },
      witnesses: { status: "withheld", findings: ["witness_receipt_absent"] },
    });
    expect(Object.keys(entry["checks"] as Obj)).toEqual([...REPORTED_CHECKS]);
  });

  it("leaves out a check the report does not state, and keeps only string findings", async () => {
    const b = bundle(),
      r = report();
    delete r["checkpoint"];
    (r["witnesses"] as Obj)["findings"] = ["witness_receipt_absent", 7, null];
    const reading = await verifierReportReading(contextOf(b, r), r);
    const entry = entryOf(
      withVerifierReport(contextOf(b, r), reading as never),
    );
    const checks = entry["checks"] as Obj;
    expect(checks["checkpoint"]).toBeUndefined();
    expect(checks["witnesses"]).toEqual({
      status: "withheld",
      findings: ["witness_receipt_absent"],
    });
  });

  it("carries who ran a check and when (by and at) only as a pair of strings (hand run 0.36.0, F2)", async () => {
    const b = bundle(),
      r = report();
    (r["graph_closure"] as Obj)["by"] = "capsulectl";
    (r["graph_closure"] as Obj)["at"] = "2026-11-25T14:31:31Z";
    (r["checkpoint"] as Obj)["by"] = "capsulectl";
    const reading = await verifierReportReading(contextOf(b, r), r);
    const entry = entryOf(
      withVerifierReport(contextOf(b, r), reading as never),
    );
    const checks = entry["checks"] as Obj;
    expect(checks["graph_closure"]).toEqual({
      status: "pass",
      findings: [],
      by: "capsulectl",
      at: "2026-11-25T14:31:31Z",
    });
    expect(checks["checkpoint"]).toEqual({ status: "pass", findings: [] });
  });

  it("another bundle's report carries nothing", async () => {
    const b = bundle(),
      r = report();
    r["bundle_digest"] = "00".repeat(32);
    expect(await verifierReportReading(contextOf(b, report()), r)).toBeNull();
  });

  it("the verify command is carried only when the page was given one", async () => {
    const b = bundle(),
      r = report();
    const reading = (await verifierReportReading(contextOf(b, r), r)) as never;
    expect(
      entryOf(withVerifierReport(contextOf(b, r), reading))["verify_command"],
    ).toBeUndefined();
    expect(
      entryOf(
        withVerifierReport(
          contextOf(b, r),
          reading,
          "capsulectl deal verify --bundle x.html",
        ),
      )["verify_command"],
    ).toBe("capsulectl deal verify --bundle x.html");
  });
});

describe("the verdict and the countersignatures reach the receipt (#382, review round 1)", () => {
  it("carries capsulectl's verdict, and each countersignature as the page classified it", async () => {
    const b = bundle(),
      r = report();
    const ctx = {
      bundle: b,
      verification: { bundleDigest: r["bundle_digest"], extensions: [] },
    } as unknown as Parameters<typeof verifierReportReading>[0];
    const reading = (await verifierReportReading(ctx, r)) as never;
    const stamps = countersignedStamps([
      {
        kind: "resolved",
        name: "Acme Audit",
        statement: { recomputedAt: "2026-11-25T15:00:00Z" },
      },
      {
        kind: "not_independent",
        name: "producer",
        statement: { recomputedAt: "2026-11-25T15:00:00Z" },
      },
      { kind: "invalid" },
      "junk",
    ]);
    expect(stamps).toEqual([
      { kind: "resolved", name: "Acme Audit", at: "2026-11-25T15:00:00Z" },
      { kind: "not_independent" },
      { kind: "invalid" },
      { kind: "unknown" },
    ]);
    const entry = (
      withVerifierReport(ctx, reading, undefined, stamps).verification
        .extensions as unknown as Obj[]
    ).find((e) => e["kind"] === "x-deal-v1")!;
    expect(entry["verdict"]).toBe("VALID");
    expect(entry["countersigned"]).toEqual(stamps);
  });
});
