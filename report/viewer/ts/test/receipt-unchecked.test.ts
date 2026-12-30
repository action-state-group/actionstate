// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// capsule-viewer#1398 and #1390: a receipt whose checkpoint signature, or some
// record's producer signature, was not checked is shown, never as "Verified".
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it, vi } from "vitest";
import type { VerifiedBundleContext } from "@action-state-group/agent-action-capsule";

// capsule-viewer#1428 item 3: records bound to no log position are the one strict INVALID a page still draws. A real
// receipt cannot be resealed to carry them (it would stop verifying), so the context the pinned library builds is
// rewritten the way the library reports them (agent-action-capsule#913): the membership claim fails on
// `membership_record_unbound:` findings only, the strict verdict is INVALID, no refusal.
// `skip` leaves the first builds (the page's own bundle) as they are, so only the carried copies read unbound (#1551);
// `finding` replaces the unbound finding with another one, a real proof failure.
const unbound = vi.hoisted(() => ({
  count: 0,
  skip: 0,
  built: 0,
  // When set, only builds of a bundle with this many records read unbound (the page builds each bundle more than once).
  onlyRecords: undefined as number | undefined,
  // When set, builds of a bundle with this many records read as an unsigned checkpoint (its checkpoint claim withheld), the
  // way the library reports one; a composed copy cannot be unsigned in the file, as its digest is bound by the receipt.
  openRecords: undefined as number[] | undefined,
  finding: undefined as string | undefined,
}));
vi.mock("@action-state-group/agent-action-capsule", async (original) => {
  const actual =
    await original<typeof import("@action-state-group/agent-action-capsule")>();
  return {
    ...actual,
    buildVerifiedBundleContext: async (bundle: unknown, ...rest: unknown[]) => {
      let context = await actual.buildVerifiedBundleContext(
        bundle,
        ...(rest as []),
      );
      const nth = unbound.built++;
      if (
        unbound.openRecords !== undefined &&
        context.strict !== undefined &&
        unbound.openRecords.includes(
          (bundle as { records?: unknown[] }).records?.length ?? -1,
        )
      ) {
        const strict = context.strict;
        context = {
          ...context,
          strict: {
            ...strict,
            claims: strict.claims.map((c) =>
              c.name === "checkpoint"
                ? {
                    ...c,
                    status: "withheld",
                    findings: ["checkpoint_signature_absent"],
                  }
                : c,
            ),
          },
        } as VerifiedBundleContext;
      }
      if (
        unbound.count === 0 ||
        context.strict === undefined ||
        nth < unbound.skip ||
        (unbound.onlyRecords !== undefined &&
          (bundle as { records?: unknown[] }).records?.length !==
            unbound.onlyRecords)
      )
        return context;
      const findings = Array.from(
        { length: unbound.count },
        (_, i) => unbound.finding ?? `membership_record_unbound:rec-${i}`,
      );
      return {
        ...context,
        verification: {
          ...context.verification,
          perRecordMembership: { status: "fail", findings },
        },
        strict: { ...context.strict, verdict: "INVALID", refusals: [] },
      } as VerifiedBundleContext;
    },
  };
});
const { buildVerifiedBundleContext } = await import(
  "@action-state-group/agent-action-capsule"
);
import {
  markUncheckedCheckpoint,
  relabelBuilt,
} from "../src/checkpoint-checked.js";
import { renderEvidenceGraph } from "../src/evidence-graph-view.js";
import {
  checkReceipt,
  composedFailed,
  receiptModel,
  renderReceipt,
} from "../src/receipt.js";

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

// The fixtures' checkpoints are the earlier draft's: a page whose checks pass says so, never "Verified".
const EARLIER_ROW = "checkpointed, earlier form";
const EARLIER =
  "This file's log is signed and the signature holds, but it uses an older format, so this page doesn't call it verified.";

const CHECKPOINT =
  "None of the bundle's checks failed, but one was not run: this page did not check the checkpoint signature.";

describe.each(["keep", "bilateral-keep", "seller-keep"])("%s", (name) => {
  it("says the checkpoint is in the earlier form when everything was checked", async () => {
    const page = await draw(fixture(name));
    expect(page.chip).toBe("Checkpointed, earlier form");
    expect(page.rows).toContain(EARLIER_ROW);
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
      `Incomplete None of the receipt's checks failed, but one was not run: this page did not check the producer signature of 1 of ${bundle.records.length} records. ${EARLIER}`,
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
    EARLIER_ROW,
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
  expect(inner.textContent).toBe(`${EARLIER_ROW}${EARLIER}`);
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

describe("unsigned records beside records sealed but not yet checkpointed (#1428 item 3)", () => {
  const sentence = (name: string, signed: number, count: number) => {
    unbound.count = count;
    const bundle = fixture(name);
    unsign(bundle, signed);
    return draw(bundle).finally(() => {
      unbound.count = 0;
    });
  };
  const total = (name: string) => fixture(name).records.length;

  it("says two checks were not run, and names both, over a checked checkpoint", async () => {
    const page = await sentence("seller-keep", 2, 3);
    const n = total("seller-keep");
    expect(page.chip).toBe("Incomplete");
    expect(page.line).toBe(
      `Incomplete None of the receipt's checks failed, but two were not run: this page did not check the producer signature of 2 of ${n} records, and 3 of ${n} records are sealed but not yet checkpointed, so they have no log position to check. ${EARLIER}`,
    );
  });

  it("uses the singular ending for one record", async () => {
    const page = await sentence("seller-keep", 1, 1);
    const n = total("seller-keep");
    expect(page.line).toBe(
      `Incomplete None of the receipt's checks failed, but two were not run: this page did not check the producer signature of 1 of ${n} records, and 1 of ${n} records is sealed but not yet checkpointed, so it has no log position to check. ${EARLIER}`,
    );
  });

  it("never reads failed on a two-sided receipt (the copies' counts are summed)", async () => {
    const page = await sentence("bilateral-keep", 1, 1);
    expect(page.result.kind).toBe("checked");
    expect(page.chip).toBe("Incomplete");
    expect(page.line).toMatch(
      /but two were not run: .*(is|are) sealed but not yet checkpointed/u,
    );
  });

  it("keeps today's sentence when no record is unbound", async () => {
    const page = await sentence("seller-keep", 1, 0);
    expect(page.line).not.toContain("not yet checkpointed");
  });
});

// capsule-viewer#1551 (from the PR 1538 review): the page's own side reads records sealed but not yet checkpointed as
// Incomplete (ops u357); a carried copy that has only those must read the same, not be dropped and not read failed.
describe("a carried copy with only records sealed but not yet checkpointed (#1551)", () => {
  const carried = async (
    name: string,
    own: { signed: number },
    copy: { count: number; finding?: string },
  ) => {
    unbound.count = copy.count;
    unbound.skip = 1;
    unbound.built = 0;
    unbound.finding = copy.finding;
    const bundle = fixture(name);
    unsign(bundle, own.signed);
    try {
      return await draw(bundle);
    } finally {
      unbound.count = 0;
      unbound.skip = 0;
      unbound.built = 0;
      unbound.finding = undefined;
    }
  };

  it("keeps a receipt whose own side verified from reading Verified", async () => {
    const page = await carried("bilateral-keep", { signed: 0 }, { count: 1 });
    expect(page.result.kind).toBe("checked");
    expect(page.chip).toBe("Incomplete");
  });

  it("counts the copy's unbound records beside the other side's unsigned ones, over both sides' records", async () => {
    const page = await carried("bilateral-keep", { signed: 1 }, { count: 2 });
    expect(page.result.kind).toBe("checked");
    expect(page.chip).toBe("Incomplete");
    // Every side adds its own records: the own bundle's and each carried copy's, each copy holding 2 unbound ones.
    const bundle = fixture("bilateral-keep");
    const members = Object.values(bundle.extensions).flatMap(
      (extension) => extension.members ?? [],
    );
    const total =
      bundle.records.length +
      members.reduce((n, m) => n + (m.bundle?.records.length ?? 0), 0);
    expect(members.length).toBeGreaterThan(0);
    expect(page.line).toContain(
      `producer signature of 1 of ${total} records, and ${2 * members.length} of ${total} records are sealed but not yet checkpointed`,
    );
  });

  it("still fails when the copy's membership fails for any other reason", async () => {
    const page = await carried(
      "bilateral-keep",
      { signed: 0 },
      { count: 1, finding: "membership_proof_invalid:rec-0" },
    );
    expect(page.result.kind).not.toBe("checked");
  });
});

// #1551 item 2: composedFailed read any failing membership claim of a carried copy as the receipt failing, so the two
// sides of one receipt could disagree about records that are only not yet checkpointed (ops u357).
describe("composedFailed (#1551)", () => {
  const withMember = (perRecordMembership: object) =>
    ({
      extensions: [
        { composed: { members: [{ bundle: { perRecordMembership } }] } },
      ],
    }) as unknown as VerifiedBundleContext;
  it("does not fail a copy whose membership fails only on unbound records", () => {
    expect(
      composedFailed(
        withMember({
          status: "fail",
          findings: ["membership_record_unbound:rec-0"],
        }),
      ),
    ).toBe(false);
  });
  it("fails a copy whose membership fails for any other finding, mixed in or alone", () => {
    for (const findings of [
      ["membership_proof_invalid:rec-0"],
      ["membership_record_unbound:rec-0", "membership_proof_invalid:rec-1"],
      [],
    ])
      expect(composedFailed(withMember({ status: "fail", findings }))).toBe(
        true,
      );
  });
});

// capsule-viewer#1551 (Sherlock2, buzz 871cfdf3): one side's checkpoint not checked, and records not yet checkpointed on a
// side whose checkpoint was checked. "Not yet checkpointed" is said only of the checked side, with that side's counts. The
// sides are the two carried copies; the receipt's own bundle only holds them.
describe("one side's checkpoint unchecked, the other side's records not yet checkpointed (#1551)", () => {
  type Opts = {
    ownUnsigned?: number;
    // Which copy (by its record count) reads unbound, and which loses its checkpoint signature.
    unbound: "first" | "second" | "own";
    unsigned: ("first" | "second" | "own")[] | "first" | "second" | "own";
    count: number;
  };
  const twoSided = async (opts: Opts) => {
    const bundle = fixture("bilateral-keep");
    const [first, second] = Object.values(bundle.extensions)
      .flatMap((extension) => extension.members ?? [])
      .map((member) => member.bundle!)
      .sort((a, b) => a.records.length - b.records.length);
    const pick = { first: first!, second: second!, own: bundle };
    if (opts.ownUnsigned) unsign(bundle, opts.ownUnsigned);
    unbound.count = opts.count;
    unbound.skip = 0;
    unbound.built = 0;
    unbound.onlyRecords = pick[opts.unbound].records.length;
    unbound.openRecords = []
      .concat(opts.unsigned as never)
      .map((k: "first" | "second" | "own") => pick[k].records.length);
    try {
      return {
        page: await draw(bundle),
        bundle,
        first: first!,
        second: second!,
      };
    } finally {
      unbound.count = 0;
      unbound.onlyRecords = undefined;
      unbound.openRecords = undefined;
      unbound.built = 0;
    }
  };
  const head = "Incomplete None of the receipt's checks failed, but ";

  it("says two checks were not run, with the checked side's counts", async () => {
    const { page, first } = await twoSided({
      unbound: "first",
      unsigned: "second",
      count: 2,
    });
    expect(page.line).toBe(
      `${head}two were not run: this page did not check one side's checkpoint signature, and on the other side 2 of ${first.records.length} records are sealed but not yet checkpointed, so they have no log position to check.`,
    );
  });

  it("uses the singular ending for one record", async () => {
    const { page, first } = await twoSided({
      unbound: "first",
      unsigned: "second",
      count: 1,
    });
    expect(page.line).toBe(
      `${head}two were not run: this page did not check one side's checkpoint signature, and on the other side 1 of ${first.records.length} records is sealed but not yet checkpointed, so it has no log position to check.`,
    );
  });

  it("says three checks were not run when producer signatures are missing too", async () => {
    const { page, bundle, first } = await twoSided({
      unbound: "first",
      unsigned: "second",
      count: 2,
      ownUnsigned: 1,
    });
    expect(page.line).toBe(
      `${head}three were not run: this page did not check one side's checkpoint signature, or the producer signature of 1 of ${bundle.records.length} records, and on the other side 2 of ${first.records.length} records are sealed but not yet checkpointed, so they have no log position to check.`,
    );
  });

  it("keeps today's sentence when the records not yet checkpointed are on the unchecked side", async () => {
    const { page } = await twoSided({
      unbound: "second",
      unsigned: "second",
      count: 1,
    });
    expect(page.line).not.toContain("not yet checkpointed");
    expect(page.line).not.toContain("one side's");
  });

  // Sherlock2, buzz 2eb438db: where the one-side sentence does not apply, "every checkpoint signature", with the counts of every
  // part whose checkpoint was checked (those with none unbound too).
  const every = (m: number, total: number, tail = "") =>
    `${head}two were not run: this page did not check every checkpoint signature${tail}, and where it did, ${m} of ${total} records ${m === 1 ? "is" : "are"} sealed but not yet checkpointed, so ${m === 1 ? "it has" : "they have"} no log position to check.`;

  it("the receipt's own bundle unchecked, a copy not yet checkpointed: every checkpoint, singular and plural", async () => {
    for (const count of [2, 1]) {
      const { page, first, second } = await twoSided({
        unbound: "first",
        unsigned: "own",
        count,
      });
      expect(page.line).toBe(
        every(count, first.records.length + second.records.length),
      );
    }
  });

  it("the own bundle and one copy unchecked, the other copy not yet checkpointed", async () => {
    const { page, first } = await twoSided({
      unbound: "first",
      unsigned: ["own", "second"],
      count: 2,
    });
    expect(page.line).toBe(every(2, first.records.length));
  });

  it("the own bundle checked and holding unbound records itself, a copy unchecked", async () => {
    const { page, bundle, first } = await twoSided({
      unbound: "own",
      unsigned: "second",
      count: 1,
    });
    expect(page.line).toBe(
      every(1, bundle.records.length + first.records.length),
    );
  });

  it("three checks when producer signatures are missing too", async () => {
    const { page, bundle, first, second } = await twoSided({
      unbound: "first",
      unsigned: "own",
      count: 2,
      ownUnsigned: 1,
    });
    expect(page.line).toBe(
      `${head}three were not run: this page did not check every checkpoint signature, or the producer signature of 1 of ${bundle.records.length} records, and where it did check the checkpoint, 2 of ${first.records.length + second.records.length} records are sealed but not yet checkpointed, so they have no log position to check.`,
    );
  });

  it("lists no not-yet-checkpointed check under a checkpoint nobody checked", async () => {
    const own = await twoSided({ unbound: "own", unsigned: "own", count: 1 });
    unbound.count = 1;
    unbound.onlyRecords = own.bundle.records.length;
    unbound.openRecords = [own.bundle.records.length];
    try {
      const shown = (await receiptModel(own.bundle)).model as {
        verification: { checks: { name: string }[] };
      };
      expect(shown.verification.checks.length).toBeGreaterThan(0);
      expect(shown.verification.checks.map((c) => c.name)).not.toContain(
        "records not yet checkpointed",
      );
    } finally {
      unbound.count = 0;
      unbound.onlyRecords = undefined;
      unbound.openRecords = undefined;
    }
  });
});
