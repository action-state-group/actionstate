// SPDX-License-Identifier: Apache-2.0
/**
 * The structure, word and data checks of capsule-viewer#556 (V2, V5, V6, V7,
 * V9, V10, V11, V12), as pure functions over a `PageSnapshot` read from a
 * complete emitted page (every layer, the runtime run, helpers/one-viewer-pages.ts).
 * L0-only golden HTML cannot show V2 (rows the runtime opens) or V11
 * (verification offline), so these never read a golden.
 *
 * The redesign's markup is emitted by the template PRs; the checks read this
 * contract, wording-free, so a template that follows it is checked and one
 * that does not is reported:
 *
 *   [data-section="trust"]        the "How you can trust this ..." section;
 *                                 everything before it in document order is
 *                                 "above the trust section" (V5). Until a
 *                                 template emits it, the first heading whose
 *                                 text starts "How you can trust this" is it.
 *   [data-row]                    a row; a `details` inside one is its level (V2).
 *   [data-badge=<id>][data-state] a badge and its state;
 *   [data-trust-row=<id>][data-state][data-by]
 *                                 the trust row it names (V6), and who ran the
 *                                 check: "page", or the verifier's name (V12).
 *                                 Both come from one checks list.
 *   [data-trust-fact=<id>]        a fact line of the trust section, an absence
 *                                 that is not a check (#1027); a badge in state
 *                                 "fact" names it instead of a row, and both say
 *                                 the same words, each in its
 *                                 [data-fact-words] node (V6, #1034).
 *   [data-headline][data-outcome] the verdict headline and its outcome (V7).
 *   [data-headline-count]         the headline count, a number (V9); each row
 *                                 counted is a `[data-row]`, and a sample or
 *                                 operator-made row is `[data-sample]` and
 *                                 says "not counted".
 *
 * A violation is an id string; an empty list passes. A check whose selector
 * matches nothing on a page reports nothing for it, and `applies` says so,
 * so the test can tell "passed" from "had nothing to check".
 */

export type State = "passed" | "reported" | "not-checked" | "none" | "failed";

export interface PageSnapshot {
  /** The file as written (the embedded bundle included), for V10. */
  readonly fileBytes: string;
  /**
   * Every `details`: how many `details` enclose it (itself included), and,
   * when it sits in a row, how many of those are inside the row (the row
   * itself, if it is a `details`, included).
   */
  readonly details: readonly {
    level: number;
    rowLevel: number | null;
    label: string;
  }[];
  /** Text before the trust section, in document order, scripts and styles left out; null: no trust section. */
  readonly aboveTrust: string | null;
  /** Each badge, and the words its [data-fact-words] node says (a fact badge's), else null. */
  readonly badges: readonly {
    id: string;
    state: string;
    factWords: string | null;
    /** The text of the badge's tip (`[data-tip-for]`), else null. */
    tip: string | null;
  }[];
  /** The trust section's fact lines (`[data-trust-fact]`) and their words. */
  readonly trustFacts: readonly { id: string; words: string | null }[];
  /** The ladder's rung statuses by rung number (a receipt page, #693 step 5). */
  readonly rungs: Readonly<Record<string, string>>;
  readonly trustRows: readonly {
    id: string;
    state: string;
    by: string | null;
  }[];
  readonly headline: { text: string; outcome: string | null } | null;
  /**
   * The lines that say a check holds (`[data-claims]`, on the headline and the closing line): the check ids each says
   * hold, empty when the line claims none. A page with one has said what its lines rest on (V12).
   */
  readonly claims: readonly { where: string; needs: readonly string[] }[];
  /** The headline count, or null when the page has none. */
  readonly headlineCount: number | null;
  /** A headline count element is there but its value is not a whole number. */
  readonly headlineCountInvalid: boolean;
  /** The distinct witnesses the page names (`data-witness-mention`, #607): two or more are each said in full. */
  readonly witnessNames: readonly string[];
  /** The file's text with every HTML entity decoded as a browser reads it, for V10. */
  readonly entityDecoded: string;
  /** `[data-row]` elements not marked sample. */
  readonly countedRows: number;
  readonly sampleRows: readonly { text: string }[];
  /** The page's whole visible text, for the "never" words. */
  readonly text: string;
  /**
   * The closing line (`[data-close]`, the trust section's last words: what
   * the report proves and what it does not) and whether it is the last text
   * on the page; null when the page has none.
   */
  readonly closing: { text: string; last: boolean } | null;
  /** The core's page-run list and capsulectl's list (ul[data-checks]). */
  readonly pageRan: readonly string[];
  readonly verifierRan: readonly { id: string; status: string }[];
  /** A check the builder named as having run it (History, #692): `ul[data-checks=named]`. */
  readonly namedRan: readonly { id: string; status: string; by: string }[];
  /** `src`/`href` values that point off the page. */
  readonly remoteRefs: readonly string[];
  /** Requests the page made (anything but file:, data:, blob:). */
  readonly requests: readonly string[];
}

/** The page-side reader, as a function body for `page.evaluate`. */
export function readSnapshot(
  fileBytes: string,
): Omit<PageSnapshot, "fileBytes" | "requests"> {
  const q = <T extends Element>(s: string): T[] =>
    Array.from(document.querySelectorAll<T>(s));
  const clean = (s: string | null | undefined): string =>
    (s ?? "").replace(/\s+/gu, " ").trim();
  // A fact's words, as its own node says them (a badge's or a fact line's), else null.
  const factWords = (e: Element): string | null => {
    const n = e.querySelector("[data-fact-words]");
    return n === null ? null : clean(n.textContent);
  };
  const trustStart = ((): Element | null => {
    const marked = document.querySelector('[data-section="trust"]');
    if (marked !== null) return marked;
    return (
      q("h1, h2, h3, h4, h5, h6, summary, legend").find((e) =>
        /^how you can trust this\b/iu.test(clean(e.textContent)),
      ) ?? null
    );
  })();
  const textBefore = (stop: Element): string => {
    const out: string[] = [];
    const walker = document.createTreeWalker(
      document.body,
      NodeFilter.SHOW_TEXT,
    );
    for (let n = walker.nextNode(); n !== null; n = walker.nextNode()) {
      const el = n.parentElement;
      if (el === null || el.closest("script, style, template") !== null)
        continue;
      // A command a row's closed gloss gives (data-command, #691; the History card gloss, #743) is that row's own: it
      // names the tool where the reader runs it, not a tool named above the checks (#549).
      if (el.closest("[data-command]") !== null) continue;
      // The banner's ruled sentence, where `markRuledSentence` found it exactly (actionstate#4117).
      if (el.closest("[data-ruled-sentence]") !== null) continue;
      // The first screen's evidence fold (closed on the page; a snapshot opens every toggle) and its printed copy give the Result's digest and the check
      // command where the reader runs it (actionstate#3307), as a row's closed gloss does. These two only: the
      // same value anywhere else, in any other fold too, still counts.
      if (
        el.closest(
          'details.cv-first-fold[data-first-fold="evidence"], div.cv-first-receipt.cv-first-print',
        ) !== null
      )
        continue;
      // Stop at the first text node at or after the section's start.
      if (
        stop.contains(n) ||
        (stop.compareDocumentPosition(n) & Node.DOCUMENT_POSITION_FOLLOWING) !==
          0
      )
        break;
      out.push(n.textContent ?? "");
    }
    return clean(out.join(" "));
  };
  const visible = ((): string => {
    const out: string[] = [];
    const walker = document.createTreeWalker(
      document.body,
      NodeFilter.SHOW_TEXT,
    );
    for (let n = walker.nextNode(); n !== null; n = walker.nextNode()) {
      const el = n.parentElement;
      if (el !== null && el.closest("script, style, template") === null)
        out.push(n.textContent ?? "");
    }
    return clean(out.join(" "));
  })();
  const closing = ((): { text: string; last: boolean } | null => {
    const node = document.querySelector("[data-close]");
    if (node === null) return null;
    const texts: Text[] = [];
    const walker = document.createTreeWalker(
      document.body,
      NodeFilter.SHOW_TEXT,
    );
    for (let n = walker.nextNode(); n !== null; n = walker.nextNode()) {
      const el = n.parentElement;
      if (
        el !== null &&
        el.closest("script, style, template") === null &&
        clean(n.textContent) !== ""
      )
        texts.push(n as Text);
    }
    const lastText = texts[texts.length - 1];
    return {
      text: clean(node.textContent),
      last: lastText !== undefined && node.contains(lastText),
    };
  })();
  const names = (which: string): string[] =>
    q<HTMLElement>(`ul[data-checks="${which}"] > li`).map(
      (li) => li.dataset.check ?? "",
    );
  const head = document.querySelector<HTMLElement>("[data-headline]");
  const count = document.querySelector<HTMLElement>("[data-headline-count]");
  // The attribute carries the number; an empty attribute leaves the text.
  const countText = clean(
    count?.dataset.headlineCount !== undefined &&
      count.dataset.headlineCount !== ""
      ? count.dataset.headlineCount
      : count?.textContent,
  );
  // A browser's own entity decoder: a textarea's RCDATA content.
  const entityDecoded = ((): string => {
    const t = document.createElement("textarea");
    t.innerHTML = fileBytes.replace(/<\/textarea/giu, "&lt;/textarea");
    return t.value;
  })();
  const remote = (raw: string): boolean => {
    const u = raw.trim();
    if (/^\/\//u.test(u)) return true;
    try {
      return /^(?:https?|wss?|ftp):$/u.test(new URL(u, location.href).protocol);
    } catch {
      return false;
    }
  };
  return {
    details: q<HTMLDetailsElement>("details").map((d) => {
      let level = 1;
      for (
        let p = d.parentElement?.closest("details") ?? null;
        p !== null;
        p = p.parentElement?.closest("details") ?? null
      )
        // A first screen's fold holds the page, it is not a level of it
        // (actionstate#3307), as nestingProblems has it.
        if (!p.hasAttribute("data-first-fold")) level++;
      // Against every row that holds it (rows may nest): the deepest count wins.
      let rowLevel: number | null = null;
      for (
        let row = d.closest("[data-row]");
        row !== null;
        row = row.parentElement?.closest("[data-row]") ?? null
      ) {
        let n = 0;
        for (
          let p: Element | null = d;
          p !== null && row.contains(p);
          p = p.parentElement?.closest("details") ?? null
        )
          n++;
        rowLevel = Math.max(rowLevel ?? 0, n);
      }
      return {
        level,
        rowLevel,
        label: clean(d.querySelector("summary")?.textContent).slice(0, 60),
      };
    }),
    aboveTrust: trustStart === null ? null : textBefore(trustStart),
    badges: q<HTMLElement>("[data-badge]").map((e) => ({
      id: e.dataset.badge ?? "",
      state: e.dataset.state ?? "",
      factWords: factWords(e),
      // The badge's own tip, by its button's aria-controls: two receipts on one page share badge names.
      tip: (() => {
        const id = e
          .querySelector("[aria-controls]")
          ?.getAttribute("aria-controls");
        return id === null || id === undefined
          ? null
          : (document.getElementById(id)?.textContent ?? null);
      })(),
    })),
    // Only the trust section's fact lines count: the same words elsewhere on the page are not its fact line.
    trustFacts: q<HTMLElement>('[data-section="trust"] [data-trust-fact]').map(
      (e) => ({
        id: e.dataset.trustFact ?? "",
        words: factWords(e),
      }),
    ),
    trustRows: q<HTMLElement>("[data-trust-row]").map((e) => ({
      id: e.dataset.trustRow ?? "",
      state: e.dataset.state ?? "",
      by: e.dataset.by ?? null,
    })),
    claims: q<HTMLElement>("[data-claims]").map((e) => ({
      where: e.hasAttribute("data-headline") ? "headline" : "closing",
      needs: (e.dataset.claims ?? "").split(/\s+/u).filter((x) => x !== ""),
    })),
    headline:
      head === null
        ? null
        : {
            text: clean(head.textContent),
            outcome: head.dataset.outcome ?? null,
          },
    headlineCount: /^\d+$/u.test(countText) ? Number(countText) : null,
    headlineCountInvalid: count !== null && !/^\d+$/u.test(countText),
    witnessNames: [
      ...new Set(
        q("[data-witness-mention]").map(
          (e) => (e as HTMLElement).dataset.witnessName ?? "",
        ),
      ),
    ],
    entityDecoded,
    countedRows: q("[data-row]:not([data-sample])").length,
    sampleRows: q("[data-row][data-sample]").map((e) => ({
      text: clean(e.textContent),
    })),
    text: visible,
    closing,
    // The core's list, and a row that declares the page ran it itself (the words sealed: the page opens every shown value).
    pageRan: [
      ...names("page"),
      ...q<HTMLElement>("[data-trust-row][data-page-ran]").map(
        (e) => e.dataset.trustRow ?? "",
      ),
    ],
    verifierRan: [
      ...q<HTMLElement>('ul[data-checks="capsulectl"] > li').map((li) => ({
        id: (li.dataset.check ?? "").replace(/^capsulectl-/u, ""),
        status: li.dataset.checkStatus ?? "",
      })),
      // capsulectl's one time-stamp line, said on the ladder's rung 7 (#693 step 5).
      ...q<HTMLElement>("[data-witness-line]").map((e) => ({
        id: "witnesses",
        status: e.dataset.witnessLine ?? "",
      })),
    ],
    // The ladder's rungs, each by its number with every status its records have (#693 step 5: a receipt page lists
    // no "Checked on this page", so the rung a trust row stands on says whether the check held).
    rungs: Object.fromEntries(
      q<HTMLElement>("[data-page-ladder] li[data-rung]").map((tr) => [
        tr.dataset.rung ?? "",
        tr.dataset.rungStatus ?? "",
      ]),
    ),
    namedRan: q<HTMLElement>('ul[data-checks="named"] > li').map((li) => ({
      id: li.dataset.check ?? "",
      status: li.dataset.checkStatus ?? "",
      by: li.dataset.by ?? "",
    })),
    remoteRefs: q<HTMLElement>("[src], [href], [action], [poster]")
      .flatMap((e) =>
        ["src", "href", "action", "poster"].map((a) => e.getAttribute(a)),
      )
      .filter((u): u is string => u !== null && remote(u)),
  };
}

type Check = (s: PageSnapshot) => string[];

/** V2: a row opens one level (its own `details`, nothing nested in it); no `details` is more than 2 deep anywhere. */
export const v2Details: Check = (s) =>
  s.details.flatMap((d) => [
    ...(d.rowLevel !== null && d.rowLevel > 1
      ? [`V2:row details at level ${d.rowLevel} (${d.label})`]
      : []),
    ...(d.level > 2 ? [`V2:details at level ${d.level} (${d.label})`] : []),
  ]);

/** Tool names and record-kind tokens no reader should meet above the trust section. */
const TOOL_NAMES =
  /\b(?:capsulectl|agent-action-capsule|capsule-viewer|evidencebook|aac)\b/iu;
const RECORD_KINDS =
  /\b(?:x-(?:deal|history|exchange|mesh)[a-z0-9-]*(?:\/v\d+)?|deal_step|producer_claim|agent_input|record_type|capsule_id|epistemic_type|bundle_kind)\b/u;

/** The verifier's finding tokens ("producer_signature_unclaimed", "checkpoint_signature_absent"). */
const FINDING_TOKENS =
  /\b(?:producer_signature|checkpoint|per_record|record_digest)_[a-z_]+\b/u;

/** V5: above the trust section, no tool name, 16+ hex run, `#<number>`, record-kind or finding token, or bare ISO time (D1). */
export const v5AboveTrust: Check = (s) => {
  if (s.aboveTrust === null) return [];
  const out: string[] = [];
  const text = s.aboveTrust;
  const tool = TOOL_NAMES.exec(text);
  if (tool !== null)
    out.push(`V5:tool name "${tool[0]}" above the trust section`);
  // A run, not a word: inside an identifier too (sha256_0123...), with at least a letter so a long number is not a hash.
  const hex = /(?=[0-9]*[a-f])[0-9a-f]{16,}/iu.exec(text);
  if (hex !== null)
    out.push(`V5:hex run "${hex[0].slice(0, 20)}" above the trust section`);
  const num = /#\d+/u.exec(text);
  if (num !== null) out.push(`V5:"${num[0]}" above the trust section`);
  const kind = RECORD_KINDS.exec(text);
  if (kind !== null)
    out.push(`V5:record-kind token "${kind[0]}" above the trust section`);
  const finding = FINDING_TOKENS.exec(text);
  if (finding !== null)
    out.push(`V5:finding token "${finding[0]}" above the trust section`);
  // D1: a time prints in the copy's zone, named; never the bundle's bare ISO text.
  const time = /\d{4}-\d{2}-\d{2}T\d{2}:\d{2}/u.exec(text);
  if (time !== null)
    out.push(`V5:bare time "${time[0]}" above the trust section`);
  return out;
};

/** V13: the closing line is the last text on the page (presentation contract 9.1; #593). */
export const v13ClosingLast: Check = (s) =>
  s.closing === null || s.closing.last
    ? []
    : [
        `V13:closing line "${s.closing.text.slice(0, 40)}" is not the last text`,
      ];

/**
 * V6: each badge's state is its trust row's, both read from the one list. A fact badge (#1034) has no row, and says its
 * words, not empty; where the page also draws a fact line of its id (the provider's), both say the same words, and the deal
 * receipt draws none (the strip is the one place, hand run 0.36.0 F1). A witness badge that is plainly not checked has no
 * row either, for the same reason.
 */
export const v6Badges: Check = (s) =>
  s.badges.flatMap((b) => {
    if (b.state === "fact") {
      const facts = s.trustFacts.filter((f) => f.id === b.id);
      if (facts.length > 1)
        return [`V6:badge ${b.id} is a fact with ${facts.length} fact lines`];
      if (s.trustRows.some((r) => r.id === b.id))
        return [`V6:badge ${b.id} is a fact, but its trust row is there too`];
      const said = facts[0]?.words ?? null;
      if (b.factWords === null || b.factWords === "")
        return [
          `V6:badge ${b.id} says "${b.factWords ?? ""}", its fact line "${said ?? ""}"`,
        ];
      if (facts.length === 1 && b.factWords !== said)
        return [
          `V6:badge ${b.id} says "${b.factWords}", its fact line "${said ?? ""}"`,
        ];
      return [];
    }
    const row = s.trustRows.find((r) => r.id === b.id);
    if (row === undefined)
      // A plain absence is said once, by the circle and its tip (hand run 0.36.0, F1): a witness "not checked here", or a countersignature
      // a shared copy does not carry, whose tip says "Not countersigned".
      return /^not[-_]checked$/.test(b.state) &&
        ((b.id === "witnesses" &&
          /^Witness time-stamp: not checked here/.test(b.tip ?? "")) ||
          (b.id === "countersigned" && /^Not countersigned/.test(b.tip ?? "")))
        ? []
        : [`V6:badge ${b.id} has no trust row`];
    return row.state === b.state
      ? []
      : [`V6:badge ${b.id} is ${b.state}, its trust row is ${row.state}`];
  });

/** The issue's "never" words (#556, Words). Each is checked over the page's text. */
const NEVER: readonly [string, RegExp][] = [
  ["Second signature", /\bsecond signature\b/iu],
  ["Seller's copy matches", /\bseller['’]s copy matches\b/iu],
  [
    "proves it existed before any dispute",
    /\bproves it existed before any dispute\b/iu,
  ],
];

/** Our own witness, as the pages name it (#556 Words, #607): its name, and the domain its first mention carries. */
const WITNESS_NAME = /Action State['’]s witness/giu;
const WITNESS_DOMAIN = /witness\.agentactioncapsule\.org/giu;

/**
 * V7: the "never" words are absent; "Sold" never heads a ruled deal; "Agreement: started" never heads a page; the
 * witness is named once, in full, and then "the witness" (#607): its name and its domain each appear at most once.
 */
export const v7Words: Check = (s) => {
  const out = NEVER.filter(([, re]) => re.test(s.text)).map(
    ([name]) => `V7:"${name}"`,
  );
  // A page naming two different witnesses says each in full every time, so only one witness is held to once.
  if (s.witnessNames.length < 2) {
    if ((s.text.match(WITNESS_NAME) ?? []).length > 1)
      out.push('V7:"Action State\'s witness" said more than once');
    if ((s.text.match(WITNESS_DOMAIN) ?? []).length > 1)
      out.push("V7:the witness's domain said more than once");
  }
  if (s.headline !== null) {
    if (/\bagreement:\s*started\b/iu.test(s.headline.text))
      out.push('V7:"Agreement: started" as the headline');
    if (
      /\bsold\b/iu.test(s.headline.text) &&
      (/\bruled\b/iu.test(s.headline.text) ||
        /\bruled\b/iu.test(s.headline.outcome ?? ""))
    )
      out.push('V7:"Sold" beside a ruled deal');
  }
  return out;
};

/** V9: the headline count is the non-sample rows; a sample row says "not counted". */
export const v9Counts: Check = (s) => {
  const out: string[] = [];
  if (s.headlineCountInvalid) out.push("V9:headline count is not a number");
  if (s.headlineCount !== null && s.headlineCount !== s.countedRows)
    out.push(
      `V9:headline count ${s.headlineCount}, ${s.countedRows} non-sample rows`,
    );
  for (const row of s.sampleRows)
    if (!/\bnot counted\b/iu.test(row.text))
      out.push(
        `V9:sample row without "not counted" (${row.text.slice(0, 40)})`,
      );
  return out;
};

/** JSON `\\u` escapes written out, as a reader of the embedded data recovers them. */
export function unescapeJson(bytes: string): string {
  return bytes.replace(/\\u([0-9a-fA-F]{4})/gu, (_, h: string) =>
    String.fromCharCode(parseInt(h, 16)),
  );
}

/**
 * V10: none of a shared copy's withheld strings is in the file's bytes, raw
 * or decoded (a name written as a JSON escape or an entity is still there).
 */
export function v10Withheld(
  s: PageSnapshot,
  withheld: readonly string[],
): string[] {
  // Raw, escapes written out, entities decoded, and both.
  const seen = [
    s.fileBytes,
    unescapeJson(s.fileBytes),
    s.entityDecoded,
    unescapeJson(s.entityDecoded),
  ];
  return withheld
    .filter((w) => w !== "" && seen.some((b) => b.includes(w)))
    .map((w) => `V10:withheld "${w.slice(0, 40)}" is in the page's bytes`);
}

/** The contract itself: a malformed marker is a violation, so a check cannot pass over broken markup. */
const STATES = new Set(["passed", "reported", "not-checked", "none", "failed"]);
export const vContract: Check = (s) => {
  const out: string[] = [];
  const seen = new Set<string>();
  for (const r of s.trustRows) {
    if (seen.has(r.id)) out.push(`C:duplicate trust row ${r.id}`);
    seen.add(r.id);
    if (!STATES.has(r.state))
      out.push(`C:trust row ${r.id} state "${r.state}"`);
  }
  // A badge may also be a fact (#1034); a trust row never is: a fact is a line of its own, not a row.
  for (const b of s.badges)
    if (!STATES.has(b.state) && b.state !== "fact")
      out.push(`C:badge ${b.id} state "${b.state}"`);
  return out;
};

/**
 * V11: opened from file:// with the network blocked, the page asks for
 * nothing and points at nothing remote. That the offline page draws the same
 * check list as online is the acceptance test's point 3, which owns it.
 */
export const v11Offline: Check = (s) => [
  ...s.requests.map((r) => `V11:request ${r}`),
  ...s.remoteRefs.map((r) => `V11:remote reference ${r}`),
];

/**
 * V12: a row shown passed was run by this page (in its page list) or names its verifier, which ran it; a row the
 * verifier reported is one whose answer is a pass; and a headline or closing line that says a check holds needs that
 * check's own row to read passed (#619).
 */
/**
 * An approximation, decided with the lists' removal (#693 step 5, company-internal-all#177): the ladder has no rung for
 * the graph's closure or for the other side's half, so those two rows lean on the nearest rung (1 and 9); the
 * acceptance harness holds them to capsulectl's report (one-viewer-acceptance-browser.test.ts).
 *
 * The rungs of the ladder a trust row stands on, where the page lists no "Checked on this page" or "Reported by the
 * verifier" (a receipt page, #693 step 5). A row the ladder holds no rung for (the other checks are the page's own
 * words) is not backed by it.
 */
const ROW_RUNGS: Readonly<Record<string, readonly string[]>> = {
  words_sealed: ["2"],
  producer_signatures: ["3"],
  checkpoint: ["5"],
  interval_coverage: ["5"],
  per_record_membership: ["5"],
  graph_closure: ["1"],
  counterparty_half: ["9"],
  countersigned: ["11"],
};
/** Whether the ladder says this row's check held: every rung it stands on has a PASS and none a FAIL. */
const ladderHolds = (s: PageSnapshot, id: string): boolean => {
  const rungs = ROW_RUNGS[id];
  return (
    rungs !== undefined &&
    rungs.every((n) => {
      const st = s.rungs[n]?.split(" ") ?? [];
      // Every record the rung covers must pass; only the references rung (9) is about some records alone (the ones
      // that cite another), so a pass beside "not present" is its whole answer.
      return n === "9"
        ? st.includes("PASS") &&
            st.every((x) => x === "PASS" || x === "NOT_PRESENT")
        : st.length === 1 && st[0] === "PASS";
    })
  );
};

export const v12Verifier: Check = (s) => [
  ...s.claims.flatMap((c) =>
    c.needs.flatMap((id) =>
      s.trustRows.some((r) => r.id === id && r.state === "passed")
        ? []
        : [`V12:the ${c.where} says ${id} holds, but its row is not passed`],
    ),
  ),
  ...s.trustRows
    // "signed" is a badge's aggregate row (V6 reads it against its badge); the verifier answers per check, not per badge.
    .filter(
      (r) =>
        r.state === "reported" && r.by === "capsulectl" && r.id !== "signed",
    )
    .flatMap((r) => {
      const answer = s.verifierRan.find((v) => v.id === r.id);
      return answer?.status === "pass" || ladderHolds(s, r.id)
        ? []
        : [
            `V12:${r.id} reported from capsulectl, whose answer is ${answer?.status ?? "absent"}`,
          ];
    }),
  ...s.trustRows
    .filter((r) => r.state === "passed")
    .flatMap((r) => {
      if (r.by === "page")
        return s.pageRan.includes(r.id) || ladderHolds(s, r.id)
          ? []
          : [`V12:${r.id} passed "by the page", which did not run it`];
      if (r.by === null || r.by === "")
        return [`V12:${r.id} passed with no one named as having run it`];
      // A verifier the builder named for this check (History, #692) answers in the page's named list.
      const named = s.namedRan.find((v) => v.id === r.id && v.by === r.by);
      if (named !== undefined)
        return named.status === "pass"
          ? []
          : [`V12:${r.id} passed by ${r.by}, whose answer is ${named.status}`];
      // The one verifier a page lists answers for.
      if (r.by !== "capsulectl")
        return [
          `V12:${r.id} passed by ${r.by}, who has no answer list on the page`,
        ];
      // The verifier's own answer decides: a row it reports withheld or failed is not passed.
      const answer = s.verifierRan.find((v) => v.id === r.id);
      return answer?.status === "pass" || ladderHolds(s, r.id)
        ? []
        : [
            `V12:${r.id} passed by ${r.by}, whose answer is ${answer?.status ?? "absent"}`,
          ];
    }),
];

export const ALL_CHECKS: Record<string, Check> = {
  C: vContract,
  V2: v2Details,
  V5: v5AboveTrust,
  V6: v6Badges,
  V7: v7Words,
  V9: v9Counts,
  V11: v11Offline,
  V12: v12Verifier,
  V13: v13ClosingLast,
};

/** Whether a check had anything to look at on this page (so "passed" is not vacuous). */
export function applies(id: string, s: PageSnapshot): boolean {
  switch (id) {
    case "C":
      return true;
    case "V2":
      return s.details.length > 0;
    case "V5":
      return s.aboveTrust !== null;
    case "V6":
      return s.badges.length > 0;
    case "V7":
      return s.text !== "";
    case "V9":
      return (
        s.headlineCount !== null ||
        s.headlineCountInvalid ||
        s.sampleRows.length > 0
      );
    case "V11":
      return true;
    case "V12":
      return (
        s.claims.length > 0 ||
        s.trustRows.some((r) => r.state === "passed" || r.by === "capsulectl")
      );
    case "V13":
      return s.closing !== null;
    default:
      return false;
  }
}
