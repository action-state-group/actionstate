// Shared by the receipt module-slot tests: the scripts as the Go receipt
// package ships them (go/receipt, the one receipt renderer, capsule-viewer#383),
// run in a fresh jsdom window each, and the frozen golden (receiptGolden) the
// scripts are held to.
import { createHash } from "node:crypto";
import { readFileSync } from "node:fs";
import { gunzipSync } from "node:zlib";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";
import { JSDOM } from "jsdom";
import { standInContext } from "./aacContext.js";

export const ROOT = resolve(dirname(fileURLToPath(import.meta.url)), "..");
export const KINDS = ["unilateral", "seller", "bilateral"];
export const RECEIPTS = join(ROOT, "tests", "testdata", "receipt");
export const PY = process.env.PYTHON || "python3";
export const PY_ENV = { ...process.env, PYTHONPATH: join(ROOT, "src") };
// RECEIPT_SCRIPT_DIR runs the tests against other bytes (a mutant, to show
// the parity test red); unset, the shipped scripts.
export const RECEIPT_DIR = join(ROOT, "go", "receipt");
const SCRIPTS = process.env.RECEIPT_SCRIPT_DIR || RECEIPT_DIR;

export const scriptBytes = (kind) => readFileSync(join(SCRIPTS, `receipt_${kind}.js`));
export const manifestOf = (kind) => JSON.parse(readFileSync(join(RECEIPT_DIR, `manifest-${kind}.json`), "utf8"));
// The Python twin is frozen at 0.25.0, except that its wording pack carries the
// same id as go/receipt's, capsuleviewer.receipt.wording.en/v1 (evidencebook#956,
// #439: a person's page does not run on a pack named "example"). The scripts
// carry go/receipt's pack, which only adds keys (packAddsOnly holds that), so
// the two packs differ in digest. A page names its pack's sha256, so the
// oracle's pages are read with the current pack's sha256 in place of the
// frozen one, and a value the twin drew unworded (a `data-unworded` span) is
// read with the word the current pack added for it (withAddedWords); every
// other byte is still compared.
const packBytes = (dir) => readFileSync(join(dir, "wording-en.json"));
const FROZEN_PACK = packBytes(join(ROOT, "src", "capsule_viewer", "receipt_slot"));
const CURRENT_PACK = packBytes(RECEIPT_DIR);
const sha = (b) => createHash("sha256").update(b).digest("hex");
export const FROZEN_PACK_SHA256 = sha(FROZEN_PACK);
export const CURRENT_PACK_SHA256 = sha(CURRENT_PACK);
// The one change the current pack makes to a frozen word: it drops the "⚠️ " the frozen pack opened these three
// with (capsule-viewer#959, u712: no emoji, words alone). The oracle's pages are read with the current word in place
// of the frozen one, so the rest of each line is still compared.
const EMOJI = "\u26a0\ufe0f ";
export const EMOJI_DROPPED = ["asked.mismatch", "statement.mismatch", "seller.asked.mismatch"];
const FROZEN_ENTRIES = JSON.parse(FROZEN_PACK.toString("utf8")).entries;
// The keys whose words the current pack rewrote after the twin froze (capsule-viewer#1276: the offer's pack digest
// was called "the terms pack"). The oracle's pages are read with the current word in place of the frozen one.
export const REWORDED = ["deal.pack_digest", "deal.local", "deal.col.window_end"];
const CURRENT_ENTRIES = JSON.parse(CURRENT_PACK.toString("utf8")).entries;
// The other change (capsule-viewer#1290): a step whose sealed line is only an internal kind name is said in the
// viewer's own words, so the twin's "The receipt's line: <kind>" is read as the viewer's line for that kind.
const STEP_KIND_WORDS = JSON.parse(readFileSync(join(RECEIPT_DIR, "wording-en.json"), "utf8"));
const withKindLines = (html) =>
  ["task_authority", "acceptance"].reduce(
    (h, kind) =>
      h.split(`<p data-sealed-text="step-line">The receipt&#x27;s line: ${kind}</p>`).join(
        `<p data-step-kind-line="${kind}">${STEP_KIND_WORDS.entries?.[`step.kind.${kind}`] ?? STEP_KIND_WORDS[`step.kind.${kind}`]}</p>`,
      ),
    html,
  );
export const withCurrentPack = (html) =>
  withKindLines(
  REWORDED.reduce(
    (h, k) => h.split(FROZEN_ENTRIES[k]).join(CURRENT_ENTRIES[k]),
    EMOJI_DROPPED.reduce(
      (h, k) => h.split(FROZEN_ENTRIES[k]).join(FROZEN_ENTRIES[k].slice(EMOJI.length)),
      html.split(FROZEN_PACK_SHA256).join(CURRENT_PACK_SHA256),
    ),
  ),
  );
/**
 * The keys of the frozen pack the current one changed or dropped (none, while the twin is the oracle, beyond the
 * EMOJI_DROPPED keys, whose only change is the dropped emoji, and the REWORDED keys), and both packs' ids.
 */
export function packAddsOnly() {
  const frozen = JSON.parse(FROZEN_PACK.toString("utf8"));
  const current = JSON.parse(CURRENT_PACK.toString("utf8"));
  const changed = Object.keys(frozen.entries).filter(
    (k) =>
      current.entries[k] !== frozen.entries[k] &&
      // A reworded key may change but must still be there with words.
      !(REWORDED.includes(k) && typeof current.entries[k] === "string" && current.entries[k] !== "") &&
      !(EMOJI_DROPPED.includes(k) && frozen.entries[k] === EMOJI + current.entries[k]),
  );
  return { changed, frozenId: frozen.id, currentId: current.id };
}

export const readBundle = (name) => JSON.parse(readFileSync(join(RECEIPTS, `${name}.bundle.json`), "utf8"));
export const readVerify = (name) => JSON.parse(readFileSync(join(RECEIPTS, `${name}.verify.json`), "utf8"));

/** One script loaded in its own window, as a page's module slot loads it. */
export function loadScript(kind) {
  const dom = new JSDOM("<!DOCTYPE html><html><head></head><body></body></html>", { runScripts: "outside-only" });
  const registered = [];
  dom.window.EvidenceGraph = { registerPresentation: (m) => registered.push(m) };
  dom.window.eval(scriptBytes(kind).toString("utf8"));
  return { window: dom.window, document: dom.window.document, registered, api: dom.window.CapsuleViewerReceipt };
}

let oracle;
/**
 * The frozen receipt output for every case: what the Python modules made of
 * each receipt fixture (canRender, model, and the page at L0, L1 and L2), kept
 * as tests/testdata/receipt/oracle-golden.json.gz. The scripts are held to it.
 * tests/test_receipt_oracle_golden.py holds the file to the Python modules
 * for as long as they exist, and it is frozen before they go (u526): it then
 * holds the scripts on its own. Regenerate with
 * `python tests/receipt_oracle.py | gzip -n -9 > tests/testdata/receipt/oracle-golden.json.gz`.
 */
export function receiptGolden() {
  if (!oracle) {
    const all = JSON.parse(gunzipSync(readFileSync(join(RECEIPTS, "oracle-golden.json.gz"))).toString("utf8"));
    // The cases a page refuses before any module runs (a report that does not name the copy) are apart: refusedCases.
    oracle = { ...all, cases: all.cases.filter((c) => c.refused === undefined), refused: all.cases.filter((c) => c.refused !== undefined) };
  }
  return oracle;
}
/** The golden's cases the page refuses before any module runs, each with the Python twin's reason. */
export const refusedCases = () => receiptGolden().refused;

/**
 * A case's context and the environment the Python twin was given: capsulectl's
 * verification and assurance for the bundle and for each carried copy, and the
 * page audience (or null: the copy's own).
 */
export function caseInputs(c, audience = c.audience) {
  const bundle = c.bundle ?? readBundle(c.name);
  const verify = c.verify ?? readVerify(c.name);
  const info = new WeakMap();
  const context = standInContext(bundle, { verify });
  info.set(context, c.env);
  const composed = (verify.extensions || []).find((e) => e.kind === "composed/v1")?.composed;
  const env = {
    audience,
    verification: (ctx) => info.get(ctx).verification,
    assurance: (ctx) => info.get(ctx).assurance,
    memberContext: (memberBundle, id) => {
      const report = (composed?.members || []).find((m) => m.id === id)?.bundle;
      const member = standInContext(memberBundle, { verify: report });
      info.set(member, c.env.members[id]);
      return member;
    },
  };
  return { context, env };
}

/** Render a model into a host whose three regions are separate elements. */
export function renderInto(loaded, module, model, depth) {
  const doc = loaded.document;
  const host = { L0: doc.createElement("div"), L1: doc.createElement("div"), L2: doc.createElement("div"), depth };
  module.render(model, host, {});
  return host;
}

/** The level elements a render drew, in L0, L1, L2 order. */
export function levelNodes(host) {
  return [host.L0, host.L1, host.L2].flatMap((region) => [...region.children].map((wrap) => wrap.firstElementChild));
}

const esc = (s, attr) => s.replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;").replace(/"/g, attr ? "&quot;" : '"');

/**
 * The attributes a draw puts on its nodes to say where their words come from (capsule-viewer#533;
 * go/receipt/receipt_core.js, "source marks"): they change no text a reader sees, and the frozen Python twin has none.
 */
export const SOURCE_MARKS = ["data-src", "data-key", "data-ptr", "data-fmt", "data-ph", "data-derive", "data-sep", "data-sepw", "data-when"];

/**
 * A canonical serialisation: attributes sorted by name, text escaped one way, the source marks left out: an element
 * that carries nothing but marks is only a wrapper the marks needed, and is read as its children. Any other
 * difference from the twin still shows.
 */
export function canon(node) {
  if (node.nodeType === 3) return esc(node.data, false);
  if (node.nodeType === 11) return [...node.childNodes].map(canon).join("");
  if (node.nodeType !== 1) return "";
  // Only a node a draw marked (it has data-src or data-ph) loses its marks: data-key is also an attribute of the page's own.
  const marked = node.hasAttribute("data-src") || node.hasAttribute("data-ph");
  const own = [...node.attributes].filter((a) => !(marked && SOURCE_MARKS.includes(a.name)));
  const tag = node.tagName.toLowerCase();
  // A span of marks alone stands for its children.
  if (tag === "span" && marked && own.length === 0) return [...node.childNodes].map(canon).join("");
  const attrs = own.map((a) => [a.name, a.value]).sort((a, b) => (a[0] < b[0] ? -1 : a[0] > b[0] ? 1 : 0));
  return `<${tag}${attrs.map(([k, v]) => ` ${k}="${esc(v, true)}"`).join("")}>${[...node.childNodes].map(canon).join("")}</${tag}>`;
}

/**
 * *html* with each unworded value whose key the current pack added since the
 * frozen one (`deal_type.service`, `deal_type.rental`: capsule-viewer#391)
 * drawn as that word, as the scripts draw it. Keys the frozen pack already
 * had, and keys neither pack words, are left as they are.
 */
export function withAddedWords(doc, html) {
  const frozen = JSON.parse(FROZEN_PACK.toString("utf8")).entries;
  const current = JSON.parse(CURRENT_PACK.toString("utf8")).entries;
  const t = doc.createElement("template");
  t.innerHTML = html;
  for (const span of t.content.querySelectorAll("[data-unworded]")) {
    const key = span.getAttribute("data-unworded");
    if (!(key in frozen) && key in current) span.replaceWith(doc.createTextNode(current[key]));
  }
  return t.innerHTML;
}

/**
 * The Python page as capsule-viewer#1495 reads on the viewer's receipt: a judge row "Checked by: Rules" is left out when
 * the next row is the one labelled "Rules" (the twin prints "Rules" twice in a row), and a "What you approved" section
 * with nothing in its body is left out. Every other byte is compared.
 */
export function withoutDoubledAndEmptyLines(doc, html) {
  const t = doc.createElement("template");
  t.innerHTML = html;
  for (const dd of t.content.querySelectorAll('dd[data-fact="judge"][data-token="rules"]')) {
    const dt = dd.previousElementSibling;
    const next = dd.nextElementSibling;
    if (dt && dt.tagName === "DT" && next && next.tagName === "DT" && next.textContent === "Rules") {
      dt.remove();
      dd.remove();
    }
  }
  for (const section of t.content.querySelectorAll('[data-cv="section"]')) {
    const title = section.querySelector(".cv-section__title");
    const body = section.querySelector(".cv-section__body");
    if (title && title.textContent === "What you approved" && body && body.childElementCount === 0) section.remove();
  }
  return t.innerHTML;
}

/** The twin's plain words to the ".report" words a copy made for someone else says, for the fixed lines. */
export function otherSideWords(role) {
  const frozen = JSON.parse(FROZEN_PACK.toString("utf8")).entries;
  const current = JSON.parse(CURRENT_PACK.toString("utf8")).entries;
  const said = new Map();
  for (const [key, was] of Object.entries(frozen)) {
    const now = current[`${key}.report.${role}`] ?? current[`${key}.report`];
    if (now !== undefined && !was.includes("{")) said.set(was, now);
  }
  return said;
}

/**
 * The Python page as a copy made for someone else reads (#3754): the viewer now words such a file in the third person
 * however it is carried, so where the twin, whose file is not a report or a shared page, said a key's plain form, the
 * page says its ".report" form (the ".report.<side>" form where the copy says its side). The owner's own copy is left
 * as it is, and every other byte is compared.
 */
export function withOtherSideWords(doc, html, model) {
  // As render decides it: only a model with its own report block (the seller module's sits under `receipt`, and its
  // page keeps the twin's words).
  const report = model?.report;
  if (!report || report.audience === "keep") return html;
  const said = otherSideWords(model.role);
  const t = doc.createElement("template");
  t.innerHTML = html;
  const walker = doc.createTreeWalker(t.content, 4 /* text */);
  for (let node = walker.nextNode(); node; node = walker.nextNode()) {
    if (said.has(node.nodeValue)) node.nodeValue = said.get(node.nodeValue);
  }
  return t.innerHTML;
}

/**
 * The Python page without its Amount card: capsule-viewer#391 drops the card
 * when no signed field carries an amount (the model's headline amount is
 * "not_present"), where the frozen twin still draws it. Every other byte is
 * compared.
 */
export function withoutAmountCard(doc, html) {
  const t = doc.createElement("template");
  t.innerHTML = html;
  for (const card of t.content.querySelectorAll(".cv-metric")) {
    const label = card.querySelector(".cv-metric__label");
    if (label && label.textContent === "Amount") card.remove();
  }
  return t.innerHTML;
}

/**
 * The model fields of the lines the frozen twin never draws (capsule-viewer#383,
 * Sherlock2's ruling on the deal-view lines the viewer gains): the settlement
 * line (js-tests/receipt_settlement.test.js) and who the deal was with
 * (js-tests/receipt_deal_view_lines.test.js).
 */
export const VIEWER_FIELDS = ["settlement", "counterparty_named", "after_yes", "authority_sealed", "referee", "mesh_payment", "closed_at"];
/** Those lines' elements in a script's render. */
export const VIEWER_LINES = ['[data-rung="settlement"]', '[data-rung="counterparty"]', '[data-rung="accepted"]', '[data-rung="after-yes"]', '[data-authority]', '[data-rung="referee"]', '[data-deal-id]'].join(", ");

/**
 * The re-check block (capsule-viewer#531): every receipt page ends with one, and the model carries the file it
 * names (proof_file). The twin never draws either. They are dropped from every comparison and not counted per
 * fixture: js-tests/receipt_recheck.test.js holds the block itself.
 */
export const RECHECK_FIELD = "proof_file";
/** The provider receipt's trust section (capsule-viewer#832): the viewer's own, which the twin never draws; its model field and its section. */
export const TRUST_FIELD = "trust";
export const TRUST_SECTION = '[data-surface="trust"]';
export const RECHECK_LINE = '[data-surface="check"]';

/**
 * A script's model with the viewer's own lines (VIEWER_FIELDS) taken out, so
 * every other field is still compared with the twin.
 */
export function withoutViewerFields(model) {
  const out = withoutSources(model);
  for (const field of [...VIEWER_FIELDS, RECHECK_FIELD]) {
    delete out[field];
    if (out.receipt && typeof out.receipt === "object") delete out.receipt[field];
  }
  return out;
}

/** The provider model without its trust list too (#832): the twin's provider has none; other kinds keep the field compared. */
export function withoutProviderTrust(model) {
  const out = withoutViewerFields(model);
  delete out[TRUST_FIELD];
  return out;
}
/**
 * What the model says without where each value was read (`sources`, `src`;
 * the view-model note's section 2): the frozen twin's model names no sources,
 * so the two are compared on their values. ts/test/receipt-v0-model.test.ts
 * holds the sources themselves.
 */
export function withoutSources(model) {
  return JSON.parse(JSON.stringify(model), function (key, value) {
    if (value && typeof value === "object" && !Array.isArray(value)) {
      delete value.sources;
      delete value.src;
    }
    return value;
  });
}
/** The script's level elements with the viewer's own lines (VIEWER_LINES) removed, so every other byte is still compared. */
export function withoutViewerLines(nodes) {
  // The #693 wrappers around the records table and the verification block are the viewer's own: unwrapped.
  for (const node of nodes) for (const title of node.querySelectorAll("[data-td-title], [data-td-roles]")) title.remove();
  for (const node of nodes) for (const wrap of node.querySelectorAll("[data-td-records], [data-td-verification]")) wrap.replaceWith(...wrap.childNodes);
  for (const node of nodes) for (const line of node.querySelectorAll(VIEWER_LINES + ", " + RECHECK_LINE)) line.remove();
  return nodes;
}

/** HTML text (the Python module's render) parsed and canonicalised. */
export function canonHtml(doc, html) {
  const t = doc.createElement("template");
  t.innerHTML = html;
  return canon(t.content);
}

/** The JS levels, serialised, re-parsed and canonicalised (parse-stable, as the Python string is). */
export function canonNodes(doc, nodes) {
  return canonHtml(doc, nodes.map((n) => n.outerHTML).join(""));
}

/** A stand-in context as JSON, its maps as entry lists (`reviveContext` in the page undoes it). */
export function serializeContext(ctx) {
  return { ...ctx, resolvedDisclosures: [...ctx.resolvedDisclosures], recordIndex: [...ctx.recordIndex] };
}

/** The in-page half of serializeContext, as page script text. */
export const REVIVE_CONTEXT = "(s) => ({ ...s, resolvedDisclosures: new Map(s.resolvedDisclosures), recordIndex: new Map(s.recordIndex) })";

/** JSON safe to put inside a <script> element. */
export const scriptJson = (value) => JSON.stringify(value).replace(/</g, "\\u003c").replace(/\u2028/g, "\\u2028").replace(/\u2029/g, "\\u2029");

// The x-deal-v1 extension a bundle carries for a report (evidencebook#597): the sealed report's id and the book,
// whose relied_on holds a bare Capsule pair for each record the report's rows name (no leg among them).
export function v1Extension(report, sealed = "rep-1") {
  const relied_on = {};
  const rows = report && Array.isArray(report.rows) ? report.rows : [];
  for (const row of rows) {
    for (const e of row && Array.isArray(row.relied_on) ? row.relied_on : []) {
      if (e && typeof e.record === "string") relied_on[e.record] = { record: { capsule_id: e.record } };
    }
  }
  return { sealed_report: sealed, book: { agreement: {}, relied_on } };
}

/**
 * The one named exception to the frozen twin (capsule-viewer#844, Sherlock2's ruling): the twin says every bitcoin
 * amount in msat ("1,000 msat"), the receipt now says "1 sat" for a whole sat and msat otherwise. Both sides are read with
 * every whole amount in sat written as the msat it is, so the BTC amount strings alone are compared by value; every other
 * field and byte stays held to the golden. The rewrite is scoped: a string value of a model (never a key), or the text between
 * the tags of canonical HTML (never an attribute), and only a whole amount: not one inside a longer number ("1.5 sat",
 * "2,5 sat") nor a word. js-tests/receipt_btc_amount_form.test.js pins the ruled form on every fixture and checks this
 * function. Takes a string (canonical HTML) or a model (JSON).
 */
const SAT_AMOUNT = /(?<![\d.,])(-?)(\d{1,3}(?:,\d{3})+|\d+)(?![\d.,]) sat\b/g;
const group = (n) => String(n).replace(/\B(?=(\d{3})+(?!\d))/g, ",");
const satAsMsat = (text) => text.replace(SAT_AMOUNT, (_m, sign, n) => `${sign}${group(BigInt(n.replace(/,/g, "")) * 1000n)} msat`);
/**
 * The second named exception (#1783, Sherlock's ruling): the twin says a US dollar amount "200.00 USD" (a provider's
 * "7 × 10^-2 USD"), the receipt now says "$200.00", never with fewer than two decimals. The twin's form is read as the
 * ruled one, so dollar amounts are compared by value.
 */
const USD_AMOUNT = /(?<![\d.,])(-?)(\d{1,3}(?:,\d{3})+|\d+)(?:\.(\d+))?(?: × 10\^-(\d+))? USD\b/g;
export const dollarsAsRuled = (text) => text.replace(USD_AMOUNT, (_m, sign, whole, part = "", scale) => {
  let digits = whole.replace(/,/g, "") + part;
  let places = scale === undefined ? part.length : Number(scale);
  for (; places < 2; places += 1) digits += "0";
  digits = digits.padStart(places + 1, "0");
  return `${sign}$${group(digits.slice(0, digits.length - places))}.${digits.slice(digits.length - places)}`;
});
/** `x` with `say` applied to each string value of a model (never a key), or to the text between the tags of canonical HTML. */
const inText = (x, say) => {
  if (typeof x === "string") return x.replace(/>([^<]*)</g, (_m, text) => `>${say(text)}<`);
  const walk = (v) => {
    if (typeof v === "string") return say(v);
    if (Array.isArray(v)) return v.map(walk);
    if (v && typeof v === "object") return Object.fromEntries(Object.entries(v).map(([k, val]) => [k, walk(val)]));
    return v;
  };
  return walk(x);
};
export const btcAmountsAsMsat = (x) => inText(x, satAsMsat);
/** For the twin's side only, so a script that fell back to the old dollar form still differs. */
export const twinDollarsAsRuled = (x) => inText(x, dollarsAsRuled);
