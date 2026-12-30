// SPDX-License-Identifier: Apache-2.0
/**
 * The measurements and rules of the receipt page checks (capsule-viewer#546):
 * what `measure` reads from a drawn x-deal-v1 receipt in a real browser, and
 * the `violations` a reader of that page would call a layout regression.
 *
 * `measure` runs inside the page (it must not close over anything). The rules
 * are plain functions over its result, so a rule never passes because a
 * selector matched nothing: every expected element is counted and a missing
 * one is its own violation.
 */

export const VIEWPORTS = [
  { name: "393", width: 393, height: 852 },
  { name: "1440", width: 1440, height: 900 },
] as const;
export type Viewport = (typeof VIEWPORTS)[number];

/**
 * The first-screen fields each kind must show on the first phone screen
 * (#556 V1, Steven's first-screen rule; Sherlock2 on #551): the mode's
 * must-see fields, each by the page's own data attribute. A keep copy shows
 * the other party, the amount and the outcome; a counterparty copy the item,
 * the amount, the outcome and its "leaves out" line; an audit copy its own
 * "personal details removed" line. A field a fixture does not carry is not
 * listed for it (a listed field that matches nothing is its own violation).
 * The four-question trust line is not a first-screen field: it need not fit
 * (Sherlock2, #551).
 */
const COMMON = {
  title: "[data-receipt-title]",
  outcome: "[data-top-line]",
} as const;
export const V1_FIELDS: Record<string, Record<string, string>> = {
  "keep copy": { ...COMMON, "other-party": '[data-surface="party"]' },
  "counterparty copy": {
    ...COMMON,
    amount: '[data-tile="amount"]',
    "leaves-out": '[data-surface="party"]',
  },
  "ruled dispute": {
    ...COMMON,
    amount: '[data-tile="amount"]',
    "other-party": '[data-surface="party"]',
  },
  "audit copy": {
    ...COMMON,
    item: '[data-tile="item"]',
    "leaves-out": "[data-audit]",
  },
  "countersigned copy": { ...COMMON, "other-party": '[data-surface="party"]' },
};

export interface Measured {
  /** The page's width against the window's, before and after opening every toggle. */
  readonly width: {
    readonly closed: { sw: number; iw: number; wide: string[] };
    readonly open: { sw: number; iw: number; wide: string[] };
  };
  /** The deepest `<details>` nesting (the page's own count, itself included), and one deepest path. */
  readonly depth: { max: number; path: string };
  /** `<details>` still closed after the page opened them all (must be 0). */
  readonly stillClosed: number;
  /** Document height before and after opening every toggle, in px. */
  readonly height: { closed: number; open: number };
  /** The checkers' boundary found (the Technical details summary; must be exactly 1). */
  readonly boundaries: number;
  /** Visible text above the boundary, drawers open (null when there is no unique boundary). */
  readonly above: string | null;
  /** Each first-screen field: whether it exists, has text, and sits inside the first viewport. */
  readonly fields: Record<
    string,
    { found: boolean; text: boolean; inView: boolean }
  >;
  /** The three round stamps and the rows they must agree with. */
  readonly stamps: Record<string, string | null>;
  /** The stamps only the strip's circle says (a plain absence): they have no row to agree with. */
  readonly circleOnly: readonly string[];
  readonly rows: Record<string, string | null>;
  /** What the headline says and what the rows below it say (#680, PAGE_VERIFICATION: no page contradicts its own rows). */
  readonly headline: HeadlineFacts;
}

/** The headline's state, the terms' statuses as the page shows them (and as the report gave them), and the tiles. */
export interface HeadlineFacts {
  /** `data-top-line` of the headline: the state its sentence was built from, or null when the page has none. */
  readonly line: string | null;
  readonly text: string;
  /** Each term's status as the page words it (`data-row-shown`), and as capsulectl's report gave it (`data-row-status`). */
  readonly shown: readonly string[];
  readonly raw: readonly string[];
  /** Each term's id, in the order of `shown` and `raw` (`data-row-term`). */
  readonly terms: readonly string[];
  /** The tiles' text, in order. */
  readonly tiles: readonly string[];
  /** The term the Due tile is for (`data-tile-term`), or null when there is no Due tile. */
  readonly dueTerm: string | null;
}

/** Runs in the page. `wideSelector` is only for naming culprits. */
export function measure(fieldSpecs: Record<string, string>): Measured {
  const doc = document.documentElement;
  const vw = window.innerWidth;
  const vh = window.innerHeight;
  const label = (e: Element): string => {
    const attrs = Array.from(e.attributes)
      .filter((a) => /^(data-|class$)/u.test(a.name))
      .slice(0, 2)
      .map((a) => `${a.name}=${a.value.slice(0, 30)}`)
      .join(" ");
    return `${e.tagName.toLowerCase()}[${attrs}]`;
  };
  const widthNow = () => {
    // A closed drawer's contents have no box, so only what is drawn counts.
    const wide = Array.from(document.body.querySelectorAll("*"))
      .filter((e) => {
        const r = e.getBoundingClientRect();
        return r.width > 0 && r.right > vw + 0.5;
      })
      .slice(0, 3)
      .map(label);
    return { sw: doc.scrollWidth, iw: vw, wide };
  };
  const closedWidth = widthNow();
  const closedHeight = doc.scrollHeight;

  const fields: Measured["fields"] = {};
  for (const [name, selector] of Object.entries(fieldSpecs)) {
    const e = document.querySelector<HTMLElement>(selector);
    if (e === null) {
      fields[name] = { found: false, text: false, inView: false };
      continue;
    }
    const r = e.getBoundingClientRect();
    fields[name] = {
      found: true,
      text: (e.innerText ?? "").trim() !== "",
      inView: r.width > 0 && r.height > 0 && r.top >= 0 && r.bottom <= vh,
    };
  }

  const stamps: Record<string, string | null> = {};
  // A stamp that is plainly absent (no countersignature, no witness time-stamp) is the strip's circle alone: Checks draws no
  // row or fact line for it (hand run 0.36.0, F1), so the circle stands for the stamp and has no row to agree with.
  const circleOnly: string[] = [];
  const circleOf: Record<string, string> = {
    time_stamped: "witnesses",
    countersigned: "countersigned",
  };
  for (const n of ["both_sides", "time_stamped", "countersigned"]) {
    const row = document.querySelector(`[data-stamp="${n}"]`);
    if (row !== null) {
      stamps[n] = row.getAttribute("data-stamp-state");
      continue;
    }
    const circle =
      circleOf[n] === undefined
        ? null
        : document.querySelector(`[data-badge="${circleOf[n]}"]`);
    const said = circle?.getAttribute("data-badge-state") ?? null;
    if (said === "fact" || said === "not_checked") {
      stamps[n] = "open";
      circleOnly.push(n);
    } else stamps[n] = null;
  }

  // Open every toggle, nested ones included, until none is closed.
  // A deal's record rows share a name, so one is open at a time (#693); measured here with every row open.
  document
    .querySelectorAll("details[name]")
    .forEach((d) => d.removeAttribute("name"));
  for (let i = 0; i < 20; i++) {
    const closed = document.querySelectorAll("details:not([open])");
    if (closed.length === 0) break;
    closed.forEach((d) => d.setAttribute("open", ""));
  }
  const stillClosed = document.querySelectorAll("details:not([open])").length;
  const openWidth = widthNow();
  const openHeight = doc.scrollHeight;

  let max = 0;
  let path = "";
  for (const d of Array.from(document.querySelectorAll("details"))) {
    const chain: Element[] = [];
    for (let p: Element | null = d; p !== null; p = p.parentElement)
      if (p.tagName === "DETAILS") chain.unshift(p);
    if (chain.length > max) {
      max = chain.length;
      path = chain
        .map((c) =>
          (c.querySelector(":scope > summary")?.textContent ?? "")
            .trim()
            .slice(0, 30),
        )
        .join(" > ");
    }
  }

  // The checkers' part starts at Technical details (#693: its v15 section replaced the "For checkers" heading).
  const boundaries = Array.from(
    document.querySelectorAll('[data-level="L2"] > details > summary'),
  );
  let above: string | null = null;
  if (boundaries.length === 1) {
    const b = boundaries[0]!;
    const walker = document.createTreeWalker(
      document.body,
      NodeFilter.SHOW_TEXT,
    );
    const out: string[] = [];
    for (let n = walker.nextNode(); n !== null; n = walker.nextNode()) {
      const parent = n.parentElement;
      if (parent === null || parent.closest("style,script,noscript") !== null)
        continue;
      // A command a row of the trust list or of the rows after it gives (v14/v11 mocks, #691) is that row's own, drawn
      // closed: it is not first-screen text.
      if (parent.closest("[data-command]") !== null) continue;
      // The banner's ruled sentence, where `markRuledSentence` found it exactly (actionstate#4117).
      if (parent.closest("[data-ruled-sentence]") !== null) continue;
      if (b.compareDocumentPosition(n) & Node.DOCUMENT_POSITION_PRECEDING) {
        const t = (n.textContent ?? "").trim();
        if (t !== "") out.push(t);
      }
    }
    above = out.join("\n");
  }

  // The row each stamp stands for: the ladder's references rung for Both sides signed (none when the copy carries
  // no such rung), its countersign rung, and its witness rung for the time stamp, which carries capsulectl's one
  // time-stamp line (#693 step 5: the checks are said once, in the trust rows and the ladder).
  const rows: Record<string, string | null> = {};
  const rung = (re: RegExp): string | null =>
    Array.from(document.querySelectorAll("[data-page-ladder] li[data-rung]"))
      .find((r) => re.test((r.textContent ?? "").slice(0, 80)))
      ?.getAttribute("data-rung-status") ?? null;
  rows["countersigned"] = rung(/Countersign/u);
  // Rung 7 says capsulectl's report of the stamp: "Time-stamped by ..." is capsulectl's pass, which the page did not
  // check itself (NOT_CHECKED), and a failed stamp is FAIL.
  const witnessRow = Array.from(
    document.querySelectorAll("[data-page-ladder] li[data-rung]"),
  ).find((r) => /^7/u.test((r.textContent ?? "").slice(0, 80)));
  const witnessStatus = witnessRow?.getAttribute("data-rung-status") ?? null;
  rows["time_stamped"] =
    witnessStatus === "NOT_CHECKED" &&
    /Time-stamped by/u.test(witnessRow?.textContent ?? "")
      ? "pass"
      : witnessStatus;

  const top = document.querySelector("[data-top-line]");
  const headline: HeadlineFacts = {
    line: top?.getAttribute("data-top-line") ?? null,
    text: (top?.textContent ?? "").replace(/\s+/gu, " ").trim(),
    shown: Array.from(document.querySelectorAll("[data-row-status]")).map(
      (e) =>
        e.getAttribute("data-row-shown") ??
        e.getAttribute("data-row-status") ??
        "",
    ),
    raw: Array.from(document.querySelectorAll("[data-row-status]")).map(
      (e) => e.getAttribute("data-row-status") ?? "",
    ),
    terms: Array.from(document.querySelectorAll("[data-row-status]")).map(
      (e) => e.getAttribute("data-row-term") ?? "",
    ),
    dueTerm:
      document
        .querySelector('[data-tile="state"][data-tile-term]')
        ?.getAttribute("data-tile-term") ?? null,
    tiles: Array.from(document.querySelectorAll("[data-tile]")).map((e) =>
      (e.textContent ?? "").replace(/\s+/gu, " ").trim(),
    ),
  };

  return {
    width: { closed: closedWidth, open: openWidth },
    depth: { max, path },
    stillClosed,
    height: { closed: closedHeight, open: openHeight },
    boundaries: boundaries.length,
    above,
    fields,
    stamps,
    circleOnly,
    rows,
    headline,
  };
}

/**
 * Where the headline contradicts a row below it (#680): a tally or prefix in the sentence, "waiting for the seller" with a
 * term waiting for the holder, "the seller has said" with a term waiting for the seller, a Due tile or "not due" beside a
 * payment recorded as settled, "Nothing is due yet" with a term in another state, a ruling the rows do not hold. Each is
 * named; empty when the page says one thing. A page with no headline has nothing to contradict.
 */
export function headlineContradictions(h: HeadlineFacts): string[] {
  if (h.line === null) return [];
  const out: string[] = [];
  if (/\(\d+ of \d+\)|^Terms:/u.test(h.text)) out.push("tally-or-prefix");
  const forHolder = h.shown.some(
    (s) => s === "waiting_for_you" || s === "waiting_for_holder",
  );
  if (
    ["waiting", "paid_waiting", "holder_said", "paid_holder_said"].includes(
      h.line,
    ) &&
    forHolder
  )
    out.push("waiting-for-the-other-side-but-a-term-waits-for-the-holder");
  if (
    // "other_not_met" names one term; another term may still wait for the other side.
    ["other_said", "paid_other_said"].includes(h.line) &&
    h.shown.includes("waiting")
  )
    out.push("the-other-side-has-said-but-a-term-waits-for-the-other-side");
  // A Due tile or "not due" is a contradiction only for the term recorded as settled itself: another term may be due still.
  h.shown.forEach((shown, i) => {
    if (shown !== "payment_recorded") return;
    if (h.dueTerm !== null && h.dueTerm === h.terms[i])
      out.push("due-tile-beside-a-payment-recorded-as-settled");
  });
  if (h.line === "all.not_due" && h.shown.some((s) => s !== "not_due"))
    out.push("nothing-due-but-a-term-in-another-state");
  if (h.line === "ruled_not_met" && !h.raw.includes("ruled"))
    out.push("ruled-but-no-term-is-ruled");
  return out;
}

/** Tool names a reader of the first screen never needs; a hex run that long is a digest or id. */
export const TOOL_NAMES = /\b(capsulectl|agent-action-capsule|capsule-cli)\b/iu;
export const LONG_HEX = /[0-9a-f]{16,}/iu;

/**
 * Whether a stamp's state agrees with its row's status (a ladder status, or
 * capsulectl's check status): filled needs a pass, failed a fail, and a stamp
 * that says it was not checked or is open may sit beside neither.
 */
function stampAgrees(state: string, row: string): boolean {
  const r = row.toLowerCase();
  if (state === "filled") return r === "pass";
  if (state === "failed") return r === "fail";
  if (state === "partial") return r !== "fail" && r !== "not_present";
  return r !== "pass" && r !== "fail";
}

/** The most screens (page height / viewport height) one page may take at one width, closed and with every toggle open. */
export interface Limit {
  readonly closed: number;
  readonly open: number;
}
/** Limits by `<kind>|<viewport name>`. */
export type Limits = Record<string, Limit>;

/**
 * Every violation, as `<check>` or `<check>:<target>`. A check is keyed only
 * by what it found, never by the page, so a KNOWN entry is `<case>|<violation>`.
 */
export function violations(
  m: Measured,
  v: Viewport,
  limit: Limit | undefined,
): string[] {
  const out: string[] = [];
  for (const which of ["closed", "open"] as const) {
    const w = m.width[which];
    if (w.sw !== w.iw)
      out.push(
        `sideways-scroll:${which} (scrollWidth ${w.sw} != ${w.iw}; ${w.wide.join(", ")})`,
      );
  }
  if (m.stillClosed > 0) out.push(`toggle-left-closed (${m.stillClosed})`);
  if (m.depth.max > 2)
    out.push(`toggle-depth (${m.depth.max}: ${m.depth.path})`);
  if (limit === undefined) out.push("screens-limit-missing");
  else
    for (const which of ["closed", "open"] as const) {
      const screens = m.height[which] / v.height;
      if (screens > limit[which])
        out.push(
          `screen-count:${which} (${screens.toFixed(1)} > ${limit[which]})`,
        );
    }
  for (const [name, f] of Object.entries(m.fields)) {
    if (!f.found) out.push(`first-screen-missing:${name}`);
    else if (!f.text) out.push(`first-screen-empty:${name}`);
    else if (!f.inView) out.push(`first-screen-offscreen:${name}`);
  }
  if (m.boundaries !== 1) out.push(`for-checkers-boundary (${m.boundaries})`);
  else if (m.above !== null) {
    // Steven's #790 ruling puts "checked by your verifier" on the owner's row: the one place the face names the tool.
    const aboveText = m.above.replace(
      /checked by your verifier|or your verifier/giu,
      "checked",
    );
    const near = (m0: RegExpMatchArray, text = aboveText): string =>
      text
        .slice(
          Math.max(0, (m0.index ?? 0) - 30),
          (m0.index ?? 0) + m0[0].length + 20,
        )
        .replace(/\s+/gu, " ");
    // Every distinct tool name is a violation of its own, so a KNOWN entry for
    // one name never hides another.
    const seen = new Set<string>();
    for (const t of aboveText.matchAll(new RegExp(TOOL_NAMES, "giu"))) {
      const name = t[1]!.toLowerCase();
      if (seen.has(name)) continue;
      seen.add(name);
      out.push(`tool-name-above-for-checkers:${name} (…${near(t)}…)`);
    }
    const hex = LONG_HEX.exec(m.above);
    if (hex !== null)
      out.push(`long-hex-above-for-checkers (…${near(hex, m.above)}…)`);
  }
  for (const c of headlineContradictions(m.headline))
    out.push(`headline-contradicts-a-row:${c}`);
  for (const [name, state] of Object.entries(m.stamps)) {
    // "Both sides signed" has no row below the face now that Technical details list no capsulectl answers
    // (#693 step 5); the ladder's references rung is the page's own reading, not capsulectl's half check.
    if (name === "both_sides") {
      if (state === null) out.push(`stamp-missing:${name}`);
      continue;
    }
    const row = m.rows[name] ?? null;
    // Only a circle with no ladder rung to compare is exempt: a rung that says "pass" still contradicts an open circle.
    if (m.circleOnly.includes(name) && row === null) continue;
    if (state === null) out.push(`stamp-missing:${name}`);
    else if (row === null) out.push(`stamp-row-missing:${name}`);
    else if (!stampAgrees(state, row))
      out.push(`stamp-row-mismatch:${name} (${state} vs ${row})`);
  }
  return out;
}
