# History view: one History template for Muse, mesh-llm and Goose (design note)

Status: design for capsule-viewer#247, the component half of
actionstate-muse#334. The TypeScript view shipped in viewer 0.14.0 and the Go
twin, `go/historyview`, in capsule-viewer#253. The three callers move onto it
in their own items (section 9).

Retired: `go/historyview` was deleted in capsule-viewer#477 with no importer
(`docs/design/receipt-view-model.md` row 11); the Go twin text below is history.

## Sources

| Ref | Where | What it fixes |
| --- | --- | --- |
| [334] | actionstate-muse#334 (Steven, 2026-11-03) | the bar: the #203 anatomy on the mesh and Goose History pages, Muse's words where a part means the same, one headline, "How this was checked", the "What this node shares" block, dotted slots, two checkpoints with one "Cut at" second |
| [203] | actionstate-muse#203 | the anatomy: header, hero, chips, rows, the one callout, seal with a second-signature slot that is always present, flat panels; no crypto words above the panels; no script needed for layout |
| [207] | actionstate-muse#207 and its History card mock | the Muse History card: "History · Shared by <name>", hero count, chips, one row per item with its 🔏 proof line, "What this does not show", "Locked as it happened", "Countersigned by: no one yet" |
| [guide] | the report design guide behind actionstate-muse#203, §16 to §19 | reader tiers; scope first, not negatives first; neutral surfaces use neutral names ("Second signature", never "countersign", no grading words); one name per thing |
| [333] | actionstate-muse#333 | a stamp fills only on a check that passed; a failure reads "Didn't verify"; anything else stays dotted "Not checked here" |
| [muse] | actionstate-muse `internal/plugin/history_page.go`, `wording/plugin.json` `history.page.*`, `wording/receipt.json` `stamp.*`, `seal.*` | today's Muse private History page and its words |
| [mesh] | Mesh-LLM/capsules-plugin `crates/evidence-plugin/src/history_page.rs`, `web-ui/src/features/capsules/lib/saved-pages.ts`, `history-verify.ts`, `banned-terms.ts` | today's saved History page: the node's own answer, checked in the page by its own verifier |
| [goose] | evidence-network/loop `scripts/history_cards.py`, `site/watch.py`, `site/watch.js` | today's Goose history cards: streams, witnesses, started date, "no history since" |

## 1. The problem, and what is shared

Three renderers draw one idea, "what this holder's log shows", with three
codebases and three vocabularies: a Go template in Muse (deal rows and
stamps), a TypeScript page in the mesh console (a verifier's audit log), and
a JavaScript ring view in loop. None follows [203], and only Muse's uses a
wording pack.

What they share is the page, not the data. Each caller already owns how it
gets and checks its history (capsulectl's `deal report`, the node's own
`history-page` answer and its in-page verifier, a commitment's stapled
cards). So the shared component **draws; it never fetches and never
verifies**. It takes a view model the caller builds from what it checked,
and it decides the layout, the words and the rule for which slots may fill.
That is the same split the viewer's History modules already use (the module
draws, the runtime or the producer decides).

**Beside the existing History card.** `capsuleviewer.standard-history/v0`
(`docs/design/history-card.md`) draws AAC's `standard_history/1`, `/3` and `/4` cards from a
sealed bundle and stays as it is; this view does not read bundles. Muse's
History you send stays that card. This view is a viewer contract like
`chart-spec`, owned here; the README's note that the view-model JSON belongs
to the Muse plugin is about the receipt's view model, and the README says so
once this ships.

**One template (capsule-viewer#657, Steven's ruling on #556, 2026-11-29).**
A History row is always what happened: a deal (Muse, Goose, ARD) or a mesh
exchange (payer = buyer, provider = seller, as the receipt's R2 maps it). Every
row carries the same three badges, Both sides signed · Witnessed · Countersigned,
and "Witnessed" is the checkpoint that covers that row. A node's checkpoint
chain is not a list of rows: it is one row in "How you can trust this history",
"127 entries in this node's log, last sealed <time> by the witness", followed by what one entry is
(one item the node sealed, which may not be a record listed on the page; never a number of deals; #506, #1382), because it also proves that
nothing was dropped or reordered, which a per-row badge cannot show. The page's
modes are owner (private), shareable card, mesh node and saved mesh Evidence
page; Goose is not a mode of its own, since a Goose agent that makes deals
shows deal rows, the same as Muse. The reader-facing name is "History"; spec
names (`history_card/1`, `service_history/1`) appear only under "How this was
checked" ([guide] §19). Earlier drafts of this note had a second row kind, one
cut of a node's log; it is gone, and the sections below describe the one template.

## 2. Owner and layer

capsule-viewer owns it: its README keeps "the generic, neutral view of a
record", the History cards included, and the goldens and wording packs
product modules are held to. It ships in the two packages that already
exist, with no new package:

- **TypeScript**, `@action-state-group/capsule-viewer`: `ts/src/history-view.ts`
  builds the page as a small element tree, then serializes it two ways:
  `historyViewHtml(input, overlay?)` returns the HTML text (static pages), and the
  page runtime's global `EvidenceGraph.renderHistoryView(input, container, overlay?)`
  builds the same tree as DOM with `textContent` only (scripted pages). A
  subpath export, `@action-state-group/capsule-viewer/history-view`, has no
  dependencies, so a bundler inlines only this code.
- **Go**, `github.com/action-state-group/capsule-viewer/go`: a twin,
  `go/historyview`, `Render(input, overlay) (string, error)`, which writes
  the same bytes as `historyViewHtml(input, overlay)`. Both are held to one set of vectors,
  `vectors/history-view/` (inputs and expected HTML), the way `go/chartspec`
  and `ts/src/chart-*.ts` share `vectors/chart-spec`.
- **Python** has no twin. A Python caller writes the input JSON and embeds
  the page runtime (section 7).

The wording pack is one file, `ts/src/wording/history-view.en.json`, holding
neutral words only; the Go module carries a byte copy, held by a test that fails when they
differ. A product caller passes an overlay pack (section 4).

## 3. The input contract: `history-view/v0`

One JSON object. Unknown members are refused, not ignored, so a caller
cannot pass words or a "filled" flag the view does not decide. Every string a
caller passes is drawn as text, never parsed as HTML.

```json
{
  "view": "history-view/v0",
  "kind": "deal",
  "surface": "neutral",
  "reader": "recipient",
  "holder": { "node": "3f9a…" },
  "audience": { "kind": "shared", "for": "Ada" },
  "built_at": "2026-11-03T18:09:41Z",
  "checked": { "where": "page", "by": "capsules-plugin 0.1.13" },
  "outcome": { "kind": "answered" },
  "rows": [
    {
      "kind": "deal",
      "asked": "Sold 2,000 tokens to node 8146…",
      "outcome": "paid",
      "amount": { "value": "2000", "assetCode": "BTC", "assetScale": 11 },
      "opened_at": "2026-11-03T17:58:00Z",
      "last_at": "2026-11-03T18:06:00Z",
      "record": "e019c41d2000",
      "both_sides_signed": { "state": "not_checked" },
      "witness": { "state": "passed", "at": "2026-11-03T18:07:20Z", "by": "https://witness.example" },
      "second_signature": { "state": "not_checked" }
    }
  ],
  "chain": {
    "entries": 127,
    "last_sealed_at": "2026-11-03T18:07:12.418Z",
    "anchor": "9c41…e0",
    "witness": { "state": "passed", "at": "2026-11-03T18:07:20Z", "by": "https://witness.example" }
  },
  "checks": [
    { "id": "checkpoint_signatures", "status": "pass" },
    { "id": "checkpoint_chain", "status": "pass" },
    { "id": "envelope_signature", "status": "not_run" }
  ],
  "periods": [{ "from": "2026-10-26", "to": "2026-11-02", "cells": [{ "what": "llama-3.1-8b", "value": "41" }] }],
  "sharing": {
    "standard_history": true,
    "history_segments": "counterparties",
    "record_at_completion": "counterparty",
    "adjudications": "deliver_to_subjects",
    "exchange_corroboration": true,
    "adjudicate_differing_twins": false,
    "witnesses": ["https://witness.example"]
  }
}
```

- `kind`: `deal`. `checkpoint` is refused with a reason that says the node's
  checkpoints go in `chain` (#657).
- `surface`: `neutral` or `product`. A `product` page draws with the
  overlay pack its caller passes (section 4); a `neutral` page takes none.
  It never changes what is drawn, only the words.
- `reader`: `owner` (the holder's own page; header `PRIVATE`) or `recipient`
  (someone shown it). `audience` is `{kind: "private"}`, `{kind: "shared",
  for: "<who>"}` or `{kind: "anyone"}` (a node's answer to any requester).
- `holder`: whose history: a person's `name`, or a node's signing key id `node`,
  drawn shortened with the full id behind the "Proof" chip. The title labels it "signing key"; the mesh node id is not carried (Sherlock2, #1527) A node page that
  also gives a `name` is titled with it (#1382). A page that names a
  `node` is a node page (mesh node, saved Evidence page, a Goose node's
  policy); the members below marked "node pages" are refused on any other. A
  Goose `stream` is refused: a Goose agent's deals are rows like Muse's.
- `picked` (optional, deal pages): `true` when the holder picked these deals,
  so the headline puts the scope first ("6 deals Steven picked · steps
  recorded, not outcomes", [guide] §17).
- `checked.where`: `page` (the caller's script checked it when this page
  opened) or `builder` (the caller checked it when it built the page, at
  `built_at`). A scripted page (`renderHistoryView`) says which. A static page
  (`historyViewHtml`, `historyViewDocument`) has no script, so nothing on it ran
  in the reader's browser: for either value it draws the `builder` sentence, whose
  `{at}` is `built_at`, the time of the records it shows, and whose `{by}` is `checked.by`, the
  one that ran the checks. Drawing that sentence does not say the checks ran at
  `built_at`; a caller that sends `page` still runs them before it renders
  (capsule-viewer#530). The page says so, but only when at least one check passed or failed; when every check is `not_run` it draws no such line ("As of {at}" wording, Sherlock2's ruling on #261). `checked.by` names the tool, in the
  panel only.
- `outcome` (node pages): `answered`, `refused` (with the node's own
  `reason` token, drawn as the node's text) or `unreadable`. Only `answered`
  draws rows; the other two draw their own hero and the panel. A node that
  answers with a signed refusal is `refused`, drawn with its reason; "The node
  declined to answer" stays.
- `rows`: deals, newest first, each `asked`, `outcome`, `amount` (the raw
  `{value, assetCode, assetScale}` of the card path's `deals[].amount`, optional; the view says it with `amountText` (`ts/src/amount-format.ts`, the one exact form: a whole sat as "1,500 sat", else msat; #844),
  never a host-formatted string, #841), `amount_is_floor` (only `true`, only beside `amount`: the amount is a value
  band's floor and is drawn "<amount> or more"; absent means exact; a row's retired host-formatted `money` string is refused by name, "is retired: send amount", alone or beside an `amount`: a breaking input change, #925), `opened_at`, `last_at`, `record` (record id) and the three slots:
  `both_sides_signed` (optional; absent reads "Not checked here"), `witness` and
  `second_signature`. A mesh exchange is a row like a Muse deal; the node's
  payer is the buyer and its provider the seller. The caller orders the rows;
  the view does not sort. On the owner's own page a row may also carry two
  optional members (capsule-viewer#681; refused on a node page or a copy made
  to send): `sample: true` (the operator made this deal before this run; it is
  not counted) and `result`, one of `met`, `not_met`, `ruled_not_met`, `open`,
  `ruled_for_holder`, `not_evaluable`, the deal's state from this holder's side only (`ruled_for_holder`: an adjudicator ruled for the holder; the row says "Ruled for you", the deal is not counted "against you", and the seal does not frown). They are the
  one source of the owner page's headline, tiles and order (section 13).
  A node page read by its owner (`reader` `owner`) also takes, on each row,
  `counterparty` (who the exchange was with), `receipt` (a plain `.html` file
  name, linked from the row) and `role`, `bought` or `provided`, shown as
  "Bought" or "Sold" (actionstate#2914). A copy made to send refuses all three.
  `sample`, `result`, `other_side` and `value_band` stay refused on a node page:
  its plain list draws none of them.
- `rows_shared` (node pages, optional, default `true`): `false` says the node
  did not show this reader its exchanges. A node gives anyone who asks nothing
  about any exchange, so a public summary has no rows by design and says "No
  deals shown", never "No deals yet", which would claim the node never traded.
  `false` beside rows is refused.
- `chain` (node pages, optional): the node's checkpoint chain as one object,
  `entries` (the log's entries at its last checkpoint), `last_sealed_at`,
  `anchor` and `witness` (a witness slot, with the key mark below). It is drawn
  as one row of "How you can trust this history": "<n> entries in this node's log, last sealed <time> by <witness>", then what one entry is (#506), leading with
  the state of the signature, chain and consistency checks (all `pass`: the
  check's state; one `fail`: failed; otherwise not checked here). A failed
  witness slot fails the row too and says "the witness's time-stamp didn't
  verify". The witness is named only when its slot passed, and is said as "a witness your directory lists as its own"
  only on the directory's key mark, never from the name (#638). The chain's entries are
  never a deal count.
- A slot is `{state, by?, at?, through?}` with `state` one of `passed`,
  `failed`, `none` (the checker established there is none), `not_checked`.
  `through` is `{k, n}` for a check that covers part of the steps. A
  `passed` witness slot needs `at` (its `by` is optional: Muse's grade
  carries no witness name); a `passed` second-signature slot needs `by` and
  `at`. A passed `witness` slot that names its `by` may carry `own: true`: the
  reader's directory marks that witness's key as its own (#638). The
  page never decides "ours" from the name; only the mark makes it say "your
  directory's witness", and a witness marked on one slot, the chain or a
  settings entry and unmarked on another under the same name is refused rather
  than let the first one seen decide. The same mark for the settings list is
  `sharing.own_witnesses`. With the mark the host may also pass
  `own_witness_domain` (on the slot, or on `sharing` for the list), the plain
  domain name its directory gives that witness; the page says it in
  parentheses after the label as text, and says none when the host gave none
  (#782). A domain with no mark, or one that is not a plain domain name, is
  refused.
  With the mark the host may also pass `own_witness_name`, the name the
  reader's own directory gives that witness; the page says it in quotes after
  the label, `(“NAME”)`, only when there is no domain for it, and keeps the
  label alone when the host gave neither (#2555). The name is never taken from
  `by` or `witnesses`, which are the node's words, and a blank one is none.
  For the settings list, `sharing.own_witness_details` holds `{place,
  own_witness_domain, own_witness_name}`, one per place in `own_witnesses`
  at most, so that each own witness has its own words; its domain wins over
  `sharing.own_witness_domain`. When the directory says two different things
  of one witness name, no mention of it is shortened to "the witness".
- `checks`: one entry per check the caller ran or did not, each an `id` from
  the closed list in the pack (`readable`, `refusal`, `artifact_digest`,
  `card_digest`, `checkpoint_signatures`, `checkpoint_chain`, `consistency`,
  `anchor`, `period_counts`, `envelope_signature`, `key_is_node`,
  `reply_bound`, `both_sides_signed`, `witness`, `second_signature`,
  `deal_report`) and a `status` (`pass`, `fail`, `not_run`). An unknown `id` is
  refused: the words for a check live in the pack, not in the caller. The mesh
  verifier's ids are this list's. An unnamed placeholder `values` is refused;
  the witness check no longer names an unregistered checkpoint, since
  checkpoints are not rows (the chain row says whether its witness passed).
- `periods` (optional, node pages): the Service History's counts, one
  entry per closed week, each cell a caller-named `what` and its count, or
  `withheld: true` where the node withholds a count under 5 ("fewer than 5").
  Drawn as separate rows, never summed or compared ([guide] §18).
- `sharing` (node pages, required there): the node's live settings,
  section 5, with the values the node itself uses. Every member is optional;
  one the node does not state is named in one closing sentence, "This node's settings don't say: <a>; <b>.".
  A Goose node may also state `share_deal_half` and `stranger_safe`, each
  drawn as one line when present. `own_witnesses` marks the places of
  `witnesses` whose key the reader's directory says is its own (#638);
  `own_witness_domain` is one domain for all of them (#782);
  `own_witness_details` gives each its own domain and directory name (#2555).
- `signer_directory` (optional, deal pages): the HTTPS address signers are
  looked up at, drawn with Muse's disclosure line.
- `period` (optional): `{from, to}`, drawn in the header.

**Refusal.** An input that breaks any rule in this section (an unknown
member, check id or setting value; a `passed` slot missing what it needs; a
malformed time; an overlay that does not check) draws no history.
`historyViewHtml` and `Render` return an error naming every reason, so a
static caller writes no page; `renderHistoryView` draws one visible refusal
line naming the reasons (`data-history="refused"`), never an empty or
partial page.

The contract is frozen once a release ships it. Additions are new optional
members in `v0`; a change of meaning is `v1`.

## 4. The anatomy, and its words

| Part | Node page (mesh node, saved Evidence page, a Goose node's policy) | Person's own store (Muse, Goose agent) |
| --- | --- | --- |
| Header | "History · signing key <id>", or "History · signing key <id> · “<name>”" when `holder.name` is given (the key first, the name as the node's own words, unquoted when it is a URL or a bare hostname; #1382, #659) · scope · "Copy made for <who>" or "Copy made for anyone who asks" | "Your History" (owner) or "History · Shared by <name>" · "🔒 Your private copy" or the same tag |
| As-of bar | "This copy as of <time> · A newer copy may show more." (a page for anyone who asks or for a named reader; Sherlock2 2026-12-01, #745) | "Your copy as of <time> · …" on the owner's own copy; "This copy as of <time> · …" on a copy made for someone else |
| Hero | the seal and one line: "2 deals this run: 1 paid, 1 refunded · last sealed Nov 3, 2026, 18:07 UTC"; with no deal: "No deals yet · 127 entries in this node's sealed log", or on a public summary "No deals shown · 127 entries in this node's sealed log" | the seal, "<n> deals" and "newest first" |
| Tiles | Deals · Witnessed (k of n) · Countersigned (k of n) | the same |
| Callout | "What this does not show" (the one amber callout) | the same |
| Badges | Both sides signed · Witnessed · Countersigned, each with its state | the same |
| Rows | asked, outcome and amount, opened, last step; the three stamps; no proof inside a row | the same |
| Block | "What this node shares" (section 5) | none |
| Trust | "How you can trust this history": summary pills, one row per check and per badge, the chain row ("127 entries in this node's log, last sealed <time> by the witness"). The records and ids are in Technical details, below | the same, with no chain row |
| Closing | what the page proves and does not; the positive half only when the chain's checks ran | the same |

Every History drawn from a shaped input, the card page included, ends on the shared Technical details section
(`ts/src/technical-details-tree.ts`, capsule-viewer#693): 1 "How it was checked", 2 "Every sealed record", 3 "About
this file"; a History has no deal terms. The page runs none of the ladder, so every rung reads NOT_CHECKED: a shaped
input does not hold the records themselves, and the card page, which does carry its bundle for
download, shows results it was given and who reported them. What the
input reports is said with who reported it: both sides' signatures on rung 3, the witness on rung 7, the second
signature on rung 11, any other check in a line under the ladder. The three check rows link to their rungs. Record
rows open one at a time, and the page needs no script for any of it.

The owner's deals page is one 600 px column (as the v3 targets), its header wraps by width and never by title length, and its headings, headline and tile numbers are in the mono face (#713 step 8b).

A deal row draws its three stamps in the v3 form (#713 step 8b): a 22 px circle mark (dashed, ringed, filled or crossed by state) with the name beside it and what its check found under the name, the three on one line, wrapping where they do not fit. Rows draw a seal only for the moods #677 allows (ruled: Didn't hold up; settled: Done); the targets' seal on every row waits for the "waiting for you" fact no row carries. Only the Backed by row at the top keeps the larger circles.

The three row stamps, the page badges and the badges' trust rows are read from
one state, so they cannot disagree: a row's `both_sides_signed` slot fills its
stamp only when the `both_sides_signed` check passed (a failed check fails it,
a check that did not run leaves it "Not checked here"). A row's stamp for "Both sides signed" says,
on a node page or a copy made to send, "Both sides signed this exchange: the
agreement, not its outcome." / "No signature from the other side on this
record", and on a person's own page the card's "Their signed agreement is in
your records" lines (Sherlock2's wording, #657).

A check state reads `✓ passed` when the page ran the check in the reader's
browser (the row says `by page` and the page lists it), or when the builder ran
it and the input names who ran it and when (`checks[].by`, a token of at most 32 lower-case
letters, digits, dot, dash and underscore naming the program that ran it, and `checks[].at`, a UTC time; both or
neither, owner page only, and only beside a check that ran (`pass` or `fail`; a `not_run` check has no one to name); the row's `data-by` is that token, the page lists it, and the sub line says "checked by
your capsulectl at <that time>", #692, #790; every new member is refused where the page would not draw it: off the owner's own page, on a picked selection, or when no row names its `result` or is a sample).
On an owner page the one count above the rows reads "<k> of <n> checks passed" and counts what the tally counts
(#790, Steven 2026-12-01): a check the holder's own capsulectl ran over the holder's own book is a pass, not a report, and
"none" is a fact, not a check. When every deal's countersignature slot says none and no `second_signature` check failed,
the Countersigned row and its stamp say "not countersigned" and "none" without a mark or a count, stays out of every count and of the denominator, and the
count line ends " · not countersigned" (Sherlock2, PR 792). The legend there reads "✓ checked by this page or your capsulectl · ◐ reported by someone else
· ○ not checked · ✗ failed"; the received card's legend and its "This page ran <k> of <n> checks" strip are unchanged (counts only, Steven's Q3 ruling),
and the owner page has no "This page ran" line.
A check the builder ran with no such names is `◐ reported, not checked here`, `○ not checked here` and `✗ failed`. "Both sides
signed" is about an agreement's two signatures: it fills from the rows'
`both_sides_signed` slots and the `both_sides_signed` check together, and a page
whose rows carry none leaves it `○ not checked here` with the line that the copy
lists each deal's record but not the agreement both sides signed, which stays with the
two sides of each deal (#753). "<k> of <n> rows carry it" counts the rows whose own slot
says they carry the agreement, whatever the check found; the check sets only the state. Witnessed and Countersigned read the rows' slots and their check together.
Hexadecimal ids, keys and commands appear only in the trust section (#556 V5).

The page has one verdict ([203] kill list), from every check: any `fail` of a
check other than `both_sides_signed`, `witness` and `second_signature` reads
"This history didn't verify", and the page then draws none of its rows or
counts, but keeps the trust section, so the reader sees which check failed. A
failed `both_sides_signed`, `witness` or `second_signature` (a check, or a
row's slot) is drawn in its badge, chip or that row's slot only, so one deal's
failed stamp never hides the others. The first line claims no check: it counts
what the node gave and says when the log was last sealed, so it carries no
`data-claims`; the closing line and the "Locked as it happened" line say the log
is locked only when the page itself ran the chain's checks (#619: a check the
builder ran is "reported, not checked here"). **No rows** has its own hero,
never a vacuous pass: "No deals yet" (a page that showed its deals and has none,
with " · <n> entries in this node's sealed log" when it has a chain), "No deals shown" (a node's
public summary, `rows_shared: false`), "The node declined to answer" (`refused`,
with its reason), "This page could not read the answer" (`unreadable`), and
Muse's "There are no deals in this store yet." for a person's empty store.

**One key set, Muse's words.** capsule-viewer is a public, neutral
repository, so its pack holds neutral words only. Where a part means the same
as on the Muse card and Muse's words are neutral, the entry is copied from
Muse's packs, with the source key and the Muse commit recorded in the pack's
provenance:
`history.page.*` from `plugin.json` (title, PRIVATE line, counts,
opened, last step, stamp lines) and `stamp.*`, `seal.*` from `receipt.json`.
Once Muse deletes its `history.page.*` (section 9), the viewer pack is the
source, and its provenance says so. New entries (the node hero, the chain row, the sharing block, the check names, and the words that exist so far
only in the [207] mock: "What this does not show", "Locked as it happened")
are new copy for Sherlock2. One
thing has one name: the witness slot is "time-stamped" on the mesh rows, as
actionstate-muse#333 shipped it, never "postmarked"; the stamp and badge for it
are "Witnessed" on every page (#481, #556, #657).

**Product overlay.** Product words stay with the product. A `product` caller
passes an overlay pack, keyed to the view's closed key set: Muse keeps its
overlay in actionstate-muse ("ask Muse to send it to be countersigned", "Not a
rating"; the vector's overlay carries these, and #556 retired "second
signature" from every History page). The view checks it like any input: an
unknown key or a placeholder the base entry does not have is refused, so an
overlay changes words, never what fills. The neutral entries are the ones
the mesh console needs inside its banned terms ([guide] §18,
`banned-terms.ts`): no product name, and "this is not a judgment of the node".
The Countersigned badge, tile and stamp are the one exception to the banned
stem "countersign": they are Steven's words on every History page (#556
Words), and the test strips exactly that word before it looks for the stem. A test draws every vector with `surface:
neutral` and fails on any banned term, including inside other words, and
the T8 History word gate (`docs/design/history-card.md`) runs over every
vector, as it holds Muse's History text today.

**Time.** A static page cannot know the reader's zone, so times are UTC in
the R6 format ("Nov 3, 2026, 18:07 UTC"); rows show the minute too. A scripted page
draws the same text, so static and scripted pages match.

## 5. "What this node shares"

Built from `sharing`, with Steven's five lines from [334] as the pack's
entries, in Sherlock2's wording (spec names such as "history card" stay in
the panel):

| Line | Drawn when |
| --- | --- |
| With anyone who asks: a summary of its checkpoints, meaning how much it has recorded and when, and nothing about any exchange | `stranger_safe` is absent, or lists `checkpoints` and `stranger_may_be_refused` is absent (#1391) |
| Only with the other side of an exchange: that exchange's half of the record | `share_deal_half` is `counterparty` (what a Goose node's policy states); nothing when absent |
| With anyone who asks, even a stranger: <items> | `stranger_safe` is stated (a list of short tokens); `history_card/1` is drawn as "the History Card", any other token as it is, and `checkpoints` is left to the line above; when nothing is left to list, "Nothing else goes to a stranger." under that line and "Nothing goes to a stranger." without it; with `stranger_may_be_refused: true` (only beside a list that names something), "A stranger may ask for: <items>. A rule of this node may still refuse a request.", `checkpoints` among the items as "a summary of its checkpoints"; nothing when absent |
| With anyone: the Service History, how many exchanges it served in each closed week | `standard_history` is true (the product default is on); `"signed_requesters"`: "With any node that signs its request: the Service History, how many exchanges it served in each closed week."; when false, "The Service History (how many exchanges it served in each closed week): only the other side of an exchange gets it (off for anyone else on this node)."; when absent, named in the closing "this node's settings don't say" line |
| Only with the other side of an exchange, when they ask: that exchange's record | `history_segments` is `counterparties`; `peers`: "With any node that signs its request: an exchange's record."; `off`: "The other side of an exchange can't ask for its record (off on this node). They still get the sealed record when it completes." (the last sentence only when `record_at_completion` is `counterparty`); when absent, named in the closing "this node's settings don't say" line |
| With any node that asks by an exchange's id: whether this node holds its half (ids and digests only) | `exchange_corroboration` is true; `"signed_requesters"`: "With any node that signs its request and asks by an exchange's id: whether this node holds its half (ids and digests only)."; nothing when false; when absent, named in the closing "this node's settings don't say" line |
| Sent on its own: the sealed record when an exchange completes | `record_at_completion` is `counterparty`; when `off`, "The sealed record isn't sent when an exchange completes (off on this node)."; when absent, named in the closing "this node's settings don't say" line |
| If this node asks a referee to compare two answers, it sends the verdict to the nodes judged | `adjudications` is `deliver_to_subjects`; `when_asked`: "If this node asks a referee to compare two answers, it gives the verdict to a node judged when that node asks."; when `off`, "Referee verdicts this node asks for aren't sent to the nodes judged (off on this node)."; when absent, named in the closing "this node's settings don't say" line |
| When two copies of a model answer the same request differently, this node sends the question and both answers to a referee: a third machine that answers it again and says which answer it agrees with, or that it cannot tell (capsules-plugin `docs/TWIN-REFEREE-SELECTION.md`) | `adjudicate_differing_twins` is true; nothing when false (the default); when absent, named in the closing "this node's settings don't say" line |
| Signed checkpoints go to the witnesses named here: <witnesses> | `witnesses` is not empty; when empty, "No witnesses named in this node's settings now. A row's time-stamp may come from an earlier setting."; when absent, named in the closing "this node's settings don't say" line |
| Never: a record to anyone who doesn't prove who they are | `history_segments` is stated (the rule is the mesh plugin's signed-request rule, which its policy carries); when absent, named in the closing "this node's settings don't say" line, unless `stranger_safe` is stated: that allowlist already says what a stranger gets, so the page does not also say the rule is unstated |

The values are the node's own (`share_policy.rs`: `history_segments` is
`off`, `counterparties` or `peers`; `record_at_completion` is `counterparty`
or `off`; `adjudications` is `deliver_to_subjects` or `off` (the input also takes `when_asked`, #1391);
`exchange_corroboration` and `adjudicate_differing_twins` are on/off; the
input also takes `"signed_requesters"` for `standard_history` and
`exchange_corroboration`, #1391). Every
member is optional, because a node's advertised policy (`disclosure-policy/0`,
what Goose reads) carries only `share_deal_half` and `stranger_safe`, none of
these members; the five that mesh nodes advertise (`standard_history`,
`history_segments`, `record_at_completion`, `adjudications`,
`exchange_corroboration`) became optional in an additive change to `v0`, after
`adjudicate_differing_twins` and `witnesses` already were. When members are
absent the page draws one closing line for all of them, "This node's settings
don't say: <what the first decides>; <what the second decides>." (the words are
in the pack as `shares.unstated`, `shares.unstated.one` and `shares.unstated.*`; a single missing setting reads "This node's settings don't say <what it decides>.", with no colon; nothing is drawn when
none is absent), and never a default, so no disclosure is left out by omission or invented. A
member that is present keeps its line exactly as in the table; a present
member of the wrong type or outside its list is refused, never drawn as the
nearest line. Two more optional members carry what a Goose
policy does state: `share_deal_half` (`counterparty`, the only value) and
`stranger_safe` (a list of strings), drawn right after the first line; an absent one draws no line, since they
are not settings the page must account for, and a present one of the wrong
type or outside its list is refused. The Goose
vector `goose-policy-share-deal-half-only` states exactly those two and is the live Goose shape. The golden `goose-advertised-policy` is a fixture, not a real Goose policy: it carries the five mesh members a Goose policy does not have, to exercise those lines, so do not quote it as what a Goose node advertises. The block names when the settings were read
(`built_at`), since a static page is a snapshot.

## 6. Slots, and two checkpoints at one time

**Slots.** The view alone decides how a slot looks, from its state: `passed`
fills it, with `at` and, when given, `by` ("<at> · by <witness>", "<signer>
signed this record too · <at>, by their clock"), and `through` adds
"through step k of n";
`failed` reads "Didn't verify"; `none` reads "Not time-stamped yet" or "none
yet"; `not_checked` reads "Not checked here". Only `passed` fills, and a
`passed` slot missing what section 3 requires is refused ([333]). The view
cannot tell a self-countersignature; the caller draws it as `failed`, as
Muse's `stampsOf` does today. The seal's
second-signature slot is always present ([203] item 6). It sums the rows'
slots without filling: when some but not all of the rows that carry a second
signature (`passed` or `failed`) are `failed` it reads
"<k> of <n> didn't verify; see each row", when every such row (or the check
itself, with no failed row) is `failed` it reads "Didn't verify", any
`not_checked` reads "Not checked here", all `none` reads "None yet", and
otherwise it points to each row's slot.

**Same minute.** A node's checkpoints are not rows, so two cut in one minute
need no row of their own; the chain row names the last seal. Each side of an
exchange gets its own checkpoint (#281), so a witnessed row's time can equal
another's, and that does not mean the two are one deal.

## 7. Static and scripted pages, by caller

| Caller | Page | How it calls the view |
| --- | --- | --- |
| Muse (Go) | static, no script ("Your History", PRIVATE) | `historyview.Render(input, overlay)` from the Go module it already pins; Muse maps `deal report --read-only` and its `grade` to rows and slots, as `stampsOf` does today |
| mesh console (TypeScript) | scripted: the saved page checks itself when it opens | the saved page's inline script imports `renderHistoryView` from the subpath export, runs the node's own verifier as today, maps its verdict to `checks` and rows, then draws; `checked.where` is `page` |
| Goose, loop (Python) | scripted | the agent's deals as rows, and its checkpoints as `chain` (`history_cards.py`'s `card_checkpoints` gives `issued_at` and `log_size`; the anchor is the SHA-256 of the checkpoint statement) with the node's advertised policy for `sharing`; the page embeds the pinned `history-view.iife.js` and calls `HistoryView.renderHistoryView` |

The view also ships alone as `dist/history-view.iife.js` (global
`HistoryView`, with its `.sha256`), with no verifier in it, so a page that
only draws a History does not embed the 1.2 MB page runtime. The view's
stylesheet ships beside the function, in TypeScript and Go
(`historyViewStyles`, held to the same vectors). `renderHistoryView` inserts
no style itself, so a page with a strict CSP lists the hash of the one
stylesheet it embeds. On a dark screen (`@media screen and
(prefers-color-scheme:dark)`) the stylesheet swaps in a dark palette and paints
its own background, so the view reads on any host page; print always uses the
light palette.

**Serialization.** TypeScript, Go and the browser write the same bytes
because the HTML is serialized by the HTML fragment serialization rules,
written out in the view itself: in text, escape `&`, `<`, `>` and U+00A0.
Caller text never goes in an attribute, except a card page's
validated values (section 11: a plain `.json` or `.html` file name, an
RFC 3339 time, a percent-encoded download): an attribute value may hold no
`<`, `>`, `"` or U+00A0, and its `&` is written `&amp;`, so attribute
escaping cannot differ between engines. Go writes it with its own serializer, never `html/template`, whose
`&#39;` and `&#34;` differ. The layout follows [203]: one column under 900px,
two above, and print; the first screen shows the header and the hero.

## 8. Tests and goldens

- `vectors/history-view/`: inputs for a mesh node (a public summary with the
  Service History on, the normal case; one with deal rows; a saved Evidence
  page with `both_sides_signed` rows; card only; counterparties on and off; a
  failed chain check; a witness `passed`, marked by the directory's key or not;
  a sealed log with no deal, shared and empty), a Goose node, and Muse's page
  (no grade, witnessed through part, countersigned, self-countersign drawn
  as failed, one failed stamp among passing deals, picked by the holder,
  empty store), refused and unreadable
  answers, a node with no sealed log, `peers` and every setting off, a page
  built from an advertised policy alone (twins and witnesses absent), each
  with its expected HTML. Muse's vectors draw with a test
  overlay; the real overlay's goldens live in actionstate-muse. The TypeScript
  view renders every vector and matches the expected bytes (the Go module only
  embeds the built page runtime; there is no Go renderer or vector test).
- Refusals: an unknown member, an unknown check id, a `checkpoint` kind or row,
  a Goose `stream`, a chain on a person's own store, a malformed key mark, a
  `passed` witness slot without `at`, a `passed` second-signature slot without `by` or `at`, an unknown `history_segments` value, an overlay with an
  unknown key or placeholder; each returns an error (static) or draws the
  refusal line (scripted).
- Words: every pack key used is in the pack; every Muse-sourced entry equals
  a snapshot of its source vendored in this repository with its Muse commit
  (actionstate-muse is private, so CI cannot fetch it), dropped once Muse's
  migration makes this pack the source; no banned term on `neutral`; T8 over
  every vector.
- Scripted: the runtime's `renderHistoryView` builds DOM whose `outerHTML`
  equals the static HTML for every vector, except the "These checks ..." sentence
  of a `checked.where: page` input (a static page never says its checks ran in the
  browser), under the CSP test pages the
  emitter tests already use.
- Goldens for Steven's gate on [334]: one page per caller, at 390px, 1280px
  and print, rendered from the vectors.

## 9. Release and the callers' items

The view ships in the next viewer release (`ts/vX` and `go/vX`, per
RELEASING.md). The TypeScript view and `history-view.iife.js` ship first,
since the mesh console needs them first; the Go twin may follow in the next
release, held to the same vectors. Each caller then moves in its own item and deletes its own
renderer:

- actionstate-muse: `history page` draws through `historyview.Render`;
  delete the template in `history_page.go` and the `history.page.*` words the
  view now owns.
- Mesh-LLM/capsules-plugin: the saved History page draws through the view;
  the route adds the node's sharing settings; the verifier returns each
  checkpoint's anchor and signature status (today it gives `{size, time}`
  and stops at the first failure); and the "same Cut at" export is explained
  (answered by #281: each side of an exchange gets its own checkpoint).
- evidence-network/loop: the Goose History page draws through the view: the
  agent's deals as rows, its checkpoints as `chain`, and the node's advertised
  policy as `sharing`.
- The callers that sent `kind: "checkpoint"` (the mesh console, the Goose
  card) pin a runtime and move in their own items: they now send exchange
  rows (or `rows_shared: false`) and `chain`. The directory key mark is filled
  by the plugin (Mesh-LLM/capsules-plugin#443).

None touches the Devcon S08 image (capsules 0.1.10).

## 10. Doors

- The input contract, `history-view/v0`, is frozen once released.
  Engineering's call; Sherlock2 confirms it carries no product meaning and,
  as a neutral viewer contract, stays inside the neutrality boundary.
- The words, Muse-sourced and new, and the neutral forms: Sherlock2, under
  the wording delegation. Product words live in the caller's overlay, never
  in this repository.
- The "What this node shares" lines are Steven's own text from [334]; the
  off-state lines in section 5 are new copy for Sherlock2.
- The look follows the Muse History card ([207] mock). If review changes
  that, Steven sees it before the build.

## 11. The card page (capsule-viewer#384)

Status: built for #384 (Steven, 2026-11-25: one History view, yours and
their card by perspective, machine and .html forms; RECORDED means
checkpointed), with Sherlock2's answers on the open points
(Buzz message 92cd3346f2982f3630699fd0c56e98ff4ff54a773b4dc478fd0b80a1b4b14fbe (channel 0d760ea3-529d-4dec-b309-24184967f8e0, thread 0614ef5a39648aaf8b77d64801310f234657fdefc5c6f90c20c9e6016c04d0a8)
and her correction on the seller's name,
Buzz message 1623c8d3ad4192d9736caae6bc470fd910460714e9375f634ec1294ec0e8573d (channel 0d760ea3-529d-4dec-b309-24184967f8e0, thread 0614ef5a39648aaf8b77d64801310f234657fdefc5c6f90c20c9e6016c04d0a8)).

**One object, two forms.** A deal page that carries `machine` is a card
page, drawn from the signed object itself, in the x-deal-v1 receipt's look
(#382): header and tags, a plain top line, the stamp row, "Is this record
intact?", "Check it yourself", "What this does not prove", and the footer.
The machine form is that object: the page offers its exact bytes as the
download ("Download card") and the `capsulectl verify --bundle <file>` line
with the answer to expect. The .html form adds nothing the object or the
holder's own book does not carry.

```json
{
  "view": "history-view/v0", "kind": "deal", "surface": "neutral",
  "reader": "owner", "holder": {"name": "Maya"}, "audience": {"kind": "private"},
  "built_at": "2026-11-27T03:15:00Z",
  "checked": {"where": "builder", "by": "capsulectl verify"},
  "rows": [], "checks": [],
  "machine": {
    "file": "maya-history-card.json",
    "text": "<the card bundle's canonical JSON>",
    "verify": {
      "verdict": "VALID", "bundle_digest": "<64 hex>",
      "checks": {"producer_signatures": "pass", "interval_coverage": "pass",
                 "graph_closure": "pass", "per_record_membership": "pass",
                 "checkpoint": "pass", "witnesses": "pass"},
      "witness": {"by": "Action State's witness", "at": "2026-11-27T03:13:00Z"}
    }
  },
  "deals": {
    "deal-301": {
      "item": "200 conference badges",
      "amount": {"value": "1000000", "assetCode": "BTC", "assetScale": 11},
      "recorded": {"state": "passed", "at": "2026-11-27T03:12:00Z"},
      "time_stamped": {"state": "passed", "by": "Action State's witness", "at": "2026-11-27T03:13:00Z"},
      "countersigned": {"state": "not_checked"},
      "receipt": "maya-receipt-deal-301.html"
    }
  },
  "sample": 0
}
```

- `page: "deals"` (#843, the holder's own page only) draws the owner's deals page
  of section 13, unchanged, from this card instead of from a rows input: one row
  per deal the card counts, plus each deal the holder's record marks `sample`
  (shown, not counted), newest first, ruled deals grouped first. Each row's side,
  line and amount are worded from the card's own term results with the card
  page's words, and its result (what the counts, tiles and headline count) is
  worked out by one rule over every term row of both sides (`ts/src/history-deal-result.ts`),
  which no order of the rows can change. First match wins: (1) no row the holder owes:
  cannot be judged. (2) a ruled row of the holder's with value not met, or with a remedy
  not honoured: ruled against the holder. (3) none of the holder's rows ruled and a ruled
  row of theirs not met: ruled for the holder (Sherlock2). (4) an agreed or uncontested
  row of the holder's not met: not met. A deal is in doubt when a row of the holder's, or
  of theirs unless a row of theirs is ruled met, is in dispute, in disagreement, has no
  statement, or is waiting and not met (SH 11.3 reads every row of the deal). (5) an unmet
  row of the holder's still `agreed_so_far` while the deal is not in doubt: not met.
  (6) a row of the holder's still open (`agreed_so_far`, `in_dispute`, `in_disagreement`,
  `waiting`, `not_due`): open. (7) in doubt through their rows: open. (8) a holder row with
  no statement or not reached: cannot be judged. (9) else met. A ruling on their term
  settles that term only, and is always said: "Ruled: their side's term met" as the row's
  line (or beside the main line of a deal ruled for or against the holder), and "Ruled:
  their side's term not met" beside the result unless it is the main line itself (the deal
  ruled for the holder); a met deal beside their ruling not met says the holder's own
  ruling as its line, not "every term ended as met"; beneath their ruling met the holder's own line while (6) holds. The
  row's other line gives the reason for the result above it and never a final word the
  result does not carry: a not-met deal says the term that decided it (no dispute line), an
  open one says why it is open (a term in dispute or in disagreement of either side, else
  the card's open key; an unmet `agreed_so_far` term is not said as not met). Every
  line names its term by a fixed order of the rows, so the row reads the same whatever
  order the card lists them in. The main line
  of a deal ruled against or for the holder is its highest-ranked ruling (a remedy not
  honoured, then due, then made, then none; not met before met), said as the ruling gave it
  and then its remedy. A /1 or /2 card with no term rows says its own outcome. A card
  capsulectl verify did not pass draws the page's failed state ("capsulectl verify
  accepted this card" failed) and no rows, as the card page does. A counted deal carries
  the card's witness unless the holder's own record of it says otherwise (or the entry says
  no witness time), and each check that ran names `checked.by` and the page's time.
  `ts/test/history-deal-result.test.ts` enumerates every combination of up to two rows per
  side in every order; `ts/test/history-view-card-owner-result.test.ts` renders them and
  checks each row's `data-result`, the counts and the lines.
  The owner-only deal members come from the holder's record, never from the card, so
  `machine.text` carries none of them: `counterparty`; `other_side`, which must cite
  the deal's own record (its first 16 characters); `opened_at` with `last_at`;
  `sample`; and `live`, the holder's own report being ahead of a card that still
  reads the holder's own term as not due, drawn as its own line "Since this card
  was signed, your records say: ...", never in the counts. The page also takes
  the rows page's `holder.site`, `holder.demo`, `disputes`, `share` and a
  `deal_report` check. The page offers the card page's own download button
  ("Download your private card"), byte for byte from `machine.text` (Sherlock2,
  #843), so the owner can still save the signed card. A card input without
  `page` is the card page of this section, unchanged.
- `machine.text` is the card bundle as capsulectl wrote it, in canonical JSON
  (RFC 8785). `verify` is capsulectl verify's own answer on that bundle. The
  view takes the SHA-256 of `text` and refuses the page unless it is
  `verify.bundle_digest`, so one bundle's answer is never drawn beside another
  bundle. The view verifies no signature.
- The counts are the card's own `outcomes` tally (and `not_counted`'s
  `no_witness_time`, "waiting for a time-stamp"), never computed by the view,
  so whatever the card counts (shop_preauth purchases included, #372) is what
  the page says (#2422 H5, Sherlock's ruling, option 1: the headline and every
  metric are the signed file's own totals, so a person and an agent reading the
  download reach the same numbers; nothing is computed with sample deals taken
  out). The headline names its numerator and its denominator, "1 of 11 counted
  deals met their terms, 5 didn't go as agreed, 5 not final yet." (the holder's
  own card says "not met"), and ends "Limited history: fewer than 10 counted
  deals." where fewer than 10 are counted (#2422 H1; the threshold is the
  viewer's, not the file's), with "As <name> reported." under it. The text a
  host prints (`historyCountsLine`) keeps the older count words ("1 deal, 1
  didn't go as agreed"; evidencebook-skills#272 item 4, Sherlock2's u704 and
  u706, #937). A card someone was sent also says plainly that it counts
  outcomes and roles as separate totals, so it cannot say which outcomes were as
  a seller and which as a buyer (#2422 H2; the role by outcome split is
  agent-action-capsule#505). Where the page's input marks sample deals
  (`sample`, and optionally `sample_outcomes`), the page draws one persistent
  "Includes sample data" label and one separately labelled line: "10 of these
  11 deals are sample data. The signed file does not mark which." where the
  input gives a valid split, and "This history may include sample data. The
  signed file does not mark which deals." where it gives a bare count (the
  demo cannot say the samples are still in the card's window). That line is
  the only number the download does not hold, and `test/history-view-card-parity.test.ts`
  recomputes every other drawn number from the downloaded card.
- A `standard_history/5` card (SH §14, #1063) is read the same way: every deal
  in the window is counted, and the headline says "N deals in the window" (an
  empty window says "No deals in the window.", never "No deals yet.", because a
  /5 page can show deals outside the window). Under the counts the page draws
  the card's own `shop_preauth` figure, "Shop purchases paid up front: N of M
  counted deals. That is how the holder's records say each deal was paid;
  nobody else checked it.", at 0 too; the holder's own page says "your
  records" in place of "the holder's records". The figure is the whole card's,
  so it is drawn beside sample deals too, as every figure is the file's. A /5 card whose
  `in_window.not_counted` is not 0, or that otherwise fails the card's own
  check, is refused with "its standard_history/5 card does not pass the card's
  own check", even when `verify` says VALID, because `verify` does not read the
  History extension. A deal outside the window is marked "Not counted: outside
  the window."; before /5, a shop purchase the card leaves out is marked "Not
  counted: a shop purchase paid up front." (#1352). The bundle module's page marks
  the same rows with the same words, from the same reading; under /1 it does so only
  when the card's window passed its check against the policy's (#1403).
- **The Countersigned stamp** on a card whose bundle and deals carry no
  countersignature reads "No countersignature in this card"; "Not checked here" is
  for one the card carries and nobody checked. The stamp always shows, and Checks
  has no Countersigned row when there is none (Sherlock2 on #1378).
- **Your History** (`reader: owner`, `audience: private`): the holder's own
  copy, whose `x-standard-history/v0` block carries the deal entries (AAC SH
  §5.2, §11.2). One row per entry, newest first: bought or sold, the item, the
  row's top line from its term results (the receipt's words where the meaning
  is the same), the amount, when it was agreed, each side's term result, "Their
  signed agreement is in your records." when the entry's `happened` is
  `stamped_by_both`, the stamp row and a link to that deal's receipt page.
- **Their History** (`reader: recipient`, `audience: shared`): the card the
  holder sent, counts only: no rows and no per-deal stamps (Q3, Sherlock2's PM
  answer: a sent card is counts only). It wears the seal its counts give as the
  owner's card does, drawn small (44 px) below the figures, away from the headline
  (#2422 H8), and never over "Every deal went as agreed" where fewer than 10 deals
  are counted ("Met so far: limited history", #2422 H1), and the three card-level stamps (Ethan's
  order of 2026-12-01, "where is the seal?!!", which replaces Q3's "no seal").
  Its closing is one short paragraph inside the Checks card; the trust line and
  its gloss sit in Technical details. An object carrying deal entries is refused on
  this page, so a counts-only page can never embed or offer private entries.
  The card read is the record the bundle's `root` names (the first record when
  the bundle has no `root`); a `root` that names no record is refused. The
  seal's words ("Didn't go as agreed") show above the count line on a card
  that verified, not only to a screen reader (capsule-viewer#910; the holder's
  own card keeps them for screen readers). The counted tile reads "Deal counted" for one deal
  and "Deals counted" for any other count (capsule-viewer#911). On a phone (480 px and narrower) a check row's state
  sits under the check's name, so the name never breaks mid-word
  (capsule-viewer#912).
- **Received disputes on Their History** (capsule-viewer#900): under "As
  <name> reported." the page says the card's own `disputes.received` tally (AAC
  SH §5.4: disputes on the holder's counted deals that the holder key did not
  raise, each outcome what the resolution found for the holder) in one line,
  read from the card and never computed: "Disputes received from other parties,
  across all counted deals: 1 (1 ruled against Kestrelwick Badge Works)." Each outcome
  the tally counts follows in the parentheses, only when it is not zero, the
  adverse one first: ruled against, still open, ruled for, split, no finding,
  withdrawn; with no name for the holder it says "them". The line names no deal
  count ("of N deals"): one deal can carry several disputes, and it ends "These
  are separate tallies in the signed file: one deal can carry several disputes,
  and this page does not match disputes to deals." (#2422 H3), so a count of deals
  that met their terms and a ruling against the holder can both stand. Sample
  deals do not change the line: it is the file's tally, drawn whole (#2422 H4,
  samples are labelled, not subtracted), and only when the card counts a
  received dispute. A card with no received disputes, a card that did not
  verify and the holder's own page draw no line;
  on a sent card that verified, a `disputes` that is there but is not a tally
  refuses the page rather than reading as none (its `by_forum`, which is not
  drawn, must count the same disputes). The module page (a card opened through
  the page host) draws the same line where it draws the counts and its own
  signature check passed: a card drawn without a signature says no disputes.

  **The card's own tallies (#2449 H9).** Under the disputes line the card page draws
  what the signed file already counts: how the counted deals were recorded
  (`happened`: stamped by both sides, receipt only, neither stamped nor receipted, each of the
  counted deals); the remedies on the deals that did not go as agreed
  (`remedied` and `not_honoured`, each of the `did_not_hold` count, SH 11.8);
  and the value bands, one row per currency and tenfold range (a decade's
  range is 10^d to under 10^(d+1) units, SH 5.3), the deals with no recorded amount
  (`unpriced`, /2 on) on a row apart and never as a band. Each count sits beside its own
  total and carries its pointer into the file; the range and the currency are
  marked too, and the page's parity test recomputes each from the saved JSON. A tally the card does not carry, or that does not agree
  with the card's `outcomes` (SH 4), is not drawn; sample deals do not change
  any of them. Where the page's own record is the source, it says so: the
  partial-stamp steps and the Checks summary read "(from this page's own record)",
  and a page that marks sample deals labels "Limited history" beside "Includes
  sample data", with no new number. The card's signature, witness and
  countersignature stamps are the compact evidence-status line's rows (#2449 H7):
  one title, "Evidence status", and the line's classes from `core-strip.ts`.
  Steven's ruling A (Buzz
  `Buzz message 18647cbc433f378c4d75990269fd58113741677b51fa425287cb8547d2d76fce (channel 0d760ea3-529d-4dec-b309-24184967f8e0, thread 1a21b06dc17be95594e8c119c37f611407f4591545b0ba8559c15fc89840a36e)`,
  action-state-ops 8719518b) on Sherlock2's PM recommendation and words: the
  counts are already signed in the card the holder chose to send, so a page a
  buyer reads or forwards does not hide a ruling the card carries, and Q3's
  counts-only holds. `disputes.raised` is left out on purpose: it records the
  holder's own actions, not a signal about the holder (Sherlock2,
  `Buzz message 91d1168898fc60065d23e5f0af8faba09fd2683c2d787da429e857a32c786c2c (channel 0d760ea3-529d-4dec-b309-24184967f8e0, thread 1a21b06dc17be95594e8c119c37f611407f4591545b0ba8559c15fc89840a36e)`);
  `by_forum` is not drawn either. Sherlock2 confirmed the words
  (`Buzz message 9e3cfee86203cbfcf08dfec728fd924b800768a5a97293914d71f0b1f2c88042 (channel 0d760ea3-529d-4dec-b309-24184967f8e0, thread 31c72ac9d110d7c2df7d72cb35acefa32b39ca9dbab084095fb5cddf53f794d4)`,
  ops u571; Steven's ruling A is ops u568).
- `deals` (Your History only) adds, per entry id, what the entry does not carry
  and the holder's own book does: the agreement's `terms.item`, its agreed
  amount (AAC SH §5.2 names the entry's amount the agreed amount, but the
  one producer of /3 cards, evidencebook's capsulectl, fills it with the value
  band's floor until its design Q15 rules: `deal_standard_history3.go`
  `bandAmount`; so a /3 entry's amount is said as "from … (its value band)"
  when the holder's book gives no amount), the stamp slots and the receipt page's
  file name. An id that is not an entry of the object is refused. The other
  side's name is not drawn: no sealed record holds it yet (evidencebook#1031),
  and a key id is never shown as a name.
- `sample` is how many of the card's deals are sample history the operator
  made, said once.

**A row's top line and seal.** A deal entry carries no settlement facts, so a
row says only what its term results support: "Ruled: your side's term not met"
(with its remedy), "In dispute before the adjudicator", "The two sides'
statements differ", "Not met: …" for a term both sides or one uncontested side
say was not met, "Went as agreed: both sides say every term was met", "Nothing
is due yet", "No term has come due", else a line that names why it is open ("Waiting for the other side",
"Still open to dispute", "Waiting for a statement", "Some terms are not due
yet", "Some terms never came due"; "Not final yet" is a count label only, #597); a /1 or /2 entry's
outcome otherwise ("Not final, and this card does not say why" when it is undecided). The harbour seal (the design's shapes, `go/receipt/seal-shapes.json`, the one list the
receipt draws too; decorative and said in words) is drawn in two moods (#677, Sherlock2): "Didn't go as agreed" on a row
with a final not-met ruling, as the receipt draws it, and Done ("Recorded as settled, and both sides say the same") on a
row of the owner's own page whose terms are all agreed and met and whose deal entry in `input.deals` carries `settle`,
the holder's settle record by its capsule id and the SHA-256 of that record (`{"record": …, "digest": …}`, optional,
additive, supplied by Muse; a sent card carries none, so a card someone was sent never draws Done). The page checks only
the shape of `settle` (a non-empty record id, a lower-case SHA-256 digest), never the digest against the record, so the seal
says what the row carries, not a checked fact. The receipt's words for the same mood begin "Done:"; History's read "Recorded
as settled, and both sides say the same" only because the T8 word ban covers History's strings. The owner page's hero seal and the receipt also draw
"Waiting" (#690, Steven; Sherlock2's rule): see the owner page below. A History row draws only the two moods above. A page
with no mood to read (no real deal, a deal with no stated result) draws no seal.

**Stamps (#481).** Each row draws three round stamps, in this order: Both sides
signed, Witnessed, Countersigned (Steven's three circles; RECORDED is no longer a
stamp). Both sides signed reads the row's `happened` (`stamped_by_both`: their signed
agreement is among the holder's records) and, like the trust line's "Confirmed by
them", only when the card's signature, links and record-membership checks passed;
without them it reads "Not checked here". The page does not check that agreement
itself, so a pass is a ring marked "Reported, not checked here" (a screen-reader
text), never a filled disc (page verification §3). Witnessed
fills from the `time_stamped` slot (the witness and its time). Countersigned fills
only from a countersignature checked on that deal's bundle; the other side's half of
the deal is never drawn as Countersigned. A slot that covers part of the deal's steps
(`through`) says "... through step k of n" and is a ring, never drawn filled. A
stamp that was not checked is a dashed outline whose "Not checked here" is said to
a screen reader only; the page says once, beside its Checks legend (on a node page,
under the summary pills, in the trust section, since the note names the Agent Action
Capsule verifier and #556 V5 keeps tool names out of the page above it), what "not checked here" means and how to get it checked,
and a trust row in that state leads with its mark alone (#601). Both
sides signed, when their agreement is not in the holder's records, reads "No signed
agreement from the other side in your records". The deal and exchange rows of
the other History pages draw the same three stamps (#657). A shared card wears the round SHARED stamp beside its tag ("Copy made for you").

**Who reported the witness check** (#1235). On a card someone was sent, the
Checks row "Witnessed", when the witness check passed, reads "reported by
{checked.by}, not checked here": the input's own name, as written, since the
page did not run that check and cannot confirm who did. A name with
nothing visible, or with a direction control character, names nobody: the row
keeps "reported, not checked here". The holder's own card,
the other rows and a failed card (which has no Checks block) are unchanged.

**The reader's own verifier** (#872 item 3, Sherlock2). A caller that builds a
received card's page for the reader whose own agent ran the checks sets
`checked.readers_own: true` (only with `reader: "recipient"`, never `false`).
The signature and witness rows that passed then read "your verifier's answer"
and count as passed, as on the holder's own page; a failed or unrun check is
unchanged. Without it the card keeps "reported by {checked.by}".

**About this file** (#1352) names the card's format ("History card, format 3")
and shortens the signing key; each raw value is under a closed "Full value".

**The signature.** "Who signed this card" says what a signature shows only
when capsulectl verify reported the signature check passed; otherwise it says
the check failed or was not reported. "Is this record intact?" reads "No" when
any check it lists failed, the outside time-stamp included.

**Times.** The static page (TypeScript or Go) draws every time in UTC and says
"Times are in UTC."; `renderHistoryView` rewrites each `time[data-time]` into
the reader's zone and says "Times are in your time zone." (pass
`{localTime: false}` to keep UTC). Pages without card times are unchanged.

**Layout order** (#448): the top line, then the rows' facts, then the proof
and the caveats ("What this does not prove"), then "Technical details" (the
card token, the signing key, the fingerprint and the deal ids), collapsed.

**Tests.** `vectors/history-view/make_cards.py` writes the card vectors (small
synthetic bundles; the cards and entries are AAC's /3 vector
`outcomes-from-rows` and the real /1 fixture `person-own`) and
`fill_card_reasons.mjs` their refusal reasons; both twins are held to the
goldens and reasons. `ts/test/history-view-card.test.ts` takes real
capsulectl bundles with their real verify output, a changed bundle, the
download's bytes, caller text in markup, the reader's zone, and the seal and
words shared with the receipt.


## 12. The History view as a presentation module (capsule-viewer#478)

Status: built for #478, the receipt view-model note's section 7 row 8
(`docs/design/receipt-view-model.md`).

**What it reads.** `historyViewModule` (`ts/src/history-view-module.ts`,
manifest `capsuleviewer.history-view/v0`) is a presentation module: the runtime
hands it the verified context of an `x-standard-history/v0` bundle, and it reads
the card itself. Its reading (`ts/src/standard-history-card.ts`) is the Python
module-slot History card's (`src/capsule_viewer/static/standard_history_card.js`):
the verification gate, the block's closed shape, the card as the root record's
disclosed `agent_input`, and the card's SH 4 to 6, 11 and 12 check, with the
states `unverified`, `unreadable`, `refused` and `card`. Then, in the Python
module's order, the card's signature (`readerCardSignature`; a failure is the
state `signature_failed`), the snapshot's witness under the reader's own list
(`readerAnchorWitness`; a block checkpoint that is not its anchor's makes the
block `unreadable`) and the card statements' registration (`readerCardRegistered`).
`test/history-view-module-parity.test.ts` and `test/history-view-module.test.ts`
hold both steps to the Python module on every committed bundle, every AAC /1, /3
and /4 vector and each refusal branch.

**The view model is the JSON.** `buildModel` returns plain JSON whose values are
`{value, src}`, the receipt view model's `Sourced` (receipt-view-model.md
section 2): `{record, path}` points into the root record (`/key_id`,
`/timestamp`) or, under `/agent_input`, into the card it discloses; `{bundle}`
into the `x-standard-history/v0` block (its `as_of`, each deal entry);
`{checked}` names a check this page ran (`card_check`, `signature`,
`anchor_witness`, `card_registered`, `membership`). Every member of a standard
card is in the model, sourced, even those the page does not draw, since an agent
answers from the JSON (PRD v1.3 section 3, H1). `historyViewModelJson` is that
JSON for a page writer to save beside the page (H3); the page draws only from
the model, so the parsed JSON draws the same page.

On the bundle module page the card's own checks sit inside the page's one Technical details section (#693).

**What it draws.** The card anatomy of section 11, placed in the host's regions:
L0 the counts (and, on the holder's own copy, the rows), L1 "Who signed this
card" (from the page's own signature check) and "What this does not prove", L2
"Which checks ran" (the card's six properties as this page checked them, what
the block does not carry, the witness and registration lines) and the
technical details. The core runtime draws the page's title, the verification
section and the bundle's download, so the module draws no "Is this record
intact?", no download and no footer. A card made for the reader (not their own
copy, #707) opens under its own header: "History card" (the sealed card names no
one; a name comes only from the reader's own record on the builder's input path),
"Copy made for you" and the card's key in the receipt's short form, "Signed by key
…c6b5" where this page's own signature check passed and "Names key …c6b5 as its
signer" otherwise; the holder's own copy draws no header. The builder's input path
draws the same for a card someone was sent (`reader: recipient`) whose `holder` is
absent or `{}`: "History card", "Copy made for you" and the key line, "Signed by key
<short key>" only where the verifier's signature check passed (the card page's "Who
signed this card" says the same). With `holder.name` the page is "History · <name>" as
before and its key line says the key signed the card and that the signed card does not carry
the name, which is this page's own record (#2422 H6); the holder's own page (`reader: owner`) is always named.
A card someone was sent may instead carry `holder.listed_name`, the name the holder's own
listing gives (#923, u705 (PM)): it changes the heading, to "History · <name>
(name from its listing, not checked)" (`card.title.listed`; a product caller words its
source through its overlay, such as the ARD demo's "name from its ARD listing"), and "As
its holder reported." stays. With it the caller may also pass `holder.listed_key`, the key
the listing names in full (64 hex), as the caller read it from the listing, never from the
card (#1090); the viewer fetches and verifies no listing. The line is in the past tense because the page
outlives the run (#706) and a listing can change its key. Where the card's signature check
passed and that key equals the card's full signing key, the key line reads "Signed by key
<short key>, the key <name>'s listing named when this card was received" (`card.module.signer.listed`; the ARD demo's
overlay says "ARD listing"); otherwise the key line is unchanged. The caller passes it only where the card's
signer is the key the listing names; with only a listed name the page still draws
"History card" where its signature check failed, `holder.name` wins wherever both are given, and the holder's own
page refuses it. A named card's key line says the key signed it and that the signed card does not carry the
name, which is this page's own record (#2422 H6). Sample deals are one labelled line, not a tile (#2422 H4). A row has no stamps: the
holder's book is not in the bundle. No sealed record names the holder
(evidencebook#1031), so the lines that name one have nameless variants. The
module inserts the view's stylesheet once per page; its manifest pins it
(`executable.style_sha256`), and a page that registers the module adds that
pin to its `style-src`, as for any module's stylesheets.

**Shipping.** Exported from the package and from the browser runtime
(`EvidenceGraph.historyViewModule`), not registered by default: it reads the
same bundles as the Python module, so one registry holds one of them. The
shaped-input entry points (`historyViewHtml`, `renderHistoryView`) keep their
contract and goldens for loop's 0.17.0 copy and the ARD demo's 0.27.2 copy.

**Not here.** The Python History card also draws size bands, roles, raised
disputes and disputes by forum (a sent card's received disputes are drawn, as
above), the not-counted tallies and a reader witness-list editor. Whether capsulectl's
page (receipt-view-model.md PR 10) drops them or the anatomy grows first is
Steven's call through Sherlock2 before PR 10 merges.

## 13. The owner's deals page (capsule-viewer#681, Steven's History v5 mock)

An owner page (`reader: owner`, not a node) whose rows say what happened, that
is, at least one row carries `sample` or `result`, draws the v5 layout; rows
that carry neither draw the plain list above, unchanged.

Order: header `History · <name>` with the private-copy tag; the as-of bar; one
outcome card (the seal, the headline, the one line about sample deals when there
are any, the tiles, the three badges); "Your deals"; "How you can trust this
history"; the closing line; the zone line.

- **Headline and tiles** count the real rows (`sample` absent) by `result`:
  "1 deal: ruled against you", "3 deals: 1 ruled against you,
  1 still open, 1 can't be judged from the record"; the first tile is "Deals". There is one count, no "this run"
  (#706). Only when sample rows exist, one short line under the headline says so: "Plus 10 sample deals, listed below
  and not counted". The real rows say an outcome only when every one names its `result`; otherwise the page gives
  the count alone ("1 deal"). The hero's seal reads only the real rows (#690): it frowns ("Didn't go as agreed")
  when any is `ruled_not_met`; else it is Waiting ("Still open: not every deal is settled yet") when any is `open` or `not_met`
  with no ruling; else no seal when any is `not_evaluable`; else Done ("Every deal went as agreed") when every one is `met` or
  `ruled_for_holder`. `met` means closed as agreed, the dispute window over; a deal still open to dispute arrives as `open`.
  A ruled deal's own line opens (#685): "Your side recorded the ruling against you." (or "for you"), the record's
  short id, "Other side signed the agreement · <time>, by their clock" when the row's `both_sides_signed` passed with
  a time, and the receipt link only when the row names a `receipt`. A trust row that passed, or is reported to have, also says what it does not prove.
  The hero's Done rests on `result`, not on a per-row `settle`. A card that leaves deals out (the holder's records hold a deal the card does
  not count, or one it counts by an older state, evidencebook#2597) is marked by the producer with `incomplete: true`
  (only on the deals page from a card, only `true`): the headline then says "N deals on this card: …" ("No deals on
  this card yet" with none counted, also with no rows), and Done is not drawn; Waiting and "Didn't go as agreed" stay.
  The producer says why in its own line at the top. Optional members of the owner page (#692, Sherlock2's door confirmation; Ethan: the viewer writes every
  word, so each carries raw data only; each is refused on any other page, and without it nothing is drawn):
  `holder.site` (the site's address) with `holder.demo` (true only when the producer says it is a demo; the page
  never infers it) draws the seller card, "<name> (you)" over "<site> · demo site, nothing proves who runs it" (without
  `demo`, "<site> · nothing proves who runs it"); `disputes` (`open`, `decided`, whole numbers, counted from this
  book's dispute records: open = no ruling yet, decided = ruled) draws the "Disputes open" tile; `share.href` (a
  relative path or an http(s) address, never a script or data link) draws "Make a card you can share" and its line,
  the builder's own separate card page being what it opens; a row's `value_band` (`currency`, `decade`: the book's
  own band, the power of ten of the floor in the asset's own unit, BTC down to -11) draws "<floor> tier" ("1 sat
  tier", "1,000 sat tier", "$10 tier", "100 msat tier") with the band in its tip, and is sent instead of the row's
  `amount`, never beside it. An owner row carries its exact `amount`, or the band's floor with `amount_is_floor: true` where the book holds only the band; `value_band` is for pages other people see
  (Sherlock2, #713 step 8). A row's optional `counterparty` is the other side's display name, or its key reference where it
  has none: it is drawn on the row's first line ("Sold · Aldermoss Badge Works · <time>"), only on the owner's own page, never on a
  sample row, and the shareable card made from the page never carries it (a page that is not the owner's refuses the member,
  like the other owner-only ones above).
- **Deals**: rows that are `ruled_not_met` first and marked red, then those that
  are `ruled_for_holder` (the adjudicator violet, not green: the deal still did not go as
  agreed), then the rest, sample rows included, in the caller's order; a sample row is a row of the same list, marked "sample"
  and never counted. A row's own line is its `result` in the page's words (the row's
  `outcome` stays beneath it as the caller's plain words). `result` is this
  side's row only, so the page never says "on both sides"; it says "Buyer's side:
  not met" (or "Seller's side", seen from the buyer) only from a row's
  `other_side` (`side`, `result` of `met` or `not_met`, `record`: the other
  side's own statement held in this book, never the ruling; drawn only when `record` is one of the page's rows'
  records), and says nothing about the other side without it (#692).
- **Badges** read the slots as before: `both_sides_signed` is the other party's
  signature on the agreement; `second_signature` is a real countersigner
  (`by`, `at`), and where none signed the badge reads "○ not checked here",
  never a count of rows. A book countersigned for some deals only (evidencebook-skills#641) keeps the state "✓ passed" when the
  check passes and says the count: the badge reads "Countersigned ✓ 1 of 2" and its checklist line "✓ passed · Another key
  also signed 1 of 2 deals: checked by your verifier at <time>. The other deal wasn't signed by another key." (Sherlock2's sentence, with "has no countersignature" reworded because the neutral word gate bans that stem); a book
  where none is countersigned stays "○ none · 0 of 2". A check the builder ran is "◐ reported, not checked
  here", never a tick.
- **Coverage**: the layout draws no per-row stamps, so a slot that covers only
  part of a deal's steps ("Witnessed through step 2 of 4") or failed is said
  row by row above the checklist; the badge still counts it whole. A row's last
  step is drawn when it differs from its opening. A `picked` selection keeps its
  own page (the two members are refused there).
- **Checklist**: "How you can trust this history" lists each check as a title
  with a small grey line (state, how many rows, what it does not prove), folds
  the sealed records into one row, names no tool, and counts each check once (the
  badge rows stand for the checks they read) as "✓ N of this page's checks
  passed · ○ N not checked here · N failed"; a reported check counts under not
  checked here. Where a check the builder ran names who ran it and when, it
  counts as passed and the line reads "✓ N checks passed · ○ N not checked · N
  failed" (never "of this page's checks", which the page did not run), the footer
  says "The page shows its answer; it did not re-check by itself." and drops "could
  not check" (#692, Sherlock2: this supersedes #681 condition 1).
- **Times** are in the reader's own zone, named, wherever the page runs a
  script, in the sentences too (D1, #556; Sherlock2, #681); the no-script page
  says UTC and says so in its last line.

