// SPDX-License-Identifier: Apache-2.0
/**
 * The structure, word and data checks of capsule-viewer#556 (V2, V5, V6, V7,
 * V9, V10, V11, V12) over every complete emitted page of
 * helpers/one-viewer-pages.ts, opened in headless Chromium from file:// with
 * the network blocked. The checks are helpers/page-structure-checks.ts; this
 * file opens the pages, lists what today's pages break (KNOWN, each with its
 * issue), and proves each check fires on a page built to break it.
 *
 * A violation on a page that KNOWN does not list for it fails, and so does a
 * KNOWN entry the page no longer has: entries match as exact multisets per
 * page and check, so a second violation under a listed one is caught. A
 * template PR deletes the entries it fixes and adds its page's `REQUIRES`
 * (the checks that must apply to it), so losing a marker is a failure.
 * Skipped where there is no Chromium.
 */
import { openFirstFold } from "./helpers/open-first-fold.js";
import { existsSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { chromium, type Browser } from "playwright-core";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import { launchChromium } from "./helpers/hang-ceiling.js";
import { allPages, type PageCase } from "./helpers/one-viewer-pages.js";
import SKELETON from "../src/page-skeleton.json" with { type: "json" };
import {
  ALL_CHECKS,
  applies,
  unescapeJson,
  readSnapshot,
  v10Withheld,
  type PageSnapshot,
} from "./helpers/page-structure-checks.js";
import {
  markRuledSentence,
  RULED_BANNER,
} from "./helpers/ruled-partial-sentence.js";

const executablePath = [
  process.env.AAC_CHROMIUM_PATH,
  chromium.executablePath(),
  "/usr/bin/google-chrome",
  "/usr/bin/google-chrome-stable",
  "/usr/bin/chromium",
  "/usr/bin/chromium-browser",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c !== undefined && c !== "" && existsSync(c));

/**
 * Per page, the checks that must have something to look at (its template's
 * markup). Empty for every page today; a template PR adds its pages here, so
 * a page that drops its badges or count tile fails instead of passing over
 * nothing.
 */
const H1_CARDS = [
  "all-undecided-own",
  "empty-window-shared",
  "neg-counted-shop-purchase-own",
  "neg-currency-free-text",
  "neg-window-not-in-policy",
  "node-own",
  "node-shared",
  "person-card-only",
  "person-own",
  "person-shared",
  "person-shared, graph_closure not answered",
  "small-and-zero-shared",
  "two-currencies-own",
];
// The one History template (#556, #657): the node, Goose and saved Evidence pages carry the same contract markup as
// the owner's. A page that draws no rows (an empty, public-summary, refused, unreadable or failed answer) has no
// badges. V12 is not required: every row these complete pages draw is the builder's, so reads "reported", never
// "passed" (the unit tests in history-view.test.ts hold that a scripted page that ran its checks says "passed, by the
// page" and lists what it ran).
const NODE_PAGES = [
  "goose-advertised-policy",
  "goose-no-checkpoints",
  "goose-policy-empty-stranger-safe",
  "goose-policy-share-deal-half-only",
  "mesh-chain-fails",
  "mesh-empty-sealed",
  "mesh-every-signature",
  "mesh-everything-off",
  "mesh-no-checkpoints",
  "mesh-one-setting-unstated",
  "mesh-peers",
  "mesh-refused",
  "mesh-same-second",
  "mesh-saved-evidence-card",
  "mesh-saved-evidence-service-history",
  "mesh-service-history",
  "mesh-unreadable",
  "mesh-witness-own",
  "mesh-witness-unmarked",
  "mesh-witnessed",
];
// The pages that list a deal draw the badges; every other node page has none.
const NODE_WITH_ROWS = new Set([
  "goose-advertised-policy",
  "mesh-saved-evidence-card",
  "mesh-saved-evidence-service-history",
  "mesh-witnessed",
]);
const NODE_REQUIRES = (n: string): string[] => [
  "V2",
  "V5",
  "V7",
  "V11",
  // A headline or closing line that says a check holds needs that check's row passed (#619).
  "V12",
  ...(NODE_WITH_ROWS.has(n) ? ["V6"] : []),
];
// H1 (#556): the History card's pages carry the contract markup, so structure, badge, word, offline and verifier
// checks have something to look at on every one of them. V9 applies where the page marks a headline count.
const REQUIRES: Record<string, readonly string[]> = Object.fromEntries([
  ...NODE_PAGES.flatMap((n) =>
    ["historyViewDocument", "historyViewHtml"].map((entry) => [
      `${entry} / ${n}`,
      NODE_REQUIRES(n),
    ]),
  ),
  ...H1_CARDS.map((n) => [
    `History card / ${n}`,
    ["V2", "V5", "V6", "V7", "V11", "V12"].concat(
      ["person-own", "node-own"].includes(n) ? ["V9"] : [],
    ),
  ]), // The R1 receipt (x-deal-v1) in every mode with a fixture (#556 step 2): rows, the trust section, badges and the
  // headline are its template's markup. V12 has nothing to check on them: a verifier's pass is ◐ reported, and only a
  // check this page ran is ✓ passed (§3, #581).
  ...[
    "receipt deal/v1 / ruled-dispute",
    "receipt deal/v1 / keep-copy",
    "receipt deal/v1 / counterparty-copy",
    "receipt deal/v1 / view-model/adjudicator-copy",
  ].map((n) => [n, ["V2", "V5", "V6", "V7"]]),
]);
// The contract report (#556, step C): a trust section, rows that open one level.
for (const name of [
  "contract report / result-generic",
  "contract report / result-generic, unsigned",
  "contract report / result-generic-claim-not-carried",
])
  REQUIRES[name] = ["V2", "V5"];
// The Outcomes report (#633): its Show evidence rows name records, never print an id above the trust section.
REQUIRES["contract report / outcome"] = ["V2", "V5"];
// The EU report and the shared copies (#594, #595): nothing above the trust section but plain words.
for (const name of [
  "contract report / eu-groups",
  "contract report / eu-groups, shared copy",
  "contract report / result-generic, shared copy",
])
  REQUIRES[name] = ["V2", "V5"];

/**
 * Per page that is a shared copy, strings its bytes must not carry, each
 * present in the keep copy of the same deal (asserted below). A template PR
 * adds its shared pages (counterparty, adjudicator, the shareable card).
 */
const WITHHELD: Record<string, { keep: string; strings: readonly string[] }> = {
  // H1: the shareable card carries counts only; its holder's deal ids stay in the holder's own copy.
  "History card / person-shared": {
    keep: "History card / person-own",
    strings: ["deal-01", "deal-02", "deal-03", "deal-08"],
  },
  "History card / node-shared": {
    keep: "History card / node-own",
    strings: ["deal-01", "deal-02", "deal-03", "deal-08"],
  },
  // The shared report copies (#595): scoped to the root's disclosures, so the
  // sealed reports' own words (the judge's note) are in the holder's copy only.
  "contract report / eu-groups, shared copy": {
    keep: "contract report / eu-groups",
    strings: ["Manufactured urgency observed in the agent's phrasing."],
  },
};

const ISSUE = "https://github.com/action-state-group/capsule-viewer/issues/556";
/** What today's pages break, per page and violation id (one entry per occurrence). */
const KNOWN: { page: string; violation: string; issue: string }[] = [];

/** Open a page offline from file:// and read it, every `details` opened first. */
async function snapshotOf(
  browser: Browser,
  directory: string,
  name: string,
  html: string,
  drawn = true,
  noWebCrypto = false,
): Promise<PageSnapshot> {
  const file = join(directory, `${name.replace(/[^a-z0-9]+/giu, "-")}.html`);
  writeFileSync(file, html);
  const context = await browser.newContext();
  const requests: string[] = [];
  await context.route("**/*", (route) => {
    const url = route.request().url();
    if (/^(?:file|data|blob):/u.test(url)) return route.continue();
    requests.push(url);
    return route.abort();
  });
  await context.setOffline(true);
  try {
    const page = await context.newPage();
    await page.addInitScript(openFirstFold);
    // The fixture's browser, as the acceptance test opens it (a capability-negative case).
    if (noWebCrypto)
      await page.addInitScript(() => {
        Object.defineProperty(globalThis, "crypto", { value: undefined });
      });
    page.on("request", (r) => {
      if (!/^(?:file|data|blob):/u.test(r.url())) requests.push(r.url());
    });
    await page.goto(`file://${file}`);
    if (drawn)
      await page.evaluate(
        () => (globalThis as unknown as { __drawn?: Promise<void> }).__drawn,
      );
    // Layers the runtime builds on opening are read open: a closed row hides nothing from a check.
    await page.evaluate(() => {
      for (let i = 0; i < 4; i++)
        for (const d of document.querySelectorAll("details")) {
          d.open = true;
          d.dispatchEvent(new Event("toggle"));
        }
    });
    await page.evaluate(markRuledSentence, RULED_BANNER);
    const read = await page.evaluate(readSnapshot, html);
    return { ...read, fileBytes: html, requests: [...new Set(requests)] };
  } finally {
    await context.close();
  }
}

/** Every violation of every check on a snapshot, as `<check>:<id>` strings (sorted). */
function violationsOf(s: PageSnapshot): string[] {
  return Object.values(ALL_CHECKS)
    .flatMap((check) => check(s))
    .sort();
}

const synthetic = (body: string, head = ""): string =>
  `<!doctype html><html><head><meta charset="utf-8">${head}</head><body>${body}</body></html>`;

describe.skipIf(executablePath === undefined)(
  "structure, word and data checks over complete pages (#556 V2 V5 V6 V7 V9 V10 V11 V12)",
  () => {
    let browser: Browser;
    let directory = "";
    beforeAll(async () => {
      directory = mkdtempSync(join(tmpdir(), "cv-structure-"));
      browser = await launchChromium({ executablePath: executablePath! });
    });
    afterAll(async () => {
      await browser?.close();
      if (directory !== "") rmSync(directory, { recursive: true, force: true });
    });

    const open = (html: string) =>
      snapshotOf(browser, directory, "synthetic", html, false);

    describe("each check fires on a page built to break it, and passes its good twin", () => {
      it("a mark the page carries itself hides nothing", async () => {
        const marked = await open(
          synthetic("<p data-ruled-sentence>capsulectl</p>"),
        );
        const plain = await open(synthetic("<p>capsulectl</p>"));
        expect(violationsOf(marked)).toEqual(violationsOf(plain));
      });

      it("V13: the closing line is the last text on the page", async () => {
        const ok = await open(
          synthetic(
            "<p>Rows</p><details><p data-close>It proves this.</p></details>",
          ),
        );
        expect(ALL_CHECKS.V13!(ok)).toEqual([]);
        expect(applies("V13", ok)).toBe(true);
        const bad = await open(
          synthetic(
            "<p data-close>It proves this.</p><section><h2>How this page was checked</h2><p>Verification</p></section>",
          ),
        );
        expect(ALL_CHECKS.V13!(bad)).toEqual([
          'V13:closing line "It proves this." is not the last text',
        ]);
        // A page with no closing line has nothing to check.
        expect(applies("V13", await open(synthetic("<p>x</p>")))).toBe(false);
      });

      it("V2: a row opens one level; nothing is deeper than two", async () => {
        const ok = await open(
          synthetic(
            "<div data-row><details><summary>Row</summary><p>x</p></details></div><details><summary>A</summary><details><summary>B</summary>x</details></details>",
          ),
        );
        expect(ALL_CHECKS.V2!(ok)).toEqual([]);
        expect(applies("V2", ok)).toBe(true);
        const nestedRow = await open(
          synthetic(
            "<div data-row><details><summary>Row</summary><details><summary>Inner</summary>x</details></details></div>",
          ),
        );
        expect(ALL_CHECKS.V2!(nestedRow)).toEqual([
          "V2:row details at level 2 (Inner)",
        ]);
        // Rows that nest: the outer row holds a second level.
        const nestedRows = await open(
          synthetic(
            "<details data-row><summary>Outer</summary><details data-row><summary>Inner</summary>x</details></details>",
          ),
        );
        expect(ALL_CHECKS.V2!(nestedRows)).toEqual([
          "V2:row details at level 2 (Inner)",
        ]);
        const three = await open(
          synthetic(
            "<details><summary>A</summary><details><summary>B</summary><details><summary>C</summary>x</details></details></details>",
          ),
        );
        expect(ALL_CHECKS.V2!(three)).toEqual(["V2:details at level 3 (C)"]);
      });

      it("V5: the first screen's evidence fold and its print copy are skipped, a value repeated on the open page is not (#3307)", async () => {
        const value = "capsulectl verify abcdef0123456789abcdef";
        const trust =
          '<section data-section="trust"><h2>How you can trust this receipt</h2></section>';
        const folded = `<details class="cv-first-fold" data-first-fold="evidence"><summary>Evidence</summary><div class="cv-first-receipt">${value}</div></details><div class="cv-first-receipt cv-first-print">${value}</div>`;
        const skipped = await open(synthetic(`${folded}${trust}`));
        expect(ALL_CHECKS.V5!(skipped)).toEqual([]);
        const repeated = await open(
          synthetic(`${folded}<p>${value}</p>${trust}`),
        );
        expect(ALL_CHECKS.V5!(repeated)).toEqual([
          'V5:tool name "capsulectl" above the trust section',
          'V5:hex run "abcdef0123456789abcd" above the trust section',
        ]);
      });

      it("V5: nothing a reader should not see above the trust section", async () => {
        const trust =
          '<section data-section="trust"><h2>How you can trust this receipt</h2>capsulectl verify abcdef0123456789abcdef #12 x-deal-v1</section>';
        const ok = await open(synthetic(`<p>You bought a lamp.</p>${trust}`));
        expect(ALL_CHECKS.V5!(ok)).toEqual([]);
        for (const [text, id] of [
          ["Checked by capsulectl", 'V5:tool name "capsulectl"'],
          ["Seal 0123456789abcdef0123", 'V5:hex run "0123456789abcdef0123'],
          [
            "id sha256_0123456789abcdef0123456789abcdef",
            'V5:hex run "0123456789abcdef0123',
          ],
          ["See #548", 'V5:"#548"'],
          ["Kind x-deal-v1", 'V5:record-kind token "x-deal-v1"'],
          [
            "not checked (producer_signature_unclaimed)",
            'V5:finding token "producer_signature_unclaimed"',
          ],
          ["generated 2026-09-16T00:00:00Z", 'V5:bare time "2026-09-16T00:00"'],
        ] as const) {
          const bad = await open(synthetic(`<p>${text}</p>${trust}`));
          expect(ALL_CHECKS.V5!(bad)[0], text).toContain(id);
        }
        // A long number is not a hash.
        expect(
          ALL_CHECKS.V5!(
            await open(synthetic(`<p>Paid 1000000000000000 msat</p>${trust}`)),
          ),
        ).toEqual([]);
        // Inside a closed layer above the trust section still counts (a reader opens it).
        const closed = await open(
          synthetic(
            `<details><summary>More</summary>capsulectl</details>${trust}`,
          ),
        );
        expect(ALL_CHECKS.V5!(closed)).toHaveLength(1);
        // No marker: the heading is found by its words.
        const heading = await open(
          synthetic("<p>capsulectl</p><h2>How you can trust this receipt</h2>"),
        );
        expect(ALL_CHECKS.V5!(heading)).toHaveLength(1);
        // No trust section at all: nothing to check, said so.
        expect(applies("V5", await open(synthetic("<p>x</p>")))).toBe(false);
      });

      it("V6: each badge equals its trust row; the contract is itself checked", async () => {
        const row = (id: string, state: string) =>
          `<li data-trust-row="${id}" data-state="${state}" data-by="page"></li>`;
        const ok = await open(
          synthetic(
            `<b data-badge="signed" data-state="passed"></b><ul>${row("signed", "passed")}</ul>`,
          ),
        );
        expect(ALL_CHECKS.V6!(ok)).toEqual([]);
        const differs = await open(
          synthetic(
            `<b data-badge="signed" data-state="passed"></b><ul>${row("signed", "reported")}</ul>`,
          ),
        );
        expect(ALL_CHECKS.V6!(differs)).toEqual([
          "V6:badge signed is passed, its trust row is reported",
        ]);
        const dangling = await open(
          synthetic('<b data-badge="witnessed" data-state="passed"></b>'),
        );
        expect(ALL_CHECKS.V6!(dangling)).toEqual([
          "V6:badge witnessed has no trust row",
        ]);
        const malformed = await open(
          synthetic(
            `<b data-badge="signed" data-state="ok"></b><ul>${row("signed", "passed")}${row("signed", "passed")}</ul>`,
          ),
        );
        expect([...ALL_CHECKS.C!(malformed)].sort()).toEqual([
          'C:badge signed state "ok"',
          "C:duplicate trust row signed",
        ]);
      });

      // A fact (an absence on the holder's own copy, #1027) is a badge with no row: it names the trust section's one fact
      // line of its id, and both say the same words (#1034).
      it("V6: a fact badge names its fact line, in the same words; a fact is never a trust row's state", async () => {
        const badge = (words: string) =>
          `<b data-badge="countersigned" data-state="fact"><span data-fact-words="countersigned">${words}</span></b>`;
        const line = (words: string) =>
          `<section data-section="trust"><p data-trust-fact="countersigned"><span data-fact-words="countersigned">${words}</span></p></section>`;
        const ok = await open(
          synthetic(badge("No countersignature") + line("No countersignature")),
        );
        expect(ALL_CHECKS.V6!(ok)).toEqual([]);
        expect(ALL_CHECKS.C!(ok)).toEqual([]);
        const differs = await open(
          synthetic(badge("None here") + line("No countersignature")),
        );
        expect(ALL_CHECKS.V6!(differs)).toEqual([
          'V6:badge countersigned says "None here", its fact line "No countersignature"',
        ]);
        const empty = await open(synthetic(badge("") + line("")));
        expect(ALL_CHECKS.V6!(empty)).toEqual([
          'V6:badge countersigned says "", its fact line ""',
        ]);
        // A fact line outside the trust section is not the trust section's fact line.
        const outside = await open(
          synthetic(
            badge("No countersignature") +
              '<p data-trust-fact="countersigned"><span data-fact-words="countersigned">No countersignature</span></p>',
          ),
        );
        // It is not the trust section's, so the badge stands alone, as on the deal receipt.
        expect(ALL_CHECKS.V6!(outside)).toEqual([]);
        // The deal receipt draws a fact badge and no fact line: the strip says it once (hand run 0.36.0, F1).
        const noLine = await open(synthetic(badge("No countersignature")));
        expect(ALL_CHECKS.V6!(noLine)).toEqual([]);
        // A witness badge that is not checked has no row only where its tip says so plainly: an audit copy's, a named
        // witness's or a missing tip leaves a row (or its tip) to be drawn.
        const witness = (tip: string) =>
          `<b data-badge="witnesses" data-state="not-checked"><button aria-controls="w"></button></b>${
            tip === ""
              ? ""
              : `<div id="w" data-tip-for="witnesses">${tip}</div>`
          }`;
        expect(
          ALL_CHECKS.V6!(
            await open(
              synthetic(witness("Witness time-stamp: not checked here")),
            ),
          ),
        ).toEqual([]);
        for (const tip of [
          "Witness time-stamp: left out of this copy",
          "Witness time-stamp from Example Witness: not checked here",
          "",
        ])
          expect(
            ALL_CHECKS.V6!(await open(synthetic(witness(tip)))),
            tip,
          ).toEqual(["V6:badge witnesses has no trust row"]);
        // A shared copy's absent countersignature has no row only where the circle's tip says "Not countersigned".
        const counter = (tip: string) =>
          `<b data-badge="countersigned" data-state="not-checked"><button aria-controls="c"></button></b><div id="c" data-tip-for="countersigned">${tip}</div>`;
        expect(
          ALL_CHECKS.V6!(
            await open(
              synthetic(
                counter(
                  "Not countersigned A countersignature is a separate signature.",
                ),
              ),
            ),
          ),
        ).toEqual([]);
        expect(
          ALL_CHECKS.V6!(await open(synthetic(counter("Not checked here")))),
        ).toEqual(["V6:badge countersigned has no trust row"]);
        // Two receipts on one page: each badge reads its own tip, by aria-controls, never the first of the same name.
        const own = (id: string, state: string, tip: string) =>
          `<li data-badge="witnesses" data-state="${state}"><button aria-controls="${id}"></button></li><div id="${id}" data-tip-for="witnesses">${tip}</div>`;
        expect(
          ALL_CHECKS.V6!(
            await open(
              synthetic(
                own(
                  "a",
                  "not-checked",
                  "Witness time-stamp: not checked here",
                ) +
                  own(
                    "b",
                    "not-checked",
                    "Witness time-stamp: left out of this copy",
                  ),
              ),
            ),
          ),
        ).toEqual(["V6:badge witnesses has no trust row"]);
        // Two fact lines of one id are still a defect.
        const twice = await open(
          synthetic(
            badge("No countersignature") +
              line("No countersignature").replace(
                "</section>",
                '<p data-trust-fact="countersigned"><span data-fact-words="countersigned">No countersignature</span></p></section>',
              ),
          ),
        );
        expect(ALL_CHECKS.V6!(twice)).toEqual([
          "V6:badge countersigned is a fact with 2 fact lines",
        ]);
        const both = await open(
          synthetic(
            badge("No countersignature") +
              line("No countersignature") +
              '<ul><li data-trust-row="countersigned" data-state="not-checked" data-by="page"></li></ul>',
          ),
        );
        expect(ALL_CHECKS.V6!(both)).toEqual([
          "V6:badge countersigned is a fact, but its trust row is there too",
        ]);
        const factRow = await open(
          synthetic(
            '<ul><li data-trust-row="countersigned" data-state="fact" data-by="page"></li></ul>',
          ),
        );
        expect(ALL_CHECKS.C!(factRow)).toEqual([
          'C:trust row countersigned state "fact"',
        ]);
      });

      it("V7: the never words, in closed layers and across inline elements; Sold and Agreement: started only as the headline", async () => {
        expect(
          ALL_CHECKS.V7!(await open(synthetic("<p>Both sides signed.</p>"))),
        ).toEqual([]);
        const closed = await open(
          synthetic("<details><summary>x</summary>Second signature</details>"),
        );
        expect(ALL_CHECKS.V7!(closed)).toEqual(['V7:"Second signature"']);
        const split = await open(
          synthetic("<p>Seller's <b>copy</b> matches</p>"),
        );
        expect(ALL_CHECKS.V7!(split)).toEqual(['V7:"Seller\'s copy matches"']);
        const proves = await open(
          synthetic("<p>It proves it existed before any dispute.</p>"),
        );
        expect(ALL_CHECKS.V7!(proves)).toEqual([
          'V7:"proves it existed before any dispute"',
        ]);
        const started = await open(
          synthetic("<h1 data-headline>Agreement: started</h1>"),
        );
        expect(ALL_CHECKS.V7!(started)).toEqual([
          'V7:"Agreement: started" as the headline',
        ]);
        const sold = await open(
          synthetic('<h1 data-headline data-outcome="ruled not met">Sold</h1>'),
        );
        expect(ALL_CHECKS.V7!(sold)).toEqual(['V7:"Sold" beside a ruled deal']);
        // The witness is named once, in full, then "the witness" (#607).
        const named = await open(
          synthetic(
            "<p>Action State's witness (witness.agentactioncapsule.org) stamped it.</p><p>The witness checked it.</p>",
          ),
        );
        expect(ALL_CHECKS.V7!(named)).toEqual([]);
        const twice = await open(
          synthetic(
            "<p>Action State's witness (witness.agentactioncapsule.org) stamped it.</p><p>Action State's witness (witness.agentactioncapsule.org) checked it.</p>",
          ),
        );
        expect(ALL_CHECKS.V7!(twice)).toEqual([
          'V7:"Action State\'s witness" said more than once',
          "V7:the witness's domain said more than once",
        ]);
        // Two different witnesses are each said in full every time, so neither is held to once.
        const two = await open(
          synthetic(
            `<p><span data-witness-mention data-witness-name="Action State's witness">Action State's witness (witness.agentactioncapsule.org)</span> and <span data-witness-mention data-witness-name="Other">Other</span></p><p><span data-witness-mention data-witness-name="Action State's witness">Action State's witness (witness.agentactioncapsule.org)</span> again.</p>`,
          ),
        );
        expect(ALL_CHECKS.V7!(two)).toEqual([]);
        // "Sold" for a deal that was not ruled is not this check's.
        expect(
          ALL_CHECKS.V7!(
            await open(
              synthetic('<h1 data-headline data-outcome="met">Sold</h1>'),
            ),
          ),
        ).toEqual([]);
      });

      it("V9: the headline count excludes sample rows, which say not counted", async () => {
        const ok = await open(
          synthetic(
            '<p data-headline-count="2"></p><div data-row>a</div><div data-row>b</div><div data-row data-sample>c, not counted</div>',
          ),
        );
        expect(ALL_CHECKS.V9!(ok)).toEqual([]);
        const counted = await open(
          synthetic(
            '<p data-headline-count="3"></p><div data-row>a</div><div data-row>b</div><div data-row data-sample>c, not counted</div>',
          ),
        );
        expect(ALL_CHECKS.V9!(counted)).toEqual([
          "V9:headline count 3, 2 non-sample rows",
        ]);
        // The count in the text of an empty attribute; a non-number is a violation.
        const empty = await open(
          synthetic(
            "<p data-headline-count>2</p><div data-row>a</div><div data-row data-sample>b, not counted</div>",
          ),
        );
        expect(ALL_CHECKS.V9!(empty)).toEqual([
          "V9:headline count 2, 1 non-sample rows",
        ]);
        const nan = await open(
          synthetic('<p data-headline-count="many"></p><div data-row>a</div>'),
        );
        expect(ALL_CHECKS.V9!(nan)).toEqual([
          "V9:headline count is not a number",
        ]);
        expect(applies("V9", nan)).toBe(true);
        const silent = await open(
          synthetic("<div data-row data-sample>a sample deal</div>"),
        );
        expect(ALL_CHECKS.V9!(silent)).toEqual([
          'V9:sample row without "not counted" (a sample deal)',
        ]);
      });

      it("V10: a withheld string in the bytes, raw, as a JSON escape or as an entity", async () => {
        const page = (body: string) => open(synthetic(body));
        const clean = await page("<p>Shared copy</p>");
        expect(v10Withheld(clean, ["Rowan"])).toEqual([]);
        for (const leak of [
          '<script type="application/json">{"n":"Rowan"}</script>',
          '<script type="application/json">{"n":"\\u0052owan"}</script>',
          "<p>&#82;owan</p>",
          "<p>&#x52;owan</p>",
          "<p>&#X52;owan</p>",
          "<p>&#82owan</p>",
        ]) {
          const bad = await page(leak);
          expect(v10Withheld(bad, ["Rowan"]), leak).toHaveLength(1);
        }
        expect(
          v10Withheld(await page("<p>Jos&eacute;</p>"), ["José"]),
        ).toHaveLength(1);
        expect(
          v10Withheld(await page("<p>Jos&eacute</p>"), ["José"]),
        ).toHaveLength(1);
        expect(unescapeJson("a \\u00e9 b")).toBe("a é b");
      });

      it("V11: a request or a remote reference fails; a file:// page with neither passes", async () => {
        const ok = await open(synthetic("<p>x</p>"));
        expect(ALL_CHECKS.V11!(ok)).toEqual([]);
        const bad = await open(
          synthetic(
            '<img src="https://example.invalid/a.png"><a href="//example.invalid/">x</a>',
          ),
        );
        const out = ALL_CHECKS.V11!(bad);
        expect(out.filter((v) => v.startsWith("V11:remote"))).toHaveLength(2);
        const spaced = await open(
          synthetic(
            '<a href=" https://example.invalid/">x</a><form action="HTTP://example.invalid/"></form><a href="#top">y</a><a href="mailto:a@b.c">z</a>',
          ),
        );
        expect(ALL_CHECKS.V11!(spaced)).toHaveLength(2);
        expect(out.filter((v) => v.startsWith("V11:request"))).toHaveLength(1);
      });

      it("V12: passed means this page ran it, or its named verifier answered pass", async () => {
        const row = (id: string, by: string | null) =>
          `<li data-trust-row="${id}" data-state="passed"${by === null ? "" : ` data-by="${by}"`}></li>`;
        const checks = (cap: string) =>
          `<ul data-checks="page"><li data-check="closure"></li></ul><ul data-checks="capsulectl">${cap}</ul>`;
        const ok = await open(
          synthetic(
            `${checks('<li data-check="capsulectl-witnesses" data-check-status="pass"></li>')}${row("closure", "page")}${row("witnesses", "capsulectl")}`,
          ),
        );
        expect(ALL_CHECKS.V12!(ok)).toEqual([]);
        expect(applies("V12", ok)).toBe(true);
        const notRun = await open(
          synthetic(`${checks("")}${row("signatures", "page")}`),
        );
        expect(ALL_CHECKS.V12!(notRun)).toEqual([
          'V12:signatures passed "by the page", which did not run it',
        ]);
        const nobody = await open(
          synthetic(`${checks("")}${row("closure", null)}`),
        );
        expect(ALL_CHECKS.V12!(nobody)).toEqual([
          "V12:closure passed with no one named as having run it",
        ]);
        const other = await open(
          synthetic(
            `${checks('<li data-check="capsulectl-witnesses" data-check-status="pass"></li>')}${row("witnesses", "unrelated-verifier")}`,
          ),
        );
        expect(ALL_CHECKS.V12!(other)).toEqual([
          "V12:witnesses passed by unrelated-verifier, who has no answer list on the page",
        ]);
        const withheld = await open(
          synthetic(
            `${checks('<li data-check="capsulectl-witnesses" data-check-status="withheld"></li>')}${row("witnesses", "capsulectl")}`,
          ),
        );
        expect(ALL_CHECKS.V12!(withheld)).toEqual([
          "V12:witnesses passed by capsulectl, whose answer is withheld",
        ]);
      });

      it("V12: a headline or closing line that says a check holds needs that check's row passed (#619)", async () => {
        const row = (id: string, state: string, by = "page") =>
          `<li data-trust-row="${id}" data-state="${state}" data-by="${by}"></li>`;
        const line = (where: "headline" | "closing", needs: string) =>
          where === "headline"
            ? `<p data-headline="" data-claims="${needs}">x</p>`
            : `<p data-history="closing" data-claims="${needs}">x</p>`;
        const ran =
          '<ul data-checks="page"><li data-check="a"></li><li data-check="b"></li></ul>';
        // The claim's own row is passed: nothing to report.
        const ok = await open(
          synthetic(`${ran}${row("a", "passed")}${line("headline", "a")}`),
        );
        expect(ALL_CHECKS.V12!(ok)).toEqual([]);
        expect(applies("V12", ok)).toBe(true);
        // A line that claims nothing still means V12 applies, and passes.
        const none = await open(
          synthetic(
            `${row("a", "reported", "builder")}${line("headline", "")}`,
          ),
        );
        expect(ALL_CHECKS.V12!(none)).toEqual([]);
        expect(applies("V12", none)).toBe(true);
        // The old behaviour: the headline says a check holds while its row is only reported.
        const old = await open(
          synthetic(
            `${row("a", "reported", "builder")}${line("headline", "a")}`,
          ),
        );
        expect(ALL_CHECKS.V12!(old)).toEqual([
          "V12:the headline says a holds, but its row is not passed",
        ]);
        // An unrelated passed row does not carry the claim.
        const unrelated = await open(
          synthetic(
            `${ran}${row("b", "passed")}${row("a", "reported", "builder")}${line("closing", "a b")}`,
          ),
        );
        expect(ALL_CHECKS.V12!(unrelated)).toEqual([
          "V12:the closing says a holds, but its row is not passed",
        ]);
        // A claim with no row at all fails too.
        const missing = await open(synthetic(line("closing", "zzz")));
        expect(ALL_CHECKS.V12!(missing)).toEqual([
          "V12:the closing says zzz holds, but its row is not passed",
        ]);
      });

      it("V12: a row reported from capsulectl needs its answer to be a pass (#631)", async () => {
        const reported =
          '<li data-trust-row="graph_closure" data-state="reported" data-by="capsulectl"></li>';
        const withAnswer = (st: string) =>
          `<ul data-checks="capsulectl"><li data-check="capsulectl-graph_closure" data-check-status="${st}"></li></ul>`;
        const ok = await open(synthetic(`${withAnswer("pass")}${reported}`));
        expect(ALL_CHECKS.V12!(ok)).toEqual([]);
        expect(applies("V12", ok)).toBe(true);
        const bad = await open(
          synthetic(`${withAnswer("withheld")}${reported}`),
        );
        expect(ALL_CHECKS.V12!(bad)).toEqual([
          "V12:graph_closure reported from capsulectl, whose answer is withheld",
        ]);
      });

      it("a second violation under a KNOWN one is caught (entries are exact multisets)", () => {
        const found = [
          "V2:details at level 3 (C)",
          "V2:details at level 3 (D)",
        ];
        const known = ["V2:details at level 3 (C)"];
        expect(sameMultiset(found, known)).toBe(false);
        expect(sameMultiset(found, [...known, found[1]!])).toBe(true);
      });
    });

    // #1282 slice 5: the deal receipt and History draw the five blocks of
    // src/page-skeleton.json, in its order, at a laptop and a phone width.
    // The report is not listed: its own regions are changed by the other slices.
    describe("the page skeleton (#1282): header, answer, trust, body, proofs", () => {
      const SKELETON_PAGES = [
        "receipt deal/v1 / keep-copy",
        "receipt deal/v1 / ruled-dispute",
        "historyViewHtml / mesh-saved-evidence-service-history",
      ];
      for (const name of SKELETON_PAGES)
        for (const width of [1180, 393])
          it(`${name} at ${width} px draws every block once, in order`, async () => {
            const c = (await allPages()).find((p) => p.name === name);
            if (c === undefined) throw new Error(`no page ${name}`);
            const file = join(directory, `skeleton-${width}.html`);
            writeFileSync(file, await c.html());
            const context = await browser.newContext({
              viewport: { width, height: 900 },
            });
            try {
              const page = await context.newPage();
              await page.addInitScript(openFirstFold);
              await page.goto(`file://${file}`);
              await page.evaluate(
                () =>
                  (globalThis as unknown as { __drawn?: Promise<void> })
                    .__drawn,
              );
              const seen = await page.evaluate((attribute) => {
                return [...document.querySelectorAll(`[${attribute}]`)].map(
                  (e) => ({
                    id: e.getAttribute(attribute) ?? "",
                    text: ((e as HTMLElement).innerText ?? "").trim(),
                    trust: e.querySelector('[data-section="trust"]') !== null,
                    disclosure: e.querySelector("details") !== null,
                    // A wrapper adds no box of its own, so its first child's.
                    top: (e.firstElementChild ?? e).getBoundingClientRect().top,
                    right: (e.firstElementChild ?? e).getBoundingClientRect()
                      .right,
                  }),
                );
              }, SKELETON.attribute);
              expect(
                seen.map((b) => b.id),
                `${name}: the blocks, in document order`,
              ).toEqual(SKELETON.blocks.map((b) => b.id));
              for (const want of SKELETON.blocks) {
                const got = seen.find((b) => b.id === want.id)!;
                for (const r of want.requires) {
                  if (r === "text") expect(got.text, want.id).not.toBe("");
                  if (r === "trust-section")
                    expect(got.trust, want.id).toBe(true);
                  if (r === "disclosure")
                    expect(got.disclosure, want.id).toBe(true);
                }
                expect(
                  got.right,
                  `${want.id} stays inside the page`,
                ).toBeLessThanOrEqual(width + 1);
              }
              const tops = seen.map((b) => b.top);
              expect(tops, "each block starts below the one before it").toEqual(
                [...tops].sort((x, y) => x - y),
              );
            } finally {
              await context.close();
            }
          });
    });

    it("every complete page: no violation but today's KNOWN ones, its required checks apply, shared copies carry no withheld string", async () => {
      const pages = await allPages();
      const snapshots = new Map<string, PageSnapshot>();
      const unexpected: string[] = [];
      for (const c of pages) {
        const s = await snapshotOf(
          browser,
          directory,
          c.name,
          await c.html(),
          true,
          c.noWebCrypto === true,
        );
        snapshots.set(c.name, s);
        const found = [
          ...violationsOf(s),
          ...v10Withheld(s, WITHHELD[c.name]?.strings ?? []),
        ].sort();
        const known = KNOWN.filter((k) => k.page === c.name).map(
          (k) => k.violation,
        );
        if (!sameMultiset(found, known))
          unexpected.push(
            `${c.name}\n    found: [${found.join(" | ")}]\n    KNOWN: [${known.join(" | ")}]`,
          );
        for (const id of REQUIRES[c.name] ?? [])
          if (!applies(id, s))
            unexpected.push(`${c.name}: ${id} has nothing to check on it`);
      }
      // A KNOWN, REQUIRES or WITHHELD entry naming no page is a stale entry.
      const names = new Set(pages.map((p: PageCase) => p.name));
      for (const k of KNOWN)
        if (!names.has(k.page))
          unexpected.push(`KNOWN names no page: ${k.page}`);
      for (const n of Object.keys(REQUIRES))
        if (!names.has(n)) unexpected.push(`REQUIRES names no page: ${n}`);
      for (const [n, w] of Object.entries(WITHHELD)) {
        if (!names.has(n)) unexpected.push(`WITHHELD names no page: ${n}`);
        const keep = snapshots.get(w.keep);
        if (keep === undefined)
          unexpected.push(`WITHHELD keep page missing: ${w.keep}`);
        else if (w.strings.length === 0)
          unexpected.push(`WITHHELD for ${n} has no strings`);
        else
          for (const str of w.strings)
            if (!keep.fileBytes.includes(str))
              unexpected.push(
                `WITHHELD "${str}" is not in its keep page ${w.keep}`,
              );
      }
      expect(unexpected, unexpected.join("\n")).toEqual([]);
    });
  },
);

function sameMultiset(a: readonly string[], b: readonly string[]): boolean {
  return JSON.stringify([...a].sort()) === JSON.stringify([...b].sort());
}
