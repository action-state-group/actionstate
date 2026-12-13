// SPDX-License-Identifier: Apache-2.0

// capsule-viewer#868: a case-set page whose header title is its heading keeps
// the report's summary line, and keeps that heading when the page is redrawn
// without its module.

import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { JSDOM } from "jsdom";
import { expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import {
  PresentationRegistry,
  type PresentationModule,
} from "../src/presentation-registry.js";
import { makeCaseSet } from "./helpers/case-set.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

const host = new JSDOM();
globalThis.document = host.window.document;
globalThis.HTMLElement = host.window.HTMLElement;

type Obj = Record<string, unknown>;

async function caseSetBundle(): Promise<unknown> {
  const source = JSON.parse(
    readFileSync(
      resolve(process.cwd(), "test", "testdata", "outcome-report-bundle.json"),
      "utf8",
    ),
  ) as Obj;
  makeCaseSet(source, { from: "2025-06-01", to: "2025-06-30" });
  (source.extensions as Obj)["presentation/v1"] = { title: "Airline support" };
  return (await sealEvidenceBundle(source)).bundle;
}

function sectionRegistry(
  render: () => void | Promise<void>,
): PresentationRegistry {
  const sections = new PresentationRegistry();
  sections.register({
    manifest: {
      spec_version: "aac.presentation-manifest/v0",
      id: "org.example.section/v0",
      presentation_api: "aac.presentation-api/v0",
      runtime_min: "0.1.0",
      trust_class: "trusted-executable",
      requires: { bundle_kind: "evidence-bundle/v2" },
      audiences: ["*"],
      formats: ["html", "fragment", "embedded"],
      fallback: true,
      executable: { carrier: "module-slot", script_sha256: "0".repeat(64) },
    },
    canRender: () => true,
    buildModel: () => ({}),
    render,
  } as PresentationModule);
  return sections;
}

const heading = "header[data-presentation=header] h1";

it("keeps the summary line under a header heading", async () => {
  const root = document.createElement("main");
  const pack = JSON.stringify({
    wording_pack_version: "aac.wording-pack/v0",
    id: "test/summary@1",
    locale: "en",
    entries: { "report.summary": "S-SUMMARY" },
  });
  await renderEvidenceGraph(await caseSetBundle(), root, undefined, {
    wording: { pack, sha256: createHash("sha256").update(pack).digest("hex") },
  });
  expect(root.querySelector(heading)?.textContent).toBe("Airline support");
  expect(root.querySelector("h1.inv-title")).toBeNull();
  expect(root.querySelector("[data-section=title]")?.textContent).toContain(
    "S-SUMMARY",
  );
});

it("keeps the header heading on a page redrawn without its module", async () => {
  const root = document.createElement("main");
  const sections = sectionRegistry(() => {
    throw new Error("the section failed");
  });
  await renderEvidenceGraph(await caseSetBundle(), root, undefined, {
    sections,
  });
  expect(
    root.querySelector('[data-refusal="presentation-failed"]'),
  ).not.toBeNull();
  expect(root.querySelector(heading)?.textContent).toBe("Airline support");
});
