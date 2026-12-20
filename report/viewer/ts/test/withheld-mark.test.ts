// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

import { expect, it } from "vitest";
import type { ResultClaim } from "@action-state-group/agent-action-capsule";
import { LOCKED_ENTRIES } from "../src/contract-report-wording.js";
import { withheldCitations, withheldMark } from "../src/report-levels.js";
import { ladderWords } from "./helpers/ladder-pack.js";

const L = ladderWords();
const claim = (status: string, extra: Partial<ResultClaim> = {}): ResultClaim =>
  ({
    presentation: { kind: "disclosure", status },
    evidence: [{ digest: "sha256:aa", resolved: false }],
    failed: false,
    ...extra,
  }) as unknown as ResultClaim;

it("draws the red mark for a claim sealed WITHHELD, with no digest and no level", () => {
  const mark = withheldMark(claim("WITHHELD"), L)!;
  expect(mark.dataset.mark).toBe("withheld");
  expect(mark.textContent).toBe("Withheld by the holder");
  expect(mark.textContent).not.toMatch(/tier|level|gated|sha256/iu);
});

it("lists the cited digests in the trust section's citation list, never in the mark", () => {
  const two = claim("WITHHELD", {
    id: "c1",
    evidence: [
      { digest: "sha256:aa", resolved: false },
      { digest: "sha256:bb", resolved: true },
    ],
  });
  expect(withheldMark(two, L)!.textContent).toBe("Withheld by the holder");
  const list = withheldCitations([two], L)!;
  expect(list.querySelector("li")!.textContent).toBe(
    "c1 Withheld by the holder · cites sha256:aa, sha256:bb",
  );
  expect(list.querySelector("li")!.getAttribute("data-cites")).toBe("c1");
});

it("labels each citation with its claim, for two withheld claims citing different digests", () => {
  const a = claim("WITHHELD", {
    id: "c1",
    evidence: [{ digest: "sha256:aa", resolved: false }],
  });
  const b = claim("WITHHELD", {
    id: "c2",
    evidence: [{ digest: "sha256:bb", resolved: false }],
  });
  const items = [...withheldCitations([a, b], L)!.querySelectorAll("li")].map(
    (li) => li.textContent,
  );
  expect(items).toEqual([
    "c1 Withheld by the holder · cites sha256:aa",
    "c2 Withheld by the holder · cites sha256:bb",
  ]);
});

it("lists nothing for a claim that cites no digest, or is not withheld, or failed verification", () => {
  expect(
    withheldCitations([claim("WITHHELD", { evidence: [] })], L),
  ).toBeUndefined();
  expect(withheldCitations([claim("SATISFIED")], L)).toBeUndefined();
  expect(
    withheldCitations([claim("WITHHELD", { failed: true })], L),
  ).toBeUndefined();
});

it("draws nothing for any other status, or for a claim that failed verification", () => {
  for (const status of ["NOT_FOUND", "NOT_COMMITTED", "UNKNOWN", "SATISFIED"])
    expect(withheldMark(claim(status), L)).toBeUndefined();
  expect(withheldMark(claim("WITHHELD", { failed: true }), L)).toBeUndefined();
});

it("locks the mark's words so a pack cannot reword them", () => {
  expect(LOCKED_ENTRIES.has("card.mark.withheld")).toBe(true);
  expect(LOCKED_ENTRIES.has("card.mark.withheld.cited")).toBe(true);
});
