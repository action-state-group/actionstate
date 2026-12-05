// SPDX-License-Identifier: BSD-3-Clause
// The contract report's golden cases (contract-report-golden.test.ts), shared with its anti-hardcode test
// (contract-report-anti-hardcode.test.ts, #533): each a sealed fixture, mutated, under a wording layer.
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { jsonDigest } from "@action-state-group/agent-action-capsule";
import { sealEvidenceBundle } from "./sealed-bundle.js";
import { addRegrades } from "./regrades.js";

type Obj = Record<string, unknown>;

const WORDING = resolve(process.cwd(), "src", "wording");

/**
 * An audience pack as a host hands it over: the committed file's exact
 * bytes, bound to the digest wording/audience-packs.lock.json pins for it.
 */
export function audiencePack(file: string): { pack: string; sha256: string } {
  const lock = JSON.parse(
    readFileSync(resolve(WORDING, "audience-packs.lock.json"), "utf8"),
  ) as Record<string, { sha256: string }>;
  return {
    pack: readFileSync(resolve(WORDING, file), "utf8"),
    sha256: lock[file]!.sha256,
  };
}

function fixture(name: string): Obj {
  return JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;
}

function claims(source: Obj): Obj[] {
  return (((source.disclosures as Obj).result as Obj).agent_input as Obj)
    .claims as Obj[];
}

/**
 * The outcome fixture cut to its first four conversations, the first one
 * flipped to met on every rule and the fourth's misses to undecided, so the
 * golden holds a resolved, a missed and an undecided conversation at a
 * size a diff can be read at.
 */
function fourConversations(source: Obj): void {
  const resultDoc = ((source.disclosures as Obj).result as Obj)
    .agent_input as Obj;
  const all = resultDoc.claims as Obj[];
  const conversation = (c: Obj): string => (c.id as string).split("::")[0]!;
  const keep = [...new Set(all.map(conversation))].slice(0, 4);
  const kept = all
    .filter((c) => keep.includes(conversation(c)))
    .map((c) =>
      conversation(c) === keep[0]
        ? {
            ...c,
            verdict: "met",
            sufficiency: "SATISFIED",
            presentation: { ...(c.presentation as Obj), status: "SATISFIED" },
          }
        : conversation(c) === keep[3] && c.verdict === "not_met"
          ? {
              ...c,
              verdict: "not_evaluable",
              sufficiency: "GAP",
              presentation: {
                ...(c.presentation as Obj),
                status: "INSUFFICIENT",
              },
            }
          : c,
    );
  const buckets: Record<string, string[]> = {
    met: [],
    not_met: [],
    not_evaluable: [],
  };
  for (const claim of kept)
    buckets[claim.verdict as string]!.push(claim.id as string);
  (source.disclosures as Obj).result = {
    agent_input: {
      ...resultDoc,
      claims: kept,
      // The coverage the cut leaves, so the strip's figures are the
      // claims' own and no count-mismatch marker stands in the golden.
      aggregate: {
        ...(resultDoc.aggregate as Obj),
        coverage: {
          ...((resultDoc.aggregate as Obj).coverage as Obj),
          evaluated_population: kept.length,
        },
        buckets,
      },
    },
  };
}

function withholdAll(source: Obj): void {
  for (const claim of claims(source))
    delete (source.disclosures as Obj)[
      (claim.evidence as Obj[])[0]!.digest as string
    ];
}

const PIN = {
  model_id: "judge-model-1.2.3",
  prompt_digest: "aa".repeat(32),
  axes_digest: "bb".repeat(32),
  sampling_params: { temperature: 0 },
};

async function pinAll(source: Obj): Promise<void> {
  const digest = await jsonDigest({
    model_id: PIN.model_id,
    model_version: null,
    sampling_params: PIN.sampling_params,
    prompt_digest: PIN.prompt_digest,
    axes_digest: PIN.axes_digest,
  });
  for (const claim of claims(source)) {
    const disclosed = (source.disclosures as Obj)[
      (claim.evidence as Obj[])[0]!.digest as string
    ] as Obj | undefined;
    const report = disclosed?.agent_input as Obj | undefined;
    if (report?.judge_pin_digest === undefined) continue;
    report.judge_pin = PIN;
    report.judge_pin_digest = digest;
  }
}

const WITNESSES = [
  {
    ts_url: "https://witness.example/log",
    entry_hash: "00",
    receipt_b64: "",
    leaf_index: 0,
    tree_size: 1234,
  },
  {
    ts_url: "https://placeholder.example/",
    entry_hash: "00",
    receipt_b64: "",
    leaf_index: 0,
    tree_size: 1,
    is_stub: true,
  },
];

export interface Case {
  readonly name: string;
  readonly file: string;
  readonly page: string;
  readonly mutate?: (source: Obj) => void | Promise<void>;
  readonly witnesses?: boolean;
  /** An audience wording pack (wording/audience-packs.lock.json) the page is drawn with. */
  readonly audience?: string;
  /** A host wording layer given inline, as a plugin's pack is: entries over the default pack. */
  readonly layer?: Readonly<Record<string, string>>;
}

/** A Result that opts into contract-report/v1 with the empty block and nothing else: the generic grouping. */
function optIn(source: Obj): void {
  source.extensions = {
    ...((source.extensions as Obj | undefined) ?? {}),
    "contract-report/v1": {},
  };
}

export function inlinePack(entries: Readonly<Record<string, string>>): {
  pack: string;
  sha256: string;
} {
  const pack = JSON.stringify({
    wording_pack_version: "aac.wording-pack/v0",
    id: "test/my-rules@1",
    locale: "en",
    entries,
  });
  return { pack, sha256: createHash("sha256").update(pack).digest("hex") };
}

export const CASES: readonly Case[] = [
  {
    name: "outcome",
    file: "outcome-report-bundle.json",
    page: "outcome-report",
    mutate: fourConversations,
  },
  {
    name: "outcome-withheld",
    file: "outcome-report-bundle.json",
    page: "outcome-report",
    mutate: (s) => {
      fourConversations(s);
      withholdAll(s);
    },
  },
  {
    name: "outcome-pinned-witnessed",
    file: "outcome-report-bundle.json",
    page: "outcome-report",
    mutate: async (s) => {
      fourConversations(s);
      await pinAll(s);
    },
    witnesses: true,
  },
  { name: "eu", file: "compliance-bundle.json", page: "compliance" },
  // The generic Result page: the contract-report module's fallback for a
  // Result that opts into no card.
  { name: "result", file: "result-root-bundle.json", page: "result" },
  // The generic mode (ad-hoc reports): a Result that opts into
  // contract-report/v1 and carries neither Outcomes nor EU data.
  {
    name: "generic",
    file: "result-root-bundle.json",
    page: "contract-report",
    mutate: optIn,
  },
  // My Rules: the generic grouping under a host's own wording layer (the
  // plugin's rules report words, handed in as a pack); the module holds none
  // of them, and the trust section and the calibration section are the same.
  {
    name: "my-rules",
    file: "result-root-bundle.json",
    page: "contract-report",
    mutate: optIn,
    layer: {
      "report.title": "My Rules",
      "report.summary": "What your agent's rules do, and where they stand.",
    },
  },
  // The audience wording packs, over the same fixtures: the buyer's page
  // (consumer/en) and ours (operator/en) on the outcome fixture, the EU
  // deployer's on the compliance one. The words differ from the default
  // goldens above and nothing else does (contract-report.test.ts).
  {
    name: "outcome-consumer",
    file: "outcome-report-bundle.json",
    page: "outcome-report",
    mutate: fourConversations,
    audience: "contract-report-consumer.en.json",
  },
  {
    name: "outcome-operator",
    file: "outcome-report-bundle.json",
    page: "outcome-report",
    mutate: fourConversations,
    audience: "contract-report-operator.en.json",
  },
  {
    name: "eu-deployer",
    file: "compliance-bundle.json",
    page: "compliance",
    audience: "contract-report-eu-deployer.en.json",
  },
  {
    name: "eu-withheld",
    file: "compliance-bundle.json",
    page: "compliance",
    mutate: withholdAll,
  },
  {
    // Three calibration figures on one card that differ (#1020): 6 re-grades
    // of art5's rows, 1 comparable, 0 agreed; art50's one pair agrees.
    name: "eu-regrades",
    file: "compliance-bundle.json",
    page: "compliance",
    mutate: (s) => {
      const art5 = (task: number): string =>
        `tau2:airline:task-${task}:trial-0::art5.no_manipulation_or_deception`;
      addRegrades(s, [
        { alias: "r1", claim: art5(0), report: "s1.art5", label: "not_met" },
        {
          alias: "r2",
          claim: art5(0),
          report: "s1.art5",
          label: "out_of_scope",
        },
        {
          alias: "r3",
          claim: art5(0),
          report: "s1.art5",
          label: "not_evaluable",
        },
        {
          alias: "r4",
          claim: art5(0),
          report: "s1.art5",
          label: "met",
          withheld: true,
        },
        {
          alias: "r5",
          claim: art5(1),
          report: "s2.art5",
          label: "out_of_scope",
        },
        {
          alias: "r6",
          claim: art5(1),
          report: "s2.art5",
          label: "not_evaluable",
        },
        {
          alias: "r7",
          claim:
            "tau2:airline:task-0:trial-0::art50.disclosure_clear_or_obvious",
          report: "s1.art50j",
          label: "not_met",
        },
      ]);
    },
  },
  {
    name: "eu-pinned-witnessed",
    file: "compliance-bundle.json",
    page: "compliance",
    mutate: pinAll,
    witnesses: true,
  },
];

export async function sealed(c: Case): Promise<Obj> {
  const source = fixture(c.file);
  await c.mutate?.(source);
  const { bundle } = await sealEvidenceBundle(source);
  if (c.witnesses === true) (bundle.checkpoint as Obj).witnesses = WITNESSES;
  return bundle;
}
