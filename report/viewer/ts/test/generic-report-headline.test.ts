// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
// The first screen's line names a rule report by the caller's title (actionstate#4186).

import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";
import { renderEvidenceGraph } from "../src/browser.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;

function source(change?: (claims: Obj[], doc: Obj) => void): Obj {
  const bundle = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "result-root-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  // Opted in, with nothing else: the empty block of contract-report/v1.
  bundle.extensions = {
    ...((bundle.extensions as Obj | undefined) ?? {}),
    "contract-report/v1": {},
  };
  const doc = ((bundle.disclosures as Obj).result as Obj).agent_input as Obj;
  change?.(doc.claims as Obj[], doc);
  return bundle;
}

function pack(entries: Record<string, string>): {
  pack: string;
  sha256: string;
} {
  const text = JSON.stringify({
    wording_pack_version: "aac.wording-pack/v0",
    id: "test/generic@1",
    locale: "en",
    entries,
  });
  return {
    pack: text,
    sha256: createHash("sha256").update(text).digest("hex"),
  };
}

async function draw(
  bundle: Obj,
  wording?: { pack: string; sha256: string },
  depth: "L0" | "L1" | "L2" = "L2",
  contract?: { text: string; sha256: string },
): Promise<HTMLElement> {
  const { bundle: sealed } = await sealEvidenceBundle(bundle);
  const root = document.createElement("main");
  await renderEvidenceGraph(sealed, root, undefined, {
    ...(wording === undefined ? {} : { wording }),
    depth,
    ...(contract === undefined ? {} : { contract }),
  });
  return root;
}

it("names the report on the first screen by the caller's title, not a plain rules pack id spoken as words (#4186)", async () => {
  const plainId = source((claims) => {
    for (const claim of claims)
      claim.contract_ref = "goose-record-keeping@0.1.0";
  });
  const line = async (wording?: {
    pack: string;
    sha256: string;
  }): Promise<string> =>
    (await draw(structuredClone(plainId), wording)).querySelector(
      ".cv-first-subject",
    )!.textContent!;
  expect(await line()).toContain("goose record keeping · version 0.1.0");
  const titled = await line(
    pack({ "report.title": "Record keeping of an imported log" }),
  );
  expect(titled).toContain("Record keeping of an imported log · version 0.1.0");
  expect(titled).not.toContain("goose");
});

const withRefs =
  (...refs: string[]) =>
  (claims: Obj[]): void => {
    claims.forEach((claim, i) => {
      claim.contract_ref = refs[i % refs.length];
    });
  };
const subjectOf = async (
  refs: string[],
  title: string | undefined,
  mutate?: (claims: Obj[], doc: Obj) => void,
): Promise<string> =>
  (
    await draw(
      source((claims, doc) => {
        withRefs(...refs)(claims);
        mutate?.(claims, doc);
      }),
      title === undefined ? undefined : pack({ "report.title": title }),
    )
  ).querySelector(".cv-first-subject")!.textContent!;

it("keeps the id where the title is blank, the reference is namespaced, or two packs are named", async () => {
  expect(await subjectOf(["a-pack@1"], "   ")).toContain("a pack · version 1");
  expect(await subjectOf(["ec:a-pack@1"], "Title")).toContain(
    "ec:a-pack · version 1",
  );
  const two = await subjectOf(["a-pack@1", "b-pack@1"], "Title");
  expect(two).toContain("a pack · version 1 · b pack · version 1");
});
