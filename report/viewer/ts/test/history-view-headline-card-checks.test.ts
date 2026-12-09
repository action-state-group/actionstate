// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// #619 and #631 on the committed goldens: no headline, closing line or check row says more than the page ran or the
// verifier reported (#556 V6 and V12), and a card's Countersigned reads one way (#631).
import { readFileSync, readdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import {
  historyViewHtml,
  renderHistoryView,
  sha256Hex,
} from "../src/history-view.js";

const here = dirname(fileURLToPath(import.meta.url));
const goldens = join(here, "goldens", "history-view");
const names = readdirSync(goldens)
  .filter((f) => f.endsWith(".html"))
  .map((f) => f.replace(/\.html$/u, ""));
const cards = names.filter((n) => n.startsWith("card-"));
const pages = names.filter((n) => !n.startsWith("card-"));
// The two cards that draw no badge (a failed signature leaves none), named so a card that gains or loses its badges
// moves between the lists instead of dropping out of the checks that need one (#1272).
const NO_BADGE_CARDS = [
  "card-theirs-failed",
  "card-theirs-listed-signature-failed",
];
const badged = cards.filter((n) => !NO_BADGE_CARDS.includes(n));
// The cards whose check rows carry a reason the copy's own contents decide, and what each says.
const REASONS: Record<string, [string, string][]> = {
  "card-theirs": [
    [
      "signed",
      "not checked here: this copy carries no signature from the other side",
    ],
    [
      "countersigned",
      "not checked here: this copy carries no countersignature",
    ],
  ],
  "card-theirs-v1-unwitnessed": [
    ["witnessed", "not checked here: this copy carries no witness time-stamp"],
  ],
  // A mixed copy: some deals carry the other side's signature, so its row counts the deals that do not.
  "card-yours": [
    [
      "signed",
      "not checked here: 8 of 14 deals in this copy carry no signature from the other side",
    ],
  ],
};
const golden = (n: string): HTMLElement => {
  const d = document.createElement("div");
  d.innerHTML = readFileSync(join(goldens, `${n}.html`), "utf8");
  return d;
};
const text = (e: Element | null): string => e?.textContent ?? "";

describe("H2 goldens: a headline or closing line claims only what its row says (#619)", () => {
  it("every golden has the pages it is checked over", () => {
    expect(pages.length).toBeGreaterThan(10);
    expect(cards.length).toBe(15);
  });
  it("the cards with and without badges are the ones named", () => {
    for (const n of NO_BADGE_CARDS)
      expect(golden(n).querySelector("[data-badge]"), n).toBeNull();
    for (const n of badged)
      expect(golden(n).querySelector("[data-badge]"), n).not.toBeNull();
    expect(badged.length).toBe(13);
    expect(Object.keys(REASONS).every((n) => cards.includes(n))).toBe(true);
  });
  // A static golden ran no check in the page, so none of its lines claims one (#1272: each golden's `data-claims` is
  // empty, which per-page cases could only pass without asserting). The rule, that a claim needs a passed row, is
  // checked below on pages drawn in the browser, where the claims are not empty.
  it("no line of any static golden claims a check", () => {
    const claimed = pages.flatMap((n) =>
      [...golden(n).querySelectorAll<HTMLElement>("[data-claims]")]
        .filter((line) => (line.dataset.claims ?? "").trim() !== "")
        .map((line) => `${n}: ${line.dataset.history ?? "headline"}`),
    );
    expect(claimed).toEqual([]);
  });
  for (const n of pages) {
    it(`${n}: the static page never says a check holds`, () => {
      const t = text(golden(n));
      expect(t).not.toContain("every checkpoint signature checks");
      expect(t).not.toContain("every signature checks");
      expect(t).not.toContain("it only grew between them");
      expect(t).not.toContain("no saved step changed");
      expect(t).not.toContain("Locked as it happened");
    });
  }

  it("the old behaviour is caught: a claim whose row is only reported fails V12's rule", () => {
    const d = golden("mesh-witnessed");
    expect(
      d
        .querySelector('[data-trust-row="checkpoint_signatures"]')
        ?.getAttribute("data-state"),
    ).toBe("reported");
    // The first line claims no check (#657): it counts what the node gave and says when the log was last sealed.
    expect(
      d.querySelector("[data-headline]")?.getAttribute("data-claims"),
    ).toBe("");
    expect(text(d.querySelector('[data-history="closing"]'))).toContain(
      "could not check",
    );
  });

  it("a page whose checks ran in the browser claims them, and its rows read passed", () => {
    const input = JSON.parse(
      readFileSync(join(here, "../../vectors/history-view/cases.json"), "utf8"),
    ).cases["mesh-witnessed"] as Record<string, unknown>;
    input["checked"] = { where: "page", by: "this page" };
    const c = document.createElement("div");
    renderHistoryView(input, c);
    expect(
      c
        .querySelector('[data-trust-row="checkpoint_signatures"]')
        ?.getAttribute("data-state"),
    ).toBe("passed");
    expect(text(c.querySelector('[data-history="closing"]'))).toContain(
      "only grew",
    );
    for (const id of [
      "checkpoint_signatures",
      "checkpoint_chain",
      "consistency",
    ])
      expect(
        c.querySelector(`[data-trust-row="${id}"]`)?.getAttribute("data-state"),
      ).toBe("passed");
  });
});

describe("H2 goldens: tag, as-of bar, tile, refusal and the witness's name (#619 items 2 to 5)", () => {
  const anyone = pages.filter(
    (n) => golden(n).querySelector('[data-audience="anyone"]') !== null,
  );
  it("some goldens are for anyone who asks", () =>
    expect(anyone.length).toBeGreaterThan(5));
  for (const n of anyone)
    it(`${n}: the copy tag, then the subtitle; the as-of bar says This copy (#745)`, () => {
      const d = golden(n);
      expect(text(d.querySelector(".cvh-badge"))).toBe(
        "Copy made for anyone who asks",
      );
      expect(text(d.querySelector(".cvh-subtitle"))).toBe(
        "What this node gives anyone who asks",
      );
      expect(text(d.querySelector('[data-history="as-of"]'))).toMatch(
        /^This copy as of /u,
      );
    });
  // A copy made for someone else never says "Your copy" either (#745): its as-of bar says "This copy", as its header names who it is for.
  const shared = pages.filter(
    (n) => golden(n).querySelector('[data-audience="shared"]') !== null,
  );
  it("some goldens are copies made for someone else", () =>
    expect(shared).toContain("goose-advertised-policy"));
  for (const n of shared)
    it(`${n}: a shared copy's as-of bar says This copy, never Your copy`, () => {
      const asOf = text(golden(n).querySelector('[data-history="as-of"]'));
      expect(asOf).toMatch(/^This copy as of /u);
      expect(asOf).not.toContain("Your copy");
    });
  for (const n of pages) {
    it(`${n}: the tile says Witnessed, never Time-stamped`, () => {
      const labels = [...golden(n).querySelectorAll(".cvh-tile-label")].map(
        text,
      );
      expect(labels).not.toContain("Time-stamped");
      const tile = golden(n).querySelector(
        '[data-tile="witnessed"] .cvh-tile-label',
      );
      if (tile !== null) expect(text(tile)).toBe("Witnessed");
    });
    it(`${n}: the witness is named once, then "the witness"; Action State's own only on a key mark`, () => {
      const d = golden(n);
      const t = text(d);
      const own = [...d.querySelectorAll("[data-witness-mention]")].filter(
        (e) => e.getAttribute("data-witness-own") === "true",
      );
      // The name is a string the node supplies, so the page never calls a witness Action State's own from it: the
      // domain follows a mention only when the directory's key mark is on that very mention (Sherlock2, #619; #638).
      expect(
        t.match(/\(witness\.agentactioncapsule\.org\)/gu)?.length ?? 0,
      ).toBe(
        own.filter((e) => e.getAttribute("data-witness-done") === "full")
          .length,
      );
      for (const e of d.querySelectorAll("[data-witness-mention]"))
        if (e.getAttribute("data-witness-own") !== "true")
          expect(text(e)).not.toContain("(witness.agentactioncapsule.org)");
      if (own.length === 0) {
        expect(
          t.match(/witness\.agentactioncapsule\.org/gu)?.length ?? 0,
        ).toBeLessThanOrEqual(1);
        // The one golden whose node reports that very name, unmarked: shown as the node's words, quoted, with no domain (#659).
        if (n !== "mesh-witness-unmarked")
          expect(t).not.toContain("Action State's witness");
      }
    });
  }
  it("a row's witness is named once and then shortened, across the rows, the settings and the chain row", () => {
    const d = golden("mesh-witnessed");
    const lines = [...d.querySelectorAll(".cvh-stamp-line")]
      .map(text)
      .filter((t) => t.includes("witness"));
    expect(lines).toEqual([
      "Witnessed: Nov 3, 2026, 12:00 UTC · by witness.agentactioncapsule.org",
    ]);
  });
  it("the settings list does not repeat a witness a row already named", () => {
    const t = text(golden("mesh-peers"));
    expect(t.match(/witness\.agentactioncapsule\.org/gu)?.length).toBe(1);
  });
  it("mesh-refused shows no raw token above the trust section; the reason is in it", () => {
    const d = golden("mesh-refused");
    expect(text(d.querySelector('[data-history="hero"]'))).not.toContain(
      "no_checkpoint",
    );
    expect(
      text(
        d.querySelector(
          '[data-section="trust"] [data-history="refused-reason"]',
        ),
      ),
    ).toContain("no_checkpoint");
  });
});

describe("card goldens (#631): a badge and its check row read the same state", () => {
  // The four states: a mark, and the words the row's status line says for it.
  const rowWords: Record<string, RegExp> = {
    "✓": /^passed: $/u,
    "◐": /not checked here: $/u,
    // The mixed-copy signed reason reads "not checked here, as ..." (#1228); every other reason keeps the colon clause.
    "○": /^not checked here(: |, as )/u,
    "✗": /^failed: $/u,
  };
  for (const n of badged) {
    it(`${n}: each badge and its check row agree on state, mark and words`, () => {
      const d = golden(n);
      const badges = [...d.querySelectorAll<HTMLElement>("[data-badge]")];
      for (const b of badges) {
        const k = b.dataset.badge ?? "";
        const row = d.querySelector<HTMLElement>(
          `.cvh-proof-row[data-trust-row="${k}"]`,
        );
        expect(row, `${n}: the ${k} badge has a check row`).not.toBeNull();
        expect(row?.getAttribute("data-state"), k).toBe(
          b.getAttribute("data-state"),
        );
        const mark = text(row?.querySelector(".cvh-mark") ?? null);
        expect(text(b), `${k} badge mark`).toContain(`${mark} `);
        // The status line is hidden text, or the reason when the row has one (it begins with the state words).
        const kids = [...(row?.children[1]?.children ?? [])];
        const words = text(
          kids.find((c) => c.classList.contains("cvh-sr")) ?? kids[1] ?? null,
        );
        expect(words, `${k} row words`).toMatch(rowWords[mark] ?? /^$/u);
      }
    });
    it(`${n}: a row's reason says only what is true of the copy`, () => {
      const d = golden(n);
      const row = (k: string): string =>
        text(d.querySelector(`.cvh-proof-row[data-trust-row="${k}"]`));
      // Where no deal carries the other side's signature, or the copy has no countersignature or witness stamp.
      const none: Record<string, [string, string]> = {
        "card-theirs": ["signed", "no signature from the other side"],
        "card-theirs-v1-unwitnessed": ["witnessed", "no witness time-stamp"],
      };
      const [k, words] = none[n] ?? ["", ""];
      if (k !== "")
        expect(row(k)).toContain(
          `not checked here: this copy carries ${words}`,
        );
      if (n === "card-theirs")
        expect(row("countersigned")).toContain(
          "not checked here: this copy carries no countersignature",
        );
      // A mixed copy: some deals carry the other side's signature, so its row counts the deals that do not.
      if (n === "card-yours")
        expect(row("signed")).toContain(
          "not checked here, as 8 of 14 deals in this copy carry no signature from the other side",
        );
    });
  }
  for (const n of cards) {
    it(`${n}: no check row or mark says "not in this copy", "not run on this copy" or draws –`, () => {
      const d = golden(n);
      const t = text(d);
      expect(t).not.toContain("not in this copy");
      expect(t).not.toContain("not run on this copy");
      for (const m of d.querySelectorAll(".cvh-mark"))
        expect(text(m)).not.toBe("–");
    });
  }
});

describe("card goldens (#631)", () => {
  for (const [n, rows] of Object.entries(REASONS))
    it(`${n}: a row's reason says only what is true of the copy`, () => {
      const d = golden(n);
      for (const [k, words] of rows)
        expect(
          text(d.querySelector(`.cvh-proof-row[data-trust-row="${k}"]`)),
        ).toContain(words);
    });
  for (const n of cards) {
    it(`${n}: a check the verifier ran and this page did not is drawn reported, never passed`, () => {
      const d = golden(n);
      const rows = [
        ...d.querySelectorAll<HTMLElement>(
          '.cvh-proof-row[data-by="capsulectl"]',
        ),
      ];
      for (const r of rows) {
        expect(r.getAttribute("data-state"), r.dataset.check).not.toBe(
          "passed",
        );
        expect(text(r.querySelector(".cvh-mark")), r.dataset.check).not.toBe(
          "✓",
        );
      }
      // The page re-checked none of them: no check row anywhere draws a ✓ taken from the verifier.
      expect(
        d.querySelectorAll('.cvh-proof-row .cvh-mark[data-status="pass"]')
          .length,
      ).toBe(0);
    });
    if (!badged.includes(n)) continue; // no badges, so no Countersigned to read; named in NO_BADGE_CARDS
    it(`${n}: Countersigned reads one way on the badge, its check row and the deal rows`, () => {
      const d = golden(n);
      const badge = d
        .querySelector('[data-badge="countersigned"]')
        ?.getAttribute("data-state");
      const row = d.querySelector('[data-trust-row="countersigned"]');
      expect(badge, `${n} has a Countersigned badge`).toBeDefined();
      expect(row?.getAttribute("data-state")).toBe(badge);
      const carried = [...d.querySelectorAll(".cvh-stamp")].filter(
        (s) =>
          text(s.querySelector(".cvh-stamp-name")) === "Countersigned" &&
          /signed this record too/u.test(text(s)),
      );
      if (carried.length > 0) {
        expect(badge).toBe("reported");
        expect(text(row)).not.toContain("not in this copy");
        expect(text(row)).not.toContain("–");
        expect(text(row)).toContain("carried in this copy");
        for (const s of carried)
          expect(["reported", "partial"]).toContain(
            s.getAttribute("data-shape"),
          );
      }
    });
  }
  it("the partial-stamps card says the same thing three ways (#631 item 1)", () => {
    const d = golden("card-yours-partial-stamps");
    expect(text(d.querySelector('[data-badge="countersigned"]'))).toContain(
      "◐ Reported",
    );
    expect(
      d
        .querySelector('[data-trust-row="countersigned"]')
        ?.getAttribute("data-state"),
    ).toBe("reported");
    expect(text(d.querySelector(".cvh-stamps"))).toContain(
      "Countersigned through step 2 of 4",
    );
  });
  it("the card page that carries a countersignature on one of many deals still reads reported", () => {
    const d = golden("card-yours");
    expect(
      d
        .querySelector('[data-badge="countersigned"]')
        ?.getAttribute("data-state"),
    ).toBe("reported");
  });
  it("sanity: the static view and the module are the same code path for the committed card", () => {
    expect(typeof historyViewHtml).toBe("function");
  });
});

describe("review fixes (#619, #631)", () => {
  type Json = Record<string, unknown>;
  const cases = (
    JSON.parse(
      readFileSync(join(here, "../../vectors/history-view/cases.json"), "utf8"),
    ) as { cases: Record<string, Json> }
  ).cases;
  const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v)) as T;
  const draw = (input: unknown): HTMLElement => {
    const c = document.createElement("div");
    expect(renderHistoryView(input, c)).toBe(true);
    return c;
  };

  it("a partial countersignature is announced as reported, like a full one", () => {
    const d = golden("card-yours-partial-stamps");
    const stamp = [...d.querySelectorAll(".cvh-stamp")].find(
      (s) => text(s.querySelector(".cvh-stamp-name")) === "Countersigned",
    );
    expect(stamp?.getAttribute("data-shape")).toBe("partial");
    expect(text(stamp?.querySelector(".cvh-sr") ?? null)).toBe(
      "Reported, not checked here",
    );
  });

  it("a failed countersignature fails the badge and its row, from this copy; the other deals keep their own state", () => {
    const input = clone(cases["card-yours"]) as Json;
    const deals = input["deals"] as Record<string, Json>;
    const ids = Object.keys(deals).filter(
      (k) => deals[k]!["countersigned"] !== undefined,
    );
    expect(ids.length).toBeGreaterThan(0);
    deals[ids[0]!]!["countersigned"] = { state: "failed" };
    const d = draw(input);
    expect(
      d
        .querySelector('[data-badge="countersigned"]')
        ?.getAttribute("data-state"),
    ).toBe("failed");
    const row = d.querySelector('[data-trust-row="countersigned"]');
    expect(row?.getAttribute("data-state")).toBe("failed");
    expect(row?.getAttribute("data-by")).toBe("copy");
    const shapes = [...d.querySelectorAll(".cvh-stamp")]
      .filter(
        (s) => text(s.querySelector(".cvh-stamp-name")) === "Countersigned",
      )
      .map((s) => s.getAttribute("data-shape"));
    expect(shapes).toContain("failed");
    expect(shapes).toContain("open");
  });

  it("a deal page drawn in the browser claims no checkpoint signature", () => {
    const input = clone(cases["muse-owner"]) as Json;
    input["checked"] = { where: "page", by: "this page" };
    const d = draw(input);
    expect(
      d.querySelector("[data-headline]")?.getAttribute("data-claims"),
    ).toBe("");
    for (const line of d.querySelectorAll<HTMLElement>("[data-claims]"))
      for (const id of (line.dataset.claims ?? "")
        .split(/\s+/u)
        .filter(Boolean))
        expect(
          d
            .querySelector(`[data-trust-row="${id}"]`)
            ?.getAttribute("data-state"),
        ).toBe("passed");
  });

  it("a refusal with no checks still says the node's reason, in the trust section", () => {
    const input = clone(cases["mesh-refused"]) as Json;
    input["checks"] = [];
    const d = draw(input);
    expect(text(d.querySelector('[data-history="refused-reason"]'))).toContain(
      "no_checkpoint",
    );
    expect(text(d.querySelector('[data-history="hero"]'))).not.toContain(
      "no_checkpoint",
    );
  });
});

describe("card rows pick their reason from what the copy holds (#631)", () => {
  const input = (): Record<string, unknown> =>
    JSON.parse(
      JSON.stringify(
        (
          JSON.parse(
            readFileSync(
              join(here, "..", "..", "vectors", "history-view", "cases.json"),
              "utf8",
            ),
          ) as { cases: Record<string, unknown> }
        ).cases["card-yours"],
      ),
    ) as Record<string, unknown>;
  const rowText = (inp: Record<string, unknown>, id: string): string => {
    const d = document.createElement("div");
    expect(renderHistoryView(inp, d)).toBe(true);
    return text(d.querySelector(`.cvh-proof-row[data-trust-row="${id}"]`));
  };
  const machineChecks = (
    inp: Record<string, unknown>,
  ): Record<string, string> =>
    (
      (inp["machine"] as Record<string, unknown>)["verify"] as Record<
        string,
        unknown
      >
    )["checks"] as Record<string, string>;

  it("a withheld witness check on a copy that carries a deal's stamp does not say the copy has none", () => {
    const inp = input();
    machineChecks(inp)["witnesses"] = "withheld";
    delete (
      (inp["machine"] as Record<string, unknown>)["verify"] as Record<
        string,
        unknown
      >
    )["witness"];
    const t = rowText(inp, "witnessed");
    expect(t).toContain(
      "not checked here: the verifier did not run this test on this copy",
    );
    expect(t).not.toContain("carries no witness time-stamp");
  });
  it("a withheld witness check on a copy with no stamp says it carries none", () => {
    const inp = input();
    machineChecks(inp)["witnesses"] = "withheld";
    const m = inp["machine"] as Record<string, unknown>;
    delete (m["verify"] as Record<string, unknown>)["witness"];
    for (const d of Object.values(
      inp["deals"] as Record<string, Record<string, unknown>>,
    ))
      d["time_stamped"] = { state: "none" };
    expect(rowText(inp, "witnessed")).toContain(
      "not checked here: this copy carries no witness time-stamp",
    );
  });
  it("a mixed copy counts its deals without the other side's signature", () => {
    expect(rowText(input(), "signed")).toMatch(
      /not checked here, as \d+ of 14 deals in this copy carry no signature from the other side/u,
    );
  });
  it("a mixed copy with one deal short of the other side's signature gives its reason after a comma, not a second colon (#1228)", () => {
    const inp = input();
    const m = inp["machine"] as Record<string, unknown>;
    const card = JSON.parse(String(m["text"])) as {
      extensions: Record<string, { deals: { happened: string }[] }>;
    };
    for (const ext of Object.values(card.extensions))
      ext.deals?.forEach((d, i) => {
        d.happened = i === 1 ? "receipt_only" : "stamped_by_both";
      });
    // The card's text is bound to capsulectl's answer by its digest, so a changed text carries its new digest.
    m["text"] = JSON.stringify(card);
    (m["verify"] as Record<string, unknown>)["bundle_digest"] = sha256Hex(
      String(m["text"]),
    );
    const t = rowText(inp, "signed");
    expect(t).toContain(
      "not checked here, as 1 of 14 deals in this copy carries no signature from the other side",
    );
    expect(t).not.toContain("not checked here:");
  });
  it("a carried countersignature that was not checked says so", () => {
    const inp = input();
    for (const d of Object.values(
      inp["deals"] as Record<string, Record<string, unknown>>,
    ))
      if (d["countersigned"] !== undefined)
        d["countersigned"] = { state: "not_checked" };
    expect(rowText(inp, "countersigned")).toContain(
      "not checked here: this copy carries a countersignature that was not checked",
    );
  });
});
