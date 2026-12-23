// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// capsule-viewer#1110: `renderEvidenceGraph`'s `guestRun` option reaches the
// deal receipt module; a value that is not a boolean is refused before
// anything is drawn, never read as the default page.

import { afterEach, describe, expect, it, vi } from "vitest";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
  type RenderEvidenceGraphOptions,
} from "../src/evidence-graph-view.js";
import { receiptModules } from "../src/receipt.js";
import { ARD_RUN, FIXTURES } from "./helpers/receipt-deal-v1-pages.js";

const fixture = FIXTURES.find((f) => f.name === "keep-copy")!;

function options(extra: object, of = fixture): RenderEvidenceGraphOptions {
  const registry = createPresentationRegistry();
  for (const m of receiptModules()) registry.register(m);
  return { registry, verifierReport: of.report(), ...extra };
}

const root = (): HTMLElement => {
  const el = document.createElement("main");
  el.append(document.createTextNode("before"));
  document.body.append(el);
  return el;
};

const sentence = (el: HTMLElement): string | undefined =>
  el.querySelector("[data-no-dispute]")?.textContent ?? undefined;

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("the guestRun option", () => {
  it("true says a guest run takes no dispute; false and absent draw the default page", async () => {
    for (const [extra, said] of [
      [{ guestRun: true }, "You cannot dispute a deal in the guest run."],
      [{ guestRun: false }, undefined],
      [{}, undefined],
    ] as const) {
      const el = root();
      await renderEvidenceGraph(
        fixture.bundle(),
        el,
        undefined,
        options(extra),
      );
      expect(el.querySelector("[data-top-line]")).not.toBeNull();
      expect(sentence(el)).toBe(said);
    }
  });

  // The ARD run's own sealed copies, unedited, each with its window open at its status time.
  it.each(["ard-run/alder-clean", "ard-run/kestrel-paid-short"])(
    "%s: the window and the action go, the sealed end stays",
    async (name) => {
      const of = ARD_RUN.find((f) => f.name === name)!;
      const [plain, guest] = await Promise.all(
        [{}, { guestRun: true }].map(async (extra) => {
          const el = root();
          await renderEvidenceGraph(
            of.bundle(),
            el,
            undefined,
            options({ depth: "L2", ...extra }, of),
          );
          return el;
        }),
      );
      const part = (el: HTMLElement, selector: string): string =>
        el.querySelector(selector)?.textContent ?? "";
      // The date is said once: in the top line, else on its own tile (#2786).
      const dated = [
        part(plain!, "[data-top-line]"),
        part(plain!, "[data-going]"),
        part(plain!, '[data-tile="challenge"]'),
      ].filter((said) => /can dispute .*until/u.test(said));
      expect(dated).toHaveLength(1);
      expect(plain!.querySelector('[data-surface="problem"]')).not.toBeNull();
      expect(guest!.querySelector('[data-tile="challenge"]')).toBeNull();
      expect(guest!.querySelector('[data-surface="problem"]')).toBeNull();
      const top = part(guest!, '[data-surface="top"]');
      expect(top).not.toMatch(/ can dispute /u);
      if (name.endsWith("paid-short"))
        expect(part(guest!, "[data-top-line]")).toBe(
          "The seller said delivery was not met (150 of 200 delivered).",
        );
      expect(sentence(guest!)).toBe(
        "You cannot dispute a deal in the guest run.",
      );
      const ends = (el: HTMLElement): string[] =>
        [...el.querySelectorAll("[data-td-term] dl")].map(
          (d) => d.textContent!,
        );
      expect(ends(guest!).join()).toContain("Dispute window ends");
      expect(ends(guest!)).toEqual(ends(plain!));
    },
  );

  it("reads guestRun once when the reader's keys are given too (#1428)", async () => {
    let reads = 0;
    const given = Object.defineProperty(options({}), "guestRun", {
      enumerable: true,
      get: () => (reads++ === 0 ? true : "false"),
    });
    (given as Record<string, unknown>)["candidateKeys"] = [];
    const el = root();
    await renderEvidenceGraph(fixture.bundle(), el, undefined, given);
    expect(reads).toBe(1);
    // The other options still reach the render: the page was drawn, not left at its checking state.
    expect(sentence(el)).toBe("You cannot dispute a deal in the guest run.");
  });

  it("draws from the one value it checked, whatever a later read gives", async () => {
    let reads = 0;
    const given = Object.defineProperty(options({}), "guestRun", {
      enumerable: true,
      get: () => (reads++ === 0 ? true : "false"),
    });
    const el = root();
    await renderEvidenceGraph(fixture.bundle(), el, undefined, given);
    expect(reads).toBe(1);
    expect(sentence(el)).toBe("You cannot dispute a deal in the guest run.");
  });

  it("a later change by the caller changes nothing", async () => {
    const el = root();
    const given = options({ guestRun: true }) as { guestRun?: boolean };
    const drawing = renderEvidenceGraph(fixture.bundle(), el, undefined, given);
    given.guestRun = false;
    await drawing;
    expect(sentence(el)).toBe("You cannot dispute a deal in the guest run.");
  });

  it("refuses any other value and leaves the page untouched, with or without Web Crypto", async () => {
    for (const digest of [true, false]) {
      if (!digest) vi.stubGlobal("crypto", undefined);
      for (const bad of [null, "true", "false", 1, 0, {}]) {
        const el = root();
        await expect(
          renderEvidenceGraph(
            fixture.bundle(),
            el,
            undefined,
            options({ guestRun: bad }),
          ),
        ).rejects.toThrow(TypeError);
        expect(el.innerHTML).toBe("before");
      }
    }
  });
});
