// SPDX-License-Identifier: BSD-3-Clause
// The rated EU week page with its re-grades awaiting their summary, widened
// to two weeks: one Week cell names the rater, the other is blank
// (capsule-viewer#1200, #1225).
import { jsonDigest } from "@action-state-group/agent-action-capsule";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { sealEvidenceBundle } from "./sealed-bundle.js";

type Obj = Record<string, unknown>;

const testdata = (name: string): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Obj;

/**
 * Widens the week page by one week none of whose days ran: the sealed plan's
 * window (and the digests that name the plan and dataset), then each lane.
 */
async function twoWeeks(source: Obj, options: Obj): Promise<void> {
  const to = "2025-11-16";
  const documents = Object.values(source.disclosures as Obj).map(
    (d) =>
      (((d as Obj).agent_input as Obj | undefined)?.statement ?? {}) as Obj,
  );
  const result = documents.find((d) => d.dataset_ref !== undefined)!;
  const plan = documents.find((d) => d.nodes !== undefined)!;
  const dataset = documents.find((d) => d.dataset_version !== undefined)!;
  for (const node of plan.nodes as Obj[])
    if (node.operator === "traditional.window") (node.params as Obj).to = to;
  const ref = async (value: Obj): Promise<Obj> => ({
    digest_alg: "SHA-256",
    digest: await jsonDigest(value),
  });
  result.plan_ref = dataset.plan_ref = await ref(plan);
  result.dataset_ref = await ref(dataset);
  for (const view of options.charts as Obj[])
    for (const { chart } of view.lanes as { chart: Obj }[]) {
      const { capsule } = chart.usermeta as { capsule: Obj };
      (capsule.window as Obj).to = to;
      const [filter] = chart.transform as { filter: { range: Obj[] } }[];
      filter!.filter.range[1]!.date = 16;
      const values = capsule.values as Obj[];
      for (const idle of values.filter((v) => v.not_run === true))
        for (let day = 10; day <= 16; day++)
          values.push({ ...idle, x: `2025-11-${String(day)}` });
    }
}

export async function awaitingTwoWeeks(): Promise<{
  bundle: Obj;
  options: Obj;
}> {
  const source = testdata("eu-case-set-week-rated.bundle.json");
  const result = (source.disclosures as Obj)[source.root as string] as Obj;
  ((result.agent_input as Obj).statement as Obj)["x-human-regrades"] = {
    state: "rated_awaiting_summary",
    pairs: [],
    summaries: [],
    unpaired_ratings: 0,
  };
  const options = testdata("eu-case-set-week-rated.options.json");
  await twoWeeks(source, options);
  return { bundle: (await sealEvidenceBundle(source)).bundle, options };
}
