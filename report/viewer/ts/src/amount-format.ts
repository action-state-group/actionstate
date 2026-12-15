// SPDX-License-Identifier: Apache-2.0
/**
 * The one amount formatter and the one value-band formatter of the TypeScript side of the viewer (capsule-viewer#844,
 * Sherlock2's ruling (e)): an exact amount is `amountText` ("1,500 sat": a whole number of sat in sat, anything else of
 * bitcoin in msat), and a value band is its floor, `bandFloorText` ("$10"), which a page says as "<floor> tier".
 */

/** "1,000" for "1000": thousands with commas. */
export function grouped(digits: string): string {
  return digits.replace(/\B(?=(\d{3})+(?!\d))/gu, ",");
}

/**
 * An amount in words: bitcoin amounts as sat, or msat when not a whole sat;
 * any other asset as its decimal value and code.
 */
export function amountText(a: {
  readonly value: string;
  readonly code: string;
  readonly scale: number;
}): string {
  if (a.code === "BTC") {
    // Bitcoin is counted in msat; a scale finer than msat says the same amount in msat when no digit is lost.
    const finer = a.scale - 11;
    const lossless =
      a.value === "0" || finer <= 0 || a.value.endsWith("0".repeat(finer));
    if (lossless) {
      const msat =
        a.value === "0"
          ? "0"
          : finer > 0
            ? a.value.slice(0, -finer)
            : a.value + "0".repeat(-finer);
      if (msat === "0") return "0 sat";
      if (msat.length > 3 && msat.endsWith("000"))
        return `${grouped(msat.slice(0, -3))} sat`;
      return `${grouped(msat)} msat`;
    }
  }
  if (a.scale === 0) return `${grouped(a.value)} ${a.code}`;
  const padded = a.value.padStart(a.scale + 1, "0");
  const whole = padded.slice(0, padded.length - a.scale);
  return `${grouped(whole)}.${padded.slice(padded.length - a.scale)} ${a.code}`;
}

/**
 * A value band's floor in words (#692): `decade` is the power of ten of the band's floor in the asset's own unit
 * (the book's `value_band`; decade -8 of BTC is 1 sat). Bitcoin as sat or msat, USD with its symbol, any other asset as
 * its decimal and code.
 */
export function bandFloorText(currency: string, decade: number): string {
  if (currency === "BTC" && decade >= -11)
    return amountText({
      value: "1" + "0".repeat(decade + 11),
      code: "BTC",
      scale: 11,
    });
  const power =
    decade >= 0
      ? "1" + "0".repeat(decade)
      : "0." + "0".repeat(-decade - 1) + "1";
  const [whole, frac] = power.split(".") as [string, string | undefined];
  const num = grouped(whole) + (frac === undefined ? "" : "." + frac);
  return currency === "USD" ? "$" + num : num + " " + currency;
}
