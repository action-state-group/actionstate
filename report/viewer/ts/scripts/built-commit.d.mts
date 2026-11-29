// SPDX-License-Identifier: Apache-2.0
export declare function builtCommitSha(cwd: string): string;
export declare function pinnedCommitSha(value: string): string;
export declare function builtIsRelease(
  cwd: string,
  commit: string,
  version: string,
): boolean;
