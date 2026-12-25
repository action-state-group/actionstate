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

// The `--bundle` argument of a re-check command that names a page: a plain
// name, or one in single quotes as a shell writes it.
const PAGE_ARGUMENT =
  /(--bundle )('(?:[^']|'\\'')*\.[Hh][Tt][Mm][Ll]?'|[A-Za-z0-9._-]+\.[Hh][Tt][Mm][Ll]?)(?= |$)/u;

/**
 * The host's re-check command, naming the page file the reader has open
 * (actionstate#3331): the host writes the name the page had when it was made,
 * and a renamed or copied file would otherwise name the old one. Only a page
 * opened as a file has a name of its own; a served page, and a command that
 * names another file (a downloaded proof), are left as written.
 */
export function commandForOpenedFile(
  hint: string,
  location:
    | { readonly protocol: string; readonly pathname: string }
    | undefined,
): string {
  if (location?.protocol !== "file:") return hint;
  let name = location.pathname.split("/").pop() ?? "";
  try {
    name = decodeURIComponent(name);
  } catch {
    return hint;
  }
  if (!/\.html?$/iu.test(name)) return hint;
  const quoted = /^[A-Za-z0-9._-]+$/u.test(name)
    ? name
    : `'${name.replaceAll("'", "'\\''")}'`;
  return hint.replace(PAGE_ARGUMENT, (_all, flag: string) => flag + quoted);
}
