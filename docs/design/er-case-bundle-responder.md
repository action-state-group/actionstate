# Fetching a case the sealed report page does not carry (evidencebook#2125)

Status: Codex converged (21c47eda7). Sherlock confirmed the what, with the conditions written in below (recorded in https://github.com/action-state-group/evidencebook/pull/2126#issuecomment-7841662424). Ethan decided that his team operates the public demo endpoint, with a rate limit, deployed by us on the hosted deploy: it is the `cases` service, `examples/ard/hosted/DEPLOY.md` 10 and `DESIGN.md` 10. `record_payload/1` is registered in Evidence Request -05 (agent-action-capsule PR 1033) and implemented in capsule-evidence go/v0.10.0 (PR 1015); `book serve` and `book report fetch` are built in `report/go/internal/book` (evidencebook#2125).

Read with [sealed-report-size.md](sealed-report-size.md) (#2102), whose layer two this
note builds: "every case not on the page is fetched by Evidence Request", and whose
open item says no page may point to an endpoint no one owns.

## Problem

A sealed report page carries only the example cases. Every other case is listed by
its `case_bundle` record id. A case bundle is the payload of that record in the
holder's own book (`report/go/caseset.go:28-31`); the record's header commits the
payload by SHA-256 of the held bytes, which is a different digest from the bundle's
own `bundle_digest` (`report/go/caseset.go:78-90`). An auditor who wants one of those
cases has nothing to ask today: no responder returns a case bundle's bytes.

Done when (#2125 and the lane brief): a named owner; a responder that serves a case
bundle by the id the page names; an auditor's fetch that passes the payload-commitment
check and `CheckCaseBundle` against the page; tests for a carried case, a fetched case
and an unknown id; the page's fetch line pointing at it; and a hand run of one fetch
from a sealed EU day page.

## What exists (checked)

| Role | What | Gap |
|---|---|---|
| Request shape | Evidence Request -04 (agent-action-capsule `spec/draft-mih-agent-evidence-request-04.md`), "Subject": form `record` is "the single record identified by this digest"; "Coverage": `expected_pin` pins a separately obtained anchor; "Derivation": a registered token or the digest of a definition asks a different question over the same subject | no registered derivation returns a record's payload (the "Evidence Request Derivations" registry holds only `history_card/1` and `/2`) |
| Caller invariance | -04 "Caller Invariance": the same subject under the same anchor "MUST yield a byte-identical evidence artifact" for every granted requester; requests that differ in `derivation` ask different questions | authorization may only allow or deny; it may not change what a `record` answer carries |
| Book responder | capsule-evidence `go/store` `Respond`, reached by `capsulectl book respond` (`report/go/internal/book/book.go:1536`). `case_bundle` is servable (`interop_respond.go`, `neverServed` excludes only `evidence_request_answered`, disclosure and policy records) | a `record` answer carries the capsule preimage and its inclusion proof only (`go/store/interop_artifact.go:179-200`); registered derivations project header fields only (`interop_artifact.go:377-400`). No answer carries the payload |
| Reply verification | the requester's `record` check requires the subject digest to equal the artifact digest and proves that digest's inclusion (`go/store/request.go:571-602`); it runs inside `RecordResponse`, which needs a book holding the request and appends the reply (`request.go:246-287`) | a payload artifact has a different digest from its record, so it needs its own verification procedure; an auditor with no book has no entry point |
| Authorization | the store's gate: a stranger is answered only what the stranger tier lists, by subject form (`interop_respond.go:493-537`) | listing `record` for strangers would open every servable record whose id a caller knows. `RespondOptions` has no per-record hook (`interop_respond.go:223-256`) |
| Size | a case_bundle payload is at most `MaxReplyBytes` minus 128 KiB (`report/go/internal/book/caseset.go:46-52`); a reply is at most 8 MiB (`go/store/request_limits.go:30-34,83-84`); JSON carries bytes as base64url (-04 "Values") | a payload over about 5.9 MiB cannot fit an 8 MiB JSON reply. Measured cases are about 310 KB (sealed-report-size.md) |
| HTTP carriage | client: `capsulectl http ask` (capsule-evidence `capsulectl/cli/httpask.go`, with its URL checks). Server: only `examples/ard/hosted/evidence_http.py`, which runs `deal respond` and answers `full_history` only | no book-profile server |
| Deal nodes | Mesh-LLM/capsules-plugin `crates/evidence-plugin/src/evidence_answer.rs` answers Evidence Requests in-process for deal nodes | not a book holder |
| The check | `report.CheckCaseBundle(st, payload, key)` (`report/go/caseset.go:509`) checks one bundle against its statement; `checkCaseBundleRecord` (`:485-500`) checks the set entry against the statement | `CheckCaseSet` (`:352`) records a finding for every listed case not carried (`:434`), so it cannot pass a page with omitted cases as it stands |
| Page seal | `capsulectl book report build --seal` (`report/go/internal/book/report.go:364`) writes a page_seal record of `{page_digest, bundle_digest, result_root}` (`report/go/seal.go:30-34,87-107`) | a seal says the holder made the page, not that the holder published it |

## Delivering the bytes: a payload derivation over a `record` subject

The request asks a different question from a plain `record`, so caller invariance
holds: `{"profile":"<the evidence-interop revision that registers it>","subject":{"record":"<case_bundle id>"},"derivation":"record_payload/1","coverage":{"expected_pin":"<anchor>"}}`.
The profile is named explicitly. A request without one asks for `evidence-interop/0`
(agent-action-capsule `go/evidencerequest/request.go:16,395-397`), and under /0 the
book sends `policy_declined`, never `capacity_exceeded`, for its limits
(`go/store/interop_respond.go:409-420`).

- **Artifact:** the record's payload bytes, exactly as held. Its digest is the
  payload commitment the record's header names. That is what the page already lists,
  so there is no re-encoding and no second wrapper.
- **Verification material:** the record's capsule preimage, the anchor checkpoint and
  the inclusion proof of the record under it.
- **The header comes from the page.** A record the book seals itself (`Append`, as
  `report/go/internal/book/caseset.go:332` seals a case_bundle) commits its header as
  the capsule's `agent_input_digest` and does not embed it. Only a capsule sealed by
  its caller carries `evidence_record_header` (capsule-evidence `go/store/book.go:380-386,425-432`).
  So the requester takes the record's header from the page it already verified.
- **Requester's procedure:** check the envelope (request digest, signature, anchor =
  the pinned checkpoint), then:
  - the preimage's digest is the subject;
  - that digest is included under the checkpoint;
  - the page's header for the record is the one the preimage commits (its canonical
    digest equals `agent_input_digest`, or it equals the carried
    `evidence_record_header`);
  - that header names exactly one payload commitment;
  - the artifact's SHA-256 is that commitment.
  The existing `record` procedure (`request.go:571-602`) stays as it is.
- **Same answer for everyone:** for one record and anchor, every granted requester gets
  the same bytes. Authorization decides only grant or refuse.
- **Payload gone:** a record whose payload the holder no longer holds is refused. A
  reply is never an artifact missing its bytes.

This was a **spec gap**, now closed: -04 registered no derivation for a payload, and -05 registers `record_payload/1`. -04 itself would
allow a definition-by-digest derivation that declares the evidence it reads
("Derivation", "Derivation-Scoped Disclosure"). The header-fields-only limit is the
store's (`go/store/interop_derivation.go:127`, `interop_artifact.go:377-400`).
Registration is still the proposal, because an auditor's tool must know the
verification procedure above, which a definition digest does not carry. The
registration declares what it discloses, the payload bytes, and its verification
material (-04 "Evidence Request Derivations"). It is an agent-action-capsule addition. The responder and a verifier with no
book are capsule-evidence's (`RespondOptions.OpenPayloads`,
`VerifyRecordPayloadReply`). Its profile is provisional: the store registers it
under `evidence-interop/1`, which the store's manifest already lists, but the
manifest does not list the derivation yet (capsule-evidence#1019), so `book serve`'s
manifest names it.

Options considered and rejected:

- **Changing what a plain `record` answer carries for some callers.** It breaks caller
  invariance.
- **Changing it for every caller.** It changes an existing answer that current clients
  verify by `subject == artifact digest`.
- **A one-record Evidence Bundle as the artifact.** Its digest is neither the record id
  nor the payload commitment, so it needs a new procedure anyway and wraps the bytes
  twice.
- **A GET by payload commitment outside Evidence Request.** Integrity would hold,
  because the page commits the payload. But it gives no signed answer and no signed
  refusal, so "the holder refused" and "the holder never answered" could not be told
  apart (-04 "The Three-State Discipline"). The page wording Sherlock confirmed in
  #2102 also promises an Evidence Request.
- **Carrying every case on the page.** #2102's 3 MB target rules it out.
- **Doing nothing.** Then no examples-only page can ship (#2125, last line).

## Who may fetch a case

A case carried with `--payloads selected` holds the conversation text, and Steven
turned that on for public pages (sealed-report-size.md, "Which cases go on the page").
The proposal:

- **The holder chooses the pages it publishes,** by naming them when it starts the
  responder (`book serve --page <page.html>`, repeatable). A seal alone opens nothing,
  so a privately sealed page in the same book stays closed.
- **What a named page opens:** the responder checks each named page against the book's
  page_seal records (the `report check` path). From the sealed Result root, it follows
  the cited case_set to the case_bundle ids it lists. The allowed set is computed from
  the book and the named pages, so no second list of cases is kept.
- **What is granted:** only `record_payload/1` over a `record` subject whose id is in
  that set, to any requester. No other derivation, subject form or record is granted
  this way.
- **Existing rules still win:** records the store never serves, private records, conduct
  packs (`interop_respond.go:240-246,879-892`), the strangers' budget and the refusal
  policy still apply. An id outside the set is refused exactly as an unknown id is.
- **The store hook:** a `RespondOptions` member naming the record ids opened, at what
  derivation. Its exact form is capsule-evidence's design.

**Sherlock confirmed:** anyone may fetch, for pages the holder names. A self-made key
identifies nobody, so requiring a signature would add no protection. Steven may
override this. Two conditions:

- **The holder is told what naming a page opens.** `book serve`'s `--page` help and its
  start output say, with the count: "Anyone who can reach this endpoint can fetch all N
  cases this page lists, including the conversation text of cases sealed with it."
- **A case sealed with `--payloads none` is served with its text still withheld.** The
  artifact is the case bundle exactly as sealed, so its records keep their payloads
  withheld. A test checks this.

The Mesh rule that unsigned askers get no record bodies is unchanged. It covers peers,
not pages a holder chose to publish.

## The auditor's fetch, end to end

1. **Trust the page first.** The auditor names the page and the holder's two public
   keys, obtained independently of the page.
   - The book signs checkpoints and replies with separate keys
     (`report/go/internal/book/book.go:177-200`; capsule-evidence `interop_respond.go:438,736`,
     `request.go:247-249,301-326`).
   - So the command takes both: `--checkpoint-key` and `--responder-key`.
   - The command verifies the page's embedded bundle in full and its single Result
     root and citations, as `VerifyCaseSet` already does (`report/go/caseset.go:774-836`).
   - It runs the set-level checks: sorting, uniqueness, citations, and the person
     selection (`:418-460`).
   - Only then does it read a case's id, its set entry and the holder's endpoint.
     `--endpoint` overrides the page, and the endpoint passes the URL checks `http ask`
     applies.
2. **Ask.** The request above. `expected_pin` is the SHA-256 of the raw bytes of the
   signed outer checkpoint, the anchor digest the store uses (`go/store/interop_cll.go:82-87`).
3. **Check the reply** with the stateless verifier (capsule-evidence, above), against
   the request bytes sent, the key and the pin.
4. **Check the case.** The fetched bundles go to `VerifyCaseSet` in
   `CaseSetOptions.Fetched`, by case_bundle record id (`report/go/caseset.go`), which
   checks the whole set with them:
   - a fetched bundle must be the payload its record's signed commitment names, or the
     case is a finding;
   - then it is checked exactly as a carried case: the set entry matches the case_bundle
     statement, `CheckCaseBundle`, the person rule of a by-person set and the period check.
   Each case's line carries its own findings (`CaseLine.Findings`), so a fetch reports
   them per case; a finding no line shows fails the fetch on its own. The set is checked
   once before anything is sent (step 1), and a set with a finding of no one case is
   not fetched from. The logic stays in
   one place, the set check every page already runs.
5. **Report one line per case,** keeping -04's outcomes apart:

   | Line | When |
   |---|---|
   | carried, checked here | the case is on the page and passes the same case checks (step 4) |
   | carried, failed | the case is on the page but a case check failed, with the finding |
   | fetched, checked | the reply verified and every case check passed |
   | fetched, failed | the reply verified but a case check failed, with the finding |
   | reply failed verification | the envelope, the proof or the commitment did not check; this is not a refusal |
   | refused | a refusal whose signature verified and which binds the request, with its reason |
   | no answer | a transport error, an HTTP error or a timeout; never a refusal |
   | not checked | the auditor did not ask for this case (the page's own word for it) |

   A case not fetched is never shown as passed. No line claims the whole set is covered
   while any case is not checked.

The page side (rendering a page that leaves cases out, with its fetch line) is
eb-2102-report-size's.

## Size

The reply limit applies to the encoded reply, so the check has to count encoded bytes.

- **The responder** refuses with `capacity_exceeded` an answer whose encoded reply
  would exceed `MaxReplyBytes`.
- **The page build** (`report build`, page lane) refuses to leave a case off the page
  whose encoded reply would exceed it. Such a case must be carried, or the build
  refuses, so the page never lists a case nobody can fetch.
- **The limit:** the payload plus about four thirds for base64url, plus the preimage,
  proof and envelope, must stay under 8 MiB. That is about 5.9 MiB of payload.
  Measured cases are about 310 KB.

## Where it runs and who keeps it answering

- **The holder** runs `capsulectl book serve --page <page.html>... --listen <addr>
  --endpoint <origin>`, one new `capsulectl book` verb. It serves -04 "HTTP API": the manifest at
  `/.well-known/evidence-manifest` and one request URL, over its book's `Respond`. The manifest names
  that URL in full: `--endpoint` is the origin auditors reach, stated by the holder and never guessed.
  - Alternative: generalize `examples/ard/hosted/evidence_http.py`. It is Python built
    around the ARD sellers' shared book, deal profiles and Cloud Run, so a quickstart
    holder would inherit a demo host.
  - If capsule-evidence prefers the server beside its client (`capsulectl http serve`
    next to `http ask`), it moves there; the coordinator routes that choice.
- **The auditor** runs `capsulectl book report fetch --page <page.html> --checkpoint-key <key>
  --responder-key <key> [--endpoint <URL>] (--page-case <id> | --all)`, which carries out the
  steps above. It needs no book: it signs nothing and seals nothing.
- **The page's fetch line** names that command and the holder's endpoint, and only when
  the holder passes one at build (`--fetch-endpoint <URL>`).
- **Without an endpoint,** the page drops both "Each case not carried here can be
  requested from the holder with an Evidence Request" and the fetch line, and says
  instead (Sherlock's wording): "This page names no endpoint for fetching cases. To
  check a case not carried here, ask the holder for it. A case that has not been
  fetched shows as not checked." **Such a page is for local use only: it is not
  delivered as a public demo page** (#2125; sealed-report-size.md, the open item).
- **ASG's public demo pages:** ASG is the holder (Sherlock confirmed). The operator is
  Ethan's engineering team (Ethan's decision):
  `book serve` runs behind a rate-limited front as the `cases` service of the hosted deploy
  (`hosted-sellers-deploy.yml`, project `fluxxom`; `examples/ard/hosted/DEPLOY.md` 10, and
  `DESIGN.md` 10 for the limits and their cost), under the same approval environment. No
  demo page carries the endpoint until the deploy's verified fetch passes.

## What is built where

| Part | Repository | Lane |
|---|---|---|
| `record_payload/1`: registration and the verification procedure | agent-action-capsule spec | spec gap, through the coordinator (AAC spec gate) |
| the derivation's responder, the per-record open hook, the stateless reply verifier, the encoded-size refusal | capsule-evidence `go/store` | landed in go/v0.10.0, which `report/go` pins |
| the allowed set from named pages, `book serve`, `book report fetch` | evidencebook `report/go/internal/book` | this lane |
| the per-case check entry point and the "not carried" rule | evidencebook `report/go/caseset.go` | eb-2102-report-size (evidencebook PR 2173); fetch calls it |
| an exported `http ask` client, so fetch drops its copy of the URL rules | capsule-evidence `capsulectl/cli` | capsule-evidence#1021 |
| the fetch line, `--fetch-endpoint`, the build's fetchability check | evidencebook page side | eb-2102-report-size, with #2486, using what this lane ships |
| the public deployment and its rate limits | `examples/ard/hosted` (`cases.py`, the `cases` service) | this lane (#2125) |

## Failure modes and tests

Go tests in `report/go/internal/book` (`serve_test.go`, `fetch_test.go`), over a book
that seals a case set and a sealed page of it.

**Fetching:**

- A carried case is checked offline with no fetch. A carried case with an invalid inner
  bundle, or with a source outside the period, shows "carried, failed".
- A holder whose record and checkpoint keys differ. A wrong checkpoint key fails
  before any request is sent; a wrong responder key fails reply verification.
- One omitted case, fetched over `book serve`, passes every step. The other omitted
  case shows "not checked", and no complete-coverage line appears.
- A case sealed with `--payloads none` is fetched with its records' text still
  withheld.
- `book serve --page` prints the warning with the page's case count, and `--page`'s
  help carries it.
- The checked bytes are the sealed payload, read back through the real responder.
- Two requesters, and the same request asked twice, get byte-identical artifacts.
- A plain `record` request for the same id still gets today's preimage answer.

**What the responder refuses:**

- An id the page does not list is refused before resolution: `policy_declined` under
  uniform, `not_authorized` under specific. It looks the same as a protected record.
- An id the page lists that the book does not hold, with a resolvable anchor:
  `policy_declined` under uniform, `no_such_subject` under specific.
- A case of a page sealed but not named to `book serve` is refused, as are an
  unrelated record, an unpublished case bundle and a private record in the same book.
- A record that is both in the allowed set and private is refused.
- A payload the holder no longer holds is refused, never answered with missing bytes.
- A reply over the limit, counted after encoding, is refused `capacity_exceeded`
  under the named profile; boundary tests at and just over the limit.

**What the auditor rejects:** each shows "reply failed verification", not "refused":

- a tampered payload (commitment mismatch);
- a substituted header (it does not match the preimage's `agent_input_digest`);
- a substituted envelope (request digest);
- a wrong pin;
- an invalid signature;
- a wrong holder key.

**Case checks:** each shows "fetched, failed":

- a wrong root;
- an incomplete interval;
- a case outside the period;
- a bundle that verifies on its own but does not match its set entry.

**Transport:** a timeout and an HTTP error each show "no answer".

**The page:** the fetch line appears on a page built with `--fetch-endpoint`. Without
it, both the request sentence and the fetch line are replaced by Sherlock's
no-endpoint wording.

**Hand run:** the standing tester, on an examples-only EU day page from the page lane,
runs `book serve` as the holder and `book report fetch` as the auditor for one omitted
case, from a fresh setup at the pinned version.

## Open

- Hosting: decided by Ethan (above). The deploy (#2482) waits on a release set with the
  page's fetch line (built with #2486), the packed page (PR 2966) and the judge plugins
  (#2456).
- Coordinator: the agent-action-capsule and capsule-evidence work (What is built where).
