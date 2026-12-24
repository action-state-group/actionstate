# Verification Display — v0

**Status.** Design specification, pre-Internet-Draft, beside `spec/evidence-result-v0.md`. This
document defines what a viewer's page states about verification: what "verified" means for a
page, the verification page's check lists and their words, the verification banner, the refusal's
text, and how words a page shows as evidence are bound to the records (evidentiary words and the
`sha256-jcs-nonce256` commitment). It is normative for any viewer that claims to follow it. It
does not define how a page is assembled or which presentation draws it.

Its text was part of `spec/presentation-contract-v0.md`, which is now an informative pointer. The
sections keep that document's numbers, so a citation of its §1 ("Verified"), §6.1, §6.2, §7.1,
§7.2, I1 or I3 reads the same section here. The numbers in between have no section here.

The key words MUST, MUST NOT, SHOULD, SHOULD NOT and MAY are to be interpreted as described in
BCP 14 (RFC 2119, RFC 8174) when, and only when, they appear in all capitals.

## 1. Terms

Every term below is used with this meaning throughout this document.

- **Bundle**: an Evidence Bundle (`draft-mih-zhang-agent-disclosure-bundle`): the records, their
  disclosures, a checkpoint, witness receipts, countersignatures and extensions.
- **Record**: one Capsule in a bundle's `records`, identified by its `capsule_id`.
- **Payload**: a record's content, such as its `agent_input` or `agent_output`.
- **Extension**: a member of a bundle's `extensions` object.
- **Disclosure**: a record member's state as the verifier resolved it: `disclosed`, `withheld` or
  `disclosure_mismatch`. A disclosure **match** is a member whose supplied value recomputes to the
  committed digest.
- **Checkpoint**, **witness receipt**, **countersignature**, **graph closure**, **interval
  coverage**, **per-record membership**: as the bundle draft defines them.
- **Producer**: whoever built a bundle or a record.
- **Verifier**: an implementation of the bundle draft's verification. Its **verification result**
  is what it found, and its **strict verdict** is the draft's `valid`, `incomplete` or `invalid`.
- **Viewer**: software that shows a bundle to a person.
- **Runtime** (the rendering runtime): the part of a viewer that verifies a bundle and draws its
  page. "This runtime" is the one that drew the page being read.
- **Core**: the runtime's own code and fixed text, as distinct from a module's: it verifies the
  bundle and draws the banner, the refusal and the verification page.
- **Page**: what a viewer draws for one bundle.
- **Header chrome**: the page's header (a title, the producer's name, a logo), drawn before the
  banner.
- **Banner**: the line that states a page's verification state, drawn after the header chrome
  (the order on a Result page is in section 6.2).
- **Verification state**: one of the states in section 6.2's table.
- **Details line**: the line under the banner that names the checks behind an incomplete or
  failed verdict, or the missing witness behind an incomplete state with a `valid` verdict
  (section 6.2).
- **Verification page**: the core's part of a page that lists the checks this runtime ran
  (section 6.1).
- **Check**: one verification step a runtime runs. A **check list** is one of the verification
  page's lists of checks (section 6.1).
- **Full verifier**: a verifier that runs every check a bundle calls for.
- **Module**: a presentation a viewer runs to draw a bundle's content (its records, rows and
  payloads) on a page. A **module region** is the part of the page a module fills.
- **Row**: one line of a table a module draws. A **row model** is a payload shape a module draws
  as rows.
- **Host**: the page or program a viewer runs inside.
- **Refusal**: the core's fixed statement, drawn after the banner, that a bundle's records, rows
  and payloads are not shown (section 8, I1).
- **Verified**: the bundle passed the viewer's verification gate (graph closure, interval
  coverage unless the bundle is a producer selection, which has no interval to check,
  per-record membership proven, every record's identity, every disclosure a match or
  withheld), and its strict verdict is not `invalid`. Today the gate is `bundleVerified` in
  `ts/src/verification-page.ts` (Go: `bundle.Verified`), which also passes records not yet
  checkpointed; those are not Verified here.
- **Drawable**: a page may show the bundle's records. A Verified bundle is Drawable, and so are
  two others that are not Verified: one where no check failed and the only shortfall is a
  checkpoint the page did not check (it is unsigned, or signed with no key here to check it),
  and one whose records are not yet checkpointed (both in section 6.2). Today this is
  `bundleDrawable` in `ts/src/verification-page.ts` (Go: `bundle.Drawable`).
- **Wording pack**: the presentation words a module draws with, identified by the SHA-256 of its
  bytes (`wording_sha256`).
- **Presentation words**: labels, headings, column names, explanations, notices and button text.
- **Evidentiary words**: words a relying party may rely on as what someone said or was shown
  (section 7.1).
- **Relying party**: whoever reads a page to rely on the evidence it shows.
- **Commitment**: a digest a record carries in place of a text. The **opening** is what a
  holder supplies to recompute it.
- **JCS**: the JSON Canonicalization Scheme (RFC 8785).
- **Digest-committed**: covered by a record's digest, so that a change to it changes the record's
  identifier.
- **Theme**, **locale**, **depth**: a viewer's choice of styling, of language, and of how much of
  a page is open.

## 6. What a page states about verification

### 6.1 The verification page's check lists

The core's verification page, drawn after every module and on every page including a refusal,
states which checks the rendering runtime ran. It does so in up to three lists, each derived
from that runtime's own results (its verification result, its countersignature
classification, and what its own page module checked) and never from a claim, status or
summary carried in the bundle:

- **Checked on this page.** Each check this runtime ran that passed.
- **Failed on this page.** Each check this runtime ran that did not pass. A check that fails is
  never listed as checked on this page: editing a record, a disclosed value, a membership entry
  or a countersignature moves its check from the first list to this one.
- **Not checked on this page.** Each check the bundle calls for, by what it carries (a signed
  checkpoint, a signature on a record, a witness receipt, a countersignature of a type the
  runtime does not check, a receipt with a countersignature), that this runtime does not run
  or could not complete. When the runtime passed the bundle without checking the checkpoint's
  signature (the verifier recorded `checkpoint_unverified`), the line says so. The list ends
  with a pointer to verify the bundle with a full verifier, which names no product or command.

A check the bundle does not call for is in no list. An empty list is not drawn. Each line names
what was checked, never its outcome, so it reads true under any of the three headings.

The words are the core's own fixed text. A host MAY supply its own text for running a full
verifier (for example a command line); it is presentation only, shown as text after the
pointer, and it changes no list. Nothing from the bundle reaches the lists' words.

Every extension block the bundle carries, whether or not a presentation reads it, is
reported on the verification page with its integrity and interpretation status.

Two word rules hold for all of the verification page's own text: the lists, the lines around
them and every other row (check names, receipt and countersignature lines). Values the page
shows from the bundle, such as a witness name or a countersigner's statement, are data, not the
page's words.

- **"Verified" is used only for a check the page ran.** A line for a check that is not run
  here never calls it verified. A witness receipt this runtime does not check shows its grade
  as claimed and not checked here (for example "consistency claimed (not checked here)"); the
  grade value itself is unchanged.
- **No line says "identity" or "freshness".** None of these checks establishes who produced the
  records or that the file is the most recent copy, and the page says so in those plain words.

### 6.2 The verification banner

The banner is the page's one trust statement. It also carries what a verifier knows about
witnesses, so a page never states trust in two places. On a page whose root is an Evidence
Result (`spec/evidence-result-v0.md`) and whose banner state is verified or incomplete, the page
draws, in this order: the header chrome; the answer, which is the one line from the module that
states the Result in the Result's own unit (for example, conversations); the banner; then the strip, which is the Result's aggregate
with any notice that qualifies it (for example, that all its records are backfilled) and the
page's check counts with links to the Result's claims whose `verdict` is `not_met`. The strip's
aggregate is unaltered and keeps its coverage first, and it is drawn after the banner, never
before it. Nothing else is drawn before the banner except the header chrome and the answer. The
banner, the strip and their order are the core's: no module changes, moves, hides or reorders
them. A link to a module's row for one
requirement counts as a link to the Result's claims on that requirement whose `verdict` is
`not_met` when it gives the row's label and the number of those claims, never one verdict for the
row (`spec/evidence-result-v0.md` section 3), and following it opens the row with every one of
those claims shown in it and focus on the first. Every other page keeps the banner
first after the header chrome: while the checks run (checking), when the state is failed (including a refusal under
section 8) or unable to verify, and on any page whose root is not an Evidence Result.
The banner states exactly one verification state at a time, taken from the rendering runtime's
own result and never from the bundle. Its `data-verify` attribute names the state. Once the
checks have finished, `data-verdict` names the strict verdict of
`draft-mih-zhang-agent-disclosure-bundle` they reached, except for records not yet
checkpointed and for the other side's part (both below). The state follows that verdict, so it
covers the bundle's own checks: records, signatures, graph closure, the checkpoint, interval
coverage, per-record membership and disclosures. A countersignature is not one of them; its
line appears in the lists of section 6.1 and never changes the state, so a countersignature
anyone appends cannot turn a verified page into a failed one. A witness receipt is not one of
them either, with one exception: a receipt that fails still makes the strict verdict
`invalid`, as the bundle draft says. A receipt that is absent, that this page could not check
or that covers only part of the log leaves the strict verdict as it was and changes only how a
`valid` verdict is drawn, as follows.

| State | `data-verify` | `data-verdict` | Records shown |
|---|---|---|---|
| checking | `checking` | (absent) | no |
| verified | `verified` | `valid` | yes |
| incomplete | `incomplete` | `incomplete` or `valid` (unwitnessed, below) | yes |
| failed | `failed` | `invalid` | no (the refusal of section 8 follows the banner) |
| unable to verify | `unable` | (absent) | no |

- **checking** is drawn as soon as rendering starts and stays until the checks finish. No
  record, module region or verdict is drawn while it is shown.
- **verified** is drawn only for a `valid` verdict: every one of the bundle's own checks ran on
  this page and passed, no signature on the other side's part (below) failed or was left
  unchecked, and an outside witness has vouched for the log, meaning a witness
  receipt over the signed checkpoint verified on this page, or a parent log's witnessed
  checkpoint that verified covers every entry. A runtime that cannot run one of the checks (for
  example, one that cannot authenticate the checkpoint) draws **incomplete** instead.
- **unwitnessed** is the **incomplete** state with `data-verdict` `valid`, drawn while the
  verdict is `valid` but no outside witness has vouched for the whole log: no witness receipt is
  carried, a receipt is carried that this page could not verify, or a parent log's witnessed
  checkpoint covers only some of the entries. The banner then names the missing witness in
  words, and is never the verified state, never a green tick and never "Unchanged since it was
  sealed" alone. When the verdict is `incomplete` for another reason, the banner keeps its
  line for that state and its details line names the missing witness in addition.
- **failed** is drawn whenever one of the bundle's own checks (including the producer
  signatures and the signed checkpoint) failed, or a witness receipt, a parent log's witnessed
  checkpoint or a category coverage property that gates the strict verdict failed, except for
  records not yet checkpointed. It is also drawn when the other side's part (below) fails; that
  failure is named in the lists of section 6.1, not on the details line. The details line names each one.
- **records not yet checkpointed** is the **incomplete** state with `data-verdict`
  `incomplete`, never failed and never verified. It applies only when all of these hold: the one
  thing that failed is per-record membership; it failed only for records that claim no log
  position (the completeness certificate has no membership entry for them); and the checkpoint
  was authenticated or carries no signature. The records are shown, each such row saying it is
  sealed and not yet checkpointed, and the per-record membership check is listed as not
  checked, not as failed, an exception to section 6.1. A record that claims a position its proof does not hold is a failure.
- **a checkpoint not checked** is the **incomplete** state with `data-verdict` `incomplete`:
  nothing failed, and the checkpoint was not checked because it carries no signature or because
  the page holds no key to check it. The records are shown (the bundle is Drawable), and the
  details line names the unchecked checkpoint. It is never drawn as verified. A checkpoint that
  was checked and failed is **failed**, and the page draws the refusal. This does not widen the
  records-not-yet-checkpointed case above, which still needs a checkpoint that was
  authenticated or carries no signature.
- **unable to verify** means the runtime could not run the checks at all. It is never drawn
  as failed.
- "Records shown" is what the checks allow.
- A presentation failure never changes the banner or its state.

A file may carry the other side's records beside its own in an extension
(`x-deal-v1-counterparty-half`, the other side's part of a two-party copy). Their producer
signatures count toward the state, although they are not the bundle's own checks. A
countersignature is someone's later statement about the file, and adds no record. The other
side's part is records, signed as the file's own are, that the page's presentation can draw as
part of what happened, so the page does not state more trust than their signatures support.
Where one fails, or the part cannot be read, the state is failed and `data-verdict` is
`invalid`. Where one is not checked, or a record there carries no signature, or the part holds
no record, a state that is not failed is incomplete and `data-verdict` is `incomplete`, an
unwitnessed `valid` included. The part never makes the state better than the bundle's own
checks give. Anyone who can edit the file can therefore make its page fail by adding a broken
part. That is accepted: the page then shows less trust, never more. Signatures that pass do not
show that the part belongs to the same deal. This rule does not cover a copy the page reads
with capsulectl's report: there a report that failed fails the page, and for a report that
passed, the page's own check of the carried part is reported beside it and the banner does not
count it.

The banner's line for each state, and the details line under it naming the checks behind an
incomplete or failed verdict and the missing witness behind an unwitnessed one, are the core's own fixed text, like the lists of section 6.1.
No module, wording pack or bundle supplies, selects or alters them. The banner line names no
internal token. The details line carries the labels the bundle draft requires, such as
`checkpoint_unverified`. `vectors/viewer-core-text/core-text.json` holds the exact
fixed words of each state and of each check-list line, and a viewer's words MUST equal it.

## 7. Words shown as evidence

### 7.1 Evidentiary words

Evidentiary words are words a relying party may rely on as what someone said, saw, approved,
was shown or was told: a user's request, the wording of an authority or mandate, a proposal, an
approval sentence, terms displayed to a party, a representation made by a counterparty.
**Evidentiary words MUST be bound by one of three registered mechanisms**, and a module MUST
display them only after the core has checked the binding:

1. **Digest with an out-of-band opening.** A record commits the digest of the exact text (or
   of the JCS form of the object carrying it); the text, the opening, travels separately, for
   example as a disclosure. The text is shown only when its recomputed digest equals the
   committed one, exactly as a disclosed `agent_input` is shown only on a disclosure match.
2. **Nonce-salted commitment, `commit_alg: "sha256-jcs-nonce256"`** (section 7.2). The record
   carries the commitment and declares the construction; the opening `{nonce, text}` travels
   separately. The text is shown only when the commitment recomputes. Without an opening, the
   page says the text is committed and not opened; it never shows a placeholder as the text.
3. **A separately sealed text record.** The text is the disclosed payload of its own record in
   the bundle, cited by `capsule_id`, and is shown only when that record verified and the
   member is `disclosed`.

**Forbidden: clear text in a digest-committed UI field.** Placing words meant for display
inside a sealed payload, as a label, status or reason field, binds the wrong thing. It seals
presentation words, so changing a heading changes the evidence's identifier (against I3), and it
gives producer-asserted prose the look of a checked result. The cited counter-example is the
`report/v1` row model (`ts/src/report-rows.ts`): each row's `label`, `status` and `reason` are
clear text inside the root's digest-committed `agent_input`, nothing recomputes `status`, and a
change of wording is a change of record. A new row model MUST NOT repeat this; it carries
enumerated states and references, and takes its words from a wording pack. Equally forbidden is
the opposite failure: evidentiary words displayed from a bundle extension no record seals.

### 7.2 `sha256-jcs-nonce256`

This section defines the construction. It is the construction already declared under the same
identifier by an existing public producer profile (capsule-cli's `record-common-v0` schema),
and this definition is intended to be identical to it.

```
commitment = lowercase_hex( SHA-256( JCS( { "nonce": N, "text": T } ) ) )
```

- `N` is 64 lowercase hexadecimal characters encoding 32 bytes from a cryptographically secure
  random source, drawn fresh for each committed text. Uppercase hex is not a valid `N`.
- `T` is the exact text as a JSON string: no Unicode normalization, trimming or case folding
  is applied before committing. JCS serializes it as UTF-8.
- The object has exactly the two members `nonce` and `text`; JCS (RFC 8785) orders them.
- There is no key. The commitment is recomputable only by a holder of the opening `{N, T}`, and
  a guess at `T` cannot be tested without `N`.
- A record declares the construction as `commit_alg: "sha256-jcs-nonce256"` and names its
  commitment members `<name>_commitment`. A verifier recomputes from an opening and compares
  the lowercase hex strings for equality.
- Reusing one nonce for two texts is permitted only where a profile deliberately states that
  equal commitments mean equal text; otherwise it is a producer defect.

## 8. Invariants

- **I1. Failure collapses to the refusal.** A page whose bundle is not Drawable draws the
  banner, the refusal and the verification page, and no module content. The refusal's text is
  the core's:
  "This bundle did not verify. Its records, rows and payloads are not shown; the verification
  page below lists which checks failed."
- **I3. Theme, wording, locale and depth never change evidence identifiers.** The bundle
  digest, every `capsule_id`, every disclosure digest, `composed_digest` and every identifier
  inside a payload are the same whatever theme, wording pack, locale or depth renders them.
  None of those four is ever inside a digest-committed payload of the evidence.

## 10. Conformance

- A viewer conforms when its words equal `vectors/viewer-core-text/`, and it satisfies sections
  6.1, 6.2, 7.1 and 8.
- A producer or verifier that uses `sha256-jcs-nonce256` conforms when it computes and compares
  the commitment as section 7.2 states.
