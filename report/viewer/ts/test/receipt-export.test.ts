// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// capsule-viewer#383, CV-TS: the npm package's receipt export draws a deal
// receipt from its bundle with the same modules the Go package ships, so a
// browser consumer (the Mesh plugin's saved receipt page and exchanges row)
// carries no receipt renderer or receipt words of its own.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import {
  checkReceipt,
  RECEIPT_KINDS,
  receiptLabel,
  receiptModules,
  receiptPageLines,
  renderReceipt,
} from "../src/receipt.js";

type Obj = Record<string, unknown>;
// An x-deal-v1 keep copy (tests/testdata/deal-v1/README.md).
const v1Keep = (): string =>
  readFileSync(
    resolve(
      process.cwd(),
      "..",
      "tests",
      "testdata",
      "deal-v1",
      "keep-copy.bundle.json",
    ),
    "utf8",
  );
const fixture = (name: string): string =>
  readFileSync(
    resolve(
      process.cwd(),
      "..",
      "tests",
      "testdata",
      "receipt",
      `${name}.bundle.json`,
    ),
    "utf8",
  );
// Sherlock2's words for #523 (go/receipt/wording-en.json row.page.not_run.selection_closure): these
// fixtures declare closure_depth 0, so the closure check is a second one not run (#2502).
const SELECTION_LINE =
  "None of the bundle's checks failed, but two can't be run on this file: whether anything was left out, because the producer chose which records it holds, and whether the records they link to are included, because this receipt does not follow links.";
// The fixtures' checkpoints are the earlier draft's, said in the released sentence after that line.
const SELECTION_EARLIER_LINE = `${SELECTION_LINE} This file's log is signed and the signature holds, but it uses an older format, so this page doesn't call it verified.`;

const goManifest = (kind: string): { id: string } =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "go", "receipt", `manifest-${kind}.json`),
      "utf8",
    ),
  ) as { id: string };
const host = (): HTMLElement => {
  const node = document.createElement("div");
  document.body.append(node);
  return node;
};

describe("the receipt export (#383)", () => {
  it("offers the five modules with the manifests go/receipt ships", () => {
    expect(receiptModules().map((m) => m.manifest)).toEqual(
      RECEIPT_KINDS.map(goManifest),
    );
  });

  it("checks a Mesh node's keep copy (producer-selected) as the owner's own receipt, with the page's lines", async () => {
    const result = await checkReceipt(fixture("mesh-payer-selected"));
    expect(result).toMatchObject({
      kind: "checked",
      module: "capsuleviewer.receipt.unilateral/v0",
      both: false,
    });
    if (result.kind !== "checked") throw new Error("not checked");
    expect(result.records.total).toBeGreaterThan(0);
    expect(result.records.tied).toBeLessThanOrEqual(result.records.total);
    expect(result.runtimeLine).not.toBe("");
    expect(receiptLabel(result)).toBe("your receipt only");
    expect(receiptPageLines(result)).toEqual({
      tone: "warn",
      lines: [
        "Receipt: your receipt only",
        `${result.records.tied} of ${result.records.total} records in the receipt are tied to a signed checkpoint.`,
        result.runtimeLine,
      ],
    });
  });

  // capsule-viewer#390: a Mesh provider's own record of an exchange it
  // served and the payments it received, drawn by the provider module (the
  // Python twin's page, words unchanged), for its owner only.
  it("checks and draws a provider's own receipt, for its owner only (#390)", async () => {
    const result = await checkReceipt(fixture("mesh-provider-selected"));
    expect(result).toMatchObject({
      kind: "checked",
      module: "capsuleviewer.receipt.provider/v0",
      both: false,
      records: { total: 3 },
    });
    // The row's words are a one-sided receipt's, as the plugin's own check
    // gave this bundle before (one_sided).
    expect(receiptLabel(result)).toBe("your receipt only");
    expect(
      await checkReceipt(fixture("mesh-provider-selected"), {
        audience: "counterparty",
      }),
    ).toEqual({ kind: "no_module" });

    const page = host();
    page.append(document.createElement("p"));
    expect(
      (await renderReceipt(fixture("mesh-provider-selected"), page)).kind,
    ).toBe("checked");
    expect(page.children.length).toBe(3);
    const [l0, l1, l2] = [...page.children] as [
      HTMLElement,
      HTMLElement,
      HTMLElement,
    ];
    // The re-check block (#531), the provider's command on its proof file, sits in Technical details (#693).
    expect(l1.textContent).toBe("");
    expect(l2.querySelector('[data-surface="check"]')?.textContent).toMatch(
      /^Check it yourselfOn the downloaded proof file:capsulectl verify --bundle [0-9a-f]{64}\.bundle\.jsonExpect: proof fingerprint \(bundle_digest\) [0-9a-f]{8}…[0-9a-f]{4}\.Download proof fileVerify at verify\.agentactioncapsule\.org \(a free community service run by Action State Group\) or independently with a full verifier.*$/u,
    );
    expect(l2.querySelector("[data-technical-details]")).not.toBeNull();
    const text = l0.textContent ?? "";
    for (const words of [
      "Your receipt for an exchange you served",
      "This is this node's own record of its half of the exchange. It is not a joint record: the other party keeps its own.",
      "It names the model and what was received. It holds no request or response text.",
      "Model served",
      "Served at",
      "Records keep the time to the minute.",
      "Received in total1,990 msat",
      "Received (2)",
      "Payment hash",
      "Payment record",
      "Fee for receiving",
      "The exchange and each payment are records of their own, listed below.",
    ])
      expect(text).toContain(words);
    // Not a deal: no deal or offer words. The owner's page says the served
    // time in the reader's zone, to the minute (R6; Sherlock2 on #522).
    expect(text).not.toMatch(/deal|offer/i);
    expect(l0.querySelector("[data-time]")?.getAttribute("data-time")).toBe(
      "2026-10-30T19:50:00Z",
    );
    expect(text).not.toMatch(/\d\d:\d\d:\d\d/);
    expect(
      l0.querySelector(
        '[data-receipt-module="capsuleviewer.receipt.provider/v0"]',
      ),
    ).not.toBeNull();
    // A deal receipt drawn into the same host replaces it.
    await renderReceipt(fixture("mesh-payer-selected"), page);
    expect(page.textContent).not.toContain("an exchange you served");
  });

  // capsule-viewer#523: a producer selection checks everything but whether
  // anything was left out, and the runtime draws no not-checked list for
  // it, so the line the row and the saved page show names that check
  // (Sherlock2's words).
  it.each(["mesh-provider-selected", "mesh-payer-selected"])(
    "the line for %s names the check that can't be run (#523)",
    async (name) => {
      const result = await checkReceipt(fixture(name));
      if (result.kind !== "checked") throw new Error("not checked");
      expect(result.runtimeLine).toBe(SELECTION_EARLIER_LINE);
      expect(receiptPageLines(result, { carrier: "page" })?.lines[2]).toBe(
        SELECTION_EARLIER_LINE,
      );
      expect(receiptPageLines(result)?.lines[2]).toBe(SELECTION_EARLIER_LINE);
    },
  );

  // A page saved for anyone to check, or a report, never addresses the
  // reader as the owner (#395): the provider's page draws no title there.
  it.each(["page", "report"] as const)(
    "a provider's receipt carried by a %s keeps its time in UTC words (#522)",
    async (carrier) => {
      const shared = host();
      await renderReceipt(fixture("mesh-provider-selected"), shared, {
        carrier,
      });
      expect(shared.querySelector("[data-time]")).toBeNull();
      expect(shared.textContent).toContain("Oct 30, 2026, 19:50 UTC");
    },
  );

  it.each(["page", "report"] as const)(
    "a provider's receipt carried by a %s draws no owner's title (#390)",
    async (carrier) => {
      const shared = host();
      const result = await renderReceipt(
        fixture("mesh-provider-selected"),
        shared,
        { carrier },
      );
      expect(result.kind).toBe("checked");
      const text = shared.textContent ?? "";
      expect(text).not.toMatch(/\byou(r)?\b/i);
      // #460: the shared copy carries the same own-half line, about "this
      // node", and names no countersigner.
      expect(text).toContain(
        "This is this node's own record of its half of the exchange. It is not a joint record: the other party keeps its own.",
      );
      // The trust section (#832) says the file carries none, the fact line Sherlock2 ruled ("No countersignature",
      // u332-1); nothing else above Technical details, whose rung 11 names the check (#693), speaks of one.
      expect(
        shared
          .querySelector('[data-region="L0"]')
          ?.textContent?.match(/countersign[a-z]*/gi),
      ).toEqual(["countersignature"]);
      expect(
        shared.querySelector('[data-trust-fact="countersigned"]')?.textContent,
      ).toBe("No countersignature");
      expect(shared.querySelector("h2")).toBeNull();
    },
  );

  it("a receipt both sides stamped is `both`, tone ok", async () => {
    const result = await checkReceipt(fixture("bilateral-keep"));
    expect(result).toMatchObject({
      kind: "checked",
      module: "capsuleviewer.receipt.bilateral/v0",
      both: true,
    });
    expect(receiptLabel(result)).toBe("stamped by both");
    expect(receiptPageLines(result)?.tone).toBe("ok");
  });

  it("draws it standing alone with PRIVATE and its top line, and in a report as a shared copy", async () => {
    const alone = host();
    expect(
      (await renderReceipt(fixture("mesh-payer-selected"), alone)).kind,
    ).toBe("checked");
    expect(alone.querySelector('[data-banner="private"]')).not.toBeNull();
    expect(alone.querySelector('[data-checked="true"]')?.textContent).toContain(
      "Checked in this browser by",
    );

    const carried = host();
    await renderReceipt(fixture("mesh-payer-selected"), carried, {
      carrier: "report",
    });
    expect(carried.querySelector('[data-banner="private"]')).toBeNull();
    // A Mesh exchange is a payment, not a deal (#1392).
    expect(carried.querySelector('[data-banner="shared"]')?.textContent).toBe(
      "Shared copy The report owner's own record of this payment. It is in this report because their 'Receipts in the settlement report' setting is on. It is not the other side's copy.",
    );

    // The same host drawn again without the mark is the owner's copy again.
    await renderReceipt(fixture("mesh-payer-selected"), carried);
    expect(carried.hasAttribute("data-receipt-carrier")).toBe(false);
    expect(carried.querySelector('[data-banner="private"]')).not.toBeNull();
  });

  it("saved as a page for anyone, draws the shared copy with the page's two lines (#395)", async () => {
    const page = host();
    const result = await renderReceipt(fixture("mesh-payer-selected"), page, {
      carrier: "page",
    });
    expect(page.getAttribute("data-receipt-carrier")).toBe("page");
    expect(page.querySelector('[data-banner="private"]')).toBeNull();
    const banner = page.querySelector('[data-banner="shared"]')?.textContent;
    expect(banner).toContain("Shared copy");
    expect(banner).toContain(
      "This node's own record of this exchange, saved as a page for anyone to check. It is not the other side's copy.",
    );
    const text = page.textContent ?? "";
    expect(text).not.toContain("report owner");
    expect(text).not.toContain("Receipts in the settlement report");
    expect(text).not.toContain("Do not forward");
    expect(text).not.toContain("Tell your agent");
    expect(page.querySelector('[data-checked="true"]')?.textContent).toContain(
      "Checked in this browser by",
    );

    // A Mesh exchange seals deal_type "service": the line reads it as a
    // word, never the raw token (#391 item 5, Sherlock2's words).
    const dealType = page.querySelector('[data-deal-type="true"]');
    expect(dealType?.textContent).toBe("Payment for a service");
    expect(dealType?.querySelector("[data-unworded]")).toBeNull();

    // Its lines above the receipt never call it the reader's own.
    expect(result.kind).toBe("checked");
    expect(receiptPageLines(result, { carrier: "page" })?.lines[0]).toBe(
      "Receipt: this node's receipt only",
    );
    const both = await checkReceipt(fixture("bilateral-keep"));
    expect(receiptPageLines(both, { carrier: "page" })?.lines[0]).toBe(
      "Receipt: stamped by both",
    );
  });

  it("opens at the depth asked for", async () => {
    const shallow = host();
    await renderReceipt(fixture("keep"), shallow);
    const deep = host();
    await renderReceipt(fixture("keep"), deep, { depth: "L2" });
    const open = (node: HTMLElement): number =>
      node.querySelectorAll('[data-region="L2"] details[open]').length;
    expect(open(shallow)).toBe(0);
    expect(open(deep)).toBeGreaterThan(0);
  });

  it("refuses what did not verify, says why, and empties a host that held a receipt", async () => {
    const bundle = JSON.parse(fixture("keep")) as {
      records: { capsule_id: string }[];
    };
    bundle.records[0]!.capsule_id = "0".repeat(64);
    const page = host();
    await renderReceipt(fixture("keep"), page);
    expect(page.childNodes.length).toBe(3);
    const result = await renderReceipt(JSON.stringify(bundle), page);
    expect(result.kind).toBe("did_not_verify");
    expect(page.childNodes.length).toBe(0);
    if (result.kind !== "did_not_verify") throw new Error("verified");
    expect(result.line).not.toBe("");
    expect(receiptPageLines(result)).toEqual({
      tone: "bad",
      lines: ["the receipt did not verify: do not rely on it.", result.line],
    });
    expect((await checkReceipt("not json")).kind).toBe("did_not_verify");
  });

  it("a two-sided receipt whose carried copy was changed did not verify, though its envelope did", async () => {
    const bundle = JSON.parse(fixture("bilateral-keep")) as Obj;
    const members = (
      (bundle.extensions as Obj)["composed/v1"] as {
        members: { bundle: { records: Obj[] } }[];
      }
    ).members;
    members[1]!.bundle.records[0]!.timestamp = "2001-01-01T00:00:00Z";
    expect((await checkReceipt(bundle)).kind).toBe("did_not_verify");
  });

  it("an x-deal-v1 keep copy: the page can't check its report, so it draws only that line and how to check it (#405)", async () => {
    const LINE =
      "This page can't check this receipt as a deal, so it gives no deal report and no verdict on the deal. The checks shown here don't verify the deal. To check the deal, run capsulectl deal verify --bundle <file> on the receipt file. It needs the capsulectl-deal plugin.";
    const result = await checkReceipt(v1Keep());
    expect(result).toEqual({ kind: "cannot_check", reason: "report_rule" });
    expect(receiptLabel(result)).toBe("can't be checked here");
    expect(receiptPageLines(result)).toEqual({ tone: "bad", lines: [LINE] });
    for (const carrier of [undefined, "report", "page"] as const) {
      const drawn = host();
      expect(
        await renderReceipt(
          v1Keep(),
          drawn,
          carrier === undefined ? {} : { carrier },
        ),
      ).toEqual(result);
      // Not drawn: the page lines say it once (receiptPageLines).
      expect(drawn.childNodes.length, String(carrier)).toBe(0);
    }
  });

  it('the v1 module itself: a copy that did not verify is declined, never "can\'t check"', async () => {
    const deal = receiptModules().find(
      (m) => m.manifest.id === "capsuleviewer.receipt.deal/v1",
    )!;
    const b = JSON.parse(v1Keep()) as Obj;
    (b["records"] as Obj[])[0]!["timestamp"] = "2000-01-01T00:00:00Z";
    expect(await deal.canRender(await buildVerifiedBundleContext(b))).toBe(
      false,
    );
    const good = await buildVerifiedBundleContext(JSON.parse(v1Keep()));
    expect(await deal.canRender(good)).toBe(true);
    expect(await deal.buildModel(good)).toEqual({
      cannot_check: true,
      reason: "report_rule",
    });
  });

  it("an x-deal-v1 copy that does not verify says so, never that it can't be checked", async () => {
    const b = JSON.parse(v1Keep()) as Obj;
    const records = b["records"] as Obj[];
    records[0]!["timestamp"] = "2000-01-01T00:00:00Z";
    expect((await checkReceipt(b)).kind).toBe("did_not_verify");
  });

  it("labels the other results in the receipt words, and none for no module", async () => {
    expect(receiptLabel({ kind: "no_record" })).toBe("no record");
    expect(receiptLabel({ kind: "cannot_check" })).toBe(
      "this browser can't check the receipt",
    );
    expect(receiptPageLines({ kind: "cannot_check" })).toEqual({
      tone: "bad",
      lines: [
        "this browser can't check the receipt. Open the bundle in the offline viewer (capsule-viewer) to check it; this page shows no verdict for it.",
      ],
    });
    expect(receiptLabel({ kind: "no_module" })).toBeNull();
    expect(receiptPageLines({ kind: "no_module" })).toBeNull();
    // A provider's own receipt is no receipt module's at another audience (#390).
    expect(
      await checkReceipt(fixture("mesh-provider-selected"), {
        audience: "adjudicator",
      }),
    ).toEqual({ kind: "no_module" });
  });
});

// A downgraded x-deal-v0 copy (capsule-viewer#452): the report dropped and its
// text put inline in x-deal-v0, as evidencebook's check-deal-pages.sh
// deal-receipt-downgraded case makes it. Sherlock2's two lines, on #452.
const downgraded = (name = "main-standalone-keep"): Obj => {
  const b = JSON.parse(fixture(name)) as Obj;
  const extensions = b["extensions"] as Obj;
  const report = (
    (extensions["x-deal-report/v0"] as Obj)["agent_input"] as Obj
  )["report"] as Obj;
  extensions["x-deal-v0"] = { ...report, did_line: "A line nobody sealed." };
  delete extensions["x-deal-report/v0"];
  return b;
};

describe("a downgraded x-deal-v0 copy (#452)", () => {
  it("says its text is not shown and capsulectl's verdict on it, and draws nothing from it", async () => {
    const result = await checkReceipt(downgraded());
    expect(result).toEqual({ kind: "cannot_check", reason: "downgraded" });
    // Not "can't be checked here": deal verify reports it INVALID (Sherlock2, #453).
    expect(receiptLabel(result)).toBe("receipt text not checked");
    expect(receiptPageLines(result)).toEqual({
      tone: "bad",
      lines: [
        "The receipt's text is not shown: this copy names no sealed report, so its text could not be checked.",
        "capsulectl deal verify --bundle <file> reports this copy as INVALID (sealed_report_not_named).",
      ],
    });
    const drawn = host();
    drawn.append(document.createElement("p"));
    expect(await renderReceipt(downgraded(), drawn)).toEqual(result);
    // Not drawn: the page lines say it once (receiptPageLines).
    expect(drawn.childNodes.length).toBe(0);
  });

  it("a downgraded copy whose records were changed did not verify, never that it can't be checked", async () => {
    const b = downgraded();
    (b["records"] as Obj[])[0]!["timestamp"] = "2000-01-01T00:00:00Z";
    expect((await checkReceipt(b)).kind).toBe("did_not_verify");
  });
});

// A command in the can't-check lines (#454): the module draws it as code and
// the page lines carry the same words without the backticks, so the two
// agree byte for byte and "<file>" stays literal (Sherlock2's choice).
describe("a command in the can't-check lines (#454)", () => {
  const COMMAND = "capsulectl deal verify --bundle <file>";
  for (const [kind, reason] of [
    ["unilateral", "downgraded"],
    ["deal", "report_rule"],
  ] as const) {
    it(`${reason}: the page lines hold the drawn command, with no backticks`, async () => {
      const module = receiptModules().find((m) =>
        m.manifest.id.startsWith(`capsuleviewer.receipt.${kind}/`),
      )!;
      const drawn = host();
      await (
        module.render as unknown as (
          model: unknown,
          host: Record<string, unknown>,
        ) => Promise<void>
      )(
        { cannot_check: true, reason },
        { L0: drawn, L1: drawn, L2: drawn, depth: "L2" },
      );
      const codes = [...drawn.querySelectorAll("code")].map(
        (c) => c.textContent,
      );
      expect(codes).toEqual([COMMAND]);
      const page = receiptPageLines({ kind: "cannot_check", reason });
      const lines = page!.lines;
      expect(lines.join("\n")).not.toContain("`");
      expect(lines.filter((l) => l.includes(codes[0]!))).toHaveLength(1);
      // The drawn line's text is the page line's, word for word.
      const drawnLine = [...drawn.querySelectorAll("p")]
        .map((p) => p.textContent)
        .find((t) => t!.includes(COMMAND));
      expect(lines.some((l) => l.endsWith(drawnLine!))).toBe(true);
    });
  }
});

// capsule-viewer#465: the npm export's provider module draws a failed or
// dispatched exchange with its real status, in Sherlock2's words. No signed
// failed or dispatched bundle is cut yet (the plugin's route serves no failed
// exchange), so these draw the module's model as it builds it; which
// bundles it accepts is js-tests/receipt_provider.test.js's and the parity
// golden's (tests/receipt_oracle.py).
describe("the provider's receipt: a failed or dispatched exchange (#465)", () => {
  const FAILED_TAIL =
    " It was not served. Any payment this node received for it is listed below.";
  const model = (effect: string, reason: string | null, paid = true) => ({
    effect,
    reason,
    exchange_id: "5cd79a2e1d368d4126c8710bd68eb209",
    model: "m",
    served_at: "2026-10-30T19:50:00Z",
    payments: paid
      ? [
          {
            capsule_id: "943636c8ec93ae8d3d82",
            payment_hash: null,
            received: "995 msat",
            fee: "5 msat",
          },
        ]
      : [],
    total: paid ? "995 msat" : "0 msat",
  });
  const draw = async (m: object, carrier?: "page") => {
    const provider = receiptModules().find(
      (module) => module.manifest.id === "capsuleviewer.receipt.provider/v0",
    )!;
    const drawn = host();
    const regions = { L0: host(), L1: host(), L2: host() };
    if (carrier) drawn.setAttribute("data-receipt-carrier", carrier);
    drawn.append(regions.L0, regions.L1, regions.L2);
    await (
      provider.render as unknown as (
        model: unknown,
        host: Record<string, unknown>,
      ) => Promise<void>
    )(m, { ...regions, depth: "L0" });
    return {
      text: regions.L0.textContent ?? "",
      title: regions.L0.querySelector("h2")?.textContent ?? null,
      status:
        regions.L0.querySelector('[data-provider="status"]')?.textContent ??
        null,
      tables: regions.L0.querySelectorAll("table").length,
    };
  };

  it.each([
    ["payment_required", "payment required"],
    ["upstream_error", "upstream error"],
    ["timeout", "timed out"],
  ])(
    "a failed exchange that names %s says why in words",
    async (cls, words) => {
      const page = await draw(model("failed", cls));
      expect(page.status).toBe(
        `This node's record says the exchange failed: ${words}.${FAILED_TAIL}`,
      );
      expect(page.text).not.toContain(cls);
    },
  );

  it("a failed exchange with a payment and no reason says it failed, with its Received section", async () => {
    const page = await draw(model("failed", null));
    expect(page.status).toBe(
      `This node's record says the exchange failed.${FAILED_TAIL}`,
    );
    expect(page.text).toContain("Received (1)");
    expect(page.text).toContain("Received in total995 msat");
  });

  // Sherlock2 on #470: a failed exchange with no payment says so and draws
  // no Received section: no total, no "(0)", no empty table.
  it.each([
    ["timeout", ": timed out"],
    [null, ""],
  ])(
    "a failed exchange with no payment (reason %s) says none was received and draws no Received section",
    async (cls, words) => {
      for (const carrier of [undefined, "page"] as const) {
        const page = await draw(model("failed", cls, false), carrier);
        expect(page.status).toBe(
          `This node's record says the exchange failed${words}. It was not served. This node received no payment for it.`,
        );
        expect(page.text).toContain(
          "It names the model. It holds no request or response text.",
        );
        expect(page.text).toContain(
          "The exchange is a record of its own: 5cd79a2e1d368d41",
        );
        expect(page.tables).toBe(0);
        expect(page.text).not.toContain("Received");
        expect(page.text).not.toMatch(/payment[^.]*listed below/);
        expect(page.text).not.toContain("0 msat");
      }
    },
  );

  // Sherlock2 on #502: the unpaid lines are a failed exchange's only, even
  // for a model handed to render directly.
  it.each(["confirmed", "dispatched"])(
    "a %s model with no payment row gets none of the unpaid lines",
    async (effect) => {
      const page = await draw(model(effect, null, false));
      expect(page.text).not.toContain("This node received no payment for it.");
      expect(page.text).toContain("It names the model and what was received.");
      expect(page.text).toContain(
        "The exchange and each payment are records of their own, listed below.",
      );
    },
  );

  it("a dispatched exchange says the host reported no response", async () => {
    const page = await draw(model("dispatched", null));
    expect(page.status).toBe(
      "This node's record says the request was sent on, but the host reported no response. It does not show that the exchange was served.",
    );
  });

  it.each(["failed", "dispatched"])(
    "a %s page says what was asked and when it was recorded, never served",
    async (effect) => {
      const page = await draw(model(effect, null));
      expect(page.title).toBe(
        "Your record of an exchange you were asked to serve",
      );
      expect(page.text).toContain("Model asked for");
      expect(page.text).toContain("Recorded at");
      expect(page.text).toContain("Records keep the time to the minute.");
      expect(page.text).not.toMatch(/\d\d:\d\d:\d\d/);
      expect(page.text).not.toMatch(/Model served|Served at/);
      // A shared copy draws no owner's title and never says "you".
      const shared = await draw(model(effect, null), "page");
      expect(shared.title).toBeNull();
      expect(shared.text).not.toMatch(/\byou\b/i);
    },
  );

  it("the confirmed page draws no status line", async () => {
    const page = await draw(model("confirmed", null));
    expect(page.status).toBeNull();
    expect(page.title).toBe("Your receipt for an exchange you served");
  });
});
