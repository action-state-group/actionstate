// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
import { readFile } from "node:fs/promises";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { commandForOpenedFile } from "../src/for-checkers.js";
import { layoutLadderOverview } from "../src/technical-details.js";

const file = (name: string) => ({
  protocol: "file:",
  pathname: `/home/r/${name}`,
});

describe("the re-check command names the file the reader has open (actionstate#3331)", () => {
  const written = "capsulectl deal verify --bundle p1-receipt.html";

  it("follows a renamed or copied page", () => {
    expect(commandForOpenedFile(written, file("copy.html"))).toBe(
      "capsulectl deal verify --bundle copy.html",
    );
    expect(commandForOpenedFile(written, file("my%20receipt%20(2).html"))).toBe(
      "capsulectl deal verify --bundle 'my receipt (2).html'",
    );
    expect(commandForOpenedFile(written, file("o'brien.html"))).toBe(
      "capsulectl deal verify --bundle 'o'\\''brien.html'",
    );
  });

  it("replaces a quoted written name and keeps what follows it", () => {
    expect(
      commandForOpenedFile(
        "capsulectl deal verify --bundle 'a b.html' --witness-directory d",
        file("c.html"),
      ),
    ).toBe("capsulectl deal verify --bundle c.html --witness-directory d");
  });

  it("leaves another file's command, a served page and no location as written", () => {
    const proof = "capsulectl deal verify --bundle deal.bundle.json";
    expect(commandForOpenedFile(proof, file("c.html"))).toBe(proof);
    expect(
      commandForOpenedFile(written, {
        protocol: "https:",
        pathname: "/x/c.html",
      }),
    ).toBe(written);
    expect(commandForOpenedFile(written, undefined)).toBe(written);
    expect(commandForOpenedFile(written, file("c%ZZ.html"))).toBe(written);
  });
});

async function render(tamper: boolean): Promise<HTMLElement> {
  const bundle = JSON.parse(
    await readFile(
      resolve(process.cwd(), "test", "testdata", "week-bundle.json"),
      "utf8",
    ),
  ) as { disclosures?: Record<string, Record<string, unknown>> };
  if (tamper) {
    const [digest] = Object.keys(bundle.disclosures ?? {});
    bundle.disclosures![digest!] = { agent_output: "tampered transcript" };
  }
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root, undefined, {
    verifierHint: "example-verifier check.json",
  });
  return root;
}

describe("the opened checked section leads with the result (actionstate#3307)", () => {
  it("a failed page: counts match the rows, and no fold hides the failure", async () => {
    const root = await render(true);
    const box = root.querySelector<HTMLElement>("[data-overview]")!;
    const total = (key: string): number =>
      Number(box.querySelector(`[data-total="${key}"] strong`)!.textContent);
    const rows = [...root.querySelectorAll("li[data-check-status]")].filter(
      (li) => li.closest("ol") !== null,
    );
    const status = (value: string): number =>
      rows.filter((li) => li.getAttribute("data-check-status") === value)
        .length;
    expect(total("passed")).toBe(status("pass"));
    expect(total("run")).toBe(total("passed") + total("failed"));
    const summaries = [...root.querySelectorAll("summary .cv-over-count")];
    expect(summaries).toHaveLength(1);
    expect(total("failed")).toBeGreaterThan(0);
    expect(summaries[0]!.textContent).toBe(
      ` · ${total("failed")} failed, ${total("passed")} passed`,
    );
    // The failure is open above the folds.
    const failed = box.querySelector(
      '[data-checks="failed"], [data-failed-checks]',
    )!;
    expect(failed.closest("details.cv-over-group")).toBeNull();
    expect(box.querySelector(".cv-over-command")!.textContent).toBe(
      "example-verifier check.json",
    );
    expect(box.querySelectorAll("button.cv-over-copy").length).toBe(2);
    expect(root.querySelectorAll("details.cv-over-group[open]")).toHaveLength(
      0,
    );
  });
});

describe("the ladder's overview counts what it lists (actionstate#3307)", () => {
  const rung = (name: string, states: string): string =>
    `<li data-rung-status="${states}" data-rung="${name}"><details><summary><span class="td-t">${name}<small>s</small></span></summary></details></li>`;
  const drawn = (...rows: string[]): HTMLElement => {
    const root = document.createElement("div");
    root.innerHTML = `<h3 class="td-h">How it was checked</h3><ol>${rows.join("")}</ol>`;
    layoutLadderOverview(root);
    return root;
  };
  const total = (root: HTMLElement, key: string): string | undefined =>
    root.querySelector(`[data-total="${key}"] strong`)?.textContent ??
    undefined;
  const listed = (root: HTMLElement, name: string): (string | null)[] =>
    [...root.querySelectorAll(`[data-list="${name}"] li`)].map(
      (li) => li.textContent,
    );

  it("names each failed, unchecked and part-checked rung, with that many counted", () => {
    const root = drawn(
      rung("a", "PASS"),
      rung("b", "FAIL PASS"),
      rung("c", "NOT_CHECKED"),
      rung("d", "INCONCLUSIVE"),
      rung("e", "NOT_CHECKED PASS"),
    );
    expect(listed(root, "failed")).toEqual(["b"]);
    expect(listed(root, "not-checked")).toEqual(["c", "d"]);
    expect(listed(root, "partial")).toEqual(["e"]);
    expect([
      total(root, "run"),
      total(root, "passed"),
      total(root, "partial"),
      total(root, "failed"),
    ]).toEqual(["3", "1", "1", "1"]);
    expect(root.textContent).toContain("Not checked here (2)");
    expect(root.textContent).toContain("Checked in part (1)");
    // The failure is open above the fold, and the block is not the passing color.
    const box = root.querySelector<HTMLElement>("[data-overview]")!;
    expect(box.dataset.failed).toBe("1");
    expect(
      box.querySelector('[data-list="failed"]')!.closest("details"),
    ).toBeNull();
    expect(root.querySelector("details.cv-over-group[open]")).toBeNull();
  });

  it("has no failed or unchecked block when every rung passed", () => {
    const root = drawn(rung("a", "PASS"));
    expect(root.querySelector(".cv-over-scope")).toBeNull();
    expect(total(root, "failed")).toBe("0");
    expect(total(root, "partial")).toBeUndefined();
  });
});
