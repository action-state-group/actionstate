// SPDX-License-Identifier: Apache-2.0
// The one amount formatter and the one value-band formatter (capsule-viewer#844, Sherlock2's ruling (e)).
//
// This file is the source of both copies: `go generate` in go/receipt inlines it into receipt_core.js's
// scripts (the block between "@inline amount-format" lines) and writes ts/src/amount-format.generated.ts from it
// (the `/*: T */` comments become TypeScript types). Edit it here and regenerate; the vectors in
// go/receipt/amount-format-vectors.json hold every copy to the same answers. ES5, no dependency.
//
// An exact amount is "1,500 sat": a whole number of sat in sat, anything else of bitcoin in msat (a scale finer than msat
// in msat or sat when no digit is lost, else as the decimal it is); any other asset as its decimal value and code. A value
// band is its floor, said "<floor> tier" by the page that shows it: `decade` is the power of ten of the band's floor in
// the asset's own unit (the book's `value_band`; decade -8 of BTC is one sat).

/** "1,000" for "1000": thousands with commas. */
function grouped(digits /*: string */) /*: string */ {
  return digits.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
}

/** An amount in words; `value` is the integer digits, `scale` the places it counts (BTC at scale 11 is msat). */
function amountText(value /*: string */, code /*: string */, scale /*: number */) /*: string */ {
  if (code === "BTC") {
    var finer = scale - 11;
    if (value === "0" || finer <= 0 || value.slice(-finer) === new Array(finer + 1).join("0")) {
      var msat = value === "0" ? "0" : finer > 0 ? value.slice(0, -finer) : value + new Array(-finer + 1).join("0");
      if (msat === "0") return msat + " sat";
      if (msat.length > 3 && msat.slice(-3) === "000") return grouped(msat.slice(0, -3)) + " sat";
      return grouped(msat) + " msat";
    }
  }
  // A US dollar amount reads "$200.00", as the pay card says it; any other currency keeps its code (#1783).
  // Dollars always show their cents, whatever scale counts them.
  if (code === "USD") while (scale < 2) { value += "0"; scale += 1; }
  var figure = grouped(value);
  if (scale !== 0) {
    var padded = value;
    while (padded.length < scale + 1) padded = "0" + padded;
    figure = grouped(padded.slice(0, padded.length - scale)) + "." + padded.slice(padded.length - scale);
  }
  return code === "USD" ? "$" + figure : figure + " " + code;
}

/** The amounts, in msat, that one line compares, one unit per compared line (#1783): whole sats only if every one is a whole sat. */
function comparedAmountTexts(msats /*: string[] */) /*: string[] */ {
  var whole = msats.every(function (m /*: string */) { return m === "0" || m.slice(-3) === "000"; });
  return msats.map(function (m /*: string */) { return whole ? amountText(m, "BTC", 11) : grouped(m) + " msat"; });
}

/** A value band's floor in words: bitcoin as sat or msat, USD with its symbol, any other asset as its decimal and code. */
function bandFloorText(currency /*: string */, decade /*: number */) /*: string */ {
  if (decade > 30 || decade < -30) return (currency === "USD" ? "$" : "") + "1e" + decade + (currency === "USD" ? "" : " " + currency);
  if (currency === "BTC" && decade >= -11) return amountText("1" + new Array(decade + 12).join("0"), "BTC", 11);
  var whole = decade >= 0 ? "1" + new Array(decade + 1).join("0") : "0";
  var num = grouped(whole) + (decade >= 0 ? "" : "." + new Array(-decade).join("0") + "1");
  return currency === "USD" ? "$" + num : num + " " + currency;
}
