// SPDX-License-Identifier: Apache-2.0
// @vitest-environment jsdom
/**
 * The ruling's one line in the step drawer (capsule-viewer#1632, evidencebook#404 acceptance line 4; the words are
 * Sherlock's): adjudicated, the outcome, the forum in words with its code beside it, the ruling record's digest and the
 * recourse clause the agreement names. The Kestrel deal's ruling is final, against the seller, forum external:ard-demo.
 */
import { readFileSync, writeFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterAll, beforeAll, describe, expect, it } from "vitest";
import {
  createPresentationRegistry,
  renderEvidenceGraph,
} from "../src/evidence-graph-view.js";
import { RECEIPT_CORE } from "../src/receipt-core.generated.js";
import { receiptModules } from "../src/receipt.js";
import {
  ARD_RUN,
  drawPage,
  read,
  type Fixture,
} from "./helpers/receipt-deal-v1-pages.js";

type Obj = Record<string, any>; // eslint-disable-line @typescript-eslint/no-explicit-any
const recordDigest = (
  RECEIPT_CORE as unknown as { recordDigest(v: unknown): string }
).recordDigest;
const core = RECEIPT_CORE as {
  createModule(
    kind: string,
    env: object,
  ): {
    buildModel(context: unknown): Promise<Obj>;
    render(model: unknown, host: object): void;
  };
};

/** The ruled run's model, edited by *edit*, drawn on the holder's own page. */
async function edited(
  edit: (m: Obj) => void,
  editBundle: (b: Obj) => void = () => {},
  source: Obj = run("kestrel-ruled").bundle() as Obj,
): Promise<Element> {
  const bundle = source;
  editBundle(bundle);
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
const ruled = (m: Obj): Obj => m["sealed_steps"].find((s: Obj) => s.ruling);

const run = (name: string) => {
  const f = ARD_RUN.find((x) => x.name === `ard-run/${name}`);
  if (f === undefined) throw new Error(`no fixture ${name}`);
  return f;
};
/** Both parties' own copies of one ARD two-party replay, taken after the ruling (examples/ard, tests/testdata/ard-run/README.md). */
const replay = (side: "buyer" | "seller"): Fixture => ({
  name: `ard-run/kestrel-replay-${side}`,
  bundle: () => read("..", "ard-run", `kestrel-replay-${side}.bundle.json`),
  report: () => read("..", "ard-run", `kestrel-replay-${side}.verify.json`),
});
const text = (e: Element | null): string =>
  (e?.textContent ?? "").replace(/\s+/gu, " ").trim();
const lines = (root: ParentNode): Element[] => [
  ...root.querySelectorAll("[data-ruling-line]"),
];

const ZONE = process.env["TZ"];
beforeAll(() => {
  process.env["TZ"] = "America/Chicago";
});
afterAll(() => {
  if (ZONE === undefined) delete process.env["TZ"];
  else process.env["TZ"] = ZONE;
});

describe("the ruling line (#1632)", () => {
  it("says adjudicated, outcome, forum in words with its code, the record digest and the recourse agreed", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    const [line, ...more] = lines(root);
    expect(more).toHaveLength(0);
    expect(text(line!)).toMatch(
      /^Adjudicated: not met, against the seller, final · Forum: an adjudicator the deal names external:ard-demo · Ruling digest: [0-9a-f]{4,}….*[0-9a-f]{4,} · Recourse agreed: an adjudicator the deal names external:ard-demo$/u,
    );
  });

  it("names the ruling record's full digest as its source, the same on a copy made to send", async () => {
    const digests = new Set<string>();
    for (const carrier of [null, "report", "page"] as const) {
      const root = await drawPage(run("kestrel-ruled"), carrier);
      const el = lines(root)[0]!.querySelector("[data-ruling-digest]");
      expect(el).not.toBeNull();
      digests.add(el!.getAttribute("data-ruling-digest")!);
    }
    expect(digests.size).toBe(1);
    expect([...digests][0]).toMatch(/^[0-9a-f]{64}$/u);
  });

  it("drops the drawer's Ruled, Against and Final rows, which the line now says", async () => {
    const root = await drawPage(run("kestrel-ruled"), null);
    const labels = [...root.querySelectorAll(".cv-rcpt-field dt")].map((e) =>
      text(e),
    );
    for (const gone of ["Ruled", "Against", "Final"])
      expect(labels).not.toContain(gone);
    expect(labels).toContain("Term");
  });

  it("draws no line for a copy with no ruling", async () => {
    const root = await drawPage(run("kestrel-paid-short"), null);
    expect(lines(root)).toHaveLength(0);
  });

  it("leaves out the side when none is ruled against, and says provisional", async () => {
    const root = await edited((m) => {
      const r = ruled(m).ruling;
      r.value.against = null;
      r.value.final = false;
    });
    expect(text(lines(root)[0]!)).toMatch(
      /^Adjudicated: not met, provisional · Forum:/u,
    );
  });

  it("says the recourse is not in this copy where the agreement is withheld, and nothing where the agreement names no forums", async () => {
    const withheld = await edited((m) => {
      ruled(m).recourse = null;
    });
    expect(text(lines(withheld)[0]!)).toMatch(
      / · Recourse agreed: not in this copy$/u,
    );
    const none = await edited((m) => {
      ruled(m).recourse.value = [];
    });
    expect(text(lines(none)[0]!)).not.toMatch(/Recourse/u);
  });

  it("says several forums joined with commas, a rail's words, and an unknown code as the code alone", async () => {
    const root = await edited((m) => {
      ruled(m).recourse.value = ["auto:twin", "rail:visa", "weird"].map(
        (code, i) => ({ code, i }),
      );
    });
    expect(text(lines(root)[0]!)).toMatch(
      /Recourse agreed: comparing both sides' records auto:twin, the payment provider's dispute process rail:visa, weird$/u,
    );
  });

  it("draws the same line on the seller's receipt", async () => {
    const root = await edited((m) => {
      m["role"] = "seller";
    });
    expect(text(lines(root)[0]!)).toMatch(
      /^Adjudicated: not met, against the seller, final · Forum: .* · Ruling digest: .* · Recourse agreed: /u,
    );
  });

  it("reads the agreement's forums into the model with their places in its list", async () => {
    let seen: Obj | undefined;
    await edited((m) => {
      seen = ruled(m).recourse;
    });
    expect(seen!["value"]).toEqual([{ code: "external:ard-demo", i: 0 }]);
    expect(seen!["src"]["path"]).toBe("/payload/body/forums");
  });

  it("points each forum's source at its own place in the agreement's list, whatever else the list holds", async () => {
    const root = await edited(
      () => {},
      (b) => {
        // The agreement's payload edited, its hash chain redone (payload -> header commitment -> the record's agent_input_digest),
        // so the page still opens it.
        const pair = b["extensions"]["x-deal-v1"]["book"]["agreement"];
        pair["payload"]["body"]["forums"] = [null, "rail:visa"];
        pair["header"]["payload_commitments"] = [recordDigest(pair["payload"])];
        const record = (b["records"] as Obj[]).find(
          (r) => r["capsule_id"] === pair["record"]["capsule_id"],
        )!;
        record["model_attestation"]["compute_attestation"][
          "agent_input_digest"
        ] = recordDigest(pair["header"]);
        pair["record"] = record;
      },
    );
    const code = lines(root)[0]!.querySelector(
      "[data-ph=forums] .cv-rcpt-forum-code",
    );
    expect(text(code)).toBe("rail:visa");
    expect(code!.getAttribute("data-ptr")).toMatch(
      /#\/payload\/body\/forums\/1$/u,
    );
  });

  it("says the line from what the ruling holds: no forum part for a ruling that names none, a dash for no value", async () => {
    const root = await edited((m) => {
      const r = ruled(m).ruling.value;
      r.forum = null;
      r.value = null;
    });
    expect(text(lines(root)[0]!)).toMatch(
      /^Adjudicated: -, against the seller, final · Ruling digest:/u,
    );
    expect(text(lines(root)[0]!)).not.toMatch(/Forum:/u);
  });

  it("keeps the line, with its full digest, pinned in a committed golden: the holder's page, a report, a copy made to send, a seller-role drawing, and a copy that withholds the agreement", async () => {
    const GOLDEN = resolve(
      process.cwd(),
      "test",
      "goldens",
      "receipt",
      "ruling-line.json",
    );
    const read = (root: ParentNode) => {
      const el = lines(root)[0]!;
      return {
        line: text(el),
        digest: el
          .querySelector("[data-ruling-digest]")!
          .getAttribute("data-ruling-digest"),
      };
    };
    const got: Record<string, unknown> = {};
    for (const carrier of [null, "report", "page"] as const)
      got[`kestrel-ruled / ${carrier ?? "own"}`] = read(
        await drawPage(run("kestrel-ruled"), carrier),
      );
    got["kestrel-ruled / seller role"] = read(
      await edited((m) => {
        m["role"] = "seller";
      }),
    );
    got["kestrel-ruled / agreement withheld"] = read(
      await edited(
        () => {},
        (b) => {
          // The copy holds neither the agreement's words nor the offer they cite.
          const book = b["extensions"]["x-deal-v1"]["book"];
          const [commitment] =
            book["agreement"]["header"]["payload_commitments"];
          delete book["agreement"]["payload"];
          delete b["extensions"]["evidencebook/payloads"][commitment];
          delete book["offer"];
        },
      ),
    );
    if (process.env["UPDATE_GOLDENS"] === "1")
      writeFileSync(GOLDEN, JSON.stringify(got, null, 1) + "\n");
    expect(got).toEqual(JSON.parse(readFileSync(GOLDEN, "utf8")));
    const digests = new Set(
      Object.values(got).map((v) => (v as { digest: string }).digest),
    );
    expect([...digests]).toHaveLength(1);
    expect(
      (got["kestrel-ruled / agreement withheld"] as { line: string }).line,
    ).toMatch(/ · Recourse agreed: not in this copy$/u);
  });

  it("draws the seller's own copy with the same line and full ruling digest as the buyer's copy of the same run", async () => {
    const sides = ["buyer", "seller"] as const;
    const seen: Record<string, Obj> = {};
    for (const side of sides) {
      const bundle = replay(side).bundle() as Obj;
      const report = bundle["extensions"]["x-deal-report/v0"]["agent_input"];
      let role: unknown;
      await edited(
        (m) => {
          role = m["role"];
        },
        () => {},
        bundle,
      );
      const root = await drawPage(replay(side), null);
      const [line, ...more] = lines(root);
      expect(more).toHaveLength(0);
      seen[side] = {
        role,
        deal: report["deal_id"],
        book: report["rests_on"]["own"]["log_id"],
        line: text(line!),
        digest: line!
          .querySelector("[data-ruling-digest]")!
          .getAttribute("data-ruling-digest"),
      };
    }
    const { buyer, seller } = seen as Record<"buyer" | "seller", Obj>;
    expect([buyer["role"], seller["role"]]).toEqual(["buyer", "seller"]);
    expect(seller["deal"]).toBe(buyer["deal"]);
    expect(seller["book"]).not.toBe(buyer["book"]);
    expect(seller["digest"]).toMatch(/^[0-9a-f]{64}$/u);
    expect(seller["digest"]).toBe(buyer["digest"]);
    expect(seller["line"]).toBe(buyer["line"]);
  });

  it("ruled-seller-copy.html is what the seller's own page draws now", async () => {
    const GOLDEN = resolve(
      process.cwd(),
      "test",
      "goldens",
      "receipt",
      "ruled-seller-copy.html",
    );
    document.head.innerHTML = "";
    document.body.innerHTML = "";
    const registry = createPresentationRegistry();
    for (const module of receiptModules()) registry.register(module);
    const root = document.createElement("div");
    root.id = "app";
    document.body.append(root);
    const seller = replay("seller");
    await renderEvidenceGraph(seller.bundle(), root, undefined, {
      depth: "L2",
      registry,
      verifierReport: seller.report(),
    });
    const styles = [...document.head.querySelectorAll("style")]
      .map((e) => e.outerHTML)
      .join("");
    const shell = /<style>([\s\S]*?)<\/style>/u.exec(
      readFileSync(resolve(process.cwd(), "src", "emitter-shell.html"), "utf8"),
    )![1]!;
    // The record rows' group name counts the draws in this process (#693).
    const html =
      `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width, initial-scale=1"><title>receipt</title><style>${shell}</style>${styles}</head><body>${root.outerHTML}</body></html>\n`.replace(
        /-records-\d+/gu,
        "-record",
      );
    if (process.env["UPDATE_GOLDENS"] === "1") writeFileSync(GOLDEN, html);
    expect(html).toBe(readFileSync(GOLDEN, "utf8"));
  });
});
