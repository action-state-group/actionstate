// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * The share command names who the copy is for (#713, step 8): `--to` carries the name the row's title uses, else the other
 * side's key from the agreement, as one shell argument; never a placeholder such as `<who>`, which a shell reads as a
 * redirect. A copy that gives neither draws no share row.
 */
import { describe, expect, it } from "vitest";
import { RECEIPT_CORE } from "../src/receipt-core.generated.js";
import {
  ARD_RUN,
  CARRIERS,
  FIXTURES,
  drawPage,
} from "./helpers/receipt-deal-v1-pages.js";

type Obj = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any
const core = RECEIPT_CORE as {
  createModule(
    kind: string,
    env: object,
  ): {
    buildModel(context: unknown): Promise<Obj>;
    render(model: unknown, host: object): void;
  };
};
const run = (name: string) => {
  const f = ARD_RUN.find((x) => x.name === `ard-run/${name}`);
  if (f === undefined) throw new Error(`no fixture ${name}`);
  return f;
};

/** A run fixture's model, edited by *edit*, drawn on the holder's own page. */
async function edited(name: string, edit: (m: Obj) => void): Promise<Element> {
  const bundle = run(name).bundle() as Obj;
  const mod = core.createModule("deal", {
    verification: () => ({ verifier: "test", outcome: "verified", checks: [] }),
    assurance: () => ({
      bundle_digest: "ab".repeat(32),
      witnesses: "withheld",
      countersignatures: [],
      report_checked: "pass",
    }),
  });
  const m = await mod.buildModel({
    bundle,
    records: (bundle["records"] as Obj[]).map((r) => r["capsule_id"]),
    resolvedDisclosures: new Map(),
    root: null,
    completeness: { memberships: {} },
  });
  edit(m);
  const host = {
    L0: document.createElement("div"),
    L1: document.createElement("div"),
    L2: document.createElement("div"),
    depth: "L2",
  };
  mod.render(m, host);
  const both = document.createElement("div");
  both.append(host.L0, host.L2);
  return both;
}

/**
 * A command line split as a POSIX shell splits it: words by spaces, single quotes
 * literal, `'\''` a quote. An unquoted `<` or `>` is a redirect, so it throws.
 */
function shellWords(line: string): string[] {
  const out: string[] = [];
  let cur: string | null = null;
  for (let i = 0; i < line.length; i++) {
    const c = line[i]!;
    if (c === "'") {
      const end = line.indexOf("'", i + 1);
      if (end < 0) throw new Error(`unclosed quote in ${line}`);
      cur = (cur ?? "") + line.slice(i + 1, end);
      i = end;
    } else if (c === "\\") {
      cur = (cur ?? "") + (line[i + 1] ?? "");
      i++;
    } else if (c === " ") {
      if (cur !== null) out.push(cur);
      cur = null;
    } else if (c === "<" || c === ">" || c === "$" || c === "`" || c === '"') {
      throw new Error(`unquoted ${c} in ${line}`);
    } else cur = (cur ?? "") + c;
  }
  if (cur !== null) out.push(cur);
  return out;
}
const shareLine = (root: Element) =>
  root.querySelector('[data-surface="share"] .cv-rcpt-command code')
    ?.textContent ?? null;
const toOf = (line: string) => {
  const words = shellWords(line);
  return words[words.indexOf("--to") + 1];
};

describe("the share command names who the copy is for", () => {
  it("a buyer's own page fills --to with the seller's name, quoted for a shell", async () => {
    const line = shareLine(await drawPage(run("kestrel-ruled"), null));
    expect(line).not.toBeNull();
    expect(line).toMatch(/ --to 'Kestrel Print'$/u);
    expect(toOf(line!)).toBe("Kestrel Print");
  });

  it("a name with shell characters is one argument equal to the name", async () => {
    const name = "Kestrel <Print> $HOME `id` \"q\" 'x'";
    const line = shareLine(
      await edited("kestrel-ruled", (m) => {
        m["seller"].name.value = name;
      }),
    );
    expect(toOf(line!)).toBe(name);
  });

  it("with no name, --to is the other side's key from the agreement; with neither, no share row", async () => {
    let key: string | null = null;
    const line = shareLine(
      await edited("kestrel-ruled", (m) => {
        m["seller"] = null;
        const agree = (m["sealed_steps"] as Obj[]).find(
          (s) => s["keys"] != null,
        )!;
        key = agree["keys"].other.value as string;
      }),
    );
    expect(key).toMatch(/\S/u);
    expect(toOf(line!)).toBe(key);
    const none = await edited("kestrel-ruled", (m) => {
      m["seller"] = null;
      for (const s of m["sealed_steps"] as Obj[]) s["keys"] = null;
    });
    expect(none.querySelector('[data-surface="share"]')).toBeNull();
  });

  it("no command line on any fixture or carrier holds a placeholder or an unquoted redirect", async () => {
    let seen = 0;
    for (const f of [...FIXTURES, ...ARD_RUN])
      for (const carrier of CARRIERS) {
        const root = await drawPage(f, carrier);
        for (const code of root.querySelectorAll(".cv-rcpt-command code")) {
          const line = code.textContent ?? "";
          expect(line, `${f.name} ${carrier}`).not.toMatch(
            /<[a-z_]+>|\{[a-z_]+\}/u,
          );
          expect(
            () => shellWords(line),
            `${f.name} ${carrier}: ${line}`,
          ).not.toThrow();
          seen++;
        }
      }
    expect(seen).toBeGreaterThan(0);
  });
});

// The holder's own words (actionstate#3405) reach the page on the holder's own copy. The page only lets them through:
// capsulectl's check reads them, the page reads nothing and draws nothing.
describe("book.words on a v1 copy", () => {
  const SAID = "up to sixty dollars, and no more";
  const WORDS_MEMBER = {
    checkpoints: [{ log_id: SAID }],
    lines: [{ openings: [{ member: "verbatim_commitment", text: SAID }] }],
  };
  const withWords = (name: string, words: unknown): Obj => {
    const f = FIXTURES.find((x) => x.name === name);
    if (f === undefined) throw new Error(`no fixture ${name}`);
    const bundle = structuredClone(f.bundle()) as Obj;
    bundle["extensions"]["x-deal-v1"]["book"]["words"] = words;
    return bundle;
  };
  const model = async (bundle: Obj): Promise<Obj> =>
    core
      .createModule("deal", {
        verification: () => ({
          verifier: "test",
          outcome: "verified",
          checks: [],
        }),
        assurance: () => ({
          bundle_digest: "ab".repeat(32),
          witnesses: "withheld",
          countersignatures: [],
          report_checked: "pass",
        }),
      })
      .buildModel({
        bundle,
        records: (bundle["records"] as Obj[]).map((r) => r["capsule_id"]),
        resolvedDisclosures: new Map(),
        root: null,
        completeness: { memberships: {} },
      });

  it("lets the holder's own copy through and draws nothing from them", async () => {
    const m = await model(withWords("keep-copy", WORDS_MEMBER));
    expect(m["report"]["audience"]).toBe("keep");
    const host = {
      L0: document.createElement("div"),
      L1: document.createElement("div"),
      L2: document.createElement("div"),
      depth: "L2",
    };
    core
      .createModule("deal", {
        verification: () => ({
          verifier: "test",
          outcome: "verified",
          checks: [],
        }),
        assurance: () => ({
          bundle_digest: "ab".repeat(32),
          witnesses: "withheld",
          countersignatures: [],
          report_checked: "pass",
        }),
      })
      .render(m, host);
    const drawn = `${host.L0.textContent}${host.L1.textContent}${host.L2.textContent}`;
    expect(drawn).not.toBe("");
    expect(drawn).not.toContain(SAID);
  });

  it.each(["counterparty-copy", "view-model/adjudicator-copy"])(
    "refuses them on a copy that is not the holder's own: %s",
    async (name) => {
      await expect(model(withWords(name, WORDS_MEMBER))).rejects.toThrow(
        "carries words on a copy that is not the holder's own",
      );
    },
  );

  it.each([
    ["not an object", "words"],
    ["no lines", { checkpoints: [{}] }],
    ["no checkpoint", { checkpoints: [], lines: [{}] }],
    ["an empty list of lines", { checkpoints: [{}], lines: [] }],
    ["another member", { checkpoints: [{}], lines: [{}], checked: true }],
  ])("refuses words that are %s", async (_name, words) => {
    await expect(model(withWords("keep-copy", words))).rejects.toThrow(
      "words is not {checkpoints, lines}",
    );
  });
});
