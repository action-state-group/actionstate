// SPDX-License-Identifier: Apache-2.0
/**
 * The words of the "For checkers" block on a page that is not a receipt
 * (#600; docs/design/one-viewer.md section 2.2 point 1): a heading, then the
 * one line that names the tool, then the host's command that re-checks the
 * page. A contract report draws it inside its trust section's "Check it
 * yourself" row (Sherlock2, PR #612); any other page, in the core's
 * verification section.
 */
export const FOR_CHECKERS_HEADING = "For checkers";

/** The one line that names the tool, before the command that re-checks the page. */
export const forCheckersToolLine = (tool: string): string =>
  `The verifier is ${tool}, the command that checks this file.`;

/** The tool a host's re-check command names: its first word. */
export const toolOfHint = (hint: string): string | undefined =>
  /^\S+/u.exec(hint.trim())?.[0];
