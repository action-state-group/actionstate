// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// A real failure reads the same in every place the page says it (#2416 C): a
// case-set bundle that does not verify is refused, so the banner is red, no
// strip or evidence status claims a pass, and the verification section lists
// the failed check. The page never draws "N passed" beside a failure.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { PresentationRegistry } from "../src/presentation-registry.js";

type Obj = Record<string, unknown>;
const testdata = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

async function draw(
  tamper: boolean,
  name = "airline-case-set-week",
  extra: Obj = {},
): Promise<HTMLElement> {
  const bundle = testdata(`${name}.bundle.json`);
  if (tamper) {
    const checkpoint = bundle.checkpoint as Obj;
    const root = String(checkpoint.root ?? "");
    checkpoint.root = (root[0] === "0" ? "1" : "0") + root.slice(1);
  }
  document.body.replaceChildren();
  const main = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(bundle, main, undefined, {
    ...testdata(`${name}.options.json`),
    ...extra,
  });
  return main;
}

it("the untampered case-set page draws the strip, the evidence status and a non-failed banner", async () => {
  const page = await draw(false);
  expect(page.querySelector(".cv-status-line")).not.toBeNull();
  expect(
    page.querySelector<HTMLElement>("[data-verify]")!.dataset.verify,
  ).not.toBe("failed");
});

it("a failing check reads failed in the banner and the verification section, and no strip or evidence status says passed", async () => {
  const page = await draw(true);
  expect(page.querySelector<HTMLElement>("[data-verify]")!.dataset.verify).toBe(
    "failed",
  );
  expect(page.querySelector("[data-refusal]")).not.toBeNull();
  expect(page.querySelector(".cv-status-line")).toBeNull();
  expect(page.querySelector(".cv-counts")).toBeNull();
  expect(page.textContent).toContain("did not verify");
  // A pass count only ever follows the failures on the same line: the folded
  // checks read "2 failed, 8 passed" (actionstate#3307).
  expect(page.textContent).not.toMatch(/(?<!failed, )\b\d+ passed/u);
  expect(page.textContent).toMatch(/\d+ failed, \d+ passed/u);
});

it("the Outcomes report says its time is this copy's own; the EU case-set page keeps the old line (#2416 I)", async () => {
  const trust = { checkedAt: new Date("2026-11-28T18:30:00Z") };
  const outcome = await draw(false, "airline-case-set-week", { trust });
  expect(outcome.querySelector("[data-banner-checked]")!.textContent).toMatch(
    /^This copy was checked by this page /u,
  );
  const eu = await draw(false, "eu-case-set-week", { trust });
  expect(eu.querySelector("[data-banner-checked]")!.textContent).toMatch(
    /^Checked by this page /u,
  );
});

it("the Outcomes report's one compact evidence-status line replaces the banner, with the trust statement once in its detail (#2434)", async () => {
  const page = await draw(false, "airline-case-set-week");
  const bar = page.querySelector<HTMLElement>(".cv-status-line")!;
  expect(page.querySelectorAll("[data-verify]")).toHaveLength(1);
  expect(bar.querySelector("[data-verify]")!.textContent).toBe(
    "Evidence status",
  );
  const items = [...bar.querySelectorAll(".cv-status-item")].map(
    (item) => item.textContent,
  );
  expect(items[0]).toBe("Record integrity Passed");
  expect(items[1]).toBe("Outside witness Not provided");
  // The sentence is in the detail under the line, once, never in the line itself.
  const sentence = "No outside witness has vouched for this log";
  expect(bar.textContent).not.toContain(sentence);
  expect(page.textContent!.split(sentence)).toHaveLength(2);
  const detail = bar.nextElementSibling as HTMLElement;
  expect(detail.previousElementSibling).toBe(bar);
  // The detail is folded until the line's own button opens it, and folds again.
  const toggle = bar.querySelector<HTMLButtonElement>(".cv-status-toggle")!;
  const folded = (): boolean[] =>
    [...page.querySelectorAll<HTMLElement>("[data-banner-detail]")].map(
      (node) => node.hidden === true,
    );
  // What the check does not show is in view beside the line, with no click.
  const limit = (): boolean =>
    page.querySelector<HTMLElement>("[data-banner-checked]")!.hidden === true;
  expect(limit()).toBe(false);
  expect(folded().every(Boolean)).toBe(true);
  toggle.click();
  expect(folded().some(Boolean)).toBe(false);
  expect(toggle.getAttribute("aria-expanded")).toBe("true");
  toggle.click();
  expect(folded().every(Boolean)).toBe(true);
  expect(limit()).toBe(false);
  // The evaluation is the one placeholder judge, or points to Evidence.
  expect(items[2]).toMatch(
    /^Evaluation (Mock judge|Stand-in judge|Named under Evidence)/u,
  );
});

it("the EU case-set page gets the same line, and a failed one keeps its banner (#2434)", async () => {
  const eu = await draw(false, "eu-case-set-week");
  expect(eu.querySelectorAll("[data-verify]")).toHaveLength(1);
  expect(eu.querySelector(".cv-status-line")).not.toBeNull();
  const failed = await draw(true, "eu-case-set-week");
  expect(failed.querySelector(".cv-status-line")).toBeNull();
});

it("a page incomplete for another reason is never said to have passed (#2434)", async () => {
  const bundle = testdata("airline-case-set-week.bundle.json");
  const checkpoint = bundle.checkpoint as Obj;
  delete checkpoint["cose"];
  delete checkpoint["key_id"];
  document.body.replaceChildren();
  const main = document.body.appendChild(document.createElement("main"));
  await renderEvidenceGraph(
    bundle,
    main,
    undefined,
    testdata("airline-case-set-week.options.json"),
  );
  const items = [
    ...main.querySelectorAll(".cv-status-line .cv-status-item"),
  ].map((item) => item.textContent);
  // Not "Passed" and not a witness that was checked: the line says what the page could say.
  expect(items[0]).toBe("Record integrity Incomplete");
  expect(items[1]).toBe("Outside witness See details");
});

it("the EU case-set page's evaluation names the judge its headline names (#2434)", async () => {
  const eu = await draw(false, "eu-case-set-week");
  const items = [...eu.querySelectorAll(".cv-status-item")].map(
    (item) => item.textContent,
  );
  expect(items[2]).toBe("Evaluation Mock judge");
});

it("a module stylesheet keyed to the folded state cannot hide the line (#2434)", async () => {
  const registry = new PresentationRegistry();
  registry.register({
    manifest: {
      spec_version: "aac.presentation-manifest/v0",
      id: "org.example.fold-test/v0",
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
      const style = document.createElement("style");
      style.textContent =
        ".cv-status-line:has(+ [data-banner-detail][hidden]) .cv-status-items{display:none!important}.cv-status-line:has(+ [data-banner-detail][hidden]) .cv-status-items{opacity:0!important;scale:0!important;translate:999px!important;width:0!important}";
      host.L1.append(style);
    },
  } as never);
  const page = await draw(false, "airline-case-set-week", { registry });
  const items = page.querySelector<HTMLElement>(".cv-status-items");
  expect(items).not.toBeNull();
  expect(getComputedStyle(items!).display).not.toBe("none");
  expect(getComputedStyle(items!).opacity).not.toBe("0");
  expect(getComputedStyle(items!).scale).not.toBe("0");
});

it("styles the status line's button on a page outside the report scope too, so it is not a bare native button (#3613)", async () => {
  const page = await draw(false, "airline-case-set-week");
  const toggle = page.querySelector<HTMLButtonElement>(".cv-status-toggle")!;
  const css = [...page.ownerDocument.querySelectorAll("style")]
    .concat([...page.querySelectorAll("style")])
    .map((s) => s.textContent ?? "")
    .join("\n");
  // The rule must not depend on the report root: its selector starts at the status line itself.
  const rule = /^\.cv-status-line \.cv-status-toggle\{([^}]*)\}/mu.exec(css);
  expect(rule).not.toBeNull();
  for (const declaration of ["border:0", "background:none", "padding:0"])
    expect(rule![1]).toContain(declaration);
  expect(toggle.closest(".cv-status-line")).not.toBeNull();
});
