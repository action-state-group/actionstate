// @vitest-environment jsdom
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderReceipt } from "../src/receipt.js";

const read = (dir: string, name: string): Record<string, unknown> =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "tests", "testdata", dir, name),
      "utf8",
    ),
  ) as Record<string, unknown>;

async function draw(dir: string, name: string): Promise<string> {
  const host = document.createElement("div");
  await renderReceipt(read(dir, `${name}.bundle.json`), host, {
    verifierReport: read(dir, `${name}.verify.json`),
    depth: "L2",
  });
  return host.textContent ?? "";
}

describe("the note over the summary lines (#3783)", () => {
  it("says the records were not checked where none is carried", async () => {
    const text = await draw("mesh-billed", "deal-receipt-final-amount-msat");
    expect(text).toContain(
      "This receipt does not carry their records, so this page did not check them.",
    );
    expect(text).not.toContain("each step's sealed record is checked");
  });

  it("keeps today's sentence on a receipt that carries its steps", async () => {
    const text = await draw("receipt", "adjudicator");
    expect(text).toContain("each step's sealed record is checked");
    expect(text).not.toContain("did not check them");
  });
});

// No fixture carries only some of a Mesh receipt's steps, so the choice is run on its own.
describe("the billed and agreed figures (#3783)", () => {
  it("says both, and nothing about who keeps the rest", async () => {
    const text = await draw("mesh-billed", "deal-receipt-final-amount-msat");
    expect(text).toContain(
      "Charged 17 msat; the first invoice was 1,000 msat. This receipt does not say what happens to any amount not billed.",
    );
    expect(text).not.toContain("keeps the unused");
  });

  it("says it for a bill of nothing", async () => {
    const text = await draw("mesh-billed", "deal-receipt-final-amount-zero");
    expect(text).toContain("Charged 0 sat; the first invoice was 1 sat.");
  });

  it.each([
    "deal-receipt-final-amount", // billed more than agreed
    "deal-receipt-billed-usage", // no final accounting
    "deal-receipt-final-other-terms", // an accounting that cannot be read
  ])("says neither line on %s", async (name) => {
    const text = await draw("mesh-billed", name);
    expect(text).not.toContain(
      "does not say what happens to any amount not billed",
    );
    expect(text).not.toContain("not refundable");
  });

  it("says not refundable only where a carried term says so", async () => {
    const WHY = "The terms mark this payment as not refundable.";
    const bundle = read(
      "mesh-billed",
      "deal-receipt-final-amount-msat.bundle.json",
    ) as { disclosures: Record<string, { agent_input?: { body?: unknown } }> };
    const refundable = Object.values(bundle.disclosures)
      .map((d) => (d.agent_input?.body as { recourse?: object })?.recourse)
      .find((r) => r !== undefined) as { refundable?: boolean };
    const text = await draw("mesh-billed", "deal-receipt-final-amount-msat");
    expect(text.includes(WHY)).toBe(refundable.refundable === false);
  });
});

describe("which note the listed steps call for (#3783)", () => {
  const core = readFileSync(
    resolve(process.cwd(), "..", "go", "receipt", "receipt_core.js"),
    "utf8",
  );
  const source = /P\.summaryLinesKey = function[\s\S]*?\n {2}\};\n/u.exec(
    core,
  )![0];
  type Proto = { summaryLinesKey: (model: unknown) => string };
  const P = {} as Proto;
  const stepIn = (model: { steps: Record<string, unknown> }, id: string) =>
    model.steps[id] ?? null;
  new Function("P", "stepIn", source)(P, stepIn);
  const carried = { disclosure: "present" };
  const key = (steps: Record<string, unknown>, byDesignOmitted = true) =>
    P.summaryLinesKey.call(
      { byDesignOmitted },
      { steps, report: { did: [{ steps: ["a", "b"] }] } },
    );

  it("tells all, some and none apart", () => {
    expect(key({ a: carried, b: carried })).toBe("summary.lines");
    expect(key({ a: carried })).toBe("summary.lines.some_carried");
    expect(key({ a: { disclosure: "not_present" } })).toBe(
      "summary.lines.none_carried",
    );
  });

  it('leaves a receipt that marks no step "not carried" alone', () => {
    expect(key({}, false)).toBe("summary.lines");
  });
});
