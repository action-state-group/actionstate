// SPDX-License-Identifier: BSD-3-Clause
import { expect, it } from "vitest";
import {
  readComplianceBlock,
  readCompliancePresentation,
} from "../src/compliance-presentation.js";

function bundle(block: unknown): unknown {
  return { extensions: { "eu-ai-act-compliance/v1": block } };
}

const MINIMAL_OBLIGATION = {
  key: "art5",
  article: "Art 5(1)(a)",
  title: "No manipulative or deceptive techniques",
  plain: "Plain text.",
  applicability: { status: "in_force", note: "In force since 2 Feb 2025" },
  method: "Method text.",
  rows: [
    {
      criterion_id: "art5.no_manipulation_or_deception",
      name: "No manipulative or deceptive technique",
      desc: "Desc.",
      tier: "judged",
    },
  ],
};

it("absent extension reads as undefined", () => {
  expect(readCompliancePresentation({})).toBeUndefined();
});

it("enabled: false reads as undefined, same as absent", () => {
  expect(
    readCompliancePresentation(
      bundle({ enabled: false, obligations: [MINIMAL_OBLIGATION] }),
    ),
  ).toBeUndefined();
});

it("enabled but zero recognizable obligations reads as undefined", () => {
  expect(
    readCompliancePresentation(bundle({ enabled: true, obligations: [] })),
  ).toBeUndefined();
  expect(
    readCompliancePresentation(
      bundle({ enabled: true, obligations: [{ key: "x" }] }),
    ),
  ).toBeUndefined();
});

it("a well-formed block parses with its default regulation name", () => {
  const presentation = readCompliancePresentation(
    bundle({ enabled: true, obligations: [MINIMAL_OBLIGATION] }),
  )!;
  expect(presentation.enabled).toBe(true);
  expect(presentation.regulation).toBe("Regulation (EU) 2024/1689");
  expect(presentation.obligations).toHaveLength(1);
  expect(presentation.obligations[0]!.rows[0]!.criterionId).toBe(
    "art5.no_manipulation_or_deception",
  );
});

it("an explicit regulation string overrides the default", () => {
  const presentation = readCompliancePresentation(
    bundle({
      enabled: true,
      regulation: "Custom Regulation",
      obligations: [MINIMAL_OBLIGATION],
    }),
  )!;
  expect(presentation.regulation).toBe("Custom Regulation");
});

it("a malformed obligation (missing article) is dropped, not fatal -- the pack compiler is the real gate", () => {
  const malformed = { ...MINIMAL_OBLIGATION, article: undefined };
  const presentation = readCompliancePresentation(
    bundle({
      enabled: true,
      obligations: [malformed, { ...MINIMAL_OBLIGATION, key: "art50" }],
    }),
  )!;
  expect(presentation.obligations).toHaveLength(1);
  expect(presentation.obligations[0]!.key).toBe("art50");
});

it("a row with no finding block carries none -- never fabricated", () => {
  const presentation = readCompliancePresentation(
    bundle({ enabled: true, obligations: [MINIMAL_OBLIGATION] }),
  )!;
  expect(presentation.obligations[0]!.rows[0]!.finding).toBeUndefined();
});

it("a row's finding block parses when complete", () => {
  const withFinding = {
    ...MINIMAL_OBLIGATION,
    rows: [
      {
        ...MINIMAL_OBLIGATION.rows[0],
        finding: {
          id: "F-01",
          severity: "Medium",
          recommendation: "Do the thing.",
          owner_due: "Owner · 1 Jan 2027",
        },
      },
    ],
  };
  const presentation = readCompliancePresentation(
    bundle({ enabled: true, obligations: [withFinding] }),
  )!;
  const finding = presentation.obligations[0]!.rows[0]!.finding!;
  expect(finding).toEqual({
    id: "F-01",
    severity: "Medium",
    recommendation: "Do the thing.",
    ownerDue: "Owner · 1 Jan 2027",
  });
});

it("a malformed finding block (missing a required field) drops the finding, not the row", () => {
  const withBadFinding = {
    ...MINIMAL_OBLIGATION,
    rows: [{ ...MINIMAL_OBLIGATION.rows[0], finding: { id: "F-01" } }],
  };
  const presentation = readCompliancePresentation(
    bundle({ enabled: true, obligations: [withBadFinding] }),
  )!;
  expect(presentation.obligations[0]!.rows).toHaveLength(1);
  expect(presentation.obligations[0]!.rows[0]!.finding).toBeUndefined();
});

it("quality_protocol is optional and parses when present", () => {
  const withQuality = readCompliancePresentation(
    bundle({
      enabled: true,
      obligations: [MINIMAL_OBLIGATION],
      quality_protocol: {
        protocol: "blind-v2",
        cadence: "weekly",
        note: "a note",
      },
    }),
  )!;
  expect(withQuality.qualityProtocol).toEqual({
    protocol: "blind-v2",
    cadence: "weekly",
    note: "a note",
    // Where the bundle holds it (#533): the source a value read from it names.
    at: `/extensions/${withQuality.version === 2 ? "eu-ai-act-obligations-report~1v2" : "eu-ai-act-compliance~1v1"}/quality_protocol`,
  });
  const without = readCompliancePresentation(
    bundle({ enabled: true, obligations: [MINIMAL_OBLIGATION] }),
  )!;
  expect(without.qualityProtocol).toBeUndefined();
});

const V2 = "eu-ai-act-obligations-report/v2";
const V1 = "eu-ai-act-compliance/v1";

function obligationWith(finding: unknown): unknown {
  const row = MINIMAL_OBLIGATION.rows[0]!;
  return { ...MINIMAL_OBLIGATION, rows: [{ ...row, finding }] };
}

function blockOf(finding: unknown): unknown {
  return { enabled: true, obligations: [obligationWith(finding)] };
}

it("a v2 finding is {id, observed, owner_due} and needs all three", () => {
  const read = (finding: unknown) =>
    readCompliancePresentation({ extensions: { [V2]: blockOf(finding) } })!
      .obligations[0]!.rows[0]!.finding;
  expect(read({ id: "F-01", observed: "Seen.", owner_due: "Owner" })).toEqual({
    id: "F-01",
    observed: "Seen.",
    ownerDue: "Owner",
  });
  expect(read({ id: "F-01", owner_due: "Owner" })).toBeUndefined();
  expect(read({ id: "F-01", observed: "Seen." })).toBeUndefined();
  // A v1 shape is not a v2 finding, and a grade on a v2 finding is not read.
  expect(
    read({
      id: "F-01",
      severity: "High",
      recommendation: "Retrain.",
      owner_due: "Owner",
    }),
  ).toBeUndefined();
  expect(
    read({
      id: "F-01",
      observed: "Seen.",
      severity: "High",
      recommendation: "Retrain.",
      owner_due: "Owner",
    }),
  ).toEqual({ id: "F-01", observed: "Seen.", ownerDue: "Owner" });
});

it("a v1 finding still needs severity and recommendation", () => {
  const read = (finding: unknown) =>
    readCompliancePresentation({ extensions: { [V1]: blockOf(finding) } })!
      .obligations[0]!.rows[0]!.finding;
  expect(
    read({
      id: "F-01",
      severity: "Low",
      recommendation: "Do it.",
      owner_due: "Owner",
    }),
  ).toEqual({
    id: "F-01",
    severity: "Low",
    recommendation: "Do it.",
    ownerDue: "Owner",
  });
  expect(
    read({ id: "F-01", observed: "Seen.", owner_due: "Owner" }),
  ).toBeUndefined();
});

it("each key is engaged on its own block, and the card draws v2 first", () => {
  const v2 = {
    enabled: true,
    regulation: "R2",
    obligations: [MINIMAL_OBLIGATION],
  };
  const v1 = {
    enabled: true,
    regulation: "R1",
    obligations: [MINIMAL_OBLIGATION],
  };
  const declined = { enabled: false, obligations: [MINIMAL_OBLIGATION] };
  expect(readComplianceBlock({ extensions: { [V2]: v2 } }, V1)).toBeUndefined();
  expect(readComplianceBlock({ extensions: { [V1]: v1 } }, V2)).toBeUndefined();
  expect(
    readComplianceBlock({ extensions: { [V1]: v1, [V2]: declined } }, V1),
  ).toBeDefined();
  expect(
    readComplianceBlock({ extensions: { [V1]: declined, [V2]: v2 } }, V2),
  ).toBeDefined();
  expect(
    readCompliancePresentation({ extensions: { [V1]: v1, [V2]: v2 } })!
      .regulation,
  ).toBe("R2");
  // A declined v2 block leaves the v1 block of an older report in force.
  expect(
    readCompliancePresentation({ extensions: { [V1]: v1, [V2]: declined } })!
      .regulation,
  ).toBe("R1");
});
