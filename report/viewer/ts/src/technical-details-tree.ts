// SPDX-License-Identifier: BSD-3-Clause
/**
 * The parts of the Technical details section (technical-details.ts) that need
 * no verified bundle: the rung row, the section a page with no record bytes
 * draws, and the stylesheet. Apart so the History view's own build, which
 * holds no verifier, can draw the same section.
 */
import type { RungStatus } from "./record-page.js";
import REPORT_PAGE_PACK from "./wording/report-page.en.json" with { type: "json" };

/** How a status is written in the pill's class: v15's three colours, and red for a failure. */
const PILL: Readonly<Record<RungStatus, string>> = {
  PASS: "pass",
  FAIL: "fail",
  NOT_PRESENT: "np",
  NOT_CHECKED: "nc",
  INCONCLUSIVE: "nc",
};

/**
 * One element of the section. The rows are built through a factory, so a page
 * that runs no script (a History drawn as text) and the DOM pages share them.
 */
export type TreeFactory<N> = (
  tag: string,
  attrs: Readonly<Record<string, string>>,
  ...children: (N | string)[]
) => N;

export const dom: TreeFactory<Node> = (tag, attrs, ...children) => {
  const node = document.createElement(tag);
  for (const [name, value] of Object.entries(attrs))
    node.setAttribute(name, value);
  node.append(...children);
  return node;
};

/** Where a long name may take a second line: after "_" or ".", and after "(". */
const NAME_BREAK = /(?<=[_.(])(?=[A-Za-z"])/gu;
/** A run of this many characters or more may not fit a narrow box. */
// No "u": the length is counted in UTF-16 units, as a string's length is.
const LONG_RUNS = /\S{12,}/g;
/** A command's flag stays with its dashes, up to its first inner hyphen. */
const FLAGS = /--[A-Za-z0-9]+-?/gu;

/**
 * The one line-break rule for what a record shows (actionstate#2802): a long
 * name breaks after "_", "." or "(" (a `<wbr>`, which adds no text), so a part
 * breaks inside only when it alone is wider than its box, and "--" stays with
 * its flag. A History is drawn the same by a script and by the page, so it is
 * left as drawn. A record can be very long: only the places that need a mark
 * are looked at, and a text with none is left as it is.
 */
export function allowBreaks<T extends HTMLElement>(root: T): T {
  const doc = root.ownerDocument;
  // 4 is NodeFilter.SHOW_TEXT: a scripted draw may have no NodeFilter global.
  const walk = doc.createTreeWalker(root, 4);
  const texts: Text[] = [];
  for (let n = walk.nextNode(); n; n = walk.nextNode())
    if (
      /[_.(]|--/u.test((n as Text).data) &&
      !n.parentElement?.closest(".cv-history, .cv-flag, style, script")
    )
      texts.push(n as Text);
  for (const text of texts) {
    const data = text.data;
    const command = text.parentElement?.closest("code, pre, .td-mono") !== null;
    const flags = command ? [...data.matchAll(FLAGS)] : [];
    const breaks: number[] = [];
    for (const run of data.matchAll(LONG_RUNS))
      for (const at of run[0].matchAll(NAME_BREAK))
        breaks.push(run.index + at.index);
    if (breaks.length === 0 && flags.length === 0) continue;
    // A fragment, not an argument list: a long record holds more pieces than a call can take.
    const nodes = doc.createDocumentFragment();
    let done = 0;
    let next = 0;
    const upTo = (end: number): void => {
      for (; next < breaks.length && breaks[next]! < end; next++) {
        const at = breaks[next]!;
        if (at <= done) continue;
        nodes.append(data.slice(done, at), doc.createElement("wbr"));
        done = at;
      }
      if (end > done) nodes.append(data.slice(done, end));
      done = Math.max(done, end);
    };
    for (const flag of flags) {
      upTo(flag.index);
      const kept = doc.createElement("span");
      kept.className = "cv-flag";
      kept.textContent = flag[0];
      nodes.append(kept);
      done = flag.index + flag[0].length;
    }
    upTo(data.length);
    text.replaceWith(nodes);
  }
  return root;
}

/** One rung of section 1: its closed line (number, name, what it counts, pills) and its body. */
export function rungRow<N>(
  h: TreeFactory<N>,
  rung: {
    readonly number: number;
    /** The number drawn, where it differs from the rung's own. */
    readonly shown?: number;
    readonly statuses: readonly RungStatus[];
    readonly open?: boolean;
    readonly title: string;
    readonly sub: string;
    readonly pills: readonly (readonly [RungStatus, string])[];
    readonly body: readonly (N | string)[];
  },
): N {
  const row = h(
    "li",
    {
      "data-rung": String(rung.number),
      "data-rung-status": [...rung.statuses].sort().join(" "),
    },
    h(
      "details",
      { class: "td-rung", ...(rung.open === true ? { open: "" } : {}) },
      h(
        "summary",
        {},
        h("span", { class: "td-rn" }, String(rung.shown ?? rung.number)),
        h(
          "span",
          { class: "td-t" },
          rung.title,
          h("small", { class: "" }, rung.sub),
        ),
        h(
          "span",
          { class: "td-pills" },
          ...rung.pills.map(([state, text]) =>
            h(
              "span",
              { class: `td-pill ${PILL[state]}`, "data-status": state },
              text,
            ),
          ),
        ),
        h("span", { class: "td-chev" }),
      ),
      h("div", { class: "td-rb" }, ...rung.body),
    ),
  );
  // A row drawn into the page, however late, takes the line-break rule; a row drawn as a string has no tree to walk.
  if (typeof Node !== "undefined" && row instanceof Node)
    allowBreaks(row as unknown as HTMLElement);
  return row;
}

/** A rung's command to check it yourself and what it leaves the reader, when the pack in use has them: the core names no host's command (#532). */
export interface RungCheck {
  readonly command?: string;
  readonly note?: string;
}

/** What the rung proves, in the page's voice, and any command to check it yourself: every rung body ends so. */
export function rungEnd<N>(
  h: TreeFactory<N>,
  t: (key: string) => string,
  number: number,
  voice: string,
  check: RungCheck,
  accepted = false,
): N[] {
  // Rung 11's sentence says someone accepted the Result, so it stands only
  // where a countersignature passed for the whole file (capsule-viewer#1346).
  const end =
    number === 11 && !accepted
      ? []
      : [
          h(
            "p",
            { class: "td-proves" },
            t(`record.rung.${number}.proves.${voice}`),
          ),
        ];
  if (check.command !== undefined)
    end.push(
      h("div", { class: "td-mono", "data-rung-check": "" }, check.command),
    );
  if (check.note !== undefined)
    end.push(
      h("p", { class: "td-note", "data-rung-check-note": "" }, check.note),
    );
  return end;
}

/** The number of rungs of the ladder (`record.rung.<n>.*`). */
const RUNGS = 11;

/** A section drawn from what an input reports: the page holds no record bytes and ran none of the rungs. */
export interface ReportedDetails<N> {
  /** A word of the record pages' pack (`record.*`, `technical.*`). */
  readonly t: (key: string) => string;
  /** A rung this page's kind has nothing to say about: left out, and the rows after it keep consecutive numbers. */
  readonly omit?: number;
  /** A rung's command and note, if the pack in use has them. */
  readonly check: (number: number) => RungCheck;
  readonly voice: "own" | "shared";
  /** The line under rung 5's name. */
  readonly inclusionSub: string;
  /** What was reported about a rung, and by whom, by rung number. The rung still reads NOT_CHECKED. */
  readonly reported: ReadonlyMap<number, readonly (N | string)[]>;
  /** Why every rung reads NOT_CHECKED here, drawn above the ladder. */
  readonly ladderNote?: string;
  /** An id for the rung's body, so a check row can link to it. */
  readonly rungId: (number: number) => string;
  /** The page's checks that have no rung of their own, under the ladder. */
  readonly checks: readonly N[];
  readonly recordsLede: string | N;
  /** One row per record the input names: its closed label, its checkpoint column and what opens. */
  readonly records: readonly {
    readonly label: string | N;
    readonly checkpoint: string;
    readonly body: readonly (N | string)[];
  }[];
  /** One name for the record rows, so opening one closes the others. */
  readonly recordGroup: string;
  readonly about: readonly (readonly [string, N | string])[];
}

/**
 * The same section for a page with no record bytes (a History drawn from a
 * shaped input): the same rows, every rung NOT_CHECKED because this page ran
 * none, and the records the input names. No Terms: a History has none.
 */
export function reportedTechnicalDetails<N>(
  h: TreeFactory<N>,
  d: ReportedDetails<N>,
): N {
  // Numbered as they are drawn: a History has no Terms section, so About is third, never fourth (#2502).
  let section = 0;
  const head = (key: string): N =>
    h(
      "h3",
      { class: "td-h" },
      h("span", { class: "td-n" }, String(++section)),
      " ",
      d.t(key),
    );
  const rungs: N[] = [];
  for (let n = 1; n <= RUNGS; n++) {
    if (n === d.omit) continue;
    rungs.push(
      rungRow(h, {
        number: n,
        shown: rungs.length + 1,
        statuses: ["NOT_CHECKED"],
        title: d.t(`record.rung.${n}.title`),
        sub:
          n === 4
            ? d.t("record.rung.4.sub.none")
            : n === 5
              ? d.inclusionSub
              : d.t(`record.rung.${n}.sub`),
        pills: [["NOT_CHECKED", "NOT_CHECKED"]],
        body: [
          h(
            "div",
            { id: d.rungId(n), "data-rung-reported": "" },
            ...(d.reported.get(n) ?? []),
          ),
          ...rungEnd(h, d.t, n, d.voice, d.check(n)),
        ],
      }),
    );
  }
  const foot = ["order", "status", "sdk"].map((key) =>
    h(
      "p",
      {},
      h("b", { class: "" }, d.t(`record.foot.${key}.k`)),
      ` ${d.t(`record.foot.${key}`)}`,
    ),
  );
  return h(
    "div",
    { class: "td", "data-technical-details": "" },
    head("technical.ladder.h"),
    h(
      "div",
      { class: "cv-l3 cv-td-ladder", "data-page-ladder": "" },
      h(
        "section",
        { class: "l3-card l3-ladder", "data-l3": "ladder" },
        h("p", { class: "l3-note" }, d.t("technical.ladder.lede")),
        ...(d.ladderNote === undefined
          ? []
          : [
              h(
                "p",
                { class: "l3-note", "data-ladder-note": "" },
                d.ladderNote,
              ),
            ]),
        h("ol", { class: "td-rungs" }, ...rungs),
        h("section", { class: "l3-card l3-foot", "data-l3": "foot" }, ...foot),
      ),
    ),
    ...d.checks,
    head("technical.records.h"),
    h("p", { class: "td-lede" }, d.recordsLede),
    h(
      "div",
      { class: "td-recs" },
      h(
        "ol",
        { "data-records": "coverage" },
        ...d.records.map((record) =>
          h(
            "li",
            {},
            h(
              "details",
              { class: "td-rec", name: d.recordGroup },
              h(
                "summary",
                {},
                h("span", { class: "" }, record.label),
                h("span", { class: "td-cov" }, record.checkpoint),
                h("span", { class: "td-chev" }),
              ),
              h("div", { class: "td-rb" }, ...record.body),
            ),
          ),
        ),
      ),
    ),
    head("technical.about.h"),
    h(
      "dl",
      { class: "td-foot", "data-about": "" },
      ...d.about.flatMap(([label, value]) => [
        h("dt", {}, label),
        h("dd", {}, value),
      ]),
    ),
  );
}

/** The section's stylesheet: v15's, on the tokens the report page already declares. */
export const TECHNICAL_DETAILS_CSS = `
.td{margin:16px 0}
.td h3.td-h{font:700 12px/1.4 system-ui,-apple-system,"Segoe UI",sans-serif;text-transform:uppercase;letter-spacing:.06em;color:#8e8e93;margin:22px 0 6px}
.td-n{display:inline-grid;place-items:center;width:18px;height:18px;border-radius:50%;background:#1d1d1f;color:#fff;font-size:11px;margin-right:6px;vertical-align:1px}
.td-lede{font-size:13px;margin:0 0 6px}
.td .cv-td-ladder{margin:0}
.td .cv-td-ladder .l3-card{border:0;padding:0;background:none}
.td .l3-anatomy{border:1px solid var(--l3-line,#e8e8ed);border-radius:10px;padding:12px 14px;margin:8px 0}
.td-rungs{list-style:none;margin:0;padding:0}
.td-rungs>li{border-top:1px solid var(--l3-line,#e8e8ed)}
.td-rungs>li:first-child{border-top:0}
.td-rung>summary,.td-rec>summary{cursor:pointer;list-style:none}
.td-rung>summary::-webkit-details-marker,.td-rec>summary::-webkit-details-marker{display:none}
.td-rung>summary{display:grid;grid-template-columns:28px minmax(0,1fr) auto 18px;gap:0 10px;align-items:center;padding:10px 0}
.td-rn{font:600 12px ui-monospace,Menlo,monospace;text-align:right;color:var(--l3-muted,#8e8e93)}
.td-t{font-size:15px;font-weight:500;line-height:1.3;overflow-wrap:break-word}
.td-t small{display:block;font-weight:400;font-size:13px;color:var(--l3-muted,#8e8e93)}
.td-pills{display:flex;gap:4px;flex-wrap:wrap;justify-content:flex-end}
.td-pill{font:600 11px/1 ui-monospace,Menlo,monospace;padding:4px 7px;border-radius:99px;white-space:nowrap;background:var(--l3-neutral-bg,#f5f5f7);color:var(--l3-muted,#8e8e93)}
.td-pill.pass{background:var(--l3-ok-bg,#eef8f0);color:var(--l3-ok,#1e7d3a)}
.td-pill.fail{background:var(--l3-bad-bg,#fdf1f0);color:var(--l3-bad,#c4271b)}
.td-pill.nc{background:var(--l3-caution-bg,#fff7e8);color:var(--l3-caution,#a05a00)}
.td-chev{width:9px;height:9px;border-right:2px solid var(--l3-muted,#8e8e93);border-bottom:2px solid var(--l3-muted,#8e8e93);transform:rotate(-45deg);transition:transform .15s;justify-self:end;margin-right:4px}
details[open]>summary .td-chev{transform:rotate(45deg)}
.td-rb{padding:0 0 12px 38px;font-size:14px}
.td-rb p{margin:4px 0}
.td-note{color:var(--l3-muted,#8e8e93)}
.td-mono{font:12px/1.5 ui-monospace,Menlo,monospace;background:var(--l3-sunken,#f5f5f7);border-radius:10px;padding:8px 10px;overflow-x:auto;white-space:pre-wrap;overflow-wrap:break-word}
.td-leg{font-size:13px;background:var(--l3-sunken,#f5f5f7);border-radius:12px;padding:10px 12px;margin-top:8px}
.td-leg p{margin:3px 0}
.td .cv-td-ladder .l3-foot{display:block;margin-top:8px;font-size:13px;color:var(--l3-muted,#6e6e73);background:var(--l3-sunken,#f5f5f7);border-radius:12px;padding:10px 12px}
.td .l3-foot p{margin:3px 0}
.td-recs [data-records=coverage]{list-style:none;margin:0;padding:0}
.td-recs [data-records=coverage]>li{border-top:1px solid var(--l3-line,#e8e8ed)}
.td-rec>summary{display:grid;grid-template-columns:minmax(0,1.6fr) minmax(min-content,1fr) 18px;gap:0 8px;align-items:center;padding:9px 0;font-size:14px}
.td-rec .td-cov{font-size:12px}
/* A column's word stays whole: the column makes room for it. */
html [data-technical-details] :is(.td-cov,.td-head>*){overflow-wrap:break-word;word-break:normal}
.td-rec>summary>:first-child>code,.td-rec .td-dot{white-space:nowrap}
.td-foot{display:grid;grid-template-columns:auto minmax(0,1fr);gap:3px 14px;font-size:13px;background:var(--l3-sunken,#f5f5f7);border-radius:12px;padding:12px 14px;margin:0}
.td-foot dt{color:var(--l3-muted,#8e8e93)}
.td-foot dd{margin:0;overflow-wrap:break-word}.td-foot dd>div>:first-child{margin-top:0}.td-foot dd>div>:last-child{margin-bottom:0}.td-foot code,.td-foot dd.td-hex{overflow-wrap:anywhere}
/* The report chrome sets word-break:break-all on its own dd and code rules; prose here breaks between words, hex anywhere. */
html .cv-flag{white-space:nowrap}
html [data-technical-details] .td-foot dd,html [data-technical-details] .td-mono{word-break:normal;overflow-wrap:break-word}html [data-technical-details] .td-foot dd.td-hex{word-break:break-all;overflow-wrap:anywhere}html [data-technical-details] .td-foot code{word-break:normal;overflow-wrap:anywhere}
/* An opened record's labels are v15's .anat .k on every page, over the report's own heading and list styles (#1141). */
html [data-technical-details] .cv-record-body :is(h4,h5){font-size:11px;font-weight:400;color:#8e8e93;text-transform:uppercase;letter-spacing:.05em;margin:10px 0 2px;border:0;padding:0}
html [data-technical-details] .cv-record-body dd{margin-inline-start:0}
/* Its Provenance list, capsule JSON fields and disclosed body are v15's .mono blocks on every page; a list is one column on a phone and text wraps, so nothing scrolls sideways. */
html [data-technical-details] .cv-record-body :is(h4+dl:not([class]),dl.l3-fields){display:grid;grid-template-columns:fit-content(40%) minmax(0,1fr);gap:0 14px}
html [data-technical-details] .cv-record-body :is(h4+dl:not([class]),dl.l3-fields,pre:not([class])){margin:0;padding:8px 10px;border-radius:10px;font:12px/1.5 ui-monospace,"SF Mono",Menlo,monospace;background-color:#f5f5f7;background-color:light-dark(#f5f5f7,#2c353e);color:#1d1d1f;color:light-dark(#1d1d1f,#dee3e7)}
html [data-technical-details] .cv-record-body :is(h4+dl:not([class]),dl.l3-fields) :is(dt,dd){margin:0;font:inherit;word-break:normal;overflow-wrap:anywhere}
/* The JSON block's scroll cue covers with this block's colour (record-content.ts). */
html [data-technical-details] .cv-record-body .cv-content>pre:not([class]){--cvc-more-bg:#f5f5f7}
@supports (color: light-dark(#000, #fff)){html [data-technical-details] .cv-record-body .cv-content>pre:not([class]){--cvc-more-bg:light-dark(#f5f5f7,#2c353e)}}
/* The envelope's protected header rows draw the same on every report: two columns, one on a phone (#1157). */
html [data-technical-details] .cv-record-body dl.l3-kv{display:grid;grid-template-columns:max-content minmax(0,1fr);gap:2px 12px;font-size:12px}
html [data-technical-details] .cv-record-body dl.l3-kv :is(dt,dd){margin:0;color:inherit;font:inherit;word-break:normal;overflow-wrap:anywhere}
/* One seal status colour on every report, in a record's summary row and its Provenance (#1216). */
html [data-technical-details][data-technical-details] .seal-checkpointed{color:#2e7d5b;color:light-dark(#2e7d5b,#7fd8a2)}
html [data-technical-details][data-technical-details] :is(.seal-uncheckpointed,.seal-membership_invalid){color:#b5462f;color:light-dark(#b5462f,#ff9a92)}
html [data-technical-details] .cv-record-body :is(h4+dl:not([class]),dl.l3-fields) :is(dt,dd:not([data-seal])){color:#1d1d1f;color:light-dark(#1d1d1f,#dee3e7)}
@media (max-width:40rem){html [data-technical-details] .cv-record-body :is(h4+dl:not([class]),dl.l3-fields){grid-template-columns:minmax(0,1fr)}html [data-technical-details] .cv-record-body :is(h4+dl:not([class]),dl.l3-fields)>dt:not([data-seal]){color:#8e8e93;color:light-dark(#8e8e93,#c2cad1)}html [data-technical-details] .cv-record-body dl.l3-kv{grid-template-columns:minmax(0,1fr)}html [data-technical-details] .cv-record-body dl.l3-kv>dt{color:var(--l3-muted)}}

@media (max-width:520px){.td-rung>summary{grid-template-columns:28px minmax(min-content,1fr) auto 18px}.td-rb{padding-left:0}.td-pills{flex-direction:column;align-items:flex-end}.td-foot{grid-template-columns:minmax(0,1fr)}.td-foot dd{margin-bottom:6px}.td-rec>summary{grid-template-columns:minmax(0,1fr) 18px}.td-rec>summary:has(>:nth-child(4))>:nth-child(2){display:none}.td-rec>summary:not(:has(>:nth-child(4))){row-gap:2px}.td-rec>summary:not(:has(>:nth-child(4)))>.td-cov{grid-column:1;grid-row:2;font-size:12px}.td-rec>summary:not(:has(>:nth-child(4)))>.td-chev{grid-column:2;grid-row:1/3}}
/* Too narrow for a title beside its pill: the pill goes under it, and the title has the width (#3159). */
@media (max-width:360px){.td-rec>summary,.td-head{column-gap:4px}.td-rung>summary{gap:0 4px}.td-rung>summary{grid-template-columns:20px minmax(0,1fr) 14px}.td-rung>summary>.td-rn{grid-column:1;grid-row:1/3}.td-rung>summary>.td-t{grid-column:2;grid-row:1}.td-rung>summary>.td-pills{grid-column:2;grid-row:2;justify-self:start;margin-top:4px}.td-rung>summary>.td-chev{grid-column:3;grid-row:1/3}.td-rung>summary>.td-pills{align-items:flex-start}}
`;

// The result block wears the failure color when something failed, and never
// the pass color: what was not checked sits open under it (actionstate#3307).
export const CHECKED_OVERVIEW_CSS = `
.cv-over{--tone:#225969;--wash:#eef3f6;border:1px solid #d3dfe4;border-top:4px solid var(--tone);border-radius:6px;margin:0 0 12px;overflow:hidden}
.cv-over:not([data-failed="0"]){--tone:#9f321d;--wash:#fff1eb}
.cv-over-result,.cv-over-scope,.cv-over-tile{padding:10px 14px}
.cv-over-result{background:var(--wash);color:var(--tone)}
.cv-over-scope,.cv-over-tile{border-top:1px solid #d3dfe4}
.cv-over-totals{display:flex;flex-wrap:wrap;gap:8px 24px}
.cv-over-totals span{white-space:nowrap}

.cv-over-totals strong{display:block;font-size:23px}
.cv-over-bar{display:flex;justify-content:space-between;align-items:center;gap:8px}
.cv-over-copy{flex:none;min-width:60px;padding:6px 10px;cursor:pointer}
.cv-over code{display:block;white-space:pre-wrap;overflow-wrap:anywhere;user-select:all}
.cv-over code.cv-over-command{overflow-wrap:normal;overflow-x:auto}
.cv-over-detail-title,.cv-over-detail{font-size:12px}
.cv-over-detail{list-style:none;padding-inline-start:0}
.cv-over-detail li{margin-block-end:8px}
.cv-over-command span{white-space:nowrap}
.cv-over-group{border-bottom:1px solid #d3dfe4;padding:8px 0}
.cv-over-group>summary{cursor:pointer}
.cv-over-group>summary h4,.cv-over-group>summary h3{display:inline}
`;

/**
 * The stylesheet a report page carries: the section's own, then its dark values (capsule-viewer#1275). The History page
 * embeds TECHNICAL_DETAILS_CSS alone and keeps its own tokens. Inside @supports, so a browser without light-dark() keeps
 * the section's light colours; the light value of each pair is the colour the section already had. The --l3-* values are scoped to a report
 * page's own chrome: a receipt takes them from its kit (actionstate#2306). The result block's own colours follow the scheme on every page.
 * A record page's .cv-l3 declares its own --l3-* tokens and keeps them.
 */
export const TECHNICAL_DETAILS_REPORT_CSS = `${TECHNICAL_DETAILS_CSS}${CHECKED_OVERVIEW_CSS}@supports (color: light-dark(#000, #fff)){
.cv-over{--tone:light-dark(#225969,#8fc7d6);--wash:light-dark(#eef3f6,#1f3238);border-color:light-dark(#d3dfe4,#3d4954);border-top-color:var(--tone)}
.cv-over:not([data-failed="0"]){--tone:light-dark(#9f321d,#ff9a92);--wash:light-dark(#fff1eb,#46271f)}
.cv-over-scope,.cv-over-tile{border-top-color:light-dark(#d3dfe4,#3d4954)}
.cv-over-group{border-bottom-color:light-dark(#d3dfe4,#3d4954)}
html:has(>body>#app.cv-shell-chrome,>body>#app>style[data-report-page-css]) .td:not(.cv-l3 *){--l3-line:light-dark(#e8e8ed,#3d4954);--l3-muted:light-dark(#8e8e93,#c2cad1);--l3-sunken:light-dark(#f5f5f7,#2c353e);--l3-neutral-bg:light-dark(#f5f5f7,#2c353e);--l3-ok-bg:light-dark(#eef8f0,#243b2d);--l3-ok:light-dark(#1e7d3a,#7fd8a2);--l3-bad-bg:light-dark(#fdf1f0,#46271f);--l3-bad:light-dark(#c4271b,#ff9a92);--l3-caution-bg:light-dark(#fff7e8,#3a3122);--l3-caution:light-dark(#a05a00,#e8a33d);--td-foot:light-dark(#6e6e73,#c2cad1);--td-label:light-dark(#8e8e93,#c2cad1);--td-ink:light-dark(#1d1d1f,#dee3e7);--td-ink-fg:light-dark(#fff,#121212)}
html:has(>body>#app.cv-shell-chrome,>body>#app>style[data-report-page-css]) .td h3.td-h{color:var(--td-label)}
html:has(>body>#app.cv-shell-chrome,>body>#app>style[data-report-page-css]) .td-n{background:var(--td-ink);color:var(--td-ink-fg)}
html:has(>body>#app.cv-shell-chrome,>body>#app>style[data-report-page-css]) .td .cv-td-ladder .l3-foot:not(.cv-l3 *){color:var(--td-foot)}
html:has(>body>#app.cv-shell-chrome,>body>#app>style[data-report-page-css]) [data-technical-details] .cv-record-body :is(h4,h5){color:var(--td-label)}
}
`;

/** What the opened section of a page without the ladder leads with (actionstate#3307). */
export interface CheckedOverview {
  /** The bundle's digest, or undefined when none could be computed. */
  readonly digest?: string | undefined;
  /** The host's re-check command, naming the file the reader has open. */
  readonly command?: string | undefined;
  /** Failures the page's lists hold beyond the numbered checks. */
  readonly pageFailed: number;
  /** The page-list ids a numbered check already counts. */
  readonly covered?: ReadonlySet<string>;
}

/** The overview's words (the report page's wording pack). */
function word(
  name: string,
  vars: Readonly<Record<string, string | number>> = {},
): string {
  const key = `overview.${name}`;
  const text = (REPORT_PAGE_PACK.entries as Record<string, string>)[key];
  if (text === undefined) throw new Error(`overview wording: no entry ${key}`);
  return text.replace(/\{([a-z]+)\}/gu, (_whole, v: string) =>
    String(vars[v] ?? ""),
  );
}

const holdsToggle = (nodes: readonly ChildNode[]): boolean =>
  nodes.some(
    (n) =>
      (n as Element).matches?.("details") === true ||
      (n as Element).querySelector?.("details") != null,
  );

// The verifier's reading with anything but a pass in it (capsulectl's, never
// counted as this page's own check).
const verifierFailed = (list: Element | null): boolean =>
  list !== null &&
  [...list.children].some(
    (li) => (li as HTMLElement).dataset.checkStatus !== "pass",
  );

/** Moves a list and its heading into the overview. */
function lift(into: HTMLElement, list: Element | null): void {
  if (list === null) return;
  const heading = list.previousElementSibling;
  if (heading?.tagName === "H4") into.append(heading);
  into.append(list);
}

/**
 * The re-check command as a tile: the host's own line, moved, so it is shown
 * once. A "For checkers" section keeps its heading and its tool line in it.
 */
function liftCommand(root: HTMLElement): HTMLElement | undefined {
  const doc = root.ownerDocument;
  const hint = root.querySelector<HTMLElement>(
    "p[data-recheck] code, pre[data-verifier-hint]",
  );
  if (hint === null || !hint.textContent) return undefined;
  const section = hint.closest<HTMLElement>('[data-section="for-checkers"]');
  const line = hint.closest<HTMLElement>("p[data-recheck]");
  const tile = copyTile(
    doc,
    section?.querySelector("h4")?.textContent ??
      line?.querySelector("b")?.textContent ??
      word("check-again"),
    hint.textContent,
    "command",
  );
  tile.dataset.recheck = "";
  const code = tile.querySelector("code")!;
  code.dataset.verifierHint = "";
  if (section !== null) {
    tile.dataset.section = "for-checkers";
    const tool = section.querySelector("p");
    if (tool !== null) code.before(tool);
    section.remove();
  } else if (line !== null) line.remove();
  else hint.remove();
  return tile;
}

/** The fingerprint's tile, moved from its label and value row. */
function liftDigest(root: HTMLElement, rows: string): HTMLElement | undefined {
  // Only a computed digest gets a Copy button: a row saying it could not be
  // computed stays as it is.
  const hex = (dd: HTMLElement): string | undefined => {
    const copy = dd.cloneNode(true) as HTMLElement;
    for (const n of copy.querySelectorAll("[data-hint], br")) n.remove();
    const own = (copy.textContent ?? "").replace(/^"(.*)"$/u, "$1");
    return /^[0-9a-f]{64}$/u.test(own) ? own : undefined;
  };
  // The row marked as the digest, else the first that holds one: a digest
  // that could not be computed never gives way to a later value (the
  // checkpoint root).
  const all = [...root.querySelectorAll<HTMLElement>(rows)];
  const marked = all.filter((dd) => dd.dataset.bundleDigest !== undefined);
  const first = (marked.length > 0 ? marked : all).find(
    (dd) =>
      hex(dd) !== undefined ||
      (dd.textContent ?? "").startsWith("uncomputable"),
  );
  const digest =
    first !== undefined && hex(first) !== undefined ? first : undefined;
  const label = digest?.previousElementSibling;
  // The line saying what the value identifies stays with it.
  const value = digest === undefined ? undefined : hex(digest);
  const hint = digest?.querySelector<HTMLElement>("[data-hint]");
  hint?.previousElementSibling?.remove();
  hint?.remove();
  if (!digest || !label || value === undefined) return undefined;
  const tile = copyTile(
    root.ownerDocument,
    digest.dataset.bundleDigest === undefined
      ? word("digest-of", { label: label.textContent ?? "" })
      : word("digest"),
    value,
    "digest",
  );
  if (hint) tile.append(hint);
  label.remove();
  digest.remove();
  return tile;
}

/**
 * Rearranges the core's checked page into the layout of climb 3, round 2
 * (actionstate#3307): the result first (what failed, then run, passed and
 * failed), what was not checked, the digest and the re-check command with
 * Copy, and every other part folded under its own heading. No value is
 * dropped or changed: the parts are moved, not redrawn.
 */
export function layoutCheckedOverview(
  page: HTMLElement,
  overview: CheckedOverview,
): void {
  const doc = page.ownerDocument;
  const make = (tag: string, className: string, text?: string): HTMLElement => {
    const node = doc.createElement(tag);
    node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  };
  const checks = page.querySelectorAll<HTMLElement>(
    "ol > li[data-check-status]",
  );
  if (checks.length === 0) return;
  const count = (status: string): number =>
    [...checks].filter((li) => li.dataset.checkStatus === status).length;
  // A value shown (the Bundle digest) is no check.
  const checked = checks.length - count("shown");
  const passed = count("pass");
  const failed = count("fail") + overview.pageFailed;

  const reading = page.querySelector('ul[data-checks="capsulectl"]');
  const readingFailed = verifierFailed(reading);
  // The verifier's failure with no failed check beside it is one failure, so
  // the totals never say none failed over it. Beside a failed check it may be
  // the same one, and is not counted twice.
  const unlisted = readingFailed && failed === 0 ? 1 : 0;
  const totalFailed = failed + unlisted;
  const style = make("style", "");
  style.textContent = TECHNICAL_DETAILS_REPORT_CSS;
  const box = make("div", "cv-over");
  box.dataset.overview = "";
  box.dataset.failed = String(failed);
  const result = make("div", "cv-over-result");
  // The failed checks are open above the folds: the failed list, and any
  // failed numbered check.
  lift(result, page.querySelector('ul[data-checks="failed"]'));
  if (readingFailed) {
    box.dataset.failed = String(failed + 1);
    lift(result, reading);
  }
  const failedChecks = [...checks].filter(
    (li) => li.dataset.checkStatus === "fail",
  );
  // The list under the count holds what was counted: the numbered checks and
  // the page's failures outside their ground. What the page's own lists say
  // of a numbered check follows the counts, not counted again.
  const detail = make("ul", "cv-over-detail");
  detail.dataset.failedDetail = "";
  if (failedChecks.length > 0)
    detail.append(
      ...[
        ...result.querySelectorAll<HTMLElement>(
          'ul[data-checks="failed"] > li',
        ),
      ].filter((li) => overview.covered?.has(li.dataset.check ?? "") === true),
    );
  if (failedChecks.length > 0) {
    const list = make("ul", "cv-over-failed");
    list.dataset.failedChecks = "";
    for (const li of failedChecks) {
      const item = make("li", "", li.textContent ?? "");
      list.append(item);
    }
    result.append(list);
  }
  const totals = make("div", "cv-over-totals");
  for (const [key, value, label] of [
    ["run", passed + totalFailed, word("run")],
    ["passed", passed, word("passed")],
    ["failed", totalFailed, word("failed")],
  ] as const) {
    const part = make("div", "");
    part.dataset.total = key;
    part.append(make("strong", "", String(value)), make("span", "", label));
    totals.append(part);
  }
  result.append(totals);
  // The page's own line counts the file's checks apart from those made on
  // this page; the totals add them, so the split is said under the totals.
  if (count("fail") > 0 && overview.pageFailed > 0) {
    const split = make(
      "p",
      "cv-over-split",
      `${word("split-file", { failed: count("fail"), total: checked })}, ${word("split-page", { n: overview.pageFailed })}`,
    );
    split.dataset.failedSplit = "";
    result.append(split);
  }
  // These sentences say what the failed checks look at; they are not failures
  // of their own, so they are led in by a line saying so.
  if (detail.childElementCount > 0)
    result.append(make("p", "cv-over-detail-title", word("detail")), detail);
  box.append(result);

  const notChecked = page.querySelector<HTMLElement>(
    'ul[data-checks="not-checked"]',
  );
  if (notChecked !== null) {
    const scope = make("div", "cv-over-scope");
    const heading = notChecked.previousElementSibling;
    if (heading?.tagName === "H4") scope.append(heading);
    scope.append(notChecked);
    box.append(scope);
  }

  const digest =
    liftDigest(page, ":scope > dl > dd") ??
    (!/^[0-9a-f]{64}$/u.test(overview.digest ?? "")
      ? undefined
      : copyTile(doc, word("digest"), overview.digest!, "digest"));
  if (digest !== undefined) box.append(digest);
  const command =
    liftCommand(page) ??
    (overview.command === undefined || overview.command === ""
      ? undefined
      : copyTile(doc, word("check-again"), overview.command, "command"));
  if (command !== undefined) box.append(command);

  // Every heading and what follows it folds, closed. A part with its own
  // toggles stays open: a page nests two toggles at most.
  for (const heading of [
    ...page.querySelectorAll<HTMLElement>(":scope > h4"),
  ]) {
    const group = make("details", "cv-over-group");
    const summary = make("summary", "");
    const body: ChildNode[] = [];
    let next = heading.nextSibling;
    while (next !== null && (next as Element).tagName !== "H4") {
      if ((next as Element).tagName === "SECTION") break;
      body.push(next);
      next = next.nextSibling;
    }
    if (holdsToggle(body)) continue;
    heading.before(group);
    summary.append(heading);
    // A fold counts its own list, and never says what passed without what
    // failed.
    const numbered = body.find(
      (n) => n instanceof doc.defaultView!.HTMLOListElement,
    ) as HTMLElement | undefined;
    if (numbered !== undefined) {
      const of = (status: string): number =>
        numbered.querySelectorAll(`:scope > li[data-check-status="${status}"]`)
          .length;
      const own = { failed: of("fail"), passed: of("pass") };
      summary.append(
        make(
          "span",
          "cv-over-count",
          // A list with no failure of its own, on a page where this page or
          // the verifier found one, says the failure and no pass.
          (own.failed > 0
            ? word("fold-failed", own)
            : failed > 0
              ? word("fold-outside", { n: failed })
              : readingFailed
                ? ""
                : word("fold-passed", own)) +
            (readingFailed ? word("fold-verifier") : ""),
        ),
      );
    }
    group.append(summary, ...body);
  }
  // Under the section's own heading, where it has one.
  const title = page.querySelector(":scope > h2");
  if (title !== null) title.after(style, box);
  else page.prepend(style, box);
}

/** A labelled value with a Copy button; the value is left selected where the clipboard cannot be written. */
export function copyTile(
  doc: Document,
  label: string,
  value: string,
  kind: string,
): HTMLElement {
  const make = (tag: string, className: string, text?: string): HTMLElement => {
    const node = doc.createElement(tag);
    node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  };
  const node = make("div", "cv-over-tile");
  const bar = make("div", "cv-over-bar");
  const copy = make(
    "button",
    "cv-over-copy",
    word("copy"),
  ) as HTMLButtonElement;
  copy.type = "button";
  copy.setAttribute(
    "aria-label",
    word("copy-label", { label: label.toLowerCase() }),
  );
  const code = make("code", `cv-over-${kind}`, value);
  // A command wraps at its spaces only, so no flag or file name is split.
  if (kind === "command")
    code.replaceChildren(
      ...value.split(" ").flatMap((part, i) => {
        const span = make("span", "", part);
        return i === 0 ? [span] : [" ", span];
      }),
    );
  copy.addEventListener("click", () => {
    const view = doc.defaultView;
    const range = doc.createRange();
    range.selectNodeContents(code);
    const selection = view?.getSelection();
    selection?.removeAllRanges();
    selection?.addRange(range);
    void view?.navigator.clipboard?.writeText(value).then(
      () => (copy.textContent = word("copied")),
      () => undefined,
    );
  });
  bar.append(make("b", "", label), copy);
  node.append(bar, code);
  return node;
}

/** One of the two counts lines: every check in it is in exactly one of these (actionstate#3612). */
export interface CountLine {
  passed: number;
  /** The checks passed for only some of what they cover, by name. */
  readonly partial: string[];
  failed: number;
  /** The checks not checked here, by name, so their number is the list's length. */
  readonly notChecked: string[];
  /** Those of `notChecked` that ran, but hold only against a checkpoint this page could not authenticate (#542). */
  readonly unanchored: string[];
}

/** The two lines the trust section and Technical details both show. */
export interface CountLines {
  readonly signatures: CountLine;
  readonly structure: CountLine;
}

type Outcome = "failed" | "partial" | "passed" | "notChecked";

/** The ten checks that are one check with a ladder rung: counted there, once. */
const CHECK_RUNG: Readonly<Record<string, string>> = {
  "Capsule ID matches contents": "1",
  "Chain parent": "4",
  "Per-record membership": "5",
};

/** The page's listed checks that are one check with a ladder rung. */
const LISTED_RUNG: Readonly<Record<string, string>> = {
  disclosures: "2",
  "deal-report-payloads": "2",
  "producer-signatures": "3",
  "witness-receipts": "7",
  countersignatures: "11",
};

/** The witness and judge rungs: counted in their own rows, in neither line. */
export const OWN_ROW_RUNGS: readonly string[] = ["7", "10"];

/** A rung's one outcome; none where the file has nothing for it to compare. */
export function rungOutcome(li: HTMLElement): Outcome | undefined {
  const states = (li.dataset.rungStatus ?? "").split(" ");
  if (states.includes("FAIL")) return "failed";
  const open =
    states.includes("NOT_CHECKED") || states.includes("INCONCLUSIVE");
  if (!states.includes("PASS")) return open ? "notChecked" : undefined;
  // A rung the verifier did not run for every record is not a pass.
  return open || li.dataset.withheld !== undefined ? "partial" : "passed";
}

const rungTitle = (li: HTMLElement): string =>
  li.querySelector(".td-t")?.firstChild?.textContent ?? "";

const lowerFirst = (text: string): string =>
  text.charAt(0).toLowerCase() + text.slice(1);

/**
 * The two counts (actionstate#3612): the ladder's rungs, then the named
 * checks on how the records are built. A named check that is one check with a
 * rung takes the worse of the two outcomes there. A rung with nothing to
 * compare, and the Bundle digest (computed, compared with nothing), are in
 * neither count.
 */
export function countLines(
  rungs: Iterable<HTMLElement>,
  checks: readonly { readonly name: string; readonly status: string }[],
  extra: {
    /** The other side's signatures, which no rung of this file reads. */
    readonly otherSide?: "passed" | "unchecked" | undefined;
    /** The page's listed failures outside the named checks' ground, by id. */
    readonly pageFailed?: readonly string[];
  } = {},
): CountLines {
  const line = (): CountLine => ({
    passed: 0,
    partial: [],
    failed: 0,
    notChecked: [],
    unanchored: [],
  });
  const signatures = line();
  const structure = line();
  const add = (
    to: CountLine,
    outcome: Outcome,
    name: string,
    unanchored = false,
  ): void => {
    if (outcome === "notChecked") {
      to.notChecked.push(name);
      if (unanchored) to.unanchored.push(name);
    } else if (outcome === "partial") to.partial.push(name);
    else to[outcome] += 1;
  };
  const named = (status: string): Outcome =>
    status === "fail" ? "failed" : status === "pass" ? "passed" : "notChecked";
  const rows = [...rungs];
  for (const li of rows) {
    const number = li.dataset.rung ?? "";
    if (OWN_ROW_RUNGS.includes(number)) continue;
    let outcome = rungOutcome(li);
    let unanchored = false;
    for (const check of checks) {
      if (CHECK_RUNG[check.name] !== number) continue;
      const other = named(check.status);
      if (check.status === "unanchored") unanchored = true;
      // A named pass adds nothing to a rung: over nothing, it compared nothing.
      if (other === "failed") outcome = "failed";
      else if (
        other === "notChecked" &&
        (outcome === "passed" || outcome === "partial")
      )
        outcome = "notChecked";
    }
    if (outcome === undefined) continue;
    const own = (REPORT_PAGE_PACK.entries as Record<string, string>)[
      `overview.name.rung-${number}`
    ];
    add(signatures, outcome, own ?? lowerFirst(rungTitle(li)), unanchored);
  }
  if (extra.otherSide !== undefined)
    add(
      signatures,
      extra.otherSide === "passed" ? "passed" : "notChecked",
      word("name.other-side"),
    );
  for (const check of checks) {
    if (check.name === "Bundle digest") {
      // Counted only where it could not be computed.
      if (check.status === "fail") signatures.failed += 1;
    } else if (CHECK_RUNG[check.name] === undefined)
      add(
        structure,
        named(check.status),
        check.name === "Graph closure"
          ? word("name.closure")
          : lowerFirst(check.name),
        check.status === "unanchored",
      );
  }
  // A listed failure is one already counted only where the rung that makes the same check failed.
  const failedRung = (number: string | undefined): boolean =>
    rows.some(
      (li) => li.dataset.rung === number && rungOutcome(li) === "failed",
    );
  for (const id of extra.pageFailed ?? [])
    if (!failedRung(LISTED_RUNG[id])) signatures.failed += 1;
  return { signatures, structure };
}

/** The two lines' words, a state with no cases left out; a line with no check at all is not drawn. */
export function countLineTexts(
  lines: CountLines,
): { readonly key: keyof CountLines; readonly text: string }[] {
  return (["signatures", "structure"] as const).flatMap((key) => {
    const line = lines[key];
    const parts: string[] = [];
    if (line.failed > 0) parts.push(word("tests.failed", { n: line.failed }));
    if (line.partial.length > 0)
      parts.push(
        word("lines.partial", {
          n: line.partial.length,
          names: line.partial.join(", "),
        }),
      );
    if (line.passed > 0) parts.push(word("tests.passed", { n: line.passed }));
    if (line.notChecked.length > 0)
      parts.push(
        word("lines.not-checked", {
          n: line.notChecked.length,
          names: line.notChecked.join(", "),
        }),
      );
    return parts.length === 0
      ? []
      : [{ key, text: `${word(`lines.${key}`)}: ${parts.join(", ")}` }];
  });
}

/**
 * The same layout over the ladder's section (actionstate#3307). Every count is
 * the number of rows listed or numbered under it: a rung that passed for some
 * records and not for others is listed as partial, not counted as passed or
 * not checked. No value is dropped: each numbered part folds under its own
 * heading, and the re-check line moves up with its Copy button.
 */
export function layoutLadderOverview(
  root: HTMLElement,
  lines?: CountLines,
): void {
  const doc = root.ownerDocument;
  const make = (tag: string, className: string, text?: string): HTMLElement => {
    const node = doc.createElement(tag);
    node.className = className;
    if (text !== undefined) node.textContent = text;
    return node;
  };
  const rows = [...root.querySelectorAll<HTMLElement>("li[data-rung]")];
  if (rows.length === 0) return;
  const states = (li: HTMLElement): string[] =>
    (li.dataset.rungStatus ?? "").split(" ");
  const title = (li: HTMLElement): string =>
    li.querySelector(".td-t")?.firstChild?.textContent ?? "";
  const open = (li: HTMLElement): boolean =>
    states(li).some((s) => s === "NOT_CHECKED" || s === "INCONCLUSIVE");
  // A rung the verifier did not run for every record is not a pass.
  const withheld = (li: HTMLElement): boolean =>
    li.dataset.withheld !== undefined && states(li).includes("PASS");
  const failed = rows.filter((li) => states(li).includes("FAIL"));
  const rest = rows.filter((li) => !states(li).includes("FAIL"));
  const passed = rest.filter(
    (li) => states(li).includes("PASS") && !open(li) && !withheld(li),
  );
  const partial = rest.filter(
    (li) => states(li).includes("PASS") && (open(li) || withheld(li)),
  );
  const unchecked = rest.filter(
    (li) => !states(li).includes("PASS") && open(li),
  );

  const box = make("div", "cv-over");
  box.dataset.overview = "";
  box.dataset.failed = String(failed.length);
  const result = make("div", "cv-over-result");
  const list = (items: readonly HTMLElement[], name: string): HTMLElement => {
    const ul = make("ul", "cv-over-list");
    ul.dataset.list = name;
    for (const li of items) ul.append(make("li", "", title(li)));
    return ul;
  };
  // With no rung failed, what the page's own list names is what failed.
  const ownFailed = root.querySelector('ul[data-checks="failed"]');
  const failedCount = failed.length || (ownFailed?.children.length ?? 0);
  box.dataset.failed = String(failedCount);
  if (failed.length > 0)
    result.append(make("h4", "", word("failed-here")), list(failed, "failed"));
  if (lines !== undefined)
    for (const { key, text } of countLineTexts(lines)) {
      const line = make("p", "cv-over-tests", text);
      line.dataset.countLine = key;
      result.append(line);
    }
  else {
    // A section with no checks of its own to count: its rows, by state.
    const totals = make("div", "cv-over-totals");
    for (const [key, value, label] of [
      ["run", passed.length + partial.length + failedCount, word("run")],
      ["passed", passed.length, word("passed")],
      ["partial", partial.length, word("partial")],
      ["failed", failedCount, word("failed")],
    ] as const) {
      if (key === "partial" && value === 0) continue;
      const part = make("div", "");
      part.dataset.total = key;
      part.append(make("strong", "", String(value)), make("span", "", label));
      totals.append(part);
    }
    result.append(totals);
  }
  // What the page's own lists say failed is above the folds too.
  if (failed.length === 0) lift(result, ownFailed);
  const reading = root.querySelector('ul[data-checks="capsulectl"]');
  if (verifierFailed(reading)) {
    box.dataset.failed = String(failedCount + 1);
    lift(result, reading);
  }
  box.append(result);
  // The page's own list of what it did not check, with its pointer and note.
  const own = root.querySelector('ul[data-checks="not-checked"]');
  // The lines name what was not checked themselves: a second list would count it again.
  const listUnchecked = lines === undefined ? unchecked : [];
  const listPartial = lines === undefined ? partial : [];
  if (listUnchecked.length + listPartial.length > 0 || own !== null) {
    const scope = make("div", "cv-over-scope");
    if (listUnchecked.length > 0)
      scope.append(
        make("h4", "", word("not-checked", { n: listUnchecked.length })),
        list(listUnchecked, "not-checked"),
      );
    if (listPartial.length > 0)
      scope.append(
        make("h4", "", word("in-part", { n: listPartial.length })),
        list(listPartial, "partial"),
      );
    if (own !== null) {
      const after = [own.nextElementSibling];
      while (after.at(-1)?.matches('[data-checks="full-verifier"]') === true)
        after.push(after.at(-1)!.nextElementSibling);
      lift(scope, own);
      scope.append(...after.slice(0, -1).filter((n) => n !== null));
    }
    box.append(scope);
  }
  // The fingerprint and the re-check line move up, so each is shown once; a
  // deal's own block of commands stays.
  const digest = liftDigest(root, "dl.td-foot > dd");
  if (digest !== undefined) {
    // With a countersignature in the file, that row compares the digest.
    const countersigned = rows.some(
      (li) => li.dataset.rung === "11" && rungOutcome(li) !== undefined,
    );
    if (!countersigned)
      digest.append(make("p", "cv-over-note", word("digest-note")));
    box.append(digest);
  }
  const recheck = liftCommand(root);
  if (recheck !== undefined) box.append(recheck);
  // A deal's block of commands stays where it is; the command that checks this
  // file (the downloaded proof's where it names none) is also offered here.
  const block =
    root.querySelector('[data-verify-command="page"]') ??
    root.querySelector('[data-verify-command="download"]');
  if (recheck === undefined && block?.textContent)
    box.append(
      copyTile(doc, word("check-again"), block.textContent, "command"),
    );

  for (const head of [
    ...root.querySelectorAll<HTMLElement>(":scope > h3.td-h"),
  ]) {
    const group = make("details", "cv-over-group");
    const summary = make("summary", "");
    const body: ChildNode[] = [];
    let next = head.nextSibling;
    while (
      next !== null &&
      !(next as Element).matches?.("h3.td-h, [data-closing]")
    ) {
      body.push(next);
      next = next.nextSibling;
    }
    if (holdsToggle(body)) continue;
    head.before(group);
    summary.append(head);
    group.append(summary, ...body);
  }
  root.prepend(box);
}
