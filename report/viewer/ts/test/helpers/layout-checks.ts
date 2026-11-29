// SPDX-License-Identifier: Apache-2.0
/**
 * The cross-template layout checks of capsule-viewer#556 (step 7): what
 * `measureLayout` reads from a drawn page in a real browser, and the
 * `layoutViolations` a reader would call a layout regression, for every mode
 * of every template (receipt R1 and R2, History H, report C):
 *
 * - V1: the mode's must-see fields are in the first phone screen (393x852);
 * - V3: no page sideways scroll, toggles closed and open, at 320 (tables), 393
 *   and 1440 px;
 * - V4: with every toggle open the page is at most 15 phone screens long;
 * - V8: every time carries a zone, and the zone is the one D1 rules (a
 *   private copy names the reader's local zone, anything made to send says UTC).
 *
 * `measureLayout` runs inside the page (it must not close over anything). The
 * rules are plain functions over its result, so a rule never passes because a
 * selector matched nothing: a listed field that is not on the page is its own
 * violation. receipt-page-checks.ts keeps the receipt-only rules (V2 depth, V5
 * words, V6 stamps); both read the same viewports, so the two cannot disagree
 * about what "a phone" is.
 */
import { VIEWPORTS as PHONE_AND_LAPTOP } from "./receipt-page-checks.js";

/** The widths #556 checks; the narrow one only for a page that has a table. */
export const TABLE_WIDTH = { name: "320", width: 320, height: 852 } as const;
export const VIEWPORTS = [...PHONE_AND_LAPTOP] as const;
export type Viewport = (typeof PHONE_AND_LAPTOP)[number] | typeof TABLE_WIDTH;
/** The most phone screens a page may take with every toggle open (V4). */
export const MAX_OPEN_SCREENS = 15;
export const PHONE_HEIGHT = 852;
/**
 * A field counts as on the first screen only if it ends this far above the
 * fold: the hosted runner's fonts and the developer's wrap the same page
 * differently, so a field that sits on the edge would pass on one machine and
 * fail on the other (a headline at 828 px here was past 852 on the runner).
 */
export const FOLD_MARGIN = 60;

/** Who the page is for, which decides the zone D1 rules for its times. */
export type Audience = "private" | "sent" | "either";

/**
 * One must-see field: a CSS selector whose element must have text and sit
 * inside the first phone screen, or a regular expression the visible text of
 * the first screen must match.
 */
export type MustSee = { selector: string } | { text: RegExp };

export interface LayoutMeasure {
  readonly hasTable: boolean;
  readonly width: {
    readonly closed: { sw: number; iw: number; wide: string[] };
    readonly open: { sw: number; iw: number; wide: string[] };
  };
  readonly stillClosed: number;
  readonly openHeight: number;
  /** Per must-see field: found, and in the first screen (`ok` when it is). */
  readonly fields: Record<string, { found: boolean; ok: boolean }>;
  /** Every time in the visible text, toggles open, with what follows it. */
  readonly times: { before: string; time: string; after: string }[];
}

/** A time the page prints: an ISO date and clock, or a clock alone. */
const TIME_SOURCE =
  "(?:\\d{4}-\\d{2}-\\d{2}[T ]\\d{1,2}:\\d{2}(?::\\d{2}(?:\\.\\d+)?)?(?:\\s?[AaPp][Mm])?(?:\\s?[+-]\\d{2}:?\\d{2})?|\\b\\d{1,2}:\\d{2}(?::\\d{2}(?:\\.\\d+)?)?(?:\\s?[AaPp][Mm])?)";

/** Runs in the page. `specs` maps a field name to a selector or a text source/flags pair. */
export function measureLayout([specs, timeSource, margin]: readonly [
  Record<string, { selector: string } | { source: string; flags: string }>,
  string,
  number,
]): LayoutMeasure {
  const doc = document.documentElement;
  const vw = window.innerWidth;
  const vh = window.innerHeight - margin;
  const label = (e: Element): string => {
    const attrs = Array.from(e.attributes)
      .filter((a) => /^(data-|class$)/u.test(a.name))
      .slice(0, 2)
      .map((a) => `${a.name}=${a.value.slice(0, 30)}`)
      .join(" ");
    return `${e.tagName.toLowerCase()}[${attrs}]`;
  };
  const widthNow = () => {
    // A closed toggle's contents have no box, so only what is drawn counts.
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

  // The text of the first screen: every text node whose box starts inside it.
  // The text nodes of one block (a sentence the page draws in marked parts,
  // capsule-viewer#533) are one line: a field is asked of the sentence a
  // reader reads, not of the pieces the markup cuts it into.
  const blockOf = (e: Element | null): Element | null => {
    let x = e;
    while (x !== null && getComputedStyle(x).display.startsWith("inline"))
      x = x.parentElement;
    return x;
  };
  const firstScreen: string[] = [];
  let lastBlock: Element | null = null;
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT);
  for (let n = walker.nextNode(); n !== null; n = walker.nextNode()) {
    const p = n.parentElement;
    if (p === null || p.closest("style,script,noscript") !== null) continue;
    const raw = n.textContent ?? "";
    if (raw.trim() === "") continue;
    const range = document.createRange();
    range.selectNodeContents(n);
    const r = range.getBoundingClientRect();
    if (r.width > 0 && r.height > 0 && r.top >= 0 && r.bottom <= vh) {
      const block = blockOf(p);
      if (block !== null && block === lastBlock && firstScreen.length > 0)
        firstScreen[firstScreen.length - 1] += raw;
      else firstScreen.push(raw);
      lastBlock = block;
    } else lastBlock = null;
  }
  const screenText = firstScreen.map((t) => t.trim()).join("\n");
  const fields: LayoutMeasure["fields"] = {};
  for (const [name, spec] of Object.entries(specs)) {
    if ("selector" in spec) {
      const e = document.querySelector<HTMLElement>(spec.selector);
      if (e === null) {
        fields[name] = { found: false, ok: false };
        continue;
      }
      const r = e.getBoundingClientRect();
      fields[name] = {
        found: true,
        ok:
          (e.innerText ?? "").trim() !== "" &&
          r.width > 0 &&
          r.height > 0 &&
          r.top >= 0 &&
          r.bottom <= vh,
      };
    } else {
      const found = new RegExp(spec.source, spec.flags).test(
        document.body.innerText,
      );
      fields[name] = {
        found,
        ok: new RegExp(spec.source, spec.flags).test(screenText),
      };
    }
  }

  // Open every toggle, nested ones included, until none is closed.
  for (let i = 0; i < 20; i++) {
    const closed = document.querySelectorAll("details:not([open])");
    if (closed.length === 0) break;
    closed.forEach((d) => d.setAttribute("open", ""));
  }
  const stillClosed = document.querySelectorAll("details:not([open])").length;
  const openWidth = widthNow();
  const openHeight = doc.scrollHeight;

  // Every time in the text a reader reads, with the 14 characters after it.
  // Raw records (a pre block or a textarea; inline code is prose) are data a checker pastes, not prose
  // with a zone to choose, so they are left out.
  document
    .querySelectorAll<HTMLElement>("pre, textarea")
    .forEach((e) => (e.style.display = "none"));
  const body = document.body.innerText;
  const times: LayoutMeasure["times"] = [];
  for (const m of body.matchAll(new RegExp(timeSource, "gu"))) {
    const end = (m.index ?? 0) + m[0].length;
    // The words before it on its line (a date, a label) tell two clocks of
    // the same minute apart.
    const start = m.index ?? 0;
    const before = body
      .slice(Math.max(0, start - 16), start)
      .split("\n")
      .pop()!;
    times.push({ before, time: m[0], after: body.slice(end, end + 40) });
  }

  return {
    hasTable:
      document.querySelector("table, [role=table], [data-table]") !== null,
    width: { closed: closedWidth, open: openWidth },
    stillClosed,
    openHeight,
    fields,
    times,
  };
}

/** What `measureLayout` takes for a mode's must-see list. */
export function specsOf(
  mustSee: Record<string, MustSee>,
): Record<string, { selector: string } | { source: string; flags: string }> {
  return Object.fromEntries(
    Object.entries(mustSee).map(([k, v]) => [
      k,
      "selector" in v ? v : { source: v.text.source, flags: v.text.flags },
    ]),
  );
}
export const TIME_PATTERN = TIME_SOURCE;

/**
 * A zone right after a time: UTC or Z, an offset, or a named zone. The reader's
 * own zone in these runs is America/Chicago (the test fixes it), so a private
 * copy must name CST or CDT (or the spelled-out Central ... Time); another
 * named zone (PST, Eastern ...) is not the reader's.
 */
const UTC_ZONE = /^\s?(?:UTC\b|Z\b|GMT\b|\+00:?00\b)/u;
const LOCAL_ZONE =
  /^\s?(?:CST\b|CDT\b|Central (?:Standard |Daylight )?Time\b)/u;
const NAMED_ZONE =
  /^\s?(?:UTC\b|GMT\b|[A-Z]{2,4}T\b|[A-Z][a-z]+ (?:Standard|Daylight) Time\b|[A-Z][a-z]+ Time\b)/u;
const OFFSET_ZONE = /^\s?(?:[+-]\d{2}:?\d{2}\b|Z\b)/u;

/**
 * Every violation, as `<check>` or `<check>:<detail>`. A check is keyed only
 * by what it found, never by the page, so a KNOWN entry is `<mode>|<width>|<violation>`.
 */
export function layoutViolations(
  m: LayoutMeasure,
  v: Viewport,
  audience: Audience,
): string[] {
  const out: string[] = [];
  for (const which of ["closed", "open"] as const) {
    const w = m.width[which];
    if (w.sw !== w.iw)
      out.push(
        `V3-sideways-scroll:${which} (scrollWidth ${w.sw} != ${w.iw}; ${w.wide.join(", ")})`,
      );
  }
  if (m.stillClosed > 0) out.push(`toggle-left-closed (${m.stillClosed})`);
  if (v.width !== 1440) {
    // V4 and V1 are the phone's: at 393 (and the table check at 320).
    const screens = m.openHeight / PHONE_HEIGHT;
    if (v.width === 393 && screens > MAX_OPEN_SCREENS)
      out.push(`V4-screens:open (${screens.toFixed(1)} > ${MAX_OPEN_SCREENS})`);
    if (v.width === 393)
      for (const [name, f] of Object.entries(m.fields)) {
        if (!f.found) out.push(`V1-missing:${name}`);
        else if (!f.ok) out.push(`V1-offscreen:${name}`);
      }
  }
  const seen = new Set<string>();
  for (const t of m.times) {
    // A numeric offset the time itself carries is its zone; otherwise the zone
    // is what follows. The words before the time and its zone are the
    // violation's identity (a KNOWN entry names them), so another bad time on
    // the page, even the same clock on another date, is never covered by it.
    const offset = /\s?[+-]\d{2}:?\d{2}$/u.exec(t.time)?.[0];
    const zoneText = offset ?? t.after;
    const zoneAt = zoneText.match(
      /^\s?\S+(?: (?:Standard|Daylight) Time| Time)?/u,
    );
    const zone = zoneAt === null ? "" : zoneAt[0].trim();
    const where = `${t.before}${t.time}`.replace(/\s+/gu, " ").trim();
    const add = (id: string) => {
      if (!seen.has(id)) out.push(id);
      seen.add(id);
    };
    if (!(NAMED_ZONE.test(zoneText) || OFFSET_ZONE.test(zoneText))) {
      // Not a zone: the time stands bare.
      add(`V8-bare-time:${where}`);
      continue;
    }
    // D1: a private copy names the reader's local zone; a copy made to send says UTC.
    if (audience === "sent" && !UTC_ZONE.test(zoneText))
      add(`V8-sent-not-utc:${where} ${zone}`.trim());
    if (audience === "private" && !LOCAL_ZONE.test(zoneText))
      add(`V8-private-not-local-named:${where} ${zone}`.trim());
  }
  return out;
}
