// SPDX-License-Identifier: Apache-2.0
/**
 * The sent-History page as a presentation module over the
 * `x-history-selection/v0` bundle (row 8 of docs/design/one-viewer.md
 * section 3, capsule-viewer#524): the page a holder sends to a person who is
 * deciding whether to deal with them, one row per receipt the holder picked.
 * It reads the bundle itself, through the presentation contract; the module
 * id and its words are this repository's, and the reader rule is the one the
 * plugin's page has had (the pick the holder sealed is the root record's
 * disclosed `agent_input`; each picked deal is carried, with the digest the
 * pick sealed, as an `evidence-bundle/v2` copy that discloses no payload; no
 * deal is carried that the pick does not name).
 *
 * The module claims no check of its own. That reading rule decides whether
 * rows are drawn at all: a file that fails it, or whose bundle did not verify,
 * draws only the refusal. The verification section, the checks and the
 * re-check command ("For checkers") are the core runtime's, so the page
 * words none of them (section 2.2). A step status is the holder's side's
 * record and never reads as a completed sale.
 *
 * Exported, registered by the host (`EvidenceGraph.registerPresentation`).
 * Its manifest forbids `x-standard-history/v0`'s module's extension and that
 * module's forbids this one's, so both can sit in one registry.
 */
import type { VerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import {
  bundleVerified,
  jcs,
  jsonDigest,
} from "@action-state-group/agent-action-capsule";
import { readerCardSignature } from "./card-signature.js";
import {
  checkpointChecked,
  checkpointNotChecked,
} from "./checkpoint-checked.js";
import type { Sourced } from "./history-view-module.js";
import type {
  PresentationHost,
  PresentationManifest,
  PresentationModule,
} from "./presentation-registry.js";
import PACK from "./wording/history-selection.en.json" with { type: "json" };

export const HISTORY_SELECTION_MODULE_ID = "capsuleviewer.history-selection/v0";
export const HISTORY_SELECTION_EXTENSION = "x-history-selection/v0";
export const HISTORY_SELECTION_WORDING = PACK;

/** The stylesheet `render` inserts, scoped to the module's own `data-hs` attributes. */
export const historySelectionStyles = `/* The History (actionstate-muse#207, on the #203 report design): header, hero, rows, the
   callout, the seal. One column under 900px, two above. Scoped to the module's own data
   attributes, so it never restyles the core's banner or checks. */
[data-hs="page"]{--h-ink:#1f2733;--h-mut:#6b7482;--h-line:#e3ded3;--h-card:#fff;--h-ok:#1f8a5b;color:var(--h-ink);font:15px/1.45 -apple-system,BlinkMacSystemFont,"Segoe UI",Roboto,sans-serif;max-width:1000px;overflow-wrap:anywhere}
[data-hs="page"]>section{background:var(--h-card);border:1px solid var(--h-line);border-radius:14px;padding:16px;margin:12px 0;break-inside:avoid}
[data-hs="page"] h3{font-size:12px;text-transform:uppercase;letter-spacing:.8px;color:var(--h-mut);margin:0 0 10px}
[data-hs="header"]{display:flex;flex-wrap:wrap;justify-content:space-between;align-items:flex-start;gap:6px;margin:4px 0 10px}
[data-hs="header"] p{margin:0}
[data-hs="kind"]{font-size:11px;font-weight:800;letter-spacing:.8px;color:var(--h-mut);text-transform:uppercase}
[data-hs="by"]{font-weight:700}
[data-hs="line"],[data-hs="for"]{font-size:13px;color:var(--h-mut)}
[data-hs="shared"]{font-size:11px;font-weight:700;letter-spacing:.4px;padding:3px 8px;border-radius:999px;background:#e6efff;color:#2459b8}
[data-hs="hero"] p{margin:0}
[data-hs="count"]{font-size:40px;font-weight:800;line-height:1.05}
[data-hs="label"]{font-size:17px;font-weight:650;margin-top:6px!important}
[data-hs="scope"]{color:var(--h-mut);font-size:13px}
[data-hs="chips"]{display:flex;gap:6px;flex-wrap:wrap;margin:10px 0 0}
[data-hs="chips"] span{font-size:12px;background:#f1efe9;border-radius:8px;padding:4px 8px}
[data-hs="rows"]{list-style:none;margin:0;padding:0}
[data-hs="row"]{padding:8px 0;border-top:1px solid var(--h-line)}
[data-hs="row"]:first-child{border-top:0}
[data-hs="later"]{color:var(--h-mut);font-size:13px}
[data-hs="callout"]{border-left:4px solid #2f6fdf!important}
[data-hs="callout"] p{margin:4px 0}
[data-hs="seal"]{display:flex;gap:14px;align-items:center;flex-wrap:wrap}
[data-hs="stamp"]{flex:none;width:104px;height:104px;border:3px solid #4a5a75;border-radius:50%;display:flex;flex-direction:column;align-items:center;justify-content:center;text-align:center;color:#4a5a75;transform:rotate(-8deg);font-size:12px;font-weight:800;letter-spacing:.4px}
[data-hs="sealWords"] p{margin:0 0 6px}
[data-hs="note"]{font-size:13px;color:var(--h-mut)}
details[data-hs="proof"]{display:inline;border:0;padding:0}
details[data-hs="proof"] summary{display:inline;list-style:none;cursor:pointer;font-size:11px;color:var(--h-mut);border:1px solid var(--h-line);border-radius:6px;padding:0 5px;margin-left:4px;font-weight:400}
details[data-hs="proof"] summary::-webkit-details-marker{display:none}
details[data-hs="proof"] code{display:block;margin-top:4px;font:11px/1.4 ui-monospace,Menlo,monospace;color:#4a5a75;background:#f3f5f9;border-radius:6px;padding:5px 7px;white-space:normal;overflow-wrap:anywhere;font-weight:400}
[data-hs="refused"] h2{color:#a3341a;font-size:17px;margin:0 0 6px}
@media (min-width:900px){[data-hs="page"]{column-count:2;column-gap:20px}[data-hs="header"]{column-span:all}[data-hs="page"]>section{margin-top:0}}
@media print{[data-hs="page"]{column-count:1}details[data-hs="proof"] code{display:none}}
@media (prefers-color-scheme:dark){[data-hs="page"]{--h-ink:#e7e9ee;--h-mut:#a0a7b3;--h-line:#38383d;--h-card:#1d1d21}[data-hs="chips"] span{background:#26262b}details[data-hs="proof"] code{background:#26262b;color:#c4cbe0}}
`;

const DEAL_ID = /^deal-[0-9a-f]{16}$/u;
const HEX64 = /^[0-9a-f]{64}$/u;
const BLOCK = `/extensions/${HISTORY_SELECTION_EXTENSION.replace(/~/gu, "~0").replace(/\//gu, "~1")}`;
const MONTHS = [
  "Jan",
  "Feb",
  "Mar",
  "Apr",
  "May",
  "Jun",
  "Jul",
  "Aug",
  "Sep",
  "Oct",
  "Nov",
  "Dec",
];

/**
 * The module's manifest. `style_sha256` pins `historySelectionStyles` as a
 * module's stylesheets are (contract section 5.1); a page that registers the
 * module adds the pin to its `style-src`. The module test recomputes it.
 */
export const HISTORY_SELECTION_MANIFEST: PresentationManifest = Object.freeze({
  spec_version: "aac.presentation-manifest/v0",
  id: HISTORY_SELECTION_MODULE_ID,
  presentation_api: "aac.presentation-api/v0",
  runtime_min: "0.1.0",
  trust_class: "trusted-executable",
  requires: {
    bundle_kind: "evidence-bundle/v2",
    extensions: { required: [HISTORY_SELECTION_EXTENSION] },
  },
  forbids: {
    profiles: [
      "spec_version:report/v1",
      "spec_version:evaluation-summary/v1",
      "result_version:evidence-result-v0",
    ],
    extensions: ["composed/v1", "x-deal-v0", "x-standard-history/v0"],
  },
  audiences: ["*"],
  formats: ["html"],
  fallback: false,
  priority: 1,
  executable: {
    carrier: "core-runtime",
    style_sha256: [
      "368715139a6c08017d9ed53b77a03f2dbc417c003c4c29d8bc7e6f3043505f5b",
    ],
  },
}) as PresentationManifest;

export interface SelectionRow {
  /** The digest the holder's pick sealed for this deal's copy. */
  readonly deal_digest: Sourced<string>;
  /** The earliest record time in the copy, when it has one. */
  readonly at?: Sourced<string>;
  /** The copy has records at all. */
  readonly recorded: boolean;
  /** A record of the copy says a step failed. */
  readonly failed: boolean;
  /** The pick says steps came after the checkpoint. */
  readonly later: boolean;
  /**
   * A record of the copy carries a payment leg, whose amount and payment
   * reference travel with its signed Capsule (evidencebook#2569). Absent
   * for a copy that carries none.
   */
  readonly paid?: true;
}

/**
 * `pick`: the rows. `refused`: the file does not match what the holder
 * picked. `unverified`: the bundle did not verify, or the root record's
 * signature did not check in this browser. `unchecked`: nothing failed, but
 * the checkpoint's signature was not checked (capsule-viewer#1398). Nothing is
 * drawn from either of the last two: the rows and the "sealed" lines are
 * claims the core's checks must stand behind.
 */
export type SelectionState = "pick" | "refused" | "unverified" | "unchecked";

/** Plain JSON, derived and never sealed (it changes with the viewer); the page draws only from it. */
export interface HistorySelectionModel {
  readonly state: SelectionState;
  readonly recipient?: Sourced<string>;
  readonly rows?: readonly SelectionRow[];
}

type Obj = Record<string, unknown>;
const isObj = (v: unknown): v is Obj =>
  v !== null && typeof v === "object" && !Array.isArray(v);
const has = (o: unknown, k: string): boolean =>
  isObj(o) && Object.prototype.hasOwnProperty.call(o, k);
const isCount = (v: unknown): v is number =>
  typeof v === "number" && Number.isSafeInteger(v) && v >= 0;
const pointer = (k: string): string =>
  k.replace(/~/gu, "~0").replace(/\//gu, "~1");
const text = (v: unknown): string => new TextDecoder().decode(jcs(v));
const timeOf = (r: unknown): string | undefined =>
  isObj(r) &&
  typeof r["timestamp"] === "string" &&
  !Number.isNaN(Date.parse(r["timestamp"]))
    ? r["timestamp"]
    : undefined;

/** A copy withholds every payload: a disclosure with content means it is not the History copy. */
const payloadDisclosed = (copy: Obj): boolean => {
  const d = isObj(copy["disclosures"]) ? copy["disclosures"] : {};
  return Object.values(d).some((v) => isObj(v) && Object.keys(v).length > 0);
};

function sealedPick(context: VerifiedBundleContext): unknown {
  if (typeof context.root !== "string") return undefined;
  const r = context.resolvedDisclosures.get(context.root)?.["agent_input"];
  return r !== undefined && r.state === "disclosed" ? r.payload : undefined;
}

/**
 * The view model of a context, or the refusal. Rows come only from the deals
 * the sealed pick names, in date order. A digest this browser cannot compute
 * refuses; it never passes.
 */
export async function buildHistorySelectionModel(
  context: VerifiedBundleContext,
): Promise<HistorySelectionModel> {
  if (checkpointNotChecked(context)) return { state: "unchecked" };
  if (!checkpointChecked(context) || !bundleVerified(context.verification))
    return { state: "unverified" };
  // "Sealed" says the pick was signed when it was made: the root record's
  // signature must have checked (strict verification, which needs Ed25519 in
  // this browser), not only its content digests.
  if ((await readerCardSignature(context)).status !== "PASS")
    return { state: "unverified" };
  const refused: HistorySelectionModel = { state: "refused" };
  try {
    const ext = (context.bundle as Obj)["extensions"];
    const block = has(ext, HISTORY_SELECTION_EXTENSION)
      ? (ext as Obj)[HISTORY_SELECTION_EXTENSION]
      : undefined;
    const sealed = sealedPick(context);
    if (
      !isObj(block) ||
      !isObj(sealed) ||
      sealed["type"] !== "history_selection" ||
      sealed["profile"] !== HISTORY_SELECTION_EXTENSION ||
      block["selection_record"] !== context.root ||
      sealed["audience"] !== "history" ||
      !Array.isArray(sealed["selection"]) ||
      sealed["selection"].length === 0 ||
      text(block["selection"]) !== text(sealed["selection"])
    )
      return refused;
    const carried = isObj(block["deals"]) ? block["deals"] : {};
    const seen = new Set<string>();
    const rows: SelectionRow[] = [];
    for (const [i, entry] of (sealed["selection"] as unknown[]).entries()) {
      if (
        !isObj(entry) ||
        !DEAL_ID.test(String(entry["deal_id"])) ||
        !HEX64.test(String(entry["bundle_digest"])) ||
        !isCount(entry["steps_after_checkpoint"]) ||
        seen.has(entry["deal_id"] as string)
      )
        return refused;
      const id = entry["deal_id"] as string;
      seen.add(id);
      const copy = (carried as Obj)[id];
      if (
        !isObj(copy) ||
        copy["bundle_kind"] !== "evidence-bundle/v2" ||
        copy["bundle_version"] !== "2" ||
        (await jsonDigest(copy)) !== entry["bundle_digest"] ||
        payloadDisclosed(copy)
      )
        return refused;
      const records = Array.isArray(copy["records"])
        ? (copy["records"] as unknown[]).filter(isObj)
        : [];
      const times = records
        .map(timeOf)
        .filter((t): t is string => t !== undefined)
        .sort((a, b) => Date.parse(a) - Date.parse(b));
      const at = times[0];
      rows.push({
        deal_digest: {
          value: entry["bundle_digest"] as string,
          src: {
            record: context.root as string,
            path: `/agent_input/selection/${i}/bundle_digest`,
          },
        },
        ...(at === undefined
          ? {}
          : {
              at: {
                value: at,
                src: { bundle: `${BLOCK}/deals/${pointer(id)}/records` },
              },
            }),
        recorded: records.length > 0,
        failed: records.some(
          (r) => isObj(r["effect"]) && r["effect"]["status"] === "failed",
        ),
        later: (entry["steps_after_checkpoint"] as number) > 0,
        ...(records.some((r) => paymentLeg(r["settlement"]))
          ? { paid: true }
          : {}),
      });
    }
    if (Object.keys(carried).some((d) => !seen.has(d))) return refused;
    // By instant, not by text: record times carry offsets and any precision.
    rows.sort((a, b) =>
      a.at === undefined
        ? b.at === undefined
          ? 0
          : 1
        : b.at === undefined
          ? -1
          : Date.parse(a.at.value) - Date.parse(b.at.value),
    );
    const recipient =
      typeof sealed["recipient"] === "string" ? sealed["recipient"].trim() : "";
    return {
      state: "pick",
      rows,
      ...(recipient === ""
        ? {}
        : {
            recipient: {
              value: recipient,
              src: {
                record: context.root as string,
                path: "/agent_input/recipient",
              },
            },
          }),
    };
  } catch {
    return refused;
  }
}

/** The view model as the JSON a page writer saves beside the page (PRD_PRESENTATION section 3, H3). */
export function historySelectionModelJson(
  model: HistorySelectionModel,
): string {
  return `${JSON.stringify(model, null, 2)}\n`;
}

const WORDS = PACK.entries as Record<string, string>;
const say = (key: string, values: Record<string, string | number> = {}) => {
  const t = WORDS[key];
  if (t === undefined) throw new Error(`history-selection: no word for ${key}`);
  return t.replace(/\{(\w+)\}/gu, (whole, name: string) =>
    Object.prototype.hasOwnProperty.call(values, name)
      ? String(values[name])
      : whole,
  );
};
const plural = (key: string, n: number, values = {}) =>
  say(`${key}.${n === 1 ? "one" : "other"}`, { n, ...values });

// UTC throughout, so the header's period and each row's date agree.
const parts = (iso: string) => {
  const d = new Date(iso);
  return {
    month: MONTHS[d.getUTCMonth()]!,
    day: d.getUTCDate(),
    year: d.getUTCFullYear(),
  };
};
const periodText = (rows: readonly SelectionRow[]): string => {
  const times = rows
    .map((r) => r.at?.value)
    .filter((t): t is string => t !== undefined)
    .sort((a, b) => Date.parse(a) - Date.parse(b));
  if (times.length === 0) return "";
  const a = parts(times[0]!);
  const b = parts(times[times.length - 1]!);
  if (a.year !== b.year) return `${a.month} ${a.year}–${b.month} ${b.year}`;
  return `${a.month === b.month ? "" : `${a.month}–`}${b.month} ${b.year}`;
};

const STYLE_ID = "history-selection-css";

/** Draw a view model into the host's L0 region. Every value goes in as text, never as HTML. */
/**
 * A settlement leg that carries an amount or a payment reference: a payment
 * leg or the buyer's terms, never a delivered leg (evidencebook#2569).
 */
function paymentLeg(leg: unknown): boolean {
  return isObj(leg) && ("amount" in leg || "payment_ref" in leg);
}

export function renderHistorySelectionModel(
  model: HistorySelectionModel,
  host: Pick<PresentationHost, "L0">,
): void {
  const doc = host.L0.ownerDocument;
  if (doc.head !== null && doc.getElementById(STYLE_ID) === null) {
    const style = doc.createElement("style");
    style.id = STYLE_ID;
    style.textContent = historySelectionStyles;
    doc.head.appendChild(style);
  }
  const el = (tag: string, content?: string, name?: string): HTMLElement => {
    const node = doc.createElement(tag);
    if (content !== undefined) node.textContent = content;
    if (name !== undefined) node.dataset["hs"] = name;
    return node;
  };
  const page = el("div", undefined, "page");
  page.dataset["historySelectionState"] = model.state;
  host.L0.setAttribute(
    "data-history-selection-module",
    HISTORY_SELECTION_MODULE_ID,
  );
  if (model.state !== "pick") {
    const refused = el("section", undefined, "refused");
    const mismatch = model.state === "refused";
    refused.append(
      el("h2", say(mismatch ? "refused.heading" : "unverified.heading")),
      el("p", say(`${model.state}.text`)),
    );
    page.append(refused);
    host.L0.append(page);
    return;
  }
  const rows = model.rows ?? [];
  const n = rows.length;
  const header = el("header", undefined, "header");
  const lead = el("div");
  lead.append(
    el("p", say("header.kind"), "kind"),
    el("p", say("header.by"), "by"),
    el("p", plural("header.line", n, { period: periodText(rows) }), "line"),
  );
  if (model.recipient !== undefined)
    lead.append(
      el("p", say("header.for", { recipient: model.recipient.value }), "for"),
    );
  header.append(lead, el("p", say("header.shared"), "shared"));
  page.append(header);

  // A paid deal's copy carries each payment's amount and payment reference,
  // so the page says so where it would say there are no prices
  // (evidencebook#2569).
  const paid = rows.some((r) => r.paid === true);
  const hero = el("section", undefined, "hero");
  hero.append(
    el("p", String(n), "count"),
    el("p", plural("hero.label", n), "label"),
    el("p", say(paid ? "hero.scope.paid" : "hero.scope"), "scope"),
  );
  const chips = el("div", undefined, "chips");
  const recorded = rows.filter((r) => r.recorded).length;
  const failed = rows.filter((r) => r.failed).length;
  chips.append(el("span", plural("chip.steps", recorded)));
  if (failed > 0) chips.append(el("span", plural("chip.failed", failed)));
  chips.append(el("span", say("chip.deliveries")));
  hero.append(chips);
  page.append(hero);

  const deals = el("section", undefined, "deals");
  deals.append(el("h3", say("panel.deals")));
  const list = el("ul", undefined, "rows");
  for (const r of rows) {
    const li = el("li", undefined, "row");
    const day =
      r.at === undefined
        ? say("row.date.unknown")
        : say("row.date", {
            date: `${parts(r.at.value).month} ${parts(r.at.value).day}`,
          });
    li.append(
      el("b", day, "date"),
      doc.createTextNode(" · "),
      el(
        "span",
        r.recorded ? (r.failed ? say("row.failed") : say("row.steps")) : "",
        "steps",
      ),
    );
    if (r.later) li.append(el("span", ` · ${say("row.later")}`, "later"));
    const proof = el("details", undefined, "proof");
    proof.append(
      el("summary", say("proof.chip")),
      el("code", say("proof.line", { id: r.deal_digest.value.slice(0, 12) })),
    );
    li.append(proof);
    list.append(li);
  }
  deals.append(list);
  page.append(deals);

  const callout = el("section", undefined, "callout");
  callout.append(
    el("h3", say("callout.heading")),
    el("p", plural("callout.pick", n)),
    el("p", say("callout.steps")),
    el("p", say(paid ? "callout.withheld.paid" : "callout.withheld")),
    el("p", say("callout.rating")),
  );
  page.append(callout);

  const seal = el("section", undefined, "seal");
  const stamp = el("div", undefined, "stamp");
  stamp.append(el("span", say("seal.stamp")));
  const words = el("div", undefined, "sealWords");
  words.append(
    el("h3", say("seal.heading")),
    el("p", say("seal.gloss"), "gloss"),
    el("p", plural("seal.text", n)),
    el("p", say("seal.sub"), "note"),
  );
  seal.append(stamp, words);
  page.append(seal);
  host.L0.append(page);
}

/** The sent-History page as a presentation module over the `x-history-selection/v0` bundle. */
export const historySelectionModule: PresentationModule<HistorySelectionModel> =
  Object.freeze({
    manifest: HISTORY_SELECTION_MANIFEST,
    canRender(context: VerifiedBundleContext): boolean {
      const ext = (context.bundle as Obj)["extensions"];
      return has(ext, HISTORY_SELECTION_EXTENSION);
    },
    buildModel: buildHistorySelectionModel,
    render(model: HistorySelectionModel, host: PresentationHost): void {
      renderHistorySelectionModel(model, host);
    },
  });
