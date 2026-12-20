// pngPixels.js's encoder and comparison (capsule-viewer#879): what the pixel
// goldens of ts/test/visual/ rely on, checked on images small enough to state.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";
import { compareImages, decodePng, encodePng } from "./pngPixels.js";

const image = (width, height, fill) => {
  const pixels = Buffer.alloc(width * height * 4);
  for (let i = 0; i < width * height; i += 1) fill(i % width, Math.floor(i / width)).forEach((v, k) => { pixels[i * 4 + k] = v; });
  return { width, height, pixels };
};
const checker = (x, y) => ((x + y) % 2 ? [255, 255, 255, 255] : [20, 40, 60, 255]);

describe("pngPixels", () => {
  it("encodePng's output decodes to the same pixels", () => {
    const src = image(7, 5, checker);
    const back = decodePng(encodePng(src));
    expect([back.width, back.height]).toEqual([7, 5]);
    expect(back.pixels.equals(src.pixels)).toBe(true);
  });

  it("re-encodes a real Chromium screenshot to the same pixels", () => {
    const png = readFileSync(join(import.meta.dirname, "..", "ts", "test", "goldens", "evidence-graph", "rule-393.png"));
    const a = decodePng(png);
    expect(decodePng(encodePng(a)).pixels.equals(a.pixels)).toBe(true);
  });

  it("compareImages counts differing pixels above the channel delta and paints them red", () => {
    const a = image(4, 3, () => [100, 100, 100, 255]);
    const b = image(4, 3, (x, y) => (x === 1 && y === 2 ? [100, 104, 100, 255] : x === 3 && y === 0 ? [100, 100, 101, 255] : [100, 100, 100, 255]));
    const strict = compareImages(encodePng(a), encodePng(b));
    expect([strict.sameSize, strict.differing, strict.differingAtAll, strict.maxDelta, strict.total]).toEqual([true, 2, 2, 4, 12]);
    const diff = decodePng(strict.diff);
    expect([...diff.pixels.subarray((2 * 4 + 1) * 4, (2 * 4 + 1) * 4 + 4)]).toEqual([255, 0, 0, 255]);
    expect([...diff.pixels.subarray(0, 4)]).not.toEqual([255, 0, 0, 255]);
    const loose = compareImages(encodePng(a), encodePng(b), { channelDelta: 1 });
    expect([loose.differing, loose.differingAtAll]).toEqual([1, 2]);
    expect(compareImages(encodePng(a), encodePng(a)).differing).toBe(0);
  });

  it("compareImages reports a size change with both sizes and a diff on the union, the uncovered area magenta", () => {
    const r = compareImages(encodePng(image(4, 3, checker)), encodePng(image(4, 4, checker)));
    expect([r.sameSize, r.differing, r.total, r.expected, r.actual]).toEqual([false, 0, 12, { width: 4, height: 3 }, { width: 4, height: 4 }]);
    const diff = decodePng(r.diff);
    expect([diff.width, diff.height]).toEqual([4, 4]);
    expect([...diff.pixels.subarray(12 * 4, 12 * 4 + 4)]).toEqual([255, 0, 255, 255]);
    expect([...diff.pixels.subarray(0, 4)]).not.toEqual([255, 0, 255, 255]);
  });

  it("compareImages paints magenta only where exactly one image covers a pixel, when one side grows and the other shrinks", () => {
    const r = compareImages(encodePng(image(4, 3, checker)), encodePng(image(3, 4, checker)));
    expect([r.sameSize, r.total]).toEqual([false, 9]);
    const diff = decodePng(r.diff);
    const at = (x, y) => [...diff.pixels.subarray((y * 4 + x) * 4, (y * 4 + x) * 4 + 4)];
    expect([diff.width, diff.height]).toEqual([4, 4]);
    expect(at(3, 0)).toEqual([255, 0, 255, 255]); // only the expected image
    expect(at(0, 3)).toEqual([255, 0, 255, 255]); // only the actual image
    expect(at(3, 3)).toEqual([255, 255, 255, 255]); // neither
  });
});
