// SPDX-License-Identifier: BSD-3-Clause
import { otherSideSignatures, withOtherSide } from "./reader-keys.js";
import { declaredGrouping } from "./contract-pack-text.js";
import { checkChartsAgainst } from "./chart-dataset.js";
import {
  buildVerifiedBundleContext,
  classifyCountersignatures,
  bundleProducerKeys,
  isVerifiedBundleContext,
  verificationBanner,
  type VerifiedBundleContext,
} from "@action-state-group/agent-action-capsule";
import {
  DEFAULT_EVIDENCE_GRAPH_BOOTSTRAP,
  emitEmbeddedHtml,
  emitEvidenceGraphHtml,
  emitStaticEvidenceGraphHtml,
  escapeJsonForHtmlScript,
  type EmitterModule,
} from "./emitter.js";
import {
  checkWordingPackInput,
  DEFAULT_PACKS,
  wordingProblems,
  WordingPackError,
  type ContractReportGrouping,
} from "./contract-report-wording.js";
import {
  CONTRACT_REPORT_MANIFEST,
  createPresentationRegistry,
  renderEvidenceGraph,
} from "./evidence-graph-view.js";
import { jcs, sha256Hex } from "@action-state-group/agent-action-capsule";
import { checkPageNotices, type PageNotices } from "./page-notices.js";
import {
  givenHostOptions,
  hostRenderOptions,
  type HostPageOptions,
} from "./host-page-options.js";
import {
  bundleVerified,
  manifestProblems,
  PresentationAmbiguityError,
  presentationRefusalReason,
  PresentationRegistry,
  REFERENCE_PRESENTATION_RUNTIME,
  type PresentationFormat,
  type PresentationManifest,
  type PresentationRefusalReason,
  type PresentationResolution,
  type PresentationResolver,
  type PresentationRuntime,
} from "./presentation-registry.js";
import {
  decodePresentationFragment,
  encodePresentationFragment,
  FRAGMENT_TOKEN_DEFAULT_BUDGET,
  FragmentTooLargeError,
  PRESENTATION_DEPTHS,
  PRESENTATION_FRAGMENT_VERSION,
  scopeDisclosures,
  type DisclosureScope,
  type PresentationDepth,
  type PresentationFragment,
  type WordingPackInput,
} from "./presentation-fragment.js";
import { mountPresentation } from "./presentation-mount.js";
import { fillForNoScript } from "./report-levels.js";
import {
  checkContractInput,
  ContractError,
  type CheckedContract,
  type ContractInput,
} from "./evidence-contract.js";

/**
 * One builder, four packagings (spec/presentation-builder-v0.md):
 * `buildPresentation(context, {presentation, audience, format})` scopes the
 * bundle for the audience, resolves the one module the registry selects,
 * and packages the same scoped bundle and settings as
 *
 * - `html`: one self-contained offline file with its per-page CSP;
 * - `fragment`: a permalink token for the URL fragment, which a browser
 *   never sends; the offline file is rebuilt from it byte for byte by
 *   {@link offlineHtmlFromFragment};
 * - `embedded`: a mount function for a host element;
 * - `static`: the page rendered at build time into HTML that runs no
 *   script at all, and says it is not self-verifying.
 *
 * A packaging can be unavailable for a bundle (a fragment over the link
 * budget, for one); {@link availablePackagings} reports which, and why,
 * without packaging anything. For one (bundle, audience) every SUPPORTED
 * packaging shows the same module, the same verified content and the same
 * verification state (contract I4).
 */

export class PresentationBuildError extends Error {
  constructor(message: string) {
    super(message);
    this.name = "PresentationBuildError";
  }
}

/** A packaging target: the three contract formats, and the static page. */
export type PackagingTarget = PresentationFormat | "static";
export const PACKAGING_TARGETS: readonly PackagingTarget[] = Object.freeze([
  "html",
  "fragment",
  "embedded",
  "static",
]);

/** Why a packaging target is unavailable for one (bundle, audience). */
export type PackagingUnavailableReason =
  | {
      /** The token, or the whole URL, is over the link budget. */
      readonly code: "fragment-too-large";
      readonly subject: string;
      readonly length: number;
      readonly limit: number;
      readonly message: string;
    }
  | {
      /** `html` and `fragment` need the core runtime, and none was given. */
      readonly code: "runtime-missing";
      readonly message: string;
    }
  | {
      /** `static` renders at build time and needs a DOM `document`. */
      readonly code: "no-document";
      readonly message: string;
    }
  | {
      /** The rendered page carries a script, so it cannot be static. */
      readonly code: "static-carries-script";
      readonly message: string;
    }
  | {
      /**
       * A toggle's body could not be built at build time, so opening it on
       * the static page would show nothing.
       */
      readonly code: "static-body-unbuilt";
      /** The summary text of each toggle (or the tag of each body) left unbuilt. */
      readonly unbuilt: readonly string[];
      readonly message: string;
    }
  | {
      /**
       * A build with `charts`: a fragment carries no chart specs. A reader
       * gets the charts from the `html` or `static` packaging.
       */
      readonly code: "fragment-has-charts";
      readonly message: string;
    }
  | {
      /**
       * A build with host options or `notices`: a fragment and a static page
       * carry none of the host options, and a fragment, a static page and an
       * embedded snippet carry no notices. A reader gets them from the
       * `html` packaging (and the host options from `embedded`).
       */
      readonly code: "host-options-not-carried";
      readonly message: string;
    }
  | {
      /** The static page, with every body built, is over its size budget. */
      readonly code: "static-too-large";
      /** The page's size in UTF-8 bytes. */
      readonly bytes: number;
      readonly limit: number;
      readonly message: string;
    };

/** One target's availability: available, or unavailable with its reason. */
export type PackagingAvailability =
  | { readonly target: PackagingTarget; readonly available: true }
  | {
      readonly target: PackagingTarget;
      readonly available: false;
      readonly reason: PackagingUnavailableReason;
    };

/**
 * A direct build of a packaging that is unavailable. (A fragment over the
 * budget keeps throwing {@link FragmentTooLargeError}, as it always has.)
 */
export class PackagingUnavailableError extends PresentationBuildError {
  readonly reason: PackagingUnavailableReason;
  constructor(reason: PackagingUnavailableReason) {
    super(reason.message);
    this.name = "PackagingUnavailableError";
    this.reason = reason;
  }
}

/**
 * What the static page says, word for word. It runs no code, so it shows
 * the verification result the builder computed and cannot re-verify.
 */
export const STATIC_NOT_SELF_VERIFYING =
  "Not self-verifying; verify the bundle separately.";
/**
 * The default size budget of a static page, in UTF-8 bytes (16 MiB). A
 * static page carries every toggle's body, built at build time, so its size
 * grows with the report; a page over the budget is refused
 * (`static-too-large`), never written with bodies left out. A caller may
 * lower or raise it (`maxStaticBytes`).
 */
export const STATIC_PAGE_DEFAULT_BUDGET = 16 * 1024 * 1024;

/** The static page's second statement, before the build-time result. */
export const STATIC_BUILD_TIME_STATEMENT =
  "This page runs no code. It shows the verification result computed when it was built and cannot re-verify anything in your browser.";

/**
 * The core runtime script (the browser IIFE) and, optionally, its pin. Not
 * the presentation runtime's ABI declaration (`PresentationRuntime`, contract
 * section 3.2): this is the code the page carries.
 */
export interface CoreRuntimeScript {
  readonly code: string;
  /** Lowercase hex SHA-256 of `code`; checked when given. */
  readonly sha256?: string;
}

/**
 * A module-slot script the page inlines. Its `styleSha256` pins reach the
 * page's `style-src` (contract section 5.1). With its `manifest`, the
 * builder checks the module against the page's runtime before writing
 * anything (contract section 3.2); the manifest must pin this script
 * (`executable.carrier` `module-slot`, `script_sha256` equal to `sha256`)
 * and its stylesheets (`executable.style_sha256` equal to `styleSha256` as
 * a set, an absent list being empty).
 */
export interface PresentationModuleScript extends EmitterModule {
  readonly manifest?: PresentationManifest;
}

/**
 * A module's manifest pins other stylesheets than the module carries
 * (contract section 5.1). No page is written; the error names both lists.
 */
export class PresentationStylePinsError extends PresentationBuildError {
  readonly module: string;
  /** The manifest's `executable.style_sha256`, as given (absent: empty). */
  readonly manifestStyleSha256: readonly string[];
  /** The module's `styleSha256`, as given (absent: empty). */
  readonly moduleStyleSha256: readonly string[];
  constructor(
    module: string,
    manifestStyleSha256: readonly string[],
    moduleStyleSha256: readonly string[],
  ) {
    super(
      `module manifest ${module} style_sha256 [${manifestStyleSha256.join(", ")}] does not equal the module's style pins [${moduleStyleSha256.join(", ")}] as a set; no page is written`,
    );
    this.name = "PresentationStylePinsError";
    this.module = module;
    this.manifestStyleSha256 = Object.freeze([...manifestStyleSha256]);
    this.moduleStyleSha256 = Object.freeze([...moduleStyleSha256]);
  }
}

// Contract section 5.1: the stylesheets a module inserts are the ones its
// manifest pins, compared as sets (order and repetition decide nothing).
function checkStylePins(script: PresentationModuleScript): void {
  const manifest = script.manifest;
  if (manifest === undefined) return;
  const declared = manifest.executable?.style_sha256 ?? [];
  const carried = script.styleSha256 ?? [];
  const a = new Set(declared);
  const b = new Set(carried);
  if (a.size !== b.size || [...a].some((pin) => !b.has(pin)))
    throw new PresentationStylePinsError(manifest.id, declared, carried);
}

// What the emitter is given for each module: its code and pins, script and
// stylesheets alike. The manifest stays with the builder.
function emitterModules(
  modules: readonly PresentationModuleScript[],
): EmitterModule[] {
  return modules.map((m) => ({
    code: m.code,
    sha256: m.sha256,
    ...(m.styleSha256 === undefined ? {} : { styleSha256: m.styleSha256 }),
  }));
}

/**
 * The builder was asked to put into a page a module the page's runtime
 * would refuse (contract section 3.2). No page is written; the error names
 * both sides: the module (id, `presentation_api`, `runtime_min`) and the
 * runtime's declaration.
 */
export class PresentationModuleRefusedError extends PresentationBuildError {
  readonly module: {
    readonly id: string;
    readonly presentation_api: string;
    readonly runtime_min: string;
  };
  readonly reason: PresentationRefusalReason;
  readonly runtime: PresentationRuntime;
  constructor(
    module: {
      readonly id: string;
      readonly presentation_api: string;
      readonly runtime_min: string;
    },
    reason: PresentationRefusalReason,
    runtime: PresentationRuntime,
  ) {
    const apis =
      runtime.presentationApis.length === 0
        ? "no presentation API"
        : runtime.presentationApis.join(", ");
    super(
      `presentation module ${module.id} (presentation_api ${module.presentation_api}, runtime_min ${module.runtime_min}) would be refused by the page's runtime (implements ${apis}; runtime version ${runtime.runtimeVersion}): ${reason}; no page is written`,
    );
    this.name = "PresentationModuleRefusedError";
    this.module = Object.freeze({
      id: module.id,
      presentation_api: module.presentation_api,
      runtime_min: module.runtime_min,
    });
    this.reason = reason;
    this.runtime = runtime;
  }
}

export interface BuildPresentationOptions extends HostPageOptions {
  /** `"auto"`, or the module id the caller expects; a mismatch is an error. */
  readonly presentation: string;
  /** The audience token; `"*"` is no particular audience. */
  readonly audience: string;
  readonly format: PackagingTarget;
  /** The core runtime; required for `html` and `fragment`. */
  readonly runtime?: CoreRuntimeScript;
  /**
   * Digest-pinned module-slot scripts the page runs after the runtime. A
   * script given with its manifest is refused at build time when the page's
   * runtime would refuse the module.
   */
  readonly modules?: readonly PresentationModuleScript[];
  /**
   * The registry the builder resolves with; the built-ins when omitted.
   * It must hold the modules whose code `modules` carries.
   */
  readonly registry?: PresentationResolver;
  /**
   * What this audience may see (an allow-list of disclosures). Omitted, the
   * bundle's disclosures are packaged as they are.
   */
  readonly disclose?: DisclosureScope;
  readonly depth?: PresentationDepth;
  /** Page title; otherwise the wording pack's `page.title`; otherwise the default. */
  readonly title?: string;
  /** Theme CSS for the THEME_SLOT (presentation only). */
  readonly themeCss?: string;
  readonly wording?: WordingPackInput;
  /**
   * The compiled Evidence Contract (its exact text and `contract_sha256`),
   * from which the contract-report module reads each row's requirement
   * tier. Checked against its digest and shape before any packaging is
   * written (evidence-contract.ts); every packaging carries it.
   */
  readonly contract?: ContractInput;
  /**
   * Chart specs (docs/design/chart-spec.md), drawn in L1 in this order.
   * Each is checked against the dataset the bundle's Result names before
   * any packaging is written; one that fails refuses the build, naming the
   * spec and the reason. A `fragment` cannot carry them
   * (`fragment-has-charts`).
   */
  readonly charts?: readonly unknown[];
  /**
   * `fragment` only: the token budget. Omitted, it is
   * FRAGMENT_TOKEN_DEFAULT_BUDGET; it may be lowered, or raised up to
   * FRAGMENT_TOKEN_MAX_LENGTH, never above.
   */
  readonly maxFragmentLength?: number;
  /** `fragment` only: the viewer address the token is appended to. */
  readonly viewerUrl?: string;
  /**
   * `static` only: the page's size budget in UTF-8 bytes. Omitted, it is
   * STATIC_PAGE_DEFAULT_BUDGET.
   */
  readonly maxStaticBytes?: number;
  /**
   * The banners an `html` page carries around its mount point (a diagnostic
   * page's, a report's coverage, a case set's), as raw facts the viewer
   * words and escapes (page-notices.ts). Any other packaging refuses them.
   */
  readonly notices?: PageNotices;
  // The members of HostPageOptions (receipts, receiptsWithheld,
  // receiptsNotClosed, receiptsUnsealed, receiptDeals, verifierHint, verifyCommand,
  // verifierReport, trustCopy) are carried by the `html` and `embedded`
  // packagings, as Go's OfflineOptions carries them; a `static` page and a
  // `fragment` carry none of them, so giving one refuses the build.
}

interface BuiltCommon {
  readonly audience: string;
  /** The module the registry selected, or null for a refusal or no presentation. */
  readonly module: string | null;
  readonly resolution: "module" | "refusal" | "no-presentation";
  /** The bundle as scoped for the audience: what every packaging carries. */
  readonly bundle: unknown;
}

export type BuiltPresentation =
  | (BuiltCommon & { readonly format: "html"; readonly html: string })
  | (BuiltCommon & {
      readonly format: "fragment";
      readonly fragment: string;
      readonly url?: string;
      readonly payload: PresentationFragment;
    })
  | (BuiltCommon & {
      readonly format: "embedded";
      mount(element: HTMLElement): Promise<void>;
      /**
       * With `runtime` only: the snippet a host page inlines, which makes
       * mount's call (emitEmbeddedHtml), and the CSP hash sources the
       * host's `script-src` and `style-src` must allow.
       */
      readonly html?: string;
      readonly scriptSources?: readonly string[];
      readonly styleSources?: readonly string[];
    })
  | (BuiltCommon & {
      readonly format: "static";
      readonly html: string;
      /**
       * The verification state the builder computed and the page states:
       * the banner's state (presentation contract section 6.2).
       */
      readonly verification: StaticVerification;
      /** The page's size in UTF-8 bytes, every body built. */
      readonly bytes: number;
      /** The size budget the page was checked against. */
      readonly limit: number;
    });

/** The banner states a page built from a finished check can show. */
export type StaticVerification = "verified" | "incomplete" | "failed";

// The static notice's words for each state.
const STATIC_VERIFICATION_WORDS: Readonly<Record<StaticVerification, string>> =
  {
    verified: "verified",
    incomplete:
      "incomplete (none of the bundle's checks failed, but some were not run)",
    failed: "did not verify",
  };

/** The wording key the builder reads for the page title. */
export const WORDING_TITLE_KEY = "page.title";

/**
 * Check a wording pack against its digest and its shape (contract 7.4) and
 * return its entries. The bytes are hashed exactly as given, before they are
 * parsed. One check for every path: contract-report-wording.ts holds it.
 */
export async function checkWordingPack(
  wording: WordingPackInput,
): Promise<Readonly<Record<string, string>>> {
  try {
    return (await checkWordingPackInput(wording)).entries;
  } catch (e) {
    if (e instanceof WordingPackError)
      throw new PresentationBuildError(e.message);
    throw e;
  }
}

/**
 * Check a compiled contract against its digest and its shape and return
 * it (evidence-contract.ts; the Go twin is CheckContract). One check for
 * every path.
 */
export async function checkContract(
  contract: ContractInput,
): Promise<CheckedContract> {
  try {
    return await checkContractInput(contract);
  } catch (e) {
    if (e instanceof ContractError) throw new PresentationBuildError(e.message);
    throw e;
  }
}

/**
 * Refuse a wording pack that does not fit the report the registry selected,
 * naming every problem: the check `render-report.mjs` runs, and the one the
 * page would otherwise fail on with no reason ("presentation-failed"). A
 * module that is not a contract report takes no such check.
 */
async function checkWordingFits(
  wording: WordingPackInput,
  module: string | null,
): Promise<void> {
  // The generic layout, unless the pack names another (below).
  const fallback: ContractReportGrouping = "generic";
  if (module !== CONTRACT_REPORT_MANIFEST.id) return;
  let pack;
  try {
    pack = await checkWordingPackInput(wording);
  } catch (e) {
    if (e instanceof WordingPackError)
      throw new PresentationBuildError(e.message);
    throw e;
  }
  // On a contract report the pack names the layout (module spec section 3).
  // A pack that does not fit is checked against the layout it names, so the
  // reasons it is refused for are the ones its author can act on.
  const grouping = declaredGrouping(pack) ?? fallback;
  const problems = wordingProblems(pack, DEFAULT_PACKS[grouping]);
  if (problems.length > 0)
    throw new PresentationBuildError(
      `wording pack does not fit ${module}: ${problems.join("; ")}`,
    );
}

/** The offline file's settings: everything but the code. */
interface OfflineSettings {
  readonly bundle: unknown;
  readonly audience: string;
  readonly depth: PresentationDepth | undefined;
  readonly title: string | undefined;
  readonly themeCss: string | undefined;
  readonly wording: WordingPackInput | undefined;
  readonly contract?: ContractInput | undefined;
  readonly charts?: readonly unknown[] | undefined;
  /** The checked host members (hostRenderOptions), merged into the page's options. */
  readonly host?: Readonly<Record<string, unknown>> | undefined;
  readonly notices?: PageNotices | undefined;
}

// The options a page's bootstrap, an embedded snippet's bootstrap and
// mount pass to renderEvidenceGraph: the audience, the format, and the
// depth, wording pack, contract and charts when set. The host's registry is
// mount's own.
function renderOptions(
  settings: Pick<
    OfflineSettings,
    "audience" | "depth" | "wording" | "contract" | "charts" | "host"
  >,
  format: "html" | "embedded",
): {
  audience: string;
  format: "html" | "embedded";
  depth?: PresentationDepth;
  wording?: WordingPackInput;
  contract?: ContractInput;
  charts?: readonly unknown[];
  [host: string]: unknown;
} {
  return {
    ...settings.host,
    audience: settings.audience,
    format,
    ...(settings.charts === undefined || settings.charts.length === 0
      ? {}
      : { charts: settings.charts }),
    ...(settings.depth === undefined ? {} : { depth: settings.depth }),
    ...(settings.wording === undefined
      ? {}
      : {
          wording: {
            pack: settings.wording.pack,
            sha256: settings.wording.sha256,
          },
        }),
    ...(settings.contract === undefined
      ? {}
      : {
          contract: {
            text: settings.contract.text,
            sha256: settings.contract.sha256,
          },
        }),
  };
}

// The one offline packager: the direct path and the fragment hand-back both
// end here, so equal settings give equal bytes. The default settings
// (audience "*", nothing else) give exactly emitEvidenceGraphHtml's page.
async function packageOffline(
  settings: OfflineSettings,
  runtime: CoreRuntimeScript,
  modules: readonly EmitterModule[],
): Promise<string> {
  const entries =
    settings.wording === undefined
      ? undefined
      : await checkWordingPack(settings.wording);
  // The hand-back reaches here with a fragment's contract unchecked: refuse
  // it as the direct path does (and as Go's OfflineHTMLFromFragment does).
  if (settings.contract !== undefined) await checkContract(settings.contract);
  const title =
    settings.title !== undefined && settings.title !== ""
      ? settings.title
      : entries?.[WORDING_TITLE_KEY];
  const isDefault =
    settings.audience === "*" &&
    settings.depth === undefined &&
    settings.wording === undefined &&
    settings.contract === undefined &&
    (settings.charts === undefined || settings.charts.length === 0) &&
    (settings.host === undefined || Object.keys(settings.host).length === 0);
  const bootstrap = isDefault
    ? DEFAULT_EVIDENCE_GRAPH_BOOTSTRAP
    : `renderEvidenceGraph(window.__BUNDLE__, document.getElementById("app"), undefined, ${escapeJsonForHtmlScript(new TextDecoder().decode(jcs(renderOptions(settings, "html"))))});`;
  return emitEvidenceGraphHtml(settings.bundle, runtime.code, {
    ...(title === undefined ? {} : { title }),
    ...(settings.themeCss === undefined ? {} : { themeCss: settings.themeCss }),
    ...(runtime.sha256 === undefined
      ? {}
      : { coreRuntimeSha256: runtime.sha256 }),
    modules,
    bootstrap,
    ...(settings.notices === undefined ? {} : { notices: settings.notices }),
  });
}

function requireRuntime(
  runtime: CoreRuntimeScript | undefined,
  format: PackagingTarget,
): CoreRuntimeScript {
  if (runtime === undefined)
    throw new PackagingUnavailableError({
      code: "runtime-missing",
      message: `format ${format} needs the core runtime`,
    });
  return runtime;
}

/** Everything every packaging shares: scoped, verified and resolved once. */
interface Prepared {
  readonly common: BuiltCommon;
  readonly context: VerifiedBundleContext;
  readonly registry: PresentationResolver;
}

// Check the settings, then scope and verify the scoped bundle: once for
// every packaging.
async function scopeAndVerify(
  input: VerifiedBundleContext | unknown,
  options: Omit<BuildPresentationOptions, "format">,
): Promise<VerifiedBundleContext> {
  const { audience } = options;
  if (typeof audience !== "string" || audience === "")
    throw new PresentationBuildError("audience is required");
  if (
    options.depth !== undefined &&
    !PRESENTATION_DEPTHS.includes(options.depth)
  )
    throw new PresentationBuildError("depth is not L0, L1 or L2");
  if (options.wording !== undefined) await checkWordingPack(options.wording);
  if (options.contract !== undefined) await checkContract(options.contract);

  const given = isVerifiedBundleContext(input)
    ? input
    : await buildVerifiedBundleContext(input);
  if (options.disclose === undefined) return given;
  if (!bundleVerified(given.verification))
    throw new PresentationBuildError(
      "refusing to scope a bundle that did not verify: removing a disclosure could hide the failure",
    );
  return buildVerifiedBundleContext(
    scopeDisclosures(given.bundle, options.disclose),
    given.countersigners === undefined
      ? {}
      : { countersigners: given.countersigners },
  );
}

/**
 * The page's runtime declaration (contract section 3.2): the registry's,
 * when the builder resolves with a PresentationRegistry (the default one is
 * the reference runtime, which the core runtime script also is); otherwise
 * the reference runtime's.
 */
function pageRuntime(registry: PresentationResolver): PresentationRuntime {
  return registry instanceof PresentationRegistry
    ? registry.runtime
    : REFERENCE_PRESENTATION_RUNTIME;
}

// Contract section 3.2: a builder asked to put into a page a module the
// page's runtime would refuse writes no page and names both sides. Two ways
// to ask: inline a module-slot script whose manifest the runtime refuses,
// or request by id a module the registry holds as refused (or that matched
// this resolution and was refused).
function refuseRefusedModules(
  options: Omit<BuildPresentationOptions, "format">,
  registry: PresentationResolver,
  resolution: PresentationResolution,
): void {
  const runtime = pageRuntime(registry);
  for (const script of options.modules ?? []) {
    const manifest = script.manifest;
    if (manifest === undefined) continue;
    const problems = manifestProblems(manifest);
    if (problems.length > 0)
      throw new PresentationBuildError(
        `module manifest ${JSON.stringify(manifest.id)} is malformed: ${problems.join("; ")}`,
      );
    if (
      manifest.executable?.carrier !== "module-slot" ||
      manifest.executable.script_sha256 !== script.sha256
    )
      throw new PresentationBuildError(
        `module manifest ${manifest.id} does not pin this module-slot script (sha256 ${script.sha256})`,
      );
    checkStylePins(script);
    const reason = presentationRefusalReason(manifest, runtime);
    if (reason !== undefined)
      throw new PresentationModuleRefusedError(manifest, reason, runtime);
  }
  if (options.presentation === "auto") return;
  const refused = [
    ...(resolution.kind === "refusal" ? [] : resolution.refused),
    ...(registry instanceof PresentationRegistry ? registry.refused() : []),
  ].find((refusal) => refusal.id === options.presentation);
  if (refused !== undefined)
    throw new PresentationModuleRefusedError(refused, refused.reason, runtime);
}

// Resolve for one contract format. The static page is the html page
// rendered at build time, so it is resolved, and rendered, as html.
async function resolveFor(
  context: VerifiedBundleContext,
  options: Omit<BuildPresentationOptions, "format">,
  format: PresentationFormat,
): Promise<Prepared> {
  const { audience } = options;
  const registry = options.registry ?? createPresentationRegistry();
  let resolution: PresentationResolution;
  try {
    resolution = await registry.resolve(context, audience, format);
  } catch (err) {
    if (err instanceof PresentationAmbiguityError)
      throw new PresentationBuildError(
        `presentation is ambiguous for this bundle: ${err.ids.join(", ")}`,
      );
    throw err;
  }
  refuseRefusedModules(options, registry, resolution);
  const module =
    resolution.kind === "module" ? resolution.module.manifest.id : null;
  if (options.presentation !== "auto" && options.presentation !== module)
    throw new PresentationBuildError(
      `presentation ${options.presentation} was requested but the registry selected ${module ?? resolution.kind} for audience ${audience} and format ${format}`,
    );
  if (options.wording !== undefined)
    await checkWordingFits(options.wording, module);
  await checkCharts(context, options.charts);
  return {
    common: {
      audience,
      module,
      resolution: resolution.kind,
      bundle: context.bundle,
    },
    context,
    registry,
  };
}

/**
 * Refuse a build whose chart specs do not match the bundle's dataset
 * (chart-spec.ts), naming each spec that fails and why. The page runtime
 * checks them again before it draws.
 */
async function checkCharts(
  context: VerifiedBundleContext,
  charts: readonly unknown[] | undefined,
): Promise<void> {
  if (charts === undefined || charts.length === 0) return;
  if (!Array.isArray(charts))
    throw new PresentationBuildError("charts is not a list of chart specs");
  const failed = (await checkChartsAgainst(context, charts)).flatMap((c) =>
    c.refusal === undefined
      ? []
      : [`chart ${c.index + 1}: ${c.refusal.message}`],
  );
  if (failed.length > 0)
    throw new PresentationBuildError(
      `chart specs do not match the report's data, so no page is written: ${failed.join("; ")}`,
    );
}

const contractFormat = (target: PackagingTarget): PresentationFormat =>
  target === "static" ? "html" : target;

/**
 * Build one presentation of a bundle for one audience in one packaging.
 * `input` is a verified context or a bundle (verified here).
 *
 * Steps, in order: scope the bundle for the audience (only when `disclose`
 * is given, and never for a bundle that did not verify, since removing a
 * disclosure could hide the failure); verify the scoped bundle; resolve the
 * module through the registry (an ambiguity is an error; an explicit
 * `presentation` that the registry does not select is an error, and so is
 * a wording pack that does not fit the selected report, with every
 * problem named); package.
 *
 * A packaging that is unavailable throws: {@link FragmentTooLargeError} for
 * a fragment over its budget, {@link PackagingUnavailableError} otherwise.
 * Ask {@link availablePackagings} first to learn which are available.
 */
export async function buildPresentation(
  input: VerifiedBundleContext | unknown,
  options: BuildPresentationOptions,
): Promise<BuiltPresentation> {
  const { format } = options;
  if (!PACKAGING_TARGETS.includes(format))
    throw new PresentationBuildError(
      `format ${JSON.stringify(format)} is not html, fragment, embedded or static`,
    );
  const context = await scopeAndVerify(input, options);
  const prepared = await resolveFor(context, options, contractFormat(format));
  return packageAs(prepared, format, options);
}

/**
 * Report, for one (bundle, audience) and these settings, which packaging
 * targets are available and why each other one is not, without returning
 * any packaging: an unusable link is never handed out. Errors of the
 * request itself (no audience, a bad wording pack, an ambiguous registry,
 * scoping a bundle that did not verify) are thrown as buildPresentation
 * throws them, since no packaging of it exists.
 *
 * Available here means buildPresentation succeeds for that target with the
 * same settings: every target is packaged and the result discarded.
 */
export async function availablePackagings(
  input: VerifiedBundleContext | unknown,
  options: Omit<BuildPresentationOptions, "format">,
): Promise<readonly PackagingAvailability[]> {
  const context = await scopeAndVerify(input, options);
  const out: PackagingAvailability[] = [];
  for (const target of PACKAGING_TARGETS) {
    const prepared = await resolveFor(context, options, contractFormat(target));
    try {
      await packageAs(prepared, target, options);
      out.push({ target, available: true });
    } catch (err) {
      if (err instanceof FragmentTooLargeError)
        out.push({
          target,
          available: false,
          reason: {
            code: "fragment-too-large",
            subject: err.subject,
            length: err.length,
            limit: err.maxLength,
            message: err.message,
          },
        });
      else if (err instanceof PackagingUnavailableError)
        out.push({ target, available: false, reason: err.reason });
      else throw err;
    }
  }
  return out;
}

const refuseBuild = (message: string): never => {
  throw new PresentationBuildError(message);
};

/** The checked host members an html or embedded page's options carry (#846). */
function hostOptionsOf(
  options: Omit<BuildPresentationOptions, "format">,
): Record<string, unknown> {
  return hostRenderOptions(options, refuseBuild);
}

/** The notices an html page carries, checked (the same checks as Go's). */
function noticesOf(
  options: Omit<BuildPresentationOptions, "format">,
): PageNotices | undefined {
  checkPageNotices(options.notices, refuseBuild);
  return options.notices;
}

/** A fragment and a static page carry none of the host members; one given makes the packaging unavailable. */
function refuseHostOptions(
  options: Omit<BuildPresentationOptions, "format">,
  format: "fragment" | "static",
): void {
  const given = [
    ...givenHostOptions(options),
    ...(options.notices === undefined ? [] : ["notices"]),
  ];
  if (given.length > 0)
    throw new PackagingUnavailableError({
      code: "host-options-not-carried",
      message: `a ${format} carries none of ${given.join(", ")}; build the ${given.includes("notices") ? "html" : "html or embedded"} packaging to carry them`,
    });
}

async function packageAs(
  prepared: Prepared,
  format: PackagingTarget,
  options: Omit<BuildPresentationOptions, "format">,
): Promise<BuiltPresentation> {
  const { common, registry } = prepared;
  const { audience, bundle } = common;
  const modules = emitterModules(options.modules ?? []);

  if (format === "html") {
    const html = await packageOffline(
      {
        bundle,
        audience,
        depth: options.depth,
        title: options.title,
        themeCss: options.themeCss,
        wording: options.wording,
        contract: options.contract,
        charts: options.charts,
        host: hostOptionsOf(options),
        notices: noticesOf(options),
      },
      requireRuntime(options.runtime, format),
      modules,
    );
    return { ...common, format, html };
  }

  if (format === "fragment") {
    refuseHostOptions(options, format);
    if (options.charts !== undefined && options.charts.length > 0)
      throw new PackagingUnavailableError({
        code: "fragment-has-charts",
        message:
          "a fragment carries no chart specs; build the html or static packaging to share the charts",
      });
    const runtime = requireRuntime(options.runtime, format);
    const runtimePin = await sha256Hex(new TextEncoder().encode(runtime.code));
    if (runtime.sha256 !== undefined && runtime.sha256 !== runtimePin)
      throw new PresentationBuildError(
        "browser IIFE does not match its SHA-256 pin",
      );
    const payload: PresentationFragment = {
      fragment_version: PRESENTATION_FRAGMENT_VERSION,
      audience,
      presentation: common.module ?? "auto",
      ...(options.depth === undefined ? {} : { depth: options.depth }),
      ...(options.title === undefined ? {} : { title: options.title }),
      ...(options.themeCss === undefined
        ? {}
        : { theme_css: options.themeCss }),
      ...(options.wording === undefined
        ? {}
        : {
            wording: {
              pack: options.wording.pack,
              sha256: options.wording.sha256,
            },
          }),
      ...(options.contract === undefined
        ? {}
        : {
            contract: {
              text: options.contract.text,
              sha256: options.contract.sha256,
            },
          }),
      core_runtime_sha256: runtimePin,
      module_sha256: modules.map((m) => m.sha256),
      bundle,
    };
    const encoded = encodePresentationFragment(payload, {
      maxLength: options.maxFragmentLength ?? FRAGMENT_TOKEN_DEFAULT_BUDGET,
      ...(options.viewerUrl === undefined
        ? {}
        : { viewerUrl: options.viewerUrl }),
    });
    return {
      ...common,
      format,
      fragment: encoded.fragment,
      ...(encoded.url === undefined ? {} : { url: encoded.url }),
      payload,
    };
  }

  if (format === "static") {
    refuseHostOptions(options, format);
    const page = await packageStatic(prepared, options);
    return { ...common, format, ...page };
  }

  if (options.notices !== undefined)
    throw new PackagingUnavailableError({
      code: "host-options-not-carried",
      message:
        "an embedded snippet carries no notices; build the html page to carry them",
    });
  const embedded = renderOptions(
    {
      audience,
      depth: options.depth,
      wording: options.wording,
      contract: options.contract,
      charts: options.charts,
      host: hostOptionsOf(options),
    },
    "embedded",
  );
  // With the core runtime, also the snippet a host page inlines: the same
  // renderEvidenceGraph call as mount, written out (section 2.3).
  const snippet =
    options.runtime === undefined
      ? {}
      : emitEmbeddedHtml(bundle, options.runtime.code, {
          ...(options.runtime.sha256 === undefined
            ? {}
            : { coreRuntimeSha256: options.runtime.sha256 }),
          modules,
          renderOptions: new TextDecoder().decode(jcs(embedded)),
        });
  return {
    ...common,
    format,
    ...snippet,
    mount: (element: HTMLElement) =>
      mountPresentation(element, { bundle, ...embedded, registry }),
  };
}

const escapeText = (value: string): string =>
  value
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&#34;");

/**
 * The static page: render the scoped bundle at build time exactly as the
 * offline file renders it in the reader's browser (same bundle, audience,
 * html format, depth, wording and registry), then write the markup with no
 * script. The page states that it is not self-verifying and gives the
 * verification result the builder computed.
 */
async function packageStatic(
  prepared: Prepared,
  options: Omit<BuildPresentationOptions, "format">,
): Promise<{
  html: string;
  verification: StaticVerification;
  bytes: number;
  limit: number;
}> {
  const limit = options.maxStaticBytes ?? STATIC_PAGE_DEFAULT_BUDGET;
  if (!Number.isSafeInteger(limit) || limit <= 0)
    throw new PresentationBuildError(
      `maxStaticBytes must be a positive integer, not ${String(limit)}`,
    );
  if (typeof document === "undefined")
    throw new PackagingUnavailableError({
      code: "no-document",
      message:
        "format static renders at build time and needs a DOM document (in node, a jsdom document as globalThis.document)",
    });
  const { common, context, registry } = prepared;
  const root = document.createElement("div");
  // From the bundle, as the offline file does: the page there verifies the
  // bundle it carries and names no countersigner, so this does the same.
  // The root is in the document while it renders, as the page's #app it
  // becomes, so the core's frame check sees the styles a module adds as
  // they apply in the reader's browser: a module stylesheet that hides or
  // restyles the banner is discarded, not packaged.
  root.id = "app";
  (document.body ?? document.documentElement).append(root);
  try {
    await renderEvidenceGraph(common.bundle, root, undefined, {
      audience: common.audience,
      format: "html",
      ...(options.depth === undefined ? {} : { depth: options.depth }),
      ...(options.wording === undefined ? {} : { wording: options.wording }),
      ...(options.contract === undefined ? {} : { contract: options.contract }),
      ...(options.charts === undefined ? {} : { charts: options.charts }),
      // HTML module resolution as above, drawn for a page that runs no
      // script: a report's views are native toggles (capsule-viewer#801).
      noScript: true,
      registry,
    });
  } finally {
    root.remove();
  }
  // The page runs no script, so every toggle's body is built now, with the
  // same builders the toggle runs where script runs, and every toggle stays
  // open or closed as the depth left it: a toggle the reader opens shows
  // what the offline file shows (capsule-viewer#67). Each conversation is
  // kept once, in the core's records section, and every card's conversation
  // becomes a link to it.
  fillForNoScript(root);
  const unbuilt = [
    ...root.querySelectorAll<HTMLElement>(
      '[data-body="pending"], [data-panel="pending"]',
    ),
  ].map((body) =>
    body.dataset.viewPanel !== undefined
      ? `view ${body.dataset.viewPanel}`
      : body.dataset.choicePane !== undefined
        ? `choice ${body.dataset.choicePane}`
        : body.localName === "details"
          ? (body.querySelector(":scope > summary")?.textContent ?? "").trim()
          : `<${body.localName}${body.className === "" ? "" : ` class="${body.className}"`}>`,
  );
  if (unbuilt.length > 0)
    throw new PackagingUnavailableError({
      code: "static-body-unbuilt",
      unbuilt,
      message: `${unbuilt.length} toggle ${unbuilt.length === 1 ? "body" : "bodies"} could not be built for a page that runs no script (${unbuilt.map((u) => JSON.stringify(u)).join(", ")}), so the static page is not written`,
    });
  // The banner state the page must show (presentation contract section
  // 6.2), from the same verification and, like the page, no countersigner.
  const stamps = await classifyCountersignatures(
    context.countersignatures.map((entry) => entry.value),
    context.verification.bundleDigest,
    context.countersignatures.length === 0
      ? []
      : await bundleProducerKeys(context.bundle),
    undefined,
  );
  const shown = [...root.querySelectorAll("[data-verify]")].map((e) =>
    e.getAttribute("data-verify"),
  );
  // The page above verified the bundle alone, with no witness directory, so
  // the state it must show is AAC's for that context, not the caller's (a
  // directory the caller passed makes a witnessed log `verified` only there).
  const alone = await buildVerifiedBundleContext(common.bundle);
  const banner = withOtherSide(
    verificationBanner(alone, stamps),
    await otherSideSignatures(alone, undefined),
  );
  const checked = banner.state;
  // AAC 0.18.0: a bundle whose own checks all passed but that no witness
  // covers is `incomplete` with the verdict `valid` (#1320).
  const unwitnessed = checked === "incomplete" && banner.verdict === "valid";
  // The page says `incomplete` over a bundle whose checks all passed only when
  // its receipt module refused the file (#1135, #1214). No result is stated
  // then: the words for `incomplete` would say a check of the bundle was not
  // run.
  const refusedReceipt =
    (checked === "verified" || unwitnessed) &&
    shown[0] === "incomplete" &&
    root.querySelector("[data-cannot-check]") !== null;
  const verification: StaticVerification = refusedReceipt
    ? "incomplete"
    : checked;
  if (shown.length !== 1 || shown[0] !== verification)
    throw new Error(
      "the rendered verification state differs from the builder's",
    );
  // No script runs on a static page, so the first screen's receipt offers no
  // Copy button: its values are there to select (#3307).
  for (const button of root.querySelectorAll(".cv-first-receipt button"))
    button.remove();
  const all = [...root.querySelectorAll("*")];
  if (
    all.some(
      (e) =>
        e.localName === "script" ||
        [...e.attributes].some((a) => a.name.toLowerCase().startsWith("on")),
    )
  )
    throw new PackagingUnavailableError({
      code: "static-carries-script",
      message:
        "the rendered page carries a script element or an event-handler attribute, so it cannot be packaged as static",
    });
  const appStyles = all
    .filter((e) => e.localName === "style")
    .map((e) => e.textContent ?? "");
  const appStyleAttributes = all
    .map((e) => e.getAttribute("style"))
    .filter((v): v is string => v !== null);

  const entries =
    options.wording === undefined
      ? undefined
      : await checkWordingPack(options.wording);
  const title =
    options.title !== undefined && options.title !== ""
      ? options.title
      : entries?.[WORDING_TITLE_KEY];
  const noticeHtml =
    `<aside class="aac-static-notice" data-static-notice="not-self-verifying" data-built-verification="${verification}">` +
    `<p><strong>${escapeText(STATIC_NOT_SELF_VERIFYING)}</strong></p>` +
    `<p>${escapeText(STATIC_BUILD_TIME_STATEMENT)}</p>` +
    (refusedReceipt
      ? ""
      : `<p>Verification result when this page was built: <strong>${escapeText(unwitnessed ? `incomplete (${banner.line})` : STATIC_VERIFICATION_WORDS[verification])}</strong>.</p>`) +
    `</aside>`;
  const html = emitStaticEvidenceGraphHtml(
    {
      appHtml: root.innerHTML,
      appClass: root.className,
      appStyles,
      appStyleAttributes,
      noticeHtml,
    },
    {
      ...(title === undefined ? {} : { title }),
      ...(options.themeCss === undefined ? {} : { themeCss: options.themeCss }),
    },
  );
  const bytes = new TextEncoder().encode(html).length;
  if (bytes > limit)
    throw new PackagingUnavailableError({
      code: "static-too-large",
      bytes,
      limit,
      message: `the static page, with every toggle's body built, is ${bytes} bytes, over the ${limit}-byte budget; share the offline file instead, or raise maxStaticBytes`,
    });
  return { html, verification, bytes, limit };
}

/**
 * The hand-back: rebuild the exact offline .html a fragment was made from.
 * The fragment carries pins, not code; the runtime and modules given here
 * must match them, or this refuses rather than build a different file.
 * A module given with its manifest has its stylesheet pins checked against
 * it, as {@link buildPresentation} checks them.
 * It never scopes: the fragment's bundle was scoped before encoding.
 */
export async function offlineHtmlFromFragment(
  token: string,
  runtime: CoreRuntimeScript,
  modules: readonly PresentationModuleScript[] = [],
  maxLength?: number,
): Promise<string> {
  const payload = decodePresentationFragment(token, maxLength);
  modules.forEach(checkStylePins);
  const runtimePin = await sha256Hex(new TextEncoder().encode(runtime.code));
  if (runtimePin !== payload.core_runtime_sha256)
    throw new PresentationBuildError(
      "this runtime is not the one the fragment was built with",
    );
  const pins = modules.map((m) => m.sha256);
  if (
    pins.length !== payload.module_sha256.length ||
    pins.some((pin, i) => pin !== payload.module_sha256[i])
  )
    throw new PresentationBuildError(
      "these modules are not the ones the fragment was built with",
    );
  return packageOffline(
    {
      bundle: payload.bundle,
      audience: payload.audience,
      depth: payload.depth,
      title: payload.title,
      themeCss: payload.theme_css,
      wording: payload.wording,
      contract: payload.contract,
    },
    { code: runtime.code, sha256: runtimePin },
    emitterModules(modules),
  );
}

const FRAGMENT_VIEWER_MARKER = {
  aac_fragment_viewer: PRESENTATION_FRAGMENT_VERSION,
};
/** The fragment viewer's bootstrap. */
export const FRAGMENT_VIEWER_BOOTSTRAP =
  'EvidenceGraph.mountPresentationFragment(location.hash, document.getElementById("app"));';

/**
 * A serverless fragment viewer: an offline page, with the same shell and
 * CSP, whose data is the URL fragment it is opened with. Open it as
 * `viewer.html#<token>`; nothing is fetched. It applies no theme CSS from
 * the fragment (its CSP admits only the styles hashed into it); the theme
 * comes back in the offline file {@link offlineHtmlFromFragment} rebuilds.
 */
export function buildFragmentViewerHtml(
  runtime: CoreRuntimeScript,
  modules: readonly EmitterModule[] = [],
): string {
  return emitEvidenceGraphHtml(FRAGMENT_VIEWER_MARKER, runtime.code, {
    ...(runtime.sha256 === undefined
      ? {}
      : { coreRuntimeSha256: runtime.sha256 }),
    modules,
    bootstrap: FRAGMENT_VIEWER_BOOTSTRAP,
  });
}
