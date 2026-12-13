// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// capsule-viewer#1418: a verified empty history is drawn as no history, and a
// calibration claim the library fails is never drawn as read.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { VERIFICATION_BANNER_LINES } from "@action-state-group/agent-action-capsule";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { calibrationBundle } from "./helpers/calibration-bundle.js";

type Obj = Record<string, unknown>;

async function draw(bundle: unknown): Promise<HTMLElement> {
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root);
  for (const fold of root.querySelectorAll("details")) {
    fold.open = true;
    fold.dispatchEvent(new Event("toggle"));
  }
  return root;
}

it("a signed empty history is drawn with the library's no-history line", async () => {
  // agent-action-capsule vectors/bundle/composed-history,
  // history-empty-history-half.
  const root = await draw(
    JSON.parse(
      readFileSync(
        resolve(
          process.cwd(),
          "../tests/testdata/verifier/empty-history-bundle.json",
        ),
        "utf8",
      ),
    ),
  );
  expect(root.querySelector("[data-refusal]")).toBeNull();
  expect(root.querySelector<HTMLElement>("[data-verify]")!.dataset.verify).toBe(
    "incomplete",
  );
  expect(root.textContent).toContain(VERIFICATION_BANNER_LINES.noHistory);
});

const paired = (ref: string): string =>
  `${ref.slice(0, ref.lastIndexOf("@"))}-calibration@1`;
const optIn = (source: Obj): void => {
  (source.extensions as Obj)["contract-report/v1"] = {};
};

it("a calibration claim with no summary says on the report that its summary cannot be read", async () => {
  const root = await draw(
    await calibrationBundle(undefined, undefined, paired, optIn),
  );
  const section = root.querySelector('[data-section="human-checks"]')!;
  expect(section.querySelector('[data-calibration="unread"]')).not.toBeNull();
  expect(section.querySelector('table[data-calibration="read"]')).toBeNull();
});

it("the same claim on the generic Result page is marked failed on calibration", async () => {
  const root = await draw(
    await calibrationBundle(
      undefined,
      undefined,
      () => "other-calibration@1",
      optIn,
    ),
  );
  expect(root.querySelector('[data-failed="calibration"]')).not.toBeNull();
});
