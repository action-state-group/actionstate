// SPDX-License-Identifier: BSD-3-Clause
/**
 * The contract report drawn from the host's wording pack (capsule-viewer#97,
 * spec/contract-report-module-v1.md section 3). A host pack that names its
 * `layout.grouping` selects the layout and supplies every word; the data
 * comes from the sealed Result. No earlier kind's block is read on this path.
 */

import {
  readContractReport,
  type ResultRoot,
} from "@action-state-group/agent-action-capsule";
import { readCompliancePresentation } from "./compliance-presentation.js";
import { readOutcomeReportPresentation } from "./outcome-report-presentation.js";
import type {
  CompliancePresentation,
  ComplianceFinding,
  ComplianceObligation,
  ComplianceRow,
} from "./compliance-presentation.js";
import {
  checkWordingPackInput,
  wordingProblems,
  DEFAULT_PACKS,
  WordingPackError,
  type ContractReportGrouping,
  type WordingPack,
} from "./contract-report-wording.js";
import type { WordingPackInput } from "./presentation-fragment.js";

export interface PackChoice {
  readonly grouping: ContractReportGrouping;
  readonly entries: Readonly<Record<string, string>>;
}

/** The layout a pack names, when it is one this module has a default pack for. */
function declaredGrouping(
  pack: WordingPack,
): ContractReportGrouping | undefined {
  const grouping = pack.entries["layout.grouping"];
  return grouping !== undefined && Object.hasOwn(DEFAULT_PACKS, grouping)
    ? (grouping as ContractReportGrouping)
    : undefined;
}

/**
 * The host pack that selects this render's layout and words. `undefined` when
 * there is none, it names no layout, or it is refused (the page then draws as
 * it does with no pack and says the pack was refused), and also when the
 * bundle still carries an earlier kind's block and the pack names no contract:
 * a pack of page words only (an audience pack) leaves that block's page as it
 * is until the block's reader goes.
 */
export async function packChoice(
  wording: WordingPackInput | undefined,
  bundle: unknown,
): Promise<PackChoice | undefined> {
  // Only a bundle that opted into contract-report/v1, as the registry reads
  // it, reaches the module a pack can take over; an earlier card keeps its own
  // layout.
  if (wording === undefined || !readContractReport(bundle)) return undefined;
  let pack: WordingPack;
  try {
    pack = await checkWordingPackInput(wording);
  } catch (e) {
    if (e instanceof WordingPackError) return undefined;
    throw e;
  }
  const grouping = declaredGrouping(pack);
  if (
    grouping === undefined ||
    (pack.entries["report.contract_ref"] === undefined &&
      (readOutcomeReportPresentation(bundle) !== undefined ||
        readCompliancePresentation(bundle) !== undefined)) ||
    wordingProblems(pack, DEFAULT_PACKS[grouping]).length > 0
  )
    return undefined;
  return { grouping, entries: pack.entries };
}

/**
 * The `contract_ref` a pack says its contract words are for, when the Result
 * cites another. Read from any pack that checks, whether or not it names a
 * layout.
 */
export async function otherContract(
  wording: WordingPackInput | undefined,
  result: ResultRoot,
): Promise<string | undefined> {
  if (wording === undefined) return undefined;
  let declared: string | undefined;
  try {
    declared = (await checkWordingPackInput(wording)).entries[
      "report.contract_ref"
    ];
  } catch (e) {
    if (e instanceof WordingPackError) return undefined;
    throw e;
  }
  if (declared === undefined) return undefined;
  const cited = contractRefs(result);
  return cited.length === 1 && cited[0] === declared ? undefined : declared;
}

/** The contracts the requirement claims cite. */
export function contractRefs(result: ResultRoot): readonly string[] {
  return [
    ...new Set(
      result.claims
        .filter((c) => c.type !== "calibration")
        .map((c) => c.contractRef),
    ),
  ];
}

/**
 * The EU card's mapping, from the pack. The obligation texts are drawn only
 * when the pack names the one contract the Result cites
 * (`report.contract_ref`). Every requirement the claims name has a row: with
 * no words for it, its ref. Whether an obligation is in force is the sealed
 * claims'.
 */
export function presentationFromPack(
  choice: PackChoice,
  result: ResultRoot,
): { presentation: CompliancePresentation; hasText: boolean } {
  const refs = contractRefs(result);
  const matches =
    refs.length === 1 && choice.entries["report.contract_ref"] === refs[0];
  let hasText = false;
  const texts = new Set<string>();
  const word = (key: string): string | undefined => {
    if (!matches || !Object.hasOwn(choice.entries, key)) return undefined;
    hasText = true;
    texts.add(choice.entries[key]!);
    return choice.entries[key];
  };
  const groups = new Map<string, Map<string, boolean>>();
  for (const claim of result.claims) {
    if (claim.type === "calibration") continue;
    const ref = claim.requirementRef;
    const dot = ref.indexOf(".");
    if (dot <= 0) continue;
    const key = ref.slice(0, dot);
    const rows = groups.get(key) ?? new Map<string, boolean>();
    rows.set(ref, (rows.get(ref) ?? true) && claim.later === true);
    groups.set(key, rows);
  }
  const finding = (ref: string): ComplianceFinding | undefined => {
    const id = word(`row.${ref}.finding_id`);
    const ownerDue = word(`row.${ref}.finding_owner`);
    if (id === undefined || ownerDue === undefined) return undefined;
    const severity = word(`row.${ref}.finding_severity`);
    const recommendation = word(`row.${ref}.finding_recommendation`);
    if (severity !== undefined && recommendation !== undefined)
      return { id, severity, recommendation, ownerDue };
    const observed = word(`row.${ref}.finding`);
    return observed === undefined ? undefined : { id, observed, ownerDue };
  };
  let version: 1 | 2 = 2;
  const obligations = [...groups].map(([key, rows]): ComplianceObligation => {
    const judgedTerms: string[] = [];
    for (let i = 1; ; i += 1) {
      const term = word(`group.${key}.judged_term.${i}`);
      if (term === undefined) break;
      judgedTerms.push(term);
    }
    return {
      key,
      article: word(`group.${key}.citation`) ?? key,
      title: word(`group.${key}.title`) ?? key,
      plain: word(`group.${key}.summary`) ?? "not stated",
      judgedTerms,
      applicability: {
        status: [...rows.values()].every((later) => later)
          ? "future"
          : "in_force",
        note: word(`group.${key}.applicability`) ?? "not stated",
      },
      method: word(`group.${key}.method`) ?? "not stated",
      rows: [...rows.keys()].map((ref): ComplianceRow => {
        const desc = word(`row.${ref}.detail`);
        const ruleId = word(`row.${ref}.rule_id`);
        const note = word(`row.${ref}.not_evaluable`);
        const found = finding(ref);
        if (found !== undefined && "severity" in found) version = 1;
        return {
          criterionId: ref,
          name: word(`row.${ref}.label`) ?? ref,
          ...(desc === undefined ? {} : { desc }),
          ...(ruleId === undefined ? {} : { ruleId }),
          ...(note === undefined ? {} : { notEvaluableNote: note }),
          ...(found === undefined ? {} : { finding: found }),
        };
      }),
    };
  });
  const protocol = word("report.quality_protocol");
  const cadence = word("report.quality_cadence");
  const note = word("report.quality_note");
  const rubricVersion = word("report.rubric_version");
  const presentation: CompliancePresentation = {
    enabled: true,
    fromPack: true,
    packTexts: texts,
    version,
    regulation: word("report.regulation") ?? "",
    ...(rubricVersion === undefined ? {} : { rubricVersion }),
    obligations,
    ...(protocol === undefined && cadence === undefined && note === undefined
      ? {}
      : {
          qualityProtocol: {
            ...(protocol === undefined ? {} : { protocol }),
            ...(cadence === undefined ? {} : { cadence }),
            ...(note === undefined ? {} : { note }),
          },
        }),
  };
  // After every read: a ref or "not stated" standing in for a missing text is never the pack's,
  // even where the pack writes the same words elsewhere.
  texts.delete("not stated");
  for (const [key, rows] of groups) {
    texts.delete(key);
    for (const ref of rows.keys()) texts.delete(ref);
  }
  return { presentation, hasText };
}
