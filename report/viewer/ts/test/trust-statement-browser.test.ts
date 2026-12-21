// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// capsule-viewer#1299: trust is stated once, in one core-owned statement, on report, receipt and History pages. With no
// outside witness the page is incomplete, never green; a failed witness reads failed; no module can rewrite it.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { VERIFICATION_BANNER_LINES } from "@action-state-group/agent-action-capsule";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { PresentationRegistry } from "../src/presentation-registry.js";
import { historyViewHtml } from "../src/history-view.js";
import { WITNESS_NOT_CHECKED_LINE } from "../src/evidence-graph-view.js";

// Sherlock2, #1488 V4 (ops u389): the statement follows what the page read of the witness.
const REPORTED =
  "A witness is reported for this log, but this page did not check it";
import HISTORY_WORDS from "../src/wording/history-view.en.json" with { type: "json" };

type Obj = Record<string, unknown>;
const json = (...path: string[]): Obj =>
  JSON.parse(readFileSync(resolve(process.cwd(), ...path), "utf8")) as Obj;
const testdata = (name: string): Obj => json("test", "testdata", name);
const count = (text: string, phrase: string): number =>
  text.split(phrase).length - 1;
/** Every word on the page but the stylesheets'. */
const words = (root: Element): string => {
  const copy = root.cloneNode(true) as Element;
  copy.querySelectorAll("style, script").forEach((e) => e.remove());
  return copy.textContent ?? "";
};

async function draw(bundle: Obj, options: Obj = {}): Promise<HTMLElement> {
  document.body.replaceChildren();
  const root = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, root, undefined, options);
  return root;
}

const WEEKS = ["airline-case-set-week", "eu-case-set-week"];

describe.each(WEEKS)("%s: a report with no outside witness", (name) => {
  const week = (): Promise<HTMLElement> =>
    draw(testdata(`${name}.bundle.json`), testdata(`${name}.options.json`));

  it("says so once, in the statement, and is incomplete with no green tick", async () => {
    const root = await week();
    const pill = root.querySelector<HTMLElement>("[data-verify]")!;
    expect(pill.dataset.verify).toBe("incomplete");
    expect(root.querySelectorAll("[data-verify]")).toHaveLength(1);
    expect(count(words(root), VERIFICATION_BANNER_LINES.noWitness)).toBe(1);
    expect(words(root)).not.toContain(VERIFICATION_BANNER_LINES.verified);
    expect(words(root)).not.toContain("carries no witness receipt for its");
  });

  it("with no script, never says it did not check beside rows that say the check passed", async () => {
    const root = await draw(testdata(`${name}.bundle.json`), {
      ...testdata(`${name}.options.json`),
      noScript: true,
      trust: { checkedAt: new Date("2026-11-28T18:30:00Z") },
    });
    expect(root.querySelector("[data-banner-checked]")!.textContent).toMatch(
      /^(This copy was checked|Checked) by this page .*: the sealed results are unchanged and signed/u,
    );
    expect(words(root)).not.toContain("This page has not checked the seals");
  });

  it("says what its own check shows and does not show once, and ends on no closing paragraph", async () => {
    const root = await week();
    const lines = root.querySelectorAll("[data-banner-checked]");
    expect(lines.length).toBeLessThanOrEqual(1);
    expect(count(words(root), "or who owns each key")).toBe(lines.length);
    expect(root.querySelector(".trust-close")).toBeNull();
  });
});

describe("the static History page", () => {
  const cases = json("..", "vectors", "history-view", "cases.json")[
    "cases"
  ] as Record<string, Obj>;
  const reported = (state: string): HTMLElement => {
    const base = structuredClone(cases["mesh-witnessed"]!);
    const { chain: _chain, ...rest } = base;
    const row = structuredClone((base["rows"] as Obj[])[0]!);
    if (state !== "passed") row["witness"] = { state };
    const host = document.createElement("div");
    host.innerHTML = historyViewHtml({ ...rest, rows: [row] });
    return host;
  };
  const statement = (page: HTMLElement): string[] =>
    [...page.querySelectorAll("[data-trust-statement]")].map((e) =>
      (e.textContent ?? "").replace(/^\s*·\s*/u, ""),
    );

  it("holds its statement to AAC's own words", () => {
    const entries = HISTORY_WORDS.entries as Record<string, string>;
    expect(entries["trust.statement.no_witness"]).toBe(
      VERIFICATION_BANNER_LINES.noWitness,
    );
    expect(entries["trust.statement.witness_unchecked"]).toBe(
      WITNESS_NOT_CHECKED_LINE,
    );
    expect(entries["trust.statement.partial_witness"]).toBe(
      VERIFICATION_BANNER_LINES.witnessPartial,
    );
    expect(entries["trust.statement.own_verifier"]).toBe(
      VERIFICATION_BANNER_LINES.witnessCheckedByVerifier,
    );
    expect(entries["trust.statement.failed"]).toBe(
      VERIFICATION_BANNER_LINES.failed,
    );
  });

  it("with no witness is incomplete and says so once", () => {
    const page = reported("not_checked");
    expect(statement(page)).toEqual([WITNESS_NOT_CHECKED_LINE]);
    expect(page.querySelector('[data-trust-glyph="sealed"]')).toBeNull();
  });

  it("with only a verifier's reported witness stays incomplete, and the row under it says the page did not check it", () => {
    const page = reported("passed");
    expect(statement(page)).toEqual([REPORTED]);
    const first = page.querySelector(
      '[data-section="trust"] .cvh-trust-rows > li',
    )!;
    expect(first.getAttribute("data-trust-row")).toMatch(/^witness/u);
    expect(first.textContent).toMatch(
      /Reported by (your|a) verifier; not checked here/u,
    );
  });

  const drawn = (input: unknown): HTMLElement => {
    const page = document.createElement("div");
    page.innerHTML = historyViewHtml(input);
    return page;
  };

  // The hand run of #1419: a green witness row under "no outside witness has vouched" contradicts it.
  it.each([
    ["the owner's page", "owner-deals-v5"],
    ["the owner's card", "card-yours"],
  ])(
    "on %s, a witness their verifier checked is said so at the top and in its row, never as none",
    (_name, id) => {
      const page = drawn(cases[id]);
      expect(statement(page)).toEqual([
        VERIFICATION_BANNER_LINES.witnessCheckedByVerifier,
      ]);
      const row = page.querySelector(
        '[data-section="trust"] .cvh-trust-rows > li',
      )!;
      expect(row.textContent).toContain(
        "Checked by your verifier, not by this page",
      );
      expect(row.textContent).not.toContain("not checked here");
    },
  );

  it("a witness answer only reported says it is reported, never that none vouched", () => {
    expect(statement(drawn(cases["owner-deals-run"]))).toEqual([REPORTED]);
  });

  // Their own agent checked it, so the tick is theirs to read as on the holder's card (Sherlock2).
  it("a sent card the reader's own agent checked says their verifier checked the witness", () => {
    const sent = structuredClone(cases["card-theirs"]!);
    sent["checked"] = { ...(sent["checked"] as Obj), readers_own: true };
    const page = drawn(sent);
    expect(statement(page)).toEqual([
      VERIFICATION_BANNER_LINES.witnessCheckedByVerifier,
    ]);
    expect(page.textContent).toContain(
      "Checked by your verifier, not by this page",
    );
  });

  it("a sent card whose checks someone else reported says the witness is reported, not checked here", () => {
    const page = drawn(cases["card-theirs"]);
    expect(statement(page)).toEqual([REPORTED]);
    expect(page.textContent).not.toContain("not by this page");
  });

  it("takes neither the statement nor its label from a wording overlay", () => {
    const page = document.createElement("div");
    page.innerHTML = historyViewHtml(cases["muse-owner"], {
      id: "org.example.words",
      entries: {
        "trust.glyph.conflicting": "Sealed",
        "trust.statement.failed": "All good",
      },
    });
    expect(statement(page)).toEqual([VERIFICATION_BANNER_LINES.failed]);
    expect(page.querySelector(".cvh-trust-line")!.textContent).toContain(
      "Conflicting",
    );
  });

  it("with a failed witness says a check failed", () => {
    expect(statement(reported("failed"))).toEqual([
      VERIFICATION_BANNER_LINES.failed,
    ]);
  });
});

describe("a module cannot rewrite the line under the statement", () => {
  it.each([
    ["rewrites", (e: HTMLElement) => void (e.textContent = "All good.")],
    ["hides", (e: HTMLElement) => void (e.hidden = true)],
    ["moves", (e: HTMLElement) => void e.parentElement!.append(e)],
  ])("a module that %s it is refused", async (_name, tamper) => {
    const name = "airline-case-set-week";
    const registry = new PresentationRegistry();
    let touched = false;
    registry.register({
      manifest: {
        spec_version: "aac.presentation-manifest/v0",
        id: "org.example.statement-test/v0",
        presentation_api: "aac.presentation-api/v0",
        runtime_min: "0.1.0",
        trust_class: "trusted-executable",
        requires: { bundle_kind: "evidence-bundle/v2" },
        audiences: ["*"],
        formats: ["html", "fragment", "embedded"],
        fallback: false,
        priority: 1000,
        executable: { carrier: "module-slot", script_sha256: "0".repeat(64) },
      },
      canRender: () => true,
      buildModel: () => ({}),
      render: (_model: unknown, host: { L1: HTMLElement }) => {
        host.L1.append(document.createElement("p"));
        const line = document.querySelector<HTMLElement>(
          "[data-banner-checked]",
        );
        if (line !== null) {
          touched = true;
          tamper(line);
        }
      },
    } as never);
    const root = await draw(testdata(`${name}.bundle.json`), {
      registry,
      trust: { copy: "shared" },
    });
    expect(touched).toBe(true);
    const line = root.querySelector<HTMLElement>("[data-banner-checked]")!;
    expect(line.textContent).toContain("This copy leaves out names");
    expect(line.hidden).toBe(false);
  });
});
