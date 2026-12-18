# Sealed report size (evidencebook#2102)

Status: draft for Codex and Sherlock convergence. No code before it converges.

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
the inclusion proofs themselves are 1.31 MB (Codex measurement, to be re-checked).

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
   `case_bundle` record id and `bundle_digest`) and the outer checkpoint only. The 50 case-log
   checkpoints live inside the case bundles and are not on the page; their
   verification is deferred to retrieval (the measured 2.1 MB has none of them). It gets its own
   named verification result, "summary verified": the holder key obtained
   independently, the signed case-set entries and the claim-to-record bindings. It
   does not check case coverage or source days, which need the case records
   (`report/caseset.go:495-498,916-943` fail today when a payload is missing); those
   are reported as "not checked until the case is fetched", never as passed.
2. Layer two (a case): the holder keeps the case bundles and answers an Evidence
   Request; the auditor checks the fetched payload against its payload commitment,
   then runs `CheckCaseBundle` (`report/caseset.go`) with the authenticated
   statement and the independently obtained holder key. `bundle_digest` excludes
   countersignatures and differs from the payload commitment, so digest equality
   alone is not the check.
   The page shows a case that has not been fetched as "not fetched", never as
   passed. The holder must keep case bundles available (issue open question).

First in-format steps (JSON payloads, one proof per case) are format changes in
capsule-evidence and the viewer; they are worth doing only if the two-layer page
keeps a carried-cases mode (the archival copy). They are not needed for the target
and are deferred until the owners agree.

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
- No horizontal overflow at 393 and 1280 px, headless Chrome screenshots.

## Out of scope

The site rebuild with payloads (Steven's em-site lane), the auditor period-report
format, any release.

## Questions for review

- Is "layer one verifies offline without case records" a weaker claim than
  today's "verifies offline", and does Steven's wording for the page need to say so?
- Does the holder's obligation to keep case bundles belong in the page's text?
