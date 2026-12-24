// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// evidencebook#2524: a sealed case-set page whose copy leaves some cases out
// (only the payload commitment of each is carried) opens on Summary, and each
// such conversation row says on the row that it is not carried here.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { fillPanels } from "../src/report-levels.js";
import {
  CASE_NOT_CARRIED_ROW_NOTE,
  CASE_TEXT_WITHHELD_CONVERSATION_NOTE,
} from "../src/case-text-withheld.js";
import {
  caseBundleId,
  conversationsOf,
  makeCaseSet,
} from "./helpers/case-set.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

const testdata = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

afterEach(() => {
  document.body.replaceChildren();
});

/** The eu-week case set with `drop` of its case payloads left out of the copy. */
function week(drop: number): Obj {
  const bundle = testdata("eu-case-set-week.bundle.json");
  const payloads = (bundle.extensions as Obj)["evidencebook/payloads"] as Obj;
  for (const key of Object.keys(payloads).slice(0, drop)) delete payloads[key];
  return bundle;
}

async function draw(bundle: Obj): Promise<HTMLElement> {
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(
    bundle,
    root,
    undefined,
    testdata("eu-case-set-week.options.json"),
  );
  fillPanels(root);
  return root;
}

const text = (node: Element | null | undefined): string =>
  node?.textContent?.replace(/\s+/gu, " ").trim() ?? "";

const pressed = (root: HTMLElement): string =>
  text(root.querySelector('.cv-depth button[aria-pressed="true"]'));

const rowsNotCarried = (root: HTMLElement): string[] =>
  [...root.querySelectorAll<HTMLElement>("[data-case-not-carried]")].map(
    (n) => n.closest(".conv-h")?.querySelector(".cid")?.textContent ?? "",
  );

describe("a sealed page that leaves cases out of the copy (#2524)", () => {
  it("opens on Summary", async () => {
    expect(pressed(await draw(week(3)))).toBe("Summary");
  });

  it("a page that carries every case keeps opening on Audit", async () => {
    expect(pressed(await draw(week(0)))).toBe("Audit");
  });

  it("the page address still wins: ?depth=audit and ?depth=review", async () => {
    for (const [search, view] of [
      ["?depth=audit", "Audit"],
      ["?depth=review", "Review"],
    ] as const) {
      window.history.replaceState(null, "", `/${search}`);
      expect(pressed(await draw(week(3)))).toBe(view);
      document.body.replaceChildren();
    }
    window.history.replaceState(null, "", "/");
  });

  it("each case left out says so on its row; the others keep their own line", async () => {
    const root = await draw(week(3));
    expect(rowsNotCarried(root)).toHaveLength(3);
    for (const note of root.querySelectorAll("[data-case-not-carried]"))
      expect(text(note)).toBe(CASE_NOT_CARRIED_ROW_NOTE);
    // Beside the header's date slot, not in it: the slot is a narrow grid column.
    for (const note of root.querySelectorAll("[data-case-not-carried]"))
      expect(note.previousElementSibling?.classList.contains("cmodel")).toBe(
        true,
      );
    // The row says it once: no second "text is not in this copy" sentence beside it.
    for (const head of root.querySelectorAll(".conv-h"))
      if (head.querySelector("[data-case-not-carried]") !== null)
        expect(text(head)).not.toContain(CASE_TEXT_WITHHELD_CONVERSATION_NOTE);
    // A carried case whose text the copy withholds keeps its own note.
    const heads = [...root.querySelectorAll<HTMLElement>(".conv-h")];
    expect(heads).toHaveLength(10);
    const carried = heads.filter(
      (h) => h.querySelector("[data-case-not-carried]") === null,
    );
    expect(carried).toHaveLength(7);
    expect(
      carried.some(
        (h) =>
          text(
            h.querySelector("[data-case-text-withheld]") ?? document.body,
          ) === CASE_TEXT_WITHHELD_CONVERSATION_NOTE,
      ),
    ).toBe(true);
    expect(carried.every((h) => !text(h).includes("Not carried"))).toBe(true);
  });

  it("with every payload left out, every row says so", async () => {
    const root = await draw(week(10));
    expect(rowsNotCarried(root)).toHaveLength(10);
  });

  it("a narrow screen keeps the reason: it is not the column that screen hides", async () => {
    const root = await draw(week(3));
    for (const note of root.querySelectorAll("[data-case-not-carried]"))
      expect(note.classList.contains("cmodel")).toBe(false);
  });

  it("a header with two commitments is not read as a case left out", async () => {
    const source = testdata("outcome-report-bundle.json");
    const conversations = conversationsOf(source);
    makeCaseSet(source, { from: "2025-06-01", to: "2025-06-30" });
    const disclosures = source.disclosures as Obj;
    conversations.forEach((c, i) => {
      const input = (disclosures[caseBundleId(c)] as Obj).agent_input as Obj;
      input.payload_commitments =
        i === 0 ? ["ab".repeat(32), "cd".repeat(32)] : ["ab".repeat(32)];
    });
    const { bundle, ids } = await sealEvidenceBundle(source);
    const caseDays: Record<string, string> = {};
    for (const c of conversations)
      caseDays[ids[caseBundleId(c)]!] = "2025-06-03";
    const root = document.body.appendChild(document.createElement("main"));
    await renderEvidenceGraph(bundle, root, undefined, { caseDays });
    fillPanels(root);
    expect(root.querySelectorAll(".conv-h")).toHaveLength(conversations.length);
    expect(rowsNotCarried(root)).toHaveLength(conversations.length - 1);
  });

  it("the Outcomes page says it on the row of a case left out", async () => {
    const source = testdata("outcome-report-bundle.json");
    const conversations = conversationsOf(source);
    makeCaseSet(source, { from: "2025-06-01", to: "2025-06-30" });
    const disclosures = source.disclosures as Obj;
    for (const c of conversations) {
      const input = (disclosures[caseBundleId(c)] as Obj).agent_input as Obj;
      input.payload_commitments = ["ab".repeat(32)];
    }
    const { bundle, ids } = await sealEvidenceBundle(source);
    const caseDays: Record<string, string> = {};
    for (const c of conversations)
      caseDays[ids[caseBundleId(c)]!] = "2025-06-03";
    const root = document.body.appendChild(document.createElement("main"));
    await renderEvidenceGraph(bundle, root, undefined, { caseDays });
    fillPanels(root);
    expect(rowsNotCarried(root).length).toBe(conversations.length);
    // The Outcomes report has its own navigation and no depth control (#2416 F).
    expect(root.querySelector(".cv-depth")).toBeNull();
  });
});
