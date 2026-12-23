// SPDX-License-Identifier: Apache-2.0
import { execFileSync } from "node:child_process";

/**
 * The commit cwd's tree was built from, or "" when cwd's tracked files
 * carry uncommitted changes the running bundle might not match. Untracked
 * files (a stray log, an editor swap file) are not HEAD's code either way,
 * so they don't count: only tracked changes can make the running bundle
 * disagree with HEAD. Exported standalone so a test can exercise it against
 * a throwaway git repo, without bundling.
 */
export function builtCommitSha(cwd) {
  function git(args) {
    try {
      return execFileSync("git", args, { cwd, encoding: "utf8" }).trim();
    } catch (error) {
      throw new Error(
        `could not run \`git ${args.join(" ")}\` in ${cwd}: ${error.message}`,
      );
    }
  }
  const headSha = git(["rev-parse", "HEAD"]);
  if (!/^[0-9a-f]{40}$/u.test(headSha))
    throw new Error(
      `git rev-parse HEAD did not return a 40-hex commit sha: ${JSON.stringify(headSha)}`,
    );
  const dirty =
    git(["status", "--porcelain", "--untracked-files=no", "--", "."]) !== "";
  return dirty ? "" : headSha;
}

/**
 * The commit scripts/pageruntime.sh's check pins through
 * CAPSULE_VIEWER_PIN_COMMIT: the commit a runtime was recorded as built at,
 * which a squash merge may have dropped from the repository. The check
 * rebuilds from the tree of HEAD, whose ts/ is the recorded one, and states
 * this commit exactly as the original build did. Anything but a full 40-hex
 * sha is refused.
 */
export function pinnedCommitSha(value) {
  if (!/^[0-9a-f]{40}$/u.test(value))
    throw new Error(
      `CAPSULE_VIEWER_PIN_COMMIT is not a 40-hex commit sha: ${JSON.stringify(value)}`,
    );
  return value;
}

/**
 * Whether the tree at `commit` is the release `version` names: true only when
 * the tag `ts/v<version>` points at that very commit. A build from any other
 * commit, or from a tree with no stated commit (`""`), is not that release,
 * so its "Verified by" line says it has changes after the version. Only the
 * tag decides, so a version bumped in package.json without its release does
 * not read as released.
 */
export function builtIsRelease(cwd, commit, version) {
  if (commit === "") return false;
  try {
    return execFileSync("git", ["tag", "--points-at", commit], {
      cwd,
      encoding: "utf8",
    })
      .split("\n")
      .includes(`ts/v${version}`);
  } catch (error) {
    throw new Error(
      `could not run \`git tag --points-at ${commit}\` in ${cwd}: ${error.message}`,
    );
  }
}

/**
 * The version the release flow states this build as released through
 * CAPSULE_VIEWER_RELEASE, or "" when it does not. The company tag is pushed
 * after the page runtime is refreshed, so no ts/v<version> tag can say it
 * (docs/design/one-release.md 2.1); only the release flow sets the variable. A
 * value that is not package.json's version is refused, so a build cannot state a
 * release it is not. The tag rule of builtIsRelease stays for builds already
 * published under it.
 */
export function releaseStated(value, version) {
  if (value === undefined || value === "") return "";
  if (value !== version)
    throw new Error(
      `CAPSULE_VIEWER_RELEASE is ${JSON.stringify(value)}, not package.json's version ${JSON.stringify(version)}`,
    );
  return value;
}
