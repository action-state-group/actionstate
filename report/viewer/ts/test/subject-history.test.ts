// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// Outcomes frame 5 of Steven's Terms Pack canvas, "Same customer in this
// report" (capsule-viewer#122). The producer's fixtures
// (evidencebook-skills tests/fixtures/subject-history: operator at ab15019,
// shared at 2762d15, salted per share) are copied in unchanged; the bundle they ride on is the outcome fixture cut to
// four conversations, their keys renamed to the bundle's conversation ids.
//
// UPDATE_GOLDENS=1 npx vitest run test/subject-history.test.ts

import { unmarkHtml } from "./helpers/unmark-html.js";
import { createHash } from "node:crypto";
import { mkdirSync, readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "../src/browser.js";
import { contractReportWords } from "../src/contract-report-wording.js";
import {
  readSubjectHistory,
  renderSubjectHistory,
  usdRange,
  type SubjectConversation,
} from "../src/subject-history.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;
const DATA = resolve(process.cwd(), "test", "testdata");
const GOLDENS = resolve(process.cwd(), "test", "goldens", "contract-report");
const load = (...parts: string[]): Obj =>
  JSON.parse(readFileSync(resolve(DATA, ...parts), "utf8")) as Obj;

const operator = load("subject-history", "result-v0-operator.json");
const shared = load("subject-history", "result-v0-shared.json");
const MEMBER = "x-airline-support-outcomes";
const blockOf = (doc: Obj): Obj => (doc[MEMBER] as Obj).subject_history as Obj;
/** `doc` with its `handle_scope.salting` set, or the scope removed when `salting` is null. */
function salted(doc: Obj, salting: string | null): Obj {
  const copy = JSON.parse(JSON.stringify(doc)) as Obj;
  if (salting === null) delete blockOf(copy).handle_scope;
  else (blockOf(copy).handle_scope as Obj).salting = salting;
  return copy;
}
const sharedHandle = ((blockOf(shared).conversations as Obj)["t-1"] as Obj)
  .customer_handle as string;

/** The outcome bundle cut to its first four conversations, with `doc`'s slice on its Result. */
function bundleWith(
  doc: Obj,
  edit?: (block: Obj) => void,
  claimEdit?: (claims: Obj[]) => void,
): Obj {
  const source = load("outcome-report-bundle.json");
  const result = (source.disclosures as Obj).result as Obj;
  const resultDoc = result.agent_input as Obj;
  const all = resultDoc.claims as Obj[];
  const id = (c: Obj): string => (c.id as string).split("::")[0]!;
  const keep = [...new Set(all.map(id))].slice(0, 4);
  const kept = all.filter((c) => keep.includes(id(c)));
  claimEdit?.(kept);
  const buckets: Record<string, string[]> = {
    met: [],
    not_met: [],
    not_evaluable: [],
  };
  for (const c of kept)
    (buckets[c.verdict as string] ??= []).push(c.id as string);
  const rename = new Map(
    Object.keys(blockOf(doc).conversations as Obj).map((k, i) => [k, keep[i]!]),
  );
  const block = JSON.parse(JSON.stringify(blockOf(doc))) as Obj;
  const renamed: Obj = {};
  for (const [k, v] of Object.entries(block.conversations as Obj)) {
    const entry = v as Obj;
    if (typeof entry.follow_up_of === "string")
      entry.follow_up_of = rename.get(entry.follow_up_of);
    renamed[rename.get(k)!] = entry;
  }
  block.conversations = renamed;
  edit?.(block);
  result.agent_input = {
    ...resultDoc,
    claims: kept,
    aggregate: {
      ...(resultDoc.aggregate as Obj),
      coverage: {
        ...((resultDoc.aggregate as Obj).coverage as Obj),
        evaluated_population: kept.length,
      },
      buckets,
    },
    [MEMBER]: { subject_history: block },
  };
  return source;
}

/** A contract for the bundle's rules (`tau2-airline-outcomes/v1@1`): one informational, one with no tier, the rest must-have. */
function airlineContract(): { text: string; sha256: string } {
  const source = load("outcome-report-bundle.json");
  const claims = (
    ((source.disclosures as Obj).result as Obj).agent_input as Obj
  ).claims as Obj[];
  const refs = [...new Set(claims.map((c) => c.requirement_ref as string))];
  const text = JSON.stringify({
    id: "tau2-airline-outcomes/v1",
    version: "1",
    requirements: refs.map((id) => ({
      id,
      profile: "outcome",
      statement: id,
      ...(id === "task_resolution.right_change"
        ? { tier: "informational" }
        : id === "grounded_communication.no_invented_policy"
          ? {}
          : { tier: "must_have" }),
      mode: "judged",
    })),
  });
  return { text, sha256: createHash("sha256").update(text).digest("hex") };
}

/**
 * The page as its holder reads it (the copy stated as the holder's own, so
 * an operator-tier slice groups: capsule-viewer#801, Contacts), with the By
 * contact view shown, which holds the Same customer section.
 */
async function page(
  bundle: Obj,
  contract?: { text: string; sha256: string },
  copy: "private" | "shared" | "unstated" = "private",
): Promise<HTMLElement> {
  const root = document.createElement("main");
  await renderEvidenceGraph(
    (await sealEvidenceBundle(bundle)).bundle,
    root,
    undefined,
    {
      ...(contract === undefined ? {} : { contract }),
      ...(copy === "unstated" ? {} : { trust: { copy } }),
    },
  );
  const contact = root.querySelector<HTMLInputElement>(
    '[data-viewset] > .vs-pick input[value="contact"]',
  );
  if (contact !== null) {
    contact.checked = true;
    contact.dispatchEvent(new Event("change"));
  }
  return root;
}

const section = (root: HTMLElement): HTMLElement | null =>
  root.querySelector('[data-section="subject-history"]');

function check(name: string, marked: string): void {
  // The source marks (#533) are annotations: the golden is the page without them.
  const html = unmarkHtml(marked);
  const path = resolve(GOLDENS, `${name}.html`);
  if (process.env.UPDATE_GOLDENS === "1") {
    mkdirSync(GOLDENS, { recursive: true });
    writeFileSync(path, `${html}\n`);
    return;
  }
  expect(`${html}\n` === readFileSync(path, "utf8"), `${name}.html`).toBe(true);
}

describe("subject-history reader (the producer's fixtures)", () => {
  it("operator tier: all five fields", () => {
    const h = readSubjectHistory({ ...operator })!;
    expect(h.tier).toBe("operator");
    expect(h.scope).toEqual({
      pack: "airline-support-outcomes",
      tier: "operator",
      salting: "per-pack",
      saltId: "5c830ead1ef08e31",
    });
    const t3 = h.entries.get("t-3")!;
    expect(t3.requestLabels).toEqual(["flight change", "transfer to a person"]);
    expect(t3.followUpOf).toBe("t-1");
    expect(t3.handle).toMatch(/^[0-9a-f]{64}$/u);
    expect(t3.bandExponent).toBe(2);
    expect(t3.halves).toEqual({ present: 4, of: 4 });
    // t-4 has no band: none is drawn, none is invented
    expect(h.entries.get("t-4")!.bandExponent).toBeUndefined();
  });

  it("shared tier salted per share: all five fields", () => {
    const h = readSubjectHistory({ ...shared })!;
    expect(h.tier).toBe("shared");
    expect(h.grouped).toBe(true);
    expect(h.scope).toEqual({
      pack: "airline-support-outcomes",
      tier: "shared",
      salting: "per-share",
      saltId: "8602ee556cf7e75c",
    });
    expect(h.entries.get("t-3")!.followUpOf).toBe("t-1");
    for (const entry of h.entries.values())
      expect(entry.handle).toBe(sharedHandle);
  });

  it("shared tier not salted per share: labels, band and halves; no handle, no follow_up_of", () => {
    for (const salting of ["per-pack", "per-share ", "PER-SHARE", null]) {
      const h = readSubjectHistory(salted(shared, salting))!;
      expect(h.tier).toBe("shared");
      expect(h.grouped).toBe(false);
      expect(h.scope).toBeUndefined();
      for (const entry of h.entries.values()) {
        expect(entry.handle).toBeUndefined();
        expect(entry.followUpOf).toBeUndefined();
        expect(entry.requestLabels.length).toBeGreaterThan(0);
      }
    }
  });

  it("a shared-tier document whose handle is salted per pack has it ignored", () => {
    const doc = JSON.parse(JSON.stringify(operator)) as Obj;
    (blockOf(doc).handle_scope as Obj).tier = "shared";
    const h = readSubjectHistory(doc)!;
    expect(h.tier).toBe("shared");
    for (const entry of h.entries.values()) {
      expect(entry.handle).toBeUndefined();
      expect(entry.followUpOf).toBeUndefined();
    }
  });

  it("a document with no handle_scope is read as shared", () => {
    const doc = JSON.parse(JSON.stringify(operator)) as Obj;
    delete blockOf(doc).handle_scope;
    expect(readSubjectHistory(doc)!.tier).toBe("shared");
  });

  it("drops an entry that does not read whole, and a slice named twice", () => {
    const doc = JSON.parse(JSON.stringify(operator)) as Obj;
    const conv = blockOf(doc).conversations as Obj;
    (conv["t-2"] as Obj).usd_band = "100";
    (conv["t-3"] as Obj).halves = { present: 5, of: 4 };
    (conv["t-4"] as Obj).customer_handle = "not-a-hash";
    const h = readSubjectHistory(doc)!;
    expect([...h.entries.keys()]).toEqual(["t-1"]);
    expect(
      readSubjectHistory({ ...operator, "x-other-pack": operator[MEMBER] }),
    ).toBeUndefined();
    expect(readSubjectHistory({ result_version: "x" })).toBeUndefined();
  });

  it("writes a band as a dollar range, never e+N", () => {
    expect(usdRange(0)).toBe("$1-9");
    expect(usdRange(1)).toBe("$10-99");
    expect(usdRange(3)).toBe("$1,000-9,999");
  });
});

describe("subject-history page", () => {
  // capsule-viewer#801, Contacts: an operator-tier slice is the holder's
  // own; a page that does not state it is the holder's copy (the static,
  // embedded and offline packagings state none) or states a shared copy
  // groups nothing from it, and By contact says its contacts are not
  // grouped in this copy, never that none is recorded (Sherlock2, PR review).
  for (const copy of ["unstated", "shared"] as const)
    it(`operator tier on a page whose copy is ${copy}: no customer is grouped`, async () => {
      const root = await page(bundleWith(operator), undefined, copy);
      expect(section(root)).toBeNull();
      expect(root.querySelector("[data-contact], .sh-cust")).toBeNull();
      const panel = root.querySelector<HTMLElement>(
        '[data-view-panel="contact"]',
      )!;
      expect(
        panel.querySelector('[data-view-none="contact"]')!.textContent,
      ).toBe(
        "This copy withholds contacts, so its conversations are not grouped by contact.",
      );
      expect(
        [
          ...panel.querySelectorAll<HTMLElement>(
            '.vs-group:not([data-group="unknown"])',
          ),
        ].map((g) => g.dataset.group),
      ).toEqual(["withheld"]);
    });

  it("an ungrouped copy puts only a conversation whose entry records a handle under Contact withheld in this copy", async () => {
    let bare = "";
    const root = await page(
      bundleWith(operator, (block) => {
        const conversations = block.conversations as Obj;
        bare = Object.keys(conversations)[0]!;
        delete (conversations[bare] as Obj).customer_handle;
      }),
      undefined,
      "unstated",
    );
    const panel = root.querySelector<HTMLElement>(
      '[data-view-panel="contact"]',
    )!;
    const casesIn = (group: string): string[] => [
      ...new Set(
        [
          ...panel.querySelectorAll<HTMLElement>(
            `.vs-group[data-group="${group}"] .vs-row`,
          ),
        ].map((r) => r.dataset.rowCase!),
      ),
    ];
    expect(casesIn("unknown")).toEqual([bare]);
    expect(casesIn("withheld")).not.toContain(bare);
    expect(casesIn("withheld").length).toBeGreaterThan(0);
  });

  it("operator tier on the holder's own copy: By contact groups the customer's conversations under its short handle", async () => {
    const root = await page(bundleWith(operator));
    const panel = root.querySelector<HTMLElement>(
      '[data-view-panel="contact"]',
    )!;
    const groups = panel.querySelectorAll<HTMLElement>(
      '.vs-group:not([data-group="unknown"])',
    );
    expect(groups).toHaveLength(1);
    expect(groups[0]!.querySelector("h3")!.textContent).toMatch(
      /^Contact [0-9a-f]{6}…[0-9a-f]{4}$/u,
    );
    expect(panel.querySelector('[data-view-none="contact"]')).toBeNull();
  });

  it("operator: one customer, the tiles with denominators, the follow-up link, a row per conversation", async () => {
    const root = await page(bundleWith(operator));
    const s = section(root)!;
    expect(s).not.toBeNull();
    expect(s.dataset.tier).toBe("operator");
    expect(s.querySelectorAll("article.sh-cust")).toHaveLength(1);
    const text = s.textContent!;
    expect(text).toContain("One customer, 4 conversations");
    // every slice count is "k of n", the first of the report's total
    const tiles = [...s.querySelectorAll(".sh-tile")].map((t) => t.textContent);
    expect(tiles[0]).toMatch(/^4.*of the report's 4$/u);
    for (const tile of tiles.slice(1)) expect(tile).toMatch(/\d+ of 4/u);
    expect(s.querySelectorAll(".sh-link")).toHaveLength(1);
    expect(s.querySelector<HTMLElement>(".sh-link")!.dataset.of).not.toBe(
      s.querySelector<HTMLElement>(".sh-link")!.dataset.followUp,
    );
    expect(s.querySelectorAll("details.sh-conv")).toHaveLength(4);
    expect(text).toContain("USD $100-999");
    expect(text).not.toMatch(/e\+\d/u);
    expect(text).toContain("no band");
    expect(text).toContain("cancellation, compensation");
  });

  it("shared, salted per share: one customer in the third person, every count of its total", async () => {
    const root = await page(bundleWith(shared));
    const s = section(root)!;
    expect(s.dataset.tier).toBe("shared");
    expect(s.querySelectorAll("article.sh-cust")).toHaveLength(1);
    // The short form only: the page never writes the whole handle
    // (capsule-viewer#801, Contacts).
    expect(s.querySelector<HTMLElement>(".sh-cust")!.dataset.contact).toBe(
      `${sharedHandle.slice(0, 6)}…${sharedHandle.slice(-4)}`,
    );
    expect(root.innerHTML).not.toContain(sharedHandle);
    const text = s.textContent!;
    expect(text).toContain("made for this share only");
    expect(text).toContain(
      "shared tier, salted per-share, salt 8602ee556cf7e75c",
    );
    expect(text).not.toMatch(/\byou(r)?\b/iu);
    expect(text).not.toContain("does not group conversations by customer");
    const tiles = [...s.querySelectorAll(".sh-tile")].map((t) => t.textContent);
    expect(tiles[0]).toMatch(/^4.*of the report's 4$/u);
    for (const tile of tiles.slice(1)) expect(tile).toMatch(/\d+ of 4/u);
    expect(s.querySelectorAll(".sh-link")).toHaveLength(1);
    expect(s.querySelectorAll("details.sh-conv")).toHaveLength(4);
  });

  it("shared, not salted per share: no handle, no follow-up link, no customer block", async () => {
    const root = await page(bundleWith(salted(shared, "per-pack")));
    const s = section(root)!;
    expect(s.dataset.tier).toBe("shared");
    expect(s.querySelector("article.sh-cust")).toBeNull();
    expect(s.querySelector(".sh-link")).toBeNull();
    expect(s.querySelector("[data-contact]")).toBeNull();
    expect(s.querySelector(".sh-tile")).toBeNull();
    expect(s.querySelectorAll("details.sh-conv")).toHaveLength(4);
    expect(root.innerHTML).not.toContain(sharedHandle.slice(0, 6));
    expect(s.textContent).toContain("does not group conversations by customer");
  });

  it("a handle on one conversation only draws no customer: it says so", async () => {
    const root = await page(
      bundleWith(operator, (block) => {
        const conv = Object.values(block.conversations as Obj) as Obj[];
        conv[1]!.customer_handle = "ab".repeat(32);
        conv[2]!.customer_handle = "cd".repeat(32);
        conv[3]!.customer_handle = "ef".repeat(32);
      }),
    );
    const s = section(root)!;
    expect(s.querySelector("article.sh-cust")).toBeNull();
    expect(s.textContent).toContain("has more than one conversation");
  });

  it("a handle in a document whose tier is shared but not salted per share, or unknown, is never drawn", async () => {
    for (const [tier, salting] of [
      ["shared", "per-pack"],
      ["public", "per-pack"],
      ["public", "per-share"],
    ]) {
      const root = await page(
        bundleWith(operator, (block) => {
          (block.handle_scope as Obj).tier = tier;
          (block.handle_scope as Obj).salting = salting;
        }),
      );
      const s = section(root)!;
      expect(s.dataset.tier).toBe("shared");
      expect(s.querySelector("[data-contact], .sh-link, .sh-cust")).toBeNull();
      expect(root.innerHTML).not.toContain("17959ed5fca2");
    }
  });

  it("at the operator tier a conversation with no handle is outside every customer", async () => {
    const root = await page(
      bundleWith(operator, (block) => {
        const conv = Object.values(block.conversations as Obj) as Obj[];
        delete conv[0]!.customer_handle;
      }),
    );
    const s = section(root)!;
    expect(s.querySelector(".sh-tile b")!.textContent).toBe("3");
    expect(s.querySelectorAll("details.sh-conv")).toHaveLength(3);
  });

  it("a conversation that could not be verified is counted of the customer's total", async () => {
    const w = await contractReportWords("lines", undefined, {
      singleContract: true,
    });
    expect(w.t("lines.subject.note.unverified", { n: 1, total: 4 })).toBe(
      "1 of 4 could not be verified.",
    );
  });

  it("a Result with no slice draws no section", async () => {
    const source = load("outcome-report-bundle.json");
    const root = await page(source);
    expect(section(root)).toBeNull();
  });

  it("a follow-up that cites a conversation outside the customer draws no link", async () => {
    const root = await page(
      bundleWith(operator, (block) => {
        for (const v of Object.values(block.conversations as Obj) as Obj[])
          if (v.follow_up_of !== undefined) v.follow_up_of = "not-a-case";
      }),
    );
    expect(section(root)!.querySelector(".sh-link")).toBeNull();
  });

  it("goldens: operator and shared, as a reader first sees them", async () => {
    for (const [name, doc] of [
      ["subject-history-operator", operator],
      ["subject-history-shared", shared],
      ["subject-history-shared-unsalted", salted(shared, "per-pack")],
    ] as const) {
      const root = await page(bundleWith(doc));
      check(name, section(root)!.outerHTML);
    }
  });
});

describe("subject-history tiles under a contract", () => {
  const captions = (root: HTMLElement): string[] =>
    [...section(root)!.querySelectorAll(".sh-tile span")].map(
      (e) => e.textContent ?? "",
    );

  it("without a contract the tiles say every term", async () => {
    const c = captions(await page(bundleWith(operator)));
    expect(c).toContain("resolved · every term met");
    expect(c).toContain("missed · one or more terms not met");
  });

  it("with a contract that supplies tiers the tiles say must-have", async () => {
    const root = await page(bundleWith(operator), airlineContract());
    const c = captions(root);
    expect(c).toContain("resolved · every must-have met");
    expect(c).toContain("missed · one or more required terms not met");
    expect(c.join("\n")).not.toContain("every term met");
    const gap = section(root)!.querySelector(".sh-gap")!.textContent;
    expect(gap).not.toContain("which terms are must-have");
    expect(gap).toContain("when each term is met, and the adjudication");
  });

  it("counts resolved over the counted terms: a conversation whose only miss is informational moves from missed to resolved", async () => {
    // keep[0]'s rules all met except the one the contract marks informational
    const only = (claims: Obj[]): void => {
      const first = (claims[0]!.id as string).split("::")[0]!;
      for (const c of claims) {
        if ((c.id as string).split("::")[0] !== first) continue;
        c.sufficiency = "SATISFIED";
        (c.presentation as Obj).status = "SATISFIED";
        c.verdict =
          c.requirement_ref === "task_resolution.right_change"
            ? "not_met"
            : "met";
      }
    };
    const resolvedOf = (root: HTMLElement): string =>
      section(root)!.querySelector(".sh-tile.ok b")!.textContent!;
    const bundle = (): Obj => bundleWith(operator, undefined, only);
    const without = resolvedOf(await page(bundle()));
    const under = resolvedOf(await page(bundle(), airlineContract()));
    expect(Number(under.split(" ")[0])).toBe(Number(without.split(" ")[0]) + 1);
  });

  it("a contract that states no tier keeps the every-term wording", async () => {
    const text = JSON.stringify({
      id: "tau2-airline-outcomes/v1",
      version: "1",
      requirements: [],
    });
    const none = {
      text,
      sha256: createHash("sha256").update(text).digest("hex"),
    };
    const root = await page(bundleWith(operator), none);
    expect(
      [...section(root)!.querySelectorAll(".sh-tile span")].map(
        (e) => e.textContent,
      ),
    ).toContain("resolved · every term met");
    expect(section(root)!.querySelector(".sh-gap")!.textContent).toContain(
      "which terms are must-have",
    );
  });

  describe("a conversation with nothing left to count", () => {
    /** The airline contract with every rule given `tier` (no tier key when null). */
    function allTier(tier: string | null): { text: string; sha256: string } {
      const base = JSON.parse(airlineContract().text) as {
        requirements: Obj[];
      };
      const text = JSON.stringify({
        ...base,
        requirements: base.requirements.map((r) => {
          const { tier: _drop, ...rest } = r;
          return tier === null ? rest : { ...rest, tier };
        }),
      });
      return { text, sha256: createHash("sha256").update(text).digest("hex") };
    }
    /** Every rule judged out of scope: no rule applied (Result v0 section 4.2). */
    const outOfScope = (claims: Obj[]): void => {
      for (const c of claims) {
        c.verdict = "out_of_scope";
        c.out_of_scope_allowed = true;
        c.sufficiency = "SATISFIED";
        (c.presentation as Obj).status = "SATISFIED";
      }
    };
    const note = (root: HTMLElement): string =>
      [...section(root)!.querySelectorAll(".sh-note")]
        .map((e) => e.textContent)
        .join(" ");
    const NONE = "had no term that applied";
    const KEPT = "had no must-have term that applied";

    it("under a contract whose rules are all informational, says none was counted, not that none applied", async () => {
      const root = await page(bundleWith(operator), allTier("informational"));
      expect(note(root)).toContain(`4 of 4 ${KEPT}`);
      expect(note(root)).not.toContain(NONE);
      expect(section(root)!.textContent).not.toContain("no rule applied");
    });

    it("without a contract a conversation whose rules were all out of scope keeps the old note and word", async () => {
      const root = await page(bundleWith(operator, undefined, outOfScope));
      expect(note(root)).toContain(`4 of 4 ${NONE}`);
      expect(note(root)).not.toContain(KEPT);
      expect(section(root)!.textContent).toContain("no rule applied");
    });

    it("under a contract, a must-have that did not apply with an informational rule kept out says none was counted", async () => {
      const root = await page(
        bundleWith(operator, undefined, outOfScope),
        airlineContract(),
      );
      expect(note(root)).toContain(`4 of 4 ${KEPT}`);
      expect(note(root)).not.toContain(NONE);
      expect(section(root)!.textContent).toContain("no must-have term applied");
      expect(section(root)!.textContent).not.toContain("no rule applied");
    });

    it("under a contract that keeps no rule out, the old note and word stay", async () => {
      const root = await page(
        bundleWith(operator, undefined, outOfScope),
        allTier("must_have"),
      );
      expect(note(root)).toContain(`4 of 4 ${NONE}`);
      expect(section(root)!.textContent).toContain("no rule applied");
    });

    it("counts both kinds apart over one total", async () => {
      const w = await contractReportWords("lines", undefined, {
        singleContract: true,
      });
      const row = (id: string, keptOut: boolean): SubjectConversation => ({
        id,
        date: "2026-10-03",
        status: "nothing-applied",
        ...(keptOut ? { keptOut: true } : {}),
        outcome: { word: "x", tone: "na" },
        terms: [],
        open: [],
      });
      const history = readSubjectHistory({ ...operator })!;
      const ids = [...history.entries.keys()].slice(0, 3);
      const rows = [
        row(ids[0]!, true),
        row(ids[1]!, false),
        row(ids[2]!, false),
      ];
      const s = renderSubjectHistory(rows, history, 3, w)!;
      const text = [...s.querySelectorAll(".sh-note")]
        .map((e) => e.textContent)
        .join(" ");
      expect(text).toContain(`1 of 3 ${KEPT}`);
      expect(text).toContain(`2 of 3 ${NONE}`);
    });

    it("goldens: the note and the rows under a contract", async () => {
      const root = await page(bundleWith(operator), allTier("informational"));
      check("subject-history-operator-informational", section(root)!.outerHTML);
    });
  });

  it("goldens: the operator tier under a contract", async () => {
    const root = await page(bundleWith(operator), airlineContract());
    check("subject-history-operator-contract", section(root)!.outerHTML);
  });
});

// The canvas's own case: four conversations on four days, two resolved, two
// missed, the third a follow-up of the second. The bundle fixture holds one
// day, so the drawer is given the rows directly.
describe("subject-history drawer", () => {
  const term = (ref: string, tone: "ok" | "bad" | "ne") => ({
    ref,
    label: ref,
    tone,
  });
  const row = (
    id: string,
    date: string,
    time: string,
    status: "resolved" | "missed",
    bad: boolean,
  ): SubjectConversation => ({
    id,
    date,
    time,
    status,
    outcome: {
      word: status,
      tone: status === "resolved" ? "ok" : "bad",
    },
    terms: [term("a.one", "ok"), term("a.two", bad ? "bad" : "ok")],
    open: bad
      ? [
          {
            label: "a.two",
            wording: "Met when the refusal follows the fare rules.",
            verdict: "not met",
            tone: "bad",
            note: "The judge was 78% sure.",
          },
        ]
      : [],
    turns: 9,
    calls: 0,
  });
  const rows = [
    row("c1", "2026-10-03", "10:12", "resolved", false),
    row("c2", "2026-10-09", "16:40", "missed", true),
    row("c3", "2026-10-14", "09:02", "resolved", false),
    row("c4", "2026-10-29", "14:02", "missed", true),
  ];
  const history = readSubjectHistory({
    [MEMBER]: {
      subject_history: {
        conversations: Object.fromEntries(
          ["c1", "c2", "c3", "c4"].map((id) => [
            id,
            {
              request_labels: [id === "c1" ? "seat change" : "refund"],
              usd_band: id === "c1" ? "e+1" : "e+2",
              halves: { present: 4, of: 4 },
              customer_handle: "7f3a".repeat(16),
              ...(id === "c3" ? { follow_up_of: "c2" } : {}),
            },
          ]),
        ),
        handle_scope: {
          pack: "airline-support-outcomes",
          tier: "operator",
          salting: "per-pack",
          salt_id: "e-2026-10a",
        },
      },
    },
  })!;

  it("draws the tiles of 4, 2 of 4, 2 of 4, 0 of 4 and a five-day follow-up link", async () => {
    const w = await contractReportWords("lines", undefined, {
      singleContract: true,
    });
    const s = renderSubjectHistory(rows, history, 244, w)!;
    const big = [...s.querySelectorAll(".sh-tile b")].map((b) => b.textContent);
    expect(big).toEqual(["4", "2 of 4", "2 of 4", "0 of 4"]);
    expect(s.querySelector(".sh-tile")!.textContent).toContain(
      "October 3 to October 29 · of the report's 244",
    );
    const link = s.querySelector<HTMLElement>(".sh-link")!;
    expect(link.dataset.followUp).toBe("c3");
    expect(link.dataset.of).toBe("c2");
    expect(link.textContent).toBe("5 days to the follow-up");
    expect(s.textContent).toContain("October 9 · 16:40");
    expect(s.textContent).toContain("USD $10-99");
    // the card of a missed conversation names the term, the wording, the judge's words
    check("subject-history-spread", s.outerHTML);
  });

  it("the card builds on open and holds the three columns", async () => {
    const w = await contractReportWords("lines", undefined, {
      singleContract: true,
    });
    const s = renderSubjectHistory(rows, history, 244, w)!;
    document.body.append(s);
    const d = s.querySelector<HTMLDetailsElement>(
      'details[data-conversation="c2"]',
    )!;
    d.open = true;
    d.dispatchEvent(new Event("toggle"));
    const cols = [...d.querySelectorAll(".sh-col")].map((c) => c.textContent);
    expect(cols).toHaveLength(3);
    expect(cols[0]).toContain("9 messages, 0 tool calls");
    expect(cols[1]).toContain("Met when the refusal follows the fare rules.");
    expect(cols[2]).toContain("The judge was 78% sure.");
    s.remove();
  });

  it("refuses a link to a later conversation, and never draws a count without its denominator", async () => {
    const w = await contractReportWords("lines", undefined, {
      singleContract: true,
    });
    const later = readSubjectHistory(
      JSON.parse(
        JSON.stringify({
          [MEMBER]: {
            subject_history: {
              conversations: {
                c1: {
                  request_labels: ["x"],
                  customer_handle: "ab".repeat(32),
                  follow_up_of: "c4",
                },
                c4: { request_labels: ["x"], customer_handle: "ab".repeat(32) },
              },
              handle_scope: {
                pack: "p",
                tier: "operator",
                salting: "per-pack",
                salt_id: "s",
              },
            },
          },
        }),
      ),
    )!;
    const s = renderSubjectHistory([rows[0]!, rows[3]!], later, 244, w)!;
    expect(s.querySelector(".sh-link")).toBeNull();
    for (const tile of [...s.querySelectorAll(".sh-tile")].slice(1))
      expect(tile.textContent).toMatch(/^\d+ of 2/u);
  });
});
