// SPDX-License-Identifier: BSD-3-Clause
// TEST ONLY (#97): an alias-era EU fixture drawn the way the viewer now draws
// it. The fixture's `eu-ai-act-compliance/v1` or
// `eu-ai-act-obligations-report/v2` block is read by the test-only reader,
// removed, and its words are passed as the host's wording pack beside an empty
// `contract-report/v1` block (contract-report-module-v1.md section 3).
import { createHash } from "node:crypto";
import {
  COMPLIANCE_KEY_V1,
  COMPLIANCE_KEY_V2,
  readCompliancePresentation,
} from "./compliance-alias-reader.js";

type Obj = Record<string, unknown>;

export interface PackedWording {
  readonly pack: string;
  readonly sha256: string;
}

/** The pack text for one alias-era presentation: the inverse of `presentationFromPack`. */
export function packFor(
  presentation: NonNullable<ReturnType<typeof readCompliancePresentation>>,
  contractRef: string,
): PackedWording {
  const entries: Record<string, string> = {
    "layout.grouping": "groups",
    "report.contract_ref": contractRef,
    "report.regulation": presentation.regulation,
  };
  if (presentation.rubricVersion !== undefined)
    entries["report.rubric_version"] = presentation.rubricVersion;
  const q = presentation.qualityProtocol;
  if (q?.protocol !== undefined)
    entries["report.quality_protocol"] = q.protocol;
  if (q?.cadence !== undefined) entries["report.quality_cadence"] = q.cadence;
  if (q?.note !== undefined) entries["report.quality_note"] = q.note;
  for (const o of presentation.obligations) {
    entries[`group.${o.key}.title`] = o.title;
    entries[`group.${o.key}.citation`] = o.article;
    entries[`group.${o.key}.summary`] = o.plain;
    entries[`group.${o.key}.method`] = o.method;
    entries[`group.${o.key}.applicability`] = o.applicability.note;
    o.judgedTerms.forEach((t, i) => {
      entries[`group.${o.key}.judged_term.${i + 1}`] = t;
    });
    for (const r of o.rows) {
      const k = `row.${r.criterionId}`;
      entries[`${k}.label`] = r.name;
      if (r.desc !== undefined) entries[`${k}.detail`] = r.desc;
      if (r.ruleId !== undefined) entries[`${k}.rule_id`] = r.ruleId;
      if (r.notEvaluableNote !== undefined)
        entries[`${k}.not_evaluable`] = r.notEvaluableNote;
      const f = r.finding;
      if (f !== undefined) {
        entries[`${k}.finding_id`] = f.id;
        entries[`${k}.finding_owner`] = f.ownerDue;
        if ("severity" in f) {
          entries[`${k}.finding_severity`] = f.severity;
          entries[`${k}.finding_recommendation`] = f.recommendation;
        } else entries[`${k}.finding`] = f.observed;
      }
    }
  }
  const pack = JSON.stringify({
    wording_pack_version: "aac.wording-pack/v0",
    id: "test/eu-alias-era@1",
    locale: "en",
    entries,
  });
  return { pack, sha256: createHash("sha256").update(pack).digest("hex") };
}

const isObj = (v: unknown): v is Obj =>
  typeof v === "object" && v !== null && !Array.isArray(v);

/**
 * An alias-era Outcomes fixture: the `outcome-report/v1` block is dropped for
 * an empty `contract-report/v1`, and a pack of the layout alone selects the
 * lines page, as a producer's pack does (the card's counts, wording and
 * dating come from the sealed Result; the block's `percentages`,
 * `producer_note` and `edited_criteria` are display options no page reads
 * now).
 */
function packifyOutcome(source: Obj): {
  bundle: unknown;
  wording: PackedWording | undefined;
} {
  const copy = structuredClone(source);
  const next = copy.extensions as Obj;
  const enabled = (next["outcome-report/v1"] as Obj).enabled === true;
  delete next["outcome-report/v1"];
  if (!enabled) return { bundle: copy, wording: undefined };
  next["contract-report/v1"] = {};
  const pack = JSON.stringify({
    wording_pack_version: "aac.wording-pack/v0",
    id: "test/outcome-alias-era@1",
    locale: "en",
    entries: { "layout.grouping": "lines" },
  });
  return {
    bundle: copy,
    wording: { pack, sha256: createHash("sha256").update(pack).digest("hex") },
  };
}

/**
 * The bundle with its EU alias block replaced by an empty `contract-report/v1`
 * and the wording pack that carries the block's words; a bundle with no such
 * block comes back as it is, with no pack.
 */
export function packifyEu(bundle: unknown): {
  bundle: unknown;
  wording: PackedWording | undefined;
} {
  const source = bundle as Obj | null;
  const extensions = source?.extensions as Obj | undefined;
  if (isObj(extensions?.["outcome-report/v1"])) return packifyOutcome(source!);
  if (
    extensions === undefined ||
    (extensions[COMPLIANCE_KEY_V1] === undefined &&
      extensions[COMPLIANCE_KEY_V2] === undefined)
  )
    return { bundle, wording: undefined };
  const presentation = readCompliancePresentation(bundle);
  if (presentation === undefined) return { bundle, wording: undefined };
  const copy = structuredClone(source) as Obj;
  const next = copy.extensions as Obj;
  delete next[COMPLIANCE_KEY_V1];
  delete next[COMPLIANCE_KEY_V2];
  next["contract-report/v1"] = {};
  // The one contract the fixture's claims cite.
  const ref = /eu-ai-act-obligations@[0-9]+\.[0-9]+\.[0-9]+/u.exec(
    JSON.stringify(bundle),
  )?.[0];
  return {
    bundle: copy,
    wording: packFor(presentation, ref ?? "eu-ai-act-obligations@0.1.0"),
  };
}

import { renderEvidenceGraph as render } from "../../src/browser.js";

/**
 * `packifyEu`, with a test's own wording laid over the fixture's words as a
 * host pack would be; any other bundle comes back as it is with `given`.
 */
export function packifyEuWith(
  bundle: unknown,
  given: PackedWording | undefined,
): { bundle: unknown; wording: PackedWording | undefined } {
  const packed = packifyEu(bundle);
  if (packed.wording === undefined || given === undefined)
    return { bundle: packed.bundle, wording: packed.wording ?? given };
  const base = JSON.parse(packed.wording.pack) as {
    entries: Record<string, string>;
  };
  // A pack whose bytes do not hash to its digest stays as given, to be
  // refused; so does a pack that names its own layout over a fixture whose
  // block carried no words of its own (the Outcomes page).
  const names =
    (JSON.parse(given.pack) as { entries?: Record<string, string> }).entries?.[
      "layout.grouping"
    ] ??
    (JSON.parse(given.pack) as { entries?: Record<string, string> }).entries?.[
      "layout.id"
    ];
  if (
    createHash("sha256").update(given.pack).digest("hex") !== given.sha256 ||
    (names !== undefined && Object.keys(base.entries).length === 1)
  )
    return { bundle: packed.bundle, wording: given };
  const over = JSON.parse(given.pack) as { entries: Record<string, string> };
  const text = JSON.stringify({
    ...base,
    entries: { ...base.entries, ...over.entries },
  });
  return {
    bundle: packed.bundle,
    wording: {
      pack: text,
      sha256: createHash("sha256").update(text).digest("hex"),
    },
  };
}

/**
 * `renderEvidenceGraph` for an alias-era EU fixture: the block's words go in
 * as the host's wording pack (see `packifyEu`). Any other bundle draws as it is.
 */
export async function renderEvidenceGraph(
  bundle: unknown,
  root: HTMLElement,
  countersigners?: Parameters<typeof render>[2],
  options: Record<string, unknown> = {},
): Promise<void> {
  const packed = packifyEuWith(
    bundle,
    options.wording as PackedWording | undefined,
  );
  const { layoutSelector, ...rest } = options as {
    layoutSelector?: { id: string; sha256: string };
  } & Record<string, unknown>;
  let wording = packed.wording;
  if (layoutSelector !== undefined && wording !== undefined) {
    // TEST ONLY: the pack names a layout document in place of its grouping.
    const pack = JSON.parse(wording.pack) as {
      entries: Record<string, string>;
    };
    delete pack.entries["layout.grouping"];
    pack.entries["layout.id"] = layoutSelector.id;
    pack.entries["layout.sha256"] = layoutSelector.sha256;
    const text = JSON.stringify(pack);
    wording = {
      pack: text,
      sha256: createHash("sha256").update(text).digest("hex"),
    };
  }
  await render(
    packed.bundle,
    root,
    countersigners,
    (wording === undefined ? rest : { ...rest, wording }) as never,
  );
}

/**
 * For a test that hands a bundle and page options to `emitEvidenceGraphHtml`
 * (rather than rendering in jsdom): the bundle without its alias block and the
 * options with the block's words as the wording pack (see `packifyEu`).
 */
export function packifyEuPage<B, O extends Obj>(
  bundle: B,
  options: O,
): { bundle: B; options: O } {
  const packed = packifyEuWith(
    bundle,
    options.wording as PackedWording | undefined,
  );
  return {
    bundle: packed.bundle as B,
    options:
      packed.wording === undefined
        ? options
        : { ...options, wording: packed.wording },
  };
}
