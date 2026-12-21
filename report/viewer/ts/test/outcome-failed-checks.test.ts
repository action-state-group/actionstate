// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// A real failure reads the same in every place the page says it (#2416 C): a
// case-set bundle that does not verify is refused, so the banner is red, no
// strip or evidence status claims a pass, and the verification section lists
// the failed check. The page never draws "N passed" beside a failure, which
// is why the evidence status's open-on-failure state (core-counts-exceptions)
// has no real page that reaches it.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";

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
  expect(page.textContent).not.toMatch(/\d+ passed/u);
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
  const detail = page.querySelector("[data-status-sentence]")!;
  expect(detail.previousElementSibling).toBe(bar);
  // Expanding is one click on the line's own button.
  const toggle = bar.querySelector<HTMLButtonElement>(".cv-status-toggle")!;
  expect(bar.hasAttribute("data-expanded")).toBe(false);
  toggle.click();
  expect(bar.hasAttribute("data-expanded")).toBe(true);
  expect(toggle.getAttribute("aria-expanded")).toBe("true");
});

it("a page that is not the Outcomes report keeps its full banner (#2434)", async () => {
  const eu = await draw(false, "eu-case-set-week");
  expect(eu.querySelector(".cv-status-line")).toBeNull();
});
