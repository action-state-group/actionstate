# Sealed report size (evidencebook#2102)

Status: Codex converged (e7b8907ce); Sherlock confirmed the size plan and wording (Buzz ff0cba5f) and Steven ruled yes on layer one's content (Buzz 086e422fe924), written in below. No code before the updated note is confirmed.

## Problem

The sealed EU AI Act report of one day of tau2 airline data (50 conversations)
is a 13.9 MB page (issue measurement); the quickstart reproduces 11.94 MB with
capsulectl v0.1.18 and the mock judge (`examples/quickstart/RUNBOOK.md` steps 6, 7
and 9, a fresh `HOME`). Done when (issue): under 3 MB uncompressed, still verifying
offline; one count unit per view and the page opens on Summary; no horizontal
overflow at 393 px; a case fetched by Evidence Request verifies against the
page's digest.

## Measured (the 11.94 MB page, `eu-report/report.html`)

| Part | Bytes | What it is |
|---|---|---|
| `extensions["evidencebook/payloads"]` | 7.69 MB | 50 case bundles, each base64 of a 116 KB JSON bundle |
| inside each case bundle | 67 KB records, 38 KB `completeness_certificate` (35 KB of it `memberships`: one inclusion proof per record, 45 records), 1.8 KB checkpoint, 8 KB disclosures | 50 cases: 1.75 MB are membership maps, of which 1.31 MB are the inclusion proofs |
| `disclosures` (Result) | 2.06 MB | 1,800 claims; the same `x-judge-pin` appears 397 times |
| top-level `records`, `completeness_certificate` | 0.14 MB, 0.09 MB | |
| inlined viewer JS | 1.80 MB | keeps the page offline |
| page text, styles | about 0.1 MB | |

## Owners (read from code)

- Payload encoding is `base64.RawURLEncoding` of each payload, keyed by digest, in
  capsule-evidence `go/store/bundle.go:444`, decoded and hashed at `:1089`
  (pin `v0.8.2-0.20261217072428-48aa8c2feae3`). The viewer's JS verifier reads the
  same string form. Changing it changes the bundle format: capsule-evidence and
  capsule-viewer, not `report/`.
- Per-record `memberships` come from the completeness certificate, produced by
  agent-action-capsule's bundle package (`bundle/producer.go:490`, `bundle/bundle.go:475,677`
  at v0.31.0) through capsule-evidence (`store/bundle_producer.go:248`,
  `substrate_cll.go:496`), and capsule-evidence reads sequence coordinates from them
  at `bundle.go:1040`; agent-action-capsule is an implementation owner. The certificate already carries one `range_proof` per case;
  dropping per-record proofs changes what the verifier accepts, so it is a
  capsule-evidence change with a spec question for agent-action-capsule.
- Whether a report page carries case bundles at all is evidencebook's:
  `report/caseset.go:425-523` requires each listed case's `case_bundle` to be
  carried and checks it with `CheckCaseBundle`. This is the only part that
  `report/` owns alone.
- Open on Summary, one count unit per view and the 393 px overflow are the
  capsule-viewer renderer's (live lane cv-viewer-batch-1217 holds `go/receipt`).

## Size arithmetic

Result disclosure, measured by JSON key (bytes, 1,800 claims): `evidence` 731 K,
`digest` 479 K, `presentation` 463 K, `x-gate` 277 K, `x-judge-pin` 216 K (397
copies of 545 bytes; the issue's 1.1 MB estimate does not hold for this build),
`declared_by` 132 K. Per-record membership maps are 1.75 MB for 50 cases, of which
the inclusion proofs themselves are 1.31 MB (Codex measurement; moot under the chosen plan, which carries no per-record proofs for unselected cases).

The viewer (1.80 MB) plus the Result disclosure (2.06 MB) is 3.86 MB before any
case bundle:

| Change | Page after |
|---|---|
| today | 11.94 MB |
| payloads as JSON, not base64 | about 10.0 MB |
| and per-record proofs removed (1.31 MB) | about 8.7 MB |
| no case bundles in the page (two layers; the two steps above are then moot) | about 4.25 MB |
| and the judge pin named once (216 K) | about 4.03 MB |

The two-layer page plus the pin change is therefore not under 3 MB (about
4.03 MB). Measured on the reproduced page, option (a) of the choices below does:
the sealed JSON without case bundles is 2,294,814 bytes, 114,030 deflated
(level 9), 152,040 as base64. The page would be the viewer (1.80 MB) plus about
0.15 MB plus the page shell, about 2.1 MB, with the sealed Result JSON
byte-identical, so no judge-pin change and no spec review. Deflating the carried
cases as well (all 50, 1.95 MB deflated, 2.6 MB base64) gives about 4.5 MB, so
packing alone does not meet the target: the two layers are both needed.

Choices considered: (a) lossless page-level packing: the sealed JSON embedded
deflated, inflated by the viewer before verification (owner capsule-viewer;
inflating happens before the digest check, so the verified bytes are the sealed
bytes); (b) a smaller or shared viewer (1.80 MB); (c) changing the sealed Result's
repeated per-claim fields, a sealed format change that goes through spec review.
Packing needs matching changes in capsule-viewer, because the viewer loads the
JSON synchronously (`emitter/shell.html:504-510` in v0.41.0) and the Go extractor
recognizes only the existing loader forms (`emitter/extract.go:76-104`), which
`report/seal.go:282-290` depends on. So the design specifies one packed form with
a browser decoder (awaits inflation before rendering) and the same decoder in the
Go extractor, an inflated-size bound, and tests: a packed page seals and verifies,
a corrupted packed block fails closed, an oversized one is refused, and a legacy
unpacked page still verifies. Chosen: two layers plus (a). (b) and (c), the judge pin included, are not needed for
the target and are dropped from this issue's first steps.

## Proposal: two layers

1. Layer one (the page): the Result, counts, one digest per case (the
   `case_bundle` record id and `bundle_digest`), the outer checkpoint only, and the
   full case bundles of the selected cases (below). The 50 case-log
   checkpoints live inside the case bundles; those of unselected cases are not on
   the page and their verification is deferred to retrieval. It gets its own named
   verification result, "Summary verified", never "Verified". Page line (Sherlock's
   wording): "Summary verified: the holder's signature, the case list, and each
   finding's link to its records. A case's records and its period coverage are
   checked only when you fetch that case." (superseded by the lines under "Carried versus fetched" below). Case coverage and source days need the case
   records (`report/caseset.go:495-498,916-943` fail today when a payload is
   missing); for an unselected case they read "not checked until the case is
   fetched", never "passed".
2. Layer two (a case): every case not on the page is fetched by Evidence Request.
   The page says: "Each case can be requested from the holder with an Evidence
   Request. A case that has not been fetched shows as not checked." The auditor
   checks the fetched payload against its payload commitment, then runs
   `CheckCaseBundle` (`report/caseset.go`) with the authenticated statement and the
   independently obtained holder key, then the case set's source-time check
   (`CheckCaseSet`, `report/caseset.go:445-453`). `bundle_digest` excludes
   countersignatures and differs from the payload commitment, so digest equality
   alone is not the check. The holder must keep the case bundles and answer
   requests. For the public demo pages ASG is the holder; the owner of the
   endpoint that keeps answering is not named yet and is an open item for the
   coordinator before any demo page ships.

### Which cases go on the page (Steven chose option (a), Buzz 27b0ce18210c; Sherlock's record f5499faa8177)

Layer one carries the full case bundle (with the conversation text,
`--payloads selected`, which Steven turned on for public pages) of the examples
chosen **per rule**, not of every case with an unmet requirement: for each rule
(requirement) that some case did not meet, 1 case that failed it; and for each rule
where one exists, 1 case that met it. The examples are deduped across rules, so a
case that serves several rules is carried once. Every other case is listed by id on
the page and fetched with an Evidence Request. The page stays under
3,000,000 bytes: past that the budget step below drops examples, and the build refuses
only when the base page alone reaches it.

Selection rule (deterministic, so the same data gives the same page): the pairs
to cover are (rule, `not_met`) and (rule, `met`) for every rule that has one; the
carried set is built greedily, each step taking the case that covers the most
uncovered pairs, ties broken by the smaller decoded bundle (its length in bytes after base64 decoding, not its compressed size), then by case id (byte order); it stops when
every pair is covered. A case with `not_evaluable` or `out_of_scope` verdicts is never
shown as an example of a rule it did not meet or fail. The number of carried cases
is at most the number of pairs, and usually far fewer because cases overlap.

Measured on the reproduced page (mock judge, so its verdicts are placeholders;
50 cases, 36 rules): 18 pairs to cover (9 rules with a failing case, 9 with a met
case); the greedy rule carries 4 cases (a simpler pick of the first case by id per
pair carries 8). Size with the sealed JSON unchanged: a case with its text is about
155 KB packed (310 KB decoded) and the base (viewer, Result, shell) about 2.1 MB,
so 4 cases are about 2.7 MB, and the simpler pick's 8 cases would be about 3.37 MB, which the build would
refuse; hence the greedy rule. The headers-only page of the first measurement
(`--payloads none`) is 11.94 MB and its cases are 49 KB packed.

Base64 versus JSON, one case measured (Sherlock's request): carrying a case as a
JSON object instead of a base64 string in the page JSON deflates 1.72 times smaller
(116,012 bytes as a base64 string, 67,255 as a JSON object, for one 310 KB decoded
case; over all 50 cases 155 KB against 90 KB per case as base64-armoured packed
data), not the 4 times hoped for, because most of a case bundle is signatures and
digests. It would roughly double the number of cases that fit, but it changes the
bundle's payload format (capsule-evidence and the viewer's verifier), so it is not in
the first steps; the selection rule above fits the mock page without it.

Budget step (Sherlock, Buzz 5f563c8c257b): the margin is thin (4 cases is about
2.7 MB against 3.0 MB on the mock judge with 9 + 9 pairs; a real day can have up to
36 + 36), and a refusal would leave the auditor with no page. So when the greedy
cover would reach 3,000,000 bytes or more, the build instead takes the `not_met`
pairs first (rule order, smallest case), then the `met` pairs, adding a case only
while the page stays under 3,000,000 bytes, and every rule left uncovered is named in
the case-set notice (`notice.case-set.no-example.failed` for a rule no carried case
shows failed, `notice.case-set.no-example.passed` for one no carried case shows met,
each ending "Ask the holder for one with an Evidence Request"). The build refuses only when the base page alone is
3,000,000 bytes or more. This stays inside option (a): the examples are still per
rule, and none is silently dropped; the page names each one not carried.

Case selection is checked by tests: every available (rule, verdict) pair, `not_met` and
`met` alike, including rules that have only one of the two, has a carried case; a
tie between candidates is resolved by decoded size, then case id; a case is carried once; the rule is stable under input order; and the
refusal at 3,000,000 bytes, equality included.

**Open item: who keeps the Evidence Request endpoint answering.** Every case not
carried is fetched from the holder; for the public demo pages ASG is the holder.
The owner of that endpoint is not named, and must be named and the endpoint
running before any demo page ships. The coordinator names it; this issue's PRs do
not ship a page that points to an endpoint no one owns.

Carried versus fetched: a carried case is checked offline with `CheckCaseBundle`
and the period check, and the page shows its own result; an unselected case shows
"not checked until fetched". Tests cover both statuses. The page lines therefore
read: "Summary verified: the holder's signature, the case list, and each finding's
link to its records. The cases carried on this page are also checked here: their
records and period coverage. Any other case is checked only when you fetch it." and
"Each case not carried here can be requested from the holder with an Evidence
Request. A case that has not been fetched shows as not checked." Sherlock confirms
these lines.

Not yet done: the viewer change that reads packed blocks, and the place
`report/` records which cases are carried (the Result already lists every case's
`case_bundle`; carried versus not is the page's payload map).

## Viewer change (evidencebook `report/viewer/go/emitter`: `emitter.go`, `presentation.go`, `extract.go`)

Built as `Options.Pack` / `OfflineOptions.Pack` (evidencebook#2102; the viewer now lives in this repository, so there is no separate capsule-viewer PR). The Go emitter substitutes the packed data element and loader on the shell's own text, so `shell.html`, its TypeScript twin and every existing golden are unchanged; the page's bootstrap runs once the loader's promise resolves and the page shows a fixed refusal when it rejects. Measured on `week-bundle.json` in headless Chrome 155 from `file://`: the packed page's `#app` DOM equals the unpacked page's. `report/go` selects packing after a viewer release and pin bump.

One packed form for the page's embedded JSON, no change to the sealed bytes:

- Form: the existing JSON loader block holds, instead of the JSON text, a block
  marked packed (a distinct `type`/marker so legacy pages are unmistakable) whose
  content is the base64 of the raw-deflate (RFC 1951) of the UTF-8 JSON text.
- Browser (`shell.html`, loader at `:504-510` in v0.41.0): detect the marker,
  decode base64, inflate with `DecompressionStream("deflate-raw")`, await the result
  before parsing and rendering, then continue exactly as for an unpacked page. The
  verifier sees the inflated bytes, identical to what was sealed. An inflated size
  over a bound (64 MiB, matching capsulectl's bundle limit) fails closed with a
  visible error; a corrupt block fails closed.
- Go (`extract.go`, forms at `:76-104`): recognize the same marker, inflate with
  the same bound, return the same JSON bytes, so `report check` and seal
  (`report/seal.go:282-290`) work on packed pages. An unpacked page is extracted
  as before.
- Who packs: the emitter (`go/emitter/emitter.go:223-227,297-315`, which
  `report/report.go:653` calls) gets an opt-in packing option that `report.Build`
  selects once the pinned viewer reads the form; the default stays unpacked.
- Trailing data: the browser rejects trailing bytes after the deflate stream, but
  Go's `flate` reader ignores them, so the Go extractor must require complete input
  consumption; a shared test feeds both decoders a block with trailing bytes and
  both refuse.
- Tests (viewer): packed round trip is byte-identical to the unpacked JSON; a
  legacy page still verifies; a corrupt block and an oversized block fail closed;
  the DOM snapshot of a packed page equals that of the same page unpacked.
- Separately in the viewer (the same renderer lane): open on Summary, one count unit
  per view, and no horizontal overflow at 393 px.

## Failure modes and tests

- A legacy base64 bundle still verifies.
- A corrupt or missing proof fails.
- A fetched case whose digest differs from the page's is refused.
- An unavailable case shows as not fetched, never as passed.
- The summary-only page verifies offline.
- Size: a 50-case EU page is under 3 MB uncompressed.
- Fresh page opens on Summary; each view uses one count unit (DOM assertions).
- A successful Evidence Request retrieval, end to end, verifies against the page.
- A fetched case is also run through the case set's source-time check (`CheckCaseSet`, `report/caseset.go:445-453`) before period coverage is reported; an otherwise valid case outside the signed period is refused.
- Wrong holder key, wrong root and incomplete interval on a fetched case are refused.
- Horizontal overflow asserted by script (`scrollWidth <= clientWidth`) at 393 and 1280, beside screenshots.

## Out of scope

The site rebuild with payloads (Steven's em-site lane), the auditor period-report
format, any release.

## Questions for review

- Is "layer one verifies offline without case records" a weaker claim than
  today's "verifies offline", and does Steven's wording for the page need to say so?
- Does the holder's obligation to keep case bundles belong in the page's text?
