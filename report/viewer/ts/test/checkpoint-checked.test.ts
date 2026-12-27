// @vitest-environment jsdom
// SPDX-License-Identifier: BSD-3-Clause
// actionstate#3710: a checkpoint checked in an earlier form is neither verified
// nor unchecked. The banner value is made by hand: the pinned
// agent-action-capsule release does not emit it yet.
import { describe, expect, it, vi } from "vitest";
import type { VerifiedBundleContext } from "@action-state-group/agent-action-capsule";

const banner = vi.hoisted(() => ({ checkpoint: "earlier-form" }));

vi.mock("@action-state-group/agent-action-capsule", () => ({
  verificationBanner: () => ({ ...banner }),
}));

import {
  checkedValue,
  checkpointChecked,
  checkpointNotChecked,
  markUncheckedCheckpoint,
} from "../src/checkpoint-checked.js";

const context = {} as VerifiedBundleContext;

const rows = (): HTMLElement => {
  const host = document.createElement("div");
  host.innerHTML =
    '<span class="seal-checkpointed" data-seal="checkpointed">checkpointed</span>' +
    '<span data-coverage-status="checkpointed" data-count="3">3 × checkpointed</span>' +
    '<p data-coverage="uncheckpointed" data-count="0">0 records uncheckpointed</p>';
  return host;
};

describe("a checkpoint checked in an earlier form (#3710)", () => {
  it("counts as checked, so no surface refuses the file or calls it unchecked", () => {
    expect(checkpointChecked(context)).toBe(true);
    expect(checkpointNotChecked(context)).toBe(false);
  });

  it("keeps the witness notice, as a verified checkpoint does", () => {
    expect(["verified", "earlier-form"].map(checkedValue)).toEqual([
      true,
      true,
    ]);
    expect(["absent", "unverified", "invalid"].map(checkedValue)).toEqual([
      false,
      false,
      false,
    ]);
  });

  it("says so on each row, never verified or not checked", () => {
    const host = rows();
    markUncheckedCheckpoint(host, context);
    const row = host.querySelector<HTMLElement>("[data-seal]")!;
    expect(row.textContent).toBe("checkpointed, earlier form");
    expect(row.dataset.seal).toBe("earlier_form");
    const why =
      "The checkpoint's signature was checked. It is written in the format of an earlier draft, so this page does not call it verified.";
    expect(row.title).toBe(why);
    expect(
      host.querySelector<HTMLElement>("[data-coverage-status]")!.title,
    ).toBe(why);
    expect(row.classList.contains("seal-checkpointed")).toBe(true);
    expect(host.querySelector("[data-coverage-status]")!.textContent).toBe(
      "3 × checkpointed, earlier form",
    );
    expect(host.querySelector("[data-coverage]")).not.toBeNull();
    const shown = host.querySelectorAll("[data-earlier-form-why]");
    expect([...shown].map((p) => p.textContent)).toEqual([why]);
    // The sentence itself says it is not called verified; the rows never do.
    for (const node of host.querySelectorAll(
      "[data-seal], [data-coverage-status]",
    ))
      expect(node.textContent).not.toMatch(/verified|not checked/);
  });

  it("leaves a verified copy it carries reading checkpointed", async () => {
    const outer = rows();
    markUncheckedCheckpoint(outer, context);
    const copy = rows();
    banner.checkpoint = "verified";
    // As the copy listing calls it under an earlier-form file.
    markUncheckedCheckpoint(copy, context, true);
    banner.checkpoint = "earlier-form";
    outer.append(copy);
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(copy.querySelector("[data-seal]")!.textContent).toBe("checkpointed");
  });

  it("relabels a row drawn later, and the earlier mark comes back", async () => {
    const host = rows();
    const restore = markUncheckedCheckpoint(host, context);
    const late = document.createElement("span");
    late.dataset.recordStatus = "checkpointed";
    host.append(late);
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(late.textContent).toBe("checkpointed, earlier form");
    restore();
    expect(host.hasAttribute("data-checkpoint-rows")).toBe(false);
  });
});
