// SPDX-License-Identifier: Apache-2.0
// The History card, in the page: capsuleviewer.standard-history/v0, which
// draws a standard_history/1, /3 or /4 card (agent-action-capsule's
// spec/standard-history-v0.md, cited as SH; /3 is its section 11, /4 its section 12) as the History card (9b) canvas
// draws it, boards HistoryCard9b and SharedHistoryLaptop9b.
//
// One self-contained module-slot script (the presentation contract, as
// capsuleviewer.history/v0 is). It imports nothing, reads no wording pack and
// never fetches. `python -m capsule_viewer.standard_history.module_slot
// --write` fills the lines marked "@generated": its manifest, the words
// (compiled in from the consumer/en pack,
// standard_history/wording-consumer-en.json, whose id and sha256 the page names
// in L2) and the two stylesheets it inserts (static/kit.css and
// static/standard_history.css, pinned by the manifest's style_sha256).
//
// The input is an evidence-bundle/v2 whose root record's agent_input is the
// card, as `capsulectl seal` seals a payload, with an x-standard-history/v0
// block in its extensions carrying what the receiver holds beside the card,
// each member optional: `policy` {digest, window} and `as_of` {anchor,
// anchor_time, first_checkpoint_time, and for a /3 or /4 card coverage_start_time}, under the names of AAC's reference
// check_card. `as_of` may also carry `checkpoint` (the anchor's cll-checkpoint
// octets, hex, whose SHA-256 is the anchor) and `receipts` (1 to 64 hex
// strings, each one cll-witness-receipt for the anchor, IP1 6.2.2): the
// snapshot's witness Receipts. The module verifies nothing itself: it hands
// them to the runtime's readerAnchorWitness, which hashes the checkpoint and
// runs AAC's checkAnchorWitnessed under the reader's own witness list, never one
// the bundle names (capsule-viewer#183). A block that also carries `deals` (SH 5.2's deal entries) is the
// holder's own copy, never the card someone else is sent: the page draws it
// under the PRIVATE banner and recounts a /1 card from those entries. For a /3 or /4 card the
// page has no shelf handover (SH 11.7), so it only says whether the entries add up to the card, and
// counts_recompute stays NOT_CHECKED. A shared card shows its counts as the holder's statement (SH 6).
//
// checkCard is the twin of the reference (agent_action_capsule.standard_history
// .check_card at agent-action-capsule 1037a1c for /1, 38f02a6 for /3, eeed5456 for /4): the same six properties, in
// the same order, with the same statuses, but for one input JSON.parse cannot
// tell apart (an assetScale written 2.0; see decade), and for the policy
// digest and the anchor, compared with ===, which is Python's == for the strings
// readBlock admits. js-tests run all of
// AAC's vectors through it. Like the reference it throws on a malformed input (the block),
// never on a malformed card. A card the check fails draws none of its counts.
// anchor_inclusion is NOT_CHECKED for a derivation (SH 3). The page says a
// witness recorded the snapshot only when AAC's anchor_witnessed is PASS under
// the reader's witness list and the card's as_of property is PASS; it never
// says the witness checked the counts. The card's signature is the
// runtime's readerCardSignature (capsule-viewer#211): the strict verdict for
// the root record, which the module draws and does not decide. A pass names
// the key the card is signed with and never says whose it is; a failure draws
// none of the counts.
//
// What the page never draws: a deal entry (no amount, deal reference or date
// but the window's), a ratio of two counts or a percentage, a band that merges
// two currencies, and undecided in the agreed tone. All text is set with
// textContent; nothing from the bundle is parsed as HTML.
(function (root) {
  "use strict";

  var MANIFEST = {"spec_version": "aac.presentation-manifest/v0", "id": "capsuleviewer.standard-history/v0", "presentation_api": "aac.presentation-api/v0", "runtime_min": "0.1.0", "trust_class": "trusted-executable", "requires": {"bundle_kind": "evidence-bundle/v2", "extensions": {"required": ["x-standard-history/v0"]}}, "forbids": {"profiles": ["spec_version:report/v1", "spec_version:evaluation-summary/v1", "result_version:evidence-result-v0"], "extensions": ["composed/v1", "x-deal-v0", "x-history-selection/v0"]}, "audiences": ["*"], "formats": ["html"], "fallback": false, "priority": 1, "executable": {"carrier": "module-slot", "script_sha256": "0000000000000000000000000000000000000000000000000000000000000000", "style_sha256": ["8e29dfd922db44c952879fd4b66106d5263f795fc7d3fe83b260959bb6d45ff5", "ce541ba1f390130153afa97e55085441c809253ca2f741250a008ea74a3b8913"], "wording_sha256": "7e5f52de878e2ea73642dec249b4cef21a0fbd21a11dd0f02eee697e630025f5"}}; // @generated MANIFEST
  var WORDS = {"module.title": "History card", "page.title": "History card", "title": "History card", "title.standard": "Standard", "window.months.one": "last month", "window.months": "last {n} months", "window.all": "everything", "window.dates": "{start} to {end}", "window.dates.all": "Everything up to {end}", "window.no_dates": "The {window} up to the snapshot the card is as of.", "month.1": "Jan", "month.2": "Feb", "month.3": "Mar", "month.4": "Apr", "month.5": "May", "month.6": "Jun", "month.7": "Jul", "month.8": "Aug", "month.9": "Sep", "month.10": "Oct", "month.11": "Nov", "month.12": "Dec", "date": "{month} {day}, {year}", "since": "{month} {year}", "banner.private.label": "PRIVATE", "banner.private.text": "This is your own copy of your History card, with the deal entries its counts come from. Do not forward this file. To share your card, send the shared copy: it has the deal counts, not the deal entries. The card your agent attaches to its offers is a different one, with no deal counts.", "lead.own": "Your agent helped you buy and sell with other people and their agents. This card is what others can learn about your agent. The shared copy has deal counts, not the deal entries. The card your agent attaches to its offers is a different one, with no deal counts.", "lead.shared": "This is the History card an agent's holder shares: counts of their deals in a window, and nothing about any one deal.", "card.kicker": "History card · standard", "holder.person": "A person's agent · a person stands behind it, as they declare", "holder.node": "A node's agent · its operator declares it", "holder.since": "keeping records since {month}", "total.of": "{n} of {of}", "total.lead.own": "deals where you had to come through went as agreed.", "total.lead.shared": "deals where the holder had to come through went as agreed.", "total.none": "No deal in this window counts on the card.", "outcome.held": "went as agreed", "outcome.did_not_hold": "didn't", "outcome.undecided": "not settled yet", "counts.statement": "These counts are the holder's own statement. This page does not hold the deal entries they are counted from, so it could not recount them.", "counts.statement.entries": "This copy carries the deal entries but not {what}, so the counts were not recounted: they are the holder's own statement.", "counts.unsent.own": "A record the seller holds and never sent you does not appear here.", "counts.unsent.shared": "A record the seller holds and never sent the holder does not appear here.", "counts.recomputed": "Recounted here from the deal entries in this copy: every count matches.", "heading.roles": "Which side", "role.provided.own": "You sold or provided", "role.bought.own": "You bought from people", "role.provided.shared": "Sold or provided", "role.bought.shared": "Bought from people", "role.count": "in {n} of {of}", "count.of": "{n} of {of}", "sentence.did_not_hold": "{n} didn't.", "sentence.undecided": "{n} are not settled yet.", "sentence.undecided.one": "{n} is not settled yet.", "headline.none_settled.own": "{of} deals where you had to come through. None is settled yet.", "headline.none_settled.own.one": "1 deal where you had to come through. It is not settled yet.", "headline.none_settled.shared": "{of} deals where the holder had to come through. None is settled yet.", "headline.none_settled.shared.one": "1 deal where the holder had to come through. It is not settled yet.", "headline.none_settled.all": "{of} deals in the window. None is settled yet.", "headline.none_settled.all.one": "1 deal in the window. It is not settled yet.", "sentence.none_failed": "None is counted as failed.", "undecided.legend": "Not settled yet means one of these: it is too early to say, the result can still be contested, nobody recorded a result, the two sides' records differ, a dispute is open, or a date is missing. Some of these deals may never be settled.", "disputes.open.none": "This card records no open dispute.", "disputes.open.one": "This card records {n} open dispute.", "disputes.open.many": "This card records {n} open disputes.", "heading.sizes": "Size range", "sizes.note": "Each currency on its own: sizes in different currencies are never added up or converted.", "sizes.none": "No counted deal, so no size range.", "size.range": "{low} to under {high} {currency}", "size.zero": "zero amount, {currency}", "heading.happened": "The other side agreed it happened", "happened.stamped_by_both": "Stamped by both sides", "happened.receipt_only": "Your receipt only", "happened.receipt_only.shared": "The holder's receipt only", "happened.no_record": "No record", "happened.note": "Stamped by both sides means the book holds the other side's own record of the deal. A receipt only means the book holds the holder's own receipt, not the other side's record. No record means the book holds neither. A missing record is not a failure.", "heading.disputes": "Disputes", "disputes.not_recorded": "Disputes not recorded yet", "disputes.not_recorded.note": "This card does not record disputes yet, so it says nothing about whether there were any.", "disputes.taken_in_only": "A dispute raised against the card's holder is counted only if the holder took in its file, so there can be disputes that this card does not show.", "disputes.raised.own": "You raised", "disputes.received.own": "Raised with you", "disputes.raised.shared": "The holder raised", "disputes.received.shared": "Raised with the holder", "disputes.outcomes.finality": "Where they stand, of {of}: still open {open} · for {who}: {for_final} final, {for_provisional} not final yet · against {who}: {against_final} final, {against_provisional} not final yet · split: {split_final} final, {split_provisional} not final yet · no finding: {no_finding_final} final, {no_finding_provisional} not final yet · withdrawn {withdrawn}", "disputes.outcomes": "How they ended, of {of}: still open {open} · for {who} {for} · against {who} {against} · split {split} · no finding {no_finding} · withdrawn {withdrawn}", "disputes.forums": "Where, of {of}: a rule both sides agreed {auto} · the network {network} · the payment rail {rail} · somewhere else {external}", "disputes.who.own": "you", "disputes.who.shared": "the holder", "heading.counts": "What is on the card", "counts.what.own": "What counts: deals where you had to come through for someone: pay afterwards, deliver, show up, describe it right.", "counts.what.shared": "What counts: deals where the holder had to come through for someone: pay afterwards, deliver, show up, describe it right.", "counts.not_counted.own": "Not counted: {n} of {of} deals in the window, shop purchases paid up front. Paying a shop up front takes no doing; anyone can. They stay in your book.", "counts.not_counted.shared": "Not counted: {n} of {of} deals in the window, shop purchases paid up front. They stay in the holder's book.", "counts.class_missing": "Kind of other party not stated: {n} of {of} counted deals. A deal that doesn't say is still counted.", "counts.class_missing.one": "Kind of other party not stated: {n} of {of} counted deal. A deal that doesn't say is still counted.", "counts.not_on.own": "Not on it: your name, what you bought or sold, what you paid, who the other side was, anything outside the window.", "counts.not_on.shared": "Not on it: the holder's name, what they bought or sold, what they paid, who the other side was, anything outside the window.", "heading.proves": "What it proves", "proves.sealed": "The card says which snapshot of the holder's log it is as of, and this page checked it against the snapshot carried beside it.", "proves.add_up": "Every count sits inside its total, and the totals agree with each other.", "proves.recomputed": "The counts recount from the deal entries in this copy.", "heading.doesnt": "What it doesn't", "doesnt.who.person": "Who the holder is. Only that a person stands behind the agent, as they declare.", "doesnt.who.node": "Who runs the node. Only what its operator declares.", "doesnt.all": "That these are all the holder's deals. It is the window the holder's policy sets, and shop purchases are not counted.", "doesnt.one": "Anything about a single deal.", "doesnt.statement": "That the counts are right. Without the deal entries they are the holder's own statement.", "doesnt.witness": "That an outside witness saw the snapshot. This page has not confirmed that any witness did.", "doesnt.signature": "That the holder's key signed it. This page does not check the signature.", "doesnt.next": "What the other side will do with it. That's up to their rules. Most deal small without it and ask for more before a big one.", "heading.say": "Tell your agent", "say.what_happened": "“What happened with the cleaner?”", "say.what_happened.note": "narrated by your agent from your records · it will offer an EvidenceBook version", "say.report": "“Make an EvidenceBook report”", "say.report.note": "sealed and checked: the same page anyone can verify", "say.receipt": "“Show me the receipt”", "say.receipt.note": "stamped: {n} of {of} deals · your agent’s receipt checks whether the other side’s record points at yours", "say.receipt.note.one": "stamped: {n} of {of} deal · your agent’s receipt checks whether the other side’s record points at yours", "say.more_less": "“Share more history” · “Share less”", "say.attach": "“Attach my card when I buy or sell”", "say.who_asked": "“Who asked about me?”", "say.settings": "“Show me my sharing settings”", "stamp": "Policy {policy} · snapshot {anchor}", "heading.everything": "Everything on the card", "wording.provenance": "Words: {id} (sha256 {sha})", "refused.title": "This is not a standard History card", "refused.lead": "This card fails a check a standard card must pass, so none of its counts is shown.", "refused.failed": "What failed:", "refused.item": "Failed: {check}", "unknown_version.title": "This page can't read this card's version", "unknown_version.lead": "This History card uses a version this page doesn't know, so its counts are not shown. No check has failed.", "unreadable.title": "This History card can't be read", "unreadable.lead": "What travels beside the card can't be read, so none of its counts is shown.", "unverified.title": "This History card did not verify", "unverified.lead": "The file around the card did not pass this page's checks, so none of its counts is shown.", "heading.checks": "Which checks ran", "checks.lead": "Each check of the card, and whether this page ran it. A check that needs what the page doesn't hold says so.", "checks.column.check": "Check", "checks.column.status": "Result", "status.pass": "checked", "status.fail": "failed", "status.not_checked": "not checked here", "status.skipped": "not run: an earlier check failed", "property.card_form": "The card has exactly the members a standard card has", "property.counts_integral": "Every count is a whole number, never a fraction or a share", "property.denominator": "Every count carries its total, and the totals agree", "property.window_from_policy": "The window is the one the holder's policy sets", "property.as_of": "The card is as of the snapshot it names", "property.counts_recompute": "The counts recount from the deal entries", "property.anchor_inclusion": "An outside witness saw the snapshot", "checks.held_beside": "The policy and the snapshot this page checks against are the ones carried beside the card, as the holder states them.", "checks.not_held": "Not carried beside the card: {what}.", "checks.not_held.policy": "the policy", "checks.not_held.as_of": "the snapshot's time", "checks.not_held.deals": "the deal entries", "checks.not_held.settlement_reports": "the check results for the outside payment records", "window.as_of": "as of {month} {day} {hh}:{mm} UTC", "lead.level": "Standard card · {window} · snapshot {date}", "card.not_counted": "{n} of {of} deals in the window are not counted.", "card.not_counted.one": "{n} of {of} deals in the window is not counted.", "size.under": "under {amount}", "size.between": "{low} to under {high}", "size.chip.all": "all as agreed", "size.chip.held": "{n} as agreed", "size.chip.did_not_hold": "{n} didn't", "size.chip.undecided": "{n} not settled yet", "doesnt.witness_counts": "That a witness checked the counts. A witness you accept recorded this snapshot; it did not check the counts.", "witness.line": "Snapshot recorded {month} {day}, {year} {hh}:{mm} UTC by {witness}", "witness.line.untimed": "Snapshot recorded by {witness}", "witness.came": "A witness receipt came with the card. This page has not checked it against a witness you accept.", "witness.list.heading": "Services you accept", "witness.list.none": "None. Nothing in the card or its bundle can add one.", "witness.list.some": "{names}. Nothing in the card or its bundle can add one.", "witness.list.help": "A list of the witnesses and transparency services you accept (the same list checks a snapshot's witness receipt and a card's registration): their names and the hex DER public keys they sign receipts under. It stays on this page only and is gone when the page closes.", "witness.list.label": "Service list (JSON)", "witness.list.save": "Save", "witness.list.reset": "Back to none", "witness.list.bad": "That is not a service list, so nothing changed.", "property.anchor_witnessed": "A witness you accept recorded the snapshot", "signature.line": "Signed with key {key}…; this page checked the signature.", "signature.failed.title": "This History card's signature does not check", "signature.failed.lead": "The card names the key it is signed with, but its signature does not check under that key, so none of its counts is shown.", "doesnt.signature_key": "Whose key that is. The card names the key it is signed with; this page cannot tell who holds it.", "doesnt.signature_none": "That anyone signed it. The card carries no signature.", "property.signature": "The card's signature checks under the key it names", "v3.remedied": "Put right: {n} of {of} deals that didn't go as agreed. Every part that was not met was made good.", "v3.remedied.one": "Put right: {n} of {of} deal that didn't go as agreed. Every part that was not met was made good.", "v3.not_honoured": "Ruling not honoured: {n} of {of} deals that didn't go as agreed. A ruling ordered something and the date passed without it being done.", "v3.not_honoured.one": "Ruling not honoured: {n} of {of} deal that didn't go as agreed. A ruling ordered something and the date passed without it being done.", "v3.coverage": "The holder states these counts are complete from {start}. Before that, they cover only deals that were carried over into this log, if any.", "v3.local_times": "Resting at least partly on times no witness named in the deal recorded: {n} of {of} counted deals. A deal like that is never shown as timed by a witness.", "v3.local_times.one": "Resting at least partly on times no witness named in the deal recorded: {n} of {of} counted deal. A deal like that is never shown as timed by a witness.", "v4.local_times": "Resting at least partly on times no witness named in the deal recorded, or with no time from a witness at all: {n} of {of} counted deals. A deal like that is never shown as timed by a witness.", "v4.local_times.one": "Resting at least partly on times no witness named in the deal recorded, or with no time from a witness at all: {n} of {of} counted deal. A deal like that is never shown as timed by a witness.", "total.lead.v5": "deals in the window went as agreed.", "total.lead.v5.one": "deal in the window went as agreed.", "counts.what.v5": "What counts: every deal in the window, shop purchases paid up front included.", "card.counted.v5": "All {of} deals in the window are counted.", "card.counted.v5.one": "The one deal in the window is counted.", "counts.counted.v5": "Every deal in the window is counted: {of} of {of}.", "counts.shop_preauth.v5": "Shop purchases paid up front: {n} of {of} counted deals. That is how the holder's records say each deal was paid; nobody else checked it.", "counts.shop_preauth.v5.one": "Shop purchases paid up front: {n} of {of} counted deal. That is how the holder's records say the deal was paid; nobody else checked it.", "doesnt.all.v5": "That these are all the holder's deals. It is the window the holder's policy sets, and before {start} the counts are the holder's statement.", "doesnt.all.v5.month": "That these are all the holder's deals. It is the window the holder's policy sets, and before some day in {start} the counts are the holder's statement.", "doesnt.all.v4": "That these are all the holder's deals. It is the window the holder's policy sets, shop purchases are not counted, and before {start} the counts are the holder's statement.", "doesnt.all.v4.month": "That these are all the holder's deals. It is the window the holder's policy sets, shop purchases are not counted, and before some day in {start} the counts are the holder's statement.", "counts.not_counted.reasons": "Why, of the {of} not counted: {shop} shop purchases paid up front, and {left_out} left out because no witness named in the agreement timed their records.", "doesnt.all.v3": "That these are all the holder's deals. It is the window the holder's policy sets, shop purchases and deals left out are not counted, and before {start} the counts are the holder's statement.", "sizes.unpriced": "No amount recorded", "sizes.none.priced": "No counted deal has a recorded amount.", "counts.entries.v3": "The deal entries in this copy add up to these counts. This page did not check them against the holder's whole log, so the counts stay the holder's own statement.", "proves.entries.v3": "The deal entries in this copy add up to the counts. This page did not check them against the holder's whole log.", "doesnt.statement.v3": "That the counts are right. This page did not check them against the holder's whole log, so they are the holder's own statement.", "counts.not_counted.v3": "Not counted: {n} of {of} deals in the window.", "v3.coverage.month": "The holder states these counts are complete from some day in {start}. Before that, they cover only deals that were carried over into this log, if any.", "doesnt.all.v3.month": "That these are all the holder's deals. It is the window the holder's policy sets, shop purchases and deals left out are not counted, and before some day in {start} the counts are the holder's statement.", "registration.line": "Registered with {service} at {month} {day}, {year} {hh}:{mm} UTC by the key this card is signed with", "registration.line.untimed": "Registered with {service} by the key this card is signed with", "registration.note": "This shows the card existed by then. It does not show that the service checked the counts, the deals or the anchor, or that this is the only card that key registered.", "registration.came": "A card statement came with the card. This page has not checked it against a service you accept.", "registration.failed": "A card statement came with the card and failed its check. The card's own checks above are unaffected.", "doesnt.registration": "That the service checked anything in the card, or that this is the only card its key registered. A service you accept logged a statement about this card; that is all it shows.", "property.card_registered": "Registration with a service you accept", "registration.note.untimed": "This shows the card existed when the service logged it; the Receipt states no time. It does not show that the service checked the counts, the deals or the anchor, or that this is the only card that key registered.", "deals.returns.shared": "Returns recorded on things the holder bought: {of}. By both sides: {both} of {of}. Only by the holder: {buyer_only} of {of}. Only by the seller: {seller_only} of {of}.", "deals.returns.own": "Returns recorded on things you bought: {of}. By both sides: {both} of {of}. Only by you: {buyer_only} of {of}. Only by the seller: {seller_only} of {of}.", "deals.returns.used_both": "Both sides recorded the returned item as used: {used_both} of {of} returns.", "deals.returns.condition_differs": "The two sides recorded different conditions: {condition_differs} of {of} returns.", "deals.condition_claims.shared": "Disputes the holder raised: {raised}. About an item's condition: {claims} of {raised}. Of those, ruled against the holder: {lost} of {claims}.", "deals.condition_claims.own": "Disputes you raised: {raised}. About an item's condition: {claims} of {raised}. Of those, ruled against you: {lost} of {claims}.", "deals.deliveries.shared": "Deliveries the holder owed as a seller: {of}. Confirmed by the buyer: {confirmed_by_buyer} of {of}. Stated only by the holder: {seller_only} of {of}. All others: {other} of {of}, such as not due yet, not met or disputed.", "deals.deliveries.own": "Deliveries you owed as a seller: {of}. Confirmed by the buyer: {confirmed_by_buyer} of {of}. Stated only by you: {seller_only} of {of}. All others: {other} of {of}, such as not due yet, not met or disputed.", "deals.rulings": "Ruled disputes: {final} of {ruled} are final. {provisional} of {ruled} are not final yet.", "deals.claim_final.shared": "A ruling against the holder counts as a lost claim only once it is final.", "deals.claim_final.own": "A ruling against you counts as a lost claim only once it is final.", "deals.unanswered.shared": "Disputes buyers raised on the holder's sales and not answered: {count} of {of}, past the time to answer or with no time from a witness to measure it from. Still inside the time to answer: {waiting} of {of}.", "deals.unanswered.own": "Disputes buyers raised on your sales and not answered: {count} of {of}, past the time to answer or with no time from a witness to measure it from. Still inside the time to answer: {waiting} of {of}.", "deals.agreed_forums.shared": "Where the holder's sales said disputes would go, of {of} sales: a rule both sides agreed {auto} · the network {network} · the payment rail {rail} · somewhere else {external} · no place named {none}. A deal can name more than one.", "deals.agreed_forums.own": "Where your sales said disputes would go, of {of} sales: a rule both sides agreed {auto} · the network {network} · the payment rail {rail} · somewhere else {external} · no place named {none}. A deal can name more than one.", "deals.self_reported": "Every count on this card is self reported.", "deals.holder_business.shared": "The holder declares itself a business.", "deals.holder_business.own": "You declare yourself a business.", "deals.outside_payment.shared": "The holder's deals with a payment: {of}. An outside record shows every payment settled: {settled} of {of}. No outside record for at least one payment: {none} of {of}. That does not mean a payment failed.", "deals.outside_payment.own": "Your deals with a payment: {of}. An outside record shows every payment settled: {settled} of {of}. No outside record for at least one payment: {none} of {of}. That does not mean a payment failed.", "deals.kind_not_stated": "Deal terms that don't say what they cover: {count} of {of}. The delivery and condition counts leave these out."}; // @generated WORDS
  var PACK = {"id": "capsuleviewer.wording.consumer-en/v0", "sha256": "7e5f52de878e2ea73642dec249b4cef21a0fbd21a11dd0f02eee697e630025f5"}; // @generated PACK
  var KIT_CSS = "/* SPDX-License-Identifier: Apache-2.0 */\n/*\n * kit.css -- the presentation component kit's stylesheet.\n *\n * The token block below is generated from capsule_viewer/kit/tokens.py\n * (python -m capsule_viewer.kit tokens --write); tests/test_kit_tokens.py\n * fails if the two disagree. Every colour in the component rules is a\n * var(--cv-*) reference -- the same test refuses a literal colour outside the\n * generated block.\n *\n * Phone behaviour lives here, in the primitives: each responsive component is\n * its own size container and reflows on ITS width (@container), so a module\n * that places a MetricGrid or DataTable in a narrow column gets the phone\n * layout without writing a media query. Nothing in the kit scrolls the page\n * sideways: long tokens (digests, ids) wrap anywhere.\n */\n/* BEGIN GENERATED TOKENS (capsule_viewer.kit.tokens) -- do not edit by hand */\n:root {\n  --cv-font-sans: system-ui, -apple-system, 'Segoe UI', Roboto, 'Helvetica Neue', Arial, sans-serif;\n  --cv-font-mono: ui-monospace, SFMono-Regular, Menlo, Consolas, 'Liberation Mono', monospace;\n  --cv-font-size-sm: 0.8125rem;\n  --cv-font-size-md: 0.9375rem;\n  --cv-font-size-lg: 1.125rem;\n  --cv-line-height: 1.5;\n  --cv-space-1: 0.25rem;\n  --cv-space-2: 0.5rem;\n  --cv-space-3: 0.75rem;\n  --cv-space-4: 1rem;\n  --cv-space-5: 1.5rem;\n  --cv-radius: 0.5rem;\n  --cv-radius-pill: 999px;\n  --cv-color-text: #20272e;\n  --cv-color-text-muted: #5a6873;\n  --cv-color-surface: #ffffff;\n  --cv-color-surface-sunken: #f6f8f9;\n  --cv-color-paper: #faf9f6;\n  --cv-color-link: #3b5162;\n  --cv-color-border: #dee3e7;\n  --cv-color-accent: #3d4954;\n  --cv-color-positive-fg: #2f6b44;\n  --cv-color-positive-bg: #e3efe7;\n  --cv-color-negative-fg: #b23b26;\n  --cv-color-negative-bg: #f7e3de;\n  --cv-color-caution-fg: #8a5e12;\n  --cv-color-caution-bg: #f8eacc;\n  --cv-color-neutral-fg: #3d4954;\n  --cv-color-neutral-bg: #eef1f3;\n  --cv-color-info-fg: #3b5162;\n  --cv-color-info-bg: #edf1f4;\n  --cv-color-judged-fg: #5a4589;\n  --cv-color-judged-bg: #ece7f5;\n  --cv-color-action-fg: #20272e;\n  --cv-color-action-bg: #e8a33d;\n  --cv-radius-card: 10px;\n  --cv-radius-chip: 6px;\n  --cv-shadow-card: 0 1px 2px rgba(32, 39, 46, 0.06);\n  --cv-focus-ring: 0 0 0 3px rgba(232, 163, 61, 0.35);\n}\n/* END GENERATED TOKENS */\n\n.cv-kit { font-family: var(--cv-font-sans); font-size: var(--cv-font-size-md); line-height: var(--cv-line-height); color: var(--cv-color-text); background: var(--cv-color-surface); overflow-wrap: anywhere; }\nbody.cv-kit { margin: 0; }\n.cv-page { max-width: 60rem; margin: 0 auto; padding: var(--cv-space-5) var(--cv-space-4); }\n.cv-kit *, .cv-kit *::before, .cv-kit *::after { box-sizing: border-box; }\n.cv-kit :where(h1, h2, h3, h4, p, ul, ol, dl, dd, figure) { margin: 0; padding: 0; }\n.cv-kit :where(ul, ol) { list-style: none; }\n.cv-mono { font-family: var(--cv-font-mono); font-size: var(--cv-font-size-sm); }\n.cv-muted { color: var(--cv-color-text-muted); }\n\n/* Section */\n.cv-section { margin: 0 0 var(--cv-space-5); }\n.cv-section__title { font-size: var(--cv-font-size-lg); font-weight: 600; margin-bottom: var(--cv-space-3); }\n.cv-section__body { display: flex; flex-direction: column; gap: var(--cv-space-3); min-width: 0; }\n\n/* MetricGrid: as many columns as fit, never narrower than the label needs; one column on a phone. */\n.cv-metrics-wrap { container-type: inline-size; }\n.cv-metrics { display: grid; grid-template-columns: repeat(auto-fill, minmax(min(100%, 10rem), 1fr)); gap: var(--cv-space-3); }\n.cv-metric { min-width: 0; border: 1px solid var(--cv-color-border); border-radius: var(--cv-radius); padding: var(--cv-space-3); background: var(--cv-color-surface-sunken); }\n.cv-metric__label { font-size: var(--cv-font-size-sm); color: var(--cv-color-text-muted); }\n.cv-metric__value { font-size: var(--cv-font-size-lg); font-weight: 600; }\n.cv-metric__note { font-size: var(--cv-font-size-sm); color: var(--cv-color-text-muted); }\n@container (max-width: 24rem) { .cv-metrics { grid-template-columns: 1fr; } }\n\n/* DataTable: a real table when there is room; stacked label/value rows when there is not. */\n.cv-table-wrap { container-type: inline-size; }\n.cv-table { width: 100%; border-collapse: collapse; font-size: var(--cv-font-size-sm); }\n.cv-table caption { text-align: left; font-weight: 600; padding-bottom: var(--cv-space-2); }\n.cv-table th, .cv-table td { text-align: left; vertical-align: top; padding: var(--cv-space-2); border-bottom: 1px solid var(--cv-color-border); min-width: 0; }\n.cv-table th { color: var(--cv-color-text-muted); font-weight: 600; background: var(--cv-color-surface-sunken); }\n/* A column header is one short word: never broken mid-word to squeeze a wide table (\"Ste\" over \"p\"). */\n.cv-table th { overflow-wrap: normal; }\n@container (max-width: 40rem) {\n  .cv-table, .cv-table tbody, .cv-table tr, .cv-table td { display: block; width: 100%; }\n  .cv-table caption { display: block; }\n  .cv-table thead { display: none; }\n  .cv-table tr { border: 1px solid var(--cv-color-border); border-radius: var(--cv-radius); margin-bottom: var(--cv-space-2); }\n  .cv-table td { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 3fr); gap: var(--cv-space-2); }\n  .cv-table td::before { content: attr(data-label); color: var(--cv-color-text-muted); font-weight: 600; }\n  .cv-table tr > td:last-child { border-bottom: 0; }\n}\n\n/* CalendarGrid: always seven columns; the cells shrink, the text wraps. */\n.cv-calendar { font-size: var(--cv-font-size-sm); }\n.cv-calendar__title { font-weight: 600; margin-bottom: var(--cv-space-2); }\n.cv-calendar__grid { display: grid; grid-template-columns: repeat(7, minmax(0, 1fr)); gap: 2px; }\n.cv-calendar__dow { text-align: center; color: var(--cv-color-text-muted); font-weight: 600; padding: var(--cv-space-1) 0; }\n.cv-calendar__day { min-width: 0; min-height: 3rem; border: 1px solid var(--cv-color-border); border-radius: 4px; padding: 2px var(--cv-space-1); background: var(--cv-color-surface); }\n.cv-calendar__day--blank { border-color: transparent; background: transparent; }\n.cv-calendar__num { font-weight: 600; }\n.cv-calendar__mark { display: block; font-size: 0.6875rem; line-height: 1.25; border-radius: 3px; padding: 0 2px; }\n\n/* Tones shared by badges, pills, calendar marks and verification outcomes. */\n.cv-tone--positive { color: var(--cv-color-positive-fg); background: var(--cv-color-positive-bg); }\n.cv-tone--negative { color: var(--cv-color-negative-fg); background: var(--cv-color-negative-bg); }\n.cv-tone--caution { color: var(--cv-color-caution-fg); background: var(--cv-color-caution-bg); }\n.cv-tone--neutral { color: var(--cv-color-neutral-fg); background: var(--cv-color-neutral-bg); }\n.cv-tone--info { color: var(--cv-color-info-fg); background: var(--cv-color-info-bg); }\n\n/* Receipt sides: ours blue, theirs amber (always \"as received\"), a missing side grey and dashed. No side is ever the negative tone: one side missing is not a finding. */\n.cv-sides { display: flex; flex-direction: column; gap: var(--cv-space-2); margin: 0 0 var(--cv-space-3); }\n.cv-sides__case { padding: var(--cv-space-1) var(--cv-space-3); border-radius: var(--cv-radius); font-weight: 600; font-size: var(--cv-font-size-sm); }\n.cv-half { min-width: 0; border-radius: var(--cv-radius); padding: var(--cv-space-1) var(--cv-space-3) var(--cv-space-2); border: 1px solid var(--cv-color-border); }\n.cv-half > .cv-section { margin-bottom: 0; }\n.cv-half__label { font-size: var(--cv-font-size-sm); font-weight: 600; letter-spacing: 0.04em; text-transform: uppercase; color: var(--cv-color-text-muted); margin-bottom: var(--cv-space-1); }\n.cv-half--ours { background: var(--cv-color-info-bg); border-color: var(--cv-color-info-fg); }\n.cv-half--theirs { background: var(--cv-color-caution-bg); border-color: var(--cv-color-caution-fg); }\n.cv-half--missing { background: var(--cv-color-neutral-bg); border: 1px dashed var(--cv-color-neutral-fg); }\n.cv-actions { display: flex; flex-wrap: wrap; column-gap: var(--cv-space-3); font-size: var(--cv-font-size-sm); font-weight: 600; color: var(--cv-color-info-fg); }\n.cv-actions__heading { font-weight: 400; color: var(--cv-color-text-muted); }\n\n/* DisclosureBadge and VerdictPill. The pill is scoped to the kit wrapper: the page shell's verification banner is a .cv-pill outside it, and a module's stylesheet must not restyle the banner (the frame check refuses the module). */\n.cv-badge, .cv-kit .cv-pill { display: inline-block; max-width: 100%; font-size: var(--cv-font-size-sm); font-weight: 600; border-radius: var(--cv-radius-pill); padding: 0 var(--cv-space-2); border: 1px solid currentColor; }\n.cv-badge { letter-spacing: 0.02em; }\n/* A state label breaks between words, never inside one. */\n.cv-badge, .cv-kit .cv-pill { overflow-wrap: normal; }\n.cv-refusal { color: var(--cv-color-negative-fg); background: var(--cv-color-negative-bg); border: 1px dashed currentColor; }\n\n/* CitationList */\n.cv-citations { display: flex; flex-direction: column; gap: var(--cv-space-2); counter-reset: cv-cite; }\n.cv-citation { counter-increment: cv-cite; display: grid; grid-template-columns: auto minmax(0, 1fr); gap: var(--cv-space-2); }\n.cv-citation::before { content: \"[\" counter(cv-cite) \"]\"; color: var(--cv-color-text-muted); }\n.cv-citation__ref { display: block; color: var(--cv-color-text-muted); }\n\n/* Drilldown: native details/summary -- opens with no script; prints open. */\n.cv-drilldown { border: 1px solid var(--cv-color-border); border-radius: var(--cv-radius); background: var(--cv-color-surface); }\n.cv-drilldown > summary { cursor: pointer; padding: var(--cv-space-2) var(--cv-space-3); font-weight: 600; color: var(--cv-color-accent); }\n.cv-drilldown__body { padding: 0 var(--cv-space-3) var(--cv-space-3); display: flex; flex-direction: column; gap: var(--cv-space-2); min-width: 0; }\n\n/* EvidenceDetails */\n.cv-evidence { display: flex; flex-direction: column; gap: var(--cv-space-2); }\n.cv-evidence__item { border-left: 3px solid var(--cv-color-border); padding-left: var(--cv-space-3); display: flex; flex-direction: column; gap: var(--cv-space-1); }\n.cv-evidence__head { display: flex; flex-wrap: wrap; gap: var(--cv-space-2); align-items: baseline; }\n.cv-evidence__label { font-weight: 600; }\n\n/* VerificationDetails */\n.cv-verification { display: flex; flex-direction: column; gap: var(--cv-space-2); }\n.cv-verification__outcome { border-radius: var(--cv-radius); padding: var(--cv-space-2) var(--cv-space-3); font-weight: 600; }\n.cv-checks { display: flex; flex-direction: column; gap: var(--cv-space-1); }\n.cv-check { display: flex; flex-wrap: wrap; gap: var(--cv-space-2); align-items: baseline; }\n\n/* PartyCard */\n.cv-party { border: 1px solid var(--cv-color-border); border-radius: var(--cv-radius); padding: var(--cv-space-3); background: var(--cv-color-surface-sunken); }\n.cv-party__role { font-size: var(--cv-font-size-sm); color: var(--cv-color-text-muted); text-transform: uppercase; letter-spacing: 0.04em; }\n.cv-party__name { font-weight: 600; }\n.cv-party__facts { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: var(--cv-space-1) var(--cv-space-3); margin-top: var(--cv-space-2); font-size: var(--cv-font-size-sm); }\n.cv-party__facts dt { color: var(--cv-color-text-muted); }\n.cv-party-wrap { container-type: inline-size; }\n@container (max-width: 20rem) { .cv-party__facts { grid-template-columns: minmax(0, 1fr); } }\n\n/* Timeline: entries in the order given. */\n.cv-timeline { border-left: 2px solid var(--cv-color-border); padding-left: var(--cv-space-3); display: flex; flex-direction: column; gap: var(--cv-space-3); }\n.cv-timeline__at { display: block; color: var(--cv-color-text-muted); }\n.cv-timeline__label { font-weight: 600; }\n\n@media print {\n  .cv-kit { background: none; }\n  .cv-drilldown > summary { color: var(--cv-color-text); }\n  /* A closed drilldown still prints its body (Chromium's details-content). */\n  .cv-drilldown::details-content { content-visibility: visible; display: block; }\n  .cv-section, .cv-metric, .cv-party, .cv-table tr, .cv-evidence__item { break-inside: avoid; }\n}\n"; // @generated KIT_CSS
  var CARD_CSS = "/* SPDX-License-Identifier: Apache-2.0\n * The History card (capsuleviewer.standard-history/v0), on top of kit.css.\n * Colours are kit tokens only (var(--cv-*)). One column on a phone; from\n * two 22rem columns' width up, the same sections wrap into two columns\n * (SharedHistoryLaptop9b): nothing is added for the bigger screen. */\n.cv-sh { display: flex; flex-direction: column; gap: var(--cv-space-3); }\n/* The L1 fold-out is the card's sibling, outside .cv-sh's flex gap: its own top margin is the one gap under the card, so the last section keeps no bottom margin of its own (in a single column it would add to it). */\n.cv-sh > .cv-sh__cols > :last-child { margin-bottom: 0; }\n.cv-drilldown[data-sh-level=\"L1\"], .cv-drilldown[data-sh-level=\"L2\"] { margin-top: var(--cv-space-3); }\n/* The PRIVATE banner and a refusal lead are boxes like the card's other boxes: the same corner and padding. The banner gets the tone's own colour as its border; a refusal keeps its dashed one. */\n.cv-notice[data-banner=\"private\"] { border: 1px solid var(--cv-color-caution-fg); }\n.cv-notice[data-banner=\"private\"], .cv-sh > .cv-notice { border-radius: var(--cv-radius); padding: var(--cv-space-3); }\n.cv-sh__cols { columns: 22rem 2; column-gap: var(--cv-space-5); }\n.cv-sh__cols > * { break-inside: avoid; margin: 0 0 var(--cv-space-3); }\n/* actionstate#4185: on a wide screen the card stands in one column and everything about it in the other, so the tall\n   card does not leave a blank under a short column. The last row takes the card's extra height. */\n@media (min-width: 48rem) {\n  .cv-sh__cols:has(> [data-sh=\"card\"]) { columns: auto; display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); grid-template-rows: repeat(5, max-content) 1fr; align-items: start; }\n  .cv-sh__cols:has(> [data-sh=\"card\"]) > * { grid-column: 1; }\n  .cv-sh__cols:has(> [data-sh=\"card\"]) > [data-sh=\"card\"] { grid-column: 2; grid-row: 1 / -1; margin-bottom: 0; }\n}\n.cv-sh__lead { border: 1px solid var(--cv-color-border); border-radius: var(--cv-radius); padding: var(--cv-space-3); background: var(--cv-color-surface-sunken); }\n.cv-sh__card { border: 2px solid var(--cv-color-text); border-radius: var(--cv-radius); padding: var(--cv-space-3) var(--cv-space-4); display: flex; flex-direction: column; gap: var(--cv-space-2); }\n.cv-sh__kicker { font-size: var(--cv-font-size-sm); letter-spacing: 0.06em; text-transform: uppercase; color: var(--cv-color-text-muted); }\n.cv-sh__headline { font-size: 1.125rem; line-height: 1.3; }\n.cv-sh__total { font-size: 1.875rem; font-weight: 700; line-height: 1.1; }\n.cv-sh__buckets { display: flex; flex-wrap: wrap; column-gap: var(--cv-space-3); row-gap: var(--cv-space-1); }\n.cv-sh__bucket { display: inline-flex; align-items: baseline; gap: var(--cv-space-1); }\n.cv-sh__dot { display: inline-block; flex: none; width: 0.625rem; height: 0.625rem; border-radius: var(--cv-radius-pill); }\n.cv-sh__dot--held { background: var(--cv-color-positive-fg); }\n.cv-sh__dot--did_not_hold { background: var(--cv-color-negative-fg); }\n/* Undecided is never the agreed tone: grey, outlined, dashed. */\n.cv-sh__dot--undecided { background: var(--cv-color-neutral-bg); border: 1px dashed var(--cv-color-neutral-fg); }\n.cv-sh__rows { display: flex; flex-direction: column; }\n.cv-sh__row { display: flex; flex-wrap: wrap; justify-content: space-between; column-gap: var(--cv-space-3); padding: var(--cv-space-2) 0; border-top: 1px solid var(--cv-color-border); }\n.cv-sh__row:first-child { border-top: none; }\n.cv-sh__currency { font-weight: 600; margin-top: var(--cv-space-2); }\n.cv-sh__list { display: flex; flex-direction: column; gap: var(--cv-space-1); }\n.cv-sh__list > li { padding-left: var(--cv-space-3); border-left: 3px solid var(--cv-color-border); }\n.cv-sh__say { border: 1px solid var(--cv-color-info-fg); border-radius: var(--cv-radius); padding: var(--cv-space-3); background: var(--cv-color-info-bg); display: flex; flex-direction: column; gap: var(--cv-space-1); }\n.cv-sh__say-line { font-weight: 600; color: var(--cv-color-info-fg); }\n.cv-sh__titlerow { display: flex; flex-wrap: wrap; justify-content: space-between; align-items: baseline; column-gap: var(--cv-space-3); margin: 0; }\n.cv-sh__meta { font-size: var(--cv-font-size-sm); font-weight: 400; color: var(--cv-color-text-muted); }\n.cv-sh__lead--own { border-color: var(--cv-color-positive-fg); background: var(--cv-color-positive-bg); }\n.cv-sh__lead > p { margin: 0 0 var(--cv-space-1); }\n.cv-sh__lead > p:last-child { margin-bottom: 0; }\n.cv-sh__count:not(.cv-sh__count--text) { border-radius: var(--cv-radius-pill); background: var(--cv-color-neutral-bg); padding: 0 var(--cv-space-2); }\n.cv-sh__bar { display: block; align-self: stretch; height: 0.5rem; border-radius: var(--cv-radius-pill); overflow: hidden; background: var(--cv-color-neutral-bg); }\n.cv-sh__seg--held { fill: var(--cv-color-positive-fg); }\n.cv-sh__seg--did_not_hold { fill: var(--cv-color-negative-fg); }\n/* Undecided is never the agreed tone: grey. */\n.cv-sh__seg--undecided { fill: var(--cv-color-neutral-fg); opacity: 0.45; }\n/* The reader's witness list: the line the card draws, and the editor under the checks. */\n.cv-sh__witness { margin: 0; font-weight: 600; }\n[data-sh-witness-list=\"true\"] textarea { display: block; inline-size: stretch; box-sizing: border-box; margin: var(--cv-space-1) 0; font-size: var(--cv-font-size-sm); }\n[data-sh-witness-list=\"true\"] button { margin-right: var(--cv-space-2); }\n/* actionstate#4461: on paper the sections follow one another and may break across pages, so the card starts on the first page. */\n@media print {\n  .cv-sh__cols, .cv-sh__cols:has(> [data-sh=\"card\"]) { display: block; columns: auto; }\n  .cv-sh__cols > * { break-inside: auto; }\n  .cv-sh__row { break-inside: avoid; }\n}\n/* BEGIN GENERATED DARK (scripts/gen-tokens.py, from tokens/tokens.json \"kit-dark\"). Do not edit by hand. */\n@supports (color: light-dark(#000, #fff)) {\n  .cv-kit[data-sh-module] {\n    --cv-color-text: light-dark(#20272e, #eef1f3);\n    --cv-color-text-muted: light-dark(#5a6873, #c2cad1);\n    --cv-color-surface: light-dark(#ffffff, #20272e);\n    --cv-color-surface-sunken: light-dark(#f6f8f9, #2c353e);\n    --cv-color-paper: light-dark(#faf9f6, #20272e);\n    --cv-color-link: light-dark(#3b5162, #a9c4d8);\n    --cv-color-border: light-dark(#dee3e7, #3d4954);\n    --cv-color-accent: light-dark(#3d4954, #dee3e7);\n    --cv-color-positive-fg: light-dark(#2f6b44, #7fd8a2);\n    --cv-color-positive-bg: light-dark(#e3efe7, #243b2d);\n    --cv-color-negative-fg: light-dark(#b23b26, #ff9a92);\n    --cv-color-negative-bg: light-dark(#f7e3de, #46271f);\n    --cv-color-caution-fg: light-dark(#8a5e12, #e8a33d);\n    --cv-color-caution-bg: light-dark(#f8eacc, #3a3122);\n    --cv-color-neutral-fg: light-dark(#3d4954, #dee3e7);\n    --cv-color-neutral-bg: light-dark(#eef1f3, #2c353e);\n    --cv-color-info-fg: light-dark(#3b5162, #c2cad1);\n    --cv-color-info-bg: light-dark(#edf1f4, #2c353e);\n    --cv-color-judged-fg: light-dark(#5a4589, #c9b8ee);\n    --cv-color-judged-bg: light-dark(#ece7f5, #332a47);\n    --cv-color-action-fg: light-dark(#20272e, #20272e);\n    --cv-color-action-bg: light-dark(#e8a33d, #e8a33d);\n  }\n}\n/* END GENERATED DARK */\n"; // @generated CARD_CSS

  var EXTENSION = "x-standard-history/v0";
  var BLOCK_MEMBERS = ["policy", "as_of", "deals", "card_statements"];
  var AS_OF_WITNESS = ["checkpoint", "receipts"];

  // ---- the check: SH 4 to 6, the twin of the reference check_card ----------

  var DERIVATION = "standard_history/1";
  // SH 4, 5.3: /2 also counts the counted deals with no recorded amount, in `unpriced`. SH 11: /3 counts each deal's outcome from its term rows.
  // The check reads all three, as the reference does; the page draws /1, /3 and /4 only (a /2 card is read under /1, so it is not a standard card here).
  var DERIVATION_2 = "standard_history/2";
  var DERIVATION_3 = "standard_history/3";
  // /4 is /3 but for a deal with no witnessed time: it is counted, never left out, and its entry says so in `no_witness_time` (SH 12).
  var DERIVATION_4 = "standard_history/4";
  // /5 is /4 but for a shop purchase paid up front: it is counted too, and the card says how many counted deals were one in the
  // top-level `shop_preauth` tally; `in_window.not_counted` is 0 on every /5 card (SH 14).
  var DERIVATION_5 = "standard_history/5";
  // /6 is /5 with counts by kind added: returns by who recorded them, condition claims lost, deliveries by who confirmed
  // them, and the rows whose kind the deal does not state (SH 15).
  var DERIVATION_6 = "standard_history/6";
  // /7 is /6 with each dispute's ruling provisional or final (SH 16); /8 is /7 with two seller tallies (SH 17).
  var DERIVATION_7 = "standard_history/7";
  var DERIVATION_8 = "standard_history/8";
  // SH 18: /8 with the counts labelled self reported, a business holder's declaration and, on such a card, its deals
  // with a payment by whether a record neither party made shows each payment settled.
  var DERIVATION_9 = "standard_history/9";
  var OUTSIDE_PAYMENT_PARTS = ["settled_outside", "no_outside_record"];
  function sellerTallied(d) { return d === DERIVATION_8 || d === DERIVATION_9; }
  function kinded(d) { return d === DERIVATION_6 || d === DERIVATION_7 || sellerTallied(d); }
  function finalitied(d) { return d === DERIVATION_7 || sellerTallied(d); }
  function shelf(d) { return d === DERIVATION_3 || d === DERIVATION_4 || d === DERIVATION_5 || kinded(d); }
  // Tokens whose card counts a shop purchase paid up front (SH 14, 15).
  function countsAll(d) { return d === DERIVATION_5 || kinded(d); }
  var PROPERTIES = ["card_form", "counts_integral", "denominator", "window_from_policy", "as_of", "counts_recompute"];
  var COUNTERPARTY_CLASSES = ["person_agent", "business_agent", "shop_preauth"];
  var NOT_COUNTED = "shop_preauth";
  var HOLDER_KINDS = ["person", "node"];
  var CONTROLLER_CLASSES = { person: "person_declared", node: "node_declared" };
  var ROLES = ["provided", "bought"];
  var OUTCOMES = ["held", "did_not_hold", "undecided"];
  var HAPPENED = ["stamped_by_both", "receipt_only", "no_record"];
  var SIDES = ["raised", "received"];
  var DISPUTE_OUTCOMES = ["open", "for", "against", "split", "no_finding", "withdrawn"];
  // SH 16.2: a /7 or /8 card's by_outcome parts; open and withdrawn are not split.
  var DISPUTE_OUTCOMES_7 = ["open", "withdrawn", "for_provisional", "for_final", "against_provisional", "against_final", "split_provisional", "split_final", "no_finding_provisional", "no_finding_final"];
  function outcomesOf(d) { return finalitied(d) ? DISPUTE_OUTCOMES_7 : DISPUTE_OUTCOMES; }
  var FINALITIES = ["provisional", "final", "none"];
  var FORUMS = ["auto", "network", "rail", "external"];
  var ANSWERS = ["answered", "waiting", "unanswered", "withdrawn"];
  // SH 17.3: the deals naming no forum, then each forum class; a deal naming several is in each.
  var AGREED_FORUM_PARTS = ["none"].concat(FORUMS);
  var NOT_COUNTED_3 = ["shop_preauth", "no_witness_time"];
  var ROW_STATUSES = ["not_reached", "not_due", "no_statement", "waiting", "uncontested", "agreed_so_far", "agreed", "in_disagreement", "in_dispute", "ruled"];
  var VALUED = ["waiting", "uncontested", "agreed_so_far", "agreed", "ruled"];
  var ROW_VALUES = ["met", "not_met"];
  var REMEDIES = ["none", "due", "made", "not_honoured"];
  var UNRULED_REMEDIES = ["none", "made"];
  var UNMET_STATUSES = ["agreed_so_far", "agreed", "uncontested"];
  var OWED_BY = ["holder", "counterparty"];
  var ENTRY_MEMBERS_3 = ["deal", "agreed_at", "counterparty_class", "left_out", "role", "amount", "rows", "happened", "disputes"];
  var ENTRY_MEMBERS_4 = ["deal", "agreed_at", "counterparty_class", "no_witness_time", "role", "amount", "rows", "happened", "disputes"];
  var ENTRY_MEMBERS_6 = ENTRY_MEMBERS_4.concat(["returns"]);
  var ROW_MEMBERS = ["owed_by", "status", "value", "remedy", "local"];
  // SH 15.1, 15.2: a /6 row result's kind (not_stated for a row agreed without one), whose statements its status rests on,
  // and a return result's sides and conditions.
  var ROW_KINDS = ["delivery", "condition", "warranty", "payment", "other", "not_stated"];
  var ROW_MEMBERS_6 = ROW_MEMBERS.concat(["kind", "stated_by"]);
  var ROW_MEMBERS_9 = ROW_MEMBERS_6.concat(["settlement"]);
  var STATED_BY = ["none", "holder", "counterparty", "both"];
  var STATED_BY_STATUS = {
    not_due: ["none"], no_statement: ["none"], waiting: ["holder", "counterparty"], uncontested: ["holder", "counterparty"],
    agreed_so_far: ["both"], agreed: ["both"],
  };
  var RETURN_SIDES = ["both", "buyer", "seller"];
  var RETURN_CONDITIONS = ["used", "unused", "differs"];
  // SH 15.3: the /6 tallies' parts.
  var RETURN_PARTS = ["both", "buyer_only", "seller_only", "used_both", "condition_differs"];
  var DELIVERY_PARTS = ["confirmed_by_buyer", "seller_only", "other"];
  var BASE_TALLIES = [
    ["in_window", ["counted", "not_counted"]],
    ["class_missing", ["count"]],
    ["outcomes", OUTCOMES],
    ["roles", ROLES],
    ["happened", HAPPENED],
  ];
  // The tallies of the token's card, in the order its counts are drawn.
  function talliesOf(derivation) {
    if (!shelf(derivation)) return BASE_TALLIES;
    var rest = [["remedied", ["count"]], ["not_honoured", ["count"]], ["local_times", ["count"]]];
    // /4 has no not_counted tally: shop purchases are all it leaves out, and in_window.not_counted already says so (SH 12).
    return BASE_TALLIES.concat(derivation === DERIVATION_3 ? [["not_counted", NOT_COUNTED_3]] : [], rest, countsAll(derivation) ? [["shop_preauth", ["count"]]] : [],
      kinded(derivation) ? [["returns", RETURN_PARTS], ["condition_claims", ["lost"]], ["deliveries", DELIVERY_PARTS], ["kind_not_stated", ["count"]]] : [],
      sellerTallied(derivation) ? [["unanswered", ["count", "waiting"]], ["agreed_forums", AGREED_FORUM_PARTS]] : []);
  }
  function membersOf(derivation) {
    var base = ["derivation", "holder_kind", "controller_class", "anchor", "since", "window", "policy", "bands", "disputes"]
      .concat(BASE_TALLIES.map(function (t) { return t[0]; }));
    if (derivation === DERIVATION) return base;
    if (derivation === DERIVATION_4) return base.concat(["unpriced", "coverage_start", "remedied", "not_honoured", "local_times"]);
    if (kinded(derivation)) return base.concat(["unpriced", "coverage_start", "remedied", "not_honoured", "local_times", "shop_preauth", "returns", "condition_claims", "deliveries", "kind_not_stated"], sellerTallied(derivation) ? ["unanswered", "agreed_forums"] : [], derivation === DERIVATION_9 ? ["counts_label"] : []);
    if (derivation === DERIVATION_5) return base.concat(["unpriced", "coverage_start", "remedied", "not_honoured", "local_times", "shop_preauth"]);
    return derivation === DERIVATION_3 ? base.concat(["unpriced", "coverage_start", "not_counted", "remedied", "not_honoured", "local_times"]) : base.concat(["unpriced"]);
  }
  var BAND_KEYS = ["currency", "decade"];
  var MAX_COUNT = 9007199254740991; // 2^53 - 1
  // The deepest nesting of arrays and objects a card is read at: the 128 levels AAC's decoders refuse (vectors/json-nesting).
  var MAX_NESTING_DEPTH = 128;

  var HEX64 = /^[0-9a-f]{64}$/;
  var MONTH = /^[0-9]{4}-(?:0[1-9]|1[0-2])$/;
  var TIME = /^([0-9]{4})-([0-9]{2})-([0-9]{2})T([0-9]{2}):([0-9]{2}):([0-9]{2})Z$/;
  var VALUE = /^(?:0|[1-9][0-9]*)$/;
  var CURRENCY = /^(?:[A-Z]{3}|[-a-z0-9]{3,8}:[-_a-zA-Z0-9]{1,32}\/[-a-z0-9]{3,8}:[-.%a-zA-Z0-9]{1,128})$/;

  function InputError(message) { this.message = message; }
  InputError.prototype = Object.create(Error.prototype);
  InputError.prototype.name = "InputError";

  var own = function (o, k) { return Object.prototype.hasOwnProperty.call(o, k); };
  // A JSON object. Copies made here are null-prototype objects, so a "__proto__"
  // member is copied as a member, as the reference's dict copy keeps it.
  var isObj = function (v) { return v !== null && typeof v === "object" && !Array.isArray(v); };
  var isNumber = function (v) { return typeof v === "number"; };
  var has = function (list, v) { return list.indexOf(v) >= 0; };
  var keys = function (o) { return Object.keys(o); };
  function sameSet(a, b) {
    if (a.length !== b.length) return false;
    return a.every(function (x) { return has(b, x); });
  }
  function subset(a, b) { return a.every(function (x) { return has(b, x); }); }

  // Whether `value` nests arrays and objects past MAX_NESTING_DEPTH. Iterative, so it never overflows the stack.
  function nestedTooDeep(value) {
    var stack = [[value, 0]];
    while (stack.length !== 0) {
      var item = stack.pop(), node = item[0], depth = item[1], children;
      if (Array.isArray(node)) children = node;
      else if (node !== null && typeof node === "object") children = Object.keys(node).map(function (k) { return node[k]; });
      else continue;
      if (depth >= MAX_NESTING_DEPTH) return true;
      for (var i = 0; i < children.length; i += 1) stack.push([children[i], depth + 1]);
    }
    return false;
  }

  // Python's == on JSON values: numbers by value (a boolean is 0 or 1), objects by member set, arrays in order.
  function equal(a, b) {
    var x = typeof a === "boolean" ? Number(a) : typeof a === "number" ? a : undefined;
    var y = typeof b === "boolean" ? Number(b) : typeof b === "number" ? b : undefined;
    if (x !== undefined || y !== undefined) return x === y;
    if (Array.isArray(a) || Array.isArray(b)) {
      return Array.isArray(a) && Array.isArray(b) && a.length === b.length && a.every(function (x, i) { return equal(x, b[i]); });
    }
    if (isObj(a) || isObj(b)) {
      return isObj(a) && isObj(b) && sameSet(keys(a), keys(b)) && keys(a).every(function (k) { return equal(a[k], b[k]); });
    }
    return a === b;
  }

  var DAYS = [31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
  function daysIn(year, month) {
    var leap = (year % 4 === 0 && year % 100 !== 0) || year % 400 === 0;
    return month === 2 && leap ? 29 : DAYS[month - 1];
  }

  // An IP 5.2 time, as {y, mo, d, h, mi, s} (the reference's datetime). Throws on any other text.
  function time(text) {
    var m = typeof text === "string" ? TIME.exec(text) : null;
    if (!m) throw new InputError("not an IP §5.2 time: " + JSON.stringify(text));
    var t = { y: +m[1], mo: +m[2], d: +m[3], h: +m[4], mi: +m[5], s: +m[6] };
    if (t.y < 1 || t.mo < 1 || t.mo > 12 || t.d < 1 || t.d > daysIn(t.y, t.mo) || t.h > 23 || t.mi > 59 || t.s > 59) {
      throw new InputError("not an IP §5.2 time: " + JSON.stringify(text));
    }
    return t;
  }
  function timeKey(t) { return [t.y, t.mo, t.d, t.h, t.mi, t.s]; }
  function compare(a, b) {
    var x = timeKey(a), y = timeKey(b);
    for (var i = 0; i < x.length; i += 1) if (x[i] !== y[i]) return x[i] < y[i] ? -1 : 1;
    return 0;
  }

  // SH 5.1: the same time of day and day of the month, `months` calendar months
  // earlier, on the last day of a shorter month; null before year 1.
  function windowStart(anchor, months) {
    var total = anchor.y * 12 + (anchor.mo - 1) - months;
    var year = Math.floor(total / 12), month = total - year * 12 + 1;
    if (year < 1) return null;
    return { y: year, mo: month, d: Math.min(anchor.d, daysIn(year, month)), h: anchor.h, mi: anchor.mi, s: anchor.s };
  }

  function inWindow(agreedAt, window, anchor) {
    if (compare(agreedAt, anchor) > 0) return false;
    if (window.all === true) return true;
    var start = windowStart(anchor, window.months);
    return start === null || compare(agreedAt, start) >= 0;
  }

  // SH 5.3: digits(value) - assetScale - 1; null for a zero amount. One input
  // the reference refuses and this cannot: an assetScale written 2.0, which
  // JSON.parse reads as the integer 2 (the reference reads a float).
  function decade(amount) {
    var value = amount.value, scale = amount.assetScale;
    if (typeof value !== "string" || !VALUE.test(value)) throw new InputError("amount value is not an exact integer string: " + JSON.stringify(value));
    if (!Number.isInteger(scale) || scale < 0 || scale > 255) throw new InputError("amount assetScale out of range: " + JSON.stringify(scale));
    return value === "0" ? null : value.length - scale - 1;
  }

  // SH 11.2: a row result, with value and remedy exactly where the status carries them, and local only as true.
  function checkRow(ref, row, derivation) {
    var bad = function (what) { return new InputError("deal " + ref + ": " + what + " " + JSON.stringify(row)); };
    var six = kinded(derivation);
    var nine = derivation === DERIVATION_9;
    if (!isObj(row) || !subset(keys(row), nine ? ROW_MEMBERS_9 : six ? ROW_MEMBERS_6 : ROW_MEMBERS)) throw bad("malformed row result");
    if (!has(OWED_BY, row.owed_by) || !has(ROW_STATUSES, row.status)) throw bad("malformed row result");
    // SH 15.2: under /6 a row result also carries its kind and whose statements its status rests on.
    if (six && (!has(ROW_KINDS, row.kind) || !has(STATED_BY, row.stated_by) || !has(own(STATED_BY_STATUS, row.status) ? STATED_BY_STATUS[row.status] : STATED_BY, row.stated_by))) throw bad("row kind or stated_by");
    // SH 18.2: every /9 row result states its settlement, null for a row that is not a payment.
    if (nine && row.settlement !== null && !(row.kind === "payment" && typeof row.settlement === "string" && HEX64.test(row.settlement))) throw bad("row settlement");
    if (own(row, "value") !== has(VALUED, row.status) || (own(row, "value") && !has(ROW_VALUES, row.value))) throw bad("row value");
    var unmet = has(UNMET_STATUSES, row.status) && row.value === "not_met";
    var allowed = row.status === "ruled" ? REMEDIES : unmet ? UNRULED_REMEDIES : [];
    if (own(row, "remedy") !== (allowed.length > 0) || (own(row, "remedy") && !has(allowed, row.remedy))) throw bad("row remedy");
    if (own(row, "local") && row.local !== true) throw bad("row local");
  }

  // The deal entry's form (SH 5.2; under /3, 11.2). A malformed entry is an input error, never a count. A /1 entry cannot be filled without an amount (SH 3).
  function checkEntry(deal, derivation) {
    if (!isObj(deal)) throw new InputError("a deal entry is not an object");
    if (typeof deal.deal !== "string" || !deal.deal) throw new InputError("deal entry without a deal reference");
    var v3 = shelf(derivation);
    if (v3 && !subset(keys(deal), derivation === DERIVATION_3 ? ENTRY_MEMBERS_3 : sellerTallied(derivation) ? ENTRY_MEMBERS_6.concat(["forums"]) : kinded(derivation) ? ENTRY_MEMBERS_6 : ENTRY_MEMBERS_4)) throw new InputError("deal " + deal.deal + ": a member a " + (kinded(derivation) ? derivation.slice(-2) : "/3 or /4") + " entry does not have");
    time(deal.agreed_at);
    if (own(deal, "counterparty_class") && !has(COUNTERPARTY_CLASSES, deal.counterparty_class)) {
      throw new InputError("unknown counterparty_class: " + JSON.stringify(deal.counterparty_class));
    }
    [["role", ROLES], ["happened", HAPPENED]].concat(v3 ? [] : [["outcome", OUTCOMES]]).forEach(function (p) {
      if (!has(p[1], deal[p[0]])) throw new InputError("deal " + deal.deal + ": " + p[0] + " " + JSON.stringify(deal[p[0]]));
    });
    if (v3) {
      if (derivation !== DERIVATION_3 && own(deal, "no_witness_time") && deal.no_witness_time !== true) throw new InputError("deal " + deal.deal + ": no_witness_time " + JSON.stringify(deal.no_witness_time));
      if (own(deal, "left_out") && deal.left_out !== "no_witness_time") throw new InputError("deal " + deal.deal + ": left_out " + JSON.stringify(deal.left_out));
      if (!Array.isArray(deal.rows) || deal.rows.length === 0) throw new InputError("deal " + deal.deal + ": rows is not a non-empty array");
      deal.rows.forEach(function (r) { checkRow(deal.deal, r, derivation); });
    }
    if (own(deal, "amount") || derivation === DERIVATION) {
      var amount = deal.amount;
      if (!isObj(amount) || typeof amount.assetCode !== "string" || !CURRENCY.test(amount.assetCode)) {
        throw new InputError("deal " + deal.deal + ": amount without an SR assetCode");
      }
      decade(amount);
    }
    if (!Array.isArray(deal.disputes)) throw new InputError("deal " + deal.deal + ": disputes is not an array");
    deal.disputes.forEach(function (d) {
      if (!isObj(d) || !has(SIDES, d.side) || !has(DISPUTE_OUTCOMES, d.outcome) || !has(FORUMS, d.forum)) {
        throw new InputError("deal " + deal.deal + ": malformed dispute " + JSON.stringify(d));
      }
    });
    if (kinded(derivation)) {
      deal.disputes.forEach(function (d) {
        if (!has(ROW_KINDS, d.row_kind)) throw new InputError("deal " + deal.deal + ": dispute row_kind " + JSON.stringify(d));
      });
      if (!Array.isArray(deal.returns)) throw new InputError("deal " + deal.deal + ": returns is not an array");
      deal.returns.forEach(function (x) {
        if (!isObj(x) || !sameSet(keys(x), ["at", "recorded_by", "condition"]) || !has(RETURN_SIDES, x.recorded_by) || !has(RETURN_CONDITIONS, x.condition)) {
          throw new InputError("deal " + deal.deal + ": malformed return result " + JSON.stringify(x));
        }
        // SH 15.2: a return one side recorded alone states one condition.
        if (x.condition === "differs" && x.recorded_by !== "both") throw new InputError("deal " + deal.deal + ": a return recorded by one side cannot differ");
        if (x.at !== null) time(x.at);
      });
    }
    // SH 16.2: finality is none exactly for an open or withdrawn dispute.
    if (finalitied(derivation)) deal.disputes.forEach(function (d) {
      if (!has(FINALITIES, d.finality) || (d.finality === "none") !== (d.outcome === "open" || d.outcome === "withdrawn")) throw new InputError("deal " + deal.deal + ": dispute finality " + JSON.stringify(d));
    });
    if (sellerTallied(derivation)) {
      // SH 17.1, 17.2: every dispute states its answer; the deal names its forum classes, sorted, each once.
      deal.disputes.forEach(function (d) {
        if (!has(ANSWERS, d.answer) || (d.answer === "withdrawn" && d.outcome !== "withdrawn") || (d.answer === "waiting" && d.outcome === "withdrawn")) throw new InputError("deal " + deal.deal + ": dispute answer " + JSON.stringify(d));
      });
      if (!Array.isArray(deal.forums) || !deal.forums.every(function (f, i) { return has(FORUMS, f) && (i === 0 || deal.forums[i - 1] < f); })) throw new InputError("deal " + deal.deal + ": forums " + JSON.stringify(deal.forums));
    }
  }

  // SH 11.3 and 11.4: a counted /3 deal's outcome, the first rule that applies, and for a did_not_hold deal whether the holder did not honour a ruling or remedied its unmet rows. Only rows the holder owed can make a deal did_not_hold.
  function outcomeOf(rows) {
    var mine = rows.filter(function (r) { return r.owed_by === "holder"; });
    if (mine.some(function (r) { return r.status === "ruled" && r.remedy === "not_honoured"; })) return { outcome: "did_not_hold", detail: "not_honoured" };
    var unmet = mine.filter(function (r) { return (has(UNMET_STATUSES, r.status) || r.status === "ruled") && r.value === "not_met"; });
    var failed = { outcome: "did_not_hold", detail: unmet.every(function (r) { return r.remedy === "made"; }) ? "remedied" : null };
    // A final unmet row comes before the rows still open, so a dispute cannot hide it.
    if (unmet.some(function (r) { return r.status !== "agreed_so_far"; })) return failed;
    if (rows.some(function (r) { return r.status === "in_disagreement" || r.status === "in_dispute" || r.status === "no_statement" || (r.status === "waiting" && r.value === "not_met"); })) return { outcome: "undecided", detail: null };
    if (unmet.length) return failed;
    // A row not reached comes after did_not_hold, so it cannot hide an unmet row.
    if (rows.some(function (r) { return has(["not_reached", "not_due", "waiting", "agreed_so_far"], r.status); })) return { outcome: "undecided", detail: null };
    return { outcome: "held", detail: null };
  }

  function zero(parts) {
    var t = { of: 0 };
    parts.forEach(function (p) { t[p] = 0; });
    return t;
  }

  // SH 4: by currency (code point order), then decade, the zero-amount band first.
  function bandOrder(a, b) {
    if (a.currency !== b.currency) return a.currency < b.currency ? -1 : 1;
    if ((a.decade === null) !== (b.decade === null)) return a.decade === null ? -1 : 1;
    var x = a.decade === null ? 0 : a.decade, y = b.decade === null ? 0 : b.decade;
    return x === y ? 0 : x < y ? -1 : 1;
  }

  // SH 15.3: the class of a delivery row the holder owed as a seller.
  function deliveryClass(row) {
    if (row.value === "met" && (row.status === "agreed" || row.status === "agreed_so_far")) return "confirmed_by_buyer";
    if (row.value === "met" && (row.status === "waiting" || row.status === "uncontested") && row.stated_by === "holder") return "seller_only";
    return "other";
  }

  // The tallies SH 5 (under /3, 11) derives from the deal entries.
  // SH 18.2 and 18.3: one settlement supports one payment row, that of the deal agreed earliest (then the lowest deal
  // reference, by code point), over every entry held; the tally is over the counted deals with a payment row. A row is
  // its entry's position and its own, so an entry given twice never holds a settlement twice.
  function byCodePoint(a, b) {
    var x = Array.from(a), y = Array.from(b);
    for (var i = 0; i < Math.min(x.length, y.length); i++) if (x[i] !== y[i]) return x[i].codePointAt(0) - y[i].codePointAt(0);
    return x.length - y.length;
  }
  function outsidePayment(deals, window, anchor) {
    var order = deals.map(function (_, n) { return n; }).sort(function (a, b) {
      return byCodePoint(deals[a].agreed_at, deals[b].agreed_at) || byCodePoint(deals[a].deal, deals[b].deal);
    });
    var holds = new Map();
    order.forEach(function (n) {
      deals[n].rows.forEach(function (r, i) {
        if (r.kind === "payment" && r.settlement !== null && !holds.has(r.settlement)) holds.set(r.settlement, n + ":" + i);
      });
    });
    var t = zero(OUTSIDE_PAYMENT_PARTS);
    deals.forEach(function (deal, n) {
      if (!inWindow(time(deal.agreed_at), window, anchor)) return;
      var paid = false, settled = true;
      deal.rows.forEach(function (r, i) {
        if (r.kind !== "payment") return;
        paid = true;
        settled = settled && holds.get(r.settlement) === n + ":" + i;
      });
      if (!paid) return;
      t.of += 1;
      t[settled ? "settled_outside" : "no_outside_record"] += 1;
    });
    return t;
  }

  function counts(deals, window, anchor, derivation) {
    var v3 = shelf(derivation);
    var t = {};
    talliesOf(derivation).forEach(function (p) { t[p[0]] = zero(p[1]); });
    if (derivation !== DERIVATION) t.unpriced = zero(OUTCOMES);
    var bands = {};
    var order = [];
    var disputes = {};
    SIDES.forEach(function (side) { disputes[side] = { of: 0, by_outcome: zero(outcomesOf(derivation)), by_forum: zero(FORUMS) }; });
    deals.forEach(function (deal) {
      checkEntry(deal, derivation);
      if (kinded(derivation) && deal.role === "bought") {
        // SH 15.3: a return counts by its own time, so a deal agreed before the window is read for its returns too; a
        // return with no time is in the window (SH 11.1).
        deal.returns.forEach(function (x) {
          if (x.at !== null && !inWindow(time(x.at), window, anchor)) return;
          t.returns.of += 1;
          if (x.recorded_by === "both") {
            t.returns.both += 1;
            if (x.condition === "used") t.returns.used_both += 1;
            if (x.condition === "differs") t.returns.condition_differs += 1;
          } else t.returns[x.recorded_by + "_only"] += 1;
        });
      }
      if (!inWindow(time(deal.agreed_at), window, anchor)) return;
      t.in_window.of += 1;
      // SH 11.2: under /3 a deal left out is not counted either.
      var shop = deal.counterparty_class === NOT_COUNTED;
      // SH 14: under /5 a shop purchase is counted, and tallied in `shop_preauth`.
      if ((shop && !countsAll(derivation)) || (derivation === DERIVATION_3 && own(deal, "left_out"))) {
        t.in_window.not_counted += 1;
        if (derivation === DERIVATION_3) {
          t.not_counted.of += 1;
          t.not_counted[shop ? "shop_preauth" : "no_witness_time"] += 1;
        }
        return;
      }
      t.in_window.counted += 1;
      t.class_missing.of += 1;
      if (!own(deal, "counterparty_class")) t.class_missing.count += 1;
      if (countsAll(derivation)) {
        t.shop_preauth.of += 1;
        if (shop) t.shop_preauth.count += 1;
      }
    if (kinded(derivation)) {
        deal.rows.forEach(function (row) {
          t.kind_not_stated.of += 1;
          if (row.kind === "not_stated") t.kind_not_stated.count += 1;
          if (deal.role === "provided" && row.owed_by === "holder" && row.kind === "delivery") {
            t.deliveries.of += 1;
            t.deliveries[deliveryClass(row)] += 1;
          }
        });
        deal.disputes.forEach(function (x) {
          if (x.side === "raised" && x.row_kind === "condition") {
            t.condition_claims.of += 1;
            // SH 16.3: a loss still provisional is not yet a loss.
            if (x.outcome === "against" && (!finalitied(derivation) || x.finality === "final")) t.condition_claims.lost += 1;
          }
        });
      }
      if (sellerTallied(derivation) && deal.role === "provided") {
        // SH 17.3: the seller tallies, over the deals the holder provided.
        t.agreed_forums.of += 1;
        if (deal.forums.length === 0) t.agreed_forums.none += 1;
        deal.forums.forEach(function (f) { t.agreed_forums[f] += 1; });
        deal.disputes.forEach(function (x) {
          if (x.side !== "received") return;
          t.unanswered.of += 1;
          if (x.answer === "unanswered") t.unanswered.count += 1;
          else if (x.answer === "waiting") t.unanswered.waiting += 1;
        });
      }
      var result = deal.outcome;
      if (v3) {
        var r = outcomeOf(deal.rows);
        result = r.outcome;
        if (result === "did_not_hold") {
          ["remedied", "not_honoured"].forEach(function (name) {
            t[name].of += 1;
            if (r.detail === name) t[name].count += 1;
          });
        }
        t.local_times.of += 1;
        if (deal.rows.some(function (x) { return x.local === true; }) || deal.no_witness_time === true) t.local_times.count += 1;
      }
      [["outcomes", result], ["roles", deal.role], ["happened", deal.happened]].forEach(function (p) {
        t[p[0]].of += 1;
        t[p[0]][p[1]] += 1;
      });
      var band;
      if (!own(deal, "amount")) {
        // SH 5.3: an unpriced deal (/2, /3) is in `unpriced` and in no band.
        band = t.unpriced;
      } else {
        var d = decade(deal.amount);
        var key = JSON.stringify([deal.amount.assetCode, d]);
        if (!own(bands, key)) {
          bands[key] = { currency: deal.amount.assetCode, decade: d, of: 0, held: 0, did_not_hold: 0, undecided: 0 };
          order.push(bands[key]);
        }
        band = bands[key];
      }
      band.of += 1;
      band[result] += 1;
      deal.disputes.forEach(function (x) {
        var tally = disputes[x.side];
        tally.of += 1;
        tally.by_outcome.of += 1;
        tally.by_outcome[finalitied(derivation) && x.finality !== "none" ? x.outcome + "_" + x.finality : x.outcome] += 1;
        tally.by_forum.of += 1;
        tally.by_forum[x.forum] += 1;
      });
    });
    if (derivation === DERIVATION_9) t.outside_payment = outsidePayment(deals, window, anchor);
    t.bands = order.sort(bandOrder);
    t.disputes = disputes;
    return t;
  }

  function windowForm(w) {
    if (!isObj(w)) return false;
    if (sameSet(keys(w), ["all"])) return w.all === true;
    return sameSet(keys(w), ["months"]) && isNumber(w.months) && w.months >= 1;
  }

  function policyWindow(w) {
    return windowForm(w) && (own(w, "all") || (Number.isInteger(w.months) && w.months <= MAX_COUNT));
  }

  // SH 6 card_form: exactly the tally's parts, each a number, and optionally `of`.
  function tallyForm(t, parts) {
    if (!isObj(t)) return false;
    var k = keys(t);
    if (!subset(parts, k) || !subset(k, parts.concat(["of"]))) return false;
    return k.every(function (x) { return isNumber(t[x]); });
  }

  function cardForm(card, derivation) {
    if (!isObj(card)) return false;
    // SH 18.3: a business holder's /9 card adds both members or neither.
    var business = derivation === DERIVATION_9 && (own(card, "holder_business") || own(card, "outside_payment"));
    if (!sameSet(keys(card), business ? membersOf(derivation).concat(["holder_business", "outside_payment"]) : membersOf(derivation))) return false;
    if (card.derivation !== derivation || !has(HOLDER_KINDS, card.holder_kind)) return false;
    if (card.controller_class !== CONTROLLER_CLASSES[card.holder_kind]) return false;
    if (!["anchor", "policy"].every(function (m) { return typeof card[m] === "string" && HEX64.test(card[m]); })) return false;
    if (derivation === DERIVATION_9 && card.counts_label !== "self_reported") return false;
    if (business && (card.holder_business !== "declared" || card.holder_kind !== "node" || !tallyForm(card.outside_payment, OUTSIDE_PAYMENT_PARTS))) return false;
    if (typeof card.since !== "string" || !MONTH.test(card.since)) return false;
    if (!windowForm(card.window)) return false;
    if (!talliesOf(derivation).every(function (p) { return tallyForm(card[p[0]], p[1]); })) return false;
    if (derivation !== DERIVATION && !tallyForm(card.unpriced, OUTCOMES)) return false;
    if (shelf(derivation)) {
      if (typeof card.coverage_start !== "string" || !MONTH.test(card.coverage_start) || card.coverage_start < card.since) return false;
    }
    var bands = card.bands;
    if (!Array.isArray(bands)) return false;
    for (var i = 0; i < bands.length; i += 1) {
      var band = bands[i];
      if (!isObj(band) || !subset(BAND_KEYS, keys(band))) return false;
      if (typeof band.currency !== "string" || !CURRENCY.test(band.currency)) return false;
      if (band.decade !== null && !isNumber(band.decade)) return false;
      var rest = Object.create(null);
      keys(band).forEach(function (k) { if (!has(BAND_KEYS, k)) rest[k] = band[k]; });
      if (!tallyForm(rest, OUTCOMES)) return false;
      if (i > 0 && bandOrder(bands[i - 1], band) >= 0) return false;
    }
    var disputes = card.disputes;
    if (!isObj(disputes) || !sameSet(keys(disputes), SIDES)) return false;
    return SIDES.every(function (side) {
      var d = disputes[side];
      if (!isObj(d) || !subset(["by_outcome", "by_forum"], keys(d)) || !subset(keys(d), ["of", "by_outcome", "by_forum"])) return false;
      if (own(d, "of") && !isNumber(d.of)) return false;
      return tallyForm(d.by_outcome, outcomesOf(card.derivation)) && tallyForm(d.by_forum, FORUMS);
    });
  }

  function numbers(v, out) {
    if (Array.isArray(v)) v.forEach(function (x) { numbers(x, out); });
    else if (isObj(v)) keys(v).forEach(function (k) { numbers(v[k], out); });
    else if (isNumber(v)) out.push(v);
    return out;
  }

  function integral(n, low) { return Number.isInteger(n) && n >= low && n <= MAX_COUNT; }

  // SH 6: every number an integer of at most 2^53 - 1 in magnitude, and 0 or
  // more except a band's decade.
  function countsIntegral(card) {
    var decades = [];
    var rest = card;
    if (isObj(card) && Array.isArray(card.bands)) {
      rest = Object.create(null);
      keys(card).forEach(function (k) { rest[k] = card[k]; });
      rest.bands = card.bands.map(function (band) {
        if (!isObj(band) || !own(band, "decade")) return band;
        decades.push(band.decade);
        var copy = Object.create(null);
        keys(band).forEach(function (k) { if (k !== "decade") copy[k] = band[k]; });
        return copy;
      });
    }
    return numbers(rest, []).every(function (n) { return integral(n, 0); }) &&
      numbers(decades, []).every(function (n) { return integral(n, -MAX_COUNT); });
  }

  // Exact sums over counts already checked integral (a sum may pass 2^53).
  function big(v) { return BigInt(v); }
  function sum(list, f) { return list.reduce(function (s, x) { return s + big(f(x)); }, 0n); }
  function partitions(t, parts) { return own(t, "of") && sum(parts, function (p) { return t[p]; }) === big(t.of); }
  // A window with its month count as an integer.
  function whole(w) { return own(w, "all") ? { all: true } : { months: Math.trunc(w.months) }; }

  // SH 4 "Denominators" (under /3, 11.6). Run only on a card whose form and counts are PASS.
  function denominator(card, derivation) {
    var v3 = shelf(derivation);
    var tallies = talliesOf(derivation);
    for (var i = 0; i < tallies.length; i += 1) {
      var name = tallies[i][0], t = card[name];
      if (!own(t, "of")) return false;
      if (name === "class_missing" || name === "remedied" || name === "not_honoured" || name === "local_times" || name === "shop_preauth" || name === "kind_not_stated") {
        if (big(t.count) > big(t.of)) return false;
      } else if (name === "returns") {
        // SH 15.3: three parts partition it; used_both and condition_differs are among both.
        if (!partitions(t, RETURN_PARTS.slice(0, 3)) || big(t.used_both) + big(t.condition_differs) > big(t.both)) return false;
      } else if (name === "condition_claims") {
        if (big(t.lost) > big(t.of)) return false;
      } else if (name === "unanswered") {
        // SH 17.3: answered and withdrawn disputes are in neither part.
        if (big(t.count) + big(t.waiting) > big(t.of)) return false;
      } else if (name === "agreed_forums") {
        // SH 17.3: the classes do not partition `of`: a deal may name several.
        var named = big(t.of) - big(t.none);
        if (named < big(0) || FORUMS.some(function (f) { return big(t[f]) > named; }) || sum(FORUMS, function (f) { return t[f]; }) < named) return false;
      } else if (!partitions(t, tallies[i][1])) return false;
    }
    var counted = big(card.in_window.counted);
    if (["class_missing", "outcomes", "roles", "happened"].some(function (n) { return big(card[n].of) !== counted; })) return false;
    // SH 15.3: a condition claim the holder raised is one of its raised disputes.
    if (kinded(derivation) && own(card.disputes.raised, "of") && big(card.condition_claims.of) > big(card.disputes.raised.of)) return false;
    if (countsAll(derivation)) {
      // SH 14: every deal in the window is counted, and a shop purchase carries a class, so it is not in class_missing.
      if (big(card.in_window.not_counted) !== 0n || big(card.shop_preauth.of) !== counted || big(card.shop_preauth.count) + big(card.class_missing.count) > counted) return false;
    }
    if (v3 && (big(card.local_times.of) !== counted || (derivation === DERIVATION_3 && big(card.not_counted.of) !== big(card.in_window.not_counted)))) return false;
    if (card.bands.some(function (band) { return !partitions(band, OUTCOMES) || big(band.of) < 1n; })) return false;
    // SH 4: on a /2 or /3 card the bands and `unpriced` together partition the outcomes.
    var priced = card.bands.slice();
    if (derivation !== DERIVATION) {
      if (!partitions(card.unpriced, OUTCOMES)) return false;
      priced.push(card.unpriced);
    }
    if (["of"].concat(OUTCOMES).some(function (o) { return sum(priced, function (b) { return b[o]; }) !== big(card.outcomes[o]); })) return false;
    if (v3) {
      // SH 11.4: a did_not_hold deal is in at most one of the two counts.
      var dnh = big(card.outcomes.did_not_hold);
      if (["remedied", "not_honoured"].some(function (n) { return big(card[n].of) !== dnh; }) || big(card.remedied.count) + big(card.not_honoured.count) > dnh) return false;
    }
    // SH 16.3: a loss counted is a final one the raised disputes hold.
    if (finalitied(derivation) && big(card.condition_claims.lost) > big(card.disputes.raised.by_outcome.against_final)) return false;
    // SH 18.3: outside_payment's two parts partition it, among the counted deals.
    if (own(card, "outside_payment") && (!partitions(card.outside_payment, OUTSIDE_PAYMENT_PARTS) || big(card.outside_payment.of) > big(card.outcomes.of))) return false;
    // SH 17.3: agreed_forums counts the deals provided; unanswered, disputes received, none with no deal provided.
    if (sellerTallied(derivation)) {
      var provided = big(card.roles.provided), received = card.disputes.received;
      if (!own(received, "of") || big(card.agreed_forums.of) !== provided || big(card.unanswered.of) > big(received.of) || (provided === big(0) && big(card.unanswered.of) !== big(0))) return false;
    }
    return SIDES.every(function (side) {
      var d = card.disputes[side];
      if (!own(d, "of")) return false;
      if (!partitions(d.by_outcome, outcomesOf(derivation)) || !partitions(d.by_forum, FORUMS)) return false;
      return big(d.by_outcome.of) === big(d.of) && big(d.by_forum.of) === big(d.of);
    });
  }

  var status = function (ok) { return ok ? "PASS" : "FAIL"; };

  // The six card properties of SH 6, in order, from what the caller holds:
  // `policy` {digest, window}, `asOf` {anchor, anchor_time,
  // first_checkpoint_time, and under /3 coverage_start_time}, `deals` (every deal entry at the anchor), each
  // optional (null or undefined); a property that needs a missing one is
  // NOT_CHECKED. Throws InputError on a malformed input, never on a malformed card.
  // `derivation` is the token the card is checked under (standard_history/1 when omitted).
  // settlementReports names the settlements whose check reports were handed over with the entries: without one an entry
  // names, a business holder's /9 card is not recomputed (SH 18.3).
  function checkCard(cardIn, policy, asOf, deals, derivation, settlementReports) {
    if (derivation === undefined) derivation = DERIVATION;
    // As the Python reference reads it: a list, never one string that would match a settlement as a substring.
    if (settlementReports !== undefined && !Array.isArray(settlementReports)) throw new InputError("settlement_reports is not a list of settlements");
    if (!has([DERIVATION, DERIVATION_2, DERIVATION_3, DERIVATION_4, DERIVATION_5, DERIVATION_6, DERIVATION_7, DERIVATION_8, DERIVATION_9], derivation)) throw new InputError("not a standard_history token: " + JSON.stringify(derivation));
    // A card nested deeper than the shared 128-level limit reads as no card.
    var parsed = !nestedTooDeep(cardIn);
    var card = parsed ? cardIn : null;
    var p = {};
    p.card_form = status(cardForm(card, derivation));
    p.counts_integral = status(parsed && countsIntegral(card));
    p.denominator = p.card_form === "PASS" && p.counts_integral === "PASS" ? status(denominator(card, derivation)) : "NOT_CHECKED";
    if (policy === null || policy === undefined) {
      p.window_from_policy = "NOT_CHECKED";
    } else {
      if (!isObj(policy)) throw new InputError("the policy is not an object");
      if (!policyWindow(policy.window)) throw new InputError("not a policy window: " + JSON.stringify(policy.window));
      p.window_from_policy = status(isObj(card) && windowForm(card.window) && equal(card.window, policy.window) && equal(card.policy, policy.digest));
    }
    if (asOf === null || asOf === undefined) {
      p.as_of = "NOT_CHECKED";
    } else {
      if (!isObj(asOf)) throw new InputError("as_of is not an object");
      time(asOf.first_checkpoint_time);
      var ok = isObj(card) && equal(card.anchor, asOf.anchor) && card.since === asOf.first_checkpoint_time.slice(0, 7);
      if (shelf(derivation)) {
        // SH 11.1, 11.7: the coverage start's month is the card's, and the anchor is at or after it.
        time(asOf.coverage_start_time);
        time(asOf.anchor_time);
        ok = ok && card.coverage_start === asOf.coverage_start_time.slice(0, 7) && asOf.coverage_start_time <= asOf.anchor_time;
      }
      p.as_of = status(ok);
    }
    // Every token recounts over the card's own window (SH 5.1) and needs no policy; the policy's window is only compared with it.
    var ready = deals !== null && deals !== undefined && asOf !== null && asOf !== undefined &&
      ["card_form", "counts_integral", "denominator"].every(function (k) { return p[k] === "PASS"; });
    if (!ready) {
      p.counts_recompute = "NOT_CHECKED";
    } else {
      var derived = counts(deals, whole(card.window), time(asOf.anchor_time), derivation);
      var business = own(card, "holder_business");
      if (!business) delete derived.outside_payment;
      // SH 18.3: without a settlement's check report the card's outside_payment is not recomputed.
      var unreported = business && deals.some(function (d) {
        return d.rows.some(function (r) { return typeof r.settlement === "string" && !has(settlementReports || [], r.settlement); });
      });
      p.counts_recompute = unreported ? "NOT_CHECKED" : status(keys(derived).every(function (k) { return equal(card[k], derived[k]); }));
    }
    return p;
  }

  // SH 6: a standard card has no FAIL, and its form, counts and denominators PASS.
  function isStandard(p) {
    return PROPERTIES.every(function (k) { return p[k] === "PASS" || p[k] === "NOT_CHECKED"; }) &&
      ["card_form", "counts_integral", "denominator"].every(function (k) { return p[k] === "PASS"; });
  }

  // ---- reading the bundle ----------------------------------------------------

  // The runtime's verification gate (resolveModules, step 1), for a context the
  // runtime did not gate (a test, a host that calls the module directly).
  function bundleVerified(v) {
    var obj = function (x) { return isObj(x) ? x : {}; };
    var claim = function (c) { return { status: obj(c).status, findings: Array.isArray(obj(c).findings) ? obj(c).findings : [] }; };
    var m = claim(obj(v).perRecordMembership);
    var results = obj(obj(v).capsuleResults);
    var unbound = function (f) { return typeof f === "string" && f.indexOf("membership_record_unbound:") === 0; };
    return isObj(v) && claim(v.graphClosure).status === "pass" && claim(v.intervalCoverage).status === "pass" &&
      (m.status === "pass" || (m.status === "fail" && m.findings.length > 0 && m.findings.every(unbound))) &&
      keys(results).every(function (k) { return obj(results[k]).ok === true; }) &&
      Array.isArray(v.disclosures) && v.disclosures.every(function (d) { return obj(d).status === "disclosure_match" || obj(d).status === "withheld"; });
  }

  // Whether the checkpoint covers the root record itself: the gate lets a
  // record whose log position is unbound through (membership_record_unbound).
  function rootCovered(context) {
    var m = isObj(context.verification) && isObj(context.verification.perRecordMembership) ? context.verification.perRecordMembership : {};
    if (m.status === "pass") return true;
    return (Array.isArray(m.findings) ? m.findings : []).indexOf("membership_record_unbound:" + context.root) < 0;
  }

  function block(bundle) {
    var ext = isObj(bundle) && isObj(bundle.extensions) ? bundle.extensions : {};
    return own(ext, EXTENSION) ? ext[EXTENSION] : undefined;
  }

  var HEX_OCTETS = /^(?:[0-9a-f]{2})+$/;
  function hexOctets(v) { return typeof v === "string" && HEX_OCTETS.test(v); }

  // The block's shape: closed; each member's own form is checkCard's (and the
  // anchor's time is read for the dates the page draws).
  function readBlock(b) {
    if (!isObj(b)) throw new InputError("the " + EXTENSION + " block is not an object");
    keys(b).forEach(function (k) { if (!has(BLOCK_MEMBERS, k)) throw new InputError("the block carries an unknown member: " + k); });
    if (own(b, "policy") && (!isObj(b.policy) || !sameSet(keys(b.policy), ["digest", "window"]) || typeof b.policy.digest !== "string")) {
      throw new InputError("the block's policy is not {digest, window}");
    }
    if (own(b, "as_of")) {
      var a = b.as_of;
      var base = ["anchor", "anchor_time", "first_checkpoint_time"];
      if (!isObj(a) || !base.every(function (k) { return own(a, k); }) || keys(a).some(function (k) { return !has(base.concat(AS_OF_WITNESS, ["coverage_start_time"]), k); }) || typeof a.anchor !== "string") {
        throw new InputError("the block's as_of is not {anchor, anchor_time, first_checkpoint_time} with optional coverage_start_time, checkpoint and receipts");
      }
      time(a.anchor_time);
      if (own(a, "coverage_start_time")) time(a.coverage_start_time);
      if (own(a, "checkpoint") && !hexOctets(a.checkpoint)) throw new InputError("the block's as_of.checkpoint is not lowercase hex");
      if (own(a, "receipts") && !(Array.isArray(a.receipts) && a.receipts.length >= 1 && a.receipts.length <= 64 && a.receipts.every(hexOctets))) {
        throw new InputError("the block's as_of.receipts is not 1 to 64 lowercase hex strings");
      }
    }
    if (own(b, "deals") && !Array.isArray(b.deals)) throw new InputError("the block's deals is not an array");
    // card_statements (capsule-viewer#342; SH 13.3) is never checked here and never makes the block unreadable: an entry that is
    // not a string, or a member that is not an array, stands for a card statement that fails SH 13.1 (a statement that does not
    // pass changes nothing about the card). The runtime bounds the count and the sizes.
    var statements = null;
    if (own(b, "card_statements")) statements = Array.isArray(b.card_statements) ? b.card_statements.map(function (x) { return typeof x === "string" ? x : ""; }) : [""];
    return { policy: own(b, "policy") ? b.policy : null, as_of: own(b, "as_of") ? b.as_of : null, deals: own(b, "deals") ? b.deals : null, card_statements: statements };
  }

  function rootCard(context) {
    var r = context.resolvedDisclosures && context.root ? context.resolvedDisclosures.get(context.root) : undefined;
    var input = r && r.agent_input;
    if (!input || input.state !== "disclosed") throw new InputError("the root record's agent_input, the card, is not disclosed");
    return input.payload;
  }

  // ---- the model -------------------------------------------------------------

  var DEPTHS = ["L0", "L1", "L2"];

  function words(key, values) {
    var text = own(WORDS, key) ? WORDS[key] : key;
    return text.replace(/\{([a-z_]+)\}/g, function (m, name) { return values && own(values, name) ? String(values[name]) : m; });
  }

  // A line that counts out of `of` deals has its own words when `of` is 1 (#1380).
  function counted(key, of, values) { return words(of === 1 ? key + ".one" : key, values); }

  function pad2(n) { return n < 10 ? "0" + n : String(n); }

  function dateText(t) { return words("date", { month: words("month." + t.mo), day: t.d, year: t.y }); }

  // The window as dates, when the anchor's time is held: SH 5.1's start to the anchor.
  function windowDates(window, asOf) {
    if (!asOf) return null;
    var end = time(asOf.anchor_time);
    var start = window.all === true ? null : windowStart(end, window.months);
    var dates = start === null ? words("window.dates.all", { end: dateText(end) }) : words("window.dates", { start: dateText(start), end: dateText(end) });
    return dates + " · " + words("window.as_of", { month: words("month." + end.mo), day: end.d, hh: pad2(end.h), mm: pad2(end.mi) });
  }

  function windowText(window) {
    if (window.all === true) return words("window.all");
    return window.months === 1 ? words("window.months.one") : words("window.months", { n: window.months });
  }

  // A decade's bounds as decimal text in the currency's own units: 10^d to 10^(d+1).
  function power(d) {
    if (d > 18 || d < -18) return "1e" + d;
    if (d >= 0) return "1" + new Array(d + 1).join("0");
    return "0." + new Array(-d).join("0") + "1";
  }

  // The canvas draws a currency with a symbol as "$10 to under $100", and every band
  // below the first whole unit (decade 0, a sub-unit decade, the zero amount)
  // as one "under $10" row of that currency. Another currency keeps its decade
  // in its own units. A symbol stands only in its currency's own rows.
  var SYMBOLS = { USD: "$", EUR: "\u20ac", GBP: "\u00a3" };

  function grouped(digits) { return digits.replace(/\B(?=(\d{3})+(?!\d))/g, ","); }

  function symbolLabel(sym, decade) {
    if (decade === null || decade <= 0) return words("size.under", { amount: sym + "10" });
    return words("size.between", { low: sym + grouped(power(decade)), high: sym + grouped(power(decade + 1)) });
  }

  function bandLabel(band) {
    if (own(SYMBOLS, band.currency) && (band.decade === null || band.decade <= 17)) return symbolLabel(SYMBOLS[band.currency], band.decade);
    if (band.decade === null) return words("size.zero", { currency: band.currency });
    return words("size.range", { low: power(band.decade), high: power(band.decade + 1), currency: band.currency });
  }

  // {state, own, properties, card?, findings?}: what render draws.
  // Whether the root record discloses a standard_history card of a version this page does not know.
  function unknownVersion(context) {
    var card;
    try {
      card = rootCard(context);
    } catch (err) {
      if (!(err instanceof InputError)) throw err;
      return false;
    }
    var d = isObj(card) ? card.derivation : undefined;
    return typeof d === "string" && /^standard_history\/[1-9][0-9]*$/.test(d) && d !== DERIVATION && d !== DERIVATION_2 && !shelf(d);
  }

  function buildModelSync(context) {
    var bundle = isObj(context) ? context.bundle : undefined;
    var b = block(bundle);
    var ownCopy = isObj(b) && own(b, "deals");
    var none = {};
    PROPERTIES.forEach(function (p) { none[p] = "NOT_CHECKED"; });
    if (!bundleVerified(context && context.verification)) return { state: "unverified", own: ownCopy, properties: none };
    // A version this page does not know is not a failed card: it is not read at all (SH 16, 17).
    if (unknownVersion(context)) return { state: "unknown_version", own: ownCopy, properties: none };
    var inputs, card, properties, derivation, entriesMatch = false;
    try {
      inputs = readBlock(b);
      card = rootCard(context);
      // The token is the card's own; any other reads under /1, where its form fails.
      derivation = isObj(card) && shelf(card.derivation) ? card.derivation : DERIVATION;
      properties = checkCard(card, inputs.policy, inputs.as_of, inputs.deals, derivation);
      // Under /3 the formal counts_recompute needs the whole-shelf handover (SH 11.7), which this page does not have: the entries
      // only add up to the card or not (entriesMatch), and a match leaves the property NOT_CHECKED. A mismatch of the holder's own
      // copy with its own card stays FAIL.
      if (shelf(derivation)) {
        entriesMatch = properties.counts_recompute === "PASS";
        if (entriesMatch) properties.counts_recompute = "NOT_CHECKED";
      }
    } catch (err) {
      if (!(err instanceof InputError)) throw err;
      // The error text can quote a deal entry: it is never drawn.
      return { state: "unreadable", own: ownCopy, properties: none };
    }
    var held = { policy: inputs.policy !== null, as_of: inputs.as_of !== null, deals: inputs.deals !== null };
    var witnessIn = inputs.as_of && (own(inputs.as_of, "receipts") || own(inputs.as_of, "checkpoint"))
      ? { anchor: inputs.as_of.anchor, checkpoint: own(inputs.as_of, "checkpoint") ? inputs.as_of.checkpoint : null, receipts: own(inputs.as_of, "receipts") ? inputs.as_of.receipts : null }
      : null;
    var registerIn = inputs.card_statements && inputs.card_statements.length ? inputs.card_statements : null;
    // NOT_CHECKED because an earlier check failed, not because an input is missing.
    var first = ["card_form", "counts_integral"].every(function (k) { return properties[k] === "PASS"; });
    var skipped = [];
    if (!first) skipped.push("denominator");
    if (held.as_of && held.deals && !(first && properties.denominator === "PASS")) skipped.push("counts_recompute");
    if (!isStandard(properties)) {
      return { state: "refused", own: ownCopy, properties: properties, held: held, witnessIn: witnessIn, registerIn: registerIn, skipped: skipped, fails: PROPERTIES.filter(function (p) { return properties[p] === "FAIL"; }) };
    }
    return {
      state: "card",
      own: ownCopy,
      properties: properties,
      held: held,
      skipped: skipped,
      witnessIn: witnessIn,
      registerIn: registerIn,
      covered: rootCovered(context),
      card: card,
      entriesMatch: entriesMatch,
      unpriced: own(card, "unpriced") ? card.unpriced : null,
      window: windowText(card.window),
      dates: windowDates(card.window, inputs.as_of),
      // The coverage start's full date, when the block carries its time; the card itself names only its month.
      coverageDate: inputs.as_of && own(inputs.as_of, "coverage_start_time") ? dateText(time(inputs.as_of.coverage_start_time)) : null,
      snapshotDate: inputs.as_of ? dateText(time(inputs.as_of.anchor_time)) : null,
      bands: card.bands.map(function (band) { return { currency: band.currency, decade: band.decade, label: bandLabel(band), of: band.of, held: band.held, did_not_hold: band.did_not_hold, undecided: band.undecided }; }),
    };
  }

  // ---- the witness step (SH-4; IP1 6.2.2; capsule-viewer#183) ---------------

  // "{month} {day}, {year} {hh}:{mm}" UTC from a NumericDate, or null.
  function witnessedAt(seconds) {
    if (typeof seconds !== "number" || !isFinite(seconds)) return null;
    var d = new Date(seconds * 1000);
    if (isNaN(d.getTime())) return null;
    return { month: words("month." + (d.getUTCMonth() + 1)), day: d.getUTCDate(), year: d.getUTCFullYear(), hh: pad2(d.getUTCHours()), mm: pad2(d.getUTCMinutes()) };
  }

  function attach(m, witness) {
    var out = {};
    keys(m).forEach(function (k) { out[k] = m[k]; });
    out.witness = witness;
    // The model before the witness step: the page runs the step again when the reader changes their list.
    Object.defineProperty(out, "pre", { value: m, enumerable: false });
    return out;
  }

  // The reader's list, as names; none when the runtime holds none.
  function acceptedNames(EG) {
    var list = EG && typeof EG.readerWitnessPolicy === "function" ? EG.readerWitnessPolicy() : null;
    return list && Array.isArray(list.witnesses) ? list.witnesses.map(function (w) { return w.name; }) : [];
  }

  // The page's model with the snapshot's witness standing, from the runtime's
  // readerAnchorWitness: the block's checkpoint against its anchor, and the
  // Receipts under the reader's own list. The block's checkpoint is held to its
  // anchor whenever it is carried, on a refused card too: one that is not the
  // anchor's makes the block unreadable. The witness line is shown only when the
  // result is PASS and the card's as_of property is PASS; a FAIL says nothing
  // about a witness, and only NOT_CHECKED says a receipt came with the card,
  // not checked. A runtime without the check is NOT_CHECKED, never a pass.
  function withWitness(m) {
    var w = m.witnessIn;
    if (!w) return Promise.resolve(attach(m, { status: "NOT_PRESENT", shown: false, accepted: [] }));
    var EG = root.EvidenceGraph;
    var accepted = acceptedNames(EG);
    var unchecked = function () { return attach(m, { status: w.receipts ? "NOT_CHECKED" : "NOT_PRESENT", shown: false, accepted: accepted }); };
    if (!EG || typeof EG.readerAnchorWitness !== "function") return Promise.resolve(unchecked());
    return Promise.resolve(EG.readerAnchorWitness(w.anchor, w.checkpoint, w.receipts)).then(function (r) {
      if (r.checkpoint === "mismatch") {
        var none = {};
        PROPERTIES.forEach(function (p) { none[p] = "NOT_CHECKED"; });
        return { state: "unreadable", own: m.own, properties: none };
      }
      var status = r.checkpoint === "unchecked" && r.status === "PASS" ? "NOT_CHECKED" : r.status;
      var shown = m.state === "card" && status === "PASS" && m.properties.as_of === "PASS" && typeof r.witness === "string";
      var witness = { status: status, shown: shown, accepted: accepted };
      if (shown) { witness.witness = r.witness; witness.at = witnessedAt(r.witnessed_time); }
      return attach(m, witness);
    }, function () { return unchecked(); });
  }

  // ---- the registration step (SH 13; capsule-viewer#342) -----------------------

  // The page's model with the card statements' standing, from the runtime's
  // readerCardRegistered: AAC's card_registered over the statements the block
  // carries, under the reader's own list, for the key the card is signed with.
  // It is existence at a time and nothing else (SH 13): the line is shown only
  // for a PASS on a card drawn as a standard card, and it is a note beside the
  // level reached, never a property, a level or a change to anchor_inclusion.
  // A statement that does not pass is a note that one came; none draws nothing
  // (SH 13.4). A runtime without the check is NOT_CHECKED, never a pass.
  function withRegistration(m, context) {
    var EG = root.EvidenceGraph;
    var set = function (registration) {
      var out = {};
      keys(m).forEach(function (k) { out[k] = m[k]; });
      out.registration = registration;
      Object.defineProperty(out, "pre", { value: m.pre || m, enumerable: false });
      return out;
    };
    var unchecked = function () { return set({ status: "NOT_CHECKED", shown: false }); };
    if ((m.state !== "card" && m.state !== "refused") || !m.registerIn) return Promise.resolve(set({ status: "NOT_PRESENT", shown: false }));
    if (!EG || typeof EG.readerCardRegistered !== "function") return Promise.resolve(unchecked());
    return Promise.resolve(EG.readerCardRegistered(context, m.registerIn)).then(function (r) {
      var status = r && has(["PASS", "FAIL", "NOT_PRESENT", "NOT_CHECKED"], r.status) ? r.status : "NOT_CHECKED";
      // The statements are present, so a runtime that says none is not trusted to say it.
      if (status === "NOT_PRESENT") status = "NOT_CHECKED";
      // A pass with no service to name is not one this page can draw: not checked, never a pass.
      if (status === "PASS" && typeof r.service !== "string") status = "NOT_CHECKED";
      var shown = m.state === "card" && status === "PASS";
      var out = { status: status, shown: shown };
      if (shown) { out.service = r.service; out.at = witnessedAt(r.registration_time); }
      return set(out);
    }, unchecked);
  }

  // ---- the signature step (capsule-viewer#211; rule F4.7) ---------------------

  // The page's model with the card's signature standing, from the runtime's
  // readerCardSignature: PASS with the key, FAIL, NOT_PRESENT (the record
  // claims no signature) or NOT_CHECKED (a runtime without the check, or no
  // strict verdict). A card whose signature fails is drawn as that failure,
  // with none of its counts; anything but PASS and FAIL changes nothing else.
  function withSignature(m, context) {
    var EG = root.EvidenceGraph;
    var set = function (signature) {
      var out = {};
      keys(m).forEach(function (k) { out[k] = m[k]; });
      out.signature = signature;
      if (signature.status === "FAIL" && (m.state === "card" || m.state === "refused" || m.state === "unknown_version")) {
        out.state = "signature_failed";
        delete out.card;
      }
      return out;
    };
    var unchecked = function () { return set({ status: "NOT_CHECKED", key: null }); };
    if (m.state !== "card" && m.state !== "refused" && m.state !== "unknown_version") return Promise.resolve(m);
    if (!EG || typeof EG.readerCardSignature !== "function") return Promise.resolve(unchecked());
    return Promise.resolve(EG.readerCardSignature(context)).then(function (r) {
      var status = r && has(["PASS", "FAIL", "NOT_PRESENT", "NOT_CHECKED"], r.status) ? r.status : "NOT_CHECKED";
      if (status === "PASS" && !(typeof r.key_id === "string" && /^[0-9a-f]{64}$/.test(r.key_id))) status = "NOT_CHECKED";
      return set({ status: status, key: status === "PASS" ? r.key_id : null });
    }, unchecked);
  }

  function buildModel(context) {
    return Promise.resolve(buildModelSync(context)).then(function (m) { return withSignature(m, context); }).then(withWitness).then(function (m) {
      return withRegistration(m, context);
    }).then(function (m) {
      // The context stays with the model: the page runs the registration step again when the reader changes their list.
      Object.defineProperty(m, "context", { value: context, enumerable: false });
      return m;
    });
  }

  // ---- drawing (the host's document; kit class names) -------------------------

  function el(doc, tag, attrs, children) {
    var node = doc.createElement(tag);
    keys(attrs || {}).forEach(function (k) { node.setAttribute(k, attrs[k]); });
    (children || []).forEach(function (c) {
      if (c === null || c === undefined) return;
      node.appendChild(typeof c === "string" ? doc.createTextNode(c) : c);
    });
    return node;
  }

  function section(doc, title, children, attrs) {
    var a = { class: "cv-section", "data-cv": "section" };
    keys(attrs || {}).forEach(function (k) { a[k] = attrs[k]; });
    return el(doc, "section", a, [
      el(doc, "h3", { class: "cv-section__title" }, [title]),
      el(doc, "div", { class: "cv-section__body" }, children),
    ]);
  }

  function drilldown(doc, summary, children, open, attrs) {
    var a = { class: "cv-drilldown", "data-cv": "drilldown" };
    keys(attrs || {}).forEach(function (k) { a[k] = attrs[k]; });
    var node = el(doc, "details", a, [
      el(doc, "summary", {}, [summary]),
      el(doc, "div", { class: "cv-drilldown__body" }, children),
    ]);
    if (open) node.open = true;
    return node;
  }

  function row(doc, label, value, attrs) {
    return el(doc, "div", Object.assign({ class: "cv-sh__row" }, attrs || {}), [el(doc, "span", {}, [label]), el(doc, "span", { class: "cv-sh__count" }, [value])]);
  }

  // The outcome bar (SH 6, HF 4.6 "A count bar"): the three counts of the outcomes tally, held,
  // did_not_hold, undecided, as three segments of one bar. The viewBox is `of` units wide and each
  // segment is as wide as its count in those units, so the bar adds no figure and divides nothing.
  // Drawn only for a tally whose `of` is 1 or more; the counts stay beside it.
  var SVG_NS = "http://www.w3.org/2000/svg";
  function outcomeBar(doc, o) {
    if (!(o.of >= 1)) return null;
    var svg = doc.createElementNS(SVG_NS, "svg");
    svg.setAttribute("class", "cv-sh__bar");
    svg.setAttribute("viewBox", "0 0 " + o.of + " 1");
    svg.setAttribute("preserveAspectRatio", "none");
    svg.setAttribute("role", "img");
    svg.setAttribute("data-sh-bar", "outcomes");
    svg.setAttribute("aria-label", ["held", "did_not_hold", "undecided"].map(function (k) { return words("count.of", { n: o[k], of: o.of }) + " " + words("outcome." + k); }).join(", "));
    var at = 0;
    ["held", "did_not_hold", "undecided"].forEach(function (k) {
      if (!o[k]) return;
      var rect = doc.createElementNS(SVG_NS, "rect");
      rect.setAttribute("class", "cv-sh__seg cv-sh__seg--" + k);
      rect.setAttribute("data-seg", k);
      rect.setAttribute("x", String(at));
      rect.setAttribute("y", "0");
      rect.setAttribute("width", String(o[k]));
      rect.setAttribute("height", "1");
      svg.appendChild(rect);
      at += o[k];
    });
    return svg;
  }

  function dot(doc, outcome) { return el(doc, "span", { class: "cv-sh__dot cv-sh__dot--" + outcome, "aria-hidden": "true" }, []); }

  function banner(doc) {
    return el(doc, "p", { class: "cv-notice cv-tone--caution", "data-banner": "private" }, [
      el(doc, "strong", {}, [words("banner.private.label")]), " ", words("banner.private.text"),
    ]);
  }

  var who = function (m) { return m.own ? "own" : "shared"; };

  // The snapshot's witness line (9b frame 1): only a PASS under the reader's own
  // list, on a card whose as_of also passes. A Receipt that came but was not
  // checked says so; a failed one, or none, says nothing.
  function drawWitness(doc, m) {
    var w = m.witness;
    if (!w) return null;
    if (w.shown) {
      var text = w.at ? words("witness.line", { month: w.at.month, day: w.at.day, year: w.at.year, hh: w.at.hh, mm: w.at.mm, witness: w.witness })
        : words("witness.line.untimed", { witness: w.witness });
      return el(doc, "p", { class: "cv-sh__witness", "data-sh-witness": "line" }, [text]);
    }
    return w.status === "NOT_CHECKED" ? el(doc, "p", { class: "cv-muted", "data-sh-witness": "came" }, [words("witness.came")]) : null;
  }

  // The registration line (SH 13.4): only a PASS on a card drawn as a standard card, which says the key the card is signed with
  // registered it with the service as the reader's list names it, at the time (or with no time when the Receipt has none), and
  // nothing about the counts, the deals, the anchor or the key's other cards. A statement that came and did not pass says so;
  // one this page did not check says so; none draws nothing.
  function drawRegistration(doc, m) {
    var r = m.registration;
    if (!r || r.status === "NOT_PRESENT") return null;
    if (r.shown) {
      var text = r.at ? words("registration.line", { month: r.at.month, day: r.at.day, year: r.at.year, hh: r.at.hh, mm: r.at.mm, service: r.service })
        : words("registration.line.untimed", { service: r.service });
      return el(doc, "div", { "data-sh-registration": "line" }, [
        el(doc, "p", { class: "cv-sh__witness" }, [text]),
        // With no time there is no "by then": the Receipt shows only that the service logged the statement (SH 13).
        el(doc, "p", { class: "cv-muted" }, [words(r.at ? "registration.note" : "registration.note.untimed")]),
      ]);
    }
    return el(doc, "p", { class: "cv-muted", "data-sh-registration": r.status === "FAIL" ? "failed" : "came" }, [words(r.status === "FAIL" ? "registration.failed" : "registration.came")]);
  }

  // The card's signature line (9b frame 4, "signed"): only a PASS, naming the
  // key the card is signed with.
  function drawSignature(doc, m) {
    var s = m.signature;
    if (!s || s.status !== "PASS") return null;
    return el(doc, "p", { class: "cv-muted", "data-sh-signature": "line" }, [words("signature.line", { key: s.key.slice(0, 12) })]);
  }

  // No line or row of "0 of 0" (actionstate#4461). A window that holds no deal says so once (total.none). A window
  // whose deals are all left out still says how many were not counted, and nothing counted over the counted ones.
  function noDeals(c) { return c.in_window.of === 0; }
  function noCounted(c) { return !c.in_window.counted; }

  // The card's first and largest words. With nothing settled either way, "0 of 2 went as agreed" reads as two
  // failures, so the line says how many deals and that none is settled. With none counted as failed it says that,
  // not "none failed": a deal in dispute is also not settled.
  function headline(doc, c, o, v) {
    var all = countsAll(c.derivation);
    function bucket(outcome, text) { return el(doc, "strong", { class: "cv-sh__bucket", "data-outcome": outcome }, [dot(doc, outcome), text]); }
    function undecided() { return counted("sentence.undecided", o.undecided, { n: o.undecided }); }
    if (!o.held && !o.did_not_hold) {
      return el(doc, "p", { class: "cv-sh__headline" }, [
        el(doc, "span", { class: "cv-sh__bucket", "data-outcome": "undecided" }, [dot(doc, "undecided")]),
        " ",
        el(doc, "span", { class: "cv-sh__total", "data-sh-total": "none-settled" }, [counted("headline.none_settled." + (all ? "all" : v), o.of, { of: o.of })]),
      ]);
    }
    // One sentence (9b frame 1): the agreed count leads, the other two buckets follow in bold.
    var parts = [
      // No green dot where nothing went as agreed.
      o.held ? el(doc, "span", { class: "cv-sh__bucket", "data-outcome": "held" }, [dot(doc, "held")]) : null,
      o.held ? " " : null,
      el(doc, "span", { class: "cv-sh__total", "data-sh-total": "held" }, [words("total.of", { n: o.held, of: o.of })]),
      " " + (all ? counted("total.lead.v5", o.of) : words("total.lead." + v)) + " ",
      // No red dot where nothing failed.
      o.did_not_hold ? bucket("did_not_hold", words("sentence.did_not_hold", { n: o.did_not_hold }))
        : el(doc, "strong", { class: "cv-sh__bucket", "data-outcome": "did_not_hold" }, [words("sentence.none_failed")]),
    ];
    // Nothing failed and nothing open: no "0 are not settled yet".
    if (o.did_not_hold || o.undecided) parts.push(" ", bucket("undecided", undecided()));
    return el(doc, "p", { class: "cv-sh__headline" }, parts);
  }

  function drawCard(doc, m) {
    var c = m.card, o = c.outcomes, v = who(m);
    var holder = words(c.holder_kind === "node" ? "holder.node" : "holder.person");
    var since = words("holder.since", { month: words("since", { month: words("month." + Number(c.since.slice(5, 7))), year: c.since.slice(0, 4) }) });
    var total = o.of === 0
      ? [el(doc, "p", { "data-sh-total": "none" }, [words("total.none")])]
      : [
        headline(doc, c, o, v),
        outcomeBar(doc, o),
        o.undecided ? el(doc, "p", { class: "cv-muted", "data-sh-undecided-legend": "true" }, [words("undecided.legend")]) : null,
        openDisputes(doc, c),
      ];
    var v3 = shelf(c.derivation);
    var recounted = v3 ? m.entriesMatch : m.properties.counts_recompute === "PASS";
    // A recount needs the snapshot's time but not the policy (every token counts over the card's own window).
    var missing = ["as_of"].filter(function (k) { return !m.held[k]; }).map(function (k) { return words("checks.not_held." + k); });
    // SH 18.3: the entries are held, but not the check report of a settlement they name.
    if (!recounted && !missing.length && m.held.deals && m.properties.counts_recompute === "NOT_CHECKED") missing = [words("checks.not_held.settlement_reports")];
    var statementText = recounted ? words(v3 ? "counts.entries.v3" : "counts.recomputed")
      : m.held.deals ? words("counts.statement.entries", { what: missing.join(", ") }) : words("counts.statement");
    var statement = el(doc, "p", { class: "cv-muted", "data-sh-counts": recounted ? (v3 ? "entries" : "recomputed") : "statement" }, [statementText]);
    var cardBox = el(doc, "div", { class: "cv-sh__card", "data-sh": "card" }, [
      el(doc, "p", { class: "cv-sh__kicker" }, [words("card.kicker")]),
      el(doc, "p", { "data-sh-holder": c.holder_kind }, [holder + " · " + since]),
      // SH 18: a /9 card's counts are all self reported, said above any of them; a business holder's own declaration.
      c.counts_label ? el(doc, "p", { "data-sh-counts-label": c.counts_label }, [words("deals.self_reported")]) : null,
      c.holder_business ? el(doc, "p", { "data-sh-holder-business": c.holder_business }, [words("deals.holder_business." + v)]) : null,
      el(doc, "p", { class: "cv-muted", "data-sh-window": "true" }, [m.dates || words("window.no_dates", { window: m.window })]),
    ].concat(total, [
      noDeals(c) ? null : el(doc, "p", { class: "cv-muted", "data-sh-not-counted-line": "true" }, [countsAll(c.derivation) ? counted("card.counted.v5", c.in_window.of, { of: c.in_window.of }) : counted("card.not_counted", c.in_window.not_counted, { n: c.in_window.not_counted, of: c.in_window.of })]),
      // SH 14: the shop purchases count is shown beside the outcomes, as the recording party's statement.
      countsAll(c.derivation) && !noCounted(c) ? el(doc, "p", { class: "cv-muted", "data-sh-shop-preauth": "true" }, [counted("counts.shop_preauth.v5", c.shop_preauth.of, { n: c.shop_preauth.count, of: c.shop_preauth.of })]) : null,
      // SH 18.3: beside their total; no outside record is never said as a failed payment.
      c.outside_payment && c.outside_payment.of ? el(doc, "p", { class: "cv-muted", "data-sh-outside-payment": "true" }, [words("deals.outside_payment." + v, { settled: c.outside_payment.settled_outside, none: c.outside_payment.no_outside_record, of: c.outside_payment.of })]) : null,
    ], kindLines(doc, c, v), [
      // No counts, nothing to say about where they come from.
      noCounted(c) ? null : statement,
      // actionstate#4630: the counts are of the holder's own book, on both copies.
      el(doc, "p", { class: "cv-muted", "data-sh-unsent": "true" }, [words("counts.unsent." + v)]),
    ], v3 ? drawV3Lines(doc, m, v) : [], [
      drawWitness(doc, m),
      drawRegistration(doc, m),
      drawSignature(doc, m),
      el(doc, "p", { class: "cv-muted cv-mono", "data-sh-stamp": "true" }, [words("stamp", { policy: c.policy.slice(0, 12), anchor: c.anchor.slice(0, 12) })]),
    ]));
    var l0 = [
      m.own ? banner(doc) : null,
      el(doc, "h2", { class: "cv-sh__titlerow", "data-sh-title": "true" }, [
        el(doc, "span", {}, [words("title")]),
        // The holder's own copy names its level and window in the note below (lead.level), so not twice.
        m.own && m.snapshotDate ? null : " ",
        m.own && m.snapshotDate ? null : el(doc, "span", { class: "cv-sh__meta" }, [words("title.standard") + " · " + m.window]),
      ]),
      el(doc, "div", { class: "cv-sh__lead cv-sh__lead--" + v }, [
        el(doc, "p", {}, [words("lead." + v)]),
        m.own && m.snapshotDate ? el(doc, "p", { class: "cv-muted", "data-sh-lead": "level" }, [words("lead.level", { window: m.window, date: m.snapshotDate })]) : null,
      ]),
      cardBox,
      drawProves(doc, m),
      m.own ? drawSay(doc, c) : null,
    ];
    var l1 = drilldown(doc, words("heading.everything"), [el(doc, "div", { class: "cv-sh__cols" }, [
      noCounted(c) ? null : drawRoles(doc, c, v), drawSizes(doc, m), noCounted(c) ? null : drawHappened(doc, c, v), drawDisputes(doc, c, v), drawCounts(doc, c, v), drawDoesnt(doc, m),
    ])], false, { "data-sh-level": "L1" });
    return [el(doc, "div", { class: "cv-sh" }, [el(doc, "div", { class: "cv-sh__cols" }, l0)]), l1];
  }

  // SH 11.8: what became of the deals that did not hold, beside the outcomes; the coverage start; the local results. Neither remedied nor not honoured is a segment of the bar.
  function coverageMonth(c) {
    return words("since", { month: words("month." + Number(c.coverage_start.slice(5, 7))), year: c.coverage_start.slice(0, 4) });
  }
  function coverageLine(m) {
    var c = m.card;
    return m.coverageDate
      ? words("v3.coverage", { start: m.coverageDate })
      : words("v3.coverage.month", { start: coverageMonth(c) });
  }
  function drawV3Lines(doc, m, v) {
    var c = m.card;
    var lines = [];
    if (c.outcomes.did_not_hold > 0) {
      lines.push(el(doc, "p", { class: "cv-muted", "data-sh-remedied": "true" }, [counted("v3.remedied", c.remedied.of, { n: c.remedied.count, of: c.remedied.of })]));
      lines.push(el(doc, "p", { class: "cv-muted", "data-sh-not-honoured": "true" }, [counted("v3.not_honoured", c.not_honoured.of, { n: c.not_honoured.count, of: c.not_honoured.of })]));
    }
    lines.push(el(doc, "p", { class: "cv-muted", "data-sh-coverage": "true" }, [coverageLine(m)]));
    if (!noCounted(c)) lines.push(el(doc, "p", { class: "cv-muted", "data-sh-local-times": "true" }, [counted(c.derivation === DERIVATION_4 || countsAll(c.derivation) ? "v4.local_times" : "v3.local_times", c.local_times.of, { n: c.local_times.count, of: c.local_times.of })]));
    return lines;
  }

  function drawRoles(doc, c, v) {
    return section(doc, words("heading.roles"), [el(doc, "div", { class: "cv-sh__rows" }, [
      row(doc, words("role.provided." + v), words("role.count", { n: c.roles.provided, of: c.roles.of }), { "data-role": "provided" }),
      row(doc, words("role.bought." + v), words("role.count", { n: c.roles.bought, of: c.roles.of }), { "data-role": "bought" }),
    ])], { "data-sh-section": "roles" });
  }

  // "9 · all as agreed", "27 · 26 as agreed · 1 unsure": the band's total first, then each part that is not zero.
  function sizeChip(b) {
    var parts = [String(b.of)];
    if (b.held === b.of) parts.push(words("size.chip.all"));
    else {
      if (b.held > 0) parts.push(words("size.chip.held", { n: b.held }));
      if (b.did_not_hold > 0) parts.push(words("size.chip.did_not_hold", { n: b.did_not_hold }));
      if (b.undecided > 0) parts.push(words("size.chip.undecided", { n: b.undecided }));
    }
    return parts.join(" \u00b7 ");
  }

  // One group per currency, in the card's order; a row never names a second currency.
  function drawSizes(doc, m) {
    var unpriced = m.unpriced && m.unpriced.of > 0
      ? el(doc, "div", { class: "cv-sh__row", "data-sh-unpriced": "true" }, [el(doc, "span", {}, [words("sizes.unpriced")]), el(doc, "span", { class: "cv-sh__count cv-sh__count--text" }, [sizeChip(m.unpriced)])])
      : null;
    if (!m.bands.length) return section(doc, words("heading.sizes"), [el(doc, "p", {}, [words(unpriced ? "sizes.none.priced" : "sizes.none")]), unpriced], { "data-sh-section": "sizes" });
    var groups = [];
    m.bands.forEach(function (band) {
      var last = groups[groups.length - 1];
      if (!last || last.currency !== band.currency) groups.push(last = { currency: band.currency, bands: [] });
      last.bands.push(band);
    });
    var body = [el(doc, "p", { class: "cv-muted" }, [words("sizes.note")])];
    groups.forEach(function (g) {
      // Bands of one currency that read the same (the sub-unit decades, the zero amount) are one row.
      var rows = [];
      g.bands.forEach(function (band) {
        var last = rows[rows.length - 1];
        if (last && last.label === band.label) {
          ["of", "held", "did_not_hold", "undecided"].forEach(function (k) { last[k] += band[k]; });
        } else {
          rows.push({ currency: band.currency, label: band.label, of: band.of, held: band.held, did_not_hold: band.did_not_hold, undecided: band.undecided });
        }
      });
      body.push(el(doc, "p", { class: "cv-sh__currency", "data-currency-group": g.currency }, [g.currency]));
      body.push(el(doc, "div", { class: "cv-sh__rows", "data-currency-rows": g.currency }, rows.map(function (band) {
        return el(doc, "div", { class: "cv-sh__row", "data-band-currency": band.currency }, [
          el(doc, "span", {}, [band.label]),
          el(doc, "span", { class: "cv-sh__count cv-sh__count--text" }, [sizeChip(band)]),
        ]);
      })));
    });
    if (unpriced) body.push(el(doc, "div", { class: "cv-sh__rows" }, [unpriced]));
    return section(doc, words("heading.sizes"), body, { "data-sh-section": "sizes" });
  }

  function drawHappened(doc, c, v) {
    var h = c.happened;
    return section(doc, words("heading.happened"), [
      el(doc, "div", { class: "cv-sh__rows" }, [
        row(doc, words("happened.stamped_by_both"), words("count.of", { n: h.stamped_by_both, of: h.of }), { "data-happened": "stamped_by_both" }),
        row(doc, words(v === "own" ? "happened.receipt_only" : "happened.receipt_only.shared"), words("count.of", { n: h.receipt_only, of: h.of }), { "data-happened": "receipt_only" }),
        row(doc, words("happened.no_record"), words("count.of", { n: h.no_record, of: h.of }), { "data-happened": "no_record" }),
      ]),
      el(doc, "p", { class: "cv-muted" }, [words("happened.note")]),
    ], { "data-sh-section": "happened" });
  }

  // The profile (standard_history/1) seals no statement that disputes were
  // recorded, so an all-zero tally is the producer's silence, not a count of
  // none: it is drawn as "not recorded yet" rather than "raised 0". A tally
  // that counts something is drawn as it stands, and says that only files the
  // holder took in are counted.
  function drawDisputes(doc, c, v) {
    var takenIn = el(doc, "p", { class: "cv-muted", "data-sh-disputes-taken-in-only": "true" }, [words("disputes.taken_in_only")]);
    if (SIDES.every(function (side) { return !c.disputes[side].of; })) {
      return section(doc, words("heading.disputes"), [
        el(doc, "p", { "data-sh-disputes-not-recorded": "true" }, [words("disputes.not_recorded")]),
        el(doc, "p", { class: "cv-muted" }, [words("disputes.not_recorded.note")]),
        // Nothing about counting disputes beside it: the card says nothing about them (actionstate#4184).
      ], { "data-sh-section": "disputes" });
    }
    var body = SIDES.map(function (side) {
      var d = c.disputes[side], bo = d.by_outcome, bf = d.by_forum;
      var values = { of: d.of, who: words("disputes.who." + v) };
      // Under /7 and /8 each ruled outcome is said as final and not yet final, never a provisional ruling as decided (SH 16).
      outcomesOf(c.derivation).forEach(function (k) { values[k] = bo[k]; });
      FORUMS.forEach(function (k) { values[k] = bf[k]; });
      return el(doc, "div", { "data-dispute-side": side }, [
        row(doc, words("disputes." + side + "." + v), String(d.of)),
        d.of ? el(doc, "p", { class: "cv-muted" }, [words(finalitied(c.derivation) ? "disputes.outcomes.finality" : "disputes.outcomes", values)]) : null,
        d.of ? el(doc, "p", { class: "cv-muted" }, [words("disputes.forums", values)]) : null,
      ]);
    });
    return section(doc, words("heading.disputes"), body.concat([takenIn]), { "data-sh-section": "disputes" });
  }

  // How many recorded disputes are still open, over both sides. Said only where the card records a dispute, as its
  // disputes section is (drawDisputes), so the two never disagree.
  function openDisputes(doc, c) {
    if (!SIDES.some(function (side) { return c.disputes[side].of; })) return null;
    // Summed as BigInt: each side may reach 2^53-1.
    var open = SIDES.reduce(function (n, side) { return n + big(c.disputes[side].by_outcome.open); }, big(0));
    var key = !open ? "disputes.open.none" : open === big(1) ? "disputes.open.one" : "disputes.open.many";
    return el(doc, "p", { class: "cv-muted", "data-sh-open-disputes": "true" }, [words(key, { n: String(open) })]);
  }

  // SH 15.3, 15.4: what a /6 card counts by kind, one sentence per line with every count beside its total (the viewer's
  // own words for the /6 card, #1561); no figure is a share (SH 2). The own copy says "you" where the shared one says
  // "the holder".
  function kindLines(doc, c, v) {
    if (!kinded(c.derivation)) return [];
    var line = function (name, key, values, who) {
      return el(doc, "p", { class: "cv-muted", "data-sh-kind-line": name }, [words(who === false ? key : key + "." + v, values)]);
    };
    var r = c.returns, cc = c.condition_claims, d = c.deliveries, k = c.kind_not_stated;
    var more = [];
    if (finalitied(c.derivation)) {
      var ruled = function (finality) {
        return SIDES.reduce(function (n, side) {
          return ["for", "against", "split", "no_finding"].reduce(function (m, o) { return m + c.disputes[side].by_outcome[o + "_" + finality]; }, n);
        }, 0);
      };
      var final = ruled("final"), provisional = ruled("provisional");
      more.push(line("rulings", "deals.rulings", { final: final, provisional: provisional, ruled: final + provisional }, false),
        line("claim-final", "deals.claim_final", {}));
    }
    if (sellerTallied(c.derivation)) {
      var u = c.unanswered, f = c.agreed_forums;
      more.push(line("unanswered", "deals.unanswered", { count: u.count, waiting: u.waiting, of: u.of }),
        line("agreed-forums", "deals.agreed_forums", { of: f.of, auto: f.auto, network: f.network, rail: f.rail, external: f.external, none: f.none }));
    }
    // With no counted deal, only a line that still counts something is drawn: a return counts by its own time (SH 15.3).
    var counts = function (name) {
      if (name.indexOf("returns") === 0) return r.of > 0;
      if (name === "condition-claims") return c.disputes.raised.of > 0 || cc.of > 0;
      if (name === "rulings") return SIDES.some(function (side) { return c.disputes[side].of; });
      if (name === "deliveries") return d.of > 0;
      if (name === "kind-not-stated") return k.of > 0;
      if (name === "unanswered") return c.unanswered.of > 0;
      if (name === "agreed-forums") return c.agreed_forums.of > 0;
      return false;
    };
    // Where the disputes section says none are recorded (drawDisputes), no line beside it counts them.
    var recorded = SIDES.some(function (side) { return c.disputes[side].of; });
    var dispute = ["condition-claims", "rulings", "claim-final", "unanswered"];
    return [
      line("returns", "deals.returns", { of: r.of, both: r.both, buyer_only: r.buyer_only, seller_only: r.seller_only }),
      line("returns-used-both", "deals.returns.used_both", { used_both: r.used_both, of: r.of }, false),
      line("returns-condition-differs", "deals.returns.condition_differs", { condition_differs: r.condition_differs, of: r.of }, false),
      line("condition-claims", "deals.condition_claims", { raised: c.disputes.raised.of, claims: cc.of, lost: cc.lost }),
      line("deliveries", "deals.deliveries", { of: d.of, confirmed_by_buyer: d.confirmed_by_buyer, seller_only: d.seller_only, other: d.other }),
      line("kind-not-stated", "deals.kind_not_stated", { count: k.count, of: k.of }, false),
    ].concat(more).filter(function (node) {
      var name = node.getAttribute("data-sh-kind-line");
      return (recorded || !has(dispute, name)) && (!noCounted(c) || counts(name));
    });
  }

  function drawCounts(doc, c, v) {
    return section(doc, words("heading.counts"), [
      el(doc, "p", {}, [words(countsAll(c.derivation) ? "counts.what.v5" : "counts.what." + v)]),
      noDeals(c) ? null : countsAll(c.derivation)
        ? el(doc, "p", { "data-sh-counted": "true" }, [words("counts.counted.v5", { of: c.in_window.of })])
        : el(doc, "p", { "data-sh-not-counted": "true" }, [words(c.derivation === DERIVATION_3 ? "counts.not_counted.v3" : "counts.not_counted." + v, { n: c.in_window.not_counted, of: c.in_window.of })]),
      c.derivation === DERIVATION_3 && !noDeals(c) ? el(doc, "p", { "data-sh-not-counted-reasons": "true" }, [words("counts.not_counted.reasons", { of: c.not_counted.of, shop: c.not_counted.shop_preauth, left_out: c.not_counted.no_witness_time })]) : null,
      c.class_missing.count ? el(doc, "p", { "data-sh-class-missing": "true" }, [counted("counts.class_missing", c.class_missing.of, { n: c.class_missing.count, of: c.class_missing.of })]) : null,
      el(doc, "p", {}, [words("counts.not_on." + v)]),
    ], { "data-sh-section": "counts" });
  }

  function list(doc, items) { return el(doc, "ul", { class: "cv-sh__list" }, items.map(function (t) { return el(doc, "li", {}, [t]); })); }

  // A fold-out in L0 (details never nest, so it cannot sit inside L1). Only what ran: the page's own checks, never a witness or a signature.
  function drawProves(doc, m) {
    var items = m.covered && m.properties.as_of === "PASS" ? [words("proves.sealed"), words("proves.add_up")] : [words("proves.add_up")];
    if (shelf(m.card.derivation) ? m.entriesMatch : m.properties.counts_recompute === "PASS") items.push(words(shelf(m.card.derivation) ? "proves.entries.v3" : "proves.recomputed"));
    return drilldown(doc, words("heading.proves"), [list(doc, items)], false, { "data-sh-section": "proves" });
  }

  function drawDoesnt(doc, m) {
    var v3 = shelf(m.card.derivation);
    var v4 = m.card.derivation === DERIVATION_4;
    var v5 = countsAll(m.card.derivation);
    var items = [words(m.card.holder_kind === "node" ? "doesnt.who.node" : "doesnt.who.person"), v3 ? words(m.coverageDate ? (v5 ? "doesnt.all.v5" : v4 ? "doesnt.all.v4" : "doesnt.all.v3") : (v5 ? "doesnt.all.v5.month" : v4 ? "doesnt.all.v4.month" : "doesnt.all.v3.month"), { start: m.coverageDate || coverageMonth(m.card) }) : words("doesnt.all"), words("doesnt.one")];
    if (m.properties.counts_recompute !== "PASS") items.push(words(v3 ? "doesnt.statement.v3" : "doesnt.statement"));
    var s = m.signature ? m.signature.status : "NOT_CHECKED";
    items.push(words(s === "PASS" ? "doesnt.signature_key" : s === "NOT_PRESENT" ? "doesnt.signature_none" : "doesnt.signature"), words(m.witness && m.witness.shown ? "doesnt.witness_counts" : "doesnt.witness"));
    if (m.registration && m.registration.shown) items.push(words("doesnt.registration"));
    items.push(words("doesnt.next"));
    return section(doc, words("heading.doesnt"), [list(doc, items)], { "data-sh-section": "doesnt" });
  }

  function drawSay(doc, c) {
    var line = function (key) { return el(doc, "p", { class: "cv-sh__say-line" }, [words(key)]); };
    var note = function (key) { return el(doc, "p", { class: "cv-muted" }, [words(key)]); };
    return el(doc, "div", { class: "cv-sh__say", "data-sh": "say" }, [
      el(doc, "p", { class: "cv-muted" }, [words("heading.say")]),
      line("say.what_happened"), note("say.what_happened.note"),
      line("say.report"), note("say.report.note"),
      // The third grade: drawn only from the card's own stamped_by_both count.
      c.happened.stamped_by_both > 0 ? el(doc, "div", { "data-sh-say": "stamped" }, [
        line("say.receipt"), el(doc, "p", { class: "cv-muted" }, [counted("say.receipt.note", c.happened.of, { n: c.happened.stamped_by_both, of: c.happened.of })]),
      ]) : null,
      line("say.more_less"), line("say.attach"), line("say.who_asked"), line("say.settings"),
    ]);
  }

  // L2: every property, anchor_inclusion with them, and what was held beside the card.
  // The reader's own witness list, shown whenever Receipts came with the card,
  // and the way to change it. The list is the reader's: no member of the bundle
  // reaches it.
  function drawWitnessList(doc, m, again) {
    var EG = root.EvidenceGraph;
    var current = EG && typeof EG.readerWitnessPolicy === "function" ? EG.readerWitnessPolicy() : { witnesses: [] };
    var names = current.witnesses.map(function (w) { return w.name; });
    var editable = EG && typeof EG.setReaderWitnessPolicy === "function";
    var status = el(doc, "p", { class: "cv-muted", role: "status", "data-sh-witness-list": "status" }, []);
    var box = el(doc, "textarea", { rows: "6", class: "cv-mono", "data-sh-witness-list": "input", id: "cv-sh-witness-list", spellcheck: "false" }, []);
    box.value = JSON.stringify(current, null, 2);
    var save = el(doc, "button", { type: "button", "data-sh-witness-list": "save" }, [words("witness.list.save")]);
    var reset = el(doc, "button", { type: "button", "data-sh-witness-list": "reset" }, [words("witness.list.reset")]);
    save.addEventListener("click", function () {
      var value;
      try { value = JSON.parse(box.value); } catch (err) { value = undefined; }
      if (value !== undefined && EG.setReaderWitnessPolicy(value)) again();
      else status.textContent = words("witness.list.bad");
    });
    reset.addEventListener("click", function () { EG.setReaderWitnessPolicy(null); again(); });
    return el(doc, "div", { "data-sh-witness-list": "true" }, [
      el(doc, "p", {}, [words("witness.list.heading") + ": " + (names.length ? words("witness.list.some", { names: names.join(", ") }) : words("witness.list.none"))]),
      // Not a toggle of its own: the checks section is already one, and the kit does not nest them.
      editable ? el(doc, "div", {}, [
        el(doc, "p", { class: "cv-muted" }, [words("witness.list.help")]),
        el(doc, "label", { for: "cv-sh-witness-list" }, [words("witness.list.label")]),
        box, save, reset, status,
      ]) : null,
    ]);
  }

  function drawChecks(doc, m, again) {
    // anchor_inclusion stays NOT_CHECKED for a derivation (SH 3). The witness result is its own row, anchor_witnessed
    // (IP1 6.2.2): drawn for a PASS under the reader's list, a Receipt that came and was not checked, and a Receipt
    // that was checked and failed (a failure is never shown as "not checked"); the line itself draws only for a PASS.
    var w = m.witness;
    var rowNames = PROPERTIES.concat(["anchor_inclusion"]);
    if (w && (w.shown || w.status === "NOT_CHECKED" || w.status === "FAIL")) rowNames.push("anchor_witnessed");
    // The registration row (SH 13.3): card_registered is reported beside the properties, never as one; a card with no statement has none.
    var reg = m.registration;
    if (reg && reg.status !== "NOT_PRESENT") rowNames.push("card_registered");
    // The signature row: PASS, FAIL or not checked here; a card that claims no signature has no row.
    var sig = m.signature;
    if (sig && sig.status !== "NOT_PRESENT") rowNames.push("signature");
    var rows = rowNames.map(function (p) {
      var s = p === "anchor_inclusion" ? "NOT_CHECKED" : p === "anchor_witnessed" ? (w.shown ? "PASS" : w.status === "FAIL" ? "FAIL" : "NOT_CHECKED")
        : p === "signature" ? sig.status : p === "card_registered" ? (reg.shown ? "PASS" : reg.status === "FAIL" ? "FAIL" : "NOT_CHECKED") : m.properties[p];
      var skip = (m.skipped || []).indexOf(p) >= 0;
      return el(doc, "tr", { "data-property": p, "data-property-status": s, "data-skipped": skip ? "true" : "false" }, [
        el(doc, "td", { "data-label": words("checks.column.check") }, [words("property." + p)]),
        el(doc, "td", { "data-label": words("checks.column.status") }, [words(skip ? "status.skipped" : "status." + s.toLowerCase())]),
      ]);
    });
    var held = m.held || { policy: false, as_of: false, deals: false };
    var missing = ["policy", "as_of", "deals"].filter(function (k) { return !held[k]; }).map(function (k) { return words("checks.not_held." + k); });
    return drilldown(doc, words("heading.checks"), [
      el(doc, "p", {}, [words("checks.lead")]),
      el(doc, "div", { class: "cv-table-wrap", "data-cv": "data-table" }, [el(doc, "table", { class: "cv-table" }, [
        el(doc, "thead", {}, [el(doc, "tr", {}, [el(doc, "th", { scope: "col" }, [words("checks.column.check")]), el(doc, "th", { scope: "col" }, [words("checks.column.status")])])]),
        el(doc, "tbody", {}, rows),
      ])]),
      held.policy || held.as_of ? el(doc, "p", { class: "cv-muted" }, [words("checks.held_beside")]) : null,
      (m.witnessIn && m.witnessIn.receipts) || m.registerIn ? drawWitnessList(doc, m, again) : null,
      missing.length ? el(doc, "p", { class: "cv-muted", "data-sh-not-held": "true" }, [words("checks.not_held", { what: missing.join(", ") })]) : null,
      el(doc, "p", { class: "cv-muted" }, [words("wording.provenance", { id: PACK.id, sha: PACK.sha256 || "-" })]),
    ], false, { "data-sh-level": "L2" });
  }

  function drawRefusal(doc, m) {
    var title = { unknown_version: "unknown_version.title", refused: "refused.title", unreadable: "unreadable.title", unverified: "unverified.title", signature_failed: "signature.failed.title" }[m.state];
    var lead = { unknown_version: "unknown_version.lead", refused: "refused.lead", unreadable: "unreadable.lead", unverified: "unverified.lead", signature_failed: "signature.failed.lead" }[m.state];
    return el(doc, "div", { class: "cv-sh", "data-sh": m.state }, [
      m.own ? banner(doc) : null,
      el(doc, "h2", {}, [words(title)]),
      el(doc, "p", { class: "cv-notice cv-refusal" }, [words(lead)]),
      m.fails && m.fails.length ? el(doc, "p", {}, [words("refused.failed")]) : null,
      m.fails && m.fails.length ? list(doc, m.fails.map(function (p) { return words("refused.item", { check: words("property." + p) }); })) : null,
      // A refused card is never drawn as registered: only that a statement came, and whether it failed its check.
      m.state === "refused" && m.registration && m.registration.status !== "NOT_PRESENT"
        ? drawRegistration(doc, { registration: { status: m.registration.status === "FAIL" ? "FAIL" : "NOT_CHECKED", shown: false } }) : null,
    ]);
  }

  // Each stylesheet once per document: their bytes are what style_sha256 pins.
  function ensureStyles(doc) {
    [["cv-kit-css", KIT_CSS], ["cv-sh-css", CARD_CSS]].forEach(function (s) {
      if (!s[1] || doc.getElementById(s[0])) return;
      var style = doc.createElement("style");
      style.id = s[0];
      style.textContent = s[1];
      (doc.head || doc.documentElement).appendChild(style);
    });
  }

  // ---- the module (presentation contract: canRender, buildModel, render) ------

  // Any block: a bad one is drawn as what is wrong with it, never passed over.
  function canRender(context) {
    return block(isObj(context) ? context.bundle : undefined) !== undefined;
  }

  // Draws into host.L0, host.L1 and host.L2: the card, or only why there is none.
  function render(model, host) { draw(model, host, { gen: 0 }); }

  // `state` is this host's: it counts the reader's list changes on it, so only the
  // newest one's check is drawn, and another host's change never supersedes it.
  function draw(model, host, state) {
    var doc = host.L0.ownerDocument;
    // The reader changed their witness list: check the Receipts again, redraw.
    var again = function () {
      state.gen += 1;
      var mine = state.gen;
      withWitness(model.pre || model).then(function (next) { return withRegistration(next, model.context); }).then(function (next) {
        // The context goes on to the next redraw: the list can change again.
        Object.defineProperty(next, "context", { value: model.context, enumerable: false });
        if (mine !== state.gen) return; // a later change of the list is newer than this check
        [host.L0, host.L1, host.L2].forEach(function (region) {
          Array.prototype.slice.call(region.children).forEach(function (child) {
            if (child.getAttribute("data-sh-module") === "capsuleviewer.standard-history/v0") region.removeChild(child);
          });
        });
        draw(next, host, state);
      });
    };
    var depth = DEPTHS.indexOf(host.depth) >= 0 ? host.depth : "L0";
    ensureStyles(doc);
    var parts = model.state === "card" ? drawCard(doc, model) : [drawRefusal(doc, model), null];
    parts.push(model.state === "card" || model.state === "refused" || model.state === "signature_failed" ? drawChecks(doc, model, again) : null);
    if (parts[1] && depth !== "L0") parts[1].open = true;
    if (parts[2] && depth === "L2") parts[2].open = true;
    [host.L0, host.L1, host.L2].forEach(function (region, i) {
      if (!parts[i]) return;
      var wrap = doc.createElement("div");
      wrap.className = "cv-kit";
      wrap.setAttribute("data-sh-module", "capsuleviewer.standard-history/v0");
      wrap.appendChild(parts[i]);
      wrap.normalize();
      region.appendChild(wrap);
    });
    host.L0.setAttribute("data-sh-state", model.state);
    host.L0.setAttribute("data-sh-copy", model.own ? "own" : "shared");
  }

  var module = { manifest: MANIFEST, title: words("module.title"), canRender: canRender, buildModel: buildModel, render: render };

  root.CapsuleViewerStandardHistory = {
    EXTENSION: EXTENSION,
    PROPERTIES: PROPERTIES,
    MANIFEST: MANIFEST,
    WORDS: WORDS,
    PACK: PACK,
    module: module,
    buildModelSync: buildModelSync,
    withWitness: withWitness,
    withRegistration: withRegistration,
    withSignature: withSignature,
    checkCard: checkCard,
    isStandard: isStandard,
    counts: counts,
    bandLabel: bandLabel,
    InputError: InputError,
  };
  if (typeof root.EvidenceGraph !== "undefined" && root.EvidenceGraph && typeof root.EvidenceGraph.registerPresentation === "function") {
    root.EvidenceGraph.registerPresentation(module);
  }
})(typeof globalThis !== "undefined" ? globalThis : this);
