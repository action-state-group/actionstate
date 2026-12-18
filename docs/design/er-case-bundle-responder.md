# Fetching a case the sealed report page does not carry (evidencebook#2125)

Status: draft for review (Codex, then Sherlock's what). No build before it converges.

Read with [sealed-report-size.md](sealed-report-size.md) (#2102), whose layer two this
note builds: "every case not on the page is fetched by Evidence Request", and whose
open item says no page may point to an endpoint no one owns.

## Problem

A sealed report page carries only the example cases. Every other case is listed by
its `case_bundle` record id. A case bundle is the payload of that record in the
holder's own book (`report/caseset.go:28-31`); the record's header commits the
payload by SHA-256 of the held bytes, which is a different digest from the bundle's
own `bundle_digest` (`report/caseset.go:78-90`). An auditor who wants one of those
cases has nothing to ask today: no responder returns a case bundle's bytes.

Done when (#2125 and the lane brief): a named owner; a responder that serves a case
bundle by the id the page names; an auditor's fetch that passes the
payload-commitment check and `CheckCaseBundle` against the page; tests for a carried
case, a fetched case and an unknown id; the page's fetch line pointing at it; and a
hand run of one fetch from a sealed EU day page.

## What exists (checked)

| Role | What | Gap |
|---|---|---|
| Request shape | Evidence Request -04 (agent-action-capsule `spec/draft-mih-agent-evidence-request-04.md`), "Subject": form `record` is "the single record identified by this digest"; "Coverage": `expected_pin` pins a separately obtained anchor | none: the page's case_bundle id is a record digest, the page's outer checkpoint is the anchor |
| What an answer may carry | -04 "The Artifact Response": the artifact "MAY be an Evidence Bundle ... or any other artifact"; "Derivation-Scoped Disclosure" names a **full** tier, "the raw evidence, where the requester's role requires the whole record" | none: carrying the payload needs no spec change |
| Book responder | capsule-evidence `go/store` `Respond`, reached by `capsulectl book respond` (`capsulectl/internal/book/book.go:1536`). `case_bundle` is servable (`interop_respond.go`, `neverServed` excludes only `evidence_request_answered`, disclosure and policy records) | a `record` answer carries the capsule preimage and its inclusion proof only (`go/store/interop_artifact.go:179-200`), never the payload; registered derivations project header fields only (`interop_artifact.go:377-400`). So no answer can carry the bytes today |
| Authorization | the store's gate: a stranger is answered only what the stranger tier lists, by subject form (`interop_respond.go:493-537`) | listing `record` for strangers would open every servable record whose id a caller knows, not only published cases. `RespondOptions` has no per-record hook (`interop_respond.go:223-256`) |
| Size | a case_bundle payload stays within `MaxReplyBytes`, 8 MiB (`go/store/request_limits.go:30-41`); a case is about 310 KB decoded (sealed-report-size.md) | none |
| HTTP carriage | client: `capsulectl http ask` (capsule-evidence `capsulectl/cli/httpask.go`). Server: only `examples/ard/hosted/evidence_http.py`, which runs `deal respond` and answers `full_history` only | no book-profile server |
| Deal nodes | Mesh-LLM/capsules-plugin `crates/evidence-plugin/src/evidence_answer.rs` answers Evidence Requests in-process for deal nodes | not a book holder |
| The check | `report.CheckCaseBundle` (`report/caseset.go:509`) checks one bundle against its statement | `CheckCaseSet` (`:352`) records a finding for every listed case not carried (`:434`), so it cannot pass a page with omitted cases as it stands |

## Options for delivering the bytes

1. **The store answers a `record` subject at the full tier with the record and its
   payload** (recommended). Its artifact is an Evidence Bundle of that one record at
   the pinned anchor: the record, its payload, and the inclusion proof to the anchor.
   The requester verifies it offline with the reader every bundle already goes through
   (`VerifyBundle`). Owner: capsule-evidence (`go/store`). It fits -04 as written.
2. **Content-addressed fetch outside Evidence Request**: a GET by payload commitment.
   Integrity holds without a signature, because the page already commits the payload.
   Rejected: there is no signed answer and no signed refusal, so a holder that
   withholds a case leaves no record. -04 "The Three-State Discipline" is what lets an
   auditor tell "refused" from "never answered". The page's wording, which Sherlock
   confirmed in #2102, says each case "can be requested from the holder with an
   Evidence Request".
3. **A registered derivation that projects the payload.** Rejected: derivations
   declare header fields (`interop_artifact.go:377-400`). Making a payload a "field"
   would bend the derivation contract to do what option 1 does directly.
4. **Carry every case on the page.** Rejected by #2102's 3 MB target.
5. **Do nothing.** Then no examples-only page can ship (#2125, last line).

## Who may fetch a case

A case bundle carried with `--payloads selected` holds the conversation text, and
Steven turned that on for public pages (sealed-report-size.md, "Which cases go on the
page"). The proposal: **anyone may fetch a case_bundle record listed by a case set
whose Result the holder sealed as a report page in the same book; nothing else is
opened by this.** The predicate is read from the book (the page seal written by
`report seal`, `capsulectl/internal/book/report_seal.go:90-100`, and the case_set
record it covers), so no second list is kept.

Any other record, an unpublished case bundle, or a private record is refused exactly
as an unknown id is: `policy_declined` under the uniform refusal policy, the default.
Who may read the conversation text of an uncarried case is a product rule and is
**Sherlock's what to confirm**.

The store needs a per-record hook for this: for example, a `RespondOptions` member
that names the record ids opened to every requester at the full tier. evidencebook
fills it from the predicate. Owner: capsule-evidence. Its exact form is that change's
design.

## The fetch, end to end

1. The page gives, for an uncarried case: the case_bundle record id, the holder's
   endpoint, and the outer checkpoint the page verified under the holder's key.
2. The auditor sends `{"subject":{"record":"<case_bundle id>"},"coverage":{"expected_pin":"<outer checkpoint digest>"},"nonce":"..."}`.
3. The holder's responder answers with a signed envelope (-04 "The Artifact Response")
   whose artifact is the one-record bundle (option 1), or with a signed refusal.
4. The auditor checks, in order:
   - the envelope against the request bytes it sent (request digest), the holder key
     it obtained independently of the reply, the anchor (the pinned checkpoint) and
     the proofs, reusing the book's existing reply verification (the
     `request --response` path, `capsulectl/internal/book/book.go:1483-1484`);
   - the bundle with `VerifyBundle`;
   - that the record in it is the case_bundle id asked for, with the same header the
     page carries;
   - the payload against the header's payload commitment;
   - `CheckCaseBundle` with the page's case_set entry for that case (`case`, `log_id`,
     `entries`, `root`), the case_bundle statement and the holder key;
   - the period check the set applies (`report/caseset.go:445-453`).
5. It reports one line per case: carried and checked here, fetched and checked,
   fetched and failed (with the finding), refused (with the reason), or not checked.
   A failure on any step is never shown as a pass. A case not fetched stays "not
   checked", and no line claims coverage of the whole set.

Step 4's case checks need `report/` to check **one** case against a verified page
without failing on the others. That means a per-case entry point beside `CheckCaseSet`,
which `CheckCaseSet` itself then calls for each carried case, so the logic lives in
one place. `report/` is held by eb-1293-deal-report-move until it merges, and the page
side is eb-2102-report-size's. The entry point's shape is agreed with both before the
build.

## Where it runs and who keeps it answering

- **The command the holder runs.** A book holder serves the Evidence Request HTTP
  binding (-04 "HTTP API": the manifest at `/.well-known/evidence-manifest`, one
  request URL) over its book's `Respond`, through one new `capsulectl book` verb.
  Proposal: `capsulectl book serve`.
  - Alternative: generalize `examples/ard/hosted/evidence_http.py` to book profiles.
    It is Python built around the ARD sellers' shared book, deal profiles and Cloud
    Run, so a book holder running the quickstart would inherit a demo host.
  - The verb is the smaller, reusable piece. If capsule-evidence's maintainers prefer
    the server beside the client (`capsulectl http serve` next to `http ask`), it
    moves there; the coordinator routes that choice.
- **The command the auditor runs.** `capsulectl book report fetch --page <page.html>
  --case <id>|--all`. It runs step 4 above and prints step 5's lines. It needs no
  book of its own: it signs nothing and seals nothing.
- **The page's fetch line** names that command and the holder's endpoint. A page is
  sealed with an endpoint only when the holder passes one (`--fetch-endpoint <URL>`).
  Without one, the line says the holder has not published an endpoint, so a page
  never points to nothing.
- **For ASG's public demo pages, ASG is the holder.** The proposed operational owner
  is Ethan's engineering team, running the verb in the existing hosted deploy
  (`hosted-sellers-deploy.yml`, the `fluxxom` project; `examples/ard/hosted/DEPLOY.md`)
  under the same approval environment. Public hosting needs Steven's yes and is
  outside this issue. No demo page carries a fetch endpoint until that deployment
  answers. The coordinator names the owner.

## What is built where

| Part | Repository | Lane |
|---|---|---|
| full-tier `record` answer (the one-record bundle) and the per-record open hook | capsule-evidence `go/store` | a separate brief the coordinator starts; evidencebook moves its pin after the change lands |
| the published-case predicate, `book serve`, `book report fetch` | evidencebook `capsulectl/internal/book` | this lane |
| the per-case check entry point | evidencebook `report/` | this lane, after eb-1293 merges, agreed with it |
| the page's fetch line and `--fetch-endpoint` | evidencebook page side | eb-2102-report-size, using the command this lane ships |
| the public deployment | the hosted deploy | needs Steven; outside #2125 |

## Failure modes and tests

Go tests in `capsulectl/internal/book`, over a book that seals a case set and a page
with at least two omitted cases:

- A carried case is checked offline with no fetch.
- One omitted case is fetched over `book serve` and passes every step of 4; the other
  omitted case stays "not checked", and no complete-coverage line appears.
- The bytes the auditor checks are the sealed payload bytes, read back through the
  real responder, not a test double.
- An id the page does not list is refused before resolution, `policy_declined` under
  uniform and `not_authorized` under specific, the same as a protected record.
- An id the page lists that the book does not hold, with a resolvable anchor, is
  `policy_declined` under uniform and `no_such_subject` under specific.
- Each of these is refused, and none is shown as passed: a tampered payload
  (commitment mismatch), a substituted envelope (request digest), a wrong pin, an
  invalid signature, a wrong holder key, a wrong root, an incomplete interval, and a
  case outside the period.
- An unrelated record, an unpublished case bundle and a private record in the same
  book are each refused without revealing that they exist.
- The fetch line appears on a page sealed with `--fetch-endpoint` and is absent
  (with its "no endpoint" line) without it.
- The hand run: the standing tester, on an examples-only EU day page from the page
  lane, runs `book serve` as the holder and `book report fetch` as the auditor for
  one omitted case, from a fresh setup at the pinned version.

## Questions for review

- Sherlock: is "anyone may fetch a case of a page the holder sealed" the right
  audience for the conversation text, or should fetching need an identified requester?
- Sherlock: the fetch line's wording when the holder published no endpoint.
- Codex: is a one-record Evidence Bundle the right artifact for the full tier, or
  should the artifact be the payload with the preimage and the proof as verification
  material?
