// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// capsule-viewer#1398 and #1390: a receipt whose checkpoint signature, or some
// record's producer signature, was not checked is shown, never as "Verified".
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import {
  markUncheckedCheckpoint,
  relabelBuilt,
} from "../src/checkpoint-checked.js";
import { renderEvidenceGraph } from "../src/evidence-graph-view.js";
import { checkReceipt, renderReceipt } from "../src/receipt.js";

type Bundle = {
  checkpoint: { cose?: string };
  records: { signature?: string; key_id?: string }[];
  extensions: Record<string, { members?: { bundle?: Bundle }[] }>;
};

const fixture = (name: string): Bundle =>
  JSON.parse(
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
    ),
  ) as Bundle;

const unsign = (bundle: Bundle, records: number): void => {
  for (const record of bundle.records.slice(0, records)) {
    delete record.signature;
    delete record.key_id;
  }
};

async function draw(bundle: Bundle) {
  const root = document.createElement("div");
  document.body.replaceChildren(root);
  const result = await renderReceipt(JSON.stringify(bundle), root);
  // Open every fold, so the record bodies built on demand are there too.
  for (const fold of root.querySelectorAll("details")) {
    fold.open = true;
    fold.dispatchEvent(new Event("toggle"));
  }
  await new Promise((done) => setTimeout(done, 0));
  const note = root.querySelector("[data-checked]");
  const rows = [
    ...root.querySelectorAll<HTMLElement>(
      "[data-record-status], dd[data-seal], span[data-seal]",
    ),
  ].map((row) => row.textContent);
  return {
    result,
    scopes: [...root.querySelectorAll("[data-scope]")].map((n) =>
      n.getAttribute("data-scope"),
    ),
    chip: note?.querySelector("[data-outcome]")?.textContent,
    line: note?.textContent,
    rows,
  };
}

const CHECKPOINT =
  "None of the bundle's checks failed, but one was not run: this page did not check the checkpoint signature.";

describe.each(["keep", "bilateral-keep", "seller-keep"])("%s", (name) => {
  it("is Verified, with checkpointed rows, when everything was checked", async () => {
    const page = await draw(fixture(name));
    expect(page.chip).toBe("Verified");
    expect(page.rows).toContain("checkpointed");
    expect(page.rows).not.toContain("checkpoint not checked here");
    expect(page.scopes).not.toContain("none");
  });

  it("with an unsigned checkpoint: Incomplete, says why, shows the records", async () => {
    const bundle = fixture(name);
    delete bundle.checkpoint.cose;
    const page = await draw(bundle);
    expect(page.result.kind).toBe("checked");
    expect(page.chip).toBe("Incomplete");
    expect(page.line).toBe(`Incomplete ${CHECKPOINT}`);
    // No section claims a step's place in the log (#1422).
    expect(page.scopes.length).toBeGreaterThan(0);
    expect(new Set(page.scopes)).toEqual(new Set(["none"]));
    expect(page.rows).toContain("checkpoint not checked here");
    expect(page.rows).not.toContain("checkpointed");
  });

  it("with an unsigned record under a signed checkpoint: not Verified (#1390)", async () => {
    const bundle = fixture(name);
    unsign(bundle, 1);
    const page = await draw(bundle);
    expect(page.chip).toBe("Incomplete");
    expect(page.line).toBe(
      `Incomplete None of the receipt's checks failed, but one was not run: this page did not check the producer signature of 1 of ${bundle.records.length} records.`,
    );
  });
});

// A producer-selected bundle (a Mesh node's receipt) reads the same (#1399):
// drawn, incomplete, never "did not verify". The provider's receipt has no
// chip of its own, so the page runtime's line says it.
describe.each(["mesh-payer-selected", "mesh-provider-selected"])(
  "%s",
  (name) => {
    it("with an unsigned checkpoint: drawn as incomplete", async () => {
      const bundle = fixture(name);
      delete bundle.checkpoint.cose;
      const page = await draw(bundle);
      expect(page.result).toMatchObject({
        kind: "checked",
        runtimeLine: expect.stringContaining(
          "This page did not check the checkpoint signature",
        ),
        records: { tied: 0 },
      });
      expect(page.chip ?? "Incomplete").toBe("Incomplete");
      expect(page.rows).not.toContain("checkpointed");
    });
  },
);

it("says both when neither the checkpoint nor every record was checked", async () => {
  const bundle = fixture("seller-keep");
  delete bundle.checkpoint.cose;
  unsign(bundle, 2);
  const page = await draw(bundle);
  expect(page.chip).toBe("Incomplete");
  expect(page.line).toBe(
    `Incomplete None of the receipt's checks failed, but two were not run: this page did not check the checkpoint signature, or the producer signature of 2 of ${bundle.records.length} records.`,
  );
  expect(page.rows).not.toContain("checkpointed");
});

it("still refuses a record signature that does not check", async () => {
  const bundle = fixture("keep");
  delete bundle.checkpoint.cose;
  bundle.records[0]!.signature = bundle.records[1]!.signature!;
  expect((await draw(bundle)).result.kind).toBe("did_not_verify");
});

it("never says nothing failed on a full page whose record signature failed", async () => {
  const bundle = fixture("keep");
  delete bundle.checkpoint.cose;
  bundle.records[0]!.signature = bundle.records[1]!.signature!;
  const root = document.createElement("main");
  document.body.replaceChildren(root);
  await renderEvidenceGraph(bundle, root);
  // #1407: and no row says "checkpointed" under a checkpoint nobody checked.
  expect(
    [...root.querySelectorAll("[data-record-status], [data-seal]")].map((row) =>
      row.textContent?.trim(),
    ),
  ).not.toContain("checkpointed");
  expect(root.textContent).not.toContain("checks failed, but");
  // A signature that does not verify makes the strict verdict INVALID, which
  // refuses the page (#1406).
  expect(root.textContent).toContain("This bundle did not verify");
  expect(root.querySelector('[data-outcome="verified"]')).toBe(null);
});

it("counts no record as tied to a signed checkpoint nobody checked", async () => {
  const bundle = fixture("keep");
  delete bundle.checkpoint.cose;
  expect(await checkReceipt(JSON.stringify(bundle))).toMatchObject({
    kind: "checked",
    records: { total: bundle.records.length, tied: 0 },
  });
});

it("relabels rows added later, and leaves a checked bundle inside it alone", async () => {
  const unsigned = fixture("keep");
  delete unsigned.checkpoint.cose;
  const host = document.createElement("div");
  document.body.replaceChildren(host);
  markUncheckedCheckpoint(host, await buildVerifiedBundleContext(unsigned));
  const row = (): HTMLElement => {
    const node = document.createElement("span");
    node.dataset.seal = "checkpointed";
    node.textContent = "checkpointed";
    return node;
  };
  const inner = document.createElement("div");
  host.append(row(), inner);
  markUncheckedCheckpoint(
    inner,
    await buildVerifiedBundleContext(fixture("keep")),
  );
  inner.append(row());
  await new Promise((done) => setTimeout(done, 0));
  expect([...host.querySelectorAll("span")].map((e) => e.textContent)).toEqual([
    "checkpoint not checked here",
    "checkpointed",
  ]);
});

const sealRow = (): HTMLElement => {
  const node = document.createElement("span");
  node.dataset.seal = "checkpointed";
  node.textContent = "checkpointed";
  return node;
};
const tick = (): Promise<void> => new Promise((done) => setTimeout(done, 0));

it("never relabels a checked receipt while it is drawn inside an unchecked one", async () => {
  const unsigned = fixture("keep");
  delete unsigned.checkpoint.cose;
  const outer = document.createElement("div");
  const inner = document.createElement("div");
  outer.append(inner);
  document.body.replaceChildren(outer);
  markUncheckedCheckpoint(outer, await buildVerifiedBundleContext(unsigned));
  markUncheckedCheckpoint(
    inner,
    await buildVerifiedBundleContext(fixture("keep")),
  );
  // The draw awaits after adding rows, so the outer observer runs meanwhile.
  inner.append(sealRow());
  await tick();
  expect(inner.textContent).toBe("checkpointed");
});

it("keeps relabelling what a failed redraw restores", async () => {
  const unsigned = fixture("keep");
  delete unsigned.checkpoint.cose;
  const host = document.createElement("div");
  document.body.replaceChildren(host);
  markUncheckedCheckpoint(host, await buildVerifiedBundleContext(unsigned));
  const restore = markUncheckedCheckpoint(
    host,
    await buildVerifiedBundleContext(fixture("keep")),
  );
  restore();
  host.append(sealRow());
  await tick();
  expect(host.textContent).toBe("checkpoint not checked here");
});

// A redraw that fails puts the earlier page back, so nothing of it may be rewritten meanwhile.
it("leaves an earlier draw's rows alone, even one added while the next is built", async () => {
  const unsigned = fixture("keep");
  delete unsigned.checkpoint.cose;
  const host = document.createElement("div");
  const earlier = document.createElement("div");
  earlier.append(sealRow());
  host.append(earlier);
  document.body.replaceChildren(host);
  const restore = markUncheckedCheckpoint(
    host,
    await buildVerifiedBundleContext(unsigned),
    undefined,
    false,
  );
  earlier.append(sealRow());
  // A fold opened in the earlier page builds its rows and relabels them at once.
  relabelBuilt(earlier);
  await tick();
  expect(earlier.textContent).toBe("checkpointedcheckpointed");
  host.append(sealRow());
  await tick();
  expect(host.lastElementChild!.textContent).toBe(
    "checkpoint not checked here",
  );
  restore();
});
