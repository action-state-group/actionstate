// Decode a PNG Chromium's Page.captureScreenshot wrote (8-bit RGB or RGBA,
// not interlaced) to RGBA pixels, with only what Node ships, count the pixels
// two screenshots differ in, and write the diff image a reviewer opens. For
// the receipt golden comparison (receipt_module_slot.test.js) and the pixel
// goldens of the nine page kinds (ts/test/visual/, capsule-viewer#879, typed
// by pngPixels.d.ts); nothing else.
import { deflateSync, inflateSync } from "node:zlib";

export function decodePng(buf) {
  if (buf.readUInt32BE(0) !== 0x89504e47) throw new Error("not a PNG");
  let off = 8;
  let width, height, colorType, bitDepth, interlace;
  const idat = [];
  while (off < buf.length) {
    const len = buf.readUInt32BE(off);
    const type = buf.toString("ascii", off + 4, off + 8);
    const data = buf.subarray(off + 8, off + 8 + len);
    if (type === "IHDR") {
      width = data.readUInt32BE(0);
      height = data.readUInt32BE(4);
      bitDepth = data[8];
      colorType = data[9];
      interlace = data[12];
    } else if (type === "IDAT") idat.push(data);
    else if (type === "IEND") break;
    off += 12 + len;
  }
  if (bitDepth !== 8 || interlace !== 0 || (colorType !== 2 && colorType !== 6)) {
    throw new Error(`unsupported PNG: bit depth ${bitDepth}, color type ${colorType}, interlace ${interlace}`);
  }
  const bpp = colorType === 6 ? 4 : 3;
  const raw = inflateSync(Buffer.concat(idat));
  const stride = width * bpp;
  const out = Buffer.alloc(width * height * 4);
  let prev = Buffer.alloc(stride);
  for (let y = 0; y < height; y += 1) {
    const filter = raw[y * (stride + 1)];
    const line = Buffer.from(raw.subarray(y * (stride + 1) + 1, (y + 1) * (stride + 1)));
    for (let x = 0; x < stride; x += 1) {
      const a = x >= bpp ? line[x - bpp] : 0;
      const b = prev[x];
      const c = x >= bpp ? prev[x - bpp] : 0;
      let add = 0;
      if (filter === 1) add = a;
      else if (filter === 2) add = b;
      else if (filter === 3) add = (a + b) >> 1;
      else if (filter === 4) {
        const p = a + b - c, pa = Math.abs(p - a), pb = Math.abs(p - b), pc = Math.abs(p - c);
        add = pa <= pb && pa <= pc ? a : pb <= pc ? b : c;
      } else if (filter !== 0) throw new Error(`bad PNG filter ${filter}`);
      line[x] = (line[x] + add) & 0xff;
    }
    for (let x = 0; x < width; x += 1) {
      out[(y * width + x) * 4] = line[x * bpp];
      out[(y * width + x) * 4 + 1] = line[x * bpp + 1];
      out[(y * width + x) * 4 + 2] = line[x * bpp + 2];
      out[(y * width + x) * 4 + 3] = bpp === 4 ? line[x * bpp + 3] : 255;
    }
    prev = line;
  }
  return { width, height, pixels: out };
}

/** How many pixels differ between two screenshots, and of how many; null when the sizes differ. */
export function pixelDifference(a, b) {
  const x = decodePng(a), y = decodePng(b);
  if (x.width !== y.width || x.height !== y.height) return null;
  let differing = 0;
  for (let i = 0; i < x.pixels.length; i += 4) {
    if (x.pixels[i] !== y.pixels[i] || x.pixels[i + 1] !== y.pixels[i + 1] || x.pixels[i + 2] !== y.pixels[i + 2] || x.pixels[i + 3] !== y.pixels[i + 3]) differing += 1;
  }
  return { differing, total: x.width * x.height, width: x.width, height: x.height };
}

const CRC_TABLE = (() => {
  const t = new Uint32Array(256);
  for (let n = 0; n < 256; n += 1) {
    let c = n;
    for (let k = 0; k < 8; k += 1) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    t[n] = c >>> 0;
  }
  return t;
})();
function crc32(buf) {
  let c = 0xffffffff;
  for (const b of buf) c = CRC_TABLE[(c ^ b) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}
function chunk(type, data) {
  const head = Buffer.alloc(8);
  head.writeUInt32BE(data.length, 0);
  head.write(type, 4, "ascii");
  const crc = Buffer.alloc(4);
  crc.writeUInt32BE(crc32(Buffer.concat([head.subarray(4), data])), 0);
  return Buffer.concat([head, data, crc]);
}

/** Encode RGBA pixels (width * height * 4 bytes) as an 8-bit RGBA PNG, filter 0 on every row. */
export function encodePng({ width, height, pixels }) {
  if (pixels.length !== width * height * 4) throw new Error(`expected ${width * height * 4} bytes of RGBA, got ${pixels.length}`);
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(width, 0);
  ihdr.writeUInt32BE(height, 4);
  ihdr[8] = 8;
  ihdr[9] = 6;
  const raw = Buffer.alloc(height * (width * 4 + 1));
  for (let y = 0; y < height; y += 1) {
    Buffer.from(pixels.buffer, pixels.byteOffset + y * width * 4, width * 4).copy(raw, y * (width * 4 + 1) + 1);
  }
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk("IHDR", ihdr),
    chunk("IDAT", deflateSync(raw)),
    chunk("IEND", Buffer.alloc(0)),
  ]);
}

/**
 * Compare two PNGs pixel by pixel. A pixel differs when any channel differs by
 * more than `channelDelta`; `differingAtAll` counts the pixels that differ by
 * any amount, in the same pass. `diff` is a PNG on the union of both sizes,
 * encoded only when read: the expected image dimmed to a third, every
 * differing pixel red, and where the sizes differ, the area exactly one image
 * covers magenta (a pixel neither covers stays white). `sameSize` says whether
 * the sizes agree; `differing` counts differing pixels in the overlap.
 */
export function compareImages(expected, actual, { channelDelta = 0 } = {}) {
  const x = decodePng(expected), y = decodePng(actual);
  const width = Math.max(x.width, y.width), height = Math.max(x.height, y.height);
  const out = Buffer.alloc(width * height * 4);
  let differing = 0, differingAtAll = 0, maxDelta = 0;
  for (let row = 0; row < height; row += 1) {
    for (let col = 0; col < width; col += 1) {
      const o = (row * width + col) * 4;
      const inX = row < x.height && col < x.width, inY = row < y.height && col < y.width;
      if (!inX || !inY) {
        if (inX || inY) { out[o] = 255; out[o + 1] = 0; out[o + 2] = 255; }
        else { out[o] = 255; out[o + 1] = 255; out[o + 2] = 255; }
        out[o + 3] = 255;
        continue;
      }
      const i = (row * x.width + col) * 4, j = (row * y.width + col) * 4;
      let d = 0;
      for (let k = 0; k < 4; k += 1) d = Math.max(d, Math.abs(x.pixels[i + k] - y.pixels[j + k]));
      maxDelta = Math.max(maxDelta, d);
      if (d > 0) differingAtAll += 1;
      if (d > channelDelta) {
        differing += 1;
        out[o] = 255; out[o + 1] = 0; out[o + 2] = 0; out[o + 3] = 255;
      } else {
        for (let k = 0; k < 3; k += 1) out[o + k] = 170 + Math.round(x.pixels[i + k] / 3);
        out[o + 3] = 255;
      }
    }
  }
  let diff;
  return {
    sameSize: x.width === y.width && x.height === y.height,
    differing,
    differingAtAll,
    maxDelta,
    total: Math.min(x.width, y.width) * Math.min(x.height, y.height),
    get diff() {
      diff ??= encodePng({ width, height, pixels: out });
      return diff;
    },
    expected: { width: x.width, height: x.height },
    actual: { width: y.width, height: y.height },
  };
}
