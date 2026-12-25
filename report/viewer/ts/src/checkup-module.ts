// SPDX-License-Identifier: Apache-2.0
/**
 * The Checkup as a mode of the contract report (actionstate#3187, ruling D3 on
 * actionstate-muse#397; row 11 of docs/design/one-viewer.md): a presentation
 * module over an `actionstate.checkup/v0` record, the root's disclosed
 * `agent_input`. The contract report's renderer needs a Result, so this module
 * reads its own record and reuses the report's shell: the front cards, the
 * amber callout, rows that open one level, and "How you can trust this
 * report". The words are wording/checkup.en.json.
 *
 * The record's rules are the plugin's page's (actionstate-muse's
 * checkup.js.tmpl): a record with any value this page does not draw is not
 * drawn at all; a part the record leaves out is said to be missing, never
 * zero; a key this page has no word for is summed as "Other", never dropped.
 *
 * The module claims no check of its own: the core's banner, checks and
 * Technical details say what was verified. Counts are drawn only when the
 * bundle verified and the root record's signature checked.
 *
 * Exported, registered by the host (`EvidenceGraph.registerPresentation`), for
 * the owner's own copy only.
 */
import type { VerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import { bundleVerified } from "@action-state-group/agent-action-capsule";
import { amountText } from "./amount-format.generated.js";
import { readerCardSignature } from "./card-signature.js";
import {
  checkpointChecked,
  checkpointNotChecked,
} from "./checkpoint-checked.js";
import { COMPLIANCE_FRAME_VARS } from "./frame-tokens.generated.js";
import type {
  PresentationHost,
  PresentationManifest,
  PresentationModule,
} from "./presentation-registry.js";
import { frontCss } from "./report-front-styles.js";
import { applyDepth } from "./report-front.js";
import { levelCss, levelToggle } from "./report-levels.js";
import { copyTime } from "./report-trust.js";
import PACK from "./wording/checkup.en.json" with { type: "json" };

export const CHECKUP_MODULE_ID = "capsuleviewer.report.checkup/v0";
/** The record's kind, which is also its `spec_version` and the profile the manifest requires. */
export const CHECKUP_KIND = "actionstate.checkup/v0";
export const CHECKUP_WORDING = PACK;

/** The stylesheet `render` inserts: the contract report's frame, scoped to `.ck`. */
export const checkupStyles =
  `
.ck{${COMPLIANCE_FRAME_VARS}
  font:16px/1.5 -apple-system,BlinkMacSystemFont,"Segoe UI",Inter,Helvetica,Arial,sans-serif;color:var(--ink);display:flow-root;max-width:1080px;margin:0 auto;overflow-wrap:break-word}
.ck *{box-sizing:border-box}
.ck h1,.ck h2,.ck h3{font-family:Georgia,"Iowan Old Style",Cambria,serif;color:var(--navy);margin:0}
.ck h1{font-size:26px;line-height:1.3;margin:6px 0 4px}
.ck h3{font-size:15px;margin:12px 0 4px}
.ck p{margin:6px 0}
.ck .eyebrow{display:flex;flex-wrap:wrap;justify-content:space-between;gap:4px 12px;font-size:11px;font-weight:700;letter-spacing:.06em;text-transform:uppercase;color:var(--slate)}
.ck .private{color:var(--bad)}
.ck .asof,.ck .note,.ck .scope{font-size:13px;color:var(--slate)}
.ck .tiles{list-style:none;padding:0;margin:14px 0 0;display:grid;grid-template-columns:repeat(auto-fit,minmax(70px,1fr));gap:8px;text-align:center}
.ck .tiles li{border-radius:10px;padding:10px 4px;font-size:13px;background:var(--aac-lit-sunken,#EEF0F3)}
.ck .tiles strong{display:block;font-size:24px}
.ck .tiles [data-verdict="pass"]{background:var(--ok-l);color:var(--ok)}
.ck .tiles [data-verdict="pause"]{background:var(--gold-l)}
.ck .tiles [data-verdict="deny"]{background:var(--bad-l);color:var(--bad)}
.ck details.lv{border:0;border-top:1px solid var(--line);margin:0;background:transparent}
.ck details.lv > summary{padding:10px 0;font-weight:600}
.ck dl{display:grid;grid-template-columns:1fr auto;gap:4px 12px;margin:8px 0}
.ck dd{margin:0;text-align:right;font-variant-numeric:tabular-nums}
.ck ul{padding-left:18px;margin:8px 0}
.ck .refused h2{color:var(--bad);font-size:19px}
` +
  levelCss("ck") +
  frontCss(".ck");

/**
 * The module's manifest. `style_sha256` pins `checkupStyles` (presentation
 * contract section 5.1); the module test recomputes it.
 */
export const CHECKUP_MANIFEST: PresentationManifest = Object.freeze({
  spec_version: "aac.presentation-manifest/v0",
  id: CHECKUP_MODULE_ID,
  presentation_api: "aac.presentation-api/v0",
  runtime_min: "0.1.0",
  trust_class: "trusted-executable",
  requires: {
    bundle_kind: "evidence-bundle/v2",
    profiles: [`spec_version:${CHECKUP_KIND}`],
  },
  forbids: {
    profiles: ["result_version:evidence-result-v0"],
    extensions: [
      "composed/v1",
      "x-deal-v0",
      "x-history-selection/v0",
      "x-standard-history/v0",
    ],
  },
  audiences: ["keep"],
  formats: ["html"],
  fallback: false,
  priority: 1,
  executable: {
    carrier: "core-runtime",
    style_sha256: [
      "0abd9f67b00245a4c2102d2911b50ef191b292a2ca3e4f1cb4f490735e330a7e",
    ],
  },
}) as PresentationManifest;

const VERDICTS = ["pass", "pause", "deny"] as const;
const RULES = [
  "evaluated",
  "partly_unanswered",
  "not_evaluated",
  "not_configured",
  "unrecorded",
] as const;
const OUTCOMES = [
  "bought",
  "sold",
  "called_off",
  "not_chosen",
  "open",
] as const;
const ANOMALIES = [
  "skipped_check",
  "acted_against_answer",
  "unsealed_approval",
  "differs_from_check",
  "unapproved_disclosure",
  "unapproved_representation",
] as const;

export type Counts = Readonly<Record<string, number>>;

export interface CheckupMoney {
  readonly currency: string;
  readonly spent_out_minor: number;
  readonly refunded_in_minor: number;
  readonly sold_for_minor: number;
  readonly sold_unpriced?: number;
}
export interface CheckupTold {
  readonly class: string;
  readonly recipients: number;
  readonly to_sellers: number;
  readonly to_buyers: number;
  readonly to_others: number;
}
export interface CheckupRuleset {
  readonly ruleset_id: string;
  readonly definition_digest: string;
  readonly checks: number;
}

/** The record, every value of it one this page draws. */
export interface CheckupRecord {
  readonly window: { readonly since: string; readonly until: string };
  readonly source: {
    readonly capsulectl: string;
    readonly deal_plugin: string;
  };
  readonly deals: number;
  readonly sales: number;
  readonly outcomes: Counts;
  readonly money: readonly CheckupMoney[];
  readonly told: readonly CheckupTold[];
  readonly checks?: {
    readonly verdicts: Counts;
    readonly rules: Counts;
    readonly rulesets: readonly CheckupRuleset[];
  };
  readonly anomalies?: Counts;
}

/**
 * `report`: the record. `unverified`: the bundle did not verify, or the root
 * record's signature did not check. `unchecked`: nothing failed, but the
 * checkpoint's signature was not checked. Nothing is drawn from either of the
 * last two.
 */
export type CheckupModel =
  | { readonly state: "report"; readonly record: CheckupRecord }
  | { readonly state: "unverified" | "unchecked" };

type Obj = Record<string, unknown>;
const isObj = (v: unknown): v is Obj =>
  v !== null && typeof v === "object" && !Array.isArray(v);
const has = (o: object, k: string): boolean =>
  Object.prototype.hasOwnProperty.call(o, k);
const isText = (v: unknown): v is string => typeof v === "string" && v !== "";
const isCount = (v: unknown): v is number =>
  typeof v === "number" && Number.isSafeInteger(v) && v >= 0;
/** An RFC 3339 instant on a day the calendar has: Date.parse alone moves 30 February into March. */
const isTime = (v: unknown): v is string => {
  if (!isText(v)) return false;
  const m =
    /^(\d{4})-(\d{2})-(\d{2})T\d{2}:\d{2}:\d{2}(?:\.\d+)?(?:Z|[+-]\d{2}:\d{2})$/u.exec(
      v,
    );
  if (m === null || Number.isNaN(Date.parse(v))) return false;
  const [y, mo, d] = [Number(m[1]), Number(m[2]), Number(m[3])];
  const day = new Date(Date.UTC(y, mo - 1, d));
  return day.getUTCMonth() === mo - 1 && day.getUTCDate() === d;
};
/** A count table with every known key present, zeros included; a key added later is kept. */
const complete = (v: unknown, keys: readonly string[]): v is Counts =>
  isObj(v) && Object.values(v).every(isCount) && keys.every((k) => has(v, k));
const listOf = (v: unknown, item: (x: Obj) => boolean): boolean =>
  Array.isArray(v) && v.every((x) => isObj(x) && item(x));

const isMoney = (m: Obj): boolean =>
  // A currency code, or none: any other text would be printed as one.
  typeof m["currency"] === "string" &&
  /^([A-Za-z]{3})?$/u.test(m["currency"]) &&
  isCount(m["spent_out_minor"]) &&
  isCount(m["refunded_in_minor"]) &&
  isCount(m["sold_for_minor"]) &&
  (m["sold_unpriced"] === undefined || isCount(m["sold_unpriced"]));
// A class is an identifier, and each role counts some of its recipients.
const isTold = (t: Obj): boolean => {
  const recipients = t["recipients"];
  return (
    typeof t["class"] === "string" &&
    /^[a-z]+(_[a-z]+)*$/u.test(t["class"]) &&
    isCount(recipients) &&
    ["to_sellers", "to_buyers", "to_others"].every((k) => {
      const n = t[k];
      return isCount(n) && n <= recipients;
    })
  );
};
const isRuleset = (r: Obj): boolean =>
  isText(r["ruleset_id"]) &&
  isText(r["definition_digest"]) &&
  isCount(r["checks"]);

const sum = (t: Counts): number => Object.values(t).reduce((a, b) => a + b, 0);

/** The record in a disclosed payload, or undefined when this page cannot draw all of it. */
export function readCheckupRecord(r: unknown): CheckupRecord | undefined {
  if (!isObj(r) || r["kind"] !== CHECKUP_KIND) return undefined;
  if (r["spec_version"] !== CHECKUP_KIND) return undefined;
  const window = r["window"];
  if (!isObj(window) || !isTime(window["since"]) || !isTime(window["until"]))
    return undefined;
  const source = r["source"];
  if (
    !isObj(source) ||
    !isText(source["capsulectl"]) ||
    !isText(source["deal_plugin"])
  )
    return undefined;
  if (!isCount(r["deals"]) || !isCount(r["sales"])) return undefined;
  if (!complete(r["outcomes"], OUTCOMES)) return undefined;
  if (!listOf(r["money"], isMoney) || !listOf(r["told"], isTold))
    return undefined;
  const checks = r["checks"];
  if (
    checks !== undefined &&
    (!isObj(checks) ||
      !complete(checks["verdicts"], VERDICTS) ||
      !complete(checks["rules"], RULES) ||
      !listOf(checks["rulesets"], isRuleset))
  )
    return undefined;
  // Each check is counted once under its verdict and once under its rules'
  // answer, and a ruleset counts some of them.
  if (checks !== undefined) {
    const c = checks as unknown as NonNullable<CheckupRecord["checks"]>;
    const n = sum(c.verdicts);
    if (n !== sum(c.rules)) return undefined;
    if (c.rulesets.reduce((a, s) => a + s.checks, 0) > n) return undefined;
  }
  if (r["anomalies"] !== undefined && !complete(r["anomalies"], ANOMALIES))
    return undefined;
  return r as unknown as CheckupRecord;
}

function disclosedRecord(
  context: VerifiedBundleContext,
): CheckupRecord | undefined {
  if (typeof context.root !== "string") return undefined;
  const r = context.resolvedDisclosures.get(context.root)?.["agent_input"];
  return r !== undefined && r.state === "disclosed"
    ? readCheckupRecord(r.payload)
    : undefined;
}

export async function buildCheckupModel(
  context: VerifiedBundleContext,
): Promise<CheckupModel> {
  if (checkpointNotChecked(context)) return { state: "unchecked" };
  if (!checkpointChecked(context) || !bundleVerified(context.verification))
    return { state: "unverified" };
  if ((await readerCardSignature(context)).status !== "PASS")
    return { state: "unverified" };
  const record = disclosedRecord(context);
  if (record === undefined)
    throw new Error(`${CHECKUP_MODULE_ID}: no record this page can draw`);
  return { state: "report", record };
}

const WORDS = PACK.entries as Record<string, string>;
const say = (
  key: string,
  values: Record<string, string | number> = {},
): string => {
  const t = WORDS[key];
  if (t === undefined) throw new Error(`checkup: no word for ${key}`);
  return t.replace(/\{(\w+)\}/gu, (whole, name: string) =>
    has(values, name) ? String(values[name]) : whole,
  );
};
const plural = (
  key: string,
  n: number,
  values: Record<string, string | number> = {},
): string => say(`${key}.${n === 1 ? "one" : "other"}`, { n, ...values });

/** The keys this page has no word for, summed: shown as "Other", never dropped. */
const others = (t: Counts, known: readonly string[]): number =>
  Object.entries(t)
    .filter(([k]) => !known.includes(k))
    .reduce((a, [, n]) => a + n, 0);

/**
 * An amount in minor units as capsulectl writes them: hundredths for every
 * currency but JPY, which has none, and BTC, which counts millisatoshi. The
 * words are the viewer's one amount rule (#844).
 */
const money = (currency: string, minor: number): string => {
  const code = currency.toUpperCase();
  return amountText(
    String(minor),
    code,
    code === "BTC" ? 11 : code === "JPY" ? 0 : 2,
  );
};
/** The owner's copy: the reader's own zone, named (ruling D1). */
const when = (iso: string): string => copyTime(new Date(iso), "private");

const STYLE_ID = "checkup-css";

/** Draw a view model into the host's regions. Every value goes in as text, never as HTML. */
export function renderCheckupModel(
  model: CheckupModel,
  host: Pick<PresentationHost, "L0" | "L1" | "L2"> & {
    readonly depth?: PresentationHost["depth"];
  },
): void {
  const doc = host.L0.ownerDocument;
  if (doc.head !== null && doc.getElementById(STYLE_ID) === null) {
    const style = doc.createElement("style");
    style.id = STYLE_ID;
    style.textContent = checkupStyles;
    doc.head.appendChild(style);
  }
  const el = (tag: string, className = "", content?: string): HTMLElement => {
    const node = doc.createElement(tag);
    if (className !== "") node.className = className;
    if (content !== undefined) node.textContent = content;
    return node;
  };
  const wrap = (level: "L0" | "L1" | "L2"): HTMLElement => {
    const w = el("div", "ck");
    w.dataset["page"] = "checkup";
    w.dataset["level"] = level;
    return w;
  };
  host.L0.setAttribute("data-checkup-module", CHECKUP_MODULE_ID);
  const top = wrap("L0");
  host.L0.append(top);
  if (model.state !== "report") {
    top.dataset["checkupState"] = model.state;
    const refused = el("section", "front-card refused");
    refused.append(
      el("h2", "", say("unverified.heading")),
      el("p", "", say(`${model.state}.text`)),
    );
    top.append(refused);
    return;
  }
  const r = model.record;
  const c = r.checks;
  const period = { since: when(r.window.since), until: when(r.window.until) };

  const head = el("header", "front-card");
  const eyebrow = el("p", "eyebrow");
  eyebrow.append(
    el("span", "", say("header.kind")),
    el("span", "private", say("header.private")),
  );
  head.append(eyebrow, el("p", "asof", say("header.window", period)));
  const total = c === undefined ? 0 : sum(c.verdicts);
  head.append(
    el(
      "h1",
      "",
      c === undefined
        ? say("checks.unavailable")
        : total === 0
          ? say("checks.none")
          : plural("checks.heading", total),
    ),
  );
  const verdictRows =
    c === undefined
      ? []
      : [
          ...VERDICTS.map((v) => [v, `tile.${v}`, c.verdicts[v]!] as const),
          ...(others(c.verdicts, VERDICTS) > 0
            ? [["other", "tile.other", others(c.verdicts, VERDICTS)] as const]
            : []),
        ];
  if (c !== undefined && total > 0) {
    const tiles = el("ul", "tiles");
    for (const [verdict, key, n] of verdictRows) {
      const li = el("li");
      li.dataset["verdict"] = verdict;
      li.append(el("strong", "", String(n)), doc.createTextNode(say(key)));
      tiles.append(li);
    }
    head.append(tiles);
    const unanswered =
      c.rules["not_evaluated"]! +
      c.rules["not_configured"]! +
      c.rules["unrecorded"]!;
    if (unanswered > 0)
      head.append(el("p", "note", plural("rules.no_answer", unanswered)));
    const partly = c.rules["partly_unanswered"]!;
    if (partly > 0)
      head.append(el("p", "note", plural("rules.partly", partly)));
  }
  // One money line: the first currency with money paid out, else the first
  // with a sale price, in capsulectl's own order.
  const coded = r.money.filter((m) => m.currency !== "");
  const paid = coded.filter((m) => m.spent_out_minor > 0);
  const sold = coded.filter((m) => m.sold_for_minor > 0);
  const [list, key, field] =
    paid.length > 0
      ? ([paid, "money.line", "spent_out_minor"] as const)
      : ([sold, "money.sold_line", "sold_for_minor"] as const);
  if (list.length > 0) {
    let line = say(key, {
      amount: money(list[0]!.currency, list[0]![field]),
    });
    if (list.length > 1)
      line += ` ${plural("money.more", list.length - 1, { k: list.length - 1 })}`;
    head.append(el("p", "money", line));
  }
  top.append(head);

  // The one amber callout: differences on record.
  const differences = r.anomalies === undefined ? 0 : sum(r.anomalies);
  if (differences > 0) {
    const callout = el("section", "findings");
    callout.append(el("p", "", plural("happened.line", differences)));
    top.append(callout);
  }

  const body = wrap("L1");
  host.L1.append(body);
  const card = el("section", "front-card rows");
  body.append(card);
  const row = (
    name: string,
    summary: string,
    build: (into: HTMLElement) => void,
    into: HTMLElement,
  ): void => {
    const toggle = levelToggle(
      1,
      summary,
      () => {
        const content = el("div");
        build(content);
        return content;
      },
      { eager: true },
    );
    toggle.dataset["checkup"] = name;
    into.append(toggle);
  };
  const pairs = (
    into: HTMLElement,
    rows: readonly (readonly [string, string | number])[],
  ): void => {
    const dl = el("dl");
    for (const [label, value] of rows)
      dl.append(el("dt", "", label), el("dd", "", String(value)));
    into.append(dl);
  };
  const items = (into: HTMLElement, lines: readonly string[]): void => {
    const ul = el("ul");
    for (const line of lines) ul.append(el("li", "", line));
    into.append(ul);
  };

  row(
    "checks",
    say("panel.checks"),
    (into) => {
      if (c === undefined) {
        into.append(el("p", "", say("checks.unavailable")));
        return;
      }
      into.append(el("h3", "", plural("checks.heading", total)));
      pairs(
        into,
        verdictRows.map(([, k, n]) => [say(k), n] as const),
      );
      const other = others(c.rules, RULES);
      pairs(into, [
        ...RULES.map((k) => [say(`rules.${k}`), c.rules[k]!] as const),
        ...(other > 0 ? [[say("rules.other"), other] as const] : []),
      ]);
    },
    card,
  );
  row(
    "deals",
    say("panel.deals"),
    (into) => {
      into.append(
        el("p", "", plural("deals.line", r.deals)),
        el("p", "", plural("sales.line", r.sales)),
      );
      const other = others(r.outcomes, OUTCOMES);
      pairs(into, [
        ...OUTCOMES.map((k) => [say(`outcome.${k}`), r.outcomes[k]!] as const),
        ...(other > 0 ? [[say("outcome.other"), other] as const] : []),
      ]);
    },
    card,
  );
  row(
    "money",
    say("panel.money"),
    (into) => {
      for (const m of r.money) {
        const block = el("section");
        block.dataset["currency"] = m.currency;
        if (m.currency !== "") block.append(el("h3", "", m.currency));
        pairs(block, [
          [say("money.paid"), money(m.currency, m.spent_out_minor)],
          [say("money.refunded"), money(m.currency, m.refunded_in_minor)],
          [say("money.sold_for"), money(m.currency, m.sold_for_minor)],
          ...(m.sold_unpriced === undefined
            ? []
            : [[say("money.unpriced"), m.sold_unpriced] as const]),
        ]);
        into.append(block);
      }
    },
    card,
  );
  row(
    "happened",
    say("panel.happened"),
    (into) => {
      const a = r.anomalies;
      if (a === undefined)
        into.append(el("p", "", say("happened.unavailable")));
      else if (differences === 0) into.append(el("p", "", say("anomaly.none")));
      else {
        const other = others(a, ANOMALIES);
        pairs(into, [
          ...ANOMALIES.filter((k) => a[k]! > 0).map(
            (k) => [say(`anomaly.${k}`), a[k]!] as const,
          ),
          ...(other > 0 ? [[say("anomaly.other"), other] as const] : []),
        ]);
      }
    },
    card,
  );
  row(
    "told",
    say("panel.told"),
    (into) => {
      // Only the classes told to someone are drawn.
      const some = r.told.filter((t) => t.recipients > 0);
      if (some.length === 0) into.append(el("p", "", say("told.none")));
      else
        items(
          into,
          some.map((t) =>
            say("told.line", {
              class: has(WORDS, `class.${t.class}`)
                ? say(`class.${t.class}`)
                : t.class,
              recipients: t.recipients,
              sellers: t.to_sellers,
              buyers: t.to_buyers,
              others: t.to_others,
            }),
          ),
        );
    },
    card,
  );

  const trust = el("section", "trust front-card");
  trust.dataset["section"] = "trust";
  trust.append(el("h2", "", say("trust.heading")));
  row(
    "source",
    say("panel.source"),
    (into) => {
      into.append(
        el("p", "", say("source.window", period)),
        el(
          "p",
          "",
          say("source.made", {
            deal_plugin: r.source.deal_plugin,
            capsulectl: r.source.capsulectl,
          }),
        ),
        el("p", "", say("source.note")),
      );
    },
    trust,
  );
  if (c !== undefined && c.rulesets.length > 0)
    row(
      "rulesets",
      say("panel.rulesets"),
      (into) =>
        items(
          into,
          c.rulesets.map((s) =>
            say("ruleset.line", {
              ruleset: s.ruleset_id,
              digest: s.definition_digest.slice(0, 12),
              n: s.checks,
            }),
          ),
        ),
      trust,
    );
  row(
    "notAssessed",
    say("panel.not_assessed"),
    (into) => into.append(el("p", "", say("not_assessed"))),
    trust,
  );
  body.append(trust);

  const foot = wrap("L2");
  foot.append(el("p", "scope", say("scope.line")));
  host.L2.append(foot);
  applyDepth({
    L0: top,
    L1: body,
    L2: foot,
    depth: host.depth ?? "L0",
  });
}

/** The Checkup as a presentation module over an `actionstate.checkup/v0` record. */
export const checkupModule: PresentationModule<CheckupModel> = Object.freeze({
  manifest: CHECKUP_MANIFEST,
  canRender(context: VerifiedBundleContext): boolean {
    return disclosedRecord(context) !== undefined;
  },
  buildModel: buildCheckupModel,
  render(model: CheckupModel, host: PresentationHost): void {
    renderCheckupModel(model, host);
  },
});
