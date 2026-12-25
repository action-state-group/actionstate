// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * Two lines the 0.47.0 combined hand run read on real receipts: a copy of one
 * record says "1 record", and a command in the sealed "may change" line is
 * drawn as code, not between backticks.
 */
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { receiptModules } from "../src/receipt.js";
import { ARD_RUN } from "./helpers/receipt-deal-v1-pages.js";

type Obj = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any

/** *bundle*'s receipt page, the receipt module's model edited by *edit*. */
async function drawn(
  bundle: Obj,
  edit: (m: Obj) => void,
  options: object = {},
): Promise<HTMLElement> {
  const registry = createPresentationRegistry();
  for (const module of receiptModules()) {
    registry.register({
      ...module,
      buildModel: async (context: unknown) => {
        const m = (await module.buildModel(context as never)) as Obj;
        edit(m);
        return m as never;
      },
    } as typeof module);
  }
  const root = document.createElement("main");
  document.body.append(root);
  await renderEvidenceGraph(bundle, root, undefined, {
    depth: "L2",
    registry,
    ...options,
  });
  return root;
}

describe("the lines of the 0.47.0 hand run", () => {
  it("counts one record in the singular", async () => {
    const fixture = ARD_RUN.find((x) => x.name === "ard-run/kestrel-ruled")!;
    const root = await drawn(
      fixture.bundle() as Obj,
      (m) => {
        const own = (m["sealed_steps"] as Obj[]).find((s) =>
          JSON.stringify(s["book"]).includes("holder"),
        )!;
        m["sealed_steps"] = [own];
      },
      {
        verifierReport: fixture.report(),
        ...(fixture.options ? fixture.options() : {}),
      },
    );
    const line = (key: string) =>
      root.querySelector(`[data-trust-row="${key}"] [data-row-detail]`)
        ?.textContent;
    expect(line("interval_coverage")).toBe(
      "1 record, so there is no gap to check",
    );
    expect(line("checkpoint")).toMatch(
      /[Oo]ne record (in this copy )?matches its seal$/,
    );
  });

  it("draws the sealed command as code", async () => {
    const bundle = JSON.parse(
      readFileSync(
        resolve(
          process.cwd(),
          "..",
          "tests",
          "testdata",
          "receipt",
          "keep.bundle.json",
        ),
        "utf8",
      ),
    ) as Obj;
    const root = await drawn(bundle, (m) => {
      m["report"]["may_change"] =
        "make a new report with `capsulectl deal report`.";
    });
    const line = root.querySelector('[data-sealed-text="may-change"]')!;
    expect(line.textContent).not.toContain("`");
    expect(line.querySelector("code")?.textContent).toBe(
      "capsulectl deal report",
    );
  });

  it("draws a sealed line of very many commands", async () => {
    const bundle = JSON.parse(
      readFileSync(
        resolve(
          process.cwd(),
          "..",
          "tests",
          "testdata",
          "receipt",
          "keep.bundle.json",
        ),
        "utf8",
      ),
    ) as Obj;
    const root = await drawn(bundle, (m) => {
      m["report"]["may_change"] = "`a` ".repeat(70000);
    });
    const line = root.querySelector('[data-sealed-text="may-change"]')!;
    expect(line.querySelectorAll("code")).toHaveLength(70000);
  }, 120000);
});
