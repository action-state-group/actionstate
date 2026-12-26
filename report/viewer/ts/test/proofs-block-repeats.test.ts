// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
/**
 * capsule-viewer#1092: the EU report's Proofs block says each repeated line
 * once, and every caveat it no longer repeats is still in the block.
 */
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { beforeEach, describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { inlinePack } from "./helpers/contract-report-cases.js";

const testdata = (name: string): Record<string, unknown> =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Record<string, unknown>;

async function proofs(wording?: unknown): Promise<{
  root: HTMLElement;
  block: HTMLElement;
}> {
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(
    testdata("eu-case-set-week.bundle.json"),
    root,
    undefined,
    {
      ...testdata("eu-case-set-week.options.json"),
      ...(wording === undefined ? {} : { wording }),
    } as Parameters<typeof renderEvidenceGraph>[3],
  );
  const toggle = root.querySelector<HTMLDetailsElement>(
    '[data-section="report-proofs"] details[data-level="2"]',
  )!;
  toggle.open = true;
  toggle.dispatchEvent(new Event("toggle"));
  return { root, block: toggle };
}

const times = (node: Element, text: string): number =>
  node.textContent!.split(text).length - 1;

const DATES =
  "Dates as the producer copied them from the contract, not re-checked here";
const NOT_STATED =
  "the conditions on when and to whom each applies are not stated in this report.";

beforeEach(() => {
  document.body.innerHTML = "";
});

describe("the EU Proofs block", () => {
  it("prints the Result capsule id once, under What ran (#1219)", async () => {
    const { block } = await proofs();
    const id = (testdata("eu-case-set-week.bundle.json") as { root: string })
      .root;
    expect(block.querySelectorAll("[data-session-proofs]").length).toBe(10);
    expect(times(block, id)).toBe(1);
    expect(times(block.querySelector("[data-ran]")!, id)).toBe(1);
  });

  it("says the assurance legend once, above rows that keep their sealed values", async () => {
    const { block } = await proofs();
    const part = block.querySelector('[data-section="session-proofs"]')!;
    // #1262: a bare label reads as a subheading with nothing under it, so
    // the sticky line says where the values are and what they are.
    const legend =
      "Under each requirement that has a claim: its assurance, as sealed on the claim (tier, grade, sufficiency, evidence status)";
    expect(times(part, legend)).toBe(1);
    expect(part.querySelector(".asl")!.textContent).toBe(legend);
    expect(times(part, "Assurance (as sealed on the claim)")).toBe(0);
    const values = part.querySelectorAll<HTMLElement>("[data-proof-crit] .asv");
    expect(values.length).toBeGreaterThan(100);
    for (const value of values) {
      expect(value.textContent).toMatch(
        /^tier .+ · evidence status, as the producer sealed it: /u,
      );
      expect(value.dataset.grade).toBeDefined();
    }
  });

  it("says the producer-date caveat once per session, before its first row not yet in force", async () => {
    const { block } = await proofs();
    const sessions = block.querySelectorAll("[data-session-proofs]");
    expect(sessions.length).toBe(10);
    for (const session of sessions) {
      expect(times(session, DATES)).toBe(1);
      // Every dated row states its conditions in the default pack (#1339).
      expect(times(session, NOT_STATED)).toBe(0);
      const caveat = session.querySelector("[data-later-caveat]")!;
      // every row under the caveat is one it covers
      const rows = [...session.querySelectorAll("[data-proof-crit]")];
      const after = rows.filter(
        (row) =>
          (caveat.compareDocumentPosition(row) &
            Node.DOCUMENT_POSITION_FOLLOWING) !==
          0,
      );
      expect(after.length).toBeGreaterThan(0);
      expect(after.length).toBeLessThan(rows.length);
      for (const row of rows)
        expect(
          /Applies from \d{4}-\d{2}-\d{2}: readiness only, not counted\./u.test(
            row.textContent!,
          ),
        ).toBe(after.includes(row));
      expect(times(session, "The conditions on when and to whom this")).toBe(0);
    }
  });

  it("keeps a row's stated conditions, over the default pack's", async () => {
    const first = await proofs();
    const ids = [
      ...first.block
        .querySelector("[data-session-proofs]")!
        .querySelectorAll<HTMLElement>("[data-proof-crit]"),
    ]
      .filter((row) => row.textContent!.includes("readiness only"))
      .map((row) => row.dataset.proofCrit!);
    document.body.innerHTML = "";
    const { root, block } = await proofs(
      inlinePack({ [`row.${ids[0]!}.detail`]: "Only for high-risk systems." }),
    );
    expect(root.querySelector('[data-wording="refused"]')).toBeNull();
    const session = block.querySelector("[data-session-proofs]")!;
    expect(times(session, DATES)).toBe(1);
    expect(times(session, NOT_STATED)).toBe(0);
    expect(times(session, "Only for high-risk systems.")).toBe(1);
    expect(times(session, "The conditions on when and to whom this")).toBe(0);
  });

  it.each([
    "groups.later.note.short",
    "groups.later.dates",
    "groups.later.dates-conditions-not-stated",
  ])("refuses a pack that rewords %s", async (key) => {
    // The producer's words arrive as the host's one pack, so a refused pack
    // leaves the page with no EU words at all: the generic report, with the
    // refused notice.
    const root = document.body.appendChild(document.createElement("main"));
    await renderEvidenceGraph(
      testdata("eu-case-set-week.bundle.json"),
      root,
      undefined,
      {
        ...testdata("eu-case-set-week.options.json"),
        wording: inlinePack({ [key]: "From {date}." }),
      } as Parameters<typeof renderEvidenceGraph>[3],
    );
    expect(root.querySelector('[data-wording="refused"]')).not.toBeNull();
  });
});
