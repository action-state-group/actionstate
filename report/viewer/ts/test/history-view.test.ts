// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
// The History view (docs/design/history-view.md, capsule-viewer#247): the
// vectors' goldens, static and scripted pages alike, the refusals, the page
// verdict, and the word gates (neutral banned terms, T8, the Muse snapshot).
//
// UPDATE_GOLDENS=1 npx vitest run test/history-view.test.ts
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
const mesh = (): Json => clone(vectors.cases["mesh-service-history"] as Json);

function textOf(html: string): string {
  const div = document.createElement("div");
  div.innerHTML = html;
  return div.textContent ?? "";
}

describe("the History view's vectors", () => {
  if (write) mkdirSync(goldens, { recursive: true });
  for (const [name, input] of Object.entries(vectors.cases)) {
    it(`${name} matches its golden`, () => {
      const html = historyViewHtml(input, overlayFor(name));
      const file = join(goldens, `${name}.html`);
      if (write)
        writeFileSync(
          file,
          historyViewDocument(
            input,
            overlayFor(name),
            `History view golden: ${name}`,
          ),
        );
      expect(
        historyViewDocument(
          input,
          overlayFor(name),
          `History view golden: ${name}`,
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
      expect(container.innerHTML.replace(provenance, "")).toBe(
        historyViewHtml(input, overlayFor(name)).replace(provenance, ""),
      );
    });

    it(`${name}: words pass the gates`, () => {
      // A card page's item is the holder's own agreement text (its terms.item),
      // quoted, not the view's words, so the gates read the page without it.
      const text = textOf(
        historyViewHtml(input, overlayFor(name)).replace(
          /<p class="cvh-row-item">[^<]*<\/p>/gu,
          "",
        ),
      ).toLowerCase();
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
          k !== "card.proof.badge.countersigned",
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

describe("the witness check names the unregistered checkpoint (capsule-viewer#368)", () => {
  const witnessed = (): Json =>
    clone(vectors.cases["mesh-witness-last-unregistered"] as Json);
  const html = (input: Json): string => historyViewHtml(input);

  it("the chip's missing checkpoint and the list's number are the same one", () => {
    const input = witnessed();
    const rows = input["rows"] as { cut_at: string; witness: Json }[];
    const text = textOf(html(input));
    expect(text).toContain("Time-stamped: 2 of 3");
    // The one row whose slot is not filled is row 3, and the list says 3 with that row's own cut time.
    const open = rows.map((r, i) =>
      r.witness["state"] === "passed" ? 0 : i + 1,
    );
    expect(open.filter((n) => n > 0)).toEqual([3]);
    expect(text).toContain(
      "Not checked here: A witness time-stamped these records. Checkpoint 3 (cut Nov 3, 2026, 18:07 UTC) is not registered with the witness yet.",
    );
    expect(rows[2]?.cut_at).toBe("2026-11-03T18:07:12Z");
  });
  it("without values the line is the bare one", () => {
    const input = witnessed();
    const checks = input["checks"] as { id: string; values?: unknown }[];
    delete checks.find((c) => c.id === "witness")?.values;
    expect(textOf(html(input))).not.toContain(
      "is not registered with the witness yet",
    );
  });
  it("an empty values object on the witness check still means no values", () => {
    const input = witnessed();
    const checks = input["checks"] as { id: string; values?: unknown }[];
    const witness = checks.find((c) => c.id === "witness");
    if (witness) witness.values = {};
    const text = textOf(html(input));
    expect(text).toContain(
      "Not checked here: A witness time-stamped these records",
    );
    expect(text).not.toContain("is not registered with the witness yet");
  });
  it("is drawn from the scripted page as well", () => {
    const container = document.createElement("div");
    expect(renderHistoryView(witnessed(), container)).toBe(true);
    expect(container.textContent).toContain(
      "Checkpoint 3 (cut Nov 3, 2026, 18:07 UTC) is not registered with the witness yet.",
    );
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
    const m = mesh();
    ((m["rows"] as Json[])[0] as Json)["witness"] = {
      state: "passed",
      by: "w",
    };
    expect(refused(m).join()).toContain("a passed slot needs at");
  });
  it("a passed second-signature slot without by", () => {
    const m = mesh();
    ((m["rows"] as Json[])[0] as Json)["second_signature"] = {
      state: "passed",
      at: "2026-11-03T12:00:00Z",
    };
    expect(refused(m).join()).toContain("needs by");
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
  it("a checkpoint page whose sharing is missing or not an object", () => {
    const m = mesh();
    m["sharing"] = "yes";
    expect(refused(m).join()).toContain("input.sharing");
    delete m["sharing"];
    expect(refused(m).join()).toContain("input.sharing");
  });
  it("a row of another kind", () => {
    const m = mesh();
    ((m["rows"] as Json[])[0] as Json)["kind"] = "deal";
    expect(refused(m).length).toBeGreaterThan(0);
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

  it("names every signature only when the answer's own and the key passed too", () => {
    expect(hero(page(vectors.cases["mesh-service-history"]))).toContain(
      "every checkpoint signature checks",
    );
    expect(hero(page(vectors.cases["mesh-service-history"]))).not.toContain(
      "every signature checks",
    );
    expect(hero(page(vectors.cases["mesh-every-signature"]))).toContain(
      "every signature checks, including the answer's own, by the node's published key",
    );
  });

  it("a failed row signature draws no rows", () => {
    const p = page(vectors.cases["mesh-row-signature-fails"]);
    expect(hero(p)).toBe(
      "This history didn't verify, so this page shows none of it.",
    );
    expect(p.querySelector('[data-history="rows"]')).toBeNull();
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

  it("a failed witness check shows in its chip", () => {
    const m = clone(vectors.cases["mesh-witnessed"]) as Json;
    (m["checks"] as Json[]).push({ id: "witness", status: "fail" });
    expect(
      page(m).querySelector('[data-history="chips"]')?.textContent,
    ).toContain("Time stamps didn't verify");
  });

  it("always draws the seal with its second-signature slot", () => {
    for (const name of [
      "muse-empty",
      "mesh-refused",
      "goose-no-checkpoints",
      "mesh-chain-fails",
    ])
      expect(
        page(vectors.cases[name], overlayFor(name)).querySelector(
          ".cvh-seal-slot",
        ),
        name,
      ).not.toBeNull();
    // With no rows drawn, the seal holds only its slot: no locking line.
    for (const name of [
      "muse-empty",
      "mesh-refused",
      "mesh-chain-fails",
      "mesh-row-signature-fails",
    ])
      expect(
        page(vectors.cases[name], overlayFor(name)).querySelector(".cvh-seal")
          ?.textContent,
        name,
      ).not.toMatch(/did not check|Locked as it happened/u);
    expect(
      page(vectors.cases["mesh-chain-fails"])
        .querySelector(".cvh-seal-slot")
        ?.getAttribute("data-state"),
    ).toBe("not_checked");
  });

  it("the seal's second-signature slot gives its scope when rows differ", () => {
    const slotText = (states: string[], checkFails = true): string => {
      const m = clone(vectors.cases["muse-owner"]) as Json;
      (m["rows"] as Json[]).forEach((r, i) => {
        r["second_signature"] =
          states[i] === "passed"
            ? { state: "passed", by: "Ada", at: "2026-10-23T11:00:00Z" }
            : { state: states[i] };
      });
      const checks = m["checks"] as Json[];
      checks[2]!["status"] = checkFails ? "fail" : "pass";
      return (
        page(m, overlayFor("muse-owner")).querySelector(".cvh-seal-slot")
          ?.textContent ?? ""
      );
    };
    // Rows nobody countersigned are not counted.
    expect(slotText(["none", "passed", "failed"])).toContain(
      "1 of 2 didn't verify; see each row",
    );
    expect(slotText(["failed", "passed", "failed"])).toContain(
      "2 of 3 didn't verify; see each row",
    );
    expect(slotText(["failed", "failed", "failed"])).toContain("Didn't verify");
    expect(slotText(["none", "none", "failed"])).toContain("Didn't verify");
    expect(slotText(["none", "passed", "passed"])).not.toContain(
      "didn't verify;",
    );
    // The check failed, but no row did.
    expect(slotText(["none", "passed", "passed"])).toContain("Didn't verify");
  });

  it("shows the node's full key id behind its chip", () => {
    const m = mesh();
    const node = (m["holder"] as Json)["node"] as string;
    expect(page(m).querySelector("header code")?.textContent).toBe(node);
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

  it("a failed log check draws no rows or counts, and keeps the panel open", () => {
    const page = drawn(vectors.cases["mesh-chain-fails"]);
    expect(page.querySelector('[data-history="rows"]')).toBeNull();
    expect(page.querySelector('[data-history="chips"]')).toBeNull();
    expect(page.querySelector('[data-history="hero"]')?.textContent).toBe(
      "This history didn't verify, so this page shows none of it.",
    );
    const panel = page.querySelector('[data-history="checked"]');
    expect(panel?.hasAttribute("open")).toBe(true);
    expect(panel?.querySelector('[data-status="fail"]')?.textContent).toContain(
      "Each checkpoint names the one before",
    );
  });

  it("a failed stamp stays in its row, and every deal is still drawn", () => {
    const page = drawn(vectors.cases["muse-owner"], overlay);
    expect(page.querySelectorAll('[data-history="row"]').length).toBe(3);
    expect(
      page.querySelectorAll('.cvh-stamp[data-state="failed"]').length,
    ).toBe(1);
  });

  it("every checkpoint signature checks only when every row and every check that ran passed", () => {
    expect(
      drawn(vectors.cases["mesh-service-history"]).querySelector(
        '[data-history="hero"]',
      )?.textContent,
    ).toContain("every checkpoint signature checks");
    expect(
      drawn(vectors.cases["goose-advertised-policy"]).querySelector(
        '[data-history="hero"]',
      )?.textContent,
    ).toContain("signatures not checked here");
  });

  it("no rows is never a pass", () => {
    expect(
      drawn(vectors.cases["goose-no-checkpoints"]).querySelector(
        '[data-history="hero"]',
      )?.textContent,
    ).toBe("No checkpoints yet.");
    expect(
      drawn(vectors.cases["muse-empty"], overlay).querySelector(
        '[data-history="hero"]',
      )?.textContent,
    ).toBe("There are no deals in this store yet.");
    const refusedPage = drawn(vectors.cases["mesh-refused"]);
    expect(
      refusedPage.querySelector('[data-history="hero"]')?.textContent,
    ).toContain("The node declined to answer.");
    expect(
      refusedPage.querySelector('[data-history="hero"]')?.textContent,
    ).toContain("no_checkpoint");
  });

  it("only a passed slot fills", () => {
    const page = drawn(vectors.cases["mesh-witnessed"]);
    const filled = [
      ...page.querySelectorAll('.cvh-stamp[data-filled="yes"]'),
    ].map((e) => e.textContent);
    expect(filled).toContain(
      "TIME-STAMPEDNov 3, 2026, 12:00 UTC · by witness.agentactioncapsule.org",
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
        .filter((e) => e.textContent?.startsWith("TIME-STAMPED"))
        .map(
          (e) =>
            `${e.getAttribute("data-shape")}/${e.getAttribute("data-filled")}`,
        )
        .slice(0, 1);
    };
    expect(shapes(1, 3)).toEqual(["partial/no"]);
    expect(shapes(3, 3)).toEqual(["filled/yes"]);
  });

  it("two checkpoints cut in one minute stay two rows, shown to the minute", () => {
    const page = drawn(vectors.cases["mesh-same-second"]);
    const titles = [...page.querySelectorAll(".cvh-row-title")].map(
      (e) => e.textContent,
    );
    expect(titles).toEqual([
      "Cut Nov 3, 2026, 18:07 UTC",
      "Cut Nov 3, 2026, 18:07 UTC",
    ]);
    expect(
      page.querySelector('[data-history="does-not-show"]')?.textContent,
    ).toContain(
      "The exact time of each exchange. Checkpoint times are rounded to the minute, and each side of an exchange gets its own checkpoint, so two can share a time.",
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
      "With anyone: the Service History.",
      "Only with the other side of an exchange, when they ask",
      "Sent on its own",
      "If this node judges an exchange",
      "With any node that asks by an exchange's id",
      "(off on this node)",
      "No witnesses named.",
    ])
      expect(shares).not.toContain(invented);
    expect(shares).not.toContain("Never: a record");
    expect(shares).toContain(
      "This node's settings don't say: whether its Service History goes to anyone; whether the other side of an exchange can ask for that exchange's record; whether it tells a node that asks by exchange id if it holds that exchange's half; whether it sends the sealed record when an exchange completes; whether its verdicts go to the nodes judged; whether it sends differing answers to a referee; which witnesses get its checkpoints.",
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
    expect(items[1]).toContain("half of the record");
    expect(items[2]).toContain("even a stranger");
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
    ).toContain("Nothing else goes to a stranger.");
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
      "This node's settings don't say: whether its Service History goes to anyone; whether it tells a node that asks by exchange id",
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

describe("the stylesheet's dark palette (issue 310)", () => {
  const dark =
    /@media screen and \(prefers-color-scheme:dark\)\{(.*?)\}\.cvh-badge/su.exec(
      historyViewStyles,
    )?.[1];
  const light = /\.cv-history\{([^}]*)\}/u.exec(historyViewStyles)?.[1] ?? "";
  const hex = (css: string, name: string): string =>
    new RegExp(`--cvh-${name}:(#[0-9a-f]{6})`, "u").exec(css)?.[1] ?? "";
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

  it("has one dark block that sets its own background", () => {
    expect(dark).toBeDefined();
    const bg = /background:(#[0-9a-f]{6})/u.exec(dark ?? "")?.[1] ?? "";
    expect(bg).not.toBe("");
    for (const name of ["ink", "slate", "navy", "ok", "bad"]) {
      expect(ratio(hex(dark ?? "", name), bg), name).toBeGreaterThanOrEqual(
        4.5,
      );
    }
    // the same text on the cream cards and callouts
    const cream = hex(dark ?? "", "cream");
    for (const name of ["ink", "slate", "navy"]) {
      expect(ratio(hex(dark ?? "", name), cream), name).toBeGreaterThanOrEqual(
        4.5,
      );
    }
  });

  it("leaves the light palette as it was", () => {
    expect(light).toContain("--cvh-ink:#1f2733");
    expect(light).not.toContain("background");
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
