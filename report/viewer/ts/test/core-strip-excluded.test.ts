// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom

// The strip names the rules its "not applicable" count leaves out
// (actionstate#3679): one name per line, closed until asked for. The names are
// the pairs `requirements_covered` lists that no claim cites; a Result without
// that member names none and the line is as before.

import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

async function render(
  covered?: readonly string[],
  count = covered?.length,
  otherContracts: readonly string[] = [],
  packEntries?: Record<string, string>,
): Promise<HTMLElement> {
  const source = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "result-root-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  const doc = ((source.disclosures as Obj).result as Obj).agent_input as Obj;
  const coverage = (doc.aggregate as Obj).coverage as Obj;
  const cited = (doc.claims as Obj[]).map((c) => ({
    contract_ref: c.contract_ref,
    requirement_ref: c.requirement_ref,
  }));
  if (covered !== undefined) {
    const listed = new Map(cited.map((r) => [JSON.stringify(r), r]));
    for (const requirement_ref of covered) {
      const r = { contract_ref: cited[0]!.contract_ref, requirement_ref };
      listed.set(JSON.stringify(r), r);
    }
    for (const contract_ref of otherContracts) {
      const r = { contract_ref, requirement_ref: covered[0]! };
      listed.set(JSON.stringify(r), r);
    }
    coverage.requirements_covered = [...listed.values()];
    coverage.excluded_not_applicable = count;
  }
  const { bundle } = await sealEvidenceBundle(source);
  const root = document.body.appendChild(document.createElement("main"));
  const pack = JSON.stringify({
    wording_pack_version: "aac.wording-pack/v0",
    id: "test/excluded@1",
    locale: "en",
    entries: packEntries,
  });
  await renderEvidenceGraph(
    bundle,
    root,
    undefined,
    packEntries === undefined
      ? {}
      : {
          wording: {
            pack,
            sha256: createHash("sha256").update(pack).digest("hex"),
          },
        },
  );
  return root;
}

const line = (root: HTMLElement): string =>
  root.querySelector(".cv-strip .agg-line")!.textContent!;
const fold = (root: HTMLElement): HTMLDetailsElement | null =>
  root.querySelector(".cv-strip details.agg-excluded");

describe("the rules the not-applicable count leaves out", () => {
  it("are named one per line in a closed fold, and the count does not change", async () => {
    const root = await render(["r-left-out", "r-also-left-out"]);
    const f = fold(root)!;
    expect(f.open).toBe(false);
    expect(f.querySelector("summary")!.textContent).toBe(
      "Not applicable, no verdict (2):",
    );
    expect(f.querySelector("p")!.textContent).toBe(
      "The result gives no reason why a rule did not apply.",
    );
    expect([...f.querySelectorAll("li")].map((li) => li.textContent)).toEqual([
      "r-left-out",
      "r-also-left-out",
    ]);
    expect(line(root)).toContain("2 not applicable, no verdict");
    expect(f.previousElementSibling!.className).toBe("agg-line");
  });

  it("agree with the count at the top: the heading, the names and the line", async () => {
    const root = await render(["r-a", "r-b", "r-c"]);
    const f = fold(root)!;
    const top = root.querySelector<HTMLElement>(".cv-strip .agg-line")!.dataset
      .excluded;
    expect(top).toBe("3");
    expect(String(f.querySelectorAll("li").length)).toBe(top);
    expect(f.querySelector("summary")!.textContent).toContain(`(${top})`);
  });

  it("name the contract too when the Result covers more than one", async () => {
    const root = await render(["r-shared"], 2, ["org.example/other@1"]);
    const lines = [...fold(root)!.querySelectorAll("li")].map(
      (li) => li.textContent!,
    );
    expect(lines).toHaveLength(2);
    expect(lines).toContain("org.example/other@1 · r-shared");
    expect(new Set(lines).size).toBe(2);
  });

  it("take the pack's name only from a pack for this contract", async () => {
    const name = async (contract: string): Promise<string> =>
      fold(
        await render(["r-left-out"], 1, [], {
          "report.contract_ref": contract,
          "row.r-left-out.label": "The pack's name",
        }),
      )!.querySelector("li")!.textContent!;
    const own = JSON.parse(
      readFileSync(
        resolve(process.cwd(), "test", "testdata", "result-root-bundle.json"),
        "utf8",
      ),
    ).disclosures.result.agent_input.claims[0].contract_ref as string;
    expect(await name(own)).toBe("The pack's name");
    document.body.replaceChildren();
    expect(await name("org.example/another@1")).toBe("r-left-out");
  });

  it("are not drawn when the count is more than the rules no claim cites", async () => {
    const root = await render(["r-left-out"], 2);
    expect(fold(root)).toBeNull();
    expect(line(root)).toContain("2 not applicable, no verdict");
  });

  it("are not drawn when the Result has no requirements_covered", async () => {
    const root = await render();
    expect(fold(root)).toBeNull();
    expect(line(root)).toContain("1 not applicable, no verdict");
    expect(
      root.querySelector(".cv-strip .agg-line")!.nextElementSibling!.className,
    ).not.toBe("agg-excluded");
  });

  it("are not drawn when every listed rule has a claim", async () => {
    expect(fold(await render([]))).toBeNull();
  });
});
