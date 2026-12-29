// SPDX-License-Identifier: BSD-3-Clause
// @vitest-environment jsdom
/**
 * capsule-viewer#1283: the visible depth control. Summary shows level 0,
 * Review levels 0 and 1, Audit every level; a closed level stays in the
 * document, a link or reveal into it opens it first, the banner and the
 * strip are never hidden, and a shared `?depth=` address opens at the same
 * view. Toggles name what they open.
 */
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { beforeEach, describe, expect, it } from "vitest";
import { renderEvidenceGraph } from "./helpers/eu-pack.js";
import { installDepthControl } from "../src/report-front.js";
import { revealRecord } from "../src/report-levels.js";
import { FIXED_TRUST } from "./helpers/contract-report-page-vectors.js";
import { CORE_STRIP_CSS } from "../src/core-strip.js";

const testdata = (name: string): Record<string, unknown> =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", name), "utf8"),
  ) as Record<string, unknown>;

// The airline week is the Outcomes report: its one navigation replaces the
// toggle (#2416 F), so only the EU AI Act week carries the control.
const FIXTURES = ["eu-case-set-week"] as const;

async function page(
  fixture: (typeof FIXTURES)[number] | "airline-case-set-week",
  extra: Record<string, unknown> = {},
): Promise<HTMLElement> {
  const root = document.createElement("main");
  document.body.append(root);
  await renderEvidenceGraph(
    testdata(`${fixture}.bundle.json`),
    root,
    undefined,
    { trust: FIXED_TRUST, ...testdata(`${fixture}.options.json`), ...extra },
  );
  return root;
}

const renderOutcomes = (): Promise<HTMLElement> =>
  page("airline-case-set-week");

const control = (root: HTMLElement): HTMLElement =>
  root.querySelector<HTMLElement>("[data-depth-control]")!;
const button = (root: HTMLElement, name: string): HTMLButtonElement =>
  [...control(root).querySelectorAll("button")].find(
    (b) => b.textContent === name,
  )!;
const region = (root: HTMLElement, name: string): HTMLElement =>
  root.querySelector<HTMLElement>(`[data-region="${name}"]`)!;

beforeEach(() => {
  document.body.replaceChildren();
  window.history.replaceState({}, "", "/");
});

describe("the Outcomes report has no depth control (#2416 F)", () => {
  it("the airline week draws its navigation and no Summary / Review / Audit toggle", async () => {
    const root = await renderOutcomes();
    expect(root.querySelector('[data-page="outcome-report"]')).not.toBeNull();
    expect(root.querySelector(".cv-nav")).not.toBeNull();
    expect(root.querySelector("[data-depth-control]")).toBeNull();
  });
});

describe.each(FIXTURES)("depth control on %s", (fixture) => {
  it("names three views, first after the strip's identity line, with every level shown by default", async () => {
    const root = await page(fixture);
    const names = [...control(root).querySelectorAll("button")].map(
      (b) => b.textContent,
    );
    expect(names).toEqual(["Summary", "Review", "Audit"]);
    expect(button(root, "Audit").getAttribute("aria-pressed")).toBe("true");
    expect(region(root, "L1").hidden).toBe(false);
    expect(region(root, "L2").hidden).toBe(false);
    // Keyboard and screen-reader order: the control comes before the level-1 content it governs.
    expect(
      control(root).compareDocumentPosition(region(root, "L1")) &
        Node.DOCUMENT_POSITION_FOLLOWING,
    ).toBeTruthy();
  });

  it("Summary closes levels 1 and 2 on screen but keeps them in the document; Review closes level 2 only", async () => {
    const root = await page(fixture);
    button(root, "Summary").click();
    expect(region(root, "L1").hidden).toBe(true);
    expect(region(root, "L2").hidden).toBe(true);
    expect(region(root, "L1").isConnected).toBe(true);
    // The sheet of rules and conversations a module draws after the strip is Review's, so Summary closes it too.
    const sheet = root.querySelector<HTMLElement>('[data-region="L0-sheet"]')!;
    expect(sheet.hidden).toBe(true);
    // The strip, its counts and the banner are never closed.
    for (const sel of ["[data-core-strip]", "[data-verify]"]) {
      const node = root.querySelector<HTMLElement>(sel)!;
      expect(node.closest("[hidden]")).toBeNull();
    }
    expect(button(root, "Summary").getAttribute("aria-pressed")).toBe("true");
    button(root, "Review").click();
    expect(sheet.hidden).toBe(false);
    expect(region(root, "L1").hidden).toBe(false);
    expect(region(root, "L2").hidden).toBe(true);
    button(root, "Audit").click();
    expect(region(root, "L2").hidden).toBe(false);
  });

  it("says under the control what the chosen view shows, so a closed level is never silent", async () => {
    const root = await page(fixture);
    const hint = (): string =>
      control(root).querySelector("[data-depth-hint]")!.textContent!;
    button(root, "Summary").click();
    expect(hint()).toMatch(/Review adds the rules and conversations/u);
    button(root, "Review").click();
    expect(hint()).toMatch(/Audit adds the records and proofs/u);
  });

  it("print shows every level, then the chosen view comes back", async () => {
    const root = await page(fixture);
    button(root, "Summary").click();
    window.dispatchEvent(new Event("beforeprint"));
    expect(region(root, "L1").hidden).toBe(false);
    expect(region(root, "L2").hidden).toBe(false);
    window.dispatchEvent(new Event("afterprint"));
    expect(region(root, "L1").hidden).toBe(true);
  });

  it("a reveal into a closed level opens the view that shows it, so a record link on Summary lands", async () => {
    const root = await page(fixture);
    button(root, "Summary").click();
    const record = root.querySelector<HTMLElement>("[id^='record-']")!;
    revealRecord(root, record.id.slice("record-".length));
    expect(region(root, "L2").hidden).toBe(false);
    expect(button(root, "Audit").getAttribute("aria-pressed")).toBe("true");
  });

  it("a not-met link in the counts opens the level that holds its target", async () => {
    const root = await page(fixture);
    button(root, "Summary").click();
    const link = root.querySelector<HTMLAnchorElement>(
      "[data-core-counts] .counts-failed a[href^='#']",
    );
    if (link === null) return; // a fixture with no not-met check has none
    const id = decodeURIComponent(link.getAttribute("href")!.slice(1));
    const target = root.ownerDocument.getElementById(id)!;
    root.addEventListener("click", (e) => e.preventDefault());
    link.click();
    expect(target.closest("[hidden]")).toBeNull();
  });

  it("no toggle reads only Show evidence; each names the records it lists", async () => {
    const root = await page(fixture);
    const summaries = [...root.querySelectorAll("details.cv-ev > summary")];
    expect(summaries.length).toBeGreaterThan(0);
    for (const s of summaries) {
      expect(s.textContent).toMatch(/^Show \d+ records?/);
      const listed = s.parentElement!.querySelectorAll(
        ".cv-ev-list > li[data-cited]:not([data-case-list]), .cv-ev-list > li[data-missing]",
      ).length;
      expect(Number(/\d+/.exec(s.textContent!)![0])).toBe(listed);
    }
  });
});

/** On screen: no ancestor is hidden. */
const shown = (node: Element): boolean => {
  for (let n: Element | null = node; n !== null; n = n.parentElement)
    if ((n as HTMLElement).hidden) return false;
  return true;
};

describe("the control's edge cases", () => {
  it("on Summary one line stands where the producer's findings were, with its heading and count, and opens Review", async () => {
    const proto = Element.prototype as { checkVisibility?: () => boolean };
    proto.checkVisibility = function (this: Element) {
      return shown(this);
    };
    const root = await page("eu-case-set-week");
    const section = root.querySelector<HTMLElement>(
      '[data-section="findings"]',
    )!;
    const line = root.querySelector<HTMLElement>("[data-findings-line]")!;
    const heading = section.querySelector("h2")!.textContent!.trim();
    const count = section.querySelectorAll("[data-finding]").length;
    expect(count).toBeGreaterThan(0);
    // Only on Summary.
    expect(line.hidden).toBe(true);
    button(root, "Summary").click();
    expect(line.hidden).toBe(false);
    const link = line.querySelector("a")!;
    expect(link.textContent).toBe(`${heading}: ${count}, shown in Review`);
    expect(link.getAttribute("href")).toBe(`#${section.id}`);
    // Its link opens Review and the section it names.
    link.click();
    expect(button(root, "Review").getAttribute("aria-pressed")).toBe("true");
    expect(section.closest("[hidden]")).toBeNull();
    expect(line.hidden).toBe(true);
  });

  it("a link to the anchor the address already holds opens its closed target again", async () => {
    // jsdom has no checkVisibility; this is what it answers in a browser for the depth control's closing.
    const proto = Element.prototype as { checkVisibility?: () => boolean };
    proto.checkVisibility = function (this: Element) {
      return shown(this);
    };
    const root = await page("eu-case-set-week");
    const target = root.querySelector<HTMLElement>(".cv-ev[id]")!;
    const link = document.createElement("a");
    link.href = `#${target.id}`;
    root.prepend(link);
    window.location.hash = target.id;
    button(root, "Summary").click();
    expect(shown(target)).toBe(false);
    link.click();
    expect(shown(target)).toBe(true);
    expect(button(root, "Summary").getAttribute("aria-pressed")).toBe("false");
  });

  it("going back to an address shows the view the address names, anchored or not", async () => {
    window.history.replaceState({}, "", "/?depth=summary");
    const root = await page("eu-case-set-week", {});
    button(root, "Review").click();
    expect(region(root, "L1").hidden).toBe(false);
    window.history.replaceState({}, "", "/?depth=summary");
    window.dispatchEvent(new PopStateEvent("popstate"));
    expect(button(root, "Summary").getAttribute("aria-pressed")).toBe("true");
  });

  it("going back to an address with an anchor restores its view before the anchor opens what it needs", async () => {
    window.history.replaceState({}, "", "/?depth=summary#nowhere");
    const root = await page("eu-case-set-week");
    button(root, "Audit").click();
    window.history.replaceState({}, "", "/?depth=summary#nowhere");
    window.dispatchEvent(new PopStateEvent("popstate"));
    expect(button(root, "Summary").getAttribute("aria-pressed")).toBe("true");
  });

  it("two reports in one window do not share the address: the first owns it", async () => {
    const first = await page("eu-case-set-week");
    const second = await page("eu-case-set-week");
    button(second, "Summary").click();
    expect(window.location.search).toBe("");
    button(first, "Review").click();
    expect(window.location.search).toBe("?depth=review");
  });

  it("Summary hides the count notes of its own report only (#2995)", async () => {
    const hidden =
      /@media screen\{([^{]+\[data-count-note\])\{display:none\}\}/.exec(
        CORE_STRIP_CSS,
      )![1]!;
    const first = await page("eu-case-set-week");
    const second = await page("eu-case-set-week");
    button(first, "Review").click();
    button(second, "Summary").click();
    expect(second.querySelector("[data-count-note]")!.matches(hidden)).toBe(
      true,
    );
    expect(first.querySelector("[data-count-note]")!.matches(hidden)).toBe(
      false,
    );
  });

  it("a redraw without the depth control shows the count notes again (#2995)", async () => {
    const root = await page("eu-case-set-week");
    button(root, "Summary").click();
    expect(root.dataset.depthShown).toBe("summary");
    await renderEvidenceGraph(
      testdata("eu-case-set-week.bundle.json"),
      root,
      undefined,
      {
        trust: FIXED_TRUST,
        ...testdata("eu-case-set-week.options.json"),
        noScript: true,
      },
    );
    expect(root.querySelector("[data-depth-control]")).toBeNull();
    expect(root.dataset.depthShown).toBeUndefined();
  });

  it("a repeated click on the current anchor keeps what it opened when popstate follows", async () => {
    const proto = Element.prototype as { checkVisibility?: () => boolean };
    proto.checkVisibility = function (this: Element) {
      return shown(this);
    };
    window.history.replaceState({}, "", "/?depth=summary");
    const root = await page("eu-case-set-week");
    const target = root.querySelector<HTMLElement>(".cv-ev[id]")!;
    const link = document.createElement("a");
    link.href = `#${target.id}`;
    root.prepend(link);
    link.click();
    // The navigation the click starts: the address holds the anchor, then popstate.
    window.history.replaceState({}, "", `/?depth=summary#${target.id}`);
    window.dispatchEvent(new PopStateEvent("popstate"));
    expect(shown(target)).toBe(true);
    // The click's reveal is the page's, not the entry's: the address still names the view it was opened at.
    expect(window.location.search).toBe("?depth=summary");
  });

  it("a report put back after another took the address no longer writes it", async () => {
    const first = await page("eu-case-set-week");
    first.remove();
    const second = await page("eu-case-set-week");
    document.body.append(first);
    button(second, "Summary").click();
    expect(window.location.search).toBe("?depth=summary");
    button(first, "Review").click();
    expect(window.location.search).toBe("?depth=summary");
  });

  it("a report taken out of the document for a moment still opens its levels for print when it is put back", async () => {
    const root = await page("eu-case-set-week");
    button(root, "Summary").click();
    root.remove();
    window.dispatchEvent(new PopStateEvent("popstate"));
    document.body.append(root);
    window.dispatchEvent(new Event("beforeprint"));
    expect(region(root, "L1").hidden).toBe(false);
    window.dispatchEvent(new Event("afterprint"));
    expect(region(root, "L1").hidden).toBe(true);
  });

  it("a link that takes its target from <base target> opens in another tab and leaves this page's view alone", async () => {
    const proto = Element.prototype as { checkVisibility?: () => boolean };
    proto.checkVisibility = function (this: Element) {
      return shown(this);
    };
    const base = document.createElement("base");
    base.target = "_blank";
    document.head.append(base);
    try {
      const root = await page("eu-case-set-week");
      const target = root.querySelector<HTMLElement>(".cv-ev[id]")!;
      const link = document.createElement("a");
      link.href = `#${target.id}`;
      root.prepend(link);
      button(root, "Summary").click();
      link.click();
      expect(shown(target)).toBe(false);
    } finally {
      base.remove();
    }
  });

  it("a link a <base href> sends to another document leaves this page's view alone", async () => {
    const proto = Element.prototype as { checkVisibility?: () => boolean };
    proto.checkVisibility = function (this: Element) {
      return shown(this);
    };
    const base = document.createElement("base");
    base.href = "http://example.test/other";
    document.head.append(base);
    try {
      const root = await page("eu-case-set-week");
      const target = root.querySelector<HTMLElement>(".cv-ev[id]")!;
      const link = document.createElement("a");
      link.setAttribute("href", `#${target.id}`);
      root.prepend(link);
      button(root, "Summary").click();
      link.click();
      expect(shown(target)).toBe(false);
    } finally {
      base.remove();
    }
  });

  it("a modified click or one that opens a new tab leaves the page's own view alone", async () => {
    const proto = Element.prototype as { checkVisibility?: () => boolean };
    proto.checkVisibility = function (this: Element) {
      return shown(this);
    };
    const root = await page("eu-case-set-week");
    const target = root.querySelector<HTMLElement>(".cv-ev[id]")!;
    const link = document.createElement("a");
    link.href = `#${target.id}`;
    root.prepend(link);
    button(root, "Summary").click();
    link.dispatchEvent(
      new MouseEvent("click", {
        bubbles: true,
        cancelable: true,
        metaKey: true,
      }),
    );
    expect(shown(target)).toBe(false);
    link.target = "_blank";
    link.click();
    expect(shown(target)).toBe(false);
  });

  it("a notice the module puts first (a refused wording layer) keeps the sheet open on Summary", () => {
    const root = document.createElement("main");
    document.body.append(root);
    const L1 = document.createElement("div");
    const L2 = document.createElement("div");
    const strip = document.createElement("div");
    const body = document.createElement("div");
    body.append(strip);
    const rest = document.createElement("div");
    const notice = document.createElement("p");
    notice.dataset.wording = "refused";
    rest.append(notice);
    body.append(rest);
    root.append(body, L1, L2);
    installDepthControl({
      L1,
      L2,
      after: strip,
      into: body,
      report: root,
      body,
      initial: "summary",
    });
    expect(root.querySelector('[data-region="L0-sheet"]')).toBeNull();
    expect(L1.hidden).toBe(true);
  });

  // The one narrow centred receipt card (x-deal-v1) gives the control its
  // width; a full-width receipt page keeps one left edge (0.47.0 hand run).
  it.each([true, false])(
    "takes the receipt card's width only where the page has one (%s)",
    (card) => {
      const into = document.createElement("div");
      const L1 = document.createElement("div");
      const L2 = document.createElement("div");
      into.append(L1, L2);
      installDepthControl({
        L1,
        L2,
        after: null,
        into,
        report: into,
        receipt: true,
        ...(card ? { card: true } : {}),
        initial: "summary",
      });
      const group = into.querySelector<HTMLElement>("[data-depth-control]")!;
      expect(group.dataset.depthReceipt).toBe("");
      expect(group.dataset.depthCard !== undefined).toBe(card);
    },
  );

  it("print opens the levels before a listener added earlier looks at them", async () => {
    let seen: boolean | undefined;
    const earlier = (): void => {
      seen =
        root0 === undefined ? undefined : region(root0, "L1").hidden === true;
    };
    let root0: HTMLElement | undefined;
    window.addEventListener("beforeprint", earlier);
    root0 = await page("eu-case-set-week");
    button(root0, "Summary").click();
    window.dispatchEvent(new Event("beforeprint"));
    window.removeEventListener("beforeprint", earlier);
    window.dispatchEvent(new Event("afterprint"));
    expect(seen).toBe(false);
  });

  it("a receipt a report draws inside itself carries no control of its own", async () => {
    const root = document.createElement("main");
    root.setAttribute("data-receipt-carrier", "report");
    document.body.append(root);
    await renderEvidenceGraph(
      testdata("airline-case-set-week.bundle.json"),
      root,
      undefined,
      {
        trust: FIXED_TRUST,
        ...testdata("airline-case-set-week.options.json"),
      },
    );
    expect(root.querySelector("[data-depth-control]")).toBeNull();
  });
});

describe("the address", () => {
  it("a shared ?depth=summary opens at Summary; an unknown value falls back to the default", async () => {
    window.history.replaceState({}, "", "/?depth=summary#top");
    const root = await page("eu-case-set-week");
    expect(button(root, "Summary").getAttribute("aria-pressed")).toBe("true");
    expect(region(root, "L1").hidden).toBe(true);
    document.body.replaceChildren();
    window.history.replaceState({}, "", "/?depth=everything");
    const other = await page("eu-case-set-week");
    expect(button(other, "Audit").getAttribute("aria-pressed")).toBe("true");
  });

  it("choosing a view writes ?depth= and keeps the hash", async () => {
    window.history.replaceState({}, "", "/?x=1#case-a");
    const root = await page("eu-case-set-week");
    button(root, "Review").click();
    expect(window.location.search).toBe("?x=1&depth=review");
    expect(window.location.hash).toBe("#case-a");
  });

  it("an embedded copy neither reads nor writes the host's address", async () => {
    window.history.replaceState({}, "", "/?depth=summary");
    const root = await page("eu-case-set-week", { format: "embedded" });
    expect(region(root, "L1").hidden).toBe(false);
    button(root, "Review").click();
    expect(window.location.search).toBe("?depth=summary");
  });

  it("a page that runs no script draws no control", async () => {
    const root = await page("eu-case-set-week", { noScript: true });
    expect(root.querySelector("[data-depth-control]")).toBeNull();
  });
});

describe("a file of plain records has no Review view (actionstate#4106)", () => {
  it("an address or a start that asks for Review gets Audit, and level 1 shows with level 2", () => {
    const report = document.createElement("main");
    const [into, L1, L2] = ["div", "div", "div"].map((tag) =>
      report.appendChild(document.createElement(tag)),
    ) as [HTMLElement, HTMLElement, HTMLElement];
    installDepthControl({
      L1,
      L2,
      after: null,
      into,
      report,
      initial: "review",
      plain: true,
    });
    expect(report.dataset.depthShown).toBe("audit");
    expect(L1.hidden).toBe(false);
    revealRecord(L1, "none");
    expect(report.dataset.depthShown).toBe("audit");
  });
});
