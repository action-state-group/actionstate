// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
//
// capsule-viewer's overlay on agent-action-capsule's verification page
// model (agent-action-capsule#379): the registry's refusal rows and notices.
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { extensionRows } from "@action-state-group/agent-action-capsule";
import {
  presentationExtensionRows,
  presentationRefusalLine,
  presentationRefusalNotices,
  type PresentationRefusal,
} from "../src/presentation-registry.js";
import { renderEvidenceGraph } from "../src/browser.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

const refusal = (
  id: string,
  extensions: readonly string[],
): PresentationRefusal => ({
  id,
  presentation_api: "aac.presentation-api/v3",
  runtime_min: "0.1.0",
  reason: "presentation_api_unsupported",
  extensions,
  runtimeVersion: "0.1.0",
});

const outcomeRow = extensionRows([
  {
    kind: "outcome-report/v1",
    integrityCovered: true,
    status: "uninterpreted",
  },
]);

describe("presentationExtensionRows", () => {
  it("a covered block's refusal row begins 'Integrity verified;', and other rows are unchanged", () => {
    const rows = extensionRows([
      { kind: "composed/v1", integrityCovered: true, status: "uninterpreted" },
      { kind: "x-other", integrityCovered: true, status: "uninterpreted" },
    ]);
    const [refused, other] = presentationExtensionRows(rows, [
      refusal("org.example.x/v0", ["composed/v1"]),
    ]);
    expect(refused).toEqual({
      id: "composed/v1",
      integrity: "covered",
      refusal: refusal("org.example.x/v0", ["composed/v1"]),
      semantics:
        "Integrity verified; meaning not interpreted: presentation module org.example.x/v0 needs presentation API aac.presentation-api/v3, which this viewer does not implement",
    });
    expect(other).toBe(rows[1]);
  });

  it("the first refused module that requires the kind names the row", () => {
    const [row] = presentationExtensionRows(outcomeRow, [
      refusal("org.example.first/v0", ["outcome-report/v1"]),
      refusal("org.example.second/v0", ["outcome-report/v1"]),
    ]);
    expect(row!.refusal?.id).toBe("org.example.first/v0");
  });
});

describe("presentationRefusalNotices", () => {
  it("gives one line per refused module that requires no extension, in order", () => {
    const page = refusal("org.example.page/v0", []);
    const section = refusal("org.example.section/v0", []);
    expect(
      presentationRefusalNotices([
        page,
        refusal("org.example.row/v0", ["composed/v1"]),
        section,
      ]),
    ).toEqual([
      {
        id: "org.example.page/v0",
        reason: "presentation_api_unsupported",
        line: presentationRefusalLine(page),
      },
      {
        id: "org.example.section/v0",
        reason: "presentation_api_unsupported",
        line: presentationRefusalLine(section),
      },
    ]);
    expect(presentationRefusalNotices([])).toEqual([]);
  });
});

// capsule-viewer#97: the removed alias blocks have no card: each row reads as
// not interpreted, as agent-action-capsule's own reader lists an unknown kind.
it.each([
  ["compliance-bundle.json", "eu-ai-act-compliance/v1"],
  ["compliance-v2/bundle.json", "eu-ai-act-obligations-report/v2"],
  ["outcome-report-bundle.json", "outcome-report/v1"],
])("%s: the %s row is not interpreted", async (file, kind) => {
  const { bundle } = await sealEvidenceBundle(
    JSON.parse(
      readFileSync(resolve(process.cwd(), "test", "testdata", file), "utf8"),
    ),
  );
  const root = document.createElement("main");
  await renderEvidenceGraph(bundle, root, undefined, { depth: "L2" });
  const row = root.querySelector<HTMLElement>(`[data-extension-id="${kind}"]`)!;
  expect(row.dataset.semantics).toBe("uninterpreted");
  expect(row.dataset.interpreter).toBeUndefined();
});
