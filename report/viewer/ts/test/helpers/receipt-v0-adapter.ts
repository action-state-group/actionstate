// SPDX-License-Identifier: Apache-2.0
/**
 * The anti-hardcode check's adapter for the x-deal-v0 receipts (unilateral,
 * seller, bilateral) and the provider's receipt (capsule-viewer#533): where
 * their sources resolve, and the derivations their drawers name. The model
 * side of the same sources is held by js-tests/receipt_v0_sources.test.js
 * (every source resolves to the value the model holds); this adapter holds the
 * page to the model: every value text on the page is recomputed from the
 * sources its node names, by the same rules.
 */
import { buildVerifiedBundleContext } from "@action-state-group/agent-action-capsule";
import { RECEIPT_CORE } from "../../src/receipt-core.generated.js";
import { pointer, type Adapter, type Inputs } from "./receipt-anti-hardcode.js";
import { PACK_BYTES, PACK_SHA256, type Obj } from "./receipt-deal-v1-pages.js";

type Api = {
  formatAmount(minor: number, currency: string): string;
  providerPair(amount: unknown, beside: unknown): string | null;
  providerAmount(a: unknown): { text: string } | null;
  providerUtc(stamp: string): string;
  recordDigest(v: unknown): string | null;
  plainTime(v: string): string;
  plainDate(v: string): string;
  VERIFIER: string;
  reportOf(capsuleId: string, raw: unknown): Obj;
  compositionTexts(context: unknown, doc: Document): string[];
  entryReaders: {
    told(e: unknown): { text: string };
    deadline(e: unknown): { text: string };
    item(e: unknown, key: string): { text: string } | null;
    journeyLine(e: unknown, carrier: string | null): string | null;
    legBand(settlements: unknown[]): unknown;
    sizeLabel(band: unknown): string;
  };
  FORMATS: Record<string, (v: unknown) => string>;
  reading: {
    verification(context: unknown): Obj;
    assurance(context: unknown, kind: string): Obj;
  };
};
const api = RECEIPT_CORE as unknown as Api;

const isObj = (v: unknown): v is Obj =>
  v !== null && typeof v === "object" && !Array.isArray(v);

/** What the v0 check reads: the page's copy and capsulectl's report, and the page's own readings of the context. */
export type V0Inputs = {
  bundle: Obj;
  verify: Obj;
  /** The verified context the module built its model from. */
  context: Obj;
  /** The module's kind ("unilateral", "seller", "bilateral", "provider"). */
  kind: string;
  /** The carried copies of a composition, by where each sits in the bundle: its own copy, capsulectl's report of it, its context. */
  members?: Record<string, { bundle: Obj; verify: Obj; context: Obj }>;
};

const COMPOSED = "composed/v1";
/** What the check reads for one page: the copy, capsulectl's report, the page's context, and each carried copy's context. */
export async function v0Inputs(
  bundle: Obj,
  verify: Obj,
  context: Obj,
  kind: string,
): Promise<V0Inputs> {
  const members: Record<string, { bundle: Obj; verify: Obj; context: Obj }> =
    {};
  const exts = isObj(bundle["extensions"]) ? bundle["extensions"] : {};
  const block = isObj(exts[COMPOSED]) ? exts[COMPOSED] : {};
  const list = Array.isArray(block["members"]) ? block["members"] : [];
  const reported = reportEntry(verify, COMPOSED);
  const reportedMembers =
    isObj(reported) && Array.isArray(reported["members"])
      ? reported["members"]
      : [];
  for (const [i, raw] of list.entries()) {
    if (!isObj(raw) || raw["outcome"] !== "artifact" || !isObj(raw["bundle"]))
      continue;
    const entry = reportedMembers.find(
      (m) => isObj(m) && m["id"] === raw["id"],
    );
    members[
      `/extensions/${COMPOSED.replace(/~/g, "~0").replace(/\//g, "~1")}/members/${i}/bundle`
    ] = {
      bundle: raw["bundle"],
      verify: isObj(entry) && isObj(entry["bundle"]) ? entry["bundle"] : {},
      context: (await buildVerifiedBundleContext(
        raw["bundle"],
      )) as unknown as Obj,
    };
  }
  return { bundle, verify, context, kind, members };
}

/** A record's pair as the v0 sources name it: {record, agent_input}. */
function pairOf(bundle: Obj, id: string): Obj | undefined {
  const exts = isObj(bundle["extensions"]) ? bundle["extensions"] : {};
  const standalone = exts["x-deal-report/v0"];
  if (
    isObj(standalone) &&
    isObj(standalone["record"]) &&
    standalone["record"]["capsule_id"] === id
  )
    return standalone;
  const records = Array.isArray(bundle["records"]) ? bundle["records"] : [];
  const record = records.find((r) => isObj(r) && r["capsule_id"] === id);
  if (record === undefined) return undefined;
  const disclosures = isObj(bundle["disclosures"]) ? bundle["disclosures"] : {};
  const disclosed = isObj(disclosures[id]) ? disclosures[id] : {};
  return { record, agent_input: disclosed["agent_input"] };
}

function reportEntry(verify: Obj, name: string): unknown {
  const entries = Array.isArray(verify["extensions"])
    ? verify["extensions"]
    : [];
  if (name === "composed/v1") {
    const e = entries.find((x) => isObj(x) && isObj(x["composed"]));
    return isObj(e) ? e["composed"] : undefined;
  }
  return (
    entries.find(
      (e) => isObj(e) && e["kind"] === name && e["report"] === "standalone",
    ) ?? entries.find((e) => isObj(e) && e["kind"] === name)
  );
}

/** The ref grammar of the core's sourceRef: scheme:name#path. */
function parse(ref: string): { scheme: string; name: string; path: string } {
  const colon = ref.indexOf(":");
  const rest = ref.slice(colon + 1);
  const hash = rest.indexOf("#");
  return {
    scheme: ref.slice(0, colon),
    name: hash < 0 ? rest : rest.slice(0, hash),
    path: hash < 0 ? "" : rest.slice(hash + 1),
  };
}

/** A step's disclosure as the page found it: not on the log, withheld, or disclosed. */
function disclosureOf(inputs: V0Inputs, id: string): string {
  const records = Array.isArray(inputs.context["records"])
    ? inputs.context["records"]
    : [];
  const has = records.some((r) => isObj(r) && r["capsule_id"] === id);
  if (!has) return "not_present";
  const resolved = inputs.context["resolvedDisclosures"] as
    | Map<string, Obj>
    | undefined;
  const entry = resolved?.get?.(id);
  const input = isObj(entry) ? entry["agent_input"] : undefined;
  return isObj(input) && input["state"] === "disclosed"
    ? "disclosed"
    : "withheld";
}

export function resolveV0(ref: string, inputs: V0Inputs): unknown {
  // A source inside a party's carried copy of a composition (receipt_core.js markScope).
  if (ref.startsWith("within:")) {
    const bar = ref.indexOf("|");
    const member = inputs.members?.[ref.slice(7, bar)];
    return member === undefined
      ? undefined
      : resolveV0(ref.slice(bar + 1), {
          bundle: member.bundle,
          verify: member.verify,
          context: member.context,
          kind: "unilateral",
        });
  }
  const { scheme, name, path } = parse(ref);
  switch (scheme) {
    case "record": {
      const pair = pairOf(inputs.bundle, name);
      return pair === undefined ? undefined : pointer(pair, path);
    }
    case "report":
      return pointer(reportEntry(inputs.verify, name), path);
    case "bundle":
      return pointer(inputs.bundle, name);
    case "kit":
      // A fixed word of the kit: only a name the kit has resolves (FORMATS.kit says an unknown name as itself).
      return api.FORMATS["kit"]!(name) === name ? undefined : name;
    case "pack":
      return name === "id"
        ? (JSON.parse(PACK_BYTES.toString("utf8")) as Obj)["id"]
        : name === "sha256"
          ? PACK_SHA256
          : undefined;
    case "checked": {
      const assurance = api.reading.assurance(inputs.context, inputs.kind);
      if (name === "bundle_digest")
        return assurance["bundle_digest"] ?? undefined;
      if (name === "report_check")
        return assurance["report_checked"] ?? undefined;
      if (name === "memberships") {
        const completeness = inputs.context["completeness"];
        return pointer(
          isObj(completeness) ? completeness["memberships"] : undefined,
          path,
        );
      }
      if (name === "verification")
        return pointer(api.reading.verification(inputs.context), path);
      if (name === "assurance")
        return pointer(
          api.reading.assurance(inputs.context, inputs.kind),
          path,
        );
      if (name === "report-state") {
        // What the sealed report is: whether it stands apart from the log (Reader.standalone), what checked it, and whether this page did.
        const exts = isObj(inputs.bundle["extensions"])
          ? inputs.bundle["extensions"]
          : {};
        const named = isObj(exts["x-deal-v0"])
          ? exts["x-deal-v0"]["sealed_report"]
          : undefined;
        const records = Array.isArray(inputs.bundle["records"])
          ? inputs.bundle["records"]
          : [];
        const standalone =
          typeof named === "string" &&
          !records.some((r) => isObj(r) && r["capsule_id"] === named) &&
          Object.prototype.hasOwnProperty.call(exts, "x-deal-report/v0");
        const assurance = api.reading.assurance(inputs.context, inputs.kind);
        return {
          standalone,
          checked: standalone ? (assurance["report_checked"] ?? null) : null,
          here: assurance["report_checked_here"] === true,
        };
      }
      // A state the viewer classifies from several inputs of the copy: it names no one source (see "classified").
      if (name === "viewer-state") return path;
      // A provider's exchange record: its effect, and how many payment legs the bundle carries beside it.
      if (name === "provider-state") {
        const records = Array.isArray(inputs.bundle["records"])
          ? inputs.bundle["records"]
          : [];
        const exchange = records.find(
          (r) => isObj(r) && r["capsule_id"] === inputs.bundle["root"],
        );
        const effectOf =
          isObj(exchange) && isObj(exchange["effect"])
            ? exchange["effect"]["status"]
            : undefined;
        return { effect: effectOf, legs: records.length - 1 };
      }
      // The page verifier's composed/v1 result (the context's extension entry).
      if (name === "composition") {
        const entries = Array.isArray(inputs.context["extensions"])
          ? inputs.context["extensions"]
          : [];
        const e = entries.find((x) => isObj(x) && x["kind"] === COMPOSED);
        return isObj(e) ? pointer(e["composed"], path) : undefined;
      }
      if (name === "disclosure")
        return disclosureOf(
          inputs,
          path.slice(1).replace(/~1/g, "/").replace(/~0/g, "~"),
        );
      return undefined;
    }
    default:
      return undefined;
  }
}

const strs = (v: unknown): string[] =>
  Array.isArray(v) ? v.filter((x): x is string => typeof x === "string") : [];

/**
 * The text a derived node must say, from what its sources resolve to
 * (receipt_v0_sources.test.js DERIVED holds the model side of each). A
 * derivation this adapter does not know is `undefined`, which the check
 * refuses as an unknown derivation.
 */
function derive(
  how: string,
  _refs: string[],
  got: unknown[],
  el: Element,
  carrier: string | null,
  compositionTexts: () => string[],
): string | null | undefined {
  switch (how) {
    case "classified": {
      // A disclosure state the viewer works out from several inputs (a commitment's opening not supplied, a floor or an
      // address sealed, a handover withheld): the test holds the word to the kit's closed vocabulary and its source to
      // resolve; the several inputs behind it are held by the model-side test only (receipt_v0_sources.test.js).
      const text = el.textContent;
      return ["disclosed", "committed", "withheld", "not_present"].some(
        (s) => api.FORMATS["disclosure"]!(s) === text,
      )
        ? text
        : null;
    }
    // The settlement line's size (settlementOf): the legs' own amounts, banded.
    case "legs": {
      const band = api.entryReaders.legBand(got);
      return band === null ? null : api.entryReaders.sizeLabel(band);
    }
    case "journey_line":
      return isObj(got[0])
        ? api.entryReaders.journeyLine(got[0], carrier)
        : null;
    case "amount":
      return typeof got[0] === "number" && typeof got[1] === "string"
        ? api.formatAmount(got[0], got[1])
        : null;
    case "count":
      return Array.isArray(got[0]) ? String(got[0].length) : null;
    // How many sources are named, each of which resolves (the receipt's covered steps, #1422).
    case "listed":
      return got.every((g) => g !== undefined && g !== null)
        ? String(got.length)
        : null;
    // A mesh payment receipt's strip: the checks of one outcome, the witness aside.
    case "checks_verified":
    case "checks_not_checked":
      return Array.isArray(got[0])
        ? String(
            got[0].filter(
              (c) =>
                isObj(c) &&
                c["name"] !== "witnesses" &&
                c["outcome"] === how.slice("checks_".length),
            ).length,
          )
        : null;
    case "joined":
      return got.every((g) => typeof g === "string")
        ? (got as string[]).join(", ")
        : null;
    case "join":
      return Array.isArray(got[0]) ? got[0].map(String).join(", ") : null;
    case "told":
      return isObj(got[0]) ? api.entryReaders.told(got[0]).text : null;
    case "deadline":
      return isObj(got[0]) ? api.entryReaders.deadline(got[0]).text : null;
    case "provider_amount":
      return api.providerAmount(got[0])?.text ?? null;
    case "provider_pair":
      return api.providerPair(got[0], got[1]);
    case "cited": {
      // A step the copy does not carry, named by the report entry that cites it (its id, or its short form).
      const text = el.textContent;
      const e = got[0];
      const ids = isObj(e)
        ? [
            strs(e["steps"]),
            typeof e["capsule_id"] === "string" ? [e["capsule_id"]] : [],
          ].flat()
        : [];
      return ids.some((id) => id === text || api.FORMATS["short"]!(id) === text)
        ? text
        : null;
    }
    case "plain_date":
      return typeof got[0] === "string" ? api.plainDate(got[0]) : null;
    case "named_deals": {
      // Every deal the carried copies' disclosed records name, in code point order.
      const names = new Set<string>();
      for (const b of got)
        if (isObj(b) && isObj(b["disclosures"]))
          for (const d of Object.values(b["disclosures"])) {
            const p = isObj(d) ? d["agent_input"] : undefined;
            if (!isObj(p)) continue;
            for (const n of [
              isObj(p["x-deal-v0"]) ? p["x-deal-v0"]["deal_id"] : undefined,
              p["deal_id"],
              p["chain_id"],
            ])
              if (typeof n === "string" && n !== "") names.add(n);
          }
      return [...names].sort().join(", ");
    }
    case "one_deal": {
      // The deal every carried copy's disclosed records name.
      const text = el.textContent;
      return got.every(
        (b) =>
          isObj(b) &&
          isObj(b["disclosures"]) &&
          Object.values(b["disclosures"]).some((d) => {
            const p = isObj(d) ? d["agent_input"] : undefined;
            return (
              isObj(p) &&
              [
                isObj(p["x-deal-v0"]) ? p["x-deal-v0"]["deal_id"] : undefined,
                p["deal_id"],
                p["chain_id"],
              ].some(
                (id) =>
                  typeof id === "string" &&
                  // The deal itself, or the proof file named after it (the re-check line).
                  (id === text || api.FORMATS["proof_file"]!(id) === text),
              )
            );
          }),
      )
        ? text
        : null;
    }
    case "composition": {
      const text = el.textContent;
      return compositionTexts().includes(text ?? "") ? text : null;
    }
    case "join_dot": {
      // A merchant row's items, one per source entry, joined by a middle dot.
      return typeof got[0] === "string"
        ? got[0]
        : Array.isArray(got[0])
          ? got[0].filter((x): x is string => typeof x === "string").join(" · ")
          : null;
    }
    case "ref_count":
      return String(got.length);
    case "provider_total": {
      let sum = 0n;
      for (const g of got) {
        const a = api.providerAmount(g) as { msat?: string | null } | null;
        if (!a || a.msat === null || a.msat === undefined) return null;
        sum += BigInt(a.msat);
      }
      return `${sum.toString().replace(/\B(?=(\d{3})+(?!\d))/g, ",")} msat`;
    }
    case "provider_utc":
      return typeof got[0] === "string" ? api.providerUtc(got[0]) : null;
    case "payload_digest":
      return api.recordDigest(got[0]);
    case "producer": {
      // A producer a record names, as the page says it: "<name> <version> (<commit>)" (receipt_core.js producerOf).
      const text = el.textContent;
      return got.some(
        (g) =>
          isObj(g) &&
          typeof g["version"] === "string" &&
          text ===
            `${(g["name"] as string) || "an unnamed producer"} ${g["version"] as string} (${(g["commit"] as string) || "unknown"})`,
      )
        ? text
        : null;
    }
    case "commitment_field": {
      // A commitment's member, named as the pointer into the step's body reads ("intent.verbatim_commitment").
      const ref = parse(_refs[0] ?? "");
      return ref.path
        .replace(/^\/agent_input\/body\//, "")
        .split("/")
        .join(".");
    }
    case "distinct": {
      const text = el.textContent;
      return got.includes(text) ? text : null;
    }
    case "producer_names":
      return strs(got.map((g) => (isObj(g) ? g["name"] : undefined))).join(
        ", ",
      );
    default:
      return undefined;
  }
}

const ran = (v: unknown): number =>
  isObj(v) && Array.isArray(v["checks"])
    ? v["checks"].filter((c) => isObj(c) && c["name"] !== "witnesses").length
    : 0;
const standaloneState = (
  v: unknown,
): { standalone: boolean; checked: unknown; here: boolean } =>
  v as { standalone: boolean; checked: unknown; here: boolean };
const providerState = (v: unknown): { effect: unknown; legs: number } =>
  v as { effect: unknown; legs: number };
const served = (v: unknown) => providerState(v).effect === "confirmed";
const failed = (v: unknown) => providerState(v).effect === "failed";
const unpaid = (v: unknown) => failed(v) && providerState(v).legs === 0;
/** The checks the page ran, each one's outcome. */
const outcomes = (v: unknown): unknown[] =>
  isObj(v) && Array.isArray(v["checks"])
    ? v["checks"]
        .filter((c) => isObj(c) && c["name"] !== "witnesses")
        .map((c) => (c as Obj)["outcome"])
    : [];
const witnessNotRun = (v: unknown) => isObj(v) && v["witness_not_run"] === true;
/** The kit's own condition for the earlier draft's words: that form, with the checkpoint signature checked. */
const earlierFormSaid = (v: unknown) =>
  isObj(v) &&
  v["earlier_form"] === true &&
  !(Array.isArray(v["unchecked"]) && v["unchecked"].includes("checkpoint"));
const allAlike = (v: unknown) =>
  outcomes(v).length > 1 && outcomes(v).every((o) => o === outcomes(v)[0]);

/** The phrases the v0 drawers pick by a state, each with the rule over that state (see Adapter.when). */
const WHEN: Record<string, (state: unknown) => boolean> = {
  // The page's own checks: said "here" only when they ran in this browser.
  "verify.tested_here": (v) =>
    isObj(v) &&
    v["here"] === true &&
    v["verifier"] === api.VERIFIER &&
    ran(v) > 0,
  "verify.tested": (v) =>
    isObj(v) &&
    !(v["here"] === true && v["verifier"] === api.VERIFIER) &&
    ran(v) > 0,
  "verify.reported": (v) => ran(v) === 0,
  // "all <outcome>" needs every check to have that outcome; one check, or a mixed list, is said check by check.
  "verify.checks_all": (v) => allAlike(v) && !witnessNotRun(v),
  "verify.checks_all_witness_not_run": (v) =>
    allAlike(v) && witnessNotRun(v) && !earlierFormSaid(v),
  // The earlier draft's checkpoint: the line says "checked", never "verified", and that the witness check was not run.
  "verify.earlier_form.checks_witness_not_run": (v) =>
    allAlike(v) && witnessNotRun(v) && earlierFormSaid(v),
  "verify.check_one": (v) => ran(v) > 0,
  // The sealed report's own check.
  "summary.sealed": (v) =>
    !standaloneState(v).standalone || standaloneState(v).checked === null,
  "summary.standalone.here": (v) =>
    standaloneState(v).standalone &&
    standaloneState(v).here &&
    standaloneState(v).checked === "pass",
  "summary.standalone": (v) =>
    standaloneState(v).standalone &&
    standaloneState(v).checked !== null &&
    !(standaloneState(v).here && standaloneState(v).checked === "pass"),
  // The witness check.
  "rung.witness_verified": (v) => v === "pass",
  "rung.witness_failed": (v) => v === "fail",
  "rung.unwitnessed": (v) => v === "withheld",
  "rung.unreported": (v) => !["pass", "fail", "withheld"].includes(v as string),
  // What a seller's payment evidence says of itself.
  "seller.evidence.verified": (v) => v === true,
  "seller.evidence.unverified": (v) => v !== true,
  // The composition's own results.
  "join.result.join_state_mismatch": (v) => v === "join_state_mismatch",
  "corroboration.corroborating": (v) => v === "corroborating",
  "corroboration.redundant": (v) => v === "redundant",
  // The member of a composition the copy lacks: its words follow from its outcome.
  "sides.missing.absence": (v) => v === "absence",
  // A join the verifier could not derive a state for.
  "join.state.not_derivable": (v) => v === null || v === undefined || v === "",
  // The provider's exchange record: what its effect says, and whether any payment came with it.
  "provider.title": served,
  "provider.title_asked": (v) => !served(v),
  "provider.model": served,
  "provider.model_asked": (v) => !served(v),
  "provider.served_at": served,
  "provider.recorded_at": (v) => !served(v),
  "provider.status.dispatched": (v) => providerState(v).effect === "dispatched",
  "provider.status.failed": (v) => failed(v) && !unpaid(v),
  "provider.status.failed_unpaid": unpaid,
  "provider.status.failed_reason": (v) => failed(v) && !unpaid(v),
  "provider.status.failed_reason_unpaid": unpaid,
  "provider.no_content": (v) => !unpaid(v),
  "provider.no_content_unpaid": unpaid,
  "provider.records_note": (v) => !unpaid(v),
  "provider.records_note_unpaid": unpaid,
  // The closing line leaves out the payments part with no payment listed, the model part when not served (#2511).
  "provider.closing": served,
  "provider.closing_unserved": (v) => !served(v) && !unpaid(v),
  "provider.closing_unpaid_unserved": unpaid,
};

/** The adapter for one page; `carrier` is how the page carried the receipt (none, "report" or "page"). */
export const v0Adapter = (
  carrier: string | null,
  inputs?: V0Inputs,
): Adapter<V0Inputs> => ({
  resolve: resolveV0,
  // The texts the composition section may say follow from the page verifier's result for this page.
  derive: (how, refs, got, el) =>
    derive(how, refs, got, el, carrier, () =>
      inputs === undefined
        ? []
        : api.compositionTexts(inputs.context, document),
    ),
  punctuation: true,
  foldCase: true,
  separatorKey: /^provenance\.then$/,
  when: WHEN,
});
