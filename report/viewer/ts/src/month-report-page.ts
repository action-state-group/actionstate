// SPDX-License-Identifier: Apache-2.0
/**
 * A month report's page (actionstate#3655): the shell and rule list, the
 * calendar and the blind checks, built from the same models the report's own
 * views draw. It states no fact those models do not hold.
 */
import type { ResultRoot } from "@action-state-group/agent-action-capsule";

import { buildComplianceModel } from "./compliance.js";
import { complianceGiven } from "./compliance-view.js";
import { outcomeModelOf } from "./outcome-report-view.js";
import type { CompliancePresentation } from "./compliance-presentation.js";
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
import {
  groupsOfLines,
  groupsOfObligations,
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
    "title" | "records" | "checks" | "passed" | "witness" | "alone"
  >;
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
  const deployer = deployerOf(input.resultDocument);
  const page = renderMonthReport(doc, {
    ...input.facts,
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
    ...(judge === undefined ? {} : { judge }),
    ...(deployer === undefined ? {} : { deployer }),
    cases: cases.length,
    groups,
  });
  const pairs = obligations ? pairsOfObligations(obligations) : [];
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
  // The rules layout has no reader for the re-grade pairs yet: the section is
  // left off rather than saying none were sealed.
  if (obligations)
    page.append(
      renderBlindChecks(
        doc,
        pairs,
        cases,
        statements?.regrades?.refused,
        statements?.regrades?.state,
      ),
    );
  return page;
}
