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

/**
 * The geometry rules of capsule-viewer#879, measured on the nine page kinds
 * (visual-pages.ts) at 393 and 1280 px, in every scheme the page has:
 *
 * - V9: a receipt's header block and its main-column card text start at one
 *   left edge (named text anchors per template, RECEIPT_ANCHORS);
 * - V10: the page background behind a receipt's header block and behind its
 *   cards is the host page's own background (the cards keep their own fill;
 *   a band painted behind the header, the #873 cream band, fails);
 * - V11: in dark, every visible text reaches 4.5:1 against the background it
 *   is actually drawn on: each ancestor's background composited over the
 *   canvas, the text's own alpha, and every ancestor's opacity applied.
 *
 * V3 (no sideways scroll) runs on the nine too, through `measureWidth`, with
 * every toggle opened and every lazily built body built first (`openAll`).
 */
export interface GeometryMeasure {
  /** V9: the left edge of each anchor's first visible text; null when the anchor matched nothing. */
  readonly edges: { header: number | null; card: number | null } | null;
  /** V10: the host page's background, and the one behind the header block and behind each card. */
  readonly backgrounds: {
    page: string;
    header: string | null;
    /** Each card (tag and classes) with what is behind it, one entry per distinct pair. */
    cards: { card: string; behind: string }[];
  } | null;
  /** V11: visible texts under 4.5:1, by element and text. */
  readonly lowContrast: {
    where: string;
    ratio: number;
    fg: string;
    bg: string;
  }[];
  /** V10 and V11: what sits on a background image or gradient, whose colour is not measured, so it fails instead of passing unseen. */
  readonly unmeasured: string[];
  /** V11: visible texts measured. */
  readonly texts: number;
}

/** Runs in the page. */
export function measureGeometry([anchors, contrast, scope = null]: readonly [
  { header: string; card: string } | null,
  boolean,
  /** V11 only: measure only the texts inside this selector's elements. */
  (string | null)?,
]): GeometryMeasure {
  type RGBA = [number, number, number, number];
  // Any CSS colour the browser computes (rgb(), color(srgb ...), oklch() ...)
  // read back as sRGB bytes by painting it on a 1x1 canvas, so no colour
  // syntax is misread.
  const pixel = document.createElement("canvas");
  pixel.width = 1;
  pixel.height = 1;
  const ink = pixel.getContext("2d", { willReadFrequently: true })!;
  const parse = (color: string): RGBA => {
    ink.clearRect(0, 0, 1, 1);
    ink.fillStyle = "rgba(0, 0, 0, 0)";
    ink.fillStyle = color;
    ink.fillRect(0, 0, 1, 1);
    const d = ink.getImageData(0, 0, 1, 1).data;
    return [d[0]!, d[1]!, d[2]!, d[3]! / 255];
  };
  const over = (top: RGBA, under: RGBA): RGBA => {
    const a = top[3];
    return [
      top[0] * a + under[0] * (1 - a),
      top[1] * a + under[1] * (1 - a),
      top[2] * a + under[2] * (1 - a),
      1,
    ];
  };
  const mix = (inner: RGBA, backdrop: RGBA, o: number): RGBA => [
    inner[0] * o + backdrop[0] * (1 - o),
    inner[1] * o + backdrop[1] * (1 - o),
    inner[2] * o + backdrop[2] * (1 - o),
    1,
  ];
  const css = (c: RGBA): string =>
    `rgb(${Math.round(c[0])}, ${Math.round(c[1])}, ${Math.round(c[2])})`;
  // The canvas behind <html>: the system Canvas colour of the root's scheme.
  const probe = document.createElement("div");
  probe.style.background = "Canvas";
  document.documentElement.append(probe);
  const canvas = parse(getComputedStyle(probe).backgroundColor);
  probe.remove();
  /** The chain from <html> down to `e`, each with the colour behind it, its own background and its opacity. */
  const chain = (e: Element) => {
    const list: Element[] = [];
    for (let at: Element | null = e; at !== null; at = at.parentElement)
      list.unshift(at);
    let behind = canvas;
    let image = false;
    const out = list.map((el) => {
      const s = getComputedStyle(el);
      // The JSON block's scroll cue (record-content.ts, #1156) is two
      // gradients of known colours, so it is measured at its worst: on a
      // light block under the darkest shade (black at .28), on a dark block
      // without it. Any other image stays unmeasured.
      const cue =
        el.matches('[data-content-module="as-recorded"] > pre') &&
        s.backgroundAttachment === "local, scroll" &&
        /^linear-gradient\([^()]*(?:\([^()]*\)[^()]*)*\), linear-gradient\(rgba\(0, 0, 0, 0\), rgba\(0, 0, 0, 0\.28\)\)$/u.test(
          s.backgroundImage,
        );
      if (s.backgroundImage !== "none" && !cue) image = true;
      const before = behind;
      behind = over(parse(s.backgroundColor), behind);
      if (cue && behind[0] + behind[1] + behind[2] > 382)
        behind = over(parse("rgba(0, 0, 0, 0.28)"), behind);
      return { before, after: behind, opacity: Number(s.opacity) };
    });
    return { out, image };
  };
  /** The colour `e` and its ancestors paint, opacity applied: what is behind `e`'s content; null when an image or gradient is among them. */
  const backdrop = (e: Element): string | null => {
    const { out, image } = chain(e);
    if (image) return null;
    let c = out[out.length - 1]!.after;
    for (let i = out.length - 1; i >= 0; i--)
      if (out[i]!.opacity < 1) c = mix(c, out[i]!.before, out[i]!.opacity);
    return css(c);
  };
  const firstText = (root: Element): Text | null => {
    const walker = document.createTreeWalker(root, NodeFilter.SHOW_TEXT);
    for (let n = walker.nextNode(); n !== null; n = walker.nextNode()) {
      if ((n.textContent ?? "").trim() === "") continue;
      const range = document.createRange();
      range.selectNodeContents(n);
      const r = range.getBoundingClientRect();
      if (r.width > 0 && r.height > 0) return n as Text;
    }
    return null;
  };
  const textLeft = (selector: string): number | null => {
    const e = document.querySelector(selector);
    const t = e === null ? null : firstText(e);
    if (t === null) return null;
    const range = document.createRange();
    range.selectNodeContents(t);
    return range.getClientRects()[0]?.left ?? null;
  };
  const label = (e: Element): string => {
    const attrs = Array.from(e.attributes)
      .filter((a) => /^(data-|class$)/u.test(a.name))
      .slice(0, 2)
      .map((a) => `${a.name}=${a.value.slice(0, 30)}`)
      .join(" ");
    return `${e.tagName.toLowerCase()}[${attrs}]`;
  };
  /**
   * Where an element sits inside its receipt module: each step from the
   * module down, as tag:nth-of-type, then the element's classes. A page's
   * fixture draws the same tree every time, so the path is stable; a card
   * that moves leaves its KNOWN entry stale, which the stale check reports.
   */
  const place = (e: Element): string => {
    const steps: string[] = [];
    for (
      let at: Element | null = e;
      at !== null && !at.hasAttribute("data-receipt-module");
      at = at.parentElement
    ) {
      const same = at.parentElement
        ? [...at.parentElement.children].filter(
            (x) => x.tagName === at!.tagName,
          )
        : [at];
      steps.unshift(`${at.tagName.toLowerCase()}:${same.indexOf(at) + 1}`);
    }
    return `${steps.join(">")}.${[...e.classList].join(".")}`;
  };
  const unmeasured: string[] = [];
  let edges: GeometryMeasure["edges"] = null;
  let backgrounds: GeometryMeasure["backgrounds"] = null;
  if (anchors !== null) {
    edges = { header: textLeft(anchors.header), card: textLeft(anchors.card) };
    const header = document.querySelector(anchors.header);
    const cards = Array.from(
      document.querySelectorAll(
        '[data-receipt-module] [data-level="L0"] :is(.cv-rcpt-panel, .cv-metrics, .cv-section, .cv-half, details.cv-drilldown)',
      ),
    ).filter((c) => c.getBoundingClientRect().height > 0);
    // The deal receipt is one card (#814): its header and panels sit on the card's own fill, which is not a band, and the card
    // must sit on the host page's background. What an element inside the card finds behind it is the card's fill, so that
    // reads as the page's; any other colour (a band painted on the header or a panel) stays what it is.
    const behind = (e: Element, what: string): string | null => {
      let c = backdrop(e);
      const card = e.closest('[data-receipt-surface="v1"]');
      if (card !== null && card.parentElement !== null && c === backdrop(card))
        c = backdrop(card.parentElement);
      if (c === null) unmeasured.push(`V10 ${what}: ${label(e)}`);
      return c;
    };
    backgrounds = {
      page: behind(document.body, "page") ?? "unmeasured",
      // A header on a background image is there but unmeasured: it is
      // reported as unmeasured, not as missing.
      header:
        header === null ? null : (behind(header, "header") ?? "unmeasured"),
      // Behind a card is what its parent paints: the card's own fill is its
      // own. Each card is named by its place in the receipt module (place),
      // so a band behind one card never stands for a band behind another
      // card, even one with the same classes and colour.
      cards: [
        ...new Map(
          cards.flatMap((c) => {
            const at = behind(c.parentElement!, "card");
            const card = place(c);
            return at === null ? [] : [[`${card}|${at}`, { card, behind: at }]];
          }),
        ).values(),
      ],
    };
  }
  const lowContrast: GeometryMeasure["lowContrast"] = [];
  let texts = 0;
  if (contrast) {
    const lum = (c: RGBA): number => {
      const [r, g, b] = c.slice(0, 3).map((v) => {
        const x = v / 255;
        return x <= 0.03928 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4;
      });
      return 0.2126 * r! + 0.7152 * g! + 0.0722 * b!;
    };
    const seen = new Set<string>();
    const walker = document.createTreeWalker(
      document.body,
      NodeFilter.SHOW_TEXT,
    );
    for (let n = walker.nextNode(); n !== null; n = walker.nextNode()) {
      const p = n.parentElement;
      const raw = (n.textContent ?? "").trim();
      if (
        p === null ||
        raw === "" ||
        p.closest("style,script,noscript") !== null ||
        (scope !== null && p.closest(scope) === null)
      )
        continue;
      const range = document.createRange();
      range.selectNodeContents(n);
      const r = range.getBoundingClientRect();
      const s = getComputedStyle(p);
      if (r.width <= 0 || r.height <= 0 || s.visibility !== "visible") continue;
      const { out, image } = chain(p);
      if (image) {
        unmeasured.push(`V11 text: ${label(p)}`);
        continue;
      }
      texts += 1;
      let bg = out[out.length - 1]!.after;
      let fg = over(parse(s.color), bg);
      for (let i = out.length - 1; i >= 0; i--)
        if (out[i]!.opacity < 1) {
          fg = mix(fg, out[i]!.before, out[i]!.opacity);
          bg = mix(bg, out[i]!.before, out[i]!.opacity);
        }
      const [hi, lo] = [lum(fg), lum(bg)].sort((a, b) => b - a);
      const ratio = (hi! + 0.05) / (lo! + 0.05);
      if (ratio < 4.5) {
        const where = `${label(p)} "${raw.replace(/\s+/gu, " ").slice(0, 24)}"`;
        // One entry per text and colour pair: the same label in another
        // failing pair is its own entry.
        const id = `${where}|${css(fg)}|${css(bg)}`;
        if (!seen.has(id))
          lowContrast.push({
            where,
            ratio: Math.round(ratio * 100) / 100,
            fg: css(fg),
            bg: css(bg),
          });
        seen.add(id);
      }
    }
  }
  return { edges, backgrounds, lowContrast, unmeasured, texts };
}

/** Runs in the page: the page's width now (V3), what is drawn only. */
export function measureWidth(): { sw: number; iw: number; wide: string[] } {
  const vw = window.innerWidth;
  const wide = Array.from(document.body.querySelectorAll("*"))
    .filter((e) => {
      const r = e.getBoundingClientRect();
      return r.width > 0 && r.right > vw + 0.5;
    })
    .slice(0, 3)
    .map(
      (e) => `${e.tagName.toLowerCase()}.${String(e.className).slice(0, 30)}`,
    );
  return { sw: document.documentElement.scrollWidth, iw: vw, wide };
}

/**
 * Runs in the page: opens every closed toggle as a reader does (the toggle
 * event fires, so a body built on opening is built) and asks the page to build
 * the bodies it builds only when they scroll near (its own `beforeprint`
 * hook, report-levels.ts). Returns how many toggles it found closed, before
 * or after those bodies were built (a built body can hold a closed toggle
 * whose own body is already built, which `pending` does not count), and how
 * many bodies are still pending; the caller repeats it after a frame until
 * both are 0.
 */
export function openAll(): { closed: number; pending: number } {
  // Record rows share a name so a reader sees one at a time (#693); the check opens all of them.
  for (const d of document.querySelectorAll("details[name]"))
    d.removeAttribute("name");
  const closed = Array.from(document.querySelectorAll("details:not([open])"));
  for (const d of closed) (d as HTMLDetailsElement).open = true;
  window.dispatchEvent(new Event("beforeprint"));
  return {
    closed:
      closed.length + document.querySelectorAll("details:not([open])").length,
    pending: document.querySelectorAll('[data-body="pending"]').length,
  };
}

/**
 * Runs in the page: how many panels a reader opens by something other than a
 * `<details>` (#2311): the seal hints (a button each) and the counterparty
 * half pages (shown by `:target`). One hides the others, so they are measured
 * one at a time, through `showPanel`.
 */
export function panelCount(): number {
  return document.querySelectorAll(
    ".cv-rcpt-circle__button, section.cv-rcpt-halfpage[id]",
  ).length;
}

/**
 * Runs in the page: opens panel `index` of `panelCount` (`hidden` false) or
 * closes it again, and returns what it is and whether it is on the screen,
 * with any sideways scroll of its own (a fixed half page scrolls inside itself,
 * which the document's width does not show).
 */
export function showPanel([index, hidden]: [number, boolean]): {
  name: string;
  shown: boolean;
  overflow: number;
} {
  const el = Array.from(
    document.querySelectorAll<HTMLElement>(
      ".cv-rcpt-circle__button, section.cv-rcpt-halfpage[id]",
    ),
  )[index]!;
  let panel: HTMLElement = el;
  let name = el.id;
  if (el.tagName === "BUTTON") {
    name = el.getAttribute("aria-controls")!;
    panel = document.getElementById(name)!;
    if ((el.getAttribute("aria-expanded") === "true") === hidden) el.click();
  } else {
    location.hash = hidden ? "" : el.id;
  }
  const box = panel.getBoundingClientRect();
  return {
    name,
    shown: getComputedStyle(panel).display !== "none" && box.width > 0,
    overflow: Math.max(0, panel.scrollWidth - panel.clientWidth),
  };
}

/**
 * The geometry violations, each `<rule>:<what>` with its measured detail in
 * parentheses; a KNOWN entry names the part before the parenthesis, so the
 * detail (a pixel offset, a ratio) never decides which entry covers it.
 */
export function geometryViolations(m: GeometryMeasure): string[] {
  const out: string[] = [];
  if (m.edges !== null) {
    if (m.edges.header === null) out.push("V9-anchor-missing:header");
    if (m.edges.card === null) out.push("V9-anchor-missing:card");
    if (
      m.edges.header !== null &&
      m.edges.card !== null &&
      Math.abs(m.edges.header - m.edges.card) > 0.5
    )
      out.push(
        `V9-left-edge:header vs card (header text at ${m.edges.header.toFixed(2)} px, card text at ${m.edges.card.toFixed(2)} px)`,
      );
  }
  if (m.backgrounds !== null) {
    const b = m.backgrounds;
    // Keyed by the colour found, so an entry for one band never covers
    // another colour behind another card.
    if (b.header === null) out.push("V10-background:no header block");
    else if (b.header !== "unmeasured" && b.header !== b.page)
      out.push(`V10-background:header on ${b.header} (page ${b.page})`);
    if (b.cards.length === 0) out.push("V10-background:no card");
    for (const c of b.cards)
      if (c.behind !== b.page)
        out.push(
          `V10-background:card ${c.card} on ${c.behind} (page ${b.page})`,
        );
  }
  // Keyed by the colour pair, the texts it covers in the detail: one KNOWN
  // entry names one pair of colours that fails (a panel that did not switch,
  // a token too dim), so a text drawn in another failing pair is never
  // covered by it, and a font or wording change does not move the key.
  const pairs = new Map<string, { ratio: number; where: string[] }>();
  for (const t of m.lowContrast) {
    const pair = `${t.fg} on ${t.bg}`;
    const at = pairs.get(pair) ?? { ratio: t.ratio, where: [] };
    at.ratio = Math.min(at.ratio, t.ratio);
    at.where.push(t.where);
    pairs.set(pair, at);
  }
  for (const [pair, at] of pairs)
    out.push(
      `V11-contrast:${pair} (${at.ratio}:1 < 4.5:1; ${at.where.length} texts: ${at.where.slice(0, 3).join(", ")})`,
    );
  // A background image or gradient is not measured, so it fails rather than
  // letting what sits on it pass unseen.
  const images = new Map<string, number>();
  for (const u of m.unmeasured) images.set(u, (images.get(u) ?? 0) + 1);
  for (const [u, n] of images)
    out.push(`V10-V11-unmeasured:${u} (on a background image, ${n}x)`);
  return out;
}

/**
 * The block-gap guard (capsule-viewer#1078): two stacked top-level blocks of a
 * page never touch. The spacing scale is the one tokens/tokens.json holds. The
 * case-set report look stacks its blocks `--rpt-gap` apart (24px) and the lines
 * of one group (the seal bar and its notes, the CORE and Result lines, the
 * legend) `--rpt-gap-sm` (12px); every other page (the receipts, the History
 * pages, the older report look) keeps the kit's block step `--cv-space-3`
 * (12px). A listed pair whose gap is under its scale's minimum, or that
 * overlaps, is a violation; a larger gap is allowed (a deliberate section break).
 */
export const GAP_MIN = { report: 24, group: 12, kit: 12 } as const;

/** The minimum for a page's block pairs: the case-set report look stacks at --rpt-gap, every other page at the kit's block step. */
export const gapMin = (page: { readonly caseSet?: boolean }): number =>
  page.caseSet === true ? GAP_MIN.report : GAP_MIN.kit;

/** Sub-pixel layout rounds a 16px gap to 15.8 or 16.2. */
export const GAP_TOLERANCE = 0.5;

/**
 * Two adjacent top-level blocks: `above` is the last visible match of its
 * selector, `below` the first. `scale: "group"` is the smaller step between
 * the lines of one group; `axis: "x"` measures side by side (below.left minus
 * above.right, the first line box of `below`), for a label that must not touch
 * its number; `maxWidth` lists the pair only in a viewport that wide or narrower;
 * `each` checks every consecutive pair of a repeated block (`below` is then the
 * same selector and is ignored).
 */
export interface GapPair {
  readonly above: string;
  readonly below: string;
  readonly scale?: "group";
  readonly axis?: "x";
  readonly maxWidth?: number;
  /** Every consecutive pair of the visible matches of `above` (a stack of cards), not its last against `below`. */
  readonly each?: true;
  /** The largest gap allowed in CSS px: an oversized gap is a defect too (a block drifting off its neighbour). */
  readonly max?: number;
}

/** A `below` that names the end of the page: the gap is from `above`'s bottom to the document's end. */
export const PAGE_END = "@page-end";

export interface GapMeasure {
  readonly above: string;
  readonly below: string;
  /** The gap in CSS px; null when a selector had no visible match. */
  readonly gap: number | null;
  /** The selector with no visible match, if any. */
  readonly missing: string | null;
  /** What each element is, for the message: tag, classes and data attributes. */
  readonly what: [string, string];
  readonly scale: "block" | "group";
  readonly axis: "x" | "y";
  readonly max: number | null;
}

/** Runs in the page: the border-box gap of each listed pair. */
export function measureGaps(pairs: readonly GapPair[]): GapMeasure[] {
  const visible = (sel: string): Element[] =>
    [...document.querySelectorAll(sel)].filter((e) => {
      const r = e.getBoundingClientRect();
      const s = getComputedStyle(e);
      return (
        r.width > 0 &&
        r.height > 0 &&
        s.display !== "none" &&
        s.visibility !== "hidden"
      );
    });
  const what = (e: Element | undefined, sel: string): string =>
    e === undefined
      ? sel
      : `${e.tagName.toLowerCase()}${[...e.classList]
          .slice(0, 2)
          .map((c) => `.${c}`)
          .join("")}${[...e.attributes]
          .filter((a) => a.name.startsWith("data-"))
          .slice(0, 2)
          .map((a) => `[${a.name}${a.value === "" ? "" : `=${a.value}`}]`)
          .join("")}`;
  const measure = (
    p: GapPair,
    above: Element | undefined,
    below: Element | undefined,
    missing: string | null,
  ): GapMeasure => {
    const x = p.axis === "x";
    let gap: number | null = null;
    if (above !== undefined && p.below === "@page-end")
      gap =
        document.documentElement.scrollHeight -
        above.getBoundingClientRect().bottom -
        window.scrollY;
    else if (above !== undefined && below !== undefined)
      gap = x
        ? (below.getClientRects()[0] ?? below.getBoundingClientRect()).left -
          above.getBoundingClientRect().right
        : below.getBoundingClientRect().top -
          above.getBoundingClientRect().bottom;
    return {
      above: p.above,
      below: p.below,
      gap,
      missing,
      what: [what(above, p.above), what(below, p.below)],
      scale: p.scale === "group" ? "group" : "block",
      axis: x ? "x" : "y",
      max: p.max ?? null,
    };
  };
  return pairs
    .filter((p) => p.maxWidth === undefined || window.innerWidth <= p.maxWidth)
    .flatMap((p): GapMeasure[] => {
      if (p.each === true) {
        const stack = visible(p.above);
        // A stack of fewer than two is a missing stack, never a pass.
        if (stack.length < 2)
          return [
            measure(
              p,
              undefined,
              undefined,
              `${p.above} (a stack of at least two)`,
            ),
          ];
        return stack
          .slice(0, -1)
          .map((e, i) => measure(p, e, stack[i + 1], null));
      }
      const above = visible(p.above).at(-1);
      const below = p.below === "@page-end" ? undefined : visible(p.below)[0];
      return [
        measure(
          p,
          above,
          below,
          above === undefined
            ? p.above
            : below === undefined && p.below !== "@page-end"
              ? p.below
              : null,
        ),
      ];
    });
}

/** The violations of one page at one width and scheme, each naming page, width, scheme and the two elements. */
export function gapViolations(
  page: string,
  width: number,
  scheme: string,
  blockMin: number,
  measures: readonly GapMeasure[],
): string[] {
  const at = `${page} at ${width} px, ${scheme}`;
  return measures.flatMap((m) => {
    if (m.missing !== null)
      return [
        `${at}: the listed block ${m.missing} is not on the page or not visible (pair ${m.above} -> ${m.below})`,
      ];
    const min =
      m.scale === "group" ? Math.min(GAP_MIN.group, blockMin) : blockMin;
    const gap = m.gap ?? 0;
    if (m.max !== null && gap > m.max + GAP_TOLERANCE)
      return [
        `${at}: gap of ${gap.toFixed(1)} px ${m.axis === "x" ? "side by side" : "between"} ${m.what[0]} and ${m.what[1]}, over the ${m.max} px maximum`,
      ];
    if (gap >= min - GAP_TOLERANCE) return [];
    return [
      `${at}: ${gap < 0 ? "overlap" : "gap"} of ${gap.toFixed(1)} px ${m.axis === "x" ? "side by side" : "between"} ${m.what[0]} and ${m.what[1]}, under the ${min} px minimum`,
    ];
  });
}
