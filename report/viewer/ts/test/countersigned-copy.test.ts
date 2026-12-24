// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The countersigned copy an x-deal-v1 receipt page carries (#456): the page
// fills COUNTERSIGNED only from its own check of that copy (the copy
// verifies, a countersignature on it resolves under the rows given, and its
// records 1 to k are the shown copy's records 1 to k); otherwise the stamp
// reads as it does without the copy. The fixtures are one real deal
// (tests/testdata/deal-v1/countersigned/README.md).

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import {
  buildVerifiedBundleContext,
  parseCoseKey,
} from "@action-state-group/agent-action-capsule";
import { rememberCandidateKeys } from "../src/candidate-keys.js";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { checkCountersignedCopy } from "../src/countersigned-copy.js";
import { receiptModules } from "../src/receipt.js";

type Obj = Record<string, unknown>;
const raw = (dir: string, name: string): string =>
  readFileSync(
    resolve(process.cwd(), "..", "tests", "testdata", dir, name),
    "utf8",
  );
const fixture = (name: string): Obj =>
  JSON.parse(raw("deal-v1/countersigned", name)) as Obj;
const otherDeal = (name: string): Obj =>
  JSON.parse(raw("deal-v1", name)) as Obj;

const copy = (): Obj => fixture("countersigned-copy.bundle.json");
const rows = (): unknown => fixture("countersigners.json");
const given = (bundle: unknown = copy(), countersigners: unknown = rows()) => ({
  bundle,
  countersigners,
});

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
const AT = "2026-09-16T00:00:00Z";

async function stamp(
  shown: string,
  countersignedCopy?: unknown,
  keep: (name: string) => Obj = fixture,
): Promise<{ state: string | null; text: string }> {
  const registry = createPresentationRegistry();
  for (const module of receiptModules()) registry.register(module);
  const root = document.createElement("main");
  document.body.append(root);
  await renderEvidenceGraph(keep(`${shown}.bundle.json`), root, undefined, {
    depth: "L2",
    registry,
    verifierReport: keep(`${shown}.verify.json`),
    ...(countersignedCopy === undefined
      ? {}
      : { countersignedCopy: countersignedCopy as never }),
  });
  // An absent countersignature is the strip's circle alone (a fact, said once); any other state is a row of Checks.
  const li = root.querySelector('[data-stamp="countersigned"]');
  const circle = root.querySelector('[data-badge="countersigned"]');
  expect(
    li ?? circle,
    "the receipt draws the COUNTERSIGNED stamp",
  ).not.toBeNull();
  const top =
    li === null
      ? {
          state:
            circle!.getAttribute("data-badge-state") === "fact"
              ? "open"
              : circle!.getAttribute("data-badge-state"),
          text: circle!.querySelector("[data-fact-words]")?.textContent ?? "",
        }
      : {
          state: li.getAttribute("data-stamp-state"),
          text: li.querySelector(".cv-rcpt-stamp__text")!.textContent ?? "",
        };
  // Technical details say what the stamp says (#518): the copy's line, in
  // the stamp's words, exactly when the stamp fills from it; otherwise the
  // shown file's own countersignatures as before.
  const details = technicalCountersignatures(root);
  const copyLines = details.filter((d) => d.kind === "countersigned-copy");
  if (top.state === "filled" || top.state === "partial") {
    expect(copyLines.map((d) => d.text)).toEqual([top.text]);
    expect(details.map((d) => d.text)).not.toContain("Countersigned: none");
  } else {
    expect(copyLines).toEqual([]);
  }
  root.remove();
  return top;
}

// The Technical details' Countersignatures list: each line's kind and text.
function technicalCountersignatures(
  root: HTMLElement,
): { kind: string | null; text: string }[] {
  const heading = [...root.querySelectorAll("h4")].find(
    (h) => h.textContent === "Countersignatures",
  );
  expect(heading, "Technical details list the countersignatures").toBeDefined();
  const list = heading!.nextElementSibling!;
  return [...list.children].map((item) => ({
    kind: item.getAttribute("data-stamp-kind"),
    text: item.querySelector("span")!.textContent ?? "",
  }));
}

// The holder's own copy with no countersignature says it as a fact line, in the owner pages' words (#1027, u332 item 1).
const UNFILLED = { state: "open", text: "No countersignature" };
const NOT_LISTED =
  " Its directory entry does not list it as independent of the parties.";

// The two parties' keys: the holder's (the copy's declared producer key) and
// the counterparty's (the holder's sealed agreement).
const HOLDER = ((copy()["extensions"] as Obj)["producer-key/v1"] as Obj)[
  "public_key"
] as string;
const COUNTERPARTY = (
  (
    (
      (
        (fixture("same-checkpoint.bundle.json")["extensions"] as Obj)[
          "x-deal-v1"
        ] as Obj
      )["book"] as Obj
    )["agreement"] as Obj
  )["payload"] as Obj
)["body"] as Obj;
const rowsIndependentOf = (independentOf: unknown): unknown =>
  (rows() as Obj[]).map((r) => ({ ...r, independent_of: independentOf }));

describe("the countersigned copy a v1 receipt page carries (#456)", () => {
  it("fills COUNTERSIGNED from the page's own check, through record k of n", async () => {
    expect(await stamp("same-checkpoint", given())).toEqual({
      state: "filled",
      text: `Countersigned by Example Countersigner at ${local(AT)}, through record 1 of 1.${NOT_LISTED}`,
    });
    // A copy that covers only some records never fills (#481): a ring, said "through record k of n only".
    expect(await stamp("later-checkpoint", given())).toEqual({
      state: "partial",
      text: `Countersigned by Example Countersigner at ${local(AT)}, through record 1 of 2 only.${NOT_LISTED}`,
    });
  });

  it("says the directory entry does not list it as independent unless its row names both parties (u649)", async () => {
    const counterparty = COUNTERPARTY["counterparty_key"] as string;
    const line = `Countersigned by Example Countersigner at ${local(AT)}, through record 1 of 1.`;
    const cases: [string, unknown, string][] = [
      ["an empty list", [], line + NOT_LISTED],
      ["only the holder", [HOLDER], line + NOT_LISTED],
      ["only the counterparty", [counterparty], line + NOT_LISTED],
      ["not a list", HOLDER, line + NOT_LISTED],
      ["both parties", [counterparty, HOLDER], line],
    ];
    for (const [why, list, text] of cases)
      expect(
        await stamp("same-checkpoint", given(copy(), rowsIndependentOf(list))),
        why,
      ).toEqual({ state: "filled", text });
  });

  it("Technical details keep the shown file's own countersignature beside the checked copy's line (#518)", async () => {
    // The copy's countersignature put on the shown file: it signs the copy's
    // digest, so on the shown file it fails. The stamp still fills from the
    // copy, and Technical details say both.
    const onShown = (name: string): Obj => {
      const got = fixture(name);
      if (name === "same-checkpoint.bundle.json")
        got["countersignatures"] = copy()["countersignatures"];
      return got;
    };
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    const root = document.createElement("main");
    document.body.append(root);
    await renderEvidenceGraph(
      onShown("same-checkpoint.bundle.json"),
      root,
      undefined,
      {
        depth: "L2",
        registry,
        verifierReport: onShown("same-checkpoint.verify.json"),
        countersignedCopy: given() as never,
      },
    );
    const top = root.querySelector('[data-stamp="countersigned"]')!;
    expect(top.getAttribute("data-stamp-state")).toBe("filled");
    const line = `Countersigned by Example Countersigner at ${local(AT)}, through record 1 of 1.${NOT_LISTED}`;
    expect(top.querySelector(".cv-rcpt-stamp__text")!.textContent).toBe(line);
    expect(technicalCountersignatures(root)).toEqual([
      { kind: "countersigned-copy", text: line },
      {
        kind: "invalid",
        text: "a countersignature is present but failed to verify",
      },
    ]);
    root.remove();
  });

  it("without the copy the stamp is as before", async () => {
    expect(await stamp("same-checkpoint")).toEqual(UNFILLED);
  });

  it("stays dotted when any check fails", async () => {
    const badSignature = copy();
    const entry = (badSignature["countersignatures"] as Obj[])[0]!;
    entry["signature"] = "0".repeat(128);
    const edited = copy();
    (edited["checkpoint"] as Obj)["cose"] = "AAAA";
    const cases: [string, unknown][] = [
      ["a signature that does not verify", given(badSignature)],
      ["an unlisted signer", given(copy(), [])],
      [
        "the holder's own key, even listed under a name",
        given(
          fixture("self-countersigned-copy.bundle.json"),
          fixture("self-countersigners.json"),
        ),
      ],
      ["a copy edited after it was signed", given(edited)],
      ["rows that are not a list", given(copy(), { countersigners: rows() })],
      ["no bundle", { countersigners: rows() }],
      ["not an object", "copy"],
    ];
    for (const [why, input] of cases)
      expect(await stamp("same-checkpoint", input), why).toEqual(UNFILLED);
  });

  it("stays dotted when the copy is of other records, or reaches past the shown copy", async () => {
    // Another deal's keep copy: record 1 is not the signed copy's record 1.
    expect(await stamp("keep-copy", given(), otherDeal)).toEqual(UNFILLED);
    // A copy of two records against a shown copy of one: k > n.
    expect(
      await stamp(
        "same-checkpoint",
        given(
          fixture("two-record-countersigned-copy.bundle.json"),
          fixture("two-record-countersigners.json"),
        ),
      ),
    ).toEqual(UNFILLED);
  });

  it("checkCountersignedCopy compares the records' capsule ids in log order", async () => {
    const shown = await buildVerifiedBundleContext(
      fixture("later-checkpoint.bundle.json"),
    );
    expect(await checkCountersignedCopy(shown, given())).toEqual({
      name: "Example Countersigner",
      at: AT,
      k: 1,
      n: 2,
      independent: false,
    });
    const two = given(
      fixture("two-record-countersigned-copy.bundle.json"),
      fixture("two-record-countersigners.json"),
    );
    expect(await checkCountersignedCopy(shown, two)).toMatchObject({
      k: 2,
      n: 2,
    });
    const other = await buildVerifiedBundleContext(
      otherDeal("keep-copy.bundle.json"),
    );
    expect(await checkCountersignedCopy(other, given())).toBeNull();
  });
});

// Rung 11 of the page's evidence ladder reads the same countersignature
// finding as the COUNTERSIGNED stamp (#559, Sherlock2 ops 743011d0): never
// NOT_PRESENT beside a stamp that says a countersigner signed.
describe("ladder rung 11 and the COUNTERSIGNED stamp agree (#559)", () => {
  async function rung11(
    shown: Obj,
    verifierReport: Obj,
    countersignedCopy?: unknown,
  ): Promise<{
    rung: string | null;
    stamp: string | null;
    count: string;
    proves: number;
  }> {
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    const root = document.createElement("main");
    document.body.append(root);
    await renderEvidenceGraph(shown, root, undefined, {
      depth: "L2",
      registry,
      verifierReport,
      ...(countersignedCopy === undefined
        ? {}
        : { countersignedCopy: countersignedCopy as never }),
    });
    const tr = root.querySelector('li[data-rung="11"]');
    expect(tr, "the page draws one ladder with rung 11").not.toBeNull();
    const out = {
      rung: tr!.getAttribute("data-rung-status"),
      stamp:
        root
          .querySelector('[data-stamp="countersigned"]')
          ?.getAttribute("data-stamp-state") ??
        (root
          .querySelector('[data-badge="countersigned"]')
          ?.getAttribute("data-badge-state") === "fact"
          ? "open"
          : null),
      count: [...tr!.querySelectorAll(".td-count")]
        .map((c) => c.textContent)
        .join(" "),
      // The sentence saying someone accepted (capsule-viewer#1346).
      proves: tr!.querySelectorAll(".td-proves").length,
    };
    root.remove();
    return out;
  }
  const shown = (): Obj => fixture("same-checkpoint.bundle.json");
  const report = (): Obj => fixture("same-checkpoint.verify.json");

  it("neither form: the rung and the stamp both say no countersigner", async () => {
    const got = await rung11(shown(), report());
    expect(got.rung).toBe("NOT_PRESENT");
    expect(got.stamp).toBe("open");
    expect(got.proves).toBe(0);
  });

  it("a checked countersigned copy: the rung is PASS over the records it covers", async () => {
    const got = await rung11(shown(), report(), given());
    expect(got.stamp).toBe("filled");
    expect(got.rung).toBe("PASS");
    expect(got.count).toContain("1 of 1 records");
    expect(got.proves).toBe(1);
  });

  it("a copy through record 1 of 2: PASS for the record it covers, NOT_PRESENT for the other", async () => {
    const got = await rung11(
      fixture("later-checkpoint.bundle.json"),
      fixture("later-checkpoint.verify.json"),
      given(),
    );
    expect(got.stamp).toBe("partial");
    expect(got.rung).toBe("NOT_PRESENT PASS");
    // A partial copy covers some records only: no sentence.
    expect(got.proves).toBe(0);
    expect(got.count).toContain("PASS 1 of 2 records");
    expect(got.count).toContain("NOT_PRESENT 1 of 2 records");
  });

  // The stamp reads a copy that fails any check as no copy ("Not
  // countersigned", #456), so the rung says the same: NOT_PRESENT only
  // while the stamp says no countersigner signed.
  it("a copy whose check fails: the stamp is not filled and the rung stays NOT_PRESENT", async () => {
    const bad = copy();
    const sig = (bad["countersignatures"] as Obj[])[0]!;
    sig["signature"] = "AAAA";
    const got = await rung11(shown(), report(), given(bad));
    expect(got.stamp).toBe("open");
    expect(got.rung).toBe("NOT_PRESENT");
  });

  it("the file's own countersignature failing is not hidden by a good copy", async () => {
    const onShown = shown();
    onShown["countersignatures"] = copy()["countersignatures"];
    const got = await rung11(onShown, report(), given());
    expect(got.stamp).toBe("filled");
    expect(got.rung).toBe("FAIL");
    expect(got.proves).toBe(0);
  });
});

// actionstate#3110: the copy is verified under the shown copy's keys. The
// fixture is a test ML-DSA-65 deal: its keep copy, its withheld copy
// countersigned by a test key, and that key's row.
describe("an ML-DSA countersigned copy", async () => {
  // Node 22 has no ML-DSA in WebCrypto: the signatures stay unchecked there.
  const capable = await crypto.subtle
    .generateKey({ name: "ML-DSA-65" }, false, ["sign"])
    .then(
      () => true,
      () => false,
    );
  it.runIf(capable)(
    "fills the stamp under the shown copy's key, and not without it",
    async () => {
      const fixture = JSON.parse(
        readFileSync(
          resolve(process.cwd(), "test/testdata/ml-dsa-countersigned.json"),
          "utf8",
        ),
      ) as {
        candidate_keys: string[];
        countersigners: unknown;
        copy: unknown;
        shown: unknown;
      };
      const keys = fixture.candidate_keys.map((hex) =>
        parseCoseKey(Uint8Array.from(Buffer.from(hex, "hex"))),
      );
      const shown = await buildVerifiedBundleContext(fixture.shown, {
        candidateKeys: keys,
      });
      const input = {
        bundle: fixture.copy,
        countersigners: fixture.countersigners,
      };
      expect(await checkCountersignedCopy(shown, input)).toBeNull();
      rememberCandidateKeys(shown.bundle, keys);
      expect(await checkCountersignedCopy(shown, input)).toMatchObject({
        name: "Example Countersigner",
        k: 1,
        n: 1,
      });
    },
  );
});
