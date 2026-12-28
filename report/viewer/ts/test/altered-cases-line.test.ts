// The banner's line for carried cases that do not match their records (actionstate#3799): the unit is the page's own.
import { describe, expect, it } from "vitest";
import {
  carriedCaseRecords,
  payloadNamesOutsideCases,
} from "../src/case-nested.js";
import { alteredCasesLine, caseNoun } from "../src/evidence-graph-view.js";

const words = (entries: Record<string, string>) => ({
  t: (key: string, values: Record<string, string> = {}): string => {
    const text = entries[key];
    if (text === undefined) throw new Error(`no key ${key}`);
    return text.replace("{n}", values["n"] ?? "{n}");
  },
});

describe("the altered-cases line (#3799)", () => {
  it("counts in the word the page's pack counts in", () => {
    const outcomes = words({
      "lines.meta.covers.conversations.other": "{n} conversations",
    });
    const sessions = words({ "groups.count.session.other": "{n} sessions" });
    expect(caseNoun(outcomes, true)).toBe("conversations");
    expect(caseNoun(sessions, true)).toBe("sessions");
    expect(alteredCasesLine(["urn:a_1"], 50, caseNoun(sessions, true))).toBe(
      "1 of 50 carried sessions does not match what its record sealed, so it is not shown: urn:a_1.",
    );
  });

  it("says case records where one judged unit is not one case", () => {
    const outcomes = words({
      "lines.meta.covers.conversations.other": "{n} conversations",
    });
    expect(
      alteredCasesLine(["urn:a", "urn:b"], 3, caseNoun(outcomes, false)),
    ).toBe(
      "2 of 3 carried case records do not match what their records sealed, so they are not shown: urn:a, urn:b.",
    );
  });
});

describe("the carried case records (#3799)", () => {
  const header = (name: string, commitment: string) => ({
    agentInput: {
      state: "disclosed",
      payload: {
        record_type: "case_bundle",
        statement: { case: name },
        payload_commitments: [commitment],
      },
    },
  });
  const [one, two] = ["a".repeat(64), "b".repeat(64)];
  const result = {
    records: new Map<string, unknown>([
      ["1", header("urn:x", one)],
      ["2", header("urn:y", one)],
      ["3", header("urn:not_carried", two)],
      ["4", { agentInput: { state: "withheld" } }],
    ]),
  } as unknown as Parameters<typeof carriedCaseRecords>[1];

  it("counts each carried record, two that name one payload included", () => {
    const bundle = {
      extensions: { "evidencebook/payloads": { [one]: "e30" } },
    };
    expect(carriedCaseRecords(bundle, result).map((c) => c.name)).toEqual([
      "urn:x",
      "urn:y",
    ]);
    expect(carriedCaseRecords(bundle, undefined)).toEqual([]);
  });
});

describe("a payload another record names too (#3799)", () => {
  const [mine, theirs] = ["a".repeat(64), "b".repeat(64)];
  it("is not only a case's", () => {
    const bundle = {
      disclosures: {
        c: {
          agent_input: {
            record_type: "case_bundle",
            payload_commitments: [mine],
          },
        },
        r: { agent_input: { payload_commitments: [theirs] } },
      },
      records: [
        {
          capsule_id: "c",
          evidence_record_header: {
            record_type: "case_bundle",
            payload_commitments: [mine],
          },
        },
      ],
    };
    expect([...payloadNamesOutsideCases(bundle)]).toEqual([theirs]);
    // The same record's inline header says it is something else: its names count.
    expect([
      ...payloadNamesOutsideCases({
        ...bundle,
        records: [
          {
            capsule_id: "c",
            evidence_record_header: {
              record_type: "report",
              payload_commitments: [mine],
            },
          },
        ],
      }),
    ]).toEqual([theirs, mine]);
  });
});
