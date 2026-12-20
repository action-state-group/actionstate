// SPDX-License-Identifier: Apache-2.0
// Types for pngPixels.js, so the TypeScript suites (ts/test/visual/) import it as it is.
export interface Pixels {
  width: number;
  height: number;
  pixels: Buffer;
}
export interface Size {
  width: number;
  height: number;
}
export function decodePng(buf: Buffer): Pixels;
export function encodePng(image: Pixels): Buffer;
export function pixelDifference(
  a: Buffer,
  b: Buffer,
): { differing: number; total: number; width: number; height: number } | null;
export interface Comparison {
  sameSize: boolean;
  /** Pixels of the overlap that differ by more than the channel delta. */
  differing: number;
  /** Pixels of the overlap that differ by any amount. */
  differingAtAll: number;
  maxDelta: number;
  /** Pixels in the overlap. */
  total: number;
  /** The diff image on the union of both sizes, encoded when first read. */
  readonly diff: Buffer;
  expected: Size;
  actual: Size;
}
export function compareImages(
  expected: Buffer,
  actual: Buffer,
  options?: { channelDelta?: number },
): Comparison;
