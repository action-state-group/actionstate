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
| inside each case bundle | 67 KB records, 38 KB `completeness_certificate` (35 KB of it `memberships`: one inclusion proof per record, 45 records), 1.8 KB checkpoint, 8 KB disclosures | 50 cases: 1.75 MB are per-record inclusion proofs |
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
  capsule-evidence (`store/bundle_producer.go:248`, `substrate_cll.go:496`) and read
  at `bundle.go:1040`. The certificate already carries one `range_proof` per case;
  dropping per-record proofs changes what the verifier accepts, so it is a
  capsule-evidence change with a spec question for agent-action-capsule.
- Whether a report page carries case bundles at all is evidencebook's:
  `report/caseset.go:425-523` requires each listed case's `case_bundle` to be
  carried and checks it with `CheckCaseBundle`. This is the only part that
  `report/` owns alone.
- Open on Summary, one count unit per view and the 393 px overflow are the
  capsule-viewer renderer's (live lane cv-viewer-batch-1217 holds `go/receipt`).

## Size arithmetic

The viewer (1.80 MB) plus the Result disclosure (2.06 MB) is 3.86 MB before any
case bundle, so the two cheap in-format steps cannot reach 3 MB:

| Change | Page after |
|---|---|
| today | 11.94 MB |
| payloads as JSON, not base64 (about 4/3 smaller) | about 10.0 MB |
| and one range proof per case, no per-record proofs | about 8.3 MB |
| no case bundles in the page (two layers; JSON and proof steps then moot) | about 4.25 MB |
| and the judge pin named once (about 1.1 MB) | about 3.15 MB |

So the target needs the two-layer page and the judge-pin change, and even then
the page is about 0.15 MB over 3 MB: the design must find that remainder (other
repeated text in the 2.06 MB of disclosures, which this note has not yet
broken down, or a smaller viewer). The judge-pin change
changes the sealed result format and goes through spec review (and Steven) first.
A smaller or shared viewer would also count and is not in this issue.

## Proposal: two layers

1. Layer one (the page): the Result, counts, one digest per case (the
   `case_bundle` record id and `bundle_digest`) and the log checkpoint the cases
   sit under. It verifies offline: signatures, checkpoint, the Result's claims
   against the case digests. It does not check a case's records.
2. Layer two (a case): the holder keeps the case bundles and answers an Evidence
   Request; the auditor verifies the fetched bundle against the digest on the page.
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
- No horizontal overflow at 393 and 1280 px, headless Chrome screenshots.

## Out of scope

The site rebuild with payloads (Steven's em-site lane), the auditor period-report
format, any release.

## Questions for review

- Is "layer one verifies offline without case records" a weaker claim than
  today's "verifies offline", and does Steven's wording for the page need to say so?
- Does the holder's obligation to keep case bundles belong in the page's text?
