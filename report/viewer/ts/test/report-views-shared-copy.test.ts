// SPDX-License-Identifier: BSD-3-Clause

// capsule-viewer#801, Contacts: By contact names a contact only by its short
// label, and only when the copy may group it; the static page (the shared
// copy, which carries no bundle) never draws a whole handle: its bytes hold
// one only where the verification section prints a disclosed record as the
// bundle carries it.
// Node environment with the harness's jsdom, as the other packaging tests.

import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { buildPresentation } from "../src/presentation-builder.js";
import {
  openDom,
  runtime,
  usePresentationHarness,
} from "./helpers/presentation-harness.js";
import {
  buildResultRoot,
  buildVerifiedBundleContext,
} from "@action-state-group/agent-action-capsule";
import { caseContactsOf, withNestedCases } from "../src/case-nested.js";
import {
  conversationsOf,
  makeCaseSet,
  nestCases,
  statePins,
  type NestedOptions,
} from "./helpers/case-set.js";
import { sealEvidenceBundle } from "./helpers/sealed-bundle.js";

type Obj = Record<string, unknown>;
const testdata = (...parts: string[]): Obj =>
  JSON.parse(
    readFileSync(resolve(process.cwd(), "test", "testdata", ...parts), "utf8"),
  ) as Obj;

usePresentationHarness();

describe("contacts on a shared copy", () => {
  const MEMBER = "x-airline-support-outcomes";
  const handlesOf = (doc: Obj): string[] =>
    Object.values(
      ((doc[MEMBER] as Obj).subject_history as Obj).conversations as Obj,
    ).map((c) => (c as Obj).customer_handle as string);

  /** The outcome bundle cut to four conversations, carrying `doc`'s slice. */
  function bundleWith(doc: Obj): Obj {
    const source = testdata("outcome-report-bundle.json");
    const resultDoc = ((source.disclosures as Obj).result as Obj)
      .agent_input as Obj;
    const all = resultDoc.claims as Obj[];
    const caseOf = (c: Obj): string => (c.id as string).split("::")[0]!;
    const keep = [...new Set(all.map(caseOf))].slice(0, 4);
    const kept = all.filter((c) => keep.includes(caseOf(c)));
    const buckets: Record<string, string[]> = {
      met: [],
      not_met: [],
      not_evaluable: [],
    };
    for (const c of kept)
      (buckets[c.verdict as string] ??= []).push(c.id as string);
    const block = JSON.parse(
      JSON.stringify((doc[MEMBER] as Obj).subject_history),
    ) as Obj;
    const renamed: Obj = {};
    Object.values(block.conversations as Obj).forEach((v, i) => {
      const entry = { ...(v as Obj) };
      delete entry.follow_up_of;
      renamed[keep[i]!] = entry;
    });
    block.conversations = renamed;
    const aggregate = resultDoc.aggregate as Obj;
    resultDoc.claims = kept;
    resultDoc.aggregate = {
      ...aggregate,
      buckets,
      coverage: {
        ...(aggregate.coverage as Obj),
        evaluated_population: kept.length,
      },
    };
    resultDoc[MEMBER] = { subject_history: block };
    return source;
  }

  for (const [tier, file, groups] of [
    ["shared, salted per share", "result-v0-shared.json", true],
    ["operator", "result-v0-operator.json", false],
  ] as const)
    it(`${tier} handles: the static page draws no whole handle${groups ? "; By contact names its short label" : ", nor its short label"}`, async () => {
      const doc = testdata("subject-history", file);
      const handles = [...new Set(handlesOf(doc))];
      expect(handles.length).toBeGreaterThan(0);
      const { bundle } = await sealEvidenceBundle(bundleWith(doc));
      const built = await buildPresentation(bundle, {
        presentation: "auto",
        audience: "*",
        runtime: { code: runtime },
        format: "static",
      });
      if (built.format !== "static") throw new Error("static expected");
      // The verification section prints each disclosed record as the
      // bundle carries it (`.cv-record-body`), the Result's slice among them:
      // that is the bundle's own content, apart from what the page draws.
      const page = openDom(built.html).window.document;
      const records = [...page.querySelectorAll(".cv-record-body")];
      expect(records.length).toBeGreaterThan(0);
      for (const body of records) body.remove();
      // A copy that does not group them says so, never that none is
      // recorded (Sherlock2, PR review): its conversations go under
      // "Contact withheld in this copy".
      const contact = page.querySelector('[data-view-panel="contact"]')!;
      const heads = [...contact.querySelectorAll(".vs-group > h3")].map(
        (h) => h.textContent,
      );
      const note = contact.querySelector('[data-view-none="contact"]');
      if (groups) expect(note).toBeNull();
      else {
        expect(note?.textContent).toBe(
          "This copy withholds contacts, so its conversations are not grouped by contact.",
        );
        expect(heads).toContain("Contact withheld in this copy");
        expect(contact.textContent).not.toContain(
          "No contact is recorded for these conversations.",
        );
      }
      const drawn = page.documentElement.outerHTML;
      for (const handle of handles) {
        expect(drawn.includes(handle), handle).toBe(false);
        const short = `${handle.slice(0, 6)}…${handle.slice(-4)}`;
        expect(drawn.includes(short), short).toBe(groups);
      }
    }, 240_000);
});

// Committed contacts (Contacts: a case's verified subject root's
// `counterparty_ref`), read in Node, where the nested bundles' checkpoints
// verify: a root that binds gives its case a contact, one with another
// case's subject id gives none, and the shared copy names each by its short
// label only.
describe("committed contacts", () => {
  const MEMBER = "x-airline-support-outcomes";
  const A = `abcdef${"1".repeat(54)}0000`;
  const C = `123456${"3".repeat(54)}9999`;

  async function sealed(
    contact: NonNullable<NestedOptions["contact"]>,
    fault?: NestedOptions["fault"],
    /** Also carry an operator-tier subject history for the first four cases. */
    history = false,
  ): Promise<{ bundle: Obj; cases: string[] }> {
    const source = testdata("outcome-report-bundle.json");
    const cases = conversationsOf(source);
    if (history) {
      const doc = testdata("subject-history", "result-v0-operator.json");
      const block = JSON.parse(
        JSON.stringify((doc[MEMBER] as Obj).subject_history),
      ) as Obj;
      const renamed: Obj = {};
      Object.values(block.conversations as Obj)
        .slice(0, 4)
        .forEach((v, i) => {
          const entry = { ...(v as Obj) };
          delete entry.follow_up_of;
          renamed[cases[i]!] = entry;
        });
      block.conversations = renamed;
      (((source.disclosures as Obj).result as Obj).agent_input as Obj)[MEMBER] =
        { subject_history: block };
    }
    makeCaseSet(source, { from: "2025-06-01", to: "2025-06-30" });
    await statePins(source, () => "mock");
    await nestCases(source, {
      cases: 3,
      contact,
      ...(fault === undefined ? {} : { fault }),
    });
    const out = await sealEvidenceBundle(source);
    return { bundle: out.bundle as Obj, cases };
  }

  const contactsOf = async (bundle: Obj): Promise<Map<string, string>> => {
    const context = await buildVerifiedBundleContext(bundle);
    const root = await withNestedCases(await buildResultRoot(context), bundle);
    return new Map(caseContactsOf(root) ?? []);
  };

  it("a root that binds gives its case the committed contact", async () => {
    const { bundle, cases } = await sealed((i) => [A, A, C][i]);
    expect(await contactsOf(bundle)).toEqual(
      new Map([
        [cases[0], A],
        [cases[1], A],
        [cases[2], C],
      ]),
    );
  }, 240_000);

  it("a root with another case's subject id gives no contact", async () => {
    const { bundle, cases } = await sealed(
      () => A,
      (i) => (i === 0 ? "case" : undefined),
    );
    const contacts = await contactsOf(bundle);
    expect(contacts.has(cases[0]!)).toBe(false);
    expect([...contacts.keys()]).toEqual([cases[1], cases[2]]);
  }, 240_000);

  it("the static page groups By contact by them, and draws no whole commitment", async () => {
    const { bundle } = await sealed((i) => [A, A, C][i]);
    const built = await buildPresentation(bundle, {
      presentation: "auto",
      audience: "*",
      runtime: { code: runtime },
      format: "static",
    });
    if (built.format !== "static") throw new Error("static expected");
    const page = openDom(built.html).window.document;
    for (const body of page.querySelectorAll(".cv-record-body")) body.remove();
    const heads = [
      ...page.querySelectorAll(
        '[data-view-panel="contact"] .vs-group:not([data-group="unknown"]) > h3',
      ),
    ].map((h) => h.textContent);
    expect(heads).toEqual(["Contact abcdef…0000", "Contact 123456…9999"]);
    const drawn = page.documentElement.outerHTML;
    for (const key of [A, C]) expect(drawn.includes(key), key).toBe(false);
  }, 240_000);

  it("the roots alone decide: a case with no committed contact reads No contact recorded, though the copy holds back a history handle for it", async () => {
    const { bundle, cases } = await sealed(
      (i) => [A, A, C][i],
      undefined,
      true,
    );
    const built = await buildPresentation(bundle, {
      presentation: "auto",
      audience: "*",
      runtime: { code: runtime },
      format: "static",
    });
    if (built.format !== "static") throw new Error("static expected");
    const panel = openDom(built.html).window.document.querySelector(
      '[data-view-panel="contact"]',
    )!;
    expect(panel.querySelector('[data-group="withheld"]')).toBeNull();
    expect(panel.textContent).not.toContain("withheld in this copy");
    const unknown = [
      ...panel.querySelectorAll<HTMLElement>(
        '.vs-group[data-group="unknown"] .vs-row',
      ),
    ].map((r) => r.dataset.rowCase);
    expect(unknown).toContain(cases[3]);
  }, 240_000);
});
