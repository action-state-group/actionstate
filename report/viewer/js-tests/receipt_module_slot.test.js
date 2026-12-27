// The receipt modules' module-slot scripts as a page runs them.
//
// (1) jsdom, real copies: the bundles capsulectl (capsule-cli main) cut,
//     main-buyer-{keep,counterparty} and main-seller-{keep,counterparty}
//     (examples/receipt/cut_main_bundles.sh) and main-standalone-{keep,counterparty}
//     (cut_standalone_bundles.sh: the report is a standalone record), each through the three scripts as
//     the page's runtime would load them (EvidenceGraph.registerPresentation),
//     with the context the page's verifier gives (aacContext.js, capsulectl
//     verify's verdicts on those bytes) and nothing else: no page audience, no
//     oracle input. Exactly one module accepts each copy (a buyer's is the
//     unilateral receipt's, a seller's the seller receipt's); the owner's copy
//     shows PRIVATE and the copy shared with the counterparty does not; one
//     level of details; the kit stylesheet goes in once, as the manifest pins it.
// (2) headless Chromium at 390px and 1280px: the same six, and no page
//     scrolls sideways.
// (3) headless Chromium, the receipt goldens (tests/goldens/receipt-*.png):
//     each page the Python module renders and the same page with the script
//     drawing its body, every toggle closed and every toggle open. Before each
//     screenshot both pages are settled the same way: fonts loaded
//     (document.fonts.ready), the kit stylesheet applied, two frames painted.
//     Then, always: the same text, and every element the same box and the same
//     computed style. A box edge may differ by at most one LayoutUnit (1/64 px):
//     sub-pixel layout rounding, printed when it is used; a style property
//     never. And the screenshots must be the same pixels; where they are not (CI's Chrome produced differing screenshots of the two pages
//     where this machine's did not), at most PIXEL_TOLERANCE of the pixels may
//     differ, at the same page size, and the difference is printed. With text,
//     every box and every computed style already equal, what is left between
//     two screenshots is how the browser rasterised them, not what the page
//     shows.
//
// Same skip/fail rule as the layout suites: the Chromium part is skipped
// locally with a warning when there is no Chromium, and fails under CI.
import { createHash } from "node:crypto";
import { execFileSync } from "node:child_process";
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { pathToFileURL } from "node:url";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { standInContext } from "./aacContext.js";
import { CLOSE_TIMEOUT_MS, findChrome, launch } from "./headlessChrome.js";
import { pixelDifference } from "./pngPixels.js";
import {
  caseInputs, KINDS, loadScript, manifestOf, PY, PY_ENV, receiptGolden, readBundle, readVerify, RECEIPTS,
  REVIVE_CONTEXT, ROOT, scriptBytes, scriptJson, serializeContext, SOURCE_MARKS, VIEWER_LINES, RECHECK_LINE, withCurrentPack, otherSideWords, dollarsAsRuled,
} from "./receiptScripts.js";

const MAIN = [
  { name: "main-buyer-keep", module: "unilateral", keep: true },
  { name: "main-buyer-counterparty", module: "unilateral", keep: false },
  { name: "main-standalone-keep", module: "unilateral", keep: true },
  { name: "main-standalone-counterparty", module: "unilateral", keep: false },
  { name: "main-seller-keep", module: "seller", keep: true },
  { name: "main-seller-counterparty", module: "seller", keep: false },
];

// A page holding all three scripts, as `presentation build` writes one: each
// registers its module with the page's runtime (stood in for here).
function threeScripts() {
  const libs = KINDS.map((kind) => loadScript(kind));
  return libs.map((lib, i) => ({ kind: KINDS[i], lib, module: lib.registered[0] }));
}

describe("a declined ask, with the page's own verifier", () => {
  it("one-sided-refusal-keep is incomplete, never verified, under the default environment", async () => {
    // The oracle's inputs for the member copy and the audience; the bundle's verification is the script's own
    // (pageVerification), which cannot see capsulectl's INCOMPLETE verdict for the refusal member.
    const c = receiptGolden().cases.find((x) => x.name === "one-sided-refusal-keep" && x.audience === "keep");
    const { context, env } = caseInputs(c);
    delete env.verification;
    const lib = loadScript("bilateral");
    const module = lib.api.createModule("bilateral", env);
    expect(await module.canRender(context)).toBe(true);
    const model = await module.buildModel(context);
    expect(model.case).toBe("limit");
    expect(model.verification.outcome).toBe("incomplete");
    expect(model.verification.checks.at(-1)).toEqual({ name: "declined member", outcome: "not_checked", detail: "policy_declined" });
  });

  // The model's verification with a strict result added to the page's context, and to each carried copy's.
  async function underStrict(strict, { name = "one-sided-refusal-keep", copy } = {}) {
    const c = receiptGolden().cases.find((x) => x.name === name && x.audience === "keep");
    const { context, env } = caseInputs(c);
    delete env.verification;
    const { assurance, memberContext } = env;
    const originals = new Map();
    const withStrict = (ctx, result) => {
      const added = { ...ctx, strict: { kindOk: true, ...result } };
      originals.set(added, ctx);
      return added;
    };
    env.assurance = (ctx) => (originals.get(ctx) === context ? c.env.assurance : assurance(originals.get(ctx) ?? ctx));
    let first;
    if (copy) env.memberContext = (bundle, id) => withStrict(memberContext(bundle, id), (first ??= id) === id ? copy : { claims: [] });
    const top = withStrict(context, strict);
    const module = loadScript("bilateral").api.createModule("bilateral", env);
    expect(await module.canRender(top)).toBe(true);
    return (await module.buildModel(top)).verification;
  }

  it("still names the declined member when the checkpoint was not checked either (#1398)", async () => {
    const verification = await underStrict({ claims: [{ name: "checkpoint", status: "withheld" }] });
    expect(verification.unchecked).toContain("checkpoint");
    expect(verification.checks.map((check) => check.name)).toContain("declined member");
  });

  it("with a failed record signature is still drawn, and labelled failed (#1390)", async () => {
    expect((await underStrict({ claims: [{ name: "signatures", status: "fail" }] })).outcome).toBe("failed");
  });

  it("never says nothing failed when another strict check failed beside an unchecked signature (#1390)", async () => {
    const verification = await underStrict({ verdict: "INVALID", claims: [{ name: "signatures", status: "withheld" }] });
    expect(verification.outcome).toBe("failed");
    expect(verification.unchecked).toBeUndefined();
  });

  it("is Incomplete over a carried copy whose checkpoint was not checked (#1398)", async () => {
    const verification = await underStrict({ claims: [] }, { name: "bilateral-keep", copy: { claims: [{ name: "checkpoint", status: "withheld" }] } });
    expect(verification.outcome).toBe("incomplete");
    expect(verification.unchecked).toEqual(["checkpoint"]);
  });

  it("never says nothing failed when one side failed a check and the other left one unchecked (#1398)", async () => {
    const invalid = { verdict: "INVALID", claims: [] };
    const withheld = { claims: [{ name: "checkpoint", status: "withheld" }] };
    for (const [outer, copy] of [[invalid, withheld], [withheld, invalid]]) {
      const verification = await underStrict(outer, { name: "bilateral-keep", copy });
      expect(verification.outcome).toBe("failed");
      expect(verification.unchecked).toBeUndefined();
    }
  });

  it("is not Verified over a carried copy whose record signature failed (#1390)", async () => {
    const verification = await underStrict({ claims: [] }, { name: "bilateral-keep", copy: { claims: [{ name: "signatures", status: "fail" }] } });
    expect(verification.outcome).toBe("failed");
  });
});

describe("real copies capsulectl cut, in jsdom", () => {
  for (const c of MAIN) {
    it(`${c.name}: the ${c.module} receipt and no other; PRIVATE ${c.keep ? "shown" : "not shown"}`, async () => {
      const context = standInContext(readBundle(c.name), { verify: readVerify(c.name) });
      const all = threeScripts();
      const accepting = [];
      for (const { kind, module } of all) if (await module.canRender(context)) accepting.push(kind);
      expect(accepting).toEqual([c.module]);
      const { lib, module } = all.find((x) => x.kind === c.module);
      expect(module.manifest).toEqual({ ...manifestOf(c.module), executable: { ...manifestOf(c.module).executable, script_sha256: "0".repeat(64) } });
      const model = await module.buildModel(context);
      expect(model.receipt?.report.audience ?? model.report.audience).toBe(c.keep ? "keep" : "counterparty");
      // The page's runtime hands one element as L0, L1 and L2, and its depth (L2 unless the page says otherwise).
      const root = lib.document.createElement("div");
      lib.document.body.appendChild(root);
      module.render(model, { L0: root, L1: root, L2: root, depth: "L0" });
      const banners = root.querySelectorAll('[data-banner="private"]');
      expect(banners.length).toBe(c.keep ? 1 : 0);
      expect(root.textContent.includes("PRIVATE")).toBe(c.keep);
      if (c.keep) expect(banners[0].closest('[data-level="L0"]')).not.toBeNull();
      else expect(root.querySelector("[data-shared]").getAttribute("data-shared")).toBe("counterparty");
      // One text node per run of text, as the Python page parses (render normalises).
      const split = [...root.querySelectorAll("*")].filter((e) => [...e.childNodes].some((n, i, all) => n.nodeType === 3 && all[i + 1]?.nodeType === 3));
      expect(split.length).toBe(0);
      expect(root.querySelectorAll("details").length).toBe(2);
      expect(root.querySelectorAll("details details").length).toBe(0);
      expect(root.querySelectorAll("details[open]").length).toBe(0);
      // The title, then the deal's id as the sealed report names it (#383, line 8).
      expect(root.querySelector("h2").textContent).toBe(`${c.module === "seller" ? "Sale receipt" : "Deal report"} · ${model.receipt ? model.receipt.deal_id : model.deal_id}`);
      expect((model.receipt || model).deal_id).toMatch(/^deal-[0-9a-f]{16}$/);
      // The verifier's checks shown are the page verifier's, by name.
      expect([...root.querySelectorAll(".cv-check span:nth-child(2)")].slice(0, 3).map((e) => e.textContent))
        .toEqual(["graph closure", "interval coverage", "per record membership"]);
      // The stylesheet: once, the bytes style_sha256 pins.
      const styles = lib.document.querySelectorAll("#cv-kit-css");
      expect(styles.length).toBe(1);
      expect(createHash("sha256").update(styles[0].textContent, "utf8").digest("hex")).toBe(manifestOf(c.module).executable.style_sha256[0]);
      module.render(model, { L0: root, L1: root, L2: root, depth: "L2" });
      expect(lib.document.querySelectorAll("#cv-kit-css").length).toBe(1);
    });
  }

  it("a standalone report is read only when the verifier reported its check as passed, as in Python", async () => {
    const unilateral = threeScripts().find((x) => x.kind === "unilateral").module;
    const edits = {
      "no status": (verify) => { delete verify.extensions.find((e) => e.kind === "x-deal-v0").report; },
      "a failed status": (verify) => { verify.extensions.find((e) => e.kind === "x-deal-v0").status = "fail"; },
    };
    for (const [why, edit] of Object.entries(edits)) {
      const verify = readVerify("main-standalone-keep");
      edit(verify);
      expect(await unilateral.canRender(standInContext(readBundle("main-standalone-keep"), { verify })), why).toBe(false);
    }
    const asReported = standInContext(readBundle("main-standalone-keep"), { verify: readVerify("main-standalone-keep") });
    expect(await unilateral.canRender(asReported)).toBe(true);
    const bundle = readBundle("main-standalone-keep");
    bundle.extensions["x-deal-report/v0"].record.capsule_id = "0".repeat(64);
    expect(await unilateral.canRender(standInContext(bundle, { verify: readVerify("main-standalone-keep") }))).toBe(false);
  });

  it("a standalone report beside a report record on the log is declined, disclosed or not, as in Python", async () => {
    const unilateral = threeScripts().find((x) => x.kind === "unilateral").module;
    const other = readBundle("main-buyer-keep");
    const otherVerify = readVerify("main-buyer-keep");
    const reportId = other.extensions["x-deal-v0"].sealed_report;
    for (const disclosed of [false, true]) {
      const bundle = readBundle("main-standalone-keep");
      const verify = readVerify("main-standalone-keep");
      bundle.records.push(other.records.find((r) => r.capsule_id === reportId));
      verify.record_identity[reportId] = "passed";
      if (disclosed) {
        bundle.disclosures[reportId] = other.disclosures[reportId];
        verify.disclosures.push(otherVerify.disclosures.find((d) => d.capsule_id === reportId));
      }
      expect(await unilateral.canRender(standInContext(bundle, { verify })), `disclosed ${disclosed}`).toBe(false);
    }
    // The same edit without the second report leaves the copy accepted: the decline is the second report's.
    expect(await unilateral.canRender(standInContext(readBundle("main-standalone-keep"), { verify: readVerify("main-standalone-keep") }))).toBe(true);
  });

  it("says a sealed report's money line as the seller's statement where no payment is recorded (#1581)", async () => {
    const { lib, module } = threeScripts().find((x) => x.kind === "seller");
    // Kept beside, not among, the receipt fixtures: the frozen Python twin, which those are compared with, has no such line.
    const read = (kind) => JSON.parse(readFileSync(join(ROOT, "tests", "testdata", "seller-money", `main-seller-paid-keep.${kind}.json`), "utf8"));
    const context = standInContext(read("bundle"), { verify: read("verify") });
    expect(await module.canRender(context)).toBe(true);
    const root = lib.document.createElement("div");
    lib.document.body.appendChild(root);
    module.render(await module.buildModel(context), { L0: root, L1: root, L2: root, depth: "L2" });
    expect(root.querySelector('[data-seller-line="payment"]').textContent).toBe(
      "Payment: Paid $5.00, returned $0.00: net $5.00. This is the seller's statement, not checked by this page.",
    );
  });

  it("a journey row is worded as capsulectl's deal page words it, at its edges", async () => {
    const all = threeScripts();
    const { lib, module } = all.find((x) => x.kind === "unilateral");
    const bundle = readBundle("main-standalone-keep");
    const report = bundle.extensions["x-deal-report/v0"].agent_input.report;
    const step = report.journey[0].step;
    const move = (key, facts) => ({ by: "agent", move: "x", key, step, facts });
    report.journey = [
      move("journey.agent.couldnt", { reason: "new_reason" }),
      move("journey.agent.couldnt.who", { reason: "new_reason", who: "Example Shop" }),
      move("journey.agent.couldnt", { reason: "other", detail: "the site was down" }),
      move("journey.agent.couldnt", { reason: "other" }),
      move("journey.agent.couldnt", {}),
      move("journey.agent.no_such_key", {}),
      { by: "agent", step, facts: {} },
      { ...move("journey.user.approved.share_contact", { classes: [] }), by: "user" },
      { ...move("journey.user.approved.share_contact", {}), by: "user" },
      move("journey.agent.told", { who: "Example Shop", classes: ["credential", "id_document", "other_contact"] }),
      { ...move("journey.agent.paused", {}), by: "somebody" },
    ];
    const context = standInContext(bundle, { verify: readVerify("main-standalone-keep") });
    const model = await module.buildModel(context);
    const root = lib.document.createElement("div");
    lib.document.body.appendChild(root);
    module.render(model, { L0: root, L1: root, L2: root, depth: "L2" });
    const heading = [...root.querySelectorAll("h2")].find((h) => h.textContent === "How it went");
    const rows = [...heading.closest("section").querySelectorAll(":scope > .cv-section__body > [data-item] > p")].map((p) => {
      // The time is its own data-time span, said in the reader's zone: left out here.
      const copy = p.cloneNode(true);
      copy.querySelectorAll("[data-time]").forEach((t) => t.remove());
      return copy.textContent.replace(/^ · /, "");
    });
    expect(rows).toEqual([
      "Your agent · Couldn't",
      "Your agent · Couldn't (Example Shop)",
      "Your agent · Couldn't (the site was down)",
      "Your agent",
      "Your agent",
      "Your agent",
      "Your agent",
      "You · OK'd sharing your ",
      "You",
      "Your agent · Told Example Shop your login, ID document and contact details",
      "Someone · Waited for your OK",
    ]);
  });

  it("a seller copy whose kind was dropped is no module's, in the page as in Python", async () => {
    const bundle = readBundle("main-seller-keep");
    delete bundle.extensions["x-deal-seller/v0"];
    const context = standInContext(bundle, { verify: readVerify("main-seller-keep") });
    for (const { module } of threeScripts()) expect(await module.canRender(context)).toBe(false);
  });
});

const chromePath = findChrome();
if (!chromePath && process.env.CI) throw new Error("receipt module-slot test: no Chromium found under CI; set CHROME_PATH");
if (!chromePath) console.warn("SKIPPED the Chromium part of receipt_module_slot.test.js: no Chromium found (set CHROME_PATH to run it)");

const BOOT = `
document.addEventListener("DOMContentLoaded", () => (async () => {
  const revive = ${REVIVE_CONTEXT};
  const c = window.__RECEIPT_CASE__;
  const info = new Map();
  const context = revive(c.context);
  if (c.env) info.set(context, c.env);
  const members = {};
  for (const [id, m] of Object.entries(c.members || {})) { members[id] = revive(m); info.set(members[id], c.env.members[id]); }
  const env = c.env ? { audience: c.audience, verification: (x) => info.get(x).verification, assurance: (x) => info.get(x).assurance, memberContext: (b, id) => members[id] } : {};
  const module = window.CapsuleViewerReceipt.createModule(c.kind, env);
  const model = await module.buildModel(context);
  const host = document.getElementById("cv-host");
  module.render(model, { L0: host, L1: host, L2: host, depth: c.depth });
  document.body.setAttribute("data-rendered", "true");
})().catch((e) => document.body.setAttribute("data-rendered", "error: " + e.message)));`;

function scriptPage(head, bodyBefore, bodyAfter, kind, data) {
  return `${head}<script>window.__RECEIPT_CASE__ = ${scriptJson(data)};</script><script>${scriptBytes(kind).toString("utf8")}</script>` +
    `<script>${BOOT}</script>${bodyBefore}<div id="cv-host"></div>${bodyAfter}`;
}

const MEASURE = `(() => ({
  rendered: document.body.getAttribute("data-rendered"),
  overflowX: document.documentElement.scrollWidth - document.documentElement.clientWidth,
  banners: document.querySelectorAll('[data-banner="private"]').length,
  nested: document.querySelectorAll("details details").length,
  module: document.querySelector("[data-receipt-module]")?.getAttribute("data-receipt-module") ?? null,
}))()`;
// Fonts loaded, the kit stylesheet applied (a drilldown has its border), two frames painted.
const SETTLE_FOR_SHOT = `(async () => {
  await document.fonts.ready;
  const styled = () => { const d = document.querySelector(".cv-drilldown"); return !d || getComputedStyle(d).borderTopStyle === "solid"; };
  for (let i = 0; i < 100 && !styled(); i += 1) await new Promise((r) => setTimeout(r, 20));
  for (let i = 0; i < 2; i += 1) await new Promise((r) => requestAnimationFrame(() => r()));
  return styled();
})()`;
// The page as laid out: the text, and per element (outside the script page's
// host and wrapper) its tag, box and computed style.
const STYLE_PROPS = ["display", "visibility", "color", "background-color", "font-family", "font-size", "font-weight", "font-style",
  "line-height", "border-top-style", "border-top-width", "border-top-color", "border-left-width", "padding-left", "margin-top"];
const LAYOUT = `(() => {
  const main = document.querySelector("main");
  const skip = (e) => e.id === "cv-host" || e.hasAttribute("data-receipt-module") || e.tagName === "STYLE" || e.tagName === "SCRIPT";
  const els = [...main.querySelectorAll("*")].filter((e) => !skip(e));
  const props = ${JSON.stringify(STYLE_PROPS)};
  const path = (e) => {
    const parts = [];
    for (let n = e; n && n !== main; n = n.parentElement) {
      if (skip(n)) continue;
      const data = [...n.attributes].filter((a) => a.name.startsWith("data-")).map((a) => "[" + a.name + "=" + a.value + "]").join("");
      parts.unshift(n.tagName.toLowerCase() + (n.classList.length ? "." + [...n.classList].join(".") : "") + data);
    }
    return parts.join(" > ");
  };
  return {
    text: main.innerText,
    size: [document.documentElement.clientWidth, document.documentElement.scrollHeight],
    elements: els.map((e) => {
      const r = e.getBoundingClientRect();
      const cs = getComputedStyle(e);
      return {
        path: path(e),
        text: (e.textContent || "").slice(0, 60),
        // Direct text nodes: the parsed Python page has one per run of text; the script may build several.
        textNodes: [...e.childNodes].filter((n) => n.nodeType === 3).length,
        box: { x: r.x, y: r.y, width: r.width, height: r.height },
        style: Object.fromEntries(props.map((p) => [p, cs.getPropertyValue(p)])),
      };
    }),
    // What decides the look besides the elements: the stylesheets in order, and the fonts the page has.
    sheets: [...document.styleSheets].map((sh) => (sh.ownerNode && sh.ownerNode.id ? "#" + sh.ownerNode.id : sh.ownerNode ? sh.ownerNode.tagName : "?") + ":" + sh.cssRules.length),
  };
})()`;
// The first differences between two pages' elements (same order: the script
// page's host and wrapper are left out), each as path, which part, both values.
// Boxes are compared to 1/100 px.
function elementDifferences(script, python, limit = 5, unit = LAYOUT_UNIT) {
  const out = [];
  const round = (v) => Math.round(v * 100) / 100;
  const rounding = [];
  for (let i = 0; i < Math.max(script.length, python.length) && out.length < limit; i += 1) {
    const a = script[i], b = python[i];
    if (!a || !b || a.path !== b.path) {
      out.push(`#${i} element: script ${a ? a.path : "(none)"} | python ${b ? b.path : "(none)"}`);
      continue;
    }
    const parts = [];
    for (const k of ["x", "y", "width", "height"]) {
      if (round(a.box[k]) === round(b.box[k])) continue;
      // Sub-pixel layout rounding: at most one LayoutUnit (1/64 px) per edge is
      // allowed, and printed. Never for a style property.
      if (Math.abs(a.box[k] - b.box[k]) <= unit) rounding.push(`#${i} ${b.path}: ${k} ${a.box[k]} vs ${b.box[k]}`);
      else parts.push(`${k} ${a.box[k]} vs ${b.box[k]}`);
    }
    for (const k of Object.keys(b.style)) if (a.style[k] !== b.style[k]) parts.push(`${k} ${JSON.stringify(a.style[k])} vs ${JSON.stringify(b.style[k])}`);
    if (parts.length) out.push(`#${i} ${b.path} ("${b.text}"): ${parts.join("; ")}; text nodes ${a.textNodes} vs ${b.textNodes} (script vs python)`);
  }
  if (rounding.length) console.warn(`within one LayoutUnit (sub-pixel layout rounding), script vs python:\n  ${rounding.join("\n  ")}`);
  return out;
}
// One LayoutUnit: the browser's sub-pixel layout grain.
const LAYOUT_UNIT = 1 / 64;
// The share of pixels two screenshots of equal text, boxes and styles may
// differ in (rasterisation, never content: see (3) above).
const PIXEL_TOLERANCE = 0.002;
// The marks split text into runs: anti-aliasing at a run's edge differs a little (0.4% of pixels measured on CI fonts).
const MARK_PIXEL_TOLERANCE = 0.01;
const MARK_BOX_UNIT = 0.5;
// The lines the viewer draws and the frozen Python twin never does
// (capsule-viewer#383; VIEWER_LINES in receiptScripts.js): taken off the
// script's page before it is compared with the Python page, so every other
// element, box and pixel is still compared. Their own tests test the lines;
// the parity test lists which fixtures draw each. The count is per selector.
// The source marks the script's draw puts on its nodes (capsule-viewer#533) change no text, box or pixel; the Python
// page has none, so the script's page is read without them: the marks off, an element that held only marks as its children.
const UNWRAP_MARKS = `(() => { const marks = ${JSON.stringify(SOURCE_MARKS)}; for (const s of Array.from(document.querySelectorAll("span"))) { const names = Array.from(s.attributes).map((a) => a.name); if (s.hasAttribute("data-src") || s.hasAttribute("data-ph")) { if (names.every((n) => marks.includes(n))) { while (s.firstChild) s.parentNode.insertBefore(s.firstChild, s); s.remove(); } } } document.querySelectorAll("[data-src], [data-ph]").forEach((e) => marks.forEach((n) => e.removeAttribute(n))); document.body.normalize(); return true; })()`;
// The same layout, read from the page as drawn with its marks: the wrappers that hold nothing but marks are left out of
// the list (and of every path), and the marks off the remaining elements' paths, so each original element is compared.
const LAYOUT_MARKED = LAYOUT
  .replace('const skip = (e) => ', `const MARKS = ${JSON.stringify(SOURCE_MARKS)}; const marked = (e) => e.hasAttribute("data-src") || e.hasAttribute("data-ph"); const wrapper = (e) => e.tagName === "SPAN" && marked(e) && [...e.attributes].every((a) => MARKS.includes(a.name)); const skip = (e) => wrapper(e) || `)
  .replace('.filter((a) => a.name.startsWith("data-"))', '.filter((a) => a.name.startsWith("data-") && !(marked(n) && MARKS.includes(a.name)))');
const DROP_VIEWER_LINES = `(() => { document.querySelectorAll("[data-td-title], [data-td-roles]").forEach((e) => e.remove()); document.querySelectorAll("[data-td-records], [data-td-verification]").forEach((e) => e.replaceWith(...e.childNodes)); document.querySelectorAll(${JSON.stringify(RECHECK_LINE)}).forEach((e) => e.remove()); const counts = {}; for (const sel of ${JSON.stringify(VIEWER_LINES.split(", "))}) { const lines = document.querySelectorAll(sel); counts[sel] = lines.length; lines.forEach((e) => e.remove()); } return Object.entries(counts).filter(([, n]) => n > 0).map(([s, n]) => s + " " + n).join("; "); })()`;
const OPEN_ALL = `document.querySelectorAll("details").forEach((d) => { d.open = true; }); document.querySelectorAll("details").length`;

describe.skipIf(!chromePath)("in headless Chromium", () => {
  let browser;
  let tab;
  let dir;
  beforeAll(async () => {
    dir = mkdtempSync(join(tmpdir(), "cv-receipt-slot-"));
    browser = await launch(chromePath);
    tab = await browser.newPage();
  }, 150000);
  afterAll(async () => {
    if (browser) await browser.close();
    if (dir) rmSync(dir, { recursive: true, force: true });
  }, CLOSE_TIMEOUT_MS);

  const settle = async () => {
    for (let i = 0; i < 100; i += 1) {
      const m = await tab.evaluate(MEASURE);
      if (m.rendered) return m;
      await new Promise((r) => setTimeout(r, 50));
    }
    throw new Error("the page did not render");
  };

  for (const c of MAIN) {
    for (const width of [390, 1280]) {
      it(`${c.name} at ${width}px: the ${c.module} receipt, PRIVATE ${c.keep ? "shown" : "not shown"}, no sideways scroll`, async () => {
        const context = standInContext(readBundle(c.name), { verify: readVerify(c.name) });
        const head = `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>receipt</title></head><body>`;
        const html = scriptPage(head, "", "</body></html>", c.module, { kind: c.module, depth: "L2", context: serializeContext(context) });
        const file = join(dir, `${c.name}.html`);
        writeFileSync(file, html);
        await tab.open(pathToFileURL(file).href, { width, media: "screen" });
        const m = await settle();
        expect(m.rendered).toBe("true");
        expect(m.module).toBe(`capsuleviewer.receipt.${c.module}/v0`);
        expect(m.banners).toBe(c.keep ? 1 : 0);
        expect(m.nested).toBe(0);
        expect(m.overflowX).toBe(0);
      });
    }
  }

  // capsule-viewer#391 item 4: the receipt follows the colour scheme its host
  // page declares, not the reader's OS. The Mesh saved page declares
  // "light dark"; the emitter shells and report pages declare none and stay
  // light, so a dark receipt never sits in a white frame, nor the reverse.
  const SCHEMES = [
    { host: "light dark", os: "dark", dark: true },
    // Another kit module (History, Adjudications) drew first and inserted
    // kit.css under the shared id: the receipt still gets its overrides, and
    // that module's card stays light (#391).
    { host: "light dark", os: "dark", dark: true, otherFirst: true },
    { host: "light dark", os: "light", dark: false },
    { host: null, os: "dark", dark: false },
    { host: "dark", os: "light", dark: true },
    { host: "light", os: "dark", dark: false },
  ];
  const COLOURS = `(() => {
    const rgb = (e, p) => e ? getComputedStyle(e).getPropertyValue(p) : null;
    const kit = document.querySelector("[data-receipt-module]");
    return {
      surface: rgb(kit, "background-color"),
      text: rgb(kit, "color"),
      card: rgb(document.querySelector(".cv-metric"), "background-color"),
      label: rgb(document.querySelector(".cv-metric__label"), "color"),
      other: rgb(document.getElementById("other-card"), "background-color"),
    };
  })()`;
  for (const s of SCHEMES) {
    it(`a host declaring ${s.host === null ? "no colour scheme" : `color-scheme "${s.host}"`}, read in OS ${s.os} mode${s.otherFirst ? ", after another kit module" : ""}, draws the receipt ${s.dark ? "dark" : "light"}`, async () => {
      const c = MAIN[0];
      const context = standInContext(readBundle(c.name), { verify: readVerify(c.name) });
      const meta = s.host === null ? "" : `<meta name="color-scheme" content="${s.host}">`;
      const other = s.otherFirst ? `<style id="cv-kit-css">${readFileSync(join(ROOT, "src", "capsule_viewer", "static", "kit.css"), "utf8")}</style>` : "";
      const head = `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8">${meta}<title>receipt</title>${other}</head><body>`;
      const file = join(dir, `scheme-${s.host ?? "none"}-${s.os}${s.otherFirst ? "-other" : ""}.html`.replace(/ /g, "-"));
      writeFileSync(file, scriptPage(head, `<div class="cv-kit" id="other-card">another module's card</div>`, "</body></html>", c.module, { kind: c.module, depth: "L2", context: serializeContext(context) }));
      await tab.open(pathToFileURL(file).href, { width: 1280, colorScheme: s.os });
      expect((await settle()).rendered).toBe("true");
      const got = await tab.evaluate(COLOURS);
      // kit-dark.css's values (tokens/tokens.json "kit-dark"), else kit.css's.
      // Another kit module's card never takes the receipt's dark values.
      expect(got).toEqual(s.dark
        ? { surface: "rgba(0, 0, 0, 0)", text: "rgb(238, 241, 243)", card: "rgb(44, 53, 62)", label: "rgb(194, 202, 209)", other: "rgb(255, 255, 255)" }
        : { surface: "rgba(0, 0, 0, 0)", text: "rgb(32, 39, 46)", card: "rgb(246, 248, 249)", label: "rgb(90, 104, 115)", other: "rgb(255, 255, 255)" });
      expect(await tab.evaluate(`document.querySelectorAll("#cv-kit-css").length + "," + document.querySelectorAll("#cv-receipt-dark-css").length`)).toBe("1,1");
    });
  }

  // The receipt goldens: tests/goldens/receipt-{keep,counterparty,bilateral-keep,bilateral-counterparty}-*.png.
  const GOLDENS = [
    { name: "keep", audience: "keep", kind: "unilateral" },
    { name: "counterparty", audience: "counterparty", kind: "unilateral" },
    { name: "bilateral-keep", audience: "keep", kind: "bilateral" },
    { name: "bilateral-counterparty", audience: "counterparty", kind: "bilateral" },
  ];
  // The viewer's own lines each golden's script page draws (selector and count).
  // Only the keep copy discloses an action naming its rail (card); each
  // x-deal-v0 copy says whether each act came after the yes (not checked:
  // its steps have no place in a book) and names its deal in its title.
  const VIEWER_LINES_ON = {
    keep: '[data-rung="settlement"] 1; [data-rung="after-yes"] 1; [data-deal-id] 1',
    counterparty: '[data-rung="after-yes"] 1; [data-deal-id] 1',
    "bilateral-keep": "",
    "bilateral-counterparty": "",
  };
  for (const g of GOLDENS) {
    it(`golden receipt-${g.name}: the script's page is the Python page (text, boxes, styles, pixels) at 390 and 1280, closed and open`, async () => {
      const page = execFileSync(PY, ["-m", "capsule_viewer.receipt", join(RECEIPTS, `${g.name}.bundle.json`), join(RECEIPTS, `${g.name}.verify.json`), g.audience, "L0"],
        { cwd: ROOT, env: PY_ENV, encoding: "utf8" });
      // Both pages without the CSP meta (the script page runs inline scripts); layout is unchanged by it.
      // The twin's doubled "Rules" row and empty "What you approved" section are left out as the viewer leaves them (#1495). Same
      // two differences as withoutDoubledAndEmptyLines in receiptScripts.js, as strings because this page is text: change both together.
      let python = dollarsAsRuled(withCurrentPack(page).replace(/<meta http-equiv="Content-Security-Policy"[^>]*>\n/, ""))
        .replace(/<dt>Checked by<\/dt><dd data-fact="judge" data-token="rules">Rules<\/dd>(?=<dt>Rules<\/dt>)/g, "")
        .replace(/<section class="cv-section" data-cv="section"><h2 class="cv-section__title">What you approved<\/h2><div class="cv-section__body"><\/div><\/section>/g, "");
      const c = receiptGolden().cases.find((x) => x.name === g.name && x.audience === g.audience);
      // The unilateral page of a copy made for someone else words it in the third person (#3754), as
      // withOtherSideWords in receiptScripts.js says; as strings because this page is text.
      if (g.kind === "unilateral" && g.audience !== "keep") {
        const escaped = (s) => s.replace(/&/g, "&amp;").replace(/'/g, "&#x27;").replace(/"/g, "&quot;").replace(/</g, "&lt;").replace(/>/g, "&gt;");
        for (const [was, now] of otherSideWords(c.modules[g.kind].model.role)) python = python.split(`>${escaped(was)}<`).join(`>${escaped(now)}<`);
      }
      const start = python.indexOf('<div data-level="L0">');
      const end = python.indexOf("</main>");
      expect(start).toBeGreaterThan(0);
      const { context, env } = caseInputs(c);
      const members = {};
      if (g.kind === "bilateral") {
        const composed = readVerify(g.name).extensions.find((e) => e.kind === "composed/v1").composed;
        for (const m of readBundle(g.name).extensions["composed/v1"].members) {
          if (m.outcome === "artifact") members[m.id] = serializeContext(env.memberContext(m.bundle, m.id));
        }
        expect(Object.keys(members).length).toBe(composed.members.length);
      }
      const headEnd = python.indexOf("</head>");
      const scripted = scriptPage(python.slice(0, headEnd), python.slice(headEnd, start), python.slice(end), g.kind,
        { kind: g.kind, audience: g.audience, depth: "L0", context: serializeContext(context), env: c.env, members });
      const files = { python: join(dir, `golden-${g.name}-py.html`), script: join(dir, `golden-${g.name}-js.html`) };
      // The receipt's own rules (go/receipt/receipt.css: the v0 lines inset like a tile, #895; the halves on the page's
      // background, #896) are the viewer's, and the frozen Python twin never inserts them. The Python page is read under
      // them too, inside a module root as the script's page has (a module root is left out of every path and list), so
      // every element, box and pixel is still compared and both pages follow the same receipt rules.
      const receiptCss = readFileSync(join(ROOT, "go", "receipt", "receipt.css"), "utf8");
      const pythonHeadEnd = python.indexOf("</head>");
      const pythonUnderReceiptRules = python.slice(0, pythonHeadEnd) + `<style id="cv-receipt-css">${receiptCss}</style>` +
        python.slice(pythonHeadEnd, start) + `<div data-receipt-module="capsuleviewer.receipt.${g.kind}/v0">` +
        python.slice(start, end) + "</div>" + python.slice(end);
      writeFileSync(files.python, pythonUnderReceiptRules);
      writeFileSync(files.script, scripted);
      for (const width of [390, 1280]) {
        for (const state of ["closed", "open"]) {
          const label = `receipt-${g.name}-${width}-${state}`;
          const shots = {};
          const layout = {};
          for (const [side, file] of Object.entries(files)) {
            await tab.open(pathToFileURL(file).href, { width, media: "screen" });
            if (side === "script") {
              expect((await settle()).rendered).toBe("true");
              expect(await tab.evaluate(DROP_VIEWER_LINES), `${label}: the viewer's own lines`).toBe(VIEWER_LINES_ON[g.name]);
              await tab.evaluate(UNWRAP_MARKS);
            }
            if (state === "open") await tab.evaluate(OPEN_ALL);
            const settled = await tab.call("Runtime.evaluate", { expression: SETTLE_FOR_SHOT, awaitPromise: true, returnByValue: true });
            expect(settled.result.value, `${label} ${side}: the kit stylesheet applied`).toBe(true);
            layout[side] = await tab.evaluate(LAYOUT);
            shots[side] = await tab.screenshot();
          }
          // The marks themselves change no layout and no pixel: the script's page drawn as it is, marks and wrappers in,
          // against the same page with them taken out.
          await tab.open(pathToFileURL(files.script).href, { width, media: "screen" });
          expect((await settle()).rendered).toBe("true");
          await tab.evaluate(DROP_VIEWER_LINES);
          if (state === "open") await tab.evaluate(OPEN_ALL);
          const markedSettled = await tab.call("Runtime.evaluate", { expression: SETTLE_FOR_SHOT, awaitPromise: true, returnByValue: true });
          expect(markedSettled.result.value, `${label} marked: the kit stylesheet applied`).toBe(true);
          const marked = { layout: await tab.evaluate(LAYOUT_MARKED), shot: await tab.screenshot() };
          expect(marked.layout.elements.length, `${label}: marked element count`).toBe(layout.script.elements.length);
          // Text split into several runs (a word's value in its own span) can shape and round to another width and edge in another
          // font set (CI's differs from a Mac's): less than half a pixel. A shift of a whole pixel, or any style, is a real change.
          expect(elementDifferences(marked.layout.elements, layout.script.elements, 5, MARK_BOX_UNIT), `${label}: boxes and styles the marks change`).toEqual([]);
          expect(marked.layout.text, `${label}: marked text`).toBe(layout.script.text);
          expect(marked.layout.size, `${label}: marked page size`).toEqual(layout.script.size);
          if (createHash("sha256").update(marked.shot).digest("hex") !== createHash("sha256").update(shots.script).digest("hex")) {
            const m = pixelDifference(marked.shot, shots.script);
            expect(m, `${label}: marked screenshot sizes`).not.toBeNull();
            // Text drawn in several runs may be rasterised differently at a run's edge; the text, page size and boxes are equal.
            expect(m.differing / m.total, `${label}: share of pixels the marks change`).toBeLessThanOrEqual(MARK_PIXEL_TOLERANCE);
          }
          expect(layout.script.text, `${label}: text`).toBe(layout.python.text);
          expect(layout.script.size, `${label}: page size`).toEqual(layout.python.size);
          expect(layout.script.elements.length, `${label}: element count`).toBe(layout.python.elements.length);
          const differences = elementDifferences(layout.script.elements, layout.python.elements);
          if (differences.length) {
            const report = `${label}: elements differ in box or computed style (first ${differences.length}):\n  ${differences.join("\n  ")}\n` +
              `  stylesheets: script [${layout.script.sheets.join(", ")}] python [${layout.python.sheets.join(", ")}]`;
            console.warn(report);
            expect.fail(report);
          }
          const digest = (b) => createHash("sha256").update(b).digest("hex");
          if (digest(shots.script) !== digest(shots.python)) {
            const d = pixelDifference(shots.script, shots.python);
            expect(d, `${label}: screenshot sizes`).not.toBeNull();
            console.warn(`${label}: screenshots differ in ${d.differing} of ${d.total} pixels (${d.width}x${d.height}); text, boxes and styles equal`);
            expect(d.differing / d.total, `${label}: share of differing pixels`).toBeLessThanOrEqual(PIXEL_TOLERANCE);
          }
        }
      }
    }, 120000);
  }
});
