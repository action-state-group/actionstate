// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// One place decides the witness's name per page (capsule-viewer#607, #556 Words and X2): the first mention in
// reading order is the name the verifier reported, with the witness's domain only when the reader's directory marks
// that witness as its own (the key, never the name); every later mention is "the witness" ("The witness" opening a
// line); a page naming two different witnesses shortens neither.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { receiptModules, renderReceipt } from "../src/receipt.js";
import { RECEIPT_CORE } from "../src/receipt-core.generated.js";
import {
  CARRIERS,
  FIXTURES,
  drawPage,
} from "./helpers/receipt-deal-v1-pages.js";

type Obj = Record<string, unknown>;
const testdata = (name: string): Obj =>
  JSON.parse(
    readFileSync(
      resolve(process.cwd(), "..", "tests", "testdata", "deal-v1", name),
      "utf8",
    ),
  ) as Obj;
const DOMAIN = "(witness.example.test)";
const report = (witnessed: Obj): Obj => {
  const r = testdata("keep-copy.verify.json");
  (r["extensions"] as Obj[]).find((e) => e["kind"] === "x-deal-v1")![
    "witnessed"
  ] = witnessed;
  return r;
};
const stamped = (name: string, extra: Obj = {}): Obj => ({
  status: "verified",
  witness: name,
  at: "2026-11-25T14:41:19Z",
  ...extra,
});

async function fullPage(r: Obj): Promise<HTMLElement> {
  const registry = createPresentationRegistry();
  for (const module of receiptModules()) registry.register(module);
  const root = document.createElement("main");
  document.body.append(root);
  await renderEvidenceGraph(
    testdata("keep-copy.bundle.json"),
    root,
    undefined,
    {
      depth: "L2",
      registry,
      verifierReport: r,
    },
  );
  return root;
}
async function alone(r: Obj): Promise<HTMLElement> {
  const host = document.createElement("div");
  await renderReceipt(testdata("keep-copy.bundle.json"), host, {
    verifierReport: r,
    depth: "L2",
  });
  return host;
}
// Every mention, in page order. One in a status circle's tip (#682) or in a closed ladder row (#693) sits in a
// layer the reader has not opened; the algorithm names the first of those in full when no mention is seen.
const mentions = (root: ParentNode): HTMLElement[] =>
  Array.from(root.querySelectorAll<HTMLElement>("[data-witness-mention]"));
/** The one mention said in full: every other is "the witness". */
const fullMention = (root: ParentNode): HTMLElement => {
  const full = mentions(root).filter(
    (m) => m.getAttribute("data-witness-done") === "full",
  );
  expect(full).toHaveLength(1);
  return full[0]!;
};
const count = (text: string, part: string): number =>
  text.split(part).length - 1;

describe("the witness is named once per page, then 'the witness' (#607)", () => {
  it("a witness the directory marks as ours: full name and domain once, every later mention short", async () => {
    for (const root of [
      await fullPage(
        report(
          stamped("Action State's witness", {
            own_witness: true,
            own_witness_domain: "witness.example.test",
          }),
        ),
      ),
      await alone(
        report(
          stamped("Action State's witness", {
            own_witness: true,
            own_witness_domain: "witness.example.test",
          }),
        ),
      ),
    ]) {
      const all = mentions(root);
      // The row names no witness now (#693 step 5): the tip and, in the ladder, rung 7 do.
      expect(all.length).toBeGreaterThan(0);
      const full = fullMention(root);
      expect(full.textContent).toBe(`Action State's witness ${DOMAIN}`);
      for (const later of all.filter((m) => m !== full)) {
        expect(later.getAttribute("data-witness-done")).toBe("short");
        expect(later.textContent).toMatch(/^[Tt]he witness$/u);
      }
      const text = root.textContent ?? "";
      expect(count(text, "Action State's witness")).toBe(1);
      expect(count(text, DOMAIN)).toBe(1);
    }
  });

  it("a pinned witness the report names by its host: the host without the mark, the page's own name and domain with it", async () => {
    const HOST = "witness.example.test";
    const plain = await alone(report(stamped(HOST)));
    expect(fullMention(plain).textContent).toBe(HOST);
    expect(plain.textContent ?? "").not.toContain("Action State's witness");
    const marked = await alone(
      report(
        stamped(HOST, {
          own_witness: true,
          own_witness_domain: HOST,
          witness_name: "Action State's witness",
        }),
      ),
    );
    expect(fullMention(marked).textContent).toBe(
      `Action State's witness ${DOMAIN}`,
    );
    expect(count(marked.textContent ?? "", HOST)).toBe(1);
    // A mark with a name and no domain says the name alone.
    const noDomain = await alone(
      report(stamped(HOST, { own_witness: true, witness_name: "Our witness" })),
    );
    expect(fullMention(noDomain).textContent).toBe("Our witness");
    // No name given: the reported name, as before; a name without the mark is ignored.
    const noName = await alone(report(stamped(HOST, { own_witness: true })));
    expect(fullMention(noName).textContent).toBe(HOST);
    const blank = await alone(
      report(stamped(HOST, { own_witness: true, witness_name: "   " })),
    );
    expect(fullMention(blank).textContent).toBe(HOST);
    const blankPage = await fullPage(
      report(stamped(HOST, { own_witness: true, witness_name: "   " })),
    );
    expect(fullMention(blankPage).textContent).toBe(HOST);
    const unmarked = await alone(
      report(stamped(HOST, { witness_name: "Action State's witness" })),
    );
    expect(fullMention(unmarked).textContent).toBe(HOST);
    // A claimed name never makes a witness ours.
    const claimed = await alone(report(stamped("Action State's witness")));
    expect(fullMention(claimed).getAttribute("data-witness-own")).toBe("false");
  });

  it("the first mention is one the reader can see, not one in a closed layer", async () => {
    // At L2 the Technical details drilldown is open, so the module's own mention is one the reader sees; the tip's
    // (a hidden layer, #682) and a closed ladder row's (#693) come first in the page and are said short.
    const root = await alone(
      report(
        stamped("Action State's witness", {
          own_witness: true,
          own_witness_domain: "witness.example.test",
        }),
      ),
    );
    // A closed details shows its summary (the check list's rows, #682): a mention there is seen.
    const first = fullMention(root);
    expect(
      first.closest("summary") !== null ||
        first.closest("details:not([open])") === null,
    ).toBe(true);
  });

  it("an own witness with no domain from the host says none, and a domain that is not a plain name is dropped (#782)", async () => {
    for (const extra of [
      {},
      { own_witness_domain: "<b>x</b>" },
      { own_witness_domain: "https://witness.example.test/" },
      { own_witness_domain: 5 },
    ]) {
      const root = await alone(
        report(stamped("Example Witness", { own_witness: true, ...extra })),
      );
      const text = root.textContent ?? "";
      expect(count(text, "Example Witness")).toBe(1);
      expect(text).not.toContain("witness.example.test");
      expect(root.querySelector("[data-witness-domain]")).toBeNull();
    }
    // A domain with no mark is never said.
    const root = await alone(
      report(
        stamped("Example Witness", {
          own_witness_domain: "witness.example.test",
        }),
      ),
    );
    expect(root.textContent ?? "").not.toContain("witness.example.test");
  });

  it("the page core's line and the receipt's rows agree: one full name across both", async () => {
    const root = await fullPage(
      report(
        stamped("Example Witness", {
          own_witness: true,
          own_witness_domain: "witness.example.test",
        }),
      ),
    );
    // The page core no longer draws a witness line above the headline on a receipt (#682): the Witnessed circle's tip
    // carries the same sentence as the check list's row.
    const banner = root.querySelector('[data-tip-for="witnesses"]')!;
    const stamp = root.querySelector('[data-stamp="time_stamped"]')!;
    const row = root.querySelector("[data-witness-line]")!;
    const full = [banner, stamp, row].filter((n) =>
      (n.textContent ?? "").includes("Example Witness"),
    );
    expect(full).toHaveLength(1);
    for (const n of [banner, stamp, row])
      expect(n.textContent).toMatch(/Example Witness|[Tt]he witness/u);
  });

  it("a report that gives only a name, even Action State's, never gets a domain", async () => {
    for (const root of [
      await fullPage(report(stamped("Action State's witness"))),
      await alone(
        report(stamped("Action State's witness", { own_witness: false })),
      ),
      await alone(
        report(stamped("Action State's witness", { own_witness: "true" })),
      ),
    ]) {
      const text = root.textContent ?? "";
      expect(text).not.toContain("witness.agentactioncapsule.org");
      expect(count(text, "Action State's witness")).toBe(1);
      expect(fullMention(root).textContent).toBe("Action State's witness");
    }
  });

  it("another witness is named as reported, then 'the witness'", async () => {
    const root = await alone(
      report(stamped("Example Witness", { own_witness: false })),
    );
    const text = root.textContent ?? "";
    expect(count(text, "Example Witness")).toBe(1);
    expect(text).not.toContain("witness.agentactioncapsule.org");
    expect(text).toMatch(/Public time-stamp · checked by your verifier at /u);
  });

  it("the short name is capitalised where it opens a line and lower-case inside a sentence", () => {
    const root = document.createElement("div");
    const m = (name: string): string =>
      `<span data-witness-mention data-witness-name="${name}" data-witness-own="false">${name}</span>`;
    root.innerHTML = `<p>${m("W")}, first.</p><p>${m("W")} opens this line and ${m("W")} is inside it. ${m("W")} opens a sentence.</p><ul><li>${m("W")} · 14:41</li></ul>`;
    RECEIPT_CORE.nameWitnesses(root);
    expect(mentions(root).map((x) => x.textContent)).toEqual([
      "W",
      "The witness",
      "the witness",
      "The witness",
      "The witness",
    ]);
  });

  it("a failed or withheld time stamp that names its witness follows the same rule", async () => {
    for (const status of ["failed", "withheld"]) {
      const root = await alone(
        report({
          status,
          witness: "Example Witness",
          own_witness: true,
          own_witness_domain: "witness.example.test",
        }),
      );
      const text = root.textContent ?? "";
      expect(count(text, "Example Witness")).toBe(1);
      expect(count(text, DOMAIN)).toBe(1);
    }
  });

  it("drawn again, the same page says the same", async () => {
    const root = await alone(
      report(
        stamped("Example Witness", {
          own_witness: true,
          own_witness_domain: "witness.example.test",
        }),
      ),
    );
    const before = root.innerHTML;
    RECEIPT_CORE.nameWitnesses(root);
    expect(root.innerHTML).toBe(before);
  });
});

describe("a page naming two different witnesses shortens neither", () => {
  const mention = (name: string, own: boolean): string =>
    `<span data-witness-mention data-witness-name="${name}" data-witness-own="${own}"${own ? ' data-witness-domain="witness.example.test"' : ""}>${name}</span>`;
  it("every mention keeps its full name, and an own witness its domain each time", () => {
    const root = document.createElement("div");
    root.innerHTML = `<p>${mention("Action State's witness", true)} stamped it.</p><p>${mention("Other Witness", false)} stamped it.</p><p>${mention("Action State's witness", true)} again; ${mention("Other Witness", false)} again.</p>`;
    RECEIPT_CORE.nameWitnesses(root);
    const text = root.textContent ?? "";
    expect(text).not.toMatch(/[Tt]he witness/u);
    expect(count(text, "Action State's witness")).toBe(2);
    expect(count(text, DOMAIN)).toBe(2);
    expect(count(text, "Other Witness")).toBe(2);
  });
});

describe("edge cases of the one decision (#607)", () => {
  const mention = (name: string, own = false): string =>
    `<span data-witness-mention data-witness-name="${name}" data-witness-own="${own}"${own ? ' data-witness-domain="witness.example.test"' : ""}>${name}</span>`;
  const page = (html: string): HTMLElement => {
    const root = document.createElement("div");
    root.innerHTML = html;
    RECEIPT_CORE.nameWitnesses(root);
    return root;
  };

  it("a mention in a closed layer does not take the first full naming from a visible one", () => {
    const root = page(
      `<details><summary>x</summary><p>${mention("W", true)} stamped it.</p></details><p>${mention("W", true)} stamped it.</p>`,
    );
    const [hidden, visible] = mentions(root);
    expect(visible!.textContent).toBe(`W ${DOMAIN}`);
    expect(hidden!.textContent).toBe("The witness");
    // With nothing visible, the first mention in order still says it.
    const closedOnly = page(
      `<details><summary>x</summary><p>${mention("W")}, then ${mention("W")}.</p></details>`,
    );
    expect(mentions(closedOnly).map((m) => m.textContent)).toEqual([
      "W",
      "the witness",
    ]);
  });

  it("a link inside a sentence does not open one", () => {
    const root = page(
      `<p>${mention("W")} said it. Time-stamped by <a href="#x">${mention("W")}</a> yesterday.</p>`,
    );
    expect(root.textContent).toBe(
      "W said it. Time-stamped by the witness yesterday.",
    );
  });

  it("a name that is also an object key is counted like any other", () => {
    const root = page(
      `<p>${mention("__proto__")}, ${mention("__proto__")}.</p>`,
    );
    expect(mentions(root).map((m) => m.textContent)).toEqual([
      "__proto__",
      "the witness",
    ]);
  });
});

describe("a line that names the witness twice keeps both mentions (#607)", () => {
  it("the not-listed line on a receipt drawn on its own says the name once and 'the witness' for the second", async () => {
    const root = await alone(
      report(stamped("Example Witness", { independent_of: [] })),
    );
    const line = Array.from(root.querySelectorAll("p")).find((p) =>
      (p.textContent ?? "").includes("The directory entry for"),
    )!;
    expect(line.querySelectorAll("[data-witness-mention]")).toHaveLength(2);
    expect(line.textContent).toMatch(
      /^Time-stamped by (Example Witness|the witness) at .*The directory entry for (Example Witness|the witness) does not list it as independent of the parties\./u,
    );
  });
});

// Only the holder's own copy of the ruled dispute carries the holder's witness time stamp (the report gives one);
// every other fixture and carrier names no witness.
const NAMED_PAGES = ["ruled-dispute / null"];
const expectedPages = (): { named: string[]; unnamed: string[] } => ({
  named: NAMED_PAGES,
  unnamed: FIXTURES.flatMap((f) =>
    CARRIERS.map((c) => `${f.name} / ${c}`),
  ).filter((l) => !NAMED_PAGES.includes(l)),
});

describe("every deal page the text golden draws names the witness once in full (#607)", () => {
  // The text golden (goldens/receipt/deal-v1-text.json) holds only the receipt module's region, which leaves out the
  // page core's banner line; the full name sits there, so here the whole page is read.
  it("the whole page, in each fixture and carrier: the pages with a witness mention name it once in full", async () => {
    const named: string[] = [];
    const unnamed: string[] = [];
    for (const fixture of FIXTURES)
      for (const carrier of CARRIERS) {
        const root = await drawPage(fixture, carrier);
        const all = mentions(root);
        const label = `${fixture.name} / ${carrier}`;
        if (all.length === 0) unnamed.push(label);
        else {
          named.push(label);
          const full = fullMention(root);
          expect(
            count(
              root.textContent ?? "",
              full.getAttribute("data-witness-name")!,
            ),
            label,
          ).toBe(1);
        }
        root.remove();
      }
    // The set is fixed, so a fixture that stops naming its witness (or starts) is noticed, not skipped.
    expect({ named, unnamed }).toEqual(expectedPages());
  });
});
