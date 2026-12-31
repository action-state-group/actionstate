// The receipt modules, in the page: capsuleviewer.receipt.unilateral/v0,
// capsuleviewer.receipt.seller/v0 and capsuleviewer.receipt.bilateral/v0 (the
// x-deal-v0 modules, each with a Python twin), capsuleviewer.receipt.deal/v1
// (the x-deal-v1 sealed report, no twin) and capsuleviewer.receipt.provider/v0
// (a Mesh provider's own record of an exchange it served, with a Python twin,
// capsule-viewer#390), as module-slot scripts (agent-action-capsule's presentation contract, as
// capsulectl.deal-view/v0 and capsuleviewer.history/v0 are).
//
// This file is the source of the five scripts the manifests pin
// (go/receipt/receipt_unilateral.js, receipt_seller.js, receipt_bilateral.js,
// receipt_deal.js and receipt_provider.js; capsule-viewer#383 made go/receipt the one receipt renderer).
// `go generate` in go/receipt writes each one from
// it, filling the lines marked "@generated": the module it registers, its
// manifest, the words (compiled in from the example English wording pack,
// go/receipt/wording-en.json, whose id and sha256 the page names in L2) and the
// kit stylesheet (src/capsule_viewer/static/kit.css), the receipt's dark
// overrides (static/kit-dark.css, capsule-viewer#391) and its own rules
// (go/receipt/receipt.css, capsule-viewer#429), each pinned by the manifest's
// style_sha256.
// Each script carries the whole of this file and registers exactly one
// module: the page builder puts one script in the page per module it chose,
// and a script never registers a module the builder did not choose.
//
// It is the twin of the Python modules (capsule_viewer.receipt: model.py,
// module.py, seller.py, bilateral.py, role.py, provider.py, frozen at 0.25.0), which stay the test oracle:
// js-tests/receipt_parity.test.js renders every receipt fixture both ways
// and fails on any difference in the model or the rendered result. Names
// below follow the Python ones, so a reader can hold the two side by side.
//
// It imports nothing and reads no wording pack. UTF-8, SHA-256 and JCS are
// computed here, synchronously. It never verifies: canRender and buildModel
// read the VerifiedBundleContext the page's runtime built (one verification
// run); the gate and every disclosure state arrive decided. Committed words
// are shown only when their opening recomputes to the sealed commitment (the
// presentation contract's sha256-jcs-nonce256, section 7.2). render draws
// into the host's L0, L1 and L2 with createElement and textContent: nothing
// from the bundle is parsed as HTML.
//
// What the page's runtime does not hand a module, and how this reads it:
// * the page's audience: resolution matched the manifest's audiences against
//   it, and the module is not told which it was. A copy is shown as the
//   audience its own sealed report names (a keep copy carries the PRIVATE
//   banner, any other copy never does), never relabelled. The Python twin is
//   given the page's audience and also declines a copy cut for another one.
// * the verifier's witness and countersignature results beyond the context:
//   the page's verifier reports no witness result (so the witness rung says
//   none was reported to this page), and each countersignature as it reports
//   it.
// * a composition's carried copies as contexts of their own: the bilateral
//   module asks the page's runtime to verify each carried copy
//   (EvidenceGraph.buildVerifiedBundleContext), as the Python twin reads each
//   copy's own verifier report. Nothing of one copy fills another.
(function (root) {
  "use strict";

  var KIND = "deal"; // @generated KIND
  var MANIFEST = {"spec_version": "aac.presentation-manifest/v0", "id": "capsuleviewer.receipt.deal/v1", "presentation_api": "aac.presentation-api/v0", "runtime_min": "0.1.0", "trust_class": "trusted-executable", "requires": {"bundle_kind": "evidence-bundle/v2", "extensions": {"required": ["x-deal-v1"]}}, "forbids": {"profiles": ["spec_version:report/v1", "spec_version:evaluation-summary/v1", "result_version:evidence-result-v0"], "extensions": ["composed/v1", "x-history-selection/v0", "x-deal-seller/v0", "x-deal-v0"]}, "audiences": ["keep", "counterparty", "adjudicator", "*"], "formats": ["html"], "fallback": false, "priority": 1, "executable": {"carrier": "module-slot", "script_sha256": "0000000000000000000000000000000000000000000000000000000000000000", "style_sha256": ["11cc1af90605dc7567ca9adef6ecd937548a497a7aff64606377080c40d16c75", "332a1c5ddffa8046274721f01d23cce872daa0bb7fe903b9ef03eb1067f38f5c", "2f17d0b9829fceb4b5b273bcd1d1359ba21ba9f93c17c915ee560813f1e83384"]}}; // @generated MANIFEST
  var WORDS = {"page.title": "Deal report", "page.title.payment": "Payment receipt", "badge.demo": "DEMO", "banner.private.label": "PRIVATE", "banner.private.text.payment": "This is your own copy of this payment receipt, with everything this page shows. Do not forward this file; to show this payment to someone else, send the copy made for them.", "banner.private.text": "This is your own copy of this deal report, with everything this page shows. Do not forward this file; to show this deal to someone else, send the copy made for them.", "banner.shared.label": "Shared copy", "banner.shared.text": "The report owner's own record of this deal, included in this report because their \"Receipts in the settlement report\" setting is on. It is not the counterparty's copy.", "banner.shared.text.payment": "The report owner's own record of this payment. It is in this report because their 'Receipts in the settlement report' setting is on. It is not the other side's copy.", "banner.page.text": "This node's own record of this exchange, saved as a page for anyone to check. It is not the other side's copy.", "summary.standalone": "This report's text is carried in the file outside the log. capsulectl verify reported its signature check as: {status}. This page did not check the signature itself.", "summary.standalone.here": "This report's text is carried in the file outside the log. This page checked it itself: signed by the deal's last step, matching its Capsule, and made at this deal's checkpoint.", "depth.l1": "Why: what was asked, proposed, approved and done", "depth.l2": "Verify: the records, their places in the log and the checks", "l0.deal_type.payment": "Payment", "l0.deal_type": "Deal", "l0.item": "Item", "item.digest.local_model": "Local model, weights sha256 {digest}", "item.digest.unnamed": "Unnamed item, digest {digest}", "l0.amount": "Amount", "l0.amount.first_invoice": "First invoice, known when the deal was sealed", "l0.rest": "Charged {billed}; the first invoice was {first}. This receipt does not say how much was paid.", "l0.over": "Charged {billed}, more than the first invoice of {first}. This receipt does not say why.", "l0.rest.not_refundable": "The terms mark this payment as not refundable.", "l0.billed": "Billed tokens", "l0.billed.count": "{prompt} prompt · {completion} completion", "l0.billed.count.cached": "{prompt} prompt ({cached} cached) · {completion} completion", "l0.billed.source": "Provider's statement", "l0.billed.none": "Not in this receipt", "l0.accounted": "Amount charged", "l0.accounted.none": "Not in this receipt", "l0.accounted.source": "Your node's account of the charge, not checked here", "l0.accounted.source.other": "The account of the charge by the holder's node, not checked here", "l0.amount_check.failed": "✗ Amount check failed, reported by the payer's node: a settled amount differs from its invoice (payments failing: {failed} of {settlements}). This page did not check it.", "l0.amount_check.unreadable": "The payer's node's amount check in this receipt can't be read.", "l0.charged_by": "Charged by", "l0.charged_by.source": "Node id, from your node's account of the charge, not checked here", "l0.charged_by.source.other": "Node id, from the account of the charge by the holder's node, not checked here", "l0.state": "Where it stands", "l0.state.missing": "not stated", "deal_type.purchase": "Purchase", "deal_type.sale": "Sale", "deal_type.booking": "Booking", "deal_type.subscription": "Subscription", "deal_type.rental": "Rental", "deal_type.service": "Service", "deal_type_payment.service": "Payment for a service", "state.open": "Open", "state.cancelled": "Cancelled", "state.closed": "Closed", "shared.counterparty": "A shared copy for the other party. Left out of this copy: {kinds}.", "shared.adjudicator": "A shared copy for an adjudicator. Left out of this copy: {kinds}.", "shared.counterparty.none": "A shared copy for the other party. The file lists nothing as left out.", "shared.file.seller": "A shared copy from the seller's file. It leaves out names, payees and contact details.", "shared.file.buyer": "A shared copy from the buyer's file. It leaves out names, payees and contact details.", "shared.adjudicator.none": "A shared copy for an adjudicator. The file lists nothing as left out.", "shared.adjudicator.file.seller": "A copy from the seller's file, for an adjudicator. It leaves out names.", "shared.adjudicator.file.buyer": "A copy from the buyer's file, for an adjudicator. It leaves out names.", "rung.witness_verified": "Witness receipt checked: the verifier checked a witness receipt in this file. Which steps that receipt covers is not shown here; capsulectl verify reports it. It does not confirm what the agent did.", "rung.unwitnessed": "No outside time stamp: this copy carries no witness receipt.", "rung.witness_failed": "A witness receipt is in this file and did not verify.", "countersign.none": "Not countersigned in this copy. A signature from the other party, if there is one, is in their own copy.", "countersign.none.two_sided": "No countersignature in this copy (a separate signature over the whole copy). The other party's own signed agreement is the line above.", "counterparty_half.verified": "Signed by both sides: this copy carries the other party's signed agreement, recorded in their own book. The verifier reported it as verified; this page did not check it itself. It covers their agreement only, not anything after it.", "counterparty_half.verified.here": "Signed by both sides: this copy carries the other party's signed agreement, recorded in their own book. This page checked it itself: the signature, the keys each side names, and that both agreements seal the same deal, offer and terms. It covers their agreement only, not anything after it.", "counterparty_half.failed.here": "The other party's signed agreement in this copy did not check out on this page. Its signature, the keys each side names, or the deal, offer and terms it seals do not agree with this copy's own agreement.", "countersign.some": "Countersignatures, as the verifier reported them: {statuses}.", "section.authorized": "What you asked", "section.authorized.report": "What the owner asked", "section.proposed": "What the agent proposed, and how it was checked", "section.approved": "What you approved", "section.approved.report": "What the owner approved", "section.merchant": "Emails kept with this receipt", "section.acted": "What the agent did", "section.lifecycle": "Where this deal stands", "section.lifecycle.payment": "Where this payment stands", "section.statements.keep": "What your agent told the buyer", "section.statements.keep.report": "What the owner's agent told the buyer", "section.statements.counterparty": "What the seller's agent told you", "section.statements.counterparty.report": "What the seller's agent told the buyer", "section.statements.adjudicator": "What the seller's agent told the buyer", "section.told": "What your agent told whom", "section.told.report": "What the owner's agent told whom", "section.deadlines": "Cancel-by and due dates", "section.cancellation": "Your cancellation", "section.cancellation.report": "The owner's cancellation", "section.anomalies": "Problems spotted", "section.other": "Other steps", "section.claims": "What this does not claim", "section.records": "Every record in this receipt", "section.provenance": "Who sealed these records", "asked.opened": "✓ These are the exact words sealed when the deal opened.", "asked.committed": "Your words are sealed as a commitment, and their opening is not in this copy, so they are not checked here.", "asked.committed.report": "The owner's words are sealed as a commitment, and their opening is not in this copy, so they are not checked here.", "asked.mismatch": "The words you asked could not be checked against the sealed record.", "asked.mismatch.report": "The words the owner asked could not be checked against the sealed record.", "asked.withheld": "Withheld from this copy.", "asked.not_present": "The deal's opening step is not in this report.", "asked.not_present.payment": "The payment's opening step is not in this receipt.", "statement.opened": "✓ These are the exact words sealed when the agent said them; this page does not check that they are true.", "statement.mismatch": "A statement here could not be checked against its sealed step.", "statement.committed": "A statement is sealed as a commitment; its opening is not in this copy.", "statement.withheld": "A statement's step is withheld from this copy.", "statement.not_present": "A statement's step is not in this report.", "class.condition": "Condition", "class.warranty": "Warranty", "class.refund_terms": "Refund terms", "class.delivery_promise": "Delivery promise", "class.other": "Other", "summary.sealed": "The text on this page was written by {producer} when the receipt was made and sealed as a record in this file; the verifier checked that record. It summarises the steps and is not the steps themselves.", "summary.lines": "The summary lines below, and each step's line, were written by {producer} and sealed with the receipt: they were checked as unchanged since, not that they are right. Under each item are the steps it was read from; each step's sealed record is checked.", "summary.lines.none_carried": "The summary lines below, and each step's line, were written by {producer} and sealed with the receipt: they were checked as unchanged since, not that they are right. Under each item are the steps it was read from. This receipt does not carry their records, so this page did not check them.", "summary.lines.some_carried": "The summary lines below, and each step's line, were written by {producer} and sealed with the receipt: they were checked as unchanged since, not that they are right. Under each item are the steps it was read from. A step's record is checked where this receipt carries it; a step marked \"not carried\" was not checked.", "acted.nothing": "Nothing yet.", "merchant.none": "No email is attached to this receipt.", "merchant.intro": "Two different things stand behind each email. The email's signature is checked against the signing domain's key, saved when the email was sealed. If that key was read from the domain's DNS, a passing check shows what that domain signed, and it does not depend on the agent. The receipt's seal shows these exact bytes were kept unchanged from that time on; it is the sealer's own record. Amounts, dates and order numbers below are read from the email by {producer} and may be misread.", "merchant.order": "Order {order}", "merchant.email": "Email", "merchant.signature": "Email signature: {text}", "merchant.seal": "Our seal: {text}", "merchant.key_supplied": "The signing domain's key was supplied by hand, not read from its DNS.", "merchant.approved": "You approved", "merchant.approved.report": "The owner approved", "merchant.approved_basis": "You approved ({basis})", "merchant.approved_basis.report": "The owner approved ({basis})", "merchant.agent_reported": "The agent reported paying", "merchant.charged": "Amount read from the email", "merchant.charged_on": "Charged on (the email's date)", "merchant.cancel_by": "Cancel by (read from the email)", "merchant.items": "Items (read from the email)", "merchant.domains": "Signing domain", "merchant.key_size": "Signing domain's key (sealed when the email was sealed)", "lifecycle.later": "{at} · confirms the close: {text}", "lifecycle.as_of": "{text} (as of {at})", "told.none": "Nothing about you was recorded as shared.", "told.none.report": "Nothing about the owner was recorded as shared.", "told.note": "Only what the agent sealed as shared is listed here; something it told without sealing it is not.", "cancellation.shows": "What this shows", "cancellation.not_shows": "What this does not show", "anomalies.agent": "Agent side", "anomalies.counterparty": "Counterparty side", "anomalies.none": "None reported.", "claims.tamper": "It is tamper-evident: it shows these records were not changed after they were sealed, not who made them.", "claims.reported": "It records what the agent reported. It does not show that what was reported was true.", "claims.merchant": "It does not prove the merchant shipped, delivered or refunded anything.", "claims.scope": "The verification below covers every step's sealed record and its place in this deal's log. The records carry fingerprints, not names or numbers; the words shown come from the device that sealed them. The seal key is on the agent's machine, so this shows the record was not changed after it was made, not who made it. It covers this skill's own records only, never the agent host's own store.", "claims.scope.payment": "The verification below covers every sealed record in this file and its place in this payment's log. The records carry fingerprints, not names or numbers; the words shown come from the device that sealed them. The seal key is on the node that made them, so this shows the record was not changed after it was made, not who made it. It covers the capsules plugin's own records only, never mesh-llm's own store.", "claims.scope.partial": "The verification below covers only some steps ({k} of them): each one's sealed record and its place in this deal's log. The other steps are not verified in this copy. The records carry fingerprints, not names or numbers; the words shown come from the device that sealed them. The seal key is on the agent's machine, so this shows the record was not changed after it was made, not who made it. It covers this skill's own records only, never the agent host's own store.", "claims.scope.none": "This page did not verify any step's place in this deal's log. The records carry fingerprints, not names or numbers; the words shown come from the device that sealed them. The seal key is on the agent's machine, so this shows the record was not changed after it was made, not who made it. It covers this skill's own records only, never the agent host's own store.", "claims.scope.partial.payment": "The verification below covers only some records ({k} of them): each one and its place in this payment's log. The other records are not verified in this copy. The records carry fingerprints, not names or numbers; the words shown come from the device that sealed them. The seal key is on the node that made them, so this shows the record was not changed after it was made, not who made it. It covers the capsules plugin's own records only, never mesh-llm's own store.", "claims.scope.none.payment": "This page did not verify any record's place in this payment's log. The records carry fingerprints, not names or numbers; the words shown come from the device that sealed them. The seal key is on the node that made them, so this shows the record was not changed after it was made, not who made it. It covers the capsules plugin's own records only, never mesh-llm's own store.", "claims.withheld": "Steps marked WITHHELD are proven present and unchanged, at their place in the log; what they say is not in this copy.", "step.position": "Step {n} · {at}", "step.unnumbered": "A step this receipt cites", "step.not_carried": "not carried in this receipt (by design)", "step.line": "The receipt's line: {text}", "step.kind.task_authority": "The task this agent was given", "step.kind.acceptance": "The offer was accepted", "verify.earlier_form.checks_witness_not_run": "{checks} (checked; the witness check was not run)", "verify.earlier_form.pill": "Checkpointed, earlier form", "verify.earlier_form.why": "This file's log is signed and the signature holds, but it uses an older format, so this page doesn't call it verified.", "verify.earlier_form.why_copy": "The checkpoint is written in the format of an earlier draft, so this page does not call it verified.", "verify.earlier_form.witnessed_not_page": "\"Witnessed\" is your own verifier's check, not this page's.", "verify.tested": "Checked by {verifier}: {checks}. This page shows its answer; it did not re-check anything itself.", "verify.tested_here": "Checked in this browser by {verifier}: {checks}.", "verify.unchecked.checkpoint": "None of the bundle's checks failed, but one was not run: this page did not check the checkpoint signature.", "verify.unchecked.signatures": "None of the receipt's checks failed, but one was not run: this page did not check the producer signature of {n} of {total} records.", "verify.unchecked.signatures_unbound": "None of the receipt's checks failed, but two were not run: this page did not check the producer signature of {n} of {total} records, and {m} of {total} records are sealed but not yet checkpointed, so they have no log position to check.", "verify.unchecked.signatures_unbound_one": "None of the receipt's checks failed, but two were not run: this page did not check the producer signature of {n} of {total} records, and {m} of {total} records is sealed but not yet checkpointed, so it has no log position to check.", "verify.unchecked.checkpoint_unbound": "None of the receipt's checks failed, but two were not run: this page did not check one side's checkpoint signature, and on the other side {m} of {total} records are sealed but not yet checkpointed, so they have no log position to check.", "verify.unchecked.checkpoint_unbound_one": "None of the receipt's checks failed, but two were not run: this page did not check one side's checkpoint signature, and on the other side {m} of {total} records is sealed but not yet checkpointed, so it has no log position to check.", "verify.unchecked.checkpoint_signatures_unbound": "None of the receipt's checks failed, but three were not run: this page did not check one side's checkpoint signature, or the producer signature of {n} of {all} records, and on the other side {m} of {total} records are sealed but not yet checkpointed, so they have no log position to check.", "verify.unchecked.checkpoint_signatures_unbound_one": "None of the receipt's checks failed, but three were not run: this page did not check one side's checkpoint signature, or the producer signature of {n} of {all} records, and on the other side {m} of {total} records is sealed but not yet checkpointed, so it has no log position to check.", "verify.unchecked.checkpoint_unbound_every": "None of the receipt's checks failed, but two were not run: this page did not check every checkpoint signature, and where it did, {m} of {total} records are sealed but not yet checkpointed, so they have no log position to check.", "verify.unchecked.checkpoint_unbound_every_one": "None of the receipt's checks failed, but two were not run: this page did not check every checkpoint signature, and where it did, {m} of {total} records is sealed but not yet checkpointed, so it has no log position to check.", "verify.unchecked.checkpoint_signatures_unbound_every": "None of the receipt's checks failed, but three were not run: this page did not check every checkpoint signature, or the producer signature of {n} of {all} records, and where it did check the checkpoint, {m} of {total} records are sealed but not yet checkpointed, so they have no log position to check.", "verify.unchecked.checkpoint_signatures_unbound_every_one": "None of the receipt's checks failed, but three were not run: this page did not check every checkpoint signature, or the producer signature of {n} of {all} records, and where it did check the checkpoint, {m} of {total} records is sealed but not yet checkpointed, so it has no log position to check.", "verify.unchecked.checkpoint_signatures": "None of the receipt's checks failed, but two were not run: this page did not check the checkpoint signature, or the producer signature of {n} of {total} records.", "verify.mesh.line_not_checked": "{name}: not checked here", "verify.mesh.strip.passed": "✓ {n} passed", "verify.mesh.strip.not_checked": "{n} not checked here", "verify.mesh.not_checked": "not checked here", "verify.mesh.graph_closure": "Every record another record links to is included", "verify.mesh.graph_closure.not_followed": "Linked records were not followed, so this page did not check whether every record another record links to is included", "verify.mesh.interval_coverage": "No record is missing from the period shown", "verify.mesh.per_record_membership": "Each record is in the log the checkpoint covers", "verify.mesh.checkpoint": "The log's checkpoint verifies", "verify.mesh.producer_signatures": "The records' signatures verify, against keys supplied with the records: this shows the bytes are unaltered since signing, not who signed them", "verify.check_one": "{name} ({outcome})", "verify.checks_all": "{checks} (all {outcome})", "verify.checks_all_witness_not_run": "{checks} ({outcome}, except the witness check, which was not run)", "verify.self_reported": "Reported by {verifier}: {checks}. This view shows that report; it did not re-check anything itself.", "verify.reported": "Checked by {verifier}. This page shows its answer; it did not re-check anything itself.", "money.test": "Test money: this deal's payment was on a simulated rail. No real money moved.", "record.short": "{head}…{tail}", "value.action.pay": "Pay", "value.action.commit": "Commit to the deal", "value.action.offer": "Make an offer", "value.action.share_contact": "Share contact details", "value.action_class.money.purchase": "Spend money on a purchase", "value.action_class.agreement.accept": "Accept an agreement", "value.action_class.marketplace.offer": "Make an offer in a marketplace", "value.action_class.disclosure.personal": "Share personal details", "value.action_class.external_commitment.other": "Another kind of commitment to an outside party", "value.result.pass": "Passed", "value.result.pause": "Paused to ask first", "value.disposition.do": "Go ahead", "value.disposition.ask": "Ask first", "value.approver.user": "The person, directly", "value.approver.human": "Another person", "value.approver.standing_intent": "The person's standing instructions to the agent", "value.approver.policy": "A policy", "value.choice.proceed": "Go ahead", "value.direction.out": "Money going out", "value.direction.in": "Money coming in", "value.rail.card": "Card", "value.rail.lightning": "Lightning", "value.rail.simulated": "Simulated (test money)", "value.judge.rules": "Rules", "value.rules.not_configured": "No rules checker was set for this check", "value.rules.evaluated": "Checked by the rules", "value.rules.not_evaluated": "The rules could not be checked", "value.rules.not_applicable": "No rules apply to this step", "value.result.deny": "Refused by the rules", "value.approver.agent_card": "The agent's card", "step.log": "seq {seq} · leaf {leaf} · {log}", "step.no_log": "no place in a log was supplied", "step.record": "Record", "step.type": "Recorded as", "step.key": "Signing key", "steps.summary": "The steps this was read from", "records.step": "Step", "records.kind": "Recorded as", "records.disclosure": "Disclosure", "records.log": "Place in the log", "records.id": "Record", "records.report": "the sealed report", "records.unknown": "not in this copy", "provenance.by": "Produced by {producers}.", "provenance.then": ", then ", "provenance.records_name": "Produced by {developer}, as these records say.", "provenance.records_several": "These records name more than one producer: {developers}.", "provenance.records_silent": "These records do not say which version produced them.", "provenance.unrecorded": "a producer that did not record its version", "provenance.the_producer": "the producer", "wording.provenance": "This page's words: wording pack {id}, sha256 {sha}.", "fact.deal_type": "Deal type", "fact.deal_type.payment": "Payment type", "fact.allowed": "Allowed", "fact.item": "Item", "fact.quantity": "Quantity", "fact.price": "Price", "fact.price.payment": "Amount invoiced when the deal was agreed", "fact.expect_close_by": "Expected to close by", "fact.asked.item": "You asked for (item)", "fact.asked.item.report": "The owner asked for (item)", "fact.asked.quantity": "You asked for (quantity)", "fact.asked.quantity.report": "The owner asked for (quantity)", "fact.asked.when": "You asked for (when)", "fact.asked.when.report": "The owner asked for (when)", "fact.action": "Action", "fact.action_class": "Action class", "fact.amount": "Amount", "fact.authorized_max": "Most you allowed", "fact.authorized_max.report": "Most the owner allowed", "fact.material_fields_changed": "Material details changed", "fact.offer_fields_changed": "Offer details changed", "fact.result": "Check result", "fact.differences": "Differences found", "fact.judge": "Checked by", "fact.rules": "Rules", "fact.notes": "Notes", "fact.approver": "Approved by", "fact.choice": "Choice", "fact.direction": "Direction", "fact.rail": "Paid by", "fact.class": "Statement class", "fact.source_kind": "Said by", "receipt_page.recheck.expect": "Expect: proof fingerprint (bundle_digest) {fingerprint}.", "receipt_page.witness.domain": " ({domain})", "receipt_page.witness.short": "the witness", "receipt_page.witness.short_start": "The witness", "rung.book_witnessed": "Time-stamped by {witness} at {at} ({utc}), as the verifier reported on your own book. The witness's receipt is in your book, not in this file, so this page did not check it itself.", "rung.book_witness_failed": "The verifier reported that your own book's witness time-stamp did not verify, so no time-stamp is shown. This page did not check it itself.", "rung.book_witness_withheld": "The verifier found no time-stamp for your own book from the witnesses it was given. That does not mean there is none. This page did not check it itself.", "rung.book_witnessed_not_listed": "Time-stamped by {witness} at {at} ({utc}), as the verifier reported on your own book. The directory entry for {witness} does not list it as independent of the parties. The witness's receipt is in your book, not in this file, so this page did not check it itself.", "rung.book_witness_failed_named": "The verifier reported that your own book's witness time-stamp from {witness} did not verify, so no time-stamp is shown. This page did not check it itself.", "rung.book_witness_withheld_named": "The verifier found no time-stamp for your own book from {witness}. That does not mean there is none. This page did not check it itself.", "rung.book_witness_failed_named_not_listed": "The verifier reported that your own book's witness time-stamp from {witness} did not verify, so no time-stamp is shown. The directory entry for {witness} does not list it as independent of the parties. This page did not check it itself.", "rung.book_witness_withheld_named_not_listed": "The verifier found no time-stamp for your own book from {witness}. That does not mean there is none. The directory entry for {witness} does not list it as independent of the parties. This page did not check it itself.", "rung.unreported": "No witness result was reported to this page.", "l2.bundle_digest": "The verifier's report is for the bundle with digest", "fact.disposition": "Disposition", "bilateral.title": "Deal report: both parties' copies", "bilateral.title.one_sided": "Deal report: one party's copy", "deal.agree": "Both copies name one deal: {deal}.", "deal.one": "This copy is for deal {deal}.", "deal.mismatch": "The copies name different deals ({deals}). They are not shown as one deal, and neither is picked.", "deal.unnamed": "A copy names no deal, so the copies are not shown as one deal.", "party.heading": "{role} copy ({member})", "party.role_undeclared": "Undeclared", "parts.own": "Each copy is shown from its own records. What one copy leaves out is never filled in from the other.", "joins.heading": "How the two copies line up", "joins.none": "The composition declares no join between the copies.", "sides.case.both": "Stamped by both sides: both records are here, and the verifier found they agree.", "sides.case.one_sided": "Your receipt only: the other side's record is missing.", "sides.case.one_sided.shared": "One side's record only: the other side's record is missing.", "sides.case.limit": "Your receipt only: the other side's record is not shared. That is the limit they set on what they share, and it says nothing against the deal.", "sides.case.limit.shared": "One side's record only: the other side's record is not shared. That is the limit they set on what they share, and it says nothing against the deal.", "sides.case.not_agreed": "Not stamped by both: the two records do not show one agreement.", "sides.ours": "Your side · in your book", "sides.ours.shared": "The report owner's side · in their book", "sides.ours.page": "This node's side · in its book", "sides.theirs": "Their side · as received", "sides.half": "{role}'s side · as received", "sides.missing.heading": "Their side", "sides.missing.none": "No record. Nothing from their side is in this receipt.", "sides.confirmed": "Confirmed. Your node checked their signed record, and it matches this request and answer. This page did not check that. Their record is not in this file.", "sides.confirmed.other": "Confirmed. The holder's node checked their signed record, and it matches this request and answer. This page did not check that. Their record is not in this file.", "sides.confirmed.record": "Their record's id:", "sides.missing.absence": "No record. Their side was asked on {start} and had not answered by {end}. The ask is on record.", "sides.missing.refusal.policy_declined": "Not shared. Their side was asked for its record, and on {date} signed a reply that its sharing policy does not allow it. This is a limit on what they share. They have not refused the deal.", "row.both": "stamped by both", "row.one_sided": "your receipt only", "row.one_sided.page": "this node's receipt only", "row.none": "no record", "row.cannot_check": "this browser can't check the receipt", "row.did_not_verify": "the receipt did not verify: do not rely on it", "row.cannot_check_pointer": "Open the bundle in the offline viewer (capsule-viewer) to check it; this page shows no verdict for it.", "row.cannot_check.report_rule": "This page can't check this receipt as a deal, so it gives no deal report and no verdict on the deal. The checks shown here don't verify the deal.", "row.cannot_check.report_rule_pointer": "To check the deal, run `capsulectl deal verify --bundle <file>` on the receipt file. It needs the capsulectl-deal plugin.", "row.cannot_check.report_rule.row": "can't be checked here", "row.cannot_check.downgraded": "The receipt's text is not shown: this copy names no sealed report, so its text could not be checked.", "row.cannot_check.downgraded_verdict": "`capsulectl deal verify --bundle <file>` reports this copy as INVALID (sealed_report_not_named).", "row.cannot_check.downgraded.row": "receipt text not checked", "row.page.receipt": "Receipt: {label}", "row.page.records_tied": "{tied} of {total} records in the receipt are tied to a signed checkpoint.", "row.page.not_run.selection_closure": "None of the bundle's checks failed, but two can't be run on this file: whether anything was left out, because the producer chose which records it holds, and whether the records they link to are included, because this receipt does not follow links.", "row.page.not_run.selection": "None of the bundle's checks failed, but one can't be run on this file: whether anything was left out, because the producer chose which records it holds.", "actions.heading": "Tell your agent:", "actions.dispute": "“Dispute this”", "actions.send": "“Send me this receipt”", "actions.show_theirs": "“Show me the other side's receipt”", "actions.ask_again": "“Ask their side again”", "actions.ask": "“Ask their side for their receipt”", "join.line": "{basis}: declared {declared}; the verifier derived {derived}.", "join.basis.pre_agreed_identifier": "Pre-agreed identifier", "join.basis.shared_artifact_digest": "Shared artifact digest", "join.basis.issued_receipt": "Issued receipt", "join.basis.same_interval": "Same interval", "join.state.agree": "agree", "join.state.mismatch": "mismatch", "join.state.unjoined": "unjoined", "join.state.one_sided": "one-sided", "join.state.not_derivable": "not derivable", "join.result.join_state_mismatch": "What was declared is not what the verifier derived.", "corroboration.corroborating": "They agree, and their declared custody differs: corroborating, on declared custody only.", "corroboration.redundant": "They agree, but redundantly, not corroborating ({reasons}).", "l2.composition": "How the copies were put together, as the verifier checked it", "seller.title": "Sale receipt", "seller.depth.l1": "Why: what was authorised, said, offered, accepted and handed over", "seller.l0.item": "Sold", "seller.l0.amount": "Amount agreed", "seller.l0.payment": "Payment", "seller.l0.handover": "Handed over", "seller.payment.not_recorded": "Not recorded in this copy", "seller.payment.stated": "{money} This is the seller's statement, not checked by this page.", "seller.payment.statement": "The seller's statement, sealed by the seller and not checked by this page: {money}", "seller.payment.evidence": "Evidence the seller's agent recorded is listed with its source; this page does not read what it is about.", "seller.handover.seller_observed": "By the seller's own record (not confirmed by the buyer or a carrier)", "seller.handover.none": "Not recorded", "seller.outcome.completed": "Closed: matches what was agreed", "seller.outcome.mismatch": "Closed: differs from what was agreed", "seller.outcome.not_selected": "Closed: not selected", "seller.outcome.open": "Open", "seller.fact.allowed_actions": "The agent may", "seller.fact.outcome_id": "Kind of deal", "seller.floor.committed": "The lowest price is sealed as a commitment. Its opening is in this copy; this page does not open it.", "seller.floor.withheld": "The lowest price is not in this copy.", "seller.floor.not_present": "No lowest price is sealed in this copy.", "seller.section.authorised.keep": "What you authorised", "seller.section.authorised.keep.report": "What the owner authorised", "seller.section.authorised.counterparty": "What the seller authorised their agent to do", "seller.section.authorised.adjudicator": "What the seller authorised their agent to do", "seller.section.represented.keep": "What your agent told this buyer", "seller.section.represented.keep.report": "What the owner's agent told this buyer", "seller.section.represented.counterparty": "What the seller's agent told you", "seller.section.represented.counterparty.report": "What the seller's agent told the buyer", "seller.section.represented.adjudicator": "What the seller's agent told the buyer", "seller.represented.none": "No statement to the buyer is recorded in this copy.", "seller.section.offers": "Offers, and which replaced which", "seller.offers.none": "No offer is disclosed in this copy.", "seller.offers.action": "Proposed", "seller.offers.amount": "Amount", "seller.offers.status": "Status", "seller.offers.note": "A later offer that names an earlier one replaces it; the earlier one can no longer be accepted.", "seller.offer.accepted": "accepted by the buyer", "seller.offer.superseded": "replaced by a later offer", "seller.offer.open": "not replaced", "seller.action.offer": "Offer", "seller.action.commit": "Commit", "seller.section.accepted.keep": "What the buyer accepted", "seller.section.accepted.counterparty": "What you accepted", "seller.section.accepted.counterparty.report": "What the buyer accepted", "seller.section.accepted.adjudicator": "What the buyer accepted", "seller.accepted.none": "No acceptance is recorded in this copy.", "seller.accepted.offer": "The acceptance names the offer at step", "seller.accepted.offer_not_here": "The acceptance names an offer that is not disclosed in this copy.", "seller.accepted.digest": "Digest of the exact offer accepted:", "seller.accepted.words": "The seller's agent recorded this acceptance as an observation. The buyer's words are sealed as a commitment and are not shown here.", "seller.section.payment": "Payment", "seller.payment.none": "This copy carries no payment record. Evidence the seller's agent recorded is listed with its source; this page does not read what it is about.", "seller.evidence.source": "Evidence from", "seller.evidence.verified": "marked verified", "seller.evidence.unverified": "not verified", "seller.evidence.withheld": "An evidence step is withheld from this copy.", "seller.section.handover": "Handover, and who says so", "seller.provenance.seller_observed": "The seller's own record:", "seller.provenance.seller_observed.recorded": "recorded (a claim by the seller)", "seller.provenance.seller_observed.withheld": "withheld from this copy", "seller.provenance.seller_observed.not_present": "not recorded", "seller.provenance.carrier": "A carrier's confirmation:", "seller.provenance.carrier.not_present": "none in this copy", "seller.provenance.buyer_confirmed": "The buyer's confirmation:", "seller.provenance.buyer_confirmed.not_present": "none in this copy (only the buyer's own records can carry it)", "seller.delivered.item": "Handed over (item)", "seller.delivered.quantity": "Handed over (quantity)", "seller.delivered.price": "At the price", "seller.handover.note": "A handover recorded by the seller alone shows what the seller says was handed over, not that the buyer received it.", "seller.address.committed": "An address was given. Its record carries the field's class and a commitment to the value, not the value.", "seller.address.withheld": "The address given is not in this copy.", "seller.address.not_present": "No address is recorded as given in this copy.", "seller.section.given.keep": "What your agent gave this buyer", "seller.section.given.keep.report": "What the owner's agent gave this buyer", "seller.section.given.counterparty": "What the seller's agent gave you", "seller.section.given.counterparty.report": "What the seller's agent gave the buyer", "seller.section.given.adjudicator": "What the seller's agent gave the buyer", "seller.section.obligations": "Open obligations", "seller.obligations.none": "No open obligation is recorded in this copy.", "seller.not_selected": "The seller closed this thread without a sale to this buyer. Nothing was committed or handed over in it.", "seller.threads": "This copy covers one buyer's thread. Other buyers' threads of the same sale are not in it.", "seller.claims.handover": "It does not show that the buyer received anything: a handover recorded by the seller is the seller's claim.", "seller.section.chain": "Offers and what they replaced", "seller.chain.digest": "Record digest", "seller.chain.supersedes": "Replaces step", "seller.chain.superseded_by": "Replaced by step", "seller.section.commitments": "Commitments the disclosed records seal", "seller.commitment.field": "Field", "seller.commitment.value": "Commitment", "seller.commitment.state": "Opening", "seller.commitment.opened": "opened on this page", "seller.commitment.sealed": "not opened on this page", "seller.section.legs": "Settlement legs", "seller.leg.name": "Leg", "seller.leg.state": "In this copy", "seller.record.accepted": "Acceptance", "seller.record.evidence": "Evidence", "seller.record.proposed.commit": "Proposed commit", "seller.record.proposed.offer": "Proposed offer", "seller.leg.agreement": "Agreement", "seller.leg.payment": "Payment", "seller.leg.handover": "Handover", "seller.leg.recorded": "recorded", "seller.leg.none": "not recorded", "seller.section.keys": "Signing keys", "seller.asked.opened": "✓ These are the seller's exact words, sealed when the sale opened.", "seller.asked.committed": "The seller's words are sealed as a commitment, and their opening is not in this copy, so they are not checked here.", "seller.asked.mismatch": "The seller's words could not be checked against the sealed record.", "seller.asked.withheld": "The seller's words are withheld from this copy.", "seller.asked.not_present": "The sale's opening step is not in this copy.", "seller.fact.asked.item": "To sell (item)", "seller.fact.asked.quantity": "To sell (quantity)", "seller.fact.asked.when": "Wanted for (when)", "seller.fact.item": "Item", "seller.fact.price": "Asking price", "seller.shared.counterparty": "A shared copy for the buyer. What it leaves out is listed under Why.", "seller.shared.adjudicator": "A shared copy for an adjudicator. What it leaves out is listed under Why.", "seller.section.left_out": "What this copy leaves out", "class.address": "address", "class.credential": "login", "class.email": "email", "class.home_address": "home address", "class.id_document": "ID document", "class.name": "name", "class.other_contact": "contact details", "class.payment_card": "payment card", "class.phone": "phone", "class.pickup_area": "pickup area", "class.pickup_location": "pickup location", "class.verification_code": "verification code", "section.journey": "How it went", "journey_by.user": "You", "journey_by.user.report": "Owner", "journey_by.agent": "Your agent", "journey_by.agent.report": "Owner's agent", "journey_by.other": "The other side", "journey_by.unknown": "Someone", "journey_note": "Who moved, and each row's names, items and amounts, come from the report sealed in this file; open a row to see the step it came from. The rest of the wording comes from this page and is not sealed.", "journey.agent.act.cancel": "Cancelled", "journey.agent.act.commit": "Booked", "journey.agent.act.offer": "Made an offer", "journey.agent.act.other": "Done", "journey.agent.act.pay": "Paid {amount}", "journey.agent.act.pay.no_amount": "Paid", "journey.agent.act.pay.within": "Paid {amount} within your {limit} limit", "journey.agent.act.pay.within.report": "Paid {amount} within the owner's {limit} limit", "journey.agent.act.sign": "Signed", "journey.agent.asked_seller": "Asked the seller", "journey.agent.checked": "Checked", "journey.agent.chose": "Chose for you", "journey.agent.chose.report": "Chose for the owner", "journey.agent.chose.item": "Chose {item} for you", "journey.agent.chose.item.report": "Chose {item} for the owner", "journey.agent.couldnt": "Couldn't ({reason})", "journey.agent.couldnt.who": "Couldn't ({who} {reason})", "journey.agent.options": "Showed you {count} options", "journey.agent.options.report": "Showed the owner {count} options", "journey.agent.paused": "Waited for your OK", "journey.agent.paused.report": "Waited for the owner's OK", "journey.agent.recommended": "Recommended", "journey.agent.searched": "Searched", "journey.agent.told": "Told {who} your {classes}", "journey.agent.told.report": "Told {who} the owner's {classes}", "journey.other.changed": "Seller changed", "journey.other.said": "Seller said", "journey.reason.blocked": "blocked", "journey.reason.cannot_ship_here": "can't ship here", "journey.reason.out_of_stock": "out of stock", "journey.reason.payment_declined": "payment declined", "journey.reason.sign_in_required": "sign-in", "journey.reason.site_error": "site error", "journey.user.approved.commit": "OK'd agreeing to {amount}", "journey.user.approved.offer": "OK'd offering {amount}", "journey.user.approved.other": "OK'd it", "journey.user.approved.pay": "OK'd paying {amount}", "journey.user.approved.share_contact": "OK'd sharing your {classes}", "journey.user.approved.share_contact.report": "OK'd sharing the owner's {classes}", "journey.user.asked": "Asked", "journey.user.called_off": "Called off", "journey.user.changed": "Changed what you asked", "journey.user.changed.report": "Changed what the owner asked", "journey.user.declined.commit": "Said no to agreeing to {amount}", "journey.user.declined.offer": "Said no to offering {amount}", "journey.user.declined.other": "Said no", "journey.user.declined.pay": "Said no to paying {amount}", "journey.user.declined.share_contact": "Said no to sharing your {classes}", "journey.user.declined.share_contact.report": "Said no to sharing the owner's {classes}", "journey.user.narrowed": "Narrowed", "journey.user.picked": "Picked", "journey.user.raised": "Raised", "journey.user.switched": "Switched to {who}", "journey.user.switched.item": "Switched to {item}", "deal.title": "Receipt report", "deal.depth.l1": "Terms: what each term stands at", "deal.state.started": "Started", "deal.state.awaiting_agreement": "Awaiting agreement", "deal.state.not_started": "Not started", "deal.agreement.state.started": "in place", "deal.agreement.state.awaiting_agreement": "not in place yet", "deal.agreement.state.not_started": "not started", "deal.report.scope": "A report that passes the check shows who signed it and which deal it covers. It does not show that each term's status is correct. It is the holder's own record of the deal.", "deal.report.scope.report.seller": "A report that passes the check shows who signed it and which deal it covers. It does not show that each term's status is correct. It is the seller's own record of the deal.", "deal.report.scope.report.buyer": "A report that passes the check shows who signed it and which deal it covers. It does not show that each term's status is correct. It is the buyer's own record of the deal.", "deal.settled": "Settled: every term has both sides saying the same, is uncontested, or is ruled with its remedy made, as the holder computed it.", "deal.settled.report.seller": "Settled: every term has both sides saying the same, is uncontested, or is ruled with its remedy made, as the seller computed it.", "deal.settled.report.buyer": "Settled: every term has both sides saying the same, is uncontested, or is ruled with its remedy made, as the buyer computed it.", "deal.start.by": "Started by: {by}.", "deal.start.by.offerer_in_time": "the offerer, in time", "deal.start.by.acceptor_named": "the acceptor, as named", "deal.start.by.first_act": "the first act", "deal.start.by.seller": "the seller", "deal.start.by.buyer": "the buyer", "deal.local": "Holder's time only: this result rests on a record with no time of its own from a named witness, so when it happened is the holder's own word.", "deal.local.report.seller": "The seller's time only: this result rests on a record with no time of its own from a named witness, so when it happened is the seller's own word.", "deal.local.report.buyer": "The buyer's time only: this result rests on a record with no time of its own from a named witness, so when it happened is the buyer's own word.", "deal.local.stamped": "Holder's time only: no witness timed this record itself. Your book's time-stamp shows it existed by then; when it happened before that is the holder's own word.", "deal.local.stamped.host": "Holder's time only: no witness timed this record itself. The host log's time-stamp shows it existed by then; when it happened before that is the holder's own word.", "deal.rows.not_started": "Nothing is agreed yet, so there are no terms to show.", "deal.rows.terms_recorded": "You agreed to this order's terms. This shop keeps no signed records of its own, so don't expect a signed agreement from it. If a payment was sent, its result isn't recorded here yet.", "deal.rows.terms_recorded.other": "The buyer agreed to this order's terms. This shop keeps no signed records of its own, so don't expect a signed agreement from it. If a payment was sent, its result isn't recorded here yet.", "deal.rows.withheld": "The holder has not shared each term's status with this reader.", "deal.rows.withheld.report.seller": "The seller has not shared each term's status with this reader.", "deal.rows.withheld.report.buyer": "The buyer has not shared each term's status with this reader.", "deal.rows.none": "The agreement lists no terms.", "deal.rows.note": "Each status is the one the holder computed. This page shows it and does not compute it.", "deal.rows.note.report.seller": "Each status is the one the seller computed. This page shows it and does not compute it.", "deal.rows.note.report.buyer": "Each status is the one the buyer computed. This page shows it and does not compute it.", "deal.rows.note.shown": "Each status is the one your own tools worked out. Where a row says more than its status, this copy's records show more for that row. Not every row is compared with the records.", "deal.rows.note.shown.report": "Each status is the one the holder's own tools worked out. Where a row says more than its status, this copy's records show more for that row. Not every row is compared with the records.", "deal.rows.note.shown.report.seller": "Each status is the one the seller's own tools worked out. Where a row says more than its status, this copy's records show more for that row. Not every row is compared with the records.", "deal.rows.note.shown.report.buyer": "Each status is the one the buyer's own tools worked out. Where a row says more than its status, this copy's records show more for that row. Not every row is compared with the records.", "deal.as_of": "As the holder computed it at {at}. This is not a time any witness attests.", "deal.as_of.report.seller": "As the seller computed it at {at}. This is not a time any witness attests.", "deal.as_of.report.buyer": "As the buyer computed it at {at}. This is not a time any witness attests.", "deal.as_of.own": "Your copy's own reading at {at}.", "deal.no_time": "no time", "deal.date.not_set": "not set", "deal.section.rows": "Terms", "deal.section.basis": "The records each term's status rests on", "deal.section.rests": "What this report rests on", "deal.col.row": "Term", "deal.col.owed_by": "Owed by", "deal.col.status": "Status", "deal.col.due": "Due", "deal.col.owed": "Owed", "deal.col.window_end": "Dispute window ends", "deal.col.detail": "Detail", "deal.col.record": "Record", "deal.col.side": "Side", "deal.col.time": "Time", "deal.basis.none": "No record is listed for any term.", "deal.basis.not_checked": "not checked", "deal.status.not_reached": "Not reached", "deal.status.not_due": "Not due", "deal.status.payment_recorded": "Payment recorded", "deal.status.cannot_tell": "Cannot tell", "deal.status.cash_recorded": "Seller recorded cash received", "deal.status.cash_recorded.own": "You recorded cash received", "deal.status.payment_failed": "Payment recorded as failed.", "deal.status.payment_failed.due": "Due {due}.", "deal.status.waiting_for_you": "Waiting for you", "deal.status.waiting_for_holder": "Waiting for the holder", "deal.status.waiting_for_holder.report.seller": "Waiting for the seller", "deal.status.waiting_for_holder.report.buyer": "Waiting for the buyer", "deal.status.both_said": "Both sides have said", "deal.status.other_not_met": "Other side said not met", "deal.status.no_statement": "No statement", "deal.status.waiting": "Waiting for the other side", "deal.status.uncontested": "Uncontested", "deal.status.agreed_so_far": "Both say the same so far", "deal.status.agreed": "Both say the same", "deal.status.agreed_not_met": "Both say not met", "deal.status.agreed_so_far_not_met": "Both say not met so far", "deal.status.in_disagreement": "Statements differ", "deal.status.in_dispute": "In dispute", "deal.status.ruled": "Ruled", "deal.status.ruled_provisional": "Provisionally ruled", "deal.value.met": "met", "deal.value.not_met": "not met", "deal.remedy.none": "none ordered", "deal.remedy.due": "due", "deal.remedy.made": "recorded as made", "deal.remedy.not_honoured": "not honoured", "deal.remedy.not_counted": "a payment, ordered by the ruling; not checked yet", "deal.row.remedy_made": "The owing side has recorded making it (not checked).", "deal.check.passed": "passed", "deal.check.failed": "failed", "deal.check.not_run": "not run", "deal.check.not_recomputed": "not recomputed", "deal.row.value": "Statement: {value}", "deal.row.remedy": "Remedy: {remedy}", "deal.row.ruling": "Ruling: {value}, against the {side}", "deal.row.ruling.provisional": "Provisional ruling: {value}, against the {side}", "deal.row.ruling.digest": "Ruling digest: {digest}", "deal.row.check": "Payment check: {check}", "deal.row.check.several_payments": "Payment check: not run. It does not yet handle a deal with more than one payment.", "deal.pack_digest": "The pack the offer cites, by digest:", "deal.rests.own": "The holder's own log held {size} records.", "deal.rests.own.report.seller": "The seller's own log held {size} records.", "deal.rests.own.report.buyer": "The buyer's own log held {size} records.", "deal.rests.own.one": "The holder's own log held {size} record.", "deal.rests.own.one.report.seller": "The seller's own log held {size} record.", "deal.rests.own.one.report.buyer": "The buyer's own log held {size} record.", "deal.rests.counterparty": "The other side's log was counted to {counted} records.", "deal.rests.counterparty.one": "The other side's log was counted to {counted} record.", "deal.rests.fork": "The other side's log forks at record {at}.", "deal.rests.conflict.first_received": "The other side signed a second agreement for this offer. This report counts the first.", "deal.rests.conflict.named": "The other side signed a second agreement for this offer. This report counts the one your own records name.", "deal.rests.conflict.none": "The other side signed more than one agreement for this offer. This report counts none of them.", "deal.rests.conflict.counted": "Agreement counted: {id}", "deal.rests.conflict.other": "Other agreement: {id}", "deal.rests.not_counted": "Record {id}: {why}.", "deal.rests.layer": "The other side keeps its own record of this deal.", "deal.rests.no_layer": "The other side does not keep its own record of this deal.", "deal.rests.witnesses": "Witnesses the agreement names: {count}.", "deal.named_witness.yes": "yes", "deal.named_witness.no": "no", "deal.col.named_witness": "Time from a named witness", "deal.row.ruling.bare": "Ruling: {value}", "deal.row.ruling.provisional.bare": "Provisional ruling: {value}", "deal.side.buyer": "buyer", "deal.side.seller": "seller", "deal.section.legs": "Payment records the terms' statuses rest on", "deal.col.leg_side": "Side, as the report names it", "deal.col.leg": "Leg", "deal.col.leg_status": "Status as recorded", "deal.col.amount": "Amounts as recorded", "deal.col.observed": "Observed at (as recorded)", "deal.col.payment_ref": "Payment reference", "deal.legs.note": "Each line is a payment record a term relies on, shown as the record states it. This page does not check who signed each record, does not match the legs and does not judge the payment; the payment check above is the only verdict.", "deal.col.sealer": "Sealer, as recorded", "deal.legs.note.withheld": "This copy withholds the terms, so these payment records are not tied to a term. They are the records the report's holder says its terms rest on, shown as each states it. This page does not check who signed them and does not judge the payment.", "deal.legs.none.withheld": "This copy withholds the terms. Among the records the report's holder says they rest on, there is no payment record.", "deal.legs.none": "No payment record is among the records the terms' statuses rest on.", "deal.legs.why.statements": "These terms rest only on what the sides say, not on a payment record, so this section shows none.", "deal.legs.why.mixed": "These terms rest on what the sides say and on other deal records. None is a payment record, so this section shows none.", "deal.legs.why.other": "These terms rest on deal records, none of them a payment record, so this section shows none.", "deal.legs.why.no_records": "No term's status rests on any record yet, so this section has no payment record to show.", "deal.state.terms": "Terms: {tally}", "deal.state.terms.count": "{status} ({count} of {total})", "deal.term.paid_as_agreed": "Payment as agreed", "deal.term.delivered": "Delivery", "deal.term.short.paid_as_agreed": "Payment", "deal.term.short.charged_as_agreed": "Charge", "deal.term.charged_as_agreed": "Charge as agreed", "deal.term.as_described": "Item as described", "deal.named_witness.report.own": "yes, as your report states it", "settlement.lightning.proof": "Payment: settled on Lightning; this page checked its proof against its invoice.", "settlement.lightning.failed": "Payment: recorded as settled on Lightning, but its proof did not match its invoice when this page checked it.", "settlement.lightning.sealed": "Payment: recorded as settled on Lightning; its proof is sealed in this file, so this page can't check it.", "settlement.lightning.withheld": "Payment: recorded as settled on Lightning; this copy does not show its proof.", "settlement.lightning.partial": "Payment: recorded as settled on Lightning; this file carries a proof for only some of its payments, so this page checked none of them.", "settlement.lightning.final": "Payment: the payee's wallet reported it final on Lightning; this file carries no proof to check.", "settlement.x402": "Payment: recorded as settled on x402; this page does not check the on-chain record.", "settlement.other": "Payment: recorded as settled; this page can't check payments on this rail.", "settlement.missing": "Payment: a {rail} payment; no settlement record is in this file.", "settlement.card": "Payment: a card payment; the card processor's report is not in this file.", "settlement.size": " Size: {band}.", "size.tier": "{floor} tier", "deal.surface.title": "Deal receipt", "deal.surface.title.buyer": "Order receipt", "deal.surface.title.seller": "Sale receipt", "deal.surface.tag.private": "Your private copy", "deal.surface.tag.shared": "Shared copy", "deal.surface.download": "Download proof file", "deal.held.title": "Paused for your answer", "deal.held.spent": "Spent in the last {days} days: {amount}", "deal.held.with": "With this order: {amount}", "deal.held.limit.week": "Your {days}-day limit: {amount}", "deal.held.order": "This order: {amount}", "deal.held.limit.order": "Your per-order limit: {amount}", "deal.held.note": "Your agent's own note of the pause, not signed or checked", "deal.held.chose": "You chose {label}", "deal.held.none": "No answer recorded", "deal.held.recorded": "Your agent recorded your answer: {label}. The record doesn't hold your own words.", "deal.top.failed": "This record can't be trusted", "deal.top.failed.witness": "The time of these records is not confirmed", "deal.failed.changed": "A step was changed after it was sealed.", "deal.failed.missing": "A step is missing from the log.", "deal.failed.unclear": "The steps don't line up: one may be missing or changed.", "deal.failed.half.seller": "The seller's signed agreement didn't verify.", "deal.failed.half.buyer": "The buyer's signed agreement didn't verify.", "deal.failed.half.other": "The other side's signed agreement didn't verify.", "deal.failed.witness": "The witness's signature did not verify, so this page cannot say when these records existed.", "deal.failed.altered": "The contents of step {n} do not match what was sealed.", "deal.failed.altered.several": "Steps {n} hold contents that do not match what those steps sealed.", "deal.failed.altered.rest": "The other steps passed their checks and are shown below.", "deal.failed.altered.rest.one": "The other step passed its checks and is shown below.", "deal.failed.other": "The verifier did not pass this file.", "deal.failed.next": "Get a new copy of this file and open it here. If someone sent it to you, ask them to send it again. If you made it from your own records, make it again.", "deal.card.payment.failed": "As recorded, not trusted", "deal.top.settled": "Settled, as your records show", "deal.top.settled.report": "Settled, as the holder's records show", "deal.top.settled.report.seller": "Settled, as the seller's records show", "deal.top.settled.report.buyer": "Settled, as the buyer's records show", "deal.top.settled.seller": "Sale settled, as your records show", "deal.top.settled.seller.report": "Sale settled, as the holder's records show", "deal.top.settled.seller.report.seller": "Sale settled, as the seller's records show", "deal.top.settled.seller.report.buyer": "Sale settled, as the buyer's records show", "deal.top.ruled_not_met": "Ruled: {term} not met", "deal.top.ruled_not_met.provisional": "Provisionally ruled: {term} not met", "deal.top.ruled_met": "Ruled: {term} met", "deal.top.ruled_met.provisional": "Provisionally ruled: {term} met", "deal.top.remedied": "Settled after a remedy: {term} not met, remedy made", "deal.top.none_due": "Settled: no term came due", "deal.top.paid_waiting": "Payment recorded. Waiting for the seller to say it too", "deal.top.paid_waiting.seller": "Payment recorded as received. Waiting for the buyer to say it too", "deal.top.waiting": "Waiting for the seller to say it too", "deal.top.waiting.seller": "Waiting for the buyer to say it too", "deal.top.holder_said": "You've said how it went. Waiting for the seller to say.", "deal.top.holder_said.seller": "You've said how it went. Waiting for the buyer to say.", "deal.top.holder_said.report": "The holder has said how it went. Waiting for the other side to say.", "deal.top.holder_said.report.seller": "The seller has said how it went. Waiting for the other side to say.", "deal.top.holder_said.report.buyer": "The buyer has said how it went. Waiting for the other side to say.", "deal.top.paid_holder_said": "Payment recorded. You've said how it went; waiting for the seller to say.", "deal.top.paid_holder_said.seller": "Payment recorded as received. You've said how it went; waiting for the buyer to say.", "deal.top.paid_holder_said.report": "Payment recorded. The holder has said how it went; waiting for the other side to say.", "deal.top.paid_holder_said.report.seller": "Payment recorded. The seller has said how it went; waiting for the other side to say.", "deal.top.paid_holder_said.report.buyer": "Payment recorded. The buyer has said how it went; waiting for the other side to say.", "deal.top.paid_holder_said.cash": "Payment recorded as received in cash. You've said how it went; waiting for the buyer to say.", "deal.top.paid_holder_said.cash.report": "Payment recorded as received in cash. The holder has said how it went; waiting for the other side to say.", "deal.top.paid_holder_said.cash.report.seller": "Payment recorded as received in cash. The seller has said how it went; waiting for the other side to say.", "deal.top.paid_holder_said.cash.report.buyer": "Payment recorded as received in cash. The buyer has said how it went; waiting for the other side to say.", "deal.top.other_said": "The seller has said how it went. Waiting for you to say.", "deal.top.other_said.seller": "The buyer has said how it went. Waiting for you to say.", "deal.top.other_said.report": "The other side has said how it went. Waiting for the holder to say.", "deal.top.other_said.report.seller": "The other side has said how it went. Waiting for the seller to say.", "deal.top.other_said.report.buyer": "The other side has said how it went. Waiting for the buyer to say.", "deal.top.paid_other_said": "Payment recorded. The seller has said how it went; waiting for you to say.", "deal.top.paid_other_said.seller": "Payment recorded as received. The buyer has said how it went; waiting for you to say.", "deal.top.paid_other_said.report": "Payment recorded. The other side has said how it went; waiting for the holder to say.", "deal.top.paid_other_said.report.seller": "Payment recorded. The other side has said how it went; waiting for the seller to say.", "deal.top.paid_other_said.report.buyer": "Payment recorded. The other side has said how it went; waiting for the buyer to say.", "deal.top.paid_other_said.cash": "Payment recorded as received in cash. The buyer has said how it went; waiting for you to say.", "deal.top.paid_other_said.cash.report": "Payment recorded as received in cash. The other side has said how it went; waiting for the holder to say.", "deal.top.paid_other_said.cash.report.seller": "Payment recorded as received in cash. The other side has said how it went; waiting for the seller to say.", "deal.top.paid_other_said.cash.report.buyer": "Payment recorded as received in cash. The other side has said how it went; waiting for the buyer to say.", "deal.top.paid_none_said": "Payment recorded. Neither side has said yet whether the other terms were met.", "deal.top.refund.sent.own": "You recorded refunding the buyer {amount}. This file holds no record of the buyer receiving the money.", "deal.top.refund.sent.shared": "The seller recorded refunding the buyer {amount}. This file holds no record of the buyer receiving the money.", "deal.top.refund.sent.own.several": "You recorded refunds of {amount} in total to the buyer. This file holds no record of the buyer receiving the money.", "deal.top.refund.sent.own.apart": "You recorded refunds of {amount} to the buyer. This file holds no record of the buyer receiving the money.", "deal.top.refund.sent.own.same": "You made {n} refund records with the same transfer reference. This file holds no record of the buyer receiving the money.", "deal.top.refund.sent.own.some": "You recorded {n} refunds, some under the same transfer reference, so they may be one transfer recorded more than once. This copy holds no record of the buyer receiving the money.", "deal.top.refund.sent.shared.several": "The seller recorded refunds of {amount} in total to the buyer. This file holds no record of the buyer receiving the money.", "deal.top.refund.sent.shared.apart": "The seller recorded refunds of {amount} to the buyer. This file holds no record of the buyer receiving the money.", "deal.top.refund.sent.shared.same": "The seller made {n} refund records with the same transfer reference. This file holds no record of the buyer receiving the money.", "deal.top.refund.sent.shared.some": "The seller recorded {n} refunds, some under the same transfer reference, so they may be one transfer recorded more than once. This copy holds no record of the buyer receiving the money.", "deal.top.refund.sent.buyer": "The seller recorded refunding you {amount}. This file holds no record of you receiving the money.", "deal.top.refund.sent.buyer.several": "The seller recorded refunds of {amount} in total to you. This file holds no record of you receiving the money.", "deal.top.refund.sent.buyer.apart": "The seller recorded refunds of {amount} to you. This file holds no record of you receiving the money.", "deal.top.refund.sent.buyer.same": "The seller made {n} refund records with the same transfer reference. This file holds no record of you receiving the money.", "deal.top.refund.sent.buyer.some": "The seller recorded {n} refunds, some under the same transfer reference, so they may be one transfer recorded more than once. This copy holds no record of you receiving the money.", "deal.top.refund.both.buyer.one": "The seller recorded refunding {sent}; you recorded receiving {received} of it.", "deal.top.refund.both.buyer.several": "The seller recorded refunds of {sent} in total; you recorded receiving {received} of it.", "deal.top.refund.both.seller.one": "You recorded refunding {sent}; the buyer recorded receiving {received} of it.", "deal.top.refund.both.seller.several": "You recorded refunds of {sent} in total; the buyer recorded receiving {received} of it.", "deal.top.refund.both.shared.one": "The seller recorded refunding {sent}; the buyer recorded receiving {received} of it.", "deal.top.refund.both.shared.several": "The seller recorded refunds of {sent} in total; the buyer recorded receiving {received} of it.", "deal.top.refund.received.own": "You recorded receiving {amount} back. This file holds no record of the seller paying the money.", "deal.top.refund.received.own.several": "You recorded receiving {amount} back in total. This file holds no record of the seller paying the money.", "deal.top.refund.received.own.count": "You recorded receiving {n} refunds. This file holds no record of the seller paying the money.", "deal.top.paid_back": "The buyer recorded paying {amount} back to the seller.", "deal.top.paid_back.own": "You recorded paying {amount} back to the seller.", "deal.top.paid_back.two_transfers": "The two sides' records give different references of the same kind, so this page does not show them as one transfer.", "deal.top.paid_back.no_receipt": "This file holds no record of the seller receiving the money.", "deal.top.paid_back.received.own": "You recorded receiving {amount} from the buyer.", "deal.top.refund.received.paid": "Payment recorded; you recorded receiving {amount} back.", "deal.top.refund.received.paid.several": "Payment recorded; you recorded receiving {amount} back in total.", "deal.top.refund.received.paid.count": "Payment recorded; you recorded receiving {n} refunds.", "deal.top.refund.shared.full": "Payment recorded and refunded: the buyer recorded receiving {amount} back.", "deal.top.refund.shared.full.several": "Payment recorded and refunded: the buyer recorded receiving {amount} back in total.", "deal.top.refund.shared.part": "Payment recorded; the buyer recorded receiving {amount} back.", "deal.top.refund.shared.part.several": "Payment recorded; the buyer recorded receiving {amount} back in total.", "deal.top.refund.shared.part.count": "Payment recorded; the buyer recorded receiving {n} refunds.", "deal.top.paid_none_said.cash": "Payment recorded as received in cash. Neither side has said yet whether the other terms were met.", "deal.top.payment_failed": "The payment is recorded as failed. No completed payment for the purchase is recorded.", "deal.top.payment_failed.seller": "The buyer's payment is recorded as failed. No completed payment for the sale is recorded.", "deal.top.by_other.seller": "The buyer recorded paying {amount}", "deal.top.by_other.unread.seller": "The buyer recorded a payment", "deal.top.by_other.as_failed.seller": "The buyer recorded a payment as failed", "deal.top.unmatched": "This page can't match it to the offer.", "deal.top.by_other.several.seller": "The buyer recorded the payments", "deal.top.by_other.none.own.seller": "You haven't recorded receiving it.", "deal.top.by_other.none.own.seller.several": "You haven't recorded receiving them.", "deal.top.by_other.none.copy.seller": "This copy holds no record of the seller receiving it.", "deal.top.by_other.failed.own.seller": "You recorded it as failed.", "deal.top.by_other.failed.copy.seller": "The seller recorded it as failed.", "deal.top.by_other.buyer": "The seller recorded receiving {amount}", "deal.top.by_other.several.buyer": "The seller recorded receiving the payments", "deal.top.by_other.none.own.buyer": "You haven't recorded paying it.", "deal.top.by_other.none.own.buyer.several": "You haven't recorded paying them.", "deal.top.by_other.none.copy.buyer": "This copy holds no record of the buyer paying it.", "deal.top.by_other.failed.own.buyer": "You recorded it as failed.", "deal.top.by_other.failed.copy.buyer": "The buyer recorded it as failed.", "deal.top.paid_only": "Payment recorded", "deal.top.paid_only.seller": "Payment recorded as received", "deal.top.paid_only.cash": "Payment recorded as received in cash", "deal.top.other_not_met": "The seller said {term} was not met. You can dispute it until {until}.", "deal.top.other_not_met.seller": "The buyer said {term} was not met. You can dispute it until {until}.", "deal.top.other_not_met.report": "The other side said {term} was not met. Either side can dispute it until {until}.", "deal.top.other_not_met.nodate": "The seller said {term} was not met.", "deal.top.other_not_met.nodate.count": "The seller said {term} was not met ({count} shipped).", "deal.top.other_not_met.nodate.seller": "The buyer said {term} was not met.", "deal.top.other_not_met.nodate.report": "The other side said {term} was not met.", "deal.top.going": "Going as agreed so far", "deal.top.going.sub": "Both sides said the {terms} terms were met. Either side can dispute a term until {until}.", "deal.top.going.sub.one": "Both sides said {terms} was met. Either side can dispute a term until {until}.", "deal.top.going.sub.nodate": "Both sides said the {terms} terms were met. Either side can dispute a term.", "deal.top.going.sub.one.nodate": "Both sides said {terms} was met. Either side can dispute a term.", "deal.top.going.sub.nodispute": "Both sides said the {terms} terms were met.", "deal.top.going.sub.one.nodispute": "Both sides said {terms} was met.", "deal.nodispute": "You cannot dispute a deal in the guest run.", "deal.unsigned": "This is your own record. The shop did not sign it or agree to its dates. You can't raise a dispute on this purchase from here yet. Contact the shop directly.", "deal.unsigned.seller": "This is your own record. The buyer did not sign it, so it does not show that they agreed to its terms. You can't raise a dispute on this sale from here yet. Contact the buyer directly.", "deal.unsigned.delivery.shop": "Your agent recorded that the shop said it would arrive by {date}.", "deal.unsigned.delivery.shop.seller": "Your agent recorded that you said it would arrive by {date}.", "deal.unsigned.delivery.agent": "Your agent recorded no delivery date from the shop. It set {date} as the date to check by.", "deal.unsigned.delivery.agent.seller": "Your agent recorded no delivery date from you. It set {date} as the date to check by.", "deal.unsigned.refund": "Refund policy link your agent recorded:", "deal.unsigned.delivery.shop.other": "The buyer's agent recorded that the shop said it would arrive by {date}.", "deal.unsigned.delivery.shop.other.seller": "The seller's agent recorded that the seller said it would arrive by {date}.", "deal.unsigned.delivery.agent.other": "The buyer's agent recorded no delivery date from the shop. It set {date} as the date to check by.", "deal.unsigned.delivery.agent.other.seller": "The seller's agent recorded no delivery date from the seller. It set {date} as the date to check by.", "deal.unsigned.refund.other": "Refund policy link the buyer's agent recorded:", "deal.unsigned.refund.other.seller": "Refund policy link the seller's agent recorded:", "deal.unsigned.link.offsite": "This link is not on {site}.", "deal.unsigned.link.nosite": "This page does not know the shop's own site.", "deal.unsigned.link.nosite.seller": "This page does not know your own site.", "deal.unsigned.link.nosite.seller.report": "This page does not know the seller's own site.", "deal.top.open": "Still open: each step is below", "deal.top.cannot_tell": "{count} cash payments of {amount} are recorded for one term, so this page cannot tell what was paid.", "deal.top.in_dispute": "In dispute before the adjudicator", "deal.top.in_disagreement": "The two sides' statements differ", "deal.top.state.awaiting_agreement": "Awaiting agreement", "deal.top.state.not_started": "Not started", "deal.top.terms_recorded": "Terms recorded, no payment result yet", "receipt_page.you_chose.none_sealed": "(no act or payment sealed yet)", "receipt_page.you_said_no.state": "You said no", "receipt_page.you_said_no.line": "No order or payment is recorded.", "receipt_page.terms_pack": "Terms pack: {id} {version}, digest {digest}", "deal.seal.done": "Done: recorded as settled", "deal.seal.not_as_agreed": "Didn't go as agreed", "deal.seal.waiting": "Waiting", "deal.top.ruled.line.count.named": "{name}'s own record says it shipped {count}. The ruling records that. It doesn't move money.", "deal.top.ruled.line.count": "The seller's own record says it shipped {count}. The ruling records that. It doesn't move money.", "deal.top.ruled.line.named": "{name}'s own record says {term} was not met. The ruling records that. It doesn't move money.", "deal.top.ruled.line": "The seller's own record says {term} was not met. The ruling records that. It doesn't move money.", "deal.seal.short": "Intact, not true: the seal says the records are unchanged, not that what they say is true.", "deal.card.status.done": "Settled", "deal.card.status.ruled_not_met": "Ruled not met", "deal.card.status.ruled_met": "Ruled met", "deal.card.status.ruled_not_met.provisional": "Provisionally ruled not met", "deal.card.status.ruled_met.provisional": "Provisionally ruled met", "deal.stamp.reported": "Reported, not checked here", "deal.stamp.both_sides": "Both sides signed", "deal.stamp.both_sides.filled": "The other side's signed agreement is in this copy, as the verifier reported. It covers the agreement, not its outcome.", "deal.stamp.both_sides.open": "No signed agreement from the other side in this copy", "deal.stamp.both_sides.not_arrived": "No signed agreement from the other side had arrived when this page was made.", "deal.stamp.both_sides.circle_left_out": "Other side: not in this copy", "deal.stamp.both_sides.circle_not_received": "Other side: not received", "deal.stamp.both_sides.not_checked": "Not checked here", "deal.stamp.both_sides.failed": "Didn't verify", "deal.stamp.time_stamped": "Witnessed", "deal.stamp.time_stamped.filled": "{witness} · {at}, checked by your verifier", "deal.stamp.time_stamped.open": "Not time-stamped yet", "deal.stamp.time_stamped.not_checked": "Not checked here", "deal.stamp.time_stamped.failed": "Didn't verify", "deal.stamp.countersigned": "Countersigned", "deal.stamp.countersigned.open": "Not countersigned", "deal.trust.fact.no_countersignature": "No countersignature", "deal.stamp.countersigned.not_checked": "Not checked here", "deal.steps.lede": "{count} sealed steps in this copy. Tap a step to see the words that were sealed.", "deal.steps.none": "This copy carries no sealed steps.", "deal.steps.count": "{count} sealed steps", "deal.steps.count.one": "1 sealed step", "deal.trust.fold.reported": "◐ {n} reported, not checked here", "deal.proof.checked.own": "Checked by your {by} at {at}, not by this page", "deal.step.withheld": "A sealed step whose contents are not in this copy", "deal.step.altered": "This copy holds contents for this step that do not match what the step sealed.", "deal.step.agree": "Deal agreed", "deal.step.agree.recorded": "Order terms recorded", "deal.step.settle.payer": "Payment recorded as settled: {amount}", "deal.step.settle.payee": "Payment recorded as received: {amount}", "deal.step.settle.cash": "The seller recorded {amount} received in cash. This is their own statement: no payment reference confirms it.", "deal.step.settle.refund.cash.own": "You recorded a refund of {amount} received in cash. This is your own statement: no payment reference confirms it.", "deal.step.settle.refund.cash.buyer": "The buyer recorded a refund of {amount} received in cash. This is their own statement: no payment reference confirms it.", "deal.step.settle.cash.buyer": "The buyer recorded {amount} received in cash. This is their own statement: no payment reference confirms it.", "deal.step.settle.cash.named": "{name} recorded {amount} received in cash. This is their own statement: no payment reference confirms it.", "deal.step.settle.cash.own": "You recorded {amount} received in cash. This is your own statement: no payment reference confirms it.", "deal.cash.count.2": "Two", "deal.cash.count.3": "Three", "deal.cash.count.4": "Four", "deal.cash.count.5": "Five", "deal.cash.count.6": "Six", "deal.cash.count.7": "Seven", "deal.cash.count.8": "Eight", "deal.cash.count.9": "Nine", "deal.cash.count.10": "Ten", "deal.cash.twice": "{count} cash payments of {amount} are recorded against this term, which asks for one. This page cannot tell a second payment from one payment recorded twice.", "deal.step.statement": "Your agent recorded: {said}", "deal.step.statement.report": "The holder's agent recorded: {said}", "deal.step.statement.report.seller": "The seller's agent recorded: {said}", "deal.step.statement.report.buyer": "The buyer's agent recorded: {said}", "deal.step.other": "A {kind} record", "deal.drawer.time": "When", "deal.drawer.leg": "Payment", "deal.drawer.payment_ref": "Payment reference", "deal.drawer.payment_ref.cash": "None: cash has no reference.", "deal.drawer.role": "Side", "deal.drawer.record": "Record ID", "deal.drawer.seq": "log entry {seq}", "deal.drawer.leaf": "checkpoint position {leaf}", "deal.section.proof": "Is this record intact?", "deal.proof.lede.passed": "The verifier passed every test when this page was made. The page shows its answer; it did not re-check by itself.", "deal.proof.lede.partial": "The verifier passed every test it ran when this page was made; a test marked ○ was not checked here. The page shows its answer; it did not re-check by itself.", "deal.proof.lede.passed.here": "The verifier passed every test when this page was made. A ✓ is a test this page ran itself too; a ◐ is the verifier's answer alone.", "deal.proof.lede.passed.here.own": "Every test passed when this page was made. A ✓ is a test this page or your verifier checked; a ◐ is one someone else reported.", "deal.proof.lede.partial.here.own": "Every test that ran passed when this page was made; a test marked ○ was not checked here. A ✓ is a test this page or your verifier checked; a ◐ is one someone else reported.", "deal.proof.lede.partial.here": "The verifier passed every test it ran when this page was made; a test marked ○ was not checked here. A ✓ is a test this page ran itself too; a ◐ is the verifier's answer alone.", "deal.proof.lede.failed": "No. The verifier reported a test that failed.", "deal.proof.lede.none": "This page was not given the verifier's answer for each test. Download the proof file and check it yourself. How: under Technical details.", "deal.proof.producer_signatures": "Each step is signed by the key that made it", "deal.proof.interval_coverage": "No step missing from first to last", "deal.proof.graph_closure": "Each step links to the one before", "deal.proof.per_record_membership": "Every step is in this deal's log", "deal.proof.checkpoint": "The log's summary adds up", "deal.proof.witness.filled": "Witness time-stamp: {witness} at {at}, as the verifier reported on your own book", "deal.proof.witness.open": "Witness time-stamp: not checked here: this copy carries no witness time-stamp", "deal.proof.witness.not_checked": "Witness time-stamp: not checked here", "deal.proof.witness.failed": "Witness time-stamp: didn't verify", "deal.proof.status.pass": "passed", "deal.proof.status.fail": "failed", "deal.proof.status.withheld": "not checked here: the verifier did not run this test on this copy", "deal.check.tool": "The verifier is capsulectl verify, the command that checks this file.", "deal.check.title": "Check it yourself", "deal.check.no_command": "Download the proof file and run capsulectl deal verify --bundle on it.", "deal.check.expect": "Expect: {verdict}, proof fingerprint (bundle_digest) {fingerprint} (a new report of the same deal is a new file with a new code; adding a countersignature does not change it).", "deal.check.expect.verdict": "VALID", "deal.check.download.command": "capsulectl deal verify --bundle {file}", "deal.sep.list": "; ", "deal.sep.dot": " · ", "deal.sep.sentence": " ", "deal.sep.comma": ", ", "deal.dash": "-", "deal.term_value": "{term}: {value}", "deal.problem.ruled": "{term}: ruled not met, against the {side}", "deal.problem.ruled.bare": "{term}: ruled not met", "deal.problem.ruled.provisional": "{term}: provisionally ruled not met, against the {side}", "deal.problem.ruled.bare.provisional": "{term}: provisionally ruled not met", "deal.not_proven.true": "That what the agents said was true. Only that it wasn't changed after sealing.", "deal.not_proven.who": "Who made the records. The signing key is on your agent's machine.", "deal.not_proven.who.report": "Who made the records. The signing key is on the holder's agent's machine.", "deal.not_proven.who.report.seller": "Who made the records. The signing key is on the machine of the seller's agent.", "deal.not_proven.who.report.buyer": "Who made the records. The signing key is on the machine of the buyer's agent.", "deal.not_proven.goods": "That the goods shipped or arrived.", "deal.closing.paid": "The payment is recorded as {status}; this page checks no payment proof.", "deal.closing.deposit": "A deposit is recorded as paid; this page checks no proof of payment.", "deal.closing.refund_stated.buyer": "The payment is recorded as settled. The seller recorded a refund that you have not recorded receiving; this page checks no payment proof.", "deal.closing.refund_stated.seller": "The payment is recorded as settled. You recorded a refund; this copy holds no record of the buyer receiving it; this page checks no payment proof.", "deal.closing.refund_stated.shared": "The payment is recorded as settled. The seller recorded a refund; this copy holds no record of the buyer receiving it; this page checks no payment proof.", "deal.closing.refund_stated.buyer.several": "The payment is recorded as settled. The seller recorded refunds that you have not recorded receiving; this page checks no payment proof.", "deal.closing.refund_stated.seller.several": "The payment is recorded as settled. You recorded refunds; this copy holds no record of the buyer receiving them; this page checks no payment proof.", "deal.closing.refund_stated.shared.several": "The payment is recorded as settled. The seller recorded refunds; this copy holds no record of the buyer receiving them; this page checks no payment proof.", "deal.closing.refunded": "The payment and its refund are recorded as settled; this page checks no payment proof.", "deal.closing.no_payment_proof": "This page checks no payment proof.", "deal.closing.cash": "The seller recorded the payment as received in cash; no payment reference confirms it.", "deal.closing.cash.own": "You recorded the payment as received in cash; no payment reference confirms it.", "deal.not_proven.outside": "Anything outside this deal.", "deal.section.else": "What else is in this receipt", "deal.else.problems": "Problems spotted", "deal.else.problems.none": "None reported.", "deal.problems.row.none": "Problems spotted: none reported", "deal.problems.row.count": "Problems spotted: {n}", "deal.problems.row.withheld": "Problems spotted: not shown", "deal.else.whose": "Whose records these are", "deal.else.whose.text": "Only your side's records are here. The seller keeps its own copy, signed by them.", "deal.else.whose.text.report": "Only the holder's side's records are here.", "deal.else.whose.text.report.seller": "Only the seller's records are here.", "deal.else.whose.text.report.buyer": "Only the buyer's records are here.", "deal.else.whose.text.seller": "Only your side's records are here. The buyer keeps its own copy, signed by them.", "deal.else.same_keys": "Sellers you deal with can tell, by comparing their records, that you are the same buyer. Your agent uses the same keys with all of them.", "deal.else.half": "The other side's agreement", "deal.half.open": "Open the other side's agreement", "deal.half.record_absent": "The other side's record of the agreement", "deal.half.record_absent.buyer": "The buyer's record of the agreement", "deal.half.record_absent.seller": "The seller's record of the agreement", "deal.half.open.buyer": "Open the buyer's agreement", "deal.half.open.seller": "Open the seller's agreement", "deal.half.yours": "your own records", "deal.notice.challenged.buyer": "The buyer challenged the ruling on {term}", "deal.notice.challenged.seller": "The seller challenged the ruling on {term}", "deal.half.back": "Back to the receipt", "deal.else.half.text": "This copy carries the seller's signed agreement, which the verifier checked. It covers their agreement only, not anything after it.", "deal.else.half.text.seller": "This copy carries the buyer's signed agreement, which the verifier checked. It covers their agreement only, not anything after it.", "deal.footer.times": "Times are in your time zone.", "deal.footer.private": "This file is your private copy: to show this deal to someone, send them the copy made for them.", "deal.footer.shared": "This is a shared copy of the holder's records.", "deal.footer.shared.report.seller": "This is a shared copy of the seller's records.", "deal.footer.shared.report.buyer": "This is a shared copy of the buyer's records.", "deal.footer.after": "Records sealed after {at} are not in this receipt.", "deal.depth.l1.checkers": "For checkers: every sealed record", "deal.depth.l2.technical": "Technical details", "deal.section.rungs": "What this copy carries", "deal.col.step": "Step", "deal.col.what": "What", "deal.col.kind": "Kind", "deal.col.place": "Place in the log (entry · checkpoint position)", "deal.col.shown": "Shown", "deal.inventory.shown": "Shown", "deal.inventory.withheld": "Withheld", "deal.inventory.altered": "Does not match", "deal.inventory.log": "Log", "deal.inventory.fingerprint": "Proof fingerprint", "deal.inventory.profile": "Profile checked against", "deal.inventory.producer": "Producer version", "deal.inventory.not_recorded": "not recorded", "deal.inventory.pack": "Wording pack", "deal.inventory.words": "Words", "deal.words.pack": "{id} {sha}", "deal.step.perform.delivered": "Recorded as delivered", "deal.step.perform.shipped": "Recorded as shipped", "deal.step.perform.return_used": "The buyer recorded a return: used", "deal.step.perform.return_unused": "The buyer recorded a return: unused", "deal.step.perform.return_received_used": "The seller recorded receiving the return: used", "deal.step.perform.return_received_unused": "The seller recorded receiving the return: unused", "deal.step.perform.other": "Recorded an act this page has no words for", "deal.step.perform.counted": "Shipped {count}, said {term} was not met", "deal.step.perform.not_met": "Said {term} was not met", "deal.else.whose.text.seller.report": "Only the holder's side's records are here.", "deal.else.whose.text.seller.report.seller": "Only the seller's records are here.", "deal.else.whose.text.seller.report.buyer": "Only the buyer's records are here.", "deal.else.half.text.report": "This copy carries the other side's signed agreement, which the verifier checked. It covers their agreement only, not anything after it.", "deal.card.payment.status": "Recorded as {status}", "deal.card.payment.several": "{count} payment records; see the steps", "deal.step.settle.status": "Payment recorded as {status}: {amount}", "deal.step.settle.refund": "Refund recorded as {status}: {amount}", "deal.step.owed.received.own": "You recorded receiving {amount}", "deal.step.owed.received.own.cashback": "You recorded receiving {amount} (cashback)", "deal.step.owed.received.own.cashback.cash": "You recorded receiving {amount} in cash (cashback)", "deal.step.owed.received.buyer": "The buyer recorded receiving {amount}", "deal.step.owed.received.buyer.cashback": "The buyer recorded receiving {amount} (cashback)", "deal.step.owed.received.buyer.cashback.cash": "The buyer recorded receiving {amount} in cash (cashback)", "deal.step.owed.received.seller": "The seller recorded receiving {amount}", "deal.step.owed.received.seller.cashback": "The seller recorded receiving {amount} (cashback)", "deal.step.owed.received.seller.cashback.cash": "The seller recorded receiving {amount} in cash (cashback)", "deal.step.owed.paid.own": "You recorded paying {amount}", "deal.step.owed.paid.own.cashback": "You recorded paying {amount} (cashback)", "deal.step.owed.paid.own.cashback.cash": "You recorded paying {amount} in cash (cashback)", "deal.step.owed.paid.buyer": "The buyer recorded paying {amount}", "deal.step.owed.paid.buyer.cashback": "The buyer recorded paying {amount} (cashback)", "deal.step.owed.paid.buyer.cashback.cash": "The buyer recorded paying {amount} in cash (cashback)", "deal.step.owed.paid.seller": "The seller recorded paying {amount}", "deal.step.owed.paid.seller.cashback": "The seller recorded paying {amount} (cashback)", "deal.step.owed.paid.seller.cashback.cash": "The seller recorded paying {amount} in cash (cashback)", "deal.step.refund.sent.own": "You recorded refunding {amount} to the buyer.", "deal.step.refund.sent.own.buyer": "You recorded paying {amount} back to the seller.", "deal.step.refund.sent.seller": "The seller recorded refunding {amount} to the buyer.", "deal.step.refund.sent.buyer": "The buyer recorded paying {amount} back to the seller.", "deal.step.refund.received.own": "You recorded receiving a {amount} refund.", "deal.step.refund.received.buyer": "The buyer recorded receiving a {amount} refund.", "deal.step.refund.received.seller": "The seller recorded receiving a {amount} refund.", "deal.step.settle.other.received.seller": "The seller recorded receiving {amount}", "deal.step.settle.other.received.buyer": "The buyer recorded receiving {amount}", "deal.step.settle.other.paid.seller": "The seller recorded paying {amount}", "deal.step.settle.other.paid.buyer": "The buyer recorded paying {amount}", "deal.step.settle.other.status.seller": "The seller recorded a payment of {amount} as {status}", "deal.step.settle.other.status.buyer": "The buyer recorded a payment of {amount} as {status}", "deal.agreement.state": "Agreement: {state}", "deal.step.statement.other": "The other side's agent recorded: {said}", "deal.step.names.ruling": "You recorded that the ruling on {term} reached you", "deal.step.names.ruling.report": "The holder recorded that the ruling on {term} reached them", "deal.step.names.ruling.report.seller": "The seller recorded that the ruling on {term} reached them", "deal.step.names.ruling.report.buyer": "The buyer recorded that the ruling on {term} reached them", "deal.step.names.ruling.other": "The other side recorded that the ruling on {term} reached them", "deal.step.names.ruling.unread": "You recorded that a ruling reached you; this copy does not carry it", "deal.step.names.ruling.unread.report": "The holder recorded that a ruling reached them; this copy does not carry it", "deal.step.names.ruling.unread.report.seller": "The seller recorded that a ruling reached them; this copy does not carry it", "deal.step.names.ruling.unread.report.buyer": "The buyer recorded that a ruling reached them; this copy does not carry it", "deal.step.names.ruling.unread.other": "The other side recorded that a ruling reached them; this copy does not carry it", "deal.step.names.cancellation": "You recorded that the deal's cancellation reached you", "deal.step.names.cancellation.report": "The holder recorded that the deal's cancellation reached them", "deal.step.names.cancellation.report.seller": "The seller recorded that the deal's cancellation reached them", "deal.step.names.cancellation.report.buyer": "The buyer recorded that the deal's cancellation reached them", "deal.step.names.cancellation.other": "The other side recorded that the deal's cancellation reached them", "deal.step.as_recorded": "As recorded by you", "deal.step.as_recorded.report": "As recorded by the holder", "deal.step.as_recorded.report.seller": "As recorded by the seller", "deal.step.as_recorded.report.buyer": "As recorded by the buyer", "deal.step.dispute.dispute": "You disputed {term}", "deal.step.dispute.withdrawal": "You withdrew the dispute on {term}", "deal.step.dispute.challenge": "You challenged a ruling", "deal.step.dispute.other": "A {kind} record", "deal.step.dispute.dispute.report": "The holder disputed {term}", "deal.step.dispute.dispute.report.seller": "The seller disputed {term}", "deal.step.dispute.dispute.report.buyer": "The buyer disputed {term}", "deal.step.dispute.dispute.other": "The other side disputed {term}", "deal.step.dispute.withdrawal.report": "The holder withdrew the dispute on {term}", "deal.step.dispute.withdrawal.report.seller": "The seller withdrew the dispute on {term}", "deal.step.dispute.withdrawal.report.buyer": "The buyer withdrew the dispute on {term}", "deal.step.dispute.withdrawal.other": "The other side withdrew the dispute on {term}", "deal.step.dispute.challenge.report": "The holder challenged a ruling", "deal.step.dispute.challenge.report.seller": "The seller challenged a ruling", "deal.step.dispute.challenge.report.buyer": "The buyer challenged a ruling", "deal.step.dispute.challenge.other": "The other side challenged a ruling", "deal.step.kind.ruling": "A ruling whose term this copy does not carry", "deal.step.statement.empty": "A statement whose terms this copy does not carry", "deal.step.said": "Your agent recorded that {said}", "deal.step.said.report": "The holder's agent recorded that {said}", "deal.step.said.report.seller": "The seller's agent recorded that {said}", "deal.step.said.report.buyer": "The buyer's agent recorded that {said}", "deal.step.said.other": "The other side's agent recorded that {said}", "deal.step.said.adjudicator.buyer": "The buyer's agent recorded that {said}", "deal.step.said.adjudicator.seller": "The seller's agent recorded that {said}", "deal.said.met.one": "{terms} was met", "deal.said.met.many": "{terms} were met", "deal.said.not_met.one": "{terms} was not met", "deal.said.not_met.many": "{terms} were not met", "deal.sep.and": " and ", "deal.value.unread": "not in this copy", "deal.book.holder.report": "the holder's book", "deal.book.holder.report.seller": "the seller's book", "deal.book.holder.report.buyer": "the buyer's book", "deal.step.ruling.provisional": "Provisional ruling on {term}: {value}", "deal.step.ruling.final": "Final ruling on {term}: {value}", "deal.step.ruling.against.provisional": "Provisional ruling on {term}: {value}, against the {side}", "deal.step.ruling.against.final": "Final ruling on {term}: {value}, against the {side}", "deal.drawer.book": "Recorded in", "deal.book.holder": "your book", "deal.book.other": "the other side's book", "deal.book.adjudicator": "the adjudicator's book", "deal.drawer.term": "Term", "deal.drawer.adjudicated": "Adjudicated: {value}, {final}", "deal.drawer.adjudicated.against": "Adjudicated: {value}, against the {side}, {final}", "deal.drawer.adjudicated.final": "final", "deal.drawer.adjudicated.not_final": "provisional", "deal.drawer.adjudicated.forum": "Forum: {forum}", "deal.drawer.adjudicated.digest": "Ruling digest: {digest}", "deal.drawer.adjudicated.recourse": "Recourse agreed: {forums}", "deal.drawer.adjudicated.recourse.unread": "Recourse agreed: not in this copy", "deal.forum.auto_twin": "comparing both sides' records", "deal.forum.auto_ref": "an automatic referee", "deal.forum.network": "a referee from a network", "deal.forum.rail": "the payment provider's dispute process", "deal.forum.external": "an adjudicator the deal names", "deal.drawer.adjudicator": "Adjudicator key", "deal.drawer.remedy": "Remedy ordered", "deal.drawer.names.ruling": "Ruling received", "deal.drawer.names.cancellation": "Cancellation received", "deal.drawer.names.unread": "not in this copy", "deal.drawer.cites_statement": "Statement it cites", "deal.drawer.cites_statement.unread": "not in this copy", "deal.rung.unwitnessed": "No witness time-stamp: this copy carries no witness receipt.", "deal.countersign.none": "Not countersigned in this copy. Another copy of this deal may carry its own countersignature.", "deal.section.book_records": "Other records in this file", "deal.book_records.lede": "Records this file carries beside the deal's own, such as the ruling, shown as they were recorded.", "deal.book_records.lede.shared": "Records this file carries beside the deal's own, such as the ruling, shown as they were recorded. Their times are left out of this copy.", "deal.check.mldsa.flag.own": " --profile NAME", "deal.check.mldsa.flag.shared": " --trusted-cose-key KEY", "deal.check.mldsa.note.own": "These records are signed with ML-DSA, so the check needs your public key. Your profile that recorded this deal holds it: put that profile's name in place of NAME. Without the key the result is INCOMPLETE.", "deal.check.mldsa.note.shared": "These records are signed with ML-DSA, so the check needs the public key of whoever signed them. Get it from them, not from this file, and put it in place of KEY (COSE_Key, as hex). Without the key the result is INCOMPLETE. Give --trusted-cose-key once for each signer.", "deal.check.page": "On this page's own file, as capsulectl gave it:", "deal.check.download": "On the downloaded proof file:", "deal.stamp.countersigned.filled": "{signer} signed this record too · key not tied to any record key in this file · {at}, by their clock", "deal.stamp.countersigned.filled_copy": "Countersigned by {signer} at {at}, through record {k} of {n}.", "deal.stamp.countersigned.partial_copy": "Countersigned by {signer} at {at}, through record {k} of {n} only.", "deal.stamp.countersigned.partial_copy_not_listed": "Countersigned by {signer} at {at}, through record {k} of {n} only. Its directory entry does not list it as independent of the parties.", "deal.stamp.countersigned.filled_copy_not_listed": "Countersigned by {signer} at {at}, through record {k} of {n}. Its directory entry does not list it as independent of the parties.", "deal.stamp.countersigned.failed": "Didn't verify", "deal.stamp.countersigned.self": "Not independent: signed by a key that signs a record in this Bundle, or by one named as its producer's", "deal.stamp.countersigned.unresolved": "Countersigned by an unlisted key", "deal.else.problems.withheld": "Not shown: each term's status is withheld from this reader", "deal.card.payment.settled": "Recorded as settled", "deal.card.payment.refund.sent.buyer.full": "The seller recorded refunding it in full · you have not recorded receiving it", "deal.card.payment.refund.sent.shared.full": "The seller recorded refunding it in full · this copy holds no record of the buyer receiving it", "deal.card.payment.refund.sent.seller.full": "You recorded refunding it in full · this copy holds no record of the buyer receiving it", "deal.card.payment.refund.both.shared.full": "The seller recorded refunding it in full and the buyer recorded receiving it · not checked", "deal.card.payment.refund.both.buyer.full": "The seller recorded refunding it in full and you recorded receiving it · not checked", "deal.card.payment.refund.both.seller.full": "You recorded refunding it in full and the buyer recorded receiving it · not checked", "deal.card.payment.refund.sent.buyer.part": "The seller recorded refunding {amount} · you have not recorded receiving it", "deal.card.payment.refund.sent.shared.part": "The seller recorded refunding {amount} · this copy holds no record of the buyer receiving it", "deal.card.payment.refund.sent.seller.part": "You recorded refunding {amount} · this copy holds no record of the buyer receiving it", "deal.card.payment.refund.both.shared.part": "The seller recorded refunding {amount} and the buyer recorded receiving it · not checked", "deal.card.payment.refund.both.buyer.part": "The seller recorded refunding {amount} and you recorded receiving it · not checked", "deal.card.payment.refund.both.seller.part": "You recorded refunding {amount} and the buyer recorded receiving it · not checked", "deal.card.payment.refund.got.own.full": "You recorded receiving it all back · not checked", "deal.card.payment.refund.got.other.full": "The buyer recorded receiving it all back · not checked", "deal.card.payment.refund.got.own.part": "You recorded receiving {amount} back · not checked", "deal.card.payment.refund.got.other.part": "The buyer recorded receiving {amount} back · not checked", "deal.card.payment.refund.other_reference.shared": "The seller recorded refunding {sent}; the buyer recorded receiving {received} under a different transfer reference · not checked", "deal.card.payment.refund.other_reference.buyer": "The seller recorded refunding {sent}; you recorded receiving {received} under a different transfer reference · not checked", "deal.card.payment.refund.other_reference.seller": "You recorded refunding {sent}; the buyer recorded receiving {received} under a different transfer reference · not checked", "deal.card.payment.refund.sent.buyer.several": "The seller recorded refunding {amount} · you have not recorded receiving them", "deal.card.payment.refund.sent.shared.several": "The seller recorded refunding {amount} · this copy holds no record of the buyer receiving them", "deal.card.payment.refund.sent.seller.several": "You recorded refunding {amount} · this copy holds no record of the buyer receiving them", "deal.card.payment.refund.differ.shared": "The seller recorded refunding {sent}; the buyer recorded receiving {received} · not checked", "deal.card.payment.refund.differ.buyer": "The seller recorded refunding {sent}; you recorded receiving {received} · not checked", "deal.card.payment.refund.differ.seller": "You recorded refunding {sent}; the buyer recorded receiving {received} · not checked", "deal.card.payment.received": "Recorded as received", "deal.card.payment.received.cash": "Recorded as received in cash", "deal.steps.lede.one": "1 sealed step in this copy. Tap it to see the words that were sealed.", "deal.steps.notes": "{count} private notes", "deal.steps.notes.one": "1 private note", "deal.happened.one_book": "This file holds one side's records only.", "deal.happened.one_book.agreement": "This file holds one side's records, and the other side's signed agreement.", "deal.request.words": "The words you asked in are not in this file.", "deal.request.words.report": "The holder's own words are not in this file.", "deal.request.words.report.seller": "The seller's own words are not in this file.", "deal.request.words.report.buyer": "The buyer's own words are not in this file.", "deal.happened.title": "What happened", "deal.happened.book.mine": "Your book", "deal.happened.book.other": "The seller's book", "deal.happened.book.other.seller": "The buyer's book", "deal.happened.book.other.report": "The other side's book", "deal.happened.book.other.named": "{name}'s book", "deal.happened.chip.mine": "{n} records · your key {key}", "deal.happened.chip.mine.one": "1 record · your key {key}", "deal.happened.chip.other": "{n} of its {total} records are in your copy · key {key}", "deal.happened.chip.other.one": "{n} of its {total} records is in your copy · key {key}", "deal.happened.chip.other.nototal": "{n} records are in your copy · key {key}", "deal.happened.chip.other.nototal.one": "{n} record is in your copy · key {key}", "deal.who.holder.buyer": "You (buyer)", "deal.who.holder.seller": "You (seller)", "deal.who.holder": "You", "deal.who.holder.report": "The holder", "deal.who.holder.report.seller": "The seller", "deal.who.holder.report.buyer": "The buyer", "deal.who.other.named": "{name} (seller)", "deal.who.other.seller": "The buyer", "deal.who.other.buyer": "The seller", "deal.who.other.report": "The other side", "deal.who.adjudicator": "The adjudicator", "deal.who.role.buyer": "The buyer", "deal.who.role.seller": "The seller", "deal.top.all.not_due": "Nothing is due yet", "deal.top.all.not_reached": "No term has come due", "deal.top.all.no_statement": "No one has said yet whether the terms were met", "deal.top.all.agreed_so_far": "Both sides say the same so far; still open to dispute", "deal.top.all.agreed": "Both sides say the same", "deal.top.all.agreed_not_met": "Both sides say no term was met", "deal.top.all.agreed_so_far_not_met": "Both sides say no term was met; still open to dispute", "deal.top.all.agreed_so_far_not_met.nodispute": "Both sides say no term was met", "deal.top.agreed_some_not_met": "Both sides say at least one term was not met", "deal.top.agreed_some_not_met_so_far": "Both sides say at least one term was not met; still open to dispute", "deal.top.agreed_some_not_met_so_far.nodispute": "Both sides say at least one term was not met", "deal.top.all.uncontested": "One side has said, and the other has not contested it so far", "deal.top.all.agreed_so_far.nodispute": "Both sides say the same so far", "counterparty.with": "With {who}, as this page checked against what the deal sealed for them.", "counterparty.unchecked": "Part of who this deal was with could not be checked against what the deal sealed, so this page does not show it.", "accepted.words": "Their words accepting the offer, checked in this page against what was sealed: “{text}”", "accepted.unchecked": "Their words accepting the offer could not be checked against what was sealed, so this page does not show them.", "after_yes.passed": "Each act came after {who} yes: passed, recomputed in this page from the order of this log.", "after_yes.failed.unapproved": "Each act came after {who} yes: failed; {act} was taken without {who} yes.", "after_yes.failed.order": "Each act came after {who} yes: failed; {act} does not follow its approval in this log.", "after_yes.missing": "Each act came after {who} yes: missing; the approval for {act} is not in this copy.", "after_yes.withheld": "Each act came after {who} yes: not checked here; steps are withheld from this copy.", "after_yes.unplaced": "Each act came after {who} yes: not checked here. This copy's steps have no position in the deal's book, so this page can't tell which came first.", "after_yes.approvers": " How each was approved, as recorded: {list}.", "after_yes.approver.user": "{who} yes is in {their} words, recorded by {their} agent", "after_yes.approver.standing_intent": "approved under {who} standing limits, recorded by {their} agent", "after_yes.approver.agent_card": "answered on a card {who} agent showed, recorded by {their} agent", "after_yes.approver.task_authority": "allowed by the task {giver} gave {their} agent, recorded by {their} agent", "after_yes.act.named": "the {action} step", "after_yes.act.unnamed": "a step", "after_yes.who.own": "your", "after_yes.who.shared": "the holder's", "after_yes.their.own": "your", "after_yes.their.shared": "their", "after_yes.giver.own": "you", "after_yes.giver.shared": "the holder", "section.authority": "Authority, as the holder's report states it", "authority.sealed": "For each act, what it relied on, in the order the holder's sealed report lists it. This page shows it as sealed and does not check it.", "authority.uncovered": "The holder's report says this act was not covered by what it relied on.", "title.deal": " · {deal}", "seller.payment.settled.proof": "Settled on Lightning; this page checked its proof against its invoice", "seller.payment.settled.failed": "Recorded as settled on Lightning, but its proof did not match its invoice when this page checked it", "seller.payment.settled.sealed": "Recorded as settled on Lightning; its proof is sealed in this file, so this page can't check it", "seller.payment.settled.withheld": "Recorded as settled on Lightning; this copy does not show its proof", "seller.payment.settled.partial": "Recorded as settled on Lightning; this file carries a proof for only some of its payments, so this page checked none of them", "seller.payment.settled.final": "The payee's wallet reported it final on Lightning; this file carries no proof to check", "seller.payment.settled.x402": "Recorded as settled on x402; this page does not check the on-chain record", "seller.payment.settled.other": "Recorded as settled; this page can't check payments on this rail", "seller.payment.recorded": "This copy carries a payment record: the payment line at the top says how it settled and what this page checked. Evidence the seller's agent recorded is listed with its source; this page does not check what it says.", "referee.named": "The referee this side named, as its sealed report states it: {referee}. This page does not check that the other side named the same one, or that the name belongs to any particular person.", "countersign.reported.resolved": "Countersigned by {name}, a signer listed in the directory the verifier was given ({directory}): it signed this bundle's digest, which covers its records but not the countersignatures beside them{checks}. It vouches only as far as you trust that directory. The verifier reported this; this page did not check it itself.", "countersign.reported.checks": ", with its own results ({checks})", "countersign.reported.not_independent": "Not independent: the verifier reported a countersignature by a key that signs a record in this Bundle, or by one named as its producer's. A self-countersignature is not a check by anyone else.", "countersign.reported.unresolved_signer": "The verifier reported a countersignature by a key the directory it was given ({directory}) does not list ({key}): its signer is unknown. This page did not check it itself.", "countersign.reported.unverified": "The verifier reported a countersignature of a type it does not check, so this page does not show it as a countersignature.", "countersign.reported.receipt.verified": " Its log signature verifies, as the verifier reported.", "countersign.reported.receipt.absent": " It carries no log signature.", "countersign.reported.receipt.unverified": " Its log signature does not verify, as the verifier reported.", "provider.title": "Your receipt for an exchange you served", "provider.own_half": "This is this node's own record of its half of the exchange. It is not a joint record: the other party keeps its own.", "provider.no_content": "It names the model and what was received. It holds no request or response text.", "provider.closing": "This page shows that this node signed these records. It does not show that the payments arrived, that the model served was the one named, or that these are all the records the node has.", "provider.closing_unpaid": "This page shows that this node signed these records. It does not show that the model served was the one named, or that these are all the records the node has.", "provider.closing_unserved": "This page shows that this node signed these records. It does not show that the payments arrived, or that these are all the records the node has.", "provider.closing_unpaid_unserved": "This page shows that this node signed these records. It does not show that these are all the records the node has.", "provider.records_note": "The exchange and each payment are records of their own, listed below.", "provider.model": "Model served", "provider.served_at": "Served at", "provider.received": "Received", "provider.received_count": "Received ({count})", "provider.fee": "Fee for receiving", "provider.total": "Received in total", "provider.payment_record": "Payment record", "provider.payment_hash": "Payment hash", "provider.exchange_record": "Exchange record", "provider.minute_note": "Records keep the time to the minute.", "provider.not_shown": "not shown", "provider.title_asked": "Your record of an exchange you were asked to serve", "provider.model_asked": "Model asked for", "provider.recorded_at": "Recorded at", "provider.status.failed": "This node's record says the exchange failed. It was not served. Any payment this node received for it is listed below.", "provider.status.failed_reason": "This node's record says the exchange failed: {reason}. It was not served. Any payment this node received for it is listed below.", "provider.status.failed_unpaid": "This node's record says the exchange failed. It was not served. This node received no payment for it.", "provider.status.failed_reason_unpaid": "This node's record says the exchange failed: {reason}. It was not served. This node received no payment for it.", "provider.no_content_unpaid": "It names the model. It holds no request or response text.", "provider.records_note_unpaid": "The exchange is a record of its own:", "provider.status.dispatched": "This node's record says the request was sent on, but the host reported no response. It does not show that the exchange was served.", "provider.reason.payment_required": "payment required", "provider.reason.refused": "refused", "provider.reason.upstream_error": "upstream error", "provider.reason.timeout": "timed out", "provider.reason.dropped": "dropped", "provider.check.download.command": "capsulectl verify --bundle {file}", "provider.check.no_command": "Download the proof file and run capsulectl verify --bundle on it.", "provider.trust.title": "Checks", "provider.trust.legend": "✓ checked by this page · ◐ reported by this node, not checked here · ○ not checked here · ✗ failed", "provider.trust.legend.maker": "✓ checked by this page · ◐ reported by the node that made this file, not checked here · ○ not checked here · ✗ failed", "provider.trust.summary.passed": "✓ {n} passed", "provider.trust.summary.reported": "{n} reported by this node", "provider.trust.summary.reported.maker": "{n} reported by the node that made this file", "provider.trust.summary.not_checked": "{n} not checked here", "provider.trust.summary.failed": "{n} failed", "provider.trust.producer.one": "Made by this node and signed with its own key, {key}. This file does not say who runs the node.", "provider.trust.producer.one_failed": "The records in this file name the key {key}, but not every signature could be confirmed as made with it. Don't rely on what this file says.", "provider.trust.producer.one_unchecked": "The records in this file name the key {key}. This page did not check their signatures, so it can't confirm who signed them.", "provider.trust.producer.keys": "The records in this file name these keys: {keys}.", "provider.trust.producer.none": "No record in this file names the key that signed it.", "provider.trust.fold.passed": "✓ Show the checks that passed", "provider.trust.fold.passed.one": "✓ Show the checks that passed", "provider.trust.row.producer_signatures": "Each record is signed by this node's key", "provider.trust.row.producer_signatures.keys": "Each record is signed by the key it names", "provider.trust.row.checkpoint": "This node's log checkpoint is signed by the same key", "provider.trust.row.checkpoint.keys": "The log checkpoint is signed by the key it names", "provider.trust.row.per_record_membership": "Each record is in this node's log, at the place it claims", "provider.trust.row.per_record_membership.maker": "Each record is in the log of the node that made this file, at the place it claims", "provider.trust.row.graph_closure.no_walk": "Not checked here: this file asks that no links between its records be followed.", "provider.trust.row.graph_closure.question": "Whether anything the records point to is missing from this file", "provider.trust.row.graph_closure.bounded": "Nothing the records point to is missing from this file, as far as it asks for links to be followed", "provider.trust.row.graph_closure.declared.bounded": "Nothing the records point to is missing from this file, as far as it asks for links to be followed, apart from the records it says it left out", "provider.trust.row.interval_coverage": "Whether anything was left out", "provider.trust.row.interval_coverage.note": "Not checked here: this node chose which records to put in this file.", "provider.trust.row.interval_coverage.note.maker": "Not checked here: the node that made this file chose which records to put in it.", "provider.trust.row.interval_coverage.not_run": "Not checked here.", "provider.trust.row.not_run": "Not checked here: this page's own check gave no answer for it.", "provider.trust.row.no_key": "Not checked here: no record in this file names the key that signed it.", "provider.trust.row.interval_coverage.passed": "Nothing was left out of the part of this node's log the file covers", "provider.trust.row.interval_coverage.passed.maker": "Nothing was left out of the part of the log of the node that made this file that the file covers", "provider.trust.row.interval_coverage.failed": "Records were left out of the part of this node's log the file covers", "provider.trust.row.interval_coverage.failed.maker": "Records were left out of the part of the log of the node that made this file that the file covers", "provider.trust.row.payments": "The payments were received and settled", "provider.trust.row.payments.note": "Reported by this node, not checked here: this page checks no Lightning payment proof.", "provider.trust.row.payments.note.maker": "Reported by the node that made this file, not checked here: this page checks no Lightning payment proof.", "provider.trust.row.exchange.confirmed": "The model was served as recorded", "provider.trust.row.exchange.failed": "The exchange failed as recorded", "provider.trust.row.exchange.dispatched": "The request was passed on to be served, and no response was recorded", "provider.trust.row.exchange.note": "Reported by this node, not checked here.", "provider.trust.row.exchange.note.maker": "Reported by the node that made this file, not checked here.", "provider.trust.row.witnesses": "Witness time-stamp", "provider.trust.row.witnesses.unreadable": "This file carries a witness entry this page cannot read.", "provider.trust.row.witnesses.named": "This file carries a time-stamp from {witness}, but this page did not check it.", "provider.trust.row.witnesses.passed": "Time-stamped by {witness}, checked by this page.", "provider.trust.row.witnesses.failed": "The time-stamp from {witness} did not verify.", "provider.trust.row.witnesses.failed_unnamed": "A witness time-stamp in this file did not verify.", "provider.trust.fact.no_witness": "This file carries no witness time-stamp", "provider.trust.fact.no_countersignature": "No countersignature", "provider.trust.row.countersigned": "Countersignature", "provider.trust.row.countersigned.carried": "This file carries a countersignature this page could not check.", "provider.trust.row.countersigned.failed": "A countersignature in this file did not verify.", "provider.trust.row.countersigned.resolved": "This file carries a countersignature this page checked. The key that made it is not tied to any record key in this file.", "provider.trust.row.countersigned.unresolved_signer": "This file carries a countersignature this page checked, from a key it cannot name and cannot tie to any record key in this file.", "provider.trust.row.countersigned.not_independent": "This file carries a countersignature this page checked, but it is not independent: signed by a key that signs a record in this Bundle, or by one named as its producer's.", "provider.trust.row.countersigned.not_independent.maker": "This file carries a countersignature this page checked, but it is not independent: signed by a key that signs a record in this Bundle, or by one named as its producer's.", "deal.stamp.time_stamped.filled_checked": "{witness} · {at}, checked by your verifier", "deal.proof.witness.filled_checked": "Witness time-stamp: {witness} at {at}, on your own book", "deal.stamp.time_stamped.filled_checked_not_listed": "{witness} · {at}, checked by your verifier. Its directory entry does not list it as independent of the parties.", "deal.proof.witness.filled_checked_not_listed": "Witness time-stamp: {witness} at {at}, on your own book. Its directory entry does not list it as independent of the parties.", "deal.proof.witness.filled_checked_host": "Witness time-stamp: {witness} at {at}. The witness registered the host's log (via {via}), not your own book directly.", "deal.proof.witness.filled_checked_host_only": "Witness time-stamp: {witness} at {at}. The witness registered the host's log, not your own book directly.", "deal.proof.witness.filled_checked_host_not_listed": "Witness time-stamp: {witness} at {at}. The witness registered the host's log (via {via}), not your own book directly. Its directory entry does not list it as independent of the parties.", "deal.proof.witness.filled_checked_host_not_listed_only": "Witness time-stamp: {witness} at {at}. The witness registered the host's log, not your own book directly. Its directory entry does not list it as independent of the parties.", "deal.proof.witness.open_checked": "Witness time-stamp: witness check made, no receipt shown: {reason}", "deal.proof.witness.open_checked_no_reason": "Witness time-stamp: witness check made, no receipt shown", "deal.proof.witness.open_checked_named": "Witness time-stamp from {witness}: witness check made, no receipt shown: {reason}", "deal.proof.witness.open_checked_named_no_reason": "Witness time-stamp from {witness}: witness check made, no receipt shown", "deal.proof.witness.open_checked_not_listed_tail": ". Its directory entry does not list it as independent of the parties.", "deal.proof.witness.open_checked_named_not_listed": "Witness time-stamp from {witness}: witness check made, no receipt shown: {reason}. Its directory entry does not list it as independent of the parties.", "deal.proof.witness.open_checked_named_not_listed_no_reason": "Witness time-stamp from {witness}: witness check made, no receipt shown. Its directory entry does not list it as independent of the parties.", "deal.proof.witness.fork": "Fork check, as your verifier reported it: {fork}", "deal.proof.witness.bounds": "This receipt covers only {bounds}; later entries are not covered.", "deal.stamp.time_stamped.open_named": "Not time-stamped yet by {witness}", "deal.stamp.time_stamped.failed_named": "{witness}: didn't verify", "deal.proof.witness.open_named": "Witness time-stamp from {witness}: not checked here: this copy carries no witness time-stamp", "deal.proof.witness.failed_named": "Witness time-stamp from {witness}: didn't verify", "deal.stamp.time_stamped.open_named_not_listed": "Not time-stamped yet by {witness}. Its directory entry does not list it as independent of the parties.", "deal.stamp.time_stamped.failed_named_not_listed": "{witness}: didn't verify. Its directory entry does not list it as independent of the parties.", "deal.proof.witness.open_named_not_listed": "Witness time-stamp from {witness}: not checked here: this copy carries no witness time-stamp. Its directory entry does not list it as independent of the parties.", "deal.proof.witness.failed_named_not_listed": "Witness time-stamp from {witness}: didn't verify. Its directory entry does not list it as independent of the parties.", "deal.proof.counterparty_half": "The seller's signed agreement", "deal.proof.counterparty_half.seller": "The buyer's signed agreement", "deal.proof.counterparty_half.report": "The other side's signed agreement", "deal.row.producer_signatures": "Each record is signed by a key the deal names", "deal.row.checkpoint": "Nothing was changed after sealing", "deal.row.counterparty_half": "The seller's half matches yours", "deal.row.counterparty_half.seller": "The buyer's half matches yours", "deal.row.counterparty_half.checkpoint_not_checked": "Not checked here: this page couldn't check the signature on the checkpoint in their half.", "deal.row.counterparty_half.report": "The other side's half matches the holder's", "deal.row.counterparty_half.report.seller": "The other side's half matches the seller's", "deal.row.counterparty_half.report.buyer": "The other side's half matches the buyer's", "deal.row.counterparty_half.named": "{name}'s half matches yours", "deal.row.counterparty_half.held": "If this check passes, both sides signed the agreement. It says nothing about the outcome.", "deal.row.counterparty_half.adjudicator.buyer": "The seller's half matches the buyer's", "deal.row.counterparty_half.adjudicator.seller": "The buyer's half matches the seller's", "deal.row.counterparty_half.open": "Whether the two halves match", "deal.row.counterparty_half.not_compared": "Not checked here: this page has no comparison of the two halves.", "deal.row.open.not_checked": "Not checked here: no check gave this page an answer.", "deal.row.open.failed": "Failed: this check did not pass.", "deal.row.open.no_verifier": "Not checked here: this page has no verifier's answer for this test.", "deal.row.producer_signatures.open": "Whether each record is signed by a key the deal names", "deal.row.checkpoint.open": "Whether anything was changed after sealing", "deal.row.interval_coverage.open": "Whether a step is missing from first to last", "deal.row.graph_closure.open": "Whether the records it points to are here", "deal.row.per_record_membership.open": "Whether every step is in this deal's log", "deal.else.half.checked": "This copy carries the seller's signed agreement. It covers their agreement only, not anything after it.", "deal.else.half.checked.seller": "This copy carries the buyer's signed agreement. It covers their agreement only, not anything after it.", "deal.else.half.checked.report": "This copy carries the other side's signed agreement. It covers their agreement only, not anything after it.", "deal.proof.lede.altered": "No. This page compared the contents in this copy with what each step sealed, and the contents for step {n} do not match.", "deal.proof.lede.altered.several": "No. This page compared the contents in this copy with what each step sealed, and the contents for steps {n} do not match.", "deal.proof.lede.answers.failed": "No. The verifier failed a test when this page was made. The page shows its answers; it did not re-check by itself.", "deal.proof.lede.witness.here.failed": "{passed} passed, {reported} reported, not checked here, {unchecked} not checked, {failed} failed.", "deal.proof.lede.witness.here.part.failed": "{passed} passed, {part} checked in part, {reported} reported, not checked here, {unchecked} not checked, {failed} failed.", "deal.proof.lede.witness.failed": "{passed} passed, {reported} reported, not checked here, {unchecked} not checked, {failed} failed. The verifier ran these when this page was made; the page did not re-check them.", "deal.hero.quantity": "Quantity: {quantity}", "deal.hero.price": "Price: {price}", "deal.hero.price_each": "Price each: {price}", "deal.surface.tag.audit": "Audit copy", "deal.footer.audit": "This is an audit copy of the holder's records, made for an outside reader.", "deal.footer.audit.report.seller": "This is an audit copy of the seller's records, made for an outside reader.", "deal.footer.audit.report.buyer": "This is an audit copy of the buyer's records, made for an outside reader.", "deal.local.audit": "Holder's time only: this copy leaves out witness times, so here when it happened is the holder's own word.", "deal.local.audit.report.seller": "The seller's time only: this copy leaves out witness times, so here when it happened is the seller's own word.", "deal.local.audit.report.buyer": "The buyer's time only: this copy leaves out witness times, so here when it happened is the buyer's own word.", "deal.audit.notice": "Copy made for an outside reader: personal details removed", "deal.audit.parties": "The two parties, by role and key", "deal.audit.party": "{role} · {key}", "deal.party.buyer": "Buyer", "deal.party.seller": "Seller", "deal.audit.left_out": "What this copy leaves out: any witness times, the other side's half, and every personal detail the holder keeps.", "deal.audit.left_out.report.seller": "What this copy leaves out: any witness times, the other side's half, and every personal detail the seller keeps.", "deal.audit.left_out.report.buyer": "What this copy leaves out: any witness times, the other side's half, and every personal detail the buyer keeps.", "deal.audit.left_out.offer": "The item and quantity were left out because the signed offer carries a way to contact whoever made it.", "deal.audit.limit": "The parties' keys stay in the signed records, so a reader can link the same party across copies.", "deal.section.parties": "The parties' full keys", "deal.stamp.time_stamped.audit": "Left out of this copy", "deal.proof.witness.audit": "Witness time-stamp: left out of this copy", "deal.rung.unwitnessed.audit": "This copy leaves out witness evidence: it names no witness and gives no witnessed time.", "deal.proof.lede.answers.some": "These are the only answers the verifier gave this page; a test marked ○ was not among them. Download the proof file and check it yourself.", "record.rung.3.check": "capsulectl verify --profile NAME --capsule capsule.json", "record.rung.5.check": "capsulectl cll verify --profile NAME --proof PROOF.json", "record.rung.10.check": "capsulectl verify --bundle FILE", "record.rung.11.check": "capsulectl countersign verify --profile NAME --directory URL_OR_FILE FILE", "record.rung.10.sub": "a sealed Result (a receipt has none)", "record.rung.10.proves.own": "A receipt carries no sealed Result: a ruling on a term is one of the deal's own records, in the steps above.", "receipt_page.payment.rung10.own": "A receipt carries no sealed Result: a ruling on a term is one of this payment's own records, in the steps above.", "record.rung.10.proves.shared": "A receipt carries no sealed Result: a ruling on a term is one of the deal's own records, in the steps above.", "receipt_page.payment.rung10.shared": "A receipt carries no sealed Result: a ruling on a term is one of this payment's own records, in the steps above.", "record.rung.11.sub": "a countersigner's signature over this file", "record.rung.11.proves.own": "A countersigner signed this file's records; the COUNTERSIGNED stamp names it, and says so when the directory does not list it as independent of the parties. Not: that it checked any term.", "record.rung.11.proves.shared": "A countersigner signed this file's records; the COUNTERSIGNED stamp names it, and says so when the directory does not list it as independent of the parties. Not: that it checked any term.", "receipt_page.check.reported": "{check}: {status}, as the verifier reported it. This page did not run this check.", "receipt_page.ladder.outer_only": "These checks cover this file's own records only, not the records inside the copies it carries, which are listed under Every sealed record.", "receipt_page.check.reported.withheld": "{check}: not checked here: the verifier did not run this test on this copy.", "receipt_page.check.reported.also.withheld": "{check}: the verifier did not run this test on this copy. This page ran this check itself, in the list above.", "receipt_page.check.reported.also": "{check}: {status}, as the verifier reported it. This page also ran this check itself, in the list above.", "receipt_page.check.witnesses": "Witness time-stamp", "receipt_page.ladder.lede": "One ladder for every record in this file: each rung's status, and how many of the {n} records have it.", "receipt_page.ladder.count": "{k} of {n} records", "receipt_page.ladder.count.one": "{k} of {n} record", "receipt_page.ladder.records": "records {ids}", "receipt_page.ladder.inclusion": "each record's place in the log", "receipt_page.content.not_carried": "Where a line says \"withheld\", this file carries the digest of the content, not the content itself. It does not say why.", "receipt_page.content.get_it": "To get a page that shows it, ask whoever holds the records. With the original in a sqlite store, `capsulectl disclose --profile PROFILE --root {id} --closure-depth 0 --html FILE` writes one with everything this record holds, and records that disclosure in the log. Read the page before you send it.", "receipt_page.content.times_withheld": "The content as recorded matches the digest the record commits to. It is shown here with its record times left out, so what is shown is not exactly what the digest covers.", "receipt_page.times.withheld": "Record times are shown only on the holder's own copy. This copy was made for someone else, so the record views here leave them out.", "deal.proof.cited": "Each check, and whether the verifier or this page ran it, is listed under “How this page was checked”.", "deal.surface.tag.shared.buyer": "Copy made for the buyer", "deal.surface.tag.shared.seller": "Copy made for the seller", "deal.surface.tag.shared.other": "Copy made for the other side", "deal.asof.own": "Your copy as of {at}", "deal.asof.shared": "This copy as of {at}", "deal.asof.newer": "A newer copy may show more.", "deal.party.line.keep.buyer": "Seller: not named in this copy", "deal.party.line.keep.buyer.key": "Seller: not named in this copy, only by their key, {key}", "deal.party.line.keep.buyer.key.more": "To learn who holds this key, ask where you made the deal. A History card signed with this key shows how their past deals went, not who they are.", "deal.party.line.keep.seller": "Buyer: not named in this copy", "deal.party.line.keep.other": "The other side: not named in this copy", "deal.party.line.shared": "Names are left out of this copy.", "deal.party.line.shared.holder_buyer": "This copy was made from the buyer's records.", "deal.party.line.shared.holder_seller": "This copy was made from the seller's records.", "deal.party.card.note": "Name and site as this copy gives them. Nothing on this page proves who runs the site.", "deal.tile.item": "Item", "deal.tile.paid": "Payment", "deal.tile.received": "Received", "deal.tile.amount": "Amount", "deal.tile.disputed": "Disputed", "deal.tile.due": "Due", "deal.seller_owes.buyer": "By this deal the seller pays you {amount}.", "deal.seller_owes.buyer.cashback": "By this deal the seller pays you {amount} (cashback).", "deal.seller_owes.seller": "By this deal you pay the buyer {amount}.", "deal.seller_owes.seller.cashback": "By this deal you pay the buyer {amount} (cashback).", "deal.seller_owes.shared": "By this deal the seller pays the buyer {amount}.", "deal.seller_owes.shared.cashback": "By this deal the seller pays the buyer {amount} (cashback).", "deal.seller_owes.recorded.buyer": "The buyer recorded receiving {amount} from the seller.", "deal.seller_owes.recorded.buyer.own": "You recorded receiving {amount} from the seller.", "deal.seller_owes.recorded.seller": "The seller recorded paying {amount} to the buyer.", "deal.seller_owes.recorded.seller.own": "You recorded paying {amount} to the buyer.", "deal.seller_owes.nothing": "Nothing is recorded as paid yet.", "deal.tile.balance": "{amount} not recorded as paid", "deal.tile.due.paid_as_agreed": "Payment due", "deal.tile.due.charged_as_agreed": "Payment due", "deal.tile.due.delivered": "Delivery due", "deal.tile.outcome": "Outcome", "deal.tile.outcome.met": "Met", "deal.tile.ruled": "Ruled", "deal.tile.ruled.provisional": "Provisionally ruled", "deal.tile.ruled.value.met": "Met", "deal.tile.ruled.value.not_met": "Not met", "deal.badge.signed": "Signatures of both sides", "deal.badge.signed.note": "Both sides signed the agreement, not its outcome.", "deal.badge.witnessed": "Witness time-stamp", "deal.badge.countersigned": "Countersignature", "deal.badge.countersigned.by": "Countersigned by {name}", "deal.badge.countersigned.by_not_listed": "Countersigned by {name} · not listed as independent", "deal.badge.countersigned.by_not_checked": "Countersigned by {name} · independence not checked", "deal.badge.state.passed.page": "Checked here: it verifies.", "deal.badge.state.passed.page.both": "Checked here: both verify.", "deal.badge.state.passed.verifier": "Your verifier checked: it verifies.", "deal.badge.state.passed.verifier.report": "The buyer's verifier checked: it verifies.", "deal.badge.state.passed.verifier.seller.report": "The seller's verifier checked: it verifies.", "deal.badge.state.passed.verifier.both": "Your verifier checked: both verify.", "deal.badge.state.passed.verifier.both.report": "The buyer's verifier checked: both verify.", "deal.badge.state.passed.verifier.both.seller.report": "The seller's verifier checked: both verify.", "deal.badge.state.reported": "Reported, not checked here.", "deal.badge.state.not_checked": "Not checked here.", "deal.badge.state.failed.page": "Checked here: it does not verify.", "deal.badge.state.failed.page.both": "Checked here: at least one does not verify.", "deal.badge.state.failed.verifier": "Your verifier reported: it does not verify.", "deal.badge.state.failed.verifier.report": "The buyer's verifier reported: it does not verify.", "deal.badge.state.failed.verifier.seller.report": "The seller's verifier reported: it does not verify.", "deal.badge.state.failed.verifier.both": "Your verifier reported: at least one does not verify.", "deal.badge.state.failed.verifier.both.report": "The buyer's verifier reported: at least one does not verify.", "deal.badge.state.failed.verifier.both.seller.report": "The seller's verifier reported: at least one does not verify.", "deal.badge.state.partial": "Checked here: it covers only some of the records.", "deal.badge.state.failed.page.match": "Checked here: the two sides do not match.", "deal.badge.state.failed.page.check": "Checked here: the check did not pass.", "deal.badge.state.failed.verifier.match": "Your verifier reported: the two sides do not match.", "deal.badge.state.failed.verifier.check": "Your verifier reported: the check did not pass.", "deal.badge.state.failed.verifier.match.report": "The buyer's verifier reported: the two sides do not match.", "deal.badge.state.failed.verifier.match.seller.report": "The seller's verifier reported: the two sides do not match.", "deal.badge.state.failed.verifier.check.report": "The buyer's verifier reported: the check did not pass.", "deal.badge.state.failed.verifier.check.seller.report": "The seller's verifier reported: the check did not pass.", "deal.badge.state.failed.verifier.match.unknown": "The holder's verifier reported: the two sides do not match.", "deal.badge.state.failed.verifier.check.unknown": "The holder's verifier reported: the check did not pass.", "deal.badge.state.failed.verifier.both.unknown": "The holder's verifier reported: at least one does not verify.", "deal.badge.state.failed.verifier.unknown": "The holder's verifier reported: it does not verify.", "deal.badge.state.passed.verifier.unknown": "The holder's verifier checked: it verifies.", "deal.badge.state.passed.verifier.both.unknown": "The holder's verifier checked: both verify.", "deal.happened.fork": "The other side signed two different records for one place: its book has two versions from record {at}.", "deal.happened.fork.report": "The seller signed two different records for one place: the seller's book has two versions from record {at}.", "deal.happened.fork.seller.report": "The buyer signed two different records for one place: the buyer's book has two versions from record {at}.", "deal.step.return.no_receipt": "This file does not carry the seller's record of the return.", "deal.badge.tip": "What this check means", "deal.badge.tip.fact": "What this means", "deal.trust.title": "Checks", "deal.trust.legend": "✓ checked by this page or your verifier · ◐ reported by someone else · ○ not checked here · ✗ failed", "deal.trust.legend.part": "✓ checked by this page or your verifier · ◐ reported by someone else · ◑ checked here in part · ○ not checked here · ✗ failed", "deal.trust.state.passed": "✓ passed", "deal.trust.state.passed.page": "✓ checked by this page", "deal.trust.state.passed.verifier": "✓ checked by your verifier", "deal.trust.state.reported": "◐ reported, not checked here", "deal.trust.state.not_checked": "○ not checked here", "deal.trust.state.failed": "✗ failed", "deal.trust.pill.passed": "✓ Checks that passed", "deal.trust.pill.passed.one": "✓ Checks that passed", "deal.trust.pill.reported": "◐ {n} reported, not checked here", "deal.trust.pill.not_checked": "○ {n} not checked here", "deal.trust.pill.failed": "✗ {n} failed", "deal.callout.challenged": "Challenged.", "deal.callout.challenged.on": "Challenged on {at}.", "deal.callout.challenged.late": "Challenged on {at}, after the adjudicator's deadline of {deadline}.", "deal.callout.challenged.sub": "The ruling stands unless the adjudicator rules again.", "deal.action.sub.failed": "It did not verify. Keep it to show what you were sent.", "deal.action.sub.buyer": "For your bank, support or a challenge.", "deal.action.sub.seller": "For your records, support or a challenge.", "deal.action.sub.counterparty": "For your records or a challenge.", "deal.action.sub.adjudicator": "For the case record.", "deal.action.sub.audit": "For an outside review.", "deal.action.sub.buyer.nodispute": "For your bank or support.", "deal.action.sub.seller.nodispute": "For your records.", "deal.action.sub.counterparty.nodispute": "For your records.", "deal.closing.keep": "These records are unchanged since sealed and each is signed by a key the deal names. It does not cover whether the other side signed its own copy, whether what they say is true, whether the goods arrived, or who owns each key.", "deal.closing.keep.half": "These records are unchanged since sealed and each is signed by a key the deal names. It does not cover whether the other side signed its other records, whether what they say is true, whether the goods arrived, or who owns each key.", "deal.closing.keep.unsigned": "These records are unchanged since sealed and each is signed by a key the deal names. It does not cover whether what they say is true, whether the goods arrived, or who owns each key.", "deal.closing.counterparty": "These records are unchanged since sealed and each is signed by a key the deal names. It does not cover whether the other side signed its own copy, whether what they say is true, whether the goods arrived, or who owns each key. This copy leaves out names, payees and contact.", "deal.closing.counterparty.half": "These records are unchanged since sealed and each is signed by a key the deal names. It does not cover whether the other side signed its other records, whether what they say is true, whether the goods arrived, or who owns each key. This copy leaves out names, payees and contact.", "deal.closing.counterparty.unsigned": "These records are unchanged since sealed and each is signed by a key the deal names. It does not cover whether what they say is true, whether the goods arrived, or who owns each key. This copy leaves out names, payees and contact.", "deal.closing.adjudicator": "Both books' records are unchanged since sealed and each is signed by a key the deal names. It does not cover whether what they say is true, when each record was made, or who owns each key. This copy leaves out names, payees, contact and record times.", "deal.closing.adjudicator.one_book": "This side's records are unchanged since sealed and each is signed by a key the deal names. It does not cover whether what they say is true, when each record was made, or who owns each key. This copy leaves out names, payees, contact and record times.", "deal.mark.passed": "✓", "deal.mark.reported": "◐", "deal.mark.part": "◑", "deal.mark.not_checked": "○", "deal.mark.failed": "✗", "deal.surface.tag.adjudicator": "Copy made for an adjudicator", "deal.closing.failed": "A check failed, so these records may have been changed since they were sealed. Don't rely on them until it is resolved.", "deal.surface.save": "Save proof", "deal.surface.save.failed": "Save this file", "rung.book_witnessed.deal_v1": "Time-stamped by {witness} at {at}: checked by your verifier on your own book. The witness's receipt is in your book, not in this file, so someone you send this file to can't check it from the file.", "rung.book_witnessed_not_listed.deal_v1": "Time-stamped by {witness} at {at}: checked by your verifier on your own book. The directory entry for {witness} does not list it as independent of the parties. The witness's receipt is in your book, not in this file, so someone you send this file to can't check it from the file.", "rung.book_witness_failed.deal_v1": "Your verifier could not confirm the time-stamp on your own book.", "rung.book_witness_failed_named.deal_v1": "Your verifier could not confirm {witness}'s time-stamp on your own book.", "rung.book_witness_failed_named_not_listed.deal_v1": "Your verifier could not confirm {witness}'s time-stamp on your own book. The directory entry for {witness} does not list it as independent of the parties.", "rung.book_witness_withheld.deal_v1": "Witness check made, no receipt shown.", "rung.book_witness_withheld.deal_v1.reason": "Witness check made, no receipt shown: {reason}", "rung.book_witness_banner_host": "A witness registered the host's log, not your own book directly.", "rung.book_witness_banner_host_detail": "Witnessed below is the host log's time-stamp, as your verifier checked it; what it covers is stated there.", "rung.book_witness_banner_withheld.deal_v1": "The witness check was made; this page has no witness receipt to show for it.", "rung.book_witness_banner_withheld.deal_v1.reason": "The witness check was made; this page has no witness receipt to show for it. Reason: {reason}", "rung.book_witnessed.deal_v1.host": "Time-stamped by {witness} at {at}. The witness registered the host's log (via {via}), not your own book directly. The witness's receipt is in your book, not in this file, so someone you send this file to can't check it from the file.", "rung.book_witnessed.deal_v1.host_only": "Time-stamped by {witness} at {at}. The witness registered the host's log, not your own book directly. The witness's receipt is in your book, not in this file, so someone you send this file to can't check it from the file.", "rung.book_witnessed_not_listed.deal_v1.host": "Time-stamped by {witness} at {at}. The witness registered the host's log (via {via}), not your own book directly. The directory entry for {witness} does not list it as independent of the parties. The witness's receipt is in your book, not in this file, so someone you send this file to can't check it from the file.", "rung.book_witnessed_not_listed.deal_v1.host_only": "Time-stamped by {witness} at {at}. The witness registered the host's log, not your own book directly. The directory entry for {witness} does not list it as independent of the parties. The witness's receipt is in your book, not in this file, so someone you send this file to can't check it from the file.", "rung.book_witness.fork": "Fork check, as your verifier reported it: {fork}.", "rung.book_witness.bounds": "This receipt covers only {bounds}; later entries are not covered.", "deal.proof.witness.checked": "Public time-stamp · checked by your verifier at {at}, not by this page", "deal.proof.witness.checked.not_listed": "Public time-stamp · checked by your verifier at {at}, not by this page. Its directory entry does not list it as independent of the parties.", "deal.proof.witness.checked.host": "Public time-stamp on your host's log · checked by your verifier at {at}, not by this page", "deal.proof.witness.checked.host.not_listed": "Public time-stamp on your host's log · checked by your verifier at {at}, not by this page. Its directory entry does not list it as independent of the parties.", "deal.closing.reported.own": "Your verifier checked that these records are unchanged since sealed and that each is signed by a key the deal names. It does not cover whether the other side signed its own copy, whether what they say is true, whether the goods arrived, or who owns each key.", "deal.closing.reported.own.half": "Your verifier checked that these records are unchanged since sealed and that each is signed by a key the deal names. It does not cover whether the other side signed its other records, whether what they say is true, whether the goods arrived, or who owns each key.", "deal.closing.reported.own.unsigned": "Your verifier checked that these records are unchanged since sealed and that each is signed by a key the deal names. It does not cover whether what they say is true, whether the goods arrived, or who owns each key.", "deal.closing.reported.keep": "The verifier reported these records unchanged since sealed and each signed by a key the deal names. It does not cover whether the other side signed its own copy, whether what they say is true, whether the goods arrived, or who owns each key.", "deal.closing.reported.keep.half": "The verifier reported these records unchanged since sealed and each signed by a key the deal names. It does not cover whether the other side signed its other records, whether what they say is true, whether the goods arrived, or who owns each key.", "deal.closing.reported.keep.unsigned": "The verifier reported these records unchanged since sealed and each signed by a key the deal names. It does not cover whether what they say is true, whether the goods arrived, or who owns each key.", "deal.closing.reported.counterparty": "The verifier reported these records unchanged since sealed and each signed by a key the deal names. It does not cover whether the other side signed its own copy, whether what they say is true, whether the goods arrived, or who owns each key. This copy leaves out names, payees and contact.", "deal.closing.reported.counterparty.half": "The verifier reported these records unchanged since sealed and each signed by a key the deal names. It does not cover whether the other side signed its other records, whether what they say is true, whether the goods arrived, or who owns each key. This copy leaves out names, payees and contact.", "deal.closing.reported.counterparty.unsigned": "The verifier reported these records unchanged since sealed and each signed by a key the deal names. It does not cover whether what they say is true, whether the goods arrived, or who owns each key. This copy leaves out names, payees and contact.", "deal.closing.reported.adjudicator": "The verifier reported both books' records unchanged since sealed and each signed by a key the deal names. It does not cover whether what they say is true, when each record was made, or who owns each key. This copy leaves out names, payees, contact and record times.", "deal.closing.reported.adjudicator.one_book": "The verifier reported this side's records unchanged since sealed and each signed by a key the deal names. It does not cover whether what they say is true, when each record was made, or who owns each key. This copy leaves out names, payees, contact and record times.", "deal.closing.partial": "Only some of the checks on this page ran, so it does not show that all of these records are unchanged and signed. Download the proof file and run capsulectl deal verify --bundle on it.", "deal.closing.failed.witness": "The signatures and the order of these records passed. The witness time-stamp failed its check, so no outside party confirms when they were sealed.", "deal.closing.failed.witness.reported": "The verifier reported that the signatures and the order of these records passed. The witness time-stamp failed its check, so no outside party confirms when they were sealed.", "deal.closing.unchecked": "Nothing on this page was checked, so it does not show that these records are unchanged. Download the proof file and run capsulectl deal verify --bundle on it.", "deal.replaced.newer": "This page does not show the newer terms.", "deal.replaced.unknown": "This copy does not show whether this agreement was later replaced.", "deal.top.withheld": "Outcomes are not shown in this copy.", "deal.top.withheld.ruled": "This copy shows the ruling, but not the outcome of each term.", "deal.check.checkpoint.partial": "The log's summary covers steps 1 to {k} of {n}", "deal.step.statement.adjudicator.buyer": "The buyer's agent recorded: {said}", "deal.step.statement.adjudicator.seller": "The seller's agent recorded: {said}", "deal.step.names.ruling.adjudicator.buyer": "The buyer recorded that the ruling on {term} reached them", "deal.step.names.ruling.adjudicator.seller": "The seller recorded that the ruling on {term} reached them", "deal.step.names.ruling.unread.adjudicator.buyer": "The buyer recorded that a ruling reached them; this copy does not carry it", "deal.step.names.ruling.unread.adjudicator.seller": "The seller recorded that a ruling reached them; this copy does not carry it", "deal.step.names.cancellation.adjudicator.buyer": "The buyer recorded that the deal's cancellation reached them", "deal.step.names.cancellation.adjudicator.seller": "The seller recorded that the deal's cancellation reached them", "deal.step.dispute.dispute.adjudicator.buyer": "The buyer disputed {term}", "deal.step.dispute.dispute.adjudicator.seller": "The seller disputed {term}", "deal.step.dispute.withdrawal.adjudicator.buyer": "The buyer withdrew the dispute on {term}", "deal.step.dispute.withdrawal.adjudicator.seller": "The seller withdrew the dispute on {term}", "deal.step.dispute.challenge.adjudicator.buyer": "The buyer challenged a ruling", "deal.step.dispute.challenge.adjudicator.seller": "The seller challenged a ruling", "deal.book.holder.adjudicator.buyer": "the buyer's book", "deal.book.holder.adjudicator.seller": "the seller's book", "deal.book.other.adjudicator.buyer": "the buyer's book", "deal.book.other.adjudicator.seller": "the seller's book", "deal.tile.test_money": "test money", "deal.row.agent_only": "Signed by your agent only", "deal.row.agent_only.other": "Signed by the buyer's agent only", "deal.row.agent_only.other.seller": "Signed by the seller's agent only", "deal.row.agent_only.open": "Whether your agent's signature holds", "deal.row.agent_only.open.other": "Whether the buyer's agent's signature holds", "deal.row.agent_only.open.other.seller": "Whether the seller's agent's signature holds", "deal.row.agent_only.note": "The shop did not sign this record.", "deal.row.agent_only.note.seller": "The buyer did not sign this record.", "deal.tile.test_payment": "Payment recorded. Test payment. No real money moved.", "deal.disclosure.adjudicator": "The adjudicator isn't independent: the operator that runs it also runs a side of this deal.", "deal.about.title": "About the adjudicator and the money", "deal.about.title.money": "About the money", "deal.about.operator": "Run by the operator", "deal.about.rail": "simulated payment rail", "deal.about.operator.more": "The adjudicator is run by an operator that also runs a side of this deal, so it isn't independent of the parties. That is the verifier's finding, not this page's check.", "deal.about.rail.more": "The payment record names the simulated rail. No real money moved.", "deal.row.graph_closure": "Records it points to are here", "deal.row.checkpoint.detail.keep": "All {n} of your records match their seals", "deal.row.checkpoint.detail.keep.one": "Your one record matches its seal", "deal.row.checkpoint.detail": "All {n} records in this copy match their seals", "deal.row.checkpoint.detail.one": "The one record in this copy matches its seal", "deal.row.checkpoint.more": "Each record's fingerprint was recomputed from its contents and matched.", "deal.row.checkpoint.doesnt": "Doesn't prove: that what a record says is true.", "deal.row.checkpoint.cmd": "agent-action-capsule verify capsule.json", "deal.row.detail.reported": "The verifier reported:", "deal.row.producer_signatures.detail": "Covers every record in this copy", "deal.row.producer_signatures.more": "Each record carries an Ed25519 signature over its fingerprint.", "deal.row.producer_signatures.doesnt": "Doesn't prove: who owns a key. That needs a key-owner check (see \"Who owns each key\").", "deal.row.producer_signatures.cmd": "capsulectl verify --profile NAME --capsule capsule.json", "deal.row.interval_coverage.detail": "{n} records, none missing between the first and the last", "deal.row.interval_coverage.detail.one": "1 record, so there is no gap to check", "deal.row.interval_coverage.more": "The copy is complete from the first record to the last of the stretch it covers.", "deal.row.graph_closure.detail": "Every reference is in this copy or listed as missing", "deal.row.graph_closure.more": "Each record a sealed record points to is in this copy, or the copy lists it as missing.", "deal.row.per_record_membership.detail": "Each record has its place in the book", "deal.row.per_record_membership.more": "Each record has a proof of its place in the book.", "deal.row.per_record_membership.doesnt": "Doesn't prove: that the book wasn't rewritten before this copy (see “History”).", "deal.row.per_record_membership.cmd": "capsulectl cll verify --profile NAME --proof PROOF.json", "deal.row.counterparty_half.more": "Each half is checked against the other: same offer, same terms, each naming the other's key. See “What happened”.", "deal.row.countersigned.cmd": "capsulectl countersign verify --profile NAME --directory URL_OR_FILE {file}", "deal.row.words_sealed": "The words you see are the words sealed", "deal.row.words_sealed.detail": "Every quoted line above matches its record", "deal.row.words_sealed.more": "Each “Sealed words” box is checked against the fingerprint the record committed to. Anything left out of a copy shows as “not in this copy”.", "deal.row.words_sealed.doesnt": "Doesn't prove: that nothing else was said elsewhere.", "deal.row.words_sealed.none": "No sealed words are shown in this copy", "deal.row.words_sealed.open": "Whether the words shown are the words sealed", "deal.row.history": "History", "deal.row.history.note": "Not checked here: this copy carries no earlier copy to compare with", "deal.row.key_owner": "Who owns each key", "deal.row.key_owner.note": "Not checked here: the page shows which key signed, not the person or company behind it", "deal.challenge.title": "Challenge the ruling", "deal.challenge.until": "Until {when}", "deal.tile.challenge": "Either side can challenge until", "deal.tile.challenge.ended": "Either side could challenge until", "deal.challenge.deadline": "The adjudicator sets the deadline; this copy doesn't show it.", "deal.challenge.window": "Provisional. It can be challenged within 7 days of the ruling.", "deal.challenge.no_end": "No end date is set yet.", "deal.challenge.sub": "Either side may challenge. A challenge is recorded beside the ruling and never replaces it; only a later ruling by the adjudicator can change the outcome. Your grounds stay with you; only their fingerprint is sealed. Send the grounds to the adjudicator yourself.", "deal.notice.refused.kept": "The adjudicator's signed refusal is kept with this deal. It is not one of the deal's sealed records, and a copy of the deal that you give to someone does not carry it.", "deal.notice.refused.rules_unavailable": "The adjudicator refused this dispute: the rules your agreement names are no longer published, so it cannot rule under them. No ruling will be made on this dispute. A new dispute under this agreement will be refused the same way unless those rules are published again.", "deal.notice.refused.not_a_case": "The adjudicator refused this dispute: with the records it was given, this is not a case it can rule on. No ruling will be made on this dispute. A new dispute may be filed.", "deal.challenge.recorded": "You recorded a challenge on {at}. This page does not show whether the adjudicator received it.", "deal.challenge.note": "To challenge it:", "deal.challenge.cmd": "capsulectl deal dispute --profile NAME --deal {deal} --challenge {ruling} --grounds grounds.txt", "deal.share.title": "Show this deal to someone else", "deal.share.sub": "Makes a separate copy for them, not this file", "deal.share.note": "To make their copy:", "deal.share.cmd": "capsulectl deal report --profile NAME --deal {deal} --bundle copy.json --share counterparty --to {to}", "deal.next.title": "Next", "deal.every.title": "Every sealed record", "deal.every.sub": "{n} records · {books} books · fingerprints", "deal.every.sub.one": "{n} records · 1 book · fingerprints", "deal.mark.about": "i", "deal.mark.challenge": "⚑", "deal.mark.share": "↗", "deal.mark.every": "≡", "deal.row.witnesses.more": "A witness reported a time-stamp on this book. This copy doesn't carry the witness's receipt, so this page can't check it. A stamp shows the book existed by the stamp's time.", "deal.row.witnesses.more.checked": "Your verifier checked this time-stamp on your own book. The witness's receipt is in your book, not in this file, so someone you send this file to can't check it from the file. A stamp shows the book existed by the stamp's time.", "deal.row.witnesses.more.checked.host": "Your verifier checked this time-stamp, which the witness gave for your host's log, not for your own book directly. The witness's receipt is in your book, not in this file, so someone you send this file to can't check it from the file. A stamp shows the log existed by the stamp's time.", "deal.trust.state.witness_withheld": "○ witness check made, no receipt shown", "deal.row.witnesses.cmd": "agent-action-capsule verify --transparent STATEMENT --issuer-key PEM --log-key PEM", "deal.drawer.sealed": "Sealed words", "deal.drawer.record.line": "Record", "deal.drawer.entry": "entry {n}", "deal.drawer.words.here": "full words in this copy", "deal.drawer.words.absent": "not in this copy", "deal.drawer.words.altered": "contents in this copy do not match", "deal.drawer.observed": "Observed", "deal.drawer.item": "Item", "deal.drawer.price": "Price", "deal.drawer.terms.when": "Delivery date", "deal.drawer.terms.delivery_by": "Delivery date", "deal.drawer.terms.place": "Place", "deal.drawer.terms.deposit": "Deposit", "deal.drawer.terms.handover": "Handover", "deal.drawer.terms.bank_account": "Bank account", "deal.drawer.half.same": "Same deal, same offer and same terms", "deal.drawer.half.signature": "Signed by the key the agreement names", "deal.drawer.half.keys": "Each names the other's key", "deal.drawer.explain.agree": "Each side sealed the agreement in its own book.", "deal.drawer.explain.settle": "A payment record, sealed in the book of the side that made it.", "deal.drawer.explain.settle.not_checked": "The payment check does not read this refund.", "deal.drawer.explain.dispute": "A dispute, sealed in the book of the side that raised it.", "deal.drawer.explain.ruling": "The adjudicator's ruling, sealed in its own case book.", "deal.drawer.owes.buyer": "The buyer owes this term.", "deal.drawer.owes.seller": "The seller owes this term.", "deal.drawer.referee.hosted": "{host} hosts this referee. It is not independent: use it for samples only.", "deal.drawer.referee.hosted.unnamed": "This referee is not independent. Use it for samples only.", "deal.drawer.explain.names": "This record names another record, shown by its fingerprint.", "deal.drawer.explain.statement.holder": "Your own sealed statement.", "deal.drawer.explain.statement.other": "The other side's own sealed statement.", "deal.drawer.due": "Due: {term}", "deal.drawer.explain.agree.unsigned": "Your agent's own record of what you're buying, made before you pay. The shop did not sign it.", "deal.drawer.explain.agree.unsigned.seller": "Your agent's own record of what you're selling, made before payment. The buyer did not sign it.", "deal.drawer.explain.agree.unsigned.other": "The buyer's agent's own record of what the buyer is buying, made before payment. The shop did not sign it.", "deal.drawer.explain.agree.unsigned.other.seller": "The seller's agent's own record of what the seller is selling, made before payment. The buyer did not sign it.", "deal.top.unsigned.holder_said": "You've said how it went. No signed records from the shop are part of this purchase, so no answer from it will appear here.", "deal.top.unsigned.holder_said.seller": "You've said how it went. No signed records from the buyer are part of this sale, so no answer from them will appear here.", "deal.top.unsigned.holder_said.other": "The buyer has said how it went. No signed records from the shop are part of this purchase, so no answer from it will appear here.", "deal.top.unsigned.holder_said.other.seller": "The seller has said how it went. No signed records from the buyer are part of this sale, so no answer from them will appear here.", "deal.top.unsigned.paid_holder_said": "Your agent recorded the payment. You've said how it went. No signed records from the shop are part of this purchase, so no answer from it will appear here.", "deal.top.unsigned.paid_holder_said.seller": "Your agent recorded the payment as received. You've said how it went. No signed records from the buyer are part of this sale, so no answer from them will appear here.", "deal.top.unsigned.paid_holder_said.other": "The buyer's agent recorded the payment. The buyer has said how it went. No signed records from the shop are part of this purchase, so no answer from it will appear here.", "deal.top.unsigned.paid_holder_said.other.seller": "The seller's agent recorded the payment as received. The seller has said how it went. No signed records from the buyer are part of this sale, so no answer from them will appear here.", "deal.top.unsigned.paid_holder_said.cash.seller": "Your agent recorded {amount} received in cash. You've said how it went. No signed records from the buyer are part of this sale, so no answer from them will appear here.", "deal.top.unsigned.paid_holder_said.cash.other.seller": "The seller's agent recorded {amount} received in cash. The seller has said how it went. No signed records from the buyer are part of this sale, so no answer from them will appear here.", "deal.top.unsigned.paid_only": "Your agent recorded the payment", "deal.top.unsigned.paid_only.other": "The buyer's agent recorded the payment", "deal.top.unsigned.paid_only.cash.seller": "Your agent recorded {amount} received in cash", "deal.top.unsigned.paid_only.cash.other.seller": "The seller's agent recorded {amount} received in cash", "deal.top.unsigned.paid_only.seller": "Your agent recorded the payment as received", "deal.top.unsigned.paid_only.seller.other": "The seller's agent recorded the payment as received", "deal.top.deposit": "Your agent recorded a deposit of {amount}. No record shows that the rest of the {total} price was paid.", "deal.top.deposit.cash.seller": "Your agent recorded a deposit of {amount} received in cash. No record shows that the rest of the {total} price was paid.", "deal.top.deposit.cash.seller.other": "The seller's agent recorded a deposit of {amount} received in cash. No record shows that the rest of the {total} price was paid.", "deal.top.deposit.other": "The buyer's agent recorded a deposit of {amount}. No record shows that the rest of the {total} price was paid.", "deal.top.deposit.seller": "Your agent recorded a deposit of {amount} received. No record shows that the rest of the {total} price was paid.", "deal.top.deposit.seller.other": "The seller's agent recorded a deposit of {amount} received. No record shows that the rest of the {total} price was paid.", "deal.top.unsigned.paid_none_said": "Your agent recorded the payment. The other terms are not due yet.", "deal.top.unsigned.paid_none_said.open": "Your agent recorded the payment. The other terms are still open.", "deal.top.unsigned.paid_none_said.due": "Your agent recorded the payment. To say whether the other terms were met, tell your agent.", "deal.top.unsigned.paid_none_said.seller": "Your agent recorded the payment as received. The other terms are not due yet.", "deal.top.unsigned.paid_none_said.seller.open": "Your agent recorded the payment as received. The other terms are still open.", "deal.top.unsigned.paid_none_said.seller.due": "Your agent recorded the payment as received. To say whether the other terms were met, tell your agent.", "deal.top.unsigned.paid_none_said.other": "The buyer's agent recorded the payment. The buyer hasn't said yet whether the other terms were met.", "deal.top.unsigned.paid_none_said.other.seller": "The seller's agent recorded the payment as received. The seller hasn't said yet whether the other terms were met.", "deal.top.unsigned.paid_none_said.cash.seller": "Your agent recorded {amount} received in cash. The other terms are not due yet.", "deal.top.unsigned.paid_none_said.cash.seller.open": "Your agent recorded {amount} received in cash. The other terms are still open.", "deal.top.unsigned.paid_none_said.cash.seller.due": "Your agent recorded {amount} received in cash. To say whether the other terms were met, tell your agent.", "deal.top.unsigned.paid_none_said.cash.other.seller": "The seller's agent recorded {amount} received in cash. The seller hasn't said yet whether the other terms were met.", "deal.drawer.explain.agree.one": "A sealed agreement, in the book of the side that made it.", "deal.tile.problems": "Either side can dispute until", "deal.tile.problems.ended": "Either side could dispute until", "deal.problem.title": "Dispute a term", "deal.problem.until": "Until {when}", "deal.problem.sub": "Either side may dispute a term until then.", "deal.problem.note": "To dispute it:", "deal.problem.cmd": "capsulectl deal dispute --profile NAME --deal {deal} --row {row}", "deal.share.title.named": "Send {name} a copy", "deal.share.title.other": "Send the other side a copy", "deal.row.history.more": "A newer copy of this book can be compared with this one, to check that it only grew and nothing was replaced. This page does not run that comparison yet.", "deal.row.key_owner.more": "The page shows which key signed, not the person or company behind it. Checking who owns a key needs a record from the key's controller, which this page does not read yet.", "deal.row.countersigned.what": "A countersignature is a separate signature over the whole copy by the countersigner's key.", "deal.row.countersigned.more": "A countersignature is a separate signature over the whole copy by the countersigner's key. This copy carries none.", "deal.row.witnesses.none.more": "A witness's time-stamp shows that the book existed by the stamp's time. This copy carries none.", "deal.row.witnesses.what": "A witness's time-stamp shows that the book existed by the stamp's time.", "deal.drawer.explain.statement.holder.shared": "The holder's own sealed statement.", "deal.drawer.explain.statement.holder.shared.report.seller": "The seller's own sealed statement.", "deal.drawer.explain.statement.holder.shared.report.buyer": "The buyer's own sealed statement.", "deal.drawer.money.amount": "Payment", "deal.drawer.money.received": "Received", "deal.drawer.receive_fee.seller": "Fees deducted from the amount sent, as the seller's payment system reported: {amount}", "deal.drawer.receive_fee.buyer": "Fees deducted from the amount sent, as the buyer's payment system reported: {amount}", "deal.drawer.money.receive_fee": "Fees reported as deducted from the amount sent: {amount}", "deal.step.mark.holder.buyer": "B", "deal.step.mark.holder.seller": "S", "deal.step.mark.holder.none": "Y", "deal.step.mark.other.buyer": "B", "deal.step.mark.other.seller": "S", "deal.step.mark.other.none": "O", "deal.step.mark.adjudicator": "✦", "deal.step.mark.joint": "↔", "deal.step.mark.unknown": "?", "deal.row.countersigned.more.passed": "A countersignature is a separate signature over the whole copy by the countersigner's key. This page checked this one.", "deal.row.countersigned.more.partial": "A countersignature is a separate signature by the countersigner's key. This one covers only some of the records.", "deal.row.proof.none.more": "The verifier gave this page no answer for this check, so it is not checked here. Download the proof file and check it yourself (see Technical details).", "deal.row.countersigned.more.unchecked": "A countersignature is a separate signature over the whole copy by the countersigner's key. This copy carries one that this page could not check.", "noun.deal": "Deal", "noun.deal.lower": "deal", "noun.deals.lower": "deals", "noun.payment": "Payment", "noun.payment.lower": "payment", "noun.payments.lower": "payments", "wallet_paid.deal": "your wallet paid for this deal: {amounts}", "wallet_paid.payment": "your wallet made this payment: {amounts}", "layer.technical": "Technical details", "layer.caveats": "What this does not show", "trust.warning": "{answer}", "technical.content": "Content", "technical.payment_steps": "Payment steps", "technical.checks": "Checks", "trust.rewritten.met": "Unchanged since it was logged", "trust.rewritten.met.time_stamped": "Unchanged since it was logged · Time-stamped {at}", "trust.rewritten.not_checkpointed": "Not logged yet", "trust.rewritten.not_checkpointed.time_stamped": "Not logged yet · Time-stamped {at}", "trust.rewritten.not_met": "Doesn't match its log", "trust.rewritten.not_checked": "Log not checked here", "trust.rewritten.gloss": "Logged: added to a log, so a later change would show.", "trust.same_story.met": "Confirmed by them", "trust.same_story.not_met": "They recorded something different", "trust.same_story.failed": "Their agreement didn't verify", "trust.same_story.not_checked": "Other side's records not checked here", "trust.as_offered.met": "Every deal went as agreed", "trust.as_offered.met.one": "The deal went as agreed", "trust.as_offered.not_met": "{k} deals didn't go as agreed", "trust.as_offered.not_met.one": "{k} deal didn't go as agreed", "trust.as_offered.absent": "No offer in this copy", "trust.as_offered.advertised.met.one": "Record matches the advertisement", "trust.as_offered.advertised.not_met.one": "{k} record doesn't match its advertisement", "trust.as_offered.advertised.not_met": "{k} records don't match their advertisement", "trust.as_offered.advertised.absent": "Not compared with an advertisement", "trust.as_offered.none_due": "No term came due", "trust.as_offered.open": "Terms not settled yet", "trust.stands_behind.met": "Countersigned by {name}", "trust.stands_behind.met.not_independent": "Countersigned by {name} · not listed as independent", "trust.stands_behind.name_fallback": "{role} · {short_key}", "trust.stands_behind.not_met.owner": "Only your own signature", "trust.stands_behind.not_met": "Only the sender signed it", "trust.stands_behind.failed": "Countersignature didn't verify", "trust.stands_behind.not_checked": "Countersignature not checked", "trust.stands_behind.unsigned": "No signature on this card", "trust.stands_behind.signature_not_checked": "Signature not checked here", "word.sealed": "Sealed", "word.in_checkpoint": "In a checkpoint", "word.time_stamped": "Time-stamped", "word.countersigned": "Countersigned"}; // @generated WORDS
  var PACK = {"id": "capsuleviewer.receipt.wording.en/v1", "sha256": "88acf1ee963d967cb75d1900370d53ab1ab254d3fd1aa21c21bf1517c8638274"}; // @generated PACK
  // The shared layer order and status words (capsule-viewer#448): their entries are in WORDS beside the receipt's own.
  var SHARED_PACK = {"id": "capsuleviewer.dealing.wording/v0", "sha256": "064dccc19c4bf56be289071f4c2d92097baa859ada94a1f890c747e5c9e52a04"}; // @generated SHARED_PACK
  var ORDER = {"layers": ["verdict", "facts", "trust", "technical"], "trust": ["rewritten", "same_story", "as_offered", "stands_behind"], "technical": ["content", "payment_steps", "checks"]}; // @generated ORDER
  // The page skeleton the deal receipt and History share (ts/src/page-skeleton.json, capsule-viewer#1282): the marker
  // attribute and the block ids, in order.
  var SKELETON = {"id": "capsule-viewer/page-skeleton@1", "about": "The blocks a page draws, in order, under one marker attribute (capsule-viewer#1282, slice 5). The deal receipt (go/receipt, which reads this file when it generates its scripts) and the static History view (ts/src/history-view.ts) fill it with their own content. A block marks its wrapper with the attribute set to its id; the wrapper adds no box of its own. The verification banner is core chrome outside every block: a deal receipt and History keep it first on the page (presentation contract 6.2, 9.1); a Result page puts the answer ahead of it. The closing line, when a page has one, sits between the body and the proofs.", "attribute": "data-block", "blocks": [{"id": "header", "requires": ["text"]}, {"id": "answer", "requires": ["text"]}, {"id": "trust", "requires": ["trust-section"]}, {"id": "body", "requires": ["text"]}, {"id": "proofs", "requires": ["disclosure"]}], "requirements": {"text": "the block holds words a reader can see", "trust-section": "the block holds the page's [data-section=\"trust\"] section", "disclosure": "the block holds a details element that opens its proofs"}}; // @generated SKELETON
  var KIT_CSS = "/*\n * kit.css -- the presentation component kit's stylesheet.\n *\n * The token block below is generated from capsule_viewer/kit/tokens.py\n * (python -m capsule_viewer.kit tokens --write); tests/test_kit_tokens.py\n * fails if the two disagree. Every colour in the component rules is a\n * var(--cv-*) reference -- the same test refuses a literal colour outside the\n * generated block.\n *\n * Phone behaviour lives here, in the primitives: each responsive component is\n * its own size container and reflows on ITS width (@container), so a module\n * that places a MetricGrid or DataTable in a narrow column gets the phone\n * layout without writing a media query. Nothing in the kit scrolls the page\n * sideways: long tokens (digests, ids) wrap anywhere.\n */\n/* BEGIN GENERATED TOKENS (capsule_viewer.kit.tokens) -- do not edit by hand */\n:root {\n  --cv-font-sans: system-ui, -apple-system, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif;\n  --cv-font-mono: ui-monospace, SFMono-Regular, Menlo, Consolas, 'Liberation Mono', monospace;\n  --cv-font-size-sm: 0.8125rem;\n  --cv-font-size-md: 0.9375rem;\n  --cv-font-size-lg: 1.125rem;\n  --cv-line-height: 1.5;\n  --cv-space-1: 0.25rem;\n  --cv-space-2: 0.5rem;\n  --cv-space-3: 0.75rem;\n  --cv-space-4: 1rem;\n  --cv-space-5: 1.5rem;\n  --cv-radius: 0.5rem;\n  --cv-radius-pill: 999px;\n  --cv-color-text: #20272e;\n  --cv-color-text-muted: #5a6873;\n  --cv-color-surface: #ffffff;\n  --cv-color-surface-sunken: #f6f8f9;\n  --cv-color-paper: #faf9f6;\n  --cv-color-link: #3b5162;\n  --cv-color-border: #dee3e7;\n  --cv-color-accent: #3d4954;\n  --cv-color-positive-fg: #2f6b44;\n  --cv-color-positive-bg: #e3efe7;\n  --cv-color-negative-fg: #b23b26;\n  --cv-color-negative-bg: #f7e3de;\n  --cv-color-caution-fg: #8a5e12;\n  --cv-color-caution-bg: #f8eacc;\n  --cv-color-neutral-fg: #3d4954;\n  --cv-color-neutral-bg: #eef1f3;\n  --cv-color-info-fg: #3b5162;\n  --cv-color-info-bg: #edf1f4;\n  --cv-color-judged-fg: #5a4589;\n  --cv-color-judged-bg: #ece7f5;\n  --cv-color-action-fg: #20272e;\n  --cv-color-action-bg: #e8a33d;\n  --cv-radius-card: 10px;\n  --cv-radius-chip: 6px;\n  --cv-shadow-card: 0 1px 2px rgba(32, 39, 46, 0.06);\n  --cv-focus-ring: 0 0 0 3px rgba(232, 163, 61, 0.35);\n}\n/* END GENERATED TOKENS */\n\n.cv-kit { font-family: var(--cv-font-sans); font-size: var(--cv-font-size-md); line-height: var(--cv-line-height); color: var(--cv-color-text); background: var(--cv-color-surface); overflow-wrap: anywhere; }\nbody.cv-kit { margin: 0; }\n.cv-page { max-width: 60rem; margin: 0 auto; padding: var(--cv-space-5) var(--cv-space-4); }\n.cv-kit *, .cv-kit *::before, .cv-kit *::after { box-sizing: border-box; }\n.cv-kit :where(h1, h2, h3, h4, p, ul, ol, dl, dd, figure) { margin: 0; padding: 0; }\n.cv-kit :where(ul, ol) { list-style: none; }\n.cv-mono { font-family: var(--cv-font-mono); font-size: var(--cv-font-size-sm); }\n.cv-muted { color: var(--cv-color-text-muted); }\n\n/* Section */\n.cv-section { margin: 0 0 var(--cv-space-5); }\n.cv-section__title { font-size: var(--cv-font-size-lg); font-weight: 600; margin-bottom: var(--cv-space-3); }\n.cv-section__body { display: flex; flex-direction: column; gap: var(--cv-space-3); min-width: 0; }\n\n/* MetricGrid: as many columns as fit, never narrower than the label needs; one column on a phone. */\n.cv-metrics-wrap { container-type: inline-size; }\n.cv-metrics { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 10rem), 1fr)); gap: var(--cv-space-3); }\n.cv-metric { min-width: 0; border: 1px solid var(--cv-color-border); border-radius: var(--cv-radius); padding: var(--cv-space-3); background: var(--cv-color-surface-sunken); }\n.cv-metric__label { font-size: var(--cv-font-size-sm); color: var(--cv-color-text-muted); }\n.cv-metric__value { font-size: var(--cv-font-size-lg); font-weight: 600; }\n.cv-metric__note { font-size: var(--cv-font-size-sm); color: var(--cv-color-text-muted); }\n@container (max-width: 24rem) { .cv-metrics { grid-template-columns: 1fr; } }\n\n/* DataTable: a real table when there is room; stacked label/value rows when there is not. */\n.cv-table-wrap { container-type: inline-size; }\n.cv-table { width: 100%; border-collapse: collapse; font-size: var(--cv-font-size-sm); }\n.cv-table caption { text-align: left; font-weight: 600; padding-bottom: var(--cv-space-2); }\n.cv-table th, .cv-table td { text-align: left; vertical-align: top; padding: var(--cv-space-2); border-bottom: 1px solid var(--cv-color-border); min-width: 0; }\n.cv-table th { color: var(--cv-color-text-muted); font-weight: 600; background: var(--cv-color-surface-sunken); }\n/* A column header is one short word: never broken mid-word to squeeze a wide table (\"Ste\" over \"p\"). */\n.cv-table th { overflow-wrap: normal; }\n@container (max-width: 40rem) {\n  .cv-table, .cv-table tbody, .cv-table tr, .cv-table td { display: block; width: 100%; }\n  .cv-table caption { display: block; }\n  .cv-table thead { display: none; }\n  .cv-table tr { border: 1px solid var(--cv-color-border); border-radius: var(--cv-radius); margin-bottom: var(--cv-space-2); }\n  .cv-table td { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 3fr); gap: var(--cv-space-2); }\n  .cv-table td::before { content: attr(data-label); color: var(--cv-color-text-muted); font-weight: 600; }\n  .cv-table tr > td:last-child { border-bottom: 0; }\n}\n\n/* CalendarGrid: always seven columns; the cells shrink, the text wraps. */\n.cv-calendar { font-size: var(--cv-font-size-sm); }\n.cv-calendar__title { font-weight: 600; margin-bottom: var(--cv-space-2); }\n.cv-calendar__grid { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); gap: 2px; }\n.cv-calendar__dow { text-align: center; color: var(--cv-color-text-muted); font-weight: 600; padding: var(--cv-space-1) 0; }\n.cv-calendar__day { min-width: 0; min-height: 3rem; border: 1px solid var(--cv-color-border); border-radius: 4px; padding: 2px var(--cv-space-1); background: var(--cv-color-surface); }\n.cv-calendar__day--blank { border-color: transparent; background: transparent; }\n.cv-calendar__num { font-weight: 600; }\n.cv-calendar__mark { display: block; font-size: 0.6875rem; line-height: 1.25; border-radius: 3px; padding: 0 2px; }\n\n/* Tones shared by badges, pills, calendar marks and verification outcomes. */\n.cv-tone--positive { color: var(--cv-color-positive-fg); background: var(--cv-color-positive-bg); }\n.cv-tone--negative { color: var(--cv-color-negative-fg); background: var(--cv-color-negative-bg); }\n.cv-tone--caution { color: var(--cv-color-caution-fg); background: var(--cv-color-caution-bg); }\n.cv-tone--neutral { color: var(--cv-color-neutral-fg); background: var(--cv-color-neutral-bg); }\n.cv-tone--info { color: var(--cv-color-info-fg); background: var(--cv-color-info-bg); }\n\n/* Receipt sides: ours blue, theirs amber (always \"as received\"), a missing side grey and dashed. No side is ever the negative tone: one side missing is not a finding. */\n.cv-sides { display: flex; flex-direction: column; gap: var(--cv-space-2); margin: 0 0 var(--cv-space-3); }\n.cv-sides__case { padding: var(--cv-space-1) var(--cv-space-3); border-radius: var(--cv-radius); font-weight: 600; font-size: var(--cv-font-size-sm); }\n.cv-half { min-width: 0; border-radius: var(--cv-radius); padding: var(--cv-space-1) var(--cv-space-3) var(--cv-space-2); border: 1px solid var(--cv-color-border); }\n.cv-half > .cv-section { margin-bottom: 0; }\n.cv-half__label { font-size: var(--cv-font-size-sm); font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase; color: var(--cv-color-text-muted); margin-bottom: var(--cv-space-1); }\n.cv-half--ours { background: var(--cv-color-info-bg); border-color: var(--cv-color-info-fg); }\n.cv-half--theirs { background: var(--cv-color-caution-bg); border-color: var(--cv-color-caution-fg); }\n.cv-half--missing { background: var(--cv-color-neutral-bg); border: 1px dashed var(--cv-color-neutral-fg); }\n.cv-actions { display: flex; flex-wrap: wrap; column-gap: var(--cv-space-3); font-size: var(--cv-font-size-sm); font-weight: 600; color: var(--cv-color-info-fg); }\n.cv-actions__heading { font-weight: 400; color: var(--cv-color-text-muted); }\n\n/* DisclosureBadge and VerdictPill. The pill is scoped to the kit wrapper: the page shell's verification banner is a .cv-pill outside it, and a module's stylesheet must not restyle the banner (the frame check refuses the module). */\n.cv-badge, .cv-kit .cv-pill { display: inline-block; max-width: 100%; font-size: var(--cv-font-size-sm); font-weight: 600; border-radius: var(--cv-radius-pill); padding: 0 var(--cv-space-2); border: 1px solid currentColor; }\n.cv-badge { letter-spacing: 0.02em; }\n/* A state label breaks between words, never inside one. */\n.cv-badge, .cv-kit .cv-pill { overflow-wrap: normal; }\n.cv-refusal { color: var(--cv-color-negative-fg); background: var(--cv-color-negative-bg); border: 1px dashed currentColor; }\n\n/* CitationList */\n.cv-citations { display: flex; flex-direction: column; gap: var(--cv-space-2); counter-reset: cv-cite; }\n.cv-citation { counter-increment: cv-cite; display: grid; grid-template-columns: auto minmax(0, 1fr); gap: var(--cv-space-2); }\n.cv-citation::before { content: \"[\" counter(cv-cite) \"]\"; color: var(--cv-color-text-muted); }\n.cv-citation__ref { display: block; color: var(--cv-color-text-muted); }\n\n/* Drilldown: native details/summary -- opens with no script; prints open. */\n.cv-drilldown { border: 1px solid var(--cv-color-border); border-radius: var(--cv-radius); background: var(--cv-color-surface); }\n.cv-drilldown > summary { cursor: pointer; padding: var(--cv-space-2) var(--cv-space-3); font-weight: 600; color: var(--cv-color-accent); }\n.cv-drilldown__body { padding: 0 var(--cv-space-3) var(--cv-space-3); display: flex; flex-direction: column; gap: var(--cv-space-2); min-width: 0; }\n\n/* EvidenceDetails */\n.cv-evidence { display: flex; flex-direction: column; gap: var(--cv-space-2); }\n.cv-evidence__item { border-left: 3px solid var(--cv-color-border); padding-left: var(--cv-space-3); display: flex; flex-direction: column; gap: var(--cv-space-1); }\n.cv-evidence__head { display: flex; flex-wrap: wrap; gap: var(--cv-space-2); align-items: baseline; }\n.cv-evidence__label { font-weight: 600; }\n\n/* VerificationDetails */\n.cv-verification { display: flex; flex-direction: column; gap: var(--cv-space-2); }\n.cv-verification__outcome { border-radius: var(--cv-radius); padding: var(--cv-space-2) var(--cv-space-3); font-weight: 600; }\n.cv-checks { display: flex; flex-direction: column; gap: var(--cv-space-1); }\n.cv-check { display: flex; flex-wrap: wrap; gap: var(--cv-space-2); align-items: baseline; }\n\n/* PartyCard */\n.cv-party { border: 1px solid var(--cv-color-border); border-radius: var(--cv-radius); padding: var(--cv-space-3); background: var(--cv-color-surface-sunken); }\n.cv-party__role { font-size: var(--cv-font-size-sm); color: var(--cv-color-text-muted); text-transform: uppercase; letter-spacing: 0.04em; }\n.cv-party__name { font-weight: 600; }\n.cv-party__facts { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: var(--cv-space-1) var(--cv-space-3); margin-top: var(--cv-space-2); font-size: var(--cv-font-size-sm); }\n.cv-party__facts dt { color: var(--cv-color-text-muted); }\n.cv-party-wrap { container-type: inline-size; }\n@container (max-width: 20rem) { .cv-party__facts { grid-template-columns: minmax(0, 1fr); } }\n\n/* Timeline: entries in the order given. */\n.cv-timeline { border-left: 2px solid var(--cv-color-border); padding-left: var(--cv-space-3); display: flex; flex-direction: column; gap: var(--cv-space-3); }\n.cv-timeline__at { display: block; color: var(--cv-color-text-muted); }\n.cv-timeline__label { font-weight: 600; }\n\n@media print {\n  .cv-kit { background: none; }\n  .cv-drilldown > summary { color: var(--cv-color-text); }\n  /* A closed drilldown still prints its body (Chromium's details-content). */\n  .cv-drilldown::details-content { content-visibility: visible; display: block; }\n  .cv-section, .cv-metric, .cv-party, .cv-table tr, .cv-evidence__item { break-inside: avoid; }\n}\n"; // @generated KIT_CSS
  var KIT_DARK_CSS = "/*\n * kit-dark.css -- GENERATED from tokens/tokens.json (\"kit-dark\") by\n * scripts/gen-tokens.py. Do not edit by hand.\n *\n * Inserted after kit.css by the go/receipt modules only, as a stylesheet of\n * their own, and scoped to a receipt ([data-receipt-module]), so no other\n * kit module's card changes. Each colour token becomes\n * light-dark(<light>, <dark>), which follows the colour scheme the host page\n * declares (color-scheme), not the reader's OS: a host that declares\n * \"light dark\" gets the dark values in dark mode, and a host that declares\n * none stays light. A browser without light-dark() skips the @supports block\n * and keeps kit.css's light values.\n */\n@supports (color: light-dark(#000, #fff)) {\n  [data-receipt-module] {\n    --cv-color-text: light-dark(#20272e, #eef1f3);\n    --cv-color-text-muted: light-dark(#5a6873, #c2cad1);\n    --cv-color-surface: light-dark(#ffffff, #20272e);\n    --cv-color-surface-sunken: light-dark(#f6f8f9, #2c353e);\n    --cv-color-paper: light-dark(#faf9f6, #20272e);\n    --cv-color-link: light-dark(#3b5162, #a9c4d8);\n    --cv-color-border: light-dark(#dee3e7, #3d4954);\n    --cv-color-accent: light-dark(#3d4954, #dee3e7);\n    --cv-color-positive-fg: light-dark(#2f6b44, #7fd8a2);\n    --cv-color-positive-bg: light-dark(#e3efe7, #243b2d);\n    --cv-color-negative-fg: light-dark(#b23b26, #ff9a92);\n    --cv-color-negative-bg: light-dark(#f7e3de, #46271f);\n    --cv-color-caution-fg: light-dark(#8a5e12, #e8a33d);\n    --cv-color-caution-bg: light-dark(#f8eacc, #3a3122);\n    --cv-color-neutral-fg: light-dark(#3d4954, #dee3e7);\n    --cv-color-neutral-bg: light-dark(#eef1f3, #2c353e);\n    --cv-color-info-fg: light-dark(#3b5162, #c2cad1);\n    --cv-color-info-bg: light-dark(#edf1f4, #2c353e);\n    --cv-color-judged-fg: light-dark(#5a4589, #c9b8ee);\n    --cv-color-judged-bg: light-dark(#ece7f5, #332a47);\n    --cv-color-action-fg: light-dark(#20272e, #20272e);\n    --cv-color-action-bg: light-dark(#e8a33d, #e8a33d);\n  }\n}\n"; // @generated KIT_DARK_CSS
  var RECEIPT_CSS = "/*\n * receipt.css -- the receipt modules' own rules, inserted after kit.css and\n * kit-dark.css by the go/receipt modules only, and scoped to a receipt\n * ([data-receipt-module]), so no other kit module's card changes.\n *\n * kit.css lets text wrap anywhere so a long id never pushes a table sideways.\n * Beside a 64-character record id that squeezed a short word to \"buye / r\".\n * A side or a term name breaks between words, never inside one (#429).\n */\n[data-receipt-module] .cv-receipt-word { overflow-wrap: normal; }\n\n/*\n * The reported mark ◐ and the not-checked mark ○ (capsule-viewer#1026, #832).\n * A sans face that carries its own ◐ draws it as a thin sliver (Liberation Sans,\n * the pinned visual image's and many Linux readers' sans), so no fallback ever\n * reaches a face that draws it whole. These two code points alone are drawn\n * from a symbol face the reader's system has, in this order; every other\n * character keeps the page's own font. local() loads nothing over the network.\n */\n@font-face {\n  font-family: \"cv-rcpt-marks\";\n  src: local(\"Apple Symbols\"), local(\"Segoe UI Symbol\"), local(\"DejaVu Sans\"), local(\"FreeSerif\");\n  unicode-range: U+25CB, U+25D0;\n}\n[data-receipt-module] { font-family: \"cv-rcpt-marks\", var(--cv-font-sans); }\n\n/*\n * The v1 receipt's top surface (#382, Steven's design): a header, a hero card\n * with the seal and three cards, the stamps, then the steps beside the proof\n * panel. One column under 720px, so a phone shows the proof panel and a step's\n * drawer on one narrow screen; long ids and the verify line wrap.\n */\n[data-receipt-module] .cv-rcpt { display: grid; gap: 0.875rem; }\n[data-receipt-module] .cv-rcpt-header { display: flex; flex-wrap: wrap; gap: 0.5rem; align-items: center; justify-content: space-between; }\n[data-receipt-module] .cv-rcpt-tags { display: flex; flex-wrap: wrap; gap: 0.5rem; align-items: center; }\n[data-receipt-module] .cv-rcpt-title { font-weight: 700; letter-spacing: 0.06em; text-transform: uppercase; font-size: var(--cv-font-size-sm); color: var(--cv-color-text-muted); }\n[data-receipt-module] .cv-rcpt-tag { border-radius: var(--cv-radius-pill); padding: 0.125rem 0.625rem; font-size: var(--cv-font-size-sm); background: var(--cv-color-neutral-bg); color: var(--cv-color-neutral-fg); }\n[data-receipt-module] .cv-rcpt-tag--private { background: var(--cv-color-caution-bg); color: var(--cv-color-caution-fg); }\n[data-receipt-module] .cv-rcpt-button { display: inline-block; border-radius: var(--cv-radius-pill); border: 1px solid var(--cv-color-border); padding: 0.5rem 1rem; font-weight: 600; text-decoration: none; background: transparent; color: var(--cv-color-text); }\n[data-receipt-module] .cv-rcpt-button--primary { background: var(--cv-color-action-bg); border-color: var(--cv-color-action-bg); color: var(--cv-color-action-fg); }\n[data-receipt-module] .cv-rcpt-panel { background: var(--cv-color-surface); border: 1px solid var(--cv-color-border); border-radius: var(--cv-radius-card); box-shadow: var(--cv-shadow-card); padding: 0.75rem 1rem; min-width: 0; }\n[data-receipt-module] .cv-rcpt-hero { display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1.1fr); gap: 1rem; align-items: center; }\n[data-receipt-module] .cv-rcpt-top { display: flex; gap: 0.875rem; align-items: center; min-width: 0; }\n[data-receipt-module] .cv-rcpt-seal { flex: none; }\n[data-receipt-module] .cv-rcpt-headline { margin: 0; font-size: 1.5rem; line-height: 1.25; }\n[data-receipt-module] .cv-rcpt-mood { margin: 0.25rem 0 0; font-weight: 600; }\n[data-receipt-module] .cv-rcpt-lede { margin: 0.25rem 0 0.5rem; }\n[data-receipt-module] .cv-rcpt-card { background: var(--cv-color-surface-sunken); border-radius: var(--cv-radius); padding: 0.625rem 0.75rem; min-width: 0; }\n[data-receipt-module] .cv-rcpt-card__label, [data-receipt-module] .cv-rcpt-tile__label { font-size: var(--cv-font-size-sm); font-weight: 600; color: var(--cv-color-text-muted); }\n[data-receipt-module] .cv-rcpt-card__value { font-size: var(--cv-font-size-lg); font-weight: 700; overflow-wrap: anywhere; text-wrap: balance; }\n[data-receipt-module] .cv-rcpt-card__note, [data-receipt-module] .cv-rcpt-sub { display: block; font-size: var(--cv-font-size-sm); font-weight: 400; color: var(--cv-color-text-muted); }\n[data-receipt-module] .cv-rcpt-grid { display: grid; grid-template-columns: minmax(0, 1.6fr) minmax(0, 1fr); gap: 0.875rem; align-items: start; }\n[data-receipt-module] .cv-rcpt-main, [data-receipt-module] .cv-rcpt-side { display: grid; gap: 0.875rem; min-width: 0; }\n[data-receipt-module] .cv-rcpt-h { margin: 0 0 0.25rem; font-size: var(--cv-font-size-lg); }\n[data-receipt-module] .cv-rcpt-h4 { font-weight: 600; margin-bottom: 0.25rem; }\n[data-receipt-module] .cv-rcpt-steps { list-style: none; margin: 0.5rem 0 0; padding: 0; }\n/* The steps under a summary line are part of that line: their heading is smaller than it, with room above (#1472 F3). */\n[data-receipt-module] [data-item] .cv-section__title { margin: var(--cv-space-2) 0 var(--cv-space-1); font-size: var(--cv-font-size-sm); color: var(--cv-color-text-muted); }\n[data-receipt-module] .cv-rcpt-step { border-top: 1px solid var(--cv-color-border); }\n[data-receipt-module] .cv-rcpt-step summary { display: grid; grid-template-columns: auto auto minmax(0, 1fr) auto auto; gap: 0.625rem; align-items: center; padding: 0.4rem 0; cursor: pointer; list-style: none; }\n[data-receipt-module] .cv-rcpt-step__n { display: inline-grid; place-items: center; width: 1.5rem; height: 1.5rem; border-radius: 50%; background: var(--cv-color-info-bg); color: var(--cv-color-info-fg); font-size: var(--cv-font-size-sm); font-weight: 700; }\n[data-receipt-module] .cv-rcpt-step__title { font-weight: 600; overflow-wrap: anywhere; }\n[data-receipt-module] .cv-rcpt-step__time { font-size: var(--cv-font-size-sm); color: var(--cv-color-text-muted); white-space: nowrap; }\n[data-receipt-module] .cv-rcpt-step__drawer { padding: 0 0 0.5rem 2.125rem; }\n[data-receipt-module] .cv-rcpt-fields { display: grid; gap: 0.25rem; margin: 0; }\n[data-receipt-module] .cv-rcpt-field { display: grid; grid-template-columns: minmax(7rem, 0.8fr) minmax(0, 1.2fr); gap: 0.5rem; }\n[data-receipt-module] .cv-rcpt-field dt { color: var(--cv-color-text-muted); }\n[data-receipt-module] .cv-rcpt-field dd { margin: 0; overflow-wrap: anywhere; }\n[data-receipt-module] .cv-rcpt-record { margin-top: 0.5rem; padding: 0.5rem 0.625rem; background: var(--cv-color-surface-sunken); border-radius: var(--cv-radius); display: grid; gap: 0.25rem; }\n[data-receipt-module] .cv-rcpt-record__label { font-size: var(--cv-font-size-sm); font-weight: 700; text-transform: uppercase; letter-spacing: 0.06em; color: var(--cv-color-text-muted); }\n[data-receipt-module] .cv-rcpt-fullid { display: block; overflow-wrap: anywhere; }\n[data-receipt-module] .cv-rcpt-proof { list-style: none; margin: 0; padding: 0; display: grid; gap: 0.5rem; }\n[data-receipt-module] .cv-rcpt-proof__row { display: grid; grid-template-columns: 1.25rem minmax(0, 1fr); gap: 0.5rem; }\n[data-receipt-module] .cv-rcpt-proof__label { display: block; font-weight: 600; }\n[data-receipt-module] .cv-rcpt-proof__code, [data-receipt-module] .cv-rcpt-proof__note { display: block; font-size: var(--cv-font-size-sm); color: var(--cv-color-text-muted); }\n[data-receipt-module] .cv-rcpt-mark { font-weight: 700; text-align: center; }\n[data-receipt-module] .cv-rcpt-mark--pass { color: var(--cv-color-positive-fg); }\n[data-receipt-module] .cv-rcpt-mark--fail { color: var(--cv-color-negative-fg); }\n[data-receipt-module] .cv-rcpt-sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip: rect(0 0 0 0); white-space: nowrap; }\n[data-receipt-module] .cv-rcpt-check { margin-top: 0.75rem; padding: 0.625rem 0.75rem; background: var(--cv-color-surface-sunken); border-radius: var(--cv-radius); display: grid; gap: 0.375rem; justify-items: start; }\n[data-receipt-module] .cv-rcpt-command { margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; font-family: var(--cv-font-mono); font-size: var(--cv-font-size-sm); }\n[data-receipt-module] .cv-rcpt-list { margin: 0; padding-left: 1.125rem; list-style: disc; }\n[data-receipt-module] .cv-rcpt-list li { margin: 0.125rem 0; }\n[data-receipt-module] .cv-rcpt-tiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(10rem, 1fr)); gap: 0.5rem; }\n[data-receipt-module] .cv-rcpt-tile { background: var(--cv-color-surface-sunken); border-radius: var(--cv-radius); padding: 0.625rem 0.75rem; }\n/* The plugin name in the can't-check notice stays on one line (#1227). */\n[data-receipt-module] .cv-rcpt-nowrap { white-space: nowrap; }\n/*\n * The R1 template (#556 step 2): as-of bar, party line, tiles (two columns on every width),\n * one amber callout, three badges, the full-width main action in the main column, the trust pills, the closing line.\n */\n[data-receipt-module] .cv-rcpt-asof, [data-receipt-module] .cv-rcpt-party { margin: 0; font-size: var(--cv-font-size-sm); color: var(--cv-color-text-muted); }\n[data-receipt-module] .cv-rcpt-party { color: inherit; font-weight: 600; }\n/* A party line that opens to how to learn who holds the key (#741): its summary is the line, with the page's one chevron. */\n[data-receipt-module] details.cv-rcpt-party > summary { display: flex; align-items: flex-start; justify-content: space-between; gap: 0.5rem; list-style: none; cursor: pointer; }\n[data-receipt-module] details.cv-rcpt-party > summary::-webkit-details-marker { display: none; }\n[data-receipt-module] details.cv-rcpt-party > summary::after { content: \"\\203A\"; content: \"\\203A\" / \"\"; color: var(--cv-color-text-muted); font-size: 1.25rem; line-height: 1; font-weight: 400; transition: transform 0.15s; }\n[data-receipt-module] details.cv-rcpt-party > .cv-rcpt-sub { margin: 0.25rem 0 0; font-weight: 400; }\n[data-receipt-module] .cv-rcpt-hero { display: block; }\n[data-receipt-module] .cv-rcpt-seal { width: 48px; height: 48px; }\n[data-receipt-module] .cv-rcpt-headline--done { color: var(--cv-color-positive-fg); }\n/* A ruling against a side is red, as in the v14 mock (#691); the callout stays amber. */\n[data-receipt-module] .cv-rcpt-headline--against { color: var(--cv-color-negative-fg); }\n[data-receipt-module] .cv-rcpt-tiles[data-surface=\"tiles\"] { grid-template-columns: repeat(2, minmax(0, 1fr)); }\n[data-receipt-module] .cv-rcpt-callout { border-left: 4px solid var(--cv-color-caution-fg); background: var(--cv-color-caution-bg); color: var(--cv-color-caution-fg); border-radius: var(--cv-radius); padding: 0.625rem 0.875rem; }\n[data-receipt-module] .cv-rcpt-callout p { margin: 0; }\n[data-receipt-module] .cv-rcpt-callout__head { font-weight: 700; }\n[data-receipt-module] .cv-rcpt-badges, [data-receipt-module] .cv-rcpt-pills { list-style: none; margin: 0; padding: 0; display: flex; flex-wrap: wrap; gap: 0.5rem; }\n[data-receipt-module] .cv-rcpt-badge, [data-receipt-module] .cv-rcpt-pill { border-radius: var(--cv-radius-pill); padding: 0.125rem 0.625rem; font-size: var(--cv-font-size-sm); font-weight: 600; background: var(--cv-color-neutral-bg); color: var(--cv-color-neutral-fg); }\n[data-receipt-module] .cv-rcpt-badge--passed, [data-receipt-module] .cv-rcpt-pill--passed { background: var(--cv-color-positive-bg); color: var(--cv-color-positive-fg); }\n[data-receipt-module] .cv-rcpt-badge--reported, [data-receipt-module] .cv-rcpt-pill--reported { background: var(--cv-color-info-bg); color: var(--cv-color-info-fg); }\n[data-receipt-module] .cv-rcpt-badge--failed, [data-receipt-module] .cv-rcpt-pill--failed { background: var(--cv-color-negative-bg); color: var(--cv-color-negative-fg); }\n[data-receipt-module] .cv-rcpt-action { display: grid; gap: 0.25rem; }\n[data-receipt-module] .cv-rcpt-button--block { display: block; width: 100%; box-sizing: border-box; text-align: center; }\n[data-receipt-module] .cv-rcpt-action .cv-muted { margin: 0; }\n[data-receipt-module] .cv-rcpt-money { overflow-wrap: anywhere; }\n[data-receipt-module] .cv-rcpt-mark--passed { color: var(--cv-color-positive-fg); }\n[data-receipt-module] .cv-rcpt-mark--failed { color: var(--cv-color-negative-fg); }\n/* A checker's tables and raw records scroll inside their own box, so every toggle open stays within 15 phone screens (V4). */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] [data-level=\"L2\"] .cv-table-wrap, [data-receipt-module] [data-technical-details] .cv-table-wrap { max-height: 20rem; overflow: auto; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-checked:not(:has([data-technical-details])) { max-height: 40rem; overflow: auto; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-raw { max-height: 12rem; overflow: auto; margin: 0; }\n/* The v15 section (#693) on the receipt's own tokens, so its muted text, panels and rules follow the page's scheme. */\n[data-receipt-module] [data-technical-details] { --l3-muted: var(--cv-color-text-muted); --l3-sunken: var(--cv-color-surface-sunken); --l3-line: var(--cv-color-border); }\n/* The section's headings are #8e8e93 (about 3.3:1 on white) in its own rule and, on a report page, in its --td-label token, so on a\n   light page they take the receipt's muted ink (#5a6873, 5.9:1; #c2cad1 when a host declares the dark scheme) (#1495). Only under a\n   light reader preference: a host that paints its own dark page from prefers-color-scheme without declaring the scheme leaves the\n   receipt's tokens light, and #5a6873 on that page would be darker than the #8e8e93 it replaces. --td-label is set on the heading\n   itself, which beats the value the report page sets on the section. Paper is always light, so print takes the muted ink\n   whatever the screen preference (#1526). */\n@media (prefers-color-scheme: light), print {\n  [data-receipt-module] [data-technical-details] h3.td-h, html [data-receipt-module] [data-technical-details] .cv-record-body :is(h4, h5) { --td-label: var(--cv-color-text-muted); color: var(--cv-color-text-muted); }\n}\n/* The deal's own parts of the shared v15 section (#693): the three-column records table and the term rows. */\n/* The provider's file name is its record's 64-character id: its command scrolls rather than splitting the name (#1170). */\n[data-receipt-module=\"capsuleviewer.receipt.provider/v0\"] [data-technical-details] .cv-rcpt-check { grid-template-columns: minmax(0,1fr); }\n[data-receipt-module=\"capsuleviewer.receipt.provider/v0\"] [data-technical-details] .cv-rcpt-command, [data-receipt-module=\"capsuleviewer.receipt.provider/v0\"] [data-technical-details] .cv-rcpt-command code { justify-self: stretch; white-space: pre; overflow-wrap: normal; overflow-x: auto; }\n/* The provider's tiles end where the boxes below end (actionstate#3001): the kit's auto-fill keeps empty columns. Narrow\n   containers keep the kit's one column. */\n@container (min-width: 24.0625rem) { [data-receipt-module=\"capsuleviewer.receipt.provider/v0\"] .cv-metrics { grid-template-columns: repeat(auto-fit, minmax(min(100%, 10rem), 1fr)); } }\n[data-receipt-module] .td-head, [data-receipt-module] .td-recs.td-deal .td-rec>summary { display: grid; grid-template-columns: minmax(0,1.6fr) minmax(0,1fr) minmax(0,.9fr) 18px; gap: 0 8px; align-items: center; }\n[data-receipt-module] .td-head { font-size: 12px; color: var(--cv-color-text-muted); margin: 0; }\n[data-receipt-module] .td-recs.td-deal [data-records=coverage]>li>details>[data-td-cell=body] { padding: 0 0 10px; }\n[data-receipt-module] .td-term { border-top: 1px solid var(--cv-color-border); }\n[data-receipt-module] .td-term>summary { display: grid; grid-template-columns: minmax(0,1.4fr) minmax(0,.7fr) minmax(0,1.2fr) 18px; gap: 0 8px; align-items: center; padding: 9px 0; font-size: 14px; cursor: pointer; list-style: none; }\n[data-receipt-module] .td-term>summary::-webkit-details-marker { display: none; }\n[data-receipt-module] .td-term:not([data-td-term])>summary { grid-template-columns: minmax(0,1fr) 18px; }\n[data-receipt-module] .td-term>summary::after { content: \"\"; width: 9px; height: 9px; border-right: 2px solid var(--cv-color-text-muted); border-bottom: 2px solid var(--cv-color-text-muted); transform: rotate(-45deg); justify-self: end; margin-right: 4px; }\n[data-receipt-module] .td-term[open]>summary::after { transform: rotate(45deg); }\n[data-receipt-module] .td-term .td-rb { padding-left: 0; }\n@media (max-width: 520px) {\n  [data-receipt-module] .td-head, [data-receipt-module] .td-recs.td-deal .td-rec>summary { grid-template-columns: minmax(0,1.3fr) minmax(0,1fr) minmax(0,.9fr) 14px; }\n  [data-receipt-module] .td-recs.td-deal .td-rec>summary>:nth-child(2) { display: block; font-size: 12px; }\n  /* A bilateral record name stands whole beside its \"·\" (\"Proposed commit ·\"), so only the short id moves down (#1229). */\n  [data-receipt-module=\"capsuleviewer.receipt.bilateral/v0\"] .td-recs.td-deal .td-head, [data-receipt-module=\"capsuleviewer.receipt.bilateral/v0\"] .td-recs.td-deal .td-rec>summary { grid-template-columns: minmax(0,1.5fr) minmax(0,1fr) minmax(0,.9fr) 14px; }\n}\n/* The notes under Terms and About this file are footnotes, in the section's own small muted type. */\n[data-receipt-module] [data-technical-details] p[data-coverage], [data-receipt-module] [data-technical-details] p.cv-muted, [data-receipt-module] [data-technical-details] [data-td-notes] { font-size: 13px; line-height: 1.45; color: var(--cv-color-text-muted); }\n[data-receipt-module] [data-technical-details] [data-td-notes] * { font-size: inherit; }\n[data-receipt-module] [data-technical-details] [data-td-notes] p { margin: 4px 0; }\n[data-receipt-module] .cv-rcpt-closing { margin: 0; font-size: var(--cv-font-size-sm); color: var(--cv-color-text-muted); }\n@media (max-width: 720px) {\n  [data-receipt-module] .cv-rcpt-hero, [data-receipt-module] .cv-rcpt-grid { grid-template-columns: minmax(0, 1fr); }\n  [data-receipt-module] .cv-rcpt-step__drawer { padding-left: 0; }\n  [data-receipt-module] .cv-rcpt-step summary { grid-template-columns: auto auto minmax(0, 1fr) auto; row-gap: 0; }\n  [data-receipt-module] .cv-rcpt-step__time { grid-column: 3; white-space: normal; }\n  [data-receipt-module] .cv-rcpt-step > details > summary::after { grid-column: 4; grid-row: 1; }\n  [data-receipt-module] .cv-rcpt-field { grid-template-columns: minmax(0, 1fr); gap: 0; }\n}\n\n/*\n * The v14 and v11 mocks (#682): one card with the seller, the verdict, the tiles and the three status circles; one\n * \"What happened\" timeline across both books, each step under its book's colour and naming who did it; a trust\n * checklist whose every line opens. The same grid on a phone and a laptop; only the tile row changes (above).\n */\n[data-receipt-module] .cv-rcpt-card-top { display: grid; gap: 0.875rem; }\n[data-receipt-module] .cv-rcpt-seller { display: flex; gap: 0.625rem; align-items: center; }\n[data-receipt-module] .cv-rcpt-seller__name { font-size: var(--cv-font-size-lg); overflow-wrap: anywhere; }\n[data-receipt-module] .cv-rcpt-circles { display: grid; gap: 0.5rem; }\n[data-receipt-module] .cv-rcpt-circles .cv-rcpt-badges { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 0.5rem; }\n[data-receipt-module] .cv-rcpt-circle { border-radius: 0; padding: 0; background: none; font-weight: 400; text-align: center; }\n[data-receipt-module] .cv-rcpt-circle__button { display: grid; justify-items: center; gap: 0.25rem; width: 100%; background: none; border: 0; padding: 0.25rem; font: inherit; color: inherit; cursor: pointer; }\n[data-receipt-module] .cv-rcpt-circle__disc { box-sizing: border-box; display: inline-grid; place-items: center; width: 2.75rem; height: 2.75rem; border-radius: 50%; border: 2px dashed var(--cv-color-border); font-weight: 700; font-size: 1.25rem; line-height: 1; color: transparent; }\n/* The three states of the v14 and v11 mocks: a filled ring with a check (this page checked it), a ring with ◐ (the verifier reported it), a dashed empty ring (not checked), a red ring with a cross (failed). */\n[data-receipt-module] .cv-rcpt-circle--passed .cv-rcpt-circle__disc { border: 2.5px solid var(--cv-color-positive-fg); color: var(--cv-color-positive-fg); background: var(--cv-color-positive-bg); }\n[data-receipt-module] .cv-rcpt-circle--reported .cv-rcpt-circle__disc { border: 2.5px solid var(--cv-color-text-muted); color: var(--cv-color-text-muted); }\n[data-receipt-module] .cv-rcpt-circle--not_checked .cv-rcpt-circle__disc { border-style: dashed; }\n[data-receipt-module] .cv-rcpt-circle--not_checked .cv-rcpt-circle__disc { font-size: 0; }\n/* A fact, not a check (#1034): no mark, a plain solid neutral ring, never the dashed ring of a check not run; its label is as\n   muted as a not-checked one, so an absence never reads as the strongest status (Sherlock2's drawn-page review). */\n[data-receipt-module] .cv-rcpt-circle--fact .cv-rcpt-circle__disc { border: 2px solid var(--cv-color-border); }\n[data-receipt-module] .cv-rcpt-circle--failed .cv-rcpt-circle__disc { border: 2.5px solid var(--cv-color-negative-fg); color: var(--cv-color-negative-fg); background: var(--cv-color-negative-bg); }\n/* A label never breaks inside a word: it wraps only between words, and its size follows the width so \"Countersigned\" fits a third of a 320 px window (#689). */\n[data-receipt-module] .cv-rcpt-circle__name { font-size: var(--cv-font-size-sm); font-weight: 600; line-height: 1.2; hyphens: manual; overflow-wrap: normal; word-break: normal; text-wrap: balance; font-size: clamp(0.625rem, 3.1vw, 0.75rem); }\n[data-receipt-module] .cv-rcpt-circle--not_checked .cv-rcpt-circle__name, [data-receipt-module] .cv-rcpt-circle--fact .cv-rcpt-circle__name { color: var(--cv-color-text-muted); font-weight: 500; }\n[data-receipt-module] .cv-rcpt-tip { background: var(--cv-color-surface-sunken); border-radius: var(--cv-radius); padding: 0.5rem 0.75rem; }\n[data-receipt-module] .cv-rcpt-tip[hidden] { display: none; }\n[data-receipt-module] .cv-rcpt-tip p { margin: 0 0 0.25rem; }\n[data-receipt-module] .cv-rcpt-step { border-left: 3px solid var(--cv-color-border); padding-left: 0.625rem; }\n[data-receipt-module] li.cv-rcpt-step[data-held] { padding-top: 0.4rem; padding-bottom: 0.4rem; overflow-wrap: anywhere; }\n[data-receipt-module] li.cv-rcpt-step[data-held] p { margin: 0.15rem 0; }\n[data-receipt-module] li.cv-rcpt-step[data-held] .cv-rcpt-step__time { display: block; }\n[data-receipt-module] .cv-rcpt-step--holder { border-left-color: var(--cv-color-info-fg); }\n[data-receipt-module] .cv-rcpt-step--other { border-left-color: var(--cv-color-caution-fg); }\n[data-receipt-module] .cv-rcpt-step--adjudicator { border-left-color: var(--cv-color-judged-fg); }\n[data-receipt-module] .cv-rcpt-step__text { display: grid; gap: 0; min-width: 0; }\n[data-receipt-module] .cv-rcpt-step__who { font-size: var(--cv-font-size-sm); font-weight: 400; color: var(--cv-color-text-muted); }\n[data-receipt-module] .cv-rcpt-proof__details { display: block; }\n[data-receipt-module] .cv-rcpt-proof__summary { display: grid; grid-template-columns: 1.25rem minmax(0, 1fr); gap: 0.5rem; cursor: pointer; list-style: none; }\n[data-receipt-module] .cv-rcpt-proof__summary::-webkit-details-marker { display: none; }\n[data-receipt-module] .cv-rcpt-proof__static { display: grid; grid-template-columns: 1.25rem minmax(0, 1fr); gap: 0.5rem; }\n[data-receipt-module] .cv-rcpt-proof__more { padding: 0.25rem 0 0 1.75rem; }\n[data-receipt-module] .cv-rcpt-proof__row { border-top: 1px solid var(--cv-color-border); padding-top: 0.5rem; }\n[data-receipt-module] .cv-rcpt-proof__row { display: block; }\n[data-receipt-module] .cv-rcpt-pill--zero { background: var(--cv-color-neutral-bg); color: var(--cv-color-text-muted); }\n\n/* Rows after the trust list (v14/v11): the sealed records, challenging a ruling, sharing the deal, and the adjudicator and money disclosure (#691). */\n[data-receipt-module] .cv-rcpt-more-row { border-top: 1px solid var(--cv-color-border); padding: 0.5rem 0; }\n[data-receipt-module] .cv-rcpt-more-row__summary { display: grid; grid-template-columns: 1.25rem minmax(0, 1fr); gap: 0.5rem; cursor: pointer; list-style: none; }\n[data-receipt-module] .cv-rcpt-more-row__summary::-webkit-details-marker { display: none; }\n[data-receipt-module] .cv-rcpt-more-row__mark { text-align: center; color: var(--cv-color-text-muted); font-weight: 700; }\n[data-receipt-module] .cv-rcpt-more-row > .cv-rcpt-proof__more { padding-left: 1.75rem; overflow-x: auto; }\n[data-receipt-module] .cv-rcpt-disclosure { margin: 0.5rem 0 0; font-size: var(--cv-font-size-sm); color: var(--cv-color-text-muted); }\n[data-receipt-module] .cv-rcpt-command { margin: 0.25rem 0; white-space: pre-wrap; overflow-wrap: anywhere; }\n/* A key's tail (\"…ebd4\") is one word: the line breaks before it, never between the ellipsis and its digits. */\n/* The witness's name carries its domain: \"(<domain>)\" stays whole, sized to fit a 320 px window (#689). */\n[data-receipt-module] [data-witness-mention] { font-size: min(1em, 3.6vw); overflow-wrap: normal; word-break: normal; }\n/* An opened step (v14/v11): a plain line, the Sealed words box, then the record line (#691). */\n[data-receipt-module] [data-terms-pack] { margin: 0.25rem 0; font-size: var(--cv-font-size-sm); color: var(--cv-color-text-muted); overflow-wrap: anywhere; }\n[data-receipt-module] .cv-rcpt-step__explain { margin: 0.25rem 0; font-size: var(--cv-font-size-sm); color: var(--cv-color-text-muted); }\n[data-receipt-module] .cv-rcpt-step__ruling { margin: 0.25rem 0; }\n[data-receipt-module] .cv-rcpt-forum-code { display: inline-block; max-width: 100%; overflow-x: auto; white-space: nowrap; vertical-align: bottom; font-size: var(--cv-font-size-sm); color: var(--cv-color-text-muted); }\n[data-receipt-module] .cv-rcpt-sealed { background: var(--cv-color-surface-sunken); border-radius: var(--cv-radius); padding: 0.5rem 0.75rem; margin: 0.375rem 0; }\n[data-receipt-module] .cv-rcpt-sealed__label, [data-receipt-module] .cv-rcpt-record__label { font-size: 0.6875rem; letter-spacing: 0.06em; text-transform: uppercase; color: var(--cv-color-text-muted); font-weight: 600; }\n[data-receipt-module] .cv-rcpt-record { margin: 0.25rem 0 0; font-size: var(--cv-font-size-sm); color: var(--cv-color-text-muted); overflow-wrap: anywhere; }\n[data-receipt-module] .cv-rcpt-halves { list-style: none; margin: 0.375rem 0; padding: 0; display: grid; gap: 0.25rem; font-size: var(--cv-font-size-sm); }\n/* One column of text beside the mark: the line's words and its \"Reported, not checked here\" wrap as one sentence (#4039). */\n[data-receipt-module] .cv-rcpt-halfcheck { padding-left: 1.5rem; text-indent: -1.5rem; }\n[data-receipt-module] .cv-rcpt-halfcheck > .cv-rcpt-mark { display: inline-block; width: 1.5rem; text-indent: 0; }\n/* A number and its unit stay together: an amount never splits across lines (Payment tile at 393 px). */\n[data-receipt-module] .cv-rcpt-card__value [data-fmt=\"amount\"] { white-space: nowrap; }\n\n/* The other side's half as a page of its own (#708): hidden until its link is the target, then it fills the screen. */\n[data-receipt-module] .cv-rcpt-halflink { display: inline-block; margin-top: 0.5rem; font-weight: 600; }\n[data-receipt-module] .cv-rcpt-half > .cv-rcpt-halflink { display: block; width: fit-content; margin-top: 0; }\n[data-receipt-module] .cv-rcpt-halfpage { display: none; }\n[data-receipt-module] .cv-rcpt-halfpage:target { display: block; position: fixed; inset: 0; z-index: 30; overflow: auto; padding: 1rem; background: var(--cv-color-paper); }\n[data-receipt-module] .cv-rcpt-halfback { display: inline-block; margin-bottom: 0.75rem; font-weight: 600; }\n\n/* Layout of v14 (#691): chevrons on every opening row, an icon on each step, who each color is, the ruling's tint, one chip for what held. */\n[data-receipt-module] .cv-rcpt-proof__summary, [data-receipt-module] .cv-rcpt-more-row__summary { grid-template-columns: 1.25rem minmax(0, 1fr) auto; align-items: start; }\n[data-receipt-module] .cv-rcpt-proof__summary::after, [data-receipt-module] .cv-rcpt-more-row__summary::after, [data-receipt-module] .cv-rcpt-step > details > summary::after { content: \"\\203A\"; content: \"\\203A\" / \"\"; color: var(--cv-color-text-muted); font-size: 1.25rem; line-height: 1; transition: transform 0.15s; }\n[data-receipt-module] details[open] > summary::after { transform: rotate(90deg); }\n[data-receipt-module] .cv-rcpt-step__icon { font-size: 1.125rem; line-height: 1; }\n[data-receipt-module] .cv-rcpt-step--ruling { background: var(--cv-color-judged-bg); border-radius: var(--cv-radius); }\n[data-receipt-module] .cv-rcpt-legend { list-style: none; margin: 0.25rem 0 0.5rem; padding: 0; display: flex; flex-wrap: wrap; gap: 0.25rem 0.75rem; font-size: var(--cv-font-size-sm); }\n[data-receipt-module] .cv-rcpt-legend__item { display: inline-flex; gap: 0.375rem; align-items: center; }\n[data-receipt-module] .cv-rcpt-legend__dot { width: 0.625rem; height: 0.625rem; border-radius: 50%; background: var(--cv-color-border); }\n[data-receipt-module] .cv-rcpt-legend__item--holder .cv-rcpt-legend__dot { background: var(--cv-color-info-fg); }\n[data-receipt-module] .cv-rcpt-legend__item--other .cv-rcpt-legend__dot { background: var(--cv-color-caution-fg); }\n[data-receipt-module] .cv-rcpt-legend__item--adjudicator .cv-rcpt-legend__dot { background: var(--cv-color-judged-fg); }\n[data-receipt-module] .cv-rcpt-pill__also { font-weight: 600; }\n\n/* v3 look (#713 step 1): tokens only. The tile grid is two columns inside one hairline card, the Item tile spans its row, buttons are pills,\n   and the keyboard focus ring is the library's. No markup changes. */\n[data-receipt-module] .cv-rcpt-tiles[data-surface=\"tiles\"] { gap: 0; border: 1px solid var(--cv-color-border); border-radius: var(--cv-radius-card); overflow: hidden; background: var(--cv-color-surface); }\n[data-receipt-module] .cv-rcpt-tiles[data-surface=\"tiles\"] > .cv-rcpt-card { background: transparent; border-radius: 0; box-shadow: inset -1px -1px 0 var(--cv-color-border); }\n[data-receipt-module] .cv-rcpt-tiles[data-surface=\"tiles\"] > .cv-rcpt-card[data-tile=\"item\"] { grid-column: 1 / -1; }\n[data-receipt-module] a:focus-visible, [data-receipt-module] button:focus-visible, [data-receipt-module] summary:focus-visible { outline: none; box-shadow: var(--cv-focus-ring); border-radius: var(--cv-radius-chip); }\n\n/* One \"opens here\" signal (#713 step 2): a trailing chevron on every row that opens in place (stamps, steps, check rows,\n   records, Technical details), turned down when open; the browser's own triangle is gone. A link that goes elsewhere is an\n   underlined arrow link. A chip only tells: no chevron, no arrow, no hover. Scoped to the x-deal-v1 deal receipt: the older\n   receipt modules are held equal to their frozen Python twins (js-tests/receipt_module_slot). */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] summary { list-style: none; cursor: pointer; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] summary::-webkit-details-marker { display: none; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-drilldown > summary, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-id > summary { display: flex; align-items: center; justify-content: space-between; gap: 0.5rem; min-height: 3rem; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-drilldown > summary::after, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-id > summary::after, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circle__name::after { content: \"\\203A\"; content: \"\\203A\" / \"\"; color: var(--cv-color-text-muted); font-size: 1.25rem; line-height: 1; font-weight: 400; margin-left: 0.25rem; }\n/* The chevron adds no height to a badge's name, so a name that wraps starts level with one that does not (#1421). */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circle__name::after { line-height: 0; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circle__button[aria-expanded=\"true\"] .cv-rcpt-circle__name::after { display: inline-block; transform: rotate(90deg); }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-halflink, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-halfback, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] a[data-cites-core] { text-decoration: underline; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-halflink::after, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] a[data-cites-core]::after { content: \"\\00a0\\2192\"; content: \"\\00a0\\2192\" / \"\"; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-halfback::before { content: \"\\2190\\00a0\"; content: \"\\2190\\00a0\" / \"\"; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-tag, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-pill, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-badge, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-chip { cursor: default; }\n\n/* Stamps on a line (#713 step 3): 56px discs, a line from one disc's centre to the next behind them (the discs are opaque, so it\n   shows only between them), solid up to the last stamp reached and dashed after, and the state word under the name. */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circles .cv-rcpt-badges { gap: min(0.5rem, 2.5vw); }\n/* Two stamps (a copy signed by the agent only has no both-sides stamp) sit in two columns, centred, not in two of three (#4442). */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circles .cv-rcpt-badges:has(> :nth-child(2):last-child) { grid-template-columns: repeat(2, minmax(0, 1fr)); }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circle { position: relative; }\n/* A label that says what a copy lacks runs to several lines: the three stamps then share their rows, so the second lines stay level (#4394). */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circles .cv-rcpt-badges:has(> [data-long-label]) > .cv-rcpt-circle, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circles .cv-rcpt-badges:has(> [data-long-label]) .cv-rcpt-circle__button { display: grid; grid-row: span 3; grid-template-rows: subgrid; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circles .cv-rcpt-badges:has(> [data-long-label]) .cv-rcpt-circle__button { row-gap: 0.25rem; align-items: start; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circle__button { position: relative; z-index: 1; grid-template-columns: minmax(0, 1fr); }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circle__name, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circle__name + .cv-rcpt-sr { justify-self: center; text-align: center; max-width: 100%; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circle__disc { width: min(3.5rem, 18vw); height: min(3.5rem, 18vw); background: var(--cv-color-surface); }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circle--passed .cv-rcpt-circle__disc { background: var(--cv-color-positive-bg); }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circle--failed .cv-rcpt-circle__disc { background: var(--cv-color-negative-bg); }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circle + .cv-rcpt-circle::before { content: \"\"; position: absolute; top: calc(min(3.5rem, 18vw) / 2 + 0.25rem - 1px); left: calc(-50% - 0.5rem); width: calc(100% + 0.5rem); border-top: 2px dashed var(--cv-color-border); z-index: 0; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circle + .cv-rcpt-circle.cv-rcpt-circle--joined::before { border-top-style: solid; border-top-color: var(--cv-color-text-muted); }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circle__name + .cv-rcpt-sr { position: static; width: auto; height: auto; margin: 0; overflow: visible; clip: auto; clip-path: none; white-space: normal; overflow-wrap: normal; word-break: normal; hyphens: manual; font-size: 0.6875rem; line-height: 1.2; color: var(--cv-color-text-muted); font-weight: 400; max-width: 100%; }\n/* The Due and dispute dates sit side by side only while each has room for a date (#1361: at a 24px root font two across left\n   a date four lines). Side by side, label and value (its note with it) share rows, so a label that wraps does not drop one value (#1361). */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-tiles[data-surface=\"tiles\"] { grid-template-columns: repeat(auto-fit, minmax(min(100%, max(8.5rem, 40%)), 1fr)); }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-tiles[data-surface=\"tiles\"] > .cv-rcpt-card { display: grid; grid-row: span 2; grid-template-rows: subgrid; row-gap: 0; align-content: start; }\n/* The fact line under a circle (\"No countersignature\", #1292) is the size of the captions beside it (#1361). It may use the button's side padding; it wraps between words, and its longest word only at the break the page gives it. */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circle__name + .cv-rcpt-sr[data-fact-words] { overflow-wrap: normal; word-break: normal; hyphens: manual; margin-inline: -0.25rem; max-width: calc(100% + 0.5rem); }\n/* The fact word is not broken (\"No counter / signature\" at 393 px, release set 7 hand run); only where a third of the window is too narrow for it whole (under 300 px: from there up the word stands whole on its own line) may it be split, between \"counter\" and \"signature\". */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] [data-fact-words] .cv-word { display: inline-block; max-width: 100%; }\n/* A wide screen needs no line-break points in the composition tables: with them a table\n   column can narrow and take a line the Python page does not (actionstate#2802). */\n@media (min-width: 900px) { [data-composition] wbr { display: none; } }\n[data-receipt-module] .cv-flag { white-space: nowrap; }\n/* A command and a field name break between words, or after \"_\" and \".\"; inside a word only where one part is wider than its box (#2802). */\n[data-receipt-module] :is(.cv-rcpt-command, .cv-rcpt-command code, [data-derive]) { word-break: normal; overflow-wrap: anywhere; }\n/* On the narrowest screens the circles use the card's side padding, so \"Countersigned\" fits its column and the row stays centred. */\n@media (max-width: 379px) {\n  [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circles .cv-rcpt-badges { margin-inline: -0.75rem; column-gap: 0; }\n  [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circles .cv-rcpt-circle + .cv-rcpt-circle::before { left: -50%; width: 100%; }\n}\n/* Where three columns are too narrow for their words at the reader's own font size (#1314), the circles stack, at full text size. */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circles { container-type: inline-size; }\n@container (max-width: 15rem) {\n  [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circles .cv-rcpt-badges, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circles .cv-rcpt-badges:has(> :nth-child(2):last-child) { grid-template-columns: minmax(0, 1fr); }\n  [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circle + .cv-rcpt-circle::before { display: none; }\n  [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circles .cv-rcpt-circle__name { font-size: var(--cv-font-size-sm); }\n}\n\n/* A timeline rail through the who-marks (#713 step 4): the step's icon is its mark (filled for you, outlined for the other\n   side, violet for the adjudicator, dashed for a signer the copy cannot place), with no step number; one rail segment per step\n   runs from its mark's centre to the next one's, so it stays true when a title wraps or a drawer is open. */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step { border: 0; padding-left: 0; position: relative; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step summary { grid-template-columns: 2rem minmax(0, 1fr) auto auto; gap: 0.75rem; align-items: start; padding: 0.5rem 0; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step__icon { grid-column: 1; grid-row: 1; box-sizing: border-box; width: 2rem; height: 2rem; border-radius: 50%; display: grid; place-items: center; border: 2px solid var(--cv-color-text); background: var(--cv-color-surface); font-size: 1rem; position: relative; z-index: 1; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step__icon { font-size: 0.8125rem; font-weight: 700; line-height: 1; color: var(--cv-color-text); }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step--holder .cv-rcpt-step__icon { background: var(--cv-color-text); color: var(--cv-color-surface); }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step--joint .cv-rcpt-step__icon { border-color: var(--cv-color-action-bg); background: color-mix(in srgb, var(--cv-color-action-bg) 22%, var(--cv-color-surface)); color: var(--cv-color-text); font-size: 1.125rem; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step--adjudicator .cv-rcpt-step__icon { border-color: var(--cv-color-judged-fg); background: var(--cv-color-judged-bg); color: var(--cv-color-judged-fg); }\n/* The ruling step's tint reaches 0.75rem left of its icon, as far as it reaches right of the step's content, so the tint sits evenly in its card and the round icon sits inside it, not on its edge (#989, #829); a shadow takes no room, so the rail and the marks stay where they are. */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step--ruling { box-shadow: -0.75rem 0 0 var(--cv-color-judged-bg); }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step--unknown .cv-rcpt-step__icon, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step--withheld .cv-rcpt-step__icon { border-style: dashed; border-color: var(--cv-color-text-muted); }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step:not(:last-child)::before { content: \"\"; position: absolute; left: 1rem; top: 1.5rem; bottom: -1.5rem; width: 2px; margin-left: -1px; background: var(--cv-color-border); z-index: 0; }\n/* A paused order's two entries carry no icon: they keep the gutter the other steps' words keep, so the rail passes beside them (#3210). */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] li.cv-rcpt-step[data-held] { padding-left: 2.75rem; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step__drawer { padding-left: 2.75rem; }\n/* An opened step's rows and boxes (#986, #1488 V5): the summary row's time and chevron end where every other receipt row ends, so the steps' chevron\n   lines up with the Checks and Next rows'. The Sealed words and Record boxes end 0.75rem (the Sealed words box's own inner padding) before the step's\n   right edge, which is that same edge on an ordinary step; the ruling step's tint reaches 0.75rem past it (as far as it reaches left of the icon, so the tint sits evenly in the card, #829 hand run F1), so its boxes (no inset of their own) and its\n   chevron still end 0.75rem before the tint's edge; the left keeps the rail's gutter above. The record line is one line of text:\n   the shared rule at the top makes .cv-rcpt-record a grid, which put each part and each \"·\" on a row of its own. A separator never\n   breaks from its neighbours, so a wrapped line at a phone width neither starts nor ends with a \"·\". */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step__drawer { padding-right: 0.75rem; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step--ruling { margin-right: -0.75rem; padding-right: 0.75rem; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step--ruling .cv-rcpt-step__drawer { padding-right: 0; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step__drawer .cv-rcpt-record { display: block; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step__drawer .cv-rcpt-record [data-key=\"deal.sep.dot\"] { white-space: nowrap; }\n@media (max-width: 720px) {\n  [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step summary { grid-template-columns: 2rem minmax(0, 1fr) auto; }\n  [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step__time { grid-column: 2; grid-row: 2; }\n  [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step > details > summary::after { grid-column: 3; grid-row: 1; }\n  /* the drawer keeps the rail's gutter at a phone width too: the rail runs through an open step */\n  [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step__drawer { padding-left: 2.75rem; }\n}\n\n/* Checks (#713 step 5): the passed rows fold into one row that opens to them; the rows that did not pass stay rows. The provider receipt's trust\n   section draws the same rows (#832). */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-proof__fold, [data-receipt-module=\"capsuleviewer.receipt.provider/v0\"] .cv-rcpt-proof__fold { border-top: 1px solid var(--cv-color-border); padding-top: 0.5rem; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-proof--folded, [data-receipt-module=\"capsuleviewer.receipt.provider/v0\"] .cv-rcpt-proof--folded { margin-top: 0.5rem; padding-left: 1.75rem; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-proof__head, [data-receipt-module=\"capsuleviewer.receipt.provider/v0\"] .cv-rcpt-proof__head { display: grid; grid-template-columns: 1.25rem minmax(0, 1fr); gap: 0.5rem; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-proof__fold > details > summary, [data-receipt-module=\"capsuleviewer.receipt.provider/v0\"] .cv-rcpt-proof__fold > details > summary { grid-template-columns: minmax(0, 1fr) auto; }\n\n/* No paper band behind the cards, and the header block inset like a card (#873). The receipt root used to paint --cv-color-paper, which covered only the\n   module: a band that started under the verification pill the outer page draws and stopped above the pill it draws after, while the page around it kept\n   the host's own background, so the header block read as a misplaced box. Every receipt root now paints nothing (kit.css's .cv-kit would otherwise paint the surface colour, white in light, a band on a grey chrome page): the header, the as-of line and the cards sit on\n   the page's own background, whatever scheme the host declares, and the white cards keep their border and shadow. The header, the as-of line and the closing line under the cards are\n   inset by the card's own horizontal padding (1rem) plus its 1px border, so their text starts where the card's text does. The verification bars\n   belong to the outer page and a module may not restyle them (the frame check in evidence-graph-view.ts), so they are left alone. History keeps its\n   own paper (history-view.ts). */\n[data-receipt-module] { background: transparent; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-header, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-asof, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-closing { padding-inline: calc(1rem + 1px); }\n/* Link ink (#713 step 6): a link is slate ink with an underline, never the browser's blue. */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] a { color: var(--cv-color-link); text-decoration: underline; text-underline-offset: 0.15em; }\n[data-receipt-module] .cv-rcpt-halfcard { max-width: 40rem; margin: 0 auto; }\n\n/* The v0 header and plain lines inset like a tile (#895). On the seller, provider and unilateral receipts the first card is the metric tiles, whose\n   text starts inside the tile's 1px border and its --cv-space-3 padding, while the title and the plain lines around the tiles sat on the column edge,\n   13px to the left of it. Those lines take the tile's inset, as the deal receipt's header takes its card's (#873); the private banner, a tinted line\n   with no padding of its own, takes it as padding, so its tint still starts at the column edge with the tiles and its text where theirs does. The\n   tiles, the halves and a drill-down keep their own padding. The bilateral receipt's first card is a plain section on the column edge, so its lines\n   already share that edge and are left alone. */\n:is([data-receipt-module=\"capsuleviewer.receipt.seller/v0\"], [data-receipt-module=\"capsuleviewer.receipt.provider/v0\"], [data-receipt-module=\"capsuleviewer.receipt.unilateral/v0\"]) [data-level=\"L0\"] > :is(h2, p),\n:is([data-receipt-module=\"capsuleviewer.receipt.seller/v0\"], [data-receipt-module=\"capsuleviewer.receipt.provider/v0\"], [data-receipt-module=\"capsuleviewer.receipt.unilateral/v0\"]) [data-level=\"L0\"] > :is([data-headline], .cv-provider-receipt) > p { padding-inline: calc(var(--cv-space-3) + 1px); }\n\n/* One page background behind the bilateral cards (#896). Each half painted its tone's fill (info for ours, caution for theirs) behind its party's\n   section and tiles: a tinted band between the page and the cards. A half now paints nothing and keeps its tone's border and its label, so ours and\n   theirs still read apart. The missing half, which holds only its label and a line and no card, keeps its neutral box. */\n[data-receipt-module] .cv-half--ours, [data-receipt-module] .cv-half--theirs { background: transparent; }\n\n/*\n * The deal receipt is one narrow centred card (#814 items 1, 2, 5; the v3 targets 9252f308 and 3a033fce): the header line, the seal and\n * verdict, the tiles, the stamps, What happened, Checks, Next and the closing line sit in one bordered card, separated by hairlines, and\n * Technical details is its last row. Scoped to the deal surface, so no other receipt's panels change.\n */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] { --cv-rcpt-card-width: 37.5rem; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt[data-receipt-surface=\"v1\"] { gap: 0; max-width: var(--cv-rcpt-card-width); margin: 0 auto; background: var(--cv-color-surface); border: 1px solid var(--cv-color-border); border-radius: var(--cv-radius-card); }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] :is([data-receipt-surface=\"v1\"], [data-receipt-surface=\"v1\"] > [data-block]) > .cv-rcpt-panel { background: transparent; border: 0; border-radius: 0; box-shadow: none; padding: 1rem 1.25rem; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] :is([data-receipt-surface=\"v1\"], [data-receipt-surface=\"v1\"] > [data-block]) > .cv-rcpt-panel:not(.cv-rcpt-card-top) { border-top: 1px solid var(--cv-color-border); }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] :is([data-receipt-surface=\"v1\"], [data-receipt-surface=\"v1\"] > [data-block]) > .cv-rcpt-header { padding: 0.625rem 1.25rem; border-bottom: 1px solid var(--cv-color-border); }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] :is([data-receipt-surface=\"v1\"], [data-receipt-surface=\"v1\"] > [data-block]) > .cv-rcpt-header .cv-rcpt-tags { min-width: 0; flex: 1 1 auto; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] :is([data-receipt-surface=\"v1\"], [data-receipt-surface=\"v1\"] > [data-block]) > .cv-rcpt-header .cv-rcpt-tag { flex: none; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] :is([data-receipt-surface=\"v1\"], [data-receipt-surface=\"v1\"] > [data-block]) > .cv-rcpt-asof { padding: 0.5rem 1.25rem 0; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] :is([data-receipt-surface=\"v1\"], [data-receipt-surface=\"v1\"] > [data-block]) > .cv-rcpt-closing { padding: 0.75rem 1.25rem; border-top: 1px solid var(--cv-color-border); }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] [data-receipt-surface=\"v1\"] .cv-rcpt-seller { display: block; font-size: var(--cv-font-size-sm); font-weight: 400; color: var(--cv-color-text-muted); overflow-wrap: anywhere; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] [data-receipt-surface=\"v1\"] .cv-rcpt-seller__name { font-size: inherit; font-weight: 400; color: var(--cv-color-text); }\n/* The seal is large and centred above a centred headline, then the one line under it. */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-hero { display: block; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-top { flex-direction: column; text-align: center; gap: 0.5rem; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-top .cv-rcpt-seal { width: 96px; height: 96px; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-topline { min-width: 0; }\n/* The page's headings, headline, tile values and button are monospace (#814 item 5), from the system's own stack. */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-h, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-headline, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-card__value, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-button { font-family: var(--cv-font-mono); }\n/* The tiles sit in a hairline box, value first. */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-tiles:has(> [data-tile=\"item\"]) > .cv-rcpt-card:last-child:nth-child(even), [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-tiles:not(:has(> [data-tile=\"item\"])) > .cv-rcpt-card:last-child:nth-child(odd) { grid-column: 1 / -1; }\n/* The card is narrow on every width, so a step keeps the phone layout: its time under its title, the chevron at the right. */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step summary { grid-template-columns: 2rem minmax(0, 1fr) auto; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step__time { grid-column: 2; grid-row: 2; white-space: normal; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step > details > summary::after { grid-column: 3; grid-row: 1; }\n/* Technical details is the card's last row: the same width, joined to the card's bottom edge. */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] [data-level=\"L2\"] { max-width: var(--cv-rcpt-card-width); margin: 0 auto; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] [data-level=\"L2\"] > .cv-drilldown, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] [data-level=\"L2\"] > details { margin: -1px 0 0; border-top-color: var(--cv-color-border); border-radius: 0 0 var(--cv-radius-card) var(--cv-radius-card); }\n/* Its title and chevron line up with the rows above (#1420). */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] [data-level=\"L2\"] > .cv-drilldown > summary, [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] [data-level=\"L2\"] > details > summary { padding-inline: 1.25rem; }\n/* Save proof is a compact pill with its line beside it (the targets' Next block); the line wraps under it on a narrow page. */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-action { display: flex; flex-wrap: wrap; align-items: center; gap: 0.5rem 0.75rem; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-action .cv-rcpt-button { padding: 0.375rem 1rem; }\n/* An opened step (#826): the Sealed words box is two columns, label then value, on a phone too; the record line is one wrapping row whose last\n   part, whether the full words are in this copy, is a pill. */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step__drawer .cv-rcpt-field { grid-template-columns: minmax(4.5rem, 0.8fr) minmax(0, 1.2fr); gap: 0.5rem; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step__drawer .cv-rcpt-field dt { font-size: var(--cv-font-size-sm); }\n/* The Sealed words block puts each value under its name where two columns leave the value no room (#1352: at a 24px root\n   font in a 320px window the value's column was 0px wide, one character to a line). */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-sealed { container-type: inline-size; }\n@container (max-width: 11rem) {\n  [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-step__drawer .cv-rcpt-sealed .cv-rcpt-field { grid-template-columns: minmax(0, 1fr); gap: 0; }\n}\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-record__pill { display: inline-block; max-width: 100%; border-radius: var(--cv-radius-pill); padding: 0 0.5rem; margin-inline-start: 0.25rem; background: var(--cv-color-neutral-bg); color: var(--cv-color-neutral-fg); font-size: 0.75rem; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-record__pill [data-key=\"deal.sep.dot\"] { display: none; }\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-record__pill[data-record-words=\"altered\"] { color: var(--cv-color-negative-fg); }\n/* The card's lower corners are square: Technical details, drawn right under it, is the card's own last row and rounds the whole card's foot. */\n[data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt[data-receipt-surface=\"v1\"] { border-bottom-left-radius: 0; border-bottom-right-radius: 0; }\n\n/*\n * Two stacked halves (the bilateral receipt's ours and theirs) are two blocks of the page and sit one\n * block step apart, --cv-space-3 (capsule-viewer#1078); kit.css left them at 8px.\n */\n[data-receipt-module] .cv-sides { gap: var(--cv-space-3); }\n\n/*\n * Even space around every divider and control (capsule-viewer#1196). A row under a divider pads itself, so whatever sits above one\n * leaves the same step: a trust list or Save proof before the next row, the fact lines before the trust list's first divider. A\n * panel's last row gives its own bottom padding to the panel's.\n */\n[data-receipt-module] .cv-rcpt-proof + .cv-rcpt-more-row { margin-top: 0.5rem; }\n[data-receipt-module] .cv-rcpt-action + .cv-rcpt-more-row { margin-top: 0.75rem; }\n[data-receipt-module] .cv-rcpt-panel > .cv-rcpt-more-row:last-child { padding-bottom: 0; }\n[data-receipt-module] .cv-rcpt-panel > .cv-rcpt-proof { margin-top: 0.5rem; }\n/* A fold row's mark is the first character of its words: it takes the mark column of the rows around it, so their words line up. */\n[data-receipt-module] .cv-rcpt-proof__fold > details > summary .cv-rcpt-proof__label { padding-inline-start: 1.75rem; text-indent: -1.75rem; }\n[data-receipt-module] .cv-rcpt-proof__fold > details > summary .cv-rcpt-proof__label::first-letter { margin-inline: 0.1875rem 0.4375rem; }\n[data-receipt-module] p + .td-term { margin-top: 0.5rem; }\n[data-receipt-module] .cv-rcpt-panel > :not([data-trust-fact]) + [data-trust-fact] { margin-top: 0.5rem; }\n\n/*\n * The v0 receipts' stacked lines, tiles and boxes were set with no space between them. Siblings of each stack sit one block step\n * apart (--cv-space-3, as the #1078 gap guard holds); a tinted banner and a half pad both their top and bottom.\n */\n:is([data-receipt-module=\"capsuleviewer.receipt.seller/v0\"], [data-receipt-module=\"capsuleviewer.receipt.provider/v0\"], [data-receipt-module=\"capsuleviewer.receipt.unilateral/v0\"], [data-receipt-module=\"capsuleviewer.receipt.bilateral/v0\"]) :is([data-level], [data-headline], .cv-provider-receipt) > * + * { margin-top: var(--cv-space-3); }\n:is([data-receipt-module=\"capsuleviewer.receipt.seller/v0\"], [data-receipt-module=\"capsuleviewer.receipt.provider/v0\"], [data-receipt-module=\"capsuleviewer.receipt.unilateral/v0\"], [data-receipt-module=\"capsuleviewer.receipt.bilateral/v0\"]) [data-banner=\"private\"] { padding-block: var(--cv-space-2); }\n[data-receipt-module=\"capsuleviewer.receipt.bilateral/v0\"] [data-banner=\"private\"] { padding-inline: var(--cv-space-3); }\n[data-receipt-module] .cv-half { padding-block: var(--cv-space-3); }\n/* The next level starts one step under the one above it. */\n:is([data-receipt-module=\"capsuleviewer.receipt.seller/v0\"], [data-receipt-module=\"capsuleviewer.receipt.provider/v0\"], [data-receipt-module=\"capsuleviewer.receipt.unilateral/v0\"], [data-receipt-module=\"capsuleviewer.receipt.bilateral/v0\"]) :is([data-level=\"L1\"], [data-level=\"L2\"]) { margin-top: var(--cv-space-3); }\n\n/*\n * A block of the shared page skeleton (ts/src/page-skeleton.json, capsule-viewer#1282) is a wrapper that adds no box: the card's\n * rules above read through it, and the layout is the one the unwrapped children had.\n */\n[data-receipt-module] [data-block]:not([data-level]) { display: contents; }\n/* Three stamps side by side on a phone: each name keeps room for two lines, so one that wraps does not drop its second line\n   below the others' (#2909). Narrower than 15rem the circles stack. */\n@container (min-width: 15rem) and (max-width: 24rem) {\n  [data-receipt-module=\"capsuleviewer.receipt.deal/v1\"] .cv-rcpt-circles .cv-rcpt-circle__name { min-height: 2lh; }\n}\n/* On the narrowest screens a record column is as wide as its longest word; a provider's command stays on its one line. */\n@media (max-width: 360px) {\n  [data-receipt-module] .td-recs.td-deal .td-head, [data-receipt-module] .td-recs.td-deal .td-rec>summary { grid-template-columns: minmax(0,1.3fr) minmax(min-content,1fr) minmax(min-content,.9fr) 14px; }\n}\n[data-receipt-module=\"capsuleviewer.receipt.provider/v0\"] [data-technical-details] .cv-rcpt-command wbr { display: none; }\n/* A record column's word stays whole (#2802). */\n[data-receipt-module] :is(.td-head > *, .td-cov, .td-cov *) { overflow-wrap: break-word; word-break: normal; }\n/* From 900 px a table's column headings, and the short values of a table with six columns or more, wrap between words,\n   so a column is as wide as its longest word and no wider (#2802). A hash in a narrower table still breaks anywhere. */\n@media (min-width: 900px) {\n  [data-receipt-module] .cv-table th,\n  [data-receipt-module] .cv-table tr > :first-child:nth-last-child(n+6),\n  [data-receipt-module] .cv-table tr > :first-child:nth-last-child(n+6) ~ *,\n  [data-receipt-module] .cv-table th *,\n  [data-receipt-module] .cv-table tr > :first-child:nth-last-child(n+6) *,\n  [data-receipt-module] .cv-table tr > :first-child:nth-last-child(n+6) ~ * * { overflow-wrap: break-word; word-break: normal; }\n}\n"; // @generated RECEIPT_CSS
  // The seller copy's bundle extension kind (capsule_viewer.receipt_slot.SELLER_KIND).
  var SELLER_KIND = "x-deal-seller/v0"; // @generated SELLER_KIND

  var EXTENSION = "x-deal-v0";
  // The v1 deal profile's extension and sealed report (evidencebook
  // docs/design/461-deal-profile.md, section 9). A v1 page reads this and never x-deal-v0.
  var EXTENSION_V1 = "x-deal-v1";
  // Where capsulectl carries a copy's report when it is on no log (capsule-cli#294).
  var STANDALONE_EXTENSION = "x-deal-report/v0";
  var COMPOSED_KIND = "composed/v1";
  var REPORT_TYPE = "deal_report";
  var REPORT_ACTION_ID = "capsulectl-deal-report";
  var ACCEPTANCE_KIND = "counterparty-acceptance-observation";
  var DEPTHS = ["L0", "L1", "L2"];
  var SHARED_AUDIENCES = ["counterparty", "adjudicator"];
  var MAX_SAFE = 9007199254740991;
  var VERIFIER = "the page's verifier (agent-action-capsule)";

  var SECTION_BY_RECORD_TYPE = {
    baseline: "authorized", check: "proposed", verdict: "proposed", approval: "approved",
    action: "acted", claim: "statements", task_authority: "authorized",
  };
  var RECORD_TYPE_BY_TYPED = {
    "proposed-action/v0": "check", "action-evaluation/v0": "verdict", "action-approval/v0": "approval",
    "action-record/v0": "action", "task-authority/v0": "task_authority",
  };
  var SECTION_BY_STEP_KIND = {
    open: "authorized", snapshot: "proposed", check: "proposed", approval: "approved", act: "acted", claim: "statements",
  };
  // A sealed report line that is only an internal kind name (capsulectl's dealShareStepLine falls back to the kind
  // when it has no words for a step, #1290): the page says it in its own words instead and never marks them as sealed
  // text. Any other line, whatever it says, is the producer's and stays as sealed.
  var STEP_KIND_LINES = { task_authority: "step.kind.task_authority", acceptance: "step.kind.acceptance" };
  function kindLine(step) { return step.line && own(STEP_KIND_LINES, step.line) ? STEP_KIND_LINES[step.line] : null; }
  var EXPONENT = {};
  ["BIF", "CLP", "DJF", "GNF", "ISK", "JPY", "KMF", "KRW", "PYG", "RWF", "UGX", "VND", "VUV", "XAF", "XOF", "XPF"].forEach(function (c) { EXPONENT[c] = 0; });
  ["BHD", "IQD", "JOD", "KWD", "LYD", "OMR", "TND"].forEach(function (c) { EXPONENT[c] = 3; });
  EXPONENT.UYI = 0;
  EXPONENT.CLF = EXPONENT.UYW = 4;
  var MERCHANT_ROWS = ["approved", "agent_reported", "charged", "charged_on", "cancel_by", "domains", "key_size"];
  var PROVENANCES = ["seller_observed", "carrier", "buyer_confirmed"];
  var CUTS = { keep: ["keep", "counterparty"], counterparty: ["counterparty"], adjudicator: ["adjudicator"], audit: ["audit"] };
  // sides.CASE_TONE and sides.ACTIONS: a case's tone (never "negative": one
  // side missing is not a finding) and the sentences a holder's page offers.
  var CASE_TONE = { both: "positive", one_sided: "caution", limit: "neutral", not_agreed: "neutral" };
  var ACTIONS = {
    both: ["actions.dispute", "actions.send", "actions.show_theirs"],
    one_sided: ["actions.send", "actions.ask_again"],
    limit: ["actions.send"],
    none: ["actions.send", "actions.ask"],
    not_agreed: ["actions.dispute", "actions.send", "actions.show_theirs"],
  };
  // The kit's closed vocabularies (capsule_viewer.kit.components).
  var DISCLOSURE_STATES = {
    disclosed: ["DISCLOSED", "positive"],
    committed: ["COMMITTED (opening not supplied)", "info"],
    withheld: ["WITHHELD", "caution"],
    not_present: ["NOT PRESENT", "neutral"],
  };
  var VERIFICATION_OUTCOMES = {
    verified: ["Verified", "positive"],
    incomplete: ["Incomplete", "caution"],
    failed: ["Did not verify", "negative"],
    not_checked: ["Not checked", "neutral"],
  };
  // The composition section's words: agent-action-capsule's composition view
  // (capsule_viewer.composed, after ts/src/composed-view.ts).
  var NOT_APPLICABLE = "—";
  // module.py's TEST_RAIL, WITNESS_CHECK, _TIME_MARK, SHORT_HEAD and SHORT_TAIL.
  var TEST_RAIL = "simulated";
  var WITNESS_CHECK = "witnesses";
  var TIME_MARK = "\u0000";
  var SHORT_HEAD = 8, SHORT_TAIL = 4;
  function isRail(f) { return f.name === "rail" && f.kind === "token"; }
  // module.py's _test_money: every rail the steps name is the simulated one, and at least one is named.
  function testMoney(model) {
    var rails = [];
    seq(model.steps).forEach(function (s) { s.facts.forEach(function (f) { if (isRail(f)) rails.push(f); }); });
    return rails.length > 0 && rails.every(function (f) { return f.value === TEST_RAIL; });
  }
  var COMPOSED_SCOPE = "Composition closure covers the declared members only; it is not completeness of participation.";
  var COMPOSED_CUSTODY = "Custody domains are labels declared by whoever composed this block. Identical labels make an agreeing pair " +
    "redundant; distinct labels do not establish that two observers are independent.";

  // ---- JSON as Python reads it ----------------------------------------------
  // The Python twin reads decoded JSON with isinstance checks and Python
  // truthiness; these are the same tests over JavaScript values.

  function own(o, k) { return o !== null && typeof o === "object" && Object.prototype.hasOwnProperty.call(o, k); }
  function isMap(v) { return v !== null && typeof v === "object" && !Array.isArray(v); }
  // A payment reference as recorded: its type, its value and, where it has any, its other members (network, origin, ...).
  function paymentRef(ref) {
    var out = { type: or(str(get(ref, "type")), ""), value: or(str(get(ref, "value")), "") };
    var more = {};
    Object.keys(ref).sort().forEach(function (k) { if (k !== "type" && k !== "value" && typeof get(ref, k) === "string") more[k] = get(ref, k); });
    if (Object.keys(more).length) out.qualifiers = more;
    return out;
  }
  function map(v) { return isMap(v) ? v : {}; }
  function get(o, k) { return own(o, k) ? o[k] : null; }
  function seq(v) { return Array.isArray(v) ? v : []; }
  function str(v) { return typeof v === "string" ? v : null; }
  function int(v) { return typeof v === "number" && Number.isInteger(v) ? v : null; }
  function strings(v) {
    if (typeof v === "string") return [v];
    return Array.isArray(v) ? v.filter(function (x) { return typeof x === "string"; }) : [];
  }
  // Where `strings(v)` found each of its texts in `v`: the pointer suffix of each ("" for a lone string, "/<index>" in a list).
  function stringsAt(v) {
    if (typeof v === "string") return [""];
    var out = [];
    if (Array.isArray(v)) v.forEach(function (x, i) { if (typeof x === "string") out.push("/" + i); });
    return out;
  }
  // Python truthiness of a JSON value.
  function truthy(v) {
    if (v === null || v === undefined || v === false || v === 0 || v === "") return false;
    if (Array.isArray(v)) return v.length > 0;
    if (typeof v === "object") return Object.keys(v).length > 0;
    return true;
  }
  // Python's `a or b`.
  function or(a, b) { return truthy(a) ? a : b; }
  function iter(v) {
    // Python's `for x in v or ()` over a JSON value: an array's items, a
    // string's characters, an object's keys.
    if (!truthy(v)) return [];
    if (Array.isArray(v)) return v;
    if (typeof v === "string") return Array.from(v);
    if (isMap(v)) return Object.keys(v);
    return [];
  }
  // Python's str() of a JSON scalar.
  function pyStr(v) {
    if (v === null || v === undefined) return "None";
    if (v === true) return "True";
    if (v === false) return "False";
    if (typeof v === "string") return v;
    if (typeof v === "number") return Number.isInteger(v) ? String(v) : String(v);
    return JSON.stringify(v);
  }
  // Python's sorted() order of strings: by code point.
  function codepointCompare(a, b) {
    var x = Array.from(a), y = Array.from(b);
    for (var i = 0; i < Math.min(x.length, y.length); i++) {
      var d = x[i].codePointAt(0) - y[i].codePointAt(0);
      if (d !== 0) return d;
    }
    return x.length - y.length;
  }
  function sortedKeys(o) { return Object.keys(o).sort(codepointCompare); }
  function distinct(list) {
    var out = [];
    list.forEach(function (x) { if (out.indexOf(x) < 0) out.push(x); });
    return out;
  }

  function Unavailable(message) { this.name = "ReceiptUnavailable"; this.message = message; }
  Unavailable.prototype = Object.create(Error.prototype);

  // ---- SHA-256 (FIPS 180-4), UTF-8 and JCS, synchronous ----------------------

  var K = [
    0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
    0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
    0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
    0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
    0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
    0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
    0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
    0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
  ];

  function sha256Hex(bytes) {
    var len = bytes.length;
    var padded = new Uint8Array(((len + 9 + 63) >> 6) << 6);
    padded.set(bytes);
    padded[len] = 0x80;
    var bits = len * 8;
    var view = new DataView(padded.buffer);
    view.setUint32(padded.length - 8, Math.floor(bits / 0x100000000));
    view.setUint32(padded.length - 4, bits >>> 0);
    var h = [0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19];
    var w = new Array(64);
    for (var off = 0; off < padded.length; off += 64) {
      for (var i = 0; i < 16; i++) w[i] = view.getUint32(off + i * 4);
      for (i = 16; i < 64; i++) {
        var x = w[i - 15], y = w[i - 2];
        var s0 = ((x >>> 7) | (x << 25)) ^ ((x >>> 18) | (x << 14)) ^ (x >>> 3);
        var s1 = ((y >>> 17) | (y << 15)) ^ ((y >>> 19) | (y << 13)) ^ (y >>> 10);
        w[i] = (w[i - 16] + s0 + w[i - 7] + s1) | 0;
      }
      var a = h[0], b = h[1], c = h[2], d = h[3], e = h[4], f = h[5], g = h[6], k = h[7];
      for (i = 0; i < 64; i++) {
        var S1 = ((e >>> 6) | (e << 26)) ^ ((e >>> 11) | (e << 21)) ^ ((e >>> 25) | (e << 7));
        var t1 = (k + S1 + ((e & f) ^ (~e & g)) + K[i] + w[i]) | 0;
        var S0 = ((a >>> 2) | (a << 30)) ^ ((a >>> 13) | (a << 19)) ^ ((a >>> 22) | (a << 10));
        var t2 = (S0 + ((a & b) ^ (a & c) ^ (b & c))) | 0;
        k = g; g = f; f = e; e = (d + t1) | 0; d = c; c = b; b = a; a = (t1 + t2) | 0;
      }
      h[0] = (h[0] + a) | 0; h[1] = (h[1] + b) | 0; h[2] = (h[2] + c) | 0; h[3] = (h[3] + d) | 0;
      h[4] = (h[4] + e) | 0; h[5] = (h[5] + f) | 0; h[6] = (h[6] + g) | 0; h[7] = (h[7] + k) | 0;
    }
    var out = "";
    for (i = 0; i < 8; i++) out += ("00000000" + (h[i] >>> 0).toString(16)).slice(-8);
    return out;
  }

  function NotCanonical(message) { this.name = "NotCanonical"; this.message = message; }
  NotCanonical.prototype = Object.create(Error.prototype);

  // UTF-8; a lone surrogate has no UTF-8 form and is refused.
  function utf8(s) {
    var out = [];
    for (var i = 0; i < s.length; i++) {
      var c = s.charCodeAt(i);
      if (c >= 0xd800 && c <= 0xdbff && i + 1 < s.length) {
        var d = s.charCodeAt(i + 1);
        if (d >= 0xdc00 && d <= 0xdfff) {
          c = 0x10000 + ((c - 0xd800) << 10) + (d - 0xdc00);
          i++;
        }
      }
      if (c >= 0xd800 && c <= 0xdfff) throw new NotCanonical("a string holds a lone surrogate");
      if (c < 0x80) out.push(c);
      else if (c < 0x800) out.push(0xc0 | (c >> 6), 0x80 | (c & 63));
      else if (c < 0x10000) out.push(0xe0 | (c >> 12), 0x80 | ((c >> 6) & 63), 0x80 | (c & 63));
      else out.push(0xf0 | (c >> 18), 0x80 | ((c >> 12) & 63), 0x80 | ((c >> 6) & 63), 0x80 | (c & 63));
    }
    return new Uint8Array(out);
  }

  function jcsString(s) {
    utf8(s); // refuses a lone surrogate before JSON.stringify would escape it
    return JSON.stringify(s);
  }

  // As capsule_viewer.digest.jcs: null, booleans, strings, safe integers,
  // arrays and objects (members by UTF-16 code units, RFC 8785 3.2.3).
  function jcs(v) {
    if (v === null) return "null";
    if (v === true) return "true";
    if (v === false) return "false";
    if (typeof v === "string") return jcsString(v);
    if (typeof v === "number") {
      if (!Number.isInteger(v)) throw new NotCanonical("a JSON float has no canonical form in this profile");
      if (Math.abs(v) > MAX_SAFE) throw new NotCanonical("integer " + v + " is outside +/-" + MAX_SAFE);
      return String(v);
    }
    if (Array.isArray(v)) return "[" + v.map(jcs).join(",") + "]";
    if (typeof v === "object") {
      return "{" + Object.keys(v).sort().map(function (key) { return jcsString(key) + ":" + jcs(v[key]); }).join(",") + "}";
    }
    throw new NotCanonical(typeof v + " is not a JSON value");
  }

  function digestOf(value) { return sha256Hex(utf8(jcs(value))); }

  // capsule_viewer.digest.record_digest: the digest a typed reference names.
  function recordDigest(payload) {
    try {
      return digestOf(payload);
    } catch (e) {
      if (e instanceof NotCanonical) return null;
      throw e;
    }
  }

  // The presentation contract's text binding (section 7.2,
  // sha256-jcs-nonce256): capsule_viewer.binding.check_opening.
  var HEX64 = /^[0-9a-f]{64}$/;
  function checkOpening(committed, nonce, text) {
    if ((nonce === null || nonce === undefined) && (text === null || text === undefined)) return "committed";
    if (!(typeof committed === "string" && HEX64.test(committed))) return "mismatch";
    if (!(typeof nonce === "string" && HEX64.test(nonce) && typeof text === "string")) return "mismatch";
    var recomputed;
    try {
      recomputed = digestOf({ nonce: nonce, text: text });
    } catch (e) {
      if (e instanceof NotCanonical) return "mismatch";
      throw e;
    }
    return recomputed === committed ? "opened" : "mismatch";
  }

  // ---- the page's verifier: agent-action-capsule's VerifiedBundleContext ------

  function claim(c) {
    var o = map(c);
    return { status: typeof o.status === "string" ? o.status : "", findings: Array.isArray(o.findings) ? o.findings : [] };
  }

  // The runtime's draw gate (agent-action-capsule's bundleDrawable,
  // verification-page.ts): a producer-selected bundle, whose interval coverage
  // is withheld as selection_not_checkable (a Mesh node's receipt), passes on
  // its other checks, as the page's own verdict does (#383); a claim withheld
  // only because the checkpoint was not checked does not stop a page drawing,
  // and such a page reads Incomplete (capsule-viewer#1399); a Bundle the strict
  // checks refuse is never drawn (#1406).
  function producerSelection(v) {
    var coverage = claim(v.intervalCoverage);
    return coverage.status === "withheld" && coverage.findings.indexOf("selection_not_checkable") >= 0;
  }

  function overStatedCheckpoint(c) {
    var read = claim(c);
    return read.status === "withheld" && read.findings.length === 1 && read.findings[0] === "checkpoint_unverified"
      ? { status: "pass", findings: read.findings } : read;
  }

  function bundleDrawable(verification) {
    var v = map(verification);
    var membership = overStatedCheckpoint(v.perRecordMembership);
    var results = map(v.capsuleResults);
    return seq(map(v.strict).refusals).length === 0 &&
      claim(v.graphClosure).status === "pass" &&
      (overStatedCheckpoint(v.intervalCoverage).status === "pass" || producerSelection(v)) &&
      (membership.status === "pass" || (membership.status === "fail" && membership.findings.length > 0 &&
        membership.findings.every(function (f) { return typeof f === "string" && f.indexOf("membership_record_unbound:") === 0; }))) &&
      Object.keys(results).every(function (id) { return map(results[id]).ok === true; }) &&
      seq(v.disclosures).every(function (d) { return map(d).status === "disclosure_match" || map(d).status === "withheld"; });
  }

  var OUTCOME_OF = { pass: "verified", fail: "failed", withheld: "not_checked" };

  // What the page's verifier reported, as the kit's VerificationResult.
  function pageVerification(context) {
    var v = map(map(context).verification);
    var strict = map(map(context).strict);
    var strictClaim = function (name, status) {
      return strict.kindOk === true && seq(strict.claims).map(map).some(function (c) { return c.name === name && c.status === status; });
    };
    var checks = [["graph closure", v.graphClosure], ["interval coverage", v.intervalCoverage], ["per record membership", v.perRecordMembership]]
      .map(function (pair) {
        var c = claim(pair[1]);
        var result = own(OUTCOME_OF, c.status) ? OUTCOME_OF[c.status] : "failed";
        // The closure declaration says nothing beyond its stated depth (AAC disclosure bundle, completeness.closure_depth):
        // at depth 0 no linked record was followed, so the walk passes trivially and is not a check that ran (evidencebook#2502).
        if (pair[0] === "graph closure" && result === "verified" && map(map(map(context).bundle).completeness).closure_depth === 0) result = "not_checked";
        // A proof against a checkpoint nobody checked is not a verified one (capsule-viewer#1398).
        if (result === "verified" && c.findings.indexOf("checkpoint_unverified") >= 0) result = "not_checked";
        // Records that claim no log position have no proof to fail: they are not yet in a checkpoint (agent-action-capsule#913).
        if (result === "failed" && c.findings.length > 0 && c.findings.every(function (f) { return typeof f === "string" && f.indexOf("membership_record_unbound:") === 0; })) result = "not_checked";
        return { name: pair[0], outcome: result, detail: c.findings.map(String).join(", ") };
      });
    // bundleDrawable is the gate for drawing, not the label: a bundle whose checkpoint signature or some record's producer
    // signature failed or was not checked may pass it, and is never labelled "Verified" (capsule-viewer#1398, #1390).
    // A signature left unchecked beside some other failed strict check reads failed too: "none of the checks failed" is not true.
    var withheld = ["checkpoint", "signatures"].filter(function (name) { return strictClaim(name, "withheld"); });
    // A strict INVALID with no refusal is the one a page still draws (records not yet checkpointed): it reads incomplete.
    var signatureFailed = ["checkpoint", "signatures"].some(function (name) { return strictClaim(name, "fail"); }) || (strict.verdict === "INVALID" && seq(strict.refusals).length > 0 && withheld.length > 0);
    var outcome = bundleDrawable(v) && !signatureFailed ? "verified" : "failed";
    var unchecked = outcome === "verified" ? withheld : [];
    // verifier_report._declined_only: capsulectl reads a composition holding a policy_declined
    // refusal INCOMPLETE, which the page's claims do not show, so such a bundle is never
    // "verified" here; the bilateral module still declines unless the refusal's signature
    // verified (missingMember).
    var declined = outcome === "verified" && declinedMember(map(map(context).bundle));
    if (declined) checks.push({ name: "declined member", outcome: "not_checked", detail: "policy_declined" });
    // The one INVALID a page still draws: records that claim no log position under a checkpoint that did not fail (strict
    // refusals are empty, which bundleDrawable read). It reads incomplete, never verified (agent-action-capsule#913).
    var notYet = outcome !== "failed" && strict.kindOk === true && strict.verdict === "INVALID" && seq(strict.refusals).length === 0;
    var unboundCount = 0;
    if (notYet) {
      var unbound = claim(v.perRecordMembership).findings.filter(function (f) { return typeof f === "string" && f.indexOf("membership_record_unbound:") === 0; }).length;
      unboundCount = unbound;
      // Said only of a checkpoint that was checked: where it was not, nothing is known of the records' place (ops u297, u384).
      if (strictClaim("checkpoint", "pass")) checks.push({ name: "records not yet checkpointed", outcome: "not_checked", detail: String(unbound) });
    }
    if (notYet) { outcome = "incomplete"; }
    if (declined || unchecked.length || notYet) outcome = "incomplete";
    // A check this page did not run (interval coverage of a producer selection, the closure walk at closure_depth 0) never
    // sits under a "Verified" headline: the receipt reads Incomplete, as the twin's verification did (evidencebook#2502).
    if (outcome === "verified" && checks.some(function (c) { return c.outcome === "not_checked"; })) outcome = "incomplete";
    // The page's own check ran in full only when the runtime has a strict
    // result: without Ed25519 a producer selection is read on its plain
    // checks alone (agent-action-capsule's buildVerifiedBundleContext).
    // What the strict (Ed25519) checks found, read from their own claims: the producer signatures and the checkpoint signature passed
    // here only when the strict result says "pass" for that claim, never because a strict result exists (agent-action-capsule's
    // check lists mark "producer-signatures" and "checkpoint-signature" as run by the page on exactly these).
    var claimPassed = function (name) { return strictClaim(name, "pass"); };
    // A mesh payment receipt names the checkpoint and signature checks too (Sherlock2, #1356): passed only where
    // the strict result says so, else not checked here.
    if (meshBundle(map(context).bundle)) {
      [["checkpoint", "checkpoint"], ["producer signatures", "signatures"]].forEach(function (pair) {
        // "The log's checkpoint verifies" says more than an earlier form allows; the sentence in the open says what was checked.
        if (pair[1] === "checkpoint" && seq(strict.claims).map(map).some(function (c) { return c.name === "checkpoint" && seq(c.findings).indexOf("checkpoint_earlier_form") >= 0; })) return;
        checks.push({ name: pair[0], outcome: claimPassed(pair[1]) ? "verified" : "not_checked", detail: "" });
      });
    }
    // `not_yet` carries the count and the bundle's record total so a two-sided receipt sums the same records the sentence names (#1551).
    var out = { verifier: VERIFIER, outcome: outcome, checks: checks, records_total: seq(get(map(map(context).bundle), "records")).length, ...(notYet ? { not_yet_checkpointed: true, not_yet: { unbound: unboundCount, total: seq(get(map(map(context).bundle), "records")).length } } : {}), here: map(context).strict !== undefined, strict_pass: { signatures: claimPassed("signatures"), checkpoint: claimPassed("checkpoint") }, strict_fail: { signatures: strictClaim("signatures", "fail") } };
    // A checkpoint in the draft -01 form passes with this finding (agent-action-capsule#1203): checked, and never said
    // to be verified (actionstate#3722).
    var earlier = [claim(v.intervalCoverage), claim(v.perRecordMembership)].concat(seq(strict.claims).map(map))
      .some(function (c) { return seq(c.findings).indexOf("checkpoint_earlier_form") >= 0; });
    if (earlier && outcome !== "failed") out.earlier_form = true;
    // The witness check ran only where the strict result checked a receipt, to a pass or a fail.
    var receipts = seq(map(map(strict).witnesses).receipts).map(map);
    if (!receipts.some(function (r) { return r.status === "pass" || r.status === "fail"; })) out.witness_not_run = true;
    // A failed signature changes the label only: the page still draws, with the failed check on it.
    if (signatureFailed && bundleDrawable(v)) out.drawn = true;
    // The checkpoint signature did not pass here (failed, or not checked): no record's place in the log is verified.
    if (strict.kindOk === true && seq(strict.claims).map(map).some(function (c) { return c.name === "checkpoint" && c.status !== "pass"; })) out.checkpoint_open = true;
    // Some strict check failed, whatever the label: withCopies must not say "none failed" over it. Records bound to no log
    // position are the one INVALID that reads incomplete, never failed (ops u357), so they do not set it (capsule-viewer#1428).
    // Only when unbound records are all that made it INVALID: counted ones, and no other strict claim failed.
    var explainedByUnbound = notYet && unboundCount > 0 && !seq(strict.claims).map(map).some(function (c) { return c.status === "fail" && c.name !== "per_record_membership"; });
    if (strict.verdict === "INVALID" && !explainedByUnbound) out.invalid = true;
    if (unchecked.length) {
      out.unchecked = unchecked;
      var unsigned = seq(strict.claims).map(map).filter(function (c) { return c.name === "signatures"; })
        .reduce(function (all, c) { return all.concat(seq(c.findings)); }, [])
        .filter(function (f) { return typeof f === "string" && (f.indexOf("producer_signature_unclaimed:") === 0 || f.indexOf("producer_signature_unchecked:") === 0); }).length;
      // `unbound` counts the not-yet-checkpointed records over the same records as `total`, so the sentence mixes no two totals.
      if (unsigned) out.unsigned = { records: unsigned, total: seq(get(map(map(context).bundle), "records")).length, unbound: notYet ? unboundCount : 0 };
    }
    return out;
  }

  // A receipt is no more checked than the copies it carries: one whose signatures failed or were not all checked keeps
  // the whole receipt from reading "Verified" (capsule-viewer#1398, #1390).
  function withCopies(own_, copies) {
    if (own_.outcome !== "verified" && own_.outcome !== "incomplete") return own_;
    // Nor does it say more than its weakest copy's checkpoint allows.
    if (copies.some(function (c) { return c.earlier_form; })) own_ = Object.assign({}, own_, { earlier_form: true, earlier_copy_only: !own_.earlier_form });
    var all = [own_].concat(copies);
    var some = function (k) { return all.some(function (c) { return c[k]; }); };
    // A copy's failed signature, or a failed check on one side beside an unchecked signature on another.
    if (copies.some(function (c) { return c.drawn; }) || (some("invalid") && some("unchecked"))) {
      var failed = Object.assign({}, own_, { outcome: "failed", drawn: true });
      delete failed.unchecked;
      delete failed.unsigned;
      return failed;
    }
    // A carried copy that is only sealed but not yet checkpointed (no unchecked name, no unsigned count) weakens the receipt
    // just as it does the page's own side (ops u357, capsule-viewer#1551): Incomplete, never dropped.
    var weak = copies.filter(function (c) { return c.unchecked || c.not_yet_checkpointed; });
    if (!weak.length) return own_;
    all = [own_].concat(weak);
    var out = Object.assign({}, own_, {
      outcome: "incomplete",
      unchecked: ["checkpoint", "signatures"].filter(function (name) { return all.some(function (c) { return seq(c.unchecked).indexOf(name) >= 0; }); }),
    });
    if (!out.unchecked.length) delete out.unchecked;
    // The records not yet checkpointed, over every side, are one check with one count (as the page's own side's reads).
    // "Not yet checkpointed" is said only of a side whose checkpoint was checked (ops u297, u384): a side with an open checkpoint adds nothing.
    var notYetSides = all.filter(function (c) { return c.not_yet && !c.checkpoint_open; });
    if (notYetSides.length) {
      var n = notYetSides.reduce(function (sum, c) { return sum + c.not_yet.unbound; }, 0);
      var merged = { name: "records not yet checkpointed", outcome: "not_checked", detail: String(n) };
      var rest = seq(own_.checks).filter(function (c) { return map(c).name !== merged.name; });
      out.checks = rest.concat([merged]);
    }
    var counted = all.filter(function (c) { return c.unsigned; });
    if (counted.length) {
      // Every side that has unsigned or unbound records adds its own records, so one sentence names one set of totals.
      var named = all.filter(function (c) { return c.unsigned || c.not_yet; });
      var unboundOf = function (c) { return c.not_yet ? c.not_yet.unbound : 0; };
      var totalOf = function (c) { return c.unsigned ? c.unsigned.total : c.not_yet.total; };
      out.unsigned = {
        records: counted.reduce(function (n, c) { return n + c.unsigned.records; }, 0),
        total: named.reduce(function (n, c) { return n + totalOf(c); }, 0),
        unbound: named.reduce(function (n, c) { return n + unboundOf(c); }, 0),
      };
    }
    // Exactly one side's checkpoint not checked, and records not yet checkpointed on a side whose checkpoint was checked: two
    // checks were not run, the counts of the checked side(s) only (Sherlock2, capsule-viewer#1551, buzz 871cfdf3).
    // The sides are the carried copies: the page's own bundle only holds them. It must have no unchecked checkpoint and no
    // unbound records of its own, or "one side" and "the other side" would name the wrapper.
    var openSides = copies.filter(function (c) { return seq(c.unchecked).indexOf("checkpoint") >= 0; });
    var heldSides = copies.filter(function (c) { return c.not_yet && !c.checkpoint_open && c.not_yet.unbound > 0; });
    var ownIsPlain = seq(own_.unchecked).indexOf("checkpoint") < 0 && !(own_.not_yet && own_.not_yet.unbound > 0);
    // Any part (the receipt's own bundle or a copy) with an unchecked checkpoint, and a part with a checked one holding unbound
    // records, when the one-side sentence does not apply: the counts cover every part whose checkpoint was checked, those with
    // none unbound too (Sherlock2, buzz 2eb438db).
    var checkedParts = [own_].concat(copies).filter(function (c) { return seq(c.unchecked).indexOf("checkpoint") < 0 && !c.checkpoint_open; });
    var heldParts = checkedParts.filter(function (c) { return c.not_yet && c.not_yet.unbound > 0; });
    var anyOpen = [own_].concat(copies).some(function (c) { return seq(c.unchecked).indexOf("checkpoint") >= 0; });
    var counts = null;
    if (ownIsPlain && openSides.length === 1 && heldSides.length) {
      counts = {
        unbound: heldSides.reduce(function (n, c) { return n + c.not_yet.unbound; }, 0),
        total: heldSides.reduce(function (n, c) { return n + c.not_yet.total; }, 0),
      };
    } else if (anyOpen && heldParts.length) {
      counts = {
        every: true,
        unbound: heldParts.reduce(function (n, c) { return n + c.not_yet.unbound; }, 0),
        total: checkedParts.reduce(function (n, c) { return n + (c.records_total || 0); }, 0),
      };
    }
    if (counts) {
      out.checkpoint_unbound = counts;
      // The producer-signature count keeps today's reading: over the sides that have unsigned records.
      if (counted.length) out.unsigned = { records: out.unsigned.records, total: counted.reduce(function (n, c) { return n + c.unsigned.total; }, 0), unbound: 0 };
    }
    return out;
  }

  // A mesh exchange: a record's disclosed input came over the mesh's own channel.
  function meshBundle(bundle) {
    var disclosures = map(get(map(bundle), "disclosures"));
    return Object.keys(disclosures).some(function (id) {
      var channel = str(get(map(get(map(get(map(disclosures[id]), "agent_input")), "x-deal-v0")), "channel"));
      return channel !== null && channel.indexOf("org.mesh.") === 0;
    });
  }

  function declinedMember(bundle) {
    var block = map(get(map(get(bundle, "extensions")), COMPOSED_KIND));
    return seq(get(block, "members")).map(map).some(function (m) {
      return get(m, "outcome") === "refusal" && get(map(get(m, "refusal")), "reason") === "policy_declined";
    });
  }

  // capsulectl's status for the `extension` check (x-deal-v0, or x-deal-v1 for the
  // deal module) when it names the report as standalone. A page runtime that does
  // not interpret that extension reports none.
  function reportChecked(verification, extension) {
    var entry = seq(map(verification).extensions).map(map).find(function (e) { return e.kind === extension && e.report === "standalone"; });
    return entry !== undefined && typeof entry.status === "string" ? entry.status : null;
  }

  // The page's own check of the half the copy carries (counterparty-half.ts), beside capsulectl's status: "pass", "fail"
  // or "checkpoint_not_checked" (nothing found wrong, but the half's checkpoint was not checked, #1407), else null (the
  // page did not run it). Only a status this page produced is read, never one capsulectl wrote.
  function counterpartyHalfPage(verification) {
    var entry = seq(map(verification).extensions).map(map).find(function (e) { return e.kind === EXTENSION_V1 && e.report === "standalone"; });
    var page = entry !== undefined ? map(entry.counterparty_half).page : null;
    return halfFinding(page);
  }
  function halfFinding(page) {
    return page === "pass" || page === "fail" || page === "checkpoint_not_checked" ? page : null;
  }

  // Each line of the page's own check of the half (signature, keys, same deal offer and terms): "pass" or "fail", else null
  // where the page did not run it (#708). Only a result this page produced is read.
  function counterpartyHalfLines(verification) {
    var entry = seq(map(verification).extensions).map(map).find(function (e) { return e.kind === EXTENSION_V1 && e.report === "standalone"; });
    var lines = entry !== undefined ? map(map(entry.counterparty_half).page_lines) : {};
    var one = function (k) { return lines[k] === "pass" || lines[k] === "fail" ? lines[k] : null; };
    return { signature: one("signature"), keys: one("keys"), same: one("same") };
  }

  function counterpartyHalf(verification) {
    var entry = seq(map(verification).extensions).map(map).find(function (e) { return e.kind === EXTENSION_V1 && e.report === "standalone"; });
    var half = entry !== undefined ? map(entry.counterparty_half) : {};
    return typeof half.status === "string" ? half.status : null;
  }

  // capsulectl's report of the holder's own book's witness time (verify
  // --stamp-proof, beside the copy and never in it), from its x-deal-v1
  // entry: {status, witness, at} with strings only, else null. The witness
  // of a failed or withheld one where capsulectl names it, and on a verified
  // one the page runtime's reading of the witness's directory row
  // (verifier-report.ts witnessedOf, #508): independent true or false, else
  // null (no row, or the page cannot tell), which says nothing.
  function bookWitnessed(verification, extension) {
    var entry = extension === EXTENSION ? capsulectlV0Entry(verification) : seq(map(verification).extensions).map(map).find(function (e) { return e.kind === EXTENSION_V1 && e.report === "standalone"; });
    var got = entry !== undefined ? map(entry.witnessed) : {};
    if (["verified", "failed", "withheld"].indexOf(got.status) < 0) return null;
    var named = typeof got.witness === "string" && got.witness !== "" ? got.witness : null;
    if (got.status === "verified" && (named === null || !validUtcTime(got.at))) return null;
    var independent = named !== null && typeof got.independent === "boolean" ? got.independent : null;
    // Whether the reader's directory marks the named witness as its own (own_witness, carried from the row capsulectl
    // selected, verifier-report.ts witnessedOf): the only thing that lets the page say the witness's domain (#607).
    var ownMark = named !== null && got.own_witness === true;
    // The domain the host's directory gives that witness (own_witness_domain, a plain host name), said beside the name
    // and only with the mark; none given, none said (capsule-viewer#782).
    var ownName = ownMark && typeof got.witness_name === "string" && got.witness_name.trim() !== "" && got.witness_name.length <= 80 && !/[\u0000-\u001f\u007f<>]/.test(got.witness_name) ? got.witness_name : null;
    var ownDomain = ownMark && typeof got.own_witness_domain === "string" && /^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$/.test(got.own_witness_domain) ? got.own_witness_domain : null;
    // The x-deal-v1 entry's own words about the answer, strings only (capsulectl deal_v1_witnessed.go): why a check was
    // withheld (reason), and for a time-stamp that went through the host's log, how (via), what fork check there was
    // (fork_detection) and what a prefix-only receipt covers (at_bounds). The frozen x-deal-v0 pages carry none (#1462, #1463).
    var told = function (k) { return extension !== EXTENSION && typeof got[k] === "string" && got[k] !== "" ? got[k] : null; };
    var more = extension === EXTENSION ? {} : { reason: told("reason"), via: told("via"), forkDetection: told("fork_detection"), atBounds: told("at_bounds"), reported: true };
    if (got.status !== "verified") return Object.assign({ status: got.status, witness: named, independent: independent, own: ownMark, ownDomain: ownDomain, ownName: ownName }, more);
    return Object.assign({ status: got.status, witness: named, at: got.at, independent: independent, own: ownMark, ownDomain: ownDomain, ownName: ownName }, more);
  }

  // capsulectl's report of an x-deal-v0 copy, as the page's runtime hands it
  // to the module (ts/src/verifier-report.ts withDealV0Report, capsule-viewer#383
  // CV3b): an x-deal-v0 entry marked reported_by capsulectl, with no status, so
  // the report's form and its check stay the page's own.
  function capsulectlV0Entry(verification) {
    return seq(map(verification).extensions).map(map).find(function (e) { return e.kind === EXTENSION && e.reported_by === "capsulectl" && !own(e, "status"); });
  }
  var COUNTERSIGN_REPORTED = ["resolved", "not_independent", "unresolved_signer", "unverified"];
  // capsulectl's countersign rung of an x-deal-v0 copy (line 9): the directory
  // it resolved signers in and each entry, strings only, else null. The page's
  // runtime bound each entry to this copy's countersignatures.
  function reportedCountersign(verification) {
    var entry = capsulectlV0Entry(verification);
    var got = entry !== undefined ? map(entry.countersign) : {};
    var directory = str(get(got, "directory"));
    var list = seq(get(got, "entries")).map(map);
    if (directory === null || !list.length) return null;
    if (!list.every(function (e) { return COUNTERSIGN_REPORTED.indexOf(get(e, "state")) >= 0 && str(get(e, "key_id")) !== null; })) return null;
    return {
      directory: directory,
      entries: list.map(function (e) {
        return {
          state: get(e, "state"),
          key_id: str(get(e, "key_id")),
          signer_name: str(get(e, "signer_name")),
          receipt: ["verified", "absent", "unverified"].indexOf(get(e, "receipt")) >= 0 ? get(e, "receipt") : null,
          checks: seq(get(e, "checks")).map(map).filter(function (c) { return str(get(c, "name")) !== null && str(get(c, "result")) !== null; })
            .map(function (c) { return { name: get(c, "name"), result: get(c, "result") }; }),
        };
      }),
    };
  }

  // The agreement record of the half the copy carries (x-deal-v1-counterparty-half): its capsule id, key and time, each with
  // where the bundle holds it, else null (#708). Read only for drawing the half's own page; the page's check of the half is
  // counterpartyHalfPage.
  function carriedHalfRecord(bundle) {
    var half = map(map(map(bundle).extensions)["x-deal-v1-counterparty-half"]).bundle;
    var records = seq(map(half).records);
    var rec = records.length === 1 ? map(records[0]) : null;
    if (rec === null || typeof rec.capsule_id !== "string") return null;
    var base = "/extensions/x-deal-v1-counterparty-half/bundle/records/0";
    return {
      record: sourced(rec.capsule_id, { bundle: base + "/capsule_id" }),
      key: typeof rec.key_id === "string" ? sourced(rec.key_id, { bundle: base + "/key_id" }) : null,
      at: typeof rec.timestamp === "string" ? sourced(rec.timestamp, { bundle: base + "/timestamp" }) : null,
    };
  }

  function pageAssurance(context, extension) {
    var c = map(context);
    var v = map(c.verification);
    var checked = reportChecked(v, extension);
    var here = false;
    // The page runtime's own answer, asked before the model is built
    // (pageReportCheck), when its verifier reports none.
    if (checked === null && extension === EXTENSION && REPORT_CHECKS !== null && REPORT_CHECKS.has(context)) {
      checked = REPORT_CHECKS.get(context);
      here = true;
    }
    var out = {
      bundle_digest: typeof v.bundleDigest === "string" ? v.bundleDigest : null,
      witnesses: "absent",
      countersignatures: seq(c.countersignatures).map(function (x) { return isMap(x) && typeof x.status === "string" ? x.status : "unknown"; }),
      report_checked: checked,
    };
    // The v1 deal module only: capsulectl's status for the other party's half
    // carried in the copy (x-deal-v1-counterparty-half), from its x-deal-v1
    // entry, else null; the page's own check of the half is counterpartyHalfPage (#701).
    if (extension === EXTENSION_V1) {
      out.counterparty_half = counterpartyHalf(v);
      out.counterparty_half_page = counterpartyHalfPage(v);
      out.counterparty_half_lines = counterpartyHalfLines(v);
      out.counterparty_half_record = carriedHalfRecord(c.bundle);
      out.book_witnessed = bookWitnessed(v, extension);
      out.checks = reportedChecks(v);
      out.verify_command = reportedCommand(v);
      out.verdict = reportedVerdict(v);
      out.countersigned = reportedCountersigned(v);
      out.countersigned_copy = reportedCountersignedCopy(v);
      out.deal_offer = reportedEntry(v, "deal_offer");
      out.held_orders = reportedEntry(v, "held_orders");
    }
    // The x-deal-v0 modules: capsulectl's report of the holder's own book's
    // witness time and its countersign rung, only when the page was given
    // capsulectl's report (CV3b). Absent otherwise, so a model built from a
    // verifier report alone (the Python twin's inputs) is unchanged.
    if (extension === EXTENSION) {
      var book = bookWitnessed(v, extension);
      var rung = reportedCountersign(v);
      if (book !== null) out.book_witnessed = book;
      if (rung !== null) out.countersign_reported = rung;
    }
    // Said only when the page checked it itself: a verifier's report (the
    // Python twin's inputs too) carries no such member.
    if (here) out.report_checked_here = true;
    return out;
  }

  // A copy's standalone report (x-deal-report/v0) is read only once it is
  // checked. The page's verifier does not interpret x-deal-v0, so on a page
  // the module asks the page's runtime, which checks it as capsulectl deal
  // verify does (EvidenceGraph.dealStandaloneReport, capsule-viewer#397): its
  // "pass" or "fail" is kept per context, here, until the model is built.
  // A runtime without that check, or a v1 copy, gives no answer, and the
  // standalone report stays unread.
  var REPORT_CHECKS = typeof WeakMap === "function" ? new WeakMap() : null;
  function pageReportCheck(bundle) {
    var graph = root.EvidenceGraph;
    return graph && typeof graph.dealStandaloneReport === "function" ? graph.dealStandaloneReport(bundle) : null;
  }
  // The pending check of a context's standalone report, or null when there
  // is none to ask: no standalone report, the verifier already reported it,
  // or no place to keep the answer.
  function askReportCheck(context, check) {
    var c = map(context);
    if (REPORT_CHECKS === null || REPORT_CHECKS.has(context) || !isMap(c.verification)) return null;
    if (!own(map(map(c.bundle).extensions), STANDALONE_EXTENSION) || reportChecked(c.verification, EXTENSION) !== null) return null;
    return Promise.resolve(check(c.bundle)).then(function (status) {
      if (status === "pass" || status === "fail") REPORT_CHECKS.set(context, status);
    });
  }

  // ---- the settlement line (capsule-viewer#383; Sherlock2's ruling on the deal-view lines) ----
  //
  // The x-deal-v0 buyer receipt and seller copy say how the payment settled,
  // by rail, from the settled payee-observed legs among this copy's records
  // (draft-mih-agent-settlement-records; Mesh-LLM/capsules-plugin
  // adapters/lightning-v0.md), as evidencebook's deal view did. A Lightning
  // leg's proof is its disclosed preimage; this page hashes nothing, so the
  // page's runtime checks it (env.preimageCheck: the npm export passes
  // paymentPreimageCheck, a page's runtime offers EvidenceGraph's,
  // capsule-viewer#214), asked before the model is built and kept per
  // context, as the standalone report's check is. Only a check that ran is
  // claimed: no runtime check, a verifier's report given in env, or any answer
  // but PASS or FAIL leaves the proof "sealed here, not checked".
  var SETTLEMENT_CHECKS = typeof WeakMap === "function" ? new WeakMap() : null;
  // A leg names its asset by CAIP-19 id; the band names the ids known here, any
  // other by its id. Bitcoin as evidencebook's lightningBTC writes it
  // (deal_settlement_lightning.go); USDC on Base as capsule-cli names it
  // (settlement/build.go, knownAssetNames).
  var ASSET_CODES = {
    "bip122:000000000019d6689c085ae165831e93/slip44:0": "BTC",
    "eip155:8453/erc20:0x833589fcd6edb6e08f4c7c32d4f71b54bda02913": "USDC",
  };
  var BAND_SYMBOLS = { USD: "$", EUR: "€", GBP: "£" };
  var LEG_VALUE = /^(0|[1-9][0-9]*)$/;

  // The settled payee-observed legs among the context's records, each with
  // its disclosed agent_input (null when this copy does not disclose it).
  function settledLegs(context, disclosed) {
    var legs = [];
    seq(map(context).records).forEach(function (r) {
      var s = map(get(r, "settlement"));
      var cid = str(get(r, "capsule_id"));
      if (cid === null || s.leg !== "payee_observed" || s.status !== "settled") return;
      var input = disclosed(cid, "agent_input");
      legs.push({ id: cid, settlement: s, input: isMap(input) ? input : null });
    });
    return legs;
  }
  function legRail(legs) {
    var type = function (l) { return or(str(get(map(get(l.settlement, "payment_ref")), "type")), ""); };
    if (legs.every(function (l) { return type(l) === "ln.payment_hash"; })) return "lightning";
    if (legs.every(function (l) { return type(l).indexOf("x402.") === 0; })) return "x402";
    return "other";
  }
  function legPreimage(l) {
    var p = get(map(get(l.input, "body")), "preimage");
    return typeof p === "string" && p !== "" ? p : null;
  }
  // The leg proof's state before any check: withheld (a leg's record is not
  // disclosed in this copy), sealed (every leg carries a preimage, as the deal
  // view required), partial (some legs carry one, some don't; nothing is
  // checked, so no leg is claimed either way) or final (no leg carries one:
  // the wallet's report only).
  function lightningProof(legs) {
    if (legs.some(function (l) { return l.input === null; })) return "withheld";
    var carried = legs.filter(function (l) { return legPreimage(l) !== null; }).length;
    return carried === legs.length ? "sealed" : carried ? "partial" : "final";
  }

  // Two non-negative decimal digit strings added.
  function addDigits(a, b) {
    var out = "", carry = 0;
    for (var i = a.length - 1, j = b.length - 1; i >= 0 || j >= 0 || carry; i--, j--) {
      var s = (i >= 0 ? a.charCodeAt(i) - 48 : 0) + (j >= 0 ? b.charCodeAt(j) - 48 : 0) + carry;
      out = String(s % 10) + out;
      carry = s >= 10 ? 1 : 0;
    }
    return out.replace(/^0+(?=.)/, "");
  }
  // Ruling u94: one band per exchange, never per leg; the legs' received and
  // receive_fee summed, only when all share one currency and scale and each
  // value is a non-negative integer. A zero sum, or no amount, is no band.
  // decade = digits - assetScale - 1 (lightning-v0's "Band"), never converted.
  function legBand(legs) {
    var amounts = [];
    legs.forEach(function (l) {
      ["received", "receive_fee"].forEach(function (k) { if (own(l.settlement, k)) amounts.push(get(l.settlement, k)); });
    });
    if (!amounts.length) return null;
    var code = str(get(map(amounts[0]), "assetCode")), scale = int(get(map(amounts[0]), "assetScale"));
    if (code === null || code === "" || scale === null || scale < 0) return null;
    var sum = "0";
    for (var i = 0; i < amounts.length; i++) {
      var a = map(amounts[i]), value = get(a, "value");
      if (get(a, "assetCode") !== code || int(get(a, "assetScale")) !== scale || typeof value !== "string" || !LEG_VALUE.test(value)) return null;
      sum = addDigits(sum, value);
    }
    if (sum === "0") return null;
    return { currency: own(ASSET_CODES, code) ? ASSET_CODES[code] : code, decade: sum.length - scale - 1 };
  }

  // The one amount and value-band formatter (go/receipt/amount-format.js, capsule-viewer#844): `go generate` writes the
  // file's text between the next two lines; edit that file, not this block.
  // @inline amount-format begin
// The one amount formatter and the one value-band formatter (capsule-viewer#844, Sherlock2's ruling (e)).
//
// This file is the source of both copies: `go generate` in go/receipt inlines it into receipt_core.js's
// scripts (the block between "@inline amount-format" lines) and writes ts/src/amount-format.generated.ts from it
// (the `/*: T */` comments become TypeScript types). Edit it here and regenerate; the vectors in
// go/receipt/amount-format-vectors.json hold every copy to the same answers. ES5, no dependency.
//
// An exact amount is "1,500 sat": a whole number of sat in sat, anything else of bitcoin in msat (a scale finer than msat
// in msat or sat when no digit is lost, else as the decimal it is); any other asset as its decimal value and code. A value
// band is its floor, said "<floor> tier" by the page that shows it: `decade` is the power of ten of the band's floor in
// the asset's own unit (the book's `value_band`; decade -8 of BTC is one sat).

/** "1,000" for "1000": thousands with commas. */
function grouped(digits /*: string */) /*: string */ {
  return digits.replace(/\B(?=(\d{3})+(?!\d))/g, ",");
}

/** An amount in words; `value` is the integer digits, `scale` the places it counts (BTC at scale 11 is msat). */
function amountText(value /*: string */, code /*: string */, scale /*: number */) /*: string */ {
  if (code === "BTC") {
    var finer = scale - 11;
    if (value === "0" || finer <= 0 || value.slice(-finer) === new Array(finer + 1).join("0")) {
      var msat = value === "0" ? "0" : finer > 0 ? value.slice(0, -finer) : value + new Array(-finer + 1).join("0");
      if (msat === "0") return msat + " sat";
      if (msat.length > 3 && msat.slice(-3) === "000") return grouped(msat.slice(0, -3)) + " sat";
      return grouped(msat) + " msat";
    }
  }
  // A US dollar amount reads "$200.00", as the pay card says it; any other currency keeps its code (#1783).
  // Dollars always show their cents, whatever scale counts them.
  if (code === "USD") while (scale < 2) { value += "0"; scale += 1; }
  var figure = grouped(value);
  if (scale !== 0) {
    var padded = value;
    while (padded.length < scale + 1) padded = "0" + padded;
    figure = grouped(padded.slice(0, padded.length - scale)) + "." + padded.slice(padded.length - scale);
  }
  return code === "USD" ? "$" + figure : figure + " " + code;
}

/** The amounts, in msat, that one line compares, one unit per compared line (#1783): whole sats only if every one is a whole sat. */
function comparedAmountTexts(msats /*: string[] */) /*: string[] */ {
  var whole = msats.every(function (m /*: string */) { return m === "0" || m.slice(-3) === "000"; });
  return msats.map(function (m /*: string */) { return whole ? amountText(m, "BTC", 11) : grouped(m) + " msat"; });
}

/** A value band's floor in words: bitcoin as sat or msat, USD with its symbol, any other asset as its decimal and code. */
function bandFloorText(currency /*: string */, decade /*: number */) /*: string */ {
  if (decade > 30 || decade < -30) return (currency === "USD" ? "$" : "") + "1e" + decade + (currency === "USD" ? "" : " " + currency);
  if (currency === "BTC" && decade >= -11) return amountText("1" + new Array(decade + 12).join("0"), "BTC", 11);
  var whole = decade >= 0 ? "1" + new Array(decade + 1).join("0") : "0";
  var num = grouped(whole) + (decade >= 0 ? "" : "." + new Array(-decade).join("0") + "1");
  return currency === "USD" ? "$" + num : num + " " + currency;
}
  // @inline amount-format end
  // The band's words: its floor and "tier" ("size.tier"), as the History page says it. A band with no decade is not drawn.
  function bandLabel(band) {
    return w("size.tier", { floor: bandFloorText(band.currency, band.decade) });
  }

  // The line's model, or null when nothing is drawn: no leg and no disclosed
  // action naming a rail other than the simulated one. `checked` is the runtime's answer kept for this
  // context ("proof", "failed" or "sealed"), or undefined.
  function settlementOf(v, checked) {
    var legs = settledLegs(v.context, v.disclosed);
    if (!legs.length) {
      // The first rail a disclosed action names, other than the simulated one:
      // test money is said once, at the top (money.test; the 0.25.0 top line),
      // so it draws no second line here, and never hides a real rail named after it.
      var rail = null, railAt = null;
      v.records.forEach(function (cid) {
        var p = v.disclosed(cid, "agent_input");
        var named = str(get(map(get(p, "body")), "rail"));
        if (rail === null && isMap(p) && recordTypeOf(p) === "action" && named !== null && named !== "" && named !== TEST_RAIL) {
          rail = named;
          railAt = inRecord(cid, "/agent_input/body/rail");
        }
      });
      // The rail is the first disclosed action's own (the view-model note's section 2: each value its source).
      return rail === null ? null : { state: "missing", rail: rail, band: null, src: { derived: "rail", from: [railAt] } };
    }
    var railOf = legRail(legs);
    var state = railOf !== "lightning" ? railOf : lightningProof(legs);
    if (state === "sealed" && (checked === "proof" || checked === "failed")) state = checked;
    // The band is the legs' summed amounts (legBand): each leg's settlement is a source.
    return { state: state, rail: null, band: legBand(legs), src: { derived: "legs", from: legs.map(function (l) { return inRecord(l.id, "/record/settlement"); }) } };
  }

  // Whether a settlement line rests on a settled leg (any state but "missing").
  function settledLine(line) { return !!line && line.state !== "missing"; }

  // The pending runtime check of a context's Lightning proofs, or null when
  // there is none to ask: no legs, another rail, a leg withheld or no
  // preimage, no runtime check, already answered, or no place to keep it.
  function askSettlementCheck(context, check) {
    if (SETTLEMENT_CHECKS === null || SETTLEMENT_CHECKS.has(context) || typeof check !== "function") return null;
    var legs = settledLegs(context, disclosedIn(context));
    if (!legs.length || legRail(legs) !== "lightning" || lightningProof(legs) !== "sealed") return null;
    var answers;
    try {
      answers = Promise.all(legs.map(function (l) { return check(get(l.settlement, "payment_ref"), legPreimage(l)); }));
    } catch (err) {
      answers = Promise.reject(err);
    }
    return answers.then(function (got) {
      // A FAIL is the runtime's answer that the check ran and a proof does not match.
      var state = got.every(function (a) { return a === "PASS"; }) ? "proof" : got.some(function (a) { return a === "FAIL"; }) ? "failed" : "sealed";
      SETTLEMENT_CHECKS.set(context, state);
    }, function () {
      SETTLEMENT_CHECKS.set(context, "sealed");
    });
  }

  // The page runtime's check of one leg's Lightning proof, or null without one.
  function pagePreimageCheck(paymentRef, preimage) {
    var graph = root.EvidenceGraph;
    if (!graph || typeof graph.paymentPreimageCheck !== "function") return Promise.resolve(null);
    return graph.paymentPreimageCheck(paymentRef, preimage);
  }

  // ---- who the deal was with, and their words accepting (capsule-viewer#383, line 3) ----
  //
  // A copy's sealed report may open who the deal was with
  // (counterparty_openings: the deal's key and, per step, the raw payee,
  // name, domain, phone or email) and what the other party wrote accepting
  // (acceptance_openings: each acceptance's words under the nonce they were
  // committed with), as capsulectl writes them on the holder's own copy
  // (evidencebook capsulectl/internal/deal/deal_counterparty_openings.go). The
  // page recomputes each one against what the step sealed, as capsulectl did
  // for its own deal view (deal_page_openings.go): a name against the keyed
  // fingerprint the record carries (dealprofile.Fingerprint, HMAC-SHA256 over
  // the normalized value), the words against the acceptance's
  // content_commitment (checkOpening). A value that does not recompute here
  // is never shown. The line is drawn whenever the copy discloses an opening:
  // which copies may carry them is capsulectl's rule where it writes a copy.
  var COUNTERPARTY_KINDS = ["payee", "name", "domain", "phone", "email"];
  var ACCEPTANCE_KIND = "counterparty-acceptance-observation";

  function hexBytes(h) {
    if (typeof h !== "string" || h.length % 2 !== 0 || !/^[0-9a-fA-F]*$/.test(h)) return null;
    var out = new Uint8Array(h.length / 2);
    for (var i = 0; i < out.length; i++) out[i] = parseInt(h.slice(2 * i, 2 * i + 2), 16);
    return out;
  }
  function concatBytes(a, b) {
    var out = new Uint8Array(a.length + b.length);
    out.set(a);
    out.set(b, a.length);
    return out;
  }
  // HMAC-SHA256 (RFC 2104) of msg under key, as lowercase hex.
  function hmacHex(key, msg) {
    var k = new Uint8Array(64);
    k.set(key.length > 64 ? hexBytes(sha256Hex(key)) : key);
    var inner = new Uint8Array(64), outer = new Uint8Array(64);
    for (var i = 0; i < 64; i++) { inner[i] = k[i] ^ 0x36; outer[i] = k[i] ^ 0x5c; }
    return sha256Hex(concatBytes(outer, hexBytes(sha256Hex(concatBytes(inner, msg)))));
  }

  // The normalization dealprofile.Normalize takes each identifier through
  // before its fingerprint (evidencebook dealprofile/keys.go), as far as a page
  // can follow it: each function returns the forms the sealed fingerprint may
  // be over (empty when this page cannot normalize the value, which then
  // reads as not checked, never as a match). Go's \s, \d and \D are ASCII.
  var GO_SPACE = "\\t\\n\\v\\f\\r \\u0085\\u00a0\\u1680\\u2000-\\u200a\\u2028\\u2029\\u202f\\u205f\\u3000";
  var GO_TRIM = new RegExp("^[" + GO_SPACE + "]+|[" + GO_SPACE + "]+$", "g");
  var GO_FIELDS = new RegExp("[" + GO_SPACE + "]+");
  var PHONE_EXTENSION = /[\t\n\f\r ]*(?:ext\.?|x|#)[\t\n\f\r ]*[0-9]+[\t\n\f\r ]*$/i;
  var PAYEE_IS_PHONE = /^[\t\n\f\r ]*\+?[0-9\t\n\f\r ().-]{7,}[\t\n\f\r ]*$/;
  var LEGAL_FORMS = ["llc", "inc", "ltd", "corp", "co", "company", "gmbh", "llp", "plc"];
  var PUNCTUATION = (function () {
    try { return new RegExp("\\p{P}", "gu"); } catch (e) { return null; }
  })();
  function nfc(s, form) { return typeof s.normalize === "function" ? s.normalize(form || "NFC") : null; }
  function goTrim(s) { return s.replace(GO_TRIM, ""); }
  // Go's strings.ToLower: each code point's simple lowercase mapping.
  function goLower(s) {
    return Array.from(s).map(function (c) { return c === "İ" ? "i" : c.toLowerCase(); }).join("");
  }
  // Full case folding (CaseFolding.txt, C and F), per code point, with
  // Cherokee folded to its capitals as dealprofile's foldCase does.
  function caseFold(s) {
    return Array.from(s).map(function (c) {
      if (c === "ı") return c;
      if (c === "ẞ") return "ss";
      return Array.from(c.toUpperCase().toLowerCase()).map(function (f) {
        var cp = f.codePointAt(0);
        if (cp >= 0xab70 && cp <= 0xabbf) return String.fromCodePoint(cp - 0xab70 + 0x13a0);
        if (cp >= 0x13f8 && cp <= 0x13fd) return String.fromCodePoint(cp - 0x13f8 + 0x13f0);
        return f;
      }).join("");
    }).join("");
  }
  function normPhone(v) {
    v = nfc(v, "NFKC");
    if (v === null) return [];
    v = goTrim(v);
    var at = v.search(PHONE_EXTENSION);
    if (at >= 0) v = v.slice(0, at);
    var digits = v.replace(/[^0-9]/g, "");
    if (v.charAt(0) !== "+") {
      if (digits.length === 10) digits = "1" + digits;
      else if (!(digits.length === 11 && digits.charAt(0) === "1")) return [];
    }
    return digits.length < 8 || digits.length > 15 ? [] : ["+" + digits];
  }
  function normEmail(v) {
    v = nfc(goTrim(v));
    if (v === null) return [];
    v = goLower(v);
    var ats = v.split("@").length - 1;
    return ats !== 1 || v.charAt(0) === "@" || v.charAt(v.length - 1) === "@" ? [] : [v];
  }
  // A domain's fingerprint is over its registrable domain (eTLD+1, from the
  // public suffix list, which this page does not carry): every suffix of two
  // or more labels is a candidate, so a match shows the value's registrable
  // domain is the sealed one. A name in another script, or in punycode, is
  // not normalized here (IDNA is not followed), so it reads as not checked.
  function normDomain(v) {
    v = nfc(goTrim(v));
    if (v === null) return [];
    v = goLower(v).replace(/^[a-z][a-z0-9+.-]*:\/\//, "");
    var cut = v.search(/[\/?#]/);
    if (cut >= 0) v = v.slice(0, cut);
    v = v.slice(v.lastIndexOf("@") + 1).replace(/:[0-9]+$/, "").replace(/\.+$/, "");
    var labels = v.split(".");
    if (labels.length < 2) return [];
    var ldh = /^[a-z0-9]([a-z0-9-]*[a-z0-9])?$/;
    if (!labels.every(function (l) { return ldh.test(l) && l.slice(2, 4) !== "--"; })) return [];
    var out = [];
    for (var i = labels.length - 2; i >= 0; i--) out.push(labels.slice(i).join("."));
    return out;
  }
  function normName(v) {
    v = nfc(v);
    if (v === null || PUNCTUATION === null) return [];
    var toks = caseFold(v).replace(PUNCTUATION, " ").split(GO_FIELDS).filter(function (t) { return t !== ""; });
    if (toks.length && toks[0] === "the") toks = toks.slice(1);
    while (toks.length && LEGAL_FORMS.indexOf(toks[toks.length - 1]) >= 0) toks = toks.slice(0, -1);
    return toks.length ? [toks.join(" ")] : [];
  }
  function normalized(kind, v) {
    if (kind === "phone") return normPhone(v);
    if (kind === "email") return normEmail(v);
    if (kind === "domain") return normDomain(v);
    if (kind === "name") return normName(v);
    // A payee is an email, a phone or a name, read as dealprofile reads it.
    if (v.indexOf("@") >= 0) return normEmail(v);
    return PAYEE_IS_PHONE.test(v) ? normPhone(v) : normName(v);
  }
  // Whether value, as an identifier of kind, recomputes to the sealed fingerprint.
  function fingerprintMatches(key, kind, value, want) {
    try {
      return normalized(kind, value).some(function (n) {
        return hmacHex(key, utf8("x-deal-v0/fp\u0000" + kind + "\u0000" + n)) === want;
      });
    } catch (err) {
      if (err instanceof NotCanonical) return false;
      throw err;
    }
  }
  // The keyed fingerprints a record seals for its counterparty: in its
  // x-deal-v0 block or, in a typed record, its body.
  function sealedCounterpartyIds(payload) {
    var holders = [map(get(payload, EXTENSION)), map(get(payload, "body"))];
    for (var i = 0; i < holders.length; i++) {
      var ids = get(map(get(holders[i], "counterparty")), "ids");
      if (isMap(ids)) return ids;
    }
    return {};
  }

  // The line's model, or null when the copy opens neither: `who` is the
  // counterparty as the deal view named them (the payee, else the name,
  // else the site, phone or email, then the site in brackets), from the
  // values that recomputed; `unchecked` is true when any value did not;
  // `accepted` lists each acceptance in order, its text only when it
  // recomputed. A step named twice verifies no second entry for it.
  // `checkedAt`, when given, gets for each kind it names the index of the opening entry that decided it.
  function counterpartyOf(reader, raw, checkedAt) {
    checkedAt = checkedAt || {};
    var hasWho = own(raw, "counterparty_openings"), hasAccepted = own(raw, "acceptance_openings");
    if (!hasWho && !hasAccepted) return null;
    var out = { who: null, unchecked: false, accepted: [] };
    var cp = map(get(raw, "counterparty_openings"));
    var key = hexBytes(get(cp, "key"));
    var got = {}, seen = {};
    seq(get(cp, "steps")).forEach(function (e, index) {
      var entry = map(e);
      var step = or(str(get(entry, "step")), "");
      var payload = reader.headers.has(step) ? reader.payload(step) : null;
      var ids = sealedCounterpartyIds(payload);
      COUNTERPARTY_KINDS.forEach(function (kind) {
        var value = get(entry, kind);
        if (typeof value !== "string") return;
        var want = str(get(ids, kind));
        var ok = key !== null && key.length > 0 && truthy(want) && !own(seen, step + "\u0000" + kind) && fingerprintMatches(key, kind, value, want);
        seen[step + "\u0000" + kind] = true;
        // The last entry for a field decides it; one that did not recompute
        // leaves the field unnamed rather than an earlier entry's value.
        if (ok) {
          got[kind] = value;
          checkedAt[kind] = index;
        } else {
          delete got[kind];
          delete checkedAt[kind];
          out.unchecked = true;
        }
      });
    });
    var label = got.payee || got.name || got.domain || got.phone || got.email || null;
    if (label !== null) out.who = got.domain && label !== got.domain ? label + " (" + got.domain + ")" : label;
    var stepsSeen = {};
    seq(get(raw, "acceptance_openings")).forEach(function (a) {
      var opening = map(a);
      var step = str(get(opening, "step"));
      var c = committed(reader, step, function (p) {
        var body = map(get(p, "body"));
        return get(body, "kind") === ACCEPTANCE_KIND ? get(body, "content_commitment") : null;
      }, get(opening, "nonce"), get(opening, "text"));
      var first = step !== null && !own(stepsSeen, step);
      if (step !== null) stepsSeen[step] = true;
      out.accepted.push({ step: step, text: first && c.state === "opened" ? c.text : null });
    });
    return out;
  }

  // ---- "each act came after your yes" (capsule-viewer#383, line 4) ----
  //
  // Recomputed in the page from the copy's deal log, as evidencebook's deal
  // view recomputed it (deal-view.js dealLogSteps and dealAfterYes; F8.1,
  // x-deal-v0 section 6): each act (a step that cites what authorized it) is
  // preceded in this log by that authority, each at an earlier place: an
  // approval that proceeds, answering a verdict that answers a check; or, on
  // typed records, an evaluation that let it go ahead under the task's
  // authority (DO), answering the proposed action. An act sealed without an
  // approval (an unchecked_action outcome, x-deal or typed; a disclosure with
  // no authority; a claim sealed unchecked) fails, named; an authority
  // withheld from this copy is missing; a copy with any step withheld is not
  // checked, since that step may be an act. A step's place is its book
  // header's seq and its record digest the header's one payload commitment,
  // which a rel ref names (x-deal-v0 section 2): figures read from verified
  // content, nothing hashed here.
  var DEAL_STEP_TYPES = ["deal_step", "step_completed", "step_failed"];
  var APPROVAL_TYPES = ["approval", "action-approval/v0"];
  var EVALUATION_TYPES = ["verdict", "action-evaluation/v0"];
  var CHECK_TYPES = ["check", "proposed-action/v0"];
  var APPROVERS = ["user", "standing_intent", "agent_card", "task_authority"];

  // The copy's steps on its deal log, each with its place, digest, deal block
  // (null when its record is withheld) and body.
  function dealLogSteps(v) {
    var steps = [];
    seq(map(v.context).records).forEach(function (r) {
      var h = map(get(r, "evidence_record_header"));
      var cid = str(get(r, "capsule_id"));
      if (cid === null || DEAL_STEP_TYPES.indexOf(get(h, "record_type")) < 0 || int(get(h, "seq")) === null) return;
      var input = v.disclosed(cid, "agent_input");
      // A typed record (task-authority/v0 and the rest) names its type and
      // refs at its top level; an x-deal-v0 record, in its block.
      var deal = null;
      if (isMap(input)) deal = isMap(get(input, EXTENSION)) ? input[EXTENSION] : (typeof get(input, "type") === "string" ? { record_type: input.type, refs: get(input, "refs") } : null);
      steps.push({ id: cid, seq: h.seq, digest: str(seq(get(h, "payload_commitments"))[0]), deal: deal, body: map(get(input, "body")) });
    });
    return steps;
  }
  function refTo(deal, rel) {
    var found = seq(get(deal, "refs")).find(function (r) { return get(map(r), "rel") === rel; });
    return found ? str(get(found, "digest")) : null;
  }
  // The line's model: state passed, failed (why unapproved or order, the act
  // named), missing (the act named), withheld (a step withheld: not checked),
  // unplaced (no step has a place in a book: not checked) or none (no act:
  // nothing drawn), and the approvers the acts were approved by.
  function afterYesOf(v) {
    var steps = dealLogSteps(v);
    if (!steps.length) return { state: "unplaced", approvers: [] };
    var byDigest = new Map();
    steps.forEach(function (s) { if (s.digest !== null) byDigest.set(s.digest, s); });
    var earlier = function (digest, than, types) {
      var s = digest === null ? undefined : byDigest.get(digest);
      if (!s) return "absent";
      if (s.deal === null) return "withheld";
      return s.seq < than.seq && types.indexOf(get(s.deal, "record_type")) >= 0 ? s : "bad";
    };
    var failed = function (act, why) { return { state: "failed", why: why, act: act, approvers: [] }; };
    var acts = [];
    for (var i = 0; i < steps.length; i++) {
      var s = steps[i];
      if (s.deal === null) continue;
      var t = get(s.deal, "record_type");
      if ((t === "outcome" || t === "action-outcome/v0") && get(s.body, "status") === "unchecked_action") return failed(s, "unapproved");
      if (t === "disclosure" && get(s.body, "authority") === "none") return failed(s, "unapproved");
      if (t === "claim" && get(s.body, "unchecked") === true) return failed(s, "unapproved");
      // An action record is an act whether or not it cites an authority, in
      // either form (RECORD_TYPE_BY_TYPED), so one citing none fails below.
      if (refTo(s.deal, "authorized_by") !== null || t === "action" || RECORD_TYPE_BY_TYPED[t] === "action" || (t === "disclosure" && get(s.body, "authority") === "approval")) acts.push(s);
    }
    var withheld = steps.some(function (s) { return s.deal === null; });
    if (!acts.length) return { state: withheld ? "withheld" : "none", approvers: [] };
    var approvers = [];
    var missing = null;
    for (i = 0; i < acts.length; i++) {
      var act = acts[i];
      var by = earlier(refTo(act.deal, "authorized_by"), act, APPROVAL_TYPES.concat(EVALUATION_TYPES));
      var evaluation = by;
      var approver = null;
      if (typeof by === "object" && APPROVAL_TYPES.indexOf(get(by.deal, "record_type")) >= 0) {
        if (get(by.body, "proceed") !== true) return failed(act, "order");
        var answered = refTo(by.deal, "approves");
        evaluation = earlier(answered, by, EVALUATION_TYPES);
        // x-deal-v0 section 6 rule 5: only the verdict's first answer
        // authorizes; a later one ("Hold", then "Pay anyway") never does.
        var answeredBefore = steps.some(function (o) {
          return o.deal !== null && APPROVAL_TYPES.indexOf(get(o.deal, "record_type")) >= 0 && o.seq < by.seq && refTo(o.deal, "approves") === answered;
        });
        if (answeredBefore) return failed(act, "order");
        if (get(by.deal, "record_type") === "approval") {
          approver = str(get(by.body, "approver"));
          // Standing intent approves only a passing verdict (rule 6).
          if (approver === "standing_intent" && typeof evaluation === "object" && get(evaluation.body, "result") !== "pass") return failed(act, "order");
        } else {
          // A typed ASK is answered only by the user's own approval, and
          // only an ASK is (a DO authorizes on its own; a DENY never does).
          if (get(by.body, "authority") !== "user_approval") return failed(act, "order");
          if (typeof evaluation === "object" && get(evaluation.body, "disposition") !== "ASK") return failed(act, "order");
          approver = "user";
        }
      } else if (typeof by === "object") {
        if (get(by.body, "disposition") !== "DO") return failed(act, "order");
        approver = "task_authority";
      }
      var check = typeof evaluation === "object" ? earlier(refTo(evaluation.deal, "checks"), evaluation, CHECK_TYPES) : evaluation;
      if (check === "withheld") {
        missing = missing || act;
        continue;
      }
      if (typeof check === "string") return failed(act, "order");
      // The check asked about this very act (rule 5).
      if (typeof get(act.body, "action") === "string" && get(check.body, "action") !== act.body.action) return failed(act, "order");
      if (approver !== null && approvers.indexOf(approver) < 0) approvers.push(approver);
    }
    if (missing !== null) return { state: "missing", act: missing, approvers: approvers };
    return { state: withheld ? "withheld" : "passed", approvers: approvers };
  }
  // The model kept: the act by its capsule id and its sealed action name.
  function afterYesModel(v) {
    var yes = afterYesOf(v);
    if (yes.state === "none") return null;
    var out = { state: yes.state, approvers: yes.approvers.filter(function (a) { return APPROVERS.indexOf(a) >= 0; }) };
    if (yes.why) out.why = yes.why;
    if (yes.act) out.act = { step: yes.act.id, action: str(get(yes.act.body, "action")) };
    // The page's own check over the copy's deal log (afterYesOf); the act it names is read from its record.
    out.src = { derived: "after_yes", from: yes.act ? [inRecord(yes.act.id, "/agent_input/body/action")] : [{ bundle: "/records" }] };
    return out;
  }

  // A carried copy, verified by the page's runtime on its own.
  function pageMemberContext(bundle, id, parent) {
    var graph = root.EvidenceGraph;
    if (!graph || typeof graph.buildVerifiedBundleContext !== "function") {
      throw new Unavailable("the page's runtime offers no verifier for a carried copy");
    }
    // The copy is verified with the reader's ML-DSA keys its parent bundle was (capsule-viewer#1428).
    var keys = typeof graph.candidateKeysOf === "function" && parent ? graph.candidateKeysOf(map(parent).bundle) : undefined;
    return keys ? graph.buildVerifiedBundleContext(bundle, { candidateKeys: keys }) : graph.buildVerifiedBundleContext(bundle);
  }

  // The context, read as the Python twin's VerifiedBundleContext is read.
  // A record member's payload as the runtime resolved it, or null unless disclosed.
  function disclosedIn(context) {
    var resolved = map(context).resolvedDisclosures;
    return function (id, member) {
      var entry = resolved && typeof resolved.get === "function" ? resolved.get(id) : undefined;
      var r = entry ? entry[member] : undefined;
      return r && r.state === "disclosed" ? (r.payload === undefined ? null : r.payload) : null;
    };
  }

  function view(context, env) {
    var c = map(context);
    var bundle = map(c.bundle);
    var records = seq(c.records).map(function (r) { return map(r).capsule_id; }).filter(function (id) { return typeof id === "string"; });
    var resolved = c.resolvedDisclosures;
    var verification = env.verification(context);
    var disclosed = disclosedIn(context);
    var mismatch = records.some(function (id) {
      var entry = resolved && typeof resolved.get === "function" ? resolved.get(id) : undefined;
      return !!entry && ["agent_input", "agent_output"].some(function (m) { return entry[m] && entry[m].state === "disclosure_mismatch"; });
    });
    return {
      context: context,
      bundle: bundle,
      root: typeof c.root === "string" ? c.root : null,
      records: records,
      disclosed: disclosed,
      memberships: map(map(c.completeness).memberships),
      verification: verification,
      // context.py GATE_OUTCOMES: an incomplete outcome (a producer-selected bundle, which the
      // page supplies only for the top-level bundle) passes the gate as it does there.
      verified: (verification.outcome === "verified" || verification.outcome === "incomplete" || verification.drawn === true) && !mismatch,
      assurance: env.assurance(context),
    };
  }

  // ---- which side of a deal a copy is from (role.py) ------------------------

  function sellerKindEngaged(v) {
    return own(map(v.bundle.extensions), SELLER_KIND);
  }

  function sealedPartyRole(v) {
    var roles = [];
    v.records.forEach(function (cid) {
      var payload = map(v.disclosed(cid, "agent_input"));
      var block = map(get(payload, EXTENSION));
      if (get(block, "record_type") !== "baseline" || get(block, "seq") !== 1) return;
      var intent = map(get(map(get(payload, "body")), "intent"));
      roles.push(own(intent, "party_role") ? intent.party_role : "buyer");
    });
    if (roles.length !== 1 || (roles[0] !== "buyer" && roles[0] !== "seller")) return null;
    return roles[0];
  }

  function sellerOnly(payload) {
    var body = map(get(payload, "body"));
    var kind = or(get(payload, "type"), get(map(get(payload, EXTENSION)), "record_type"));
    if (["proposed-action/v0", "action-record/v0", "check", "action"].indexOf(kind) >= 0) return get(body, "action") === "offer";
    if (kind === "action-approval/v0") return get(body, "kind") === ACCEPTANCE_KIND;
    if (kind === "task-authority/v0") return own(body, "sale_authority_commitment");
    return false;
  }

  function sealedSide(v) {
    var role = sealedPartyRole(v);
    if (role !== null) return role;
    for (var i = 0; i < v.records.length; i++) {
      if (sellerOnly(map(v.disclosed(v.records[i], "agent_input")))) return "seller";
    }
    return null;
  }

  // Whether this is a sale's copy, as Go's DealReportEntry and saleBundleEntry
  // take one (deal/go/internal/deal): the file claims a sale section, its log
  // holds no report record, and it discloses a sale record and a sale's task
  // authority. The claim alone is not taken. The sale's threads are not checked
  // here (the page's own report check compares which are carried).
  function saleCopy(v) {
    if (!own(map(v.bundle.extensions), "x-deal-sale/v0")) return false;
    if (seq(v.bundle.records).some(function (r) { return map(r).action_id === REPORT_ACTION_ID; })) return false;
    var sale = false, authority = false;
    v.records.forEach(function (cid) {
      var payload = map(v.disclosed(cid, "agent_input"));
      if (get(payload, "type") === "task-authority/v0") {
        if (/^sale-[0-9a-f]{16}$/.test(str(get(payload, "chain_id")) || "")) authority = true;
      } else if (get(map(get(payload, EXTENSION)), "record_type") === "sale") sale = true;
    });
    return sale && authority;
  }

  // ---- the receipt model (model.py) -----------------------------------------

  // model.group_thousands: ``2000`` -> ``2,000``, by hand and never by locale, so every reader and both twins agree.
  function groupThousands(whole) {
    if (whole < 0) return "-" + groupThousands(-whole);
    var digits = String(whole);
    var head = digits.length % 3 || 3;
    var out = [digits.slice(0, head)];
    for (var i = head; i < digits.length; i += 3) out.push(digits.slice(i, i + 3));
    return out.join(",");
  }

  function formatAmount(minor, currency) {
    // BTC counts millisatoshi (1e-11 BTC): said by the one amount formatter ("1,500 sat", or msat when not a whole sat).
    if (currency === "BTC") return (minor < 0 ? "-" : "") + amountText(String(Math.abs(minor)), "BTC", 11);
    var exponent = own(EXPONENT, currency) ? EXPONENT[currency] : 2;
    var sign = minor < 0 ? "-" : "";
    var abs = Math.abs(minor);
    var scale = Math.pow(10, exponent);
    var whole = Math.floor(abs / scale);
    var part = abs % scale;
    var figure = groupThousands(whole) + (exponent ? "." + String(part).padStart(exponent, "0") : "");
    // As amountText says a US dollar amount (#1783).
    return currency === "USD" ? sign + "$" + figure : sign + figure + " " + currency;
  }

  function fact(name, value, kind) { return { name: name, value: value, kind: kind || "token" }; }

  function amountFact(name, minor, currency) {
    var m = int(minor), c = str(currency);
    if (m === null || !c) return null;
    var out = fact(name, formatAmount(m, c), "amount");
    // The msat behind a bitcoin figure, for a page that sets it beside another (not a member of the fact).
    if (c === "BTC" && m >= 0) Object.defineProperty(out, "msat", { value: String(m) });
    return out;
  }

  function token(name, value) {
    if (typeof value === "boolean") return fact(name, value ? "true" : "false");
    if (typeof value === "number" && Number.isInteger(value)) return fact(name, String(value), "count");
    if (typeof value === "string" && value) return fact(name, value);
    if (Array.isArray(value) && value.length && value.every(function (x) { return typeof x === "string"; })) return fact(name, value.join(", "));
    return null;
  }

  // A fact with where it was read (the view-model note's section 2): `at(path)` names a member of the
  // record's body; an amount names its two members (formatAmount joins them). Null `at`: no source.
  function withSrc(f, src) { if (f !== null && src) f.src = src; return f; }
  function amountSrc(minorSrc, currencySrc) { return minorSrc && currencySrc ? { derived: "amount", from: [minorSrc, currencySrc] } : null; }

  function facts(recordType, body, at) {
    at = at || function () { return null; };
    var terms = map(get(body, "terms"));
    var currencyAt = truthy(get(body, "currency")) ? at("/currency") : at("/terms/currency");
    var currency = or(get(body, "currency"), get(terms, "currency"));
    var tok = function (name, value, path) { return withSrc(token(name, value), at(path)); };
    var amt = function (name, minor, cur, minorPath, curSrc) { return withSrc(amountFact(name, minor, cur), amountSrc(at(minorPath), curSrc)); };
    var found;
    if (recordType === "baseline") {
      var intent = map(get(body, "intent"));
      var asked = map(get(intent, "asked"));
      found = [tok("deal_type", get(body, "deal_type"), "/deal_type")]
        .concat(sortedKeys(asked).map(function (key) { return tok("asked." + key, asked[key], "/intent/asked/" + pointerKey(key)); }))
        .concat([
          tok("allowed", get(intent, "allowed"), "/intent/allowed"),
          tok("item", get(terms, "item"), "/terms/item"),
          tok("quantity", get(terms, "quantity"), "/terms/quantity"),
          amt("price", get(terms, "price_minor"), get(terms, "currency"), "/terms/price_minor", at("/terms/currency")),
          tok("expect_close_by", get(body, "expect_close_by"), "/expect_close_by"),
        ]);
    } else if (recordType === "check") {
      found = [
        tok("action", get(body, "action"), "/action"),
        tok("action_class", get(body, "action_class"), "/action_class"),
        amt("amount", get(body, "amount_minor"), currency, "/amount_minor", currencyAt),
        amt("authorized_max", get(body, "authorized_max_minor"), currency, "/authorized_max_minor", currencyAt),
        tok("item", get(terms, "item"), "/terms/item"),
        tok("quantity", get(terms, "quantity"), "/terms/quantity"),
        tok("material_fields_changed", get(body, "material_fields_changed"), "/material_fields_changed"),
        tok("offer_fields_changed", get(body, "offer_fields_changed"), "/offer_fields_changed"),
      ];
    } else if (recordType === "verdict") {
      var differences = get(body, "differences");
      found = [
        tok("result", get(body, "result"), "/result"),
        tok("disposition", get(body, "disposition"), "/disposition"),
        // The count of differences, not their text: derived from the list.
        Array.isArray(differences) ? withSrc(fact("differences", String(differences.length), "count"), at("/differences") && { derived: "count", from: [at("/differences")] }) : null,
        tok("judge", get(map(get(body, "judge")), "kind"), "/judge/kind"),
        tok("rules", get(map(get(body, "rules")), "status"), "/rules/status"),
        tok("notes", get(body, "notes"), "/notes"),
      ];
    } else if (recordType === "approval") {
      found = [tok("approver", get(body, "approver"), "/approver"), tok("choice", get(body, "choice"), "/choice")];
    } else if (recordType === "action") {
      found = [
        tok("action", get(body, "action"), "/action"),
        amt("amount", get(body, "amount_minor"), currency, "/amount_minor", currencyAt),
        tok("direction", get(body, "direction"), "/direction"),
        tok("rail", get(body, "rail"), "/rail"),
      ];
    } else if (recordType === "claim") {
      found = [tok("class", get(body, "class"), "/class"), tok("source_kind", get(body, "source_kind"), "/source_kind")];
    } else {
      found = [];
    }
    return found.filter(function (f) { return f !== null; });
  }

  // RFC 6901: one member name as a JSON pointer token.
  function pointerKey(k) { return String(k).replace(/~/g, "~0").replace(/\//g, "~1"); }

  function item(text, steps, at, flagged) {
    return { text: text, steps: steps || [], at: at === undefined ? null : at, flagged: !!flagged };
  }

  // `at(i)`: the source of the list's i-th entry (each item keeps the entry it was read from), or none.
  function items(raw, stepsKey, at) {
    var out = [];
    seq(raw).forEach(function (entry, i) {
      entry = map(entry);
      var text = str(get(entry, "text"));
      if (text !== null) {
        var it = withSrc(item(text, strings(get(entry, stepsKey || "steps")), str(get(entry, "at"))), at ? at(i) : null);
        // Which member holds the steps, and where each sits in it (drawing only, off the compared model).
        Object.defineProperty(it, "steps_key", { value: stepsKey || "steps" });
        Object.defineProperty(it, "steps_at", { value: stringsAt(get(entry, stepsKey || "steps")) });
        out.push(it);
      }
    });
    return out;
  }

  function pyStrip(s) { return s.replace(/^\s+|\s+$/g, ""); }

  function deadline(d) {
    var when = or(str(get(d, "cancel_by")), or(str(get(d, "due_by")), ""));
    var marking = or(str(get(d, "marking")), or(str(get(d, "status")), ""));
    var text = pyStrip(when + " · " + marking + ": " + or(str(get(d, "text")), "") + ". " + or(str(get(d, "holds")), ""));
    return item(text, [], null, get(d, "status") === "open" || get(d, "status") === "carried_at_close");
  }

  function merchant(m) {
    var rows = MERCHANT_ROWS.filter(function (key) { return truthy(str(get(m, key))); }).map(function (key) { return [key, or(str(get(m, key)), "")]; });
    var its = strings(get(m, "items"));
    if (its.length) rows.push(["items", its.join(" · ")]);
    return {
      order_id: str(get(m, "order_id")),
      verified: get(m, "verified") === true,
      merchant_says: or(str(get(m, "merchant_says")), ""),
      we_say: or(str(get(m, "we_say")), ""),
      key_supplied: get(m, "key_source") === "supplied",
      approved_basis: str(get(m, "approved_basis")),
      rows: rows,
      steps: strings(get(m, "steps")),
    };
  }

  function told(t) {
    var parts = [str(get(t, "text")), str(get(t, "at")), str(get(t, "authority_text"))].filter(truthy);
    return item(parts.join(" · "), strings(get(t, "steps")), null, get(t, "authority") === "none");
  }

  // The errand's journey as the sealed report states it (model.py Move).
  function journeyOf(raw, at) {
    var out = [];
    seq(raw).forEach(function (e, i) {
      if (!isMap(e)) return;
      var entry = map(e);
      // A move with no key is still a move: capsulectl's page lists it as who moved, with no label.
      var key = or(str(get(entry, "key")), "");
      var facts = map(get(entry, "facts"));
      var pairs = [];
      Object.keys(facts).forEach(function (name) {
        var value = str(facts[name]);
        if (value !== null) pairs.push([name, value]);
      });
      out.push(withSrc({ by: or(str(get(entry, "by")), ""), key: key, step: str(get(entry, "step")), facts: pairs, classes: Array.isArray(get(facts, "classes")) ? strings(get(facts, "classes")) : null }, at ? at(i) : null));
    });
    return out;
  }

  // `capsuleId` names the sealed report; its `report` object is `raw`, at /agent_input/report of that record
  // (the standalone report's pair has the same shape, so one pointer reads either).
  function report(capsuleId, raw) {
    var base = function (path) { return inRecord(capsuleId, "/agent_input/report" + path); };
    var each = function (path) { return function (i) { return base(path + "/" + i); }; };
    var life = map(get(raw, "lifecycle"));
    var deadlines = seq(get(raw, "deadlines")).map(map);
    var anomalies = seq(get(raw, "anomalies")).map(map);
    var side = function (name) {
      var out = [];
      anomalies.forEach(function (a, i) {
        if (get(a, "side") === name) out.push(withSrc(item(or(str(get(a, "text")), ""), strings(get(a, "steps")), null, true), base("/anomalies/" + i)));
      });
      return out;
    };
    var r = {
      capsule_id: capsuleId,
      audience: or(str(get(raw, "audience")), ""),
      state: str(get(life, "state")),
      did: items(get(raw, "did"), "steps", each("/did")),
      money: str(get(map(get(raw, "money")), "text")),
      lifecycle: str(get(life, "text")),
      later: items(get(life, "later"), "capsule_id", each("/lifecycle/later")),
      may_change: str(get(life, "may_change")),
      as_of: str(get(life, "as_of")),
      scope: str(get(raw, "scope")),
      did_line: str(get(raw, "did_line")),
      instructions: str(get(raw, "instructions")),
      // A told line and a deadline join several members of their entry: the entry is their source.
      told: seq(get(raw, "told")).map(function (t, i) { return withSrc(told(map(t)), { derived: "told", from: [base("/told/" + i)] }); }),
      deadlines: deadlines.map(function (d, i) { return withSrc(deadline(d), { derived: "deadline", from: [base("/deadlines/" + i)] }); }),
      deadline_note: deadlines.length ? str(get(deadlines[0], "note")) : null,
      cancellations: seq(get(raw, "cancellations")).map(map).map(function (c, i) {
        var entry = withSrc({ proven: strings(get(c, "proven")), not_proven: strings(get(c, "not_proven")), confirmed: get(c, "merchant") === "confirmed", steps: strings(get(c, "steps")) }, base("/cancellations/" + i));
        // Where each text sits in the entry's list, which `strings` thins (drawing only, off the compared model).
        Object.defineProperty(entry, "steps_at", { value: stringsAt(get(c, "steps")) });
        Object.defineProperty(entry, "proven_at", { value: stringsAt(get(c, "proven")) });
        Object.defineProperty(entry, "not_proven_at", { value: stringsAt(get(c, "not_proven")) });
        return entry;
      }),
      merchant: seq(get(raw, "merchant")).map(function (m, i) {
        var entry = withSrc(merchant(map(m)), base("/merchant/" + i));
        Object.defineProperty(entry, "steps_at", { value: stringsAt(get(map(m), "steps")) });
        return entry;
      }),
      email_scope: str(get(raw, "email_scope")),
      agent_anomalies: side("agent"),
      counterparty_anomalies: side("counterparty"),
      withheld: strings(get(raw, "withheld")),
      journey: journeyOf(get(raw, "journey"), each("/journey")),
    };
    r.sources = sourcesOf(r, {
      capsule_id: inRecord(capsuleId, "/record/capsule_id"),
      audience: base("/audience"),
      state: base("/lifecycle/state"),
      money: base("/money/text"),
      lifecycle: base("/lifecycle/text"),
      may_change: base("/lifecycle/may_change"),
      as_of: base("/lifecycle/as_of"),
      scope: base("/scope"),
      did_line: base("/did_line"),
      instructions: base("/instructions"),
      deadline_note: base("/deadlines/0/note"),
      email_scope: base("/email_scope"),
      withheld: own(raw, "withheld") ? base("/withheld") : null,
    });
    return r;
  }

  // The sealed report's AUTHORITY blocks (capsule-viewer#383, line 5), which
  // report() leaves out as the frozen twin does: for each act, the layers it
  // relied on, in its sealed order, each with its time and step, and whether
  // they covered it. capsulectl writes them on the holder's own copy of a
  // deal sealed in typed records (evidencebook deal_report.go, the AUTHORITY
  // block; deal_authority.go). They are the holder's computation, shown as
  // sealed text: this page checks none of it. Null when the report has none.
  function authorityOf(raw) {
    var blocks = [];
    seq(get(raw, "authority")).forEach(function (b) {
      if (!isMap(b)) return;
      var layers = [];
      seq(get(b, "layers")).forEach(function (l) {
        if (!isMap(l)) return;
        var text = str(get(l, "text"));
        if (text === null) return;
        layers.push({ layer: or(str(get(l, "layer")), ""), at: str(get(l, "at")), text: text, note: or(str(get(l, "note")), null), step: str(get(l, "step")) });
      });
      blocks.push({ action: or(str(get(b, "action")), ""), step: str(get(b, "step")), covered: get(b, "covered") === true, layers: layers });
    });
    if (!blocks.length) return null;
    return { order: str(get(raw, "authority_order")), blocks: blocks };
  }

  // The referee an adjudicator's copy names (capsule-viewer#383, line 8):
  // the sealed report's own `referee`, beside its report (capsulectl seals the
  // adjudicator the copy is handed to; evidencebook deal_report.go
  // dealRefereeOf), on an adjudicator's copy only. Null otherwise. Whether the
  // other side named the same one is a check of both copies, not of this one.
  function refereeOf(reader, raw) {
    if (get(raw, "audience") !== "adjudicator") return null;
    var named = str(get(map(get(map(get(reader.v.bundle, "extensions")), EXTENSION)), "sealed_report"));
    if (named === null) return null;
    var payload = reader.standalone() ? reader.standaloneContent(named) : reader.payload(named);
    var referee = str(get(payload, "referee"));
    return truthy(referee) ? referee : null;
  }

  // The context, read once: headers by id and disclosed deal payloads.
  function Reader(v) {
    this.v = v;
    var headers = new Map();
    seq(v.bundle.records).map(map).forEach(function (r) {
      if (typeof r.capsule_id === "string") headers.set(r.capsule_id, r);
    });
    this.headers = headers;
  }
  Reader.prototype.payload = function (cid) {
    var value = this.v.disclosed(cid, "agent_input");
    return isMap(value) ? value : null;
  };
  Reader.prototype.disclosure = function (cid) {
    if (!this.headers.has(cid)) return "not_present";
    return this.payload(cid) !== null ? "disclosed" : "withheld";
  };
  Reader.prototype.isReport = function (cid) {
    var payload = this.payload(cid);
    if (payload !== null) return get(payload, "type") === REPORT_TYPE;
    return get(this.headers.get(cid) || {}, "action_id") === REPORT_ACTION_ID;
  };
  // The provider's billed token count a Mesh payer's receipt carries (capsule-viewer#1475, capsules-plugin#571):
  // the one record extensions["x-mesh-settlement-v1"].billed_usage points to, never one found by searching. null
  // without a pointer. A pointed record that is not a verified record on the log saying what was billed is
  // "unreadable": no figure is taken from it.
  Reader.prototype.billedUsage = function () {
    var pointer = map(map(map(this.v.bundle.extensions))["x-mesh-settlement-v1"]).billed_usage;
    if (pointer === undefined) return null;
    var unreadable = { state: "unreadable" };
    if (typeof pointer !== "string" || this.v.records.indexOf(pointer) < 0 || this.log(pointer) === null) return unreadable;
    var block = map(map(map(map(this.headers.get(pointer)).model_attestation).compute_attestation)["x-mesh-settlement-v1"]);
    var count = function (n) { return int(n) !== null && n >= 0 && Number.isSafeInteger(n); };
    if (block.phase !== "billed_usage" || block.usage_source !== "provider_billed" || block.amount_msat !== 0 || !count(block.prompt_tokens) || !count(block.completion_tokens)) return unreadable;
    // The cached tokens are part of the prompt count, never more than it.
    if (block.cached_tokens !== undefined && !(count(block.cached_tokens) && block.cached_tokens <= block.prompt_tokens)) return unreadable;
    var members = { prompt_tokens: block.prompt_tokens, completion_tokens: block.completion_tokens };
    if (block.cached_tokens !== undefined) members.cached_tokens = block.cached_tokens;
    var at = {};
    Object.keys(members).forEach(function (k) { at[k] = inRecord(pointer, "/record/model_attestation/compute_attestation/x-mesh-settlement-v1/" + k); });
    return Object.assign({ state: "stated" }, members, { sources: at });
  };
  // What the payer's final accounting states for the exchange (actionstate#2378): the one record
  // extensions["x-mesh-settlement-v1"].final_accounted points to, whose block is what capsules-plugin's
  // settlement_eligible carries. Where the billed usage is carried too it is another record, a billed_usage one, naming
  // the same exchange and terms. null without a pointer. Anything else, or a page on which a record's signature failed,
  // is "unreadable": no figure is taken.
  // capsules-plugin's settlement_eligible (deal_receipt.rs), as one check of the whole record: its members, its fixed
  // values and its block. The card reads nothing of a settlement record this has not passed. The one rule not here is
  // the host's exchange id, which a receipt does not state; the two carried records must name the same one.
  var FINAL_BLOCK_KEYS = ["v", "observed_by", "channel", "exchange_id", "event_ref", "terms_digest", "phase", "source", "amount_msat", "target_peer_id", "attempt"];
  var BILLED_BLOCK_KEYS = FINAL_BLOCK_KEYS.concat("prompt_tokens", "completion_tokens", "cached_tokens", "usage_source");
  var SETTLEMENT_RECORD_KEYS = ["capsule_id", "spec_version", "format_version", "canonicalization_id", "action_id", "action_type", "operator", "developer", "timestamp", "domain", "provenance", "model_attestation", "assurance", "disposition", "signature", "key_id", "chain"];
  function eligibleSettlement(record, phase) {
    var only = function (value, keys) { return isMap(value) && Object.keys(value).every(function (k) { return keys.indexOf(k) >= 0; }); };
    var hex = function (d) { return typeof d === "string" && /^[0-9a-f]{64}$/.test(d); };
    var count = function (n) { return Number.isSafeInteger(n) && n >= 0; };
    var r = map(record), attested = r.model_attestation, held = map(attested).compute_attestation;
    var block = map(map(held)["x-mesh-settlement-v1"]), assurance = map(r.assurance), disposition = r.disposition, chain = r.chain;
    var billed = phase === "billed_usage";
    var whole =
      only(r, SETTLEMENT_RECORD_KEYS) && (r.references === undefined || r.references === null) &&
      only(attested, ["model_id", "provider", "compute_attestation"]) && attested.model_id === "n/a-settlement-observation" && attested.provider === "mesh-llm" &&
      only(held, ["x-mesh-settlement-v1", "store_nonce"]) && hex(map(held).store_nonce) &&
      Object.keys(assurance).length === 3 && assurance.attestation_mode === "self_attested" && assurance.effect_mode === "not_applicable" &&
      (assurance.ledger_mode === "chained" || assurance.ledger_mode === "standalone") &&
      only(disposition, ["decision", "approver", "human_disposed", "verdict_class"]) && disposition.decision === "accept" && disposition.approver === "policy" && disposition.human_disposed === false && disposition.verdict_class === "executed" &&
      (chain === undefined || (isMap(chain) && Object.keys(chain).length === 2 && chain.relation === "follows" && hex(chain.parent_capsule_id)));
    if (!whole) return null;
    var ok =
      only(block, billed ? BILLED_BLOCK_KEYS : FINAL_BLOCK_KEYS) && block.v === 1 && block.observed_by === "payer" && block.channel === "payment.lifecycle.v1" && block.phase === phase &&
      typeof block.exchange_id === "string" && block.exchange_id !== "" && hex(block.event_ref) && hex(block.terms_digest) &&
      // The plugin's limit is in bytes.
      (block.target_peer_id === undefined || (typeof block.target_peer_id === "string" && block.target_peer_id !== "" && utf8(block.target_peer_id).length <= 128)) &&
      (block.attempt === undefined || count(block.attempt));
    if (!ok) return null;
    if (billed) {
      return block.source === "provider_asserted" && block.usage_source === "provider_billed" && block.amount_msat === 0 &&
        count(block.prompt_tokens) && count(block.completion_tokens) && (block.cached_tokens === undefined || count(block.cached_tokens)) ? block : null;
    }
    return block.source === "payer_asserted" && count(block.amount_msat) ? block : null;
  }
  Reader.prototype.accountedAmount = function () {
    var named = map(map(map(this.v.bundle.extensions))["x-mesh-settlement-v1"]);
    var self = this, pointer = named.final_accounted;
    if (pointer === undefined) return null;
    var unreadable = { state: "unreadable" };
    if (map(map(this.v.verification).strict_fail).signatures === true) return unreadable;
    var settled = function (cid, phase) {
      if (typeof cid !== "string" || self.v.records.indexOf(cid) < 0 || self.log(cid) === null) return null;
      return eligibleSettlement(self.headers.get(cid), phase);
    };
    var block = settled(pointer, "final_accounted");
    if (block === null) return unreadable;
    if (named.billed_usage !== undefined) {
      var billed = settled(named.billed_usage, "billed_usage");
      if (billed === null || billed.exchange_id !== block.exchange_id || billed.terms_digest !== block.terms_digest) return unreadable;
    }
    var stated = { state: "stated", amount_msat: block.amount_msat, source: inRecord(pointer, "/record/model_attestation/compute_attestation/x-mesh-settlement-v1/amount_msat") };
    // The node the payer's accounting names as paid: an id, no human name (#3667).
    if (block.target_peer_id !== undefined) stated.payee = { id: block.target_peer_id, source: inRecord(pointer, "/record/model_attestation/compute_attestation/x-mesh-settlement-v1/target_peer_id") };
    return stated;
  };
  // capsules-plugin's amount_check (actionstate#3959): the payer's node's own check of each settled amount against its
  // invoice, as the bundle's extension states it. Not signed with the records and not checked here, so only a failure
  // is ever said: a pass, a check not run or no member draws nothing. Any other shape is "unreadable".
  Reader.prototype.amountCheck = function () {
    var check = map(map(map(this.v.bundle.extensions))["x-mesh-settlement-v1"]).amount_check;
    if (check === undefined) return null;
    var count = function (n) { return int(n) !== null && n >= 0 && Number.isSafeInteger(n); };
    if (!isMap(check) || ["PASS", "FAIL", "NOT_PRESENT"].indexOf(check.status) < 0 || !count(check.settlements) || !count(check.failed) ||
        check.failed > check.settlements || (check.status === "FAIL") !== (check.failed > 0)) return { state: "unreadable" };
    if (check.status !== "FAIL") return null;
    var source = function (name) { return { bundle: "/extensions/x-mesh-settlement-v1/amount_check/" + name }; };
    return { state: "failed", failed: String(check.failed), settlements: String(check.settlements),
      sources: { failed: source("failed"), settlements: source("settlements") } };
  };
  // capsules-plugin's x-mesh-other-side-v1 (Mesh-LLM/capsules-plugin#755): the holder's node's own statement that the
  // other side's record matches, naming that record. Not signed with the records and not checked here. null for any
  // other shape, and for a member written for the other role.
  function otherSide(v, role) {
    var named = map(map(map(v.bundle).extensions))["x-mesh-other-side-v1"];
    if (!isMap(named) || named.statement !== "confirmed" || named.role !== role || typeof named.their_record_id !== "string" || !/^[0-9a-f]{64}$/.test(named.their_record_id)) return null;
    // The page says their record is not in this file, so a member naming one that is draws nothing.
    if (v.records.indexOf(named.their_record_id) >= 0) return null;
    return { their_record_id: named.their_record_id, source: { bundle: "/extensions/x-mesh-other-side-v1/their_record_id" } };
  }
  Reader.prototype.log = function (cid) {
    var coords = map(get(map(get(this.v.memberships, cid)), "log_coordinates"));
    var logId = str(get(coords, "log_id")), s = int(get(coords, "seq")), leaf = int(get(coords, "leaf_index"));
    return logId !== null && s !== null && leaf !== null ? { log_id: logId, seq: s, leaf_index: leaf } : null;
  };
  // The named report is the standalone record, not a record on the log.
  Reader.prototype.standalone = function () {
    var extensions = map(get(this.v.bundle, "extensions"));
    var named = str(get(map(get(extensions, EXTENSION)), "sealed_report"));
    return named !== null && !this.headers.has(named) && own(extensions, STANDALONE_EXTENSION);
  };
  // The report in x-deal-report/v0 when it is the named one; null when `named`
  // is a record on the log. This script cannot check that record's signature:
  // it is read only when its check passed (assurance.report_checked), as
  // capsulectl verify reported it or, on a page whose verifier reports none,
  // as the page's runtime checked it (EvidenceGraph.dealStandaloneReport,
  // #397), and shown with that status only.
  Reader.prototype.standaloneReport = function (named) {
    var content = this.standaloneContent(named);
    return content === null ? null : get(content, "report");
  };
  // The whole payload of the standalone report (its `report` is the text body).
  Reader.prototype.standaloneContent = function (named) {
    var self = this;
    if (this.headers.has(named)) return null;
    var block = map(get(map(get(this.v.bundle, "extensions")), STANDALONE_EXTENSION));
    var record = map(get(block, "record"));
    // An x-deal-v1 report signed with an ML-DSA key carries that key beside it (public_key), as capsulectl writes it.
    var keys = Object.keys(block).sort().join();
    var shaped = keys === "agent_input,record" || (keys === "agent_input,public_key,record" && own(map(get(this.v.bundle, "extensions")), EXTENSION_V1));
    if (get(record, "capsule_id") !== named || !shaped || get(record, "action_id") !== REPORT_ACTION_ID) {
      throw new Unavailable("the named report " + named + " is neither a record in the bundle nor the one in " + STANDALONE_EXTENSION);
    }
    if (this.v.assurance.report_checked !== "pass") throw new Unavailable("the verifier did not report a passing check of the standalone report");
    if (this.v.records.some(function (cid) { return self.isReport(cid); })) throw new Unavailable("a standalone report and a report record are both in the bundle");
    var content = map(get(block, "agent_input"));
    var rep = get(content, "report");
    if (get(content, "type") !== REPORT_TYPE || !isMap(rep)) throw new Unavailable("the standalone report carries no report object");
    return content;
  };
  Reader.prototype.sealedReport = function () {
    var self = this;
    var extension = map(get(map(get(this.v.bundle, "extensions")), EXTENSION));
    var named = str(get(extension, "sealed_report"));
    if (named === null) throw new Unavailable("the x-deal-v0 extension names no sealed report");
    var standalone = this.standaloneReport(named);
    if (standalone !== null) return [named, standalone];
    var disclosed = this.v.records.filter(function (cid) { return self.isReport(cid) && self.payload(cid) !== null; });
    if (!(disclosed.length === 1 && disclosed[0] === named)) {
      throw new Unavailable("disclosed deal reports are not exactly the named one, " + named);
    }
    var rep = get(this.payload(named) || {}, "report");
    if (!isMap(rep)) throw new Unavailable("the sealed report carries no report object");
    return [named, rep];
  };

  // Sources (the view-model note's section 2) of a model's plain members: each member whose value is not
  // null gets its source; a member with no value has none.
  function sourcesOf(model, srcs) {
    var out = {};
    Object.keys(srcs).forEach(function (k) {
      var v = model[k];
      if (v !== null && v !== undefined && srcs[k]) out[k] = srcs[k];
    });
    return out;
  }

  // `entryAt(member)`: the source of a member of this step's entry in the sealed report's `steps`, or null.
  function stepOf(reader, cid, entry, entryAt, citedAt) {
    entryAt = entryAt || function () { return null; };
    var payload = reader.payload(cid);
    var recordType = null;
    var recordTypeAt = null;
    var body = {};
    if (payload !== null) {
      var typed = str(get(payload, "type"));
      recordType = or(str(get(map(get(payload, EXTENSION)), "record_type")),
        or(str(get(payload, "record_type")), typed !== null && own(RECORD_TYPE_BY_TYPED, typed) ? typed : null));
      recordTypeAt = truthy(str(get(map(get(payload, EXTENSION)), "record_type"))) ? "/agent_input/" + EXTENSION + "/record_type"
        : truthy(str(get(payload, "record_type"))) ? "/agent_input/record_type" : "/agent_input/type";
      body = map(get(payload, "body"));
    }
    var key = or(recordType, "");
    var kind = own(RECORD_TYPE_BY_TYPED, key) ? RECORD_TYPE_BY_TYPED[key] : recordType;
    var section;
    if (kind !== null) section = own(SECTION_BY_RECORD_TYPE, kind) ? SECTION_BY_RECORD_TYPE[kind] : "other";
    else {
      var stepKind = or(str(get(entry, "kind")), "");
      section = own(SECTION_BY_STEP_KIND, stepKind) ? SECTION_BY_STEP_KIND[stepKind] : "other";
    }
    var step = {
      capsule_id: cid,
      disclosure: reader.disclosure(cid),
      section: section,
      record_type: recordType,
      log: reader.log(cid),
      key_id: str(get(reader.headers.get(cid) || {}, "key_id")),
      facts: facts(kind, body, payload === null ? null : function (path) { return inRecord(cid, "/agent_input/body" + path); }),
      line: str(get(entry, "line")),
      at: str(get(entry, "at")),
      n: int(get(entry, "n")),
    };
    step.sources = stepSources(step, cid, recordTypeAt, entryAt, citedAt || null);
    return step;
  }

  // A step the copy does not carry (not_present) is known only by the report entry that cites it.
  function stepSources(step, cid, recordTypeAt, entryAt, citedAt) {
    return sourcesOf(step, {
      capsule_id: step.disclosure !== "not_present" ? inRecord(cid, "/record/capsule_id") : (entryAt("capsule_id") || citedAt || null),
      record_type: recordTypeAt === null ? null : inRecord(cid, recordTypeAt),
      // Where the record sits on its log: the membership proof the page checked.
      log: { checked: "memberships", path: "/" + pointerKey(cid) + "/log_coordinates" },
      key_id: inRecord(cid, "/record/key_id"),
      line: entryAt("line"),
      at: entryAt("at"),
      n: entryAt("n"),
    });
  }

  function producerOf(payload) {
    var producer = map(or(get(map(get(payload, EXTENSION)), "producer"), get(payload, "producer")));
    var version = str(get(producer, "version"));
    if (version === null) return null;
    return or(str(get(producer, "name")), "an unnamed producer") + " " + version + " (" + or(str(get(producer, "commit")), "unknown") + ")";
  }

  function producerNameOf(payload) {
    var producer = map(or(get(map(get(payload, EXTENSION)), "producer"), get(payload, "producer")));
    return str(get(producer, "version")) === null ? null : str(get(producer, "name"));
  }

  // `at`: the sources of the opening's members, {step, text, commitment, label} (the text is the sealed
  // report's opening, shown only once this page checked it against the step's commitment).
  function committed(reader, stepId, commitmentOf, nonce, text, label, at) {
    label = label === undefined ? null : label;
    at = at || {};
    var out;
    if (stepId === null || reader.disclosure(stepId) === "not_present") out = { state: "not_present", step: stepId, text: null, label: label };
    else if (reader.payload(stepId) === null) out = { state: "withheld", step: stepId, text: null, label: label };
    else {
      var state = checkOpening(commitmentOf(reader.payload(stepId)), nonce, text);
      out = { state: state, step: stepId, text: state === "opened" ? str(text) : null, label: label };
    }
    out.sources = sourcesOf(out, {
      step: at.step || null,
      text: at.text ? { record: at.text.record, path: at.text.path, checked_against: at.commitment } : null,
      label: at.label || null,
    });
    return out;
  }

  // `reportId`: the sealed report whose `report` object is `raw` (report(), above).
  function askedOf(reader, raw, reportId) {
    var opening = map(get(raw, "asked_opening"));
    var stepId = str(get(raw, "asked_step"));
    return committed(reader, stepId, function (p) {
      return get(map(get(map(get(p, "body")), "intent")), "verbatim_commitment");
    }, get(opening, "nonce"), get(opening, "text"), null, {
      step: inRecord(reportId, "/agent_input/report/asked_step"),
      text: inRecord(reportId, "/agent_input/report/asked_opening/text"),
      commitment: stepId === null ? null : inRecord(stepId, "/agent_input/body/intent/verbatim_commitment"),
    });
  }

  function statementsOf(reader, raw, reportId) {
    return seq(get(raw, "representations")).map(map).map(function (r, i) {
      var index = int(get(r, "index"));
      var claimOf = function (payload) {
        var body = map(get(payload, "body"));
        if (index === null) return body;
        var claims = seq(get(body, "claims"));
        return index >= 0 && index < claims.length ? map(claims[index]) : {};
      };
      var commitmentOf = function (payload) {
        var c = claimOf(payload);
        return get(c, "source_kind") === "agent" ? get(c, "text_commitment") : null;
      };
      var stepId = str(get(r, "step"));
      var payload = stepId ? reader.payload(stepId) : null;
      var label = payload !== null ? str(get(claimOf(payload), "class")) : null;
      var claimAt = stepId === null ? null : "/agent_input/body" + (index === null ? "" : "/claims/" + index);
      var here = "/agent_input/report/representations/" + i;
      return committed(reader, stepId, commitmentOf, get(r, "nonce"), get(r, "text"), label, {
        step: inRecord(reportId, here + "/step"),
        text: inRecord(reportId, here + "/text"),
        commitment: claimAt === null ? null : inRecord(stepId, claimAt + "/text_commitment"),
        label: claimAt === null ? null : inRecord(stepId, claimAt + "/class"),
      });
    });
  }

  function partOf(step, name) {
    if (step === null || step === undefined) return "not_present";
    if (step.disclosure !== "disclosed") return step.disclosure;
    for (var i = 0; i < step.facts.length; i++) if (step.facts[i].name === name) return step.facts[i];
    return "not_present";
  }

  function headlineOf(steps, rootId, rep) {
    var opened = steps.find(function (s) { return s.section === "authorized"; }) || null;
    var it = partOf(opened, "item");
    if (it === "not_present") it = partOf(opened, "asked.item");
    var rootStep = steps.find(function (s) { return s.capsule_id === rootId; }) || null;
    var acted = rootStep !== null && rootStep.section === "acted" ? rootStep : (steps.slice().reverse().find(function (s) { return s.section === "acted"; }) || null);
    var head = { deal_type: partOf(opened, "deal_type"), item: it, amount: partOf(acted, "amount"), state: rep.state };
    // The step each part was read from, for its disclosure when the step does not disclose it (drawing only).
    Object.defineProperty(head, "part_steps", { value: { deal_type: opened && opened.capsule_id, item: opened && opened.capsule_id, amount: acted && acted.capsule_id } });
    return head;
  }

  function stepIn(model, cid) {
    return model.steps.find(function (s) { return s.capsule_id === cid; }) || null;
  }

  function copyAudience(v) {
    var raw = new Reader(v).sealedReport()[1];
    var audience = str(get(raw, "audience"));
    if (audience === null) throw new Unavailable("the sealed report names no audience");
    return audience;
  }

  function namedDeals(v) {
    var named = [];
    v.records.forEach(function (cid) {
      var payload = v.disclosed(cid, "agent_input");
      if (!isMap(payload)) return;
      var deal = or(str(get(map(get(payload, EXTENSION)), "deal_id")), or(str(get(payload, "deal_id")), str(get(payload, "chain_id"))));
      if (deal !== null && named.indexOf(deal) < 0) named.push(deal);
    });
    return named.sort(codepointCompare);
  }

  // model.build_receipt. `audience` null: the copy's own (see the file comment).
  function buildReceipt(v, audience) {
    if (!v.verified) throw new Unavailable("the bundle did not verify");
    var reader = new Reader(v);
    var sealed = reader.sealedReport();
    var reportId = sealed[0], raw = sealed[1];
    var rep = report(reportId, raw);
    if (audience !== null && rep.audience !== audience) throw new Unavailable("this copy was cut for " + rep.audience + ", not " + audience);

    var entries = new Map();
    var entryIndex = new Map();
    seq(get(raw, "steps")).map(map).forEach(function (e, i) {
      var cid = str(get(e, "capsule_id"));
      if (cid !== null) { entries.set(cid, e); entryIndex.set(cid, i); }
    });
    var entryAt = function (cid) {
      return function (member) { return entryIndex.has(cid) ? inRecord(reportId, "/agent_input/report/steps/" + entryIndex.get(cid) + "/" + member) : null; };
    };
    var order = v.records.filter(function (cid) { return !reader.isReport(cid); });
    var cited = Array.from(entries.keys());
    // Where each step the report cites is named: the first item naming it (a did, told or later item).
    var citedAt = new Map();
    rep.did.concat(rep.told, rep.later).forEach(function (i) {
      cited = cited.concat(i.steps);
      i.steps.forEach(function (cid) { if (!citedAt.has(cid) && i.src) citedAt.set(cid, { derived: "cited", from: [i.src.derived ? i.src.from[0] : i.src] }); });
    });
    cited.forEach(function (cid) {
      if (order.indexOf(cid) < 0 && !reader.isReport(cid)) order.push(cid);
    });
    var steps = order.map(function (cid) { return stepOf(reader, cid, entries.has(cid) ? entries.get(cid) : {}, entryAt(cid), citedAt.get(cid)); });
    v.records.forEach(function (cid) {
      if (!reader.isReport(cid)) return;
      var step = {
        capsule_id: cid, disclosure: reader.disclosure(cid), section: "report", record_type: cid === reportId ? REPORT_TYPE : null,
        log: reader.log(cid), key_id: str(get(reader.headers.get(cid), "key_id")), facts: [], line: null, at: null, n: null,
      };
      // The report's type is the one this page found the named report by (Reader.isReport), not a member it shows.
      step.sources = stepSources(step, cid, cid === reportId && reader.payload(cid) !== null ? "/agent_input/type" : null, function () { return null; });
      steps.push(step);
    });

    var payloads = v.records.map(function (cid) { return reader.payload(cid); }).filter(function (p) { return p !== null; });
    // Where each producer was read: the records whose payload names one (producerOf).
    var producerAt = [];
    v.records.forEach(function (cid) {
      var p = reader.payload(cid);
      if (p === null || producerOf(p) === null) return;
      producerAt.push(inRecord(cid, isMap(get(map(get(p, EXTENSION)), "producer")) ? "/agent_input/" + EXTENSION + "/producer" : "/agent_input/producer"));
    });
    var demo = payloads.some(function (p) {
      return get(map(get(p, EXTENSION)), "record_type") === "baseline" && get(map(get(p, "body")), "demo") === true;
    });
    var model = {
      deal_id: or(str(get(raw, "deal_id")), ""),
      demo: demo,
      headline: headlineOf(steps, v.root, rep),
      asked: askedOf(reader, raw, reportId),
      statements: statementsOf(reader, raw, reportId),
      steps: steps,
      report: rep,
      producers: distinct(payloads.map(producerOf)),
      producer_names: distinct(payloads.map(producerNameOf)),
      bundle_digest: v.assurance.bundle_digest,
      witnessed: v.assurance.witnesses,
      countersignatures: v.assurance.countersignatures,
      verification: v.verification,
      report_checked: reader.standalone() ? or(str(v.assurance.report_checked), null) : null,
    };
    // capsulectl's report, when the page was given one (CV3b): the holder's
    // own book's witness time (u219) and the countersign rung (line 9).
    // A mesh exchange is a payment, not a deal (#1356): a record came over the mesh's own channel.
    if (payloads.some(function (p) { return String(str(get(map(get(p, "x-deal-v0")), "channel"))).indexOf("org.mesh.") === 0; })) model.mesh_payment = true;
    // The software a Mesh payment's records name themselves (their `developer` member, with a version), for where their
    // content records no producer (#3798): one only where every record names it, several where they name more than one.
    if (model.mesh_payment) {
      var developerOf = function (cid) { var name = str(get(reader.headers.get(cid), "developer")); return name !== null && name.indexOf("/") > 0 ? name : null; };
      var named = v.records.filter(function (cid) { return developerOf(cid) !== null; });
      var developers = distinct(named.map(developerOf));
      if (developers.length > 1 || (developers.length === 1 && named.length === v.records.length)) {
        Object.defineProperty(model, "developers", { value: developers.map(function (name) {
          return { name: name, src: inRecord(named.find(function (cid) { return developerOf(cid) === name; }), "/record/developer") };
        }) });
      }
    }
    var closing = model.mesh_payment ? steps.find(function (s) { return s.record_type === "close"; }) : undefined;
    var closingBlock = closing === undefined || reader.payload(closing.capsule_id) === null ? null : map(get(reader.payload(closing.capsule_id), "x-deal-v0"));
    var closedAt = closingBlock === null ? "" : str(get(closingBlock, "at"));
    if (closedAt) model.closed_at = closedAt;
    var billed = model.mesh_payment ? reader.billedUsage() : null;
    if (billed !== null) model.billed = billed;
    var accounted = model.mesh_payment ? reader.accountedAmount() : null;
    if (accounted !== null) model.accounted = accounted;
    var amountCheck = model.mesh_payment ? reader.amountCheck() : null;
    if (amountCheck !== null) model.amount_check = amountCheck;
    var confirmed = model.mesh_payment ? otherSide(v, "payer") : null;
    if (confirmed !== null) model.other_side = confirmed;
    if (accounted !== null && accounted.state === "stated") {
      // The bill and the deal's own bitcoin figures are compared by a reader, so they share one unit (#1783): whole sat
      // only when every one is whole. Each keeps its own label; none is summed or subtracted.
      var figures = steps.reduce(function (all, step) { return all.concat((step.facts || []).filter(function (f) { return f.msat !== undefined; })); }, []);
      var texts = comparedAmountTexts(figures.map(function (f) { return f.msat; }).concat(String(accounted.amount_msat)));
      figures.forEach(function (f, i) { f.value = texts[i]; });
      accounted.text = texts[figures.length];
    }
    // A term of the agreement, read only from its record where this receipt carries it and the disclosure was checked (#3783).
    var terms = model.mesh_payment ? steps.find(function (s) { return s.section === "authorized"; }) : undefined;
    if (terms !== undefined && terms.disclosure === "disclosed" && get(map(get(map(get(reader.payload(terms.capsule_id), "body")), "recourse")), "refundable") === false) {
      Object.defineProperty(model, "not_refundable", { value: true });
    }
    if (v.assurance.book_witnessed) model.book_witnessed = v.assurance.book_witnessed;
    if (v.assurance.countersign_reported) model.countersign_reported = v.assurance.countersign_reported;
    if (reader.standalone() && v.assurance.report_checked_here === true) model.report_checked_here = true;
    model.headline.sources = sourcesOf(model.headline, { state: rep.sources.state || null });
    // Where each plain member the drawer shows as a value was read (the view-model note's section 2), as the
    // x-deal-v1 model's `sources`. Steps, facts, openings, report items and the report carry their own.
    model.sources = sourcesOf(model, {
      deal_id: inRecord(reportId, "/agent_input/report/deal_id"),
      producers: producerAt.length ? { derived: "producer", from: producerAt } : null,
      producer_names: producerAt.length ? { derived: "producer_name", from: producerAt } : null,
      bundle_digest: { checked: "bundle_digest" },
      report_checked: model.report_checked_here === true ? { checked: "report_check" } : { report: "x-deal-v0", path: "/status" },
      book_witnessed: { report: "x-deal-v0", path: "/witnessed" },
      countersign_reported: { report: "x-deal-v0", path: "/countersign" },
      closed_at: closedAt ? inRecord(closing.capsule_id, "/agent_input/x-deal-v0/at") : null,
    });
    return model;
  }

  // ---- the v1 deal receipt (evidencebook docs/design/461-deal-profile.md, section 9) ----
  //
  // A v1 deal has no close and no status a record holds: the holder's sealed
  // report lists each row with the status evidencebook's rowstatus computed,
  // and this page only shows it. It never computes or corrects one, and it
  // reads a word outside section 9's closed sets as an unknown version of the
  // report (the module declines), never as a word of its own.

  var V1_AUDIENCES = ["keep", "counterparty", "adjudicator", "audit"];
  var V1_START_STATES = ["started", "awaiting_agreement", "not_started"];
  var V1_START_BY = ["offerer_in_time", "acceptor_named", "first_act"];
  var V1_ROWS_STATES = ["listed", "not_started", "withheld"];
  var V1_STATUSES = ["not_reached", "not_due", "no_statement", "waiting", "uncontested", "agreed_so_far", "agreed", "in_disagreement", "in_dispute", "ruled"];
  var V1_VALUES = ["met", "not_met"];
  var V1_REMEDIES = ["none", "due", "made", "not_honoured", "not_counted"];
  var V1_SIDES = ["buyer", "seller"];
  var V1_CHECKS = ["passed", "failed", "not_run", "not_recomputed"];
  // The currencies with a known assetScale (dealprofile.AssetScale: BTC and internal/plugin/currency); a test holds the two together.
  var PAYMENT_CURRENCIES = " AED AFN ALL AMD ANG AOA ARS AUD AWG AZN BAM BBD BDT BGN BHD BIF BMD BND BOB BOV BRL BSD BTC BTN BWP BYN BZD CAD CDF CHE CHF CHW CLF CLP CNY COP COU CRC CUP CVE CZK DJF DKK DOP DZD EGP ERN ETB EUR FJD FKP GBP GEL GHS GIP GMD GNF GTQ GYD HKD HNL HTG HUF IDR ILS INR IQD IRR ISK JMD JOD JPY KES KGS KHR KMF KPW KRW KWD KYD KZT LAK LBP LKR LRD LSL LYD MAD MDL MGA MKD MMK MNT MOP MRU MUR MVR MWK MXN MXV MYR MZN NAD NGN NIO NOK NPR NZD OMR PAB PEN PGK PHP PKR PLN PYG QAR RON RSD RUB RWF SAR SBD SCR SDG SEK SGD SHP SLE SOS SRD SSP STN SVC SYP SZL THB TJS TMT TND TOP TRY TTD TWD TZS UAH UGX USD USN UYI UYU UYW UZS VED VES VND VUV WST XAF XCD XCG XOF XPF YER ZAR ZMW ZWG ";
  // xdealv1's owedAmount: exactly {amount_minor, currency}, a whole amount of zero or more, in one of those currencies.
  var owesMoney = function (owed) {
    var amount = int(get(owed, "amount_minor")), currency = str(get(owed, "currency"));
    return Object.keys(owed).sort().join() === "amount_minor,currency" && amount !== null && amount >= 0 && currency !== null && currency.length === 3 && PAYMENT_CURRENCIES.indexOf(" " + currency + " ") >= 0;
  };

  function closedWord(list, value, what) {
    if (typeof value !== "string" || list.indexOf(value) < 0) throw new Unavailable("the v1 report's " + what + " is not one of " + list.join(", "));
    return value;
  }
  function optionalWord(list, value, what) { return value === null || value === undefined ? null : closedWord(list, value, what); }
  // A row date is an RFC 3339 UTC time to the second, or the word not_set.
  var RFC3339_UTC = /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}Z$/;
  // The regex checks the shape; the round trip rejects a date Date.parse would silently move (30 February, hour 24).
  function validUtcTime(t) {
    if (!RFC3339_UTC.test(t)) return false;
    var ms = Date.parse(t);
    return !isNaN(ms) && new Date(ms).toISOString().slice(0, 19) + "Z" === t;
  }
  function rowDate(value, what) {
    var t = str(value);
    if (t === null || (t !== "not_set" && !validUtcTime(t))) {
      throw new Unavailable("the v1 report's " + what + " is neither an RFC 3339 UTC time nor not_set");
    }
    return t;
  }
  function flag(o, k, what) {
    var value = get(o, k);
    if (typeof value !== "boolean") throw new Unavailable("the v1 report's " + what + " is not a boolean");
    return value;
  }

  // The members section 9's report has; evidencebook's VerifyReport refuses any other.
  var V1_REPORT_MEMBERS = ["type", "profile", "deal_id", "audience", "nonce", "as_of", "deal_checkpoint", "pack_digest", "start", "settled", "rows_state", "rows", "rests_on", "report", "disputes", "rulings_unnamed", "status_fact", "referee", "not_counted", "replacement"];

  // Every field name section 9's report has, at any level. VerifyReport refuses a member spelled otherwise (another case, or
  // U+017F long s and U+212A Kelvin sign, which case-fold to s and k): the reader reads exact names only, and declines the
  // report rather than ignore a second spelling beside, or in place of, the one it reads.
  var V1_FIELD_NAMES = ["against", "agreement", "as_of", "audience", "basis", "by", "challenge_by", "check", "claimant", "conflict", "counted", "counterparty", "counterparty_kind", "counterparty_layer", "counterparty_proof", "current", "deal_checkpoint", "deal_id", "digest", "disputes", "due", "final", "finality", "fork_at", "forum", "id", "independence", "key_id", "last", "late", "local", "log_id", "mmr_size", "nonce", "others", "outcome", "owed", "owed_by", "own", "pack_digest", "profile", "record", "record_id", "referee", "relied_on", "remedy", "remedy_due", "remedy_made", "report", "rests_on", "root", "row", "rows", "rows_state", "ruling", "rulings_unnamed", "settled", "side", "size", "start", "state", "statements", "status", "status_fact", "time", "type", "url", "value", "window_end", "witnessed", "witnesses", "not_counted", "why"];
  function foldName(k) { return String(k).toUpperCase().toLowerCase(); }
  function refuseRespelledNames(node) {
    if (Array.isArray(node)) { node.forEach(refuseRespelledNames); return; }
    if (!isMap(node)) return;
    Object.keys(node).forEach(function (k) {
      if (V1_FIELD_NAMES.indexOf(k) < 0) {
        var folded = foldName(k);
        if (V1_FIELD_NAMES.some(function (n) { return foldName(n) === folded; })) throw new Unavailable("the v1 report has a member spelled otherwise than a field name: " + k);
      }
      // The report's text and a term's owed are free-form: their names are not the profile's.
      if (k !== "report" && k !== "owed") refuseRespelledNames(node[k]);
    });
  }

  function failV1(what) { throw new Unavailable("the v1 report's " + what); }

  // rests_on.counterparty.conflict (evidencebook#2240): present only when the other side signed a second agreement for
  // the offer. VerifyReport refuses a basis other than the two named; the page reads the member as given and declines a
  // shape VerifyReport would refuse. It states a fact, nothing about why (a restored store can cause it).
  function conflictOf(theirs) {
    if (!own(theirs, "conflict")) return null;
    var c = get(theirs, "conflict");
    if (!isMap(c)) failV1("rests_on.counterparty.conflict is not an object");
    var basis = str(get(c, "basis"));
    if (basis !== "first_received" && basis !== "named") failV1("rests_on.counterparty.conflict.basis is neither first_received nor named");
    var agreement = own(c, "agreement") ? str(get(c, "agreement")) : null;
    if (own(c, "agreement") && (agreement === null || agreement === "")) failV1("rests_on.counterparty.conflict.agreement is not a record id");
    var others = get(c, "others");
    if (!Array.isArray(others) || others.length === 0) failV1("rests_on.counterparty.conflict.others is not a list of agreements");
    return {
      basis: basis,
      agreement: agreement,
      others: others.map(function (o) {
        var id = isMap(o) ? str(get(o, "record_id")) : null;
        if (id === null || id === "") failV1("a rests_on.counterparty.conflict.others entry has no record_id");
        return id;
      }),
    };
  }

  // not_counted (actionstate x-deal-v1): the received records the holder keeps and does not count, rising by record id,
  // each with one of the three reasons. VerifyReport refuses any other shape, so the page declines it too.
  var V1_NOT_COUNTED_WHY = [
    "kept, but not counted: this record does not follow the record before it in the other side's book; keep the file, and if there is a dispute, show it to the referee",
    "kept, but not counted: this record names a different agreement, not this deal's; keep the file, and if there is a dispute, show it to the referee",
    "kept, but not counted: it follows a record in the other side's book that is itself not counted; keep the file, and if there is a dispute, show it to the referee",
  ];
  function notCountedOf(content) {
    if (!own(content, "not_counted")) return [];
    var list = get(content, "not_counted");
    if (!Array.isArray(list) || list.length === 0) failV1("not_counted is not a non-empty list");
    var last = "";
    return list.map(function (n) {
      if (isMap(n) && Object.keys(n).some(function (k) { return k !== "record_id" && k !== "why"; })) failV1("not_counted entry has a member that is neither record_id nor why");
      var id = isMap(n) ? str(get(n, "record_id")) : null;
      if (id === null || !/^[0-9a-f]{64}$/.test(id) || id <= last) failV1("not_counted is not record ids in rising order");
      last = id;
      return { record_id: id, why: closedWord(V1_NOT_COUNTED_WHY, get(n, "why"), "not_counted why") };
    });
  }

  // What a pack's own term owes, beside its id (#2850; the design's "Row text"): its plain values as the signed row
  // holds them. A nested value and a digest are left out; the amount is shown as money, never as `amount_minor`.
  function owedTerms(owed) {
    if (!isMap(owed)) return [];
    return Object.keys(owed).filter(function (k) {
      var v = owed[k];
      // A plain member name only: its JSON pointer is the source the page records, and sources are space-separated.
      if (k === "currency" || !/^[A-Za-z0-9_]+$/.test(k)) return false;
      if (k === "amount_minor") return int(v) !== null && str(owed.currency) !== null;
      return (typeof v === "number" || typeof v === "boolean" || (typeof v === "string" && v !== "" && !/^(sha256:)?[0-9a-f]{64}$/.test(v)));
    });
  }
  function dealRow(raw) {
    if (!isMap(raw)) throw new Unavailable("a row of the v1 report is not an object");
    var r = raw;
    var id = str(get(r, "id"));
    if (id === null || id === "") throw new Unavailable("a row of the v1 report has no id");
    var ruling = get(r, "ruling");
    // section 9: the first final ruling rowstatus applied, or on a row not ruled the latest ruling not marked final (a
    // provisional ruling, evidencebook#2550), or null. As VerifyReport: final only on a ruled row, a provisional ruling
    // only on a row that is not and always with its record digest, which a final ruling sealed before #2550 may lack.
    var rulingFinal = ruling !== null && isMap(ruling) ? flag(ruling, "final", "ruling final") : null;
    if (ruling !== null && !isMap(ruling)) throw new Unavailable("the v1 report's ruling is not an object or null");
    if (ruling !== null && (rulingFinal === true) !== (get(r, "status") === "ruled")) throw new Unavailable("the v1 report's ruling is final exactly on a ruled row");
    var rulingDigest = isMap(ruling) && own(ruling, "digest") ? str(get(ruling, "digest")) : null;
    if (isMap(ruling) && own(ruling, "digest") && (rulingDigest === null || !/^[0-9a-f]{64}$/.test(rulingDigest))) throw new Unavailable("the v1 report's ruling digest is not 64 lowercase hex");
    if (ruling !== null && rulingFinal !== true && rulingDigest === null) throw new Unavailable("the v1 report's provisional ruling has no digest");
    // A ruling names its side, buyer, seller or null, and always carries the member.
    if (ruling !== null && !own(ruling, "against")) throw new Unavailable("the v1 report's ruling has no against member");
    // section 10: the adjudicator's own deadline for challenging the ruling, absent where the ruling states none; a value
    // VerifyReport would refuse declines the report. Never derived from window_end or a default window (#1586).
    var challengeBy = null;
    if (isMap(ruling) && own(ruling, "challenge_by")) {
      challengeBy = str(get(ruling, "challenge_by"));
      if (challengeBy === null || !validUtcTime(challengeBy)) throw new Unavailable("the v1 report's ruling challenge_by is not an RFC 3339 UTC time to the second");
    }
    // section 10: the producer's finding of the ruling's finality as of as_of, as the History card counts it (evidencebook#2593);
    // absent from a report built before it. The page shows it and never derives it where it is present. A value VerifyReport would
    // refuse, another word or final on a ruling not marked final, declines the report.
    var rulingFinality = null;
    if (isMap(ruling) && own(ruling, "finality")) {
      rulingFinality = str(get(ruling, "finality"));
      if (rulingFinality !== "final" && rulingFinality !== "provisional") throw new Unavailable("the v1 report's ruling finality is not final or provisional");
      if (rulingFinality === "final" && rulingFinal !== true) throw new Unavailable("the v1 report's ruling finality is final on a ruling not marked final");
    }
    var relied = get(r, "relied_on");
    if (!Array.isArray(relied)) throw new Unavailable("the v1 report's row relied_on is not an array");
    // VerifyReport refuses a null or mistyped list or object where section 9 has one.
    if (!isMap(get(r, "owed"))) throw new Unavailable("the v1 report's row owed is not an object");
    var late = get(r, "late");
    if (own(r, "late")) {
      if (!isMap(late) || !Array.isArray(get(late, "statements")) || !Array.isArray(get(late, "disputes"))) throw new Unavailable("the v1 report's row late is not {statements, disputes} lists");
    }
    return {
      id: id,
      owed_by: or(str(get(r, "owed_by")), ""),
      // Whether this is a payment row (xdealv1 PaymentRows): recomputed, and owing exactly {amount_minor, currency}.
      payment_row: get(r, "check") !== "not_recomputed" && owesMoney(map(get(r, "owed"))),
      // What the term owes, as the report states it ({amount_minor, currency}; both null for a term that owes no money).
      owed: { amount_minor: int(get(get(r, "owed"), "amount_minor")), currency: str(get(get(r, "owed"), "currency")) },
      due: rowDate(get(r, "due"), "due"),
      window_end: rowDate(get(r, "window_end"), "window_end"),
      status: closedWord(V1_STATUSES, get(r, "status"), "row status"),
      value: optionalWord(V1_VALUES, get(r, "value"), "row value"),
      remedy: optionalWord(V1_REMEDIES, get(r, "remedy"), "row remedy"),
      remedy_made: flag(r, "remedy_made", "row remedy_made"),
      local: flag(r, "local", "row local"),
      check: closedWord(V1_CHECKS, get(r, "check"), "row check"),
      // `late` (optional in section 9, undefined until rowstatus reports it) is not read: the page shows no late line.
      ruling: isMap(ruling)
        ? { value: or(str(get(ruling, "value")), ""), against: optionalWord(V1_SIDES, get(ruling, "against"), "ruling against"),
            // The verifier's finding that the adjudicator is run by an operator that also runs a party (capsulectl, not the
            // page's check); absent unless the producer writes it (evidencebook#1186). Nothing else is read as "independent".
            independence: str(get(ruling, "independence")) === "shared_operator" ? "shared_operator" : null,
            // The ruling's own record id (section 9), and its record digest, which a challenge names (null on a final
            // ruling sealed before evidencebook#2550).
            record: str(get(ruling, "record")), digest: rulingDigest,
            // False for a provisional ruling: shown as provisional, never as decided.
            final: rulingFinal === true,
            // "final", "provisional" or null for a report without the member (an older one): the card's own finding as of as_of.
            finality: rulingFinality }
        : null,
      challenge_by: challengeBy,
      relied_on: relied.map(function (e) {
        if (!isMap(e)) throw new Unavailable("a relied_on entry of the v1 report is not an object");
        var time = str(get(e, "time"));
        var named = flag(e, "witnessed", "relied_on named-witness flag");
        // A time is given exactly when a named witness receipt gives it (section 9).
        if (named !== (time !== null)) throw new Unavailable("a relied_on entry's named-witness flag does not match its time");
        return { record: or(str(get(e, "record")), ""), side: or(str(get(e, "side")), ""), time: time, named_witness: named };
      }),
    };
  }

  // The ruling a page offers to challenge: the open deadline that ends first, else one that states no deadline (the later
  // dispute window's first), else none, where every stated deadline has passed at the status time (#564).
  function offeredRuling(rulings, statusMs) {
    var open = rulings.filter(function (r) { return r.challenge_by !== null && !(Date.parse(r.challenge_by) <= statusMs); });
    if (open.length) return open.reduce(function (a, r) { return Date.parse(r.challenge_by) < Date.parse(a.challenge_by) ? r : a; });
    var unstated = rulings.filter(function (r) { return r.challenge_by === null; });
    return unstated.find(function (r) { return validUtcTime(r.window_end) && Date.parse(r.window_end) > statusMs; }) || unstated[0];
  }

  // Reader.sealedReport's twin for v1: the named report is always standalone (section 9).
  Reader.prototype.dealReportV1 = function () {
    var extensions = map(get(this.v.bundle, "extensions"));
    if (own(extensions, EXTENSION)) throw new Unavailable("a deal has one version: the bundle carries x-deal-v0 beside x-deal-v1");
    var named = str(get(map(get(extensions, EXTENSION_V1)), "sealed_report"));
    if (named === null) throw new Unavailable("the x-deal-v1 extension names no sealed report");
    if (!own(extensions, STANDALONE_EXTENSION)) throw new Unavailable("the v1 report is standalone and the bundle carries none in " + STANDALONE_EXTENSION);
    var content = this.standaloneContent(named);
    if (content === null) throw new Unavailable("the v1 report is a record on a log; a v1 report travels standalone");
    return [named, content];
  };

  // The x-deal-v1 extension's book (evidencebook#588, docs/design/461-deal-profile.md section 9, "The payment legs
  // and the bundle extension"; dealprofile/xdealv1/report_bundle.go, ReportBook). The extension is exactly
  // {sealed_report, book}; book is {agreement, relied_on} and, as the view-model note's section 4 item 1 and
  // evidencebook#861 add, an optional `offer` (the holder's own offer, its sent pair {record, agent_input}, #498), and on a full adjudicator copy
  // `records` (every record of the holder's deal book, by record id) and `received` ({log_id, records, proofs}: the
  // copy of the other side's book it holds, only beside records). relied_on holds, keyed by record id, the book pair of
  // every record the holder's rows rely on, so a leg is read by its relied_on id. VerifyReportBundle refuses a bundle
  // without the book, so this page does too. It checks the shape and that each key is its pair's Capsule id; it does
  // not check who signed a record or the logs (the check capsulectl runs does that, and a v1 receipt is drawn only on
  // capsulectl's answer, #405), so the side shown is the report's own. It picks no leg and derives no verdict from
  // one: `check` stays the only verdict.
  var V1_BOOK_MEMBERS = ["agreement", "relied_on", "offer", "opening", "records", "received", "words", "replacement"];
  function bookPair(pair) {
    if (!isMap(pair) || !isMap(get(pair, "record"))) throw new Unavailable("a book pair of the x-deal-v1 extension is not a Capsule pair");
    return pair;
  }
  function bookPairs(pairs, what) {
    if (!isMap(pairs)) throw new Unavailable("the x-deal-v1 extension's " + what + " is not an object");
    Object.keys(pairs).forEach(function (k) {
      if (get(get(bookPair(pairs[k]), "record"), "capsule_id") !== k) throw new Unavailable("a book pair's Capsule id is not its key in the x-deal-v1 extension: " + k);
    });
    return pairs;
  }
  // A replaced agreement (actionstate#3809): the report's `replacement` and the book's, both or neither, on the two sides'
  // own copies only. The book's is {offer, replaced, agreements}, each a book pair. As with the rest of the book, the page
  // checks the shape; capsulectl's check is what says the records show the member. It draws none of the newer terms.
  function replacementBook(book) {
    var agreements = get(book, "agreements");
    if (!isMap(book) || Object.keys(book).some(function (k) { return ["offer", "replaced", "agreements"].indexOf(k) < 0; }) ||
        (own(book, "agreements") && !(Array.isArray(agreements) && agreements.length === 2))) throw new Unavailable("the x-deal-v1 extension's replacement is not {offer, replaced, agreements}");
    [get(book, "offer")].concat(own(book, "replaced") ? [get(book, "replaced")] : [], agreements || []).forEach(bookPair);
    return { agreed: own(book, "agreements") };
  }
  function replacementShown(member, keys) {
    var hex = function (d) { return typeof d === "string" && /^[0-9a-f]{64}$/.test(d); };
    var state = closedWord(["replaced", "not_agreed"], get(member, "state"), "replacement state");
    closedWord(["buyer", "seller"], get(member, "by"), "replacement by");
    var ids = get(member, "agreements");
    var rising = Array.isArray(ids) && ids.length === 2 && ids.every(hex) && ids[0] < ids[1];
    if (Object.keys(member).some(function (k) { return keys.indexOf(k) < 0; }) || !hex(get(member, "offer")) || !validUtcTime(get(member, "at")) ||
        (state === "replaced" ? !rising : own(member, "agreements"))) throw new Unavailable("the v1 report's replacement is not as section 9 has it");
  }
  function dealBook(extension, keep) {
    Object.keys(extension).forEach(function (k) {
      if (k !== "sealed_report" && k !== "book") throw new Unavailable("the x-deal-v1 extension has a member section 9 does not: " + k);
    });
    var book = get(extension, "book");
    if (!isMap(book)) throw new Unavailable("the x-deal-v1 extension carries no book object");
    Object.keys(book).forEach(function (k) {
      if (V1_BOOK_MEMBERS.indexOf(k) < 0) throw new Unavailable("the x-deal-v1 extension's book has a member section 9 does not: " + k);
    });
    if (!isMap(get(book, "agreement")) || !isMap(get(book, "relied_on"))) throw new Unavailable("the x-deal-v1 extension's book has no agreement and relied_on objects");
    // The holder's own words (actionstate#3405): their own copy carries them, and no other. The page only lets them
    // through: it reads nothing from them and draws nothing, and says nothing about them. capsulectl's check is what
    // checks them.
    // A words member that is null reads as left out, as capsulectl's check reads it (x-deal-v1 PROFILE.md).
    var words = get(book, "words");
    if (words !== null) {
      if (!keep) throw new Unavailable("the x-deal-v1 extension's book carries words on a copy that is not the holder's own");
      if (!isMap(words) || Object.keys(words).length !== 2 || !Array.isArray(get(words, "checkpoints")) || !get(words, "checkpoints").length ||
          !Array.isArray(get(words, "lines")) || !get(words, "lines").length) throw new Unavailable("the x-deal-v1 extension's words is not {checkpoints, lines}");
    }
    var out = {
      agreement: get(book, "agreement"),
      relied: bookPairs(get(book, "relied_on"), "relied_on"),
      offer: own(book, "offer") ? bookPair(get(book, "offer")) : null,
      // The buyer's opening intent and the seller's name openings (evidencebook#1174): present only on a buyer's
      // stand-alone keep copy. Read by sellerOf, which draws a name only once this page has checked it; a member that is
      // not an object is no opening, so the page says the seller is not named instead of refusing the copy.
      opening: own(book, "opening") && isMap(get(book, "opening")) ? get(book, "opening") : null,
      words: words !== null,
      replacement: own(book, "replacement") && replacementBook(get(book, "replacement")),
      records: own(book, "records") ? bookPairs(get(book, "records"), "records") : null,
      received: null,
    };
    if (own(book, "received")) {
      // evidencebook VerifyReportBundle: received is carried only with records, in a full adjudicator copy.
      if (out.records === null) throw new Unavailable("the x-deal-v1 extension's book carries received without records");
      var received = get(book, "received");
      if (!isMap(received) || str(get(received, "log_id")) === null || !Array.isArray(get(received, "proofs"))) throw new Unavailable("the x-deal-v1 extension's received is not {log_id, records, proofs}");
      out.received = bookPairs(get(received, "records"), "received records");
    }
    return out;
  }

  // A money member of a settlement as recorded: its value counted in 10^-assetScale of assetCode. A member
  // this cannot write that way (the draft allows any scale and any digit string) is shown as recorded, never
  // a reason to decline the receipt.
  // The payer's leg records `amount`, the payee's `received` and `receive_fee` (draft-mih-agent-settlement-records).
  var LEG_MONEY = ["amount", "received", "receive_fee"];
  function legAmount(a) {
    if (!isMap(a)) return "-";
    var value = str(get(a, "value")), code = str(get(a, "assetCode")), scale = int(get(a, "assetScale"));
    if (value === null || !/^-?\d+$/.test(value) || code === null || code === "" || scale === null || scale < 0 || scale > 255) {
      return [value, code, scale === null ? null : "scale " + scale].filter(function (x) { return x !== null; }).join(" ") || "-";
    }
    var sign = value.charAt(0) === "-" ? "-" : "";
    var digits = value.replace("-", "").padStart(scale + 1, "0");
    var whole = digits.slice(0, digits.length - scale), part = scale ? "." + digits.slice(digits.length - scale) : "";
    // As amountText says a US dollar amount (#1783); another currency is shown as recorded.
    if (code === "USD") return sign + amountText(value.replace("-", ""), "USD", scale);
    return scale ? sign + whole + part + " " + code : value + " " + code;
  }

  // The payment reference type of cash (#3433).
  var CASH_REF = "x-deal-v1.cash";

  // One leg, as its record states it: the settlement member's names and values, the record id, and the side
  // the report names (or, in a copy that withholds the rows, the settlement's own sealer_role).
  function readLeg(record, id, side) {
    var settlement = get(record, "settlement");
    if (!isMap(settlement)) throw new Unavailable("a leg's settlement is not an object");
    var leg = str(get(settlement, "leg")), status = str(get(settlement, "status"));
    if (leg === null || status === null) throw new Unavailable("a leg's settlement has no leg and status");
    var ref = get(settlement, "payment_ref");
    var read = {
      record: id,
      // Where the leg's members are read: its record's settlement (section 2, money).
      src: inRecord(id, "/record/settlement"),
      side: side,
      sealer_role: str(get(settlement, "sealer_role")),
      leg: leg,
      status: status,
      // Each money member: its name, as an older line says it (legAmount), and as recorded.
      money: LEG_MONEY.filter(function (k) { return own(settlement, k); }).map(function (k) { return [k, legAmount(get(settlement, k)), get(settlement, k)]; }),
      observed_at: str(get(settlement, "observed_at")),
      payment_ref: isMap(ref) ? paymentRef(ref) : null,
    };
    // Cash the recorder says they received (#3433): their own statement, with no reference. Only a payee leg
    // carries it, with an empty value and no other member; any other shape is shown as any reference is.
    if (leg === "payee_observed" && isMap(ref) && get(ref, "type") === CASH_REF && get(ref, "value") === "" &&
        Object.keys(ref).length === 2) read.cash = true;
    return read;
  }

  // A copy that withholds the rows (an adjudicator's) ties no record to a term: every settle leg the book holds,
  // in the book's order, with no side but the settlement's own sealer_role.
  function bookLegs(relied) {
    return Object.keys(relied).filter(function (k) { return own(get(relied[k], "record"), "settlement") && !givesBack(get(relied, k)); })
      .map(function (k) { return readLeg(get(relied[k], "record"), k, null); });
  }

  // True for a book entry that records a refund or a remedy's payment: the settle's body names what it reverses or remedies.
  function givesBack(entry) {
    var body = map(get(map(get(entry, "payload")), "body"));
    return own(body, "reverses") || own(body, "remedy_for");
  }

  // Marks each relied-on refund or remedy payment the payment check read none of (PROFILE section 10, #3473).
  // One a row already relied on before that rule (it states the row, it is the row's first remedy, or it is a
  // named record of the terms) is not marked. `named` is the carried offer's named records, or null without one.
  function markNotChecked(rows, relied, named) {
    var ext = function (id) { return map(get(map(get(get(relied, id), "payload")), EXTENSION_V1)); };
    var sides = {};
    rows.forEach(function (row) { row.relied_on.forEach(function (e) { sides[e.record] = e.side; }); });
    // A named record is listed on every row, and is the first record of its book with a name's mark.
    var isNamed = function (e) {
      if (!rows.every(function (row) { return row.relied_on.some(function (x) { return x.record === e.record; }); })) return false;
      return seq(get(ext(e.record), "marks")).some(function (mark) {
        if (named !== null && str(get(map(get(named, mark)), "side")) !== e.side) return false;
        return !Object.keys(relied).some(function (id) {
          return sides[id] === e.side && int(get(ext(id), "seq")) < int(get(ext(e.record), "seq")) && seq(get(ext(id), "marks")).indexOf(mark) >= 0;
        });
      });
    };
    rows.forEach(function (row) {
      var read = row.relied_on.filter(function (e) { return own(relied, e.record); }).map(function (e) {
        return { e: e, body: map(get(map(get(get(relied, e.record), "payload")), "body")), seq: int(get(ext(e.record), "seq")) };
      });
      var remedy = read.filter(function (r) { return r.e.side === row.owed_by && str(get(map(get(r.body, "remedy_for")), "row")) === row.id; })
        .sort(function (a, b) { return a.seq - b.seq; })[0];
      read.forEach(function (r) {
        var states = seq(get(r.body, "statements")).some(function (st) { return str(get(map(st), "row")) === row.id; });
        r.e.not_checked = givesBack(get(relied, r.e.record)) && own(get(get(relied, r.e.record), "record"), "settlement") && !states && r !== remedy && !isNamed(r.e);
      });
    });
  }

  // Whether a step's record is a refund or remedy payment the payment check did not read: every one but those a row
  // relied on before the rule (markNotChecked). One no row lists is unread too: a copy that withholds the rows ties
  // no record to a term, and a copy lists none where its row's payment was not worked out. One any row relies on as
  // an exception is not marked, even where another row lists it too.
  function stepNotChecked(model, step) {
    if (!step.refund || step.leg === null) return false;
    var entries = [];
    model.rows.forEach(function (row) { row.relied_on.forEach(function (e) { if (e.record === step.record) entries.push(e); }); });
    return entries.every(function (e) { return e.not_checked === true; });
  }

  function legsOf(rows, rowsState, relied) {
    // Rows listed: the book holds exactly the records they name (section 9).
    if (rowsState === "listed") {
      var named = {};
      rows.forEach(function (row) { row.relied_on.forEach(function (e) { named[e.record] = true; }); });
      Object.keys(relied).forEach(function (k) { if (!own(named, k)) throw new Unavailable("the x-deal-v1 extension's book holds a record no row relies on: " + k); });
    }
    return rows.map(function (row) {
      var legs = [];
      row.relied_on.forEach(function (e) {
        if (!own(relied, e.record)) throw new Unavailable("a record a row relies on is not in the x-deal-v1 extension's book: " + e.record);
        var record = get(get(relied, e.record), "record");
        // The record's type as its book payload states it (statement, settle, ...), or null: read only to
        // say why no payment record is shown (#432), never for a verdict.
        e.record_type = str(get(map(get(map(get(get(relied, e.record), "payload")), EXTENSION_V1)), "record_type"));
        if (!own(record, "settlement") || givesBack(get(relied, e.record))) return;
        var leg = readLeg(record, e.record, e.side);
        // Where the side was read: the report's relied_on entry (set by buildDeal before the legs are read).
        leg.side_src = e.src ? at(e.src, "/side") : null;
        legs.push(leg);
      });
      return legs;
    });
  }

  function buildDeal(v, audience) {
    if (!v.verified) throw new Unavailable("the bundle did not verify");
    var reader = new Reader(v);
    var sealed = reader.dealReportV1();
    var content = sealed[1];
    if (get(content, "profile") !== EXTENSION_V1) throw new Unavailable("the sealed report is not an x-deal-v1 report");
    refuseRespelledNames(content);
    Object.keys(content).forEach(function (k) { if (V1_REPORT_MEMBERS.indexOf(k) < 0) throw new Unavailable("the v1 report has a member section 9 does not: " + k); });
    var cut = closedWord(V1_AUDIENCES, get(content, "audience"), "audience");
    if (audience !== null && cut !== audience) throw new Unavailable("this copy was cut for " + cut + ", not " + audience);
    var startRaw = map(get(content, "start"));
    // The report's `start` is the agreement's state (section 2, agreement.state), never the deal's status.
    var agreementState = sourced({
      state: closedWord(V1_START_STATES, get(startRaw, "state"), "start state"),
      local: flag(startRaw, "local", "start local"),
      by: optionalWord(V1_START_BY, get(startRaw, "by"), "start by"),
    }, inRecord(sealed[0], "/agent_input/start"));
    var keep = cut === "keep";
    if (!isMap(get(content, "report"))) throw new Unavailable("the v1 report's report text is not an object");
    var unnamed = get(content, "rulings_unnamed");
    // Both are left out at zero (section 9), so a present one is a positive count, or a non-empty list.
    if (own(content, "rulings_unnamed") && (int(unnamed) === null || unnamed < 1)) throw new Unavailable("the v1 report's rulings_unnamed is not a positive count");
    if (own(content, "disputes") && (!Array.isArray(get(content, "disputes")) || !get(content, "disputes").length)) throw new Unavailable("the v1 report's disputes is not a non-empty list");
    var rowsState = closedWord(V1_ROWS_STATES, get(content, "rows_state"), "rows_state");
    var rawRows = get(content, "rows");
    if (!Array.isArray(rawRows)) throw new Unavailable("the v1 report's rows is not an array");
    var rows = rawRows.map(function (raw) {
      var row = dealRow(raw);
      var terms = word("deal.term." + row.id) === null ? owedTerms(get(raw, "owed")) : [];
      if (terms.length) {
        row.owed_terms = terms;
        row.owed_values = get(raw, "owed");
      }
      return row;
    });
    // Each row's and each relied_on entry's place in the sealed report, for the drawer's source tags (#488).
    rows.forEach(function (row, i) {
      row.src = inRecord(sealed[0], "/agent_input/rows/" + i);
      row.relied_on.forEach(function (e, j) { e.src = inRecord(sealed[0], "/agent_input/rows/" + i + "/relied_on/" + j); });
    });
    // A shared copy carries no record time and no named-witness column (u219, u238, u239): not in the model either.
    if (!keep) rows.forEach(function (row) { row.relied_on.forEach(function (e) { e.time = null; e.named_witness = null; }); });
    // As VerifyReport: a ruling the report says is final, with a challenge_by, is final only when the report's as_of is a UTC time after it.
    var reportAsOf = str(get(content, "as_of"));
    rows.forEach(function (row) {
      if (row.ruling !== null && row.ruling.finality === "final" && row.challenge_by !== null &&
          !(reportAsOf !== null && validUtcTime(reportAsOf) && Date.parse(reportAsOf) > Date.parse(row.challenge_by)))
        throw new Unavailable("the v1 report's ruling finality is final at or before its challenge_by");
    });
    var book = dealBook(map(get(map(get(v.bundle, "extensions")), EXTENSION_V1)), keep);
    var replaced = own(content, "replacement");
    if (replaced !== (book.replacement !== false)) throw new Unavailable("the v1 report and its book carry replacement together or not at all");
    if (replaced) {
      if (!keep && cut !== "counterparty") throw new Unavailable("only the two sides' own copies carry replacement");
      replacementShown(map(get(content, "replacement")), ["state", "offer", "by", "at", "agreements"]);
      // Both new agreements are in the book exactly when the report says the old one was replaced.
      if ((get(map(get(content, "replacement")), "state") === "replaced") !== book.replacement.agreed) throw new Unavailable("the v1 report and its book do not agree that both new agreements are carried");
    }
    var relied = book.relied;
    var legs = legsOf(rows, rowsState, relied);
    rows.forEach(function (row, i) { row.legs = legs[i]; });
    var offered = book.offer !== null ? map(get(map(get(map(get(map(get(book.offer, "agent_input")), "body")), "terms_rows")), "named")) : null;
    markNotChecked(rows, relied, offered);
    var withheldLegs = rowsState === "withheld" ? bookLegs(relied) : [];
    if (!keep) rows.concat([{ legs: withheldLegs }]).forEach(function (row) { seq(row.legs).forEach(function (l) { l.observed_at = null; }); });
    // section 9: an adjudicator's copy, and only it, withholds the rows.
    if ((rowsState === "withheld") !== (cut === "adjudicator")) throw new Unavailable("the v1 report's rows_state is withheld exactly on an adjudicator's copy");
    if (rowsState !== "listed" && rows.length) throw new Unavailable("the v1 report lists rows while its rows_state is " + rowsState);
    var rests = map(get(content, "rests_on"));
    var theirs = get(rests, "counterparty");
    var rep = report(sealed[0], map(get(content, "report")));
    rep.audience = cut;
    var steps = dealSteps(v, book, keep);
    // A shared copy's raw records leave out the record's time and a leg's observed time, as the steps do.
    var records = steps.map(function (s) {
      var r = s.raw;
      delete s.raw;
      return keep || r === null ? r : { value: timeless(r.value), src: r.src };
    });
    var offer = holderOffer(steps, book, v.assurance.deal_offer);
    var seller = sellerOf(steps, book, str(get(get(book.agreement, "record"), "capsule_id")));
    var held = keep ? heldOrders(v.assurance.held_orders) : [];
    var model = {
      deal_id: or(str(get(content, "deal_id")), ""),
      audience: cut,
      as_of: or(str(get(content, "as_of")), ""),
      pack_digest: str(get(content, "pack_digest")),
      agreement: agreementState,
      settled: flag(content, "settled", "settled"),
      rows_state: rowsState,
      rows: rows,
      withheld_legs: withheldLegs,
      not_counted: notCountedOf(content),
      rests_on: {
        own_size: int(get(map(get(rests, "own")), "size")),
        counterparty: isMap(theirs) ? { counted: int(get(theirs, "counted")), fork_at: int(get(theirs, "fork_at")), conflict: conflictOf(theirs) } : null,
        // The adjudicator's copy omits these two (section 9's audience table): absent is not zero.
        counterparty_layer: own(rests, "counterparty_layer") ? flag(rests, "counterparty_layer", "counterparty_layer") : null,
        counterparty_proof: own(rests, "counterparty_proof") ? str(rests.counterparty_proof) : null,
        witnesses: own(rests, "witnesses") ? (Array.isArray(rests.witnesses) ? rests.witnesses.length : failV1("witnesses is not an array")) : null,
      },
      report: rep,
      bundle_digest: v.assurance.bundle_digest,
      witnessed: v.assurance.witnesses,
      countersignatures: v.assurance.countersignatures,
      counterparty_half: or(str(v.assurance.counterparty_half), null),
      // This page's own check of that half (counterpartyHalfPage), null where the page did not run it.
      counterparty_half_page: halfFinding(v.assurance.counterparty_half_page),
      // The carried half's own record (carriedHalfRecord), for its page; null where the copy carries none.
      counterparty_half_record: v.assurance.counterparty_half_record || null,
      // Whether the copy carries their half at all, checked or not, however many records its book has (#4394).
      counterparty_half_carried: seq(map(map(map(map(v.bundle).extensions)["x-deal-v1-counterparty-half"]).bundle).records).length > 0,
      // This page's own result for each line of that check (counterpartyHalfLines).
      counterparty_half_lines: v.assurance.counterparty_half_lines || null,
      // capsulectl's report of the holder's own book's witness time: the keep copy's only (u219).
      book_witnessed: keep ? v.assurance.book_witnessed || null : null,
      verification: v.verification,
      report_checked: or(str(v.assurance.report_checked), null),
      // The top surface (#382): every record the copy carries, the holder's role as its own
      // agreement states it, capsulectl's answer per check and the command it gave, and the
      // copy itself for "Download proof file" (null when it cannot be written back exactly).
      sealed_steps: steps,
      // Every record the copy carries, once each, raw (section 2, records[]): the same collection the steps read.
      records: records,
      role: roleOf(steps),
      parties: partiesOf(steps, str(get(get(book.agreement, "record"), "capsule_id"))),
      // Whether the copy carries the signed offer (book.offer). An audit copy leaves it out when the offer names a
      // contact address (PROFILE section 10; Sherlock2's ruling on evidencebook#1058).
      offer_carried: book.offer !== null,
      // The copy carries the holder's own words (#3405), so the page does not say they are missing (#3928).
      words_carried: book.words === true,
      // Set only where the copy says a later offer replaces this agreement: the page then says it does not show those terms.
      replacement: replaced,
      // The seller's name as the buyer sealed it, drawn only on a keep copy that carries its opening and only once
      // this page recomputed the opening to the commitment the cited intent seals; null otherwise.
      seller: seller,
      checks: or(v.assurance.checks, null),
      verify_command: or(str(v.assurance.verify_command), null),
      verdict: or(str(v.assurance.verdict), null),
      countersigned: Array.isArray(v.assurance.countersigned) ? v.assurance.countersigned : null,
      countersigned_copy: v.assurance.countersigned_copy || null,
      // What the holder's own offer says (section 2: item, quantity, price), each with its source.
      // The shop signed nothing: the offer is to no key AND the report itself finds no counterparty layer (rests_on
      // names no counterparty and counterparty_layer is false). An open offer (to no key) that the other side then
      // accepted and signed has that layer, so it keeps its dispute line; the offer alone could not tell.
      shop_unsigned: offer !== null && offer.shop_unsigned && !own(rests, "counterparty") && own(rests, "counterparty_layer") && get(rests, "counterparty_layer") === false,
      delivery_text: offer === null ? null : offer.delivery_text,
      delivery_by: offer === null ? null : offer.delivery_by,
      delivery_from: offer === null ? null : offer.delivery_from,
      refund_url: offer === null ? null : offer.refund_url,
      item: offer === null ? null : offer.item,
      quantity: offer === null ? null : offer.quantity,
      price: offer === null ? null : offer.price,
      offer_terms: offer === null ? [] : offer.terms,
      log_id: str(get(map(get(content, "deal_checkpoint")), "log_id")),
      checkpoint_size: int(get(map(get(content, "deal_checkpoint")), "mmr_size")),
      proof_file: proofFile(v.bundle),
      // An x-deal-v1 report signed with an ML-DSA key carries that key beside it. capsulectl checks such records only
      // under a key it is given, so the commands this page prints name where the key comes from.
      mldsa: own(map(get(map(get(v.bundle, "extensions")), STANDALONE_EXTENSION)), "public_key"),
      // Where each plain member above that the drawer shows as a value was read (section 2: every value has its
      // source). These members keep their plain shape because the v0 kinds' drawer helpers share it until PR 4 of
      // the note moves them. Rows, relied_on entries and legs carry their own (`src`). A member that only picks a
      // pack line (settled, rows_state, the checks, the witness report) is not shown as a value and has none here.
      sources: {
        deal_id: inRecord(sealed[0], "/agent_input/deal_id"),
        as_of: inRecord(sealed[0], "/agent_input/as_of"),
        pack_digest: inRecord(sealed[0], "/agent_input/pack_digest"),
        profile: inRecord(sealed[0], "/agent_input/profile"),
        log_id: inRecord(sealed[0], "/agent_input/deal_checkpoint/log_id"),
        checkpoint_size: inRecord(sealed[0], "/agent_input/deal_checkpoint/mmr_size"),
        own_size: inRecord(sealed[0], "/agent_input/rests_on/own/size"),
        counted: inRecord(sealed[0], "/agent_input/rests_on/counterparty/counted"),
        fork_at: inRecord(sealed[0], "/agent_input/rests_on/counterparty/fork_at"),
        conflict_agreement: inRecord(sealed[0], "/agent_input/rests_on/counterparty/conflict/agreement"),
        conflict_others: isMap(theirs) && own(theirs, "conflict") && Array.isArray(get(get(theirs, "conflict"), "others"))
          ? get(get(theirs, "conflict"), "others").map(function (_, i) { return inRecord(sealed[0], "/agent_input/rests_on/counterparty/conflict/others/" + i + "/record_id"); })
          : [],
        witnesses: inRecord(sealed[0], "/agent_input/rests_on/witnesses"),
        not_counted: notCountedOf(content).map(function (_, i) {
          return { record_id: inRecord(sealed[0], "/agent_input/not_counted/" + i + "/record_id"), why: inRecord(sealed[0], "/agent_input/not_counted/" + i + "/why") };
        }),
        rows: inRecord(sealed[0], "/agent_input/rows"),
        // The bundle's digest, which the page binds capsulectl's report to (verifier-report.ts, boundToBundle).
        bundle_digest: { checked: "bundle_digest" },
        // capsulectl's report as the page was given it: its verdict, and its x-deal-v1 entry's status.
        verdict: { report: "capsulectl", path: "/verdict" },
        report_checked: { report: "x-deal-v1", path: "/status" },
        // capsulectl's witness time of the holder's own book (verify --stamp-proof), as its x-deal-v1 entry gives it.
        book_witness: { report: "x-deal-v1", path: "/witnessed" },
        // The command the page's maker gave for checking this copy (verifyCommand).
        verify_command: { report: "verify_command" },
        // The page's own checks: its classification of each countersignature and of the countersigned copy.
        countersigned: { checked: "countersigned" },
        countersigned_copy: { checked: "countersigned_copy" },
      },
    };
    if (held.length) model.held = held;
    return model;
  }
  // The holder's own orders a check paused (#2395): what the page's maker passed as `heldOrders`, from the holder's
  // journal and signed by nothing, so it is never drawn as signed or checked. A figure is drawn only when the order
  // broke one spending limit and nothing else; an entry with no reason is not drawn.
  function heldOrders(listed) {
    var whole = function (n) { return Number.isSafeInteger(n) && n >= 0; };
    var text = function (t) { return typeof t === "string" ? t : ""; };
    return seq(listed).map(function (raw, i) {
      // Only an order a check paused is drawn; anything else the list carries is no pause.
      var o = map(raw);
      var at = function (member) { return { report: "held_orders", path: "/" + i + "/" + member }; };
      var reasons = seq(o.reasons).map(function (r, k) { return { value: text(r), src: at("reasons/" + k) }; }).filter(function (r) { return r.value !== ""; });
      var limits = seq(o.limits).map(map), one = limits.length === 1 && reasons.length === 1 ? limits[0] : null;
      // A spending window is "#<N>d", usually 7 days.
      var window = one === null ? null : /#([1-9][0-9]{0,3})d$/.exec(text(one.id));
      var kind = one === null ? null : /#per_purchase$/.test(text(one.id)) ? "order" : window ? "week" : null;
      var figures = null;
      if (kind !== null && whole(one.limit) && whole(one.value) && one.value > one.limit && /^[A-Z]{3}$/.test(text(o.currency))) {
        var spent = kind === "week" && whole(o.amount_minor) && o.amount_minor <= one.value ? one.value - o.amount_minor : null;
        figures = { kind: kind, days: window ? Number(window[1]) : null, days_src: window ? at("limits/0/id") : null, limit: { value: one.limit, src: at("limits/0/limit") }, total: { value: one.value, src: at("limits/0/value") }, spent: spent, amount_src: at("amount_minor"), currency: { value: o.currency, src: at("currency") } };
      }
      // An answer recorded without the person's own words is the agent's record of it, never "you chose" (#2645).
      var answerOf = function (answer, member) {
        if (!isMap(answer) || text(answer.choice) === "") return null;
        var byAgent = answer.by === "agent_card", named = text(answer.label) !== "";
        // Only an answer the host showed a label for has a "you chose" line of its own to leave out.
        return { label: named ? { value: answer.label, src: at(member + "/label") } : { value: answer.choice, src: at(member + "/choice") }, byAgent: byAgent, labelled: !byAgent && named };
      };
      var answers = seq(o.earlier_answers).map(function (answer, k) { return answerOf(answer, "earlier_answers/" + k); }).concat([answerOf(o.answer, "answer")]).filter(function (answer) { return answer !== null; });
      return { at: { value: text(o.at), src: at("at") }, reasons: reasons, figures: figures, answers: answers };
    }).filter(function (h, i) { return h.reasons.length > 0 && map(seq(listed)[i]).result === "pause"; });
  }
  // A record with its time (`timestamp`) and a leg's observed time (`settlement.observed_at`) left out, for a copy or
  // a page that shows no record time (u219, u238, u239).
  function timeless(record) {
    var copy = {};
    Object.keys(record).forEach(function (k) { if (k !== "timestamp") copy[k] = record[k]; });
    if (isMap(get(record, "settlement"))) {
      copy.settlement = {};
      Object.keys(record.settlement).forEach(function (k) { if (k !== "observed_at") copy.settlement[k] = record.settlement[k]; });
    }
    return copy;
  }
  // The holder's own offer (#461, Sherlock2's rule on #384: the item is the agreement's offer `terms.item`; the
  // view-model note's section 4 item 1): the book's `offer` when the copy carries one, else the `deal_offer`
  // capsulectl gave beside the copy. Either is read only when it is a propose record whose SHA-256 over its JCS bytes
  // is the offer digest the copy's own sealed agreement cites. A carried offer that is not is refused; a side input
  // that is not draws nothing. Its terms are said as recorded: the price in the offer's own currency, never converted.
  // The carried offer is the offer's sent pair {record, agent_input} (#498; evidencebook xdealv1.Pair, the form every
  // holder of an offer has): the record is the standalone Capsule whose agent_input_digest is the record's digest.
  // capsulectl checks its signature and signer (xdealv1.VerifySent); the page checks only that chain.
  // Text the shop's side wrote, as drawn: one plain line (control and format characters, including bidi and zero-width, are
  // dropped; every whitespace run, line and paragraph separator is one space; a double quote inside becomes a single one),
  // cut at 120 characters with an ellipsis, in quotation marks. The shop cannot add a sentence, a line or a style.
  function quotedText(t) {
    if (typeof t !== "string") return null;
    var one = t.replace(/[\s\u2028\u2029]+/gu, " ").replace(/[\p{Cc}\p{Cf}]/gu, "").replace(/ {2,}/g, " ").replace(/["\u201c\u201d\u201e\u201f]/gu, "'").trim();
    if (one === "") return null;
    var chars = Array.from(one);
    if (chars.length > 120) one = chars.slice(0, 120).join("") + "\u2026";
    return '"' + one + '"';
  }
  // A delivery date the shop's side wrote, as drawn (Sherlock, Buzz 99cd758c): a full valid time stamp (date, time with seconds,
  // and a zone, or none) is its calendar date as written, without quotation marks: "Jan 5, 2027" for an offset or no zone,
  // "Jan 6, 2027 (UTC)" for one ending in Z; the stamp itself stays in the record. Anything else, a bare date included, is
  // plain text: quoted, on one line, unchanged apart from that (quotedText).
  function shopDelivery(t) {
    if (typeof t !== "string") return null;
    var m = /^(\d{4})-(\d{2})-(\d{2})[Tt](\d{2}):(\d{2}):(\d{2})(\.\d+)?([Zz]|[+-]\d{2}:\d{2})?$/.exec(t);
    if (m !== null) {
      var y = +m[1], mo = +m[2], day = +m[3], c = new Date(Date.UTC(y, mo - 1, day));
      var offset = m[8] !== undefined && !/^[Zz]$/.test(m[8]) ? /^[+-](\d{2}):(\d{2})$/.exec(m[8]) : null;
      if (mo >= 1 && mo <= 12 && c.getUTCFullYear() === y && c.getUTCMonth() === mo - 1 && c.getUTCDate() === day && +m[4] <= 23 && +m[5] <= 59 && (+m[6] <= 59 || (+m[6] === 60 && +m[4] === 23 && +m[5] === 59 && m[8] !== undefined && /^[Zz]$/.test(m[8]))) && (offset === null || (+offset[1] <= 23 && +offset[2] <= 59))) {
        var months = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
        return months[mo - 1] + " " + day + ", " + y + (m[8] !== undefined && /^[Zz]$/.test(m[8]) ? " (UTC)" : "");
      }
    }
    return quotedText(t);
  }
  // A shop's link as drawn: http or https, parseable, no userinfo (a name before an @ could pose as another host), 200 at most.
  // An RFC 3339 date and time names a day that exists (Date.parse alone rolls 30 February over to March).
  function realDate(t) {
    var m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2}):(\d{2})/.exec(t);
    if (m === null || isNaN(Date.parse(t))) return false;
    var y = +m[1], mo = +m[2], day = +m[3], c = new Date(Date.UTC(y, mo - 1, day));
    return mo >= 1 && mo <= 12 && c.getUTCFullYear() === y && c.getUTCMonth() === mo - 1 && c.getUTCDate() === day && +m[4] <= 23 && +m[5] <= 59 && +m[6] <= 60;
  }
  // A shop's link as drawn: https only, parseable, no userinfo (a name before an @ could pose as another host), a host, no
  // control, bidi, line or space character, 200 at most; drawn in full as its own text, never under a label.
  function safeUrl(u) {
    if (typeof u !== "string" || u.length > 200 || !/^https:\/\/(?!\/)[\x21-\x7e]+$/.test(u) || /["'<>`\\]/.test(u)) return false;
    try { var parsed = new URL(u); return parsed.protocol === "https:" && parsed.username === "" && parsed.password === "" && parsed.hostname !== ""; } catch (e) { return false; }
  }
  // Whether a link's host is the shop's own site: the shop's domain as the buyer's opening gave it, or a subdomain of it.
  // The shop's domain as it may be written into a sentence: a plain host name, else none (the opening's text is the buyer's).
  function siteName(d) {
    return typeof d === "string" && /^[A-Za-z0-9]([A-Za-z0-9.-]{0,251}[A-Za-z0-9])?$/.test(d) ? d : null;
  }
  function onSite(url, domain) {
    if (typeof domain !== "string" || domain === "") return false;
    var host = new URL(url).hostname.toLowerCase().replace(/\.$/, ""), site = domain.toLowerCase().replace(/\.$/, "");
    return host === site || host.slice(-(site.length + 1)) === "." + site;
  }
  // The rest of what the sealed offer agreed (actionstate#4506), for the agreement's box on the holder's own page: when,
  // where, the deposit and each recorded condition, in the offer's own words. The conditions the page already says
  // elsewhere (where the delivery date came from, the shop's words for it, the refund link) are not repeated.
  function keyTitle(k) { var s = String(k).replace(/_/g, " "); return s.charAt(0).toUpperCase() + s.slice(1); }
  function offerTerms(t, currency, src) {
    var out = [], cond = map(get(t, "conditions"));
    var put = function (key, value, path, fmt, name) { if (value !== null && value !== "") out.push({ key: key, value: value, src: src(path), fmt: fmt, name: name }); };
    put("when", str(get(t, "when")), "/when", "trim");
    if (str(get(t, "when")) === null) put("delivery_by", str(get(cond, "delivery_by")), "/conditions/delivery_by", "time");
    put("place", str(get(t, "place")), "/place", "trim");
    var deposit = int(get(t, "deposit_minor"));
    if (deposit !== null && currency !== null) out.push({ key: "deposit", value: { minor: deposit, currency: currency }, src: src(""), deposit: true });
    put("handover", str(get(t, "handover")), "/handover", "trim");
    var said = ["delivery_by", "delivery_date_from", "delivery_date_shop_text", "refund_policy_url"];
    Object.keys(cond).sort().filter(function (k) { return said.indexOf(k) < 0; }).forEach(function (k) {
      var path = "/conditions/" + k.replace(/~/g, "~0").replace(/\//g, "~1");
      // Whatever the term is called, an account number is drawn by its last four only (Sherlock, Buzz f1c62cb7).
      var account = /account|iban/i.test(k);
      if (k === "bank_account") put("bank_account", str(get(cond, k)), path, "account_ending");
      else put("condition", str(get(cond, k)), path, account ? "account_ending" : "trim", k);
    });
    return out;
  }
  function holderOffer(steps, book, given) {
    var agree = steps.find(function (s) { return vof(s.kind) === "agree" && s.offer_ref !== null; });
    var cited = agree ? agree.offer_ref : null;
    function terms(payload) {
      if (!isMap(payload) || cited === null || recordDigest(payload) !== cited) return null;
      if (str(get(map(get(payload, EXTENSION_V1)), "record_type")) !== "propose") return null;
      body = map(get(payload, "body"));
      return map(get(body, "terms"));
    }
    var body = null, t = null, src = null, bodySrc = null;
    if (book.offer !== null) {
      var record = get(book.offer, "record"), input = get(book.offer, "agent_input");
      var id = str(get(record, "capsule_id"));
      var attested = str(get(map(get(map(get(record, "model_attestation")), "compute_attestation")), "agent_input_digest"));
      var sent = Object.keys(book.offer).filter(function (k) { return k !== "public_key"; }).length === 2 && own(book.offer, "agent_input") && attested !== null && recordDigest(input) === attested;
      t = sent ? terms(input) : null;
      if (t === null) throw new Unavailable("the x-deal-v1 extension's offer is not the sent offer the copy's agreement cites");
      src = function (path) { return inRecord(id, "/agent_input/body/terms" + path); };
      bodySrc = function (path) { return inRecord(id, "/agent_input/body" + path); };
    } else if (isMap(given)) {
      t = terms(given);
      src = function (path) { return { report: "deal_offer", path: "/body/terms" + path }; };
      bodySrc = function (path) { return { report: "deal_offer", path: "/body" + path }; };
    }
    if (t === null) return null;
    // What the offer says about the shop (Sherlock's ruling, Buzz 4009dd0a), read from the offer itself, never from a flag:
    // it is to no key (`to` is null), so the shop signed nothing and agreed to none of its dates. The delivery date and where
    // it came from ("shop": the checkout's latest stated date; "agent": the agent's own), and the shop's refund policy link.
    var cond = map(get(t, "conditions"));
    var by = str(get(cond, "delivery_by")), from = str(get(cond, "delivery_date_from")), refund = str(get(cond, "refund_policy_url"));
    var unsigned = own(body, "to") && get(body, "to") === null;
    var item = str(get(t, "item"));
    var minor = int(get(t, "price_minor")), currency = str(get(t, "currency"));
    return {
      shop_unsigned: unsigned,
      delivery_by: unsigned && by !== null && /^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(\.\d+)?(Z|[+-]\d{2}:\d{2})$/.test(by) && realDate(by) ? sourced(by, bodySrc("/terms/conditions/delivery_by")) : null,
      delivery_text: unsigned && from === "shop" && shopDelivery(or(str(get(cond, "delivery_date_shop_text")), by)) !== null ? sourced(shopDelivery(or(str(get(cond, "delivery_date_shop_text")), by)), bodySrc(str(get(cond, "delivery_date_shop_text")) !== null ? "/terms/conditions/delivery_date_shop_text" : "/terms/conditions/delivery_by")) : null,
      delivery_from: unsigned && (from === "shop" || from === "agent") ? from : null,
      refund_url: unsigned && safeUrl(refund) ? sourced(refund, bodySrc("/terms/conditions/refund_policy_url")) : null,
      item: sourced(item !== null && item.trim() !== "" ? item.trim() : null, src("/item")),
      quantity: sourced(int(get(t, "quantity")), src("/quantity")),
      price: sourced(minor !== null && currency !== null ? { minor: minor, currency: currency } : null, src("")),
      terms: offerTerms(t, currency, src),
    };
  }
  // The seller's name (and domain) a buyer's keep copy carries (evidencebook#1174, PROFILE section 5): book.opening is
  // the buyer's opening intent record and the seller's openings {nonce, text}. Each is drawn only when this page
  // checked it: the intent's JCS-SHA-256 is the intent digest the copy's sealed agreement cites, and each opening
  // recomputes (sha256-jcs-nonce256) to the commitment that intent seals. Anything short of that, or an empty name,
  // draws nothing, so the line says the name is not in this copy; no name is ever filled in. A copy that carries no
  // opening (a counterparty's, an adjudicator's, any copy for another reader) draws nothing the same way. That the
  // intent's seller key is the agreement's counterparty is checked by capsulectl before it writes the page (xdealv1
  // VerifyReportBundle), not here; the line says the name is as the buyer recorded it (Sherlock2, #669).
  function sellerOf(steps, book, agreementId) {
    if (book.opening === null) return null;
    // The holder's own agreement (book.agreement), never another agreement the copy carries.
    var agree = steps.find(function (s) { return s.record === agreementId && vof(s.kind) === "agree" && s.intent_ref !== null; });
    var intent = get(book.opening, "intent");
    if (!agree || !isMap(intent) || recordDigest(intent) !== agree.intent_ref) return null;
    var sealed = map(get(map(get(intent, "body")), "seller"));
    var given = map(get(book.opening, "seller"));
    function opened(member) {
      var o = map(get(given, member)), text = str(get(o, "text"));
      if (!own(sealed, member + "_commitment")) return null;
      if (checkOpening(str(get(sealed, member + "_commitment")), get(o, "nonce"), text) !== "opened") return null;
      return text !== null && text.trim() !== "" ? text.trim() : null;
    }
    var name = opened("name");
    if (name === null) return null;
    var domain = opened("domain");
    return {
      name: sourced(name, { checked: "seller_opening", path: "/name" }),
      domain: sourced(domain, { checked: "seller_opening", path: "/domain" }),
    };
  }
  // The holder's role, from the agreement in the holder's own book only. Another side's agreement states that side's
  // role, and where the copy does not open the holder's own, the role is not known (#3243).
  function roleOf(steps) {
    var agree = steps.find(function (s) { return vof(s.kind) === "agree" && vof(s.book) === "holder"; });
    var role = agree ? vof(agree.role) : null;
    return role === "buyer" || role === "seller" ? role : null;
  }
  // The deal's two parties by role and key, as the sealed agreement states them (the holder's role is the agreement's
  // own `role`; the other side's is the opposite, said as derived). Null when the copy does not open the agreement,
  // names no role or either key (an audit copy then shows no party line rather than a guessed one).
  function partiesOf(steps, agreementId) {
    var agree = steps.find(function (s) { return s.record === agreementId && vof(s.kind) === "agree"; });
    if (!agree || agree.keys === null || agree.role === null) return null;
    var role = vof(agree.role);
    if (role !== "buyer" && role !== "seller") return null;
    if (vof(agree.keys.holder) === null || vof(agree.keys.other) === null) return null;
    var list = [
      { holder: true, role: agree.role, key: agree.keys.holder },
      { holder: false, role: sourced(role === "buyer" ? "seller" : "buyer", agree.role.src), key: agree.keys.other },
    ];
    return list.sort(function (a, b) { return a.role.value === "buyer" ? -1 : b.role.value === "buyer" ? 1 : 0; });
  }
  // The copy as the page carries it: the emitter writes the bundle as JCS, so its JCS is the file.
  function proofFile(bundle) {
    try {
      return jcs(bundle);
    } catch (e) {
      if (e instanceof NotCanonical) return null;
      throw e;
    }
  }

  // ---- the v1 receipt's top surface: what the copy holds, record by record (#382) ----

  // A book pair's payload, read only when it is the one its header commits to and the header is the
  // one its record attests (the record's agent_input digest): never a word the record does not seal.
  function base64Bytes(text) {
    if (typeof text !== "string" || !/^[A-Za-z0-9_\-+/]*={0,2}$/.test(text)) return null;
    var alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
    var clean = text.replace(/=+$/, "").replace(/-/g, "+").replace(/_/g, "/");
    if (clean.length % 4 === 1) return null;
    var out = [], bits = 0, acc = 0;
    for (var i = 0; i < clean.length; i++) {
      acc = (acc << 6) | alphabet.indexOf(clean.charAt(i));
      bits += 6;
      if (bits >= 8) { bits -= 8; out.push((acc >> bits) & 0xff); }
    }
    return new Uint8Array(out);
  }
  function utf8Text(bytes) {
    try {
      if (typeof TextDecoder === "function") return new TextDecoder("utf-8", { fatal: true }).decode(bytes);
      return decodeURIComponent(escape(String.fromCharCode.apply(null, Array.prototype.slice.call(bytes))));
    } catch (e) {
      return null;
    }
  }
  function attestedHeader(record, header) {
    var attested = str(get(map(get(map(get(record, "model_attestation")), "compute_attestation")), "agent_input_digest"));
    return isMap(header) && attested !== null && recordDigest(header) === attested ? header : null;
  }
  // The payload a header's first commitment names, from the copy's evidencebook/payloads, when its bytes
  // hash to that commitment; else null (withheld, or not the sealed one).
  function committedPayload(header, payloads) {
    var commitment = str(seq(get(header, "payload_commitments"))[0]);
    if (commitment === null || !HEX64.test(commitment)) return null;
    var bytes = base64Bytes(get(payloads, commitment));
    if (bytes === null || sha256Hex(bytes) !== commitment) return null;
    var text = utf8Text(bytes);
    if (text === null) return null;
    try {
      var payload = JSON.parse(text);
      return isMap(payload) ? payload : null;
    } catch (e) {
      return null;
    }
  }

  // ---- the deal model's values and their sources (docs/design/receipt-view-model.md section 2) ----

  // A value as the deal model gives it to the drawer, `{value, src}`: src is a signed record and a JSON pointer into
  // that record's pair ({record, header, payload}), a member of capsulectl's report ({report}), a side input this page
  // checked itself ({checked}), or a pointer into the bundle ({bundle}). A value with no source is absent (null),
  // never guessed. The model is derived and never sealed (PRD_VIEWER_PRESENTATION section 14.1): it has no schema.
  function sourced(value, src) { return value === null || value === undefined ? null : { value: value, src: src }; }
  function inRecord(id, path) { return { record: id, path: path }; }
  function vof(s) { return s === null || s === undefined ? null : s.value; }
  // Whether a ruling is final as the History card would count it as of the page's time (spec/standard-history-v0.md
  // section 16.1, applied for x-deal-v1 by deal_standard_history3.go finality7), never by the signed mark alone: a ruling marked
  // final is provisional while the page's time is at or before its challenge_by, and while a challenge made in time (at or
  // before challenge_by, and at or before the page's time) is undecided. x-deal-v1 has no record that decides a challenge, so
  // none is decided; a challenge with no time held in this copy is not counted. A ruling that states no challenge_by has no
  // window and is final when marked. The page's time unknown, a deadline cannot have passed: provisional. The mark itself
  // (ruling.final) is unchanged: it still drives the breach reporting and the Challenge row's own deadline rules.
  function finalAsOf(model, final, challengeBy, digest) {
    if (final !== true) return false;
    if (challengeBy === null) return true;
    if (!(model.as_of && validUtcTime(model.as_of))) return false;
    var T = Date.parse(model.as_of), by = Date.parse(challengeBy);
    if (!(T > by)) return false;
    return !(model.sealed_steps || []).some(function (s) {
      var d = vof(s.dispute), at_ = s.at_raw !== undefined ? s.at_raw : (s.time ? vof(s.time) : null);
      return d !== null && d.kind === "challenge" && digest !== null && d.ruling_digest === digest && at_ !== null && validUtcTime(at_) &&
        Date.parse(at_) <= by && Date.parse(at_) <= T;
    });
  }
  // The finality a page says for a row's ruling: the report's own statement of it when it makes one (evidencebook#2593), else, for
  // a report built before it, derived from what the page holds.
  function rowRulingFinal(model, row) {
    if (row.ruling.finality !== null && row.ruling.finality !== undefined) return row.ruling.finality === "final";
    // A challenge names the ruling by its payload digest: the report's, or (on a final ruling sealed before #2550, which the
    // report gives no digest) the ruling record's own step's.
    var digest = row.ruling.digest;
    if (digest === null) {
      var rec = (model.sealed_steps || []).find(function (s) { return s.record === row.ruling.record; });
      digest = rec !== undefined && rec.payload_digest !== null && rec.payload_digest !== undefined ? rec.payload_digest : null;
    }
    return finalAsOf(model, row.ruling.final, row.challenge_by, digest);
  }
  // A ruled row whose ruling the card would still count provisional: its report status says "ruled" (a final mark applied) but a
  // challenge window is open or a challenge made in time is undecided, so the page says "provisionally ruled" wherever it says "ruled".
  // A row with a ruling on it, final or provisional (#3631: the top of the page says either).
  function hasRuling(row) { return row.ruling !== null && (row.status === "ruled" || row.ruling.final === false); }
  // The adjudicator a ruling's step names against the published sample referee (#3631): its rules (published) and,
  // for the sentence that it hosts it, its key as well (rules alone can be adopted by anyone).
  function rulingReferee(step) {
    var at_ = step === null || step === undefined ? null : step.referee_ref;
    var pin = root.CapsuleViewerReceipt.referee;
    var published = !!at_ && pin.rules.indexOf(at_.rules_digest) >= 0;
    var entry = published ? pin.entries.find(function (e) { return e.key_id === at_.key_id; }) : undefined;
    return { published: published, entry: entry === undefined ? null : entry };
  }
  function rowProvisional(model, row) {
    return row.status === "ruled" && row.ruling !== null && !rowRulingFinal(model, row);
  }
  // The finality a page says for a ruling record's step: from the ruling record's own mark, deadline and digest, so a copy that
  // withholds the rows (an adjudicator's) says it as a copy that lists them.
  function stepRulingFinal(model, step, ruling) {
    // The report's own statement for the ruling it lists, when it makes one; an adjudicator's copy lists no rows and keeps the derivation.
    var listed = (model.rows || []).find(function (row) { return row.ruling && row.ruling.record === step.record && row.ruling.finality !== null && row.ruling.finality !== undefined; });
    if (listed !== undefined) return listed.ruling.finality === "final";
    return finalAsOf(model, ruling.final, ruling.challenge_by, step.payload_digest !== undefined ? step.payload_digest : null);
  }


  // The Capsule ids a record cites, as its copy states them: its header's `cites` links, the record's own
  // `references`, every deal-record reference its payload makes (by payload digest: `prev`, a dispute's
  // `statements`, a statement's `names`, ...), the other side's record its block says it had `seen`, and a ruling's
  // `read` and `sources` (the book heads it read, by record id). Used only to put the steps in an order; nothing is
  // checked or concluded from them.
  function citations(record, header, payload) {
    var out = [];
    seq(get(header, "links")).forEach(function (l) { if (get(l, "type") === "cites" && str(get(l, "target")) !== null) out.push(l.target); });
    seq(get(record, "references")).forEach(function (r) { if (str(get(r, "digest")) !== null) out.push(r.digest); });
    (function walk(node) {
      if (Array.isArray(node)) { node.forEach(walk); return; }
      if (!isMap(node)) return;
      if (get(node, "type") === "deal-record" && str(get(node, "digest")) !== null) out.push(node.digest);
      Object.keys(node).forEach(function (k) { walk(node[k]); });
    })(payload);
    var body = map(get(map(payload), "body"));
    var seen = str(get(map(get(map(payload), EXTENSION_V1)), "seen"));
    if (seen !== null) out.push(seen);
    if (str(get(map(get(map(payload), EXTENSION_V1)), "record_type")) === "ruling") {
      var ids = function (node) {
        if (typeof node === "string") out.push(node);
        else if (isMap(node)) Object.keys(node).forEach(function (k) { ids(node[k]); });
      };
      ids(get(body, "read"));
      ids(get(body, "sources"));
    }
    return out;
  }

  // The steps in causal order (section 2, steps[]): the agreement first, then each record after every record it
  // cites, the records of one book by their seq; a shared copy carries no times, so the keep copy alone breaks the
  // remaining ties by the step's sealed time, and every copy then by record id.
  function causalOrder(steps, agreementId, keep) {
    var byKey = {};
    steps.forEach(function (s) { byKey[s.record] = s.record; if (s.payload_digest !== null) byKey[s.payload_digest] = s.record; });
    var after = {};
    steps.forEach(function (s) {
      after[s.record] = {};
      s.cites.forEach(function (c) { if (own(byKey, c) && byKey[c] !== s.record) after[s.record][byKey[c]] = true; });
    });
    var books = {};
    steps.forEach(function (s) {
      var n = vof(s.seq);
      if (s.book_id !== null && n !== null) (books[s.book_id] = books[s.book_id] || []).push(s);
    });
    Object.keys(books).forEach(function (b) {
      var list = books[b].slice().sort(function (x, y) { return vof(x.seq) - vof(y.seq); });
      for (var i = 1; i < list.length; i++) if (vof(list[i].seq) > vof(list[i - 1].seq)) after[list[i].record][list[i - 1].record] = true;
    });
    if (own(after, agreementId)) {
      after[agreementId] = {};
      steps.forEach(function (s) { if (s.record !== agreementId) after[s.record][agreementId] = true; });
    }
    function before(x, y) {
      if (keep) {
        var a = vof(x.time), b = vof(y.time);
        if (a !== b) return a === null ? 1 : b === null ? -1 : a < b ? -1 : 1;
      }
      return x.record < y.record ? -1 : x.record > y.record ? 1 : 0;
    }
    var done = {}, out = [];
    while (out.length < steps.length) {
      var left = steps.filter(function (s) { return !own(done, s.record); });
      var ready = left.filter(function (s) { return Object.keys(after[s.record]).every(function (k) { return own(done, k); }); });
      // A cycle cannot occur between digests; a copy that states one still shows every step, by the tie order.
      var next = (ready.length ? ready : left).slice().sort(before)[0];
      done[next.record] = true;
      out.push(next);
    }
    return out;
  }

  // Which book a step is in, by the key that signed its record, as the copy's own agreement names the parties:
  // the agreement's own key (the holder's book), its counterparty_key (the other side's), its adjudicator's key.
  function bookOf(record, agreementRecord, agreementBody) {
    var key = str(get(record, "key_id"));
    if (key === null) return null;
    if (key === str(get(agreementRecord, "key_id"))) return "holder";
    if (key === str(get(agreementBody, "counterparty_key"))) return "other";
    if (key === str(get(map(get(agreementBody, "adjudicator")), "key_id"))) return "adjudicator";
    return null;
  }

  // One step per record the copy carries, once each by Capsule id (section 2, steps[]): the bundle's records, the
  // book's agreement and relied_on, and on a full adjudicator copy its records and received records, so a ruling the
  // copy holds only in relied_on is a step. Each says its book, kind, place and what it records, as far as the copy
  // opens it; a record whose payload the copy does not open is a step with no kind ("withheld"). A pair whose record
  // is not the bundle's record of the same Capsule id is refused. On a shared copy no time is kept (u219, u238, u239).
  function dealSteps(v, book, keep) {
    var bundle = v.bundle;
    var payloads = map(get(map(get(bundle, "extensions")), "evidencebook/payloads"));
    var disclosures = map(get(bundle, "disclosures"));
    var pairs = {}, ids = [];
    function add(pair, where) {
      var record = get(pair, "record");
      var id = str(get(record, "capsule_id"));
      if (id === null) return;
      if (own(pairs, id)) {
        if (recordDigest(get(pairs[id].pair, "record")) !== recordDigest(record)) throw new Unavailable("the x-deal-v1 extension carries two different records under one Capsule id: " + id);
        return;
      }
      pairs[id] = { pair: pair, where: where };
    }
    var base = "/extensions/" + EXTENSION_V1 + "/book/";
    add(book.agreement, base + "agreement");
    Object.keys(book.relied).forEach(function (k) { add(book.relied[k], base + "relied_on/" + k); });
    if (book.records !== null) Object.keys(book.records).forEach(function (k) { add(book.records[k], base + "records/" + k); });
    if (book.received !== null) Object.keys(book.received).forEach(function (k) { add(book.received[k], base + "received/records/" + k); });
    var bundled = {};
    seq(get(bundle, "records")).forEach(function (record, i) {
      if (!isMap(record)) return;
      var id = or(str(get(record, "capsule_id")), "");
      if (own(bundled, id)) return;
      if (own(pairs, id) && recordDigest(get(pairs[id].pair, "record")) !== recordDigest(record)) throw new Unavailable("a book pair's record is not the bundle's record of the same Capsule id: " + id);
      bundled[id] = { record: record, where: "/records/" + i };
      ids.push(id);
    });
    Object.keys(pairs).forEach(function (id) { if (!own(bundled, id)) ids.push(id); });
    var agreementId = str(get(get(book.agreement, "record"), "capsule_id"));
    var raw = ids.map(function (id) {
      var pair = own(pairs, id) ? pairs[id].pair : null;
      var record = own(bundled, id) ? bundled[id].record : get(pair, "record");
      var header = attestedHeader(record, pair ? get(pair, "header") : get(map(get(disclosures, id)), "agent_input"));
      var payload = null;
      var commitment = header !== null ? str(seq(get(header, "payload_commitments"))[0]) : null;
      if (header !== null) {
        payload = pair && isMap(get(pair, "payload")) && recordDigest(get(pair, "payload")) === commitment
          ? get(pair, "payload")
          : committedPayload(header, payloads);
      }
      // Contents carried for this step that are not the ones it sealed: said as such, not as absent (#3799).
      var carried = commitment !== null && HEX64.test(commitment) && own(payloads, commitment) ? base64Bytes(payloads[commitment]) : undefined;
      var altered = carried !== undefined && (carried === null || sha256Hex(carried) !== commitment);
      return { id: id, record: record, header: header, payload: payload, commitment: commitment, altered: altered, where: own(bundled, id) ? bundled[id].where : pairs[id].where, bundled: own(bundled, id) };
    });
    var agreement = raw.find(function (r) { return r.id === agreementId; });
    var agreementBody = agreement && agreement.payload !== null ? map(get(agreement.payload, "body")) : {};
    var steps = raw.map(function (r) {
      var id = r.id, record = r.record, header = r.header, payload = r.payload;
      var shown = payload !== null;
      var block = map(get(map(payload), EXTENSION_V1));
      var body = map(get(map(payload), "body"));
      var kind = shown ? str(get(block, "record_type")) : null;
      var coords = map(get(map(get(v.memberships, id)), "log_coordinates"));
      var settlement = get(record, "settlement");
      var at = shown ? str(get(block, "at")) : null;
      var leg = isMap(settlement) ? readLeg(record, id, null) : null;
      if (leg !== null && !keep) leg.observed_at = null;
      // The rail the settle record's body names (x-deal-v1 SettleBody `rail`, evidencebook#1185, path to be confirmed by that lane; a token such as "simulated"),
      // null when it names none or the body is not shown. The page says "test money" only from this, never from a forum, a
      // domain or a payment reference (#691).
      var rail = shown && leg !== null ? str(get(body, "rail")) : null;
      var names = map(get(body, "names"));
      var named = ["ruling", "cancellation"].find(function (k) { return isMap(get(names, k)); });
      var step = {
        record: id,
        // Where the copy holds the record: a bundle record, or a book pair of the x-deal-v1 extension.
        src: { bundle: r.where },
        book: sourced(bookOf(record, agreement ? agreement.record : null, agreementBody), inRecord(id, "/record/key_id")),
        // The step's own sealed time (its block's `at`), else the record's timestamp to the second; the keep copy's only.
        time: keep ? sourced(stepTime(at, str(get(record, "timestamp"))), inRecord(id, at !== null && validUtcTime(at) ? "/payload/" + EXTENSION_V1 + "/at" : "/record/timestamp")) : null,
        seq: shown && int(get(block, "seq")) !== null ? sourced(int(get(block, "seq")), inRecord(id, "/payload/" + EXTENSION_V1 + "/seq"))
          : header !== null ? sourced(int(get(header, "seq")), inRecord(id, "/header/seq")) : null,
        // The record's leaf, from the inclusion proof the page checked (its per-record membership).
        leaf: sourced(int(get(coords, "leaf_index")), { checked: "memberships", path: "/" + id + "/log_coordinates/leaf_index" }),
        kind: sourced(kind, inRecord(id, "/payload/" + EXTENSION_V1 + "/record_type")),
        shown: shown,
        altered: r.altered,
        role: shown ? sourced(str(get(body, "role")), inRecord(id, "/payload/body/role")) : null,
        leg: sourced(leg, inRecord(id, "/record/settlement")),
        rail: rail,
        // The settlement's money members as recorded, each shown once in its recorded asset.
        money: isMap(settlement) ? LEG_MONEY.reduce(function (acc, k) {
          if (isMap(get(settlement, k))) acc[k] = sourced(get(settlement, k), inRecord(id, "/record/settlement/" + k));
          return acc;
        }, {}) : {},
        // Each statement with its place in the record's list (`i`), where the drawer reads it.
        // A dispute's `statements` are not term statements but references to the statement records it cites
        // (evidencebook xdealv1 DisputeBody, []Ref), read as `cites_statements` below (#491).
        statements: shown && kind !== "dispute" ? sourced(seq(get(body, "statements")).map(function (st, i) {
          return isMap(st) ? { row: or(str(get(st, "row")), ""), value: optionalWordOrNull(V1_VALUES, get(st, "value")), i: i } : null;
        }).filter(function (st) { return st !== null; }), inRecord(id, "/payload/body/statements")) : null,
        // The statement records a dispute cites, each by its payload digest; `record` is filled below when the copy
        // carries it, as a statement's `names` is.
        cites_statements: shown && kind === "dispute" ? sourced(seq(get(body, "statements")).map(function (ref, i) {
          return isMap(ref) ? { digest: str(get(ref, "digest")), record: null, i: i } : null;
        }).filter(function (ref) { return ref !== null; }), inRecord(id, "/payload/body/statements")) : null,
        // The arrived record a statement names (evidencebook xdealv1 StatementNames): a ruling or a cancellation,
        // by its payload digest; `record` is filled below when the copy carries it.
        names: named !== undefined ? sourced({ kind: named, digest: str(get(get(names, named), "digest")), record: null }, inRecord(id, "/payload/body/names/" + named)) : null,
        dispute: kind === "dispute" ? sourced({
          kind: str(get(body, "kind")), row: str(get(body, "row")), forum: str(get(body, "forum")), adjudicator: str(get(body, "adjudicator")),
          // A challenge's ruling, by payload digest; `ruling_record` is filled below when the copy carries it.
          ruling_digest: str(get(map(get(body, "ruling")), "digest")), ruling_record: null,
        }, inRecord(id, "/payload/body")) : null,
        ruling: kind === "ruling" ? sourced({
          row: str(get(body, "row")),
          against: optionalWordOrNull(V1_SIDES, get(body, "against")),
          value: optionalWordOrNull(V1_VALUES, get(body, "value")),
          remedy: isMap(get(body, "remedy")) ? {
            kind: str(get(get(body, "remedy"), "kind")),
            amount_minor: int(get(get(body, "remedy"), "amount_minor")),
            currency: str(get(get(body, "remedy"), "currency")),
            due: str(get(get(body, "remedy"), "due")),
          } : null,
          final: get(body, "final") === true,
          // The deadline the ruling record itself states (x-deal-v1 section 5), which an adjudicator's copy, with no rows, has only here.
          challenge_by: str(get(body, "challenge_by")) !== null && validUtcTime(str(get(body, "challenge_by"))) ? str(get(body, "challenge_by")) : null,
          forum: str(get(body, "forum")),
        }, inRecord(id, "/payload/body")) : null,
        // The recourse clause the agreement names (evidencebook#461): the forums both sides accept. null when this copy does not carry
        // the agreement (a ruling line says so, #1632); an empty list is an agreement with no adjudicator.
        // The ruling's own signer and rules digest (the agreement's, checked when it was sealed), to tell the published
        // referee from any other where this copy withholds the agreement too (#3631).
        referee_ref: kind === "ruling" && shown ? { key_id: str(get(record, "key_id")), rules_digest: str(get(body, "rules_digest")) } : null,
        recourse: kind === "ruling" && agreement && agreement.payload !== null ? sourced(seq(get(agreementBody, "forums")).map(function (f, i) { return { code: f, i: i }; }).filter(function (f) { return typeof f.code === "string"; }), inRecord(agreementId, "/payload/body/forums")) : null,
        act: shown ? sourced(str(get(body, "act")), inRecord(id, "/payload/body/act")) : null,
        // What the record observed, as its own field says it ("partial:badges_150_of_200"): read only to say "150 of 200" (#682).
        observed: shown ? sourced(str(get(body, "observed")), inRecord(id, "/payload/body/observed")) : null,
        // The offer the sealed agreement cites (#461): its digest, read only from the agreement's sealed payload.
        offer_ref: kind === "agree" ? str(get(map(get(body, "offer")), "digest")) : null,
        // The opening intent the sealed agreement cites (sellerOf), by digest.
        intent_ref: kind === "agree" ? str(get(map(get(body, "intent")), "digest")) : null,
        // The two parties' keys, as the sealed agreement states them: its own signing key (the holder's) and its
        // counterparty_key (the other side's). Read only from the agreement itself (partiesOf).
        keys: kind === "agree" && id === agreementId ? {
          holder: sourced(str(get(record, "key_id")), inRecord(id, "/record/key_id")),
          other: sourced(str(get(body, "counterparty_key")), inRecord(id, "/payload/body/counterparty_key")),
        } : null,
        // A refund or a remedy's payment (evidencebook payment.go: `reverses`, `remedy_for`), never the deal's own payment.
        refund: shown && (own(body, "reverses") || own(body, "remedy_for")),
        // A refund as such (`reverses`): the words that say "refund" are only for it, never for a remedy's payment.
        reverses: shown && own(body, "reverses"),
        raw: sourced(record, { bundle: r.where + (r.bundled ? "" : "/record") }),
        payload_digest: shown ? recordDigest(payload) : r.commitment,
        cites: citations(record, header, payload),
        book_id: header !== null ? str(get(header, "book_id")) : null,
      };
      // The step's own time as the record states it, kept out of the model's data on a shared copy (which draws no time) so that a
      // ruling's finality is worked out from it (finalAsOf) and only that answer is drawn.
      Object.defineProperty(step, "at_raw", { value: shown ? stepTime(at, str(get(record, "timestamp"))) : null });
      Object.defineProperty(step, "reversed", { value: { digest: shown ? str(get(map(get(body, "reverses")), "digest")) : null, record: null } });
      return step;
    });
    var ordered = agreementId !== null ? causalOrder(steps, agreementId, keep) : steps;
    ordered.forEach(function (s) {
      if (s.names !== null && s.names.value.digest !== null) {
        var hit = ordered.find(function (o) { return o.payload_digest === s.names.value.digest; });
        if (hit) s.names.value.record = hit.record;
      }
      if (s.reversed.digest !== null) {
        var back = ordered.find(function (o) { return o.payload_digest === s.reversed.digest; });
        if (back) s.reversed.record = back.record;
      }
      var named = s.dispute !== null ? s.dispute.value : null;
      if (named !== null && named.ruling_digest !== null) {
        var ruled = ordered.find(function (o) { return o.payload_digest === named.ruling_digest; });
        if (ruled) named.ruling_record = ruled.record;
      }
      (vof(s.cites_statements) || []).forEach(function (ref) {
        var cited = ref.digest !== null ? ordered.find(function (o) { return o.payload_digest === ref.digest; }) : null;
        if (cited) ref.record = cited.record;
      });
    });
    // The order's working members are not the model's.
    ordered.forEach(function (s) { delete s.cites; delete s.book_id; });
    return ordered;
  }
  function stepTime(at, timestamp) {
    if (at !== null && validUtcTime(at)) return at;
    var m = timestamp !== null ? /^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2})(\.\d+)?Z$/.exec(timestamp) : null;
    return m && validUtcTime(m[1] + "Z") ? m[1] + "Z" : timestamp;
  }
  function optionalWordOrNull(words, value) { return typeof value === "string" && words.indexOf(value) >= 0 ? value : null; }

  // capsulectl verify's own answer for each bundle check, as the page runtime carries it in the
  // x-deal-v1 entry (#382): {name: {status, findings}} with strings only, or null when none came.
  function reportedChecks(verification) {
    var entry = seq(map(verification).extensions).map(map).find(function (e) { return e.kind === EXTENSION_V1 && e.report === "standalone"; });
    var given = entry !== undefined ? get(entry, "checks") : null;
    if (!isMap(given)) return null;
    var out = {};
    Object.keys(given).forEach(function (name) {
      var c = map(given[name]);
      if (typeof c.status !== "string") return;
      out[name] = { status: c.status, findings: seq(c.findings).filter(function (f) { return typeof f === "string"; }) };
      // Who ran the check and when (the History page's checks[].by/at, #692, #790): both or neither. Only a check that ran is named; the
      // holder's own page reads one as checked (hand run 0.36.0, F2; Sherlock2 on #790/#794). Without them it stays the verifier's report.
      if ((c.status === "pass" || c.status === "fail") && namedCheck(c)) { out[name].by = c.by; out[name].at = wholeSecond(c.at); }
    });
    return out;
  }
  // A check the holder's own verifier ran and names (by: a program token, at: a UTC time; both or neither, History's checks[].by/at).
  // The time may carry fractional seconds (History's checks[].at does); the page says it to the second.
  function wholeSecond(t) { return typeof t === "string" ? t.replace(/^(\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2})\.\d+Z$/, "$1Z") : t; }
  function namedCheck(c) { return isMap(c) && typeof c.by === "string" && /^[a-z0-9][a-z0-9._-]{0,31}$/.test(c.by) && validUtcTime(wholeSecond(c.at)); }
  function reportedEntry(verification, member) {
    var entry = seq(map(verification).extensions).map(map).find(function (e) { return e.kind === EXTENSION_V1 && e.report === "standalone"; });
    return entry !== undefined ? get(entry, member) : null;
  }
  function reportedVerdict(verification) {
    var v = reportedEntry(verification, "verdict");
    return typeof v === "string" && v !== "" ? v : null;
  }
  // A countersignature's kind as agent-action-capsule names it. Before its 0.24.0 three kinds had other names, and a
  // page runtime built with an earlier one still hands them over.
  function countersignKind(kind) {
    return kind === "hollow" ? "none" : kind === "not-independent" ? "not_independent" : kind === "unresolved-signer" ? "unresolved_signer" : kind;
  }
  // The page's classification of each countersignature, as the runtime carries it: [{kind, name, at}].
  function reportedCountersigned(verification) {
    var given = reportedEntry(verification, "countersigned");
    if (!Array.isArray(given)) return null;
    return given.filter(isMap).map(function (c) {
      return { kind: countersignKind(or(str(get(c, "kind")), "unknown")), name: str(get(c, "name")), at: str(get(c, "at")) };
    });
  }
  // The page's own check of the countersigned copy it carries (#456), as the runtime carries it:
  // {name, at, k, n} only when every check passed, else null.
  function reportedCountersignedCopy(verification) {
    var c = map(reportedEntry(verification, "countersigned_copy"));
    var name = str(get(c, "name")), at = str(get(c, "at")), k = get(c, "k"), n = get(c, "n");
    if (name === null || at === null || !Number.isInteger(k) || !Number.isInteger(n) || k < 1 || k > n) return null;
    return { name: name, at: at, k: k, n: n, independent: get(c, "independent") === true };
  }
  function reportedCommand(verification) {
    var entry = seq(map(verification).extensions).map(map).find(function (e) { return e.kind === EXTENSION_V1 && e.report === "standalone"; });
    var command = entry !== undefined ? get(entry, "verify_command") : null;
    return typeof command === "string" && command !== "" ? command : null;
  }

  // ---- the seller model (seller.py) -----------------------------------------

  // `at(path)`: the source of a member of `body`; the amount names its two members (formatAmount joins them).
  function sellerAmount(body, minorKey, at) {
    var minor = get(body, minorKey || "amount_minor"), currency = str(get(body, "currency"));
    if (typeof minor === "number" && Number.isInteger(minor) && currency) {
      return withSrc(fact("amount", formatAmount(minor, currency), "amount"), at ? amountSrc(at("/" + (minorKey || "amount_minor")), at("/currency")) : null);
    }
    return null;
  }

  function recordTypeOf(payload) {
    return or(str(get(payload, "type")), str(get(map(get(payload, EXTENSION)), "record_type")));
  }

  function refDigests(payload, rel) {
    var refs = or(get(payload, "refs"), get(map(get(payload, EXTENSION)), "refs"));
    var out = [];
    seq(refs).forEach(function (ref) {
      ref = map(ref);
      var digest = str(get(ref, "digest"));
      if (get(ref, "rel") === rel && digest !== null) out.push(digest);
    });
    return out;
  }

  // Where each of refDigests' digests sits in the payload, in the same order (a source for each).
  function refPointers(payload, rel) {
    var inExtension = !truthy(get(payload, "refs"));
    var base = inExtension ? "/agent_input/" + pointerKey(EXTENSION) + "/refs/" : "/agent_input/refs/";
    var out = [];
    seq(or(get(payload, "refs"), get(map(get(payload, EXTENSION)), "refs"))).forEach(function (ref, i) {
      ref = map(ref);
      if (get(ref, "rel") === rel && str(get(ref, "digest")) !== null) out.push(base + i + "/digest");
    });
    return out;
  }

  // The JSON pointer (under the body) of each of commitmentsOf's commitments, in the same order: its
  // label joins member names with "." for the page, which a member name holding a "." would make ambiguous.
  function commitmentPointers(body, prefix) {
    prefix = prefix || "";
    var out = [];
    sortedKeys(body).forEach(function (key) {
      var value = body[key];
      if (key.slice(-"_commitment".length) === "_commitment") {
        if (str(value) !== null) out.push(prefix + "/" + pointerKey(key));
        return;
      }
      out = out.concat(commitmentPointers(map(value), prefix + "/" + pointerKey(key)));
    });
    return out;
  }

  function commitmentsOf(step, body, prefix) {
    prefix = prefix || "";
    var out = [];
    sortedKeys(body).forEach(function (key) {
      var value = body[key];
      if (key.slice(-"_commitment".length) === "_commitment") {
        var c = str(value);
        if (c !== null) out.push([step, prefix + key, c]);
        return;
      }
      out = out.concat(commitmentsOf(step, map(value), prefix + key + "."));
    });
    return out;
  }

  function buildSeller(v, audience) {
    if (!sellerKindEngaged(v)) throw new Unavailable("the copy does not engage " + SELLER_KIND);
    var role = sealedSide(v);
    if (role !== "seller") throw new Unavailable("the copy engages " + SELLER_KIND + " and its sealed records show side " + role + ", not seller");
    var receipt = buildReceipt(v, audience);
    var raw = new Reader(v).sealedReport()[1];

    var payloads = new Map();
    receipt.steps.forEach(function (step) {
      var payload = v.disclosed(step.capsule_id, "agent_input");
      if (isMap(payload) && step.section !== "report") payloads.set(step.capsule_id, payload);
    });
    var kindOf = new Map();
    iter(get(raw, "steps")).map(map).forEach(function (entry) {
      var cid = str(get(entry, "capsule_id")), kind = str(get(entry, "kind"));
      if (cid !== null && kind !== null) kindOf.set(cid, kind);
    });
    var bodies = function (recordType) {
      var out = [];
      payloads.forEach(function (p, cid) { if (recordTypeOf(p) === recordType) out.push([cid, map(get(p, "body"))]); });
      return out;
    };
    var withheld = function (kind) {
      return receipt.steps.filter(function (s) { return s.disclosure === "withheld" && kindOf.get(s.capsule_id) === kind; }).map(function (s) { return s.capsule_id; });
    };
    var byDigest = new Map();
    var digestOfPayload = new Map();
    payloads.forEach(function (p, cid) {
      var d = recordDigest(p);
      digestOfPayload.set(cid, d);
      if (d !== null) byDigest.set(d, cid);
    });

    var bodyAt = function (cid, path) { return inRecord(cid, "/agent_input/body" + path); };
    var acceptances = [];
    bodies("action-approval/v0").forEach(function (pair) {
      var cid = pair[0], body = pair[1];
      if (get(body, "kind") !== ACCEPTANCE_KIND) return;
      var named = str(get(map(get(body, "proposed_action_ref")), "digest"));
      var acceptance = {
        step: cid, channel: str(get(body, "channel")), observed_at: str(get(body, "observed_at")), offer_digest: named,
        offer: named && byDigest.has(named) ? byDigest.get(named) : null,
      };
      acceptance.sources = sourcesOf(acceptance, {
        step: inRecord(cid, "/record/capsule_id"),
        channel: bodyAt(cid, "/channel"),
        observed_at: bodyAt(cid, "/observed_at"),
        offer_digest: bodyAt(cid, "/proposed_action_ref/digest"),
        // The offer whose payload digest this page computed equals the one named.
        offer: acceptance.offer === null ? null : { derived: "ref", from: [bodyAt(cid, "/proposed_action_ref/digest"), inRecord(acceptance.offer, "/agent_input")] },
      });
      acceptances.push(acceptance);
    });

    var proposed = bodies("proposed-action/v0").filter(function (pair) { return ["offer", "commit"].indexOf(get(pair[1], "action")) >= 0; });
    var supersededBy = new Map();
    // The source of each "supersedes" link: the newer offer's reference and the older offer it names.
    var supersededByAt = new Map();
    proposed.forEach(function (pair) {
      var at = refPointers(payloads.get(pair[0]), "supersedes");
      refDigests(payloads.get(pair[0]), "supersedes").forEach(function (d, i) {
        var old = byDigest.get(d);
        if (truthy(old)) {
          supersededBy.set(old, pair[0]);
          supersededByAt.set(old, { derived: "ref_by", from: [inRecord(pair[0], at[i]), inRecord(old, "/agent_input")] });
        }
      });
    });
    var acceptedBy = new Map();
    acceptances.forEach(function (a) { if (a.offer !== null) acceptedBy.set(a.offer, a.step); });
    var offers = proposed.map(function (pair) {
      var cid = pair[0], body = pair[1];
      var supersedes = null;
      var supersedesAt = null;
      var refs = refDigests(payloads.get(cid), "supersedes");
      var refsAt = refPointers(payloads.get(cid), "supersedes");
      for (var i = 0; i < refs.length; i++) {
        if (byDigest.has(refs[i])) {
          supersedes = byDigest.get(refs[i]);
          supersedesAt = { derived: "ref", from: [inRecord(cid, refsAt[i]), inRecord(supersedes, "/agent_input")] };
          break;
        }
      }
      var offer = {
        step: cid, action: pyStr(get(body, "action")), amount: sellerAmount(body, null, function (path) { return bodyAt(cid, path); }), digest: digestOfPayload.get(cid),
        supersedes: supersedes, superseded_by: supersededBy.has(cid) ? supersededBy.get(cid) : null,
        accepted_by: acceptedBy.has(cid) ? acceptedBy.get(cid) : null,
      };
      offer.sources = sourcesOf(offer, {
        step: inRecord(cid, "/record/capsule_id"),
        action: bodyAt(cid, "/action"),
        // This page's digest of the offer's payload (recordDigest).
        digest: { derived: "payload_digest", from: [inRecord(cid, "/agent_input")] },
        supersedes: supersedesAt,
        superseded_by: supersededByAt.has(cid) ? supersededByAt.get(cid) : null,
        accepted_by: offer.accepted_by === null ? null : { derived: "ref_by", from: [bodyAt(offer.accepted_by, "/proposed_action_ref/digest"), inRecord(cid, "/agent_input")] },
      });
      return offer;
    });

    var evidence = bodies("evidence").map(function (pair) {
      var e = { step: pair[0], disclosure: "disclosed", source: str(get(pair[1], "source")), verified: get(pair[1], "verified") === true };
      e.sources = sourcesOf(e, { step: inRecord(pair[0], "/record/capsule_id"), source: bodyAt(pair[0], "/source"), verified: bodyAt(pair[0], "/verified") });
      return e;
    }).concat(withheld("evidence").map(function (cid) { return { step: cid, disclosure: "withheld", source: null, verified: null, sources: { step: inRecord(cid, "/record/capsule_id") } }; }));

    var handover = { state: "not_present", step: null, facts: [] };
    var delivered = bodies("action-outcome/v0").map(function (pair) { return [pair[0], map(get(pair[1], "delivered"))]; })
      .filter(function (pair) { return truthy(pair[1]); });
    if (delivered.length) {
      var last = delivered[delivered.length - 1];
      var terms = last[1];
      var deliveredAt = function (path) { return bodyAt(last[0], "/delivered" + path); };
      var hf = ["item", "quantity"].filter(function (k) { return own(terms, k); })
        .map(function (k) { return withSrc(fact(k, pyStr(terms[k]), k === "quantity" ? "count" : "token"), deliveredAt("/" + k)); });
      var price = sellerAmount(terms, "price_minor", deliveredAt);
      if (price) hf.push(withSrc(fact("price", price.value, "amount"), price.src));
      handover = { state: "recorded", step: last[0], facts: hf };
    } else if (withheld("outcome").length) {
      var wo = withheld("outcome");
      handover = { state: "withheld", step: wo[wo.length - 1], facts: [] };
    }
    if (handover.step !== null) handover.sources = { step: inRecord(handover.step, "/record/capsule_id") };

    var closes = bodies("close");
    var outcome = closes.length ? str(get(closes[closes.length - 1][1], "outcome")) : null;
    var outcomeAt = closes.length ? bodyAt(closes[closes.length - 1][0], "/outcome") : null;

    var baselines = bodies("baseline");
    var opening = baselines.length ? baselines[0][1] : {};
    var authorities = bodies("task-authority/v0");
    var authorityBody = authorities.length ? authorities[0][1] : {};
    var intent = map(get(opening, "intent"));
    var oterms = map(get(opening, "terms"));
    var openingId = baselines.length ? baselines[0][0] : null;
    var it = truthy(str(get(oterms, "item"))) ? withSrc(fact("item", oterms.item), bodyAt(openingId, "/terms/item")) : "not_present";
    if (typeof it === "string" && truthy(str(get(map(get(intent, "asked")), "item")))) it = withSrc(fact("item", pyStr(map(get(intent, "asked")).item)), bodyAt(openingId, "/intent/asked/item"));

    var commits = offers.filter(function (o) { return o.action === "commit"; });
    var acted = bodies("action-record/v0").filter(function (pair) { return get(pair[1], "action") === "commit"; });
    var amount = "not_present";
    var lastActed = acted.length ? acted[acted.length - 1] : null;
    if (lastActed !== null && sellerAmount(lastActed[1])) amount = sellerAmount(lastActed[1], null, function (path) { return bodyAt(lastActed[0], path); }) || "not_present";
    else if (commits.length && commits[commits.length - 1].amount) amount = commits[commits.length - 1].amount;
    else if (receipt.steps.some(function (s) { return kindOf.get(s.capsule_id) === "act" && s.disclosure === "withheld"; })) amount = "withheld";

    var boundsSealed = truthy(or(str(get(authorityBody, "bounds_commitment")), str(get(intent, "bounds_commitment"))));
    var floor;
    if (truthy(get(raw, "bounds_openings"))) floor = "committed";
    else if (boundsSealed || withheld("task_authority").length || withheld("open").length) floor = "withheld";
    else floor = "not_present";

    var isAddress = function (f) { return get(map(f), "class") === "address"; };
    var addressSteps = [];
    iter(get(raw, "told")).map(map).forEach(function (t) {
      if (!iter(get(t, "fields")).some(isAddress)) return;
      iter(get(t, "steps")).map(str).forEach(function (cid) {
        if (cid !== null && kindOf.get(cid) === "disclosure") addressSteps.push(cid);
      });
    });
    bodies("disclosure").forEach(function (pair) {
      if (iter(get(pair[1], "fields")).some(isAddress) && addressSteps.indexOf(pair[0]) < 0) addressSteps.push(pair[0]);
    });
    var address;
    if (addressSteps.some(function (cid) { return payloads.has(cid); })) address = "committed";
    else if (addressSteps.length) address = "withheld";
    else address = "not_present";

    var authorityId = authorities.length ? authorities[0][0] : null;
    var authority = [
      truthy(get(authorityBody, "allowed_actions")) ? withSrc(fact("allowed_actions", iter(authorityBody.allowed_actions).map(pyStr).join(", ")), { derived: "join", from: [bodyAt(authorityId, "/allowed_actions")] }) : null,
      truthy(str(get(authorityBody, "outcome_id"))) ? withSrc(fact("outcome_id", authorityBody.outcome_id), bodyAt(authorityId, "/outcome_id")) : null,
    ].filter(function (f) { return f !== null; });
    var commitments = [];
    payloads.forEach(function (p, cid) { commitments = commitments.concat(commitmentsOf(cid, map(get(p, "body")))); });
    // Each commitment is [step, member, value]: its value is that step's body member (commitmentPointers).
    var commitmentAt = [];
    payloads.forEach(function (p, cid) { commitmentPointers(map(get(p, "body"))).forEach(function (path) { commitmentAt.push(bodyAt(cid, path)); }); });
    var keys = distinct(receipt.steps.map(function (s) { return s.key_id; }).filter(truthy));
    var seller = {
      receipt: receipt,
      item: truthy(opening) || !withheld("open").length ? it : "withheld",
      amount: amount,
      outcome: outcome,
      floor: floor,
      address: address,
      authority: authority,
      offers: offers,
      acceptances: acceptances,
      evidence: evidence,
      handover: handover,
      commitments: commitments,
      keys: keys,
    };
    seller.sources = sourcesOf(seller, {
      outcome: outcomeAt,
      commitments: commitmentAt.length ? { derived: "commitments", from: commitmentAt } : null,
      keys: keys.length ? { derived: "distinct", from: receipt.steps.filter(function (s) { return truthy(s.key_id); }).map(function (s) { return inRecord(s.capsule_id, "/record/key_id"); }) } : null,
    });
    return seller;
  }

  // ---- the composition (composed.py, bilateral.py) ---------------------------

  function pyStrings(v) { return seq(v).map(pyStr); }
  function pair(v) { var s = pyStrings(v).concat(["", ""]); return [s[0], s[1]]; }
  function pyClaim(c) { var o = map(c); return { status: pyStr(get(o, "status")), findings: pyStrings(get(o, "findings")) }; }

  // The page verifier's composed/v1 result (context.extensions[].composed, in
  // agent-action-capsule's ComposedResult shape), as composed.py's Composition.
  function compositionOf(v) {
    var entry = seq(map(v.context).extensions).find(function (e) { return get(map(e), "kind") === COMPOSED_KIND; });
    if (entry === undefined) return null;
    var raw = map(get(map(entry), "composed"));
    if (!truthy(raw)) throw new Unavailable("the page's verifier names a composed/v1 block and carries no result for it");
    if (get(raw, "malformed") === true || !own(raw, "composedDigest")) {
      return {
        status: pyStr(get(raw, "status")), findings: pyStrings(get(raw, "findings")), malformed: true, digest_declared: "", digest_recomputed: "",
        digest_matches: false, members: [], observers: [], closure: { status: "fail", findings: [] }, closure_missing: [], joins: [], corroboration: [],
      };
    }
    var digest = map(get(raw, "composedDigest"));
    var closure = map(get(raw, "compositionClosure"));
    var declared = map(get(map(get(v.bundle, "extensions")), COMPOSED_KIND));
    return {
      status: pyStr(get(raw, "status")),
      findings: pyStrings(get(raw, "findings")),
      malformed: false,
      digest_declared: pyStr(get(digest, "declared")),
      digest_recomputed: pyStr(or(get(digest, "recomputed"), "")),
      digest_matches: get(digest, "matches") === true,
      members: seq(get(raw, "members")).map(map).map(function (m) {
        var b = get(m, "bundle");
        var signature = get(m, "refusalSignature");
        return {
          id: pyStr(get(m, "id")), observer: pyStr(get(m, "observer")), outcome: pyStr(get(m, "outcome")), body: pyStr(get(m, "body")),
          digest: pyStr(get(m, "digest")), findings: pyStrings(get(m, "findings")),
          claims: isMap(b) ? [pyClaim(b.graphClosure), pyClaim(b.intervalCoverage), pyClaim(b.perRecordMembership)] : null,
          refusal_signature: typeof signature === "string" ? signature : null,
          report: null,
        };
      }),
      observers: seq(get(declared, "observers")).map(map).map(function (o) {
        return { id: pyStr(get(o, "id")), role: pyStr(get(o, "role")), custody_domain: pyStr(get(o, "custody_domain")) };
      }),
      closure: pyClaim(closure),
      closure_missing: pyStrings(get(closure, "missing")),
      joins: seq(get(raw, "joins")).map(map).map(function (j) {
        var derived = get(j, "derived");
        return {
          members: pair(get(j, "members")), basis: pyStr(get(j, "basis")), declared: pyStr(get(j, "declared")),
          derived: typeof derived === "string" ? derived : null, result: pyStr(get(j, "result")),
          differences: seq(get(j, "differences")).map(map).map(function (d) {
            return {
              pointer: pyStr(get(d, "pointer")),
              values: seq(get(d, "values")).map(map).map(function (x) { return { member: pyStr(get(x, "member")), resolved: get(x, "resolved") === true, value: own(x, "value") ? x.value : null }; }),
            };
          }),
        };
      }),
      corroboration: seq(get(raw, "corroboration")).map(map).map(function (c) {
        var rep = get(c, "report");
        return { members: pair(get(c, "members")), result: pyStr(get(c, "result")), reasons: pyStrings(get(c, "reasons")), report: typeof rep === "string" ? rep : null };
      }),
    };
  }

  function compositionProblem(c) {
    if (c.status !== "pass" || !c.digest_matches || c.closure.status !== "pass") return "the composition did not pass";
    var members = c.members;
    var copies = members.filter(function (m) { return m.outcome === "artifact"; });
    if (members.length !== 2 || !copies.length || members.some(function (m) { return m.body !== "carried"; })) return "a bilateral receipt is two carried members, at least one a copy";
    if (copies.length === 1 && members.some(function (m) { return m.outcome !== "artifact" && m.outcome !== "absence" && m.outcome !== "refusal"; })) return "a one-sided receipt's other member is an absence or a refusal";
    if (copies.length === 1 && c.joins.some(function (j) { return j.derived !== "one_sided"; })) return "a one-sided composition's joins do not all derive one_sided";
    if (members.some(function (m) { return m.digest !== "reproduced"; })) return "a carried member's digest was not reproduced";
    if (distinct(members.map(function (m) { return m.id; })).length !== 2 || distinct(members.map(function (m) { return m.observer; })).length !== 2) {
      return "the two copies are not from two observers";
    }
    if (c.corroboration.length !== c.joins.length) return "the report does not give one corroboration result per join";
    return null;
  }

  function pageMayShow(audience, cuts) {
    if (audience === null) {
      // The page's audience is not handed to a module: the copies must be
      // ones some page may show together.
      return Object.keys(CUTS).some(function (a) { return pageMayShow(a, cuts); });
    }
    var allowed = own(CUTS, audience) ? CUTS[audience] : [];
    return cuts.every(function (cut) { return allowed.indexOf(cut) >= 0; }) && cuts.filter(function (cut) { return cut === "keep"; }).length <= 1;
  }

  function oneDeal(named) {
    var every = [];
    named.forEach(function (deals) { deals.forEach(function (d) { if (every.indexOf(d) < 0) every.push(d); }); });
    every.sort(codepointCompare);
    if (named.some(function (deals) { return deals.length === 0; })) return ["unnamed", every];
    if (every.length === 1) return ["agree", every];
    return ["mismatch", every];
  }

  function carriedBodies(v) {
    var block = map(get(map(get(v.bundle, "extensions")), COMPOSED_KIND));
    return seq(get(block, "members")).map(map).filter(function (raw) {
      return get(raw, "outcome") === "artifact" && isMap(get(raw, "bundle"));
    });
  }
  // Where each carried copy sits in the bundle: a party's own sources resolve inside it.
  function carriedAt(v) {
    var block = map(get(map(get(v.bundle, "extensions")), COMPOSED_KIND));
    var out = [];
    seq(get(block, "members")).map(map).forEach(function (raw, i) {
      if (get(raw, "outcome") === "artifact" && isMap(get(raw, "bundle"))) out.push("/extensions/" + pointerKey(COMPOSED_KIND) + "/members/" + i + "/bundle");
    });
    return out;
  }

  // sides.missing_member: the one absence member, its body read
  // from the bundle's own block (carried, its digest reproduced:
  // compositionProblem).
  function missingMember(v, composition) {
    var others = composition.members.filter(function (m) { return m.outcome === "absence" || m.outcome === "refusal"; });
    if (others.length !== 1) return null;
    var member = others[0];
    var observer = composition.observers.find(function (o) { return o.id === member.observer; }) || null;
    var block = map(get(map(get(v.bundle, "extensions")), COMPOSED_KIND));
    var raw = seq(get(block, "members")).map(map).find(function (r) { return get(r, "id") === member.id; }) || {};
    if (member.outcome === "refusal") {
      var body = map(get(raw, "refusal"));
      var issued = str(get(body, "issued_at")), reason = str(get(body, "reason"));
      if (issued === null || reason !== "policy_declined" || member.refusal_signature !== "verified") {
        throw new Unavailable("the refusal member " + pyRepr(member.id) + " is not a verified policy_declined refusal");
      }
      return withMissingSrc({ member: member.id, role: observer ? observer.role : null, window: [issued, issued], kind: "refusal", reason: reason }, composition, member, observer, block, "/refusal/issued_at", "/refusal/issued_at", "/refusal/reason");
    }
    var win = map(get(map(get(raw, "absence")), "window"));
    var start = str(get(win, "from")), end = str(get(win, "to"));
    if (start === null || end === null) throw new Unavailable("the absence member " + pyRepr(member.id) + " carries no window");
    return withMissingSrc({ member: member.id, role: observer ? observer.role : null, window: [start, end], kind: "absence", reason: null }, composition, member, observer, block, "/absence/window/from", "/absence/window/to", null);
  }
  // Where the missing member's own values were read, kept off the model the Python twin is compared with (drawing only):
  // `marks` holds the sources of its window, reason and role and of the outcome that picks its words.
  function withMissingSrc(missing, composition, member, observer, block, fromPath, toPath, reasonPath) {
    var members = seq(get(block, "members")).map(map);
    var ri = members.findIndex(function (r) { return get(r, "id") === member.id; });
    var oi = observer ? composition.observers.indexOf(observer) : -1;
    var at = function (path) { return { bundle: "/extensions/" + pointerKey(COMPOSED_KIND) + "/members/" + ri + path }; };
    Object.defineProperty(missing, "marks", {
      value: {
        start: at(fromPath), end: at(toPath), reason: reasonPath ? at(reasonPath) : null,
        role: oi < 0 ? null : { bundle: "/extensions/" + pointerKey(COMPOSED_KIND) + "/observers/" + oi + "/role" },
        outcome: { report: COMPOSED_KIND, path: "/members/" + composition.members.indexOf(member) + "/outcome" },
      },
    });
    return missing;
  }

  // sides.plain_date: an RFC 3339 timestamp's date, as "Oct 9, 2026".
  var MONTHS = ["Jan", "Feb", "Mar", "Apr", "May", "Jun", "Jul", "Aug", "Sep", "Oct", "Nov", "Dec"];
  function plainDate(value) {
    var m = /^(\d{4})-(\d{2})-(\d{2})(?:T|$)/.exec(value);
    if (m === null || +m[2] < 1 || +m[2] > 12) return value;
    return MONTHS[+m[2] - 1] + " " + +m[3] + ", " + m[1];
  }

  // sides.plain_time: a UTC RFC 3339 instant, as "Oct 9, 2026, 18:00 UTC"; anything else as it is.
  // The reader's own zone is set after drawing (localTimes), where the page has a script.
  function plainTime(value) {
    var m = /^(\d{4})-(\d{2})-(\d{2})T(\d{2}):(\d{2})(?::\d{2}(?:\.\d+)?)?(?:Z|[+-]00:00)$/.exec(value);
    if (m === null || +m[2] < 1 || +m[2] > 12 || +m[3] < 1 || +m[3] > 31 || +m[4] > 23 || +m[5] > 59) return value;
    return MONTHS[+m[2] - 1] + " " + +m[3] + ", " + m[1] + ", " + m[4] + ":" + m[5] + " UTC";
  }

  // "18:56:20 UTC" for a UTC RFC 3339 instant; the value as it is otherwise.
  // With minutesOnly, "18:56 UTC" (a deadline).
  function utcClock(value, minutesOnly) {
    var m = /^\d{4}-\d{2}-\d{2}T(\d{2}:\d{2})(:\d{2})?(?:\.\d+)?(?:Z|[+-]00:00)$/.exec(value);
    if (m === null) return value;
    return m[1] + (minutesOnly ? "" : m[2] || ":00") + " UTC";
  }

  // Each data-time span the drawing made, said in the reader's own time zone.
  // The formatter that says a time in the reader's zone, or null where the browser cannot make one (then every time stays UTC).
  function localFormat() {
    var Format = typeof Intl !== "undefined" && Intl.DateTimeFormat;
    if (!Format) return null;
    try { return new Format(undefined, { year: "numeric", month: "short", day: "numeric", hour: "numeric", minute: "2-digit", timeZoneName: "short" }); } catch (e) { return null; }
  }
  function localTimes(root) {
    var format = localFormat();
    if (format === null) return;
    Array.prototype.forEach.call(root.querySelectorAll("[data-time]:not([data-zone=utc])"), function (node) {
      var date = new Date(node.getAttribute("data-time"));
      if (!isNaN(date.getTime())) node.textContent = format.format(date);
    });
  }

  // sides.two_copy_case.
  function twoCopyCase(dealState, joins) {
    var agreed = joins.length > 0 && joins.every(function (jv) {
      return jv.join.derived === "agree" && jv.join.result === "derived_matches" && !!jv.corroboration && jv.corroboration.result === "corroborating";
    });
    return dealState === "agree" && agreed ? "both" : "not_agreed";
  }

  // bilateral.build_bilateral. Asynchronous: each carried copy is verified by
  // the page's runtime, which may need a digest.
  function buildBilateral(v, env, pageChecks) {
    if (!v.verified) return Promise.reject(new Unavailable("the bundle did not verify"));
    var composition;
    try {
      composition = env.composition(v);
    } catch (e) {
      return Promise.reject(e);
    }
    if (composition === null) return Promise.reject(new Unavailable("no composed/v1 result was reported for this bundle"));
    var problem = compositionProblem(composition);
    if (problem !== null) return Promise.reject(new Unavailable(problem));
    var raws = carriedBodies(v);
    var rawsAt = carriedAt(v);
    var members = [];
    for (var i = 0; i < raws.length; i++) {
      var member = composition.members.find(function (m) { return m.id === pyStr(get(raws[i], "id")); });
      if (!member) return Promise.reject(new Unavailable("the verifier assesses no carried bundle for a member"));
      members.push(member);
    }
    return Promise.all(raws.map(function (raw, i) {
      // A carried copy the page's runtime cannot verify is no copy to show.
      return Promise.resolve().then(function () { return env.memberContext(raw.bundle, members[i].id, v.context); }).then(null, function (err) {
        throw err instanceof Unavailable ? err : new Unavailable("a carried copy could not be verified: " + (err && err.message));
      });
    })).then(function (contexts) {
      var copies = composition.members.filter(function (m) { return m.outcome === "artifact"; }).length;
      if (contexts.length !== copies) throw new Unavailable("the bundle does not carry the copies its report assessed");
      var views = [];
      var parties = contexts.map(function (ctx, i) {
        var pv = view(ctx, env);
        views.push(pv);
        var m = members[i];
        var observer = composition.observers.find(function (o) { return o.id === m.observer; }) || null;
        var cut = copyAudience(pv);
        if (!sellerKindEngaged(pv) && sealedSide(pv) === "seller") throw new Unavailable(m.id + " is sealed as a seller's copy and does not engage the seller kind");
        var seller = sellerKindEngaged(pv) ? buildSeller(pv, cut) : null;
        var party = {
          member: m.id, observer: m.observer, role: observer ? observer.role : null, custody_domain: observer ? observer.custody_domain : null,
          audience: cut, deals: namedDeals(pv), assurance: pv.assurance, receipt: buildReceipt(pv, cut), seller: seller,
        };
        var mi = composition.members.indexOf(m), oi = composition.observers.indexOf(observer);
        // The record pointers under `receipt` and `seller` resolve in this party's carried copy (`src`).
        party.src = { bundle: rawsAt[i] };
        party.sources = sourcesOf(party, {
          member: { report: COMPOSED_KIND, path: "/members/" + mi + "/id" },
          observer: { report: COMPOSED_KIND, path: "/members/" + mi + "/observer" },
          role: oi < 0 ? null : { bundle: "/extensions/" + pointerKey(COMPOSED_KIND) + "/observers/" + oi + "/role" },
          custody_domain: oi < 0 ? null : { bundle: "/extensions/" + pointerKey(COMPOSED_KIND) + "/observers/" + oi + "/custody_domain" },
          audience: party.receipt.report.sources.audience || null,
        });
        return party;
      });
      if (!pageMayShow(env.audience, parties.map(function (p) { return p.audience; }))) {
        throw new Unavailable("a page does not show copies cut for " + parties.map(function (p) { return p.audience; }).join(", "));
      }
      var deal = oneDeal(parties.map(function (p) { return p.deals; }));
      var joins = composition.joins.map(function (j, i) { return { join: j, corroboration: composition.corroboration[i] }; });
      var missing = missingMember(v, composition);
      var model = {
        deal: deal[0] === "agree" ? deal[1][0] : null,
        deal_state: deal[0],
        named: deal[1],
        parties: parties,
        joins: joins,
        composition: composition,
        bundle_digest: v.assurance.bundle_digest,
        verification: withCopies(v.verification, views.map(function (pv) { return pv.verification; })),
        case: missing !== null ? (missing.kind === "refusal" ? "limit" : "one_sided") : twoCopyCase(deal[0], joins),
        missing: missing,
      };
      // The composition is the page's verifier's result (compositionOf): each join and corroboration is its entry.
      joins.forEach(function (j, i) {
        j.src = { report: COMPOSED_KIND, path: "/joins/" + i };
        // The corroboration's own entry in the report (drawing only, off the compared model).
        Object.defineProperty(j, "corroboration_src", { value: { report: COMPOSED_KIND, path: "/corroboration/" + i } });
      });
      // Where each carried copy sits: the deals they name are read from them (drawing only, off the compared model).
      Object.defineProperty(model, "party_srcs", { value: rawsAt.map(function (p) { return { bundle: p }; }) });
      model.sources = sourcesOf(model, {
        // The one deal every carried copy's disclosed records name (namedDeals).
        deal: model.deal === null ? null : { derived: "one_deal", from: parties.map(function (p, i) { return { bundle: rawsAt[i] }; }) },
        bundle_digest: { checked: "bundle_digest" },
      });
      return withCarriedSettlement(parties, views, env, pageChecks).then(function () { return model; });
    });
  }

  // A carried seller copy's settled leg is read as that copy's own seller receipt reads it (capsule-viewer#1180):
  // the same proof check on its own context, then the same line. Asked only once buildSeller accepted the copy.
  // With no settled leg nothing is written, so a rail alone draws no line here.
  function withCarriedSettlement(parties, views, env, pageChecks) {
    var sellers = parties.map(function (p, i) { return { seller: p.seller, view: views[i] }; }).filter(function (c) { return c.seller !== null; });
    var asked = sellers.map(function (c) { return pageChecks ? askSettlementCheck(c.view.context, env.preimageCheck) : null; });
    return Promise.all(asked).then(function () {
      sellers.forEach(function (c) {
        var line = settlementOf(c.view, pageChecks && SETTLEMENT_CHECKS !== null ? SETTLEMENT_CHECKS.get(c.view.context) : undefined);
        if (settledLine(line)) c.seller.receipt.settlement = line;
      });
    });
  }

  // ---- drawing: the kit (capsule_viewer.kit.components), as DOM -------------
  // A child is a string (a text node), a node, an array of children, or null.

  function Drawing(doc) { this.doc = doc; }
  Drawing.prototype.el = function (tag, attrs, children) {
    var node = this.doc.createElement(tag);
    var a = attrs || {};
    Object.keys(a).forEach(function (k) { if (a[k] !== null && a[k] !== undefined) node.setAttribute(k, a[k]); });
    this.append(node, children);
    return node;
  };
  Drawing.prototype.append = function (node, children) {
    var self = this;
    if (children === null || children === undefined) return;
    if (Array.isArray(children)) { children.forEach(function (c) { self.append(node, c); }); return; }
    node.appendChild(typeof children === "string" ? this.doc.createTextNode(children) : children);
  };
  Drawing.prototype.frag = function (children) {
    var f = this.doc.createDocumentFragment();
    this.append(f, children);
    return f;
  };

  function pyRepr(s) {
    var quote = s.indexOf("'") >= 0 && s.indexOf('"') < 0 ? '"' : "'";
    var body = s.replace(/\\/g, "\\\\").replace(/\n/g, "\\n").replace(/\r/g, "\\r").replace(/\t/g, "\\t");
    if (quote === "'") body = body.replace(/'/g, "\\'");
    return quote + body + quote;
  }

  function Kit(d) { this.d = d; }
  Kit.prototype.refusal = function (component, value, reason) {
    return this.d.el("span", { class: "cv-refusal cv-badge", "data-refused": component }, [component + " refused " + pyRepr(value) + ": " + reason]);
  };
  Kit.prototype.section = function (title, children, level) {
    level = level || 2;
    if ([2, 3, 4].indexOf(level) < 0) throw new Error("section level must be 2, 3 or 4, got " + level);
    var d = this.d;
    return d.el("section", { class: "cv-section", "data-cv": "section" }, [
      d.el("h" + level, { class: "cv-section__title" }, [title]),
      d.el("div", { class: "cv-section__body" }, children),
    ]);
  };
  Kit.prototype.metricGrid = function (metrics) {
    var d = this.d;
    var tiles = metrics.map(function (m) {
      var parts = [d.el("dt", { class: "cv-metric__label" }, [m.label]), d.el("dd", { class: "cv-metric__value" }, [m.value])];
      if (m.note) parts.push(d.el("dd", { class: "cv-metric__note" }, [m.note]));
      return d.el("div", { class: "cv-metric" }, parts);
    });
    return d.el("div", { class: "cv-metrics-wrap", "data-cv": "metric-grid" }, [d.el("dl", { class: "cv-metrics" }, tiles)]);
  };
  Kit.prototype.dataTable = function (columns, rows) {
    var d = this.d;
    rows.forEach(function (row, i) {
      if (row.length !== columns.length) throw new Error("data_table row " + i + " has " + row.length + " cells for " + columns.length + " columns");
    });
    var head = d.el("thead", {}, [d.el("tr", {}, columns.map(function (c) { return d.el("th", { scope: "col" }, [c]); }))]);
    var body = d.el("tbody", {}, rows.map(function (row) {
      // A column's header may be a marked node (a draw that marks its sources); the label is its text.
      return d.el("tr", {}, row.map(function (cell, i) { return d.el("td", { "data-label": typeof columns[i] === "string" ? columns[i] : columns[i].textContent }, [cell]); }));
    }));
    return d.el("div", { class: "cv-table-wrap", "data-cv": "data-table" }, [d.el("table", { class: "cv-table" }, [head, body])]);
  };
  Kit.prototype.disclosureBadge = function (state, src) {
    if (!own(DISCLOSURE_STATES, state)) return this.refusal("DisclosureBadge", state, "state must be one of " + Object.keys(DISCLOSURE_STATES).join(", "));
    var entry = DISCLOSURE_STATES[state];
    return this.d.el("span", { class: "cv-badge cv-tone--" + entry[1], "data-cv": "disclosure-badge", "data-state": state }, [VS(entry[0], src, "disclosure")]);
  };
  Kit.prototype.drilldown = function (summary, children, expanded) {
    var d = this.d;
    var attrs = { class: "cv-drilldown", "data-cv": "drilldown" };
    if (expanded) attrs.open = "";
    return d.el("details", attrs, [d.el("summary", {}, [summary]), d.el("div", { class: "cv-drilldown__body" }, children)]);
  };
  Kit.prototype.evidenceDetails = function (list) {
    var d = this.d, kit = this;
    return d.el("ul", { class: "cv-evidence", "data-cv": "evidence-details" }, list.map(function (it) {
      var parts = [d.el("div", { class: "cv-evidence__head" }, [d.el("span", { class: "cv-evidence__label" }, [it.label]), kit.disclosureBadge(it.disclosure, it.disclosure_src)])];
      if (it.media_type) parts.push(d.el("span", { class: "cv-muted" }, [it.media_type]));
      if (it.digest) parts.push(d.el("span", { class: "cv-mono" }, [VS(it.digest, it.digest_src)]));
      if (it.note) parts.push(d.el("span", {}, [it.note]));
      return d.el("li", { class: "cv-evidence__item" }, parts);
    }));
  };
  Kit.prototype.outcome = function (outcome, cls, src) {
    if (!own(VERIFICATION_OUTCOMES, outcome)) return this.refusal("VerificationDetails", outcome, "outcome must be one of " + Object.keys(VERIFICATION_OUTCOMES).join(", "));
    var entry = VERIFICATION_OUTCOMES[outcome];
    return this.d.el("span", { class: cls + " cv-tone--" + entry[1], "data-outcome": outcome }, [VS(entry[0], src, "outcome")]);
  };
  Kit.prototype.verificationDetails = function (result) {
    var d = this.d, kit = this;
    var headline = d.el("div", { class: "cv-verification__outcome-row" }, [
      kit.outcome(result.outcome, "cv-verification__outcome cv-pill", verSrc("/outcome")), d.el("span", { class: "cv-muted" }, [VK("reported_by") + VS(result.verifier, verSrc("/verifier"))]),
    ]);
    var checks = result.checks.map(function (c, i) {
      var parts = [kit.outcome(c.outcome, "cv-pill", verSrc("/checks/" + i + "/outcome")), d.el("span", {}, [VS(c.name, verSrc("/checks/" + i + "/name"))])];
      if (c.detail) parts.push(d.el("span", { class: "cv-mono cv-muted" }, [VS(c.detail, verSrc("/checks/" + i + "/detail"))]));
      return d.el("li", { class: "cv-check" }, parts);
    });
    return d.el("div", { class: "cv-verification", "data-cv": "verification-details" }, [headline, d.el("ul", { class: "cv-checks" }, checks)]);
  };

  // ---- words ----------------------------------------------------------------

  var PLACEHOLDER = /\{([a-z_]+)\}/g;
  // On a shared copy (in a report or a page for anyone) a key's
  // "<key>.report" form wins when the pack has one: the reader may not be the
  // owner, so no line says "you" or "your" (Sherlock2, #386, #395;
  // drawCarrier is set by render for one draw).
  function word(key) {
    var chosen = sharedKey(key);
    return own(WORDS, chosen) ? WORDS[chosen] : null;
  }
  // A key's text as a string, whatever the draw: for formatters and the v0 drawers.
  function wText(key, values) {
    var template = word(key);
    if (template === null) return "[" + key + "]";
    if (marking) return markedWord(key, template, values);
    return template.replace(PLACEHOLDER, function (_, name) {
      if (!values || !own(values, name)) throw new Error("no value for {" + name + "} in " + key);
      return values[name];
    });
  }
  // A key's text: a string, or, while a draw marks its sources (`tagging`, the x-deal-v1 drawer), a node the
  // anti-hardcode test reads (packNode).
  function w(key, values) {
    if (tagging !== null && word(key) !== null) return packNode(tagging, key, values);
    return wText(key, values);
  }

  // ---- source tags (the view-model note's section 5, capsule-viewer#488) -----
  //
  // While the x-deal-v1 drawer draws, every word it shows is marked with where it came from, so a test can tell a
  // wording-pack string or a value read from the copy from text the viewer made up:
  //   * a pack node: `data-src="pack"`, `data-key` the key whose template it is (its ".report" or ".seller" form when
  //     that was the one used); its text is the template's own, each placeholder a child node marked `data-ph`;
  //   * a value node: `data-src="field"`, `data-ptr` the value's source (sourceRef) and `data-fmt` the formatter
  //     (FORMATS) that turned the value into the text shown;
  //   * a derived node: `data-derive` one of a closed list (DERIVATIONS), `data-ptr` every source it reads,
  //     space-separated, so the test recomputes it from them;
  //   * a token: a pack node whose key is the token's prefix and value, `data-ptr` where the value was read.
  // The marks change no text a reader sees. The v0 and provider drawers are not marked yet (PR 4 of the note).
  var tagging = null;
  var TEXT_NODE = 3;
  // The key a shared draw reads for *key*: its form naming the side the records are from ("<key>.report.seller"), else its
  // ".report" form, else itself (#3457: the reader is told "the seller" or "the buyer", not "the holder").
  function sharedKey(key) {
    if (!sharedCarrier(drawCarrier)) return key;
    var report = /\.report$/.test(key) ? key : key + ".report";
    if (drawSide !== null && own(WORDS, report + "." + drawSide)) return report + "." + drawSide;
    return own(WORDS, key + ".report") ? key + ".report" : key;
  }
  function packNode(d, key, values) {
    var chosen = sharedKey(key);
    var template = WORDS[chosen];
    var node = d.el("span", { "data-src": "pack", "data-key": chosen });
    var re = new RegExp(PLACEHOLDER.source, "g"), last = 0, m;
    while ((m = re.exec(template)) !== null) {
      if (m.index > last) node.appendChild(d.doc.createTextNode(template.slice(last, m.index)));
      if (!values || !own(values, m[1])) throw new Error("no value for {" + m[1] + "} in " + key);
      node.appendChild(placeholderNode(d, m[1], values[m[1]]));
      last = re.lastIndex;
    }
    if (last < template.length) node.appendChild(d.doc.createTextNode(template.slice(last)));
    return node;
  }
  // A placeholder's value: the node it is (marked with the placeholder's name), else a plain span around it, which
  // the anti-hardcode test refuses since nothing says where its text came from.
  function placeholderNode(d, name, value) {
    // A node a template places twice (a witness named in two sentences) is drawn once per place.
    var placed = value !== null && typeof value === "object" && value.nodeType === 1 && value.parentNode !== null;
    var node = placed ? value.cloneNode(true)
      : value !== null && typeof value === "object" && value.nodeType === 1 && !value.hasAttribute("data-ph")
        ? value : d.el("span", {}, Array.isArray(value) ? value : [value === null || value === undefined ? "" : value]);
    node.setAttribute("data-ph", name);
    return node;
  }
  // A Sourced value's source as one string: record:<capsule id>#<pointer into its pair>, report:<input>#<pointer>,
  // checked:<input>#<pointer>, bundle:<pointer>, or pack:<id|sha256>.
  // While a party's own receipt is drawn on a bilateral page (`markScope`), its sources resolve inside that party's
  // carried copy: the ref says where the copy sits ("within:<pointer into the bundle>|<ref>").
  var markScope = null;
  function sourceRef(src) {
    var ref = sourceRefIn(src);
    return markScope !== null && marking ? "within:" + markScope + "|" + ref : ref;
  }
  function sourceRefIn(src) {
    if (own(src, "record")) return "record:" + src.record + "#" + src.path;
    if (own(src, "report")) return "report:" + src.report + "#" + (src.path || "");
    if (own(src, "checked")) return "checked:" + src.checked + "#" + (src.path || "");
    if (own(src, "bundle")) return "bundle:" + src.bundle;
    if (own(src, "pack")) return "pack:" + src.pack;
    throw new Error("a source with no kind");
  }
  // The closed list of formatters a value node's text comes from; each is unit-tested (ts/test).
  var FORMATS = {
    // A digest's first eight characters and an ellipsis (v15's "210dc132…"); the node's title carries the whole value.
    head: function (v) { var s = String(v); return s.length > 8 ? s.slice(0, 8) + "\u2026" : s; },
    // As recorded.
    text: function (v) { return String(v); },
    // As recorded, with surrounding white space left out.
    trim: function (v) { return String(v).trim(); },
    // A bank account by its last four characters only (actionstate#4506): as recorded ("ending 5432", which may carry a
    // keyed digest after it), else from the number itself. The number is never drawn whole.
    account_ending: function (v) {
      var s = String(v), m = /^ending ([0-9A-Za-z]{1,4})(?![0-9A-Za-z])/.exec(s);
      return "ending " + (m !== null ? m[1] : s.replace(/[^0-9A-Za-z]/g, "").slice(-4));
    },
    // A money member ({value, assetCode, assetScale}), once, in its recorded asset (moneyOf).
    amount: function (v) { return moneyOf(v); },
    // A record id, digest or key as its short form ("record.short").
    short: function (v) { return shortText(String(v)); },
    // A key as its last four characters after an ellipsis ("…10c9"), the form the mocks give a book's key.
    tail: function (v) { var t = String(v); return "\u2026" + t.slice(-4); },
    // A delivery record's `observed` ("partial:badges_150_of_200") as the count it states: "150 of 200"; else as it is.
    observed: function (v) { var m = /^partial:.*_(\d+)_of_(\d+)$/.exec(String(v)); return m ? m[1] + " of " + m[2] : String(v); },
    // A raw record as JSON, and the same with its time and a leg's observed time left out (timeless).
    json: function (v) { return JSON.stringify(v, null, 2); },
    json_timeless: function (v) { return JSON.stringify(timeless(v), null, 2); },
    // A record's time to the second (stepTime): its sealed `at`, else its timestamp without fractions.
    second: function (v) { return stepTime(null, String(v)); },
    // A money member as an older line says it (legAmount): value and asset code, scaled.
    asset: function (v) { return legAmount(v); },
    // An offer's price, from its terms ({price_minor, currency}), in the offer's own currency, never converted.
    price: function (v) {
      var minor = int(get(v, "price_minor")), currency = str(get(v, "currency"));
      return minor !== null && currency !== null ? formatAmount(minor, currency) : "-";
    },
    // What a report's term owes ({amount_minor, currency}), in its own currency, never converted.
    owed: function (v) {
      var minor = int(get(v, "amount_minor")), currency = str(get(v, "currency"));
      return minor !== null && currency !== null ? formatAmount(minor, currency) : "-";
    },
    // A fixed word of the kit, by its name.
    kit: function (v) { return own(KIT_WORDS, v) ? KIT_WORDS[v] : String(v); },
    // A record id's first sixteen characters, as the provider's table shows it.
    prefix16: function (v) { return String(v).slice(0, 16); },
    // A body member as a fact says it (token): a boolean as true or false, a whole number as digits, a list of words
    // joined by a comma.
    token: function (v) {
      if (typeof v === "boolean") return v ? "true" : "false";
      if (Array.isArray(v)) return v.map(String).join(", ");
      return String(v);
    },
    // A term id with no words of its own, read as words.
    spaced: function (v) { return String(v).replace(/_/g, " "); },
    // A verification outcome as the kit says it ("Verified"), and the same inside a sentence ("verified").
    disclosure: function (v) { return own(DISCLOSURE_STATES, v) ? DISCLOSURE_STATES[v][0] : String(v); },
    outcome: function (v) { return own(VERIFICATION_OUTCOMES, v) ? VERIFICATION_OUTCOMES[v][0] : String(v); },
    outcome_lower: function (v) { return own(VERIFICATION_OUTCOMES, v) ? VERIFICATION_OUTCOMES[v][0].toLowerCase() : String(v); },
    // A UTC instant's clock to the minute ("18:56 UTC"), said beside a deadline's local time.
    utc_minutes: function (v) { return utcClock(String(v), true); },
    // The proof file's name from the deal id ("<deal>.bundle.json"), quoted for a shell when it is not plain.
    // A value as one shell argument: plain, or single-quoted, so an id from a copy cannot run when pasted into a terminal (#691).
    shell: function (v) {
      var s = String(v);
      // No leading "=": zsh expands a word that starts with it ("=ls" is "/bin/ls").
      return /^[A-Za-z0-9._\/:+@-][A-Za-z0-9._\/:=+@-]*$/.test(s) ? s : "'" + s.replace(/'/g, "'\\''") + "'";
    },
    proof_file: function (v) {
      var name = (v || "deal") + ".bundle.json";
      return /^[A-Za-z0-9._-]+$/.test(name) ? name : "'" + name.replace(/'/g, "'\\''") + "'";
    },
  };
  // A value node: the value formatted, marked with its source and formatter.
  function valueNode(d, value, src, fmt, attrs) {
    if (!own(FORMATS, fmt)) throw new Error("no formatter " + fmt);
    return d.el("span", Object.assign({ "data-src": "field", "data-ptr": sourceRef(src), "data-fmt": fmt }, attrs || {}), [FORMATS[fmt](value)]);
  }
  // The closed list of values the viewer works out from its sources; the test recomputes each from them.
  //   window_days: the N of the "#<N>d" its one source ends with;
  //   key_words: the last member name of its one source, spaced;
  //   money: the amount its first source gives, in the currency its second gives;
  //   total: the sum of the money values its sources hold, all of one asset and scale;
  //   spent: a total (first source) less an order's own amount (second), in the currency the third gives;
  //   count: how many sources it lists (each must resolve);
  //   length: how many items the one array it names holds;
  //   count_where: how many items of the one array it names have `data-where` (member=value);
  //   ordinal: its row's place in its list (1-based), the closest li or tr;
  //   leaves: the leaves an MMR of the size its one source gives holds (mmrLeaves);
  //   key: the last member name of its one source (a settlement member's name);
  //   named: the short id of the record (second source) whose payload digest is the digest a statement names (first);
  //   book: on a pack node, whose book a record is in: its signing key (first source) is the agreement's own key,
  //     its counterparty_key or its adjudicator's key (second source), and the key says which;
  //   tally: how many check rows the page drew in the state `data-where` names (state=<s>), within the fold the number labels (the passed fold leaves out the other side's half, #733);
  //   opposite: on a pack node, the other party's role word: the agreement's own role (the source) is buyer or
  //     seller, and the node's key names the other one.
  var DERIVATIONS = ["money", "spent", "total", "window_days", "key_words", "key_title", "count", "length", "count_where", "ordinal", "leaves", "key", "named", "book", "opposite", "tally"];
  function derivedNode(d, how, text, srcs, attrs) {
    if (DERIVATIONS.indexOf(how) < 0) throw new Error("no derivation " + how);
    return d.el("span", Object.assign({ "data-src": "field", "data-derive": how, "data-ptr": srcs.map(sourceRef).join(" ") }, attrs || {}), [String(text)]);
  }

  // ---- source marks for the x-deal-v0 and provider drawers (capsule-viewer#533) --------------------------------
  //
  // Those drawers build their lines as strings (wText, concatenated, joined, put in tables), so they cannot return a
  // marked node the way the x-deal-v1 drawer's w() does. While one of them draws (`marking`), a word, a placeholder
  // and a value read from the copy are strings that carry their marks in noncharacters, which survive
  // concatenation; expandMarks turns each into the same nodes the x-deal-v1 drawer draws (data-src, data-key, data-ph,
  // data-ptr, data-fmt, data-derive, data-time), once the whole tree is built. The marks are noncharacters (U+FDD0 to U+FDDA),
  // each followed by a nonce made when the script runs (below). The marks change no text a reader sees.
  //   word:         WORD key [PTR ptr] SEP body WORD_END       body: literal text and placeholders
  //   placeholder:  PH name SEP value PH_END                   value: text, a word or a value
  //   value:        VAL ref SEP fmt-or-"d:" derivation SEP time SEP text VAL_END
  var marking = false;
  // Each mark is a noncharacter followed by a nonce made when this script runs (the same scheme as the History view's
  // ts/src/history-marks.ts), so only this page's own marks are marks: a model string that holds a noncharacter, or a
  // forged mark, is text and is drawn as it is held. The script's bytes hold no nonce, so they are the same on every load.
  var NONCE = (function () {
    var bytes = new Array(12), c = typeof globalThis !== "undefined" ? globalThis.crypto : undefined, i;
    // A runtime without crypto (a vm context, an old page) falls back to Math.random, which still tells text from marks.
    if (c && typeof c.getRandomValues === "function" && typeof Uint8Array === "function") bytes = Array.prototype.slice.call(c.getRandomValues(new Uint8Array(12)));
    else for (i = 0; i < 12; i++) bytes[i] = Math.floor(Math.random() * 256);
    return bytes.map(function (b) { return String.fromCharCode(97 + (b % 26)); }).join("");
  })();
  function mark(code) { return String.fromCharCode(code) + NONCE; }
  var MK = { word: mark(0xFDD0), sep: mark(0xFDD1), wordEnd: mark(0xFDD2), ph: mark(0xFDD3), phEnd: mark(0xFDD4), val: mark(0xFDD5), valEnd: mark(0xFDD6), ptr: mark(0xFDD7), list: mark(0xFDD8), listEnd: mark(0xFDD9), when: mark(0xFDDA) };
  var MARK_CHARS = /[\uFDD0-\uFDDA]/;
  // The role of the mark that starts at `at` in `text`, if any.
  var ROLES = Object.keys(MK);
  function roleAt(text, at) {
    if (!MARK_CHARS.test(text.charAt(at))) return null;
    for (var i = 0; i < ROLES.length; i++) if (text.slice(at, at + MK[ROLES[i]].length) === MK[ROLES[i]]) return ROLES[i];
    return null;
  }
  // The words a marked string says, with the marks and the names they carry left out.
  function stripMarks(text) {
    var str = String(text), out = "", i = 0;
    function skipTo(ch, times) {
      for (var n = 0; n < times; n++) {
        var at = str.indexOf(ch, i);
        i = at < 0 ? str.length : at + ch.length;
      }
    }
    while (i < str.length) {
      var role = roleAt(str, i);
      if (role === null) { out += str.charAt(i++); continue; }
      i += MK[role].length;
      if (role === "word" || role === "ph" || role === "list") skipTo(MK.sep, 1);
      else if (role === "val") skipTo(MK.sep, 3);
    }
    return out;
  }
  function markedWord(key, template, values, ptr, when) {
    var chosen = sharedKey(key);
    var re = new RegExp(PLACEHOLDER.source, "g"), last = 0, m, body = "";
    while ((m = re.exec(template)) !== null) {
      body += template.slice(last, m.index);
      if (!values || !own(values, m[1])) throw new Error("no value for {" + m[1] + "} in " + key);
      var v = values[m[1]];
      body += MK.ph + m[1] + MK.sep + (v === null || v === undefined ? "" : String(v)) + MK.phEnd;
      last = re.lastIndex;
    }
    body += template.slice(last);
    return MK.word + chosen + (ptr ? MK.ptr + sourceRef(ptr) : "") + (when ? MK.when + sourceRef(when) : "") + MK.sep + body + MK.wordEnd;
  }
  // A value read from the copy: its text is the formatter's output for it, marked with its source. With no mark in
  // force, or no source given, just the text (the test then refuses it as unmarked).
  function V(value, src, fmt) {
    // The formatter works on plain words, so no mark is put on what it writes.
    var was = marking;
    marking = false;
    var text;
    try { text = FORMATS[fmt || "text"](value); } finally { marking = was; }
    if (!was || !src) return text;
    // A value worked out from other sources (a step only a report entry cites) is said as that derivation.
    if (src.derived !== undefined) return VD(src.derived, text, src.from);
    return MK.val + sourceRef(src) + MK.sep + (fmt || "text") + MK.sep + MK.sep + stripMarks(text) + MK.valEnd;
  }
  // A value the viewer works out from its sources (DERIVATIONS); `srcs` are every source it reads.
  function VD(how, text, srcs, time) {
    if (!marking || !srcs || !srcs.length || srcs.some(function (x) { return !x; })) return String(text);
    return MK.val + srcs.map(sourceRef).join(" ") + MK.sep + "d:" + how + MK.sep + (time || "") + MK.sep + stripMarks(text) + MK.valEnd;
  }
  // A value the model already holds as the text shown, with the source its model gives it (`src`): a plain source says
  // "this text is the member as recorded" (FORMATS.token), a derived one (`{derived, from}`) names how it is worked out.
  function VS(text, src, fmt) {
    if (!marking || !src || text === null || text === undefined) return text;
    if (src.derived !== undefined) return VD(src.derived, text, src.from);
    return MK.val + sourceRef(src) + MK.sep + (fmt || "token") + MK.sep + MK.sep + stripMarks(text) + MK.valEnd;
  }
  // Items joined by a punctuation separator the drawer writes: a list node, each item itself marked.
  function VL(items, sep) {
    if (!marking) return items.join(sep);
    return MK.list + sep + MK.sep + items.join(sep) + MK.listEnd;
  }
  // A word whose key ends in the value its source holds (a token), with placeholders.
  function VTW(key, values, src) {
    var template = word(key);
    return marking && src && template !== null ? markedWord(key, template, values || {}, src) : w(key, values);
  }
  // The kit's own fixed words (capsule_viewer.kit.components), which are not the pack's: a closed table the test holds them to.
  // "deal_file": the proof file a copy that names no deal is checked by.
  var KIT_WORDS = { reported_by: " reported by ", deal_file: "deal.bundle.json" };
  function VK(name) {
    return marking ? MK.val + "kit:" + name + MK.sep + "kit" + MK.sep + MK.sep + KIT_WORDS[name] + MK.valEnd : KIT_WORDS[name];
  }
  // A word the drawer chose by a state of the copy or of the page's checks (`when` names it): the test holds the choice
  // to what that state says (the adapter's rule for the key), so a claim about a check cannot stand without it.
  function WW(key, values, when) {
    if (!marking || !when) return w(key, values);
    var template = word(key);
    return template === null ? w(key, values) : markedWord(key, template, values || {}, null, when);
  }
  // The source of a member under a source that names an object: the same source one pointer deeper.
  function subSrc(src, suffix) {
    if (!src || src.derived !== undefined || src.path === undefined) return null;
    var out = {};
    Object.keys(src).forEach(function (k) { out[k] = src[k]; });
    out.path = src.path + suffix;
    return out;
  }
  // A state the viewer classifies from several inputs of the copy (a commitment's opening not supplied, a floor or an
  // address sealed): named after the step it concerns; the test holds the word to the kit's closed vocabulary only.
  function classifiedSrc(stepId) { return { derived: "classified", from: [stepId ? { checked: "disclosure", path: "/" + pointerKey(stepId) } : { checked: "viewer-state", path: "/committed" }] }; }
  // A step's disclosure as the page found it for that record (the bundle's headers and the payloads it disclosed).
  function disclosureSrc(cid) { return { checked: "disclosure", path: "/" + pointerKey(cid) }; }
  // The source of an item's text or time: a member of the report entry the item's source names; a derived source
  // (told, deadline) says how the whole line is worked out and stands for its text.
  function itemSrc(it, member) {
    if (member === "/at" && it && it.at_src) return it.at_src;
    if (!it || !it.src) return null;
    return it.src.derived !== undefined ? (member === "/text" ? it.src : null) : subSrc(it.src, member);
  }
  // The same source with its pointer rewritten.
  function subSrcReplace(src, re, to) {
    if (!src || src.derived !== undefined || src.path === undefined) return null;
    var out = {};
    Object.keys(src).forEach(function (k) { out[k] = src[k]; });
    out.path = src.path.replace(re, to);
    return out;
  }
  // The source of the k-th id in a report entry's list `key`, where `at` says where each was found (stringsAt).
  function entryIds(src, key, at) {
    return function (k) { return src && key && at ? subSrc(src, "/" + key + at[k]) : null; };
  }
  // The page's own result for a verification (model.verification): the member at `path`.
  function verSrc(path) { return { checked: "verification", path: path }; }
  // Items joined by a pack word the drawer uses as separator (provenance.then): a list node whose separators are packs.
  function VLW(items, sepWord) {
    if (!marking) return items.join(sepWord);
    return MK.list + "\u0000w" + MK.sep + items.join(sepWord) + MK.listEnd;
  }
  // A token word: the pack's word for prefix.value, marked with where the value was read; the value as recorded when
  // the pack has none.
  function VT(prefix, value, src) {
    var text = word(prefix + "." + value);
    if (!marking || !src) return text !== null ? text : String(value);
    return text === null ? V(value, src, "text") : markedWord(prefix + "." + value, text, {}, src);
  }
  // A time as the page says it: `at` in the reader's zone (a data-time span) or as stored.
  function VTime(at, src) {
    var shown = plainTime(at);
    if (!marking || at === "") return shown;
    // With no source the node says so (an empty one), and keeps the time element the draw always had.
    return MK.val + (src ? sourceRef(src) : "") + MK.sep + "second" + MK.sep + (shown !== at ? at : "") + MK.sep + stripMarks(shown) + MK.valEnd;
  }
  function parseMarks(doc, str) {
    var pos = 0;
    function readTo(ch) {
      var at = str.indexOf(ch, pos);
      var out = at < 0 ? str.slice(pos) : str.slice(pos, at);
      pos = at < 0 ? str.length : at + ch.length;
      return out;
    }
    function seq(end) {
      var out = [], text = "";
      function flush() { if (text !== "") { out.push(doc.createTextNode(text)); text = ""; } }
      while (pos < str.length) {
        var role = roleAt(str, pos);
        if (role !== null && MK[role] === end) break;
        if (role === "word") {
          pos += MK.word.length;
          var whenAt = readTo(MK.sep).split(MK.when);
          var head = whenAt[0].split(MK.ptr);
          var kids = seq(MK.wordEnd);
          pos += MK.wordEnd.length;
          flush();
          var pack = doc.createElement("span");
          pack.setAttribute("data-src", "pack");
          pack.setAttribute("data-key", head[0]);
          if (head.length > 1) pack.setAttribute("data-ptr", head.slice(1).join(MK.ptr));
          if (whenAt.length > 1) pack.setAttribute("data-when", whenAt.slice(1).join(MK.when));
          kids.forEach(function (k) { pack.appendChild(k); });
          out.push(pack);
        } else if (role === "ph") {
          pos += MK.ph.length;
          var name = readTo(MK.sep);
          var inner = seq(MK.phEnd);
          pos += MK.phEnd.length;
          flush();
          var node;
          if (inner.length === 1 && inner[0].nodeType === 1 && inner[0].hasAttribute("data-src") && !inner[0].hasAttribute("data-ph")) node = inner[0];
          else {
            node = doc.createElement("span");
            inner.forEach(function (k) { node.appendChild(k); });
          }
          node.setAttribute("data-ph", name);
          out.push(node);
        } else if (role === "val") {
          pos += MK.val.length;
          var ref = readTo(MK.sep), how = readTo(MK.sep), time = readTo(MK.sep), shown = readTo(MK.valEnd);
          flush();
          var v = doc.createElement("span");
          v.setAttribute("data-src", "field");
          v.setAttribute("data-ptr", ref);
          if (how.indexOf("d:") === 0) v.setAttribute("data-derive", how.slice(2));
          else v.setAttribute("data-fmt", how);
          if (time !== "") v.setAttribute("data-time", time);
          v.appendChild(doc.createTextNode(shown));
          out.push(v);
        } else if (role === "list") {
          pos += MK.list.length;
          var sep = readTo(MK.sep);
          var items = seq(MK.listEnd);
          pos += MK.listEnd.length;
          flush();
          var list = doc.createElement("span");
          list.setAttribute("data-src", "list");
          if (sep === "\u0000w") list.setAttribute("data-sepw", "");
          else list.setAttribute("data-sep", sep);
          items.forEach(function (k) { list.appendChild(k); });
          out.push(list);
        } else if (role !== null) {
          pos += MK[role].length;
        } else { text += str.charAt(pos); pos++; }
      }
      flush();
      return out;
    }
    var nodes = seq(null);
    var frag = doc.createDocumentFragment();
    nodes.forEach(function (n) { frag.appendChild(n); });
    return frag;
  }
  // The text a marked string says, with its marks left out (for an attribute).
  function plainMarked(doc, str) { return parseMarks(doc, str).textContent; }
  function expandMarks(doc, node) {
    if (node.nodeType === 1) {
      Array.prototype.slice.call(node.attributes).forEach(function (a) {
        if (MARK_CHARS.test(a.value)) node.setAttribute(a.name, plainMarked(doc, a.value));
      });
    }
    Array.prototype.slice.call(node.childNodes).forEach(function (c) {
      if (c.nodeType === 3) {
        if (MARK_CHARS.test(c.nodeValue)) node.replaceChild(parseMarks(doc, c.nodeValue), c);
      } else if (c.nodeType === 1) expandMarks(doc, c);
    });
  }
  // Every text of a built node, as a value worked out from `srcs`.
  function markTexts(node, how, srcs) {
    Array.prototype.slice.call(node.childNodes).forEach(function (c) {
      if (c.nodeType === 3) { if (c.nodeValue.trim() !== "") c.nodeValue = VD(how, c.nodeValue, srcs); }
      else if (c.nodeType === 1) markTexts(c, how, srcs);
    });
  }
  // Draw one v0 or provider page with its sources marked.
  function drawMarked(doc, draw) {
    marking = true;
    try {
      var levels = draw();
      levels.forEach(function (n) { expandMarks(doc, n); });
      return levels;
    } finally {
      marking = false;
    }
  }

  // ---- drawing: one copy (module.py, seller.py) ------------------------------

  // What carries the receipt being drawn, set by render for the length of
  // one synchronous draw: "report" (a report carries it), "page" (a page
  // saved for anyone to check, capsules-plugin#378), or null when it stands
  // alone as the owner's copy.
  var drawCarrier = null;
  // The side whose records the copy being drawn holds, "seller" or "buyer"; null where the copy does not say.
  var drawSide = null;
  // A receipt read by someone other than its owner: a shared copy, with no
  // second person and no prompts for the owner's agent (Sherlock2, #386;
  // "page" differs from "report" only in two lines, capsule-viewer#395).
  function sharedCarrier(carrier) { return carrier === "report" || carrier === "page"; }
  // The id of the page core's check list, when the core draws one beside this receipt (capsule-viewer#489): set by
  // render for one draw, from the core's L2 region before the module's. The core then says each check, who ran it,
  // and capsulectl's witness line once; this receipt points at them and does not repeat them. A receipt drawn on
  // its own (renderReceipt) has none and keeps its own lists.
  var drawCore = null;
  // Whether this draw is of a copy its builder made to send (host.trust.copy "shared", #618): every time is said in
  // UTC, whatever the page's audience, so its reader sees the times its sender saw (evidencebook#1156).
  var drawShared = false;
  // The caller said this is a guest run, which takes no dispute (host.guestRun): the deal receipt offers and announces none (#1110).
  var drawGuestRun = false;

  // ---- the witness's name, once per page (#607) ----------------------------------------------------------------
  //
  // Every place that says the witness's name marks it (`data-witness-mention`, with `data-witness-name`, the name the
  // verifier reported, and `data-witness-own`, whether the reader's directory marks that witness as ours). This is the
  // one place that decides how each is said, over the whole page once it is assembled (the page core's line and the
  // receipt's rows draw apart, so neither can know which comes first): the first mention of a witness in reading order
  // keeps the reported name, with the witness's domain when it is ours; each later one is "the witness" ("The witness"
  // where it opens a line or sentence). The page never shows a domain the report did not support (the key, through the
  // directory's own-witness mark, decides "ours", never the name), and a page naming two different witnesses shortens
  // neither, since "the witness" would then not say which. A mention already decided is left as it is, so running this
  // again over the same page changes nothing.
  function nameWitnesses(rootEl) {
    var mentions = Array.prototype.slice.call(rootEl.querySelectorAll("[data-witness-mention]"));
    var names = new Map();
    // A witness is first said by its first mention a reader sees without opening anything; one in a closed layer
    // (a closed details, a hidden node) comes first only when the page has no other.
    mentions.forEach(function (m) {
      var n = m.getAttribute("data-witness-name");
      if (!names.has(n)) names.set(n, { first: m, said: false });
      else if (hiddenMention(names.get(n).first) && !hiddenMention(m)) names.get(n).first = m;
    });
    var doc = rootEl.ownerDocument || rootEl;
    mentions.forEach(function (m) {
      var seen = names.get(m.getAttribute("data-witness-name"));
      var ours = m.getAttribute("data-witness-own") === "true";
      var first = seen.first === m;
      if (m.hasAttribute("data-witness-done")) return;
      var keep = first || names.size > 1;
      m.setAttribute("data-witness-done", keep ? "full" : "short");
      if (keep) {
        var domain = m.getAttribute("data-witness-domain");
        if (ours && domain) m.appendChild(doc.createTextNode(WORDS["receipt_page.witness.domain"].replace("{domain}", domain)));
        return;
      }
      m.replaceChildren(doc.createTextNode(WORDS[opensText(m, doc) ? "receipt_page.witness.short_start" : "receipt_page.witness.short"]));
    });
  }
  // Whether a mention sits in a layer the reader has not opened.
  function hiddenMention(node) {
    var inSummary = false;
    for (var e = node.parentNode; e && e.nodeType === 1; e = e.parentNode) {
      if (e.nodeName === "SUMMARY") inSummary = true;
      // A closed details shows its summary: a mention there is one a reader sees without opening anything.
      else if (e.hasAttribute("hidden") || (e.nodeName === "DETAILS" && !e.hasAttribute("open") && !inSummary)) return true;
      if (e.nodeName === "DETAILS") inSummary = false;
    }
    return false;
  }
  // Whether nothing but white space, or the end of a sentence, comes before the node in its line (the closest list
  // item, paragraph or cell, or a stamp's text), so the short name is capitalised there.
  function opensText(node, doc) {
    var block = node.parentNode;
    // A stamp's text is a line of its own beside the stamp's name.
    while (block && block.nodeType === 1 && !/^(LI|P|TD|TH|DD|DT|DIV|H[1-6])$/.test(block.nodeName) && !/(^| )cv-rcpt-stamp__text( |$)/.test(block.getAttribute("class") || "")) block = block.parentNode;
    if (!block || block.nodeType !== 1) return true;
    var walker = doc.createTreeWalker(block, 4 /* SHOW_TEXT */);
    var before = "";
    for (var t = walker.nextNode(); t !== null; t = walker.nextNode()) {
      if (node.contains(t)) break;
      if (node.compareDocumentPosition(t) & 4) break; // after the node
      before += t.nodeValue;
    }
    before = before.replace(/\s+$/, "");
    return before === "" || /[.!?]$/.test(before);
  }

  function Drawer(doc, depth, seller) {
    this.d = new Drawing(doc);
    this.kit = new Kit(this.d);
    this.depth = depth;
    this.seller = !!seller;
    this.carrier = drawCarrier;
    this.core = drawCore;
    // Anything made to send says UTC (D1, #3689): a copy built to be sent, and a page drawn inside a report or a page for anyone.
    this.utcTimes = drawShared || sharedCarrier(drawCarrier);
    this.saysWho = false;
  }
  var P = Drawer.prototype;

  P.p = function (text, attrs) { return this.d.el("p", attrs, [text]); };
  P.note = function (text, attrs) { return this.d.el("p", Object.assign({ class: "cv-muted" }, attrs || {}), [text]); };
  // module.py's time_el, _timed, _short, _short_id, _fact_value and checked_note.
  // A time: a data-time span the page says in the reader's zone, or the value as stored. While the draw is marked
  // (`tagging`) and the time's source is given, the span is itself the value node (the time to the second, "second").
  P.timeEl = function (at, src) {
    if (marking) return VTime(at, src);
    var shown = plainTime(at);
    var marks = tagging !== null && src ? { "data-src": "field", "data-ptr": sourceRef(src), "data-fmt": "second" } : null;
    // D1 (#556, ruled u660): anything made to send says its times in UTC, the zone named, so no data-time span asks
    // the reader's browser to say them in another zone; only the holder's own private page says them in its zone.
    // The span keeps its data-time (the test reads the value from it) and says data-zone="utc", which localTimes leaves alone.
    if (shown !== at && this.utcTimes) return this.d.el("span", Object.assign({ "data-time": at, "data-zone": "utc" }, marks || {}), [shown]);
    if (shown !== at) return this.d.el("span", Object.assign({ "data-time": at }, marks || {}), [shown]);
    return marks !== null ? this.d.el("span", marks, [at]) : at;
  };
  P.timed = function (key, at, values, src) {
    // A marked draw gives the time as the {at} placeholder's node, and its other values as nodes.
    if (tagging !== null || marking) return w(key, Object.assign({}, values || {}, { at: this.timeEl(at, src) }));
    var clean = {};
    Object.keys(values || {}).forEach(function (k) { clean[k] = values[k].split(TIME_MARK).join(""); });
    var parts = w(key, Object.assign({ at: TIME_MARK }, clean)).split(TIME_MARK);
    if (parts.length < 2) return parts[0];
    return [parts[0], this.timeEl(at), parts.slice(1).join(TIME_MARK)];
  };
  function shortText(id) {
    if (id.length <= SHORT_HEAD + SHORT_TAIL + 1) return id;
    return wText("record.short", { head: id.slice(0, SHORT_HEAD), tail: id.slice(-SHORT_TAIL) });
  }
  P.short = function (id) { return shortText(id); };
  P.shortId = function (id, src) { return this.d.el("span", { class: "cv-mono", "data-capsule-id": id }, [src ? V(id, src, "short") : this.short(id)]); };
  P.factValue = function (f) {
    var d = this.d;
    var worded = f.kind === "token" ? word("value." + f.name + "." + f.value.toLowerCase()) : null;
    var shown = VS(f.value, f.src);
    if (worded === null) return d.el("dd", { class: "cv-mono", "data-fact": f.name }, [shown]);
    var key = "value." + f.name + "." + f.value.toLowerCase();
    var say = marking && f.src ? markedWord(key, worded, {}, f.src) : worded;
    if (worded.toLowerCase() === f.value.toLowerCase()) return d.el("dd", { "data-fact": f.name, "data-token": f.value }, [say]);
    return d.el("dd", { "data-fact": f.name, "data-token": f.value }, [say, " ", d.el("span", { class: "cv-mono cv-muted", "data-code": "true" }, [shown])]);
  };
  // `plain` (a mesh payment receipt) names each check by what it shows (Sherlock2, #1356).
  // The sentence names "this file's log" only where the file's own log is the older one, not only a copy it carries (#4137).
  var earlierWhy = function (result) { return result.earlier_copy_only ? "verify.earlier_form.why_copy" : "verify.earlier_form.why"; };
  var earlierFormSaid = function (result) { return result.earlier_form === true && seq(result.unchecked).indexOf("checkpoint") < 0; };
  P.checkedNote = function (result, plain) {
    var pill = result.earlier_form && result.outcome === "verified"
      ? this.d.el("span", { class: "cv-verification__outcome cv-pill cv-tone--neutral", "data-outcome": result.outcome, "data-checkpoint": "earlier-form" }, [w("verify.earlier_form.pill")])
      : this.kit.outcome(result.outcome, "cv-verification__outcome cv-pill", verSrc("/outcome"));
    var ran = [];
    result.checks.forEach(function (c, i) { if (c.name !== WITNESS_CHECK) ran.push({ c: c, i: i }); });
    var nameSrc = function (r) { return verSrc("/checks/" + r.i + "/name"); };
    var said = function (r) {
      // A check a mesh payment receipt did not run is "not checked here" (Sherlock2, #1356).
      if (plain && r.c.outcome === "not_checked") return w("verify.mesh.not_checked");
      return V(r.c.outcome, verSrc("/checks/" + r.i + "/outcome"), "outcome_lower");
    };
    var named = function (r) {
      var key = "verify.mesh." + String(r.c.name).replace(/ /g, "_"); // reports write "graph closure"
      // The plain name states what a check shows; a failed one keeps its neutral name, never a claim it holds.
      return plain && r.c.outcome !== "failed" && word(key) !== null ? w(key) : V(r.c.name, nameSrc(r), "text");
    };
    var line = function (r) {
      // "No record is missing from the period shown: not checked here" (Sherlock2, #1356).
      if (plain && r.c.outcome === "not_checked" && r.c.name === "graph closure") return w("verify.mesh.graph_closure.not_followed");
      if (plain && r.c.outcome === "not_checked" && word("verify.mesh." + String(r.c.name).replace(/ /g, "_")) !== null) return w("verify.mesh.line_not_checked", { name: named(r) });
      return WW("verify.check_one", { name: named(r), outcome: said(r) }, verSrc(""));
    };
    var same = function (r) { return r.c.outcome === ran[0].c.outcome; };
    var tested;
    if (ran.length && ran.every(same) && !plain) {
      // The witness check is left out of the list; where it was not run, the line says so.
      var skipped = result.witness_not_run === true;
      // Under an earlier form the line says "checked", never "verified" (#3722).
      tested = ran.length > 1 && skipped && earlierFormSaid(result)
        ? WW("verify.earlier_form.checks_witness_not_run", { checks: VL(ran.map(named), ", ") }, verSrc(""))
        : ran.length > 1
        ? WW(skipped ? "verify.checks_all_witness_not_run" : "verify.checks_all", { checks: VL(ran.map(named), ", "), outcome: said(ran[0]) }, verSrc(""))
        : WW("verify.check_one", { name: named(ran[0]), outcome: said(ran[0]) }, verSrc(""));
    } else {
      tested = VL(ran.map(line), ", ");
    }
    // The page's own verifier ran in this browser, so the line says so; an
    // outside verifier's report (capsulectl's), or a page whose check could
    // not run in full here, keeps "did not re-check" (Sherlock2,
    // capsule-viewer#391: never on a can't-check result).
    var who = V(result.verifier, verSrc("/verifier"), "text");
    // A mesh payment receipt says one line with the count here; the sentences go into the details (actionstate#3829).
    // With a failed check the sentences stay in the open.
    var d = this.d;
    var strip = plain ? [["verified", "verify.mesh.strip.passed"], ["not_checked", "verify.mesh.strip.not_checked"]].reduce(function (out, pair) {
      var these = ran.filter(function (r) { return r.c.outcome === pair[0]; });
      if (!these.length) return out;
      // "✓ 4 passed · 1 not checked here" (Sherlock2, #1356): no tick on a zero.
      var count = VD("checks_" + pair[0], String(these.length), [verSrc("/checks")]);
      return out.concat([w(pair[1], { n: count })]);
    }, []) : [];
    var sentences = null;
    // A failed outcome may come with no failed line (a signature reads not checked there), so it never folds.
    if (plain && ran.length && result.outcome !== "failed" && ran.every(function (r) { return r.c.outcome === "verified" || r.c.outcome === "not_checked"; })) {
      sentences = tested;
      tested = VL(strip, " · ");
    }
    var here = result.verifier === VERIFIER && result.here === true && tested;
    var state = verSrc("");
    var text = here ? WW("verify.tested_here", { verifier: who, checks: tested }, state)
      : tested ? WW("verify.tested", { verifier: who, checks: tested }, state) : WW("verify.reported", { verifier: who }, state);
    var listed = text;
    // What was not checked is said in place of the list of what passed (Sherlock2, #1398, #1390). A signature
    // withheld for another reason than an unsigned record keeps the list, which says the checks that ran.
    var unchecked = result.unchecked ? result.unchecked.join("_") : "";
    var cu = result.checkpoint_unbound;
    var cuCount = function (k) { return V(String(cu[k]), verSrc("/checkpoint_unbound/" + k), "text"); };
    var cuOne = (cu && cu.unbound === 1 ? "_one" : "") ;
    var cuKind = cu && cu.every ? "_every" : "";
    if (cu && unchecked === "checkpoint") text = WW("verify.unchecked.checkpoint_unbound" + cuKind + cuOne, { m: cuCount("unbound"), total: cuCount("total") }, state);
    else if (cu && unchecked === "checkpoint_signatures" && result.unsigned) text = WW("verify.unchecked.checkpoint_signatures_unbound" + cuKind + cuOne, { n: V(String(result.unsigned.records), verSrc("/unsigned/records"), "text"), all: V(String(result.unsigned.total), verSrc("/unsigned/total"), "text"), m: cuCount("unbound"), total: cuCount("total") }, state);
    else if (unchecked === "checkpoint") text = WW("verify.unchecked.checkpoint", {}, state);
    else if (unchecked && result.unsigned) {
      var count = function (k) { return V(String(result.unsigned[k]), verSrc("/unsigned/" + k), "text"); };
      // Unsigned records beside records sealed but not yet checkpointed, under a checked checkpoint: two checks were not run
      // (Sherlock2, ops u384, capsule-viewer#1428).
      var both = unchecked === "signatures" && result.unsigned.unbound > 0 && !result.checkpoint_open;
      text = both
        ? WW("verify.unchecked.signatures_unbound" + (result.unsigned.unbound === 1 ? "_one" : ""), { n: count("records"), total: count("total"), m: count("unbound") }, state)
        : WW("verify.unchecked." + unchecked, { n: count("records"), total: count("total") }, state);
    }
    var note = this.d.el("p", { "data-checked": "true" }, [pill, " ", text]);
    // In the open, inside the note so it moves with it: a phone never shows a title.
    // Never beside "did not check the checkpoint signature": a copy may carry both (two sides).
    if (earlierFormSaid(result)) {
      note.appendChild(this.d.doc.createTextNode(" "));
      note.appendChild(this.d.el("span", { "data-earlier-form-why": "true" }, [w(earlierWhy(result))]));
    }
    if (!plain || !ran.length) return note;
    // The verifier's own check names, for a reader who runs it (Sherlock2, #1356).
    var raw = VL(ran.map(function (r) { return WW("verify.check_one", { name: V(r.c.name, nameSrc(r), "text"), outcome: V(r.c.outcome, verSrc("/checks/" + r.i + "/outcome"), "outcome_lower") }, verSrc("")); }), ", ");
    // The count stands on its own line only where the note does not carry it.
    // The note still carries the count unless a sentence about what was not checked replaced it.
    var folds = sentences !== null && text === listed;
    if (folds) note.setAttribute("data-checked-count", "true");
    var apart = folds ? [] : [d.el("p", { "data-checked-strip": "true" }, strip.reduce(function (out, part) { return out.concat(out.length ? [" · ", part] : [part]); }, []))];
    var inside = [d.el("summary", {}, [V(result.verifier, verSrc("/verifier"), "text")])];
    if (folds) inside.push(d.el("p", { "data-check-sentences": "true" }, [sentences]));
    inside.push(d.el("p", {}, [raw]));
    return d.el("div", { "data-checked-names": "true" }, [note].concat(apart, [d.el("details", { "data-check-names": "true" }, inside)]));
  };
  P.enumText = function (prefix, value, src) {
    var text = word(prefix + "." + value);
    if (text !== null) return marking && src ? VT(prefix, value, src) : text;
    return this.d.el("span", { class: "cv-mono", "data-unworded": prefix + "." + value }, [VS(value, src)]);
  };
  // The owner's own copy says PRIVATE when it stands alone. As a shared copy
  // it says so instead, with no do-not-forward line: carried in a report (its
  // panel bears data-receipt-carrier="report", set by the page's runtime) it
  // was shared by the report owner's setting (Sherlock2, ops bc71ecae, #383);
  // saved as a page for anyone (data-receipt-carrier="page") it is the node's
  // own record (#395).
  P.privateBanner = function (mesh) {
    if (sharedCarrier(this.carrier)) {
      var shared = this.d.el("span", { class: "cv-badge" }, [w("banner.shared.label")]);
      return this.d.el("p", { "data-banner": "shared" }, [shared, " ", w(this.carrier === "page" ? "banner.page.text" : mesh ? "banner.shared.text.payment" : "banner.shared.text")]);
    }
    var label = this.d.el("span", { class: "cv-badge" }, [w("banner.private.label")]);
    return this.d.el("p", { class: "cv-tone--caution", "data-banner": "private" }, [label, " ", w(mesh ? "banner.private.text.payment" : "banner.private.text")]);
  };
  // module.py's sides, half and missing_half (sides.py has the cases).
  P.sides = function (kase, halves, keep, line) {
    var d = this.d;
    var parts = halves.slice();
    if (line !== false) {
      var key = (kase === "one_sided" || kase === "limit") && (!keep || sharedCarrier(this.carrier)) ? "sides.case." + kase + ".shared" : "sides.case." + kase;
      parts.unshift(d.el("p", { class: "cv-sides__case cv-tone--" + CASE_TONE[kase], "data-case": kase }, [w(key)]));
    }
    return d.el("div", { class: "cv-sides", "data-receipt-case": kase }, parts);
  };
  // module.py's actions: after L1's drilldown, on the holder's own page only.
  // They are prompts for the owner's own agent, so a shared copy (in a report
  // or a page for anyone), read by someone other than the owner, has none
  // (Sherlock2, #386, #395).
  P.actions = function (kase) {
    if (sharedCarrier(this.carrier)) return null;
    var d = this.d;
    var items = [d.el("li", { class: "cv-actions__heading" }, [w("actions.heading")])].concat(ACTIONS[kase].map(function (k) {
      return d.el("li", { "data-action": k.replace(/^actions\./, "") }, [w(k)]);
    }));
    return d.el("ul", { class: "cv-actions", "data-actions": "true" }, items);
  };
  P.half = function (kind, label, body, attrs) {
    return this.d.el("div", Object.assign({ class: "cv-half cv-half--" + kind, "data-half": kind }, attrs || {}), [this.d.el("p", { class: "cv-half__label" }, [label])].concat(body));
  };
  P.missingHalf = function (missing, keep) {
    var text;
    var at = missing !== null && missing.marks ? missing.marks : {};
    var date = function (iso, src) { return VD("plain_date", plainDate(iso), src ? [src] : null); };
    if (missing === null) text = w("sides.missing.none");
    else if (missing.kind === "refusal") text = VTW("sides.missing.refusal." + missing.reason, { date: date(missing.window[0], at.start) }, at.reason);
    else text = WW("sides.missing.absence", { start: date(missing.window[0], at.start), end: date(missing.window[1], at.end) }, at.outcome);
    var label = keep || missing === null || missing.role === null ? w("sides.missing.heading") : VS(missing.role, at.role);
    var attrs = missing !== null ? { "data-outcome": missing.kind, "data-party": missing.member } : { "data-outcome": "none" };
    return this.half("missing", label, [this.d.el("p", {}, [text])], attrs);
  };
  // Their side, where the holder's node says it confirmed their record (#755's words): in place of "No record".
  P.confirmedHalf = function (confirmed, own) {
    var id = this.d.el("span", { class: "cv-mono" }, [VS(confirmed.their_record_id, confirmed.source)]);
    return this.half("missing", w("sides.missing.heading"), [
      this.d.el("p", {}, [w(own ? "sides.confirmed" : "sides.confirmed.other")]),
      this.d.el("p", { class: "cv-muted", "data-their-record": "" }, [w("sides.confirmed.record"), " ", id]),
    ], { "data-outcome": "confirmed" });
  };
  P.part = function (part, prefix, stepId) {
    if (typeof part === "object" && part !== null) return prefix ? this.enumText(prefix, part.value, part.src) : VS(part.value, part.src);
    return this.kit.disclosureBadge(part, stepId ? disclosureSrc(stepId) : { derived: "classified", from: [{ checked: "viewer-state", path: "/headline" }] });
  };
  // A bare 64-lowercase-hex item is a digest, not a name (the plugin's Deal::baseline() writes a local-gguf model's weights
  // hash there): the Mesh receipt pack says "Local model, weights sha256 4ff195f7\u2026", the generic pack "Unnamed item, digest
  // 4ff195f7\u2026", the whole digest in the node's title and in the step facts under Technical details. Never a name the record
  // does not carry. A "sha256:"-prefixed item hashes a refused name, not weights, and is no bare digest; a named item is unchanged.
  var BARE_DIGEST = /^[0-9a-f]{64}$/;
  P.itemDigestLabel = function (value, src, mesh) {
    if (typeof value !== "string" || !BARE_DIGEST.test(value)) return null;
    var key = mesh ? "item.digest.local_model" : "item.digest.unnamed";
    var digest = this.val(value, src, "head", { class: "cv-mono", title: value });
    // The deal drawer tags every word with its source and takes the digest node as a value; the unilateral drawer's words are
    // plain text, so the node is put in its place by hand.
    if (tagging !== null) return w(key, { digest: digest });
    var parts = word(key).split("{digest}");
    return this.d.el("span", { "data-item-digest": "" }, [parts[0], digest, parts[1]]);
  };
  // The billed token count, always labelled as the provider's own statement; "-" only where the bundle points to none.
  P.billedCard = function (billed) {
    if (billed === undefined) return { label: w("l0.billed"), value: w("l0.billed.none") };
    if (billed.state !== "stated") return { label: w("l0.billed"), value: w("verify.mesh.not_checked") };
    var said = {};
    Object.keys(billed.sources).forEach(function (k) { said[k.replace("_tokens", "")] = VS(String(billed[k]), billed.sources[k]); });
    var key = billed.cached_tokens === undefined ? "l0.billed.count" : "l0.billed.count.cached";
    return { label: w("l0.billed"), value: this.d.el("span", { "data-billed": "" }, [w(key, said)]), note: w("l0.billed.source") };
  };
  // The amount the payer's final accounting states, always labelled as the payer's own record.
  P.accountedCard = function (accounted, own) {
    if (accounted === undefined) return { label: w("l0.accounted"), value: w("l0.accounted.none") };
    if (accounted.state !== "stated") return { label: w("l0.accounted"), value: w("verify.mesh.not_checked") };
    return { label: w("l0.accounted"), value: this.d.el("span", { "data-accounted": "" }, [VS(accounted.text, accounted.source)]), note: this.accountedSource(own) };
  };
  P.accountedSource = function (own) { return w(own ? "l0.accounted.source" : "l0.accounted.source.other"); };
  // The node the payer's accounting says charged (#3667), beside the amount.
  P.payeeCard = function (payee, own) {
    return { label: w("l0.charged_by"), value: this.d.el("span", { class: "cv-mono", "data-charged-by": "" }, [VS(payee.id, payee.source)]), note: w(own ? "l0.charged_by.source" : "l0.charged_by.source.other") };
  };
  P.headline = function (model) {
    var h = model.headline;
    var state = h.state ? this.enumText("state", h.state, h.sources && h.sources.state) : w("l0.state.missing");
    // "Payment for a service" reads as one phrase, not "Payment: Service" (#1383).
    var paymentFor = model.mesh_payment && h.deal_type && h.deal_type.value === "service";
    var typePart = this.part(h.deal_type, paymentFor ? "deal_type_payment" : "deal_type", h.part_steps && h.part_steps.deal_type);
    var dealType = this.d.el("p", { "data-deal-type": "true" }, paymentFor ? [typePart] : [w(model.mesh_payment ? "l0.deal_type.payment" : "l0.deal_type"), ": ", typePart]);
    // No Amount card when no signed field carries an amount: a deal that
    // records its payment only in prose (a Mesh node's outcome and close) must
    // not show "not present" beside a paid deal, and prose is never parsed
    // into a figure (Sherlock2, capsule-viewer#391).
    var itemLabel = typeof h.item === "object" && h.item !== null ? this.itemDigestLabel(h.item.value, h.item.src, !!model.mesh_payment) : null;
    var cards = [{ label: w("l0.item"), value: itemLabel !== null ? itemLabel : this.part(h.item, null, h.part_steps && h.part_steps.item) }];
    if (h.amount !== "not_present") cards.push({ label: w("l0.amount"), value: this.part(h.amount, null, h.part_steps && h.part_steps.amount) });
    // A mesh payment's close carries no amount (#2909): the card says the invoiced amount the deal was agreed at, a
    // signed term, never a figure read from prose.
    var agreed = model.mesh_payment ? model.steps.find(function (s) { return s.section === "authorized"; }) : undefined;
    var price = agreed === undefined ? "not_present" : partOf(agreed, "price");
    if (h.amount === "not_present" && typeof price === "object" && price !== null) cards.push({ label: w("l0.amount.first_invoice"), value: this.part(price, null, agreed.capsule_id) });
    if (model.mesh_payment) cards.push(this.billedCard(model.billed));
    var own = this.ownPage(model) && !drawShared;
    if (model.accounted !== undefined || model.mesh_payment) cards.push(this.accountedCard(model.accounted, own));
    if (model.mesh_payment && model.accounted !== undefined && model.accounted.payee !== undefined) cards.push(this.payeeCard(model.accounted.payee, own));
    // The close record's own time folds into the state (#2909, Sherlock): "Closed Dec 17, 2026, 18:34 UTC". No date row.
    var closed = model.closed_at;
    cards.push({ label: w("l0.state"), value: closed === undefined || h.state !== "closed" ? state : this.d.el("span", {}, [state, " ", this.timeEl(closed, model.sources && model.sources.closed_at)]) });
    return [dealType, this.kit.metricGrid(cards)].concat(this.amountCheckNotes(model), this.restNotes(model, price));
  };
  // The node's own failed amount check (actionstate#3959), under the amounts it is about.
  P.amountCheckNotes = function (model) {
    var check = model.amount_check;
    if (check === undefined) return [];
    var said = check.state === "failed"
      ? w("l0.amount_check.failed", { failed: VS(check.failed, check.sources.failed), settlements: VS(check.settlements, check.sources.settlements) })
      : w("l0.amount_check.unreadable");
    return [this.p(said, { class: "cv-tone--caution", "data-amount-check": check.state })];
  };
  // Where the charge differs from the first invoice: the two signed figures, and what the receipt does not say (#3783,
  // #3667). The figure on the deal is the one invoice known when it was sealed, so a later invoice can put the charge
  // above it. No figure is read from a sealed sentence.
  P.restNotes = function (model, price) {
    var accounted = model.accounted;
    if (!model.mesh_payment || accounted === undefined || accounted.state !== "stated" || typeof price !== "object" || price === null || price.msat === undefined) return [];
    if (BigInt(accounted.amount_msat) === BigInt(price.msat)) return [];
    var figures = { billed: VS(accounted.text, accounted.source), first: VS(price.value, price.src) };
    if (BigInt(accounted.amount_msat) > BigInt(price.msat)) return [this.p(w("l0.over", figures), { "data-over": "" })];
    var notes = [this.p(w("l0.rest", figures), { "data-rest": "" })];
    if (model.not_refundable !== undefined) notes.push(this.p(w("l0.rest.not_refundable"), { "data-not-refundable": "" }));
    return notes;
  };
  // The line that says a copy is shared and what it leaves out: on the first screen of an x-deal-v1 receipt (#551,
  // #556 V1), so copyNotes leaves it out there; the other modules keep it in their notes.
  // The report's line for a second agreement of the other side (evidencebook#2240): a fact, the counted agreement's
  // record id where one counts, and each other agreement's. It adds to the "log forks" line, never replaces it.
  P.conflictNotes = function (conflict, sources) {
    var self = this;
    var notes = [this.note(w(conflict.agreement === null ? "deal.rests.conflict.none" : "deal.rests.conflict." + conflict.basis), { "data-conflict": conflict.basis })];
    if (conflict.agreement !== null) notes.push(this.note(w("deal.rests.conflict.counted", { id: this.val(conflict.agreement, sources.conflict_agreement) }), { "data-conflict-id": "counted" }));
    conflict.others.forEach(function (id, i) {
      notes.push(self.note(w("deal.rests.conflict.other", { id: self.val(id, sources.conflict_others[i]) }), { "data-conflict-id": "other" }));
    });
    return notes;
  };
  P.copyNotes = function (model, skipShared) {
    var parts = [];
    var aud = model.report.audience;
    if (!skipShared && SHARED_AUDIENCES.indexOf(aud) >= 0) parts.push(this.p(this.sharedLine(model, aud), { "data-shared": aud }));
    if (model.referee) parts.push(this.p(w("referee.named", { referee: model.referee }), { "data-rung": "referee" }));
    if (model.report.scope) parts.push(this.p(tagging !== null ? this.val(model.report.scope, inRecord(model.report.capsule_id, "/agent_input/report/scope")) : VS(model.report.scope, model.report.sources && model.report.sources.scope), { "data-sealed-text": "scope" }));
    if (model.counterparty_named) parts = parts.concat(this.counterpartyNamed(model.counterparty_named));
    // Beside the page core, its witness line and check list say it (#489).
    if (!this.core) parts.push(this.p(this.witness(model), { "data-rung": "witness" }));
    // Only a half capsulectl reported as verified is said; any other status,
    // or none, draws no line (a failed half fails the x-deal-v1 entry, which
    // refuses the copy before it is drawn).
    if (model.counterparty_half_page === "fail") parts.push(this.p(w("counterparty_half.failed.here"), { class: "cv-tone--caution", "data-rung": "counterparty-half" }));
    else if (model.counterparty_half_page === "checkpoint_not_checked") parts.push(this.p(w("deal.row.counterparty_half.checkpoint_not_checked"), { "data-rung": "counterparty-half" }));
    else if (model.counterparty_half === "verified") parts.push(this.p(w(model.counterparty_half_page === "pass" ? "counterparty_half.verified.here" : "counterparty_half.verified"), { "data-rung": "counterparty-half" }));
    if (model.countersign_reported) parts = parts.concat(this.countersignReported(model.countersign_reported));
    else parts.push(this.p(this.countersign(model), { "data-rung": "countersign" }));
    if (model.after_yes) parts.push(this.p(this.afterYes(model, model.after_yes), { "data-rung": "after-yes", "data-after-yes": model.after_yes.state }));
    if (model.settlement) parts.push(this.p(this.settlement(model.settlement), { "data-rung": "settlement", "data-settlement": model.settlement.state }));
    if (testMoney(model)) parts.push(this.p(w("money.test"), { class: "cv-tone--caution", "data-test-money": "true" }));
    return parts;
  };
  // The line that says a copy is shared. A report whose `withheld` list is empty (an x-deal-v1 copy's `report` member
  // is `{}`, #443) says the file lists nothing as left out, rather than ending "Left out of this copy: ." on no list.
  P.sharedLine = function (model, audience) {
    // An x-deal-v1 shared copy leaves names, payees and contact out by construction (PROFILE), whatever its report
    // lists as withheld, so it never says nothing is left out (#3457).
    var sided = model.role === "seller" || model.role === "buyer";
    if (model.report.withheld.length === 0) return w(!sided ? "shared." + audience + ".none" : audience === "adjudicator" ? "shared.adjudicator.file." + model.role : "shared.file." + model.role);
    return w("shared." + audience, { kinds: this.withheldKinds(model) });
  };
  // The kinds of record a shared copy withholds, as its sealed report lists them; in a marked draw, each read from
  // the report's `withheld` list.
  P.withheldKinds = function (model) {
    var rep = model.report;
    if (tagging === null) {
      return marking
        ? VL(rep.withheld.map(function (k, i) { return VS(k, inRecord(rep.capsule_id, "/agent_input/report/withheld/" + i)); }), ", ")
        : rep.withheld.join(", ");
    }
    var self = this;
    return this.joined(rep.withheld.map(function (k, i) { return self.val(k, inRecord(rep.capsule_id, "/agent_input/report/withheld/" + i)); }), "comma");
  };
  // The holder's own copy drawn for the holder: neither a shared copy nor a
  // page or report shown to others. Its lines may say "your".
  // A countersignature over only some of the records (#481) is this page's own check, not anybody's report: it has its own
  // mark and words, so no line saying who a ◐ comes from speaks of it (#4040).
  function checkedInPart(c, state) { return c.key === "countersigned" && c.by === "page" && state === "reported"; }
  function markKey(c, state) { return checkedInPart(c, state) ? "deal.mark.part" : "deal.mark." + state; }
  // The word a check's state is said by. A passed row on the holder's own page says who ran the check, never a bare "passed" (#1623,
  // Sherlock): this page's own check, or only the holder's own verifier on their own book. Reported, not-checked and failed rows keep
  // their words, and so does every copy made for someone else and the provider's page: saysWho is set only where the deal receipt draws the holder's own page.
  P.stateKey = function (c, state) {
    if (checkedInPart(c, state)) return "deal.badge.state.partial";
    if (state !== "passed" || this.saysWho !== true) return "deal.trust.state." + state;
    // Only the verifier ran it: a row the holder's own verifier passed on their own book (ownRan), or the witness stamp the holder's own capsulectl checked (#790 item 4).
    var verifierOnly = c.ownRan === true || (c.key === "witnesses" && c.by === "capsulectl" && !c.pageRan && !c.ranPage);
    return "deal.trust.state.passed." + (verifierOnly ? "verifier" : "page");
  };
  // What a stamp says under its name (#4008): the name claims nothing, and this line says who checked and what they found.
  // say(), except where the holder's role is not known: then neither side is named (".unknown", else the plain sentence).
  P.forReader = function (model, key, values) {
    if (this.ownPage(model) || model.role !== null) return this.say(model, key, values);
    return w(own(WORDS, key + ".unknown") ? key + ".unknown" : key, values);
  };
  P.stampStateKey = function (c, state) {
    var both = c.key === "counterparty_half";
    var key = "deal.badge.state.";
    // The page checked a countersignature that covers only some of the records (#481): its own finding, not a report.
    if (c.key === "countersigned" && state === "reported") return key + "partial";
    if (state === "passed") {
      // Passed means this page checked it, unless only the holder's own verifier did (stateKey's rule).
      var verifierOnly = c.ownRan === true || (c.key === "witnesses" && c.by === "capsulectl" && !c.pageRan && !c.ranPage);
      key += verifierOnly ? "passed.verifier" : "passed.page";
    } else if (state === "failed") {
      var here = both ? c.failedHere === true : c.by === "page" || c.pageRan === true || c.ranPage === true;
      key += here ? "failed.page" : "failed.verifier";
      // The two halves can fail with both signatures good (their keys, offer or terms differ): only a failed signature is
      // said to be one.
      if (both && c.failedLine !== "signature") return key + (c.failedLine === "match" ? ".match" : ".check");
    } else key += state;
    // Said through say(): a copy drawn for anyone but the holder names whose verifier it was (".report").
    return both && own(WORDS, key + ".both") ? key + ".both" : key;
  };
  P.ownPage = function (model) { return model.report.audience === "keep" && !sharedCarrier(this.carrier); };
  P.witness = function (model) {
    // capsulectl's report of the holder's own book (x-deal-v1 keep page,
    // amended u203): said in its voice, only as reported.
    // Only on the holder's own copy drawn for the holder: a shared copy, or a
    // page shown to others, never shows the holder's witness time.
    var book = this.ownPage(model) ? model.book_witnessed : null;
    if (book) {
      // One line: the reader's local time, with UTC beside it (a short zone
      // name such as CST is ambiguous), and the file's own fact (#424).
      // Its directory entry, where the page read it, says whether it is listed as independent of the parties (#508).
      // Only the x-deal-v1 drawer (marked) names the witness through a mention; the frozen x-deal-v0 pages keep the
      // reported name as a plain value, as their Python twin does.
      var named = tagging !== null && model.sources && model.sources.book_witness && book.witness !== null ? this.witnessMention(book, at(model.sources.book_witness, "/witness")) : book.witness;
      // A time-stamp the witness gave for the host's log says so, with the report's own fork and bounds words (#1462).
      if (book.status === "verified" && book.reported === true && book.via !== null) {
        var src = model.sources.book_witness, told = [this.timed((book.independent === false ? "rung.book_witnessed_not_listed.deal_v1.host" : "rung.book_witnessed.deal_v1.host") + (viaIsHostLog(book.via) ? "_only" : ""), book.at, viaIsHostLog(book.via) ? { witness: named, utc: utcClock(book.at) } : { witness: named, utc: utcClock(book.at), via: this.val(book.via, at(src, "/via"), "text") })];
        if (book.forkDetection !== null) told.push(w("rung.book_witness.fork", { fork: this.val(book.forkDetection, at(src, "/fork_detection"), "text") }));
        if (book.atBounds !== null) told.push(w("rung.book_witness.bounds", { bounds: this.val(book.atBounds, at(src, "/at_bounds"), "text") }));
        return this.d.el("span", {}, told.reduce(function (out, t, i) { return i === 0 ? [t] : out.concat([" ", t]); }, []));
      }
      if (book.status === "verified") return this.timed(book.independent === false ? "rung.book_witnessed_not_listed" : "rung.book_witnessed", book.at, { witness: named, utc: utcClock(book.at) });
      // An x-deal-v1 report's withheld answer says the check was made, with the report's reason (#1463).
      if (book.status === "withheld" && book.reported === true) return w("rung.book_witness_withheld.deal_v1" + (book.reason !== null ? ".reason" : ""), book.reason !== null ? { reason: this.val(book.reason, at(model.sources.book_witness, "/reason"), "text") } : {});
      var bookKey = book.status === "failed" ? "rung.book_witness_failed" : "rung.book_witness_withheld";
      return book.witness !== null ? w(bookKey + (book.independent === false ? "_named_not_listed" : "_named"), { witness: named }) : w(bookKey);
    }
    var state = { checked: "assurance", path: "/witnesses" };
    if (model.witnessed === "pass") return WW("rung.witness_verified", {}, state);
    if (model.witnessed === "fail") return WW("rung.witness_failed", {}, state);
    // The x-deal-v1 page (its model alone has sealed_steps) says the witness check by the core's noun (#494); the v0
    // pages keep the frozen Python pack's words.
    if (model.witnessed === "withheld") return WW(Array.isArray(model.sealed_steps) ? (model.audience === "audit" ? "deal.rung.unwitnessed.audit" : "deal.rung.unwitnessed") : "rung.unwitnessed", {}, state);
    return WW("rung.unreported", {}, state);
  };
  // Who the deal was with and their words accepting (counterpartyOf): only
  // what recomputed here is shown; anything else is said to be not shown.
  P.counterpartyNamed = function (named) {
    var self = this;
    var out = [];
    if (named.who !== null) out.push(this.p(w("counterparty.with", { who: named.who }), { "data-rung": "counterparty", "data-counterparty": "checked" }));
    if (named.unchecked) out.push(this.p(w("counterparty.unchecked"), { class: "cv-tone--caution", "data-rung": "counterparty", "data-counterparty": "unchecked" }));
    named.accepted.forEach(function (a) {
      if (a.text !== null) out.push(self.p(w("accepted.words", { text: a.text }), { "data-rung": "accepted", "data-accepted": a.step }));
      else out.push(self.p(w("accepted.unchecked"), { class: "cv-tone--caution", "data-rung": "accepted", "data-accepted": "unchecked" }));
    });
    return out;
  };
  // Whether each act came after the holder's yes (afterYesModel), then how
  // each was approved, as recorded. The holder's own copy, drawn for them,
  // says "your"; any other copy, or a page for others, names the holder.
  P.afterYes = function (model, yes) {
    var side = model.report.audience === "keep" && !sharedCarrier(this.carrier) ? "own" : "shared";
    var who = w("after_yes.who." + side), their = w("after_yes.their." + side), giver = w("after_yes.giver." + side);
    var act = function () {
      var step = stepIn(model, yes.act.step);
      if (step !== null && step.line) return "“" + step.line + "”";
      return yes.act.action !== null ? w("after_yes.act.named", { action: yes.act.action }) : w("after_yes.act.unnamed");
    };
    var text;
    if (yes.state === "failed") text = w("after_yes.failed." + yes.why, { who: who, act: act() });
    else if (yes.state === "missing") text = w("after_yes.missing", { who: who, act: act() });
    else text = w("after_yes." + yes.state, { who: who });
    var said = yes.approvers.map(function (a) { return w("after_yes.approver." + a, { who: who, their: their, giver: giver }); });
    return said.length ? text + w("after_yes.approvers", { list: said.join("; ") }) : text;
  };
  // The settlement line (settlementOf): its rail and proof, then the size band when there is one.
  P.settlement = function (line) {
    if (line.state === "missing") {
      return line.rail === "card" ? w("settlement.card") : w("settlement.missing", { rail: line.rail.replace(/_/g, " ") });
    }
    var text = w(["x402", "other"].indexOf(line.state) >= 0 ? "settlement." + line.state : "settlement.lightning." + line.state);
    return line.band ? text + w("settlement.size", { band: VD("legs", bandLabel(line.band), line.src && line.src.from) }) : text;
  };
  P.countersign = function (model) {
    // The countersigned copy the page carries and checked (#456) is a separate signature over the whole copy,
    // so the shown file's own countersignatures never list it. Say it in the stamp's words, from the stamp's
    // own check, so this line cannot contradict the COUNTERSIGNED stamp (#544; #518 fixed only the TS graph).
    if (model.countersigned_copy) {
      var copy = this.countersigned(model);
      if ((copy.state === "filled" || copy.state === "partial") && copy.words) {
        return this.timed("deal.stamp.countersigned." + copy.words, copy.at, { signer: copy.signer, k: copy.k, n: copy.n }, copy.at_src);
      }
    }
    // A two-sided copy is not unsigned by the other party: its half is above.
    // On an x-deal-v1 page "the other party" reads as the deal's other side (#494); the v0 pages keep the frozen words.
    if (!model.countersignatures.length) return w(model.counterparty_half === "verified" ? "countersign.none.two_sided" : Array.isArray(model.sealed_steps) ? "deal.countersign.none" : "countersign.none");
    // Each status as the page's own check of that countersignature gave it (the context's countersignatures).
    var self = this;
    var statuses = tagging === null ? model.countersignatures.join(", ")
      : this.joined(model.countersignatures.map(function (st, i) { return self.val(st, { checked: "countersignatures", path: "/" + i + "/status" }); }), "comma");
    return w("countersign.some", { statuses: statuses });
  };
  // Line 9 (capsule-viewer#383): the countersign rung capsulectl verify
  // resolved against the directory it was given, one line per
  // countersignature, in capsulectl's voice, never the page's. A
  // self-countersignature is flagged.
  P.countersignReported = function (rung) {
    var self = this;
    return rung.entries.map(function (e) {
      var text;
      if (e.state === "resolved") {
        var checks = e.checks.map(function (c) { return c.name + ": " + c.result; }).join(", ");
        text = w("countersign.reported.resolved", { name: e.signer_name, directory: rung.directory, checks: checks ? w("countersign.reported.checks", { checks: checks }) : "" });
      } else if (e.state === "unresolved_signer") {
        text = w("countersign.reported.unresolved_signer", { directory: rung.directory, key: e.key_id.length > 16 ? e.key_id.slice(0, 16) + "…" : e.key_id });
      } else {
        text = w("countersign.reported." + e.state);
      }
      if (e.receipt !== null && e.state !== "not_independent" && e.state !== "unverified") text += w("countersign.reported.receipt." + e.receipt);
      var attrs = { "data-rung": "countersign", "data-countersign": e.state };
      if (e.state === "not_independent") attrs["class"] = "cv-tone--caution";
      return self.p(text, attrs);
    });
  };
  // capsulectl's "via" for a time-stamp given for the host's log: when it only says "host log" the sentence already
  // says it, and the raw value is not set beside it (Sherlock2, #1465 H3); a different path is shown.
  function viaIsHostLog(via) { return /^host[ _-]?log$/i.test(stripMarks(String(via)).trim()); }
  P.logText = function (log, src) {
    return log ? w("step.log", { seq: V(log.seq, subSrc(src, "/seq"), "text"), leaf: V(log.leaf_index, subSrc(src, "/leaf_index"), "text"), log: V(log.log_id, subSrc(src, "/log_id"), "text") }) : w("step.no_log");
  };
  P.factLabel = function (name) {
    if (this.seller) {
      var worded = word("seller.fact." + name);
      if (truthy(worded)) return w("seller.fact." + name);
    }
    return name === "deal_type" ? this.dealWord("fact.deal_type") : name === "price" ? this.dealWord("fact.price") : w("fact." + name);
  };
  // A mesh payment is no deal (#1372): the lines that would call it one have a ".payment" wording.
  P.dealWord = function (key) { return w(this.meshPayment ? key + ".payment" : key); };
  P.step = function (step, testMoneyOnly) {
    var d = this.d, self = this;
    var S = step.sources || {};
    var label = step.n !== null && step.at ? this.timed("step.position", step.at, { n: VS(String(step.n), S.n) }, S.at) : w("step.unnumbered");
    if (step.disclosure === "not_present" && this.byDesignOmitted) {
      // Outside the file by design: no badge that reads as a defect, and no "no place in a log" for a step the copy never held.
      return d.el("div", { "data-record": step.capsule_id, "data-disclosure": "not_present", "data-by-design": "" }, [this.p(label), this.p(w("step.not_carried"), { "data-not-carried": "" }), this.p(VS(step.capsule_id, S.capsule_id), { class: "cv-mono" })]);
    }
    var parts = [this.kit.evidenceDetails([{ label: label, disclosure: step.disclosure, disclosure_src: disclosureSrc(step.capsule_id), digest: step.capsule_id, digest_src: S.capsule_id, media_type: "", note: this.logText(step.log, S.log) }])];
    if (kindLine(step) !== null) parts.push(this.p(w(kindLine(step)), { "data-step-kind-line": step.line }));
    else if (step.line) parts.push(this.p(w("step.line", { text: VS(step.line, S.line) }), { "data-sealed-text": "step-line" }));
    if (step.disclosure === "disclosed") {
      // A mesh payment's opening step names the item twice (asked and terms): once is enough (#1378).
      var item = this.meshPayment && step.facts.filter(function (f) { return f.name === "item"; })[0];
      // A verdict whose judge is "rules" prints "Rules" twice in a row ("Checked by: Rules", then the next row labelled "Rules",
      // #1495). The rules row carries the status in its own words (evaluated, not configured, not evaluated, not applicable),
      // so the judge row goes when a rules row follows; any other judge keeps its row.
      var hasRulesRow = step.facts.some(function (f) { return f.name === "rules"; });
      var shown = step.facts.filter(function (f) {
        if (f.name === "judge" && hasRulesRow && typeof f.value === "string" && f.value.toLowerCase() === "rules") return false;
        return !(f.name === "asked.item" && item && JSON.stringify(f.value) === JSON.stringify(item.value));
      });
      var list = shown.filter(function (f) { return !(testMoneyOnly && isRail(f)); }).map(function (f) {
        return [d.el("dt", {}, [self.factLabel(f.name)]), self.factValue(f)];
      });
      if (step.record_type) list.unshift([d.el("dt", {}, [w("step.type")]), d.el("dd", { class: "cv-mono", "data-fact": "record_type" }, [VS(step.record_type, S.record_type)])]);
      parts.push(d.el("dl", { "data-facts": "true" }, list));
    }
    var attrs = { "data-record": step.capsule_id, "data-disclosure": step.disclosure };
    if (step.log) attrs["data-log"] = step.log.log_id + ":" + step.log.seq + ":" + step.log.leaf_index;
    return d.el("div", attrs, parts);
  };
  // `idAt(k)`: the source of the k-th id, when the list is a report entry's own (a step the copy does not carry is known
  // only by that entry).
  P.steps = function (model, ids, idAt) {
    var d = this.d, kit = this.kit, self = this;
    return d.el("ol", {}, ids.map(function (cid, k) {
      var step = stepIn(model, cid);
      if (step === null && self.byDesignOmitted) return d.el("li", { "data-by-design": "" }, [d.el("span", {}, [w("step.not_carried")]), " ", d.el("span", { class: "cv-mono" }, [VS(cid, idAt ? idAt(k) : null)])]);
      if (step === null) return d.el("li", {}, [kit.disclosureBadge("not_present", disclosureSrc(cid)), " ", d.el("span", { class: "cv-mono" }, [VS(cid, idAt ? idAt(k) : null)])]);
      var S = step.sources || {};
      var line = step.line ? VS(step.line, S.line) : "";
      var at = step.at ? [self.timeEl(step.at, S.at), " · "] : "";
      // A cited step the file does not carry keeps what the report's own entry says of it (its time and line), with the
      // by-design words in place of the badge.
      if (step.disclosure === "not_present" && self.byDesignOmitted) return d.el("li", { "data-step": cid, "data-by-design": "" }, [d.el("span", {}, [w("step.not_carried")]), " ", d.el("span", {}, [at, line]), " ", d.el("span", { class: "cv-mono" }, [VS(cid, idAt ? idAt(k) : null)])]);
      return d.el("li", { "data-step": cid }, [kit.disclosureBadge(step.disclosure, disclosureSrc(cid)), " ", d.el("span", {}, [at, line])]);
    }));
  };
  // The note over the summary lines says only what was checked: where a step listed under them is "not carried", its record was not (#3783).
  P.summaryLinesKey = function (model) {
    if (!this.byDesignOmitted) return "summary.lines";
    var listed = 0, missing = 0;
    model.report.did.forEach(function (it) {
      it.steps.forEach(function (cid) {
        var step = stepIn(model, cid);
        listed++;
        if (step === null || step.disclosure === "not_present") missing++;
      });
    });
    return missing === 0 ? "summary.lines" : missing === listed ? "summary.lines.none_carried" : "summary.lines.some_carried";
  };
  P.item = function (model, it, prefix) {
    var shown = VS(it.text, itemSrc(it, "/text"));
    var text = it.at ? [prefix || "", this.timeEl(it.at, itemSrc(it, "/at")), " · ", shown] : [prefix || "", shown];
    if (!it.steps.length) return this.p(text, { "data-sealed-text": "item" });
    return this.d.el("div", { "data-item": "true" }, [
      this.p(text, { "data-sealed-text": "item" }),
      this.kit.section(w("steps.summary"), [this.steps(model, it.steps, it.ids_at || entryIds(it.src, it.steps_key, it.steps_at))], 4),
    ]);
  };
  // The sealed report's authority blocks (authorityOf), as sealed text: each
  // act and the layers it relied on, an act they did not cover flagged.
  P.authoritySealed = function (model, authority) {
    var self = this, kit = this.kit;
    var body = [this.note(w("authority.sealed"))];
    // The report's authority list, as the model's source names it; a block and a layer sit at their place in it.
    var aSrc = model.sources && model.sources.authority_sealed;
    if (authority.order !== null) body.push(this.note(VS(authority.order, aSrc ? subSrcReplace(aSrc, /\/authority$/, "/authority_order") : null), { "data-sealed-text": "authority-order" }));
    authority.blocks.forEach(function (b, bi) {
      var layers = b.layers.map(function (l, li) {
        var at = aSrc ? subSrc(aSrc, "/" + bi + "/layers/" + li) : null;
        var entry = item(l.text, l.step !== null ? [l.step] : [], l.at, !b.covered && l.layer === "action");
        if (at) entry.src = at;
        var line = self.item(model, entry);
        if (l.note === null) return line;
        return [line, self.note(VS(l.note, at ? subSrc(at, "/note") : null), { "data-sealed-text": "authority-note" })];
      });
      var head = b.covered ? [] : [self.p(w("authority.uncovered"), { class: "cv-tone--caution", "data-authority-uncovered": b.step || "" })];
      var action = VS(b.action, aSrc ? subSrc(aSrc, "/" + bi + "/action") : null);
      var block = kit.section(action, head.concat(layers), 3);
      block.setAttribute("data-authority-block", b.covered ? "covered" : "uncovered");
      body.push(block);
    });
    var section = kit.section(w("section.authority"), body);
    section.setAttribute("data-authority", "sealed");
    return section;
  };
  P.sectionSteps = function (model, section) {
    var self = this;
    var testMoneyOnly = testMoney(model);
    return model.steps.filter(function (s) { return s.section === section; }).map(function (s) { return self.step(s, testMoneyOnly); });
  };
  P.committed = function (c, prefix) {
    if (c.state === "opened" && c.text !== null) {
      var label = "";
      if (c.label) {
        var worded = word("class." + c.label);
        label = truthy(worded) ? VT("class", c.label, c.sources && c.sources.label) + ": " : "";
      }
      return [
        this.d.el("p", { "data-committed": prefix, "data-state": "opened" }, [label + "“" + VS(c.text, c.sources && c.sources.text) + "”"]),
        this.note(w(prefix + ".opened")),
      ];
    }
    if (c.state === "committed") {
      return [this.kit.disclosureBadge("committed", classifiedSrc(c.step)), this.note(w(prefix + ".committed"), { "data-committed": prefix, "data-state": "committed" })];
    }
    if (c.state === "not_present" && this.byDesignOmitted) {
      // A step the payer's copy leaves out by design: the by-design words in place of the badge (capsule-viewer#1466).
      return [this.p(w("step.not_carried"), { "data-by-design": "" }), this.note(this.dealWord("asked.not_present"), { "data-committed": prefix, "data-state": c.state })];
    }
    if (c.state === "withheld" || c.state === "not_present") {
      return [this.kit.disclosureBadge(c.state, classifiedSrc(c.step)), this.note(prefix === "asked" && c.state === "not_present" ? this.dealWord("asked.not_present") : w(prefix + "." + c.state), { "data-committed": prefix, "data-state": c.state })];
    }
    return this.p(w(prefix + ".mismatch"), { "data-committed": prefix, "data-state": "mismatch" });
  };
  P.claims = function (keys, model) {
    var d = this.d;
    return [
      d.el("ul", {}, keys.map(function (k) { return d.el("li", { "data-claim": k }, [w(k)]); })),
      this.scopeNote(model),
    ];
  };
  // What the verification covers, said only of what this page checked (capsule-viewer#1422): a step counts when its
  // record is in this copy with a place in the log, and the page verified those places under a checkpoint it checked.
  P.placesChecked = function (model) {
    var v = map(model.verification);
    return v.here !== false && v.checkpoint_open !== true && this.checkpointOpen !== true &&
      (v.not_yet_checkpointed === true ||
        seq(v.checks).map(map).some(function (c) { return c.name === "per record membership" && c.outcome === "verified"; }));
  };
  // The WITHHELD sentence says those steps are at their place in the log: only where the page checked the places and every
  // WITHHELD step has one (a step not yet in a checkpoint has none).
  P.withheldAtPlace = function (model) {
    var withheld = model.steps.filter(function (s) { return s.disclosure === "withheld"; });
    return withheld.length > 0 && this.placesChecked(model) && withheld.every(function (s) { return !!s.log; });
  };
  P.scopeNote = function (model) {
    var places = this.placesChecked(model);
    var steps = model.steps;
    var covered = places ? steps.filter(function (s) { return s.disclosure !== "not_present" && s.log; }) : [];
    // The full claim carries no mark of its own: the frozen Python page draws the same element.
    if (places && covered.length === steps.length) return this.note(this.dealWord("claims.scope"));
    if (!covered.length) return this.note(this.dealWord("claims.scope.none"), { "data-scope": "none" });
    // The count is of the places in the log the page checked, each named as its source.
    var k = VD("listed", String(covered.length), covered.map(function (s) { return s.sources.log; }));
    var key = this.meshPayment ? "claims.scope.partial.payment" : "claims.scope.partial";
    return this.note(w(key, { k: k }), { "data-scope": "some" });
  };
  P.deadlineList = function (deadlines) {
    var d = this.d;
    return d.el("ul", {}, deadlines.map(function (x) { return d.el("li", { "data-flagged": x.flagged ? "true" : "false" }, [VS(x.text, x.src)]); }));
  };

  // Who wrote the sealed text, as the records say: the one producer every
  // disclosed step names, else "the producer"; a report carried outside the
  // log has no record of its own to say (module.py _producer).
  P.producer = function (model) {
    var ns = model.producer_names;
    return model.report_checked === null && ns.length === 1 && ns[0] !== null ? ns[0] : w("provenance.the_producer");
  };

  // How the report was sealed. A report carried outside the log is described
  // by what checked it and nothing more: capsulectl verify's report
  // (module.py), or this page's own check (#398), which names what it
  // checked (summary.standalone.here).
  P.sealedNote = function (model) {
    var state = { checked: "report-state", path: "" };
    if (model.report_checked === null) return this.note(WW("summary.sealed", { producer: this.producer(model) }, state), { "data-sealed": "x-deal-v0" });
    if (model.report_checked_here === true && model.report_checked === "pass") return this.note(WW("summary.standalone.here", {}, state), { "data-sealed": "x-deal-report", "data-checked-here": "true" });
    return this.note(WW("summary.standalone", { status: V(model.report_checked, model.sources && model.sources.report_checked, "text") }, state), { "data-sealed": "x-deal-report" });
  };

  // The words for one move, as capsulectl's deal page words it (module.py
  // _journey_label): a key the pack has no word for, or a placeholder with no
  // value, words nothing.
  P.journeyLabel = function (move) {
    var template = word(move.key);
    if (template === null) return "";
    var facts = {};
    move.facts.forEach(function (pair) { facts[pair[0]] = pair[1]; });
    var values = {};
    Object.keys(facts).forEach(function (name) { if (name !== "detail") values[name] = facts[name]; });
    if (own(facts, "reason")) {
      var reason = facts.reason === "other" ? (own(facts, "detail") ? facts.detail : null) : word("journey.reason." + facts.reason) || "";
      delete values.reason;
      if (reason !== null) values.reason = reason;
    }
    if (move.classes !== null) {
      var named = move.classes.map(function (c) { return word("class." + c) || c.replace(/_/g, " "); });
      values.classes = named.length < 2 ? named.join("") : named.slice(0, -1).join(", ") + " and " + named[named.length - 1];
    }
    var missing = false;
    template.replace(PLACEHOLDER, function (_, name) { if (!own(values, name)) missing = true; return ""; });
    if (missing) return "";
    // A reason the pack has no word for is said as nothing: no empty "()" is left behind
    // (capsulectl's page prints it; capsule-cli#465).
    return template.replace(PLACEHOLDER, function (_, name) { return values[name]; })
      .replace(/\s*\(\s*\)/g, "").replace(/\s+\)/g, ")");
  };

  // "How it went": the errand's moves in order, each opening to its sealed step.
  P.journey = function (model) {
    var r = model.report, self = this;
    if (SHARED_AUDIENCES.indexOf(r.audience) >= 0 || !r.journey.length) return [];
    var rows = [];
    var said = null;
    r.journey.forEach(function (move) {
      var step = move.step ? model.steps.find(function (s) { return s.capsule_id === move.step; }) || null : null;
      var when = step !== null && step.disclosure === "disclosed" ? step.at : null;
      var shown = when && when !== said ? when : null;
      said = when || said;
      var mover = word("journey_by." + move.by) || w("journey_by.unknown");
      var label = self.journeyLabel(move);
      var entry = item(label ? mover + " · " + label : mover, move.step ? [move.step] : [], shown, false);
      // The line is the entry's, worked out with the pack (journeyLine); its time is the step's.
      if (move.src) entry.src = { derived: "journey_line", from: [move.src] };
      if (shown && step !== null && step.sources) entry.at_src = step.sources.at;
      rows.push(self.item(model, entry));
    });
    return [this.kit.section(w("section.journey"), rows.concat([this.note(w("journey_note"))]))];
  };

  P.l1 = function (model) {
    var d = this.d, kit = this.kit, self = this;
    var r = model.report;
    var out = [this.sealedNote(model)];
    out.push(kit.section(w("section.authorized"), [this.committed(model.asked, "asked"), this.sectionSteps(model, "authorized")]));
    if (model.authority_sealed) out.push(this.authoritySealed(model, model.authority_sealed));
    out = out.concat(this.journey(model));
    // A mesh payment has no merchant and its headings with nothing under them say nothing (#1378).
    var mesh = this.meshPayment;
    ["proposed", "approved"].forEach(function (name) {
      var steps = self.sectionSteps(model, name);
      // "What you approved" with nothing under it says nothing, on any receipt (#1495); "proposed" keeps its heading.
      if (steps.length || (!mesh && name !== "approved")) out.push(kit.section(w("section." + name), steps));
    });
    if (r.merchant.length || !mesh) out.push(kit.section(w("section.merchant"), this.merchant(model)));

    var acted = [this.note(w(this.summaryLinesKey(model), { producer: this.producer(model) }))];
    var did = r.did.map(function (i) { return self.item(model, i); });
    acted = acted.concat(did.length ? did : [this.note(w("acted.nothing"))]);
    if (r.money) acted.push(this.p(VS(r.money, r.sources && r.sources.money), { "data-sealed-text": "money" }));
    acted = acted.concat(this.sectionSteps(model, "acted"));
    if (r.did_line) acted.push(this.note(VS(r.did_line, r.sources && r.sources.did_line), { "data-sealed-text": "did-line" }));
    out.push(kit.section(w("section.acted"), acted));

    if (r.lifecycle) {
      var life = [this.p(VS(r.lifecycle, r.sources && r.sources.lifecycle), { "data-sealed-text": "lifecycle" })];
      r.later.forEach(function (i) {
        var later = item(self.timed("lifecycle.later", i.at || "", { text: VS(i.text, itemSrc(i, "/text")) }, i.at ? itemSrc(i, "/at") : null), i.steps);
        // The line is drawn whole above; the steps it names are the entry's own.
        later.ids_at = entryIds(i.src, i.steps_key, i.steps_at);
        life.push(self.item(model, later));
      });
      if (r.may_change && r.as_of) life.push(this.note(this.timed("lifecycle.as_of", r.as_of, { text: VS(r.may_change, r.sources && r.sources.may_change) }, r.sources && r.sources.as_of), { "data-sealed-text": "may-change" }));
      out.push(kit.section(this.dealWord("section.lifecycle"), life));
    }

    if (model.statements.length) {
      var heading = ["keep"].concat(SHARED_AUDIENCES).indexOf(r.audience) >= 0 ? "section.statements." + r.audience : "section.statements.keep";
      out.push(kit.section(w(heading), [model.statements.map(function (c) { return self.committed(c, "statement"); }), this.sectionSteps(model, "statements")]));
    }

    var toldItems = r.told.map(function (i) { return self.item(model, i); });
    out.push(kit.section(w("section.told"), [toldItems.length ? toldItems : [this.note(w("told.none"))], this.note(w("told.note"))]));

    if (r.deadlines.length) {
      var extra = r.deadline_note ? [this.note(VS(r.deadline_note, r.sources && r.sources.deadline_note))] : [];
      out.push(kit.section(w("section.deadlines"), [this.deadlineList(r.deadlines), extra]));
    }
    r.cancellations.forEach(function (c) {
      var shows = kit.section(w("cancellation.shows"), [
        d.el("ul", {}, c.proven.map(function (p, pi) { return d.el("li", {}, [VS(p, subSrc(c.src, "/proven" + (c.proven_at ? c.proven_at[pi] : "/" + pi)))]); })),
        kit.section(w("cancellation.not_shows"), [d.el("ul", {}, c.not_proven.map(function (p, pi) { return d.el("li", {}, [VS(p, subSrc(c.src, "/not_proven" + (c.not_proven_at ? c.not_proven_at[pi] : "/" + pi)))]); }))], 4),
        self.steps(model, c.steps, entryIds(c.src, "steps", c.steps_at)),
      ], 3);
      out.push(kit.section(w("section.cancellation"), [shows]));
    });

    if (!r.agent_anomalies.length && !r.counterparty_anomalies.length) {
      // One "none", not one per side: nothing is hidden by joining them.
      out.push(kit.section(w("section.anomalies"), [this.note(w("anomalies.none"))]));
    } else {
      var anomalies = [["agent", r.agent_anomalies], ["counterparty", r.counterparty_anomalies]].map(function (pair) {
        var body = pair[1].map(function (i) { return self.item(model, i); });
        return kit.section(w("anomalies." + pair[0]), body.length ? body : [self.note(w("anomalies.none"))], 3);
      });
      out.push(kit.section(w("section.anomalies"), anomalies));
    }

    var other = this.sectionSteps(model, "other");
    if (other.length) out.push(kit.section(w("section.other"), other));

    var keys = ["claims.tamper", "claims.reported"];
    if (r.merchant.length || !mesh) keys.push("claims.merchant");
    if (this.withheldAtPlace(model)) keys.push("claims.withheld");
    out.push(kit.section(w("section.claims"), this.claims(keys, model)));
    return out;
  };

  P.merchant = function (model) {
    var d = this.d, kit = this.kit, self = this;
    var r = model.report;
    if (!r.merchant.length) return [this.note(w("merchant.none"))];
    var out = [this.note(w("merchant.intro", { producer: this.producer(model) }))];
    if (r.email_scope) out.push(this.p(VS(r.email_scope, r.sources && r.sources.email_scope), { "data-sealed-text": "email-scope" }));
    r.merchant.forEach(function (m) {
      var rows = m.rows.map(function (row) {
        var label = row[0] === "approved" && m.approved_basis ? w("merchant.approved_basis", { basis: VS(m.approved_basis, subSrc(m.src, "/approved_basis")) }) : w("merchant." + row[0]);
        // A row is one member of the entry; the items are its list joined.
        return [label, row[0] === "items" ? VD("join_dot", row[1], m.src ? [subSrc(m.src, "/items")] : null) : VS(row[1], subSrc(m.src, "/" + row[0]))];
      });
      var body = [
        self.p(w("merchant.signature", { text: VS(m.merchant_says, subSrc(m.src, "/merchant_says")) }), { "data-merchant-verified": m.verified ? "true" : "false" }),
        self.note(w("merchant.seal", { text: VS(m.we_say, subSrc(m.src, "/we_say")) })),
      ];
      if (m.key_supplied) body.push(self.p(w("merchant.key_supplied")));
      if (rows.length) body.push(d.el("dl", {}, rows.map(function (row) { return [d.el("dt", {}, [row[0]]), d.el("dd", {}, [row[1]])]; })));
      body.push(self.steps(model, m.steps, entryIds(m.src, "steps", m.steps_at)));
      var title = m.order_id ? w("merchant.order", { order: VS(m.order_id, subSrc(m.src, "/order_id")) }) : w("merchant.email");
      out.push(kit.section(title, body, 3));
    });
    return out;
  };

  P.l2 = function (model) {
    var d = this.d, kit = this.kit, self = this;
    // `data-td-*` marks what a host's Technical details sections say instead (#693).
    var out = this.core ? [] : [d.el("div", { "data-td-verification": "" }, [kit.verificationDetails(model.verification)])];
    if (model.bundle_digest) {
      out.push(d.el("p", {}, [w("l2.bundle_digest"), " ", d.el("span", { class: "cv-mono", "data-bundle-digest": "true" }, [VS(model.bundle_digest, model.sources.bundle_digest)])]));
    }
    var rows = model.steps.map(function (s) {
      var S = s.sources || {};
      var position = s.n !== null ? VS(String(s.n), S.n) : (s.section === "report" ? w("records.report") : "");
      var kind = s.record_type ? VS(s.record_type, S.record_type) : w("records.unknown");
      // A cited step the payer's copy leaves out by design reads so here too, with no "no place in a log" beside it.
      if (s.disclosure === "not_present" && self.byDesignOmitted) return [position, kind, w("step.not_carried"), "", self.shortId(s.capsule_id, S.capsule_id)];
      return [position, kind, kit.disclosureBadge(s.disclosure, disclosureSrc(s.capsule_id)), self.logText(s.log, S.log), self.shortId(s.capsule_id, S.capsule_id)];
    });
    out.push(d.el("div", { "data-td-records": "" }, [kit.section(w("section.records"), [
      kit.dataTable([w("records.step"), w("records.kind"), w("records.disclosure"), w("records.log"), w("records.id")], rows),
    ], 3)]));
    var producerSrc = model.sources.producers;
    var producers = VLW(model.producers.map(function (p) { return p !== null ? VS(p, producerSrc) : w("provenance.unrecorded"); }), w("provenance.then"));
    var producedBy = w("provenance.by", { producers: producers });
    if (model.mesh_payment && model.producers.every(function (p) { return p === null; })) {
      var names = (model.developers || []).map(function (d) { return VS(d.name, d.src); });
      producedBy = names.length === 0 ? w("provenance.records_silent")
        : names.length === 1 ? w("provenance.records_name", { developer: names[0] })
        : w("provenance.records_several", { developers: VL(names, ", ") });
    }
    var prov = [this.note(producedBy, { "data-provenance": "true" })];
    if (model.report.instructions) prov.push(this.note(VS(model.report.instructions, model.report.sources && model.report.sources.instructions), { "data-sealed-text": "instructions" }));
    prov.push(this.note(w("wording.provenance", { id: V(PACK.id, { pack: "id" }, "text"), sha: PACK.sha256 ? V(PACK.sha256, { pack: "sha256" }, "text") : "-" })));
    out.push(kit.section(w("section.provenance"), prov, 3));
    return out;
  };

  P.levels = function (model) {
    var l1Open = this.depth === "L1" || this.depth === "L2";
    return {
      headline: this.d.el("div", { "data-headline": "true" }, this.headline(model)),
      notes: this.copyNotes(model),
      l1: this.l1(model),
      l2: this.l2(model),
      l1_open: l1Open,
      l2_open: this.depth === "L2",
    };
  };

  // ---- seller drawing -------------------------------------------------------

  P.audienceKey = function (prefix, model) {
    var audience = model.receipt.report.audience;
    return prefix + "." + (["keep"].concat(SHARED_AUDIENCES).indexOf(audience) >= 0 ? audience : "keep");
  };
  P.n = function (model, step) {
    var found = step ? stepIn(model.receipt, step) : null;
    return found !== null && found.n !== null ? VS(String(found.n), found.sources && found.sources.n) : "-";
  };
  P.withheldRow = function (state, key, attr) {
    return this.d.el("p", { "data-seller": attr, "data-state": state }, [this.kit.disclosureBadge(state, { derived: "classified", from: [{ checked: "viewer-state", path: "/" + attr }] }), " ", this.d.el("span", {}, [w(key + "." + state)])]);
  };
  P.handoverText = function (h) {
    if (h.state === "recorded") return w("seller.handover.seller_observed");
    if (h.state === "withheld") return this.kit.disclosureBadge("withheld", { derived: "classified", from: [{ checked: "viewer-state", path: "/handover" }] });
    return w("seller.handover.none");
  };
  P.sellerHeadline = function (model) {
    var d = this.d;
    var state;
    if (model.outcome) state = this.enumText("seller.outcome", model.outcome, model.sources && model.sources.outcome);
    else if (model.receipt.report.state) state = this.enumText("state", model.receipt.report.state, model.receipt.headline.sources && model.receipt.headline.sources.state);
    else state = w("l0.state.missing");
    var grid = this.kit.metricGrid([
      { label: w("seller.l0.item"), value: this.part(model.item) },
      { label: w("seller.l0.amount"), value: this.part(model.amount) },
      { label: w("l0.state"), value: state },
    ]);
    var payment = d.el("p", { "data-seller-line": "payment" }, [w("seller.l0.payment"), ": ", this.sellerPayment(model.receipt)]);
    var handover = d.el("p", { "data-seller-line": "handover" }, [
      w("seller.l0.handover"), ": ", d.el("span", { "data-handover": model.handover.state }, [this.handoverText(model.handover)]),
    ]);
    return [grid, payment, handover];
  };
  // The seller headline's payment value: the state of a settled leg where the copy's settlement line rests on one
  // (settlementOf); else the report's money line, said as the seller's statement (#1581); else "not recorded in this copy".
  P.sellerPayment = function (r) {
    var line = r.settlement;
    if (settledLine(line)) return w("seller.payment.settled." + line.state);
    var money = this.sellerMoney(r);
    return money !== null ? w("seller.payment.stated", { money: money }) : w("seller.payment.not_recorded");
  };
  // The report's money.text: the producer's sealed words, which this page checks nothing of; null when the report has none.
  P.sellerMoney = function (r) {
    var report = r.report;
    return report.money ? VS(report.money, report.sources && report.sources.money) : null;
  };
  P.sellerNotes = function (model) {
    var audience = model.receipt.report.audience;
    var notes = this.copyNotes(model.receipt);
    if (SHARED_AUDIENCES.indexOf(audience) >= 0) notes[0] = this.p(w("seller.shared." + audience), { "data-shared": audience });
    return notes;
  };
  P.leftOut = function (model) {
    var audience = model.receipt.report.audience;
    if (SHARED_AUDIENCES.indexOf(audience) < 0) return [];
    return [this.kit.section(w("seller.section.left_out"), [this.p(this.sharedLine(model.receipt, audience), { "data-left-out": audience })])];
  };
  P.sellerL1 = function (model) {
    var d = this.d, kit = this.kit, self = this;
    var r = model.receipt;
    var out = [this.sealedNote(r)].concat(this.leftOut(model));

    var authorised = [this.committed(r.asked, "seller.asked")];
    if (model.authority.length) {
      authorised.push(d.el("dl", {}, model.authority.map(function (f) {
        return [d.el("dt", {}, [w("seller.fact." + f.name)]), d.el("dd", { class: "cv-mono", "data-fact": f.name }, [VS(f.value, f.src)])];
      })));
    }
    authorised.push(this.withheldRow(model.floor, "seller.floor", "floor"));
    authorised = authorised.concat(this.sectionSteps(r, "authorized"));
    out.push(kit.section(w(this.audienceKey("seller.section.authorised", model)), authorised));
    if (r.authority_sealed) out.push(this.authoritySealed(r, r.authority_sealed));
    out = out.concat(this.journey(r));

    var toldList = r.statements.map(function (c) { return self.committed(c, "statement"); });
    out.push(kit.section(w(this.audienceKey("seller.section.represented", model)), [
      toldList.length ? toldList : [this.note(w("seller.represented.none"))], this.sectionSteps(r, "statements"),
    ]));

    out.push(kit.section(w("seller.section.offers"), [this.offers(model), this.sectionSteps(r, "proposed")]));
    out.push(kit.section(w(this.audienceKey("seller.section.accepted", model)), [this.acceptances(model), this.sectionSteps(r, "approved")]));

    var stated = this.sellerMoney(r);
    var payment = [];
    // A settled leg's section says what this page checked, so the seller's money line is not said beside it (#1581).
    if (settledLine(r.settlement)) payment.push(this.note(w("seller.payment.recorded"), { "data-seller": "payment" }));
    else if (stated === null) payment.push(this.note(w("seller.payment.none"), { "data-seller": "payment" }));
    else {
      payment.push(this.note(w("seller.payment.statement", { money: stated }), { "data-seller": "payment-statement", "data-sealed-text": "money" }));
      payment.push(this.note(w("seller.payment.evidence"), { "data-seller": "payment" }));
    }
    model.evidence.forEach(function (e) {
      if (e.disclosure === "disclosed") {
        var verified = WW(e.verified ? "seller.evidence.verified" : "seller.evidence.unverified", {}, e.sources && e.sources.verified);
        payment.push(d.el("p", { "data-evidence": e.step }, [w("seller.evidence.source") + " " + (e.source ? VS(e.source, e.sources && e.sources.source) : "-") + " · " + verified]));
      } else {
        payment.push(d.el("p", { "data-evidence": e.step }, [kit.disclosureBadge(e.disclosure, disclosureSrc(e.step)), " ", d.el("span", {}, [w("seller.evidence.withheld")])]));
      }
    });
    out.push(kit.section(w("seller.section.payment"), payment));

    out.push(kit.section(w("seller.section.handover"), [this.handover(model), this.sectionSteps(r, "acted")]));

    var given = [this.withheldRow(model.address, "seller.address", "address")];
    r.report.told.forEach(function (i) { given.push(self.item(r, i)); });
    given.push(this.note(w("told.note")));
    out.push(kit.section(w(this.audienceKey("seller.section.given", model)), given));

    if (r.report.deadlines.length) out.push(kit.section(w("seller.section.obligations"), [this.deadlineList(r.report.deadlines)]));
    else out.push(kit.section(w("seller.section.obligations"), [this.note(w("seller.obligations.none"))]));

    var stands = [];
    if (model.outcome) {
      stands.push(d.el("p", { "data-outcome": model.outcome }, [this.enumText("seller.outcome", model.outcome, model.sources && model.sources.outcome)]));
      if (model.outcome === "not_selected") stands.push(this.note(w("seller.not_selected")));
    }
    if (r.report.lifecycle) stands.push(this.p(VS(r.report.lifecycle, r.report.sources && r.report.sources.lifecycle), { "data-sealed-text": "lifecycle" }));
    stands.push(this.note(w("seller.threads")));
    out.push(kit.section(w("section.lifecycle"), stands));

    var other = this.sectionSteps(r, "other");
    if (other.length) out.push(kit.section(w("section.other"), other));

    var keys = ["claims.tamper", "claims.reported", "seller.claims.handover"];
    if (this.withheldAtPlace(r)) keys.push("claims.withheld");
    out.push(kit.section(w("section.claims"), this.claims(keys, r)));
    return out;
  };
  P.offers = function (model) {
    var d = this.d, self = this;
    if (!model.offers.length) return [this.note(w("seller.offers.none"))];
    var rows = model.offers.map(function (o) {
      var status = o.accepted_by ? w("seller.offer.accepted") : (o.superseded_by ? w("seller.offer.superseded") : w("seller.offer.open"));
      return [
        self.n(model, o.step),
        self.enumText("seller.action", o.action, o.sources && o.sources.action),
        o.amount ? VS(o.amount.value, o.amount.src) : "-",
        d.el("span", { "data-offer-status": o.accepted_by ? "accepted" : (o.superseded_by ? "superseded" : "open"), "data-offer": o.step }, [status]),
      ];
    });
    return [
      this.kit.dataTable([w("records.step"), w("seller.offers.action"), w("seller.offers.amount"), w("seller.offers.status")], rows),
      this.note(w("seller.offers.note")),
    ];
  };
  P.acceptances = function (model) {
    var d = this.d, self = this;
    if (!model.acceptances.length) return [this.note(w("seller.accepted.none"))];
    return model.acceptances.map(function (a) {
      var offer = model.offers.find(function (o) { return o.step === a.offer; }) || null;
      var named, detail;
      if (offer !== null) {
        named = w("seller.accepted.offer");
        detail = self.n(model, offer.step) + " · " + (offer.amount ? VS(offer.amount.value, offer.amount.src) : "-");
      } else {
        named = w("seller.accepted.offer_not_here");
        detail = "";
      }
      var parts = [
        d.el("p", {}, [named, " ", d.el("span", { "data-accepted-offer": a.offer || "" }, [detail])]),
        d.el("p", {}, [w("seller.accepted.digest"), " ", d.el("span", { class: "cv-mono", "data-offer-digest": "true" }, [a.offer_digest ? VS(a.offer_digest, a.sources && a.sources.offer_digest) : "-"])]),
      ];
      if (a.channel || a.observed_at) parts.push(self.note((a.channel ? VS(a.channel, a.sources && a.sources.channel) : "-") + " · " + (a.observed_at ? VS(a.observed_at, a.sources && a.sources.observed_at) : "-")));
      parts.push(self.note(w("seller.accepted.words")));
      return d.el("div", { "data-acceptance": a.step }, parts);
    });
  };
  P.handover = function (model) {
    var d = this.d;
    var h = model.handover;
    var rows = PROVENANCES.map(function (provenance) {
      var state = provenance === "seller_observed" ? h.state : "not_present";
      return d.el("li", { "data-provenance": provenance, "data-state": state }, [
        d.el("strong", {}, [w("seller.provenance." + provenance)]), " ", d.el("span", {}, [w("seller.provenance." + provenance + "." + state)]),
      ]);
    });
    var out = [d.el("ul", {}, rows)];
    if (h.facts.length) {
      out.push(d.el("dl", {}, h.facts.map(function (f) {
        return [d.el("dt", {}, [w("seller.delivered." + f.name)]), d.el("dd", { class: "cv-mono", "data-fact": f.name }, [VS(f.value, f.src)])];
      })));
    }
    out.push(this.note(w("seller.handover.note")));
    return out;
  };
  P.sellerL2 = function (model) {
    var d = this.d, kit = this.kit, self = this;
    var out = this.l2(model.receipt);
    var chain = model.offers.map(function (o) {
      var OS = o.sources || {};
      return [self.n(model, o.step), o.digest ? VS(o.digest, OS.digest) : "-", o.supersedes ? self.n(model, o.supersedes) : "-", o.superseded_by ? self.n(model, o.superseded_by) : "-"];
    });
    if (chain.length) {
      out.push(kit.section(w("seller.section.chain"), [
        kit.dataTable([w("records.step"), w("seller.chain.digest"), w("seller.chain.supersedes"), w("seller.chain.superseded_by")], chain),
      ], 3));
    }
    var opened = [];
    if (model.receipt.asked.state === "opened") opened.push(model.receipt.asked.step + "\u0000intent.verbatim_commitment");
    model.receipt.statements.forEach(function (c) { if (c.state === "opened") opened.push(c.step + "\u0000text_commitment"); });
    var commitmentSrc = model.sources && model.sources.commitments;
    var rows = model.commitments.map(function (c, i) {
      var isOpened = opened.indexOf(c[0] + "\u0000" + c[1]) >= 0;
      var at = commitmentSrc && commitmentSrc.from ? commitmentSrc.from[i] : null;
      return [self.n(model, c[0]), at ? VD("commitment_field", c[1], [at]) : c[1], d.el("span", { class: "cv-mono" }, [VS(c[2], at)]), w(isOpened ? "seller.commitment.opened" : "seller.commitment.sealed")];
    });
    out.push(kit.section(w("seller.section.commitments"), [
      kit.dataTable([w("records.step"), w("seller.commitment.field"), w("seller.commitment.value"), w("seller.commitment.state")], rows),
    ], 3));
    var legs = [
      [w("seller.leg.agreement"), w(model.offers.some(function (o) { return o.action === "commit"; }) ? "seller.leg.recorded" : "seller.leg.none")],
      [w("seller.leg.payment"), w(settledLine(model.receipt.settlement) ? "seller.leg.recorded" : "seller.leg.none")],
      [w("seller.leg.handover"), w("seller.provenance.seller_observed." + model.handover.state)],
    ];
    out.push(kit.section(w("seller.section.legs"), [kit.dataTable([w("seller.leg.name"), w("seller.leg.state")], legs)], 3));
    out.push(kit.section(w("seller.section.keys"), [
      d.el("ul", {}, model.keys.map(function (k) { return d.el("li", { class: "cv-mono", "data-key": "true" }, [VS(k, model.sources && model.sources.keys)]); })),
    ], 3));
    return out;
  };
  P.sellerLevels = function (model) {
    var l1Open = this.depth === "L1" || this.depth === "L2";
    return {
      headline: this.d.el("div", { "data-headline": "true" }, this.sellerHeadline(model)),
      notes: this.sellerNotes(model),
      l1: this.sellerL1(model),
      l2: this.sellerL2(model),
      l1_open: l1Open,
      l2_open: this.depth === "L2",
    };
  };

  // The deal's id after the card's title, as capsulectl's deal view named it
  // (capsule-viewer#383, line 8): the sealed report's deal_id, none when it
  // names none.
  P.dealId = function (model) {
    return model.deal_id ? [this.d.el("span", { "data-deal-id": model.deal_id }, [w("title.deal", { deal: VS(model.deal_id, model.sources.deal_id) })])] : [];
  };

  // The three levels of one page: L0 always shown, L1 and L2 one toggle each.
  P.page = function (l0, l1Summary, l1, l1Open, l2, l2Open, after, l2Summary) {
    var d = this.d;
    return [
      d.el("div", { "data-level": "L0" }, l0),
      d.el("div", { "data-level": "L1" }, [this.kit.drilldown(l1Summary, l1, l1Open)].concat(after ? [].concat(after).filter(function (x) { return x !== null; }) : [])),
      d.el("div", { "data-level": "L2" }, [this.kit.drilldown(l2Summary || w("depth.l2"), l2.concat([tdTitle(d)]), l2Open)]),
    ];
  };
  // The title a host that draws the Technical details section puts on this disclosure (#693); hidden, so a host that
  // does not shows the page as before.
  function tdTitle(d) { return d.el("span", { "data-td-title": "", hidden: "" }, [w("layer.technical")]); }

  function drawUnilateral(doc, depth, model) {
    var dr = new Drawer(doc, depth, false);
    dr.meshPayment = !!model.mesh_payment;
    // A payment receipt carries the deal's own records only, by rule (Sherlock2, capsule-viewer#1466): a step the
    // report cites that is outside the file is left out by design. A bundle whose own links lead nowhere does not
    // verify, and its steps are not drawn at all, so this wording is never beside a broken copy.
    dr.byDesignOmitted = dr.meshPayment;
    var levels = dr.levels(model);
    var l0 = [];
    if (model.demo) l0.push(dr.d.el("p", { "data-demo": "true" }, [w("badge.demo")]));
    l0.push(dr.d.el("h2", model.mesh_payment ? { "data-payment": "true" } : {}, [w(model.mesh_payment ? "page.title.payment" : "page.title")].concat(dr.dealId(model))));
    l0.push(dr.checkedNote(model.verification, model.mesh_payment));
    var keep = model.report.audience === "keep";
    if (keep) l0.push(dr.privateBanner(model.mesh_payment));
    l0 = l0.concat([levels.headline], levels.notes);
    // The holder's own copy and nothing from the other side: no record, unless the node confirmed theirs.
    if (keep) l0.push(dr.sides("none", [model.other_side === undefined ? dr.missingHalf(null, true) : dr.confirmedHalf(model.other_side, dr.ownPage(model) && !drawShared)], true, false));
    return dr.page(l0, w("depth.l1"), levels.l1, levels.l1_open, levels.l2, levels.l2_open, [keep ? dr.actions("none") : null, dr.recheck(model, model.deal_id, "deal", model.sources && model.sources.deal_id)]);
  }

  // Each record this copy gives a role, by capsule id, for a host's list of records to name it by (#1170); hidden, as
  // the title below is. A proposed offer or commit and the act itself are two records, named apart.
  P.sellerRoles = function (model) {
    var d = this.d;
    // A line with no settled leg still has a source (the action naming a rail): only settledLine's has legs.
    var settled = settledLine(model.receipt.settlement) && model.receipt.settlement.src;
    var made = [];
    model.receipt.steps.forEach(function (s) {
      var action = s.record_type === "action-record/v0" ? s.facts.find(function (f) { return f.name === "action"; }) : undefined;
      if (action && (action.value === "offer" || action.value === "commit")) made.push([s.capsule_id, "seller.action." + action.value]);
    });
    var roles = model.offers.map(function (o) { return [o.step, o.action === "commit" ? "seller.record.proposed.commit" : "seller.record.proposed.offer"]; })
      .concat(made, model.acceptances.map(function (a) { return [a.step, "seller.record.accepted"]; }),
        model.evidence.map(function (e) { return [e.step, "seller.record.evidence"]; }),
        (settled ? settled.from : []).map(function (at) { return [at.record, "seller.leg.payment"]; }),
        model.handover.step !== null ? [[model.handover.step, "seller.leg.handover"]] : []);
    // One name per record: the first, which is what the record itself is.
    var seen = {};
    roles = roles.filter(function (r) { var first = !own(seen, r[0]); seen[r[0]] = true; return first; });
    return d.el("ul", { "data-td-roles": "", hidden: "" }, roles.map(function (r) { return d.el("li", { "data-td-role": r[0] }, [w(r[1])]); }));
  };
  function drawSeller(doc, depth, model) {
    var dr = new Drawer(doc, depth, true);
    var levels = dr.sellerLevels(model);
    var l0 = [];
    if (model.receipt.demo) l0.push(dr.d.el("p", { "data-demo": "true" }, [w("badge.demo")]));
    l0.push(dr.d.el("h2", {}, [w("seller.title")].concat(dr.dealId(model.receipt))));
    l0.push(dr.checkedNote(model.receipt.verification));
    var keep = model.receipt.report.audience === "keep";
    if (keep) l0.push(dr.privateBanner());
    l0 = l0.concat([levels.headline], levels.notes);
    if (keep) l0.push(dr.sides("none", [dr.missingHalf(null, true)], true, false));
    return dr.page(l0, w("seller.depth.l1"), levels.l1, levels.l1_open, levels.l2.concat([dr.sellerRoles(model)]), levels.l2_open, [keep ? dr.actions("none") : null, dr.recheck(model.receipt, model.receipt.deal_id, "deal", model.receipt.sources && model.receipt.sources.deal_id)]);
  }

  // ---- drawing: the v1 deal receipt -----------------------------------------

  // A recorded token in words: the pack's word for it when the pack has one, else the token as recorded. Marked, it
  // is a pack node whose `data-ptr` is where the token was read, or a value node.
  P.token = function (prefix, value, src) {
    var text = word(prefix + "." + value);
    // A pack's own term has no words here and a row carries no name: its id, spaced, never the raw id (#2822).
    if (text === null && prefix === "deal.term") return tagging !== null && src ? this.val(value, src, "spaced") : String(value).replace(/_/g, " ");
    if (tagging !== null && src) {
      if (text === null) return this.val(value, src, "text");
      var node = w(prefix + "." + value);
      node.setAttribute("data-ptr", sourceRef(src));
      return node;
    }
    return text !== null ? text : value;
  };
  // A value read from the copy, formatted (FORMATS) and marked with its source.
  P.val = function (value, src, fmt, attrs) { return valueNode(this.d, value, src, fmt || "text", attrs); };
  // The witness's name where a page says it (#607): a marked node, so nameWitnesses can decide once per page whether
  // this mention is the first (the reported name, with the witness's domain when the directory marks it as ours) or a
  // later one ("the witness"). The reported name stays a value node inside it, read from its source.
  P.witnessMention = function (book, src) {
    var attrs = { "data-witness-mention": "", "data-witness-name": book.witness, "data-witness-own": book.own ? "true" : "false" };
    if (book.own && book.ownDomain) attrs["data-witness-domain"] = book.ownDomain;
    // A witness the reader's directory marks as its own may carry a name of its own (`witness_name`), while `witness` stays
    // the host the report names it by; the mark comes from the key, set by the producer (Sherlock, Buzz 1e2fc1c0).
    if (book.own && book.ownName) {
      attrs["data-witness-name"] = book.ownName;
      return this.d.el("span", attrs, [this.val(book.ownName, at(src, "").path !== undefined ? Object.assign({}, src, { path: String(src.path).replace(/\/witness$/, "/witness_name") }) : src, "text")]);
    }
    return this.d.el("span", attrs, [this.val(book.witness, src, "text")]);
  };
  // A source one step further in: a member of the value `src` names.
  function at(src, suffix) {
    var out = Object.assign({}, src);
    out.path = (src.path || "") + suffix;
    return out;
  }
  // Nodes joined by a pack separator ("deal.sep.<kind>": "list" is "; ", "dot" " · "), marked as a list
  // (`data-src="list"`): its items, each a marked node, between separators.
  P.joined = function (parts, kind) {
    var out = [];
    parts.forEach(function (p, i) { if (i) out.push(w("deal.sep." + kind)); out.push(p); });
    return this.d.el("span", { "data-src": "list" }, out);
  };
  // The parts of a tile's note: a dot between them, or only a space after a part that ends its sentence.
  P.tileNote = function (parts) {
    var out = [];
    parts.forEach(function (p, i) { if (i) out.push(w(/\.$/.test(parts[i - 1].textContent) ? "deal.sep.sentence" : "deal.sep.dot")); out.push(p); });
    return this.d.el("span", { "data-src": "list" }, out);
  };
  // Nodes joined in words, as a sentence lists them: "a, b and c".
  P.sentenceList = function (parts) {
    var out = [];
    parts.forEach(function (p, i) { if (i) out.push(w(i === parts.length - 1 ? "deal.sep.and" : "deal.sep.comma")); out.push(p); });
    return this.d.el("span", { "data-src": "list" }, out);
  };
  // A word said mid-sentence: its first letter lower-cased, marked so the test reads its template the same way.
  function lowerNode(node) {
    if (node === null || typeof node !== "object") return lowerFirst(node);
    node.setAttribute("data-case", "lower-first");
    var first = node.firstChild;
    while (first !== null && first.nodeType !== TEXT_NODE) first = first.firstChild;
    if (first !== null) first.nodeValue = lowerFirst(first.nodeValue);
    return node;
  }
  // "Agreement: in place": the agreement's own state, never a word for where the deal's terms stand. Its words are
  // its own ("deal.agreement.state.*"), not the deal-state words: "Started" read as the deal's outcome beside a
  // ruling (#654), and "in place" says only that the agreement exists.
  P.agreementState = function (model) {
    if (this.termsOnly(model)) return w("deal.top.terms_recorded");
    return w("deal.agreement.state", { state: this.token("deal.agreement.state", vof(model.agreement).state, at(model.agreement.src, "/state")) });
  };
  // A row's status in words: the report's own status as a token that resolves to it, or, where the copy's records say
  // more (a payment recorded as settled, a side that has already said), the pack's word for that, with no source claim.
  P.statusLabel = function (model, row) {
    var shown = shownStatus(model, row);
    if (shown === "payment_failed") return this.d.el("span", {}, validUtcTime(row.due) ? [w("deal.status.payment_failed"), " ", w("deal.status.payment_failed.due", { due: this.dateText(row.due, at(row.src, "/due")) })] : [w("deal.status.payment_failed")]);
    var cash = shown === "payment_recorded" ? cashPaid(model, row) : null;
    var side = cash === null ? null : cashSide(model, cash, this.ownPage(model));
    if (side !== null) return w("deal.status.cash_recorded" + side);
    return shown === row.status ? this.token("deal.status", row.status, at(row.src, "/status")) : w("deal.status." + shown);
  };
  // "Terms: Both say the same so far (2 of 2)": each status the rows give, in the rows' order, with its count.
  P.termsTally = function (model) {
    var self = this, d = this.d, rows = model.rows, order = [];
    rows.forEach(function (row) { if (order.indexOf(shownStatus(model, row)) < 0) order.push(shownStatus(model, row)); });
    // A ruled status is the one that decides the deal, so it is listed first; the rest keep the rows' order (#654).
    if (order.indexOf("ruled") > 0) order = ["ruled"].concat(order.filter(function (s) { return s !== "ruled"; }));
    var all = model.sources.rows;
    return w("deal.state.terms", { tally: this.joined(order.map(function (status) {
      var first = rows.find(function (r) { return shownStatus(model, r) === status; });
      var group = rows.filter(function (r) { return shownStatus(model, r) === status; });
      return w("deal.state.terms.count", {
        status: self.statusLabel(model, first),
        count: derivedNode(d, "count", group.length, group.map(function (r) { return at(r.src, "/status"); })),
        total: derivedNode(d, "length", rows.length, [all]),
      });
    }), "list") });
  };
  // A term by its name in words (#429). The page holds no terms pack (section 9, "Row text"), so the
  // wording pack words the profile's known term ids, as a stand-in (Sherlock2, #437): once a deal
  // terms pack carries term text, the pack's name wins over these. Any other id is shown as it is. The id stays on
  // the element. A name or a side breaks between words, never inside one (receipt.css).
  P.termName = function (id, src) {
    // A row the record names by no term id (a dispute's cited statements carry only digests): nothing to say.
    if (id === "") return this.d.el("span", { class: "cv-mono", "data-row-id": id });
    if (word("deal.term." + id) === null) return this.d.el("span", { class: "cv-receipt-word", "data-row-id": id }, [this.val(id, src, "spaced")]);
    return this.d.el("span", { class: "cv-receipt-word", "data-row-id": id, title: id }, [this.token("deal.term", id, src)]);
  };
  P.owedBeside = function (row) {
    if (!row.owed_terms) return [];
    var d = this.d, self = this, parts = [];
    row.owed_terms.forEach(function (k, i) {
      if (i) parts.push(", ");
      var src = at(row.src, "/owed/" + k);
      if (k === "amount_minor") parts.push(self.val(row.owed, at(row.src, "/owed"), "owed"));
      else parts.push(derivedNode(d, "key_words", k.replace(/_/g, " "), [src]), " ", self.val(row.owed_values[k], src, "token"));
    });
    return [d.el("span", { "data-owed-terms": "" }, [" ("].concat(parts, [")"]))];
  };
  P.sideWord = function (side, src) { return this.d.el("span", { class: "cv-receipt-word", "data-side": side }, [this.token("deal.side", side, src)]); };
  P.dealHeadline = function (model) {
    var d = this.d, S = model.sources;
    // No "Where it stands" row: the headline above already says it (#693 step 5).
    var out = [];
    var start = vof(model.agreement);
    out = out.concat(this.sellerOwedLines(model));
    var startedBy = null;
    if (start.by === "first_act") {
      var act = model.sealed_steps.find(function (s) { var k = vof(s.kind); return k === "perform" || k === "settle"; });
      var side = act ? this.stepRole(model, act) : null;
      if (side !== null) startedBy = w("deal.start.by." + side);
    } else if (start.by !== null) startedBy = this.token("deal.start.by", start.by, at(model.agreement.src, "/by"));
    if (startedBy !== null) out.push(this.note(w("deal.start.by", { by: startedBy }), { "data-start-by": start.by }));
    if (start.local) out.push(this.note(w(this.localKey(model)), { "data-local": "start" }));
    if (model.rows_state !== "listed") out.push(this.rowsNote(model));
    // Times in the reader's own zone where the page has a script (#423); the data keeps UTC.
    // On the holder's own page the line says "Your copy's own reading", and that no witness attests the time (Sherlock2, #713 step 6).
    var asOfKey = this.ownPage(model) ? "deal.as_of.own" : "deal.as_of";
    var asOf = !model.as_of ? w(asOfKey, { at: w("deal.no_time") }) : validUtcTime(model.as_of) ? this.timed(asOfKey, model.as_of, {}, S.as_of) : w(asOfKey, { at: this.val(model.as_of, S.as_of) });
    out.push(this.note(asOf, { "data-as-of": model.as_of }));
    return d.el("div", { "data-headline": "true" }, out);
  };
  // A full UTC instant becomes a data-time span (the reader's own zone); a
  // date-only value is shown as stored, since converting it would move the day.
  // A deadline also says its UTC time beside the local one, since a short
  // zone name is ambiguous (Sherlock2, #423).
  // A deal whose shop signed nothing (the offer is to no key): the page says so once, on the holder's own page only, in
  // place of any dispute window, and never shows a row's window_end as a deadline (Sherlock's ruling, Buzz 4009dd0a).
  // The buyer agreed to an order of a shop that keeps no records, and nothing has happened since (#2903, Sherlock): no
  // agreement of the shop's will come, so the page does not say "Not started". The report's value stays not_started.
  P.termsOnly = function (model) { return model.shop_unsigned === true && model.role === "buyer" && vof(model.agreement).state === "not_started"; };
  P.rowsNote = function (model) {
    var key = "deal.rows." + model.rows_state;
    if (model.rows_state === "not_started" && this.termsOnly(model))
      key = this.mode(model) === "keep" && model.role === "buyer" && !drawShared ? "deal.rows.terms_recorded" : "deal.rows.terms_recorded.other";
    return this.note(w(key), { "data-rows-state": model.rows_state });
  };
  P.noDispute = function (model) { return this.guestRun || model.shop_unsigned === true; };
  P.shopUnsignedLines = function (model) {
    if (!model.shop_unsigned) return [];
    var own_ = this.ownPage(model), sfx = own_ ? "" : ".other", out = [];
    if (own_) out.push(this.p(this.say(model, "deal.unsigned"), { class: "cv-rcpt-mood", "data-shop-unsigned": "" }));
    if (model.delivery_from !== null && (model.delivery_from === "shop" ? model.delivery_text !== null || model.delivery_by !== null : model.delivery_by !== null)) {
      // The shop's own date text when the offer carries it (quoted, plain), else the date as this page formats it.
      var date = model.delivery_from === "shop" && model.delivery_text !== null ? this.val(model.delivery_text.value, model.delivery_text.src, "text") : this.dateText(model.delivery_by.value, model.delivery_by.src);
      out.push(this.p(this.say(model, "deal.unsigned.delivery." + model.delivery_from + sfx, { date: date }), { class: "cv-rcpt-mood", "data-shop-delivery": model.delivery_from }));
    }
    if (model.refund_url !== null) {
      // The link as the agent recorded it, its own full text shown (the page cannot show it came from the shop), and where
      // it is not on the shop's own site, or that site is not known to this page, a line saying so.
      var url = model.refund_url.value, domain = model.seller !== null && model.seller.domain !== null ? siteName(model.seller.domain.value) : null;
      var d = this.d, parts = [this.say(model, "deal.unsigned.refund" + sfx), " ", d.el("a", { href: url, rel: "noopener noreferrer", target: "_blank", "data-shop-refund": "" }, [url])];
      if (!onSite(url, domain)) parts.push(" ", domain === null ? this.say(model, "deal.unsigned.link.nosite") : w("deal.unsigned.link.offsite", { site: domain }));
      out.push(d.el("p", { class: "cv-rcpt-mood", "data-shop-refund-line": "" }, parts));
    }
    return out;
  };
  P.dateText = function (value, src) {
    if (value === "not_set") return w("deal.date.not_set");
    if (!validUtcTime(value)) return this.val(value, src);
    // One zone, named (D1): the reader's own on the holder's private page, UTC on anything made to send. A short zone name
    // can be ambiguous (Sherlock2, #423), which D1 (ruled u660, later) accepts for a private page.
    return this.d.el("span", {}, [this.timeEl(value, src)]);
  };
  // An x-deal-v1 time: the reader's zone for a real UTC instant, else as stored.
  P.v1Time = function (value, src) { return validUtcTime(value) ? this.timeEl(value, src) : this.val(value, src); };
  P.dash = function () { return w("deal.dash"); };
  // The "holder's time only" line: an audit copy withholds the witness time by its audience (u219), so it says the
  // copy leaves it out, never that the record has none.
  // With the holder's own book time-stamp verified (it covers the copy's checkpoint), the record existed by then; only
  // how much earlier is the holder's word, so the line does not read against "Witnessed" (#1374, Sherlock2 on #1376).
  P.localKey = function (model) {
    if (model.audience === "audit") return "deal.local.audit";
    var book = this.ownPage(model) ? model.book_witnessed : null;
    return book !== null && book !== undefined && book.status === "verified" ? (book.reported === true && book.via !== null ? "deal.local.stamped.host" : "deal.local.stamped") : "deal.local";
  };
  // The payment check does not run where the terms have two or more payment rows (rows that owe an amount): say why (actionstate#3476).
  var severalPayments = function (model, row) {
    var payments = model.rows.filter(function (r) { return r.payment_row; });
    return row.payment_row && payments.length > 1 && payments.every(function (r) { return r.check === "not_run"; });
  };
  P.rowDetail = function (row, model) {
    var bits = [];
    // A ruled term shows the ruling's value, not a statement value: a statement's value is not the ruling's.
    if (row.value !== null && row.status !== "ruled") bits.push(w("deal.row.value", { value: this.token("deal.value", row.value, at(row.src, "/value")) }));
    if (row.remedy !== null) bits.push(w("deal.row.remedy", { remedy: this.token("deal.remedy", row.remedy, at(row.src, "/remedy")) }));
    if (row.remedy === "not_counted" && row.remedy_made) bits.push(w("deal.row.remedy_made"));
    if (row.ruling !== null) {
      var value = this.token("deal.value", row.ruling.value, at(row.src, "/ruling/value"));
      // `against` is buyer, seller or null (anything else declined the report); null: the ruling alone.
      // A provisional ruling (evidencebook#2550) says so: a challenge can still change it.
      var rkey = "deal.row.ruling" + (rowRulingFinal(model, row) ? "" : ".provisional");
      bits.push(row.ruling.against !== null ? w(rkey, { value: value, side: this.token("deal.side", row.ruling.against, at(row.src, "/ruling/against")) }) : w(rkey + ".bare", { value: value }));
      // The ruling record's digest, the same on both parties' receipts (PRD v5 :241, :362).
      if (row.ruling.digest !== null) bits.push(w("deal.row.ruling.digest", { digest: this.val(row.ruling.digest, at(row.src, "/ruling/digest"), "short", { class: "cv-mono", title: row.ruling.digest, "data-ruling-digest": row.ruling.digest }) }));
    }
    bits.push(severalPayments(model, row)
      ? w("deal.row.check.several_payments")
      : w("deal.row.check", { check: this.token("deal.check", row.check, at(row.src, "/check")) }));
    if (row.local) bits.push(w(this.localKey(model)));
    return this.joined(bits, "list");
  };
  // Technical details as parts (capsule-viewer#693, the v15 section). The module owns the deal's data and words; a host
  // with the page core arranges these parts through the shared renderer (ts/src/technical-details.ts), moving the nodes,
  // and a host without one shows them as drawn here, so nothing is lost either way.
  P.technicalParts = function (model, verdict, checks) {
    var d = this.d, self = this;
    var part = function (name, title, children) {
      return d.el("section", { class: "cv-section", "data-td-part": name }, (title !== null ? [d.el("h3", { class: "cv-section__title" }, [title])] : []).concat(children));
    };
    var half = this.halfPage(model);
    var records = [part("records", w("deal.every.title"), [this.recordRows(model, half)])];
    var terms = [part("terms", w("deal.section.rows"), this.termRows(model))];
    var about = [part("about", w("deal.section.rests"), this.aboutParts(model, verdict, checks))];
    var recheck = [part("recheck", null, [this.note(w("deal.check.tool")), this.checkYourself(model)])];
    // The half's check lines in the state this receipt holds them, for the host to say under their rung.
    var lines = this.halfChecks(model);
    var halves = lines.length ? [d.el("section", { class: "cv-section", "data-td-part": "half", hidden: "" }, [d.el("ul", { class: "cv-rcpt-halves", "data-half-lines": "" }, lines)])] : [];
    // With no page core nothing else lists the checks, so the module does; a host that draws the ladder drops this.
    var checks = this.core ? [] : [part("verification", null, [this.kit.verificationDetails(model.verification)])];
    var parts = records.concat(terms, about, recheck, halves);
    // What the host moves into its section stays marked as this module's own, so each of its words is still checked.
    var mark = function (node) { if (node.setAttribute) node.setAttribute("data-td-module", ""); };
    var each = function (list, fn) { Array.prototype.forEach.call(list, fn); };
    each(parts, function (p) {
      each(p.childNodes, function (child) { if (!/cv-section__title/.test(child.getAttribute ? child.getAttribute("class") || "" : "")) mark(child); });
    });
    // The records table and the file's facts are taken apart: their cells and values are what moves.
    each(records[0].querySelectorAll("[data-td-cell], .td-head > *"), mark);
    each(about[0].querySelectorAll('[data-inventory="facts"] dd > *, [data-inventory="facts"] .cv-rcpt-field:not([data-about]) dt > *'), mark);
    each(terms[0].querySelectorAll(":scope > .cv-section__title > *"), mark);
    return parts.concat(checks, half === null ? [] : [half.page]);
  };
  // One line per sealed record: what it is, whose book and which entry, and what only this module reads of it (its
  // kind and place, a payment's leg and reference, the raw record of one held only in the x-deal-v1 book, the way to
  // the other side's half). The other side's half carried only in its own bundle is a line of its own.
  P.recordRows = function (model, half) {
    var d = this.d, self = this;
    var inBook = {};
    model.records.forEach(function (r) { if (r.src.bundle.indexOf("/records/") !== 0) inBook[or(str(get(r.value, "capsule_id")), "")] = r; });
    var mine = this.ownPage(model);
    var raw = function (r) { return d.el("div", { "data-book-record": or(str(get(r.value, "capsule_id")), ""), "data-ptr": r.src.bundle }, [d.el("pre", { class: "cv-mono cv-rcpt-raw" }, [self.val(r.value, r.src, mine ? "json" : "json_timeless")])]); };
    var halfId = model.counterparty_half_record ? model.counterparty_half_record.record.value : null;
    var halfShown = false;
    var line = function (id, name, place, body) {
      return d.el("li", { "data-td-record": id }, [d.el("span", { "data-td-cell": "name" }, name), d.el("span", { "data-td-cell": "place" }, place), d.el("div", { "data-td-cell": "body" }, body)]);
    };
    var rows = model.sealed_steps.map(function (step) {
      var place = [];
      if (vof(step.book) !== null) place.push(self.bookWord(model, step));
      if (step.seq !== null && vof(step.seq) !== null) place.push(w("deal.drawer.entry", { n: self.val(vof(step.seq), step.seq.src) }));
      var facts = [[w("deal.col.kind"), vof(step.kind) !== null ? self.val(vof(step.kind), step.kind.src) : self.dash()],
        [w("deal.col.place"), self.joined([vof(step.seq) !== null ? self.val(vof(step.seq), step.seq.src) : self.dash(), vof(step.leaf) !== null ? self.val(vof(step.leaf), step.leaf.src) : self.dash()], "dot")],
        [w("deal.col.shown"), w(step.shown ? "deal.inventory.shown" : step.altered ? "deal.inventory.altered" : "deal.inventory.withheld")]];
      var leg = vof(step.leg);
      if (leg !== null) {
        facts.push([w("deal.drawer.leg"), self.joined([self.val(leg.leg, at(leg.src, "/leg")), self.val(leg.status, at(leg.src, "/status"))], "dot")]);
        facts.push([w("deal.drawer.payment_ref"), leg.cash ? w("deal.drawer.payment_ref.cash") : leg.payment_ref !== null ? d.el("span", { class: "cv-mono" }, [self.val(leg.payment_ref.type, at(leg.src, "/payment_ref/type")), " ", self.val(leg.payment_ref.value, at(leg.src, "/payment_ref/value"))]) : self.dash()]);
      }
      var body = [d.el("p", { class: "cv-mono cv-rcpt-fullid", "data-inventory-record": step.record }, [self.val(step.record, idSrc(step.record))]), self.fields(facts)];
      if (own(inBook, step.record)) { body.push(raw(inBook[step.record])); delete inBook[step.record]; }
      if (step.record === halfId) { halfShown = true; if (half !== null) body.push(half.link); }
      var name = [self.stepTitle(model, step), " ", d.el("span", { class: "cv-mono", title: step.record }, [self.val(step.record, idSrc(step.record), "short")])];
      if (stepNotChecked(model, step)) name.push(w("deal.sep.dot"), d.el("span", { "data-not-checked": "" }, [w("deal.basis.not_checked")]));
      return line(step.record, name, [self.joined(place, "comma")], body);
    });
    if (halfId !== null && !halfShown) {
      var otherRole = adjudicatorRole(model, "other");
      var rec = model.counterparty_half_record.record;
      rows.push(line(rec.value, [w("deal.else.half"), " ", d.el("span", { class: "cv-mono", title: rec.value }, [this.val(rec.value, rec.src, "short")])], [otherRole !== null ? w("deal.book.other.adjudicator." + otherRole) : w("deal.book.other")], half !== null ? [half.link] : [d.el("p", { class: "cv-mono cv-rcpt-fullid" }, [this.val(rec.value, rec.src)])]));
    }
    Object.keys(inBook).forEach(function (id) {
      rows.push(line(id, [d.el("span", { class: "cv-mono", title: id }, [self.val(id, idSrc(id), "short")])], [], [raw(inBook[id])]));
    });
    return rows.length ? d.el("div", {}, [d.el("p", { class: "td-head" }, [d.el("span", {}, [w("deal.col.record")])]), d.el("ul", { class: "cv-rcpt-list", "data-td-list": "" }, rows)]) : this.note(w("deal.steps.none"));
  };
  P.fields = function (list) {
    var d = this.d;
    return d.el("dl", { class: "cv-rcpt-fields" }, list.map(function (r) { return d.el("div", { class: "cv-rcpt-field" }, [d.el("dt", {}, [r[0]]), d.el("dd", {}, [r[1]])]); }));
  };
  // One toggle per term: the term, who owes it and where it stands; inside, its dates, its detail and the records its
  // status rests on. Each record's time and named-witness flag are the holder's own report's, so only the holder's own
  // page shows them (Sherlock2, u239). This is the only place a relied_on time is drawn.
  // The count and amount of the cash records one term cannot be told from (#3433): the count in words through ten.
  P.cashTwiceValues = function (t) {
    var money = this.rawMoney(t.steps[0], "received"), n = t.steps.length;
    return {
      count: n <= 10 ? w("deal.cash.count." + n) : derivedNode(this.d, "length", n, t.steps.map(function (s) { return inRecord(s.record, "/record/settlement"); })),
      amount: money !== null ? this.val(money.value, money.src, "amount") : this.dash(),
    };
  };
  P.termRows = function (model) {
    var d = this.d, self = this;
    var out = [this.note(w("summary.standalone", { status: model.report_checked === null ? this.dash() : this.val(model.report_checked, model.sources.report_checked) }), { "data-sealed": "x-deal-report" }), this.note(w("deal.report.scope"))];
    if (model.rows_state !== "listed") return out.concat([this.rowsNote(model)]);
    if (!model.rows.length) return out.concat([this.note(w("deal.rows.none"), { "data-rows-state": "listed" })]);
    var witnessColumns = this.ownPage(model);
    model.rows.forEach(function (row) {
      var facts = [[w("deal.col.due"), settledTerms(model).indexOf(row.id) >= 0 ? self.dash() : self.dateText(row.due, at(row.src, "/due"))],
        [w("deal.col.window_end"), self.dateText(row.window_end, at(row.src, "/window_end"))],
        [w("deal.col.detail"), self.rowDetail(row, model)]];
      // Where the shop signed nothing the row's window end is no deadline anyone can dispute by (Sherlock, Buzz 4009dd0a).
      if (model.shop_unsigned) facts.splice(1, 1);
      // What the term owes, as the report states it: the only place an unpaid price held in the terms alone is printed
      // (#1387). Said as owed, never as paid or as the deal's total.
      if (row.owed.amount_minor !== null && row.owed.currency !== null) facts.unshift([w("deal.col.owed"), self.val(row.owed, at(row.src, "/owed"), "owed")]);
      var basis = row.relied_on.map(function (e) {
        var cells = [d.el("span", { class: "cv-mono" }, [self.val(e.record, at(e.src, "/record"))]), self.sideWord(e.side, at(e.src, "/side"))];
        if (witnessColumns) cells.push(e.time !== null ? self.v1Time(e.time, at(e.src, "/time")) : w("deal.no_time"),
          d.el("span", { "data-named-witness": e.named_witness ? "yes" : "no" }, [w(e.named_witness ? "deal.named_witness.report.own" : "deal.named_witness.no")]));
        if (e.not_checked)
          cells.push(d.el("span", { "data-not-checked": "" }, [w("deal.basis.not_checked")]));
        return d.el("li", { "data-basis": e.record }, [self.joined(cells, "dot")]);
      });
      // The term's payment record: among what the status rests on where the page shows "payment recorded" from it,
      // else a line of its own, so a status the report worked out is not said to rest on it.
      var paid = [];
      settledByTerm(model).forEach(function (t) {
        if (t.id !== row.id) return;
        t.steps.forEach(function (s) {
          if (row.relied_on.some(function (e) { return e.record === s.record; })) return;
          var line = [self.joined([self.stepTitle(model, s), d.el("span", { class: "cv-mono" }, [self.val(s.record, idSrc(s.record), "short")])], "dot")];
          if (shownStatus(model, row) === "payment_recorded") basis.push(d.el("li", { "data-basis": s.record, "data-basis-payment": "" }, line));
          else paid.push(d.el("p", { "data-term-payment": s.record }, line));
        });
      });
      // Two or more cash records against this one term (#3433): the page says why it cannot tell, and lists each.
      var twice = [];
      cashTwice(model).forEach(function (t) {
        if (t.id !== row.id) return;
        twice.push(d.el("p", { "data-term-cash-twice": "" }, [w("deal.cash.twice", self.cashTwiceValues(t))]));
        // Every one of them, also the one the term's status rests on: the list below gives that one by its id alone.
        t.steps.forEach(function (s) {
          paid.push(d.el("p", { "data-term-payment": s.record }, [self.joined([self.stepTitle(model, s), d.el("span", { class: "cv-mono" }, [self.val(s.record, idSrc(s.record), "short")])], "dot")]));
        });
      });
      out.push(d.el("details", { class: "td-term", "data-td-term": row.id }, [
        d.el("summary", {}, [d.el("span", { class: "td-t" }, [self.termName(row.id, at(row.src, "/id"))].concat(self.owedBeside(row))), d.el("span", {}, [self.sideWord(row.owed_by, at(row.src, "/owed_by"))]),
          d.el("span", { "data-row-status": row.status, "data-row-shown": shownStatus(model, row), "data-row-term": row.id }, model.shop_unsigned && shownStatus(model, row) === "waiting" ? [] : [self.statusLabel(model, row)])]),
        d.el("div", { class: "td-rb" }, twice.concat([self.fields(facts)], paid, [d.el("p", { class: "cv-rcpt-sub" }, [w("deal.section.basis")]), basis.length ? d.el("ul", { class: "cv-rcpt-list" }, basis) : self.note(w("deal.basis.none"))])),
      ]));
    });
    out.push(this.note(w(this.ownPage(model) ? "deal.rows.note.shown" : "deal.rows.note.shown.report")));
    return out;
  };
  // "About this file": the books, the copy's own facts and the notes that are about the file as a whole.
  P.aboutParts = function (model, verdict, checks) {
    var d = this.d, self = this, S = model.sources, failedPage = verdict.line === "failed";
    // v15's rows, in its order: the books (where this copy keeps them, the holder's carrying the log it was formerly listed as), the two
    // shared rows, the pair of wording packs and the producer. Each row is [label, value, shared name, book].
    var books = this.bookRows(model), mine = books.some(function (b) { return b[3] === "holder"; });
    // The two log-size lines below are said once: a book row that already gives the same count leaves its line out.
    var holderRow = books.find(function (b) { return b[3] === "holder"; }), otherRow = books.some(function (b) { return b[3] === "other"; });
    var facts = books.concat(
      mine ? [] : [[w("deal.inventory.log"), model.log_id !== null ? d.el("span", { class: "cv-mono" }, [this.val(model.log_id, S.log_id)]) : w("deal.inventory.not_recorded"), null, null]],
      [
        [w("deal.inventory.fingerprint"), model.bundle_digest ? d.el("span", { class: "cv-mono", "data-bundle-digest": "true" }, [this.val(model.bundle_digest, S.bundle_digest)]) : w("deal.inventory.not_recorded"), "fingerprint", null],
        [w("deal.inventory.profile"), d.el("span", { class: "cv-mono" }, [this.val(EXTENSION_V1, S.profile)]), "contract", null],
        [w("deal.inventory.words"), this.joined([this.packWords(PACK, "id", "sha256"), this.packWords(SHARED_PACK, "shared_id", "shared_sha256")], "dot"), null, null],
        [w("deal.inventory.producer"), w("deal.inventory.not_recorded"), null, null],
      ]);
    // The rows every page's "About this file" has, by the name the shared section gives them, and the books it puts first.
    var out = [d.el("dl", { class: "cv-rcpt-fields", "data-inventory": "facts" }, facts.map(function (f) {
      var attrs = { class: "cv-rcpt-field" };
      if (f[2] !== null) attrs["data-about"] = f[2];
      if (f[3] !== null) attrs["data-about-book"] = f[3];
      return d.el("div", attrs, [d.el("dt", {}, [f[0]]), d.el("dd", {}, [f[1]])]);
    }))];
    var notes = [];
    if (failedPage) notes.push(d.el("p", { "data-else": "problems" }, [w("deal.else.problems"), w("deal.sep.list"), this.problemText(model)]));
    // "Only your side's records are here" only where the table lists none of the other side's.
    var ownOnly = !model.counterparty_half_record && !model.sealed_steps.some(function (s) { return vof(s.book) === "other"; });
    // "The seller keeps its own copy, signed by them" is false where the shop signed nothing: the line is left out.
    if (ownOnly && !model.shop_unsigned) notes.push(d.el("p", { "data-else": "whose" }, [this.say(model, "deal.else.whose.text")]));
    // On a buyer's own copy only (#3567): one set of keys signs for every seller, so sellers can match the buyer.
    if (this.ownPage(model) && !drawShared && model.role === "buyer") notes.push(d.el("p", { "data-else": "same-keys" }, [w("deal.else.same_keys")]));
    notes.push(this.dealHeadline(model));
    notes = notes.concat(this.copyNotes(model, false));
    if (model.pack_digest) notes.push(this.note(w("deal.pack_digest"), { "data-pack": "true" }), d.el("p", { class: "cv-mono" }, [this.val(model.pack_digest, S.pack_digest)]));
    var r = model.rests_on;
    if (r.own_size !== null && !(holderRow && holderRow[4] === r.own_size)) notes.push(this.note(w(r.own_size === 1 ? "deal.rests.own.one" : "deal.rests.own", { size: this.val(r.own_size, S.own_size) })));
    if (r.counterparty !== null) {
      if (!(otherRow && r.counterparty.counted !== null)) notes.push(this.note(w(r.counterparty.counted === 1 ? "deal.rests.counterparty.one" : "deal.rests.counterparty", { counted: r.counterparty.counted === null ? this.dash() : this.val(r.counterparty.counted, S.counted) })));
      if (r.counterparty.fork_at) notes.push(this.note(w("deal.rests.fork", { at: this.val(r.counterparty.fork_at, S.fork_at) })));
      if (r.counterparty.conflict !== null) notes = notes.concat(this.conflictNotes(r.counterparty.conflict, model.sources));
    }
    // An adjudicator's copy has no counterparty member and may still list records, so this is outside it.
    var self = this;
    seq(model.not_counted).forEach(function (n, i) {
      var src = S.not_counted[i];
      notes.push(self.note(w("deal.rests.not_counted", { id: self.val(n.record_id, src.record_id), why: self.val(n.why, src.why) }), { "data-not-counted": "" }));
    });
    // On the holder's own page the "whose records" line above, where it is drawn, already says the other side keeps its own copy.
    if (r.counterparty_layer !== null && !(r.counterparty_layer && ownOnly && this.ownPage(model))) notes.push(this.note(w(r.counterparty_layer ? "deal.rests.layer" : "deal.rests.no_layer")));
    if (r.witnesses !== null) notes.push(this.note(w("deal.rests.witnesses", { count: derivedNode(d, "length", r.witnesses, [S.witnesses]) })));
    if (model.audience === "audit") notes = notes.concat(this.auditKeys(model));
    out.push(d.el("div", { "data-td-notes": "" }, notes));
    return out;
  };

  // ---- drawing: the v1 receipt's top surface (#382, Steven's design) ----------
  //
  // L0 is the design: header and tags, the top line with the seal, the cards, the stamps, the steps,
  // the proof panel, what this does not prove, what else is here, the footer. L1 ("For checkers") is
  // every sealed record and the terms; L2 ("Technical details") is the ladder of rungs, the records
  // each term rests on, what the report rests on and the checks, as the page drew them before. Every
  // line says only what the copy holds or capsulectl reported: a field the copy does not carry (the
  // item, the seller's name, a simulated rail) is left out, never filled in.

  // The harbour seal (Steven's design: three moods, shape for shape). The shapes are go/receipt/seal-shapes.json,
  // the one list the History page draws too (ts/src/seal-shapes.ts, generated from it). A receipt draws "Waiting"
  // while a started deal is open. Decorative: the mood is always also said in words beside it.
  var SVG_NS = "http://www.w3.org/2000/svg";
  var SEAL = {"back": [["ellipse", {"cx": "60", "cy": "113", "rx": "40", "ry": "4.5", "fill": "#20272E", "opacity": "0.07"}], ["path", {"d": "M22 106 C18 70 34 44 60 42 C86 44 102 70 98 106 Z", "fill": "#6E7A87"}], ["ellipse", {"cx": "60", "cy": "88", "rx": "24", "ry": "19", "fill": "#DEE3E7"}]], "whiskers": [["path", {"d": "M50 48 L38 46 M50 50.5 L38 53 M70 48 L82 46 M70 50.5 L82 53", "stroke": "#20272E", "stroke-width": "1", "opacity": "0.4"}]], "head": [["circle", {"cx": "60", "cy": "40", "r": "26", "fill": "#93A0AB"}]], "moods": {"done": {"behind": [], "front": [["circle", {"cx": "50", "cy": "37", "r": "3.6", "fill": "#20272E"}], ["circle", {"cx": "70", "cy": "37", "r": "3.6", "fill": "#20272E"}], ["circle", {"cx": "51.2", "cy": "35.8", "r": "1.2", "fill": "#fff"}], ["circle", {"cx": "71.2", "cy": "35.8", "r": "1.2", "fill": "#fff"}], ["circle", {"cx": "43", "cy": "46", "r": "3.4", "fill": "#F3D9A8"}], ["circle", {"cx": "77", "cy": "46", "r": "3.4", "fill": "#F3D9A8"}], ["ellipse", {"cx": "60", "cy": "48", "rx": "9", "ry": "6", "fill": "#DEE3E7"}], ["ellipse", {"cx": "60", "cy": "45.5", "rx": "3.2", "ry": "2.2", "fill": "#20272E"}], ["path", {"d": "M57 50 Q60 53 63 50", "stroke": "#20272E", "stroke-width": "1.6", "fill": "none", "stroke-linecap": "round", "stroke-linejoin": "round"}], ["path", {"d": "M76 76 Q92 70 95 82 Q88 86 79 82 Z", "fill": "#5A6873"}], ["circle", {"cx": "96", "cy": "78", "r": "13.5", "fill": "#E8A33D", "stroke": "#20272E", "stroke-width": "2.5"}], ["path", {"d": "M90.5 78.5 L94.5 82.5 L101.5 74.5", "stroke": "#20272E", "stroke-width": "2.8", "fill": "none", "stroke-linecap": "round", "stroke-linejoin": "round"}]]}, "waiting": {"behind": [["path", {"d": "M30 74 Q18 56 24 44 Q32 48 36 66 Z", "fill": "#5A6873"}]], "front": [["circle", {"cx": "50", "cy": "37", "r": "3.6", "fill": "#20272E"}], ["circle", {"cx": "70", "cy": "37", "r": "3.6", "fill": "#20272E"}], ["circle", {"cx": "51.2", "cy": "35.8", "r": "1.2", "fill": "#fff"}], ["circle", {"cx": "71.2", "cy": "35.8", "r": "1.2", "fill": "#fff"}], ["ellipse", {"cx": "60", "cy": "48", "rx": "9", "ry": "6", "fill": "#DEE3E7"}], ["ellipse", {"cx": "60", "cy": "45.5", "rx": "3.2", "ry": "2.2", "fill": "#20272E"}], ["path", {"d": "M57 51 L63 51", "stroke": "#20272E", "stroke-width": "1.6", "fill": "none", "stroke-linecap": "round", "stroke-linejoin": "round"}], ["path", {"d": "M76 76 Q92 70 95 82 Q88 86 79 82 Z", "fill": "#5A6873"}], ["circle", {"cx": "96", "cy": "78", "r": "13.5", "fill": "#E8A33D", "stroke": "#20272E", "stroke-width": "2.5"}], ["path", {"d": "M92.6 73 L92.6 83 M99.4 73 L99.4 83", "stroke": "#20272E", "stroke-width": "3", "fill": "none", "stroke-linecap": "round", "stroke-linejoin": "round"}]]}, "not_as_agreed": {"behind": [], "front": [["path", {"d": "M45 31 L54 34 M75 31 L66 34", "stroke": "#20272E", "stroke-width": "1.8", "fill": "none", "stroke-linecap": "round", "stroke-linejoin": "round"}], ["circle", {"cx": "50", "cy": "39", "r": "3.6", "fill": "#20272E"}], ["circle", {"cx": "70", "cy": "39", "r": "3.6", "fill": "#20272E"}], ["circle", {"cx": "51.2", "cy": "37.8", "r": "1.2", "fill": "#fff"}], ["circle", {"cx": "71.2", "cy": "37.8", "r": "1.2", "fill": "#fff"}], ["ellipse", {"cx": "60", "cy": "48", "rx": "9", "ry": "6", "fill": "#DEE3E7"}], ["ellipse", {"cx": "60", "cy": "45.5", "rx": "3.2", "ry": "2.2", "fill": "#20272E"}], ["path", {"d": "M56.5 53 Q60 50.5 63.5 53", "stroke": "#20272E", "stroke-width": "1.6", "fill": "none", "stroke-linecap": "round", "stroke-linejoin": "round"}], ["path", {"d": "M76 76 Q92 70 95 82 Q88 86 79 82 Z", "fill": "#5A6873"}], ["circle", {"cx": "96", "cy": "78", "r": "13.5", "fill": "#B23B26", "stroke": "#20272E", "stroke-width": "2.5"}], ["path", {"d": "M96 71 L96 79", "stroke": "#fff", "stroke-width": "2.8", "fill": "none", "stroke-linecap": "round", "stroke-linejoin": "round"}], ["circle", {"cx": "96", "cy": "84.5", "r": "1.7", "fill": "#fff"}]]}}, "ball": {"sealed": [["path", {"d": "M50 8 A42 42 0 0 0 50 92 Z", "fill": "#6fd3b8", "stroke": "#2b3a3f", "stroke-width": "4"}], ["path", {"d": "M50 8 A42 42 0 0 1 50 92 Z", "fill": "#22867a", "stroke": "#2b3a3f", "stroke-width": "4"}], ["ellipse", {"cx": "31", "cy": "29", "rx": "8.4", "ry": "4.6", "fill": "#fff", "opacity": ".7", "transform": "rotate(-35 31 29)"}], ["circle", {"cx": "50", "cy": "53", "r": "18", "fill": "#e8664f", "stroke": "#b34a35", "stroke-width": "2.5"}], ["path", {"d": "M42 54 L48 60 L58 46", "fill": "none", "stroke": "#fff", "stroke-width": "3.5", "stroke-linecap": "round", "stroke-linejoin": "round"}]], "incomplete": [["path", {"d": "M50 8 A42 42 0 0 0 50 92 Z", "fill": "#6fd3b8", "stroke": "#2b3a3f", "stroke-width": "4"}], ["ellipse", {"cx": "31", "cy": "29", "rx": "8.4", "ry": "4.6", "fill": "#fff", "opacity": ".7", "transform": "rotate(-35 31 29)"}], ["path", {"d": "M22 52 L32 62 L46 41", "fill": "none", "stroke": "#2b3a3f", "stroke-width": "4", "stroke-linecap": "round", "stroke-linejoin": "round"}], ["path", {"d": "M50 8 A42 42 0 0 1 50 92", "fill": "none", "stroke": "#8fa09c", "stroke-width": "3.5", "stroke-dasharray": "7 8"}], ["path", {"d": "M64 40 Q64 33 71 33 Q78 33 78 40 Q78 45 71 49 L71 55", "fill": "none", "stroke": "#6b7b77", "stroke-width": "3.5", "stroke-linecap": "round"}], ["circle", {"cx": "71", "cy": "63", "r": "2.8", "fill": "#6b7b77"}]], "conflicting": [["path", {"d": "M50 8 A42 42 0 0 0 50 92 Z", "fill": "#6fd3b8", "stroke": "#2b3a3f", "stroke-width": "4"}], ["ellipse", {"cx": "31", "cy": "29", "rx": "8.4", "ry": "4.6", "fill": "#fff", "opacity": ".7", "transform": "rotate(-35 31 29)"}], ["path", {"d": "M22 52 L32 62 L46 41", "fill": "none", "stroke": "#2b3a3f", "stroke-width": "4", "stroke-linecap": "round", "stroke-linejoin": "round"}], ["path", {"d": "M50 8 A42 42 0 0 1 50 92 Z", "fill": "#22867a", "stroke": "#2b3a3f", "stroke-width": "4", "transform": "translate(12.6 -10.9) rotate(16 50 50)"}], ["path", {"d": "M62.6 41.6 L76.9 58.4 M76.9 41.6 L62.6 58.4", "fill": "none", "stroke": "#fff", "stroke-width": "3.5", "stroke-linecap": "round", "transform": "translate(12.6 -10.9) rotate(16 50 50)"}]]}}; // @generated SEAL
  P.seal = function (mood) {
    var doc = this.d.doc;
    var svg = doc.createElementNS(SVG_NS, "svg");
    [["viewBox", "0 0 120 120"], ["width", "72"], ["height", "72"], ["aria-hidden", "true"], ["focusable", "false"], ["class", "cv-rcpt-seal"], ["data-seal", mood]]
      .forEach(function (a) { svg.setAttribute(a[0], a[1]); });
    var m = SEAL.moods[mood] || { behind: [], front: [] };
    SEAL.back.concat(m.behind, SEAL.head, m.front).forEach(function (shape) {
      var node = doc.createElementNS(SVG_NS, shape[0]);
      Object.keys(shape[1]).forEach(function (k) { node.setAttribute(k, shape[1][k]); });
      svg.appendChild(node);
    });
    return svg;
  };

  // The holder's own payment: the payer's leg on a buyer's copy, the payee's on a seller's. A page cannot
  // weigh a payment's superseded or refused legs as capsulectl does (evidencebook payment.go), so it picks
  // one only when one applies: the legs the payment term relies on when the report names any, else the
  // holder's own legs in the copy, refunds aside. Several, or none: null, and the page names no amount.
  function ownLegs(model) {
    var want = model.role === "seller" ? "payee" : "payer";
    var mine = function (leg) { return leg.leg.indexOf(want) === 0; };
    // Only the holder's own book: where the seller owes a row, the buyer's receipt is a "payee" leg too, and it is not
    // money the seller received, nor may it say which of the holder's legs the terms rest on.
    var held = model.sealed_steps.filter(function (s) { return s.leg !== null && !s.refund && vof(s.book) === "holder" && mine(s.leg.value); });
    var relied = [];
    if (model.rows_state === "listed") model.rows.forEach(function (r) { seq(r.legs).forEach(function (l) { if (held.some(function (s) { return s.record === l.record; })) relied.push(l.record); }); });
    return held.filter(function (s) { return !relied.length || relied.indexOf(s.record) >= 0; });
  }
  function ownLeg(model) {
    var legs = ownLegs(model);
    return legs.length === 1 ? legs[0].leg.value : null;
  }
  // The page says "test money" only where every payment leg of the copy names the simulated rail in its signed record
  // (TEST_RAIL), and at least one is there. A leg with no rail, or another rail, says nothing of the others (#691).
  function testMoneyV1(model) {
    var legs = model.sealed_steps.filter(function (s) { return s.leg !== null && !s.refund; });
    return legs.length > 0 && legs.every(function (s) { return s.rail === TEST_RAIL; });
  }
  // The adjudicator is not independent only where the verifier's finding on a ruling says so (never inferred).
  function operatorRunV1(model) {
    return model.rows_state === "listed" && model.rows.some(function (r) { return r.ruling !== null && r.ruling.independence === "shared_operator"; });
  }
  // True where the copy records a payment of its own as failed and none of its own payments as settled: the one case
  // where it can say that nothing has been paid. A deal with another leg recorded as paid says nothing of the kind.
  function paymentFailed(model) {
    var legs = ownLegs(model);
    // No record of the buyer's money at all (the other side's legs included) is settled: a seller's record of the same
    // payment as settled would make "no completed payment is recorded" false. Money the seller paid is another payment.
    var anySettled = model.sealed_steps.some(function (s) { return s.leg !== null && !s.refund && vof(s.leg).status === "settled" && holdersPayment(model, s); });
    return !anySettled && legs.length > 0 && legs.every(function (s) { return s.leg.value.status === "failed"; });
  }
  // The terms a failed payment was for, matched by amount as settledTerms matches a settled one; only where every attempt failed.
  function failedTerms(model) {
    return settledByTerm(model, "failed").map(function (t) { return t.id; });
  }
  function paidLeg(model) {
    var leg = ownLeg(model);
    return leg !== null && leg.status === "settled" ? leg : null;
  }
  // A deposit (#3307, Sherlock): the recorder's one settled payment is less than the sealed price, in the price's own unit and
  // scale, so the page says a deposit was recorded and never reads as the whole price paid. Null otherwise: no price, several
  // payments, another unit, or the price paid in full.
  function depositLeg(model) {
    var legs = ownLegs(model).filter(function (s) { return !s.refund && s.leg !== null && vof(s.leg).status === "settled"; });
    if (legs.length !== 1 || model.price === null || model.price.value === null || model.price.value.minor === null) return null;
    // Another settled payment of the buyer's, in either book, is part of the price too: the page does not say the rest is missing.
    var ref = function (s) { var r = vof(s.leg).payment_ref; return r !== null && r.value !== "" ? r.type + ":" + r.value : null; };
    var first = ref(legs[0]);
    if (model.sealed_steps.some(function (s) { return s !== legs[0] && !s.refund && s.leg !== null && vof(s.leg).status === "settled" && paidByBuyer(model, s) && (first === null || ref(s) !== first); })) return null;
    var money = own(legs[0].money, "amount") ? legs[0].money.amount.value : own(legs[0].money, "received") ? legs[0].money.received.value : null;
    var currency = model.price.value.currency;
    if (money === null || !isMap(money) || str(get(money, "assetCode")) !== currency) return null;
    var scale = currency === "BTC" ? 11 : own(EXPONENT, currency) ? EXPONENT[currency] : 2;
    if (int(get(money, "assetScale")) !== scale || !/^[0-9]+$/.test(String(get(money, "value")))) return null;
    // A payee's payment is what it received plus its receive fee (x-deal-v1 PROFILE).
    var paid = BigInt(String(get(money, "value"))), fee = !own(legs[0].money, "amount") && own(legs[0].money, "receive_fee") ? legs[0].money.receive_fee.value : null;
    if (fee !== null) {
      if (!isMap(fee) || str(get(fee, "assetCode")) !== currency || int(get(fee, "assetScale")) !== scale || !/^[0-9]+$/.test(String(get(fee, "value")))) return null;
      paid += BigInt(String(get(fee, "value")));
    }
    return paid < BigInt(String(model.price.value.minor)) ? legs[0] : null;
  }
  // What each side has said about each term, from the statements the copy carries: the holder's book and the other
  // side's, by term id (a later statement replaces an earlier one). A term nobody has spoken to has no entry. The
  // headline says who is still to speak from this, never from a row status alone (#680).
  function spoken(model) {
    var said = { holder: {}, other: {} };
    model.sealed_steps.forEach(function (s) {
      var book = s.shown ? vof(s.book) : null;
      // A statement record or a "performed" record: either carries the terms its book's side says were met or not.
      if (book !== "holder" && book !== "other") return;
      (vof(s.statements) || []).forEach(function (st) { if (st.value !== null) said[book][st.row] = st.value; });
    });
    return said;
  }
  // The terms whose obligation the copy records as settled (#680): the payment the buyer owes, once the copy holds a
  // settled payment leg for it. A term settled this way is never said to be due or not due, whatever the report's
  // row status says. Fewer settled legs than terms the buyer owes means no term is picked: the page cannot tell
  // which one a leg is for.
  function settledTerms(model) {
    return settledByTerm(model).map(function (t) { return t.id; }).filter(function (id) {
      var row = (model.rows_state === "listed" ? model.rows : []).find(function (r) { return r.id === id; });
      return !row || !otherSaidNotMet(model, row);
    });
  }
  // A term the other side's own statement calls not met, on a row that still says nothing is due or nobody has said
  // (Sherlock2, #845): a recorded payment does not answer it, so the term is never counted as settled, whatever the payment.
  function otherSaidNotMet(model, row) {
    return (row.status === "not_due" || row.status === "no_statement" || row.status === "waiting") && spoken(model).other[row.id] === "not_met";
  }
  // True where the leg records money the buyer paid: the buyer's payer leg, or the seller's payee leg. False too where
  // the copy does not say the holder's side or whose book holds the leg: an unknown direction pays nothing.
  function paidByBuyer(model, s) {
    var book = vof(s.book), leg = vof(s.leg);
    if (model.role === null || (book !== "holder" && book !== "other")) return false;
    var recorder = book === "holder" ? model.role : model.role === "buyer" ? "seller" : "buyer";
    return leg.leg.indexOf("payee") === 0 ? recorder === "seller" : recorder === "buyer";
  }
  // paidByBuyer for the lines that say how the payment went: where the copy does not say the holder's side (a withheld
  // agreement), the holder is read as the buyer, as ownLegs reads it, so only money the holder paid counts.
  function holdersPayment(model, s) { return paidByBuyer({ role: model.role === "seller" ? "seller" : "buyer" }, s); }
  // A whole number of 10^-from units written in 10^-to units, to >= from.
  function atScale(value, from, to) { return (value + "0".repeat(to - from)).replace(/^0+(?=.)/, ""); }
  // What a leg settles (x-deal-v1 section 8): a payer's amount; a payee's received plus its receive_fee, since received
  // is net of the fee (#3502). A fee that cannot be added to it (another unit, not a whole number) leaves no amount.
  function legSettles(s) {
    var one = function (m) { return m === null ? null : { money: m, summed: false }; };
    if (own(s.money, "amount")) return one(s.money.amount.value);
    if (!own(s.money, "received")) return null;
    var received = s.money.received.value;
    if (!own(s.money, "receive_fee")) return one(received);
    var parts = [received, s.money.receive_fee.value];
    var whole = function (m) { return m !== null && isMap(m) && /^\d+$/.test(str(get(m, "value")) || "") && int(get(m, "assetScale")) !== null && get(m, "assetScale") >= 0 && get(m, "assetScale") <= 255; };
    if (!parts.every(whole) || str(get(parts[0], "assetCode")) !== str(get(parts[1], "assetCode"))) return null;
    var scale = Math.max(get(parts[0], "assetScale"), get(parts[1], "assetScale"));
    var sum = parts.reduce(function (acc, m) { return addDigits(acc, atScale(get(m, "value"), get(m, "assetScale"), scale)); }, "0");
    return { money: { value: sum, assetCode: get(parts[0], "assetCode"), assetScale: scale }, summed: true };
  }
  // Each such term with the records of the one payment it is settled by.
  function settledByTerm(model, wanted) {
    var fit = termPayments(model, wanted);
    // A term is settled only when the match is unambiguous both ways: exactly one payment fits its amount and unit, and that payment
    // fits no other term. Equal amounts owed twice leave both open: the copy does not say which term a payment is for, and the answer
    // never depends on the order of the rows.
    var settled = [];
    fit.rows.forEach(function (r, i) {
      if (fit.candidates[i].length !== 1) return;
      if (!sharedPayment(fit.candidates, i)) settled.push({ id: r.id, steps: fit.candidates[i][0].steps });
    });
    return settled;
  }
  function minorScale(currency) { return currency === "BTC" ? 11 : own(EXPONENT, currency) ? EXPONENT[currency] : currency === null ? null : 2; }
  // True where a leg's money counts in the unit and scale of a row's `owed`.
  function sameUnit(money, owed) { return str(get(money.value, "assetCode")) === owed.currency && int(get(money.value, "assetScale")) === minorScale(owed.currency); }
  function sharedPayment(candidates, i) {
    return candidates[i].some(function (p) { return candidates.some(function (c, j) { return j !== i && c.indexOf(p) >= 0; }); });
  }
  // The terms two or more cash records fit (#3433), with those records: with no reference, the copy cannot tell a second
  // payment from one payment recorded twice, so such a term is read neither as paid nor as not paid.
  function cashTwice(model) {
    var fit = termPayments(model), out = [];
    fit.rows.forEach(function (r, i) {
      var c = fit.candidates[i];
      if (c.length < 2 || sharedPayment(fit.candidates, i)) return;
      if (c.every(function (p) { return p.steps.length === 1 && vof(p.steps[0].leg).cash; })) out.push({ id: r.id, steps: c.map(function (p) { return p.steps[0]; }) });
    });
    return out;
  }
  // The payments the copy records (settled ones, else those of the wanted status), and for each term the ones that fit it.
  function termPayments(model, wanted) {
    var rows = model.rows_state === "listed" ? model.rows : [];
    // Each payment the copy records as settled, once: the payer's and the payee's legs of one payment share a payment reference
    // (else the record), and each says its amount and unit.
    var payments = {};
    model.sealed_steps.forEach(function (s) {
      var leg = s.leg !== null && !s.refund ? vof(s.leg) : null;
      if (leg === null || leg.status !== (wanted || "settled")) return;
      // Only money the buyer paid can answer what the buyer owes: where the seller owes a row, the record of that money
      // (the buyer's receipt, or the seller's payment) is the other direction.
      if (!paidByBuyer(model, s)) return;
      // The failed payment is the page's own side's attempts (payer's for a buyer, payee's for a seller), read at their own scale.
      if (wanted === "failed" && ownLegs(model).indexOf(s) < 0) return;
      var settles = legSettles(s);
      var money = settles === null ? null : settles.money;
      if (money === null || !isMap(money)) return;
      // The payment's legs may state its amount in different scales (a payer's msat, a payee's sat): each is one reading of it.
      // Cash with no value has no reference to share (#3433): each such record is its own payment, however equal the amounts.
      var ref = leg.payment_ref;
      var key = ref !== null && !(ref.type === CASH_REF && ref.value === "") ? ref.type + ":" + ref.value : "record:" + s.record;
      // Retries of one amount are one payment (each retry has its own reference); another amount is another payment.
      if (wanted === "failed") {
        // One amount written at two scales is one amount: compare it in its shortest form.
        var digits = String(get(money, "value")), places = int(get(money, "assetScale"));
        while (places > 0 && /[0-9]0$/.test(digits)) { digits = digits.slice(0, -1); places--; }
        key = "failed:" + digits + "|" + str(get(money, "assetCode")) + "|" + places;
      }
      if (!own(payments, key)) payments[key] = { readings: [], steps: [] };
      payments[key].steps.push(s);
      payments[key].readings.push({ value: String(get(money, "value")), unit: str(get(money, "assetCode")), scale: int(get(money, "assetScale")), summed: settles.summed });
    });
    // The scale the report's `owed.amount_minor` counts in: BTC in msat (scale 11, formatAmount); another currency's own exponent.
    var list = Object.keys(payments).map(function (k) { return payments[k]; });
    var candidates = rows.map(function (r) {
      if (r.owed_by !== "buyer" || r.owed.amount_minor === null || r.owed.currency === null) return [];
      var want = String(r.owed.amount_minor), scale = minorScale(r.owed.currency);
      // A single recorded amount matches in the term's own scale only. A payee's sum is compared as integers at the
      // larger scale (section 8), since its two parts need not share the term's.
      var same = function (m) {
        if (!m.summed) return m.value === want && m.scale === scale;
        var at = Math.max(m.scale, scale);
        return atScale(m.value, m.scale, at) === atScale(want, scale, at);
      };
      return list.filter(function (p) { return p.readings.some(function (m) { return m.unit === r.owed.currency && same(m); }); });
    });
    return { rows: rows, candidates: candidates };
  }
  // The word a row's status is shown by: "payment_recorded" for a term whose obligation is recorded as settled,
  // else the report's own status.
  // A row "waiting for the other side" while that side has already said and the holder has not is waiting for the
  // holder, as the headline says (#680); "ownRows" is set by drawDealTagged: the holder's own page says "you".
  var ownRows = true;
  function shownStatus(model, row) {
    if (rowProvisional(model, row)) return "ruled_provisional";
    // Only a status that says nothing is due yet or nobody has said gives way to the recorded payment: "agreed",
    // "in dispute" and "ruled" say more than it does.
    // The other side said not met: that is what the row shows, with or without a recorded payment (it stays in the row's detail).
    if (otherSaidNotMet(model, row)) return "other_not_met";
    // Both sides agree the term was not met: "agreed" alone reads as both agreeing all is fine (#1525).
    if (row.value === "not_met" && (row.status === "agreed" || row.status === "agreed_so_far")) return row.status === "agreed" ? "agreed_not_met" : "agreed_so_far_not_met";
    if ((row.status === "not_due" || row.status === "no_statement" || row.status === "waiting") && settledTerms(model).indexOf(row.id) >= 0) return "payment_recorded";
    if ((row.status === "not_due" || row.status === "no_statement" || row.status === "waiting") && cashTwice(model).some(function (t) { return t.id === row.id; })) return "cannot_tell";
    // The term a recorded failed payment was for (display only; the report's own status stays): Sherlock e86c9a96.
    if ((row.status === "not_due" || row.status === "no_statement" || row.status === "waiting") && failedTerms(model).indexOf(row.id) >= 0) return "payment_failed";
    if (row.status === "waiting") {
      var said = spoken(model);
      if (own(said.other, row.id) && !own(said.holder, row.id)) return ownRows ? "waiting_for_you" : "waiting_for_holder";
      // Both sides' statements are in the copy while the report still says "waiting": the page says that both have said,
      // never that one side is awaited.
      if (own(said.other, row.id) && own(said.holder, row.id)) return "both_said";
    }
    return row.status;
  }
  // Which side recorded this cash (#3433), as a wording suffix: ".own" on that side's own page, ".buyer" for the buyer,
  // "" for the seller, or null where the copy does not say. The recorder is the side whose book holds the leg: cash is
  // the payee's own statement, and the payee is not always the seller (a buyer records money returned).
  function cashSide(model, step, own) {
    var book = vof(step.book);
    if (own && book === "holder") return ".own";
    if (model.role === null || (book !== "holder" && book !== "other")) return null;
    var side = book === "holder" ? model.role : model.role === "buyer" ? "seller" : "buyer";
    return side === "buyer" ? ".buyer" : "";
  }
  // The cash record a term reads paid by (#3433), else null: the page then says cash was recorded,
  // and by whom, never that a payment was (cash is the recorder's own statement).
  function cashPaid(model, row) {
    var t = settledByTerm(model).find(function (x) { return x.id === row.id; });
    return t && t.steps.every(function (s) { return vof(s.leg).cash; }) ? t.steps[0] : null;
  }
  // The deal receipt's rows as the page shows them (#845): each term with the status the report gives, the status the page
  // shows (shownStatus) and its words. A host that prints the receipt reads these, never decides a status itself.
  function shownRows(model) {
    if (!model || model.rows_state !== "listed" || !Array.isArray(model.rows)) return [];
    // The page says "you" only on the holder's own page; with no page drawn the model's audience says it (a counterparty
    // copy reads "the holder"), never what the last page drawn left behind.
    var before = ownRows;
    ownRows = !!model.report && model.report.audience === "keep";
    try {
      return model.rows.map(function (row) {
        var shown = shownStatus(model, row);
        var cash = shown === "payment_recorded" ? cashPaid(model, row) : null;
        var side = cash === null ? null : cashSide(model, cash, ownRows);
        var key = side === null ? shown : "cash_recorded" + side;
        return { term: row.id, status: row.status, shown: shown, words: w("deal.status." + key) };
      });
    } finally {
      ownRows = before;
    }
  }
  // The seal's mood and the top line, from the report's own facts (Sherlock2, 2026-11-26, buzz
  // 368bf508 and 12969602; the seal's meaning awaits Steven's ruling):
  // * done: settled, every term "both say the same" with value met, and the holder's settle record held;
  // * not_as_agreed: a term has a final ruling of not met;
  // * waiting: started, not failed, not ruled and not yet settled (#690);
  // * no seal otherwise, and a top line in words.
  // The verifier reported the copy failed (#557), in the causes Sherlock2 worded (buzz 0ddfb166 in the #557 thread): the
  // record's own checks first (a changed step, a missing one, or steps that do not line up, never both of the last two),
  // then the other side's agreement and the holder's witness time stamp. Empty when nothing failed. The page runtime
  // refuses a copy capsulectl calls INVALID before any module draws, so a module reaches this for a failed witness
  // time stamp, and for an embedder that hands it a failed answer; either way no positive answer stands beside it.
  function dealFailure(model) {
    var causes = [];
    var checks = model.checks;
    var failed = function (name) { return checks !== null && own(checks, name) && checks[name].status === "fail"; };
    if (failed("producer_signatures") || failed("checkpoint")) causes.push("changed");
    else if (failed("interval_coverage")) causes.push("missing");
    else if (failed("graph_closure") || failed("per_record_membership")) causes.push("unclear");
    if (model.counterparty_half === "failed") causes.push("half");
    if (model.book_witnessed !== null && model.book_witnessed.status === "failed") causes.push("witness");
    if (causes.length === 0 && model.verdict === "INVALID") causes.push("other");
    // Carried contents that are not what a step sealed (#3799): deal verify calls such a file invalid.
    if ((model.sealed_steps || []).some(function (s) { return s.altered; })) causes.push("altered");
    return causes;
  }
  // The witness's time stamp alone failed, and the signatures and order affirmatively passed: the page says the time is not
  // confirmed, never that the records can't be trusted (Sherlock2's condition on #3927).
  function witnessOnlyFailure(model) {
    var causes = dealFailure(model);
    return causes.length === 1 && causes[0] === "witness" && model.checks !== null && model.counterparty_half_page !== "fail" &&
      ["producer_signatures", "checkpoint", "interval_coverage", "per_record_membership", "graph_closure"].every(function (name) {
        return own(model.checks, name) && model.checks[name].status === "pass";
      });
  }
  // Whether this page's own list has the witness's failure as a row: a page that does not (a copy shown to others keeps the
  // holder's witness time to itself) lists only what failed, never a count with no failure in it.
  function saysWitnessFailed(list) { return list.some(function (c) { return c.key === "witnesses" && c.state === "failed"; }); }
  // A deal copy that failed; the other receipt kinds share these controls and carry no deal checks.
  function failedCopy(model) { return Array.isArray(model.sealed_steps) && model.book_witnessed !== undefined && dealFailure(model).length > 0; }
  function dealVerdictBase(model) {
    var failure = dealFailure(model);
    if (failure.length > 0) return { mood: null, line: "failed", causes: failure };
    var rows = model.rows_state === "listed" ? model.rows : [];
    var rulings = rows.filter(hasRuling);
    var ruled = rulings.find(function (r) { return r.ruling.value === "not_met"; });
    if (ruled) return { mood: "not_as_agreed", line: "ruled_not_met", term: ruled.id, remedy: ruled.remedy };
    var met = rulings.find(function (r) { return r.ruling.value === "met"; });
    if (met) return { mood: null, line: "ruled_met", term: met.id };
    if (vof(model.agreement).state !== "started") return { mood: null, line: "state." + vof(model.agreement).state };
    var leg = paidLeg(model);
    if (model.settled) {
      var conceded = rows.find(function (r) { return r.value === "not_met" && r.remedy_made; });
      if (conceded) return { mood: null, line: "remedied", term: conceded.id };
      if (rows.length && rows.every(function (r) { return r.status === "not_reached"; })) return { mood: null, line: "none_due" };
      var agreed = rows.length > 0 && rows.every(function (r) { return r.status === "agreed" && r.value === "met"; });
      return { mood: agreed && leg !== null ? "done" : null, line: "settled" };
    }
    if (rows.some(function (r) { return r.status === "in_dispute"; })) return { mood: null, line: "in_dispute" };
    if (rows.some(function (r) { return r.status === "in_disagreement"; })) return { mood: null, line: "in_disagreement" };
    // A term the other side called not met is the line, whatever state the other terms are in (it comes after a failure, a
    // ruling and a dispute, which say more); the payment recorded for it does not answer it (Sherlock2, #845).
    // The one whose window is still open comes first, as the Raise a problem row picks it, so the line and the action name the same term.
    var calledList = rows.filter(function (r) { return otherSaidNotMet(model, r); });
    var asOfMs = model.as_of && validUtcTime(model.as_of) ? Date.parse(model.as_of) : NaN;
    var calledNotMet = calledList.find(function (r) { return validUtcTime(r.window_end) && !isNaN(asOfMs) && Date.parse(r.window_end) > asOfMs; }) || calledList[0];
    // The deadline is said only while it is open at as_of; after it the line keeps what the other side said and no "until".
    if (calledNotMet) return { mood: null, line: "other_not_met", term: calledNotMet.id, until: validUtcTime(calledNotMet.window_end) && !isNaN(asOfMs) && Date.parse(calledNotMet.window_end) > asOfMs ? calledNotMet.window_end : null };
    // The terms still to be said, those the copy does not record as settled or already agree on. Who has spoken
    // decides the line: "waiting for the seller" only when the holder has said, never when the seller already has (#680).
    // A term both sides agree was not met is said before any "going" line, whatever the recorded payment settles (#1525).
    // While the window is open on any such term the line says it is still open to dispute, and keeps the Waiting seal.
    var agreedNotMet = rows.filter(function (r) { return (r.status === "agreed" || r.status === "agreed_so_far") && r.value === "not_met"; });
    if (agreedNotMet.length) {
      var soFar = agreedNotMet.some(function (r) { return r.status === "agreed_so_far"; });
      var allNotMet = agreedNotMet.length === rows.length;
      return { mood: null, line: allNotMet ? (soFar ? "all.agreed_so_far_not_met" : "all.agreed_not_met") : (soFar ? "agreed_some_not_met_so_far" : "agreed_some_not_met") };
    }
    // A term the page cannot tell about (#3433): the top line says that, and nothing about a payment the term does not.
    var unclear = cashTwice(model).find(function (t) { var r = rows.find(function (x) { return x.id === t.id; }); return shownStatus(model, r) === "cannot_tell"; });
    if (unclear) return { mood: null, line: "cannot_tell", cash: unclear };
    var settledIds = settledTerms(model);
    var open = rows.filter(function (r) { return settledIds.indexOf(r.id) < 0 && r.status !== "agreed" && r.status !== "agreed_so_far"; });
    if (rows.length && open.length && open.every(function (r) { return r.status === "waiting" || r.status === "not_due" || r.status === "no_statement"; })) {
      var said = spoken(model);
      var theirs = open.filter(function (r) { return own(said.other, r.id); });
      var mine = open.filter(function (r) { return own(said.holder, r.id); });
      if (theirs.length && !mine.length) return { mood: null, line: leg !== null ? "paid_other_said" : "other_said" };
      if (mine.length && !theirs.length) return { mood: null, line: leg !== null ? "paid_holder_said" : "holder_said" };
      var payment = open.length === 1 && open[0].owed_by === "buyer" && open[0].owed.amount_minor !== null;
      if (!mine.length && !theirs.length && leg !== null) return { mood: null, line: payment ? "paid_only" : "paid_none_said" };
    } else if (rows.length && !open.length && rows.every(function (r) { return settledIds.indexOf(r.id) >= 0 || (r.value === "met" && (r.status === "agreed" || r.status === "agreed_so_far")); })) {
      // "Both sides said ... were met" names only the terms both sides said: a payment the copy records as settled is not one the
      // seller said. With no such term there is nothing to say both did.
      var said = rows.filter(function (r) { return settledIds.indexOf(r.id) < 0; });
      if (said.length) {
        // The window's end is the latest of those terms', read from that term's own row (its source pointer is that row's).
        var last = said.reduce(function (best, r) { return validUtcTime(r.window_end) && (best === null || Date.parse(r.window_end) > Date.parse(best.window_end)) ? r : best; }, null);
        return { mood: null, line: "going", terms: said.map(function (r) { return r.id; }), until: last !== null ? last.window_end : null, untilRow: last !== null ? last.id : null };
      }
      // Every term is one the copy records as settled and none was said: the payment is all there is to say.
      return { mood: null, line: "paid_only" };
    }
    // An adjudicator's copy withholds the terms' statuses: say so, never "Terms:" with nothing after it.
    // Where the steps show a ruling, the line says that one is shown and what is not (#2822).
    if (model.rows_state === "withheld") {
      var ruled = seq(model.sealed_steps).some(function (s) { var r = vof(s.ruling); return r !== null && !!r.row && r.value !== null; });
      return { mood: null, line: ruled ? "withheld.ruled" : "withheld" };
    }
    // A payment the copy records as failed: no "Nothing is due yet" over it; the line says what the record shows.
    if (paymentFailed(model)) return { mood: null, line: "payment_failed" };
    // One status every term shares, said in plain words; mixed statuses are counted (termsTally).
    var only = rows.length && rows.every(function (r) { return r.status === rows[0].status; }) ? rows[0].status : null;
    if (only !== null && own(WORDS, "deal.top.all." + only)) return { mood: null, line: "all." + only };
    // Terms at different stages: one plain sentence, never a tally of statuses (#680).
    return { mood: null, line: "open" };
  }
  // The top lines of a started deal that is not failed, ruled or settled: something is still to come. The seal draws
  // "Waiting" for each (capsule-viewer#690), so no receipt of a started deal is left with no face. Failed copies, deals that
  // have not started, settled deals without every term met and paid, a term both sides agree was not met (#1525) and an
  // adjudicator's withheld copy say so in words only.
  var WAITING_LINES = ["agreed_some_not_met_so_far", "going", "other_said", "holder_said", "paid_other_said", "paid_holder_said", "paid_none_said", "paid_only",
    "other_not_met", "in_dispute", "in_disagreement", "open"];
  function dealVerdict(model) {
    var v = dealVerdictBase(model);
    // A shop that signed nothing is not waited for (Sherlock, Buzz 5462c23d): no "Waiting" badge; the line says what is open.
    if (v.mood === null && !model.shop_unsigned && (WAITING_LINES.indexOf(v.line) >= 0 || (v.line.indexOf("all.") === 0 && v.line !== "all.agreed_not_met"))) v.mood = "waiting";
    return v;
  }
  // A key's form for this copy: the seller's when the copy is a seller's, and the third person's
  // (".report") when the reader is not the holder on their own page (a counterparty's or adjudicator's
  // copy, or a page or report shown to others), so no line says "your" to someone it is not about.
  // On an adjudicator's copy a book is named by its role, never "the holder's": the adjudicator is neither party and
  // should not work out who the holder is (Sherlock2 on #598). The side is "holder" or "other"; null where the copy
  // does not say which role the holder has.
  function adjudicatorRole(model, side) {
    if (model.audience !== "adjudicator" || model.role === null) return null;
    return side === "holder" ? model.role : model.role === "buyer" ? "seller" : "buyer";
  }
  P.say = function (model, key, values) {
    var forms = [];
    var role = adjudicatorRole(model, "holder");
    if (role !== null) forms.push(key + ".adjudicator." + role);
    if (!this.ownPage(model)) {
      if (model.role === "seller") forms.push(key + ".seller.report");
      forms.push(key + ".report");
    }
    if (model.role === "seller") forms.push(key + ".seller");
    forms.push(key);
    var chosen = forms.find(function (k) { return own(WORDS, k); });
    return w(chosen || key, values);
  };

  // A key that names the other side: its neutral form (".report", "the other side's") when the copy's own
  // agreement does not say which side the holder is, since a verified half shows only that it is the
  // other party's, not its role; else as say() picks it.
  P.sideSay = function (model, key, values) {
    return model.role === null ? w(key + ".report", values) : this.say(model, key, values);
  };

  // A money member as a reader says it, once, in its recorded asset by the one amount formatter: bitcoin at any recorded
  // scale is said "1,500 sat" when a whole sat, else in msat (a scale that would lose a digit as its decimal). Anything else
  // as recorded (legAmount). Never converted across legs.
  function moneyOf(a) {
    var value = str(get(a, "value")), code = str(get(a, "assetCode")), scale = int(get(a, "assetScale"));
    if (code === "BTC" && value !== null && /^-?\d+$/.test(value) && scale !== null && scale >= 0 && scale <= 255) {
      // The integer's own spelling (a sign, leading zeros) is not part of the amount: said once, canonical.
      var digits = value.replace("-", "").replace(/^0+(?=\d)/, "");
      return (value.charAt(0) === "-" && digits !== "0" ? "-" : "") + amountText(digits, "BTC", scale);
    }
    return legAmount(a);
  }
  P.surfaceHeader = function (model) {
    var d = this.d;
    // An audit or adjudicator's copy is read by neither party, so its title is the deal's, not the holder's order or sale.
    var audit = model.audience === "audit" || model.audience === "adjudicator";
    var title = d.el("span", { class: "cv-rcpt-title", "data-receipt-title": audit ? "deal" : model.role || "deal" }, [w(!audit && model.role === "seller" ? "deal.surface.title.seller" : !audit && model.role === "buyer" ? "deal.surface.title.buyer" : "deal.surface.title")]);
    var tag = this.ownPage(model)
      ? d.el("span", { class: "cv-rcpt-tag cv-rcpt-tag--private", "data-banner": "private" }, [w("deal.surface.tag.private")])
      : d.el("span", { class: "cv-rcpt-tag", "data-banner": model.audience === "audit" ? "audit" : model.audience === "adjudicator" ? "adjudicator" : "shared" }, [this.madeFor(model)]);
    // A buyer's keep copy that names the seller says "name · site" on this line, not in a block of its own above the seal; the page's caveat
    // about that name and site is the closing line's last sentence (#814 item 2).
    var seller = this.sellerInline(model);
    return d.el("div", { class: "cv-rcpt-header", "data-surface": "header" }, [d.el("div", { class: "cv-rcpt-tags" }, [title, seller]), tag]);
  };
  function proofName(model) { return (model.deal_id || "deal") + ".bundle.json"; }
  // "Download proof file": the copy as this page carries it, saved as a file capsulectl verify reads.
  P.proofDownload = function (model, cls, word) {
    var d = this.d;
    var name = proofName(model);
    var said = failedCopy(model) ? "deal.surface.save.failed" : word || "deal.surface.download";
    var link = d.el("a", { class: cls, href: "#", download: name, "data-proof-download": name }, [w(said)]);
    var text = model.proof_file;
    link.addEventListener("click", function () {
      var view = link.ownerDocument.defaultView;
      var url = view && view.URL && typeof view.URL.createObjectURL === "function" && typeof view.Blob === "function"
        ? view.URL.createObjectURL(new view.Blob([text], { type: "application/json" }))
        : "data:application/json;charset=utf-8," + encodeURIComponent(text);
      link.setAttribute("href", url);
    });
    return link;
  };
  // The row of the report a term id names, for where its words were read.
  function rowOf(model, id) { return model.rows.find(function (r) { return r.id === id; }) || null; }

  // An offer field this page may show: the copy's own, or one capsulectl gave beside it only on the holder's own page.
  // The hero and the trust line's "As offered" answer both read it, so neither claims an offer the page left out.
  P.offerShown = function (model, v) { return v !== null && (v.src.report !== "deal_offer" || this.ownPage(model)); };
  // A failed copy's first screen (#557): the plain statement, the cause of each failure, the next step. No amount, item,
  // seal or settled word: nothing the page draws there rests on a record that did not verify.
  P.failedTopLine = function (model, verdict) {
    var d = this.d, self = this;
    var side = model.role === "buyer" ? "seller" : model.role === "seller" ? "buyer" : "other";
    var line = [d.el("h2", { class: "cv-rcpt-headline cv-rcpt-headline--against", "data-top-line": "failed", "data-headline": "" }, [w(witnessOnlyFailure(model) ? "deal.top.failed.witness" : "deal.top.failed")])];
    verdict.causes.forEach(function (cause) {
      if (cause === "altered") {
        // The steps named (Sherlock, #3799), and that the rest passed only where nothing else failed.
        var bad = model.sealed_steps.filter(function (s) { return s.altered; });
        var numbers = bad.map(function (s) { return vof(s.seq) !== null ? self.val(vof(s.seq), s.seq.src) : self.dash(); });
        var said = [numbers.length === 1 ? w("deal.failed.altered", { n: numbers[0] }) : w("deal.failed.altered.several", { n: self.joined(numbers, "comma") })];
        var rest = model.sealed_steps.filter(function (s) { return !s.altered; });
        // Affirmed only: the checkpoint and every record's membership passed, and the checkpoint is known to cover the
        // whole book (an unknown size affirms nothing).
        var ok = function (name) { return model.checks !== null && own(model.checks, name) && model.checks[name].status === "pass"; };
        var leaves = mmrLeaves(model.checkpoint_size), own_size = model.rests_on.own_size;
        var covered = ok("checkpoint") && ok("per_record_membership") && leaves !== null && own_size !== null && leaves >= own_size;
        var passed = rest.length > 0 && covered && rest.every(function (s) { return s.shown && !stepNotChecked(model, s); });
        if (verdict.causes.length === 1 && passed) said.push(" ", w(rest.length === 1 ? "deal.failed.altered.rest.one" : "deal.failed.altered.rest"));
        line.push(self.p(said, { class: "cv-rcpt-lede", "data-failure-cause": cause }));
        return;
      }
      line.push(self.p(w(cause === "half" ? "deal.failed.half." + side : "deal.failed." + cause), { class: "cv-rcpt-lede", "data-failure-cause": cause }));
    });
    line.push(this.p(w("deal.failed.next"), { class: "cv-rcpt-lede", "data-failure-next": "" }));
    return d.el("div", { class: "cv-rcpt-top", "data-surface": "top" }, [d.el("div", { class: "cv-rcpt-topline" }, line)]);
  };
  // The verdict: one headline coloured by the outcome, one line under it, the seal beside them (mascot 48px on a
  // phone, u659 rec 2). Warnings (a failed check) live here only (#448), in the words they have in the trust rows.
  P.topLine = function (model, verdict, warnings) {
    if (verdict.line === "failed") return this.failedTopLine(model, verdict);
    var d = this.d, self = this;
    var key = "deal.top." + verdict.line;
    // Where the shop signed nothing it is not "waiting for the seller to say": the payment is all the line says (Sherlock a6a31c3c).
    var unsignedTop = null;
    if (model.shop_unsigned) {
      // Words of Sherlock's reply (Buzz 093ddb09): nothing is waited for from a shop that keeps no signed records.
      var sfxU = this.ownPage(model) ? "" : ".other";
      if (verdict.line === "paid_waiting") key = "deal.top.paid_only";
      else if (verdict.line === "holder_said" || verdict.line === "paid_holder_said" || verdict.line === "paid_none_said") unsignedTop = "deal.top.unsigned." + verdict.line + sfxU;
    }
    var values = verdict.cash ? this.cashTwiceValues(verdict.cash) : {};
    var row = verdict.term ? rowOf(model, verdict.term) : null;
    if ((verdict.line === "ruled_not_met" || verdict.line === "ruled_met") && row !== null && !rowRulingFinal(model, row)) key += ".provisional";
    if (verdict.term) values.term = verdict.line === "other_not_met" ? this.termWord(verdict.term, at(row.src, "/id")) : this.token("deal.term", verdict.term, at(row.src, "/id"));
    // A window's end said once, from the sealed terms' own window (never computed): "You can dispute until {until}".
    var untilRow = verdict.untilRow ? rowOf(model, verdict.untilRow) : row;
    // With no dispute taken there is no window to name, so the sentence stops before it.
    var untilNode = !this.noDispute(model) && verdict.until && validUtcTime(verdict.until) && untilRow ? this.dateText(verdict.until, at(untilRow.src, "/window_end")) : null;
    if (untilNode !== null) values.until = untilNode;
    // Without a window end in the sealed terms the sentence stops before it (".nodate"), never an empty "until".
    var form = this.noDispute(model) && own(WORDS, key + ".nodispute") ? ".nodispute" : untilNode === null && own(WORDS, key + ".nodate") ? ".nodate" : "";
    // A guest run's buyer reads the count the chat gave (#1111), only on their own copy, never one made to send.
    if (this.guestRun && verdict.line === "other_not_met" && model.role === "buyer" && this.mode(model) === "keep" && !drawShared) {
      var theirs = this.theirNotMet(model, verdict.term);
      if (theirs !== null && theirs.count !== null) {
        form = ".nodate.count";
        values.count = theirs.count;
      }
    }
    // Cash is the recorder's own statement, so the line names it rather than "the payment" (#3433, Sherlock).
    var cashLeg = verdict.line.indexOf("paid_") === 0 && model.role === "seller" ? paidLeg(model) : null;
    var cash = cashLeg !== null && cashLeg.cash === true;
    // Where the buyer signed, the line that says the payment was recorded says it was received in cash.
    if (cash && unsignedTop === null && own(WORDS, key + ".cash")) key += ".cash";
    if (cash && (verdict.line === "paid_only" ? model.shop_unsigned : unsignedTop !== null && (verdict.line === "paid_none_said" || verdict.line === "paid_holder_said"))) {
      var cashStep = ownLegs(model)[0];
      var cashMoney = this.rawMoney(cashStep, "received");
      unsignedTop = "deal.top.unsigned." + verdict.line + ".cash" + (this.ownPage(model) ? "" : ".other");
      values.amount = cashMoney !== null ? this.val(cashMoney.value, cashMoney.src, "amount") : this.dash();
    }
    // Where the other side signed nothing, "payment recorded" alone would read as confirmed: the line says whose record it is (#3307).
    if (model.shop_unsigned && unsignedTop === null && key.indexOf("deal.top.paid_only") === 0) unsignedTop = "deal.top.unsigned.paid_only" + (model.role === "seller" ? ".seller" : "") + (this.ownPage(model) ? "" : ".other");
    // "The other terms are not due yet" only where every open term has a due time the page can read and it is still ahead;
    // where one is past, the holder is asked; otherwise the terms are said to be still open (#3457, Sherlock).
    if (unsignedTop !== null && this.ownPage(model)) {
      var base = unsignedTop;
      var formed = function (suffix) {
        var key = model.role === "seller" && own(WORDS, base + ".seller" + suffix) ? base + ".seller" + suffix : base + suffix;
        return own(WORDS, key) ? key : null;
      };
      var now = model.as_of && validUtcTime(model.as_of) ? Date.parse(model.as_of) : NaN, settledNow = settledTerms(model);
      var still = (model.rows_state === "listed" ? model.rows : []).filter(function (r) { return settledNow.indexOf(r.id) < 0 && r.status !== "agreed" && r.status !== "agreed_so_far"; });
      var past = still.some(function (r) { return validUtcTime(r.due) && Date.parse(r.due) <= now; });
      var ahead = still.every(function (r) { return validUtcTime(r.due) && Date.parse(r.due) > now; });
      var chosen = past ? formed(".due") : ahead ? null : formed(".open");
      if (chosen !== null) unsignedTop = chosen;
    }
    var deposit = verdict.line.indexOf("paid_") === 0 && this.offerShown(model, model.price) ? depositLeg(model) : null;
    if (deposit !== null) {
      var paid = this.rawMoney(deposit, own(deposit.money, "amount") ? "amount" : "received");
      // Cash stays named inside the deposit words (#3433); only the receiving side records cash.
      var cashDeposit = model.role === "seller" && vof(deposit.leg).cash === true;
      unsignedTop = "deal.top.deposit" + (cashDeposit ? ".cash" : "") + (model.role === "seller" ? ".seller" : "") + (this.ownPage(model) ? "" : ".other");
      values = { amount: paid !== null ? this.val(paid.value, paid.src, "amount") : this.dash(), total: this.val({ price_minor: model.price.value.minor, currency: model.price.value.currency }, model.price.src, "price") };
    }
    var text = unsignedTop !== null ? this.say(model, unsignedTop, values) : verdict.line === "state.not_started" && this.termsOnly(model) ? w("deal.top.terms_recorded") : this.say(model, key + form, values);
    // A payment only the other side recorded is said as their record, never as the holder's (#4458, Sherlock).
    var byOther = this.recordedByOther(model, verdict);
    if (byOther !== null) text = byOther.text;
    var refunded = this.refundLine(model, verdict);
    if (refunded !== null) text = refunded;
    var tone = verdict.mood === "done" ? "done" : verdict.mood === "not_as_agreed" ? "against" : "plain";
    var headlineAttrs = { class: "cv-rcpt-headline cv-rcpt-headline--" + tone, "data-top-line": verdict.line, "data-headline": "" };
    // The outcome the headline states, as the issue words it (V7): only where the copy's own facts give one.
    if (verdict.mood === "not_as_agreed") headlineAttrs["data-outcome"] = "ruled not met";
    else if (verdict.mood === "done") headlineAttrs["data-outcome"] = "met";
    var line = [d.el("h2", headlineAttrs, [text])];
    if (byOther !== null && refunded === null) line.push(this.p(byOther.note, { class: "cv-rcpt-mood", "data-recorded-by-other": "" }));
    // The Done line says only "recorded as settled" (#742, Sherlock2): "both sides say the same" read as a comparison this page never makes; the
    // agreed/met rows already show what the holder's report says.
    // "Going as agreed so far" draws no mood label: both sides have spoken, so nothing waits on anyone, and the sentence under it gives the
    // dispute window's date when there is one (#829, #869, Sherlock2's call, buzz event 1d406445). The waiting seal stays drawn (#690).
    if (verdict.mood !== null && verdict.line !== "going") line.push(this.p(w("deal.seal." + verdict.mood), { class: "cv-rcpt-mood", "data-mood": verdict.mood }));
    var ruledLine = verdict.line === "ruled_not_met" ? this.ruledLine(model, verdict) : null;
    if (ruledLine !== null) line.push(ruledLine);
    // "Going as agreed so far" says who said what under it, and until when either side can dispute.
    if (verdict.line === "going") {
      // "the payment and delivery terms": a term "as agreed" goes by its short name here.
      var said = verdict.terms.map(function (id) {
        var r = rowOf(model, id), short = "deal.term.short." + id;
        return lowerNode(self.token(word(short) !== null ? "deal.term.short" : "deal.term", id, at(r.src, "/id")));
      });
      var goingKey = "deal.top.going.sub" + (said.length === 1 ? ".one" : "") + (this.noDispute(model) ? ".nodispute" : untilNode === null ? ".nodate" : "");
      line.push(this.p(this.say(model, goingKey, { terms: this.sentenceList(said), until: untilNode }), { class: "cv-rcpt-mood", "data-going": "" }));
    }
    if (this.guestRun) line.push(this.p(w("deal.nodispute"), { class: "cv-rcpt-mood", "data-no-dispute": "" }));
    this.shopUnsignedLines(model).forEach(function (n) { line.push(n); });
    (warnings || []).forEach(function (wr) { line.push(self.p(w("trust.warning", { answer: typeof wr.text === "string" ? wr.text : wr.text.cloneNode(true) }), { class: "cv-rcpt-warn", "data-warning": wr.question })); });
    var parts = [];
    if (verdict.mood !== null) parts.push(this.seal(verdict.mood));
    parts.push(d.el("div", { class: "cv-rcpt-topline" }, line));
    return d.el("div", { class: "cv-rcpt-top", "data-surface": "top" }, parts);
  };

  // A headline about a payment where the holder's own book records none as settled and the other side's does: the headline
  // is the other side's record, and the line under it says what the holder's side holds. Null otherwise.
  P.recordedByOther = function (model, verdict) {
    if (verdict.line === "all.not_due") return this.unmatchedPayment(model);
    if (verdict.line.indexOf("paid_") !== 0 || (model.role !== "seller" && model.role !== "buyer")) return null;
    var mine = ownLegs(model);
    var settled = function (s) { return vof(s.leg).status === "settled"; };
    if (mine.some(settled)) return null;
    var want = model.role === "seller" ? "payer" : "payee";
    var theirs = model.sealed_steps.filter(function (s) { return s.leg !== null && !s.refund && vof(s.book) === "other" && vof(s.leg).leg.indexOf(want) === 0 && settled(s); });
    if (!theirs.length) return null;
    var side = "." + model.role, many = theirs.length > 1;
    var money = many ? null : this.rawMoney(theirs[0], want === "payee" ? "received" : "amount");
    var text = many ? this.say(model, "deal.top.by_other.several" + side) : this.say(model, "deal.top.by_other" + side, { amount: money !== null ? this.val(money.value, money.src, "amount") : this.dash() });
    var own = this.ownPage(model) && !drawShared ? ".own" : ".copy";
    var failed = mine.some(function (s) { return vof(s.leg).status === "failed"; });
    var note = failed ? "deal.top.by_other.failed" + own + side : "deal.top.by_other.none" + own + side + (many && own === ".own" ? ".several" : "");
    return { text: text, note: this.say(model, note) };
  };

  // A payment record this page cannot match to the offer, under what would read "Nothing is due yet" (#4458, Sherlock):
  // the buyer's record on the seller's page, settled or failed. Null otherwise (the buyer's own settled payment has a paid line).
  P.unmatchedPayment = function (model) {
    var own = this.ownPage(model) && !drawShared ? ".own" : ".copy";
    var self = this;
    var amount = function (steps) {
      var money = steps.length === 1 ? self.rawMoney(steps[0], "amount") : null;
      return money !== null ? self.val(money.value, money.src, "amount") : null;
    };
    var settled = function (s) { return vof(s.leg).status === "settled"; };
    var note = function (second) {
      var parts = [self.say(model, "deal.top.unmatched")];
      if (second !== null) parts.push(" ", self.say(model, second));
      return self.d.el("span", {}, parts);
    };
    if (model.role !== "seller") return null;
    var theirs = model.sealed_steps.filter(function (s) { return s.leg !== null && !s.refund && vof(s.book) === "other" && vof(s.leg).leg.indexOf("payer") === 0; });
    var done = theirs.filter(settled);
    if (!done.length) {
      return theirs.some(function (s) { return vof(s.leg).status === "failed"; }) ? { text: this.say(model, "deal.top.by_other.as_failed.seller"), note: note(null) } : null;
    }
    if (ownLegs(model).some(settled)) return null;
    var sum = amount(done);
    var text = sum !== null ? this.say(model, "deal.top.by_other.seller", { amount: sum }) : this.say(model, "deal.top.by_other.unread.seller");
    return { text: text, note: note("deal.top.by_other.none" + own + ".seller") };
  };

  // The one settled refund the file records, where only one side's record of it is here: the seller's own record of
  // paying it (said on the seller's page and on a shared copy), or the buyer's of receiving it (on the buyer's own page).
  // Null otherwise, and under a line that says more (a ruling, a dispute, a term called not met).
  P.refundLine = function (model, verdict) {
    if (["ruled_not_met", "in_dispute", "in_disagreement", "other_not_met"].indexOf(verdict.line) >= 0) return null;
    var self = this;
    var records = this.refundRecords(model);
    if (records !== null && records.sent.length && records.got.length) return this.refundShortfall(model, records) || this.refundNote(model);
    var paidBack = this.paidBackLine(model);
    if (paidBack !== null) return paidBack;
    var refunds = model.sealed_steps.filter(function (s) { return s.reverses && s.leg !== null && vof(s.leg).status === "settled"; });
    if (refunds.length > 1) return this.refundsLine(model, refunds);
    if (refunds.length !== 1) return null;
    var step = refunds[0], payee = vof(step.leg).leg.indexOf("payee") === 0, side = self.stepRole(model, step);
    var money = self.rawMoney(step, payee ? "received" : "amount");
    if (money === null) return null;
    var values = { amount: self.val(money.value, money.src, "amount") };
    if (!payee && side === "seller") return w("deal.top.refund.sent." + this.refundSaidTo(model), values);
    if (payee && side === "buyer") {
      var paid = ownLeg(model), settled = paid !== null && paid.status === "settled";
      if (this.ownPage(model) && !drawShared) return model.role === "buyer" ? w(settled ? "deal.top.refund.received.paid" : "deal.top.refund.received.own", values) : null;
      var back = settled ? this.refundOf(model) : null;
      return back !== null ? w(back.full ? "deal.top.refund.shared.full" : "deal.top.refund.shared.part", values) : null;
    }
    return null;
  };

  // How a headline about the seller's refund records names the two sides, by whose page reads it.
  P.refundSaidTo = function (model) {
    var reader = this.refundReader(model);
    return reader === "seller" ? "own" : reader === "buyer" ? "buyer" : "shared";
  };
  // The headline where both sides recorded and the buyer's records add up to less than the seller's. Null where either side cannot be added (two units, one reference on two records) or a receive fee is in it.
  P.refundShortfall = function (model, records) {
    var self = this;
    // "of it" only where each of the buyer's records carries the transfer reference of one of the seller's.
    if (!records.got.every(function (g) { return records.sent.some(function (s) { return sameTransfer(vof(s.leg).payment_ref, vof(g.leg).payment_ref); }); })) return null;
    var side = function (steps, member) {
      var money = steps.map(function (s) { return self.rawMoney(s, member); });
      if (money.indexOf(null) >= 0 || sameReferences(steps) !== "none") return null;
      var total = sumOf(money.map(function (m) { return m.value; }));
      if (total === null) return null;
      var node = money.length === 1 ? self.val(money[0].value, money[0].src, "amount")
        : derivedNode(self.d, "total", FORMATS.amount(total), money.map(function (m) { return m.src; }));
      return { total: total, node: node };
    };
    var fee = records.got.some(function (s) { var m = self.rawMoney(s, "received"); return m !== null && settledTotal(m, s, true) !== String(get(m.value, "value")); });
    var sent = side(records.sent, "amount"), got = side(records.got, "received");
    if (fee || sent === null || got === null || sent.total.assetCode !== got.total.assetCode || sent.total.assetScale !== got.total.assetScale || BigInt(got.total.value) >= BigInt(sent.total.value)) return null;
    return w("deal.top.refund.both." + this.refundReader(model) + (records.sent.length === 1 ? ".one" : ".several"), { sent: sent.node, received: got.node });
  };

  // Several settled refunds recorded by one side alone: the one-record line in the plural, with their total. The count
  // or the amounts, stand in for the total where the records cannot be added (two units, one transfer reference on two records).
  P.refundsLine = function (model, refunds) {
    var self = this;
    var payee = function (s) { return vof(s.leg).leg.indexOf("payee") === 0; };
    var sent = refunds.every(function (s) { return !payee(s) && self.stepRole(model, s) === "seller"; });
    if (!sent && !refunds.every(function (s) { return payee(s) && self.stepRole(model, s) === "buyer"; })) return null;
    var money = refunds.map(function (s) { return self.rawMoney(s, sent ? "amount" : "received"); });
    if (money.indexOf(null) >= 0) return null;
    var total = sumOf(money.map(function (m) { return m.value; })), same = sameReferences(refunds);
    var sum = total !== null && same === "none";
    var values = sum ? { amount: derivedNode(this.d, "total", FORMATS.amount(total), money.map(function (m) { return m.src; })) } : null;
    var count = function () { return derivedNode(self.d, "count", refunds.length, refunds.map(function (s) { return s.leg.src; })); };
    if (sent) {
      // With no total: records under one reference are counted and said so; else (two units) each amount is named.
      var tail = sum ? ".several" : same !== "none" ? "." + (same === "all" ? "same" : "some") : ".apart";
      if (values === null) values = same !== "none" ? { n: count() } : { amount: this.sentenceList(money.map(function (m) { return self.val(m.value, m.src, "amount"); })) };
      return w("deal.top.refund.sent." + this.refundSaidTo(model) + tail, values);
    }
    var tail = sum ? ".several" : ".count";
    if (values === null) values = { n: count() };
    var paid = ownLeg(model), settled = paid !== null && paid.status === "settled";
    if (this.ownPage(model) && !drawShared) return model.role === "buyer" ? w((settled ? "deal.top.refund.received.paid" : "deal.top.refund.received.own") + tail, values) : null;
    var records = settled ? this.refundRecords(model) : null;
    if (records === null) return null;
    var legs = [records.paid].concat(records.got).map(function (s) {
      var m = self.rawMoney(s, payee(s) ? "received" : "amount");
      var v = m === null ? null : payee(s) ? settledTotal(m, s, true) : String(get(m.value, "value"));
      return v === null ? null : { assetCode: get(m.value, "assetCode"), assetScale: get(m.value, "assetScale"), value: v };
    });
    var back = legs.indexOf(null) >= 0 ? null : sumOf(legs.slice(1));
    // All of the payment only where every record the total adds is one of this payment's.
    var full = sum && back !== null && records.got.length === refunds.length && back.assetCode === legs[0].assetCode && back.assetScale === legs[0].assetScale && String(back.value) === legs[0].value;
    return w("deal.top.refund.shared." + (full ? "full" : "part") + tail, values);
  };

  // Money the deal has the seller pay the buyer (a cashback row, #3457): who pays whom by the deal, then whose record of
  // it this file holds. The buyer records receiving it, the seller paying it; with no settled record of either, nothing
  // is recorded as paid. Nothing is said where the copy does not say which side its records are from.
  P.sellerOwedLines = function (model) {
    if (model.rows_state !== "listed" || (model.role !== "buyer" && model.role !== "seller")) return [];
    var self = this, d = this.d, own_ = this.ownPage(model);
    var owed = model.rows.filter(function (r) { return r.owed_by === "seller" && r.owed.amount_minor !== null && r.owed.currency !== null; });
    var sameSum = function (a, b) { return a.owed.amount_minor === b.owed.amount_minor && a.owed.currency === b.owed.currency; };
    return owed.map(function (row) {
      var amount = self.val(row.owed, at(row.src, "/owed"), "owed");
      var whose = own_ ? model.role : "shared";
      var parts = [w("deal.seller_owes." + whose + (row.id === "cashback" ? ".cashback" : ""), { amount: amount })];
      // Two rows of one sum: a record of that sum cannot be told to be for either, so neither says who recorded what.
      if (owed.filter(function (other) { return sameSum(row, other); }).length === 1) {
        var said = {};
        model.sealed_steps.forEach(function (step) {
          var leg = step.leg !== null && !step.refund ? vof(step.leg) : null;
          if (leg === null || leg.status !== "settled") return;
          var side = self.stepRole(model, step), payee = leg.leg.indexOf("payee") === 0;
          // Money from the seller: the buyer's record of receiving it, or the seller's of paying it.
          if (side === null || payee !== (side === "buyer")) return;
          var money = self.rawMoney(step, payee ? "received" : "amount");
          if (money === null || settledTotal(money, step, payee) !== String(row.owed.amount_minor) || !sameUnit(money, row.owed)) return;
          // Each sentence says the amount of its own record (a payee's is net of its fee).
          if (!said[side]) said[side] = money;
        });
        ["buyer", "seller"].forEach(function (side) {
          if (said[side]) parts.push(w("deal.seller_owes.recorded." + side + (own_ && model.role === side ? ".own" : ""), { amount: self.val(said[side].value, said[side].src, "amount") }));
        });
        if (!said.buyer && !said.seller) parts.push(w("deal.seller_owes.nothing"));
      }
      var line = [];
      parts.forEach(function (p, i) { if (i) line.push(" "); line.push(p); });
      return d.el("p", { class: "cv-rcpt-sub", "data-seller-owes": row.id }, line);
    });
  };

  // What is left of the one sum the buyer owes where the one payment the page's own side recorded as settled is smaller
  // (#3457): null for none, for several payments (the copy cannot tell them apart) and for another unit or scale.
  P.balanceLine = function (model) {
    if (model.rows_state !== "listed") return null;
    var owed = model.rows.filter(function (r) { return r.owed_by === "buyer" && r.owed.amount_minor !== null && r.owed.currency !== null; });
    var legs = ownLegs(model).filter(function (s) { return vof(s.leg).status === "settled"; });
    if (owed.length !== 1 || legs.length !== 1) return null;
    var row = owed[0];
    if (model.settled || ["not_due", "no_statement", "waiting"].indexOf(row.status) < 0) return null;
    var money = this.rawMoney(legs[0], vof(legs[0].leg).leg.indexOf("payee") === 0 ? "received" : "amount");
    if (money === null || !sameUnit(money, row.owed)) return null;
    if (settledTotal(money, legs[0], vof(legs[0].leg).leg.indexOf("payee") === 0) !== String(get(money.value, "value"))) return null;
    var paid = Number(get(money.value, "value")), left = row.owed.amount_minor - paid;
    if (!(paid > 0 && left > 0)) return null;
    var text = FORMATS.owed({ amount_minor: left, currency: row.owed.currency });
    var amount = derivedNode(this.d, "spent", text, [at(row.src, "/owed/amount_minor"), at(money.src, "/value"), at(row.src, "/owed/currency")]);
    return { row: row.id, line: w("deal.tile.balance", { amount: amount }) };
  };

  // The buyer's one settled record of paying money back to the seller: who recorded paying it, then what the file holds of
  // the seller receiving it (the seller's own record is said only on the seller's own page). Null otherwise.
  // True where the two records are of one payment: the same record, or two books' records of one payment reference.
  function onePayment(model, id, step) {
    if (id === null || step === null) return false;
    if (step.record === id) return true;
    var other = model.sealed_steps.find(function (s) { return s.record === id; });
    var a = other && other.leg !== null ? vof(other.leg).payment_ref : null, b = step.leg !== null ? vof(step.leg).payment_ref : null;
    return a !== null && b !== null && a.value !== "" && a.type === b.type && a.value === b.value;
  }
  // True where two references of one kind name different transfers, by the whole reference as the payment check
  // compares it (an eip155 x402 transaction's value in lowercase). A kind not given, cash, or an empty value says nothing.
  function otherTransfer(a, b) {
    if (a === null || b === null || a.type === "" || a.type !== b.type || a.type === CASH_REF || a.value === "" || b.value === "") return false;
    var id = function (r) {
      var q = r.qualifiers || {};
      var value = r.type === "x402.transaction" && /^eip155:/.test(q.network || "") ? r.value.toLowerCase() : r.value;
      return JSON.stringify([value, q]);
    };
    return id(a) !== id(b);
  }
  // True where both references are given and name one transfer. No kind, no value, or cash, says nothing.
  function sameTransfer(a, b) {
    return a !== null && b !== null && a.type !== "" && a.type !== CASH_REF && a.value !== "" && b.value !== "" && a.type === b.type && !otherTransfer(a, b);
  }
  // Which records name the same transfer as another: "none", "all" (every pair) or "some".
  function sameReferences(steps) {
    var same = 0, pairs = 0;
    steps.forEach(function (s, i) {
      steps.slice(i + 1).forEach(function (t) {
        pairs++;
        if (sameTransfer(vof(s.leg).payment_ref, vof(t.leg).payment_ref)) same++;
      });
    });
    return same === 0 ? "none" : same === pairs ? "all" : "some";
  }
  // The total of money values of one asset and scale; null for two units or a value that is not a whole number.
  function sumOf(values) {
    var code = get(values[0], "assetCode"), scale = get(values[0], "assetScale"), sum = BigInt(0);
    for (var i = 0; i < values.length; i++) {
      var v = String(get(values[i], "value"));
      if (get(values[i], "assetCode") !== code || get(values[i], "assetScale") !== scale || !/^[0-9]+$/.test(v)) return null;
      sum += BigInt(v);
    }
    return { assetCode: code, assetScale: scale, value: String(sum) };
  }
  function reversedOf(step) { return step.reversed ? step.reversed.record : null; }
  function sameTarget(a, b) { return !!(a.reversed && b.reversed && a.reversed.digest !== null && a.reversed.digest === b.reversed.digest); }
  // What a record of money settles, as an integer string: the amount, and for a payee's record the receive fee with it
  // (x-deal-v1 PROFILE). Null where the fee is in another unit or scale.
  function settledTotal(money, step, payee) {
    var value = String(get(money.value, "value"));
    var fee = payee && own(step.money, "receive_fee") ? step.money.receive_fee.value : null;
    if (fee === null || String(get(fee, "value")) === "0") return value;
    if (get(fee, "assetCode") !== get(money.value, "assetCode") || get(fee, "assetScale") !== get(money.value, "assetScale") || !/^[0-9]+$/.test(value + String(get(fee, "value")))) return null;
    return String(BigInt(value) + BigInt(String(get(fee, "value"))));
  }
  P.paidBackLine = function (model) {
    var self = this;
    var refunds = model.sealed_steps.filter(function (s) { return s.reverses && s.leg !== null && vof(s.leg).status === "settled"; });
    var sent = refunds.filter(function (s) { return vof(s.leg).leg.indexOf("payee") !== 0 && self.stepRole(model, s) === "buyer"; });
    var received = refunds.filter(function (s) { return vof(s.leg).leg.indexOf("payee") === 0 && self.stepRole(model, s) === "seller"; });
    if (sent.length !== 1 || refunds.length !== sent.length + received.length || received.length > 1) return null;
    // The seller's record is of this return only where both reverse one payment.
    if (received.length && !sameTarget(sent[0], received[0]) && !onePayment(model, reversedOf(sent[0]), model.sealed_steps.find(function (s) { return s.record === reversedOf(received[0]); }) || null)) return null;
    var money = this.rawMoney(sent[0], "amount");
    if (money === null) return null;
    // The seller's record is this money's receipt only where the two settle one amount.
    if (received.length) {
      var got = this.rawMoney(received[0], "received");
      if (got === null || get(got.value, "assetCode") !== get(money.value, "assetCode") || get(got.value, "assetScale") !== get(money.value, "assetScale") || settledTotal(got, received[0], true) !== String(get(money.value, "value"))) return null;
    }
    var mine = this.ownPage(model) && !drawShared;
    var parts = [w(mine && model.role === "buyer" ? "deal.top.paid_back.own" : "deal.top.paid_back", { amount: this.val(money.value, money.src, "amount") })];
    if (!received.length) parts.push(" ", w("deal.top.paid_back.no_receipt"));
    else if (mine && model.role === "seller") {
      // Two references of one kind that differ (#3457): no claim of receipt and none of fault; both are shown.
      var refs = [sent[0], received[0]].map(function (s) { return vof(s.leg).payment_ref; });
      if (!otherTransfer(refs[0], refs[1])) {
        // The seller's amount is its own record's: net of a receive fee.
        var mineGot = this.rawMoney(received[0], "received");
        parts.push(" ", w("deal.top.paid_back.received.own", { amount: this.val(mineGot.value, mineGot.src, "amount") }));
      }
      else {
        parts.push(" ", w("deal.top.paid_back.two_transfers"));
        [sent[0], received[0]].forEach(function (s, i) {
          var src = vof(s.leg) && s.leg.src, ref = refs[i];
          var said = [self.val(ref.type, at(src, "/payment_ref/type")), " ", self.val(ref.value, at(src, "/payment_ref/value"))];
          Object.keys(ref.qualifiers || {}).forEach(function (k) { said.push(" ", self.val(ref.qualifiers[k], at(src, "/payment_ref/" + k))); });
          parts.push(i ? " · " : " ", self.d.el("span", { class: "cv-mono" }, said));
        });
      }
    }
    return this.d.el("span", { "data-paid-back": "" }, parts);
  };
  // The one settled payment of the page's side and the one settled refund that gives it back (#3457), and whether it
  // gives all of it back; null otherwise.
  P.refundOf = function (model, among) {
    var legs = ownLegs(model).filter(function (s) { return vof(s.leg).status === "settled"; });
    var refunds = (among || model.sealed_steps).filter(function (s) { return s.reverses && s.leg !== null && vof(s.leg).status === "settled"; });
    if (legs.length !== 1 || refunds.length !== 1 || !onePayment(model, reversedOf(refunds[0]), legs[0])) return null;
    var side = function (step) { return vof(step.leg).leg.indexOf("payee") === 0 ? "received" : "amount"; };
    var paid = this.rawMoney(legs[0], side(legs[0])), money = this.rawMoney(refunds[0], side(refunds[0]));
    if (paid === null || money === null) return null;
    // All of it means what each record settles, a payee's with its receive fee (#3502): a refund of the net alone is a part.
    var total = function (m, step) { return side(step) === "received" ? settledTotal(m, step, true) : String(get(m.value, "value")); };
    var same = get(money.value, "assetCode") === get(paid.value, "assetCode") && get(money.value, "assetScale") === get(paid.value, "assetScale");
    var all = total(paid, legs[0]);
    return { full: same && all !== null && total(money, refunds[0]) === all, money: money };
  };
  // What the copy holds of refunds of the page's one settled payment: the seller's records of refunding (`sent`) and
  // the buyer's of receiving (`got`). Null with no such record, or where the copy does not say whose a record is.
  P.refundRecords = function (model) {
    var self = this;
    var legs = ownLegs(model).filter(function (s) { return vof(s.leg).status === "settled"; });
    if (legs.length !== 1) return null;
    var refunds = model.sealed_steps.filter(function (s) { return s.reverses && s.leg !== null && vof(s.leg).status === "settled" && onePayment(model, reversedOf(s), legs[0]); });
    var payee = function (s) { return vof(s.leg).leg.indexOf("payee") === 0; };
    var sent = refunds.filter(function (s) { return !payee(s) && self.stepRole(model, s) === "seller"; });
    var got = refunds.filter(function (s) { return payee(s) && self.stepRole(model, s) === "buyer"; });
    if (!refunds.length || sent.length + got.length !== refunds.length) return null;
    return { paid: legs[0], sent: sent, got: got };
  };
  // Whose page reads a refund sentence: "you" is said only to a side on its own page.
  P.refundReader = function (model) {
    return this.ownPage(model) && !drawShared && (model.role === "buyer" || model.role === "seller") ? model.role : "shared";
  };
  // Under the amount, and in the headline where both sides recorded it: each record is its side's statement.
  P.refundNote = function (model) {
    var self = this, records = this.refundRecords(model);
    if (records === null) return null;
    var payee = function (s) { return vof(s.leg).leg.indexOf("payee") === 0; };
    // What each record says, and what it settles (a payee's with its receive fee, #3502).
    var read = function (step) {
      var money = self.rawMoney(step, payee(step) ? "received" : "amount");
      if (money === null) return null;
      return { money: money, total: payee(step) ? settledTotal(money, step, true) : String(get(money.value, "value")) };
    };
    var paid = read(records.paid), out = records.sent.map(read), back = records.got.map(read);
    if (paid === null || out.concat(back).indexOf(null) >= 0) return null;
    var unit = function (a, b) { return get(a.money.value, "assetCode") === get(b.money.value, "assetCode") && get(a.money.value, "assetScale") === get(b.money.value, "assetScale"); };
    var size = function (r) { return paid.total !== null && r.total === paid.total && unit(r, paid) ? "full" : "part"; };
    var say = function (r) { return self.val(r.money.value, r.money.src, "amount"); };
    // Several records of one side are each said, never added up.
    var each = function (list) { return list.length === 1 ? say(list[0]) : self.sentenceList(list.map(say)); };
    var reader = this.refundReader(model);
    var key = "deal.card.payment.refund.";
    if (out.length && back.length) {
      if (out.length === 1 && back.length === 1) {
        // One figure for both only where the two records state it, of one transfer; with one figure under two transfer
        // references the sentence says so, and with two figures (a receive fee too) each is said.
        var same = unit(out[0], back[0]) && String(get(out[0].money.value, "value")) === String(get(back[0].money.value, "value"));
        var apart = otherTransfer(vof(records.sent[0].leg).payment_ref, vof(records.got[0].leg).payment_ref);
        if (same && !apart) return w(key + "both." + reader + "." + size(out[0]), { amount: say(out[0]) });
        if (same) return w(key + "other_reference." + reader, { sent: say(out[0]), received: say(back[0]) });
      }
      return w(key + "differ." + reader, { sent: each(out), received: each(back) });
    }
    if (back.length) return w(key + "got." + (reader === "buyer" ? "own" : "other") + "." + (back.length === 1 ? size(back[0]) : "part"), { amount: each(back) });
    // The closing line drawn beside this one says the page checks no payment proof (paymentNote: a refund record rules
    // its cash lines out), so this one does not repeat it.
    return w(key + "sent." + reader + "." + (out.length === 1 ? size(out[0]) : "several"), { amount: each(out) });
  };
  // The row the seller owes that a settled record of money from the seller is of, where one row has that sum.
  P.sellerOwedRow = function (model, step) {
    var leg = vof(step.leg);
    if (leg === null || step.refund || leg.status !== "settled" || model.rows_state !== "listed") return null;
    var side = this.stepRole(model, step), payee = leg.leg.indexOf("payee") === 0;
    if (side === null || payee !== (side === "buyer")) return null;
    var money = this.rawMoney(step, payee ? "received" : "amount");
    if (money === null) return null;
    var total = settledTotal(money, step, payee);
    var rows = model.rows.filter(function (r) { return r.owed_by === "seller" && String(r.owed.amount_minor) === total && sameUnit(money, r.owed); });
    return rows.length === 1 ? rows[0] : null;
  };

  // The seller's own statement that a term was not met: exactly one shown record, else the page cannot say which one speaks
  // (null). `count` is its count node ("150 of 200"), only from a partial delivery of the delivery term
  // ("partial:<what>_<n>_of_<m>" in the record's `observed` field), else null: any other observation says only "not met".
  P.theirNotMet = function (model, term) {
    var theirs = model.sealed_steps.filter(function (s) {
      return s.shown && vof(s.book) === "other" && (vof(s.statements) || []).some(function (st) { return st.row === term && st.value === "not_met"; });
    });
    if (theirs.length !== 1) return null;
    var observed = theirs[0].observed !== null ? vof(theirs[0].observed) : null;
    var counted = term === "delivered" && observed !== null && /^partial:.*_(\d+)_of_(\d+)$/.test(observed);
    return { count: counted ? this.val(observed, theirs[0].observed.src, "observed") : null };
  };

  // Under a "not met" ruling on a buyer's own copy: what the seller's own record said, and that the ruling records it and moves no
  // money (Sherlock2, #682). A record with no count says the term was not met, and with no such statement of the seller's nothing
  // is said. A ruling that orders a remedy draws no line: "it doesn't move money" would not be true.
  P.ruledLine = function (model, verdict) {
    if (!(this.mode(model) === "keep" && model.role === "buyer")) return null;
    var row = rowOf(model, verdict.term);
    if (row === null || (row.remedy !== null && row.remedy !== "none")) return null;
    var theirs = this.theirNotMet(model, verdict.term);
    if (theirs === null) return null;
    var named = model.seller !== null;
    var values = {};
    if (named) values.name = this.val(model.seller.name.value, model.seller.name.src, "text");
    var key = "deal.top.ruled.line" + (theirs.count !== null ? ".count" : "") + (named ? ".named" : "");
    if (theirs.count !== null) values.count = theirs.count;
    else values.term = this.termWord(verdict.term, at(row.src, "/id"));
    return this.p(w(key, values), { class: "cv-rcpt-mood", "data-ruled-line": theirs.count !== null ? "count" : "not_met" });
  };

  // The status card: "Settled" under the Done seal, else the ruling when a term is ruled, else the terms' one shared status, else the start state.
  P.statusWord = function (model, verdict) {
    if (verdict.mood === "done") return w("deal.card.status.done");
    var rows = model.rows_state === "listed" ? model.rows : [];
    // A deal with a ruled term says the ruling, never the agreement's start state (#538; Words: "ruled not met"). Any
    // ruling of not met says so; "met" only when every ruled term's ruling is met; otherwise just "Ruled".
    var ruled = rows.filter(hasRuling);
    if (ruled.length) {
      var prov = ruled.some(function (r) { return !rowRulingFinal(model, r); }) ? ".provisional" : "";
      if (ruled.some(function (r) { return r.ruling !== null && r.ruling.value === "not_met"; })) return w("deal.card.status.ruled_not_met" + prov);
      if (ruled.every(function (r) { return r.ruling !== null && r.ruling.value === "met"; })) return w("deal.card.status.ruled_met" + prov);
      if (prov) return w("deal.status.ruled_provisional");
      return this.token("deal.status", "ruled", at(ruled[0].src, "/status"));
    }
    var first = rows.length ? shownStatus(model, rows[0]) : null;
    if (first !== null && vof(model.agreement).state === "started" && rows.every(function (r) { return shownStatus(model, r) === first; })) return this.statusLabel(model, rows[0]);
    // Else the agreement's own state, labelled as that, never "Started" as the deal's status beside a ruled term.
    return this.agreementState(model);
  };


  // The checkpoint answer (what the RECORDED stamp said before #481 dropped it as a stamp): the first trust
  // answer reads it (#448).
  P.recordedState = function (model) {
    var d = this.d, S = model.sources;
    var checks = model.checks;
    var checkpoint = checks !== null && own(checks, "checkpoint") ? checks.checkpoint.status : null;
    if (checkpoint === null) return { state: "not_checked" };
    if (checkpoint === "fail") return { state: "failed" };
    if (checkpoint !== "pass") return { state: "open" };
    var leaves = mmrLeaves(model.checkpoint_size), size = model.rests_on.own_size;
    return leaves !== null && size !== null && leaves < size
      ? { state: "partial", k: derivedNode(d, "leaves", leaves, [S.checkpoint_size]), n: this.val(size, S.own_size) } : { state: "filled" };
  };
  // BOTH SIDES SIGNED: the other side's signed agreement, carried in this copy, as the verifier reported it
  // (assurance.counterparty_half). It covers their agreement only; null means no such check was carried.
  P.bothSides = function (model) {
    var half = model.counterparty_half;
    if (model.counterparty_half_page === "fail" || half === "failed") return { state: "failed" };
    // The page's own answer wins over capsulectl's pass: it did not check the half's checkpoint (#1407).
    if (model.counterparty_half_page === "checkpoint_not_checked") return { state: "not_checked" };
    if (half === "verified") return { state: "filled" };
    return { state: model.checks === null ? "not_checked" : "open" };
  };
  // The check's state as the page may draw it (#701): "passed" only where capsulectl reported the half verified AND this page's own
  // check of the half the copy carries passed; capsulectl's answer alone stays "reported"; a failure on either side is "failed"
  // (a page failure is never softened to reported); no answer is "not_checked".
  // Whether this copy carries the other side's signed agreement: their half, its step, or a check made of it (a check is
  // reported only for a half the copy carries). Without it nothing says both sides signed (#4394).
  P.otherSignedCarried = function (model) {
    return model.counterparty_half_carried || model.counterparty_half !== null || model.counterparty_half_page !== null || (Array.isArray(model.sealed_steps) && model.sealed_steps.some(function (s) { return vof(s.kind) === "agree" && vof(s.book) === "other"; }));
  };
  P.halfState = function (model) {
    var half = model.counterparty_half;
    if (model.counterparty_half_page === "fail" || half === "failed") return "failed";
    if (model.counterparty_half_page === "checkpoint_not_checked") return "not_checked";
    if (half === "verified") return model.counterparty_half_page === "pass" ? "passed" : "reported";
    return "not_checked";
  };
  // COUNTERSIGNED (#382 item 14): filled only for a countersignature from a resolved signer that this page
  // verified, over this very bundle or over the countersigned copy the page carries (#456; AAC's
  // classification, carried by the runtime); a producer's own, an unlisted signer's or a failed one never
  // fills it, nor does the other side's verified half.
  P.countersigned = function (model) {
    // The countersigned copy the page carries, checked by the page itself (#456): it verifies, a
    // countersignature on it resolves, and its records 1 to k are this copy's records 1 to k. It
    // decides the stamp even when a countersignature on this very bundle failed: the copy is the
    // signed one the page checked (Sherlock2 on #457). Unless the signer's directory row lists it as
    // independent of both parties, the line says the row does not (u649).
    var S = model.sources;
    var copy = model.countersigned_copy;
    var copyAt = copy ? stepTime(null, copy.at) : null;
    if (copy && copyAt !== null && validUtcTime(copyAt)) {
      var through = copy.k < copy.n ? "partial_copy" : "filled_copy";
      return { state: copy.k < copy.n ? "partial" : "filled", words: copy.independent ? through : through + "_not_listed", independent: copy.independent === true, signer: this.val(copy.name, at(S.countersigned_copy, "/name")),
        at: copyAt, at_src: at(S.countersigned_copy, "/at"), k: this.val(copy.k, at(S.countersigned_copy, "/k")), n: this.val(copy.n, at(S.countersigned_copy, "/n")) };
    }
    var list = model.countersigned;
    if (list === null) return model.countersignatures.length ? { state: "not_checked" } : { state: "open" };
    var given = list.filter(function (c) { return c.kind !== "none"; });
    if (!given.length) return { state: "open" };
    // AAC's classifier keeps the signer's own time, fractions of a second included; the page says it to the second.
    var secondOf = function (t) { var s = t !== null ? stepTime(null, t) : null; return s !== null && validUtcTime(s) ? s : null; };
    var resolved = given.find(function (c) { return c.kind === "resolved" && c.name !== null && secondOf(c.at) !== null; });
    if (resolved) {
      var i = list.indexOf(resolved);
      return { state: "filled", independent: null, signer: this.val(resolved.name, at(S.countersigned, "/" + i + "/name")), at: secondOf(resolved.at), at_src: at(S.countersigned, "/" + i + "/at") };
    }
    if (given.some(function (c) { return c.kind === "invalid"; })) return { state: "failed" };
    if (given.some(function (c) { return c.kind === "not_independent"; })) return { state: "self" };
    if (given.some(function (c) { return c.kind === "unresolved_signer"; })) return { state: "unresolved" };
    return { state: "not_checked" };
  };
  // The leaves an MMR of `size` nodes holds (size = 2L - popcount(L)), or null when no L gives it.
  function mmrLeaves(size) {
    if (size === null || size < 0) return null;
    for (var l = 0; l <= size; l++) {
      var ones = 0, x = l;
      while (x) { ones += x & 1; x >>>= 1; }
      if (2 * l - ones === size) return l;
    }
    return null;
  }
  // TIME-STAMPED and the proof panel's "Witness time stamp" row, one decision: capsulectl's check of
  // the holder's own book, on the holder's own page only (a shared copy never shows the holder's time).
  P.timeStamp = function (model) {
    // An audit copy withholds witness evidence by its audience (u219): said as left out, never as not time-stamped.
    if (model.audience === "audit") return { state: "not_checked", words: "audit" };
    if (!this.ownPage(model)) return { state: "not_checked" };
    var book = model.book_witnessed;
    if (book === null) return { state: "not_checked" };
    var S = model.sources;
    if (book.status === "verified") {
      // Unless the witness's directory entry, as the page read it, lists it as independent of both parties, the
      // line says it does not (#508, as the countersigned copy's does under u650); with no entry read, nothing.
      // Through the host's log (#1462): the witness registered the host's log, not this book, and no witness checked the
      // holder's log for forks; capsulectl's own words for how, the fork check and what a prefix-only receipt covers follow.
      var host = book.via !== null && book.via !== undefined ? "_host" : "";
      return { state: "filled", words: "filled_checked" + host + (book.independent === false ? "_not_listed" : ""), at: book.at, at_src: at(S.book_witness, "/at"), witness: this.witnessMention(book, at(S.book_witness, "/witness")),
        via: host !== "" ? book.via : null, via_src: at(S.book_witness, "/via"), fork: book.forkDetection || null, fork_src: at(S.book_witness, "/fork_detection"), bounds: book.atBounds || null, bounds_src: at(S.book_witness, "/at_bounds") };
    }
    // A withheld answer on the x-deal-v1 page: capsulectl made the check and says it was withheld, with its reason where it
    // gives one (#1463); the page did not check it. Said apart from a report with no witnessed member ("not checked here").
    if (book.status === "withheld" && book.reported === true)
      return { state: "open", words: "open_checked" + (book.witness !== null ? "_named" + (book.independent === false ? "_not_listed" : "") : "") + (book.reason !== null ? "" : "_no_reason"), witness: book.witness !== null ? this.witnessMention(book, at(S.book_witness, "/witness")) : undefined, reason: book.reason, reason_src: at(S.book_witness, "/reason") };
    var state = book.status === "failed" ? "failed" : "open";
    // A failed or withheld time stamp names its witness where capsulectl names it, and says the same of its
    // directory entry.
    if (book.witness !== null) return { state: state, words: state + (book.independent === false ? "_named_not_listed" : "_named"), witness: this.witnessMention(book, at(S.book_witness, "/witness")) };
    return { state: state };
  };

  // "What happened, step by step": one row per record the copy carries, each opening to what it records.
  // A term by its name in words, lower-cased mid-sentence ("Final ruling on delivery"); null when the record names none.
  function lowerFirst(text) { return typeof text === "string" && text ? text.charAt(0).toLowerCase() + text.slice(1) : text; }
  P.termWord = function (id, src) { return id === null ? null : lowerNode(this.token("deal.term", id, src)); };
  // A line about a step, in the voice of the book it is in: the holder's (say: "You", or "The holder" when shown to
  // others) or the other side's (".other").
  // The role of the side whose book a step is in; null where the copy does not say which side the holder is.
  P.stepRole = function (model, step) {
    var book = vof(step.book);
    if (model.role !== "seller" && model.role !== "buyer") return null;
    if (book === "holder") return model.role;
    return book === "other" ? (model.role === "buyer" ? "seller" : "buyer") : null;
  };
  P.stepSay = function (model, step, key, values) {
    if (vof(step.book) !== "other") return this.say(model, key, values);
    var role = adjudicatorRole(model, "other");
    return w(role !== null && own(WORDS, key + ".adjudicator." + role) ? key + ".adjudicator." + role : key + ".other", values);
  };
  // ---- what the holder was told beside the deal's records (x-deal-notices/v0, actionstate#3640) --------------------
  //
  // The holder's own page alone carries it: an adjudicator's signed refusal of a dispute (deal/go/internal/deal/
  // REFUSAL-NOTICE.md) and the other side's challenges as received. Neither is a record of the holder's book. A refusal
  // is drawn only when this page verified its signature under the adjudicator key the agreement names. A challenge's
  // record signature was checked when it was received; this page checks that its words are the record's, that the other
  // side's key signed for it and that it names a ruling in this copy. What does not pass is not drawn.
  var NOTICES_EXTENSION = "x-deal-notices/v0";
  var REFUSAL_DOMAIN = "x-deal-v1/adjudicator-refusal/v1\n";
  // Each reason code's signed note, the one sentence a notice of that reason carries.
  var REFUSAL_NOTES = {
    not_a_case: "refused; no ruling will be made on this dispute; a new dispute may be filed",
    rules_unavailable: "refused; no ruling will be made on this dispute; the rules the agreement names are not published",
  };
  var REFUSAL_MEMBERS = ["ruling", "adjudicator", "case_log", "dispute", "row", "keys", "reason", "refused_at", "note"];

  // The bytes the adjudicator signs: the domain line, then the JCS form of the notice without its signature; null when
  // the notice has no JCS form.
  function refusalText(notice) {
    var unsigned = {};
    Object.keys(notice).forEach(function (k) { if (k !== "signature") unsigned[k] = notice[k]; });
    try {
      return REFUSAL_DOMAIN + jcs(unsigned);
    } catch (e) {
      if (e instanceof NotCanonical) return null;
      throw e;
    }
  }

  // The members a notice and its keys hold, each and no other (the receiver's own rule).
  function exactly(value, names) {
    return isMap(value) && Object.keys(value).length === names.length && names.every(function (k) { return own(value, k); });
  }

  // The log id of the case book of one deal and adjudicator (xdealv1.CaseLogID).
  function caseLogID(offerDigest, adjudicator) {
    return "case/" + sha256Hex(utf8("x-deal-v1/case-log\u0000" + offerDigest + "\u0000" + adjudicator + "\u0000")).slice(0, 32);
  }

  function ed25519Verifies(key, signature, text) {
    var subtle = typeof globalThis !== "undefined" && globalThis.crypto ? globalThis.crypto.subtle : undefined;
    if (!subtle || text === null || !HEX64.test(key) || !/^[0-9a-fA-F]{128}$/.test(signature)) return Promise.resolve(false);
    return subtle.importKey("raw", hexBytes(key), { name: "Ed25519" }, false, ["verify"]).then(function (k) {
      return subtle.verify({ name: "Ed25519" }, k, hexBytes(signature), new TextEncoder().encode(text));
    }).then(function (ok) { return ok === true; }, function () { return false; });
  }

  // A book pair whose payload is the one its record commits to, or null.
  function boundPayload(pair) {
    var header = attestedHeader(get(pair, "record"), get(pair, "header")), payload = get(pair, "payload");
    if (header === null || !isMap(payload)) return null;
    var digest = recordDigest(payload);
    return digest !== null && digest === str(seq(get(header, "payload_commitments"))[0]) ? payload : null;
  }

  function readNotices(context, model, notices) {
    var agreement = get(map(get(map(get(map(get(map(context).bundle, "extensions")), EXTENSION_V1)), "book")), "agreement");
    var agreed = map(boundPayload(agreement)), terms = map(get(agreed, "body"));
    var deal = str(get(map(get(agreed, EXTENSION_V1)), "deal_id")), offer = str(get(map(get(terms, "offer")), "digest"));
    var adjudicator = str(get(map(get(terms, "adjudicator")), "key_id"));
    var holder = str(get(get(agreement, "record"), "key_id")), other = str(get(terms, "counterparty_key"));
    var out = { refused: [], challenged: [] };
    if (adjudicator === null || holder === null || other === null) return Promise.resolve(out);
    // Each ruling in the copy by its record digest, with the term it is on.
    var rulings = model.sealed_steps.filter(function (s) { return vof(s.ruling) !== null; }).map(function (s) { return { digest: s.payload_digest, row: vof(s.ruling).row }; })
      .concat((model.rows || []).filter(function (r) { return r.ruling !== null; }).map(function (r) { return { digest: r.ruling.digest, row: r.id }; }))
      .filter(function (r) { return typeof r.digest === "string"; });
    var challenged = deal === null ? [] : seq(get(notices, "challenges")).map(function (pair) {
      var payload = map(boundPayload(pair)), block = map(get(payload, EXTENSION_V1)), body = map(get(payload, "body"));
      if (str(get(block, "record_type")) !== "dispute" || str(get(block, "deal_id")) !== deal ||
        str(get(body, "kind")) !== "challenge" || str(get(get(pair, "record"), "key_id")) !== other) return null;
      var named = str(get(map(get(body, "ruling")), "digest"));
      var ruling = rulings.find(function (r) { return r.digest === named; });
      return ruling === undefined ? null : ruling.row;
    });
    out.challenged = (model.rows || []).filter(function (r) { return challenged.indexOf(r.id) >= 0; }).map(function (r) { return { id: r.id, src: r.src }; });
    // The keys by the side each party took.
    var mine = model.role === "seller" ? "seller" : "buyer", theirs = mine === "seller" ? "buyer" : "seller";
    var refusals = offer === null || model.role === null ? [] : seq(get(notices, "refusals")).filter(function (n) {
      if (!exactly(n, REFUSAL_MEMBERS.concat("signature")) || !exactly(get(n, "keys"), ["buyer", "seller"])) return false;
      var reason = str(get(n, "reason")), row = str(get(n, "row"));
      // The dispute it names, where this copy holds it, is on the row it names.
      var disputed = model.sealed_steps.filter(function (s) { return vof(s.dispute) !== null && s.payload_digest === str(get(n, "dispute")); });
      return str(get(n, "ruling")) === "refused" && own(REFUSAL_NOTES, reason) && str(get(n, "note")) === REFUSAL_NOTES[reason] &&
        str(get(n, "adjudicator")) === adjudicator && str(get(n, "case_log")) === caseLogID(offer, adjudicator) &&
        str(get(get(n, "keys"), mine)) === holder && str(get(get(n, "keys"), theirs)) === other &&
        (model.rows || []).some(function (r) { return r.id === row; }) &&
        disputed.every(function (s) { return vof(s.dispute).row === row; });
    });
    return Promise.all(refusals.map(function (n) {
      return ed25519Verifies(adjudicator, str(get(n, "signature")) || "", refusalText(n));
    })).then(function (verified) {
      out.refused = Object.keys(REFUSAL_NOTES).filter(function (reason) {
        return refusals.some(function (n, i) { return verified[i] && str(get(n, "reason")) === reason; });
      });
      return out;
    });
  }

  // A record's own Capsule id, where the copy holds it.
  function idSrc(id) { return inRecord(id, "/record/capsule_id"); }
  P.stepTitle = function (model, step) {
    if (!step.shown) return w(step.altered ? "deal.step.altered" : "deal.step.withheld");
    var kind = vof(step.kind), leg = vof(step.leg), self = this;
    // A shop that signed nothing agreed to nothing (Sherlock, Buzz 093ddb09); nor has a shop whose half this copy does not carry.
    if (kind === "agree") return w(model.shop_unsigned || this.bothSides(model).state !== "filled" ? "deal.step.agree.recorded" : "deal.step.agree");
    if (kind === "settle" && leg !== null) {
      var payee = leg.leg.indexOf("payee") === 0;
      var money = this.rawMoney(step, payee ? "received" : "amount");
      var amount = money !== null ? this.val(money.value, money.src, "amount") : this.dash();
      var status = this.val(leg.status, at(leg.src, "/status"));
      var side = this.stepRole(model, step), mine = this.ownPage(model) && vof(step.book) === "holder";
      if (step.refund) {
        // A cash refund the buyer recorded as received (#3433): their own statement, "You" on their own page.
        var from = leg.cash && leg.status === "settled" ? cashSide(model, step, this.ownPage(model)) : null;
        var whose = from === ".own" && model.role === "buyer" ? ".own" : from === ".buyer" ? ".buyer" : null;
        if (whose !== null) return w("deal.step.settle.refund.cash" + whose, { amount: amount });
        // The words name who recorded the refund; a pending or failed one keeps the line that states its status (#3457).
        if (step.reverses && leg.status === "settled" && side !== null) {
          var sent = payee ? "received" : "sent";
          // The buyer's own record of sending money back says who it went to: the seller.
          var whose = !mine ? "." + side : !payee && side === "buyer" ? ".own.buyer" : ".own";
          return w("deal.step.refund." + sent + whose, { amount: amount });
        }
        return w("deal.step.settle.refund", { amount: amount, status: status });
      }
      // Money the seller pays by the deal is never worded as a payment for the purchase (#3476).
      var owedRow = this.sellerOwedRow(model, step);
      if (owedRow !== null) {
        // A cashback in cash says so (#3433), whichever side's record of it this is.
        var ref = leg.payment_ref, inCash = ref !== null && ref.type === CASH_REF && ref.value === "";
        var named = owedRow.id === "cashback" ? (inCash ? ".cashback.cash" : ".cashback") : "";
        return w("deal.step.owed." + (payee ? "received" : "paid") + (mine ? ".own" : "." + side) + named, { amount: amount });
      }
      if (vof(step.book) === "other" && side !== null && !leg.cash)
        return leg.status === "settled" ? w("deal.step.settle.other." + (payee ? "received." : "paid.") + side, { amount: amount }) : w("deal.step.settle.other.status." + side, { amount: amount, status: status });
      // "Paid" only for a leg recorded as settled: a pending, failed or reversed one says its status.
      if (leg.status !== "settled") return w("deal.step.settle.status", { amount: amount, status: status });
      // The line names the side that recorded the cash (#3433): "you" on that side's own page, else the seller, by the
      // name the page shows for them where it has one, or the buyer.
      var side = leg.cash ? cashSide(model, step, this.ownPage(model)) : null;
      if (side === "" && this.ownPage(model) && model.role === "buyer" && model.seller !== null) return w("deal.step.settle.cash.named", { name: this.val(model.seller.name.value, model.seller.name.src, "text"), amount: amount });
      if (side !== null) return w("deal.step.settle.cash" + side, { amount: amount });
      return w(payee ? "deal.step.settle.payee" : "deal.step.settle.payer", { amount: amount });
    }
    if (kind === "statement") {
      var parts = [];
      // A statement that names an arrived record: the ruling (or cancellation) it records as received.
      var names = vof(step.names);
      if (names !== null) {
        var named = names.record !== null ? model.sealed_steps.find(function (o) { return o.record === names.record; }) : null;
        var ruling = named ? vof(named.ruling) : null;
        var term = ruling !== null ? this.termWord(ruling.row, at(named.ruling.src, "/row")) : null;
        var key = "deal.step.names." + names.kind + (names.kind === "ruling" && term === null ? ".unread" : "");
        parts.push(this.stepSay(model, step, key, { term: term }));
      }
      var said = (vof(step.statements) || []).map(function (st) {
        var src = at(step.statements.src, "/" + st.i);
        return w("deal.term_value", { term: self.token("deal.term", st.row, at(src, "/row")), value: st.value !== null ? self.token("deal.value", st.value, at(src, "/value")) : w("deal.value.unread") });
      });
      // A statement says its terms too when it carries any, beside a ruling it names; one with neither is said so.
      // A statement as a sentence ("You said delivery was not met and payment as agreed was met"; the caption names the speaker) when
      // every term it states has a word and a value; else the terms and values as the record gives them.
      var sts = vof(step.statements) || [];
      var sayable = sts.length > 0 && sts.every(function (st) { return st.value !== null && st.row !== "" && word("deal.term." + st.row) !== null; });
      if (sayable) {
        var groups = [];
        sts.forEach(function (st) {
          var g = groups.find(function (x) { return x.value === st.value; });
          if (!g) { g = { value: st.value, terms: [] }; groups.push(g); }
          g.terms.push(self.termWord(st.row, at(step.statements.src, "/" + st.i + "/row")));
        });
        var sentence = [];
        groups.forEach(function (g, i) {
          if (i) sentence.push(w("deal.sep.and"));
          var names = [];
          g.terms.forEach(function (t, j) { if (j) names.push(w("deal.sep.and")); names.push(t); });
          sentence.push(w("deal.said." + g.value + (g.terms.length === 1 ? ".one" : ".many"), { terms: self.d.el("span", { "data-src": "list" }, names) }));
        });
        parts.push(this.stepSay(model, step, "deal.step.said", { said: this.d.el("span", { "data-src": "list" }, sentence) }));
      } else if (said.length) parts.push(this.stepSay(model, step, "deal.step.statement", { said: this.joined(said, "list") }));
      if (!parts.length) parts.push(w("deal.step.statement.empty"));
      return this.joined(parts, "dot");
    }
    if (kind === "dispute") {
      var dispute = vof(step.dispute);
      var dterm = this.termWord(dispute.row, at(step.dispute.src, "/row"));
      if (dispute.kind === "challenge") return this.stepSay(model, step, "deal.step.dispute.challenge", {});
      if ((dispute.kind === "dispute" || dispute.kind === "withdrawal") && dterm !== null) return this.stepSay(model, step, "deal.step.dispute." + dispute.kind, { term: dterm });
      return w("deal.step.dispute.other", { kind: dispute.kind ? this.val(dispute.kind, at(step.dispute.src, "/kind")) : this.val(kind, step.kind.src) });
    }
    if (kind === "ruling") {
      var r = vof(step.ruling), rsrc = step.ruling.src;
      var rterm = this.termWord(r.row, at(rsrc, "/row"));
      if (rterm === null || r.value === null) return w("deal.step.kind.ruling");
      var values = { term: rterm, value: this.token("deal.value", r.value, at(rsrc, "/value")), side: r.against !== null ? this.token("deal.side", r.against, at(rsrc, "/against")) : null };
      return w("deal.step.ruling" + (r.against !== null ? ".against" : "") + (stepRulingFinal(model, step, r) ? ".final" : ".provisional"), values);
    }
    if (kind === "perform") {
      // A record that says the term was not met says it, with its count when it is a partial delivery, never "Recorded as done:
      // delivered" (the headline and the ruling say not met, #682; Sherlock2's mock: "Shipped 150 of 200, said delivery not met").
      var said = (vof(step.statements) || []).find(function (st) { return st.value === "not_met" && st.row !== ""; });
      if (said) {
        var obs = step.observed !== null ? vof(step.observed) : null;
        var termNode = this.termWord(said.row, at(step.statements.src, "/" + said.i + "/row"));
        if (termNode !== null) {
          if (said.row === "delivered" && obs !== null && /^partial:.*_(\d+)_of_(\d+)$/.test(obs))
            return w("deal.step.perform.counted", { count: this.val(obs, step.observed.src, "observed"), term: termNode });
          return w("deal.step.perform.not_met", { term: termNode });
        }
      }
    }
    if (kind === "perform") return this.performLine(model, step);
    var known = kind !== null ? word("deal.step.kind." + kind) : null;
    return known !== null ? w("deal.step.kind." + kind) : w("deal.step.other", { kind: kind ? this.val(kind, step.kind.src) : this.dash() });
  };
  // What an act says, in words only: an act is an open token, so one with no words here is never printed (#3210). A
  // return act is one side's own record, so its line says who recorded it, and only in that side's book; in any other
  // book, or where the copy does not say which side the holder is, it gets the same words as an unknown act.
  var PERFORM_ACTS = { deliver: "delivered", delivered: "delivered", ship: "shipped", shipped: "shipped" };
  var RETURN_ACTS = { return_used: "buyer", return_unused: "buyer", return_received_used: "seller", return_received_unused: "seller" };
  // The side whose book a step is in; null where the holder's role is not known.
  function stepSide(model, step) {
    var book = vof(step.book);
    return book === "holder" ? model.role : book !== "other" || model.role === null ? null : model.role === "buyer" ? "seller" : "buyer";
  }
  P.performLine = function (model, step) {
    var act = vof(step.act);
    var side = stepSide(model, step);
    if (own(PERFORM_ACTS, act)) return w("deal.step.perform." + PERFORM_ACTS[act]);
    if (own(RETURN_ACTS, act) && RETURN_ACTS[act] === side) return w("deal.step.perform." + act);
    return w("deal.step.perform.other");
  };
  P.rawMoney = function (step, key) { return step.money && own(step.money, key) ? step.money[key] : null; };
  // Whose book a record is in, in words, marked with the two keys that say so: the record's signing key and the
  // agreement's key it matches (its own, its counterparty_key or its adjudicator's).
  P.bookWord = function (model, step) {
    var book = vof(step.book);
    var otherRole = adjudicatorRole(model, "other");
    var node = book === "holder" ? this.say(model, "deal.book.holder") : book === "other" && otherRole !== null ? w("deal.book.other.adjudicator." + otherRole) : w("deal.book." + book);
    var agree = model.sealed_steps.find(function (s) { return vof(s.kind) === "agree"; });
    if (agree && node && typeof node === "object") {
      var path = book === "holder" ? "/record/key_id" : book === "other" ? "/payload/body/counterparty_key" : "/payload/body/adjudicator/key_id";
      node.setAttribute("data-derive", "book");
      node.setAttribute("data-ptr", [sourceRef(step.book.src), sourceRef(inRecord(agree.record, path))].join(" "));
    }
    return node;
  };
  P.stepDrawer = function (model, step) {
    var d = this.d, self = this;
    var kind = vof(step.kind), leg = vof(step.leg);
    // Human-readable rows only: the record kind, the payment's leg token and reference and the record's id and place are
    // a checker's and live under the trust section's records (recordTable and paymentTechnical; V5, #556).
    // The rows are the "Sealed words" box (v14/v11): what the record says. Where it sits (its book and entry) is the record line
    // under the box, and its time is in the step's summary.
    var rows = [], fee = null;
    if (leg !== null) {
      leg.money.forEach(function (m) {
        var money = self.rawMoney(step, m[0]), src = at(leg.src, "/" + m[0]);
        if (m[0] === "receive_fee") {
          var raw = money !== null ? String(get(money.value, "value")) : null, payee = self.stepRole(model, step);
          if (raw !== null && /^0+$/.test(raw)) return;
          // Where the page knows whose system reported the fee, it says so (#3457).
          var side = raw !== null && payee !== null ? "deal.drawer.receive_fee." + payee : "deal.drawer.money.receive_fee";
          fee = w(side, { amount: money !== null ? self.val(money.value, money.src, "amount") : self.val(m[2], src, "asset") });
          return;
        }
        rows.push([own(WORDS, "deal.drawer.money." + m[0]) ? w("deal.drawer.money." + m[0]) : derivedNode(d, "key", m[0], [src]), money !== null ? self.val(money.value, money.src, "amount") : self.val(m[2], src, "asset")]);
      });
    }
    // The copy made for the seller says the payment's reference in the step (#4454): the shop finds the order by it.
    if (leg !== null && model.report.audience === "counterparty" && model.role === "buyer" && !leg.cash && leg.payment_ref !== null && leg.payment_ref.value !== "") {
      rows.push([w("deal.col.payment_ref"), d.el("span", { class: "cv-mono" }, [self.val(leg.payment_ref.value, at(leg.src, "/payment_ref/value"))])]);
    }
    if (step.observed && vof(step.observed) !== null) rows.push([w("deal.drawer.observed"), this.val(vof(step.observed), step.observed.src, "observed")]);
    (vof(step.statements) || []).forEach(function (st) {
      var src = at(step.statements.src, "/" + st.i);
      rows.push([self.termName(st.row, at(src, "/row")), st.value !== null ? self.token("deal.value", st.value, at(src, "/value")) : self.dash()]);
    });
    var dispute = vof(step.dispute), ruling = vof(step.ruling), names = vof(step.names);
    if (dispute !== null) {
      var ds = step.dispute.src;
      if (dispute.row !== null) rows.push([w("deal.drawer.term"), this.termName(dispute.row, at(ds, "/row"))]);
      if (dispute.adjudicator !== null) rows.push([w("deal.drawer.adjudicator"), d.el("span", { class: "cv-mono", title: dispute.adjudicator }, [this.val(dispute.adjudicator, at(ds, "/adjudicator"), "short")])]);
    }
    // Each statement a dispute cites, as the record it names (#491; PRD C16: no bare "-"): its id, marked with the
    // digest the dispute cites and the record whose payload has that digest, or that the copy does not carry it.
    (vof(step.cites_statements) || []).forEach(function (ref) {
      var src = at(step.cites_statements.src, "/" + ref.i);
      rows.push([w("deal.drawer.cites_statement"), ref.record !== null ? d.el("span", { class: "cv-mono", title: ref.record }, [
        derivedNode(d, "named", shortText(ref.record), [at(src, "/digest"), idSrc(ref.record)]),
      ]) : w("deal.drawer.cites_statement.unread")]);
    });
    if (ruling !== null) {
      var rs = step.ruling.src;
      if (ruling.row !== null) rows.push([w("deal.drawer.term"), this.termName(ruling.row, at(rs, "/row"))]);
      // The remedy's kind in words where the pack has them, else as recorded, in mono.
      if (ruling.remedy !== null && ruling.remedy.kind !== null) {
        var kindSrc = at(rs, "/remedy/kind");
        rows.push([w("deal.drawer.remedy"), word("deal.remedy." + ruling.remedy.kind) !== null ? this.token("deal.remedy", ruling.remedy.kind, kindSrc) : d.el("span", { class: "cv-mono" }, [this.val(ruling.remedy.kind, kindSrc)])]);
      }
    }
    // The record a statement names: shown by its id, marked with the digest the statement names and the record whose
    // payload has that digest ("named"), so the test checks the statement names it.
    if (names !== null) rows.push([w("deal.drawer.names." + names.kind), names.record !== null ? d.el("span", { class: "cv-mono", title: names.record }, [
      derivedNode(d, "named", shortText(names.record), [at(step.names.src, "/digest"), idSrc(names.record)]),
    ]) : w("deal.drawer.names.unread")]);
    if (kind === "agree" && vof(step.role) !== null) rows.push([w("deal.drawer.role"), this.sideWord(vof(step.role), step.role.src)]);
    var fields = function (list) { return d.el("dl", { class: "cv-rcpt-fields" }, list.map(function (r) { return d.el("div", { class: "cv-rcpt-field" }, [d.el("dt", {}, [r[0]]), d.el("dd", {}, [r[1]])]); })); };
    var out = [];
    // One plain line saying what kind of record this is, true of every record of its kind.
    var book = vof(step.book);
    // "Each side sealed" only where the verifier answered that the other half matches; one record shows its own side.
    var explain = kind === "agree" ? (model.counterparty_half === "verified" ? "deal.drawer.explain.agree" : model.shop_unsigned ? "deal.drawer.explain.agree.unsigned" + (this.ownPage(model) ? "" : ".other") : "deal.drawer.explain.agree.one") : leg !== null ? (stepNotChecked(model, step) ? "deal.drawer.explain.settle.not_checked" : "deal.drawer.explain.settle") : dispute !== null ? "deal.drawer.explain.dispute"
      : ruling !== null ? "deal.drawer.explain.ruling" : names !== null ? "deal.drawer.explain.names"
      : (vof(step.statements) || []).length ? (book === "holder" ? (this.ownPage(model) ? "deal.drawer.explain.statement.holder" : "deal.drawer.explain.statement.holder.shared") : "deal.drawer.explain.statement.other") : null;
    if (explain !== null && step.shown) out.push(d.el("p", { class: "cv-rcpt-step__explain", "data-step-explain": "" }, [explain.indexOf("deal.drawer.explain.agree.unsigned") === 0 ? this.say(model, explain) : w(explain)]));
    if (ruling !== null) {
      var owed = model.rows_state === "listed" && ruling.row !== null ? rowOf(model, ruling.row) : null;
      if (owed !== null && (owed.owed_by === "buyer" || owed.owed_by === "seller")) out.push(d.el("p", { class: "cv-rcpt-sub", "data-ruling-owes": owed.owed_by }, [w("deal.drawer.owes." + owed.owed_by)]));
      var referee = rulingReferee(step).entry;
      if (referee !== null) {
        out.push(d.el("p", { class: "cv-rcpt-sub", "data-ruling-referee": "" }, [typeof referee.host === "string" && referee.host !== ""
          ? w("deal.drawer.referee.hosted", { host: d.el("span", { "data-referee-host": "" }, [referee.host]) })
          : w("deal.drawer.referee.hosted.unnamed")]));
      }
      out.push(this.rulingLine(model, step, ruling));
    }
    // The agreement: both halves, and the checks of one against the other as the verifier reported them.
    if (kind === "agree") out = out.concat(this.halves(model));
    if (kind === "agree") rows = this.agreementTerms(model).concat(rows);
    if (rows.length) out.push(d.el("div", { class: "cv-rcpt-sealed", "data-sealed-words": "" }, [d.el("div", { class: "cv-rcpt-sealed__label" }, [w("deal.drawer.sealed")]), fields(rows)]));
    if (fee !== null) out.push(d.el("p", { class: "cv-rcpt-sub", "data-receive-fee": "" }, [fee]));
    out.push(this.recordLine(model, step));
    return out;
  };
  // The record line of an opened step: its fingerprint, its book and its place in that book (v14/v11: "Record 1a26f81d…5a44 ·
  // your book, entry 1"), and whether its full words are in this copy.
  // A forum code in words, the code small beside it (#1632, Sherlock; #699 took the bare code out of this drawer on purpose). The
  // words are the pack's: one per kind of forum, and for an unknown code only the code.
  P.forumWords = function (code, src) {
    var kind = code.split(":")[0];
    var key = "deal.forum." + (kind === "auto" ? code.replace(":", "_") : kind);
    if (word(key) === null) return this.val(code, src, "text", { class: "cv-mono cv-rcpt-forum-code" });
    // The words are the pack's for this kind of forum; the code itself is not drawn (#3631).
    // Which entry of the record the words stand for stays on the element, for a checker.
    var node = w(key);
    if (tagging !== null && src) node.setAttribute("data-forum-at", sourceRef(src));
    return node;
  };
  // The ruling's one line in its step's drawer (#1632, evidencebook#404): adjudicated, the outcome, the forum, the ruling record's
  // digest (the same on both parties' receipts: it is the record's own) and the recourse the agreement names. Said where the
  // copy carries the ruling; a copy without the agreement says so instead of leaving it out.
  P.rulingLine = function (model, step, ruling) {
    var d = this.d, rs = step.ruling.src;
    var value = ruling.value !== null ? this.token("deal.value", ruling.value, at(rs, "/value")) : this.dash();
    var final = w(stepRulingFinal(model, step, ruling) ? "deal.drawer.adjudicated.final" : "deal.drawer.adjudicated.not_final");
    var parts = [ruling.against !== null
      ? w("deal.drawer.adjudicated.against", { value: value, side: this.token("deal.side", ruling.against, at(rs, "/against")), final: final })
      : w("deal.drawer.adjudicated", { value: value, final: final })];
    if (ruling.forum !== null) parts.push(w("deal.drawer.adjudicated.forum", { forum: this.forumWords(ruling.forum, at(rs, "/forum")) }));
    if (step.payload_digest !== null) {
      // The digest the record's header commits its payload to: read from there where the header is shown, so the mark resolves.
      parts.push(w("deal.drawer.adjudicated.digest", { digest: this.val(step.payload_digest, inRecord(step.record, "/header/payload_commitments/0"), "short", { class: "cv-mono", title: step.payload_digest, "data-ruling-digest": step.payload_digest }) }));
    }
    var recourse = vof(step.recourse);
    if (recourse === null) parts.push(w("deal.drawer.adjudicated.recourse.unread"));
    else if (recourse.some(function (f) { return f.code !== ruling.forum; })) {
      var self = this;
      parts.push(w("deal.drawer.adjudicated.recourse", { forums: this.joined(recourse.map(function (f) { return self.forumWords(f.code, at(step.recourse.src, "/" + f.i)); }), "comma") }));
    }
    var out = [];
    parts.forEach(function (p, i) { if (i) out.push(w("deal.sep.dot")); out.push(p); });
    return d.el("p", { class: "cv-rcpt-step__ruling", "data-ruling-line": "" }, out);
  };
  P.recordLine = function (model, step) {
    var d = this.d;
    var parts = [d.el("span", { class: "cv-rcpt-record__label" }, [w("deal.drawer.record.line"), " "]), d.el("span", { class: "cv-mono", "data-step-digest": step.record }, [this.val(step.record, idSrc(step.record), "short")])];
    if (vof(step.book) !== null) {
      var place = [this.bookWord(model, step)];
      if (step.seq !== null && vof(step.seq) !== null) place.push(w("deal.drawer.entry", { n: this.val(vof(step.seq), step.seq.src) }));
      parts.push(w("deal.sep.dot"), this.joined(place, "comma"));
    }
    // Whether the full words are in this copy is the line's pill (v14/v11); the separator before it stays with the text it follows.
    // The separator is in the pill's text (so the line's text still reads "· full words in this copy") and hidden by the CSS, so a
    // wrapped line never starts or ends with a "·".
    parts.push(d.el("span", { class: "cv-rcpt-record__pill", "data-record-words": step.shown ? "here" : step.altered ? "altered" : "absent" }, [w("deal.sep.dot"), w(step.shown ? "deal.drawer.words.here" : step.altered ? "deal.drawer.words.altered" : "deal.drawer.words.absent")]));
    return d.el("p", { class: "cv-rcpt-record", "data-step-record-line": "" }, parts);
  };
  // The agreement's own terms for its Sealed words box, where the copy states them: what was agreed, the price, when each term
  // falls due and until when it can be challenged. Only what the tiles already show from the same sources.
  P.agreementTerms = function (model) {
    var self = this, rows = [];
    if (this.offerShown(model, model.item)) rows.push([w("deal.drawer.item"), this.val(model.item.value, model.item.src, "trim")]);
    if (this.offerShown(model, model.price)) rows.push([w("deal.drawer.price"), this.val({ price_minor: model.price.value.minor, currency: model.price.value.currency }, model.price.src, "price")]);
    // The other agreed terms (actionstate#4506): the holder's own page only, until what a shared copy shows is ruled.
    if (this.ownPage(model) && !drawShared) model.offer_terms.forEach(function (t) {
      var label = t.key === "condition" ? derivedNode(self.d, "key_title", keyTitle(t.name), [t.src]) : w("deal.drawer.terms." + t.key);
      var value = t.deposit ? self.val({ price_minor: t.value.minor, currency: t.value.currency }, t.src, "price")
        : t.fmt === "time" && validUtcTime(t.value) ? self.timeEl(t.value, t.src)
        : self.val(t.value, t.src, t.fmt === "time" ? "trim" : t.fmt);
      rows.push([label, value]);
    });
    var listed = model.rows_state === "listed" ? model.rows : [];
    // A term's due time is drawn only on the holder's own page: a shared copy shows no time in a step (Sherlock2, u239).
    if (this.ownPage(model)) listed.forEach(function (r) { if (validUtcTime(r.due)) rows.push([w("deal.drawer.due", { term: self.token("deal.term", r.id, at(r.src, "/id")) }), self.timeEl(r.due, at(r.src, "/due"))]); });
    return rows;
  };
  // Whose records a half's line is from: on the holder's own page their own are "your own records" (Sherlock, #3674).
  P.halfBook = function (model, h) {
    return vof(h.book) === "holder" && this.ownPage(model) && model.role !== null && adjudicatorRole(model, "holder") === null ? w("deal.half.yours") : this.bookWord(model, h);
  };
  // Both halves of the agreement, the other side's first, and the verifier's two checks of one against the other.
  P.halves = function (model) {
    var d = this.d, self = this;
    var halves = model.sealed_steps.filter(function (s) { return vof(s.kind) === "agree" && (vof(s.book) === "other" || vof(s.book) === "holder"); });
    // The checks draw where capsulectl said something about the half or this page ran a line of its own (#708).
    var pageRan = model.counterparty_half_page !== null || this.halfLineRan(model);
    if (!halves.length || ((model.counterparty_half === null || model.counterparty_half === "not_checked") && !pageRan)) return [];
    halves.sort(function (a, b) { return (vof(a.book) === "other" ? 0 : 1) - (vof(b.book) === "other" ? 0 : 1); });
    var line = function (h) {
      return d.el("li", { class: "cv-rcpt-half", "data-half": vof(h.book) }, [d.el("strong", {}, [self.whoOf(model, h)]), w("deal.sep.dot"), d.el("span", { class: "cv-mono" }, [self.val(h.record, idSrc(h.record), "short")]), w("deal.sep.dot"), self.halfBook(model, h)]);
    };
    // The other half is a step only where the copy carries that record among its steps. Otherwise the holder's line
    // stands beside a line of the other side's own record, from the half the copy carries, or saying it does not (#3609).
    var lines = halves.length > 1 ? halves.map(line) : vof(halves[0].book) === "holder" ? [this.otherHalfLine(model), line(halves[0])] : [];
    return [d.el("ul", { class: "cv-rcpt-halves", "data-surface": "halves" }, lines.concat(this.halfChecks(model)))];
  };
  // The link to the other side's agreement names that side by its role, where the copy says one.
  P.halfOpen = function (model) {
    return model.role === null ? w("deal.half.open") : w("deal.half.open." + (model.role === "seller" ? "buyer" : "seller"));
  };
  P.otherHalfLine = function (model) {
    var d = this.d, rec = model.counterparty_half_record, page = this.halfPage(model);
    var absent = rec === null || rec === undefined;
    // With no record to show, the line names what is missing: the other side's other records may still be in the copy (#3988).
    var named = model.role === null ? "" : model.role === "seller" ? ".buyer" : ".seller";
    var parts = [d.el("strong", {}, [absent ? w("deal.half.record_absent" + named) : this.whoOf(model, { book: { value: "other" } })]), w("deal.sep.dot")];
    if (absent) parts.push(w("deal.drawer.words.absent"));
    else parts.push(d.el("span", { class: "cv-mono" }, [this.val(rec.record.value, rec.record.src, "short")]));
    if (page !== null) {
      var href = page.link.getAttribute("href"), id = href.slice(1) + "-drawer-link";
      var link = d.el("a", { class: "cv-rcpt-halflink", id: id, href: href }, [this.halfOpen(model)]);
      backFrom(link);
      // On its own line at every width: a separator before it would be left alone at a line end where the link wraps.
      parts.push(link);
    }
    return d.el("li", { class: "cv-rcpt-half", "data-half": "other" }, parts);
  };
  // The verifier's two checks of one half against the other, in the state this receipt holds for them (none where the copy
  // says nothing): drawn in the drawer and on the half's own page (#708).
  // Whether this page ran at least one line of its own check of the half (pass or fail).
  P.halfLineRan = function (model) {
    var l = model.counterparty_half_lines;
    return l !== null && l !== undefined && (l.signature !== null || l.keys !== null || l.same !== null);
  };
  P.halfChecks = function (model) {
    var d = this.d, self = this;
    var lines = model.counterparty_half_lines || {};
    var overall = this.halfState(model);
    return [["signature", "deal.drawer.half.signature"], ["keys", "deal.drawer.half.keys"], ["same", "deal.drawer.half.same"]].map(function (pair) {
      // What this page ran itself decides the line, whatever capsulectl said: passed or failed. A line the page did not
      // run is failed where the page found the half wrong, as capsulectl reported where it did, and left out otherwise. A line
      // only capsulectl answered (or one the page has no line result for, even where its overall result passed) is ◐ reported,
      // never ✓: under the legend a ✓ is a test this page ran (#724, Sherlock2).
      var found = lines[pair[0]];
      var state = found === "pass" ? "passed" : found === "fail" ? "failed" : model.counterparty_half_page === "fail" ? "failed" : overall === "not_checked" ? null : overall === "failed" ? "failed" : "reported";
      if (state === null) return null;
      return d.el("li", { class: "cv-rcpt-halfcheck", "data-check-state": state, "data-half-check": pair[0] }, [d.el("span", { class: "cv-rcpt-mark cv-rcpt-mark--" + state, "aria-hidden": "true" }, [w("deal.mark." + state)]), srWord(self.stateKey({ by: "page" }, state)), w(pair[1])].concat(state === "reported" ? [w("deal.sep.dot"), w("deal.stamp.reported")] : []));
    }).filter(function (x) { return x !== null; });
  };
  // The steps, in two parts of Technical details (#448): Content (every step but a payment) and Payment steps (the
  // steps that carry a payment leg), each part numbering its own steps from 1.
  // "What happened": one timeline across both books, the payment steps among the rest in the copy's causal order. Each
  // step names who did it (the holder, the other side, the adjudicator) and sits under its book's colour; a keep copy
  // opens with a chip per book. Times only on the holder's own page (Sherlock2, u239).
  P.whoOf = function (model, step) {
    var book = vof(step.book);
    var buyer = model.role === "buyer";
    // An adjudicator's copy names each book by its role, never "the holder" or "the other side" (Sherlock2 on #598).
    var byRole = adjudicatorRole(model, book);
    if (byRole !== null && (book === "holder" || book === "other")) return w("deal.who.role." + byRole);
    if (book === "holder") return this.ownPage(model) ? w(model.role === "seller" ? "deal.who.holder.seller" : model.role === "buyer" ? "deal.who.holder.buyer" : "deal.who.holder") : w("deal.who.holder.report");
    if (book === "adjudicator") return w("deal.who.adjudicator");
    if (book === "other") {
      if (this.ownPage(model) && buyer && model.seller !== null) return w("deal.who.other.named", { name: this.val(model.seller.name.value, model.seller.name.src, "text") });
      return this.ownPage(model) && model.role === "seller" ? w("deal.who.other.seller") : this.ownPage(model) && buyer ? w("deal.who.other.buyer") : w("deal.who.other.report");
    }
    return null;
  };
  // The two books as "About this file" rows (v15's "Your book" and the other side's), where this copy keeps them: the label, the value
  // (the holder's carries its log id, as the "Log" row did), a null shared name and the book. Few records of the other side are here
  // and none of them is a step of the deal: the row says how many, and is left out when none are carried.
  P.bookRows = function (model) {
    var d = this.d, self = this, S = model.sources;
    if (this.mode(model) !== "keep") return [];
    var steps = model.sealed_steps;
    var agree = steps.find(function (s) { return s.keys !== null; });
    var row = function (book, key, nameWords) {
      var mine = steps.filter(function (s) { return vof(s.book) === book; }).map(function (s) { return idSrc(s.record); });
      // The other side's half is one of its records in this copy, though no step of the deal.
      var half = model.counterparty_half_record;
      if (book === "other" && half && !steps.some(function (s) { return s.record === half.record.value; })) mine.push(half.record.src);
      if (!mine.length) return null;
      var keyNode = agree && agree.keys ? self.val(agree.keys[key].value, agree.keys[key].src, "tail") : null;
      var count = derivedNode(d, "count", mine.length, mine);
      var said = d.el("span", { "data-book-chip": book === "holder" ? "holder" : "other" }, [book === "holder"
        ? w(mine.length === 1 ? "deal.happened.chip.mine.one" : "deal.happened.chip.mine", { n: count, key: keyNode })
        : model.rests_on.counterparty !== null && model.rests_on.counterparty.counted !== null
          ? w(mine.length === 1 ? "deal.happened.chip.other.one" : "deal.happened.chip.other", { n: count, total: self.val(model.rests_on.counterparty.counted, model.sources.counted), key: keyNode })
          : w(mine.length === 1 ? "deal.happened.chip.other.nototal.one" : "deal.happened.chip.other.nototal", { n: count, key: keyNode })]);
      var log = book === "holder" ? [model.log_id !== null ? d.el("span", { class: "cv-mono" }, [self.val(model.log_id, S.log_id)]) : w("deal.inventory.not_recorded")] : [];
      return [nameWords, log.length ? self.joined(log.concat([said]), "dot") : said, null, book, mine.length];
    };
    var other = model.role === "buyer" && model.seller !== null
      ? w("deal.happened.book.other.named", { name: this.val(model.seller.name.value, model.seller.name.src, "text") })
      : this.say(model, "deal.happened.book.other");
    return [row("holder", "holder", w("deal.happened.book.mine")), row("other", "other", other)].filter(function (c) { return c !== null; });
  };
  // One wording pack as the "Words" row names it: its id and its sha256 in short form, each marked with the member it was read from.
  P.packWords = function (pack, idName, shaName) {
    return w("deal.words.pack", { id: this.val(pack.id, { pack: idName }), sha: pack.sha256 ? this.val(pack.sha256, { pack: shaName }, "head", { title: pack.sha256 }) : this.dash() });
  };
  // The glyph in a step's who-mark (the v3 target: M for the holder, the other side's initial, a star for the adjudicator): the holder
  // is B or S by role (the page has no name for its own side), the other side its seller's initial when named, else the opposite role's letter,
  // and a signer the copy cannot place a question mark.
  P.stepMark = function (model, book, step) {
    // The agreement both sides signed is one joint act, drawn with the two-way arrow (the v3 target), whichever book holds the record.
    if (step.keys !== null && step.keys !== undefined) return w("deal.step.mark.joint");
    // The initial follows whoOf's name boundary: only an own page names the seller; one code point, so a name opening with a non-BMP character stays whole.
    var named = this.ownPage(model) && model.seller !== null && typeof model.seller.name.value === "string" && model.seller.name.value.trim() !== "" ? Array.from(model.seller.name.value.trim())[0].toUpperCase() : null;
    if (book === "adjudicator") return w("deal.step.mark.adjudicator");
    if (book === "holder") return w("deal.step.mark.holder." + (model.role === "seller" ? "seller" : model.role === "buyer" ? "buyer" : "none"));
    // A named seller whose initial is the holder buyer's own letter (B) is shown by role (S), so two sides never wear the same letter.
    if (book === "other") return model.role === "buyer" && named !== null && named !== word("deal.step.mark.holder.buyer") ? named : w("deal.step.mark.other." + (model.role === "seller" ? "buyer" : model.role === "buyer" ? "seller" : "none"));
    return w("deal.step.mark.unknown");
  };
  // Who each color is (v14): one dot and name per book the steps are in.
  P.legend = function (model) {
    var d = this.d, self = this, seen = [], items = [];
    model.sealed_steps.forEach(function (s) {
      var b = vof(s.book);
      if (b === null || seen.indexOf(b) >= 0) return;
      seen.push(b);
      items.push(d.el("li", { class: "cv-rcpt-legend__item cv-rcpt-legend__item--" + b, "data-legend": b }, [d.el("span", { class: "cv-rcpt-legend__dot", "aria-hidden": "true" }, []), self.whoOf(model, s)]));
    });
    return items.length > 1 ? d.el("ul", { class: "cv-rcpt-legend", "data-surface": "legend" }, items) : null;
  };
  P.timeline = function (model) {
    var d = this.d, self = this;
    var steps = model.sealed_steps;
    var own = this.ownPage(model);
    var count = derivedNode(d, "count", steps.length, steps.map(function (s) { return idSrc(s.record); }));
    var head = [d.el("h4", { class: "cv-rcpt-h" }, [w("deal.happened.title")])];
    // The count is the whole line (Sherlock2 ruled the lede out, #713 step 6b): "3 steps".
    // Sealed steps and private notes are counted apart (#3401): a held order is the holder's own note, never a sealed record.
    var sealed = w(steps.length === 1 ? "deal.steps.count.one" : "deal.steps.count", { count: count });
    var notes = own ? seq(model.held) : [];
    head.push(this.note(notes.length ? d.el("span", {}, [sealed, " · ", w(notes.length === 1 ? "deal.steps.notes.one" : "deal.steps.notes", { count: derivedNode(d, "length", notes.length, notes.map(function (h) { return h.at.src; })) })]) : sealed, { "data-step-count": "" }));
    // The other side's book holds two records for one place (#4016): said on the receipt itself, not only on their page.
    var theirs = model.rests_on && model.rests_on.counterparty;
    if (theirs && theirs.fork_at) head.push(this.note(this.forReader(model, "deal.happened.fork", { at: this.val(theirs.fork_at, model.sources.fork_at) }), { "data-fork": "" }));
    // A buyer's return with no record in this file of the seller receiving it (#4017): the missing line is not "never received".
    var returnBy = function (s) { var by = RETURN_ACTS[vof(s.act)]; return vof(s.kind) === "perform" && by === stepSide(model, s) ? by : null; };
    var received = steps.some(function (s) { return returnBy(s) === "seller"; });
    // The place of the person's own words, at the top of the list, though no file carries them yet (#3401).
    // An adjudicator holds neither side's words, so nothing is said to be missing from them.
    if (model.audience !== "adjudicator" && !model.words_carried) head.push(this.note(w(own ? "deal.request.words" : "deal.request.words.report"), { "data-own-words": "absent" }));
    // A file that holds one side's records says so once, at the top of the list (#3401).
    if (steps.length && !steps.some(function (s) { return vof(s.book) === "other"; })) {
      // The other side's agreement may be in the file though none of its steps is (#4010).
      var half = model.counterparty_half_record;
      // "Signed" is said only of a half a check passed; of a half that failed or was not checked the list's checks speak.
      var carried = half !== null && half !== undefined, state = carried ? this.halfState(model) : null;
      if (!carried || state === "passed" || state === "reported") head.push(this.note(w(carried ? "deal.happened.one_book.agreement" : "deal.happened.one_book"), { "data-one-book": "" }));
    }
    // The books' chips live under Technical details and the step marks carry who acted (#713 step 4): no chips and no legend here.
    var held = own ? seq(model.held) : [];
    if (!steps.length && !held.length) return d.el("section", { class: "cv-rcpt-panel", "data-surface": "steps" }, head.concat([this.note(w("deal.steps.none"))]));
    var list = d.el("ol", { class: "cv-rcpt-steps" }, steps.map(function (step, i) {
      var who = self.whoOf(model, step);
      // A step whose signer matches no key of the deal has no book: "withheld" only where its contents are, else "unknown".
      var book = vof(step.book) || (step.shown ? "unknown" : "withheld");
      return d.el("li", { class: "cv-rcpt-step cv-rcpt-step--" + book + (step.keys !== null && step.keys !== undefined ? " cv-rcpt-step--joint" : "") + (vof(step.ruling) !== null ? " cv-rcpt-step--ruling" : ""), "data-row": "", "data-step": String(i + 1), "data-step-kind": vof(step.kind) || "withheld", "data-step-book": book, "data-step-record": step.record }, [
        d.el("details", {}, [
          d.el("summary", {}, [
            d.el("span", { class: "cv-rcpt-step__icon", "aria-hidden": "true" }, [self.stepMark(model, book, step)]),
            d.el("span", { class: "cv-rcpt-step__text" }, (who !== null ? [d.el("span", { class: "cv-rcpt-step__who" }, [who])] : []).concat([d.el("span", { class: "cv-rcpt-step__title" }, [self.stepTitle(model, step)].concat(stepNotChecked(model, step) ? [w("deal.sep.dot"), d.el("span", { "data-not-checked": "" }, [w("deal.basis.not_checked")])] : []))]).concat(self.asRecordedMark(model, step))),
            d.el("span", { class: "cv-rcpt-step__time" }, [vof(step.time) !== null && own ? self.v1Time(vof(step.time), step.time.src) : ""]),
          ]),
          d.el("div", { class: "cv-rcpt-step__drawer" }, self.stepDrawer(model, step)),
        ]),
      ].concat(!received && returnBy(step) === "buyer" ? [self.note(w("deal.step.return.no_receipt"), { "data-no-receipt": "" })] : []));
    }));
    // Held orders sit among the steps by their time (#2395); they are no record, so the step count leaves them out.
    held.forEach(function (h) {
      var next = steps.findIndex(function (s) { var t = vof(s.time); return t !== null && validUtcTime(t) && validUtcTime(h.at.value) && Date.parse(t) > Date.parse(h.at.value); });
      var before = next < 0 ? null : list.querySelector('[data-step="' + (next + 1) + '"]');
      self.heldEntries(h).forEach(function (entry) { list.insertBefore(entry, before); });
    });
    return d.el("section", { class: "cv-rcpt-panel", "data-surface": "steps" }, head.concat([list]));
  };
  // Where the other side signed nothing, its offer is one side's account of it, never a quotation (#3401). An adjudicator's
  // copy names books by role (bookRows), and has no "other side".
  P.asRecordedMark = function (model, step) {
    if (model.audience === "adjudicator" || !model.shop_unsigned || vof(step.book) !== "holder" || vof(step.kind) !== "agree") return [];
    return [this.d.el("span", { class: "cv-rcpt-step__who", "data-as-recorded": "" }, [this.say(model, "deal.step.as_recorded")])];
  };
  // A held order as two entries: the pause, with its reasons and its one limit's figures, and the answer.
  P.heldEntries = function (h) {
    var d = this.d, self = this, f = h.figures;
    var days = f !== null && f.kind === "week" ? derivedNode(d, "window_days", String(f.days), [f.days_src]) : null;
    var line = function (key, node, attrs) { return d.el("p", attrs || {}, [w(key, days === null ? { amount: node } : { amount: node, days: days.cloneNode(true) })]); };
    var money = function (part, f) { return derivedNode(d, "money", formatAmount(part.value, f.currency.value), [part.src, f.currency.src]); };
    var body = [d.el("strong", {}, [w("deal.held.title")])];
    if (validUtcTime(h.at.value)) body.push(d.el("span", { class: "cv-rcpt-step__time" }, [self.v1Time(h.at.value, h.at.src)]));
    h.reasons.forEach(function (r) { body.push(d.el("p", { "data-held-reason": "" }, [self.val(r.value, r.src)])); });
    if (f !== null && f.kind === "week") {
      if (f.spent !== null) body.push(line("deal.held.spent", derivedNode(d, "spent", formatAmount(f.spent, f.currency.value), [f.total.src, f.amount_src, f.currency.src])));
      body.push(line("deal.held.with", money(f.total, f)), line("deal.held.limit.week", money(f.limit, f)));
    } else if (f !== null) body.push(line("deal.held.order", money(f.total, f)), line("deal.held.limit.order", money(f.limit, f)));
    body.push(this.note(w("deal.held.note")));
    var said = h.answers.map(function (a) {
      return d.el("p", a.labelled ? { "data-held-answer": a.label.value } : {}, [w(a.byAgent ? "deal.held.recorded" : "deal.held.chose", { label: self.val(a.label.value, a.label.src) })]);
    });
    if (!said.length) said = [d.el("p", {}, [w("deal.held.none")])];
    var entry = function (which, children) { return d.el("li", { class: "cv-rcpt-step cv-rcpt-step--holder", "data-held": which }, children); };
    return [entry("pause", body)].concat(said.map(function (p) { return entry("answer", [p]); }));
  };
  // Which line of the page's own check of the half failed: a signature, else whether the two match, else not known.
  function halfFailed(lines) {
    var of = map(lines);
    return of.signature === "fail" ? "signature" : of.keys === "fail" || of.same === "fail" ? "match" : null;
  }
  var PROOF_ROWS = ["producer_signatures", "interval_coverage", "graph_closure", "per_record_membership", "checkpoint"];
  // The rows whose titles state a result, each with the title that asks it (#4008).
  var OPEN_TITLES = {
    counterparty_half: "deal.row.counterparty_half.open", words_sealed: "deal.row.words_sealed.open",
    producer_signatures: "deal.row.producer_signatures.open", interval_coverage: "deal.row.interval_coverage.open",
    graph_closure: "deal.row.graph_closure.open", per_record_membership: "deal.row.per_record_membership.open",
    checkpoint: "deal.row.checkpoint.open",
  };
  // One command of a "Check it yourself" block: a note saying what it runs on, then the command, marked
  // `[data-verify-command]` (what: "page" or "download").
  P.commandRow = function (noteKey, what, command) {
    var d = this.d;
    return [this.note(w(noteKey)), d.el("pre", { class: "cv-rcpt-command" }, [d.el("code", { "data-verify-command": what }, [].concat(command))])];
  };
  P.checkYourself = function (model) {
    var d = this.d, S = model.sources;
    var parts = [d.el("div", { class: "cv-rcpt-h4" }, [w("deal.check.title")])];
    // capsulectl's command checks the file it was given (this page); the downloaded proof file is checked
    // by name, quoted for a shell when it is not plain.
    // The holder's profile has the key; anyone else is given it by the sender.
    var whose = model.mldsa ? (model.audience === "keep" ? "own" : "shared") : null;
    var keyed = function (command) { return whose === null ? command : [].concat(command, w("deal.check.mldsa.flag." + whose)); };
    if (whose !== null) parts.push(this.note(w("deal.check.mldsa.note." + whose)));
    if (model.verify_command !== null) {
      parts = parts.concat(this.commandRow("deal.check.page", "page", keyed(this.val(model.verify_command, S.verify_command))));
    }
    if (model.proof_file !== null) {
      parts = parts.concat(this.commandRow("deal.check.download", "download", keyed(w("deal.check.download.command", { file: this.val(model.deal_id, S.deal_id, "proof_file") }))));
    }
    if (model.verify_command === null && model.proof_file === null) parts.push(this.note(w("deal.check.no_command")));
    if (model.bundle_digest) {
      var verdict = model.verdict ? this.val(model.verdict, S.verdict) : w("deal.check.expect.verdict");
      parts.push(this.note(w("deal.check.expect", { verdict: verdict, fingerprint: this.val(model.bundle_digest, S.bundle_digest, "short") }), { "data-expect": model.bundle_digest }));
    }
    if (model.proof_file !== null) parts.push(this.proofDownload(model, "cv-rcpt-button", "deal.surface.save"));
    return d.el("div", { class: "cv-rcpt-check", "data-surface": "check" }, parts);
  };
  // "Check it yourself" on the x-deal-v0 receipts and the provider's (#531): the file half of checkYourself, over
  // the copy as this page carries it (model.proof_file), named by `id` ("<id>.bundle.json"). `kind` picks the
  // pack's command line: "deal" is capsulectl's deal verb, "provider" the generic capsulectl verify (a provider
  // receipt is no deal). A copy that cannot be written back exactly has no file to check: the pack's line says
  // where to get one, as checkYourself does.
  P.recheck = function (model, id, kind, idSrc) {
    var d = this.d;
    var parts = [d.el("div", { class: "cv-rcpt-h4" }, [w("deal.check.title")])];
    if (model.proof_file === null) parts.push(this.note(w(kind + ".check.no_command")));
    else {
      parts = parts.concat(this.commandRow("deal.check.download", "download", w(kind + ".check.download.command", { file: id ? V(id, idSrc, "proof_file") : VK("deal_file") })));
      parts.push(this.proofDownload({ deal_id: id, proof_file: model.proof_file }, "cv-rcpt-button"));
    }
    return d.el("div", { class: "cv-rcpt-check", "data-surface": "check" }, parts);
  };

  // Problems spotted (R7): the rows in dispute or in disagreement and the not-met rulings, said once; "None reported." when nothing is
  // listed, and the withheld words when the copy withholds its rows. One row in Checks (problemsRow; a chevron row except when nothing is listed); Technical details repeats it
  // only on a failed copy, whose Checks has no such row (elseHere).
  // The terms problemText lists, and the Checks row counts (#1488: the row's number is this list's length, never a second filter).
  P.problemList = function (model) {
    var rows = model.rows_state === "listed" ? model.rows : [];
    return rows.filter(function (r) { return r.status === "in_dispute" || r.status === "in_disagreement" || (r.ruling !== null && r.ruling.final && r.ruling.value === "not_met"); });
  };
  P.problemText = function (model) {
    var problems = this.problemList(model);
    var self = this;
    return model.rows_state === "withheld" ? w("deal.else.problems.withheld") : problems.length
      ? this.joined(problems.map(function (r) {
        var term = self.token("deal.term", r.id, at(r.src, "/id"));
        // A final not-met ruling says its outcome and, when the record names one, the side it went against (#621): a
        // bare "Ruled" names a state, not what went wrong. `against` is buyer, seller or null, as in the row text.
        if (r.ruling !== null && r.ruling.final && r.ruling.value === "not_met") {
          var pk = rowProvisional(model, r) ? ".provisional" : "";
          return r.ruling.against !== null
            ? w("deal.problem.ruled" + pk, { term: term, side: self.token("deal.side", r.ruling.against, at(r.src, "/ruling/against")) })
            : w("deal.problem.ruled.bare" + pk, { term: term });
        }
        return w("deal.term_value", { term: term, value: self.statusLabel(model, r) });
      }), "list")
      : w("deal.else.problems.none");
  };
  // The row itself, at the end of the Checks list (#814 item 6): a chevron row that opens to problemText, or a plain one that says "none reported" when nothing is listed (#1488).
  P.problemsRow = function (model) {
    var d = this.d;
    // The row says what it holds (#1488, Sherlock2): "none reported" with no chevron (it would open to the same words), the count of listed
    // terms, or "not shown" where the copy withholds its rows (a count of 0 would be false). No mark: these are facts from the records, not a check.
    var withheld = model.rows_state === "withheld";
    var list = this.problemList(model);
    var n = list.length;
    var label = withheld ? w("deal.problems.row.withheld") : n === 0 ? w("deal.problems.row.none") : w("deal.problems.row.count", { n: derivedNode(d, "count", n, list.map(function (r) { return at(r.src, "/status"); })) });
    var text = d.el("span", { class: "cv-rcpt-proof__text" }, [d.el("span", { class: "cv-rcpt-proof__label" }, [label])]);
    var mark = d.el("span", { class: "cv-rcpt-mark", "aria-hidden": "true" }, []);
    if (!withheld && n === 0) return d.el("li", { class: "cv-rcpt-proof__row cv-rcpt-proof__row--problems", "data-problems-row": "" }, [d.el("div", { class: "cv-rcpt-proof__static" }, [mark, text])]);
    return d.el("li", { class: "cv-rcpt-proof__row cv-rcpt-proof__row--problems", "data-problems-row": "" }, [d.el("details", { class: "cv-rcpt-proof__details" }, [
      d.el("summary", { class: "cv-rcpt-proof__summary" }, [mark, text]),
      d.el("div", { class: "cv-rcpt-proof__more", "data-else": "problems" }, [this.note(this.problemText(model))]),
    ])]);
  };

  // The other side's half as a page of its own (capsule-viewer#708): a link to a section of this document that fills the
  // screen while it is the link's target (no script, so it works offline), holding the half's agreement, whose book it is and
  // the checks drawn for the half: each passed only where this page ran it, failed where the page found the half wrong
  // (a half for another deal, a bad signature), and as the verifier reported otherwise. Only where the copy carries the
  // half among its steps, so a copy without one has no link; the id follows the half's own record, so receipts of
  // different halves never share one, and two of the same half are told apart as they are drawn (keepIdsOwn).
  // The half's page has one back link: it returns to whichever of the two links opened the page. Both ids are read at
  // the click, since a receipt drawn twice has its ids renamed after it is built.
  function backFrom(link) {
    link.addEventListener("click", function () {
      var back = link.getRootNode().querySelector(link.getAttribute("href") + " .cv-rcpt-halfback");
      if (back !== null) back.setAttribute("href", "#" + link.id);
    });
  }
  P.halfPage = function (model) {
    var d = this.d, self = this;
    // The half is carried exactly when this page ran its own check on it (pass or fail); capsulectl's word alone is not
    // a half in the copy.
    var rec = model.counterparty_half_record;
    if ((model.counterparty_half_page === null && !this.halfLineRan(model)) || rec === null || rec === undefined) return null;
    // The half's whole record id, the page's finding on it and whether this is the holder's own page: receipts that would
    // draw different things for the same half (an intact copy and an edited one, the own page and one made to show others)
    // never share an id, and ones that draw the same say the same.
    // (an id-safe, lossless form of the record id: each character that is not a letter or digit is written "_" and its code).
    var safe = String(rec.record.value).replace(/[^A-Za-z0-9]/g, function (ch) { return "_" + ch.charCodeAt(0).toString(16) + "_"; });
    // The page's lines are part of the id too (p, f or n for pass, fail or not run): two overall-fail pages that draw different
    // lines never share one.
    var L = model.counterparty_half_lines || {};
    var code = function (v) { return v === "pass" ? "p" : v === "fail" ? "f" : "n"; };
    var id = "cv-half-" + safe + "-" + (model.counterparty_half_page || "none") + "-" + code(L.signature) + code(L.keys) + code(L.same) + (this.ownPage(model) ? "-own" : "-shared");
    var who = this.whoOf(model, { book: { value: "other" } });
    var line = [d.el("strong", {}, [who]), w("deal.sep.dot"), d.el("span", { class: "cv-mono" }, [this.val(rec.record.value, rec.record.src, "short")])];
    // The record's time only on the holder's own page: a copy made to send, or a page shown to others, never says it (R6, D1).
    if (rec.at !== null && this.ownPage(model)) line.push(w("deal.sep.dot"), this.timeEl(stepTime(null, String(rec.at.value)), rec.at.src));
    var link = d.el("a", { class: "cv-rcpt-halflink", id: id + "-link", href: "#" + id, "data-half-link": "" }, [this.halfOpen(model)]);
    // The receipt's frame: paper behind, one card of a readable width, the back link in link ink (Sherlock2, #713 step 6).
    var page = d.el("section", { class: "cv-rcpt-halfpage", id: id, "data-surface": "half-page" }, [d.el("div", { class: "cv-rcpt-panel cv-rcpt-halfcard" }, [
      // Back to the place the reader tapped, not the top of the receipt.
      d.el("a", { class: "cv-rcpt-halfback", href: "#" + id + "-link" }, [w("deal.half.back")]),
      d.el("h3", { class: "cv-rcpt-h" }, [w("deal.else.half")]),
      this.p(this.sideSay(model, "deal.else.half.checked"), {}),
      model.counterparty_half_page === "checkpoint_not_checked" ? this.p(w("deal.row.counterparty_half.checkpoint_not_checked"), {}) : null,
      d.el("ul", { class: "cv-rcpt-halves", "data-surface": "half-agreement" }, [d.el("li", { class: "cv-rcpt-half", "data-half": "other" }, line)].concat(this.halfChecks(model))),
    ])]);
    backFrom(link);
    return { link: link, page: page };
  };
  // An audit copy's own lines (evidencebook#1058 items 2 and 3): that it is one, its parties by role and short key, what
  // it leaves out and the limit on what it hides. Drawn on an audit copy only.
  P.auditPanel = function (model) {
    var d = this.d, self = this;
    var parts = [d.el("p", { class: "cv-rcpt-lede", "data-audit": "notice" }, [w("deal.audit.notice")])];
    if (model.parties !== null) {
      var items = model.parties.map(function (p) {
        // The holder's role is the agreement's own; the other side's is its opposite (data-derive "opposite").
        var role;
        if (p.holder) role = self.token("deal.party", p.role.value, p.role.src);
        else {
          role = w("deal.party." + p.role.value);
          role.setAttribute("data-derive", "opposite");
          role.setAttribute("data-ptr", sourceRef(model.parties.find(function (q) { return q.holder; }).role.src));
        }
        var short = self.val(p.key.value, p.key.src, "short", { class: "cv-mono", title: p.key.value });
        return d.el("li", { "data-party": p.role.value }, [w("deal.audit.party", { role: role, key: short })]);
      });
      parts.push(d.el("h3", { class: "cv-rcpt-h" }, [w("deal.audit.parties")]), d.el("ul", { class: "cv-rcpt-list", "data-audit": "parties" }, items));
    }
    parts.push(d.el("p", { "data-audit": "left-out" }, [w("deal.audit.left_out")]));
    if (!model.offer_carried) parts.push(d.el("p", { "data-audit": "offer-left-out" }, [w("deal.audit.left_out.offer")]));
    parts.push(d.el("p", { "data-audit": "limit" }, [w("deal.audit.limit")]));
    return d.el("section", { class: "cv-rcpt-panel", "data-surface": "audit" }, parts);
  };
  // The parties' full keys, at L2 (the L0 line shows them short).
  P.auditKeys = function (model) {
    if (model.parties === null) return [];
    var d = this.d, self = this;
    var items = model.parties.map(function (p) {
      var role = p.holder ? self.token("deal.party", p.role.value, p.role.src) : w("deal.party." + p.role.value);
      if (!p.holder) {
        role.setAttribute("data-derive", "opposite");
        role.setAttribute("data-ptr", sourceRef(model.parties.find(function (q) { return q.holder; }).role.src));
      }
      return d.el("li", { "data-party-key": p.role.value }, [w("deal.audit.party", { role: role, key: self.val(p.key.value, p.key.src, "text", { class: "cv-mono" }) })]);
    });
    return [this.kit.section(w("deal.section.parties"), [d.el("ul", { class: "cv-rcpt-list" }, items)], 3)];
  };
  // ---- the R1 template (#556 step 2, Steven's rulings u659 and u660): one page, four modes ----
  //
  // Top to bottom: header, as-of bar, party line, verdict with the seal, four tiles, at most one amber callout, three
  // badges, the main action, the steps, "How you can trust this receipt" and the closing line. The modes are the
  // copy's own audience and the page it is drawn on: keep (the holder's private page, an "Order receipt" for a buyer, a
  // "Sale receipt" for a seller), counterparty (a shared copy) and adjudicator (an audit copy). A mode changes the
  // words and the fields withheld, never the layout (Sherlock2's copy, buzz 1d866498, 2026-11-28).
  P.mode = function (model) {
    // An audit copy (evidencebook#1058, made for an outside reader) is a fifth cut the issue's four modes do not name; it
    // is drawn as a shared copy with its own panel and tag.
    if (model.audience === "adjudicator" || model.audience === "audit") return model.audience;
    return this.ownPage(model) ? "keep" : "counterparty";
  };
  // The other side's role word for a copy made for them: the opposite of the holder's, else "the other side".
  P.madeFor = function (model) {
    if (model.audience === "audit") return w("deal.surface.tag.audit");
    if (model.audience === "adjudicator") return w("deal.surface.tag.adjudicator");
    return w(model.role === "seller" ? "deal.surface.tag.shared.buyer" : model.role === "buyer" ? "deal.surface.tag.shared.seller" : "deal.surface.tag.shared.other");
  };
  P.asOfBar = function (model) {
    if (!(model.as_of && validUtcTime(model.as_of))) return null;
    var d = this.d;
    return d.el("p", { class: "cv-rcpt-asof", "data-surface": "asof" }, [this.timed(this.ownPage(model) ? "deal.asof.own" : "deal.asof.shared", model.as_of, {}, model.sources.as_of), w("deal.sep.dot"), w("deal.asof.newer")]);
  };
  // Who the page is about. A buyer's keep copy names the seller when it carries the sealed opening and this page checked
  // it (sellerOf, evidencebook#1031, #1174); any other keep copy says the other side is not named, and a shared copy
  // leaves names out. An adjudicator's copy has its own panel (auditPanel):
  // the copy's notice, both parties by role and short key, what it leaves out and the limit on what it hides.
  P.partyLine = function (model) {
    var d = this.d, self = this;
    var mode = this.mode(model);
    if (mode === "audit") return this.auditPanel(model);
    if (mode === "adjudicator" && model.parties !== null) {
      // Both books' parties by role and short key, as the audit panel says them.
      var items = model.parties.map(function (p) {
        var role = p.holder ? self.token("deal.party", p.role.value, p.role.src) : w("deal.party." + p.role.value);
        if (!p.holder) {
          role.setAttribute("data-derive", "opposite");
          role.setAttribute("data-ptr", sourceRef(model.parties.find(function (q) { return q.holder; }).role.src));
        }
        return d.el("span", { "data-party": p.role.value }, [w("deal.audit.party", { role: role, key: self.val(p.key.value, p.key.src, "short", { class: "cv-mono", title: p.key.value }) })]);
      });
      return d.el("div", { class: "cv-rcpt-party", "data-surface": "party" }, [d.el("p", {}, [this.joined(items, "dot")]), d.el("p", {}, [w("deal.party.line.shared")])]);
    }
    // A buyer's keep copy with no name the buyer sealed (x-deal-v1 PROFILE: the name exists only as the opening of a
    // commitment in the buyer's own intent) names the seller by the one thing its agreement holds, their key (#741).
    var other = mode === "keep" && model.role === "buyer" && model.parties !== null ? model.parties.find(function (p) { return !p.holder; }) : null;
    // The face says only that; how to learn who holds the key sits inside, closed (Sherlock2, #741).
    if (other) return d.el("details", { class: "cv-rcpt-party", "data-surface": "party" }, [
      d.el("summary", {}, [w("deal.party.line.keep.buyer.key", { key: this.val(other.key.value, other.key.src, "short", { class: "cv-mono", title: other.key.value }) })]),
      d.el("p", { class: "cv-rcpt-sub", "data-party-more": "" }, [w("deal.party.line.keep.buyer.key.more")]),
    ]);
    var key = mode === "keep" ? "deal.party.line.keep." + (model.role === "seller" ? "seller" : model.role === "buyer" ? "buyer" : "other") : "deal.party.line.shared";
    var said = [w(key)];
    // A cash sale the buyer did not sign says "the seller" while its shared copy names nobody (#3433, Sherlock): where the
    // records show the holder is the seller, the line that explains the missing names says so, once.
    var cash = model.sealed_steps.some(function (s) { return s.leg !== null && vof(s.leg).cash; });
    if (mode === "counterparty" && model.shop_unsigned && model.role !== null && cash) said.push(" ", w("deal.party.line.shared.holder_" + model.role));
    return d.el("p", { class: "cv-rcpt-party", "data-surface": "party" }, said);
  };

  // A named seller is the sealed opening's name and site, shown only on a buyer's keep copy.
  P.namedSeller = function (model) { return this.mode(model) === "keep" && model.role === "buyer" && model.seller !== null; };
  // The named seller on the header line: the name, then the site they gave (#814 item 2: no seller block above the seal).
  P.sellerInline = function (model) {
    if (!this.namedSeller(model)) return null;
    var d = this.d, seller = model.seller;
    var parts = [d.el("strong", { class: "cv-rcpt-seller__name" }, [this.val(seller.name.value, seller.name.src, "text")])];
    if (seller.domain !== null) parts.push(w("deal.sep.dot"), this.val(seller.domain.value, seller.domain.src, "text"));
    return d.el("span", { class: "cv-rcpt-seller", "data-surface": "party" }, parts);
  };
  // Every other copy keeps its one-line party statement under the header; a named seller is on the header line (sellerInline).
  P.sellerCard = function (model) {
    if (this.namedSeller(model)) return null;
    return this.partyLine(model);
  };

  // The checks, one list: each entry is a trust row and, for the three the issue names, a badge. Built while drawing
  // because what a page may say depends on the page it is drawn on (a shared page never carries the holder's witness
  // time, timeStamp). A state is the issue's word: passed (this page ran it, or the verifier that ran it is named in
  // the row), reported (said by a verifier but not independent of the parties), not_checked, failed (#542).
  // A word only a screen reader reads: the pack's node itself carries the class, so no visible box is left to measure.
  function srNode(node) { node.setAttribute("class", "cv-rcpt-sr"); return node; }
  function srWord(key) { return srNode(w(key)); }
  P.checkList = function (model) {
    var self = this, S = model.sources;
    // The verifier's pass is its report, not a check this page ran (§3, #581): "reported, not checked here".
    var stateOf = function (status) { return status === "pass" ? "reported" : status === "fail" ? "failed" : "not_checked"; };
    var out = [];
    out.push({ key: "counterparty_half", by: this.halfState(model) === "passed" ? "page" : "capsulectl", pageRan: this.halfState(model) === "passed", failedHere: model.counterparty_half_page === "fail", failedLine: halfFailed(model.counterparty_half_lines), stamp: "both_sides", detail: this.bothSides(model).state, badge: "signed", state: this.halfState(model), text: model.role === "buyer" && model.seller !== null && this.ownPage(model) ? w("deal.row.counterparty_half.named", { name: this.val(model.seller.name.value, model.seller.name.src, "text") }) : this.sideSay(model, "deal.row.counterparty_half"), note: model.counterparty_half_page === "checkpoint_not_checked" ? null : w("deal.badge.signed.note") });
    // A shop that signed nothing (the record says it keeps no signed records): the row is "Signed by your agent only" (Sherlock a6a31c3c).
    // It is checked only when this page's own check of the agent's signatures passed, "not checked here" when it did not run, and
    // the row below stays "Both sides signed" and failed where the half or the signatures failed. It has no badge: it is never counted
    // as "both sides signed" in the circles, the lede or the totals.
    var halfRow = out[out.length - 1];
    var ownSigns = model.verification && isMap(model.verification.strict_pass) ? model.verification.strict_pass.signatures : undefined;
    var ownFailed = (model.checks !== null && own(model.checks, "producer_signatures") && model.checks.producer_signatures.status === "fail") || (isMap(model.verification) && isMap(model.verification.strict_fail) && model.verification.strict_fail.signatures === true);
    if (model.shop_unsigned && halfRow.state !== "failed" && !ownFailed && model.counterparty_half_page !== "fail" && model.counterparty_half !== "failed") {
      halfRow.state = ownSigns === true ? "passed" : "not_checked";
      halfRow.by = ownSigns === true ? "page" : "capsulectl";
      halfRow.pageRan = ownSigns === true;
      halfRow.stamp = "agent_only";
      halfRow.detail = "agent_only";
      halfRow.badge = null;
      halfRow.text = this.say(model, this.ownPage(model) ? "deal.row.agent_only" : "deal.row.agent_only.other");
      halfRow.note = this.say(model, "deal.row.agent_only.note");
      halfRow.stated = false;
      halfRow.quiet = false;
    } else if (!this.otherSignedCarried(model)) {
      // Held by the holder and left out of this copy, or not signed (yet): neither says it was signed here; only a held
      // one says what a passed check would show (#4394, Sherlock's words).
      halfRow.absent = true;
      var held = model.rests_on.counterparty_proof === "held";
      // Under the circle the line is short; the row and what opens from it keep the full sentence.
      halfRow.badgeWords = held ? "deal.stamp.both_sides.circle_left_out" : "deal.stamp.both_sides.circle_not_received";
      halfRow.text = w(held ? "deal.stamp.both_sides.open" : "deal.stamp.both_sides.not_arrived");
      halfRow.note = held ? w("deal.row.counterparty_half.held") : null;
    }
    var stamp = this.timeStamp(model);
    // Independence is not a check state: a witness whose directory entry does not list it as independent of the parties is still
    // a passed answer, and the row says so in the pack's own sentence (u650), as the stamp's words do.
    // A stamp the holder's own capsulectl checked on the holder's own book reads as checked, named (Steven's #790 ruling, item 4;
    // a stamp is filled only on the holder's own page, so it is never another party's relayed answer).
    var stampState = stamp.state === "filled" ? "passed" : stamp.state === "failed" ? "failed" : "not_checked";
    var viaHostOnly = stamp.via && viaIsHostLog(stamp.via);
    var stampKey = "deal.proof.witness." + (stamp.words || stamp.state) + (viaHostOnly ? "_only" : "");
    var witnessText = stamp.state === "filled" ? this.timed(stampKey, stamp.at, stamp.via && !viaHostOnly ? { witness: stamp.witness, via: this.val(stamp.via, stamp.via_src, "text") } : { witness: stamp.witness }, stamp.at_src) : w(stampKey, Object.assign(stamp.witness !== undefined ? { witness: stamp.witness } : {}, stamp.reason ? { reason: this.val(stamp.reason, stamp.reason_src, "text") } : {}));
    // A check capsulectl made and reported withheld (#1463) has its row and says why; "not checked here" is only for none.
    var checkedWithheld = String(stamp.words).indexOf("open_checked") === 0;
    // Beside the page core the one witness line is the core's, and this row cites it (#489).
    if (this.core && stamp.state !== "not_checked") {
      // A withheld answer with its reason: only the leading words are the link, the reason follows as text (Sherlock2, #1465 H4).
      var cite = function (node) { return this.d.el("a", { href: "#" + this.core, "data-cites-core": "witness" }, [node]); }.bind(this);
      if (checkedWithheld && stamp.reason) {
        var base = String(stamp.words).replace(/_not_listed$/, "");
        var who = stamp.witness !== undefined ? { witness: stamp.witness } : {};
        var parts = [cite(w("deal.proof.witness." + base + "_no_reason", who)), ": ", this.val(stamp.reason, stamp.reason_src, "text")];
        if (base !== stamp.words) parts.push(w("deal.proof.witness.open_checked_not_listed_tail"));
        witnessText = this.d.el("span", {}, parts);
      }
      else witnessText = cite(witnessText);
    }
    // A stamped witness row says who checked it and when, in one line (Sherlock2 on #790: "Public time-stamp · checked by your
    // capsulectl at {time}"); the witness is named once, on the ladder's rung 7 (#693 step 5).
    var witnessTitle = null, witnessSub = null;
    if (stamp.state === "filled") {
      witnessTitle = this.timed("deal.proof.witness.checked" + (stamp.via ? ".host" : "") + (String(stamp.words).indexOf("not_listed") >= 0 ? ".not_listed" : ""), stamp.at, {}, stamp.at_src);
      // The report's own words, said as its: no witness checked this log for forks, and what a prefix-only receipt covers (#1462).
      var told = [];
      if (stamp.fork) told.push(w("deal.proof.witness.fork", { fork: this.val(stamp.fork, stamp.fork_src, "text") }));
      if (stamp.bounds) told.push(w("deal.proof.witness.bounds", { bounds: this.val(stamp.bounds, stamp.bounds_src, "text") }));
      if (told.length) witnessSub = this.joined(told, "dot");
      if (this.core) witnessTitle = this.d.el("a", { href: "#" + this.core, "data-cites-core": "witness" }, [witnessTitle]);
    }
    out.push({ key: "witnesses", by: "capsulectl", stamp: "time_stamped", detail: stamp.state, badge: "witnessed", state: stampState, text: witnessText, title: witnessTitle, sub: witnessSub,
      // An unchecked witness has no Checks row (trustSection): what the row's drawer said, what a stamp shows and that this copy carries
      // none, is the strip's circle tip's second line, so nothing it said is lost (hand run 0.36.0, F1).
      quiet: stampState === "not_checked" && stamp.witness === undefined && stamp.words !== "audit" && !checkedWithheld,
      note: stampState === "not_checked" && stamp.witness === undefined && stamp.words !== "audit" && !checkedWithheld ? w(stamp.state === "open" ? "deal.row.witnesses.what" : "deal.row.witnesses.none.more") : null,
      stated: stamp.state === "open", checkedWithheld: checkedWithheld, viaHost: stamp.state === "filled" && !!stamp.via });
    var counter = this.countersigned(model);
    // The page checks a countersignature itself (its runtime classifies it, #456), so Countersigned is the one stamp that
    // fills as a disc (#481); a copy that covers only some of the records is a ring, never a fill: reported.
    var counterState = counter.state === "filled" ? "passed" : counter.state === "partial" ? "reported" : counter.state === "failed" ? "failed" : "not_checked";
    var counterKey = "deal.stamp.countersigned." + (counter.words || counter.state);
    var counterValues = {};
    if (counter.signer !== undefined) counterValues.signer = counter.signer;
    if (counter.k !== undefined) { counterValues.k = counter.k; counterValues.n = counter.n; }
    // On the holder's own copy, a copy that carries no countersignature at all is a fact, not a check (Steven's #790 ruling:
    // "no countersignature is shown as a fact and is not counted"): the strip's circle says it, once, and Checks draws no
    // line for it (hand run 0.36.0, F1; the provider's own Checks still draws one). One it carries but could not check or use (a countersigned copy with no valid time
    // included), or that failed, stays a row; a shared copy (an audience, a carrier, or the page's trust.copy "shared") keeps
    // the row. The status circle reads the same entry and keeps its state.
    out.push({ key: "countersigned", by: "page", stamp: "countersigned", detail: counter.state, badge: "countersigned", state: counterState, text: counter.at !== undefined ? this.timed(counterKey, counter.at, counterValues, counter.at_src) : w(counterKey, counterValues), note: counter.state === "open" && !model.countersigned_copy && !(this.ownPage(model) && !drawShared) ? w("deal.row.countersigned.what") : null,
      // A copy that carries no countersignature at all is said once, in the strip's circle: the holder's own copy as a fact, a shared one as "not checked here"
      // with the row's explanation in the circle's tip; Checks draws neither a line nor a row for it (hand re-check of 42f1b478).
      fact: counter.state === "open" && !model.countersigned_copy && this.ownPage(model) && !drawShared,
      quiet: counter.state === "open" && !model.countersigned_copy && !(this.ownPage(model) && !drawShared) });
    // Beside a countersigned mark the face says who signed, and whether the directory lists them as independent
    // (actionstate#4526); the directory's full sentence stays in the detail. A countersignature on this file itself
    // carries no independence finding here, so the face says it was not checked.
    if (counter.state === "filled" || counter.state === "partial") {
      var mark = out[out.length - 1];
      mark.badgeWords = "deal.badge.countersigned.by" + (counter.independent === true ? "" : counter.independent === false ? "_not_listed" : "_not_checked");
      // Its own value node: a node drawn in the detail cannot be drawn a second time here.
      mark.badgeValues = { name: this.countersigned(model).signer };
    }
    // The three checks this page runs itself in the browser (its verifier's graph closure, interval coverage and per-record
    // membership) are the same tests capsulectl reports: where both passed, the row is "passed" (checked here), not only reported.
    var PAGE_RAN = { graph_closure: "graph closure", interval_coverage: "interval coverage", per_record_membership: "per record membership" };
    var ranHere = function (name) {
      var ran = model.verification && Array.isArray(model.verification.checks) ? model.verification.checks : [];
      // The record signatures and the checkpoint's signature are checked by the page too, but only where the strict (Ed25519) result's own
      // claim for each says "pass" (pageVerification's strict_pass): a failed or withheld claim is never a ✓.
      var strictPass = model.verification && isMap(model.verification.strict_pass) ? model.verification.strict_pass : {};
      if (name === "producer_signatures") return strictPass.signatures === true;
      if (name === "checkpoint") return strictPass.checkpoint === true;
      return own(PAGE_RAN, name) && ran.some(function (c) { return c.name === PAGE_RAN[name] && c.outcome === "verified"; });
    };
    var recorded = this.recordedState(model);
    // The checkpoint is a row of the list, no longer a stamp (#481 dropped the RECORDED stamp): the proof label, and the
    // steps it covers where it covers only some.
    var cpNamed = recorded.state === "filled" && this.ownPage(model) && !drawShared && model.checks !== null && own(model.checks, "checkpoint") && model.checks.checkpoint.status === "pass" && namedCheck(model.checks.checkpoint);
    out.push({ key: "checkpoint", by: "capsulectl", ownRan: cpNamed && !ranHere("checkpoint"), ownBy: cpNamed ? model.checks.checkpoint.by : null, ownAt: cpNamed ? wholeSecond(model.checks.checkpoint.at) : null, badge: null, state: recorded.state === "filled" && (ranHere("checkpoint") || cpNamed) ? "passed" : recorded.state === "filled" || recorded.state === "partial" ? "reported" : recorded.state === "failed" ? "failed" : "not_checked", text: w("deal.row.checkpoint"), note: recorded.state === "partial" ? w("deal.check.checkpoint.partial", { k: recorded.k, n: recorded.n }) : recorded.state === "open" ? w("deal.proof.status.withheld") : null, stated: recorded.state === "open" });
    var checks = model.checks;
    PROOF_ROWS.forEach(function (name) {
      if (name === "checkpoint") return;
      var status = checks !== null && own(checks, name) ? checks[name].status : null;
      // The holder's own verifier ran it and says who and when: a pass on the holder's own page, named in the row (never for a received copy).
      var named = status === "pass" && own(checks, name) && namedCheck(checks[name]) && self.ownPage(model) && !drawShared;
      out.push({ key: name, by: "capsulectl", ranPage: ranHere(name), ownRan: named && !ranHere(name), ownBy: named ? checks[name].by : null, ownAt: named ? wholeSecond(checks[name].at) : null, badge: null, state: status === "pass" && (ranHere(name) || named) ? "passed" : stateOf(status), text: w(own(WORDS, "deal.row." + name) ? "deal.row." + name : "deal.proof." + name), note: status === "withheld" ? w("deal.proof.status.withheld") : null, stated: status === "withheld" });
    });
    // What each row says under its title and when opened (v14/v11): a line computed from the copy, what the check does, what it
    // does not prove and, where the mocks give one, the command. A row whose state is not passed or reported keeps its reason.
    var keep = this.mode(model) === "keep";
    // The counts are of the copy's own book (the holder's): the checks below cover its log, not the other side's records.
    var recs = model.sealed_steps.filter(function (st) { return vof(st.book) === "holder"; });
    var recSrc = recs.map(function (st) { return idSrc(st.record); });
    var countOf = function (n, srcs) { return derivedNode(self.d, "count", n, srcs); };
    var nRecs = recs.length ? countOf(recs.length, recSrc) : null;
    var extras = {
      checkpoint: nRecs !== null ? { detail: w((keep ? "deal.row.checkpoint.detail.keep" : "deal.row.checkpoint.detail") + (recs.length === 1 ? ".one" : ""), { n: nRecs }), more: ["deal.row.checkpoint.more", "deal.row.checkpoint.doesnt"], cmd: "deal.row.checkpoint.cmd" } : null,
      producer_signatures: { detail: w("deal.row.producer_signatures.detail"), more: ["deal.row.producer_signatures.more", "deal.row.producer_signatures.doesnt"], cmd: "deal.row.producer_signatures.cmd" },
      interval_coverage: nRecs !== null ? { detail: w("deal.row.interval_coverage.detail" + (recs.length === 1 ? ".one" : ""), { n: nRecs }), more: ["deal.row.interval_coverage.more"], cmd: null } : null,
      graph_closure: { detail: w("deal.row.graph_closure.detail"), more: ["deal.row.graph_closure.more"], cmd: null },
      per_record_membership: { detail: w("deal.row.per_record_membership.detail"), more: ["deal.row.per_record_membership.more", "deal.row.per_record_membership.doesnt"], cmd: "deal.row.per_record_membership.cmd" },
      counterparty_half: { detail: null, more: ["deal.row.counterparty_half.more"], cmd: null },
      countersigned: { detail: null, more: ["deal.row.countersigned.more"], cmd: "deal.row.countersigned.cmd", always: true },
      witnesses: { detail: null, more: ["deal.row.witnesses.more"], cmd: "deal.row.witnesses.cmd" },
      history: { detail: null, more: ["deal.row.history.more"], cmd: null, always: true },
      key_owner: { detail: null, more: ["deal.row.key_owner.more"], cmd: null, always: true },
    };
    var applyExtras = function (c) {
      var x = own(extras, c.key) ? extras[c.key] : null;
      // A row that was not checked opens to what the check would be and why it is not here, not to its state again.
      if (c.key === "witnesses" && c.state === "not_checked") x = { detail: null, more: [c.checkedWithheld ? "deal.row.witnesses.what" : "deal.row.witnesses.none.more"], cmd: null };
      // A stamp the holder's own verifier checked on the holder's own book opens to who checked it and what someone sent the file
      // can't do, the sense of rung.book_witnessed.deal_v1 (#823); "this page can't check it" is only for a row not checked.
      if (c.key === "witnesses" && c.state === "passed") x = { detail: null, more: [c.viaHost ? "deal.row.witnesses.more.checked.host" : "deal.row.witnesses.more.checked"], cmd: x === null ? null : x.cmd };
      // What a countersignature is, said for the state this copy is in: present and checked, partial, present but not checked here, or none ("has none" only for the detailed state open).
      if (c.key === "countersigned") x = { detail: null, more: [c.state === "passed" ? "deal.row.countersigned.more.passed" : c.state === "reported" ? "deal.row.countersigned.more.partial" : c.detail === "open" ? "deal.row.countersigned.more" : "deal.row.countersigned.more.unchecked"], cmd: "deal.row.countersigned.cmd", always: true };
      // A check the verifier gave no answer for opens to why it is not here, not to its state again.
      if (c.state === "not_checked" && (PROOF_ROWS.indexOf(c.key) >= 0 || c.key === "counterparty_half")) x = { detail: null, more: ["deal.row.proof.none.more"], cmd: null, always: true };
      // The row's own title says why (#1407): nothing to open it to.
      if (c.key === "counterparty_half" && model.counterparty_half_page === "checkpoint_not_checked" && c.state === "not_checked") x = null;
      // "Signed by your agent only" has no other half to compare: the line about each half is left out (checked: nothing to open).
      if (c.key === "counterparty_half" && c.detail === "agent_only" && c.state === "passed") x = null;
      // No agreement of theirs here: no line about checking one half against the other.
      if (c.absent) x = null;
      if (x === null || (c.state !== "passed" && c.state !== "reported" && !(c.state === "not_checked" && x.always === true) && !(c.key === "witnesses" && c.state === "not_checked"))) return;
      // A line that says "all" is not drawn beside a row whose note says it covers only some (a partial checkpoint).
      // A line that states what the check found, under a ◐ row, says it is the verifier's report (hand re-check of 5a63efde2).
      if (x.detail !== null && !c.title && !c.note) c.line = c.state === "reported" && c.by === "capsulectl" ? self.d.el("span", {}, [w("deal.row.detail.reported"), " ", x.detail]) : x.detail;
      c.explain = x.more.map(function (k) { return self.note(w(k)); });
      if (x.cmd !== null) c.command = x.cmd;
      // The countersignature command names the file this receipt's own button saves.
      if (x.cmd === "deal.row.countersigned.cmd") c.commandFile = model.proof_file !== null ? self.val(model.deal_id, S.deal_id, "proof_file") : "FILE";
    };
    // Three rows the mocks have that no check of the verifier backs yet: what the page shows is what was sealed (the page
    // opens each shown value against its commitment itself), the book's history, and who owns each key. The last two are
    // said as not checked, with the reason.
    var shownSteps = model.sealed_steps.filter(function (st) { return st.shown; });
    var wordsAt = out.findIndex(function (c) { return c.key === "producer_signatures"; });
    var words = { key: "words_sealed", by: "page", pageRan: shownSteps.length > 0, badge: null, state: shownSteps.length ? "passed" : "not_checked", text: w("deal.row.words_sealed"), note: shownSteps.length ? null : w("deal.row.words_sealed.none"), stated: !shownSteps.length };
    if (shownSteps.length) { words.line = w("deal.row.words_sealed.detail"); words.explain = [this.note(w("deal.row.words_sealed.more")), this.note(w("deal.row.words_sealed.doesnt"))]; }
    out.splice(wordsAt < 0 ? out.length : wordsAt, 0, words);
    out.push({ key: "history", by: "page", badge: null, state: "not_checked", text: w("deal.row.history"), note: w("deal.row.history.note"), stated: true });
    out.push({ key: "key_owner", by: "page", badge: null, state: "not_checked", text: w("deal.row.key_owner"), note: w("deal.row.key_owner.note"), stated: true });
    // The rows that explain themselves are decided now that every row is here.
    out.forEach(applyExtras);
    // A row the holder's own verifier ran says who and when in its one line (the witness row's rule, #790), in place of the page's count line.
    out.forEach(function (c) { if (c.ownBy) c.line = self.timed("deal.proof.checked.own", c.ownAt, { by: c.ownBy }); });
    // A title that states a result is said only where the check passed or was reported (#4008). Not checked or failed, the
    // row asks the question instead, and says why on its folded face.
    out.forEach(function (c) {
      // A row for an agreement the copy does not carry keeps its own sentence (#4394).
      if (c.absent || !own(OPEN_TITLES, c.key) || (c.state !== "not_checked" && c.state !== "failed")) return;
      var agentOnly = c.detail === "agent_only";
      var key = agentOnly ? (self.ownPage(model) ? "deal.row.agent_only.open" : "deal.row.agent_only.open.other") : OPEN_TITLES[c.key];
      c.text = self.say(model, key);
      // A row that already gives its own reason (a withheld test) keeps it.
      if (c.stated && c.note) return;
      var reason = c.state === "failed" ? "deal.row.open.failed"
        : c.key === "words_sealed" ? "deal.row.words_sealed.none"
        // The page's own run of a proof test is not an answer on its own, so "no check gave one" would not be true of it.
        : ranHere(c.key) ? "deal.row.open.no_verifier"
        : c.key !== "counterparty_half" || agentOnly ? "deal.row.open.not_checked"
        : model.counterparty_half_page === "checkpoint_not_checked" ? "deal.row.counterparty_half.checkpoint_not_checked" : "deal.row.counterparty_half.not_compared";
      // Where only the agent signed, that the other side did not stays said.
      c.note = agentOnly && c.note ? self.d.el("span", {}, [w(reason), " ", c.note]) : w(reason);
      c.stated = true;
    });
    return out;
  };
  // The markup contract of the page-structure checks (ts/test/helpers/page-structure-checks.ts, #556): a state's name
  // as the checks spell it, and who ran the check, "capsulectl" (the verifier whose answers the rows show) or "page".
  function dashed(state) { return state.replace("_", "-"); }
  // The three status circles (v14/v11 mocks): a circle and its label, a chevron that opens its tip. A tip is the check's own
  // sentence and note, drawn closed; one tip is open at a time. Each keeps the badge's attributes (data-badge, its state).
  // A fact's words (checkList's `fact`, #1027), one node per use: the Checks section's fact line and its status circle say the
  // same words (#1034), so the two cannot disagree. Its words are the owner pages' and the provider's, "No countersignature"
  // (Sherlock2's u332 item 1). `cls` is the node's class where it is drawn.
  var FACT_WORDS = { countersigned: "deal.trust.fact.no_countersignature" };
  P.factWord = function (c, cls) {
    var node = w(FACT_WORDS[c.key]);
    node.setAttribute("class", cls);
    node.setAttribute("data-fact-words", c.key);
    breakLongWord(this.d, node);
    return node;
  };
  // Under its circle the fact reads at the size of the captions beside it (#1361, Sherlock2). Its long word is one inline
  // block (receipt.css): it moves to its own line whole, and takes a second line, between "counter" and "signature", only
  // where the circle is too narrow for it alone (#2576, #2802: how narrow that is depends on the reader's fonts). The text
  // is unchanged.
  function breakLongWord(d, node) {
    Array.prototype.slice.call(node.childNodes).forEach(function (child) {
      if (child.nodeType !== 3) return breakLongWord(d, child);
      var at = child.data.indexOf("countersignature");
      if (at < 0) return;
      var word = child.splitText(at);
      word.splitText("countersignature".length);
      var block = d.el("span");
      block.setAttribute("class", "cv-word");
      node.insertBefore(block, word);
      block.appendChild(word);
      var rest = word.splitText("counter".length);
      block.appendChild(d.el("wbr"));
      block.appendChild(rest);
    });
  }
  P.badges = function (list, verdict, model) {
    var d = this.d, self = this;
    // The tips' ids count within one drawing, so the same copy drawn twice has the same markup.
    self.tipCount = 0;
    // A copy that failed shows no positive answer beside "can't be trusted" (#557): its badges are the failed ones.
    // Where only the witness failed, the other stamps still say what was found, signed or not (#3989).
    if (verdict.line === "failed" && !(witnessOnlyFailure(model) && saysWitnessFailed(list))) list = list.filter(function (c) { return c.state === "failed"; });
    var shown = list.filter(function (c) { return c.badge !== null; });
    var tips = [];
    // The line between stamps is solid only while every stamp so far is reached (passed or reported by the verifier): "solid
    // up to the last stamp reached" (#713 step 3). A failed or not-checked stamp ends it, and nothing after it rejoins.
    var reachedSoFar = true;
    var items = shown.map(function (c, i) {
      // A fact (an absence on the holder's own copy, checkList's `fact`, #1027) is not a check (Steven's #790 ruling): its circle
      // has no mark and no check state, and says the fact in its words (#1034; the provider's Checks section says the same words in a line of its own). It is not a stamp reached.
      var isFact = c.fact === true;
      var state = isFact ? "fact" : c.state;
      reachedSoFar = reachedSoFar && (state === "passed" || state === "reported");
      var id = "cv-rcpt-tip-" + (++self.tipCount);
      var button = d.el("button", { type: "button", class: "cv-rcpt-circle__button", "aria-expanded": "false", "aria-controls": id }, [
        d.el("span", { class: "cv-rcpt-circle__disc", "aria-hidden": "true" }, isFact ? [] : [w(markKey(c, state))]),
        // The label and its chevron are one line of text: the label wraps only between words, never inside one, at any width (#689).
        d.el("span", { class: "cv-rcpt-circle__name" }, [
          d.el("span", { class: "cv-rcpt-circle__label" }, [w(c.badgeWords || "deal.badge." + c.badge, c.badgeValues)]),
        ]),
        // Under the label, where a check's circle says its state: the fact line's own words, read by a screen reader too.
        isFact ? self.factWord(c, "cv-rcpt-sr") : c.checkedWithheld ? srWord("deal.trust.state.witness_withheld") : srNode(self.forReader(model, self.stampStateKey(c, state))),
        // The hint names what opening the button shows; a fact's does not call it a check (Sherlock2 on #1034, part 3).
        srWord(isFact ? "deal.badge.tip.fact" : "deal.badge.tip"),
      ]);
      // A fact's tip is the copy's own sentence about the absence, scoped to this copy (another copy may carry one).
      var tipText = isFact ? w("deal.countersign.none") : typeof c.text === "string" ? c.text : c.text.cloneNode(true);
      var tip = d.el("div", { class: "cv-rcpt-tip", id: id, hidden: "", "data-tip-for": c.key }, [d.el("p", {}, [tipText])].concat(c.note ? [d.el("p", { class: "cv-rcpt-sub" }, [c.note.cloneNode(true)])] : []));
      button.addEventListener("click", function () {
        var open = button.getAttribute("aria-expanded") !== "true";
        tips.forEach(function (t) { t.button.setAttribute("aria-expanded", "false"); t.tip.setAttribute("hidden", ""); });
        if (open) { button.setAttribute("aria-expanded", "true"); tip.removeAttribute("hidden"); }
      });
      tips.push({ button: button, tip: tip });
      return d.el("li", { class: "cv-rcpt-circle cv-rcpt-circle--" + state + (i > 0 && reachedSoFar ? " cv-rcpt-circle--joined" : ""), "data-badge": c.key, "data-long-label": c.badgeWords ? "" : undefined, "data-badge-name": c.badge, "data-badge-state": state, "data-state": dashed(state) }, [button]);
    });
    return d.el("div", { class: "cv-rcpt-circles", "data-surface": "badges" }, [d.el("ul", { class: "cv-rcpt-badges" }, items)].concat(tips.map(function (t) { return t.tip; })));
  };
  // The rows of a trust section, failed first, then checked or reported, then not checked, with the passed and reported
  // rows folded (#713 steps 5 and 6b): the deal receipt's (trustSection) and the provider's (#832) draw the same rows.
  // `passedLabel` names the passed fold's words, one form and the other ({n} passed), when they are not the deal's.
  // Only a verifier's (capsulectl's) reported answers fold: a ◐ the record's producer reported stays a row (#832).
  P.trustRows = function (shown, passedLabel) {
    var d = this.d, self = this;
    // Failed first, then what was checked or reported, then what was not checked (v14 lists the rows that held first). Only this list
    // is ordered so: the three status circles keep their own order whatever their states.
    // The order below, and the folds after the not-checked rows, are the deal receipt's (#3457). The provider receipt, which names
    // its own fold, keeps its order: passed first after what failed, and what was not checked last.
    var deal = !passedLabel;
    var rank = function (c) { return c.state === "failed" ? 0 : c.state === "not_checked" ? (deal ? 1 : 2) : deal ? 2 : 1; };
    shown = shown.map(function (c, i) { return { c: c, i: i }; }).sort(function (a, b) { return rank(a.c) - rank(b.c) || a.i - b.i; }).map(function (e) { return e.c; });
    // Which rows fold: the passed ones (#713 step 5) and, in a fold of their own, the ones the verifier reported (step 6b: a ◐ never folds
    // into "passed", and a ◐ this page produced itself, a partly countersigned copy, is not "your verifier's" and stays a row). The other side's half stays its own row whatever its state, even when this page ran its check (#733, Sherlock2's #729 ruling), and so does the witness when reported: a reader looks for them by name.
    var foldKind = function (c) { return c.state === "passed" ? (c.key === "counterparty_half" ? null : "passed") : c.state === "reported" && c.by === "capsulectl" && c.key !== "counterparty_half" && c.key !== "witnesses" ? "reported" : null; };
    var rows = shown.map(function (c) {
      // A row opens to its note, else to its state in words ("Tap any line for more"). A row whose note is its reason for "not checked
      // here" (c.stated) shows that reason in the summary itself, so the state stays where a reader and a screen reader meet it first
      // (Sherlock2, #631, #661); its toggle opens to the state in words.
      var inSummary = c.title ? [d.el("span", { class: "cv-rcpt-proof__note" }, [c.sub])] : c.stated && c.note ? [d.el("span", { class: "cv-rcpt-proof__note" }, [c.note])] : c.line ? [d.el("span", { class: "cv-rcpt-proof__note", "data-row-detail": "" }, [c.line])] : [];
      // A passed row sits inside the fold, which already opened to it: it shows its title and its limit at once, not a second drawer
      // to open (#713 step 5). Every other row opens to its note as before.
      var flat = foldKind(c) !== null;
      // The grey line under a row's title is inside the row, shown when it opens (Sherlock2, #713 step 6): the face keeps only the lines a
      // reader must not have to tap to learn something is wrong: the reason of a failed row and of a row not checked here (#631, #661).
      var onFace = flat || c.face === true || c.state === "failed" || (c.state === "not_checked" && c.stated);
      var head = [
        d.el("span", { class: "cv-rcpt-mark cv-rcpt-mark--" + c.state, "aria-hidden": "true" }, [w(markKey(c, c.state))]),
        d.el("span", { class: "cv-rcpt-proof__text" }, [
          // A row that gives its reason says "not checked here" itself: the hidden state word would say it twice.
          c.stated ? "" : srWord(self.stateKey(c, c.state)),
          d.el("span", { class: "cv-rcpt-proof__label" + (c.stamp ? " cv-rcpt-stamp__text" : "") }, [c.title ? c.title : c.text]),
        ].concat(onFace ? inSummary : [])),
      ];
      var more = (onFace ? [] : inSummary).concat(c.explain || [], c.command ? [d.el("pre", { class: "cv-rcpt-command" }, [d.el("code", { "data-command": "row" }, [c.command === "deal.row.countersigned.cmd" ? w(c.command, { file: c.commandFile || "FILE" }) : w(c.command)])])] : [], [(!inSummary.length || c.line) && c.note ? d.el("span", { class: "cv-rcpt-proof__note" }, [c.note]) : d.el("span", { class: "cv-rcpt-proof__note" }, [w(c.checkedWithheld ? "deal.trust.state.witness_withheld" : self.stateKey(c, c.state))])]);
      var parts = flat
        ? [d.el("div", { class: "cv-rcpt-proof__flat" }, [d.el("div", { class: "cv-rcpt-proof__head" }, head), d.el("div", { class: "cv-rcpt-proof__more" }, more)])]
        : [d.el("details", { class: "cv-rcpt-proof__details" }, [d.el("summary", { class: "cv-rcpt-proof__summary" }, head), d.el("div", { class: "cv-rcpt-proof__more" }, more)])];
      // A row that is also a stamp (the witness, the countersignature, the checkpoint) keeps its detailed state beside the contract's four.
      var attrs = { class: "cv-rcpt-proof__row", "data-check-state": c.state, "data-trust-row": c.key, "data-state": dashed(c.state), "data-by": c.by };
      if (c.stamp) { attrs["data-stamp"] = c.stamp; attrs["data-stamp-state"] = c.detail; }
      if (c.title) attrs["data-row-titled"] = "";
      // A row the page itself ran (it opens each shown value against its commitment), which no verifier list names (V12).
      if (c.pageRan) attrs["data-page-ran"] = "";
      return d.el("li", attrs, parts);
    });
    // Rows that did not fold stay as rows; the passed ones fold into one row that opens to them (#713 step 5), the reported ones into
    // another (step 6b). The labels are the pills' words ("✓ n passed") and "◐ n reported by your verifier"; every row keeps its hooks
    // inside its fold.
    var rowItems = rows.filter(function (r, i) { return foldKind(shown[i]) === null; });
    var makeFold = function (kind) {
      var inside = rows.filter(function (r, i) { return foldKind(shown[i]) === kind; });
      if (!inside.length) return null;
      var passedKeys = passedLabel || ["deal.trust.pill.passed.one", "deal.trust.pill.passed"];
      var label = w(kind === "passed" ? passedKeys[inside.length === 1 ? 0 : 1] : "deal.trust.fold.reported", { n: derivedNode(d, "tally", inside.length, [{ pack: "id" }], { "data-where": "state=" + kind }) });
      return d.el("li", { class: "cv-rcpt-proof__fold", "data-trust-fold": kind }, [d.el("details", { class: "cv-rcpt-proof__details" }, [
        d.el("summary", { class: "cv-rcpt-proof__summary" }, [d.el("span", { class: "cv-rcpt-proof__text" }, [d.el("span", { class: "cv-rcpt-proof__label", "data-pill": kind }, [label])])]),
        d.el("ul", { class: "cv-rcpt-proof cv-rcpt-proof--folded" }, inside),
      ])]);
    };
    // After every failed and not-checked row, before the rest: passed, then reported (#3457, Sherlock: what failed or was
    // not checked is read before the fold of what passed).
    var folds = [makeFold("passed"), makeFold("reported")].filter(function (f) { return f !== null; });
    var above = shown.filter(function (c) { return foldKind(c) === null && (c.state === "failed" || (deal && c.state === "not_checked")); }).length;
    rowItems.splice.apply(rowItems, [above, 0].concat(folds));
    return rowItems;
  };
  P.trustSection = function (model, list, verdict, after) {
    var d = this.d;
    // The holder's own copy says the verifier is theirs; capsulectl itself is named once, above (Steven's #461 bar).
    var ownCopy = this.ownPage(model);
    var failedPage = verdict.line === "failed";
    // Where only the witness failed, the rest passed: every row is listed, under a count of them (#3990).
    var witnessOnly = failedPage && witnessOnlyFailure(model) && saysWitnessFailed(list);
    if (witnessOnly) failedPage = false;
    // Every check, one row each, with the counts above them (the v14/v11 mocks). Beside the page core, its own list stays in
    // Technical details as the checker's; this one is the reader's, in plain words.
    var core = !!this.core;
    var shown = list;
    // A failed copy's trust section holds only what failed (#557): no answer in another state, no gloss on Sealed.
    if (failedPage) shown = shown.filter(function (c) { return c.state === "failed"; });
    // A fact (an absence on the holder's own copy, checkList) is a line of its own outside the rows and their folds (#1027).
    // The strip's circles state an absence and an unchecked witness once ("State trust once, in the trust strip", Steven on #1298):
    // the Checks section draws neither a fact line nor the row of a witness that is plainly absent, which would say the strip's words a second time
    // (the hand run of 0.36.0, F1). Each is still in the list, so the circle, its tip and the counts read the same states.
    var inStrip = function (c) { return c.fact === true || c.quiet === true; };
    shown = shown.filter(function (c) { return !inStrip(c); });
    var rowItems = this.trustRows(shown);
    // The summary names the verifier whose answers the rows show, and says the page did not re-check them (V12).
    var checks = model.checks;
    var statuses = PROOF_ROWS.map(function (name) { return checks !== null && own(checks, name) ? checks[name].status : null; });
    var byKey = function (k) { return list.find(function (c) { return c.key === k; }); };
    var lede = checks === null ? "deal.proof.lede.none"
      : statuses.some(function (s) { return s === "fail"; }) ? "deal.proof.lede.failed"
      : statuses.every(function (s) { return s === "pass"; }) ? "deal.proof.lede.passed" : "deal.proof.lede.partial";
    var signed = byKey("counterparty_half").state, witnessed = byKey("witnesses").state;
    // Every row of the one list decides the summary: a failed countersignature or checkpoint is as much a failed test. A
    // verdict of INVALID with no failed row is still a failure: never "Yes" beside "can't be trusted" (#557).
    // Where this page ran some of the tests itself (✓), the line says which; it never says the page re-checked nothing.
    if (list.some(function (c) { return c.state === "passed" && PROOF_ROWS.indexOf(c.key) >= 0; }) && (lede === "deal.proof.lede.passed" || lede === "deal.proof.lede.partial")) lede += ".here";
    if (failedPage || list.some(function (c) { return c.state === "failed"; })) lede = "deal.proof.lede.failed";
    else if (lede === "deal.proof.lede.none" && (signed === "reported" || witnessed === "reported" || witnessed === "passed")) lede = "deal.proof.lede.answers.some";
    if (lede === "deal.proof.lede.failed") lede = "deal.proof.lede.answers.failed";
    // The page found the fault itself, and nothing else failed (#3799): it says what it compared, not the verifier.
    var ledeWords = {};
    var verifierToo = false;
    if (verdict.causes && verdict.causes.indexOf("altered") >= 0) {
      verifierToo = verdict.causes.length > 1;
      var self = this;
      var numbers = model.sealed_steps.filter(function (s) { return s.altered; }).map(function (s) { return vof(s.seq) !== null ? self.val(vof(s.seq), s.seq.src) : self.dash(); });
      lede = numbers.length === 1 ? "deal.proof.lede.altered" : "deal.proof.lede.altered.several";
      ledeWords = { n: numbers.length === 1 ? numbers[0] : this.joined(numbers, "comma") };
    }
    // On the holder's own copy the verifier is the holder's own capsulectl, so the legend lines (the ones that say which marks this page ran) use the History page's rule (#794).
    if (ownCopy && /^deal\.proof\.lede\.(passed|partial)\.here$/.test(lede)) lede += ".own";
    if (witnessOnly) {
      var tally = function (rows, name) {
        return derivedNode(d, "tally", rows.length, [{ pack: "id" }], { "data-where": "state=" + name });
      };
      var inState = function (state) { return shown.filter(function (c) { return c.state === state; }); };
      // A row the page itself checked only in part (a countersignature over some of the records) is drawn ◐, but is no report.
      var part = inState("reported").filter(function (c) { return c.by === "page"; });
      var reports = inState("reported").filter(function (c) { return c.by !== "page"; });
      // A verifier's report is never counted as a pass. "The page did not re-check them" is said only where it ran none itself.
      var ran = part.length > 0 || inState("passed").length > 0;
      lede = "deal.proof.lede.witness" + (ran ? ".here" : "") + (part.length ? ".part" : "") + ".failed";
      ledeWords = { passed: tally(inState("passed"), "passed"), reported: tally(reports, "reported"), unchecked: tally(inState("not_checked"), "not_checked"), failed: tally(inState("failed"), "failed") };
      if (part.length) ledeWords.part = tally(part, "part");
    }
    var parts = [
      d.el("h3", { class: "cv-rcpt-h" }, [w("deal.trust.title")]),
      // One legend line for the marks the rows carry (Sherlock2's ruling on #724); a failed copy lists only failed rows, which say it themselves.
      failedPage ? null : this.note(w(shown.some(function (c) { return checkedInPart(c, c.state); }) ? "deal.trust.legend.part" : "deal.trust.legend"), { "data-trust-legend": "" }),
      // The plain case (the verifier passed what it ran) is said by the legend and the one line below; the longer sentence stays for the
      // cases that need it: no answer, a failure, only some answers.
      this.p(verifierToo ? [w(lede, ledeWords), " ", w("deal.proof.lede.answers.failed")] : w(lede, ledeWords), Object.assign({ class: "cv-rcpt-lede", "data-proof": lede.replace(/\.own$/, "").replace(/\.here\b/, "").split(".").pop() }, /^deal\.proof\.lede\.(passed|partial)(\.here)?(\.own)?$/.test(lede) ? { hidden: "" } : {})),
    ];
    // The one disclaimer line, as the mocks have it; the core's own list ("How this page was checked") stays under Technical details.
    // "Intact, not true" is said once, in the closing (Sherlock2, #713 step 6b). Only the closing that checked nothing does not carry it, so
    // that one case keeps the line under the Checks.
    if (!failedPage && this.closingKey(model, list, verdict) === "deal.closing.unchecked") parts.push(this.note(w("deal.seal.short"), { "data-trust-disclaimer": "" }));
    // A fact keeps the stamp's hooks (its detailed state, "open"), so what reads the stamp from the list still finds it. Its words are
    // the owner pages' and the provider's fact line, "No countersignature" (Sherlock2's u332 item 1: not "not countersigned").
    // A failed copy lists only what failed (#557): no problems row either.
    if (verdict.line !== "failed") rowItems.push(this.problemsRow(model));
    parts.push(d.el("ul", { class: "cv-rcpt-proof" }, rowItems));
    // The rows after the list (about, challenge or problem, share, every record) are in the same card, as in v14 and v11.
    (after || []).forEach(function (n) { if (n) parts.push(n); });
    return d.el("section", { class: "cv-rcpt-panel", "data-surface": "trust", "data-section": "trust" }, parts);
  };

  // The four tiles (Sherlock2's copy). A tile appears only when its data exists. Keep modes: Item, Paid (a buyer) or
  // Received (a seller), the state (Due, Met or Ruled), Challenge until. Counterparty: Item, Amount, Challenge until.
  // Adjudicator: Item, Amount, Disputed, Challenge until. The order number of the counterparty's copy is not in an
  // x-deal-v1 report, so that tile is not drawn.
  P.tiles = function (model, verdict) {
    var d = this.d, self = this;
    var mode = this.mode(model);
    var tiles = [];
    var shown = function (v) { return self.offerShown(model, v); };
    // A copy that failed draws no item and no window, and its payment as recorded, not trusted (#557, Sherlock2).
    var failed = verdict.line === "failed";
    // Where only the witness failed, the signed terms are intact, so the first screen still says what was bought (#3991).
    var witnessOnly = failed && witnessOnlyFailure(model);
    if (witnessOnly && !shown(model.item)) tiles.push({ key: "item", label: w("deal.tile.item"), value: w("deal.value.unread") });
    else if ((!failed || witnessOnly) && (shown(model.item) || shown(model.quantity) || shown(model.price))) {
      var sub = [];
      if (shown(model.quantity)) sub.push(w("deal.hero.quantity", { quantity: this.val(model.quantity.value, model.quantity.src) }));
      if (shown(model.price)) sub.push(w(model.quantity !== null && model.quantity.value > 1 ? "deal.hero.price_each" : "deal.hero.price", { price: this.val({ price_minor: model.price.value.minor, currency: model.price.value.currency }, model.price.src, "price") }));
      tiles.push({ key: "item", label: w("deal.tile.item"), value: shown(model.item) ? (this.itemDigestLabel(model.item.value, model.item.src, false) || this.val(model.item.value, model.item.src, "trim")) : this.dash(), sub: sub.length ? this.joined(sub, "dot") : null });
    }
    var leg = ownLeg(model);
    var legStep = leg !== null ? model.sealed_steps.find(function (s) { return vof(s.leg) === leg; }) : null;
    var moneyKey = model.role === "seller" ? "received" : "amount";
    var money = legStep && own(legStep.money, moneyKey) ? legStep.money[moneyKey] : null;
    var amountLabel = mode === "keep" && model.role === "buyer" ? "deal.tile.paid" : mode === "keep" && model.role === "seller" ? "deal.tile.received" : "deal.tile.amount";
    if (money !== null) {
      var status = failed ? w("deal.card.payment.failed") : leg.status === "settled" ? w(leg.cash ? "deal.card.payment.received.cash" : model.role === "seller" ? "deal.card.payment.received" : "deal.card.payment.settled") : w("deal.card.payment.status", { status: this.val(leg.status, at(leg.src, "/status")) });
      var testNote = !failed && testMoneyV1(model) ? w("deal.tile.test_money") : null;
      // A settled test payment says so in one sentence (Sherlock a6a31c3c): "Payment recorded. Test payment. No real money moved."; the
      // settled line is replaced only there, a real payment keeps its own. The record carries no word "card" the page can read, so one line serves every simulated payment.
      var testSettled = testNote !== null && leg.status === "settled" && model.role !== "seller";
      var back = !failed && leg.status === "settled" ? this.refundNote(model) : null;
      tiles.push({ key: "amount", label: w(amountLabel), value: this.val(money.value, money.src, "amount"), sub: back === null ? testSettled ? w("deal.tile.test_payment") : testNote !== null ? this.tileNote([status, testNote]) : status
        // A refund line follows the test-money words, and never stands in for them.
        : testNote !== null ? this.tileNote([testSettled ? w("deal.tile.test_payment") : testNote, back]) : back });
    } else if (ownLegs(model).length > 1) {
      var several = ownLegs(model);
      tiles.push({ key: "amount", label: w(amountLabel), value: w("deal.card.payment.several", { count: derivedNode(d, "count", several.length, several.map(function (s) { return s.leg.src; })) }), sub: null });
    }
    var rows = model.rows_state === "listed" ? model.rows : [];
    if (failed) {
      // no state tile
    } else if (mode === "adjudicator") {
      var disputed = rows.find(function (r) { return r.status === "in_dispute" || r.status === "ruled"; });
      if (disputed) tiles.push({ key: "disputed", label: w("deal.tile.disputed"), value: this.token("deal.term", disputed.id, at(disputed.src, "/id")), sub: null });
    } else if (mode === "keep") {
      var state = this.stateTile(model, verdict, rows);
      if (state !== null) tiles.push(state);
    }
    // A balance left is said on the Due tile of its row, else under the amount (#3457).
    var balance = failed ? null : this.balanceLine(model);
    if (balance !== null) {
      var at_ = tiles.find(function (t) { return t.key === "state" && t.row === balance.row; }) || tiles.find(function (t) { return t.key === "amount"; });
      if (at_) at_.sub = at_.sub ? this.tileNote([at_.sub, balance.line]) : balance.line;
    }
    var closing = null;
    rows.forEach(function (r) {
      if (validUtcTime(r.window_end) && (closing === null || Date.parse(r.window_end) > Date.parse(closing.end))) closing = { end: r.window_end, src: at(r.src, "/window_end") };
    });
    // Said against the status time, not the reader's clock: a window that ended at or before it reads as ended (#564).
    var statusMs = model.as_of && validUtcTime(model.as_of) ? Date.parse(model.as_of) : NaN;
    var ended = closing !== null && !isNaN(statusMs) && Date.parse(closing.end) <= statusMs;
    // A deal with a ruling draws no dispute-window tile (#869, Sherlock2's call, buzz event 1d406445): its tile is the
    // challenge deadline, only where the ruling states one (#1586).
    var ruledRows = rows.filter(function (r) { return r.status === "ruled" && r.ruling !== null; });
    var ruledDeal = rows.some(function (r) { return r.status === "ruled"; });
    // Where the top line already gives this date ("Either side can dispute a term until ..."), no tile says it again (#2786).
    var saidAbove = closing !== null && verdict !== null && (verdict.line === "going" || (verdict.line === "other_not_met" && !this.guestRun)) && verdict.until === closing.end;
    if (closing !== null && !saidAbove && !failed && !this.noDispute(model) && !ruledDeal) tiles.push({ key: "challenge", label: w(ended ? "deal.tile.problems.ended" : "deal.tile.problems"), value: this.timeEl(closing.end, closing.src), sub: null });
    if (ruledRows.length && !failed && !this.noDispute(model)) {
      var offered = offeredRuling(ruledRows, statusMs);
      var deadlineRow = offered !== undefined && offered.challenge_by !== null ? offered : null;
      // Every deadline passed: the last one is said as past. A ruling that states none keeps the page from saying so.
      var passed = offered === undefined ? ruledRows.reduce(function (a, r) { return a === null || Date.parse(r.challenge_by) > Date.parse(a.challenge_by) ? r : a; }, null) : null;
      var said = deadlineRow || passed;
      if (said !== null) tiles.push({ key: "challenge", label: w(passed !== null ? "deal.tile.challenge.ended" : "deal.tile.challenge"), value: this.timeEl(said.challenge_by, at(said.src, "/ruling/challenge_by")), sub: null });
    }
    return d.el("div", { class: "cv-rcpt-tiles", "data-surface": "tiles" }, tiles.map(function (t) {
      // The note sits in the value's cell: tiles side by side share their label and value rows, so a note in a row of its own
      // would hang below the taller of two values, away from the value it is about.
      var value = d.el("div", { class: "cv-rcpt-card__value" }, [t.value]);
      var parts = [d.el("div", { class: "cv-rcpt-card__label" }, [t.label]), t.sub ? d.el("div", {}, [value, d.el("div", { class: "cv-rcpt-card__note" }, [t.sub])]) : value];
      // The term a Due tile is for, so a page check can tell it from a term recorded as settled (#680).
      return d.el("div", t.row ? { class: "cv-rcpt-card", "data-tile": t.key, "data-tile-term": t.row } : { class: "cv-rcpt-card", "data-tile": t.key }, parts);
    }));
  };
  // The state tile of a keep copy: Ruled (a final ruling), Met (every term met and agreed, settled), else Due (the
  // earliest term still to come due). The time under it is the step's own, which only the holder's page says.
  P.stateTile = function (model, verdict, rows) {
    var ruled = rows.filter(function (r) { return r.status === "ruled" && r.ruling !== null; });
    if (ruled.length) {
      // Every ruled term is read, not the first, and a ruling of no known value is never "met" (#538).
      var notMet = ruled.some(function (r) { return r.ruling.value === "not_met"; });
      var allMet = ruled.every(function (r) { return r.ruling.value === "met"; });
      var self = this;
      // Each term the shown word was ruled of, by name, with its own remedy beside it (#744): with any ruling of not met, those
      // terms; with every ruling met, all. A ruling of no known value names no term and shows only the first recorded remedy.
      var remedyOf = function (r) { return self.d.el("span", { "data-remedy": r.remedy }, [w("deal.row.remedy", { remedy: self.token("deal.remedy", r.remedy, at(r.src, "/remedy")) })]); };
      var sub = null;
      // With one ruled term ruled not met the top line ("Ruled: Delivery not met") already names it, so the grey line is only its
      // remedy (Sherlock2, #744 and the #713 face budget); a ruling of met has no such headline, and with more than one ruled
      // term each is named beside its own remedy.
      if (ruled.length === 1 && notMet) {
        sub = ruled[0].remedy !== null ? remedyOf(ruled[0]) : null;
      } else if (notMet || allMet) {
        var parts = ruled.filter(function (r) { return r.ruling.value === (notMet ? "not_met" : "met"); }).map(function (r) {
          var term = self.token("deal.term", r.id, at(r.src, "/id"));
          return r.remedy !== null ? self.d.el("span", { "data-tile-term": r.id }, [term, w("deal.sep.list"), remedyOf(r)]) : self.d.el("span", { "data-tile-term": r.id }, [term]);
        });
        sub = this.joined(parts, "dot");
      } else {
        var remedied = ruled.find(function (r) { return r.remedy !== null; });
        sub = remedied ? remedyOf(remedied) : null;
      }
      return { key: "state", label: w(ruled.some(function (r) { return rowProvisional(model, r); }) ? "deal.tile.ruled.provisional" : "deal.tile.ruled"), value: notMet ? w("deal.tile.ruled.value.not_met") : allMet ? w("deal.tile.ruled.value.met") : this.dash(), sub: sub };
    }
    // Met only when every listed term's value is met: a settled deal may hold a term not met (conceded and remedied, or uncontested).
    // The outcome word and what it was said of, the terms by name; the settled line above already says "Settled" (#744).
    if (verdict.line === "settled" && rows.length && rows.every(function (r) { return r.value === "met"; })) {
      var self = this;
      return { key: "state", label: w("deal.tile.outcome"), value: w("deal.tile.outcome.met"), sub: this.joined(rows.map(function (r) { return self.token("deal.term", r.id, at(r.src, "/id")); }), "comma") };
    }
    // A settled deal has nothing still to come due.
    if (model.settled) return null;
    // Due is the earliest term still to come due: never a term the copy records as settled (the payment, once paid), and
    // never one a side has already said (#680): its row says where it stands.
    var due = null;
    var failedIds = failedTerms(model); // the failed payment's term shows no Due time; a delivery still due keeps its tile
    var settledIds = settledTerms(model), said = spoken(model);
    rows.forEach(function (r) {
      if (settledIds.indexOf(r.id) >= 0 || failedIds.indexOf(r.id) >= 0 || own(said.holder, r.id) || own(said.other, r.id)) return;
      if (validUtcTime(r.due) && r.status !== "agreed" && (due === null || Date.parse(r.due) < Date.parse(due.at))) due = { at: r.due, src: at(r.src, "/due"), row: r.id };
    });
    return due !== null ? { key: "state", label: w(own(WORDS, "deal.tile.due." + due.row) ? "deal.tile.due." + due.row : "deal.tile.due"), value: this.timeEl(due.at, due.src), sub: null, row: due.row } : null;
  };

  // At most one amber callout, and a failed check is never one (Sherlock2's copy). The copy has two: (a) a ruling made
  // without the ruled-against side's answer, and (b) a challenge recorded beside a ruling. Only (b) is drawn. (a) says the
  // side did not answer in time, which no record of the copy states: the report's row `late` (section 9) would, and the
  // page does not read it yet, while the copy's own statements cannot show it (a record's seq counts its own log only, and a
  // statement may be an answer, a record of the ruling reaching the side, or older than the dispute). Review rounds 1 to 3
  // each found another case where the guess asserted a non-answer that was not one, so (a) waits for that fact (#556).
  P.callout = function (model, verdict) {
    var d = this.d;
    // Where the shop signed nothing no dispute window or challenge deadline is named (Sherlock, Buzz 4009dd0a).
    if (verdict.line === "failed" || model.shop_unsigned) return null;
    var rows = model.rows_state === "listed" ? model.rows : [];
    var challenges = model.sealed_steps.filter(function (s) { return vof(s.kind) === "dispute" && vof(s.dispute) !== null && vof(s.dispute).kind === "challenge"; });
    if (challenges.length && rows.some(function (r) { return r.status === "ruled"; })) {
      // The deadline of the ruling the challenge names, where it was made after it (#1586); a challenge after it is still
      // recorded, never refused. A challenge that names no ruled row's ruling is dated against no deadline.
      var missed = function (s) {
        var at_ = vof(s.time), record = vof(s.dispute).ruling_record;
        if (record === null || at_ === null || !validUtcTime(at_)) return null;
        var row = rows.find(function (r) { return r.status === "ruled" && r.ruling !== null && r.ruling.record === record; });
        return row && row.challenge_by !== null && Date.parse(at_) > Date.parse(row.challenge_by) ? row : null;
      };
      // Lateness picks and says a challenge on the holder's own page only; a copy the host says is shared is not one,
      // whatever its carrier.
      var own_ = this.ownPage(model) && !drawShared;
      var challenge = (own_ && challenges.find(missed)) || challenges[0];
      var when = vof(challenge.time) !== null && this.ownPage(model) && validUtcTime(vof(challenge.time));
      var lateRow = when && own_ ? missed(challenge) : null;
      var head = lateRow !== null
        ? w("deal.callout.challenged.late", { at: this.timeEl(vof(challenge.time), challenge.time.src), deadline: this.timeEl(lateRow.challenge_by, at(lateRow.src, "/ruling/challenge_by")) })
        : when ? this.timed("deal.callout.challenged.on", vof(challenge.time), {}, challenge.time.src) : w("deal.callout.challenged");
      return d.el("div", { class: "cv-rcpt-callout", "data-surface": "callout", "data-callout": "challenged" }, [
        d.el("p", { class: "cv-rcpt-callout__head" }, [head]),
        d.el("p", {}, [w("deal.callout.challenged.sub")]),
      ]);
    }
    return null;
  };

  // What the holder was told beside the records (actionstate#3640), on the holder's own page only.
  P.notices = function (model, verdict) {
    if (verdict.line === "failed" || !model.notices || !this.ownPage(model) || drawShared) return [];
    var d = this.d;
    var box = function (which, line, more) {
      return d.el("div", { class: "cv-rcpt-callout", "data-surface": "notice", "data-notice": which },
        [d.el("p", { class: "cv-rcpt-callout__head" }, [line])].concat(more.map(function (text) { return d.el("p", {}, [text]); })));
    };
    return model.notices.refused.map(function (reason) {
      return box("refused", w("deal.notice.refused." + reason), [w("deal.notice.refused.kept")]);
    }).concat(model.notices.challenged.map(function (r) {
      // The other side by its role in the deal; a copy that names no role says "the other side".
      var line = model.role === null ? w("deal.step.dispute.challenge.other")
        : w("deal.notice.challenged." + (model.role === "seller" ? "buyer" : "seller"), { term: this.termWord(r.id, at(r.src, "/id")) });
      return box("challenged", line, []);
    }, this));
  };

  // The adjudicator disclosure of the card: drawn only from the verifier's finding on the ruling (#691, evidencebook#1186).
  P.disclosure = function (model, verdict) {
    if (verdict.line === "failed" || !operatorRunV1(model)) return null;
    return this.d.el("p", { class: "cv-rcpt-disclosure", "data-disclosure": "adjudicator" }, [w("deal.disclosure.adjudicator")]);
  };
  // "About the adjudicator and the money": a row beside the trust list, only where a sealed marker says something to say.
  P.aboutRow = function (model, verdict) {
    var d = this.d;
    if (verdict.line === "failed") return null;
    var operator = operatorRunV1(model), test = testMoneyV1(model);
    if (!operator && !test) return null;
    var sub = [operator ? w("deal.about.operator") : null, test ? w("deal.about.rail") : null].filter(function (x) { return x !== null; });
    var more = [operator ? w("deal.about.operator.more") : null, test ? w("deal.about.rail.more") : null].filter(function (x) { return x !== null; });
    return d.el("details", { class: "cv-rcpt-more-row", "data-surface": "about" }, [
      d.el("summary", { class: "cv-rcpt-more-row__summary" }, [d.el("span", { class: "cv-rcpt-more-row__mark", "aria-hidden": "true" }, [w("deal.mark.about")]), d.el("span", { class: "cv-rcpt-proof__text" }, [d.el("span", { class: "cv-rcpt-proof__label" }, [w(operator ? "deal.about.title" : "deal.about.title.money")]), d.el("span", { class: "cv-rcpt-proof__note" }, [this.joined(sub, "dot")])])]),
      d.el("div", { class: "cv-rcpt-proof__more" }, more.map(function (m) { return d.el("p", { class: "cv-rcpt-sub" }, [m]); })),
    ]);
  };
  // Rows after the trust list (v14/v11): the sealed records, challenging a ruling, sharing the deal.
  // It returns the rows of the "Next" section ({ next }).
  P.moreRows = function (model, verdict) {
    var d = this.d, self = this, out = [];
    if (verdict.line === "failed") return { next: out };
    var steps = model.sealed_steps;
    var cmd = function (noteKey, command) { return [self.note(w(noteKey)), d.el("pre", { class: "cv-rcpt-command" }, [d.el("code", { "data-command": "more" }, [command])])]; };
    var row = function (mark, title, sub, body, attrs) {
      return d.el("details", Object.assign({ class: "cv-rcpt-more-row" }, attrs), [
        d.el("summary", { class: "cv-rcpt-more-row__summary" }, [d.el("span", { class: "cv-rcpt-more-row__mark", "aria-hidden": "true" }, [mark]), d.el("span", { class: "cv-rcpt-proof__text" }, [d.el("span", { class: "cv-rcpt-proof__label" }, [title])].concat(sub ? [d.el("span", { class: "cv-rcpt-proof__note" }, [sub])] : []))]),
        d.el("div", { class: "cv-rcpt-proof__more" }, body),
      ]);
    };
    var statusMs = model.as_of && validUtcTime(model.as_of) ? Date.parse(model.as_of) : NaN;
    // A ruled term whatever its dispute window: the challenge window is the adjudicator's own, so the dispute window's end
    // says nothing about whether a challenge is still allowed (#869); only the ruling's challenge_by does (#1586).
    // A provisional ruling (final false, evidencebook#2550) is challenged as a final one is: `deal challenge` takes any ruling
    // the holder holds.
    var rulings = model.rows_state === "listed" ? model.rows.filter(function (r) { return r.ruling !== null && r.ruling.record && (r.status === "ruled" || r.ruling.final === false); }) : [];
    // A ruling the holder's own book already challenges is not offered again (#3640).
    var ownChallenges = steps.filter(function (s) {
      return vof(s.book) === "holder" && vof(s.kind) === "dispute" && vof(s.dispute) !== null && vof(s.dispute).kind === "challenge";
    });
    var challengeOf = function (r) {
      return ownChallenges.find(function (s) {
        var named = vof(s.dispute);
        return named.ruling_record === r.ruling.record || (r.ruling.digest !== null && named.ruling_digest === r.ruling.digest);
      });
    };
    var challengeRow = offeredRuling(rulings.filter(function (r) { return challengeOf(r) === undefined; }), statusMs) || offeredRuling(rulings, statusMs);
    var sent = challengeRow === undefined ? undefined : challengeOf(challengeRow);
    // `deal challenge` names the ruling by its record digest, never its record id: the report's digest, or for a report
    // sealed before evidencebook#2550 the digest of the ruling record this copy discloses; with neither, no command.
    var challengeDigest = null;
    if (challengeRow !== undefined) {
      if (challengeRow.ruling.digest !== null) challengeDigest = { value: challengeRow.ruling.digest, src: at(challengeRow.src, "/ruling/digest") };
      else {
        var disclosed = steps.find(function (s) { return s.record === challengeRow.ruling.record && vof(s.ruling) !== null && s.payload_digest !== null; });
        if (disclosed !== undefined) challengeDigest = { value: disclosed.payload_digest, src: inRecord(disclosed.record, "/header/payload_commitments/0") };
      }
    }
    var model_ok = this.mode(model) === "keep" && model.deal_id;
    if (model_ok && !this.noDispute(model) && challengeRow !== undefined) {
      var ruledStep = steps.find(function (s) { return s.record === challengeRow.ruling.record; });
      var provisional = !rowRulingFinal(model, challengeRow);
      var dated = challengeRow.challenge_by !== null
        ? w("deal.challenge.until", { when: this.timeEl(challengeRow.challenge_by, at(challengeRow.src, "/ruling/challenge_by")) })
        : null;
      // Under the published rules a ruling can be challenged within 7 days; another adjudicator's carries its date or none (#3631).
      var until = provisional && rulingReferee(ruledStep).published
        ? d.el("span", {}, dated === null ? [w("deal.challenge.window")] : [w("deal.challenge.window"), " ", dated])
        : dated !== null ? dated : w(provisional ? "deal.challenge.no_end" : "deal.challenge.deadline");
      // The row stays where the digest is not held; only its command goes, never one naming the record id.
      var challengeCmd = challengeDigest === null ? [] : cmd("deal.challenge.note", w("deal.challenge.cmd", { deal: this.val(model.deal_id, model.sources.deal_id, "shell"), ruling: this.val(challengeDigest.value, challengeDigest.src, "shell") }));
      if (sent === undefined) {
        out.push(row(w("deal.mark.challenge"), w("deal.challenge.title"), until,
          [this.note(w("deal.challenge.sub"))].concat(challengeCmd), { "data-surface": "challenge" }));
      } else if (this.ownPage(model) && vof(sent.time) !== null && validUtcTime(vof(sent.time))) {
        // The book shows the challenge was recorded, not that the adjudicator received it (Sherlock's words).
        out.push(row(w("deal.mark.challenge"), this.timed("deal.challenge.recorded", vof(sent.time), {}, sent.time.src), null,
          [this.note(w("deal.challenge.sub"))], { "data-surface": "challenge", "data-challenged": "" }));
      }
    }
    // Where nothing is ruled: v11's "Raise a problem" for the first term still open to dispute (no payment recorded as settled for it).
    // A provisional ruling holds back only its own term: another term still open can be disputed beside it, and the term it
    // rules on is challenged, not disputed again.
    var finalRuled = rulings.some(function (r) { return r.status === "ruled"; });
    if (model_ok && !this.noDispute(model) && !finalRuled && model.rows_state === "listed") {
      var settledIds = settledTerms(model);
      var candidates = model.rows.filter(function (r) { return r.status !== "ruled" && r.status !== "agreed" && r.ruling === null && settledIds.indexOf(r.id) < 0 && validUtcTime(r.window_end) && !isNaN(statusMs) && Date.parse(r.window_end) > statusMs; });
      // The term the other side called not met first (the headline points at it), else the first still open.
      var open = candidates.find(function (r) { return otherSaidNotMet(model, r); }) || candidates[0];
      // The headline names a term the other side called not met whose window has ended: no row offers another term's deadline
      // under it, so the line and the action never point at different terms (#1524).
      if (verdict.line === "other_not_met" && !candidates.some(function (r) { return otherSaidNotMet(model, r); })) open = undefined;
      if (open !== undefined) {
        out.push(row(w("deal.mark.challenge"), w("deal.problem.title"), w("deal.problem.until", { when: this.timeEl(open.window_end, at(open.src, "/window_end")) }),
          [this.note(w("deal.problem.sub"))].concat(cmd("deal.problem.note", w("deal.problem.cmd", { deal: this.val(model.deal_id, model.sources.deal_id, "shell"), row: this.val(open.id, at(open.src, "/id"), "shell") }))), { "data-surface": "problem" }));
      }
    }
    if (model_ok) {
      // The copy it makes is for the other side only (--share counterparty), so the row says who gets it.
      var shareTitle = model.role === "buyer" && model.seller !== null ? w("deal.share.title.named", { name: this.val(model.seller.name.value, model.seller.name.src, "text") }) : w("deal.share.title.other");
      // --to is who the copy is for, sealed in the disclosure record (capsulectl deal report --to): the name the row's title uses, else the
      // other side's key from the agreement, one shell argument either way; never a placeholder, which a shell reads as a redirect (#713).
      // A copy that gives neither offers no command to run, so it draws no share row.
      var agreed = steps.find(function (s) { return s.keys !== null && s.keys !== undefined && vof(s.keys.other) !== null; });
      var to = model.role === "buyer" && model.seller !== null ? this.val(model.seller.name.value, model.seller.name.src, "shell")
        : agreed !== undefined ? this.val(agreed.keys.other.value, agreed.keys.other.src, "shell") : null;
      if (to !== null) out.push(row(w("deal.mark.share"), shareTitle, w("deal.share.sub"), cmd("deal.share.note", w("deal.share.cmd", { deal: this.val(model.deal_id, model.sources.deal_id, "shell"), to: to })), { "data-surface": "share" }));
    }
    return { next: out };
  };
  // "Next" (#713 step 6): what the reader can do with this copy, after the checks: Save proof, then the rows that start a problem or a
  // challenge or make the other side's copy. Drawn only when it has something to hold.
  P.nextSection = function (model, rows) {
    var parts = [this.mainAction(model)].concat(rows).filter(function (n) { return n; });
    if (!parts.length) return null;
    return this.d.el("section", { class: "cv-rcpt-panel", "data-surface": "next" }, [this.d.el("h3", { class: "cv-rcpt-h" }, [w("deal.next.title")])].concat(parts));
  };

  // The main action: "Save proof" as a compact pill with its line beside it, a line per mode (the v3 targets, #713 step 6).
  P.mainAction = function (model) {
    if (model.proof_file === null) return null;
    var d = this.d;
    var mode = this.mode(model);
    var sub = mode === "audit" ? "deal.action.sub.audit" : mode === "adjudicator" ? "deal.action.sub.adjudicator" : mode === "counterparty" ? "deal.action.sub.counterparty" : "deal.action.sub." + (model.role === "seller" ? "seller" : "buyer");
    if (this.noDispute(model) && own(WORDS, sub + ".nodispute")) sub += ".nodispute";
    if (failedCopy(model)) sub = "deal.action.sub.failed";
    return d.el("div", { class: "cv-rcpt-action", "data-surface": "action" }, [this.proofDownload(model, "cv-rcpt-button cv-rcpt-button--primary", "deal.surface.save"), this.note(w(sub))]);
  };

  // The closing line (Sherlock2's copy and her wording of 2026-11-29): what the page proves and does not, per mode.
  // It states the records unchanged and signed as fact only where this page ran the checks; where the verifier's pass is
  // report-only it says "The verifier reported" (§3, #581); with no answer at all it claims none; after a failed check it
  // says the records may have been changed. A page with no script never claims a check time.
  // A page that shows a payment says once, at the end of its closing paragraph, that it checks no payment proof (Sherlock2 on #599, evidencebook-skills#507;
  // the one sentence and its wording are her ruling on #728): the status is the recorded word, never "settled" by default, so a pending or
  // failed payment does not read as settled. Two legs with different statuses say both; no payment row, no sentence.
  P.paymentNote = function (model) {
    var d = this.d, self = this, seen = [], words = [];
    model.sealed_steps.forEach(function (s) {
      // "The payment" is the buyer's: a refund, or money the seller paid, does not say how it went.
      if (s.leg === null || s.refund || !holdersPayment(model, s)) return;
      var leg = vof(s.leg);
      if (seen.indexOf(leg.status) >= 0) return;
      seen.push(leg.status);
      words.push(self.val(leg.status, at(leg.src, "/status")));
    });
    if (!words.length) return null;
    // Where a term reads "Cannot tell" (#3433), only the limit is said, never that the payment is recorded as settled.
    if (model.rows_state === "listed" && model.rows.some(function (r) { return shownStatus(model, r) === "cannot_tell"; }))
      return d.el("span", { "data-surface": "payment-note" }, [" ", w("deal.closing.no_payment_proof")]);
    // Where a term reads paid by cash, and every payment record is cash received and settled (#3433), the line says who
    // recorded it; with any other leg, the line below keeps every status.
    var cash = null;
    if (model.rows_state === "listed") model.rows.forEach(function (r) { if (cash === null && shownStatus(model, r) === "payment_recorded") cash = cashPaid(model, r); });
    var own = this.ownPage(model), side = cash === null ? null : cashSide(model, cash, own);
    if (side !== null && model.sealed_steps.every(function (s) { return s.leg === null || (!s.refund && !holdersPayment(model, s)) || (!s.refund && vof(s.leg).cash && vof(s.leg).status === "settled" && cashSide(model, s, own) === side); }))
      return d.el("span", { "data-surface": "payment-note" }, [" ", w("deal.closing.cash" + side)]);
    // A payment and its refund both recorded as settled (#3457). The seller paid the refund, so on the seller's copy only
    // the seller's own record of it counts: the buyer's record of it, which this page does not check, changes nothing.
    var refunds = model.sealed_steps.filter(function (s) { return s.reverses && s.leg !== null && (model.role !== "seller" || vof(s.book) === "holder"); });
    // With only the seller's record of the refund, the line says whose it is and what this copy does not hold.
    var stated = words.length === 1 ? this.refundRecords(model) : null;
    if (stated !== null && !stated.got.length)
      return d.el("span", { "data-surface": "payment-note" }, [" ", w("deal.closing.refund_stated." + this.refundReader(model) + (stated.sent.length > 1 ? ".several" : ""))]);
    if (words.length === 1 && this.refundOf(model, refunds) !== null && refunds.every(function (s) { return vof(s.leg).status === "settled"; }))
      return d.el("span", { "data-surface": "payment-note" }, [" ", w("deal.closing.refunded")]);
    if (words.length === 1 && this.offerShown(model, model.price) && depositLeg(model) !== null) return d.el("span", { "data-surface": "payment-note" }, [" ", w("deal.closing.deposit")]);
    var status = words.length === 1 ? words[0] : d.el("span", {}, words.reduce(function (acc, wd, i) { return acc.concat(i ? [" and ", wd] : [wd]); }, []));
    return d.el("span", { "data-surface": "payment-note" }, [" ", w("deal.closing.paid", { status: status })]);
  };
  P.closingKey = function (model, list, verdict) {
    var mode = this.mode(model);
    var tail = mode === "keep" ? "keep" : mode === "adjudicator" ? "adjudicator" : "counterparty";
    var key;
    if (verdict.line === "failed" || list.some(function (c) { return c.state === "failed"; })) key = "deal.closing.failed";
    else {
      var records = list.filter(function (c) { return PROOF_ROWS.indexOf(c.key) >= 0; });
      // "Your verifier checked" is said only where every record row is a pass this page ran or the holder's own verifier ran and named
      // (by and at); one row that is only the verifier's report is "The verifier reported", so the footer never says checked beside a ◐
      // (hand run 0.36.0, F2; Sherlock2).
      // A record check not run at all (withheld, no answer) beside ones that ran: the footer claims nothing it has no row for (a withheld
      // signatures check never lets it say "signed").
      if (records.some(function (c) { return c.state === "not_checked"; }) && records.some(function (c) { return c.state === "reported" || c.state === "passed"; })) key = "deal.closing.partial";
      // The un-named footer ("These records are unchanged ... signed") only where this page itself ran the signatures check; a result that came
      // from a verifier, however it passed, says "The verifier reported" or names the holder's own verifier (Sherlock2 on 4d2302e33).
      else if (records.length && records.every(function (c) { return c.state === "passed"; })) {
        var signing = records.find(function (c) { return c.key === "producer_signatures"; });
        var pageSigned = signing !== undefined && signing.state === "passed" && signing.ranPage === true;
        key = records.some(function (c) { return c.ownRan; }) ? "deal.closing.reported.own" : pageSigned || tail !== "keep" ? "deal.closing." + tail : "deal.closing.reported." + tail;
      }
      else if (records.some(function (c) { return c.state === "reported" || c.state === "passed"; })) key = "deal.closing.reported." + tail;
      else key = "deal.closing.unchecked";
    }
    // An adjudicator's copy may hold one side's records: the footer then does not say "both books" (#4010).
    if (mode === "adjudicator" && own(WORDS, key + ".one_book") && !model.sealed_steps.some(function (s) { return vof(s.book) === "other"; })) key += ".one_book";
    // With the other side's half passed or reported, what is not covered is their other records, not their own copy (#4010).
    var half = this.halfState(model);
    if ((half === "passed" || half === "reported") && own(WORDS, key + ".half")) key += ".half";
    // A shop that signed nothing has no copy of its own to ask about: the footer leaves that clause out.
    if (model.shop_unsigned && own(WORDS, key + ".unsigned")) key += ".unsigned";
    return key;
  };
  P.closing = function (model, list, verdict) {
    var key = this.closingKey(model, list, verdict);
    if (witnessOnlyFailure(model)) {
      // The signatures "passed" in the page's own words only where it, or the holder's verifier, checked them; else they are a report.
      var checked = list.some(function (c) { return c.key === "producer_signatures" && c.state === "passed"; });
      key = "deal.closing.failed.witness" + (checked ? "" : ".reported");
    }
    // The caveat on the seller's name and site, moved here from the seller block (#814 item 2), unchanged.
    var caveat = this.namedSeller(model) ? this.d.el("span", { "data-party-note": "" }, [" ", w("deal.party.card.note")]) : null;
    return this.d.el("p", { class: "cv-rcpt-closing", "data-surface": "closing" }, [w(key), this.paymentNote(model), caveat].filter(function (n) { return n; }));
  };

  // actionstate#3809 (x-deal-v1 PROFILE.md, "A replaced agreement"): the two sides' own copy that carries a replacement
  // says the newer terms are not shown; a copy that is neither side's own cannot carry one, and says so.
  P.replacementNote = function (model) {
    var key = model.replacement ? "deal.replaced.newer" : model.audience === "audit" || model.audience === "adjudicator" ? "deal.replaced.unknown" : null;
    return key === null ? null : this.d.el("p", { class: "cv-rcpt-closing", "data-surface": "replacement" }, [w(key)]);
  };

  // One block of the shared page skeleton: a wrapper that takes the marker the description names (receipt.css gives it no box
  // of its own). A block the description does not list is a template error, not a new block.
  function blockAttrs(id, attrs) {
    var known = SKELETON.blocks.some(function (b) { return b.id === id; });
    if (!known) throw new Error("the page skeleton has no block " + id);
    var marked = {};
    for (var k in attrs || {}) if (own(attrs, k)) marked[k] = attrs[k];
    marked[SKELETON.attribute] = id;
    return marked;
  }
  function block(d, id, kids) {
    return d.el("div", blockAttrs(id), kids);
  }

  // The x-deal-v1 drawer marks every word it shows with its source (`tagging`, section 5 of the view-model note).
  function drawDeal(doc, depth, model) {
    var dr = new Drawer(doc, depth, false);
    tagging = dr.d;
    try {
      return drawDealTagged(dr, depth, model);
    } finally {
      tagging = null;
    }
  }
  // The page, top to bottom (see "the R1 template" above). L0 holds everything a reader needs and the trust section;
  // the one disclosure is the L2 slot's, and the L1 slot stays empty. A check's technical rows, the records, the
  // raw envelope and the commands are in that disclosure.
  function drawDealTagged(dr, depth, model) {
    var d = dr.d;
    // D1 (ruled u660): only the holder's own private page says its times in the reader's zone; anything made to send is UTC.
    dr.utcTimes = drawShared || !dr.ownPage(model);
    dr.saysWho = !dr.utcTimes;
    ownRows = dr.ownPage(model);
    dr.guestRun = drawGuestRun;
    var verdict = dealVerdict(model);
    var checks = dr.checkList(model);
    var more = dr.moreRows(model, verdict);
    var warnings = checks.filter(function (c) { return c.state === "failed"; }).map(function (c) { return { question: c.key, text: c.text }; });
    var callout = dr.callout(model, verdict);
    var notices = dr.notices(model, verdict);
    var l0 = [d.el("div", { class: "cv-rcpt", "data-receipt-surface": "v1", "data-receipt-mode": dr.mode(model) }, [
      // The shared skeleton (#1282): header, answer, trust, body; the technical disclosure below is its proofs. The
      // verification banner is the core's, above the page, as the contract keeps it for a receipt (6.2, 9.1).
      block(d, "header", [
        dr.surfaceHeader(model),
        dr.asOfBar(model),
      ]),
      // One card, as the v14/v11 mocks draw it: the seller, the verdict, the tiles, the callout and the three status circles.
      block(d, "answer", [d.el("div", { class: "cv-rcpt-panel cv-rcpt-card-top" }, [
        dr.sellerCard(model),
        d.el("div", { class: "cv-rcpt-block cv-rcpt-hero" }, [dr.topLine(model, verdict, warnings)]),
        dr.tiles(model, verdict),
        callout,
        // This receipt draws no checked note: under an earlier-form checkpoint the sentence stands on the card (#3722).
        earlierFormSaid(map(model.verification)) ? d.el("p", {}, [d.el("span", { "data-earlier-form-why": "true" }, [w(earlierWhy(map(model.verification)))])]) : null,
        // Under a filled "Witnessed" stamp it also says whose check that is; the page drops this where its note at the top already does.
        earlierFormSaid(map(model.verification)) && verdict.line !== "failed" && dr.timeStamp(model).state === "filled" ? d.el("p", { "data-earlier-form-witness": "true" }, [w("verify.earlier_form.witnessed_not_page")]) : null,
      ].concat(notices, [
        dr.disclosure(model, verdict),
        dr.badges(checks, verdict, model),
      ]))]),
      block(d, "trust", [dr.trustSection(model, checks, verdict, [dr.aboutRow(model, verdict)])]),
      block(d, "body", [
        dr.timeline(model),
        dr.nextSection(model, more.next),
      ]),
    ].concat([
      dr.closing(model, checks, verdict),
      dr.replacementNote(model),
    ]))];
    // Technical details (#693): the host's slot, then the deal's parts it arranges there.
    var technical = [d.el("div", { "data-core-slot": "" }, []), d.el("div", { "data-td-parts": "" }, dr.technicalParts(model, verdict, checks))];
    var open = depth === "L1" || depth === "L2";
    return [
      d.el("div", { "data-level": "L0" }, l0),
      d.el("div", { "data-level": "L1" }, []),
      // The level slot itself is the proofs block: its disclosure stays its direct child.
      d.el("div", blockAttrs("proofs", { "data-level": "L2" }), [dr.kit.drilldown(w("layer.technical"), technical, open)]),
    ];
  }

  // ---- drawing: the composition section and the bilateral page ---------------

  function pairText(members) { return members[0] + " – " + members[1]; }
  function findingsText(findings) { return findings.length ? findings.join(", ") : "none"; }
  function claimText(c) { return c.findings.length ? c.status + " (" + c.findings.join(", ") + ")" : c.status; }
  // Python's json.dumps(v, ensure_ascii=False, separators=(",", ":")).
  function pyJson(v) {
    if (v === null || v === undefined) return "null";
    if (Array.isArray(v)) return "[" + v.map(pyJson).join(",") + "]";
    if (typeof v === "object") return "{" + Object.keys(v).map(function (k) { return JSON.stringify(k) + ":" + pyJson(v[k]); }).join(",") + "}";
    return JSON.stringify(v);
  }
  function corroborationText(c) {
    if (c.result === "redundant") return (c.report || "redundant, not corroborating") + " (" + c.reasons.join(", ") + ")";
    if (c.result === "corroborating") return "corroborating, on declared custody";
    return "not applicable: the join did not derive agree";
  }

  function compositionSection(dr, c) {
    var d = dr.d, kit = dr.kit;
    var out = [d.el("p", { "data-composition-status": c.status }, ["composed/v1 check: " + c.status])];
    if (c.findings.length) out.push(d.el("p", {}, ["findings: " + c.findings.join(", ")]));
    if (c.malformed) return kit.section("Composition", out, 3);
    out.push(d.el("p", {}, [COMPOSED_SCOPE]));
    out.push(kit.section("Composed digest", [kit.dataTable(["declared", "recomputed", "matches"],
      [[c.digest_declared, c.digest_recomputed || "uncomputable", c.digest_matches ? "yes" : "no"]])], 4));
    var rows = c.members.map(function (m) {
      return [m.id, m.observer, m.outcome, m.body, m.digest]
        .concat(m.claims !== null ? m.claims.map(claimText) : [NOT_APPLICABLE, NOT_APPLICABLE, NOT_APPLICABLE])
        .concat([m.refusal_signature || NOT_APPLICABLE, findingsText(m.findings)]);
    });
    out.push(kit.section("Members", [kit.dataTable(["member", "observer", "outcome", "body", "digest", "graph closure", "interval coverage",
      "per-record membership", "refusal signature", "findings"], rows)], 4));
    out.push(kit.section("Observers", [
      kit.dataTable(["observer", "role", "custody domain"], c.observers.map(function (o) { return [o.id, o.role, o.custody_domain]; })),
      d.el("p", {}, [COMPOSED_CUSTODY]),
    ], 4));
    var missing = c.closure_missing.length ? c.closure_missing.join(", ") : "none";
    out.push(kit.section("Composition closure", [
      d.el("p", { "data-closure-status": c.closure.status }, [c.closure.status + "; missing: " + missing + "; findings: " + findingsText(c.closure.findings)]),
    ], 4));
    if (!c.joins.length) {
      out.push(kit.section("Joins", [d.el("p", {}, ["No joins."])], 4));
      return kit.section("Composition", out, 3);
    }
    var joins = [kit.dataTable(["members", "basis", "declared", "derived", "result"], c.joins.map(function (j) {
      return [pairText(j.members), j.basis, j.declared, j.derived || "not derivable", j.result];
    }))];
    c.joins.forEach(function (j) {
      if (!j.differences.length) return;
      var lists = j.differences.map(function (diff) {
        return d.el("dl", { "data-pointer": diff.pointer }, [d.el("dt", {}, [diff.pointer])].concat(diff.values.map(function (x) {
          return d.el("dd", {}, [x.resolved ? x.member + ": " + pyJson(x.value) : x.member + ": does not resolve"]);
        })));
      });
      joins.push(d.el("div", { "data-differences": "true" }, [d.el("p", {}, ["Differing values: " + pairText(j.members)])].concat(lists)));
    });
    out.push(kit.section("Joins", joins, 4));
    out.push(kit.section("Agreement", [kit.dataTable(["members", "result"], c.corroboration.map(function (x) {
      return [pairText(x.members), corroborationText(x)];
    }))], 4));
    return kit.section("Composition", out, 3);
  }

  // bilateral._token: an enum's words, or the token itself when there are none.
  function enumToken(prefix, value, src, nullable) {
    var t = word(prefix + "." + value);
    if (!marking || !src) return truthy(t) ? t : value;
    // A member the report leaves null is said by the pack's word for "not derivable", chosen by that null.
    if (nullable && truthy(t)) return WW(prefix + "." + value, {}, src);
    return truthy(t) ? VT(prefix, value, src) : VS(value, src);
  }

  function drawBilateral(doc, depth, model) {
    var dr = new Drawer(doc, depth, false);
    var d = dr.d, kit = dr.kit;
    var drawn = model.parties.map(function (p) {
      markScope = p.src && p.src.bundle ? p.src.bundle : null;
      try {
        var side = new Drawer(doc, depth, p.seller !== null);
        // The page's own checkpoint went unchecked: neither side's section claims its places in the log (#1422).
        side.checkpointOpen = model.verification.checkpoint_open === true;
        if (p.seller !== null) return side.sellerLevels(p.seller);
        return side.levels(p.receipt);
      } finally {
        markScope = null;
      }
    });
    var heading = function (party) {
      return w("party.heading", { role: party.role ? VS(party.role, party.sources.role) : w("party.role_undeclared"), member: VS(party.member, party.sources.member) });
    };
    var keep = model.parties.some(function (p) { return p.audience === "keep"; });
    var one = model.parties.length === 1;
    var l0 = [d.el("h2", {}, [w(one ? "bilateral.title.one_sided" : "bilateral.title")]), dr.checkedNote(model.verification)];
    if (keep) l0.push(dr.privateBanner());
    var dealText;
    if (model.deal_state === "agree" && model.deal !== null) dealText = w(one ? "deal.one" : "deal.agree", { deal: VS(model.deal, model.sources && model.sources.deal) });
    else if (model.deal_state === "mismatch") dealText = w("deal.mismatch", { deals: VD("named_deals", model.named.join(", "), model.party_srcs) });
    else dealText = w("deal.unnamed");
    l0.push(d.el("p", { "data-deal-state": model.deal_state }, [dealText]));
    // A one-sided page's joins all derive one_sided, which its case line
    // says; they stay in L2's composition section.
    if (one) {
      // no joins section in L0
    } else if (!model.joins.length) {
      l0.push(kit.section(w("joins.heading"), [d.el("p", {}, [w("joins.none")])], 3));
    } else {
      l0.push(kit.section(w("joins.heading"), [d.el("ul", {}, model.joins.map(function (jv) {
        var j = jv.join, c = jv.corroboration;
        var derived = j.derived || "not_derivable";
        var parts = [d.el("span", {}, [w("join.line", { basis: enumToken("join.basis", j.basis, subSrc(jv.src, "/basis")), declared: enumToken("join.state", j.declared, subSrc(jv.src, "/declared")), derived: enumToken("join.state", derived, subSrc(jv.src, "/derived"), j.derived === null || j.derived === "") })])];
        if (j.result === "join_state_mismatch") parts.push(d.el("span", {}, [" " + WW("join.result.join_state_mismatch", {}, subSrc(jv.src, "/result"))]));
        var cat = jv.corroboration_src;
        if (c && c.result === "corroborating") parts.push(d.el("span", {}, [" " + WW("corroboration.corroborating", {}, subSrc(cat, "/result"))]));
        else if (c && c.result === "redundant") parts.push(d.el("span", {}, [" " + WW("corroboration.redundant", { reasons: VL(c.reasons.map(function (x, ri) { return VS(x, subSrc(cat, "/reasons/" + ri)); }), ", ") }, subSrc(cat, "/result"))]));
        return d.el("li", {
          "data-join-basis": j.basis, "data-join-declared": j.declared, "data-join-derived": derived, "data-join-result": j.result,
          "data-corroboration": c ? c.result : "none",
        }, parts);
      }))], 3));
    }
    var halves = model.parties.map(function (party, i) {
      var levels = drawn[i];
      var section = kit.section(heading(party), [levels.headline].concat(levels.notes), 3);
      var attrs = { "data-party": party.member, "data-cut": party.audience };
      // On the holder's page their own copy is ours; every other copy is theirs, as received.
      // In a report the reader may not be the owner, so the owner's side is
      // named, not "your" (Sherlock2, #386).
      if (party.audience === "keep") return dr.half("ours", w(dr.carrier === "page" ? "sides.ours.page" : sharedCarrier(dr.carrier) ? "sides.ours.shared" : "sides.ours"), [section], attrs);
      var label = keep ? w("sides.theirs") : w("sides.half", { role: party.role ? VS(party.role, party.sources.role) : w("party.role_undeclared") });
      return dr.half("theirs", label, [section], attrs);
    });
    if (model.missing !== null) halves.push(dr.missingHalf(model.missing, keep));
    l0.push(dr.sides(model.case, halves, keep));
    if (!one) l0.push(d.el("p", { class: "cv-muted" }, [w("parts.own")]));
    var l1 = model.parties.map(function (p, i) { return d.el("div", { "data-party": p.member }, [kit.section(heading(p), drawn[i].l1, 3)]); });
    var l2 = dr.core ? [] : [d.el("div", { "data-td-verification": "" }, [kit.verificationDetails(model.verification)])];
    if (model.bundle_digest) {
      l2.push(d.el("p", {}, [w("l2.bundle_digest"), " ", d.el("span", { class: "cv-mono", "data-bundle-digest": "true" }, [VS(model.bundle_digest, model.sources && model.sources.bundle_digest)])]));
    }
    var composition = compositionSection(dr, model.composition);
    // The composition section is the page verifier's composed/v1 result in words: every text in it follows from that result.
    if (marking) markTexts(composition, "composition", [{ checked: "composition", path: "" }]);
    l2.push(d.el("div", { "data-composition": "true" }, [kit.section(w("l2.composition"), [composition], 3)]));
    // A carried seller copy names its records as its own page does (#1177): the list sits in that copy's block.
    model.parties.forEach(function (p, i) { l2.push(d.el("div", { "data-party": p.member }, [kit.section(heading(p), drawn[i].l2, 3), p.seller !== null ? dr.sellerRoles(p.seller) : null])); });
    return dr.page(l0, w("depth.l1"), l1, depth === "L1" || depth === "L2", l2, depth === "L2", [keep ? dr.actions(model.case) : null, dr.recheck(model, model.deal, "deal", model.sources && model.sources.deal)]);
  }

  // ---- the provider's own receipt (provider.py) ------------------------------
  // capsuleviewer.receipt.provider/v0: the page for a bundle of one exchange a
  // Mesh node served, or was asked to serve and recorded as failed or sent on
  // with no response (#465), and the payments it received for it (capsules-plugin
  // provider-receipt-bundle, Mesh-LLM/capsules-plugin#134). Not a deal
  // receipt: the root is the node's own record of the exchange it served
  // (x-mesh-poc-v1) and every other record is a settled payee_observed leg.
  // It reads no request or response text and nothing of who asked.

  var PROVIDER_POC = "x-mesh-poc-v1";
  var PROVIDER_LEG = "payee_observed";
  var LN_HASH = /^[0-9a-f]{64}$/;

  // provider.payment_hash: the Lightning payment hash a leg names (payment_ref
  // of type ln.payment_hash, 64 lowercase hex digits), what the wallet shows
  // (Sherlock2 on #520); null for any other reference or none.
  function paymentHash(settlement) {
    var ref = map(get(settlement, "payment_ref"));
    var value = get(ref, "value");
    return get(ref, "type") === "ln.payment_hash" && typeof value === "string" && LN_HASH.test(value) ? value : null;
  }
  var CANONICAL_UINT = /^(?:0|[1-9][0-9]*)$/;

  // The sum of two canonical integer strings, digit by digit.
  function addDigits(a, b) {
    var out = "", carry = 0;
    for (var i = a.length - 1, j = b.length - 1; i >= 0 || j >= 0 || carry; i--, j--) {
      var s = (i >= 0 ? +a[i] : 0) + (j >= 0 ? +b[j] : 0) + carry;
      out = (s % 10) + out;
      carry = s >= 10 ? 1 : 0;
    }
    return out.replace(/^0+(?=.)/, "");
  }

  // provider.amount_text: an AAC exact amount (exactly value, assetCode and
  // assetScale; a canonical integer string, a code, a scale of 0 to 255) with
  // its unit. A BTC amount at scale 11 reads in sat or msat (amountText); any other is shown as
  // sealed, never converted. null when it is not one: the page then shows
  // nothing rather than a number with no unit. `msat` is the value in msat,
  // for the total.
  function providerAmount(amount) {
    if (!isMap(amount)) return null;
    var keys = Object.keys(amount).sort();
    if (keys.join(",") !== "assetCode,assetScale,value") return null;
    var value = amount.value, code = amount.assetCode, scale = amount.assetScale;
    if (typeof value !== "string" || !CANONICAL_UINT.test(value)) return null;
    if (typeof code !== "string" || code === "" || int(scale) === null || scale < 0 || scale > 255) return null;
    // Only scale 11 is counted in msat (and summed into the total); another scale is shown as sealed, as the provider's twin
    // does (the receipt of an exchange served is its record's own words).
    if (code === "BTC" && scale === 11) return { text: amountText(value, "BTC", 11), msat: value };
    // A US dollar amount reads "$200.00" on every page (#1783).
    if (code === "USD") return { text: amountText(value, "USD", scale), msat: null };
    return { text: value + " × 10^-" + scale + " " + code, msat: null };
  }

  // One row's two bitcoin amounts, the amount received and the fee for receiving it, read in one unit: both in sat when
  // each is a whole sat, else both in msat (comparedAmountTexts). `beside` is the other amount; `beside` or `amount` not
  // a bitcoin one leaves `amount` as it reads alone.
  function providerPair(amount, beside) {
    var one = providerAmount(amount), other = providerAmount(beside);
    if (one === null) return null;
    // Zero keeps its one ruled form, in sat (capsule-viewer#844).
    return one.msat === null || one.msat === "0" || other === null || other.msat === null ? one.text : comparedAmountTexts([one.msat, other.msat])[0];
  }

  var ISO_OFFSET = /^(\d{4})-(\d{2})-(\d{2})[Tt ](\d{2}):(\d{2})(?::(\d{2})(\.\d+)?)?([Zz]|[+-]\d{2}(?::?\d{2})?)$/;
  // provider._utc: a time with its offset (RFC 3339, seconds optional, the
  // offset as +05, +0500 or +05:00), as the same instant in UTC
  // ("2026-10-30T19:50:00Z", said in words by plainTime), or "?" when it is not one, has no offset or
  // falls outside years 1 to 9999. Python's fromisoformat (3.11 and later)
  // also reads spellings no provider bundle carries, and this shows "?" for
  // each: another separator than T, t or a space, an hour with no minutes, a
  // basic-format time, a comma before the fraction, 24:00, an offset with
  // seconds (js-tests/receipt_provider.test.js).
  function providerUtc(stamp) {
    var m = ISO_OFFSET.exec(stamp);
    if (m === null) return "?";
    var y = +m[1], mo = +m[2], da = +m[3], h = +m[4], mi = +m[5], s = m[6] === undefined ? 0 : +m[6];
    if (y < 1 || mo < 1 || mo > 12 || da < 1 || da > 31 || h > 23 || mi > 59 || s > 59) return "?";
    var base = new Date(0);
    base.setUTCFullYear(y, mo - 1, da);
    base.setUTCHours(h, mi, s, 0);
    // The date must exist as written (no 31 June).
    if (base.getUTCFullYear() !== y || base.getUTCMonth() !== mo - 1 || base.getUTCDate() !== da) return "?";
    var off = 0;
    if (m[8] !== "Z" && m[8] !== "z") {
      var digits = m[8].slice(1).replace(":", "");
      var oh = +digits.slice(0, 2), om = digits.length > 2 ? +digits.slice(2, 4) : 0;
      if (oh > 23 || om > 59) return "?";
      off = (m[8][0] === "-" ? -1 : 1) * (oh * 60 + om);
    }
    var when = new Date(base.getTime() - off * 60000);
    var year = when.getUTCFullYear();
    if (year < 1 || year > 9999) return "?";
    // toISOString writes years 1 to 9999 as four digits.
    return when.toISOString().slice(0, 19) + "Z";
  }

  // provider._is_leg: a payment this node received, only a settled one.
  function isProviderLeg(record) {
    var leg = map(get(record, "settlement"));
    return get(leg, "leg") === PROVIDER_LEG && get(leg, "sealer_role") === "payee" && get(leg, "status") === "settled";
  }

  // provider._REASONS: the failure classes a failed record may name
  // (capsules-plugin FailedExchange.class), each drawn in words; any other
  // value is drawn as no reason, never as its code.
  var PROVIDER_REASONS = ["payment_required", "refused", "upstream_error", "timeout", "dropped"];

  // provider._parts: the node's own record of the exchange, the legs and the
  // record's effect, when the bundle is exactly those. The effect is
  // confirmed (served), failed or dispatched (sent on, no response
  // recorded): each side keeps its half of a failed exchange too (Steven's
  // u1578 E and F, evidencebook#205; capsule-viewer#465). A failed exchange
  // may have no payment; any other needs one.
  function providerParts(v) {
    var records = get(v.bundle, "records");
    if (!Array.isArray(records) || !records.every(isMap)) return null;
    var root = get(v.bundle, "root");
    var exchange = records.filter(function (r) { return get(r, "capsule_id") === root; });
    var others = records.filter(function (r) { return get(r, "capsule_id") !== root; });
    if (exchange.length !== 1 || !others.every(isProviderLeg)) return null;
    var poc = get(map(get(map(get(exchange[0], "model_attestation")), "compute_attestation")), PROVIDER_POC);
    // The node's own record: a mesh exchange block naming its serving
    // provenance and not marked as another role.
    if (!isMap(poc) || !isMap(get(poc, "serving_provenance"))) return null;
    if ((own(poc, "role") ? poc.role : "served") !== "served") return null;
    // A summary of the failures a node did not seal one by one is not one exchange.
    if (own(poc, "unsealed_failures")) return null;
    var effect = get(map(get(exchange[0], "effect")), "status");
    if (effect !== "confirmed" && effect !== "failed" && effect !== "dispatched") return null;
    if (!others.length && effect !== "failed") return null;
    var reason = get(poc, "failure_class");
    return {
      exchange: exchange[0],
      legs: others,
      effect: effect,
      reason: effect === "failed" && PROVIDER_REASONS.indexOf(reason) >= 0 ? reason : null,
    };
  }

  // provider._text: a scalar as Python's str() writes it; "" for null, a map or
  // a list. A float such as 1.0 reads "1" here and "1.0" there; no provider
  // bundle writes a number where this reads text.
  function pyText(value) {
    if (value === null || value === undefined || typeof value === "object") return "";
    if (typeof value === "boolean") return value ? "True" : "False";
    return String(value);
  }

  // provider.build_model, field for field.
  function buildProvider(v) {
    var parts = v.verified ? providerParts(v) : null;
    if (parts === null) throw new Unavailable("not a provider's served exchange with its payments");
    var total = "0";
    var payments = parts.legs.map(function (leg) {
      var settlement = map(get(leg, "settlement"));
      var received = providerAmount(get(settlement, "received"));
      var fee = providerAmount(get(settlement, "receive_fee"));
      total = total !== null && received !== null && received.msat !== null ? addDigits(total, received.msat) : null;
      var id = pyText(get(leg, "capsule_id"));
      var shown = {
        received: providerPair(get(settlement, "received"), get(settlement, "receive_fee")),
        fee: providerPair(get(settlement, "receive_fee"), get(settlement, "received")),
      };
      var payment = { capsule_id: id, payment_hash: paymentHash(settlement), received: shown.received, fee: shown.fee };
      // An amount that reads as it does alone is derived from its own member; one said in the row's unit, from both.
      var amountSource = function (member, beside, alone) {
        var own = inRecord(id, "/record/settlement/" + member);
        return alone === null || shown[member === "received" ? "received" : "fee"] === alone.text
          ? { derived: "provider_amount", from: [own] }
          : { derived: "provider_pair", from: [own, inRecord(id, "/record/settlement/" + beside)] };
      };
      // A leg's amounts are its record's settlement members, formatted by providerAmount.
      payment.sources = sourcesOf(payment, {
        capsule_id: inRecord(id, "/record/capsule_id"),
        payment_hash: inRecord(id, "/record/settlement/payment_ref/value"),
        received: amountSource("received", "receive_fee", received),
        fee: amountSource("receive_fee", "received", fee),
      });
      return payment;
    });
    var exchangeId = pyText(get(parts.exchange, "capsule_id"));
    var model = {
      effect: parts.effect,
      reason: parts.reason,
      exchange_id: exchangeId,
      model: pyText(get(map(get(parts.exchange, "model_attestation")), "model_id")),
      served_at: providerUtc(pyText(get(parts.exchange, "timestamp"))),
      payments: payments,
      total: total === null ? null : amountText(total, "BTC", 11),
    };
    model.sources = sourcesOf(model, {
      effect: inRecord(exchangeId, "/record/effect/status"),
      reason: inRecord(exchangeId, "/record/model_attestation/compute_attestation/" + pointerKey(PROVIDER_POC) + "/failure_class"),
      exchange_id: inRecord(exchangeId, "/record/capsule_id"),
      model: inRecord(exchangeId, "/record/model_attestation/model_id"),
      served_at: { derived: "provider_utc", from: [inRecord(exchangeId, "/record/timestamp")] },
      // The sum of every leg's received amount, in msat.
      total: { derived: "provider_total", from: parts.legs.map(function (leg) { return inRecord(pyText(get(leg, "capsule_id")), "/record/settlement/received"); }) },
    });
    return model;
  }

  // ---- the provider receipt's trust section (capsule-viewer#832) ------------
  // What this page can say about who checked the record, from the page's own
  // check only: capsulectl's report never reaches this module (a provider
  // bundle has no x-deal extension, ts/src/verifier-report.ts
  // verifierReportReading). A row is passed or failed only for a check this
  // page ran itself (its strict claims and its own verifier's claims, read
  // from the context, never from env.verification, which a host may fill with
  // another verifier's answers); what the node itself recorded is reported by
  // the node; anything else is not checked here. Not on the frozen Python
  // twin's model: it is the viewer's own, like proof_file.

  // A witness receipt as the core reads one (ts/src/report-provenance.ts witnessEntries, isReceipt).
  var WITNESS_RECEIPT_FIELDS = ["ts_url", "entry_hash", "receipt_b64", "leaf_index", "tree_size"];

  // The page's own answer for one of its strict claims: "pass", "fail" or null (not run here).
  function strictClaim(context, name) {
    var strict = map(map(context).strict);
    var c = seq(strict.claims).map(map).find(function (x) { return x.name === name; });
    return c !== undefined && (c.status === "pass" || c.status === "fail") ? c.status : null;
  }

  // The witness row's state, by the core's rule (report-provenance.ts witnessStatus): "failed" when the
  // page's strict check failed a receipt, "absent" when the checkpoint carries none, "passed" when the page
  // passed one, else "named" (carried, not verified here). The witness named is the first readable receipt's
  // transparency-service address, with where the bundle holds it.
  function providerWitness(context) {
    var c = map(context);
    var carried = map(map(c.bundle).checkpoint).witnesses;
    var list = seq(carried);
    var strict = c.strict === undefined ? null : map(map(c.strict).witnesses);
    var results = strict !== null && Array.isArray(strict.receipts) && strict.receipts.length === list.length ? strict.receipts.map(map) : null;
    var entries = [];
    list.forEach(function (e, i) {
      var r = map(e);
      if (!isMap(e) || typeof r.ts_url !== "string" || !WITNESS_RECEIPT_FIELDS.every(function (k) { return own(r, k); }) || r.is_stub === true) return;
      entries.push({ index: i, url: r.ts_url, at: { bundle: "/checkpoint/witnesses/" + i + "/ts_url" }, passed: results !== null && results[i].status === "pass" });
    });
    // A failure names a witness only when the receipt that failed is one this page can name (Codex on #832).
    if (strict !== null && strict.status === "fail") {
      var failed = results === null ? undefined : entries.find(function (e) { return results[e.index].status === "fail"; });
      return { state: "failed", witness: failed === undefined ? null : failed };
    }
    // Entries carried but none a readable receipt (a stub, malformed, or not a list): not "no witness evidence".
    if (!entries.length) return { state: list.length || (carried !== undefined && carried !== null) ? "unreadable" : "absent", witness: null };
    var passed = entries.find(function (e) { return e.passed; });
    return passed !== undefined ? { state: "passed", witness: passed } : { state: "named", witness: entries[0] };
  }

  // Who made the record: one key named by every record, the producer-key extension and the checkpoint
  // (each where present), else every distinct record key and no claim that one node made it.
  function providerProducer(v) {
    var records = seq(get(v.bundle, "records")).map(map);
    var keys = [];
    records.forEach(function (r) {
      if (typeof r.key_id === "string" && !keys.some(function (k) { return k.value === r.key_id; })) keys.push({ value: r.key_id, at: inRecord(pyText(r.capsule_id), "/record/key_id") });
    });
    var declared = get(map(get(map(get(v.bundle, "extensions")), "producer-key/v1")), "public_key");
    var checkpoint = get(map(get(v.bundle, "checkpoint")), "key_id");
    // get() gives null for a key the bundle does not carry: an absent declaration does not disagree.
    var one = keys.length === 1 && records.every(function (r) { return r.key_id === keys[0].value; }) &&
      (declared == null || declared === keys[0].value) && (checkpoint == null || checkpoint === keys[0].value);
    return { one: one, keys: keys };
  }

  // The countersignature row from the page's own classification of each entry (evidence-graph-view.ts hands it to the
  // module as `countersigned`, the stamps' kinds): any invalid one failed; else a signature this page checked, by whose
  // key; else carried but not checked here. No entry is the "No countersignature" fact.
  function providerCountersigned(context) {
    var c = map(context);
    var carried = seq(c.countersignatures).length > 0;
    var kinds = seq(c.countersigned).map(function (x) { return countersignKind(get(map(x), "kind")); });
    var kind = !carried ? null
      : kinds.indexOf("invalid") >= 0 ? "failed"
      : ["resolved", "unresolved_signer", "not_independent"].find(function (k) { return kinds.indexOf(k) >= 0; }) || null;
    return { key: "countersigned", by: "page", state: kind === "failed" ? "failed" : kind !== null ? "passed" : "not_checked", carried: carried, kind: kind };
  }

  function providerTrust(v, model) {
    var context = v.context;
    // Each page-run row is the page's strict claim (Codex on #832): a plain claim may pass on values the page could
    // not authenticate.
    var strictState = function (name) {
      var s = strictClaim(context, name);
      return s === "pass" ? "passed" : s === "fail" ? "failed" : "not_checked";
    };
    var coverage = claim(map(map(context).verification).intervalCoverage);
    var selection = coverage.status === "withheld" && coverage.findings.indexOf("selection_not_checkable") >= 0;
    var producer = providerProducer(v);
    var completeness = map(get(v.bundle, "completeness"));
    // A record the file says it left out is not "missing" to the closure check, so the row says so when there is one.
    var declaredMissing = seq(completeness.missing).length > 0;
    // At a closure depth of 0 the check follows no link (AAC bundle.ts graph), so its pass says nothing about them.
    var noWalk = completeness.closure_depth === 0;
    // Any other depth is a walk from the root record only, as deep as the file asks (AAC bundle.ts graph): a record the
    // walk does not reach is never read, so a pass speaks only of the links it followed, at every depth (Codex on #832).
    var rows = [
      // With no record naming its key there is no key to check against (Sherlock2 on #832): both rows are not checked here.
      { key: "producer_signatures", by: "page", state: producer.keys.length ? strictState("signatures") : "not_checked", oneKey: producer.one, noKey: !producer.keys.length },
      { key: "checkpoint", by: "page", state: producer.keys.length ? strictState("checkpoint") : "not_checked", oneKey: producer.one, noKey: !producer.keys.length },
      { key: "per_record_membership", by: "page", state: strictState("per_record_membership") },
      { key: "graph_closure", by: "page", state: noWalk ? "not_checked" : strictState("graph_closure"), declaredMissing: declaredMissing, noWalk: noWalk },
      { key: "interval_coverage", by: "page", state: selection ? "not_checked" : strictState("interval_coverage"), selection: selection },
    ];
    if (model.payments.length) rows.push({ key: "payments", by: "producer", state: "reported" });
    rows.push({ key: "exchange", by: "producer", state: "reported", effect: model.effect });
    var witness = providerWitness(context);
    rows.push({ key: "witnesses", by: "page", state: witness.state === "passed" ? "passed" : witness.state === "failed" ? "failed" : "not_checked", witness: witness });
    rows.push(providerCountersigned(context));
    return { producer: producer, rows: rows };
  }

  // The provider's trust section (#832): the deal receipt's rows and marks (trustRows), under the pack's provider
  // words, drawn with their sources marked as the x-deal-v1 drawer marks (`tagging`, for this section only).
  function drawProviderTrust(doc, model) {
    var trust = model.trust;
    if (!trust) return null;
    var dr = new Drawer(doc, "L0", false);
    var d = dr.d;
    var outer = tagging;
    tagging = d;
    try {
      var T = "provider.trust.";
      // One rule for "this node" (Sherlock2 on #832): when the keys do not agree, every line that would say "this node" says
      // "the node that made this file" instead (each such word has a ".maker" form).
      var one = trust.producer.one;
      var tw = function (key, values) { return w(!one && own(WORDS, key + ".maker") ? key + ".maker" : key, values); };
      var mono = function (value, at) { return dr.val(value, at, "text", { class: "cv-mono" }); };
      // An absence (no witness entry, no countersignature) is a fact, not a check (u689, u325-3): a line of its own outside
      // the rows and the count; every other state of those two is a row.
      var isFact = function (r) { return (r.key === "witnesses" && r.witness.state === "absent") || (r.key === "countersigned" && !r.carried); };
      var facts = trust.rows.filter(isFact).map(function (r) {
        return d.el("p", { "data-trust-fact": r.key }, [tw(T + (r.key === "witnesses" ? "fact.no_witness" : "fact.no_countersignature"))]);
      });
      var rows = trust.rows.filter(function (r) { return !isFact(r); }).map(function (r) {
        var c = { key: r.key, by: r.by, state: r.state, badge: null, note: null, stated: false };
        // Each row's words follow what was found: whose key (one key, or the keys the records name), a declared gap,
        // and the coverage check's own result; never more than the check showed (Codex on the #832 plan).
        var variant = r.key === "exchange" ? "." + (r.effect === "confirmed" ? "confirmed" : r.effect === "failed" ? "failed" : "dispatched")
          : (r.key === "producer_signatures" || r.key === "checkpoint") && !r.oneKey ? ".keys"
          // A ○ closure row names the question, as the coverage row does; the hedged finding is a ✓ or ✗ title only (Sherlock2 on #1025).
          : r.key === "graph_closure" ? (r.state === "not_checked" ? ".question" : (r.declaredMissing ? ".declared" : "") + ".bounded")
          : r.key === "interval_coverage" && (r.state === "passed" || r.state === "failed") ? "." + r.state : "";
        c.text = tw(T + "row." + r.key + variant);
        if (r.key === "interval_coverage" && r.state === "not_checked") { c.note = tw(T + "row.interval_coverage." + (r.selection ? "note" : "not_run")); c.stated = true; }
        // A check this page ran that gave no answer says so on its face, with the reason (Sherlock2 on #832).
        if (["producer_signatures", "checkpoint", "per_record_membership", "graph_closure"].indexOf(r.key) >= 0 && r.state === "not_checked") { c.note = w(T + (r.noWalk ? "row.graph_closure.no_walk" : r.noKey ? "row.no_key" : "row.not_run")); c.stated = true; }
        // What this page did not check says so while the row is closed (actionstate#3000).
        if (r.key === "payments" || r.key === "exchange") { c.note = tw(T + "row." + r.key + ".note"); c.stated = true; c.face = true; }
        if (r.key === "witnesses") {
          var named = r.witness.witness;
          var who = named ? mono(named.url, named.at) : null;
          c.note = tw(T + "row.witnesses." + r.witness.state + (r.witness.state === "failed" && !who ? "_unnamed" : ""), who ? { witness: who } : {});
          c.stated = r.state === "not_checked";
        }
        if (r.key === "countersigned") { c.note = tw(T + "row.countersigned." + (r.kind === null ? "carried" : r.kind)); c.stated = r.state === "not_checked"; }
        if (r.state === "passed" && r.by === "page") c.pageRan = true;
        return c;
      });
      var count = function (state) { return rows.filter(function (c) { return c.state === state; }).length; };
      var summary = ["passed", "reported", "not_checked", "failed"].filter(function (st) { return count(st) > 0; }).map(function (st) {
        return tw(T + "summary." + st, { n: derivedNode(d, "tally", count(st), [{ pack: "id" }], { "data-where": "state=" + st }) });
      });
      var summaryLine = d.el("p", { class: "cv-rcpt-lede", "data-trust-summary": "" }, summary.reduce(function (acc, n, i) { return i ? acc.concat([" · ", n]) : [n]; }, []));
      var p = trust.producer;
      var signing = (trust.rows.find(function (r) { return r.key === "producer_signatures"; }) || {}).state;
      var producer = p.one
        // "Made by this node" only over a passed signature check; a failed one and one that did not run each say so (#2902).
        ? w(T + "producer.one" + (signing === "passed" ? "" : signing === "failed" ? "_failed" : "_unchecked"), { key: mono(p.keys[0].value, p.keys[0].at) })
        : !p.keys.length ? w(T + "producer.none")
        : w(T + "producer.keys", { keys: dr.joined(p.keys.map(function (k) { return mono(k.value, k.at); }), "comma") });
      return d.el("section", { class: "cv-rcpt-panel", "data-surface": "trust", "data-section": "trust" }, [
        d.el("h3", { class: "cv-rcpt-h" }, [w(T + "title")]),
        dr.note(tw(T + "legend"), { "data-trust-legend": "" }),
        summaryLine,
        d.el("p", { "data-trust-producer": p.one ? "one" : p.keys.length ? "keys" : "none" }, [producer]),
      ].concat(facts, [
        d.el("ul", { class: "cv-rcpt-proof" }, dr.trustRows(rows, [T + "fold.passed.one", T + "fold.passed"])),
      ]));
    } finally {
      tagging = outer;
    }
  }

  // provider.render, all in L0 (the twin's page has one level and shows the
  // payments expanded), under the title the twin's page heads it with. The
  // title addresses the owner ("Your receipt ..."), so a shared copy (a page
  // saved for anyone, or a report) draws none: its other lines speak of
  // "this node" (#395). The served time follows receipt-presentation.md R6
  // (Sherlock2 on #522): a data-time span the page says in the reader's zone,
  // in UTC words where nothing rewrites it, never with seconds; a shared copy
  // keeps the UTC words, since it is read elsewhere (Sherlock2 on
  // capsules-plugin#408).
  function drawProvider(doc, depth, model) {
    var d = new Drawing(doc);
    var kit = new Kit(d);
    var S = model.sources || {};
    var mono = function (id) { return d.el("span", { class: "cv-mono" }, [id]); };
    var shared = sharedCarrier(drawCarrier);
    var stamp = model.served_at || "?";
    var shownAt = plainTime(stamp);
    var local = shownAt !== stamp && !shared;
    // The time is the exchange record's, in the reader's zone when the page says it so.
    var at = marking ? VD("provider_utc", shownAt, S.served_at && S.served_at.from, local ? stamp : "")
      : local ? d.el("span", { "data-time": stamp }, [shownAt]) : shownAt;
    // A failed or dispatched exchange was not served: its page says what the
    // record says, asks no "served" of its labels and heads it accordingly.
    var served = model.effect === "confirmed";
    // A failed exchange with no payment says so and draws no Received
    // section: no total, no "(0)", no empty table (Sherlock2, #470).
    // providerParts admits no payment only for a failed exchange; the effect
    // is checked here too, so a model handed to render directly never gets
    // the unpaid lines for a served or dispatched exchange.
    var unpaid = model.effect === "failed" && !model.payments.length;
    var tail = unpaid ? "_unpaid" : "";
    // Each line the effect picks names the exchange record's effect as the state that picked it.
    var by = S.effect ? { checked: "provider-state", path: "" } : null;
    var status = served ? null
      : model.effect === "dispatched" ? WW("provider.status.dispatched", {}, by)
      : model.reason !== null ? WW("provider.status.failed_reason" + tail, { reason: VT("provider.reason", model.reason, S.reason) }, by)
      : WW("provider.status.failed" + tail, {}, by);
    var metrics = [
      { label: WW(served ? "provider.model" : "provider.model_asked", {}, by), value: model.model ? VS(model.model, S.model) : "?" },
      { label: WW(served ? "provider.served_at" : "provider.recorded_at", {}, by), value: at },
    ];
    if (model.total !== null && !unpaid) metrics.push({ label: w("provider.total"), value: VS(model.total, S.total) });
    var notShown = w("provider.not_shown");
    // Each payment leads with its Lightning payment hash, in full, and its record id beside it (Sherlock2 on #520).
    var rows = model.payments.map(function (p) {
      var P = p.sources || {};
      return [p.payment_hash ? mono(VS(p.payment_hash, P.payment_hash)) : notShown, mono(V(p.capsule_id, P.capsule_id, "prefix16")), p.received ? VS(p.received, P.received) : notShown, p.fee ? VS(p.fee, P.fee) : notShown];
    });
    var table = kit.dataTable([w("provider.payment_hash"), w("provider.payment_record"), w("provider.received"), w("provider.fee")], rows);
    // The note comes before what it lists: the exchange record, then each
    // payment (#521). With no payment the note itself names the exchange record.
    var records = unpaid
      ? [d.el("p", { class: "cv-muted", "data-provider": "records" }, [WW("provider.records_note_unpaid", {}, by) + " ", mono(V(model.exchange_id, S.exchange_id, "prefix16"))])]
      : [
        d.el("p", { class: "cv-muted", "data-provider": "records" }, [WW("provider.records_note", {}, by)]),
        d.el("p", { "data-provider": "exchange-record" }, [w("provider.exchange_record") + " ", mono(V(model.exchange_id, S.exchange_id, "prefix16"))]),
        kit.drilldown(w("provider.received_count", { count: VD("ref_count", String(model.payments.length), model.payments.map(function (p) { return p.sources && p.sources.capsule_id; })) }), [table], true),
      ];
    // The closing line (#2511): only where this page checked the node's one key signed the records; it leaves out the
    // payments where none is listed and the model where the exchange was not served.
    var signed = model.trust && model.trust.producer.one && model.trust.rows.some(function (r) { return r.key === "producer_signatures" && r.state === "passed"; });
    var closing = !signed ? null : d.el("p", { "data-provider": "closing" }, [WW("provider.closing" + (model.payments.length ? "" : "_unpaid") + (served ? "" : "_unserved"), {}, by)]);
    var l0 = d.el("div", { "data-level": "L0" }, [
      sharedCarrier(drawCarrier) ? null : d.el("h2", {}, [WW(served ? "provider.title" : "provider.title_asked", {}, by)]),
      d.el("div", { class: "cv-provider-receipt", "data-module": moduleId("provider") }, [
        d.el("p", { "data-provider": "own-half" }, [w("provider.own_half")]),
        model.other_side === undefined ? null : new Drawer(doc, "L0", false).confirmedHalf(model.other_side, !sharedCarrier(drawCarrier) && !drawShared),
        status === null ? null : d.el("p", { "data-provider": "status", "data-effect": model.effect }, [status]),
        d.el("p", { "data-provider": "no-content" }, [WW("provider.no_content" + tail, {}, by)]),
        kit.metricGrid(metrics),
        d.el("p", { class: "cv-muted", "data-provider": "minute" }, [w("provider.minute_note")]),
        // How a reader can trust this record (#832): after what it records, above the record ids and payment hashes,
        // since nothing but plain words stands above a trust section (#556 V5).
        drawProviderTrust(doc, model),
      ].concat(records, [closing])),
    ]);
    // The re-check block (#531) sits where the deal receipts put theirs, the end of L1.
    var check = new Drawer(doc, "L0", false).recheck(model, model.exchange_id, "provider", model.sources && model.sources.exchange_id);
    return [l0, d.el("div", { "data-level": "L1" }, [check]), d.el("div", { "data-level": "L2" }, [tdTitle(d)])];
  }

  // ---- the modules (presentation contract: canRender, buildModel, render) ----

  // The module's manifest id: the x-deal-v1 module is /v1, every other /v0.
  function moduleId(kind) { return "capsuleviewer.receipt." + kind + (kind === "deal" ? "/v1" : "/v0"); }

  // The x-deal-v0 and provider drawers draw with their sources marked (drawMarked); the x-deal-v1 drawer marks as it draws.
  function marked(draw) { return function (doc, depth, model) { return codeSealed(drawMarked(doc, function () { return draw(doc, depth, model); })); }; }
  var DRAW = { unilateral: marked(drawUnilateral), seller: marked(drawSeller), bilateral: marked(drawBilateral), deal: drawDeal, provider: marked(drawProvider) };

  // Each backtick run of a sealed line's text as code, after the drawing, so
  // the values drawn with their sources are split only here.
  function codeSealed(levels) {
    levels.forEach(function (level) {
      level.querySelectorAll('[data-sealed-text="may-change"]').forEach(function (line) {
        var d = new Drawing(line.ownerDocument), texts = [], walk = line.ownerDocument.createTreeWalker(line, 4), n;
        while ((n = walk.nextNode())) if (/`[^`]+`/.test(n.nodeValue)) texts.push(n);
        texts.forEach(function (t) {
          // One fragment, not one argument per run: a long sealed line must not overflow the stack.
          var parts = d.doc.createDocumentFragment();
          withCode(d, t.nodeValue).forEach(function (p) { parts.appendChild(typeof p === "string" ? d.doc.createTextNode(p) : p); });
          t.replaceWith(parts);
        });
      });
    });
    return levels;
  }

  // A wording line's runs: the text between each pair of backticks as a
  // <code> element, the rest as text. The npm export's page lines drop the
  // same backticks (ts/src/receipt.ts, fill).
  function withCode(d, text) {
    return text.split(/`([^`]+)`/).map(function (part, i) {
      return i % 2 ? d.el("code", { class: "cv-mono" }, [part]) : part;
    }).filter(function (part) { return part !== ""; });
  }

  // The plugin's name never breaks at its hyphen (#1227): its run of a
  // line's text gets its own span, words unchanged.
  var PLUGIN_NAME = /(capsulectl-deal)/;
  function keepPluginName(d, parts) {
    return parts.reduce(function (out, part) {
      if (typeof part !== "string") return out.concat(part);
      return out.concat(part.split(PLUGIN_NAME).map(function (run, i) {
        return i % 2 ? d.el("span", { class: "cv-rcpt-nowrap" }, [run]) : run;
      }).filter(function (run) { return run !== ""; }));
    }, []);
  }

  // The page could not check the receipt here: no receipt, only the line
  // and where to check it, in the pack's words. Without Ed25519 the browser
  // checks nothing (row.cannot_check, row.cannot_check_pointer; Sherlock2,
  // capsule-viewer#392); an x-deal-v1 copy's report passes only under its
  // profile's own rule, which no page runs yet (reason "report_rule",
  // row.cannot_check.report_rule and its pointer; capsule-viewer#405); a
  // downgraded x-deal-v0 copy names no sealed report to check its text
  // against: what was left out and why, then capsulectl's verdict on such a
  // copy as a second line of the same block (reason "downgraded",
  // row.cannot_check.downgraded and its _verdict; Sherlock2 on capsule-viewer#452).
  // A command in those words is marked with backticks; the line draws it as
  // inline code, words unchanged, as text nodes so "<file>" stays text
  // (withCode; Sherlock2 on capsule-viewer#454).
  function cannotCheckLevels(doc, reason) {
    var d = new Drawing(doc);
    var attrs = { class: "cv-tone--caution", "data-cannot-check": "true" };
    if (reason) attrs["data-cannot-check-reason"] = reason;
    var line = reason === "downgraded"
      ? d.el("div", attrs, [d.el("p", {}, [w("row.cannot_check.downgraded")]), d.el("p", {}, withCode(d, w("row.cannot_check.downgraded_verdict")))])
      : d.el("p", attrs, reason === "report_rule"
        ? keepPluginName(d, withCode(d, w("row.cannot_check.report_rule") + " " + w("row.cannot_check.report_rule_pointer")))
        : [w("row.cannot_check") + ". " + w("row.cannot_check_pointer")]);
    return [d.el("div", { "data-level": "L0" }, [line]), d.el("div", { "data-level": "L1" }, []), d.el("div", { "data-level": "L2" }, [])];
  }
  var TITLES = { unilateral: "page.title", seller: "seller.title", bilateral: "bilateral.title", deal: "deal.title", provider: "provider.title" };

  // The kit stylesheet, the receipt's dark overrides and its own rules
  // (receipt.css, #429), each once per document under its own id (their
  // bytes are what the manifest's style_sha256 pins). The kit's other modules insert the same kit.css under
  // "cv-kit-css", so the overrides never ride on it: whichever module draws
  // first, a receipt gets them, and they apply only inside a receipt
  // ([data-receipt-module]), never to another module's card (#391).
  function insertStyle(doc, id, css) {
    if (!css || doc.getElementById(id)) return;
    var style = doc.createElement("style");
    style.id = id;
    style.textContent = css;
    (doc.head || doc.documentElement).appendChild(style);
  }
  function ensureStyle(doc) {
    insertStyle(doc, "cv-kit-css", KIT_CSS);
    insertStyle(doc, "cv-receipt-dark-css", KIT_DARK_CSS);
    insertStyle(doc, "cv-receipt-css", RECEIPT_CSS);
  }

  // One module. `env` is what the page's runtime does not hand a module (see
  // the file comment); a page's module takes the defaults. The tests give the
  // Python twin's inputs instead, to compare the two.
  //   audience        the page's audience, or null (the copy's own)
  //   verification    context -> the kit's VerificationResult
  //   assurance       context -> {bundle_digest, witnesses, countersignatures}
  //   composition     view -> the composed/v1 result, or null
  //   memberContext   (bundle, member id) -> a carried copy's context (or a promise of one)
  //   reportCheck     bundle -> "pass", "fail" or null (or a promise of one): the page
  //                   runtime's check of the copy's standalone report, asked on a page
  //                   (no assurance given) for the copy itself, not for a carried copy
  //   preimageCheck   (payment_ref, preimage) -> "PASS", "FAIL", "NOT_PRESENT",
  //                   "NOT_CHECKED" (or a promise of one): one Lightning leg's proof,
  //                   asked on a page for the x-deal-v0 settlement line
  function createModule(kind, env) {
    if (!own(DRAW, kind)) throw new Error("no receipt module " + kind);
    var e = {
      audience: env && env.audience !== undefined ? env.audience : null,
      verification: (env && env.verification) || pageVerification,
      assurance: (env && env.assurance) || function (context) { return pageAssurance(context, kind === "deal" ? EXTENSION_V1 : EXTENSION); },
      composition: (env && env.composition) || compositionOf,
      memberContext: (env && env.memberContext) || pageMemberContext,
      reportCheck: (env && env.reportCheck) || pageReportCheck,
      preimageCheck: (env && env.preimageCheck) || pagePreimageCheck,
      // The page says each time in the reader's zone; the parity tests leave it off to compare with the script-free twin.
      localTime: !!(env && env.localTime),
    };
    // Sherlock2 on capsule-viewer#392: a page whose own check cannot run in
    // full here (no strict result: this browser has no Ed25519) draws no
    // receipt, only the can't-check line and where to check it. A verifier's
    // report given in env (capsulectl's) is not this page's own check.
    var cannotCheckHere = function (context) {
      return !(env && env.verification) && map(context).strict === undefined;
    };
    // On a page (no verifier's assurance given) the copy's own standalone
    // report is asked about before its model is built. A composed copy's
    // carried copies are not asked about yet (#401): a carried copy whose
    // report is standalone stays unread, as before.
    var pageChecks = !(env && env.assurance);
    // An x-deal-v1 copy on a page whose verifier reports no check of its
    // standalone report: that report passes only under the profile's own
    // rule, which no page runs yet (#405), so the page draws no receipt and
    // says so, once the bundle itself verified. A verifier's report given in
    // env (capsulectl's) is read as before.
    var reportRuleNotRun = function (context) {
      if (!pageChecks || kind !== "deal") return false;
      var c = map(context);
      if (!own(map(get(map(c.bundle), "extensions")), STANDALONE_EXTENSION)) return false;
      if (reportChecked(c.verification, EXTENSION_V1) !== null) return false;
      return view(context, e).verified === true;
    };
    // The x-deal-v0 receipts: the buyer's and the seller copy, whose own
    // payment lines follow the settlement line (P.sellerPayment).
    var settles = kind === "unilateral" || kind === "seller";
    // A downgraded x-deal-v0 copy (capsule-viewer#452): its x-deal-v0 block
    // names no sealed report, as a page from before reports were sealed or a
    // hand-edited one carries its report text inline. Nothing sealed is there
    // to check that text against, so once the bundle itself verified the page
    // draws one line saying so in place of the receipt and reads nothing from
    // the block. capsulectl deal verify calls such a copy INVALID
    // (sealed_report_not_named), so this holds whatever verifier report env gives.
    // It does not call a sale's copy that, whose section names no sealed report
    // either (actionstate#4259; saleCopy).
    var downgraded = function (context) {
      if (!settles) return false;
      var extensions = map(get(map(map(context).bundle), "extensions"));
      if (!own(extensions, EXTENSION)) return false;
      if (str(get(map(get(extensions, EXTENSION)), "sealed_report")) !== null) return false;
      var v = view(context, e);
      return v.verified === true && !saleCopy(v);
    };
    var build = function (context) {
      if (cannotCheckHere(context)) return { cannot_check: true };
      if (downgraded(context)) return { cannot_check: true, reason: "downgraded" };
      if (reportRuleNotRun(context)) return { cannot_check: true, reason: "report_rule" };
      var asked = [
        // A provider bundle carries no sealed report.
        pageChecks && kind !== "deal" && kind !== "provider" ? askReportCheck(context, e.reportCheck) : null,
        // The settlement line's Lightning proof, on the x-deal-v0 receipts only.
        pageChecks && settles ? askSettlementCheck(context, e.preimageCheck) : null,
      ].filter(function (p) { return p !== null; });
      var built = asked.length ? Promise.all(asked).then(function () { return buildChecked(context); }) : buildChecked(context);
      var notices = kind === "deal" ? map(get(map(get(map(context).bundle, "extensions")), NOTICES_EXTENSION)) : {};
      if (!Object.keys(notices).length) return built;
      return Promise.resolve(built).then(function (model) {
        if (!model || model.cannot_check === true || !model.report || model.report.audience !== "keep") return model;
        return readNotices(context, model, notices).then(function (read) {
          model.notices = read;
          return model;
        });
      });
    };
    // The lines the viewer draws and the frozen Python twin never does
    // (capsule-viewer#383, Sherlock2's ruling on the deal-view lines), on the
    // receipt model the copy notes draw from: the settlement line (see
    // settlementOf), who the deal was with (counterpartyOf), whether each
    // act came after the holder's yes (afterYesModel), the sealed report's
    // authority blocks (authorityOf) and the referee an adjudicator's copy
    // names (refereeOf).
    var withViewerLines = function (v, receipt) {
      if (settles) {
        var line = settlementOf(v, pageChecks && SETTLEMENT_CHECKS !== null ? SETTLEMENT_CHECKS.get(v.context) : undefined);
        if (line !== null) receipt.settlement = line;
      }
      var reader = new Reader(v);
      var sealed = reader.sealedReport();
      var raw = sealed[1];
      var checkedAt = {};
      var named = counterpartyOf(reader, raw, checkedAt);
      if (named !== null) receipt.counterparty_named = named;
      var authority = authorityOf(raw);
      if (authority !== null) receipt.authority_sealed = authority;
      var referee = refereeOf(reader, raw);
      if (referee !== null) receipt.referee = referee;
      var yes = afterYesModel(v);
      if (yes !== null) receipt.after_yes = yes;
      // Where each of these lines was read, beside the receipt's own sources. The settlement line and the
      // after-yes line are this page's own computation over the copy's records (settlementOf, afterYesOf).
      var inReport = function (path) { return inRecord(sealed[0], "/agent_input/report" + path); };
      // The settlement line and the after-yes line carry their own `src` (settlementOf, afterYesModel).
      var lines = sourcesOf(receipt, {
        // The accepted words, from the acceptance openings; who, from each opening value whose fingerprint
        // this page recomputed (a value that did not is not a source).
        counterparty_named: { derived: "counterparty_openings", from: [own(raw, "acceptance_openings") ? inReport("/acceptance_openings") : null].concat(Object.keys(checkedAt).sort().map(function (kind) {
          return inReport("/counterparty_openings/steps/" + checkedAt[kind] + "/" + kind);
        })) },
        authority_sealed: inReport("/authority"),
        referee: inRecord(sealed[0], "/agent_input/referee"),
      });
      receipt.sources = receipt.sources || {};
      Object.keys(lines).forEach(function (k) { receipt.sources[k] = lines[k]; });
    };
    // The copy as this page carries it, for the re-check block (#531): the file `capsulectl ... verify --bundle`
    // reads, or null when it cannot be written back exactly. The frozen Python twin has none (VIEWER_FIELDS).
    var withProofFile = function (v, model) { model.proof_file = proofFile(v.bundle); return model; };
    var buildChecked = function (context) {
      var v = view(context, e);
      if (kind === "provider") { var served = buildProvider(v); served.trust = providerTrust(v, served); var confirmedPayer = otherSide(v, "provider"); if (confirmedPayer !== null) served.other_side = confirmedPayer; return withProofFile(v, served); }
      if (kind === "deal") return buildDeal(v, e.audience);
      if (kind === "bilateral") {
        var both = buildBilateral(v, e, pageChecks);
        return both && typeof both.then === "function" ? both.then(function (m) { return withProofFile(v, m); }) : withProofFile(v, both);
      }
      if (kind === "seller") {
        var sale = buildSeller(v, e.audience);
        withViewerLines(v, sale.receipt);
        withProofFile(v, sale.receipt);
        return sale;
      }
      // A seller's copy, by its packaging or by its own sealed records, is
      // never shown as a buyer's receipt.
      if (sellerKindEngaged(v) || sealedSide(v) === "seller") throw new Unavailable("a seller's copy is the seller receipt's");
      var receipt = buildReceipt(v, e.audience);
      withViewerLines(v, receipt);
      withProofFile(v, receipt);
      return receipt;
    };
    var declined = function (err) {
      if (err instanceof Unavailable) return false;
      throw err;
    };
    return {
      manifest: kind === KIND ? MANIFEST : { id: moduleId(kind) },
      title: w(TITLES[kind]),
      // Declining is canRender's answer: nothing of this module is shown.
      canRender: function (context) {
        try {
          var built = build(context);
          if (built && typeof built.then === "function") return built.then(function () { return true; }, declined);
          return true;
        } catch (err) {
          return declined(err);
        }
      },
      buildModel: build,
      // Draws into host.L0, host.L1 and host.L2 at host.depth.
      render: function (model, host) {
        var doc = host.L0.ownerDocument;
        var depth = DEPTHS.indexOf(host.depth) >= 0 ? host.depth : "L0";
        ensureStyle(doc);
        var carried = host.L0.closest ? host.L0.closest("[data-receipt-carrier]") : null;
        var mark = carried ? carried.getAttribute("data-receipt-carrier") : null;
        drawCarrier = mark === "report" || mark === "page" ? mark : null;
        var core = host.L2.previousElementSibling;
        drawCore = core && core.getAttribute("data-region") === "L2-core" ? core.getAttribute("data-checked-id") || null : null;
        drawShared = !!(host.trust && host.trust.copy === "shared");
        drawGuestRun = host.guestRun === true;
        var levels;
        try {
          drawSide = model && (model.role === "seller" || model.role === "buyer") ? model.role : null;
          levels = model && model.cannot_check === true ? cannotCheckLevels(doc, model.reason) : DRAW[kind](doc, depth, model);
        } finally {
          drawCarrier = null;
          drawSide = null;
          drawCore = null;
          drawGuestRun = false;
        }
        // A shared copy keeps the UTC the drawing wrote; only an own copy says its times in the reader's zone. The copy's
        // own audience says which it is, also when it is opened with nothing around it (#3689).
        var cuts = model && model.parties ? model.parties.map(function (p) { return p.audience; }) : [model && ((model.receipt || model).report || {}).audience];
        var inReadersZone = e.localTime && !drawShared && !sharedCarrier(mark) && cuts.some(function (cut) { return !cut || cut === "keep"; });
        drawShared = false;
        // One text node per run of text, as the Python twin's HTML parses: the
        // browser shapes each text node on its own, so a run built from several
        // would lay out a fraction of a pixel differently.
        levels.forEach(function (level) { level.normalize(); });
        var wraps = [];
        [host.L0, host.L1, host.L2].forEach(function (region, i) {
          var wrap = doc.createElement("div");
          wrap.className = "cv-kit";
          wrap.setAttribute("data-receipt-module", moduleId(kind));
          wrap.appendChild(levels[i]);
          region.appendChild(wrap);
          if (inReadersZone) localTimes(wrap);
          wraps.push(wrap);
        });
        // A page that runs no script is built beside the builder's own content and saved alone, so it keeps its ids.
        if (!(host.views && host.views.noScript)) keepIdsOwn(doc, wraps);
      },
    };
  }

  // Two receipts in one document (capsule-viewer#1197): a tip or half-page id the document already holds takes the lowest
  // free "-<n>" here, and this drawing's own references follow. The document is the only thing separate copies of this
  // script share; receipts drawn into a host outside the document are not seen. A half's page and its link share one base.
  function keepIdsOwn(doc, wraps) {
    var selector = '[id^="cv-rcpt-tip-"], [id^="cv-half-"]';
    if (!wraps.some(function (wrap) { return wrap.querySelector(selector); })) return;
    var within = function (node) { return wraps.some(function (wrap) { return wrap.contains(node); }); };
    var all = function (selector) {
      return wraps.reduce(function (found, wrap) { return found.concat(Array.prototype.slice.call(wrap.querySelectorAll(selector))); }, []);
    };
    var taken = new Set();
    Array.prototype.forEach.call(doc.querySelectorAll("[id]"), function (node) { if (!within(node)) taken.add(node.id); });
    var renamed = new Map();
    all(selector).forEach(function (node) {
      var old = node.id;
      var tail = /^cv-half-.*-link$/.test(old) ? "-link" : "";
      var base = old.slice(0, old.length - tail.length);
      var held = function (id) { return taken.has(id) || taken.has(id + "-link"); };
      if (!held(base)) return;
      var n = 2;
      while (held(base + "-" + n)) n++;
      node.id = base + "-" + n + tail;
      renamed.set(old, node.id);
    });
    all("[aria-controls]").forEach(function (node) {
      var id = renamed.get(node.getAttribute("aria-controls"));
      if (id) node.setAttribute("aria-controls", id);
    });
    all('a[href^="#"]').forEach(function (node) {
      var id = renamed.get(node.getAttribute("href").slice(1));
      if (id) node.setAttribute("href", "#" + id);
    });
  }

  var module = createModule(KIND, { localTime: true });

  root.CapsuleViewerReceipt = {
    // The published sample referee (#3631), supplied by the embedding program: its rules' digests and its entries,
    // { key_id, host } with the host's name optional (the shipped module names no company). Each entry is a referee that
    // is not independent. None is pinned until it is published.
    referee: { rules: [], entries: [] },
    // The bytes a refusal notice is signed over, for a test against the producer's vector.
    refusalText: refusalText,
    KIND: KIND,
    MANIFEST: MANIFEST,
    WORDS: WORDS,
    PACK: PACK,
    KIT_CSS: KIT_CSS,
    module: module,
    createModule: createModule,
    roleOf: roleOf,
    Unavailable: Unavailable,
    checkOpening: checkOpening,
    sellerOf: sellerOf,
    // The seal a receipt draws for a mood, so the seal test draws every mood, "Waiting for you" too.
    drawSeal: function (doc, mood) { return P.seal.call({ d: { doc: doc } }, mood); },
    recordDigest: recordDigest,
    sha256Hex: sha256Hex,
    utf8: utf8,
    jcs: jcs,
    formatAmount: formatAmount,
    amountText: amountText,
    shownRows: shownRows,
    bandFloorText: bandFloorText,
    providerAmount: providerAmount,
    providerPair: providerPair,
    providerUtc: providerUtc,
    plainTime: plainTime,
    localTimes: localTimes,
    nameWitnesses: nameWitnesses,
    // How the model reads one report entry or the legs, so the source test (js-tests/receipt_v0_sources.test.js)
    // rebuilds a value from the entry its source names and compares the whole of it.
    entryReaders: {
      item: function (e, stepsKey) { return items([e], stepsKey)[0] || null; },
      told: function (e) { return told(map(e)); },
      deadline: function (e) { return deadline(map(e)); },
      merchant: function (e) { return merchant(map(e)); },
      journey: function (e) { return journeyOf([e])[0] || null; },
      authorityBlocks: function (list) { var a = authorityOf({ authority: list }); return a === null ? [] : a.blocks; },
      // The line a journey move reads as, as the drawer words it ("<who> · <what>"), for one report entry and the carrier.
      journeyLine: function (e, carrier) {
        var was = marking, wasCarrier = drawCarrier;
        marking = false;
        drawCarrier = carrier || null;
        try {
          var move = journeyOf([e])[0];
          if (!move) return null;
          var mover = word("journey_by." + move.by) || wText("journey_by.unknown");
          var label = new Drawer(null, "L0", false).journeyLabel(move);
          return label ? mover + " · " + label : mover;
        } finally { marking = was; drawCarrier = wasCarrier; }
      },
      sizeLabel: function (band) { return bandLabel(band); },
      legBand: function (settlements) { return legBand(settlements.map(function (s) { return { settlement: map(s) }; })); },
    },
    // The anti-hardcode test's formatters and derivations (capsule-viewer#488), unit-tested there.
    FORMATS: FORMATS,
    DERIVATIONS: DERIVATIONS,
    // The report model a module reads from a sealed report's own object (its sources named as the module names them): for
    // the anti-hardcode test's drawer cases that give a section content (capsule-viewer#533).
    reportOf: function (capsuleId, raw) { return report(capsuleId, raw); },
    VERIFIER: VERIFIER,
    plainDate: plainDate,
    // Every text the composition section may say for a page's verifier result: the section drawn without marks.
    compositionTexts: function (context, doc) {
      var was = marking;
      marking = false;
      try {
        var v = view(context, { verification: pageVerification, assurance: function (c) { return pageAssurance(c, EXTENSION); } });
        var c = compositionOf(v);
        if (c === null) return [];
        var out = [];
        var walk = function (n) {
          if (n.nodeType === 3) { if (n.nodeValue.trim() !== "") out.push(n.nodeValue); }
          else Array.prototype.forEach.call(n.childNodes, walk);
        };
        walk(compositionSection(new Drawer(doc, "L0", false), c));
        return out;
      } finally { marking = was; }
    },
    // What the page's checks gave a module (the page's own verification and what it was told besides): the anti-hardcode test
    // resolves a "checked" source against them (capsule-viewer#533).
    reading: { verification: function (context) { return pageVerification(context); }, assurance: function (context, kind) { return pageAssurance(context, kind === "deal" ? EXTENSION_V1 : EXTENSION); } },
    bundleDrawable: bundleDrawable,
  };
  if (typeof root.EvidenceGraph !== "undefined" && root.EvidenceGraph && typeof root.EvidenceGraph.registerPresentation === "function") {
    root.EvidenceGraph.registerPresentation(module);
  }
})(typeof globalThis !== "undefined" ? globalThis : this);
