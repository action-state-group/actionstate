// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The History view (docs/design/history-view.md, capsule-viewer#247): the
// vectors' goldens, static and scripted pages alike, the refusals, the page
// verdict, and the word gates (neutral banned terms, T8, the Muse snapshot).
//
// UPDATE_GOLDENS=1 npx vitest run test/history-view.test.ts
import { unmarkHtml } from "./helpers/unmark-html.js";
import { wordingNotes } from "./helpers/wording-notes.js";
import { mkdirSync, readFileSync, readdirSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { describe, expect, it } from "vitest";
import {
  HISTORY_VIEW_WORDING,
  buildHistoryView,
  historyViewDocument,
  historyViewHtml,
  historyViewStyles,
  renderHistoryView,
} from "../src/history-view.js";
import { HISTORY_TOKENS_CSS } from "../src/history-view-tokens.generated.js";

type Json = Record<string, unknown>;
const here = dirname(fileURLToPath(import.meta.url));
const read = (path: string): Json =>
  JSON.parse(readFileSync(join(here, path), "utf8")) as Json;
const vectors = read("../../vectors/history-view/cases.json") as {
  cases: Record<string, Json>;
};
const overlay = read("../../vectors/history-view/overlay.json");
const goldens = join(here, "goldens", "history-view");
const write = process.env.UPDATE_GOLDENS === "1";
const overlayFor = (name: string): Json | undefined =>
  name.startsWith("muse-") ? overlay : undefined;
const clone = <T>(v: T): T => JSON.parse(JSON.stringify(v)) as T;
// A node's public summary (its chain, no exchange rows) and the same node's page with exchange rows (#657).
const mesh = (): Json => clone(vectors.cases["mesh-service-history"] as Json);
const exch = (): Json => clone(vectors.cases["mesh-witnessed"] as Json);

function textOf(html: string): string {
  const div = document.createElement("div");
  div.innerHTML = html;
  return div.textContent ?? "";
}

/**
 * Sherlock2's condition (#556, #608): only the past tense "Countersigned" / "COUNTERSIGNED" is exempt from the
 * banned stem "countersign" on a neutral page. A noun, a verb form or a product reference stays banned.
 */
const COUNTERSIGNED = /countersigned/gu;

describe("the Countersigned exemption", () => {
  it("strips the past tense and nothing else of the stem", () => {
    const left = (t: string): string =>
      t.toLowerCase().replace(COUNTERSIGNED, "");
    expect(left("Countersigned")).not.toContain("countersign");
    expect(left("COUNTERSIGNED")).not.toContain("countersign");
    for (const t of [
      "the countersign step",
      "Countersigning",
      "a countersigner",
      "ask Muse to countersign",
    ])
      expect(left(t), t).toContain("countersign");
  });
});

describe("the trust statement follows the witness slot's own answer (Sherlock2 u389)", () => {
  // The chain's checks all pass, but its witness answer was withheld: the statement must say this page did not check
  // the witness, never that one is reported (the chain row's state is not a witness state).
  it("a withheld witness answer reads 'did not check whether a witness vouched'", () => {
    const input = vectors.cases["mesh-service-history"]!;
    const statement = textOf(
      historyViewHtml(input, overlayFor("mesh-service-history")),
    );
    expect(statement).toContain(
      "This page did not check whether a witness vouched for this log",
    );
    expect(statement).not.toContain("A witness is reported for this log");
  });
});

describe("the History view's vectors", () => {
  if (write) mkdirSync(goldens, { recursive: true });
  for (const [name, input] of Object.entries(vectors.cases)) {
    it(`${name} matches its golden`, () => {
      const html = historyViewHtml(input, overlayFor(name));
      const file = join(goldens, `${name}.html`);
      if (write)
        writeFileSync(
          file,
          unmarkHtml(
            historyViewDocument(
              input,
              overlayFor(name),
              `History view golden: ${name}`,
            ),
          ),
        );
      expect(
        unmarkHtml(
          historyViewDocument(
            input,
            overlayFor(name),
            `History view golden: ${name}`,
          ),
        ),
      ).toBe(readFileSync(file, "utf8"));
      expect(html.length).toBeGreaterThan(0);
    });

    it(`${name}: a scripted page draws the same HTML`, () => {
      const container = document.createElement("div");
      expect(
        renderHistoryView(input, container, overlayFor(name), {
          localTime: false,
        }),
      ).toBe(true);
      // Only the "how this was checked" sentence may differ: a static page
      // never says its checks ran in the browser (#530).
      const provenance = /<p class="cvh-note">These checks [^<]*<\/p>/u;
      // The scripted page's checks ran here, so its rows read "passed, by the page" where the static page's read
      // "reported", and it lists what it ran (#556 V12). Everything else is the same.
      // The marks (#533) are annotations only: the comparison is of the page without them.
      const ranHere = (html: string): string =>
        unmarkHtml(html)
          // Each DOM draw numbers its Technical details ids and record group (#693).
          .replace(/-i\d+(?=")/gu, "")
          .replace(provenance, "")
          // A static page also says a witness answer it passes on was not checked here (#1299).
          .replace(
            /<p class="cvh-check-note" data-witness-reported="">[^<]*<\/p>/gu,
            "",
          )
          .replace(/<ul data-checks="page" hidden="">.*?<\/ul>/gu, "")
          .replace(/data-state="(?:passed|reported)"/gu, 'data-state="ran"')
          // The trust glyph (#1285) is sealed only where the chain's checks ran, so a scripted page and a static one can differ in it.
          .replace(/<p class="cvh-trust-line".*?<\/p>/gu, "")
          // The Both sides signed stamp is a filled disc where this page ran its check and a "reported" ring where the
          // builder did (#657).
          .replace(/data-shape="(?:filled|reported)"/gu, 'data-shape="ran"')
          .replace(/data-filled="(?:yes|no)"/gu, 'data-filled="ran"')
          .replace(/<span class="cvh-sr">[^<]*<\/span>/gu, "")
          // A scripted owner page's Backed-by tiles are buttons with their closed lines under them (#918); a static page's are links to
          // the check rows.
          .replace(/<div class="cvh-tile-lines".*?<\/div>/gu, "")
          .replace(
            /<button type="button" class="cvh-stamp-name cvh-tile-button"[^>]*>(.*?)<\/button>/gu,
            "<a>$1</a>",
          )
          .replace(/<a class="cvh-stamp-name" href="[^"]*">/gu, "<a>")
          .replace(/data-by="[^"]*"/gu, 'data-by="who"')
          .replace(/✓ passed|◐ reported, not checked here/gu, "ran")
          .replace(/<li class="cvh-pill"[^>]*>[^<]*<\/li>/gu, "")
          // What the headline, the "Locked as it happened" paragraph and the closing line say rests on whether the
          // checks ran here (#619); the tests below hold each to its row.
          .replace(/ data-(?:verdict|claims)="[^"]*"/gu, "")
          .replace(/<p class="cvh-hero-line"[^>]*>.*?<\/p>/gu, "")
          .replace(/<p><strong>[^<]*<\/strong>[^<]*<\/p>/gu, "")
          .replace(/<p class="cvh-closing"[^>]*>.*?<\/p>/gu, "");
      expect(ranHere(container.innerHTML)).toBe(
        ranHere(historyViewHtml(input, overlayFor(name))),
      );
    });

    it(`${name}: words pass the gates`, () => {
      // A card page's item is the holder's own agreement text (its terms.item),
      // quoted, not the view's words, so the gates read the page without it.
      const text = textOf(
        historyViewHtml(input, overlayFor(name))
          .replace(/<p class="cvh-row-item">.*?<\/p>/gu, "")
          // The shared Technical details rungs and the links to them are the record pages' words (#693), not this
          // view's: the ladder names the countersignature rung on every page.
          .replace(/<ol class="td-rungs">.*?<\/ol>/gu, "")
          .replace(/<a class="cvh-rung-link cvh-link"[^>]*>.*?<\/a>/gu, ""),
      )
        .toLowerCase()
        // The Countersigned badge, tile and stamp are Steven's words on every History page (#556 Words), as on the
        // card page; any other use of the stem is still banned below.
        .replace(COUNTERSIGNED, "")
        // The owner page's fact line outside the count is Sherlock2's "No countersignature" (#825 ruling).
        .replace(/no countersignature/gu, "");
      const card = "machine" in input;
      // T8 (tests/testdata/history/t8-banned.json): no deal status phrase, no similarity claim.
      const t8 = JSON.parse(
        readFileSync(
          join(here, "../../tests/testdata/history/t8-banned.json"),
          "utf8",
        ),
      ) as {
        banned_deal_status: { phrases: string[] };
        similarity_claim: { patterns: string[] };
      };
      for (const phrase of t8.banned_deal_status.phrases)
        expect(text).not.toMatch(new RegExp(`\\b${phrase}\\b`, "u"));
      for (const pattern of t8.similarity_claim.patterns)
        expect(text).not.toMatch(new RegExp(pattern, "iu"));
      // The mesh console's banned terms (banned-terms.ts), even inside other words.
      // A card page's stamp row keeps Steven's COUNTERSIGNED stamp (#382 point
      // 14, #384 item 3), as the receipt does; the console's pages never draw it.
      if (input["surface"] === "neutral")
        for (const banned of [
          ...(card ? [] : ["countersign"]),
          "reputation",
          "score",
          "rating",
          "rank",
        ])
          expect(text).not.toContain(banned);
    });
  }

  // A golden whose vector was renamed or removed would otherwise stay behind
  // unchecked (the deleted Go twin held this; capsule-viewer#477).
  it("every golden has a vector", () => {
    const orphans = readdirSync(goldens)
      .filter((f) => f.endsWith(".html"))
      .map((f) => f.slice(0, -".html".length))
      .filter((name) => !Object.hasOwn(vectors.cases, name));
    expect(orphans).toEqual([]);
  });
});

describe("the view's own pack", () => {
  it("holds neutral words only", () => {
    // The card page's COUNTERSIGNED stamp is Steven's (#382 point 14), and so is its Countersigned badge (#556 words).
    const all = Object.entries(HISTORY_VIEW_WORDING.entries)
      .filter(
        ([k]) =>
          !k.startsWith("card.stamp.countersigned") &&
          k !== "card.badge.countersigned" &&
          k !== "stamp.countersigned" &&
          k !== "tile.countersigned" &&
          k !== "trust.badge.countersigned" &&
          k !== "card.proof.badge.countersigned" &&
          k !== "card.proof.reason.countersigned" &&
          k !== "card.proof.reason.countersigned_unchecked" &&
          // Sherlock2's title for the owner page's countersigned row when there is none (#877 item 3, ops u388).
          k !== "deals.trust.title.countersigned_none" &&
          // Sherlock2's words for that stamp on a card that carries no countersignature (#1378).
          k !== "card.stamp.state.no_countersign" &&
          // Sherlock2's wording for a witness the directory's key marks as ours (#638), the receipt's own words.
          k !== "witness.own" &&
          // Sherlock's wording for the reader's directory's name of an own witness (#2555).
          k !== "witness.directory" &&
          // Sherlock2's words for an owner page's "none": "No countersignature" in both places it is said, the row's
          // result line (#825 ruling, #877 item 3; #790 had "not countersigned").
          !(
            k === "deals.trust.sub.none" &&
            HISTORY_VIEW_WORDING.entries[k] === "No countersignature"
          ),
      )
      .map(([, v]) => v)
      .join("\n")
      .toLowerCase();
    for (const banned of [
      "countersign",
      "reputation",
      "score",
      "rating",
      "rank",
      "muse",
      "action state",
    ])
      expect(all).not.toContain(banned);
  });

  it("copies Muse's words as the vendored snapshot holds them", () => {
    const snapshot = read("./fixtures/history-view/muse-source.json") as {
      muse_commit: string;
      entries: Record<string, string>;
    };
    expect(HISTORY_VIEW_WORDING.provenance.muse_commit).toBe(
      snapshot.muse_commit,
    );
    for (const [key, source] of Object.entries(
      HISTORY_VIEW_WORDING.provenance.sources,
    ))
      expect(
        (HISTORY_VIEW_WORDING.entries as Record<string, string>)[key],
        key,
      ).toBe(snapshot.entries[source]);
  });
});

describe("the checkpoint chain is one trust row, never rows (#657)", () => {
  const html = (input: Json): string => historyViewHtml(input);
  const chainRow = (input: Json): string =>
    textOf(html(input).replace(/^[\s\S]*?(?=<li class="cvh-badge-row)/u, ""));

  // #2502: a History has no Terms section, so the technical details number 1, 2, 3, never 1, 2, 4.
  it("numbers the technical-details sections as drawn", () => {
    const d = document.createElement("div");
    d.innerHTML = html(clone(vectors.cases["mesh-witness-own"] as Json));
    const nums = [...d.querySelectorAll(".td-h .td-n")].map(
      (n) => n.textContent,
    );
    expect(nums).toEqual(["1", "2", "3"]);
  });

  it("says the entries, the last sealed time and the witness, and states what ran", () => {
    const d = document.createElement("div");
    d.innerHTML = html(clone(vectors.cases["mesh-witness-own"] as Json));
    const row = d.querySelector('[data-trust-row="chain"]');
    // The trust block comes first, so the chain row is the first mention and carries the full name (#1282, #607).
    expect(row?.textContent).toBe(
      "◐ reported, not checked here: 127 entries in this node's log, last sealed Nov 3, 2026, 18:07 UTC by a witness your directory lists as its own (witness.agentactioncapsule.org). This is the size of the log up to its latest checkpoint. It can include empty filler entries, so it is not a number of deals, requests or records.",
    );
    expect(row?.getAttribute("data-state")).toBe("reported");
    expect(d.querySelectorAll('[data-history="rows"]').length).toBe(0);
  });
  it("names no witness unless the witness slot passed", () => {
    const d = document.createElement("div");
    d.innerHTML = html(exch());
    expect(d.querySelector('[data-trust-row="chain"]')?.textContent).toBe(
      "◐ reported, not checked here: 127 entries in this node's log, last sealed Nov 3, 2026, 18:07 UTC. This is the size of the log up to its latest checkpoint. It can include empty filler entries, so it is not a number of deals, requests or records.",
    );
    expect(chainRow(exch())).toBeDefined();
  });
  it("is checked from the signature, chain and consistency checks: a failed one fails the page, a missing one leaves it unchecked", () => {
    const state = (mutate: (c: Json[]) => void): string => {
      const m = mesh();
      mutate(m["checks"] as Json[]);
      const container = document.createElement("div");
      renderHistoryView(m, container);
      return (
        container
          .querySelector('[data-trust-row="chain"]')
          ?.getAttribute("data-state") ?? ""
      );
    };
    expect(state(() => undefined)).toBe("passed");
    expect(
      state((c) => {
        c.splice(
          c.findIndex((x) => x["id"] === "consistency"),
          1,
        );
      }),
    ).toBe("not-checked");
    expect(
      state((c) => {
        (c.find((x) => x["id"] === "checkpoint_chain") as Json)["status"] =
          "fail";
      }),
    ).toBe("failed");
  });
  it("the chain row keeps its witness's own result: passed names it, failed fails the row, none and unchecked name no one", () => {
    const row = (state: Json): { text: string; state: string } => {
      const m = clone(vectors.cases["mesh-witness-own"]) as Json;
      (m["chain"] as Json)["witness"] = state;
      const d = document.createElement("div");
      d.innerHTML = html(m);
      const r = d.querySelector('[data-trust-row="chain"]');
      return {
        text: r?.textContent ?? "",
        state: r?.getAttribute("data-state") ?? "",
      };
    };
    const base =
      "127 entries in this node's log, last sealed Nov 3, 2026, 18:07 UTC";
    const meaning =
      ". This is the size of the log up to its latest checkpoint. It can include empty filler entries, so it is not a number of deals, requests or records.";
    expect(row({ state: "failed" })).toEqual({
      text: `✗ failed: ${base} · the witness's time-stamp didn't verify${meaning}`,
      state: "failed",
    });
    for (const s of ["none", "not_checked"])
      expect(row({ state: s })).toEqual({
        text: `◐ reported, not checked here: ${base}${meaning}`,
        state: "reported",
      });
    expect(
      row({ state: "passed", at: "2026-11-03T18:07:20Z", by: "w.example" })
        .text,
    ).toContain(`${base} by w.example`);
  });
  it("a page without a chain draws no chain row, and a chain-only page draws one with no deal rows", () => {
    const empty = document.createElement("div");
    empty.innerHTML = html(clone(vectors.cases["mesh-no-checkpoints"] as Json));
    expect(empty.querySelector('[data-trust-row="chain"]')).toBeNull();
    const sealed = document.createElement("div");
    sealed.innerHTML = html(clone(vectors.cases["mesh-empty-sealed"] as Json));
    expect(sealed.querySelector('[data-trust-row="chain"]')).not.toBeNull();
    expect(sealed.querySelectorAll('[data-history="row"]').length).toBe(0);
  });
  it("the as-of time of the node's last seal is the chain's, not a row's", () => {
    const text = textOf(html(exch()));
    expect(text).toContain("last sealed Nov 3, 2026, 18:07 UTC");
    expect(text).not.toContain("Cut Nov 3");
  });
});

describe("refusals", () => {
  const refused = (input: unknown, ov?: unknown): readonly string[] => {
    const built = buildHistoryView(input, ov);
    expect(built.ok).toBe(false);
    expect(() => historyViewHtml(input, ov)).toThrow(/history-view refused/u);
    const container = document.createElement("div");
    expect(renderHistoryView(input, container, ov)).toBe(false);
    expect(
      container.querySelector('[data-history="refused"]')?.textContent,
    ).toContain("This page can't show this history");
    return built.ok ? [] : built.reasons;
  };

  it("an unknown member", () => {
    expect(refused({ ...mesh(), filled: true }).join()).toContain(
      "input.filled",
    );
  });
  it("an unknown check id", () => {
    const m = mesh();
    (m["checks"] as Json[]).push({ id: "trust_me", status: "pass" });
    expect(refused(m).join()).toContain("checks[");
  });
  it("a passed witness slot without at", () => {
    const m = exch();
    ((m["rows"] as Json[])[0] as Json)["witness"] = {
      state: "passed",
      by: "w",
    };
    expect(refused(m).join()).toContain("a passed slot needs at");
  });
  it("a passed second-signature slot without by", () => {
    const m = exch();
    ((m["rows"] as Json[])[0] as Json)["second_signature"] = {
      state: "passed",
      at: "2026-11-03T12:00:00Z",
    };
    expect(refused(m).join()).toContain("needs by");
  });
  describe("the directory's key mark (#638)", () => {
    const rowOf = (m: Json, i = 0): Json => (m["rows"] as Json[])[i] as Json;
    const chainOf = (m: Json): Json => m["chain"] as Json;
    const withMark = (own: unknown): Json => {
      const m = clone(vectors.cases["mesh-witnessed"]) as Json;
      (rowOf(m)["witness"] as Json)["own"] = own;
      return m;
    };
    it("a mark that is not true is malformed", () => {
      for (const own of [false, "true", 1, null])
        expect(refused(withMark(own)).join(), String(own)).toContain(
          "witness.own: is not true",
        );
    });
    it("a mark on a slot that is not a passed witness naming its witness", () => {
      const m = clone(vectors.cases["mesh-witnessed"]) as Json;
      (rowOf(m, 1)["witness"] as Json)["own"] = true;
      expect(refused(m).join()).toContain("only for a passed witness slot");
      const n = clone(vectors.cases["mesh-witnessed"]) as Json;
      delete (rowOf(n)["witness"] as Json)["by"];
      (rowOf(n)["witness"] as Json)["own"] = true;
      expect(refused(n).join()).toContain("only for a passed witness slot");
      // The chain's witness is a witness slot too, with the same rule.
      const c = clone(vectors.cases["mesh-witness-own"]) as Json;
      (chainOf(c)["witness"] as Json)["state"] = "none";
      expect(refused(c).join()).toContain("input.chain.witness.own");
    });
    it("a mark on a second signature", () => {
      const m = clone(vectors.cases["mesh-witnessed"]) as Json;
      rowOf(m)["second_signature"] = {
        state: "passed",
        by: "them",
        at: "2026-11-03T12:00:09Z",
        own: true,
      };
      expect(refused(m).join()).toContain("second_signature");
    });
    it("own_witnesses without a witnesses list, outside it, twice or not as a list", () => {
      const sharingOf = (m: Json): Json => m["sharing"] as Json;
      const base = (): Json => {
        const m = clone(vectors.cases["mesh-witnessed"]) as Json;
        sharingOf(m)["witnesses"] = ["a.example", "b.example"];
        return m;
      };
      const none = clone(vectors.cases["mesh-witnessed"]) as Json;
      delete sharingOf(none)["witnesses"];
      sharingOf(none)["own_witnesses"] = [0];
      expect(refused(none).join()).toContain("lists witnesses");
      for (const [bad, reason] of [
        [[2], "not a place"],
        [[-1], "not a place"],
        [[0.5], "not a place"],
        [["0"], "not a place"],
        [[0, 0], "listed twice"],
        [0, "not a list"],
      ] as [unknown, string][]) {
        const m = base();
        sharingOf(m)["own_witnesses"] = bad;
        expect(refused(m).join(), JSON.stringify(bad)).toContain(reason);
      }
    });
    it("two spellings of one witness marked differently: the mark never spreads by name, across rows, the chain and the settings", () => {
      const m = clone(vectors.cases["mesh-witnessed"]) as Json;
      (rowOf(m)["witness"] as Json)["by"] = "https://example.org/ASG";
      (rowOf(m)["witness"] as Json)["own"] = true;
      (m["sharing"] as Json)["witnesses"] = ["https://example.org/asg"];
      expect(refused(m).join()).toContain("marks both ways");
      const c = clone(vectors.cases["mesh-witness-own"]) as Json;
      (chainOf(c)["witness"] as Json)["by"] = "witness.agentactioncapsule.org";
      (c["sharing"] as Json)["own_witnesses"] = [];
      expect(refused(c).join()).toContain("marks both ways");
    });
  });
  it("an unknown setting value", () => {
    const m = mesh();
    (m["sharing"] as Json)["history_segments"] = "prospective";
    expect(refused(m).join()).toContain("history_segments");
  });
  it("a stated setting of the wrong type", () => {
    const m = mesh();
    (m["sharing"] as Json)["record_at_completion"] = null;
    expect(refused(m).join()).toContain("record_at_completion");
  });
  it("a node page whose sharing is missing or not an object", () => {
    const m = mesh();
    m["sharing"] = "yes";
    expect(refused(m).join()).toContain("input.sharing");
    delete m["sharing"];
    expect(refused(m).join()).toContain("input.sharing");
  });
  it("a checkpoint row, and the old checkpoint page kind, are refused and say where checkpoints go", () => {
    const m = exch();
    ((m["rows"] as Json[])[0] as Json)["kind"] = "checkpoint";
    expect(refused(m).join()).toContain("the checkpoint chain goes in `chain`");
    const k = exch();
    k["kind"] = "checkpoint";
    expect(refused(k).join()).toContain("as `chain`");
  });
  it("a Goose stream holder", () => {
    const m = mesh();
    (m["holder"] as Json)["stream"] = "goose";
    expect(refused(m).join()).toContain("input.holder.stream");
  });
  it("rows_shared false beside rows", () => {
    const m = exch();
    m["rows_shared"] = false;
    expect(refused(m).join()).toContain("input.rows_shared");
  });
  it("an overlay on a neutral page", () => {
    expect(refused(mesh(), overlay).join()).toContain(
      "a neutral page takes no overlay",
    );
  });
  it("an overlay with an unknown key or a changed placeholder", () => {
    const muse = clone(vectors.cases["muse-owner"]);
    expect(
      refused(muse, { id: "x", entries: { "stamp.filled": "YES" } }).join(),
    ).toContain("overlay.entries.stamp.filled");
    expect(
      refused(muse, { id: "x", entries: { "row.opened": "Opened" } }).join(),
    ).toContain("placeholders");
  });
  it("a malformed time", () => {
    expect(refused({ ...mesh(), built_at: "yesterday" }).join()).toContain(
      "built_at",
    );
  });
});

describe("the stand-in's round 1 (PR 249)", () => {
  const page = (input: unknown, ov?: unknown): HTMLElement => {
    const container = document.createElement("div");
    renderHistoryView(input, container, ov);
    return container;
  };
  const hero = (p: HTMLElement): string =>
    p.querySelector('[data-history="hero"]')?.textContent ?? "";

  it("a node page's first line is this run's count, outcomes and when the log was last sealed", () => {
    expect(hero(page(vectors.cases["mesh-witnessed"]))).toBe(
      "2 deals this run: 1 paid, 1 not met · last sealed Nov 3, 2026, 18:07 UTC",
    );
    const one = clone(vectors.cases["mesh-witnessed"]) as Json;
    (one["rows"] as Json[]).pop();
    expect(hero(page(one))).toBe(
      "1 deal this run: 1 paid · last sealed Nov 3, 2026, 18:07 UTC",
    );
  });

  it("refuses a recipient deal page that names no one", () => {
    const m = clone(vectors.cases["muse-picked-shared"]) as Json;
    m["holder"] = {};
    delete m["picked"];
    expect(buildHistoryView(m, overlay).ok).toBe(false);
  });

  // RECORDED per row by the deal report check (Sherlock2, F10): filled when
  // it passed, not drawn when it did not run (the checks list says that once
  // for the card), and a failed check draws no rows at all.
  const withDealReport = (status: string): HTMLElement => {
    const m = clone(vectors.cases["muse-owner"]) as Json;
    for (const c of m["checks"] as Json[])
      if (c["id"] === "deal_report") c["status"] = status;
    return page(m, overlay);
  };
  const recorded = (p: HTMLElement): Element[] =>
    [...p.querySelectorAll('[data-history="row"] .cvh-stamp')].filter((e) =>
      e.textContent?.startsWith("RECORDED"),
    );

  // RECORDED means checkpointed (Steven, #384); the deal report check says
  // only that each deal was read with its own report, so it never fills it.
  it("the deal report check fills no RECORDED stamp: rows, or no rows when it failed", () => {
    const rows = ((vectors.cases["muse-owner"] as Json)["rows"] as Json[])
      .length;
    const passed = withDealReport("pass");
    expect(passed.querySelectorAll('[data-history="row"]')).toHaveLength(rows);
    expect(recorded(passed)).toHaveLength(0);
    const notRun = withDealReport("not_run");
    expect(notRun.querySelectorAll('[data-history="row"]')).toHaveLength(rows);
    expect(recorded(notRun)).toHaveLength(0);
    const failed = withDealReport("fail");
    expect(failed.querySelectorAll('[data-history="row"]')).toHaveLength(0);
  });

  // A node page takes the name its caller passes (#1382), else its short key.
  it("titles a node page with the name it is given, else the node's short key", () => {
    const node = clone(vectors.cases["mesh-witness-own"] as Json);
    const title = (input: Json): string =>
      page(input).querySelector(".cvh-title, h1")?.textContent ?? "";
    expect(title(node)).toContain("History · signing key ");
    (node["holder"] as Json)["name"] = "   ";
    expect(title(node)).toContain("History · signing key ");
    (node["holder"] as Json)["name"] = "mini (3f9a1c2b)";
    expect(title(node)).toMatch(
      /^History · signing key \S+ · “mini \(3f9a1c2b\)”$/u,
    );
    // A URL or a bare hostname reads as the node's own string without quotes (#659).
    (node["holder"] as Json)["name"] = "mini.example.org";
    expect(title(node)).toMatch(
      /^History · signing key \S+ · mini\.example\.org$/u,
    );
  });

  // The callout names the card's holder exactly when the title does
  // (header.title.person), from the same field (Sherlock2, F10).
  const callout = (p: HTMLElement): string =>
    p.querySelector('[data-history="does-not-show"]')?.textContent ?? "";
  it("a card titled with its holder's name names the holder in its callout; other cards say this side", () => {
    const person = clone(vectors.cases["muse-picked-shared"]) as Json;
    delete person["picked"];
    person["audience"] = { kind: "anyone" };
    const named = page(person);
    expect(named.querySelector(".cvh-title, h1")?.textContent).toContain(
      "History · Steven",
    );
    expect(callout(named)).toContain(
      "Each deal's outcome here is what Steven recorded, not a confirmed outcome.",
    );
    const shared = clone(vectors.cases["muse-picked-shared"]) as Json;
    delete shared["picked"];
    expect(callout(page(shared))).toContain("what this side recorded");
    expect(callout(page(clone(vectors.cases["muse-owner"]) as Json))).toContain(
      "what this side recorded",
    );
  });

  it("a failed deal report check: the hero says it once, no rows and no callout", () => {
    const p = withDealReport("fail");
    expect(p.querySelector('[data-history="hero"]')?.textContent).toContain(
      "This history didn't verify, so this page shows none of it.",
    );
    expect(p.querySelectorAll('[data-history="row"]')).toHaveLength(0);
    expect(p.querySelector('[data-history="does-not-show"]')).toBeNull();
  });

  it("a deal page that does not list the deal report check lists it once as not run", () => {
    const m = clone(vectors.cases["muse-owner"]) as Json;
    m["checks"] = (m["checks"] as Json[]).filter(
      (c) => c["id"] !== "deal_report",
    );
    const p = page(m, overlay);
    expect(p.querySelectorAll('[data-history="row"]').length).toBeGreaterThan(
      0,
    );
    expect(recorded(p)).toHaveLength(0);
    // Once among the checks; the Technical details section says again what was reported about it (#693).
    p.querySelector("[data-technical-details]")?.remove();
    expect(
      p.textContent?.split("Each deal was read with its own report").length,
    ).toBe(2);
  });

  it("with only the deal report check, not run, the page draws no seal and no checked note", () => {
    const m = clone(vectors.cases["muse-owner"]) as Json;
    m["checks"] = [{ id: "deal_report", status: "not_run" }];
    const p = page(m, overlay);
    expect(p.querySelector(".cvh-seal-title")).toBeNull();
    expect(p.textContent).not.toContain("did not check how these records");
    expect(p.textContent).not.toContain("These checks");
  });

  it("a failed witness check shows in its badge and its trust row", () => {
    const m = clone(vectors.cases["mesh-witnessed"]) as Json;
    (m["checks"] as Json[]).push({ id: "witness", status: "fail" });
    const badge = page(m).querySelector('[data-badge="witnessed"]');
    expect(badge?.getAttribute("data-state")).toBe("failed");
    expect(badge?.textContent).toContain("✗ failed");
    expect(
      page(m)
        .querySelector('[data-trust-row="witnessed"]')
        ?.getAttribute("data-state"),
    ).toBe("failed");
  });

  it("a page with no rows draws no badges or tiles, and its trust section is still there", () => {
    for (const name of [
      "muse-empty",
      "mesh-refused",
      "goose-no-checkpoints",
      "mesh-no-checkpoints",
      "mesh-chain-fails",
    ]) {
      const p = page(vectors.cases[name], overlayFor(name));
      expect(p.querySelector('[data-history="badges"]'), name).toBeNull();
      expect(p.querySelector('[data-history="tiles"]'), name).toBeNull();
      expect(p.textContent, name).not.toMatch(/Locked as it happened/u);
    }
    // A sealed log with no deal in it still says how it is locked, from the chain's own checks, and draws no badge.
    for (const name of ["mesh-service-history", "mesh-empty-sealed"]) {
      const p = page(vectors.cases[name]);
      expect(p.querySelector('[data-history="badges"]'), name).toBeNull();
      expect(p.querySelector('[data-history="tiles"]'), name).toBeNull();
      expect(p.textContent, name).toContain("Locked as it happened.");
    }
  });

  it("every row draws the same three badges in one order, on every kind of page", () => {
    for (const name of [
      "muse-owner",
      "mesh-witnessed",
      "goose-advertised-policy",
      "mesh-saved-evidence-card",
      "mesh-saved-evidence-service-history",
    ]) {
      const p = page(vectors.cases[name], overlayFor(name));
      const rows = p.querySelectorAll('[data-history="row"]');
      expect(rows.length, name).toBeGreaterThan(0);
      for (const row of rows)
        expect(
          [...row.querySelectorAll(".cvh-stamp-name")].map(
            (e) => e.textContent,
          ),
          name,
        ).toEqual(["Both sides signed", "Witnessed", "Countersigned"]);
      expect(
        [...p.querySelectorAll('[data-history="badges"] [data-badge]')].map(
          (e) => e.getAttribute("data-badge"),
        ),
        name,
      ).toEqual(["signed", "witnessed", "countersigned"]);
    }
  });

  it("Both sides signed fills from the rows and its own check, and the badge, the trust row and the stamps agree", () => {
    // No row carries the slot and no check ran: nothing here to check.
    for (const name of [
      "mesh-witnessed",
      "goose-advertised-policy",
      "muse-owner",
    ]) {
      const p = page(vectors.cases[name], overlayFor(name));
      expect(
        p.querySelector('[data-badge="signed"]')?.getAttribute("data-state"),
        name,
      ).toBe("not-checked");
      expect(
        p
          .querySelector('[data-trust-row="signed"]')
          ?.getAttribute("data-state"),
        name,
      ).toBe("not-checked");
      expect(
        p.querySelector('[data-trust-row="signed"]')?.textContent,
        name,
      ).toContain("not the agreement both sides signed");
    }
    const state = (mutate: (m: Json) => void): string[] => {
      const m = clone(vectors.cases["mesh-saved-evidence-card"]) as Json;
      mutate(m);
      const p = page(m);
      return [
        p.querySelector('[data-badge="signed"]')?.getAttribute("data-state") ??
          "",
        p
          .querySelector('[data-trust-row="signed"]')
          ?.getAttribute("data-state") ?? "",
      ];
    };
    const check = (m: Json): Json =>
      (m["checks"] as Json[]).find((c) => c["id"] === "both_sides_signed")!;
    // Every row carries it and the check passed: the scripted page ran it here, so it reads passed.
    expect(state(() => undefined)).toEqual(["passed", "passed"]);
    expect(state((m) => (check(m)["status"] = "fail"))).toEqual([
      "failed",
      "failed",
    ]);
    expect(
      state((m) => {
        ((m["rows"] as Json[])[0] as Json)["both_sides_signed"] = {
          state: "failed",
        };
      }),
    ).toEqual(["failed", "failed"]);
    expect(
      state((m) => {
        ((m["rows"] as Json[])[0] as Json)["both_sides_signed"] = {
          state: "none",
        };
      }),
    ).toEqual(["not-checked", "not-checked"]);
    // A passed slot with no check that passed fills nothing.
    expect(state((m) => (check(m)["status"] = "not_run"))).toEqual([
      "not-checked",
      "not-checked",
    ]);
  });

  it("a row's Both sides signed stamp follows the same check the badge does", () => {
    const stamps = (mutate: (m: Json) => void): string[] => {
      const m = clone(vectors.cases["mesh-saved-evidence-card"]) as Json;
      mutate(m);
      return [...page(m).querySelectorAll('[data-history="row"]')].map(
        (r) => r.querySelector(".cvh-stamp")?.getAttribute("data-state") ?? "",
      );
    };
    const setCheck = (m: Json, status: string): void => {
      (
        (m["checks"] as Json[]).find(
          (c) => c["id"] === "both_sides_signed",
        ) as Json
      )["status"] = status;
    };
    expect(stamps(() => undefined)).toEqual(["passed", "passed"]);
    expect(stamps((m) => setCheck(m, "fail"))).toEqual(["failed", "failed"]);
    expect(stamps((m) => setCheck(m, "not_run"))).toEqual([
      "not_checked",
      "not_checked",
    ]);
    expect(
      stamps((m) => {
        m["checks"] = (m["checks"] as Json[]).filter(
          (c) => c["id"] !== "both_sides_signed",
        );
      }),
    ).toEqual(["not_checked", "not_checked"]);
  });

  it("the Both sides signed stamp says where its pass came from, and when it covers only some steps", () => {
    const input = (through?: Json): Json => {
      const m = clone(vectors.cases["mesh-saved-evidence-card"]) as Json;
      if (through)
        (((m["rows"] as Json[])[0] as Json)["both_sides_signed"] as Json)[
          "through"
        ] = through;
      return m;
    };
    const shapes = (container: Element): string[] =>
      [...container.querySelectorAll('[data-history="row"]')].map(
        (r) => r.querySelector(".cvh-stamp")?.getAttribute("data-shape") ?? "",
      );
    // A scripted page ran the check: filled. A static page reports the builder's: a ring, "reported".
    expect(shapes(page(input()))).toEqual(["filled", "filled"]);
    const d = document.createElement("div");
    d.innerHTML = historyViewHtml(input());
    expect(shapes(d)).toEqual(["reported", "reported"]);
    expect(d.textContent).toContain("Reported, not checked here");
    const part = page(input({ k: 1, n: 3 }));
    expect(shapes(part)).toEqual(["partial", "filled"]);
    expect(part.textContent).toContain("through step 1 of 3");
    // The source is the page's, not the coverage's: a scripted partial stamp is not "reported", a static one is.
    const first = (c: Element): Element | null =>
      c.querySelector('[data-history="row"] .cvh-stamp');
    expect(first(part)?.getAttribute("data-state")).toBe("passed");
    expect(first(part)?.querySelector(".cvh-sr")).toBeNull();
    const staticPart = document.createElement("div");
    staticPart.innerHTML = historyViewHtml(input({ k: 1, n: 3 }));
    expect(first(staticPart)?.getAttribute("data-state")).toBe("reported");
    expect(first(staticPart)?.getAttribute("data-shape")).toBe("partial");
    expect(first(staticPart)?.querySelector(".cvh-sr")?.textContent).toBe(
      "Reported, not checked here",
    );
  });

  it('speaks of "your records" only on a person\'s own page, never on a node page or a copy made to send', () => {
    const row = (name: string): string =>
      page(vectors.cases[name], overlayFor(name)).textContent ?? "";
    expect(row("mesh-saved-evidence-card")).toContain(
      "Both sides signed this exchange: the agreement, not its outcome.",
    );
    expect(row("mesh-saved-evidence-card")).not.toContain("your records");
    const none = clone(vectors.cases["mesh-saved-evidence-card"]) as Json;
    ((none["rows"] as Json[])[0] as Json)["both_sides_signed"] = {
      state: "none",
    };
    expect(page(none).textContent).toContain(
      "No signature from the other side on this record",
    );
    // A person's own store speaks of "your records"; a copy made to send does not.
    const muse = clone(vectors.cases["muse-owner"]) as Json;
    ((muse["rows"] as Json[])[0] as Json)["both_sides_signed"] = {
      state: "passed",
      at: "2026-10-20T15:48:00Z",
    };
    (muse["checks"] as Json[]).push({
      id: "both_sides_signed",
      status: "pass",
    });
    expect(page(muse, overlay).textContent).toContain(
      "Their signed agreement is in your records: the agreement, not its outcome.",
    );
    muse["reader"] = "recipient";
    muse["audience"] = { kind: "shared", for: "Ada" };
    muse["holder"] = { name: "Steven" };
    expect(page(muse, overlay).textContent).not.toContain("your records");
  });
  it("the Countersigned badge reads the rows and the check, and its trust row says the same", () => {
    const state = (states: string[], checkFails: boolean): string => {
      const m = clone(vectors.cases["muse-owner"]) as Json;
      (m["rows"] as Json[]).forEach((r, i) => {
        r["second_signature"] =
          states[i] === "passed"
            ? { state: "passed", by: "Ada", at: "2026-10-23T11:00:00Z" }
            : { state: states[i] };
      });
      (m["checks"] as Json[])[2]!["status"] = checkFails ? "fail" : "pass";
      const p = page(m, overlayFor("muse-owner"));
      const badge = p
        .querySelector('[data-badge="countersigned"]')
        ?.getAttribute("data-state");
      expect(
        p
          .querySelector('[data-trust-row="countersigned"]')
          ?.getAttribute("data-state"),
      ).toBe(badge);
      return badge ?? "";
    };
    expect(state(["none", "passed", "failed"], false)).toBe("failed");
    expect(state(["passed", "passed", "passed"], true)).toBe("failed");
    // Every row countersigned and the check passed: reported by the builder, never "passed" on a static page.
    expect(state(["passed", "passed", "passed"], false)).toBe("reported");
    // Some rows countersigned and the check passed (#641): the same state, the line beside it counting the rows.
    expect(state(["none", "passed", "passed"], false)).toBe("reported");
    expect(state(["none", "none", "none"], false)).toBe("not-checked");
  });

  it("shows the node's full key id in About this file", () => {
    const m = mesh();
    const node = (m["holder"] as Json)["node"] as string;
    expect(
      page(m).querySelector("[data-technical-details] [data-about] code")
        ?.textContent,
    ).toBe(node);
  });

  it("keeps a reason's $ sequences as written", () => {
    const container = document.createElement("div");
    renderHistoryView({ ...mesh(), "$&": 1 }, container);
    expect(container.textContent).toContain("input.$&");
  });
});

describe("who ran the checks, on a static page and a scripted one (#530)", () => {
  const page = Object.entries(vectors.cases).filter(
    ([, c]) =>
      (c["checked"] as { where?: string } | undefined)?.where === "page",
  );
  const noteOf = (html: string): string => {
    const div = document.createElement("div");
    div.innerHTML = html;
    return (
      [...div.querySelectorAll(".cvh-note")]
        .map((n) => n.textContent ?? "")
        .find((t) => t.startsWith("These checks ")) ?? ""
    );
  };

  it("the vectors include the mesh cases that name the page", () => {
    expect(page.map(([n]) => n)).toEqual(
      expect.arrayContaining(["mesh-service-history", "mesh-peers"]),
    );
  });

  for (const [name, input] of page) {
    const by = (input["checked"] as { by: string }).by;
    it(`${name}: a static page names who ran the checks and never says the browser did`, () => {
      for (const html of [
        historyViewHtml(input, overlayFor(name)),
        historyViewDocument(input, overlayFor(name)),
      ]) {
        expect(html).not.toMatch(/in this browser/iu);
        const note = noteOf(html);
        // Pages where no check passed or failed draw no such sentence.
        if (note !== "") {
          expect(note).toMatch(/^These checks cover the records as of /u);
          expect(note).toContain(`(${by})`);
        }
      }
    });

    it(`${name}: a scripted page keeps saying its checks ran when the page opened`, () => {
      const container = document.createElement("div");
      renderHistoryView(input, container, overlayFor(name), {
        localTime: false,
      });
      const note = noteOf(container.innerHTML);
      const staticNote = noteOf(historyViewHtml(input, overlayFor(name)));
      if (staticNote !== "")
        expect(note).toBe(
          `These checks ran in this browser when the page opened (${by}).`,
        );
    });
  }
});

describe("the page verdict", () => {
  const drawn = (input: unknown, ov?: unknown): HTMLElement => {
    const container = document.createElement("div");
    renderHistoryView(input, container, ov);
    return container;
  };

  it("a failed log check draws no rows or counts, and shows the failed check in the trust section", () => {
    const page = drawn(vectors.cases["mesh-chain-fails"]);
    expect(page.querySelector('[data-history="rows"]')).toBeNull();
    expect(page.querySelector('[data-history="badges"]')).toBeNull();
    expect(page.querySelector('[data-history="tiles"]')).toBeNull();
    expect(page.querySelector('[data-history="hero"]')?.textContent).toBe(
      "This history didn't verify, so this page shows none of it.",
    );
    const panel = page.querySelector('[data-section="trust"]');
    expect(
      panel?.querySelector('[data-trust-row][data-state="failed"]')
        ?.textContent,
    ).toContain("Each checkpoint names the one before");
  });

  it("a failed stamp stays in its row, and every deal is still drawn", () => {
    const page = drawn(vectors.cases["muse-owner"], overlay);
    expect(page.querySelectorAll('[data-history="row"]').length).toBe(3);
    expect(
      page.querySelectorAll('.cvh-stamp[data-state="failed"]').length,
    ).toBe(1);
  });

  it("the first line of a page claims no check, so a node page never says every signature checks", () => {
    for (const name of [
      "mesh-witnessed",
      "mesh-service-history",
      "mesh-every-signature",
    ]) {
      const hero = drawn(vectors.cases[name]).querySelector(
        '[data-history="hero"] [data-headline]',
      );
      expect(hero?.getAttribute("data-claims"), name).toBe("");
      expect(hero?.textContent, name).not.toMatch(/signature/u);
    }
  });

  it("the empty states say what is true: no deals yet, none shown, or the node declined to answer", () => {
    const hero = (name: string): string | null | undefined =>
      drawn(vectors.cases[name], overlayFor(name)).querySelector(
        '[data-history="hero"]',
      )?.textContent;
    // A shared page with no deal in it, and no log sealed yet.
    expect(hero("goose-no-checkpoints")).toBe("No deals yet.");
    expect(hero("mesh-no-checkpoints")).toBe("No deals yet.");
    // A shared page with no deal in it and a sealed log: Steven's ruled line.
    expect(hero("mesh-empty-sealed")).toBe(
      "No deals yet · 127 entries in this node's sealed log",
    );
    // A public summary shows no exchange by design, so it never says the node has none (Sherlock2, #657).
    expect(hero("mesh-service-history")).toBe(
      "No deals shown · 127 entries in this node's sealed log",
    );
    expect(
      drawn(vectors.cases["mesh-service-history"]).querySelector(
        '[data-history="does-not-show"]',
      )?.textContent,
    ).toContain("What any deal or request said or how it went.");
    // One sealed entry says it in the singular.
    const one = clone(vectors.cases["mesh-empty-sealed"]) as Json;
    ((one["chain"] as Json)["entries"] as unknown) = 1;
    expect(drawn(one).querySelector('[data-history="hero"]')?.textContent).toBe(
      "No deals yet · 1 entry in this node's sealed log",
    );
    expect(hero("muse-empty")).toBe("There are no deals in this store yet.");
    const refusedPage = drawn(vectors.cases["mesh-refused"]);
    expect(
      refusedPage.querySelector('[data-history="hero"]')?.textContent,
    ).toContain("The node declined to answer.");
    // The node's own token is a record, said in the trust section and not above it (V5, #619).
    expect(
      refusedPage.querySelector('[data-history="hero"]')?.textContent,
    ).not.toContain("no_checkpoint");
    expect(
      refusedPage.querySelector('[data-history="refused-reason"]')?.textContent,
    ).toContain("no_checkpoint");
  });

  it("only a passed slot fills", () => {
    const page = drawn(vectors.cases["mesh-witnessed"]);
    const filled = [
      ...page.querySelectorAll('.cvh-stamp[data-filled="yes"]'),
    ].map((e) => e.textContent);
    expect(filled).toContain(
      "WitnessedWitnessed: Nov 3, 2026, 12:00 UTC · by witness.agentactioncapsule.org",
    );
    for (const e of page.querySelectorAll(
      '.cvh-stamp[data-state="not_checked"], .cvh-stamp[data-state="none"]',
    ))
      expect(e.getAttribute("data-filled")).toBe("no");
  });

  it("a mesh slot that covers only some steps is a ring, never filled; k of n fills (#481)", () => {
    const shapes = (k: number, n: number): string[] => {
      const input = clone(vectors.cases["mesh-witnessed"]) as Json;
      const row = (input["rows"] as Json[])[0] as Json;
      (row["witness"] as Json)["through"] = { k, n };
      return [...drawn(input).querySelectorAll(".cvh-stamp")]
        .filter((e) => e.textContent?.startsWith("Witnessed"))
        .map(
          (e) =>
            `${e.getAttribute("data-shape")}/${e.getAttribute("data-filled")}`,
        )
        .slice(0, 1);
    };
    expect(shapes(1, 3)).toEqual(["partial/no"]);
    expect(shapes(3, 3)).toEqual(["filled/yes"]);
  });

  it("a node page's settings and callout speak of deals and exchanges, and carry no checkpoint rows", () => {
    const page = drawn(vectors.cases["mesh-witnessed"]);
    expect(page.querySelectorAll('[data-history="row"]').length).toBe(2);
    expect(
      [...page.querySelectorAll(".cvh-row-title")].map((e) => e.textContent),
    ).toEqual([
      "Sold 2,000 tokens to node 8146640f02…",
      "Bought a summary from node 5ab1c3e790…",
    ]);
    expect(page.textContent).not.toMatch(
      /Cut Nov|COUNTERSIGNED|TIME-STAMPED|RECORDED/u,
    );
  });

  it("says what is not stated, rather than leaving it out", () => {
    const shares =
      drawn(vectors.cases["goose-advertised-policy"]).querySelector(
        '[data-history="shares"]',
      )?.textContent ?? "";
    expect(shares).toContain("This node's settings don't say");
  });

  it("a policy that states none of the five settings says so once, in one sentence, and invents no value (and no stranger rule beside a stated stranger_safe)", () => {
    const shares =
      drawn(vectors.cases["goose-policy-share-deal-half-only"]).querySelector(
        '[data-history="shares"]',
      )?.textContent ?? "";
    expect(shares.split("settings don't say").length - 1).toBe(1);
    expect(
      [
        ...drawn(
          vectors.cases["goose-policy-share-deal-half-only"],
        ).querySelectorAll('[data-history="shares"] li'),
      ].filter((l) => l.textContent?.includes("don't say")),
    ).toHaveLength(1);
    for (const invented of [
      "With anyone: the Service History",
      "Only with the other side of an exchange, when they ask",
      "Sent on its own",
      "If this node asks a referee to compare two answers",
      "With any node that asks by an exchange's id",
      "(off on this node)",
      "No witnesses named.",
    ])
      expect(shares).not.toContain(invented);
    expect(shares).not.toContain("Never: a record");
    expect(shares).toContain(
      "This node's settings don't say: whether its Service History (exchanges served each week) goes to anyone; whether the other side of an exchange can ask for that exchange's record; whether it tells a node that asks by exchange id if it holds that exchange's half; whether it sends the sealed record when an exchange completes; whether referee verdicts it asks for go to the nodes judged; whether it asks a referee (a third machine) to check differing answers; which witnesses get its checkpoints.",
    );
    // stranger_safe is stated, so it is not also said that the rule about
    // strangers is unstated.
    expect(shares).not.toContain("prove who they are");
    expect(shares).toContain("even a stranger: the History Card");
  });

  it("draws one line each for what a Goose policy does state", () => {
    const shares =
      drawn(vectors.cases["goose-policy-share-deal-half-only"]).querySelector(
        '[data-history="shares"]',
      )?.textContent ?? "";
    expect(shares).toContain(
      "Only with the other side of an exchange: that exchange's half of the record.",
    );
    expect(shares).toContain(
      "With anyone who asks, even a stranger: the History Card.",
    );
    const items = [
      ...drawn(
        vectors.cases["goose-policy-share-deal-half-only"],
      ).querySelectorAll('[data-history="shares"] li'),
    ].map((l) => l.textContent);
    // The list does not name checkpoints, so no checkpoint summary leads (#1391).
    expect(shares).not.toContain("a summary of its checkpoints");
    expect(items[0]).toContain("half of the record");
    expect(items[1]).toContain("even a stranger");
  });

  it("draws nothing for share_deal_half and stranger_safe when absent, and says so for an empty list", () => {
    const m = mesh();
    const base = drawn(m).querySelector('[data-history="shares"]')?.textContent;
    expect(base).not.toContain("even a stranger");
    expect(base).not.toContain("half of the record");
    m["sharing"] = { stranger_safe: ["history_card/1", "odd/9"] };
    expect(
      drawn(m).querySelector('[data-history="shares"]')?.textContent,
    ).toContain("even a stranger: the History Card, odd/9.");
    m["sharing"] = { stranger_safe: [] };
    expect(
      drawn(m).querySelector('[data-history="shares"]')?.textContent,
    ).toContain("Nothing goes to a stranger.");
    // A stated, empty allowlist is still a statement: no unstated stranger rule.
    expect(
      drawn(m).querySelector('[data-history="shares"]')?.textContent,
    ).not.toContain("prove who they are");
  });

  it("a stated member keeps its line when its neighbours are absent", () => {
    const m = mesh();
    m["sharing"] = { history_segments: "peers" };
    const shares =
      drawn(m).querySelector('[data-history="shares"]')?.textContent ?? "";
    expect(shares).toContain("With any node that signs its request");
    expect(shares).toContain(
      "This node's settings don't say: whether its Service History (exchanges served each week) goes to anyone; whether it tells a node that asks by exchange id",
    );
    expect(shares).not.toContain("can ask for that exchange's record");
  });

  it("names only the settings that are not stated, and no sentence when all are", () => {
    const m = mesh();
    m["sharing"] = {
      standard_history: true,
      history_segments: "peers",
      record_at_completion: "off",
      adjudications: "off",
      exchange_corroboration: true,
      adjudicate_differing_twins: true,
      witnesses: ["w1"],
    };
    const all =
      drawn(m).querySelector('[data-history="shares"]')?.textContent ?? "";
    expect(all).not.toContain("settings don't say");
    delete (m["sharing"] as Record<string, unknown>)["witnesses"];
    const some =
      drawn(m).querySelector('[data-history="shares"]')?.textContent ?? "";
    expect(some).toContain(
      "This node's settings don't say which witnesses get its checkpoints.",
    );
  });

  it("an off segments line does not claim a sealed record the node does not state", () => {
    const m = mesh();
    m["sharing"] = { history_segments: "off" };
    const shares =
      drawn(m).querySelector('[data-history="shares"]')?.textContent ?? "";
    expect(shares).toContain("(off on this node)");
    expect(shares).not.toContain("They still get the sealed record");
  });

  it("draws caller text as text, never in an attribute", () => {
    const m = mesh();
    m["holder"] = { node: '<img src=x onerror="alert(1)">' };
    const html = historyViewHtml(m);
    expect(html).not.toContain("<img");
    expect(html).toContain("&lt;img");
  });
});

describe("the History view's refusal vectors", () => {
  const refusals = read("../../vectors/history-view/refusals.json") as {
    cases: {
      name: string;
      input: unknown;
      overlay?: unknown;
      reasons: string[];
    }[];
  };
  for (const c of refusals.cases)
    it(`${c.name}: refused with these reasons, in order`, () => {
      const input = typeof c.input === "string" ? JSON.parse(c.input) : c.input;
      const built = buildHistoryView(input, c.overlay);
      expect(built.ok).toBe(false);
      if (!built.ok) expect(built.reasons).toEqual(c.reasons);
    });
});

describe("the stylesheet's dark palette (issue 310, tokens from #713)", () => {
  // The palette is the generated kit token block (tokens/tokens.json): light on `.cv-history`, the dark values in one
  // media block of their own; the hand-written rules only name tokens and set the page's own dark background once.
  const tokens = (css: string): Record<string, string> =>
    Object.fromEntries(
      [...css.matchAll(/--cv-([a-z-]+):(#[0-9a-f]{6})/gu)].map((m) => [
        m[1]!,
        m[2]!,
      ]),
    );
  const darkBlock =
    /@media screen and \(prefers-color-scheme:dark\)\{\.cv-history\{([^}]*)\}\}/u.exec(
      HISTORY_TOKENS_CSS,
    )?.[1];
  const lightBlock =
    /^\.cv-history\{([^}]*)\}/u.exec(HISTORY_TOKENS_CSS)?.[1] ?? "";
  const lum = (h: string): number => {
    const c = [1, 3, 5].map((i) => {
      const v = parseInt(h.slice(i, i + 2), 16) / 255;
      return v <= 0.03928 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
    });
    return 0.2126 * c[0]! + 0.7152 * c[1]! + 0.0722 * c[2]!;
  };
  const ratio = (a: string, b: string): number => {
    const [hi, lo] = [lum(a), lum(b)].sort((x, y) => y - x);
    return (hi! + 0.05) / (lo! + 0.05);
  };

  it("has one dark token block and one dark rule that sets the page's own background", () => {
    expect(darkBlock).toBeDefined();
    const dark = tokens(darkBlock ?? "");
    const bg = dark["color-surface"]!;
    for (const name of [
      "color-text",
      "color-text-muted",
      "color-accent",
      "color-positive-fg",
      "color-negative-fg",
    ]) {
      expect(ratio(dark[name]!, bg), name).toBeGreaterThanOrEqual(4.5);
      expect(
        ratio(dark[name]!, dark["color-surface-sunken"]!),
        `${name} on sunken`,
      ).toBeGreaterThanOrEqual(4.5);
    }
    const rule =
      /@media screen and \(prefers-color-scheme:dark\)\{\.cv-history\{background:var\(--cv-color-surface\);color-scheme:dark\}\}/gu;
    expect(historyViewStyles.match(rule)).toHaveLength(1);
  });

  it("leaves the light palette a token block with no background of its own", () => {
    expect(lightBlock).toContain("--cv-color-text:#20272e");
    expect(lightBlock).not.toContain("background");
  });
});

describe("the card page's check box stays on the card page (issue 516)", () => {
  // 0.28.0 drew the card's "Check it yourself" box with an unscoped
  // `.cvh-check` rule, which also boxed each "How this was checked" item of
  // a row-input page (`li.cvh-check`). jsdom does not resolve the box's
  // `var(--cvh-cream)` background, so its padding and margin stand for it.
  const styled = (input: Json): HTMLElement => {
    const host = document.createElement("div");
    const style = document.createElement("style");
    style.textContent = historyViewStyles;
    const page = document.createElement("div");
    expect(renderHistoryView(input, page)).toBe(true);
    host.append(style, page);
    document.body.append(host);
    return host;
  };

  it("a row-input page draws its check items without the box", () => {
    const host = styled(mesh());
    const items = host.querySelectorAll<HTMLElement>(
      '[data-history="checked"] li.cvh-check',
    );
    expect(items.length).toBeGreaterThan(0);
    for (const li of items) {
      const s = getComputedStyle(li);
      expect(s.paddingTop).toBe("");
      expect(s.marginTop).toBe("");
    }
    host.remove();
  });

  it("the card page keeps its check box", () => {
    const host = styled(vectors.cases["card-theirs"] as Json);
    const box = host.querySelector<HTMLElement>('[data-history="check"]')!;
    expect(box.classList.contains("cvh-check")).toBe(true);
    const s = getComputedStyle(box);
    expect(s.paddingTop).toBe("10px");
    expect(s.marginTop).toBe("12px");
    host.remove();
  });
});

describe("a scripted page that ran its checks says so, a static one never does (#556 V12)", () => {
  const input = vectors.cases["mesh-service-history"] as Json;
  // Every row witnessed and countersigned, and the checks behind both passed: both badges can read "passed".
  const bothPassed = (): Json => {
    const m = clone(vectors.cases["mesh-witnessed"]) as Json;
    m["checked"] = { where: "page", by: "this page" };
    (m["rows"] as Json[]).forEach((r) => {
      r["witness"] = {
        state: "passed",
        by: "Witness",
        at: "2026-11-03T18:08:00Z",
      };
      r["second_signature"] = {
        state: "passed",
        by: "Ada",
        at: "2026-11-03T18:08:00Z",
      };
    });
    const checks = (m["checks"] as Json[]).filter(
      (c) => c["id"] !== "witness" && c["id"] !== "second_signature",
    );
    checks.push(
      { id: "witness", status: "pass" },
      { id: "second_signature", status: "pass" },
    );
    m["checks"] = checks;
    return m;
  };

  it("passed, by the page, and every passed row is in the list of what the page ran", () => {
    const container = document.createElement("div");
    expect(renderHistoryView(bothPassed(), container)).toBe(true);
    const ran = [
      ...container.querySelectorAll('ul[data-checks="page"] > li'),
    ].map((li) => li.getAttribute("data-check"));
    const passed = [
      ...container.querySelectorAll('[data-trust-row][data-state="passed"]'),
    ];
    expect(passed.length).toBeGreaterThan(0);
    for (const r of passed) {
      expect(r.getAttribute("data-by")).toBe("page");
      expect(ran).toContain(r.getAttribute("data-trust-row"));
    }
    for (const id of ["witnessed", "countersigned"]) {
      expect(
        container
          .querySelector(`[data-badge="${id}"]`)
          ?.getAttribute("data-state"),
      ).toBe("passed");
      expect(ran).toContain(id);
    }
  });

  it("the static page says reported, never passed", () => {
    const div = document.createElement("div");
    div.innerHTML = historyViewHtml(bothPassed());
    const passedRow =
      '[data-trust-row][data-state="passed"], [data-badge][data-state="passed"]';
    expect(div.querySelector(passedRow)).toBeNull();
    expect(div.querySelector('ul[data-checks="page"]')).toBeNull();
    expect(
      div.querySelector('[data-badge="witnessed"]')?.getAttribute("data-state"),
    ).toBe("reported");
    // The same input and the mesh vector draw their checks as reported too.
    div.innerHTML = historyViewHtml(input);
    expect(div.querySelector(passedRow)).toBeNull();
    expect(
      div.querySelector('[data-trust-row][data-state="reported"]'),
    ).not.toBeNull();
  });
});

describe("the trust rows and the closing line say only what ran (#556 H2)", () => {
  const page = (input: unknown, ov?: unknown): Element => {
    const d = document.createElement("div");
    d.innerHTML = historyViewHtml(input, ov);
    return d;
  };
  const drawnWith = (input: unknown, ov?: unknown): HTMLElement => {
    const container = document.createElement("div");
    renderHistoryView(input, container, ov);
    return container;
  };
  const drawn = (input: unknown): HTMLElement => drawnWith(input);
  const closing = (m: Json): string | null =>
    page(m).querySelector('[data-history="closing"]')?.textContent ?? null;

  it("a badge's trust row shows the state its badge shows, in its text", () => {
    const p = page(vectors.cases["muse-owner"], overlayFor("muse-owner"));
    for (const id of ["signed", "witnessed", "countersigned"]) {
      const row = p.querySelector(`[data-trust-row="${id}"]`);
      const label: Record<string, string> = {
        passed: "✓ passed",
        reported: "◐ reported, not checked here",
        // A not-checked row leads with its mark alone; the page says what it means once (#601).
        "not-checked": "○ ",
        failed: "✗ failed",
      };
      const state = row?.getAttribute("data-state") ?? "";
      expect(row?.textContent, id).toContain(label[state]);
      if (state === "not-checked") {
        // But a reported witness answer says in its own words that the page did not check it (#1299).
        const own = row!.cloneNode(true) as Element;
        own.querySelector("[data-witness-reported]")?.remove();
        expect(own.textContent, id).not.toContain("not checked here");
      }
    }
    const notes = p.querySelectorAll('[data-history="unchecked-note"]');
    expect(notes.length).toBe(
      p.querySelector('.cvh-trust-rows > li[data-state="not-checked"]') === null
        ? 0
        : 1,
    );
  });

  it("the closing line claims the log was kept only when its checks ran here", () => {
    const m = clone(vectors.cases["mesh-witnessed"]) as Json;
    // The builder's pass is reported, not run by this page, so its closing line makes no claim (#619).
    expect(closing(m)).toContain("could not check");
    m["checked"] = { where: "page", by: "this page" };
    const scripted = (x: Json): string | null =>
      drawn(x).querySelector('[data-history="closing"]')?.textContent ?? null;
    expect(scripted(m)).toContain("only grew");
    (m["checks"] as Json[]).forEach((c) => {
      if (c["id"] === "consistency") c["status"] = "not_run";
    });
    expect(scripted(m)).toContain("could not check");
    expect(scripted(m)).not.toContain("only grew");
  });

  it("a deal page's closing line needs the deal report check", () => {
    const m = clone(vectors.cases["muse-owner"]) as Json;
    expect(
      page(m, overlayFor("muse-owner")).querySelector(
        '[data-history="closing"]',
      )?.textContent,
    ).toContain("could not check");
    m["checked"] = { where: "page", by: "this page" };
    expect(
      drawnWith(m, overlayFor("muse-owner")).querySelector(
        '[data-history="closing"]',
      )?.textContent,
    ).toContain("no saved step changed");
    m["checks"] = [{ id: "deal_report", status: "not_run" }];
    expect(
      page(m, overlayFor("muse-owner")).querySelector(
        '[data-history="closing"]',
      )?.textContent,
    ).toContain("could not check");
  });

  it("a page with no rows has no closing line", () => {
    for (const name of ["mesh-no-checkpoints", "goose-no-checkpoints"])
      expect(closing(vectors.cases[name] as Json), name).toBeNull();
  });
});

describe("the page names the directory's own witness only on a key mark (#638, #657)", () => {
  const drawn = (input: unknown): HTMLElement => {
    const container = document.createElement("div");
    expect(renderHistoryView(input, container)).toBe(true);
    return container;
  };
  const mentions = (page: HTMLElement): string[] =>
    [...page.querySelectorAll("[data-witness-mention]")].map(
      (e) => `${e.getAttribute("data-witness-own")}|${e.textContent}`,
    );
  const DOMAIN = "witness.agentactioncapsule.org";
  const LABEL = `a witness your directory lists as its own (${DOMAIN})`;
  it("a marked witness is said in the pack's own words whatever name the node gave, once, then as the witness", () => {
    // The settings list comes first in reading order, then the chain row.
    expect(mentions(drawn(vectors.cases["mesh-witness-own"]))).toEqual([
      `true|${LABEL}`,
      "true|the witness",
    ]);
  });
  it("each mention names its own source, whichever comes first (review of #1310)", () => {
    const input = clone(vectors.cases["mesh-witness-unmarked"]) as Json;
    const chain = input["chain"] as Json;
    (chain["witness"] as Json)["by"] = "timestamp.example";
    (input["sharing"] as Json)["witnesses"] = ["settings.example"];
    const page = drawn(input);
    expect(
      page.querySelector('[data-trust-row="chain"] [data-witness-mention]')
        ?.textContent,
    ).toBe("timestamp.example");
    expect(mentions(page).map((m) => m.split("|")[1])).toContain(
      "settings.example",
    );
  });
  it("an unmarked witness is the node's own words, quoted when they are that very label (#659)", () => {
    expect(mentions(drawn(vectors.cases["mesh-witness-unmarked"]))).toEqual([
      "false|“Action State's witness”",
      "false|the witness",
    ]);
    expect(
      drawn(vectors.cases["mesh-witness-unmarked"]).textContent,
    ).not.toContain("(witness.agentactioncapsule.org)");
  });
  it("no mark member at all keeps the node's name, so its own domain name is not ours by name", () => {
    const m = clone(vectors.cases["mesh-witness-own"]) as Json;
    delete ((m["chain"] as Json)["witness"] as Json)["own"];
    delete ((m["chain"] as Json)["witness"] as Json)["own_witness_domain"];
    delete (m["sharing"] as Json)["own_witnesses"];
    delete (m["sharing"] as Json)["own_witness_domain"];
    const page = drawn(m);
    expect(mentions(page)).toEqual([
      "false|witness.agentactioncapsule.org",
      "false|the witness",
    ]);
    expect(page.textContent).not.toContain("Action State's witness");
  });
  it("a marked row slot named by the domain never repeats the domain", () => {
    const m = clone(vectors.cases["mesh-witnessed"]) as Json;
    const slot = ((m["rows"] as Json[])[0] as Json)["witness"] as Json;
    slot["own"] = true;
    slot["own_witness_domain"] = DOMAIN;
    expect(mentions(drawn(m))).toEqual([`true|${LABEL}`]);
  });
  const PHRASE = "a witness your directory lists as its own";
  /** A settings list of two own witnesses, `entries` as `own_witnesses`, the chain's witness left unmarked. */
  const twoOwn = (entries: Json[], extra: Json = {}): Json => {
    const m = clone(vectors.cases["mesh-witness-own"] as Json) as Json;
    const chainWitness = (m["chain"] as Json)["witness"] as Json;
    delete chainWitness["own"];
    delete chainWitness["own_witness_domain"];
    chainWitness["by"] = "third.example.test";
    const sharing = m["sharing"] as Json;
    delete sharing["own_witness_domain"];
    sharing["witnesses"] = ["node says one", "node says two"];
    sharing["own_witnesses"] = [0, 1];
    sharing["own_witness_details"] = entries;
    Object.assign(sharing, extra);
    return m;
  };
  const listed = (input: Json): string[] =>
    mentions(drawn(input)).filter((m) => m.startsWith("true|"));
  it("tells two own witnesses apart by their domains, each beside its own place (#2555)", () => {
    expect(
      listed(
        twoOwn([
          { place: 1, own_witness_domain: "two.example.test" },
          { place: 0, own_witness_domain: "one.example.test" },
        ]),
      ),
    ).toEqual([
      `true|${PHRASE} (one.example.test)`,
      `true|${PHRASE} (two.example.test)`,
    ]);
  });
  it("tells them apart by the names of the reader's directory, never the node's (#2555)", () => {
    const got = listed(
      twoOwn([
        { place: 0, own_witness_name: "First" },
        { place: 1, own_witness_name: '<b>"Second"</b>' },
      ]),
    );
    expect(got).toEqual([
      `true|${PHRASE} (“First”)`,
      `true|${PHRASE} (“<b>"Second"</b>”)`,
    ]);
    expect(got.join(" ")).not.toContain("node says");
    expect(
      drawn(twoOwn([{ place: 0, own_witness_name: "<b>x</b>" }])).querySelector(
        "[data-witness-mention] b",
      ),
    ).toBeNull();
  });
  it("keeps the phrase alone with no directory name, says the domain over a name, and reads the old single domain (#2555)", () => {
    expect(listed(twoOwn([{ place: 1, own_witness_name: "   " }]))).toEqual([
      `true|${PHRASE}`,
      `true|${PHRASE}`,
    ]);
    expect(
      listed(
        twoOwn(
          [
            { place: 0, own_witness_name: "First" },
            { place: 1, own_witness_domain: "two.example.test" },
          ],
          { own_witness_domain: "all.example.test" },
        ),
      ),
    ).toEqual([
      `true|${PHRASE} (all.example.test)`,
      `true|${PHRASE} (two.example.test)`,
    ]);
  });
  it("says the directory's name on the chain's own witness, and refuses one without the own mark (#2555)", () => {
    const m = clone(vectors.cases["mesh-witness-own"] as Json) as Json;
    const slot = (m["chain"] as Json)["witness"] as Json;
    delete slot["own_witness_domain"];
    delete (m["sharing"] as Json)["own_witness_domain"];
    slot["own_witness_name"] = "Ours";
    expect(mentions(drawn(m))[0]).toBe(`true|${PHRASE} (“Ours”)`);
    delete slot["own"];
    expect(renderHistoryView(m, document.createElement("div"))).toBe(false);
  });
  it("refuses an own witness entry out of range, twice, or with an unknown member (#2555)", () => {
    for (const entries of [
      [{ place: 2 }],
      [{ place: 0 }, { place: 0 }],
      [{ place: 0, name: "node's" }],
      [{ own_witness_name: "no place" }],
    ])
      expect(
        renderHistoryView(twoOwn(entries), document.createElement("div")),
      ).toBe(false);
  });
  it("never calls two own witnesses the witness when the node gave them one name (#2555)", () => {
    for (const member of ["own_witness_name", "own_witness_domain"]) {
      const input = twoOwn([
        { place: 0, [member]: "one.example.test" },
        { place: 1, [member]: "two.example.test" },
      ]);
      (input["sharing"] as Json)["witnesses"] = ["same", "same"];
      (input["chain"] as Json)["witness"] = clone(
        (vectors.cases["mesh-witness-own"] as Json)["chain"] as Json,
      )["witness"];
      const chainWitness = (input["chain"] as Json)["witness"] as Json;
      chainWitness["by"] = "same";
      delete chainWitness["own_witness_domain"];
      const got = listed(input);
      expect(got.join(" ")).toContain("one.example.test");
      expect(got.join(" ")).toContain("two.example.test");
      expect(got).not.toContain("true|the witness");
    }
  });
  it("keeps a later mention in full only when it says something new of the witness (#2555)", () => {
    const sameName = (details: Json[], extra: Json = {}): string[] => {
      const input = twoOwn(details, extra);
      (input["sharing"] as Json)["witnesses"] = ["same", "same"];
      // One name on the whole page, so the shortening rule is in play.
      (input["chain"] as Json)["witness"] = { state: "none" };
      return listed(input);
    };
    expect(sameName([{ place: 1, own_witness_name: "Second" }])).toEqual([
      `true|${PHRASE}`,
      `true|${PHRASE} (“Second”)`,
    ]);
    expect(
      sameName([
        { place: 0, own_witness_domain: "one.example.test" },
        { place: 1, own_witness_name: "one.example.test" },
      ]),
    ).toEqual([
      `true|${PHRASE} (one.example.test)`,
      `true|${PHRASE} (“one.example.test”)`,
    ]);
    // A shared domain is what both say, whatever names sit under it.
    expect(
      sameName(
        [
          { place: 0, own_witness_name: "First" },
          { place: 1, own_witness_name: "Second" },
        ],
        { own_witness_domain: "all.example.test" },
      ),
    ).toEqual([`true|${PHRASE} (all.example.test)`, "true|the witness"]);
  });
  it("drops nothing the directory says, and never says the witness for two of them, in any combination (#2555)", () => {
    const WORDS = [
      undefined,
      ["own_witness_name", "a.example.test", "(“a.example.test”)"],
      ["own_witness_name", "b.example.test", "(“b.example.test”)"],
      ["own_witness_domain", "a.example.test", "(a.example.test)"],
    ] as const;
    for (const chain of WORDS)
      for (const first of WORDS)
        for (const second of WORDS) {
          const input = twoOwn(
            [first, second].flatMap((w, place) =>
              w ? [{ place, [w[0]]: w[1] }] : [],
            ),
          );
          (input["sharing"] as Json)["witnesses"] = ["same", "same"];
          const slot = clone(
            ((vectors.cases["mesh-witness-own"] as Json)["chain"] as Json)[
              "witness"
            ] as Json,
          ) as Json;
          slot["by"] = "same";
          delete slot["own_witness_domain"];
          if (chain) slot[chain[0]] = chain[1];
          (input["chain"] as Json)["witness"] = slot;
          const got = listed(input);
          const label = JSON.stringify([chain, first, second]);
          const shown = new Set(
            [chain, first, second].flatMap((w) => (w ? [w[2]] : [])),
          );
          expect(got.length, label).toBe(3);
          for (const word of shown)
            expect(got.join(" "), label).toContain(word);
          if (shown.size > 1)
            expect(got, label).not.toContain("true|the witness");
        }
  });
  it("reads an empty directory name as none, on the list and on the slot (#2555)", () => {
    expect(listed(twoOwn([{ place: 0, own_witness_name: "" }]))[0]).toBe(
      `true|${PHRASE}`,
    );
    const m = clone(vectors.cases["mesh-witness-own"] as Json) as Json;
    const slot = (m["chain"] as Json)["witness"] as Json;
    delete slot["own_witness_domain"];
    delete (m["sharing"] as Json)["own_witness_domain"];
    slot["own_witness_name"] = "";
    expect(mentions(drawn(m))[0]).toBe(`true|${PHRASE}`);
  });
  it("refuses details for a witness the list does not mark as own (#2555)", () => {
    const input = twoOwn([{ place: 1, own_witness_name: "x" }]);
    (input["sharing"] as Json)["own_witnesses"] = [0];
    expect(renderHistoryView(input, document.createElement("div"))).toBe(false);
  });
  it("an own witness says no domain unless the host gave one, and says the one it gave as plain text (#782)", () => {
    const m = clone(vectors.cases["mesh-witness-own"]) as Json;
    delete ((m["chain"] as Json)["witness"] as Json)["own_witness_domain"];
    delete (m["sharing"] as Json)["own_witness_domain"];
    const none = drawn(m);
    expect(mentions(none)).toEqual([
      "true|a witness your directory lists as its own",
      "true|the witness",
    ]);
    expect(none.textContent).not.toContain("agentactioncapsule");
    const other = clone(vectors.cases["mesh-witness-own"]) as Json;
    // The chain row is read first and names its own source (#1282); the settings entry agrees here.
    ((other["chain"] as Json)["witness"] as Json)["own_witness_domain"] =
      "w.example.test";
    (other["sharing"] as Json)["own_witness_domain"] = "w.example.test";
    const page = drawn(other);
    expect(mentions(page)[0]).toBe(
      "true|a witness your directory lists as its own (w.example.test)",
    );
    expect(page.textContent).not.toContain("agentactioncapsule");
  });
  it("a domain without the own mark, or one that is not a plain domain name, is refused (#782)", () => {
    const unmarked = clone(vectors.cases["mesh-witness-unmarked"]) as Json;
    ((unmarked["chain"] as Json)["witness"] as Json)["own_witness_domain"] =
      DOMAIN;
    expect(renderHistoryView(unmarked, document.createElement("div"))).toBe(
      false,
    );
    for (const bad of [
      "<b>x</b>",
      "https://witness.example.test/",
      "a b",
      "",
      "-x.test",
    ]) {
      const m = clone(vectors.cases["mesh-witness-own"]) as Json;
      (m["sharing"] as Json)["own_witness_domain"] = bad;
      expect(renderHistoryView(m, document.createElement("div")), bad).toBe(
        false,
      );
    }
  });
  it("a mark on one settings entry marks that entry and no other", () => {
    const m = clone(vectors.cases["mesh-witness-unmarked"]) as Json;
    (m["sharing"] as Json)["witnesses"] = [
      "witness.agentactioncapsule.org",
      "https://other-witness.example",
      "Action State's witness",
    ];
    (m["sharing"] as Json)["own_witnesses"] = [1];
    (m["sharing"] as Json)["own_witness_domain"] = DOMAIN;
    delete ((m["chain"] as Json)["witness"] as Json)["by"];
    (((m["chain"] as Json)["witness"] as Json)["state"] as unknown) = "none";
    expect(mentions(drawn(m))).toEqual([
      "false|witness.agentactioncapsule.org",
      `true|${LABEL}`,
      "false|“Action State's witness”",
    ]);
  });
  it("an unmarked name is quoted unless it is a URL or a hostname, and our label is said in the pack's words only with the key mark (#659)", () => {
    const bare = clone(vectors.cases["mesh-witness-unmarked"]) as Json;
    const marked = clone(bare) as Json;
    (marked["sharing"] as Json)["own_witnesses"] = [0];
    (marked["sharing"] as Json)["own_witness_domain"] = DOMAIN;
    ((marked["chain"] as Json)["witness"] as Json)["own"] = true;
    ((marked["chain"] as Json)["witness"] as Json)["own_witness_domain"] =
      DOMAIN;
    // Spelled another way, the node's string is quoted exactly as it wrote it.
    const spelled = clone(bare) as Json;
    (spelled["sharing"] as Json)["witnesses"] = ["action state's witness "];
    ((spelled["chain"] as Json)["witness"] as Json)["by"] =
      "action state's witness ";
    expect(mentions(drawn(bare))[0]).toBe("false|“Action State's witness”");
    expect(mentions(drawn(marked))[0]).toBe(`true|${LABEL}`);
    expect(mentions(drawn(spelled))[0]).toBe("false|“action state's witness ”");
    // Every other unmarked name is quoted too, unless the whole string is a URL or a bare hostname (#659).
    const named = (name: string): string => {
      const m = clone(bare) as Json;
      (m["sharing"] as Json)["witnesses"] = [name];
      ((m["chain"] as Json)["witness"] as Json)["by"] = name;
      return mentions(drawn(m))[0]!;
    };
    expect(named("Acme Witness")).toBe("false|“Acme Witness”");
    expect(named("acme")).toBe("false|“acme”");
    expect(named("Acme witness.example.org")).toBe(
      "false|“Acme witness.example.org”",
    );
    expect(named("witness.example.org")).toBe("false|witness.example.org");
    expect(named("witness.example.org:8443")).toBe(
      "false|witness.example.org:8443",
    );
    expect(named("witness.example.org.")).toBe("false|witness.example.org.");
    expect(named("bücher.example")).toBe("false|bücher.example");
    expect(named("witness.example.org:65535")).toBe(
      "false|witness.example.org:65535",
    );
    expect(named("witness.example.org:99999")).toBe(
      "false|“witness.example.org:99999”",
    );
    expect(named("https://other-witness.example/w")).toBe(
      "false|https://other-witness.example/w",
    );
    expect(named("https://not a url")).toBe("false|“https://not a url”");
  });
});

describe("a node's own list of exchanges, read by its owner (#2914)", () => {
  const owned = (row: Json, reader: "owner" | "recipient" = "owner"): Json => {
    const m = clone(vectors.cases["mesh-service-history"] as Json);
    m["reader"] = reader;
    delete m["rows_shared"];
    if (reader === "owner") m["audience"] = { kind: "private" };
    m["rows"] = [
      {
        kind: "deal",
        asked: "Translate 200 lines",
        outcome: "Served",
        opened_at: "2026-11-27T03:12:00Z",
        last_at: "2026-11-27T03:12:00Z",
        record: "a".repeat(64),
        both_sides_signed: { state: "not_checked" },
        witness: { state: "not_checked" },
        second_signature: { state: "not_checked" },
        ...row,
      },
    ];
    return m;
  };
  const drawn = (input: Json): HTMLElement => {
    const container = document.createElement("div");
    renderHistoryView(input, container);
    return container;
  };
  const MEMBERS = {
    role: "bought",
    counterparty: "node-b",
    receipt: "deal-1.html",
  };

  it("says whether this node bought or sold, with whom, and links the receipt", () => {
    const row = drawn(owned(MEMBERS)).querySelector("[data-history='row']")!;
    expect(row.textContent).toContain("Translate 200 lines · node-b");
    expect(row.textContent).toContain("Bought · Served");
    expect(
      row.querySelector("a[data-history='receipt']")?.getAttribute("href"),
    ).toBe("deal-1.html");
    expect(
      drawn(owned({ role: "provided" })).querySelector("[data-history='row']")!
        .textContent,
    ).toContain("Sold · Served");
  });

  it("refuses them on a copy made to send", () => {
    for (const [name, value] of Object.entries(MEMBERS)) {
      const page = drawn(owned({ [name]: value }, "recipient"));
      expect(page.textContent).toContain(`input.rows[0].${name}`);
      expect(page.querySelector("[data-history='row']")).toBeNull();
    }
  });

  it("refuses them for an owner reader of a page that is not private", () => {
    for (const kind of ["anyone", "shared"]) {
      const input = owned(MEMBERS);
      input["audience"] =
        kind === "shared" ? { kind, for: "node-b" } : { kind };
      expect(drawn(input).querySelector("[data-history='row']")).toBeNull();
    }
  });

  it("draws no receipt link or other side on a person's page that is not private", () => {
    for (const kind of ["anyone", "shared"]) {
      const muse = clone(vectors.cases["muse-owner"]) as Json;
      muse["audience"] = kind === "shared" ? { kind, for: "node-b" } : { kind };
      const first = (muse["rows"] as Json[])[0]!;
      first["receipt"] = "private-123.html";
      first["counterparty"] = "Private Shop";
      first["result"] = "met";
      const drawnText = drawn(muse).innerHTML;
      expect(drawnText).toContain("history");
      expect(drawnText).not.toContain("private-123.html");
      expect(drawnText).not.toContain("Private Shop");
    }
  });

  it("refuses a receipt that is not a plain page name, and an unknown role", () => {
    for (const [name, value] of [
      ["receipt", "https://example.test/a.html"],
      ["role", "payer"],
    ] as const)
      expect(drawn(owned({ [name]: value })).textContent).toContain(
        `input.rows[0].${name}`,
      );
  });
});

describe("an entry count on a padded log, and the earlier witness line (#3634)", () => {
  const page = (mutate: (m: Json) => void): string => {
    const m = clone(vectors.cases["mesh-witness-own"] as Json);
    mutate(m);
    return textOf(historyViewHtml(m));
  };
  const EARLIER = "A row's time-stamp may come from an earlier setting.";

  it("states the size of a log that holds filler entries, never a count of things sealed", () => {
    // Four entries and no row: what a node with one record and three fillers shows.
    const text = page((m) => {
      (m["chain"] as Json)["entries"] = 4;
    });
    expect(text).toContain("4 entries in this node's");
    expect(text).toContain("It can include empty filler entries");
    expect(text).not.toContain("thing the node sealed");
    expect(text).not.toContain("sealed so far");
  });

  it("says a time-stamp may come from an earlier setting only where a row has one", () => {
    const unnamed = (from: string, mutate?: (m: Json) => void): string => {
      const m = clone(vectors.cases[from] as Json);
      mutate?.(m);
      const sharing = m["sharing"] as Json;
      sharing["witnesses"] = [];
      delete sharing["own_witnesses"];
      delete sharing["own_witness_domain"];
      delete sharing["own_witness_name"];
      return textOf(historyViewHtml(m));
    };
    const none = unnamed("mesh-witness-own"); // no row
    expect(none).toContain("No witnesses named in this node's settings now.");
    expect(none).not.toContain(EARLIER);
    expect(unnamed("mesh-witnessed")).toContain(EARLIER); // two rows, time-stamped
    // A failed chain check draws no row, so the line about a row's time-stamp goes too.
    const failed = unnamed("mesh-witnessed", (m) => {
      (
        (m["checks"] as Json[]).find(
          (c) => c["id"] === "checkpoint_chain",
        ) as Json
      )["status"] = "fail";
    });
    expect(failed).not.toContain(EARLIER);
  });
});

describe("the pack's notes", () => {
  it("are on no History view page", () => {
    const notes = wordingNotes("history-view");
    expect(notes.length).toBeGreaterThan(0);
    for (const [name, input] of Object.entries(vectors.cases)) {
      const page = textOf(historyViewHtml(input, overlayFor(name)));
      for (const note of notes) expect(page, name).not.toContain(note);
    }
  });
});
