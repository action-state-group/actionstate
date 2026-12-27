// SPDX-License-Identifier: Apache-2.0
/**
 * A month report's page (actionstate#3655): the shell and rule list, the
 * calendar and the blind checks, built from the same models the report's own
 * views draw. It states no fact those models do not hold.
 */
import type { ResultRoot } from "@action-state-group/agent-action-capsule";

import { buildComplianceModel, regradesOfResult } from "./compliance.js";
import { complianceGiven } from "./compliance-view.js";
import { outcomeModelOf } from "./outcome-report-view.js";
import type { CompliancePresentation } from "./compliance-presentation.js";
import { monthWord } from "./month-report-wording.js";
import { readCaseDays, registerCaseDays } from "./case-day.js";
import { markCaseTextWithheld } from "./case-text-withheld.js";
import type { ContractReportGrouping } from "./contract-report-wording.js";
import {
  blindDaysOf,
  casesOfLines,
  casesOfObligations,
  renderMonthCalendar,
} from "./month-report-calendar.js";
import {
  pairsOfObligations,
  renderBlindChecks,
} from "./month-report-checks.js";
import { renderMonthReport, type MonthReportModel } from "./month-report.js";
import { FIRST_SCREEN_CSS } from "./first-screen.js";
import { MONTH_PAGE_CSS } from "./month-report-styles.js";
import {
  groupsOfLines,
  groupsOfObligations,
  monthPeriodOf,
  type Period,
} from "./month-report-rows.js";

export interface MonthPageInput {
  /** The Result, with the page's case days registered on it. */
  readonly result: ResultRoot;
  readonly period: Period;
  readonly bundle: unknown;
  readonly resultDocument: unknown;
  /** The obligations layout's presentation; absent for the rules layout. */
  readonly presentation?: CompliancePresentation;
  readonly facts: Pick<
    MonthReportModel,
    | "title"
    | "records"
    | "checks"
    | "passed"
    | "witness"
    | "alone"
    | "qualifier"
  > & { readonly failed: boolean };
}

/** The pack wordings whose report has a month page, and what its rows are. */
const MONTH_KINDS: Partial<
  Record<ContractReportGrouping, "obligations" | "rules">
> = { groups: "obligations", lines: "rules" };

/** The month page a report gets, or nothing: it keeps its other page. */
export function monthLayoutOf(
  words: ContractReportGrouping | undefined,
  result: ResultRoot,
  options: { readonly caseDays?: unknown },
) {
  const kind = words === undefined ? undefined : MONTH_KINDS[words];
  if (kind === undefined) return undefined;
  const dated = { ...result };
  registerCaseDays(dated, readCaseDays(options.caseDays as never));
  markCaseTextWithheld(dated);
  const period = monthPeriodOf(dated);
  return period === undefined ? undefined : { kind, result: dated, period };
}

function deployerOf(resultDocument: unknown): string | undefined {
  const stated = (
    resultDocument as { "x-deployment"?: { deployer?: unknown } } | undefined
  )?.["x-deployment"]?.deployer;
  return typeof stated === "string" && stated !== "" ? stated : undefined;
}

export async function renderMonthPage(
  doc: Document,
  input: MonthPageInput,
): Promise<HTMLElement> {
  const { result, period, bundle, presentation } = input;
  const given = await complianceGiven(result, bundle, input.resultDocument);
  const obligations =
    presentation === undefined
      ? undefined
      : buildComplianceModel(result, presentation, given);
  const rules =
    obligations === undefined
      ? outcomeModelOf(result, { percentages: false })
      : undefined;
  const groups = obligations
    ? groupsOfObligations(obligations)
    : groupsOfLines(rules!);
  const cases = obligations
    ? casesOfObligations(obligations)
    : casesOfLines(rules!);
  const statements = obligations?.statements;
  const suite = statements?.suite;
  const judge = statements ? statements.judgeModel : given.judgeModel;
  const judgeStated =
    (statements ? statements.judgeModelStated : given.judgeModelStated) ===
    true;
  const deployer = deployerOf(input.resultDocument);
  const { failed, ...facts } = input.facts;
  const page = renderMonthReport(doc, {
    ...facts,
    period,
    kind: obligations ? "obligations" : "rules",
    ...(suite === undefined
      ? {}
      : {
          evaluation: [suite.name, suite.revision]
            .filter((part) => part !== undefined)
            .join(" · "),
        }),
    ...(statements?.rubricVersion === undefined
      ? {}
      : { frozenRules: statements.rubricVersion }),
    ...(judge === undefined
      ? {}
      : {
          judge: judgeStated
            ? monthWord("meta.judge.stated", { model: judge })
            : judge,
        }),
    ...(deployer === undefined ? {} : { deployer }),
    cases: cases.length,
    groups,
  });
  // One reader for both layouts (compliance.ts).
  const regrades = obligations
    ? statements?.regrades
    : regradesOfResult(input.resultDocument, result);
  const pairs = obligations
    ? pairsOfObligations(obligations)
    : (regrades?.pairs ?? []);
  const blind = blindDaysOf(bundle as Parameters<typeof blindDaysOf>[0]);
  page.append(
    renderMonthCalendar(doc, {
      period,
      cases,
      groups: groups.map((g) => ({ key: g.key, name: g.title })),
      weekTotals: rules !== undefined,
      blind,
      pairs,
    }),
  );
  page.append(
    renderBlindChecks(doc, pairs, cases, regrades?.refused, regrades?.state),
  );
  // The fold's styles (the first screen's) and this page's own, each a sheet
  // the sealed page's policy lists by hash (core-runtime-styles.ts).
  for (const css of [MONTH_PAGE_CSS, FIRST_SCREEN_CSS]) {
    const style = doc.createElement("style");
    style.textContent = css;
    page.prepend(style);
  }
  // What the fold behind reads of a screen (first-screen.ts `foldBehind`):
  // whether the report failed, and the sentence printed with its fingerprint.
  const said = doc.createElement("div");
  said.className = "cv-first-check";
  said.dataset.failed = String(failed);
  const line = doc.createElement("span");
  line.className = "cv-first-line";
  line.textContent = [
    ...page.querySelectorAll("p.cv-month-check, .cv-month-check > div"),
  ]
    .map((p) => p.textContent)
    .join(" ");
  said.append(line);
  page.append(said);
  return page;
}
