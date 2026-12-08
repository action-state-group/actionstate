"use strict";
var HistoryView = (() => {
  var __defProp = Object.defineProperty;
  var __getOwnPropDesc = Object.getOwnPropertyDescriptor;
  var __getOwnPropNames = Object.getOwnPropertyNames;
  var __hasOwnProp = Object.prototype.hasOwnProperty;
  var __export = (target, all) => {
    for (var name in all)
      __defProp(target, name, { get: all[name], enumerable: true });
  };
  var __copyProps = (to, from, except, desc) => {
    if (from && typeof from === "object" || typeof from === "function") {
      for (let key of __getOwnPropNames(from))
        if (!__hasOwnProp.call(to, key) && key !== except)
          __defProp(to, key, { get: () => from[key], enumerable: !(desc = __getOwnPropDesc(from, key)) || desc.enumerable });
    }
    return to;
  };
  var __toCommonJS = (mod) => __copyProps(__defProp({}, "__esModule", { value: true }), mod);

  // src/history-view.ts
  var history_view_exports = {};
  __export(history_view_exports, {
    HISTORY_CHECK_IDS: () => HISTORY_CHECK_IDS,
    HISTORY_VIEW: () => HISTORY_VIEW,
    HISTORY_VIEW_WORDING: () => HISTORY_VIEW_WORDING,
    HistoryViewRefused: () => HistoryViewRefused,
    amountText: () => amountText,
    buildHistoryView: () => buildHistoryView,
    historyElementToDom: () => historyElementToDom,
    historyModuleCardParts: () => historyModuleCardParts,
    historyViewDocument: () => historyViewDocument,
    historyViewHtml: () => historyViewHtml,
    historyViewStyles: () => historyViewStyles,
    renderHistoryView: () => renderHistoryView,
    rowAmountText: () => rowAmountText,
    sealSvg: () => sealSvg,
    serializeHistoryElement: () => serializeHistoryElement,
    sha256Hex: () => sha256Hex,
    tierFloorText: () => tierFloorText
  });

  // src/wording/history-view.en.json
  var history_view_en_default = {
    wording_pack_version: "0",
    id: "capsuleviewer.history-view.wording/v0",
    locale: "en",
    provenance: {
      _comment: "Entries copied from actionstate-muse's packs name their source key; the snapshot test (test/history-view.test.ts) holds them to test/fixtures/history-view/muse-source.json. Once actionstate-muse deletes its history.page.* words, this pack is the source.",
      muse_commit: "79cc01cfbae59536e690fd6c8e68192b6cf7a12a",
      sources: {
        "header.title.owner": "plugin.json history.page.title",
        "badge.private": "plugin.json history.page.private",
        "hero.none.deals": "plugin.json history.page.none",
        "hero.deals.one": "plugin.json history.page.count.one",
        "hero.deals.other": "plugin.json history.page.count.other",
        "row.opened": "plugin.json history.page.row.opened",
        "row.last": "plugin.json history.page.row.last",
        "slot.timestamped.none": "plugin.json history.page.stamp.timestamped.not",
        "slot.part": "plugin.json history.page.stamp.timestamped.part",
        "slot.unchecked": "plugin.json history.page.stamp.timestamped.unchecked",
        "slot.failed": "plugin.json history.page.stamp.timestamped.failed",
        "seal.deals": "receipt.json seal.text.unpostmarked",
        "seal.directory": "plugin.json history.page.checked.directory"
      }
    },
    entries: {
      "header.title.node": "History \xB7 node {node}",
      "header.title.owner": "Your History",
      "header.title.shared": "History \xB7 shared by {name}",
      "header.title.person": "History \xB7 {name}",
      "badge.private": "PRIVATE \xB7 for you only. Never send this page.",
      "badge.shared": "SHARED COPY \xB7 for {who}",
      "badge.anyone": "What this node gives anyone who asks",
      "scope.period": "{from} to {to}",
      "hero.failed": "This history didn't verify, so this page shows none of it.",
      "hero.refused": "The node declined to answer.",
      "hero.refused.reason": "Its reason, in its own words: \u201C{reason}\u201D",
      "hero.unreadable": "This page could not read the answer, so it shows none of it.",
      "hero.deals.one": "{n} deal, newest first",
      "hero.deals.other": "{n} deals, newest first",
      "hero.deals.picked.one": "1 deal {name} picked \xB7 this side's record, not confirmed outcomes",
      "hero.deals.picked.other": "{n} deals {name} picked \xB7 this side's record, not confirmed outcomes",
      "hero.none.deals": "There are no deals in this store yet.",
      "rows.heading.deals": "Deals",
      "row.opened": "Opened {at}",
      "row.last": "Last step {at}",
      "proof.checkpoint": "checkpoint {id}\u2026",
      "proof.node": "node key {id}\u2026",
      "proof.record": "record {id}\u2026",
      "slot.timestamped.at": "{at}",
      "witness.short": "the witness",
      "witness.own": "your directory's witness",
      "witness.domain": " ({domain})",
      "witness.quoted": "\u201C{name}\u201D",
      "slot.timestamped.by": "{at} \xB7 by {by}",
      "slot.part": "through step {k} of {n}",
      "slot.timestamped.none": "Not time-stamped yet",
      "slot.second.by": "{by} signed this record too \xB7 {at}, by their clock",
      "slot.second.none": "None yet",
      "slot.unchecked": "Not checked here",
      "slot.failed": "Didn't verify",
      "periods.heading": "Service History: exchanges served in each closed week",
      "periods.row": "{from} to {to}",
      "periods.cell": "{what}: {value}",
      "periods.cell.withheld": "{what}: fewer than 5",
      "callout.deals": "Each deal's outcome here is what this side recorded, not a confirmed outcome.",
      "callout.deals.named": "Each deal's outcome here is what {name} recorded, not a confirmed outcome.",
      "callout.deals.picked": "{name} picked these; it isn't every deal. Each outcome is what {name}'s side recorded, not a confirmed outcome.",
      "shares.heading": "What this node shares",
      "shares.summary": "With anyone who asks: a summary of its checkpoints, meaning how much it has recorded and when, and nothing about any exchange.",
      "shares.standard.on": "With anyone: the Service History, how many exchanges it served in each closed week.",
      "shares.standard.off": "The Service History (how many exchanges it served in each closed week): only the other side of an exchange gets it (off for anyone else on this node).",
      "shares.segments.counterparties": "Only with the other side of an exchange, when they ask: that exchange's record.",
      "shares.segments.peers": "With any node that signs its request: an exchange's record.",
      "shares.segments.off": "The other side of an exchange can't ask for its record (off on this node).",
      "shares.segments.off.sealed": "They still get the sealed record when it completes.",
      "shares.corroboration.on": "With any node that asks by an exchange's id: whether this node holds its half (ids and digests only).",
      "shares.completion.on": "Sent on its own: the sealed record when an exchange completes.",
      "shares.completion.off": "The sealed record isn't sent when an exchange completes (off on this node).",
      "shares.adjudications.on": "If this node judges an exchange, its verdict goes to the node judged.",
      "shares.adjudications.off": "Verdicts this node reaches aren't sent to the nodes judged (off on this node).",
      "shares.dealhalf.counterparty": "Only with the other side of an exchange: that exchange's half of the record.",
      "shares.stranger": "With anyone who asks, even a stranger: {items}.",
      "shares.stranger.none": "Nothing else goes to a stranger.",
      "shares.stranger.token.history_card/1": "the History Card",
      "shares.twins.on": "When two copies of a model answer the same request differently, this node sends the question and both answers to a referee: a third machine that answers it again and says which answer it agrees with, or that it cannot tell.",
      "shares.unstated": "This node's settings don't say: {items}.",
      "shares.unstated.one": "This node's settings don't say {item}.",
      "shares.unstated.standard": "whether its Service History (exchanges served each week) goes to anyone",
      "shares.unstated.segments": "whether the other side of an exchange can ask for that exchange's record",
      "shares.unstated.corroboration": "whether it tells a node that asks by exchange id if it holds that exchange's half",
      "shares.unstated.completion": "whether it sends the sealed record when an exchange completes",
      "shares.unstated.adjudications": "whether its verdicts go to the nodes judged",
      "shares.unstated.twins": "whether it asks a referee (a third machine) to check differing answers",
      "shares.unstated.witnesses": "which witnesses get its checkpoints",
      "shares.unstated.never": "whether a record goes to someone who doesn't prove who they are",
      "shares.witnesses": "Signed checkpoints go to the witnesses named here: {witnesses}",
      "shares.witnesses.none": "No witnesses named in this node's settings now. A row's time-stamp may come from an earlier setting.",
      "shares.never": "Never: a record to anyone who doesn't prove who they are.",
      "shares.as_of": "Set by this node as of {at}.",
      "seal.title": "Locked as it happened.",
      "seal.deals": "Each step was saved as it happened. Any change to a saved step shows.",
      "seal.directory": "Signers are looked up at {directory} on every read, so that site can see each time you look.",
      "checked.where.page": "These checks ran in this browser when the page opened ({by}).",
      "checked.where.builder": "These checks cover the records as of {at} ({by}).",
      "check.line": "{status}: {name}",
      "check.readable": "The answer can be read",
      "check.refusal": "The refusal is signed by the key that answered",
      "check.artifact_digest": "The answer's file is the bytes its digest names",
      "check.card_digest": "The history card (history_card/1) matches its digest",
      "check.checkpoint_signatures": "Every checkpoint is signed by the key that answered",
      "check.checkpoint_chain": "Each checkpoint names the one before",
      "check.consistency": "The log only grew between checkpoints: nothing removed or changed",
      "check.anchor": "The last checkpoint is the one the answer names",
      "check.period_counts": "The Service History's counts (service_history/1) match its checkpoints",
      "check.envelope_signature": "The answer itself is signed by the key that answered",
      "check.key_is_node": "The signing key is the node's published key",
      "check.reply_bound": "The answer is bound to the request it answers",
      "check.witness": "A witness time-stamped these records",
      "check.second_signature": "Another key also signed this record",
      "check.deal_report": "Each deal was read with its own report, which writes nothing",
      refused: "This page can't show this history: {reasons}",
      "card.title": "History",
      "card.title.named": "History \xB7 {name}",
      "card.title.listed": "History \xB7 {name} (name from its listing, not checked)",
      "card.tag.private": "Your private copy",
      "card.tag.shared": "Copy made for you",
      "card.module.title": "History card",
      "card.module.signer": "Signed by key {key}",
      "card.module.signer.named": "Names key {key} as its signer",
      "card.module.signer.listed": "Signed by key {key}, the key {name}'s listing named when this card was received",
      "card.tag.anyone": "Copy made for anyone who asks",
      "card.asof.owner": "Your copy as of",
      "card.asof.shared": "This copy as of",
      "card.asof.newer": "A newer copy may show more.",
      "card.trust.as_offered.sample": "Outcomes not shown here",
      "card.trust.heading": "How you can trust this history",
      "card.tile.counted": "Deals counted",
      "card.tile.counted.one": "Deal counted",
      "card.tile.held": "Met",
      "card.tile.did_not_hold": "Not met",
      "card.tile.undecided": "Not final yet",
      "card.tile.sample.one": "sample deal, not counted above",
      "card.tile.sample.other": "sample deals, not counted above",
      "card.tile.sample.unsplit.one": "sample deal",
      "card.tile.sample.unsplit.other": "sample deals",
      "card.counts.sample_unsplit": "Outcome counts not shown: this history includes sample deals.",
      "card.proof.badge.signed": "Both sides signed the agreement, not its outcome",
      "card.proof.badge.countersigned": "Countersigned: another key also signed these records. Its row says whether it is independent of the sides.",
      "card.badge.signed": "Both sides signed",
      "card.badge.witnessed": "Witnessed",
      "card.badge.countersigned": "Countersigned",
      "card.badge.state.reported": "\u25D0 reported, not checked here",
      "card.badge.state.fail": "\u2717 failed",
      "card.badge.state.not_checked": "\u25CB not checked here",
      "card.stamp.state.reported": "\u25D0 Reported",
      "card.stamp.state.fail": "\u2717 Failed",
      "card.stamp.state.not_checked": "\u25CB Not checked",
      "card.legend.reported": "\u25D0 reported",
      "card.legend.fail": "\u2717 failed",
      "card.legend.not_checked": "\u25CB not checked here",
      "card.checkrow.state.reported": "reported, not checked here",
      "card.checkrow.state.fail": "failed",
      "card.checkrow.state.not_checked": "not checked here",
      "card.download": "Download card",
      "card.counts.none": "No deals yet.",
      "card.counts.one": "1 deal",
      "card.counts.other": "{n} deals",
      "card.counts.v5.one": "1 deal in the window",
      "card.counts.v5.other": "{n} deals in the window",
      "card.counts.none.v5": "No deals in the window.",
      "card.shop_preauth.v5.own": "{n} of {of} counted deals were shop purchases paid up front. That is how your records say each deal was paid; nobody else checked it.",
      "card.shop_preauth.v5": "{n} of {of} counted deals were shop purchases paid up front. That is how the holder's records say each deal was paid; nobody else checked it.",
      "card.counts.all.one": ", and it was met.",
      "card.counts.all": ", every one was met.",
      "card.counts.all.theirs": ", every one went as agreed.",
      "card.counts.all.one.theirs": ", and it went as agreed.",
      "card.counts.didnt": ", {k} not met",
      "card.counts.didnt.theirs": ", {k} didn't go as agreed",
      "card.counts.open": ", {u} not final yet",
      "card.disputes.received": "Disputes received from other parties, across all counted deals: {n} (",
      "card.disputes.against": "{n} ruled against {name}",
      "card.disputes.against.unnamed": "{n} ruled against them",
      "card.disputes.open": "{n} still open",
      "card.disputes.for": "{n} ruled for {name}",
      "card.disputes.for.unnamed": "{n} ruled for them",
      "card.disputes.split": "{n} split",
      "card.disputes.no_finding": "{n} no finding",
      "card.disputes.withdrawn": "{n} withdrawn",
      "card.disputes.sep": ", ",
      "card.disputes.end": ").",
      "card.disputes.sample_unsplit": "Dispute counts not shown: this history includes sample deals.",
      "card.failed": `This card didn't verify, so its counts are not shown. See "Is this record intact?".`,
      "card.reported.owner": "As your own records show.",
      "card.reported": "As {name} reported.",
      "card.waiting.one": "1 more deal not counted yet: waiting for a time-stamp.",
      "card.waiting.other": "{n} more deals not counted yet: waiting for a time-stamp.",
      "card.as_of.before": "Counted as of ",
      "card.as_of.after": ".",
      "card.rows.heading": "Your deals, newest first",
      "card.row.bought": "Bought",
      "card.row.sold": "Sold",
      "card.term.yours": "your side's term",
      "card.term.theirs": "their side's term",
      "card.term.yours.label": "Your side's term",
      "card.term.theirs.label": "Their side's term",
      "card.row.ruled": "Ruled: {term} not met",
      "card.row.remedy.made": ", remedy made",
      "card.row.remedy.due": ", remedy due",
      "card.row.remedy.not_honoured": ", remedy not made in time",
      "card.row.in_dispute": "In dispute before the adjudicator",
      "card.row.in_disagreement": "The two sides' statements differ",
      "card.row.went": "Met: both sides say every term was met",
      "card.row.not_due": "Nothing is due yet",
      "card.row.not_reached": "No term has come due",
      "card.row.open.waiting": "Waiting for the other side",
      "card.row.open.contest": "Still open to dispute",
      "card.row.open.no_statement": "Waiting for a statement",
      "card.row.open.not_due": "Some terms are not due yet",
      "card.row.open.not_reached": "Some terms never came due",
      "card.row.outcome.held": "Met",
      "card.row.outcome.did_not_hold": "Not met",
      "card.row.outcome.undecided": "Not final, and this card does not say why",
      "card.row.amount.band": "{amount} or more (value band)",
      "row.amount.floor": "{amount} or more",
      "row.amount.none": "No amount recorded",
      "card.row.agreed": "Agreed",
      "card.row.not_counted": "Not counted.",
      "card.row.not_counted.v5": "Not counted: outside the window.",
      "card.row.both_halves": "Their signed agreement is in your records.",
      "card.row.receipt": "Open this deal's receipt",
      "card.status.not_reached": "never came due",
      "card.status.not_due": "not due yet",
      "card.status.no_statement": "no statement",
      "card.status.waiting": "waiting for the other side",
      "card.status.waiting.met": "one side says met; the other side hasn't answered yet",
      "card.status.waiting.not_met": "one side says not met; the other side hasn't answered yet",
      "card.status.uncontested": "met, not contested",
      "card.status.agreed_so_far": "both say the same so far",
      "card.status.agreed": "both say the same",
      "card.status.in_disagreement": "statements differ",
      "card.status.in_dispute": "in dispute",
      "card.status.ruled": "ruled",
      "card.status.ruled.met": ", met",
      "card.status.ruled.not_met": ", not met",
      "card.seal.done": "Recorded as settled, and both sides say the same",
      "card.seal.not_as_agreed": "Didn't go as agreed",
      "card.stamp.reported": "Reported, not checked here",
      "card.stamp.both_sides": "Both sides signed",
      "card.stamp.both_sides.filled": "Their signed agreement is in your records: the agreement, not its outcome.",
      "card.stamp.both_sides.not_checked": "Not checked here",
      "card.stamp.both_sides.open": "No signed agreement from the other side in your records",
      "card.stamp.shared": "SHARED",
      "card.stamp.time_stamped": "Witnessed",
      "card.stamp.time_stamped.open": "Not time-stamped yet",
      "card.stamp.time_stamped.not_checked": "Not checked here",
      "card.stamp.time_stamped.failed": "Didn't verify",
      "card.stamp.countersigned": "Countersigned",
      "card.stamp.countersigned.by": "{signer} signed this record too",
      "card.stamp.countersigned.clock": ", by their clock",
      "card.stamp.countersigned.open": "Not countersigned",
      "card.stamp.countersigned.not_checked": "Not checked here",
      "card.stamp.countersigned.failed": "Didn't verify",
      "card.signed.heading": "Who signed this card",
      "card.signed.by": "Signed by key {key}, the key you know as {name}",
      "card.signed.note": "The signature shows who wrote this card and that it is unchanged since. It does not show that the deals happened.",
      "card.proof.heading": "Is this record intact?",
      "card.proof.lede.passed": "Yes. The verifier passed every test when this page was made. The page shows its answer; it did not re-check by itself.",
      "card.proof.lede.partial": "The verifier passed every test it ran when this page was made; a test marked \u25CB was not checked here. The page shows its answer; it did not re-check by itself.",
      "card.proof.lede.failed": "No. The verifier reported a test that failed.",
      "card.proof.status.pass": "passed",
      "card.proof.status.reported": "reported by the verifier, not checked here",
      "card.proof.status.reported_copy": "carried in this copy, not checked here",
      "card.proof.status.fail": "failed",
      "card.proof.status.withheld": "not checked here",
      "card.proof.status.absent": "not checked here",
      "card.proof.producer_signatures": "Each step is signed by the key that made it",
      "card.proof.interval_coverage": "No step missing from first to last",
      "card.proof.graph_closure": "Each step links to the one before",
      "card.proof.per_record_membership": "Every step is in this card's log",
      "card.proof.checkpoint": "The log's summary adds up",
      "card.proof.witness.filled": "Witness time stamp: {witness} at",
      "card.proof.witness.open": "Witness time stamp",
      "card.proof.reason.signed": "not checked here: this copy carries no signature from the other side",
      "card.proof.reason.countersigned": "not checked here: this copy carries no countersignature",
      "card.proof.reason.witnessed": "not checked here: this copy carries no witness time-stamp",
      "card.proof.reason.signed_some.one": "not checked here: {n} of {total} deals in this copy carries no signature from the other side",
      "card.proof.reason.signed_some.other": "not checked here: {n} of {total} deals in this copy carry no signature from the other side",
      "card.proof.reason.countersigned_unchecked": "not checked here: this copy carries a countersignature that was not checked",
      "card.proof.reason.withheld": "not checked here: the verifier did not run this test on this copy",
      "card.proof.witness.failed": "Witness time stamp: didn't verify",
      "card.check.title": "Check it yourself",
      "card.check.download": "On the downloaded card:",
      "card.check.expect": "Expect: {verdict}, fingerprint {fingerprint}.",
      "card.not_proven.true.owner": "That what the agents said was true. This page shows only that your records haven't changed since they were sealed.",
      "card.not_proven.true": "That the deals went as {name} counted them. This page shows only that {name} signed these counts and they haven't changed since.",
      "card.not_proven.who.owner": "Who made the records. The signing key is on your agent's machine.",
      "card.not_proven.who": "Nor who made the records: anyone holding the signing key could sign.",
      "card.not_proven.outside": "Nothing outside these deals is covered.",
      "card.technical.card": "Card",
      "card.technical.key": "Signing key",
      "card.technical.digest": "Proof fingerprint",
      "card.technical.deals": "Deal ids",
      "card.footer.utc": "Times are in UTC.",
      "card.footer.local": "Times are in your time zone.",
      "card.footer.private": "This page is your private copy, and so is the card it downloads: never send either. To show your History to someone, send them your counts-only card, made with capsulectl deal standard-history card --shared.",
      "card.footer.shared.unnamed": "Only this card's counts are here. Its holder keeps the deals.",
      "card.footer.shared": "This page shows the card {name} sent. Only its counts are here; {name} keeps its deals.",
      "card.footer.built.before": "Page made ",
      "card.footer.built.after": ".",
      "card.row.not_met": "Not met: {term}",
      "card.row.went.final": "Met: every term ended as met",
      "card.status.uncontested.not_met": "not met, not contested",
      "card.status.agreed.not_met": "both say it was not met",
      "card.status.agreed_so_far.not_met": "both say it was not met, so far",
      "card.stamp.time_stamped.partial": "Time-stamped through step {k} of {n}",
      "card.stamp.countersigned.partial": "Countersigned through step {k} of {n}",
      "card.signed.failed": "capsulectl verify reported that this card's signature didn't verify.",
      "card.signed.unchecked": "capsulectl verify reported no signature check for this card.",
      "card.signed.claimed": "This card names its signer as key {key}, the key you know as {name}",
      "card.download.private": "Download your private card",
      "card.signed.by.owner": "Signed by your key {key}",
      "card.signed.claimed.owner": "This card names its signer as your key {key}",
      "card.term.yours.label.n": "Your side's term {n}",
      "card.term.theirs.label.n": "Their side's term {n}",
      "card.module.unverified": "The file the card came in did not pass this page's checks, so none of its counts is shown.",
      "card.module.unreadable": "Part of the file the card came in can't be read, so none of its counts is shown.",
      "card.module.refused": "This card fails a check a standard card must pass, so none of its counts is shown.",
      "card.module.signature_failed": "The card names the key it is signed with, but its signature does not check under that key, so none of its counts is shown.",
      "card.module.checks.heading": "Which checks ran",
      "card.module.checks.lead": "Each check of the card, and whether this page ran it. A check that needs what the page doesn't hold says so.",
      "card.module.status.PASS": "passed",
      "card.module.status.FAIL": "failed",
      "card.module.status.NOT_CHECKED": "not checked here",
      "card.module.skipped": " (not run: an earlier check failed)",
      "card.module.not_held": "Not in the file the card came in: {what}.",
      "card.module.not_held.policy": "the policy",
      "card.module.not_held.as_of": "the snapshot's time",
      "card.module.not_held.deals": "the deal entries",
      "card.module.witness.line": "Snapshot recorded by {witness}, a witness you accept",
      "card.module.witness.came": "A witness receipt came with the card. This page has not checked it against a witness you accept.",
      "card.module.registration.line": "Registered with {service} by the key this card is signed with",
      "card.module.registration.note": "This shows the card existed by then. It does not show that the service checked the counts, the deals or the anchor, or that this is the only card that key registered.",
      "card.module.registration.came": "A card statement came with the card. This page has not checked it against a service you accept.",
      "card.module.registration.failed": "A card statement came with the card and failed its check. The card's own checks above are unaffected.",
      "card.module.signed.none": "The card carries no signature.",
      "card.module.signed.unchecked": "This page could not check the card's signature, so it does not say who signed it.",
      "card.reported.unnamed": "As its holder reported.",
      "card.signed.by.unnamed": "Signed by key {key}",
      "card.signed.claimed.unnamed": "This card names its signer as key {key}",
      "card.not_proven.true.unnamed": "That the deals went as its holder counted them. This page shows only that whoever holds the signing key signed these counts and they haven't changed since.",
      "card.module.property.card_form": "The card has exactly the members a standard card has",
      "card.module.property.counts_integral": "Every count is a whole number, never a fraction or a share",
      "card.module.property.denominator": "Every count carries its total, and the totals agree",
      "card.module.property.window_from_policy": "The window is the one the holder's policy sets",
      "card.module.property.as_of": "The card is as of the snapshot it names",
      "card.module.property.counts_recompute": "The counts recount from the deal entries",
      "card.module.not_proven.true.unsigned": "That the deals went as its holder counted them. This page did not confirm who signed these counts.",
      "card.module.rows.unreadable": "The deal entries in the file the card came in can't be read, so they are not listed.",
      "card.module.not_proven.true.unsigned.none": "That the deals went as its holder counted them. Nobody signed these counts, so this page can't say who wrote them.",
      "trust.state.passed": "\u2713 passed",
      "trust.state.reported": "\u25D0 reported, not checked here",
      "trust.state.not-checked": "\u25CB not checked here",
      "trust.lead.not-checked": "\u25CB",
      "trust.state.failed": "\u2717 failed",
      "trust.badge.signed": "Both sides signed: this covers an agreement, not its outcome. This copy lists each deal's record but not the agreement both sides signed; that agreement stays with the two sides of each deal, so this page had nothing to check.",
      "trust.badge.witnessed": "Witnessed: {k} of {n} rows carry the witness's time stamp.",
      "trust.badge.countersigned": "Another key also signed {k} of {n} deals.",
      "tile.witnessed": "Witnessed",
      "tile.deals": "Deals",
      "tile.countersigned": "Countersigned",
      "tile.fraction": "{k} of {n}",
      "closing.deals": "This shows what this side recorded and that no saved step changed since. It does not show that the other side agrees.",
      "closing.deals.unchecked": "This page could not check that these steps were saved in order, so it shows what this side recorded, not that it is unchanged. It does not show that the other side agrees.",
      "trust.pill.passed": "\u2713 {n} passed",
      "trust.pill.reported": "\u25D0 {n} reported, not checked here",
      "trust.pill.not-checked": "\u25CB {n} not checked here",
      "trust.pill.failed": "\u2717 {n} failed",
      "closing.at": "Checks as of {at}.",
      "stamp.signed": "Both sides signed",
      "stamp.witnessed": "Witnessed",
      "stamp.countersigned": "Countersigned",
      "slot.signed.owner": "Their signed agreement is in your records: the agreement, not its outcome.",
      "slot.signed.none.owner": "No signed agreement from the other side in your records",
      "slot.signed.other": "Both sides signed this exchange: the agreement, not its outcome.",
      "slot.signed.none.other": "No signature from the other side on this record",
      "hero.node.deals.one": "{n} deal this run: {outcomes}{sealed}",
      "hero.node.deals.other": "{n} deals this run: {outcomes}{sealed}",
      "hero.node.sealed": " \xB7 last sealed {at}",
      "hero.none.yet": "No deals yet.",
      "hero.none.yet.chain.one": "No deals yet \xB7 {n} entry sealed",
      "hero.none.yet.chain.other": "No deals yet \xB7 {n} entries sealed",
      "hero.none.shown": "No deals shown.",
      "hero.none.shown.chain.one": "No deals shown \xB7 {n} entry sealed",
      "hero.none.shown.chain.other": "No deals shown \xB7 {n} entries sealed",
      "callout.node.summary": "What any deal said or how it went. These entries only count the records this node has sealed so far and say when; one entry is one sealed record, not a deal. This is not a judgment of the node.",
      "callout.node.rows": "Whether each deal went as recorded: each outcome here is what this node recorded, not a confirmed outcome.",
      "chain.line.one": "{n} entry in this node's log, last sealed {at}",
      "chain.line.other": "{n} entries in this node's log, last sealed {at}",
      "chain.entry.meaning": ". One entry is one record the node sealed; the count is every entry so far, not a number of deals.",
      "unchecked.note": "\u25CB Not checked here means this page did not check it, not that it failed. To check it yourself, use the Agent Action Capsule verifier on the file behind this page; what the file does not carry, such as the other side's signature, has to come from whoever holds it.",
      "chain.by": " by {by}",
      "check.both_sides_signed": "Both sides signed the agreement",
      "trust.badge.signed.rows": "Both sides signed: this covers an agreement, not its outcome. {k} of {n} rows carry it.",
      "seal.chain": "Each checkpoint is signed and extends the one before, so a change to what it covers shows.",
      "closing.node": "This shows what the node's log held and that it only grew. It does not show what any deal said or whether it went as agreed.",
      "closing.node.unchecked": "This page could not check that the node's log was recorded in order, so it shows what the node reports, not that it is unchanged. It does not show what any deal said or whether it went as agreed.",
      "chain.witness.failed": " \xB7 the witness's time stamp didn't verify",
      "deals.head.one": "{n} deal: {what}",
      "deals.head.other": "{n} deals: {what}",
      "deals.head.bare.one": "{n} deal",
      "deals.head.bare.other": "{n} deals",
      "deals.head.none": "No deals",
      "deals.count.met": "{n} met",
      "deals.count.not_met": "{n} not met",
      "deals.count.ruled_not_met": "{n} ruled against you",
      "deals.count.open": "{n} still open",
      "deals.count.not_evaluable": "{n} can't be judged from the record",
      "deals.all.met": "all met",
      "deals.all.not_met": "not met",
      "deals.all.ruled_not_met": "ruled against you",
      "deals.all.open": "still open",
      "deals.all.not_evaluable": "can't be judged from the record",
      "deals.cap.samples.one": "Plus {n} sample deal, listed below and not counted",
      "deals.cap.samples.other": "Plus {n} sample deals, listed below and not counted",
      "deals.seal.done": "Every deal went as agreed",
      "deals.seal.waiting": "Still open: not every deal is settled yet",
      "deals.seal.not_as_agreed": "Didn't go as agreed",
      "deals.why": "Each deal's outcome is what your side recorded. The other side's record can differ.",
      "deals.tile.deals": "Deals",
      "deals.tile.deals.value.one": "{n} deal",
      "deals.tile.deals.value.other": "{n} deals",
      "deals.tile.ruled": "Ruled against you",
      "deals.sample.tag": "sample \xB7 not counted",
      "deals.backed": "Backed by",
      "deals.samples.head.one": "{n} sample deal",
      "deals.samples.head.other": "{n} sample deals",
      "deals.samples.sub": "Made by the operator earlier \xB7 {what} \xB7 not counted",
      "deals.samples.sub.bare": "Made by the operator earlier \xB7 not counted",
      "deals.heading": "Your deals",
      "deals.sub": "Ruled deals first, then newest first.",
      "deals.result.met": "Met",
      "deals.result.not_met": "Not met",
      "deals.result.ruled_not_met": "Ruled not met",
      "deals.result.open": "Still open",
      "deals.result.not_evaluable": "Can't be judged from the record",
      "deals.trust.sub": "Every check in plain words, and who ran it.",
      "deals.checks.heading": "Checks",
      "deals.checks.ran": "This page ran {k} of {n} checks",
      "deals.checks.none": "No countersignature",
      "deals.legend.passed": "\u2713 checked by this page or your verifier",
      "deals.legend.reported": "\u25D0 reported by someone else",
      "deals.legend.not-checked": "\u25CB not checked",
      "deals.legend.failed": "\u2717 failed",
      "deals.trust.passed": "\u2713 {n} of this page's checks passed",
      "deals.trust.unchecked": "{n} not checked here",
      "deals.trust.failed": "{n} failed",
      "deals.count.ruled_for_holder": "{n} ruled for you",
      "deals.all.ruled_for_holder": "ruled for you",
      "deals.result.ruled_for_holder": "Ruled for you",
      "deals.tile.ruled.note": "ruled not met",
      "deals.trust.passed.zero": "{n} of this page's checks passed",
      "deals.trust.title.signed": "Other side signed each deal's agreement",
      "deals.trust.title.witnessed": "Covered by the witness's time stamp",
      "deals.trust.title.countersigned": "Another key also signed these records",
      "deals.trust.title.deal_report": "Each deal's own report",
      "deals.trust.sub.signed": "not its outcome",
      "deals.records.sub.one": "{n} record \xB7 fingerprints",
      "deals.records.sub.other": "{n} records \xB7 fingerprints",
      "deals.checked.builder": "These checks cover the records as of {at}.",
      "deals.trust.sub.none": "No countersignature",
      "deals.trust.sub.partial.signed": "Another key also signed {k} of {n} deals.",
      "deals.trust.sub.partial.rest.one": "The other deal wasn't signed by another key.",
      "deals.trust.sub.partial.rest.other": "The other {n} deals weren't signed by another key.",
      "badge.none": "none",
      "badge.partial": "\u2713 {k} of {n}",
      "deals.trust.verifier.passed": "\u2713 {k} passed",
      "deals.trust.verifier.passed.zero": "{k} passed",
      "deals.trust.unchecked.verifier": "{n} not checked",
      "deals.trust.sub.verifier": "checked by your {by} at {at}",
      "closing.deals.verifier": "The page shows its answer; it did not re-check by itself. It does not show that the other side agrees.",
      "deals.seller.you": "{name} (you)",
      "deals.seller.site": "{site} \xB7 demo site, nothing proves who runs it",
      "deals.tile.disputes": "Disputes open",
      "deals.tile.disputes.note": "{n} decided",
      "deals.side.buyer.met": "Buyer's side: met",
      "deals.side.buyer.not_met": "Buyer's side: not met",
      "deals.side.seller.met": "Seller's side: met",
      "deals.side.seller.not_met": "Seller's side: not met",
      "deals.next": "Next",
      "deals.share.button": "Make a card you can share",
      "deals.share.hint": "A separate copy with no names, items or prices. Don't send this page.",
      "deals.seller.site.bare": "{site} \xB7 nothing proves who runs it",
      "deals.tier": "{floor} tier",
      "deals.tier.tip": "The price was at least {floor} and under {ceiling}. The card shows the tier, not the price."
    }
  };

  // src/history-marks.ts
  var NONCE = (() => {
    const bytes = new Uint8Array(12);
    const c = globalThis.crypto;
    if (c !== void 0 && typeof c.getRandomValues === "function")
      c.getRandomValues(bytes);
    else for (let i = 0; i < bytes.length; i++) bytes[i] = Math.random() * 256;
    return Array.from(bytes, (b) => String.fromCharCode(97 + b % 26)).join("");
  })();
  var mark = (code) => String.fromCharCode(code) + NONCE;
  var MK = {
    word: mark(64976),
    sep: mark(64977),
    wordEnd: mark(64978),
    ph: mark(64979),
    phEnd: mark(64980),
    val: mark(64981),
    valEnd: mark(64982),
    ptr: mark(64983),
    list: mark(64984),
    listEnd: mark(64985),
    when: mark(64986)
  };
  var ROLES = Object.keys(MK);
  var MARK_CHARS = /[\ufdd0-\ufdda]/u;
  var hasMarks = (text) => MARK_CHARS.test(text);
  var roleAt = (text, at) => {
    if (!MARK_CHARS.test(text.charAt(at))) return void 0;
    return ROLES.find((r) => text.startsWith(MK[r], at));
  };
  function stripMarks(text) {
    let out = "";
    let i = 0;
    const skipTo = (times) => {
      for (let n = 0; n < times; n++) {
        const at = text.indexOf(MK.sep, i);
        i = at < 0 ? text.length : at + MK.sep.length;
      }
    };
    while (i < text.length) {
      const role = roleAt(text, i);
      if (role === void 0) {
        out += text.charAt(i++);
        continue;
      }
      i += MK[role].length;
      if (role === "word" || role === "ph" || role === "list") skipTo(1);
      else if (role === "val") skipTo(3);
    }
    return out;
  }
  function markedWord(key, template, values, placeholder, when, ptr) {
    const re = new RegExp(placeholder.source, "gu");
    let last = 0;
    let body = "";
    for (let m = re.exec(template); m !== null; m = re.exec(template)) {
      body += template.slice(last, m.index);
      const name = m[1];
      const v = values[name];
      if (v === void 0)
        throw new Error(`history-view: ${key} needs {${name}}`);
      body += MK.ph + name + MK.sep + v + MK.phEnd;
      last = re.lastIndex;
    }
    body += template.slice(last);
    return MK.word + key + (ptr !== void 0 ? MK.ptr + ptr : "") + (when !== void 0 ? MK.when + when : "") + MK.sep + body + MK.wordEnd;
  }
  function markedValue(src, fmt, text, time2 = "") {
    return MK.val + src + MK.sep + fmt + MK.sep + time2 + MK.sep + stripMarks(text) + MK.valEnd;
  }
  function markedDerived(how, srcs, text, time2 = "") {
    return markedValue(srcs.join(" "), `d:${how}`, text, time2);
  }
  function markedList(items, sep) {
    return MK.list + sep + MK.sep + items.join(sep) + MK.listEnd;
  }
  var MARK_TAG = "data";
  var node = (tag, attrs, children) => ({ tag, attrs, children });
  function expandMarked(str, valueSrc = "field") {
    let pos = 0;
    const readTo = (m) => {
      const at = str.indexOf(m, pos);
      if (at < 0) return "";
      const out = str.slice(pos, at);
      pos = at + m.length;
      return out;
    };
    const seq = (end) => {
      const out = [];
      let text = "";
      const flush = () => {
        if (text !== "") {
          out.push(text);
          text = "";
        }
      };
      while (pos < str.length) {
        const role = roleAt(str, pos);
        if (role !== void 0 && role === end) break;
        if (role === void 0) {
          text += str.charAt(pos++);
          continue;
        }
        pos += MK[role].length;
        if (role === "word") {
          const head = readTo(MK.sep).split(MK.when);
          const [key = "", ...ptrs] = head[0].split(MK.ptr);
          const kids = seq("wordEnd");
          pos += MK.wordEnd.length;
          flush();
          const attrs = [
            ["data-src", "pack"],
            ["data-key", key]
          ];
          if (ptrs.length > 0) attrs.push(["data-ptr", ptrs.join(MK.ptr)]);
          if (head.length > 1)
            attrs.push(["data-when", head.slice(1).join(MK.when)]);
          out.push(node(MARK_TAG, attrs, kids));
        } else if (role === "ph") {
          const name = readTo(MK.sep);
          const inner = seq("phEnd");
          pos += MK.phEnd.length;
          flush();
          const only = inner.length === 1 ? inner[0] : void 0;
          const asValue = only !== void 0 && typeof only !== "string" && only.attrs.some(([k]) => k === "data-src") && !only.attrs.some(([k]) => k === "data-ph");
          out.push(
            asValue ? node(only.tag, [...only.attrs, ["data-ph", name]], only.children) : node(MARK_TAG, [["data-ph", name]], inner)
          );
        } else if (role === "val") {
          const ref = readTo(MK.sep);
          const how = readTo(MK.sep);
          const time2 = readTo(MK.sep);
          const shown = readTo(MK.valEnd);
          flush();
          const attrs = [
            ["data-src", valueSrc],
            ["data-ptr", ref]
          ];
          attrs.push(
            how.startsWith("d:") ? ["data-derive", how.slice(2)] : ["data-fmt", how]
          );
          if (time2 !== "") attrs.push(["data-time", time2]);
          out.push(node(MARK_TAG, attrs, [shown]));
        } else if (role === "list") {
          const sep = readTo(MK.sep);
          const items = seq("listEnd");
          pos += MK.listEnd.length;
          flush();
          out.push(
            node(
              MARK_TAG,
              [
                ["data-src", "list"],
                ["data-sep", sep]
              ],
              items
            )
          );
        }
      }
      flush();
      return out;
    };
    return seq(null);
  }

  // src/wording/dealing.en.json
  var dealing_en_default = {
    wording_pack_version: "0",
    id: "capsuleviewer.dealing.wording/v0",
    locale: "en",
    _comment: "The one layer order and the one set of status words for every surface that shows a deal: the receipt, the History view and the Mesh Evidence rows (capsule-viewer#448; docs/design/dealing-order.md). Words and layer ids only: no verdict, tier or grade words. Sherlock2 ruled the words under the wording delegation, 2026-11-28 (the first answer's states and the not-independent form on a follow-up the same day).",
    layers: ["verdict", "facts", "trust", "technical"],
    trust: ["rewritten", "same_story", "as_offered", "stands_behind"],
    technical: ["content", "payment_steps", "checks"],
    entries: {
      "noun.deal": "Deal",
      "noun.deal.lower": "deal",
      "noun.deals.lower": "deals",
      "layer.technical": "Technical details",
      "layer.caveats": "What this does not show",
      "trust.warning": "{answer}",
      "technical.content": "Content",
      "technical.payment_steps": "Payment steps",
      "technical.checks": "Checks",
      "trust.rewritten.met": "Unchanged since it was logged",
      "trust.rewritten.met.time_stamped": "Unchanged since it was logged \xB7 Time-stamped {at}",
      "trust.rewritten.not_checkpointed": "Not logged yet",
      "trust.rewritten.not_checkpointed.time_stamped": "Not logged yet \xB7 Time-stamped {at}",
      "trust.rewritten.not_met": "Doesn't match its log",
      "trust.rewritten.not_checked": "Log not checked here",
      "trust.rewritten.gloss": "Logged: added to a log, so a later change would show.",
      "trust.same_story.met": "Confirmed by them",
      "trust.same_story.not_met": "They recorded something different",
      "trust.same_story.failed": "Their agreement didn't verify",
      "trust.same_story.not_checked": "Other side's records not checked here",
      "trust.as_offered.met": "Every deal went as agreed",
      "trust.as_offered.met.one": "The deal went as agreed",
      "trust.as_offered.not_met": "{k} deals didn't go as agreed",
      "trust.as_offered.not_met.one": "{k} deal didn't go as agreed",
      "trust.as_offered.absent": "No offer in this copy",
      "trust.as_offered.none_due": "No term came due",
      "trust.as_offered.open": "Terms not settled yet",
      "trust.stands_behind.met": "Countersigned by {name}",
      "trust.stands_behind.met.not_independent": "Countersigned by {name} \xB7 not listed as independent",
      "trust.stands_behind.name_fallback": "{role} \xB7 {short_key}",
      "trust.stands_behind.not_met.owner": "Only your own signature",
      "trust.stands_behind.not_met": "Only the sender signed it",
      "trust.stands_behind.failed": "Countersignature didn't verify",
      "trust.stands_behind.not_checked": "Countersignature not checked",
      "trust.stands_behind.unsigned": "No signature on this card",
      "trust.stands_behind.signature_not_checked": "Signature not checked here",
      "word.sealed": "Sealed",
      "word.in_checkpoint": "In a checkpoint",
      "word.time_stamped": "Time-stamped",
      "word.countersigned": "Countersigned"
    }
  };

  // src/dealing-wording.ts
  var DEALING_WORDING = dealing_en_default;

  // src/history-view-tokens.generated.ts
  var HISTORY_TOKENS_CSS = ".cv-history{--cv-radius:0.5rem;--cv-radius-pill:999px;--cv-color-text:#20272e;--cv-color-text-muted:#5a6873;--cv-color-surface:#ffffff;--cv-color-surface-sunken:#f6f8f9;--cv-color-paper:#faf9f6;--cv-color-link:#3b5162;--cv-color-border:#dee3e7;--cv-color-accent:#3d4954;--cv-color-positive-fg:#2f6b44;--cv-color-positive-bg:#e3efe7;--cv-color-negative-fg:#b23b26;--cv-color-negative-bg:#f7e3de;--cv-color-caution-fg:#8a5e12;--cv-color-caution-bg:#f8eacc;--cv-color-neutral-fg:#3d4954;--cv-color-neutral-bg:#eef1f3;--cv-color-info-fg:#3b5162;--cv-color-info-bg:#edf1f4;--cv-color-judged-fg:#5a4589;--cv-color-judged-bg:#ece7f5;--cv-color-action-fg:#20272e;--cv-color-action-bg:#e8a33d;--cv-radius-card:10px;--cv-radius-chip:6px;--cv-shadow-card:0 1px 2px rgba(32, 39, 46, 0.06);--cv-focus-ring:0 0 0 3px rgba(232, 163, 61, 0.35);}\n@media screen and (prefers-color-scheme:dark){.cv-history{--cv-color-text:#eef1f3;--cv-color-text-muted:#c2cad1;--cv-color-surface:#20272e;--cv-color-surface-sunken:#2c353e;--cv-color-paper:#20272e;--cv-color-link:#a9c4d8;--cv-color-border:#3d4954;--cv-color-accent:#dee3e7;--cv-color-positive-fg:#7fd8a2;--cv-color-positive-bg:#243b2d;--cv-color-negative-fg:#ff9a92;--cv-color-negative-bg:#46271f;--cv-color-caution-fg:#e8a33d;--cv-color-caution-bg:#3a3122;--cv-color-neutral-fg:#dee3e7;--cv-color-neutral-bg:#2c353e;--cv-color-info-fg:#c2cad1;--cv-color-info-bg:#2c353e;--cv-color-judged-fg:#c9b8ee;--cv-color-judged-bg:#332a47;--cv-color-action-fg:#20272e;--cv-color-action-bg:#e8a33d;}}\n";

  // src/seal-shapes.ts
  var SEAL_SHAPES = {
    "back": [
      [
        "ellipse",
        {
          "cx": "60",
          "cy": "113",
          "rx": "40",
          "ry": "4.5",
          "fill": "#20272E",
          "opacity": "0.07"
        }
      ],
      [
        "path",
        {
          "d": "M22 106 C18 70 34 44 60 42 C86 44 102 70 98 106 Z",
          "fill": "#6E7A87"
        }
      ],
      [
        "ellipse",
        {
          "cx": "60",
          "cy": "88",
          "rx": "24",
          "ry": "19",
          "fill": "#DEE3E7"
        }
      ]
    ],
    "whiskers": [
      [
        "path",
        {
          "d": "M50 48 L38 46 M50 50.5 L38 53 M70 48 L82 46 M70 50.5 L82 53",
          "stroke": "#20272E",
          "stroke-width": "1",
          "opacity": "0.4"
        }
      ]
    ],
    "head": [
      [
        "circle",
        {
          "cx": "60",
          "cy": "40",
          "r": "26",
          "fill": "#93A0AB"
        }
      ]
    ],
    "moods": {
      "done": {
        "behind": [],
        "front": [
          [
            "circle",
            {
              "cx": "50",
              "cy": "37",
              "r": "3.6",
              "fill": "#20272E"
            }
          ],
          [
            "circle",
            {
              "cx": "70",
              "cy": "37",
              "r": "3.6",
              "fill": "#20272E"
            }
          ],
          [
            "circle",
            {
              "cx": "51.2",
              "cy": "35.8",
              "r": "1.2",
              "fill": "#fff"
            }
          ],
          [
            "circle",
            {
              "cx": "71.2",
              "cy": "35.8",
              "r": "1.2",
              "fill": "#fff"
            }
          ],
          [
            "circle",
            {
              "cx": "43",
              "cy": "46",
              "r": "3.4",
              "fill": "#F3D9A8"
            }
          ],
          [
            "circle",
            {
              "cx": "77",
              "cy": "46",
              "r": "3.4",
              "fill": "#F3D9A8"
            }
          ],
          [
            "ellipse",
            {
              "cx": "60",
              "cy": "48",
              "rx": "9",
              "ry": "6",
              "fill": "#DEE3E7"
            }
          ],
          [
            "ellipse",
            {
              "cx": "60",
              "cy": "45.5",
              "rx": "3.2",
              "ry": "2.2",
              "fill": "#20272E"
            }
          ],
          [
            "path",
            {
              "d": "M57 50 Q60 53 63 50",
              "stroke": "#20272E",
              "stroke-width": "1.6",
              "fill": "none",
              "stroke-linecap": "round",
              "stroke-linejoin": "round"
            }
          ],
          [
            "path",
            {
              "d": "M76 76 Q92 70 95 82 Q88 86 79 82 Z",
              "fill": "#5A6873"
            }
          ],
          [
            "circle",
            {
              "cx": "96",
              "cy": "78",
              "r": "13.5",
              "fill": "#E8A33D",
              "stroke": "#20272E",
              "stroke-width": "2.5"
            }
          ],
          [
            "path",
            {
              "d": "M90.5 78.5 L94.5 82.5 L101.5 74.5",
              "stroke": "#20272E",
              "stroke-width": "2.8",
              "fill": "none",
              "stroke-linecap": "round",
              "stroke-linejoin": "round"
            }
          ]
        ]
      },
      "waiting": {
        "behind": [
          [
            "path",
            {
              "d": "M30 74 Q18 56 24 44 Q32 48 36 66 Z",
              "fill": "#5A6873"
            }
          ]
        ],
        "front": [
          [
            "circle",
            {
              "cx": "50",
              "cy": "37",
              "r": "3.6",
              "fill": "#20272E"
            }
          ],
          [
            "circle",
            {
              "cx": "70",
              "cy": "37",
              "r": "3.6",
              "fill": "#20272E"
            }
          ],
          [
            "circle",
            {
              "cx": "51.2",
              "cy": "35.8",
              "r": "1.2",
              "fill": "#fff"
            }
          ],
          [
            "circle",
            {
              "cx": "71.2",
              "cy": "35.8",
              "r": "1.2",
              "fill": "#fff"
            }
          ],
          [
            "ellipse",
            {
              "cx": "60",
              "cy": "48",
              "rx": "9",
              "ry": "6",
              "fill": "#DEE3E7"
            }
          ],
          [
            "ellipse",
            {
              "cx": "60",
              "cy": "45.5",
              "rx": "3.2",
              "ry": "2.2",
              "fill": "#20272E"
            }
          ],
          [
            "path",
            {
              "d": "M57 51 L63 51",
              "stroke": "#20272E",
              "stroke-width": "1.6",
              "fill": "none",
              "stroke-linecap": "round",
              "stroke-linejoin": "round"
            }
          ],
          [
            "path",
            {
              "d": "M76 76 Q92 70 95 82 Q88 86 79 82 Z",
              "fill": "#5A6873"
            }
          ],
          [
            "circle",
            {
              "cx": "96",
              "cy": "78",
              "r": "13.5",
              "fill": "#E8A33D",
              "stroke": "#20272E",
              "stroke-width": "2.5"
            }
          ],
          [
            "path",
            {
              "d": "M92.6 73 L92.6 83 M99.4 73 L99.4 83",
              "stroke": "#20272E",
              "stroke-width": "3",
              "fill": "none",
              "stroke-linecap": "round",
              "stroke-linejoin": "round"
            }
          ]
        ]
      },
      "not_as_agreed": {
        "behind": [],
        "front": [
          [
            "path",
            {
              "d": "M45 31 L54 34 M75 31 L66 34",
              "stroke": "#20272E",
              "stroke-width": "1.8",
              "fill": "none",
              "stroke-linecap": "round",
              "stroke-linejoin": "round"
            }
          ],
          [
            "circle",
            {
              "cx": "50",
              "cy": "39",
              "r": "3.6",
              "fill": "#20272E"
            }
          ],
          [
            "circle",
            {
              "cx": "70",
              "cy": "39",
              "r": "3.6",
              "fill": "#20272E"
            }
          ],
          [
            "circle",
            {
              "cx": "51.2",
              "cy": "37.8",
              "r": "1.2",
              "fill": "#fff"
            }
          ],
          [
            "circle",
            {
              "cx": "71.2",
              "cy": "37.8",
              "r": "1.2",
              "fill": "#fff"
            }
          ],
          [
            "ellipse",
            {
              "cx": "60",
              "cy": "48",
              "rx": "9",
              "ry": "6",
              "fill": "#DEE3E7"
            }
          ],
          [
            "ellipse",
            {
              "cx": "60",
              "cy": "45.5",
              "rx": "3.2",
              "ry": "2.2",
              "fill": "#20272E"
            }
          ],
          [
            "path",
            {
              "d": "M56.5 53 Q60 50.5 63.5 53",
              "stroke": "#20272E",
              "stroke-width": "1.6",
              "fill": "none",
              "stroke-linecap": "round",
              "stroke-linejoin": "round"
            }
          ],
          [
            "path",
            {
              "d": "M76 76 Q92 70 95 82 Q88 86 79 82 Z",
              "fill": "#5A6873"
            }
          ],
          [
            "circle",
            {
              "cx": "96",
              "cy": "78",
              "r": "13.5",
              "fill": "#B23B26",
              "stroke": "#20272E",
              "stroke-width": "2.5"
            }
          ],
          [
            "path",
            {
              "d": "M96 71 L96 79",
              "stroke": "#fff",
              "stroke-width": "2.8",
              "fill": "none",
              "stroke-linecap": "round",
              "stroke-linejoin": "round"
            }
          ],
          [
            "circle",
            {
              "cx": "96",
              "cy": "84.5",
              "r": "1.7",
              "fill": "#fff"
            }
          ]
        ]
      }
    }
  };
  function sealShapes(mood, size = 0) {
    const m = SEAL_SHAPES.moods[mood] ?? { behind: [], front: [] };
    let front = m.front;
    if (size >= 64 && front.length > 0) {
      const flipper = front.findIndex(([tag, a]) => tag === "path" && (a["d"] ?? "").startsWith("M76 76"));
      if (flipper >= 0) front = [...front.slice(0, flipper), ...SEAL_SHAPES.whiskers, ...front.slice(flipper)];
    }
    return [...SEAL_SHAPES.back, ...m.behind, ...SEAL_SHAPES.head, ...front];
  }

  // src/standard-history-card.ts
  var DERIVATION = "standard_history/1";
  var DERIVATION_2 = "standard_history/2";
  var DERIVATION_3 = "standard_history/3";
  var DERIVATION_4 = "standard_history/4";
  var DERIVATION_5 = "standard_history/5";
  function shelf(d) {
    return d === DERIVATION_3 || d === DERIVATION_4 || d === DERIVATION_5;
  }
  var COUNTERPARTY_CLASSES = ["person_agent", "business_agent", "shop_preauth"];
  var NOT_COUNTED = "shop_preauth";
  var HOLDER_KINDS = ["person", "node"];
  var CONTROLLER_CLASSES = {
    person: "person_declared",
    node: "node_declared"
  };
  var ROLES2 = ["provided", "bought"];
  var OUTCOMES = ["held", "did_not_hold", "undecided"];
  var HAPPENED = ["stamped_by_both", "receipt_only", "no_record"];
  var SIDES = ["raised", "received"];
  var DISPUTE_OUTCOMES = [
    "open",
    "for",
    "against",
    "split",
    "no_finding",
    "withdrawn"
  ];
  var FORUMS = ["auto", "network", "rail", "external"];
  var NOT_COUNTED_3 = ["shop_preauth", "no_witness_time"];
  var ROW_STATUSES = [
    "not_reached",
    "not_due",
    "no_statement",
    "waiting",
    "uncontested",
    "agreed_so_far",
    "agreed",
    "in_disagreement",
    "in_dispute",
    "ruled"
  ];
  var VALUED = ["waiting", "uncontested", "agreed_so_far", "agreed", "ruled"];
  var ROW_VALUES = ["met", "not_met"];
  var REMEDIES = ["none", "due", "made", "not_honoured"];
  var UNRULED_REMEDIES = ["none", "made"];
  var UNMET_STATUSES = ["agreed_so_far", "agreed", "uncontested"];
  var OWED_BY = ["holder", "counterparty"];
  var ENTRY_MEMBERS_3 = [
    "deal",
    "agreed_at",
    "counterparty_class",
    "left_out",
    "role",
    "amount",
    "rows",
    "happened",
    "disputes"
  ];
  var ENTRY_MEMBERS_4 = [
    "deal",
    "agreed_at",
    "counterparty_class",
    "no_witness_time",
    "role",
    "amount",
    "rows",
    "happened",
    "disputes"
  ];
  var ROW_MEMBERS = ["owed_by", "status", "value", "remedy", "local"];
  var BASE_TALLIES = [
    ["in_window", ["counted", "not_counted"]],
    ["class_missing", ["count"]],
    ["outcomes", OUTCOMES],
    ["roles", ROLES2],
    ["happened", HAPPENED]
  ];
  function talliesOf(derivation) {
    if (!shelf(derivation)) return BASE_TALLIES;
    const rest = [
      ["remedied", ["count"]],
      ["not_honoured", ["count"]],
      ["local_times", ["count"]]
    ];
    return BASE_TALLIES.concat(
      derivation === DERIVATION_3 ? [["not_counted", NOT_COUNTED_3]] : [],
      rest,
      derivation === DERIVATION_5 ? [["shop_preauth", ["count"]]] : []
    );
  }
  function membersOf(derivation) {
    const base = [
      "derivation",
      "holder_kind",
      "controller_class",
      "anchor",
      "since",
      "window",
      "policy",
      "bands",
      "disputes"
    ].concat(BASE_TALLIES.map((t) => t[0]));
    if (derivation === DERIVATION) return base;
    if (derivation === DERIVATION_4)
      return base.concat([
        "unpriced",
        "coverage_start",
        "remedied",
        "not_honoured",
        "local_times"
      ]);
    if (derivation === DERIVATION_5)
      return base.concat([
        "unpriced",
        "coverage_start",
        "remedied",
        "not_honoured",
        "local_times",
        "shop_preauth"
      ]);
    return derivation === DERIVATION_3 ? base.concat([
      "unpriced",
      "coverage_start",
      "not_counted",
      "remedied",
      "not_honoured",
      "local_times"
    ]) : base.concat(["unpriced"]);
  }
  var BAND_KEYS = ["currency", "decade"];
  var MAX_COUNT = 9007199254740991;
  var HEX64 = /^[0-9a-f]{64}$/u;
  var MONTH = /^[0-9]{4}-(?:0[1-9]|1[0-2])$/u;
  var TIME = /^([0-9]{4})-([0-9]{2})-([0-9]{2})T([0-9]{2}):([0-9]{2}):([0-9]{2})Z$/u;
  var VALUE = /^(?:0|[1-9][0-9]*)$/u;
  var CURRENCY = /^(?:[A-Z]{3}|[-a-z0-9]{3,8}:[-_a-zA-Z0-9]{1,32}\/[-a-z0-9]{3,8}:[-.%a-zA-Z0-9]{1,128})$/u;
  var StandardHistoryInputError = class extends Error {
    constructor(message) {
      super(message);
      this.name = "StandardHistoryInputError";
    }
  };
  var InputError = StandardHistoryInputError;
  var own = (o, k) => Object.prototype.hasOwnProperty.call(o, k);
  var isObj = (v) => v !== null && typeof v === "object" && !Array.isArray(v);
  var isNumber = (v) => typeof v === "number";
  var has = (list, v) => list.indexOf(v) >= 0;
  var keys = (o) => Object.keys(o);
  function sameSet(a, b) {
    if (a.length !== b.length) return false;
    return a.every((x) => has(b, x));
  }
  function subset(a, b) {
    return a.every((x) => has(b, x));
  }
  function equal(a, b) {
    if (Array.isArray(a) || Array.isArray(b))
      return Array.isArray(a) && Array.isArray(b) && a.length === b.length && a.every((x, i) => equal(x, b[i]));
    if (isObj(a) || isObj(b))
      return isObj(a) && isObj(b) && sameSet(keys(a), keys(b)) && keys(a).every((k) => equal(a[k], b[k]));
    return a === b;
  }
  var DAYS = [31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31];
  function daysIn(year, month) {
    const leap = year % 4 === 0 && year % 100 !== 0 || year % 400 === 0;
    return month === 2 && leap ? 29 : DAYS[month - 1] ?? 31;
  }
  function cardTime(text) {
    const m = typeof text === "string" ? TIME.exec(text) : null;
    if (!m) throw new InputError(`not an IP \xA75.2 time: ${JSON.stringify(text)}`);
    const t = {
      y: +m[1],
      mo: +m[2],
      d: +m[3],
      h: +m[4],
      mi: +m[5],
      s: +m[6]
    };
    if (t.y < 1 || t.mo < 1 || t.mo > 12 || t.d < 1 || t.d > daysIn(t.y, t.mo) || t.h > 23 || t.mi > 59 || t.s > 59)
      throw new InputError(`not an IP \xA75.2 time: ${JSON.stringify(text)}`);
    return t;
  }
  var time = cardTime;
  function timeKey(t) {
    return [t.y, t.mo, t.d, t.h, t.mi, t.s];
  }
  function compare(a, b) {
    const x = timeKey(a);
    const y = timeKey(b);
    for (let i = 0; i < x.length; i += 1)
      if (x[i] !== y[i]) return x[i] < y[i] ? -1 : 1;
    return 0;
  }
  function windowStart(anchor, months) {
    const total = anchor.y * 12 + (anchor.mo - 1) - months;
    const year = Math.floor(total / 12);
    const month = total - year * 12 + 1;
    if (year < 1) return null;
    return {
      y: year,
      mo: month,
      d: Math.min(anchor.d, daysIn(year, month)),
      h: anchor.h,
      mi: anchor.mi,
      s: anchor.s
    };
  }
  function inWindow(agreedAt, window, anchor) {
    if (compare(agreedAt, anchor) > 0) return false;
    if (window.all === true) return true;
    const start = windowStart(anchor, window.months);
    return start === null || compare(agreedAt, start) >= 0;
  }
  function dealCounted(deal, derivation, window, anchorTime) {
    if (!inWindow(time(deal.agreed_at), window, time(anchorTime))) return false;
    if (deal.counterparty_class === NOT_COUNTED && derivation !== DERIVATION_5)
      return false;
    return !(derivation === DERIVATION_3 && own(deal, "left_out"));
  }
  function decade(amount) {
    const value = amount.value;
    const scale = amount.assetScale;
    if (typeof value !== "string" || !VALUE.test(value))
      throw new InputError(
        `amount value is not an exact integer string: ${JSON.stringify(value)}`
      );
    if (!Number.isInteger(scale) || scale < 0 || scale > 255)
      throw new InputError(
        `amount assetScale out of range: ${JSON.stringify(scale)}`
      );
    return value === "0" ? null : value.length - scale - 1;
  }
  function checkRow(ref, row) {
    const bad = (what) => new InputError(`deal ${ref}: ${what} ${JSON.stringify(row)}`);
    if (!isObj(row) || !subset(keys(row), ROW_MEMBERS))
      throw bad("malformed row result");
    if (!has(OWED_BY, row.owed_by) || !has(ROW_STATUSES, row.status))
      throw bad("malformed row result");
    if (own(row, "value") !== has(VALUED, row.status) || own(row, "value") && !has(ROW_VALUES, row.value))
      throw bad("row value");
    const unmet = has(UNMET_STATUSES, row.status) && row.value === "not_met";
    const allowed = row.status === "ruled" ? REMEDIES : unmet ? UNRULED_REMEDIES : [];
    if (own(row, "remedy") !== allowed.length > 0 || own(row, "remedy") && !has(allowed, row.remedy))
      throw bad("row remedy");
    if (own(row, "local") && row.local !== true) throw bad("row local");
  }
  function checkEntry(deal, derivation) {
    if (!isObj(deal)) throw new InputError("a deal entry is not an object");
    if (typeof deal.deal !== "string" || !deal.deal)
      throw new InputError("deal entry without a deal reference");
    const v3 = shelf(derivation);
    if (v3 && !subset(
      keys(deal),
      derivation === DERIVATION_3 ? ENTRY_MEMBERS_3 : ENTRY_MEMBERS_4
    ))
      throw new InputError(
        `deal ${deal.deal}: a member a /3 or /4 entry does not have`
      );
    time(deal.agreed_at);
    if (own(deal, "counterparty_class") && !has(COUNTERPARTY_CLASSES, deal.counterparty_class))
      throw new InputError(
        `unknown counterparty_class: ${JSON.stringify(deal.counterparty_class)}`
      );
    const enums = [
      ["role", ROLES2],
      ["happened", HAPPENED]
    ];
    if (!v3) enums.push(["outcome", OUTCOMES]);
    for (const [name, list] of enums)
      if (!has(list, deal[name]))
        throw new InputError(
          `deal ${deal.deal}: ${name} ${JSON.stringify(deal[name])}`
        );
    if (v3) {
      if (derivation !== DERIVATION_3 && own(deal, "no_witness_time") && deal.no_witness_time !== true)
        throw new InputError(
          `deal ${deal.deal}: no_witness_time ${JSON.stringify(deal.no_witness_time)}`
        );
      if (own(deal, "left_out") && deal.left_out !== "no_witness_time")
        throw new InputError(
          `deal ${deal.deal}: left_out ${JSON.stringify(deal.left_out)}`
        );
      if (!Array.isArray(deal.rows) || deal.rows.length === 0)
        throw new InputError(`deal ${deal.deal}: rows is not a non-empty array`);
      for (const r of deal.rows) checkRow(deal.deal, r);
    }
    if (own(deal, "amount") || derivation === DERIVATION) {
      const amount = deal.amount;
      if (!isObj(amount) || typeof amount.assetCode !== "string" || !CURRENCY.test(amount.assetCode))
        throw new InputError(`deal ${deal.deal}: amount without an SR assetCode`);
      decade(amount);
    }
    if (!Array.isArray(deal.disputes))
      throw new InputError(`deal ${deal.deal}: disputes is not an array`);
    for (const d of deal.disputes)
      if (!isObj(d) || !has(SIDES, d.side) || !has(DISPUTE_OUTCOMES, d.outcome) || !has(FORUMS, d.forum))
        throw new InputError(
          `deal ${deal.deal}: malformed dispute ${JSON.stringify(d)}`
        );
  }
  function outcomeOf(rows) {
    const mine = rows.filter((r) => r.owed_by === "holder");
    if (mine.some((r) => r.status === "ruled" && r.remedy === "not_honoured"))
      return { outcome: "did_not_hold", detail: "not_honoured" };
    const unmet = mine.filter(
      (r) => (has(UNMET_STATUSES, r.status) || r.status === "ruled") && r.value === "not_met"
    );
    const failed = {
      outcome: "did_not_hold",
      detail: unmet.every((r) => r.remedy === "made") ? "remedied" : null
    };
    if (unmet.some((r) => r.status !== "agreed_so_far")) return failed;
    if (rows.some(
      (r) => r.status === "in_disagreement" || r.status === "in_dispute" || r.status === "no_statement" || r.status === "waiting" && r.value === "not_met"
    ))
      return { outcome: "undecided", detail: null };
    if (unmet.length) return failed;
    if (rows.some(
      (r) => has(["not_reached", "not_due", "waiting", "agreed_so_far"], r.status)
    ))
      return { outcome: "undecided", detail: null };
    return { outcome: "held", detail: null };
  }
  function zero(parts) {
    const t = { of: 0 };
    for (const p of parts) t[p] = 0;
    return t;
  }
  function bandOrder(a, b) {
    if (a.currency !== b.currency) return a.currency < b.currency ? -1 : 1;
    if (a.decade === null !== (b.decade === null))
      return a.decade === null ? -1 : 1;
    const x = a.decade === null ? 0 : a.decade;
    const y = b.decade === null ? 0 : b.decade;
    return x === y ? 0 : x < y ? -1 : 1;
  }
  function counts(deals, window, anchor, derivation) {
    const v3 = shelf(derivation);
    const t = {};
    for (const [name, parts] of talliesOf(derivation)) t[name] = zero(parts);
    if (derivation !== DERIVATION) t["unpriced"] = zero(OUTCOMES);
    const bands = {};
    const order = [];
    const disputes = {};
    for (const side of SIDES)
      disputes[side] = {
        of: 0,
        by_outcome: zero(DISPUTE_OUTCOMES),
        by_forum: zero(FORUMS)
      };
    for (const deal of deals) {
      checkEntry(deal, derivation);
      if (!inWindow(time(deal.agreed_at), window, anchor)) continue;
      t["in_window"].of += 1;
      const shop = deal.counterparty_class === NOT_COUNTED;
      if (shop && derivation !== DERIVATION_5 || derivation === DERIVATION_3 && own(deal, "left_out")) {
        t["in_window"].not_counted += 1;
        if (derivation === DERIVATION_3) {
          t["not_counted"].of += 1;
          t["not_counted"][shop ? "shop_preauth" : "no_witness_time"] += 1;
        }
        continue;
      }
      t["in_window"].counted += 1;
      t["class_missing"].of += 1;
      if (!own(deal, "counterparty_class")) t["class_missing"].count += 1;
      if (derivation === DERIVATION_5) {
        t["shop_preauth"].of += 1;
        if (shop) t["shop_preauth"].count += 1;
      }
      let result = deal.outcome;
      if (v3) {
        const r = outcomeOf(deal.rows);
        result = r.outcome;
        if (result === "did_not_hold")
          for (const name of ["remedied", "not_honoured"]) {
            t[name].of += 1;
            if (r.detail === name) t[name].count += 1;
          }
        t["local_times"].of += 1;
        if (deal.rows.some((x) => x.local === true) || deal.no_witness_time === true)
          t["local_times"].count += 1;
      }
      for (const [name, value] of [
        ["outcomes", result],
        ["roles", deal.role],
        ["happened", deal.happened]
      ]) {
        t[name].of += 1;
        t[name][value] += 1;
      }
      let band;
      if (!own(deal, "amount")) {
        band = t["unpriced"];
      } else {
        const d = decade(deal.amount);
        const key = JSON.stringify([deal.amount.assetCode, d]);
        if (!own(bands, key)) {
          bands[key] = {
            currency: deal.amount.assetCode,
            decade: d,
            of: 0,
            held: 0,
            did_not_hold: 0,
            undecided: 0
          };
          order.push(bands[key]);
        }
        band = bands[key];
      }
      band.of += 1;
      band[result] += 1;
      for (const x of deal.disputes) {
        const tally = disputes[x.side];
        tally.of += 1;
        tally.by_outcome.of += 1;
        tally.by_outcome[x.outcome] += 1;
        tally.by_forum.of += 1;
        tally.by_forum[x.forum] += 1;
      }
    }
    t["bands"] = order.sort(bandOrder);
    t["disputes"] = disputes;
    return t;
  }
  function windowForm(w) {
    if (!isObj(w)) return false;
    if (sameSet(keys(w), ["all"])) return w.all === true;
    return sameSet(keys(w), ["months"]) && isNumber(w.months) && w.months >= 1;
  }
  function policyWindow(w) {
    return windowForm(w) && (own(w, "all") || Number.isInteger(w.months) && w.months <= MAX_COUNT);
  }
  function tallyForm(t, parts) {
    if (!isObj(t)) return false;
    const k = keys(t);
    if (!subset(parts, k) || !subset(k, parts.concat(["of"]))) return false;
    return k.every((x) => isNumber(t[x]));
  }
  function cardForm(card, derivation) {
    if (!isObj(card) || !sameSet(keys(card), membersOf(derivation))) return false;
    if (card.derivation !== derivation || !has(HOLDER_KINDS, card.holder_kind))
      return false;
    if (card.controller_class !== CONTROLLER_CLASSES[card.holder_kind])
      return false;
    if (!["anchor", "policy"].every(
      (m) => typeof card[m] === "string" && HEX64.test(card[m])
    ))
      return false;
    if (typeof card.since !== "string" || !MONTH.test(card.since)) return false;
    if (!windowForm(card.window)) return false;
    if (!talliesOf(derivation).every(
      ([name, parts]) => tallyForm(card[name], parts)
    ))
      return false;
    if (derivation !== DERIVATION && !tallyForm(card.unpriced, OUTCOMES))
      return false;
    if (shelf(derivation)) {
      if (typeof card.coverage_start !== "string" || !MONTH.test(card.coverage_start) || card.coverage_start < card.since)
        return false;
    }
    const bands = card.bands;
    if (!Array.isArray(bands)) return false;
    for (let i = 0; i < bands.length; i += 1) {
      const band = bands[i];
      if (!isObj(band) || !subset(BAND_KEYS, keys(band))) return false;
      if (typeof band.currency !== "string" || !CURRENCY.test(band.currency))
        return false;
      if (band.decade !== null && !isNumber(band.decade)) return false;
      const rest = /* @__PURE__ */ Object.create(null);
      for (const k of keys(band)) if (!has(BAND_KEYS, k)) rest[k] = band[k];
      if (!tallyForm(rest, OUTCOMES)) return false;
      if (i > 0 && bandOrder(bands[i - 1], band) >= 0) return false;
    }
    const disputes = card.disputes;
    if (!isObj(disputes) || !sameSet(keys(disputes), SIDES)) return false;
    return SIDES.every((side) => {
      const d = disputes[side];
      if (!isObj(d) || !subset(["by_outcome", "by_forum"], keys(d)) || !subset(keys(d), ["of", "by_outcome", "by_forum"]))
        return false;
      if (own(d, "of") && !isNumber(d.of)) return false;
      return tallyForm(d.by_outcome, DISPUTE_OUTCOMES) && tallyForm(d.by_forum, FORUMS);
    });
  }
  function numbers(v, out) {
    if (Array.isArray(v)) for (const x of v) numbers(x, out);
    else if (isObj(v)) for (const k of keys(v)) numbers(v[k], out);
    else if (isNumber(v)) out.push(v);
    return out;
  }
  function integral(n, low) {
    return Number.isInteger(n) && n >= low && n <= MAX_COUNT;
  }
  function countsIntegral(card) {
    const decades = [];
    let rest = card;
    if (isObj(card) && Array.isArray(card.bands)) {
      rest = /* @__PURE__ */ Object.create(null);
      for (const k of keys(card)) rest[k] = card[k];
      rest.bands = card.bands.map((band) => {
        if (!isObj(band) || !own(band, "decade")) return band;
        decades.push(band.decade);
        const copy = /* @__PURE__ */ Object.create(null);
        for (const k of keys(band)) if (k !== "decade") copy[k] = band[k];
        return copy;
      });
    }
    return numbers(rest, []).every((n) => integral(n, 0)) && numbers(decades, []).every((n) => integral(n, -MAX_COUNT));
  }
  function sum(list, f) {
    return list.reduce((s, x) => s + f(x), 0);
  }
  function partitions(t, parts) {
    return own(t, "of") && sum(parts, (p) => t[p]) === t.of;
  }
  function denominator(card, derivation) {
    const v3 = shelf(derivation);
    for (const [name, parts] of talliesOf(derivation)) {
      const t = card[name];
      if (!own(t, "of")) return false;
      if (name === "class_missing" || name === "remedied" || name === "not_honoured" || name === "local_times" || name === "shop_preauth") {
        if (t.count > t.of) return false;
      } else if (!partitions(t, parts)) return false;
    }
    const counted = card.in_window.counted;
    if (["class_missing", "outcomes", "roles", "happened"].some(
      (n) => card[n].of !== counted
    ))
      return false;
    if (derivation === DERIVATION_5 && (card.in_window.not_counted !== 0 || card.shop_preauth.of !== counted || card.shop_preauth.count + card.class_missing.count > counted))
      return false;
    if (v3 && (card.local_times.of !== counted || derivation === DERIVATION_3 && card.not_counted.of !== card.in_window.not_counted))
      return false;
    if (card.bands.some((band) => !partitions(band, OUTCOMES) || band.of < 1))
      return false;
    const priced = card.bands.slice();
    if (derivation !== DERIVATION) {
      if (!partitions(card.unpriced, OUTCOMES)) return false;
      priced.push(card.unpriced);
    }
    if (["of"].concat(OUTCOMES).some((o) => sum(priced, (b) => b[o]) !== card.outcomes[o]))
      return false;
    if (v3) {
      const dnh = card.outcomes.did_not_hold;
      if (["remedied", "not_honoured"].some((n) => card[n].of !== dnh) || card.remedied.count + card.not_honoured.count > dnh)
        return false;
    }
    return SIDES.every((side) => {
      const d = card.disputes[side];
      if (!own(d, "of")) return false;
      if (!partitions(d.by_outcome, DISPUTE_OUTCOMES) || !partitions(d.by_forum, FORUMS))
        return false;
      return d.by_outcome.of === d.of && d.by_forum.of === d.of;
    });
  }
  var status = (ok) => ok ? "PASS" : "FAIL";
  function checkCard(card, policy, asOf, deals, derivation = DERIVATION) {
    if (!has(
      [DERIVATION, DERIVATION_2, DERIVATION_3, DERIVATION_4, DERIVATION_5],
      derivation
    ))
      throw new InputError(
        `not a standard_history token: ${JSON.stringify(derivation)}`
      );
    const p = {};
    p.card_form = status(cardForm(card, derivation));
    p.counts_integral = status(countsIntegral(card));
    p.denominator = p.card_form === "PASS" && p.counts_integral === "PASS" ? status(denominator(card, derivation)) : "NOT_CHECKED";
    if (policy === null || policy === void 0) {
      p.window_from_policy = "NOT_CHECKED";
    } else {
      if (!policyWindow(policy.window))
        throw new InputError(
          `not a policy window: ${JSON.stringify(policy.window)}`
        );
      p.window_from_policy = status(
        isObj(card) && windowForm(card.window) && equal(card.window, policy.window) && card.policy === policy.digest
      );
    }
    if (asOf === null || asOf === void 0) {
      p.as_of = "NOT_CHECKED";
    } else {
      time(asOf.first_checkpoint_time);
      let ok = isObj(card) && card.anchor === asOf.anchor && card.since === asOf.first_checkpoint_time.slice(0, 7);
      if (shelf(derivation)) {
        time(asOf.coverage_start_time);
        time(asOf.anchor_time);
        ok = ok && card.coverage_start === asOf.coverage_start_time.slice(0, 7) && asOf.coverage_start_time <= asOf.anchor_time;
      }
      p.as_of = status(ok);
    }
    const policyHeld = derivation !== DERIVATION || policy !== null && policy !== void 0;
    const ready = deals !== null && deals !== void 0 && policyHeld && asOf !== null && asOf !== void 0 && ["card_form", "counts_integral", "denominator"].every(
      (k) => p[k] === "PASS"
    );
    if (!ready) {
      p.counts_recompute = "NOT_CHECKED";
    } else {
      const from = derivation === DERIVATION ? policy.window : card.window;
      const window = own(from, "all") ? { all: true } : { months: from.months };
      const derived = counts(deals, window, time(asOf.anchor_time), derivation);
      p.counts_recompute = status(
        keys(derived).every((k) => equal(card[k], derived[k]))
      );
    }
    return p;
  }

  // src/history-view.ts
  var HISTORY_VIEW = "history-view/v0";
  var HISTORY_CHECK_IDS = [
    "readable",
    "refusal",
    "artifact_digest",
    "card_digest",
    "checkpoint_signatures",
    "checkpoint_chain",
    "consistency",
    "anchor",
    "period_counts",
    "envelope_signature",
    "key_is_node",
    "reply_bound",
    "both_sides_signed",
    "witness",
    "second_signature",
    "deal_report"
  ];
  var SLOT_CHECKS = /* @__PURE__ */ new Set([
    "both_sides_signed",
    "witness",
    "second_signature"
  ]);
  var BASE = history_view_en_default.entries;
  var HISTORY_VIEW_WORDING = history_view_en_default;
  var HistoryViewRefused = class extends Error {
    reasons;
    constructor(reasons) {
      super(`history-view refused: ${reasons.join("; ")}`);
      this.name = "HistoryViewRefused";
      this.reasons = reasons;
    }
  };
  var ATTR_NAME = /^[a-zA-Z][a-zA-Z0-9-]*$/u;
  var ATTR_VALUE = /^[^<>"\u00a0]*$/u;
  function el(tag, attrs, ...children) {
    const pairs = Object.entries(attrs ?? {}).map(
      ([name, value]) => [
        name,
        hasMarks(value) ? stripMarks(value) : value
      ]
    );
    for (const [name, value] of pairs)
      if (!ATTR_NAME.test(name) || !ATTR_VALUE.test(value))
        throw new Error(
          `history-view: attribute ${name}=${value} is not a view token`
        );
    return {
      tag,
      attrs: pairs,
      children: children.filter((c) => c !== null && c !== false).flatMap(
        (c) => typeof c === "string" && hasMarks(c) ? expandMarked(c) : [c]
      )
    };
  }
  function roundStamp(name, state, shape, line, reportedWords) {
    return el(
      "li",
      {
        class: "cvh-stamp",
        "data-filled": shape === "filled" ? "yes" : "no",
        "data-state": state,
        "data-shape": shape
      },
      el(
        "span",
        { class: "cvh-stamp-disc" },
        el("span", { class: "cvh-stamp-mark", "aria-hidden": "true" }),
        el("span", { class: "cvh-stamp-name" }, name),
        // The ring's meaning for a reader who cannot see it.
        (shape === "reported" || shape === "partial") && reportedWords !== void 0 ? el("span", { class: "cvh-sr" }, reportedWords) : null
      ),
      // A stamp this page did not check keeps its dashed ring but says so only to a screen reader: the page says what
      // "not checked here" means once, beside its Checks legend, instead of under every stamp (#601).
      state === "not_checked" ? el(
        "span",
        { class: "cvh-stamp-line" },
        el("span", { class: "cvh-sr" }, ...line)
      ) : (
        // The found sentence is set under all three marks at full width, so it says which mark it belongs to (Sherlock2, #713 step 8b).
        el("span", { class: "cvh-stamp-line" }, name, ": ", ...line)
      )
    );
  }
  function hasUncheckedStamp(node2) {
    if (node2 === null || node2 === void 0 || typeof node2 === "string")
      return false;
    const attr = (name) => node2.attrs.find(([n]) => n === name)?.[1];
    if (attr("class") === "cvh-stamp" && attr("data-state") === "not_checked")
      return true;
    return node2.children.some(hasUncheckedStamp);
  }
  function escapeText(text) {
    return text.replace(
      /[&<> ]/gu,
      (c) => c === "&" ? "&amp;" : c === "<" ? "&lt;" : c === ">" ? "&gt;" : "&nbsp;"
    );
  }
  function serializeHistoryElement(node2) {
    if (typeof node2 === "string") return escapeText(node2);
    const attrs = node2.attrs.map(
      ([n, v]) => ` ${n}="${v.replace(/[&"<>]/gu, (c) => c === "&" ? "&amp;" : c === '"' ? "&quot;" : c === "<" ? "&lt;" : "&gt;")}"`
    ).join("");
    return `<${node2.tag}${attrs}>${node2.children.map(serializeHistoryElement).join("")}</${node2.tag}>`;
  }
  var SVG_TAGS = /* @__PURE__ */ new Set([
    "svg",
    "path",
    "circle",
    "ellipse"
  ]);
  function historyElementToDom(node2, doc) {
    if (typeof node2 === "string") return doc.createTextNode(node2);
    const out = SVG_TAGS.has(node2.tag) ? doc.createElementNS("http://www.w3.org/2000/svg", node2.tag) : doc.createElement(node2.tag);
    for (const [n, v] of node2.attrs) out.setAttribute(n, v);
    for (const child of node2.children)
      out.appendChild(historyElementToDom(child, doc));
    if (node2.tag === "li") wireTile(out, node2);
    return out;
  }
  function wireTile(li, node2) {
    const button = node2.children.find(
      (c) => typeof c !== "string" && c.tag === "button" && c.attrs.some(([n]) => n === "data-tile-button")
    );
    if (button === void 0) return;
    const id = button.attrs.find(([n]) => n === "aria-controls")?.[1];
    if (id === void 0) return;
    li.addEventListener("click", () => {
      const control = li.querySelector("button[data-tile-button]");
      const line = li.closest(".cv-history")?.querySelector(`[id="${id}"]`);
      if (control === null || line === null || line === void 0) return;
      const open = control.getAttribute("aria-expanded") !== "true";
      control.setAttribute("aria-expanded", open ? "true" : "false");
      line.hidden = !open;
    });
  }
  var Reader = class {
    reasons = [];
    refuse(path, why) {
      this.reasons.push(`${path}: ${why}`);
    }
    object(v, path, allowed, required) {
      if (typeof v !== "object" || v === null || Array.isArray(v)) {
        this.refuse(path, "is not an object");
        return null;
      }
      const o = v;
      for (const k of Object.keys(o))
        if (!allowed.includes(k))
          this.refuse(`${path}.${k}`, "is not a member of history-view/v0");
      for (const k of required)
        if (!(k in o)) this.refuse(`${path}.${k}`, "is missing");
      return o;
    }
    string(v, path, max = 2e3) {
      if (typeof v !== "string" || v.length === 0 || v.length > max) {
        this.refuse(path, `is not a string of 1 to ${max} characters`);
        return void 0;
      }
      return v;
    }
    oneOf(v, path, values) {
      if (typeof v !== "string" || !values.includes(v)) {
        this.refuse(path, `is not one of ${values.join(", ")}`);
        return void 0;
      }
      return v;
    }
    bool(v, path) {
      if (typeof v !== "boolean") {
        this.refuse(path, "is not true or false");
        return void 0;
      }
      return v;
    }
    count(v, path) {
      if (typeof v !== "number" || !Number.isSafeInteger(v) || v < 0) {
        this.refuse(path, "is not a whole number of 0 or more");
        return void 0;
      }
      return v;
    }
    time(v, path, ref) {
      const s = this.string(v, path, 64);
      if (s === void 0) return void 0;
      const t = parseInstant(s);
      if (t === void 0) this.refuse(path, "is not an RFC 3339 time");
      return t === void 0 ? t : { ...t, at: ref ?? `input:${pointerOf(path)}` };
    }
    date(v, path, ref) {
      const s = this.string(v, path, 64);
      if (s === void 0) return void 0;
      const t = /^\d{4}-\d{2}-\d{2}$/u.test(s) ? parseInstant(`${s}T00:00:00Z`) : parseInstant(s);
      if (t === void 0)
        this.refuse(path, "is not a date (YYYY-MM-DD) or an RFC 3339 time");
      return t === void 0 ? t : { ...t, at: ref ?? `input:${pointerOf(path)}` };
    }
  };
  function pointerOf(path) {
    return "/" + path.replace(/^input\.?/u, "").replace(/\[(\d+)\]/gu, ".$1").split(".").filter((x) => x !== "").join("/");
  }
  function parseInstant(s) {
    const m = /^(\d{4})-(\d{2})-(\d{2})[Tt](\d{2}):(\d{2}):(\d{2})(?:\.(\d{1,9}))?([Zz]|[+-]\d{2}:\d{2})$/u.exec(
      s
    );
    if (!m) return void 0;
    const [, y, mo, d, h, mi, se, , zone = "Z"] = m;
    const month = Number(mo);
    const day = Number(d);
    if (month < 1 || month > 12 || day < 1 || day > 31 || Number(h) > 23 || Number(mi) > 59 || Number(se) > 59)
      return void 0;
    let ms = Date.UTC(
      Number(y),
      month - 1,
      day,
      Number(h),
      Number(mi),
      Number(se)
    );
    if (new Date(ms).getUTCDate() !== day) return void 0;
    if (zone !== "Z" && zone !== "z") {
      const sign = zone.startsWith("-") ? -1 : 1;
      ms -= sign * (Number(zone.slice(1, 3)) * 60 + Number(zone.slice(4, 6))) * 6e4;
    }
    return { ms };
  }
  var MONTHS = [
    "Jan",
    "Feb",
    "Mar",
    "Apr",
    "May",
    "Jun",
    "Jul",
    "Aug",
    "Sep",
    "Oct",
    "Nov",
    "Dec"
  ];
  var two = (n) => String(n).padStart(2, "0");
  var timeText = (t, how, text) => t.at === void 0 ? text : markedDerived(how, [t.at], text);
  function dateOf(t) {
    const d = new Date(t.ms);
    return timeText(
      t,
      "date",
      `${MONTHS[d.getUTCMonth()]} ${d.getUTCDate()}, ${d.getUTCFullYear()}`
    );
  }
  function minuteOf(t) {
    const d = new Date(t.ms);
    const date = `${MONTHS[d.getUTCMonth()]} ${d.getUTCDate()}, ${d.getUTCFullYear()}`;
    return timeText(
      t,
      "minute",
      `${date}, ${two(d.getUTCHours())}:${two(d.getUTCMinutes())} UTC`
    );
  }
  var PLACEHOLDER = /\{([a-z_]+)\}/gu;
  var inputText = (ptr, text) => markedDerived("text", [`input:${ptr}`], text);
  var inputDerived = (how, ptrs, text) => markedDerived(
    how,
    ptrs.map((p) => `input:${p}`),
    text
  );
  function dealing(key, values = {}) {
    const t = Object.hasOwn(DEALING_WORDING.entries, key) ? DEALING_WORDING.entries[key] : void 0;
    if (t === void 0) throw new Error(`history-view: no words for ${key}`);
    return markedWord(key, t, values, PLACEHOLDER);
  }
  function withNode(marked, stand, node2) {
    const put = (c) => typeof c === "string" ? c === stand ? node2 : c : { ...c, children: c.children.map(put) };
    return expandMarked(marked).map(put);
  }
  function placeholders(text) {
    return [...text.matchAll(PLACEHOLDER)].map((m) => m[1] ?? "").sort();
  }
  function readOverlay(r, v) {
    const o = r.object(v, "overlay", ["id", "entries"], ["id", "entries"]);
    if (!o) return {};
    r.string(o["id"], "overlay.id", 200);
    const e = r.object(o["entries"], "overlay.entries", Object.keys(BASE), []);
    const out = {};
    if (!e) return out;
    for (const [k, text] of Object.entries(e)) {
      const base = Object.hasOwn(BASE, k) ? BASE[k] : void 0;
      const s = r.string(text, `overlay.entries.${k}`);
      if (base === void 0 || s === void 0) continue;
      if (placeholders(base).join(",") !== placeholders(s).join(","))
        r.refuse(
          `overlay.entries.${k}`,
          `must use the placeholders ${JSON.stringify(placeholders(base))}`
        );
      else out[k] = s;
    }
    return out;
  }
  function readDomain(r, v, path) {
    const s = r.string(v, path, 253);
    if (s === void 0) return void 0;
    if (!/^[A-Za-z0-9]([A-Za-z0-9.-]*[A-Za-z0-9])?$/.test(s)) {
      r.refuse(path, "is not a plain domain name");
      return void 0;
    }
    return s;
  }
  function readSlot(r, v, path, needBy, allowOwn = false, pointer) {
    const bp = pointer ?? pointerOf(path);
    const o = r.object(
      v,
      path,
      allowOwn ? ["state", "by", "at", "through", "own", "own_witness_domain"] : ["state", "by", "at", "through"],
      ["state"]
    );
    const state = o ? r.oneOf(o["state"], `${path}.state`, [
      "passed",
      "failed",
      "none",
      "not_checked"
    ]) ?? "not_checked" : "not_checked";
    const by = o && "by" in o ? r.string(o["by"], `${path}.by`, 200) : void 0;
    const at = o && "at" in o ? r.time(o["at"], `${path}.at`, `input:${bp}/at`) : void 0;
    let through;
    if (o && "through" in o) {
      const t = r.object(o["through"], `${path}.through`, ["k", "n"], ["k", "n"]);
      const k = t ? r.count(t["k"], `${path}.through.k`) : void 0;
      const n = t ? r.count(t["n"], `${path}.through.n`) : void 0;
      if (k !== void 0 && n !== void 0) {
        if (k > n || n === 0)
          r.refuse(`${path}.through`, "k must be at most n, and n more than 0");
        else through = { k, n };
      }
    }
    let own2 = false;
    if (o && "own" in o) {
      if (o["own"] !== true) r.refuse(`${path}.own`, "is not true");
      else if (state !== "passed" || by === void 0)
        r.refuse(
          `${path}.own`,
          "is only for a passed witness slot that names its witness"
        );
      else own2 = true;
    }
    let ownDomain;
    if (o && "own_witness_domain" in o) {
      if (!own2)
        r.refuse(`${path}.own_witness_domain`, "is only for an own witness");
      else
        ownDomain = readDomain(
          r,
          o["own_witness_domain"],
          `${path}.own_witness_domain`
        );
    }
    if (state === "passed") {
      if (!o || !("at" in o)) r.refuse(path, "a passed slot needs at");
      if (needBy && !(o && "by" in o))
        r.refuse(path, "a passed second-signature slot needs by");
    }
    return {
      state,
      by,
      at,
      through,
      own: own2,
      ...ownDomain !== void 0 ? { ownDomain } : {},
      src: `input:${bp}`
    };
  }
  function witnessKey(raw) {
    return raw.trim().toLowerCase().replace(/^https?:\/\//u, "").replace(/[./]+$/u, "");
  }
  function isUrlOrHost(raw) {
    if (/\s/u.test(raw)) return false;
    const parse = (s) => {
      try {
        return new URL(s);
      } catch {
        return void 0;
      }
    };
    if (/^[a-z][a-z0-9+.-]*:\/\/[^/?#]/iu.test(raw))
      return (parse(raw)?.hostname ?? "") !== "";
    if (/[/?#@\\%]/u.test(raw)) return false;
    return (parse(`http://${raw}`)?.hostname ?? "").includes(".");
  }
  var DEAL_RESULTS = [
    "met",
    "not_met",
    "ruled_not_met",
    "ruled_for_holder",
    "open",
    "not_evaluable"
  ];
  var EPOCH = { ms: 0 };
  function readChain(r, v, path) {
    const o = r.object(
      v,
      path,
      ["entries", "last_sealed_at", "anchor", "witness"],
      ["entries", "last_sealed_at", "anchor", "witness"]
    );
    if (!o) return void 0;
    return {
      entries: r.count(o["entries"], `${path}.entries`) ?? 0,
      sealed: r.time(o["last_sealed_at"], `${path}.last_sealed_at`) ?? EPOCH,
      anchor: r.string(o["anchor"], `${path}.anchor`, 200) ?? "",
      witness: readSlot(r, o["witness"], `${path}.witness`, false, true)
    };
  }
  function readRow(r, v, path, ownerPage) {
    if (isObj2(v) && v["kind"] === "checkpoint") {
      r.refuse(
        `${path}.kind`,
        "a checkpoint is not a row: a History page lists deals, and the checkpoint chain goes in `chain`"
      );
      return void 0;
    }
    const o = r.object(
      v,
      path,
      [
        "kind",
        "asked",
        "outcome",
        "money",
        "amount",
        "amount_is_floor",
        "opened_at",
        "last_at",
        "record",
        "both_sides_signed",
        "witness",
        "second_signature",
        "sample",
        "result",
        "other_side",
        "value_band",
        "counterparty"
      ],
      [
        "kind",
        "asked",
        "outcome",
        "opened_at",
        "last_at",
        "record",
        "witness",
        "second_signature"
      ]
    );
    if (!o) return void 0;
    if (o["kind"] !== "deal")
      r.refuse(`${path}.kind`, "must be the page's kind, deal");
    for (const m of [
      "sample",
      "result",
      "other_side",
      "value_band",
      "counterparty"
    ])
      if (m in o && !ownerPage)
        r.refuse(
          `${path}.${m}`,
          "is only for the owner's own page, not a picked selection"
        );
    if ("counterparty" in o && o["sample"] === true)
      r.refuse(`${path}.counterparty`, "is not for a sample deal");
    const rowMoney = "money" in o ? r.string(o["money"], `${path}.money`, 200) : void 0;
    const rowAmount = "amount" in o ? readAmount(
      r,
      o["amount"],
      `${path}.amount`,
      `input:${pointerOf(path)}/amount`
    ) : void 0;
    let floor = false;
    if ("amount_is_floor" in o) {
      if (o["amount_is_floor"] !== true)
        r.refuse(
          `${path}.amount_is_floor`,
          "is only true, or left out for an exact amount"
        );
      else if (!("amount" in o))
        r.refuse(`${path}.amount_is_floor`, "is given with no amount");
      else floor = true;
    }
    let band;
    if ("value_band" in o && ownerPage) {
      if ("sample" in o && o["sample"] === true)
        r.refuse(`${path}.value_band`, "is not for a sample deal");
      if ("money" in o)
        r.refuse(`${path}.value_band`, "is given beside money; send one");
      if ("amount" in o)
        r.refuse(`${path}.value_band`, "is given beside amount; send one");
      const bo = r.object(
        o["value_band"],
        `${path}.value_band`,
        ["currency", "decade"],
        ["currency", "decade"]
      );
      if (bo) {
        const currency = r.string(
          bo["currency"],
          `${path}.value_band.currency`,
          40
        );
        const decade2 = bo["decade"];
        if (currency !== void 0 && !CURRENCY2.test(currency))
          r.refuse(`${path}.value_band.currency`, "is not an asset code");
        else if (typeof decade2 !== "number" || !Number.isSafeInteger(decade2) || decade2 < (currency === "BTC" ? -11 : -30) || decade2 > 30)
          r.refuse(
            `${path}.value_band.decade`,
            "is not a whole power of ten (BTC down to -11, others -30 to 30)"
          );
        else if (currency !== void 0) band = { currency, decade: decade2 };
      }
    }
    let otherSide;
    if ("other_side" in o && ownerPage) {
      if ("sample" in o && o["sample"] === true)
        r.refuse(`${path}.other_side`, "is not for a sample deal");
      const so = r.object(
        o["other_side"],
        `${path}.other_side`,
        ["side", "result", "record"],
        ["side", "result", "record"]
      );
      if (so) {
        const side = r.oneOf(so["side"], `${path}.other_side.side`, [
          "buyer",
          "seller"
        ]);
        const result = r.oneOf(so["result"], `${path}.other_side.result`, [
          "met",
          "not_met"
        ]);
        const record = r.string(so["record"], `${path}.other_side.record`, 200);
        if (side && result && record !== void 0)
          otherSide = { side, result, record };
      }
    }
    return {
      kind: "deal",
      band,
      otherSide,
      sample: "sample" in o ? r.bool(o["sample"], `${path}.sample`) === true : false,
      result: "result" in o ? r.oneOf(o["result"], `${path}.result`, DEAL_RESULTS) : void 0,
      at: pointerOf(path),
      asked: r.string(o["asked"], `${path}.asked`) ?? "",
      outcome: r.string(o["outcome"], `${path}.outcome`, 200) ?? "",
      money: rowAmount === void 0 ? rowMoney : void 0,
      amount: rowAmount,
      floor,
      counterparty: "counterparty" in o && ownerPage ? r.string(o["counterparty"], `${path}.counterparty`, 200) : void 0,
      opened: r.time(o["opened_at"], `${path}.opened_at`) ?? EPOCH,
      last: r.time(o["last_at"], `${path}.last_at`) ?? EPOCH,
      record: r.string(o["record"], `${path}.record`, 200) ?? "",
      signed: "both_sides_signed" in o ? readSlot(
        r,
        o["both_sides_signed"],
        `${path}.both_sides_signed`,
        false
      ) : {
        state: "not_checked",
        by: void 0,
        at: void 0,
        through: void 0,
        own: false
      },
      witness: readSlot(r, o["witness"], `${path}.witness`, false, true),
      second: readSlot(
        r,
        o["second_signature"],
        `${path}.second_signature`,
        true
      )
    };
  }
  function sha256Hex(text) {
    const K = [
      1116352408,
      1899447441,
      3049323471,
      3921009573,
      961987163,
      1508970993,
      2453635748,
      2870763221,
      3624381080,
      310598401,
      607225278,
      1426881987,
      1925078388,
      2162078206,
      2614888103,
      3248222580,
      3835390401,
      4022224774,
      264347078,
      604807628,
      770255983,
      1249150122,
      1555081692,
      1996064986,
      2554220882,
      2821834349,
      2952996808,
      3210313671,
      3336571891,
      3584528711,
      113926993,
      338241895,
      666307205,
      773529912,
      1294757372,
      1396182291,
      1695183700,
      1986661051,
      2177026350,
      2456956037,
      2730485921,
      2820302411,
      3259730800,
      3345764771,
      3516065817,
      3600352804,
      4094571909,
      275423344,
      430227734,
      506948616,
      659060556,
      883997877,
      958139571,
      1322822218,
      1537002063,
      1747873779,
      1955562222,
      2024104815,
      2227730452,
      2361852424,
      2428436474,
      2756734187,
      3204031479,
      3329325298
    ];
    const bytes = new TextEncoder().encode(text);
    const len = bytes.length;
    const padded = new Uint8Array(len + 9 + 63 >> 6 << 6);
    padded.set(bytes);
    padded[len] = 128;
    const view = new DataView(padded.buffer);
    view.setUint32(padded.length - 8, Math.floor(len / 536870912));
    view.setUint32(padded.length - 4, len << 3 >>> 0);
    const h = [
      1779033703,
      3144134277,
      1013904242,
      2773480762,
      1359893119,
      2600822924,
      528734635,
      1541459225
    ];
    const w = new Array(64);
    const rot = (x, n) => x >>> n | x << 32 - n;
    for (let off = 0; off < padded.length; off += 64) {
      for (let i = 0; i < 16; i++) w[i] = view.getUint32(off + i * 4);
      for (let i = 16; i < 64; i++) {
        const a2 = w[i - 15] ?? 0;
        const b2 = w[i - 2] ?? 0;
        const s0 = rot(a2, 7) ^ rot(a2, 18) ^ a2 >>> 3;
        const s1 = rot(b2, 17) ^ rot(b2, 19) ^ b2 >>> 10;
        w[i] = (w[i - 16] ?? 0) + s0 + (w[i - 7] ?? 0) + s1 | 0;
      }
      let [a, b, c, d, e, f, g, k] = h;
      for (let i = 0; i < 64; i++) {
        const t1 = k + (rot(e, 6) ^ rot(e, 11) ^ rot(e, 25)) + (e & f ^ ~e & g) + (K[i] ?? 0) + (w[i] ?? 0) | 0;
        const t2 = (rot(a, 2) ^ rot(a, 13) ^ rot(a, 22)) + (a & b ^ a & c ^ b & c) | 0;
        k = g;
        g = f;
        f = e;
        e = d + t1 | 0;
        d = c;
        c = b;
        b = a;
        a = t1 + t2 | 0;
      }
      const add = [a, b, c, d, e, f, g, k];
      for (let i = 0; i < 8; i++) h[i] = (h[i] ?? 0) + (add[i] ?? 0) | 0;
    }
    return h.map((x) => (x >>> 0).toString(16).padStart(8, "0")).join("");
  }
  var ROW_STATUSES2 = [
    "not_reached",
    "not_due",
    "no_statement",
    "waiting",
    "uncontested",
    "agreed_so_far",
    "agreed",
    "in_disagreement",
    "in_dispute",
    "ruled"
  ];
  var STATE_WORD = {
    pass: "passed",
    fail: "failed",
    reported: "reported",
    not_checked: "not-checked",
    absent: "not-checked",
    withheld: "not-checked"
  };
  var STATE_MARK = {
    passed: "\u2713",
    reported: "\u25D0",
    failed: "\u2717",
    "not-checked": "\u25CB"
  };
  var PROOF_CHECKS = [
    "producer_signatures",
    "interval_coverage",
    "graph_closure",
    "per_record_membership",
    "checkpoint"
  ];
  var FILE_JSON = /^[A-Za-z0-9][A-Za-z0-9._-]{0,150}\.json$/u;
  var FILE_HTML = /^[A-Za-z0-9][A-Za-z0-9._-]{0,150}\.html$/u;
  var HEX642 = /^[0-9a-f]{64}$/u;
  var DIGITS = /^(0|[1-9][0-9]{0,299})$/u;
  var CURRENCY2 = /^(?:[A-Z]{3}|[-a-z0-9]{3,8}:[-_a-zA-Z0-9]{1,32}\/[-a-z0-9]{3,8}:[-.%a-zA-Z0-9]{1,128})$/u;
  function isObj2(v) {
    return typeof v === "object" && v !== null && !Array.isArray(v);
  }
  function count(v) {
    return typeof v === "number" && Number.isSafeInteger(v) && v >= 0 ? v : void 0;
  }
  function readAmount(r, v, path, at) {
    const o = r.object(
      v,
      path,
      ["value", "assetCode", "assetScale"],
      ["value", "assetCode", "assetScale"]
    );
    if (!o) return void 0;
    const value = typeof o["value"] === "string" ? o["value"] : "";
    const code = typeof o["assetCode"] === "string" ? o["assetCode"] : "";
    const scale = o["assetScale"];
    if (!DIGITS.test(value) || !CURRENCY2.test(code) || typeof scale !== "number" || !Number.isSafeInteger(scale) || scale < 0 || scale > 255) {
      r.refuse(
        path,
        "is not an amount (an integer value, an ISO 4217 or CAIP-19 assetCode, assetScale 0 to 255)"
      );
      return void 0;
    }
    return { value, code, scale, ...at !== void 0 ? { at } : {} };
  }
  function grouped(digits) {
    return digits.replace(/\B(?=(\d{3})+(?!\d))/gu, ",");
  }
  function amountText(a) {
    if (a.code === "BTC" && a.scale <= 11) {
      const msat = a.value === "0" ? "0" : a.value + "0".repeat(11 - a.scale);
      if (msat === "0") return "0 sat";
      if (msat.length > 3 && msat.endsWith("000"))
        return `${grouped(msat.slice(0, -3))} sat`;
      return `${grouped(msat)} msat`;
    }
    if (a.scale === 0) return `${grouped(a.value)} ${a.code}`;
    const padded = a.value.padStart(a.scale + 1, "0");
    const whole = padded.slice(0, padded.length - a.scale);
    return `${grouped(whole)}.${padded.slice(padded.length - a.scale)} ${a.code}`;
  }
  function rowAmountText(a) {
    if (a.code !== "BTC") return amountText(a);
    const finer = a.scale - 11;
    if (finer > 0 && !(a.value === "0" || a.value.endsWith("0".repeat(finer))))
      return amountText(a);
    const msat = a.value === "0" ? "0" : finer > 0 ? a.value.slice(0, -finer) : a.value + "0".repeat(-finer);
    const whole = msat.length > 3 ? msat.slice(0, -3) : "0";
    const thousandths = msat.slice(-3).padStart(3, "0").replace(/0+$/u, "");
    const sat = thousandths === "" ? grouped(whole) : `${grouped(whole)}.${thousandths}`;
    return `${grouped(msat)} msat \xB7 ${sat} sat`;
  }
  function tierFloorText(currency, decade2) {
    if (currency === "BTC")
      return amountText({
        value: "1" + "0".repeat(decade2 + 11),
        code: "BTC",
        scale: 11
      });
    const power = decade2 >= 0 ? "1" + "0".repeat(decade2) : "0." + "0".repeat(-decade2 - 1) + "1";
    const [whole, frac] = power.split(".");
    const num = grouped(whole) + (frac === void 0 ? "" : "." + frac);
    return currency === "USD" ? "$" + num : num + " " + currency;
  }
  var DISPUTE_OUTCOMES2 = [
    "against",
    "open",
    "for",
    "split",
    "no_finding",
    "withdrawn"
  ];
  var DISPUTE_FORUMS = ["auto", "network", "rail", "external"];
  function readReceivedDisputes(card) {
    if (!("disputes" in card)) return {};
    const bad = { disputesBad: "its card's received disputes are not a tally" };
    const d = card["disputes"];
    const rd = isObj2(d) ? d["received"] : void 0;
    const bo = isObj2(rd) ? rd["by_outcome"] : void 0;
    if (!isObj2(rd) || !isObj2(bo)) return bad;
    if (Object.keys(bo).some(
      (k) => k !== "of" && !DISPUTE_OUTCOMES2.includes(k)
    ))
      return bad;
    const of = count(rd["of"]);
    const byOf = count(bo["of"]);
    const n = DISPUTE_OUTCOMES2.map((k) => count(bo[k]));
    if (of === void 0 || byOf !== of || n.some((x) => x === void 0))
      return bad;
    if (n.reduce((a, x) => a + (x ?? 0), 0) !== of) return bad;
    const bf = rd["by_forum"];
    if (!isObj2(bf) || Object.keys(bf).some(
      (k) => k !== "of" && !DISPUTE_FORUMS.includes(k)
    ) || count(bf["of"]) !== of)
      return bad;
    const f = DISPUTE_FORUMS.map((k) => count(bf[k]));
    if (f.some((x) => x === void 0) || f.reduce((a, x) => a + (x ?? 0), 0) !== of)
      return bad;
    return {
      disputesReceived: {
        of,
        ...Object.fromEntries(
          DISPUTE_OUTCOMES2.map((k, i) => [k, n[i]])
        )
      }
    };
  }
  var atCard = (t, ptr) => t === void 0 ? t : { ...t, at: `card:${ptr}` };
  var seg = (k) => String(k).replace(/~/gu, "~0").replace(/\//gu, "~1");
  function readCardObject(r, text) {
    let doc;
    try {
      doc = JSON.parse(text);
    } catch {
      r.refuse("input.machine.text", "is not JSON");
      return void 0;
    }
    return readCardDoc(r, doc);
  }
  function readCardDoc(r, doc) {
    const bad = (why) => {
      r.refuse("input.machine.text", why);
      return void 0;
    };
    if (!isObj2(doc)) return bad("is not a bundle");
    const records = doc["records"];
    const rootId = doc["root"];
    const ri = typeof rootId === "string" && Array.isArray(records) ? records.findIndex((x) => isObj2(x) && x["capsule_id"] === rootId) : 0;
    if (ri < 0) return bad("its root names no record it carries");
    const root = Array.isArray(records) ? records[ri] : void 0;
    if (!isObj2(root)) return bad("has no root record");
    const cid = root["capsule_id"];
    const disclosures = doc["disclosures"];
    const disclosed = typeof cid === "string" && isObj2(disclosures) ? disclosures[cid] : void 0;
    const card = isObj2(disclosed) ? disclosed["agent_input"] : void 0;
    if (!isObj2(card)) return bad("discloses no card on its root record");
    const derivation = card["derivation"];
    if (typeof derivation !== "string" || !/^standard_history\/[1-5]$/u.test(derivation))
      return bad("its card is not a standard_history card");
    let shopPreauth;
    if (derivation === "standard_history/5") {
      const props = checkCard(card, null, null, null, derivation);
      if (props.card_form !== "PASS" || props.counts_integral !== "PASS" || props.denominator !== "PASS")
        return bad(
          "its standard_history/5 card does not pass the card's own check"
        );
      const sp = card["shop_preauth"];
      shopPreauth = {
        of: (isObj2(sp) ? count(sp["of"]) : void 0) ?? 0,
        count: (isObj2(sp) ? count(sp["count"]) : void 0) ?? 0
      };
    }
    const oc = card["outcomes"];
    if (isObj2(oc) && Object.keys(oc).some(
      (k) => !["of", "held", "did_not_hold", "undecided"].includes(k)
    ))
      return bad("its card's outcomes carry a member SH \xA74 does not have");
    const of = isObj2(oc) ? count(oc["of"]) : void 0;
    const held = isObj2(oc) ? count(oc["held"]) : void 0;
    const didNotHold = isObj2(oc) ? count(oc["did_not_hold"]) : void 0;
    const undecided = isObj2(oc) ? count(oc["undecided"]) : void 0;
    if (of === void 0 || held === void 0 || didNotHold === void 0 || undecided === void 0 || held + didNotHold + undecided !== of)
      return bad("its card's outcomes are not a tally");
    const nc = card["not_counted"];
    const waiting = isObj2(nc) ? count(nc["no_witness_time"]) ?? 0 : 0;
    const dr = readReceivedDisputes(card);
    const keyId = typeof root["key_id"] === "string" ? root["key_id"] : "";
    const signedAt = typeof root["timestamp"] === "string" ? atCard(parseInstant(root["timestamp"]), `/records/${ri}/timestamp`) : void 0;
    const cardP = `/disclosures/${seg(cid)}/agent_input`;
    const extP = "/extensions/x-standard-history~1v0";
    const ext = isObj2(doc["extensions"]) ? doc["extensions"]["x-standard-history/v0"] : void 0;
    const asOf = isObj2(ext) && isObj2(ext["as_of"]) && typeof ext["as_of"]["anchor_time"] === "string" ? atCard(
      parseInstant(ext["as_of"]["anchor_time"]),
      `${extP}/as_of/anchor_time`
    ) : void 0;
    const policyWindow2 = isObj2(ext) && isObj2(ext["policy"]) ? ext["policy"]["window"] : void 0;
    const windowFrom = derivation === "standard_history/1" ? policyWindow2 : card["window"];
    const anchorTime = isObj2(ext) && isObj2(ext["as_of"]) ? ext["as_of"]["anchor_time"] : void 0;
    const countedBy = (d) => {
      if (!isObj2(windowFrom) || typeof anchorTime !== "string") return true;
      try {
        return dealCounted(
          d,
          derivation,
          windowFrom["all"] === true ? { all: true } : { months: windowFrom["months"] },
          anchorTime
        );
      } catch (e) {
        if (e instanceof StandardHistoryInputError) return true;
        throw e;
      }
    };
    let deals;
    if (isObj2(ext) && "deals" in ext) {
      deals = [];
      const list = ext["deals"];
      if (!Array.isArray(list)) return bad("its deals are not a list");
      for (const [i, d] of list.entries()) {
        const path = `input.machine.text deals[${i}]`;
        if (!isObj2(d)) {
          r.refuse(path, "is not a deal entry");
          continue;
        }
        const id = typeof d["deal"] === "string" ? d["deal"] : "";
        const agreed = typeof d["agreed_at"] === "string" ? atCard(parseInstant(d["agreed_at"]), `${extP}/deals/${i}/agreed_at`) : void 0;
        const role = d["role"];
        if (id === "" || id.length > 200 || agreed === void 0 || role !== "provided" && role !== "bought") {
          r.refuse(path, "has no deal id, agreed time or role");
          continue;
        }
        const amount = "amount" in d ? readAmount(
          r,
          d["amount"],
          `${path}.amount`,
          `card:${extP}/deals/${i}/amount`
        ) : void 0;
        const outcome = d["outcome"];
        let terms;
        if (Array.isArray(d["rows"])) {
          terms = [];
          for (const row of d["rows"]) {
            const status2 = isObj2(row) ? row["status"] : void 0;
            const value = isObj2(row) ? row["value"] : void 0;
            const remedy = isObj2(row) ? row["remedy"] : void 0;
            if (!isObj2(row) || row["owed_by"] !== "holder" && row["owed_by"] !== "counterparty" || typeof status2 !== "string" || !ROW_STATUSES2.includes(status2) || value !== void 0 && value !== "met" && value !== "not_met" || remedy !== void 0 && typeof remedy !== "string") {
              r.refuse(path, "has a row that is not an SH \xA711.2 row result");
              continue;
            }
            terms.push({
              holder: row["owed_by"] === "holder",
              status: status2,
              value,
              remedy
            });
          }
        }
        deals.push({
          at: `card:${extP}/deals/${i}`,
          id,
          agreed,
          role,
          amount,
          outcome: outcome === "held" || outcome === "did_not_hold" || outcome === "undecided" ? outcome : void 0,
          terms,
          bothHalves: d["happened"] === "stamped_by_both",
          counted: countedBy(d)
        });
      }
    }
    return {
      refs: {
        keyId: `card:/records/${ri}/key_id`,
        derivation: `card:${cardP}/derivation`,
        deals: `card:${extP}/deals`,
        of: `card:${cardP}/outcomes/of`,
        held: `card:${cardP}/outcomes/held`,
        didNotHold: `card:${cardP}/outcomes/did_not_hold`,
        undecided: `card:${cardP}/outcomes/undecided`,
        waiting: `card:${cardP}/not_counted/no_witness_time`,
        shopCount: `card:${cardP}/shop_preauth/count`,
        shopOf: `card:${cardP}/shop_preauth/of`,
        ...Object.fromEntries(
          DISPUTE_OUTCOMES2.map((k) => [
            `dr:${k}`,
            `card:${cardP}/disputes/received/by_outcome/${k}`
          ])
        ),
        "dr:of": `card:${cardP}/disputes/received/of`
      },
      derivation,
      keyId,
      signedAt,
      outcomes: { of, held, didNotHold, undecided },
      waiting,
      ...shopPreauth === void 0 ? {} : { shopPreauth },
      ...dr,
      asOf,
      deals
    };
  }
  var CARD_TOP = [
    "view",
    "kind",
    "surface",
    "reader",
    "holder",
    "audience",
    "built_at",
    "checked",
    "rows",
    "checks",
    "machine",
    "deals",
    "sample",
    "sample_outcomes"
  ];
  function buildCardPage(r, o, overlay) {
    for (const k of Object.keys(o))
      if (!CARD_TOP.includes(k))
        r.refuse(`input.${k}`, "is not a member of a card page");
    if (o["kind"] !== "deal")
      r.refuse("input.kind", "a card page is a deal page");
    const surface = r.oneOf(o["surface"], "input.surface", ["neutral", "product"]) ?? "neutral";
    const reader = r.oneOf(o["reader"], "input.reader", ["owner", "recipient"]) ?? "recipient";
    let words = {};
    if (overlay !== void 0) {
      if (surface !== "product")
        r.refuse("overlay", "a neutral page takes no overlay");
      else words = readOverlay(r, overlay);
    }
    const ho = "holder" in o || reader === "owner" ? r.object(
      o["holder"],
      "input.holder",
      ["name", "listed_name", "listed_key"],
      []
    ) : void 0;
    const name = ho && "name" in ho ? r.string(ho["name"], "input.holder.name", 200) : void 0;
    if (reader === "owner" && ho && !("name" in ho))
      r.refuse("input.holder.name", "is missing");
    let listedName;
    if (ho && "listed_name" in ho) {
      if (reader === "owner")
        r.refuse(
          "input.holder.listed_name",
          "is only for a card someone was sent"
        );
      else
        listedName = r.string(ho["listed_name"], "input.holder.listed_name", 200);
    }
    let listedKey;
    if (ho && "listed_key" in ho) {
      if (reader === "owner")
        r.refuse(
          "input.holder.listed_key",
          "is only for a card someone was sent"
        );
      else if (!("listed_name" in ho))
        r.refuse("input.holder.listed_key", "needs input.holder.listed_name");
      else {
        listedKey = r.string(ho["listed_key"], "input.holder.listed_key", 64);
        if (listedKey !== void 0 && !HEX642.test(listedKey))
          r.refuse("input.holder.listed_key", "is not 64 lowercase hex");
      }
    }
    const au = r.object(o["audience"], "input.audience", ["kind"], ["kind"]);
    const audience = au ? r.oneOf(au["kind"], "input.audience.kind", ["private", "shared"]) : void 0;
    if (reader === "owner" && audience !== void 0 && audience !== "private")
      r.refuse("input.audience.kind", "the holder's own page is private");
    if (reader === "recipient" && audience !== void 0 && audience !== "shared")
      r.refuse("input.audience.kind", "a card someone was sent is shared");
    const built = r.time(o["built_at"], "input.built_at") ?? EPOCH;
    const ck = r.object(
      o["checked"],
      "input.checked",
      ["where", "by"],
      ["where", "by"]
    );
    if (ck) {
      r.oneOf(ck["where"], "input.checked.where", ["builder"]);
      r.string(ck["by"], "input.checked.by", 200);
    }
    if (!Array.isArray(o["rows"]) || o["rows"].length > 0)
      r.refuse(
        "input.rows",
        "must be empty: a card page reads its rows from its object"
      );
    if (!Array.isArray(o["checks"]) || o["checks"].length > 0)
      r.refuse(
        "input.checks",
        "must be empty: a card page shows capsulectl verify's checks"
      );
    const sample = "sample" in o ? r.count(o["sample"], "input.sample") : void 0;
    let sampleSplit;
    if ("sample_outcomes" in o) {
      const so = r.object(
        o["sample_outcomes"],
        "input.sample_outcomes",
        ["held", "did_not_hold", "undecided"],
        ["held", "did_not_hold", "undecided"]
      );
      const held = so ? r.count(so["held"], "input.sample_outcomes.held") : void 0;
      const didNotHold = so ? r.count(so["did_not_hold"], "input.sample_outcomes.did_not_hold") : void 0;
      const undecided = so ? r.count(so["undecided"], "input.sample_outcomes.undecided") : void 0;
      if (sample === void 0)
        r.refuse("input.sample_outcomes", "needs input.sample");
      else if (held !== void 0 && didNotHold !== void 0 && undecided !== void 0) {
        if (held + didNotHold + undecided !== sample)
          r.refuse("input.sample_outcomes", "does not add up to input.sample");
        else sampleSplit = { held, didNotHold, undecided };
      }
    }
    const mo = r.object(
      o["machine"],
      "input.machine",
      ["file", "text", "verify"],
      ["file", "text", "verify"]
    );
    const file = mo ? r.string(mo["file"], "input.machine.file", 160) : void 0;
    if (file !== void 0 && !FILE_JSON.test(file))
      r.refuse("input.machine.file", "is not a plain .json file name");
    const text = mo ? r.string(mo["text"], "input.machine.text", 16e6) : void 0;
    const vo = mo ? r.object(
      mo["verify"],
      "input.machine.verify",
      ["verdict", "bundle_digest", "checks", "witness"],
      ["verdict", "bundle_digest", "checks"]
    ) : null;
    const verdict = vo ? r.oneOf(vo["verdict"], "input.machine.verify.verdict", [
      "VALID",
      "INVALID"
    ]) : void 0;
    const digest = vo ? r.string(vo["bundle_digest"], "input.machine.verify.bundle_digest", 64) : void 0;
    if (digest !== void 0 && !HEX642.test(digest))
      r.refuse("input.machine.verify.bundle_digest", "is not 64 lowercase hex");
    if (text !== void 0 && digest !== void 0 && sha256Hex(text) !== digest)
      r.refuse(
        "input.machine.text",
        "is not the bundle capsulectl verify answered for (its SHA-256 is not the bundle_digest)"
      );
    const proof = {};
    const cko = vo ? r.object(
      vo["checks"],
      "input.machine.verify.checks",
      [...PROOF_CHECKS, "witnesses"],
      []
    ) : null;
    if (cko)
      for (const [k, v] of Object.entries(cko)) {
        const s = r.oneOf(v, `input.machine.verify.checks.${k}`, [
          "pass",
          "fail",
          "withheld"
        ]);
        if (s) proof[k] = s;
      }
    let witnessBy;
    let witnessAt;
    if (vo && "witness" in vo) {
      const wo = r.object(
        vo["witness"],
        "input.machine.verify.witness",
        ["by", "at"],
        ["by", "at"]
      );
      witnessBy = wo ? r.string(wo["by"], "input.machine.verify.witness.by", 200) : void 0;
      witnessAt = wo ? r.time(wo["at"], "input.machine.verify.witness.at") : void 0;
    }
    if (proof["witnesses"] === "pass" && witnessAt === void 0)
      r.refuse(
        "input.machine.verify.witness",
        "is missing (a passed witness check names its witness and time)"
      );
    if (proof["witnesses"] !== "pass" && vo && "witness" in vo)
      r.refuse(
        "input.machine.verify.witness",
        "is only for a passed witness check"
      );
    const obj = text !== void 0 ? readCardObject(r, text) : void 0;
    if (obj?.disputesBad !== void 0 && reader === "recipient" && verdict === "VALID")
      r.refuse("input.machine.text", obj.disputesBad);
    if (obj && reader === "recipient" && obj.deals !== void 0)
      r.refuse(
        "input.machine.text",
        "carries the holder's deal entries; a card someone was sent never does"
      );
    if (obj && reader === "owner" && obj.deals === void 0)
      r.refuse(
        "input.machine.text",
        "carries no deal entries; the holder's own page is drawn from its own copy"
      );
    const extras = /* @__PURE__ */ new Map();
    if ("deals" in o) {
      if (reader !== "owner")
        r.refuse("input.deals", "is only for the holder's own page");
      const dm = r.object(
        o["deals"],
        "input.deals",
        obj?.deals?.map((d) => d.id) ?? [],
        []
      );
      if (dm)
        for (const [id, v] of Object.entries(dm)) {
          const path = `input.deals.${id}`;
          const e = r.object(
            v,
            path,
            [
              "item",
              "amount",
              "recorded",
              "time_stamped",
              "countersigned",
              "receipt",
              "settle"
            ],
            []
          );
          if (!e) continue;
          const settleObj = "settle" in e ? r.object(
            e["settle"],
            `${path}.settle`,
            ["record", "digest"],
            ["record", "digest"]
          ) : void 0;
          const settleRecord = settleObj ? r.string(settleObj["record"], `${path}.settle.record`, 200) : void 0;
          const settleDigest = settleObj ? r.string(settleObj["digest"], `${path}.settle.digest`, 64) : void 0;
          if (settleDigest !== void 0 && !HEX642.test(settleDigest))
            r.refuse(
              `${path}.settle.digest`,
              "is not a SHA-256 in lower-case hex"
            );
          const receipt = "receipt" in e ? r.string(e["receipt"], `${path}.receipt`, 160) : void 0;
          if (receipt !== void 0 && !FILE_HTML.test(receipt))
            r.refuse(`${path}.receipt`, "is not a plain .html file name");
          extras.set(id, {
            at: `input:/deals/${seg(id)}`,
            item: "item" in e ? r.string(e["item"], `${path}.item`, 300) : void 0,
            amount: "amount" in e ? readAmount(
              r,
              e["amount"],
              `${path}.amount`,
              `input:/deals/${seg(id)}/amount`
            ) : void 0,
            recorded: "recorded" in e ? readSlot(
              r,
              e["recorded"],
              `${path}.recorded`,
              false,
              false,
              `/deals/${seg(id)}/recorded`
            ) : void 0,
            witness: "time_stamped" in e ? readSlot(
              r,
              e["time_stamped"],
              `${path}.time_stamped`,
              true,
              false,
              `/deals/${seg(id)}/time_stamped`
            ) : void 0,
            countersigned: "countersigned" in e ? readSlot(
              r,
              e["countersigned"],
              `${path}.countersigned`,
              true,
              false,
              `/deals/${seg(id)}/countersigned`
            ) : void 0,
            receipt,
            settle: settleRecord !== void 0 && settleDigest !== void 0 ? { record: settleRecord, digest: settleDigest } : void 0
          });
        }
    }
    if (obj && sample !== void 0 && sampleSplit && (sample > obj.outcomes.of || sampleSplit.held > obj.outcomes.held || sampleSplit.didNotHold > obj.outcomes.didNotHold || sampleSplit.undecided > obj.outcomes.undecided))
      r.refuse("input.sample_outcomes", "is more than the card counts");
    if (r.reasons.length > 0 || !obj || reader === "owner" && name === void 0)
      return {
        ok: false,
        reasons: r.reasons.length > 0 ? r.reasons : ["input: no card"]
      };
    const parts = drawCardParts({
      v3: true,
      owner: reader === "owner",
      words,
      name,
      listedName,
      listedKey,
      obj,
      extras,
      sample,
      sampleSplit,
      failed: verdict !== "VALID",
      machine: {
        text: text ?? "",
        file: file ?? "",
        verdict: verdict ?? "",
        digest: digest ?? "",
        proof,
        witnessBy,
        witnessAt,
        built
      }
    });
    const owner = reader === "owner";
    const tree = el(
      "section",
      {
        class: "cv-history cvh-card",
        "data-history": "view",
        "data-kind": "deal",
        "data-surface": surface,
        "data-perspective": owner ? "yours" : "theirs",
        "data-verdict": parts.failed ? "failed" : "pass",
        // The card page wears the owner page's look (#713 step 8b): paper, one column, the outcome as a centred card.
        "data-layout": "card"
      },
      // The v3 header row: the title on the left, the copy line (tag, SHARED chip, as-of) on the right.
      el(
        "div",
        { class: "cvh-top", "data-surface": "header" },
        parts.header,
        parts.asOfBar
      ),
      // The shared order (#448): verdict (the hero), facts (the deals), trust (one line, then what this does not
      // show), then the one Technical details disclosure, and the footer. The tiles and badges follow the verdict
      // (#556 H1).
      el(
        "div",
        { class: "cvh-main" },
        // The outcome card (8a's): the seal above the count line, then the tiles and the stamps inside the same card.
        el(
          "section",
          { class: "cvh-outcome" },
          parts.mood !== "" ? sealSvg(parts.mood, 96) : null,
          // The seal's words: shown on a card someone was sent, so a sighted buyer reads "Didn't go as agreed" too, not
          // only the red count (#910); the holder's own card keeps them for screen readers, as its deals page does.
          parts.moodWords !== null ? el(
            "p",
            owner ? { class: "cvh-sr" } : { class: "cvh-mood-words", "data-history": "outcome-words" },
            parts.moodWords
          ) : null,
          parts.hero,
          parts.tiles,
          parts.badges !== null ? el("p", { class: "cvh-backed" }, parts.backedBy) : null,
          parts.badges
        ),
        parts.rows,
        ...parts.checks !== null ? [parts.checks] : [parts.trust, parts.notProven]
      ),
      el(
        "div",
        { class: "cvh-wide" },
        parts.checks !== null ? null : parts.technical,
        parts.footer
      )
    );
    return { ok: true, tree };
  }
  function drawCardParts(f) {
    const { owner, words, name, obj, extras, sample, failed } = f;
    const sampleN = sample ?? 0;
    const unsplit = sampleN > 0 && f.sampleSplit === void 0;
    const real = f.sampleSplit ? {
      of: obj.outcomes.of - sampleN,
      held: obj.outcomes.held - f.sampleSplit.held,
      didNotHold: obj.outcomes.didNotHold - f.sampleSplit.didNotHold,
      undecided: obj.outcomes.undecided - f.sampleSplit.undecided
    } : obj.outcomes;
    const m = f.machine;
    const mod = f.module;
    const proof = m?.proof ?? {};
    const witnessBy = m?.witnessBy;
    const witnessAt = m?.witnessAt;
    const digest = m?.digest;
    const verdict = m?.verdict;
    const file = m?.file;
    const nameV = name === void 0 ? "" : inputText("/holder/name", name);
    const cnt = (k, n) => {
      const text = grouped(String(n));
      const ref = obj.refs?.[k];
      if (ref === void 0) return text;
      if (f.sampleSplit === void 0)
        return markedDerived("grouped", [ref], text);
      const sub = k === "of" ? "input:/sample" : `input:/sample_outcomes/${k === "didNotHold" ? "did_not_hold" : k}`;
      return markedDerived("grouped_minus", [ref, sub], text);
    };
    const shopV = (k, n) => {
      const ref = obj.refs?.[k];
      return ref === void 0 ? grouped(String(n)) : markedDerived("grouped", [ref], grouped(String(n)));
    };
    const slotNum = (s, which) => s.src === void 0 || s.through === void 0 ? String(s.through?.[which]) : inputText(
      `${s.src.slice("input:".length)}/through/${which}`,
      String(s.through[which])
    );
    const slotBy = (s) => s?.by === void 0 ? "" : s.src === void 0 ? s.by : inputText(`${s.src.slice("input:".length)}/by`, s.by);
    const keyV = (key) => mod === void 0 && obj.refs?.["keyId"] !== void 0 && key === obj.keyId ? markedDerived("short8_4", [obj.refs["keyId"]], short(key)) : short(key);
    const amountV = (a) => a.at === void 0 ? amountText(a) : markedDerived("amount", [a.at], amountText(a));
    const say = (key, values = {}, ptr, when) => {
      const t = words[key] ?? BASE[key];
      if (t === void 0) throw new Error(`history-view: no words for ${key}`);
      return markedWord(key, t, values, PLACEHOLDER, when, ptr);
    };
    const plural = (key, n, values = {}, nText = grouped(String(n))) => say(`${key}.${n === 1 ? "one" : "other"}`, {
      n: nText,
      ...values
    });
    const short = (id) => id.length > 16 ? `${id.slice(0, 8)}\u2026${id.slice(-4)}` : id;
    const time2 = (t) => el(
      "time",
      { datetime: new Date(t.ms).toISOString(), "data-time": "minute" },
      minuteOf(t)
    );
    const sig = m ? (m.proof["producer_signatures"] ?? "absent") === "pass" ? "pass" : m.proof["producer_signatures"] === "fail" ? "fail" : "absent" : mod?.signature.status === "PASS" ? "pass" : mod?.signature.status === "FAIL" ? "fail" : mod?.signature.status === "NOT_PRESENT" ? "none" : "absent";
    const signerKey = mod?.signature.status === "PASS" && mod.signature.key !== null ? mod.signature.key : obj.keyId;
    const namesListing = sig === "pass" && f.listedName !== void 0 && // One key in either hex case: a card may carry its key_id in upper case and still verify.
    f.listedKey === signerKey.toLowerCase();
    const download = m ? el(
      "a",
      {
        class: "cvh-button",
        href: `data:application/json;charset=utf-8,${encodeURIComponent(m.text)}`,
        download: m.file,
        "data-history": "download"
      },
      say(owner ? "card.download.private" : "card.download")
    ) : null;
    const header = !m ? null : el(
      "header",
      { class: "cvh-header", "data-history": "header" },
      el(
        "h1",
        { class: "cvh-title" },
        name !== void 0 ? say("card.title.named", { name: nameV }) : (
          // #923 (Sherlock2, u705): a listing's name, said to be the listing's and not checked; with no
          // name of the reader's own, a card whose signature check failed keeps "History card", so a forged card
          // never gets a listing's name.
          f.listedName !== void 0 && !owner && sig !== "fail" ? say("card.title.listed", {
            name: inputText("/holder/listed_name", f.listedName)
          }) : say(owner ? "card.title" : "card.module.title")
        )
      ),
      el(
        "p",
        { class: "cvh-tags" },
        el(
          "span",
          { class: "cvh-tag", "data-audience": owner ? "private" : "shared" },
          say(owner ? "card.tag.private" : "card.tag.shared")
        ),
        // A card someone was sent with no name to give (the sealed card names no one; a name comes only from the reader's own
        // record) says whose key signed it, "Signed by" only where the signature check passed (#707).
        !owner && name === void 0 && signerKey !== "" ? el(
          "span",
          {
            // The line that carries a listing's name (up to 200 characters, maybe no space) also takes the
            // existing small slate rule that wraps anywhere, so the stylesheet and its pin stay as they are.
            class: namesListing ? "cvh-signer cvh-seller-site" : "cvh-signer",
            "data-history": "signer"
          },
          namesListing ? say(
            "card.module.signer.listed",
            {
              key: keyV(signerKey),
              name: inputText("/holder/listed_name", f.listedName)
            },
            void 0,
            "input:/holder/listed_key"
          ) : say(
            sig === "pass" ? "card.module.signer" : "card.module.signer.named",
            { key: keyV(signerKey) }
          )
        ) : null,
        // A card someone was sent also wears the round SHARED stamp (#481).
        owner ? null : el(
          "span",
          { class: "cvh-shared-stamp", "data-stamp": "shared" },
          say("card.stamp.shared")
        ),
        download
      )
    );
    const disputesLine = () => {
      const d = obj.disputesReceived;
      if (owner || d === void 0 || d.of === 0) return null;
      const attrs = {
        class: "cvh-hero-note",
        "data-history": "disputes-received"
      };
      if (unsplit) return el("p", attrs, say("card.disputes.sample_unsplit"));
      const num = (k, n) => {
        const ref = obj.refs?.[`dr:${k}`];
        const text = grouped(String(n));
        return ref === void 0 ? text : markedDerived("grouped", [ref], text);
      };
      const named = (k) => name === void 0 ? `${k}.unnamed` : k;
      return el(
        "p",
        attrs,
        say("card.disputes.received", { n: num("of", d.of) }) + DISPUTE_OUTCOMES2.filter((k) => d[k] > 0).map(
          (k) => say(
            k === "against" || k === "for" ? named(`card.disputes.${k}`) : `card.disputes.${k}`,
            { n: num(k, d[k]), name: nameV }
          )
        ).join(say("card.disputes.sep")) + say("card.disputes.end")
      );
    };
    const oc = real;
    const counts2 = unsplit ? say("card.counts.sample_unsplit") : oc.of === 0 ? say(
      obj.shopPreauth === void 0 ? "card.counts.none" : "card.counts.none.v5"
    ) : plural(
      obj.shopPreauth === void 0 ? "card.counts" : "card.counts.v5",
      oc.of,
      {},
      cnt("of", oc.of)
    ) + (oc.didNotHold === 0 && oc.undecided === 0 ? say(
      oc.of === 1 ? owner ? "card.counts.all.one" : "card.counts.all.one.theirs" : owner ? "card.counts.all" : "card.counts.all.theirs"
    ) : say(owner ? "card.counts.didnt" : "card.counts.didnt.theirs", {
      k: cnt("didNotHold", oc.didNotHold)
    }) + (oc.undecided > 0 ? say("card.counts.open", { u: cnt("undecided", oc.undecided) }) : ""));
    const heroLines = failed ? [
      el(
        "p",
        { class: "cvh-hero-line", "data-history": "top-line" },
        say(mod ? `card.module.${mod.state}` : "card.failed")
      ),
      ...mod?.state === "refused" ? [
        el(
          "ul",
          { class: "cvh-note", "data-history": "fails" },
          ...mod.fails.map(
            (p) => el("li", null, say(`card.module.property.${p}`))
          )
        )
      ] : []
    ] : [
      el(
        "p",
        {
          class: "cvh-hero-line",
          "data-history": "top-line",
          // The markup contract of the page checks (#556): the headline, its outcome in the issue's words, and,
          // only where rows are drawn to hold it against, its count of the rows the card counts (V9).
          "data-headline": "",
          "data-outcome": unsplit ? "not evaluable" : real.didNotHold > 0 ? "not met" : real.of > 0 && real.undecided === 0 ? "met" : "not evaluable",
          // A card whose entries do not recount to its own tally (the card's counts_recompute would fail) has no
          // count to hold against its rows, so none is marked.
          ...owner && sampleN === 0 && f.obj.deals !== void 0 && f.obj.deals.length > 0 && f.obj.deals.filter((d) => d.counted).length === real.of ? { "data-headline-count": String(real.of) } : {}
        },
        counts2
      ),
      el(
        "p",
        { class: "cvh-hero-note" },
        owner ? say("card.reported.owner") : name === void 0 ? say("card.reported.unnamed") : say("card.reported", { name: nameV })
      ),
      disputesLine(),
      // Under /5 (SH 14, Sherlock2 ops ed8b6bbf): the card's count of shop purchases beside the outcomes, shown at 0 too.
      // Hidden whenever the page sets sample deals apart: the figure is the whole card's, and says nothing of how many
      // of the samples were shop purchases, so it would sit beside a headline count of other deals.
      obj.shopPreauth === void 0 || sampleN > 0 ? null : el(
        "p",
        { class: "cvh-hero-note", "data-history": "shop-preauth" },
        say(owner ? "card.shop_preauth.v5.own" : "card.shop_preauth.v5", {
          n: shopV("shopCount", obj.shopPreauth.count),
          of: shopV("shopOf", obj.shopPreauth.of)
        })
      ),
      obj.waiting > 0 ? el(
        "p",
        { class: "cvh-hero-note" },
        plural(
          "card.waiting",
          obj.waiting,
          {},
          obj.refs?.["waiting"] === void 0 ? void 0 : markedDerived(
            "grouped",
            [obj.refs["waiting"]],
            grouped(String(obj.waiting))
          )
        )
      ) : null,
      mod !== void 0 && obj.asOf !== void 0 ? el(
        "p",
        { class: "cvh-hero-note" },
        say("card.as_of.before"),
        time2(obj.asOf),
        say("card.as_of.after")
      ) : null
    ];
    const asOfBar = m === void 0 || failed || obj.asOf === void 0 ? null : el(
      "p",
      { class: "cvh-asof", "data-history": "as-of" },
      say(owner ? "card.asof.owner" : "card.asof.shared"),
      " ",
      time2(obj.asOf),
      " \xB7 ",
      say("card.asof.newer")
    );
    const trustAnswers = () => {
      const oc2 = real;
      const say2 = dealing;
      const checkpoint = m ? proof["checkpoint"] : void 0;
      const sealedKey = checkpoint === "pass" ? "trust.rewritten.met" : checkpoint === "fail" ? "trust.rewritten.not_met" : "trust.rewritten.not_checked";
      const stamped = owner && m !== void 0 && proof["witnesses"] === "pass" && witnessAt !== void 0 && sealedKey === "trust.rewritten.met";
      const rewritten = stamped ? (() => {
        return withNode(
          say2(`${sealedKey}.time_stamped`, { at: "\0" }),
          "\0",
          time2(witnessAt)
        );
      })() : [say2(sealedKey)];
      const deals = obj.deals;
      const verified = m !== void 0 && ["producer_signatures", "graph_closure", "per_record_membership"].every(
        (c) => proof[c] === "pass"
      );
      const disagree = deals !== void 0 && deals.some((d) => d.terms?.some((t) => t.status === "in_disagreement"));
      const both = verified && deals !== void 0 && deals.length > 0 && deals.every((d) => d.bothHalves);
      const signaturePass = m ? proof["producer_signatures"] === "pass" : mod?.signature.status === "PASS";
      const unsigned = !m && mod?.signature.status === "NOT_PRESENT";
      return {
        rewritten: {
          state: sealedKey === "trust.rewritten.not_met" ? "not_met" : sealedKey === "trust.rewritten.met" ? "met" : "neutral",
          text: rewritten
        },
        same_story: disagree ? { state: "not_met", text: [say2("trust.same_story.not_met")] } : {
          state: both ? "met" : "neutral",
          text: [
            say2(
              both ? "trust.same_story.met" : "trust.same_story.not_checked"
            )
          ]
        },
        as_offered: unsplit ? { state: "neutral", text: [say("card.trust.as_offered.sample")] } : oc2.didNotHold > 0 ? {
          state: "not_met",
          // The count of deals that didn't hold, in Steven's phrase (u711, #913).
          text: [
            say2(
              oc2.didNotHold === 1 ? "trust.as_offered.not_met.one" : "trust.as_offered.not_met",
              { k: cnt("didNotHold", oc2.didNotHold) }
            )
          ]
        } : oc2.undecided > 0 ? { state: "neutral", text: [say2("trust.as_offered.open")] } : oc2.of === 0 ? (
          // An empty tally says no term came due only when nothing was left out of it: deals still waiting
          // for a time-stamp are not counted, and may have had terms fall due.
          obj.waiting > 0 ? { state: "neutral", text: [say2("trust.as_offered.open")] } : {
            state: "neutral",
            text: [say2("trust.as_offered.none_due")]
          }
        ) : {
          state: "met",
          text: [
            say2(
              oc2.of === 1 ? "trust.as_offered.met.one" : "trust.as_offered.met"
            )
          ]
        },
        stands_behind: {
          state: "neutral",
          text: [
            say2(
              signaturePass ? owner ? "trust.stands_behind.not_met.owner" : "trust.stands_behind.not_met" : unsigned ? "trust.stands_behind.unsigned" : "trust.stands_behind.signature_not_checked"
            )
          ]
        }
      };
    };
    const answers = failed ? void 0 : trustAnswers();
    const trustLine = answers === void 0 ? null : el(
      "div",
      { class: "cvh-trust-block", "data-section": "trust" },
      el("h2", null, say("card.trust.heading")),
      el(
        "p",
        { class: "cvh-hero-note cvh-trust", "data-history": "trust" },
        ...DEALING_WORDING.trust.flatMap((q, i) => {
          const a = answers[q];
          return [
            ...i > 0 ? [" \xB7 "] : [],
            el(
              "span",
              { "data-trust": q, "data-trust-state": a.state },
              ...a.text
            )
          ];
        })
      ),
      // The one gloss on "Sealed" and "Checkpointed", under the line (Sherlock2, ops a556a39b).
      el(
        "p",
        { class: "cvh-note", "data-history": "trust-gloss" },
        dealing("trust.rewritten.gloss")
      )
    );
    const trustWarnings = answers === void 0 ? [] : DEALING_WORDING.trust.flatMap((q) => {
      const a = answers[q];
      if (a.state !== "not_met") return [];
      if (!a.text.every((t) => typeof t === "string"))
        throw new Error(`history-view: ${q} not_met holds a node`);
      return [
        el(
          "p",
          { class: "cvh-hero-note", "data-warning": q },
          dealing("trust.warning", { answer: a.text.join("") })
        )
      ];
    });
    const tile = (k, n, label) => el(
      "li",
      { class: "cvh-tile", "data-tile": k },
      el("span", { class: "cvh-tile-n" }, n),
      el("span", { class: "cvh-tile-label" }, label)
    );
    const tiles = failed || m === void 0 ? null : el(
      "ul",
      { class: "cvh-tiles", "data-history": "tiles" },
      ...unsplit ? [] : [
        ["counted", "of", real.of],
        ["held", "held", real.held],
        ["did_not_hold", "didNotHold", real.didNotHold],
        ["undecided", "undecided", real.undecided]
      ].map(
        ([k, c, n]) => tile(
          k,
          cnt(c, n),
          // "1 Deal counted", never "1 Deals counted" (#911); the other tiles name an outcome, not a noun.
          say(
            k === "counted" && n === 1 ? "card.tile.counted.one" : `card.tile.${k}`
          )
        )
      ),
      sampleN > 0 ? tile(
        "sample",
        inputDerived("grouped", ["/sample"], grouped(String(sampleN))),
        // #901 (Sherlock2, u705): "not counted above" only where counts are shown above.
        plural(
          unsplit ? "card.tile.sample.unsplit" : "card.tile.sample",
          sampleN,
          {},
          inputDerived(
            "grouped",
            ["/sample"],
            grouped(String(sampleN))
          )
        )
      ) : null
    );
    const badgeChecks = (() => {
      const sigChecks = [
        "producer_signatures",
        "graph_closure",
        "per_record_membership"
      ].map((c) => proof[c]);
      const dl = obj.deals;
      return {
        signed: m === void 0 ? "absent" : sigChecks.includes("fail") ? "fail" : sigChecks.every((c) => c === "pass") && dl !== void 0 && dl.length > 0 && dl.every((d) => d.bothHalves) ? "reported" : "absent",
        witnessed: proof["witnesses"] === "pass" ? "reported" : proof["witnesses"] === "fail" ? "fail" : "absent",
        // The verifier has no countersign check, so a countersignature the copy carries is the copy's own say-so: the
        // badge and its check row read "reported" (source: this copy) when any deal carries one, "failed" when a
        // carried one failed, and the deal rows keep each deal's own state (#631).
        countersigned: [...extras.values()].some(
          (e) => e.countersigned?.state === "failed"
        ) ? "fail" : [...extras.values()].some((e) => e.countersigned?.state === "passed") ? "reported" : "absent"
      };
    })();
    const badges = answers === void 0 || m === void 0 ? null : el(
      "ul",
      { class: "cvh-badges", "data-history": "badges" },
      ...["signed", "witnessed", "countersigned"].map((k) => [k, badgeChecks[k]]).map(([k, c]) => [k, c === "absent" ? "not_checked" : c]).map(
        ([k, st], i, all) => el(
          "li",
          {
            // The line between stamps is solid only while every stamp so far is reached (a card stamp is at most reported), as on the
            // receipt and the owner page (#713 step 3, 8a); the name and the state word are their own lines.
            class: "cvh-badge-item" + (i > 0 && all.slice(0, i + 1).every(([, x]) => x === "reported") ? " cvh-badge-joined" : ""),
            "data-badge": k,
            "data-state": STATE_WORD[st] ?? "not-checked"
          },
          el("span", { class: "cvh-stamp-name" }, say(`card.badge.${k}`)),
          " ",
          el(
            "span",
            { class: "cvh-stamp-state" },
            // v3 stamps carry one short state word under the name (the kestrel/maya targets); the legend and the
            // Checks rows keep the full words.
            say(
              f.v3 ? `card.stamp.state.${st}` : `card.badge.state.${st}`
            )
          )
        )
      )
    );
    const hero = el(
      "section",
      { class: "cvh-hero", "data-history": "hero" },
      ...heroLines,
      ...trustWarnings
    );
    let rowList = null;
    if (owner && !failed && obj.deals !== void 0 && obj.deals.length > 0) {
      const sorted = [...obj.deals].sort(
        (a, b) => b.agreed.ms - a.agreed.ms || (a.id < b.id ? -1 : a.id > b.id ? 1 : 0)
      );
      const stamp = (nameKey, state, line, reportOnly = false) => roundStamp(
        say(nameKey),
        state,
        // A pass this page read from the card's own say-so, not one it checked,
        // is a ring marked "reported", never a filled disc (#481, section 3).
        state === "filled" && reportOnly ? "reported" : state === "filled" || state === "partial" || state === "failed" ? state : "open",
        line,
        // Said for a ring whose pass is the copy's own say-so, whatever it covers (a part of the steps too).
        reportOnly ? say("card.stamp.reported") : void 0
      );
      const slotState = (s) => s === void 0 || s.state === "not_checked" ? "not_checked" : s.state === "passed" ? s.through !== void 0 && s.through.k < s.through.n ? "partial" : "filled" : s.state === "failed" ? "failed" : "open";
      const items = sorted.map((d) => {
        const x = extras.get(d.id);
        const title = say(
          d.role === "bought" ? "card.row.bought" : "card.row.sold",
          {},
          void 0,
          d.at === void 0 ? void 0 : `${d.at}/role`
        );
        let line;
        let mood2 = "";
        const t = d.terms;
        if (t !== void 0 && t.length > 0) {
          const ruled = t.find(
            (x2) => x2.status === "ruled" && x2.value === "not_met"
          );
          if (ruled) {
            mood2 = "not_as_agreed";
            line = say("card.row.ruled", {
              term: say(ruled.holder ? "card.term.yours" : "card.term.theirs")
            });
            if (ruled.remedy === "made" || ruled.remedy === "due" || ruled.remedy === "not_honoured")
              line += say(`card.row.remedy.${ruled.remedy}`);
          } else if (t.some((x2) => x2.status === "in_dispute"))
            line = say(
              "card.row.in_dispute",
              {},
              void 0,
              d.at === void 0 ? void 0 : `${d.at}/rows`
            );
          else if (t.some((x2) => x2.status === "in_disagreement"))
            line = say(
              "card.row.in_disagreement",
              {},
              void 0,
              d.at === void 0 ? void 0 : `${d.at}/rows`
            );
          else if (t.some(
            (x2) => x2.value === "not_met" && (x2.status === "agreed" || x2.status === "agreed_so_far" || x2.status === "uncontested")
          )) {
            const stated = t.find(
              (x2) => x2.value === "not_met" && (x2.status === "agreed" || x2.status === "agreed_so_far" || x2.status === "uncontested")
            );
            line = say("card.row.not_met", {
              term: say(stated?.holder ? "card.term.yours" : "card.term.theirs")
            });
            if (stated?.remedy === "made") line += say("card.row.remedy.made");
          } else if (t.every((x2) => x2.status === "agreed" && x2.value === "met")) {
            if (x?.settle !== void 0) mood2 = "done";
            line = say(
              "card.row.went",
              {},
              void 0,
              d.at === void 0 ? void 0 : `${d.at}/rows`
            );
          } else if (t.every(
            (x2) => (x2.status === "agreed" || x2.status === "uncontested" || x2.status === "ruled") && x2.value === "met"
          ))
            line = say(
              "card.row.went.final",
              {},
              void 0,
              d.at === void 0 ? void 0 : `${d.at}/rows`
            );
          else if (t.every((x2) => x2.status === "not_due"))
            line = say(
              "card.row.not_due",
              {},
              void 0,
              d.at === void 0 ? void 0 : `${d.at}/rows`
            );
          else if (t.every((x2) => x2.status === "not_reached"))
            line = say(
              "card.row.not_reached",
              {},
              void 0,
              d.at === void 0 ? void 0 : `${d.at}/rows`
            );
          else {
            const has2 = (st) => t.some((x2) => x2.status === st);
            line = say(
              has2("waiting") ? "card.row.open.waiting" : has2("agreed_so_far") ? "card.row.open.contest" : has2("no_statement") ? "card.row.open.no_statement" : has2("not_due") ? "card.row.open.not_due" : has2("not_reached") ? "card.row.open.not_reached" : "card.row.outcome.undecided"
            );
          }
        } else {
          line = say(
            d.outcome === "held" ? "card.row.outcome.held" : d.outcome === "did_not_hold" ? "card.row.outcome.did_not_hold" : "card.row.outcome.undecided",
            {},
            d.outcome !== void 0 && d.at !== void 0 ? `${d.at}/outcome` : void 0
          );
        }
        const amount = x?.amount ?? d.amount;
        const facts = [];
        const exact = x?.amount !== void 0 || d.terms === void 0;
        if (amount !== void 0 && (exact || amount.value !== "0"))
          facts.push(
            exact ? amountV(amount) : say("card.row.amount.band", { amount: amountV(amount) }),
            " \xB7 "
          );
        facts.push(say("card.row.agreed"), " ", time2(d.agreed));
        const sides = { yours: 0, theirs: 0 };
        const many = (holder) => (t ?? []).filter((x2) => x2.holder === holder).length > 1;
        const label = (holder) => {
          const side = holder ? "yours" : "theirs";
          sides[side] += 1;
          return many(holder) ? say(`card.term.${side}.label.n`, {
            n: d.at === void 0 ? String(sides[side]) : markedDerived("nth", [`${d.at}/rows`], String(sides[side]))
          }) : say(`card.term.${side}.label`);
        };
        const termLine = t !== void 0 && t.length > 0 ? [...t].sort((a, b) => a.holder === b.holder ? 0 : a.holder ? -1 : 1).map((x2) => {
          const side = label(x2.holder);
          if (x2.status === "waiting" && x2.value !== void 0)
            return `${side}: ${say(`card.status.waiting.${x2.value}`)}`;
          return `${side}: ${say(
            x2.value === "not_met" && x2.status !== "ruled" && BASE[`card.status.${x2.status}.not_met`] !== void 0 ? `card.status.${x2.status}.not_met` : `card.status.${x2.status}`
          )}${x2.status === "ruled" && x2.value !== void 0 ? say(`card.status.ruled.${x2.value}`) : ""}`;
        }).join("; ") : null;
        const part = (key, s) => s?.through !== void 0 && s.at !== void 0 ? [
          say(
            key,
            { k: slotNum(s, "k"), n: slotNum(s, "n") },
            void 0,
            s.src
          ),
          " \xB7 ",
          time2(s.at)
        ] : [];
        const halfVerified = m !== void 0 && ["producer_signatures", "graph_closure", "per_record_membership"].every(
          (c) => proof[c] === "pass"
        );
        const bothState = !halfVerified ? "not_checked" : d.bothHalves ? "filled" : "open";
        const bothLine = [say(`card.stamp.both_sides.${bothState}`)];
        const ts = x?.witness;
        const tsState = slotState(ts);
        const tsLine = tsState === "partial" ? [slotBy(ts), " \xB7 ", ...part("card.stamp.time_stamped.partial", ts)] : tsState === "filled" && ts?.at ? [slotBy(ts), " \xB7 ", time2(ts.at)] : [
          say(
            `card.stamp.time_stamped.${tsState}`,
            {},
            void 0,
            `input:/deals/${seg(d.id)}/time_stamped`
          )
        ];
        const cs = x?.countersigned;
        const csState = slotState(cs);
        const csLine = csState === "partial" ? [
          say("card.stamp.countersigned.by", {
            signer: slotBy(cs)
          }),
          " \xB7 ",
          ...part("card.stamp.countersigned.partial", cs)
        ] : csState === "filled" && cs?.at ? [
          say("card.stamp.countersigned.by", {
            signer: slotBy(cs)
          }),
          " \xB7 ",
          time2(cs.at),
          say("card.stamp.countersigned.clock")
        ] : [
          say(
            `card.stamp.countersigned.${csState}`,
            {},
            void 0,
            `input:/deals/${seg(d.id)}/countersigned`
          )
        ];
        return el(
          "li",
          {
            class: "cvh-row",
            "data-history": "row",
            "data-deal-state": mood2 === "" ? "plain" : mood2,
            "data-row": "",
            // A deal the card does not count (outside its window, left out) is marked and says so (V9).
            ...d.counted ? {} : { "data-sample": "" }
          },
          d.counted ? null : el(
            "p",
            { class: "cvh-row-detail", "data-history": "not-counted" },
            say(
              obj.shopPreauth === void 0 ? "card.row.not_counted" : "card.row.not_counted.v5"
            )
          ),
          el(
            "div",
            { class: "cvh-row-head" },
            mood2 !== "" ? sealSvg(mood2) : null,
            el(
              "div",
              null,
              el("p", { class: "cvh-row-title" }, title),
              x?.item !== void 0 ? el(
                "p",
                { class: "cvh-row-item" },
                x.at === void 0 ? x.item : markedDerived("text", [`${x.at}/item`], x.item)
              ) : null,
              el(
                "p",
                { class: "cvh-row-line", "data-history": "row-line" },
                line
              ),
              mood2 !== "" ? el("p", { class: "cvh-sr" }, say(`card.seal.${mood2}`)) : null
            )
          ),
          el("p", { class: "cvh-row-detail" }, ...facts),
          termLine !== null ? el("p", { class: "cvh-row-detail" }, termLine) : null,
          // A module page has nothing to fill a row's stamps with (the
          // holder's book is not in the bundle), so it draws none and keeps
          // the words for the other side's half.
          mod && d.bothHalves ? el(
            "p",
            { class: "cvh-row-detail", "data-history": "both-halves" },
            say("card.row.both_halves")
          ) : null,
          mod ? null : el(
            "ul",
            { class: "cvh-stamps" },
            stamp("card.stamp.both_sides", bothState, bothLine, true),
            stamp("card.stamp.time_stamped", tsState, tsLine),
            stamp("card.stamp.countersigned", csState, csLine, true)
          ),
          x?.receipt !== void 0 ? el(
            "p",
            null,
            el(
              "a",
              {
                class: "cvh-link",
                href: x.receipt,
                "data-history": "receipt"
              },
              say("card.row.receipt")
            )
          ) : null
        );
      });
      rowList = el(
        "section",
        { class: "cvh-rows-block" },
        el("h2", null, say("card.rows.heading")),
        el("ol", { class: "cvh-rows", "data-history": "rows" }, ...items)
      );
    }
    const signed = el(
      "section",
      { class: "cvh-panel", "data-history": "signed" },
      el("h2", null, say("card.signed.heading")),
      el(
        "p",
        null,
        // "Signed by" only when the signature check passed; otherwise the page
        // names the signer the card claims. The signature proves the key, not
        // the name: the name stays a label.
        say(
          (sig === "pass" ? "card.signed.by" : "card.signed.claimed") + (owner ? ".owner" : name === void 0 ? ".unnamed" : ""),
          name === void 0 ? { key: keyV(signerKey) } : { name: nameV, key: keyV(signerKey) }
        ),
        ...obj.signedAt !== void 0 ? [" \xB7 ", time2(obj.signedAt)] : []
      ),
      // What the signature shows is said only when the check passed.
      el(
        "p",
        {
          class: "cvh-note",
          "data-signature": m ? m.proof["producer_signatures"] ?? "absent" : mod?.signature.status ?? "NOT_CHECKED"
        },
        say(
          sig === "pass" ? "card.signed.note" : m ? sig === "fail" ? "card.signed.failed" : "card.signed.unchecked" : sig === "none" ? "card.module.signed.none" : "card.module.signed.unchecked"
        )
      )
    );
    const statuses = PROOF_CHECKS.map((c) => proof[c]);
    const lede = failed ? "card.proof.lede.failed" : statuses.some((s) => s === "fail") || proof["witnesses"] === "fail" ? "card.proof.lede.failed" : statuses.every((s) => s === "pass") ? "card.proof.lede.passed" : "card.proof.lede.partial";
    const proofRow = (code, status2, label, row = {
      id: code,
      by: "capsulectl"
    }) => el(
      "li",
      {
        class: "cvh-proof-row",
        "data-check": code,
        "data-check-status": status2,
        "data-trust-row": row.id,
        "data-state": STATE_WORD[status2] ?? "not-checked",
        "data-by": row.by
      },
      el(
        "span",
        { class: "cvh-mark", "data-status": status2 },
        STATE_MARK[STATE_WORD[status2] ?? "not-checked"] ?? "\u25CB"
      ),
      el(
        "span",
        null,
        // A reason begins with the state words itself (Sherlock2, #631), so the status line is not said twice.
        row.reason === void 0 ? el(
          "span",
          { class: "cvh-sr" },
          // A countersignature is read from the copy; the verifier did not report it.
          `${say(`card.proof.status.${status2 === "reported" && row.by === "copy" ? "reported_copy" : status2}`)}: `
        ) : null,
        el("span", null, ...label),
        row.reason === void 0 ? null : el("span", null, row.reason),
        " ",
        el(
          "code",
          { class: "cvh-code" },
          m === void 0 ? code.replace(/_/gu, " ") : markedDerived(
            "checkcode",
            ["input:/machine/verify/checks"],
            code.replace(/_/gu, " ")
          )
        )
      )
    );
    const reasonOf = (k, verifierRan) => {
      if (badgeChecks[k] !== "absent") return void 0;
      if (!verifierRan) return say("card.proof.reason.withheld");
      if (k === "signed") {
        const deals = obj.deals ?? [];
        const without = deals.filter((d) => !d.bothHalves).length;
        return without === deals.length ? say("card.proof.reason.signed") : plural(
          "card.proof.reason.signed_some",
          without,
          {
            total: markedDerived(
              "len",
              [obj.refs?.["deals"] ?? ""],
              String(deals.length)
            )
          },
          markedDerived(
            "bothhalves_without",
            [obj.refs?.["deals"] ?? ""],
            grouped(String(without))
          )
        );
      }
      return [...extras.values()].every(
        (e) => e.countersigned === void 0 || e.countersigned.state === "none"
      ) ? say("card.proof.reason.countersigned") : say("card.proof.reason.countersigned_unchecked");
    };
    const badgeRows = ["signed", "countersigned"].map((k) => {
      const verifierRan = k !== "signed" || ["producer_signatures", "graph_closure", "per_record_membership"].every(
        (c) => proof[c] === "pass"
      );
      const reason = reasonOf(k, verifierRan);
      return proofRow(
        `badge_${k}`,
        badgeChecks[k],
        [say(`card.proof.badge.${k}`)],
        {
          id: k,
          by: k === "countersigned" && badgeChecks[k] !== "absent" ? "copy" : "capsulectl",
          ...reason === void 0 ? {} : { reason }
        }
      );
    });
    const witnessStatus = proof["witnesses"] ?? "absent";
    const proofRows = [
      // capsulectl verify ran these and this page re-checks none of them, so a pass is drawn as reported, never
      // passed (#631, #556 V12): the same rule the witnesses row and the badges follow.
      ...PROOF_CHECKS.map(
        (c) => proofRow(c, proof[c] === "pass" ? "reported" : proof[c] ?? "absent", [
          say(`card.proof.${c}`)
        ])
      ),
      proofRow(
        "witnesses",
        // The row reads as the badge does (V6): capsulectl's pass is "reported", never "passed", on this page.
        badgeChecks.witnessed === "reported" ? "reported" : witnessStatus,
        witnessStatus === "pass" && witnessAt !== void 0 ? [
          say("card.proof.witness.filled", {
            witness: inputText("/machine/verify/witness/by", witnessBy ?? "")
          }),
          " ",
          time2(witnessAt)
        ] : [
          say(
            witnessStatus === "fail" ? "card.proof.witness.failed" : "card.proof.witness.open"
          )
        ],
        {
          id: "witnessed",
          by: "capsulectl",
          ...witnessStatus === "pass" || witnessStatus === "fail" ? {} : {
            // A stamp the copy carries on a deal but the verifier did not check is not a copy with no stamp.
            reason: [...extras.values()].some(
              (e) => e.witness !== void 0 && e.witness.state !== "none"
            ) ? say("card.proof.reason.withheld") : say("card.proof.reason.witnessed")
          }
        }
      ),
      ...badgeRows
    ];
    const ranLists = [
      el(
        "ul",
        { "data-checks": "capsulectl", hidden: "" },
        ...[...PROOF_CHECKS, "witnesses"].map(
          (c) => el("li", {
            "data-check": `capsulectl-${c === "witnesses" ? "witnessed" : c}`,
            "data-check-status": proof[c] ?? "absent"
          })
        )
      )
    ];
    const command = `capsulectl verify --bundle ${file ?? ""}`;
    const callerProof = el(
      "section",
      { class: "cvh-panel", "data-history": "proof" },
      el("h2", null, say("card.proof.heading")),
      el(
        "p",
        { class: "cvh-note", "data-proof": lede.split(".").pop() ?? "" },
        say(lede)
      ),
      el("ul", { class: "cvh-proof-list" }, ...proofRows),
      ...ranLists,
      el(
        "div",
        { class: "cvh-check", "data-history": "check" },
        el("p", { class: "cvh-check-title" }, say("card.check.title")),
        el("p", { class: "cvh-note" }, say("card.check.download")),
        el(
          "pre",
          { class: "cvh-command" },
          el(
            "code",
            { "data-verify-command": "download" },
            m === void 0 ? command : markedDerived("verifycmd", ["input:/machine/file"], command)
          )
        ),
        el(
          "p",
          { class: "cvh-note", "data-expect": digest ?? "" },
          say("card.check.expect", {
            verdict: inputText("/machine/verify/verdict", verdict ?? ""),
            fingerprint: inputDerived(
              "short8_4",
              ["/machine/verify/bundle_digest"],
              short(digest ?? "")
            )
          })
        )
      )
    );
    const proofPanel = mod ? moduleChecks(mod, say, time2) : callerProof;
    const notProven = el(
      "section",
      { class: "cvh-panel cvh-callout", "data-history": "does-not-show" },
      el("h2", null, dealing("layer.caveats")),
      el(
        "ul",
        null,
        el(
          "li",
          null,
          owner ? say("card.not_proven.true.owner") : name === void 0 ? (
            // "Only that its holder signed" only when this page checked the signature.
            say(
              sig === "pass" ? "card.not_proven.true.unnamed" : sig === "none" ? "card.module.not_proven.true.unsigned.none" : "card.module.not_proven.true.unsigned"
            )
          ) : say("card.not_proven.true", { name: nameV })
        ),
        el(
          "li",
          null,
          owner ? say("card.not_proven.who.owner") : say(
            "card.not_proven.who",
            name === void 0 ? {} : { name: nameV }
          )
        ),
        el("li", null, say("card.not_proven.outside"))
      )
    );
    const technical = el(
      "details",
      { class: "cvh-technical", "data-history": "technical" },
      el("summary", null, dealing("layer.technical")),
      // The shared Technical details parts (#448): a card has no content or payment steps of its own, so its one part is
      // Checks: who signed it, capsulectl's (or the module page's own) answer per check, then the ids and hashes.
      el("h3", { class: "cvh-technical-part" }, dealing("technical.checks")),
      signed,
      proofPanel,
      el(
        "dl",
        null,
        el("dt", null, say("card.technical.card")),
        el(
          "dd",
          null,
          el(
            "code",
            null,
            obj.refs?.["derivation"] === void 0 ? obj.derivation : markedDerived("text", [obj.refs["derivation"]], obj.derivation)
          )
        ),
        el("dt", null, say("card.technical.key")),
        el(
          "dd",
          null,
          el(
            "code",
            null,
            obj.refs?.["keyId"] === void 0 ? obj.keyId : markedDerived("text", [obj.refs["keyId"]], obj.keyId)
          )
        ),
        ...m ? [
          el("dt", null, say("card.technical.digest")),
          el(
            "dd",
            null,
            el(
              "code",
              null,
              inputText("/machine/verify/bundle_digest", digest ?? "")
            )
          )
        ] : [],
        ...owner && obj.deals !== void 0 ? [
          el("dt", null, say("card.technical.deals")),
          el(
            "dd",
            null,
            ...obj.deals.map(
              (d) => el(
                "code",
                { class: "cvh-id" },
                d.at === void 0 ? d.id : markedDerived("text", [`${d.at}/deal`], d.id)
              )
            )
          )
        ] : []
      )
    );
    const footer = !m ? null : el(
      "footer",
      { class: "cvh-footer", "data-history": "footer" },
      el("p", { "data-history": "times" }, say("card.footer.utc")),
      el(
        "p",
        null,
        owner ? say("card.footer.private") : name === void 0 ? say("card.footer.shared.unnamed") : say("card.footer.shared", { name: nameV })
      ),
      el(
        "p",
        null,
        say("card.footer.built.before"),
        time2(m.built),
        say("card.footer.built.after")
      )
    );
    const checkRows = !f.v3 || answers === void 0 || m === void 0 ? [] : ["signed", "witnessed", "countersigned"].map((k) => {
      const c = badgeChecks[k];
      const st = c === "absent" ? "not_checked" : c;
      return {
        k,
        state: STATE_WORD[st] ?? "not-checked",
        row: el(
          "li",
          {
            "data-check-row": k,
            "data-state": STATE_WORD[st] ?? "not-checked"
          },
          el("span", { class: "cvh-trust-title" }, say(`card.badge.${k}`)),
          // The row's glyph is drawn on its left, so the state on the right is words alone (the v3 row form).
          el(
            "span",
            { class: "cvh-trust-sub" },
            say(`card.checkrow.state.${st}`)
          )
        )
      };
    });
    const checks = checkRows.length === 0 ? null : el(
      "section",
      {
        class: "cvh-trust-block cvh-checks",
        "data-section": "trust",
        "data-history": "checked"
      },
      el("h2", null, say("deals.checks.heading")),
      el(
        "p",
        { class: "cvh-ran", "data-history": "ran" },
        say("deals.checks.ran", {
          k: inputDerived(
            "checks:ran",
            [""],
            String(checkRows.filter((r) => r.state === "passed").length)
          ),
          n: inputDerived("checks:shown", [""], String(checkRows.length))
        })
      ),
      el(
        "p",
        { class: "cvh-legend", "data-history": "legend" },
        markedList(
          ["reported", "not_checked", "fail"].filter(
            (st) => checkRows.some((r) => r.state === (STATE_WORD[st] ?? ""))
          ).map((st) => say(`card.legend.${st}`)),
          " \xB7 "
        )
      ),
      // What "not checked here" means, said once for the rows above and every deal's stamps below (#601).
      checkRows.some((r) => r.state === "not-checked") || hasUncheckedStamp(rowList) ? el(
        "p",
        { class: "cvh-unchecked", "data-history": "unchecked-note" },
        say("unchecked.note")
      ) : null,
      el("ul", { class: "cvh-trust-rows" }, ...checkRows.map((r) => r.row)),
      // One short closing paragraph, as on the target; the trust line and its gloss move into Technical details.
      notProven,
      trustLine === null ? technical : {
        ...technical,
        children: [
          technical.children[0],
          trustLine,
          ...technical.children.slice(1)
        ]
      }
    );
    const mood = failed ? "not_as_agreed" : unsplit || real.of === 0 ? "" : real.didNotHold > 0 ? "not_as_agreed" : real.undecided > 0 ? "waiting" : "done";
    return {
      failed,
      header,
      asOfBar,
      tiles,
      badges,
      hero,
      rows: rowList,
      trust: trustLine,
      notProven,
      technical,
      footer,
      mood,
      moodWords: mood !== "" && !failed ? say(`deals.seal.${mood}`) : null,
      checks,
      backedBy: say("deals.backed")
    };
  }
  function moduleChecks(mod, say, time2) {
    const mark2 = (status2) => status2 === "PASS" ? "\u2713" : status2 === "FAIL" ? "\u2717" : "\u2013";
    const rows = Object.entries(mod.properties ?? {}).map(
      ([p, status2]) => el(
        "li",
        { class: "cvh-proof-row", "data-check": p, "data-check-status": status2 },
        el("span", { class: "cvh-mark", "data-status": status2 }, mark2(status2)),
        el(
          "span",
          null,
          el(
            "span",
            { class: "cvh-sr" },
            `${say(`card.module.status.${status2}`)}: `
          ),
          el("span", null, say(`card.module.property.${p}`)),
          mod.skipped.includes(p) ? el("span", { class: "cvh-note" }, say("card.module.skipped")) : null
        )
      )
    );
    const missing = mod.held ? ["policy", "as_of", "deals"].filter((k) => !mod.held[k]) : [];
    const at = (seconds) => typeof seconds === "number" && Number.isFinite(seconds) ? [time2({ ms: seconds * 1e3 })] : [];
    const w = mod.witness;
    const reg = mod.registration;
    return el(
      "section",
      { class: "cvh-panel", "data-history": "card-checks" },
      el("h2", null, say("card.module.checks.heading")),
      el("p", { class: "cvh-note" }, say("card.module.checks.lead")),
      el("ul", { class: "cvh-proof-list" }, ...rows),
      missing.length > 0 ? el(
        "p",
        { class: "cvh-note", "data-history": "not-held" },
        say("card.module.not_held", {
          what: missing.map((k) => say(`card.module.not_held.${k}`)).join(", ")
        })
      ) : null,
      w?.shown && w.witness !== void 0 ? el(
        "p",
        { "data-history": "witness" },
        say("card.module.witness.line", { witness: w.witness }),
        ...at(w.at).length > 0 ? [" \xB7 ", ...at(w.at)] : []
      ) : w?.status === "NOT_CHECKED" ? el(
        "p",
        { class: "cvh-note", "data-history": "witness" },
        say("card.module.witness.came")
      ) : null,
      reg?.shown && reg.service !== void 0 ? el(
        "p",
        { "data-history": "registration" },
        say("card.module.registration.line", { service: reg.service }),
        ...at(reg.at).length > 0 ? [" \xB7 ", ...at(reg.at)] : [],
        el(
          "span",
          { class: "cvh-note" },
          ` ${say("card.module.registration.note")}`
        )
      ) : reg?.status === "NOT_CHECKED" ? el(
        "p",
        { class: "cvh-note", "data-history": "registration" },
        say("card.module.registration.came")
      ) : reg?.status === "FAIL" ? el(
        "p",
        { class: "cvh-note", "data-history": "registration" },
        say("card.module.registration.failed")
      ) : null
    );
  }
  function moduleCardObject(mc) {
    const card = mc.card ?? {};
    const byRows = card["derivation"] === "standard_history/3" || card["derivation"] === "standard_history/4" || card["derivation"] === "standard_history/5";
    const num = (v) => typeof v === "number" ? v : 0;
    const oc = isObj2(card["outcomes"]) ? card["outcomes"] : {};
    const nc = isObj2(card["not_counted"]) ? card["not_counted"] : {};
    const asOf = mc.asOf?.["anchor_time"];
    const deals = mc.deals === void 0 ? void 0 : mc.deals.filter(isObj2).map((d) => {
      const amount = isObj2(d["amount"]) ? d["amount"] : void 0;
      const outcome = byRows ? void 0 : d["outcome"];
      return {
        id: typeof d["deal"] === "string" ? d["deal"] : "",
        // Checked by the card's entry rule (an IP 5.2 time, a role), so neither fallback is reached.
        agreed: (typeof d["agreed_at"] === "string" ? parseInstant(d["agreed_at"]) : void 0) ?? EPOCH,
        role: d["role"] === "bought" ? "bought" : "provided",
        // The module page draws no headline count to hold against its rows.
        counted: true,
        amount: amount === void 0 ? void 0 : {
          value: String(amount["value"]),
          code: String(amount["assetCode"]),
          scale: num(amount["assetScale"])
        },
        outcome: outcome === "held" || outcome === "did_not_hold" || outcome === "undecided" ? outcome : void 0,
        terms: byRows && Array.isArray(d["rows"]) ? d["rows"].filter(isObj2).map((row) => ({
          holder: row["owed_by"] === "holder",
          status: row["status"],
          value: row["value"] === "met" || row["value"] === "not_met" ? row["value"] : void 0,
          remedy: typeof row["remedy"] === "string" ? row["remedy"] : void 0
        })) : void 0,
        bothHalves: d["happened"] === "stamped_by_both"
      };
    });
    return {
      derivation: typeof card["derivation"] === "string" ? card["derivation"] : "",
      keyId: mc.keyId,
      signedAt: parseInstant(mc.signedAt),
      outcomes: {
        of: num(oc["of"]),
        held: num(oc["held"]),
        didNotHold: num(oc["did_not_hold"]),
        undecided: num(oc["undecided"])
      },
      waiting: num(nc["no_witness_time"]),
      // The card's check (SH 14) already held `shop_preauth` a tally of the counted deals under /5.
      ...card["derivation"] === "standard_history/5" && isObj2(card["shop_preauth"]) ? {
        shopPreauth: {
          of: num(card["shop_preauth"]["of"]),
          count: num(card["shop_preauth"]["count"])
        }
      } : {},
      asOf: typeof asOf === "string" ? parseInstant(asOf) : void 0,
      deals,
      // A module card is drawn only after the card's own check accepted it, and that check refuses a `disputes` that
      // is not a partitioned tally (standard-history-card.ts), so a bad tally never reaches a drawn module page. Its
      // received disputes are said only when this page's own signature check passed: a card is drawn without a
      // signature (NOT_PRESENT, NOT_CHECKED), and Steven's ruling draws nothing on a card that did not verify (ops
      // u568), and an unsigned card is one this page did not verify.
      ...mc.frame.signature.status === "PASS" ? readReceivedDisputes(card) : {}
    };
  }
  function historyModuleCardParts(mc) {
    const failed = mc.frame.state !== "card" || mc.card === void 0;
    const obj = moduleCardObject(mc);
    const say0 = (key) => {
      const t = BASE[key];
      if (t === void 0) throw new Error(`history-view: no words for ${key}`);
      return markedWord(key, t, {}, PLACEHOLDER);
    };
    const parts = drawCardParts({
      owner: mc.own,
      words: {},
      name: void 0,
      obj,
      extras: /* @__PURE__ */ new Map(),
      sample: void 0,
      failed,
      module: mc.frame
    });
    const header = mc.own ? null : el(
      "header",
      { class: "cvh-header", "data-history": "header" },
      el("h1", { class: "cvh-title" }, say0("card.module.title")),
      el(
        "p",
        { class: "cvh-tags" },
        el(
          "span",
          { class: "cvh-tag", "data-audience": "shared" },
          say0("card.tag.shared")
        ),
        mc.keyId === "" ? null : (
          // "Signed by" only where this page's own check of the signature passed; any other state says the card names the
          // key, which claims nothing (a failed or unchecked signature is never a signer).
          el(
            "span",
            { class: "cvh-signer", "data-history": "signer" },
            markedWord(
              mc.frame.signature.status === "PASS" ? "card.module.signer" : "card.module.signer.named",
              BASE[mc.frame.signature.status === "PASS" ? "card.module.signer" : "card.module.signer.named"],
              { key: `\u2026${mc.keyId.slice(-4)}` },
              PLACEHOLDER
            )
          )
        )
      )
    );
    const region = (depth, ...children) => el(
      "section",
      {
        class: "cv-history cvh-card cvh-module",
        "data-history": "view",
        "data-depth": depth,
        "data-kind": "deal",
        "data-perspective": mc.own ? "yours" : "theirs",
        "data-verdict": parts.failed ? "failed" : "pass"
      },
      ...children
    );
    return {
      L0: region(
        "L0",
        header,
        parts.hero,
        parts.rows,
        mc.dealsUnreadable && !failed ? el(
          "p",
          { class: "cvh-note", "data-history": "rows-unreadable" },
          say0("card.module.rows.unreadable")
        ) : null,
        parts.trust,
        parts.notProven
      ),
      // The L1 slot stays empty: Technical details is the one disclosure, in the L2 slot (#448).
      L1: region("L1"),
      L2: region("L2", parts.technical)
    };
  }
  function sealSvg(mood, size = 48) {
    const shapes = sealShapes(mood, size);
    return el(
      "svg",
      {
        viewBox: "0 0 120 120",
        width: String(size),
        height: String(size),
        "aria-hidden": "true",
        focusable: "false",
        class: "cvh-seal-art",
        "data-seal": mood
      },
      ...shapes.map(([tag, attrs]) => el(tag, attrs))
    );
  }
  var TOP = [
    "view",
    "kind",
    "surface",
    "reader",
    "holder",
    "audience",
    "built_at",
    "checked",
    "outcome",
    "picked",
    "rows",
    "rows_shared",
    "chain",
    "checks",
    "periods",
    "sharing",
    "signer_directory",
    "period",
    "disputes",
    "share"
  ];
  function buildHistoryView(input, overlay, options = {}) {
    const r = new Reader();
    if (isObj2(input) && "machine" in input) {
      if (input["view"] !== HISTORY_VIEW)
        r.refuse("input.view", `is not ${HISTORY_VIEW}`);
      return buildCardPage(r, input, overlay);
    }
    const o = r.object(input, "input", TOP, [
      "view",
      "kind",
      "surface",
      "reader",
      "holder",
      "audience",
      "built_at",
      "checked",
      "rows",
      "checks"
    ]);
    if (!o) return { ok: false, reasons: r.reasons };
    if (o["view"] !== HISTORY_VIEW)
      r.refuse("input.view", `is not ${HISTORY_VIEW}`);
    if (o["kind"] === "checkpoint")
      r.refuse(
        "input.kind",
        "a History page lists deals; send the node's checkpoints as `chain`"
      );
    else if (o["kind"] !== "deal") r.refuse("input.kind", "is not deal");
    const surface = r.oneOf(o["surface"], "input.surface", ["neutral", "product"]) ?? "neutral";
    const reader = r.oneOf(o["reader"], "input.reader", ["owner", "recipient"]) ?? "recipient";
    let words = {};
    if (overlay !== void 0) {
      if (surface !== "product")
        r.refuse("overlay", "a neutral page takes no overlay");
      else words = readOverlay(r, overlay);
    }
    const ho = r.object(
      o["holder"],
      "input.holder",
      ["node", "name", "site", "demo"],
      []
    );
    const node2 = ho && "node" in ho ? r.string(ho["node"], "input.holder.node", 200) : void 0;
    const name = ho && "name" in ho ? r.string(ho["name"], "input.holder.name", 200) : void 0;
    const isNode = node2 !== void 0;
    const ownerOnly = (path) => {
      if (reader === "owner" && !isNode && !("picked" in o)) return true;
      r.refuse(path, "is only for the owner's own page, not a picked selection");
      return false;
    };
    const attrOk = (path, v) => {
      if (v === void 0 || ATTR_VALUE.test(v)) return true;
      r.refuse(path, "holds a <, >, double quote or no-break space");
      return false;
    };
    const site = ho && "site" in ho && ownerOnly("input.holder.site") ? r.string(ho["site"], "input.holder.site", 200) : void 0;
    const siteDemo = ho && "demo" in ho && ownerOnly("input.holder.demo") ? r.bool(ho["demo"], "input.holder.demo") : void 0;
    if (siteDemo !== void 0 && site === void 0)
      r.refuse("input.holder.demo", "needs input.holder.site");
    let disputes;
    if ("disputes" in o && ownerOnly("input.disputes")) {
      const d = r.object(
        o["disputes"],
        "input.disputes",
        ["open", "decided"],
        ["open", "decided"]
      );
      const open = d ? r.count(d["open"], "input.disputes.open") : void 0;
      const decided = d ? r.count(d["decided"], "input.disputes.decided") : void 0;
      if (open !== void 0 && decided !== void 0)
        disputes = { open, decided };
    }
    let shareHref;
    if ("share" in o && ownerOnly("input.share")) {
      const sh = r.object(o["share"], "input.share", ["href"], ["href"]);
      const href = sh ? r.string(sh["href"], "input.share.href", 2e3) : void 0;
      if (href !== void 0) {
        const scheme = /^([A-Za-z][A-Za-z0-9+.-]*):/u.exec(href)?.[1];
        if (attrOk("input.share.href", href)) {
          if (href.trim() === "" || /[\u0000-\u001f\u007f\s]/u.test(href) || scheme !== void 0 && !/^https?$/iu.test(scheme))
            r.refuse(
              "input.share.href",
              "is not a relative path or an http(s) address"
            );
          else shareHref = href;
        }
      }
    }
    const au = r.object(
      o["audience"],
      "input.audience",
      ["kind", "for"],
      ["kind"]
    );
    const audienceKind = au ? r.oneOf(au["kind"], "input.audience.kind", [
      "private",
      "shared",
      "anyone"
    ]) ?? "anyone" : "anyone";
    const audienceFor = audienceKind === "shared" && au ? r.string(au["for"], "input.audience.for", 200) : void 0;
    if (audienceKind !== "shared" && au && "for" in au)
      r.refuse("input.audience.for", "is only for a shared audience");
    const built = r.time(o["built_at"], "input.built_at") ?? EPOCH;
    const ck = r.object(
      o["checked"],
      "input.checked",
      ["where", "by"],
      ["where", "by"]
    );
    const where = ck ? r.oneOf(ck["where"], "input.checked.where", [
      "page",
      "builder"
    ]) ?? "builder" : "builder";
    const checkedBy = ck ? r.string(ck["by"], "input.checked.by", 200) ?? "" : "";
    if (!ATTR_VALUE.test(checkedBy))
      r.refuse(
        "input.checked.by",
        "holds a <, >, double quote or no-break space"
      );
    const drawnWhere = options.static === true ? "builder" : where;
    let outcome = "answered";
    let refusedReason;
    if ("outcome" in o) {
      if (!isNode) r.refuse("input.outcome", "is only for a node page");
      const oc = r.object(
        o["outcome"],
        "input.outcome",
        ["kind", "reason"],
        ["kind"]
      );
      if (oc) {
        outcome = r.oneOf(oc["kind"], "input.outcome.kind", [
          "answered",
          "refused",
          "unreadable"
        ]) ?? "answered";
        if (outcome === "refused")
          refusedReason = r.string(oc["reason"], "input.outcome.reason", 200);
        else if ("reason" in oc)
          r.refuse("input.outcome.reason", "is only for a refused answer");
      }
    }
    const picked = "picked" in o ? r.bool(o["picked"], "input.picked") === true : false;
    if (picked && isNode) r.refuse("input.picked", "is not for a node page");
    if (!isNode && reader === "recipient" && name === void 0)
      r.refuse(
        "input.holder.name",
        "is missing (a deal page shown to someone else names whose it is)"
      );
    else if (picked && name === void 0)
      r.refuse(
        "input.holder.name",
        "is missing (a picked selection names who picked it)"
      );
    const rows = [];
    if (Array.isArray(o["rows"])) {
      if (o["rows"].length > 1e4)
        r.refuse("input.rows", "has more than 10000 rows");
      o["rows"].forEach((row, i) => {
        const read = readRow(
          r,
          row,
          `input.rows[${i}]`,
          reader === "owner" && !isNode && !picked
        );
        if (read) rows.push(read);
      });
      if (outcome !== "answered" && o["rows"].length > 0)
        r.refuse("input.rows", "must be empty unless the node answered");
    } else r.refuse("input.rows", "is not a list");
    let chain;
    if ("chain" in o) {
      if (!isNode) r.refuse("input.chain", "is only for a node page");
      chain = readChain(r, o["chain"], "input.chain");
      if (chain && outcome !== "answered")
        r.refuse("input.chain", "must be absent unless the node answered");
    }
    let rowsShared = true;
    if ("rows_shared" in o) {
      if (!isNode) r.refuse("input.rows_shared", "is only for a node page");
      const v = r.bool(o["rows_shared"], "input.rows_shared");
      if (v === false && rows.length > 0)
        r.refuse("input.rows_shared", "is false but the page lists rows");
      if (v !== void 0) rowsShared = v;
    }
    const checks = [];
    if (Array.isArray(o["checks"])) {
      o["checks"].forEach((c, i) => {
        const path = `input.checks[${i}]`;
        const co = r.object(
          c,
          path,
          ["id", "status", "values", "by", "at"],
          ["id", "status"]
        );
        if (!co) return;
        const id = r.oneOf(co["id"], `${path}.id`, HISTORY_CHECK_IDS);
        const status2 = r.oneOf(co["status"], `${path}.status`, [
          "pass",
          "fail",
          "not_run"
        ]);
        if ("values" in co) {
          const vo = r.object(co["values"], `${path}.values`, [], []);
          if (vo && Object.keys(vo).length > 0)
            r.refuse(
              `${path}.values`,
              "names a placeholder the check's words do not have"
            );
        }
        if (id && checks.some((x) => x.id === id))
          r.refuse(`${path}.id`, "is listed twice");
        let ranBy2;
        let ranAt;
        if ("by" in co || "at" in co) {
          if (!("by" in co && "at" in co))
            r.refuse(path, "names who ran the check or when, but not both");
          else if (ownerOnly(`${path}.by`)) {
            ranBy2 = r.string(co["by"], `${path}.by`, 32);
            ranAt = r.time(co["at"], `${path}.at`);
            if (ranBy2 !== void 0 && !/^[a-z0-9][a-z0-9._-]{0,31}$/u.test(ranBy2))
              r.refuse(
                `${path}.by`,
                "is not a token of lower-case letters, digits, dot, dash and underscore"
              );
            if (typeof co["at"] === "string" && !/Z$/u.test(co["at"]))
              r.refuse(`${path}.at`, "is not a UTC time (ending in Z)");
          }
        }
        if (ranBy2 !== void 0 && status2 !== void 0 && status2 === "not_run") {
          r.refuse(`${path}.by`, "names who ran a check that did not run");
          ranBy2 = void 0;
          ranAt = void 0;
        }
        if (id && status2)
          checks.push({
            id,
            status: status2,
            ...ranBy2 !== void 0 && ranBy2 !== "" && ranAt !== void 0 ? { ranBy: ranBy2, ranAt } : {}
          });
      });
      if (!isNode && !checks.some((x) => x.id === "deal_report"))
        checks.push({ id: "deal_report", status: "not_run" });
    } else r.refuse("input.checks", "is not a list");
    if ((site !== void 0 || disputes !== void 0 || shareHref !== void 0 || rows.some(
      (x) => x.otherSide !== void 0 || x.band !== void 0 || x.counterparty !== void 0
    ) || checks.some((c) => c.ranBy !== void 0)) && !rows.some((x) => x.sample || x.result !== void 0))
      r.refuse(
        "input",
        "names the seller's site, disputes, a share link, the other side, a counterparty, a value band or who ran a check, which only the owner's page draws when a row names its result or is a sample"
      );
    const periods = [];
    if ("periods" in o) {
      if (!isNode) r.refuse("input.periods", "is only for a node page");
      if (Array.isArray(o["periods"]))
        o["periods"].forEach((p, i) => {
          const path = `input.periods[${i}]`;
          const po = r.object(
            p,
            path,
            ["from", "to", "cells"],
            ["from", "to", "cells"]
          );
          if (!po) return;
          const from = r.date(po["from"], `${path}.from`);
          const to = r.date(po["to"], `${path}.to`);
          const cells = [];
          if (Array.isArray(po["cells"]))
            po["cells"].forEach((c, j) => {
              const co = r.object(
                c,
                `${path}.cells[${j}]`,
                ["what", "value", "withheld"],
                ["what"]
              );
              const what = co ? r.string(co["what"], `${path}.cells[${j}].what`, 200) : void 0;
              const withheld = co !== null && "withheld" in co;
              if (withheld && co["withheld"] !== true)
                r.refuse(`${path}.cells[${j}].withheld`, "is not true");
              if (co && withheld === "value" in co)
                r.refuse(
                  `${path}.cells[${j}]`,
                  "carries either a value or withheld: true"
                );
              const value = co && "value" in co ? r.string(co["value"], `${path}.cells[${j}].value`, 40) : void 0;
              if (what !== void 0)
                cells.push({ what, value, at: pointerOf(`${path}.cells[${j}]`) });
            });
          else r.refuse(`${path}.cells`, "is not a list");
          if (from && to) periods.push({ from, to, cells });
        });
      else r.refuse("input.periods", "is not a list");
    }
    let sharing;
    if (isNode && !("sharing" in o))
      r.refuse(
        "input.sharing",
        "is missing (a node page says what its node shares)"
      );
    if ("sharing" in o) {
      if (!isNode) r.refuse("input.sharing", "is only for a node page");
      const keys2 = [
        "standard_history",
        "history_segments",
        "record_at_completion",
        "adjudications",
        "exchange_corroboration",
        "adjudicate_differing_twins",
        "witnesses",
        "own_witnesses",
        "own_witness_domain",
        "share_deal_half",
        "stranger_safe"
      ];
      const so = r.object(o["sharing"], "input.sharing", keys2, []);
      if (so) {
        let witnesses;
        if ("witnesses" in so) {
          witnesses = [];
          if (Array.isArray(so["witnesses"]))
            for (const [i, w] of so["witnesses"].entries()) {
              const s = r.string(w, `input.sharing.witnesses[${i}]`, 300);
              if (s !== void 0) witnesses.push(s);
            }
          else r.refuse("input.sharing.witnesses", "is not a list");
        }
        let ownWitnesses;
        if ("own_witnesses" in so) {
          ownWitnesses = [];
          if (witnesses === void 0)
            r.refuse(
              "input.sharing.own_witnesses",
              "is only for a sharing block that lists witnesses"
            );
          else if (Array.isArray(so["own_witnesses"]))
            for (const [i, w] of so["own_witnesses"].entries()) {
              const at = `input.sharing.own_witnesses[${i}]`;
              const place = count(w);
              if (place === void 0 || place >= witnesses.length)
                r.refuse(at, "is not a place in the witnesses list");
              else if (ownWitnesses.includes(place))
                r.refuse(at, "is listed twice");
              else ownWitnesses.push(place);
            }
          else r.refuse("input.sharing.own_witnesses", "is not a list");
        }
        let strangerSafe;
        if ("stranger_safe" in so) {
          strangerSafe = [];
          if (Array.isArray(so["stranger_safe"]))
            for (const [i, w] of so["stranger_safe"].entries()) {
              const t = r.string(w, `input.sharing.stranger_safe[${i}]`, 80);
              if (t !== void 0) strangerSafe.push(t);
            }
          else r.refuse("input.sharing.stranger_safe", "is not a list");
        }
        const stated = {};
        let wrong = false;
        const take = (k, parse) => {
          if (!(k in so)) return;
          const v = parse();
          if (v === void 0) wrong = true;
          else stated[k] = v;
        };
        const on = (k) => take(k, () => r.bool(so[k], `input.sharing.${k}`));
        const one = (k, values) => take(k, () => r.oneOf(so[k], `input.sharing.${k}`, values));
        on("standard_history");
        one("history_segments", ["off", "counterparties", "peers"]);
        let ownWitnessDomain;
        if ("own_witness_domain" in so) {
          if (ownWitnesses === void 0 || ownWitnesses.length === 0)
            r.refuse(
              "input.sharing.own_witness_domain",
              "is only for a sharing block with own witnesses"
            );
          else
            ownWitnessDomain = readDomain(
              r,
              so["own_witness_domain"],
              "input.sharing.own_witness_domain"
            );
        }
        one("record_at_completion", ["counterparty", "off"]);
        one("adjudications", ["deliver_to_subjects", "off"]);
        on("exchange_corroboration");
        on("adjudicate_differing_twins");
        one("share_deal_half", ["counterparty"]);
        if (!wrong)
          sharing = {
            ...stated,
            ...witnesses !== void 0 ? { witnesses } : {},
            ...ownWitnesses !== void 0 && ownWitnesses.length > 0 ? { own_witnesses: ownWitnesses.sort((a, b) => a - b) } : {},
            ...ownWitnessDomain !== void 0 ? { own_witness_domain: ownWitnessDomain } : {},
            ...strangerSafe !== void 0 ? { stranger_safe: strangerSafe } : {}
          };
      }
    }
    let directory;
    if ("signer_directory" in o) {
      if (isNode) r.refuse("input.signer_directory", "is not for a node page");
      directory = r.string(o["signer_directory"], "input.signer_directory", 300);
      if (directory !== void 0 && !directory.startsWith("https://"))
        r.refuse("input.signer_directory", "is not an https:// address");
    }
    let period;
    if ("period" in o) {
      const po = r.object(
        o["period"],
        "input.period",
        ["from", "to"],
        ["from", "to"]
      );
      const from = po ? r.date(po["from"], "input.period.from") : void 0;
      const to = po ? r.date(po["to"], "input.period.to") : void 0;
      if (from && to) period = { from, to };
    }
    {
      const marks = /* @__PURE__ */ new Map();
      const seen = (raw, own2, path) => {
        const key = witnessKey(raw);
        const before = marks.get(key);
        if (before !== void 0 && before !== own2)
          r.refuse(path, "names a witness the input marks both ways");
        marks.set(key, own2);
      };
      rows.forEach((x, i) => {
        if (x.witness.state === "passed" && x.witness.by !== void 0)
          seen(x.witness.by, x.witness.own, `input.rows[${i}].witness`);
      });
      if (chain && chain.witness.state === "passed" && chain.witness.by !== void 0)
        seen(chain.witness.by, chain.witness.own, "input.chain.witness");
      sharing?.witnesses?.forEach(
        (w, i) => seen(
          w,
          sharing?.own_witnesses?.includes(i) === true,
          `input.sharing.witnesses[${i}]`
        )
      );
    }
    if (r.reasons.length > 0) return { ok: false, reasons: r.reasons };
    const say = (key, values = {}, ptr, when) => {
      const text = words[key] ?? BASE[key];
      if (text === void 0)
        throw new Error(`history-view: no words for ${key}`);
      return markedWord(key, text, values, PLACEHOLDER, when, ptr);
    };
    const rowAmount = (x) => {
      const a = x.amount;
      if (a === void 0) return void 0;
      const ptr = `input:${x.at}/amount`;
      if (!x.floor) return markedDerived("amount_pair", [ptr], rowAmountText(a));
      const text = markedDerived("amount", [ptr], amountText(a));
      return say(
        "row.amount.floor",
        { amount: text },
        void 0,
        `input:${x.at}/amount_is_floor`
      );
    };
    const plural = (key, n, values = {}, nText = String(n)) => say(`${key}.${n === 1 ? "one" : "other"}`, { n: nText, ...values });
    const short = (id) => id.length > 12 ? id.slice(0, 12) : id;
    const nameV = inputText("/holder/name", name ?? "");
    const rowsN = inputDerived("len", ["/rows"], String(rows.length));
    const failedCheck = checks.some(
      (c) => c.status === "fail" && !SLOT_CHECKS.has(c.id)
    );
    const failed = failedCheck;
    const ownerNamed = reader === "owner" && !isNode && !picked && outcome === "answered" && rows.some((x) => x.sample || x.result !== void 0);
    const dealsMode = ownerNamed && !failed;
    const minuteV = (t) => dealsMode && t.at !== void 0 ? markedDerived("minute", [t.at], minuteOf(t), stripMarks(minuteOf(t))) : minuteOf(t);
    const allPass = (rows.length > 0 || chain !== void 0) && checks.filter((c) => !SLOT_CHECKS.has(c.id) && c.status !== "not_run").every((c) => c.status === "pass") && (!isNode || checks.some(
      (c) => c.id === "checkpoint_signatures" && c.status === "pass"
    ));
    const ranHere = drawnWhere === "page";
    const claimsPass = allPass && ranHere;
    const statusOf = (id) => checks.find((c) => c.id === id)?.status;
    const dealRecorded = statusOf("deal_report") === "pass";
    const witnessFailed = statusOf("witness") === "fail";
    const secondFailed = statusOf("second_signature") === "fail";
    const lockChecks = isNode ? ["checkpoint_signatures", "checkpoint_chain", "consistency"] : ["deal_report"];
    const lockChecked = ranHere && lockChecks.every((id) => statusOf(id) === "pass");
    const witnessNames = new Set(
      [
        ...rows.flatMap(
          (x) => x.witness.state === "passed" && x.witness.by !== void 0 ? [x.witness.by] : []
        ),
        ...chain?.witness.state === "passed" && chain.witness.by !== void 0 ? [chain.witness.by] : [],
        ...sharing?.witnesses ?? []
      ].map(witnessKey)
    );
    const witnessSaid = /* @__PURE__ */ new Set();
    const WITNESS_MARK = "\0";
    const witnessMention = (raw, own2, ptr, domain, domainPtr) => {
      const key = witnessKey(raw);
      const full = !witnessSaid.has(key) || witnessNames.size > 1;
      witnessSaid.add(key);
      return el(
        "span",
        {
          "data-witness-mention": "",
          "data-witness-name": key,
          "data-witness-own": own2 ? "true" : "false",
          "data-witness-done": full ? "full" : "short"
        },
        full ? own2 ? (
          // The key says it is ours, so the page says so in its own words, whatever name the node gave (#638).
          say("witness.own") + (domain === void 0 ? "" : say("witness.domain", {
            domain: domainPtr === void 0 ? domain : inputText(domainPtr, domain)
          }))
        ) : (
          // No key marks it, so the name is the node's own words: quoted, unless the whole string is a URL or a
          // bare hostname, which read as the node's string without help (#659, Sherlock2).
          !isUrlOrHost(raw) ? say("witness.quoted", {
            name: ptr === void 0 ? raw : inputText(ptr, raw)
          }) : ptr === void 0 ? raw : inputText(ptr, raw)
        ) : say("witness.short")
      );
    };
    const withMentions = (text, mentions) => {
      let used = 0;
      const put = (c) => {
        if (typeof c !== "string")
          return [{ ...c, children: c.children.flatMap(put) }];
        const parts = c.split(WITNESS_MARK);
        return parts.flatMap(
          (part, i) => i < parts.length - 1 ? [part, mentions[used++]] : [part]
        );
      };
      const out = expandMarked(text).flatMap(put);
      if (used !== mentions.length)
        throw new Error("history-view: a witness line lost its placeholder");
      return out;
    };
    const timeEl = (t) => el(
      "time",
      { datetime: new Date(t.ms).toISOString(), "data-time": "minute" },
      minuteOf(t)
    );
    const personTitle = !isNode && reader !== "owner" && audienceKind !== "shared";
    let title;
    if (isNode)
      title = say("header.title.node", {
        node: inputDerived("short12", ["/holder/node"], short(node2 ?? ""))
      });
    else if (reader === "owner")
      title = dealsMode && name !== void 0 ? say("header.title.person", { name: nameV }) : say("header.title.owner");
    else
      title = audienceKind === "shared" ? say("header.title.shared", { name: nameV }) : say("header.title.person", { name: nameV });
    const badge = audienceKind === "private" ? say("card.tag.private") : audienceKind === "shared" ? say("badge.shared", {
      who: inputText("/audience/for", audienceFor ?? "")
    }) : say("card.tag.anyone");
    const badgeLine = el(
      "p",
      { class: "cvh-badge", "data-audience": audienceKind },
      badge
    );
    const asOfBar = el(
      "p",
      { class: "cvh-asof", "data-history": "as-of" },
      ...dealsMode ? [] : [
        say(
          audienceKind === "private" ? "card.asof.owner" : "card.asof.shared"
        ),
        " "
      ],
      dealsMode ? timeEl(built) : minuteV(built),
      ...dealsMode ? [] : [" \xB7 ", say("card.asof.newer")]
    );
    const header = el(
      "header",
      {
        class: "cvh-header",
        "data-history": "header"
      },
      el("h1", { class: "cvh-title" }, title),
      period ? el(
        "p",
        { class: "cvh-scope" },
        say("scope.period", {
          from: dateOf(period.from),
          to: dateOf(period.to)
        })
      ) : null,
      dealsMode ? el("div", { class: "cvh-header-side" }, badgeLine, asOfBar) : badgeLine,
      audienceKind === "anyone" ? el("p", { class: "cvh-subtitle" }, say("badge.anyone")) : null
    );
    const heroLines = [];
    let drawRows = false;
    if (outcome === "refused") {
      heroLines.push(say("hero.refused"));
    } else if (outcome === "unreadable") heroLines.push(say("hero.unreadable"));
    else if (failed) heroLines.push(say("hero.failed"));
    else if (rows.length === 0) {
      if (!isNode) heroLines.push(say("hero.none.deals"));
      else {
        const stem = rowsShared ? "hero.none.yet" : "hero.none.shown";
        heroLines.push(
          chain ? plural(
            `${stem}.chain`,
            chain.entries,
            {},
            inputText("/chain/entries", String(chain.entries))
          ) : say(stem)
        );
      }
    } else {
      drawRows = true;
      if (isNode) {
        const counts2 = /* @__PURE__ */ new Map();
        for (const x of rows) {
          const w = x.outcome.toLowerCase();
          counts2.set(w, (counts2.get(w) ?? 0) + 1);
        }
        heroLines.push(
          plural(
            "hero.node.deals",
            rows.length,
            {
              outcomes: inputDerived(
                "outcomes",
                ["/rows"],
                [...counts2].map(([w, n]) => `${n} ${w}`).join(", ")
              ),
              sealed: chain ? say("hero.node.sealed", { at: minuteOf(chain.sealed) }) : ""
            },
            rowsN
          )
        );
      } else
        heroLines.push(
          picked ? plural("hero.deals.picked", rows.length, { name: nameV }, rowsN) : plural("hero.deals", rows.length, {}, rowsN)
        );
    }
    const hero = el(
      "section",
      { class: "cvh-hero", "data-history": "hero" },
      // The seal's mood is this page's own result (#556): a history that did not verify frowns; any other has no mood,
      // and a page with no mood draws no seal, as the receipt does (Sherlock2, #677).
      failed ? sealSvg("not_as_agreed") : null,
      el(
        "div",
        { class: "cvh-hero-text" },
        ...heroLines.map(
          (line, i) => el(
            "p",
            i === 0 ? {
              class: "cvh-hero-line",
              "data-headline": "",
              // The first line claims no check: it counts what the node gave and says when the log was last sealed.
              "data-claims": ""
            } : { class: "cvh-hero-note" },
            line
          )
        )
      )
    );
    const ownerVoice = reader === "owner" && !isNode;
    const slotThrough = (s, which) => s.src === void 0 || s.through === void 0 ? String(s.through?.[which]) : inputText(
      `${s.src.slice("input:".length)}/through/${which}`,
      String(s.through[which])
    );
    const slotLine = (s, second, signed = false) => {
      if (signed) {
        if (s.state === "passed")
          return [say(ownerVoice ? "slot.signed.owner" : "slot.signed.other")];
        if (s.state === "failed") return [say("slot.failed")];
        if (s.state === "none")
          return [
            say(ownerVoice ? "slot.signed.none.owner" : "slot.signed.none.other")
          ];
        return [say("slot.unchecked")];
      }
      if (s.state === "passed") {
        const at = s.at ? minuteOf(s.at) : "";
        const line = second ? [
          say("slot.second.by", {
            by: s.src === void 0 ? s.by ?? "" : inputText(`${s.src.slice("input:".length)}/by`, s.by ?? ""),
            at
          })
        ] : s.by !== void 0 ? withMentions(say("slot.timestamped.by", { at, by: WITNESS_MARK }), [
          witnessMention(
            s.by,
            s.own,
            s.src === void 0 ? void 0 : `${s.src.slice("input:".length)}/by`,
            s.ownDomain,
            s.src === void 0 ? void 0 : `${s.src.slice("input:".length)}/own_witness_domain`
          )
        ]) : [say("slot.timestamped.at", { at })];
        if (s.through && s.through.k < s.through.n)
          line.push(
            " \xB7 ",
            say("slot.part", {
              k: slotThrough(s, "k"),
              n: slotThrough(s, "n")
            })
          );
        return line;
      }
      if (s.state === "failed") return [say("slot.failed")];
      if (s.state === "none")
        return [say(second ? "slot.second.none" : "slot.timestamped.none")];
      return [say("slot.unchecked")];
    };
    const stamp = (nameKey, filled, state, line) => roundStamp(
      say(nameKey),
      state,
      filled ? "filled" : state === "partial" ? "partial" : state === "failed" ? "failed" : "open",
      line === null ? [] : typeof line === "string" ? [line] : line
    );
    const slotShape = (s) => s.state === "passed" && s.through && s.through.k < s.through.n ? "partial" : s.state;
    const signedOf = (row) => row.signed.state === "passed" && statusOf("both_sides_signed") !== "pass" ? statusOf("both_sides_signed") === "fail" ? { ...row.signed, state: "failed" } : { ...row.signed, state: "not_checked" } : row.signed;
    const signedStamp = (row) => {
      const sg = signedOf(row);
      const part = sg.through !== void 0 && sg.through.k < sg.through.n;
      const shape = sg.state === "passed" ? part ? "partial" : drawnWhere === "page" ? "filled" : "reported" : sg.state === "failed" ? "failed" : "open";
      return roundStamp(
        say("stamp.signed"),
        // The source follows who ran the check; the coverage only shapes the disc and its line.
        sg.state === "passed" && drawnWhere !== "page" ? "reported" : sg.state,
        shape,
        [
          ...slotLine(sg, false, true),
          ...sg.state === "passed" && sg.through !== void 0 && part ? [
            " \xB7 ",
            say("slot.part", {
              k: slotThrough(sg, "k"),
              n: slotThrough(sg, "n")
            })
          ] : []
        ],
        sg.state === "passed" && drawnWhere !== "page" ? say("card.stamp.reported") : void 0
      );
    };
    const slotStamps = (row) => [
      signedStamp(row),
      stamp(
        "stamp.witnessed",
        slotShape(row.witness) === "passed",
        slotShape(row.witness),
        slotLine(row.witness, false)
      ),
      stamp(
        "stamp.countersigned",
        slotShape(row.second) === "passed",
        slotShape(row.second),
        slotLine(row.second, true)
      )
    ];
    const proof = (key, id, ptr) => el(
      "details",
      { class: "cvh-proof" },
      el(
        "summary",
        null,
        say(key, { id: inputDerived("short12", [ptr], short(id)) })
      ),
      el("code", null, inputText(ptr, id))
    );
    let rowList = null;
    if (drawRows) {
      const items = rows.map((x) => {
        const detail = [
          inputText(`${x.at}/outcome`, x.outcome),
          ...x.amount !== void 0 ? [rowAmount(x)] : x.money !== void 0 ? [inputText(`${x.at}/money`, x.money)] : [say("row.amount.none")],
          say("row.opened", { at: minuteOf(x.opened) }),
          say("row.last", { at: minuteOf(x.last) })
        ].join(" \xB7 ");
        return el(
          "li",
          { class: "cvh-row", "data-history": "row", "data-row": "" },
          el(
            "p",
            { class: "cvh-row-title" },
            inputText(`${x.at}/asked`, x.asked)
          ),
          el("p", { class: "cvh-row-detail" }, detail),
          el(
            "ul",
            { class: "cvh-stamps" },
            ...slotStamps(x)
          )
        );
      });
      rowList = el(
        "section",
        { class: "cvh-rows-block" },
        el("h2", null, say("rows.heading.deals")),
        el("ol", { class: "cvh-rows", "data-history": "rows" }, ...items)
      );
    }
    const periodBlock = outcome === "answered" && !failed && periods.length > 0 ? el(
      "section",
      { class: "cvh-periods", "data-history": "periods" },
      el("h2", null, say("periods.heading")),
      el(
        "ul",
        null,
        ...periods.map(
          (p) => el(
            "li",
            null,
            el(
              "p",
              null,
              say("periods.row", {
                from: dateOf(p.from),
                to: dateOf(p.to)
              })
            ),
            el(
              "ul",
              null,
              ...p.cells.map(
                (c) => el(
                  "li",
                  null,
                  c.value === void 0 ? say("periods.cell.withheld", {
                    what: inputText(`${c.at}/what`, c.what)
                  }) : say("periods.cell", {
                    what: inputText(`${c.at}/what`, c.what),
                    value: inputText(`${c.at}/value`, c.value)
                  })
                )
              )
            )
          )
        )
      )
    ) : null;
    const callout = outcome === "answered" && !failed ? el(
      "aside",
      { class: "cvh-callout", "data-history": "does-not-show" },
      el("h2", null, dealing("layer.caveats")),
      el(
        "p",
        null,
        isNode ? say(rowsShared ? "callout.node.rows" : "callout.node.summary") : picked ? say("callout.deals.picked", { name: nameV }) : personTitle ? say("callout.deals.named", { name: nameV }) : say("callout.deals")
      )
    ) : null;
    let shares = null;
    if (sharing) {
      const lines = [
        say("shares.summary")
      ];
      if (sharing.share_deal_half === "counterparty")
        lines.push(say("shares.dealhalf.counterparty"));
      if (sharing.stranger_safe !== void 0)
        lines.push(
          sharing.stranger_safe.length > 0 ? say("shares.stranger", {
            items: markedList(
              sharing.stranger_safe.map(
                (t, i) => (words[`shares.stranger.token.${t}`] ?? BASE[`shares.stranger.token.${t}`]) !== void 0 ? say(
                  `shares.stranger.token.${t}`,
                  {},
                  `input:/sharing/stranger_safe/${i}`
                ) : inputText(`/sharing/stranger_safe/${i}`, t)
              ),
              ", "
            )
          }) : say("shares.stranger.none")
        );
      const unstated = [];
      if (sharing.standard_history === void 0) unstated.push("standard");
      else
        lines.push(
          say(
            sharing.standard_history ? "shares.standard.on" : "shares.standard.off"
          )
        );
      if (sharing.history_segments === "counterparties")
        lines.push(say("shares.segments.counterparties"));
      else if (sharing.history_segments === "peers")
        lines.push(say("shares.segments.peers"));
      else if (sharing.history_segments === "off")
        lines.push(
          sharing.record_at_completion === "counterparty" ? `${say("shares.segments.off")} ${say("shares.segments.off.sealed")}` : say("shares.segments.off")
        );
      else unstated.push("segments");
      if (sharing.exchange_corroboration === void 0)
        unstated.push("corroboration");
      else if (sharing.exchange_corroboration)
        lines.push(say("shares.corroboration.on"));
      if (sharing.record_at_completion === void 0) unstated.push("completion");
      else
        lines.push(
          say(
            sharing.record_at_completion === "counterparty" ? "shares.completion.on" : "shares.completion.off"
          )
        );
      if (sharing.adjudications === void 0) unstated.push("adjudications");
      else
        lines.push(
          say(
            sharing.adjudications === "deliver_to_subjects" ? "shares.adjudications.on" : "shares.adjudications.off"
          )
        );
      if (sharing.adjudicate_differing_twins === void 0)
        unstated.push("twins");
      else if (sharing.adjudicate_differing_twins)
        lines.push(say("shares.twins.on"));
      if (sharing.witnesses === void 0) unstated.push("witnesses");
      else
        lines.push(
          sharing.witnesses.length > 0 ? withMentions(
            say("shares.witnesses", {
              witnesses: markedList(
                sharing.witnesses.map(() => WITNESS_MARK),
                ", "
              )
            }),
            sharing.witnesses.map(
              (w, i) => witnessMention(
                w,
                sharing.own_witnesses?.includes(i) === true,
                `/sharing/witnesses/${i}`,
                sharing.own_witness_domain,
                "/sharing/own_witness_domain"
              )
            )
          ) : say("shares.witnesses.none")
        );
      if (sharing.history_segments !== void 0) lines.push(say("shares.never"));
      else if (sharing.stranger_safe === void 0) unstated.push("never");
      if (unstated.length > 0)
        lines.push(
          unstated.length === 1 ? say("shares.unstated.one", {
            item: say(`shares.unstated.${unstated[0]}`)
          }) : say("shares.unstated", {
            items: markedList(
              unstated.map((k) => say(`shares.unstated.${k}`)),
              "; "
            )
          })
        );
      shares = el(
        "section",
        { class: "cvh-shares", "data-history": "shares" },
        el("h2", null, say("shares.heading")),
        el(
          "ul",
          null,
          ...lines.map(
            (l) => el("li", null, ...typeof l === "string" ? [l] : l)
          )
        ),
        el(
          "p",
          { class: "cvh-note" },
          say("shares.as_of", { at: minuteV(built) })
        )
      );
    }
    const namedRun = (id) => ownerNamed && id !== void 0 && checks.find((c) => c.id === id)?.ranBy !== void 0;
    const CHECK_OF_BADGE_EARLY = {
      signed: "both_sides_signed",
      witnessed: "witness",
      countersigned: "second_signature"
    };
    const stateWord = (st, id) => st === "fail" ? "failed" : st === "not_run" ? "not-checked" : drawnWhere === "page" || namedRun(id) ? "passed" : "reported";
    const ranBy = drawnWhere === "page" ? "page" : checkedBy === "" ? "builder" : checkedBy;
    const shown = drawRows ? rows : [];
    const sampleOut = dealsMode && drawRows;
    const counted = sampleOut ? shown.filter((x) => !x.sample) : shown;
    const nRows = counted.length;
    const noTotals = sampleOut && nRows === 0;
    const countOf = (pick) => counted.filter((x) => pick(x) === "passed").length;
    const signedBoth = countOf((x) => signedOf(x).state);
    const signedCarried = countOf((x) => x.signed.state);
    const stamped = countOf((x) => x.witness.state);
    const countersigned = countOf((x) => x.second.state);
    const badgeState = (check, count2, slotOf, partial = false) => statusOf(check) === "fail" || shown.some((x) => slotOf(x).state === "failed") ? "failed" : nRows > 0 && (count2 === nRows || partial && count2 > 0) && statusOf(check) === "pass" ? stateWord("pass", check) : "not-checked";
    const badgeStates = {
      signed: badgeState("both_sides_signed", signedBoth, signedOf),
      witnessed: badgeState("witness", stamped, (x) => x.witness),
      countersigned: badgeState(
        "second_signature",
        countersigned,
        (x) => x.second,
        true
      )
    };
    const countersignNone = dealsMode && drawRows && nRows > 0 && counted.every((x) => x.second.state === "none") && // A failed countersignature on a sample row still fails the stamp; "none" never hides it.
    !shown.some((x) => x.second.state === "failed") && statusOf("second_signature") !== "fail";
    const nShown = sampleOut ? inputDerived("count:real:all", ["/rows"], String(nRows)) : inputDerived(drawRows ? "len" : "none", ["/rows"], String(nRows));
    const scope = sampleOut ? "real:" : "";
    const kSigned = {
      k: inputDerived(
        `slotpass:${scope}both_sides_signed`,
        ["/rows", "/checks"],
        String(signedBoth)
      ),
      n: nShown
    };
    const kStamped = {
      k: inputDerived(`slotpass:${scope}witness`, ["/rows"], String(stamped)),
      n: nShown
    };
    const kCounter = {
      k: inputDerived(
        `slotpass:${scope}second_signature`,
        ["/rows"],
        String(countersigned)
      ),
      n: nShown
    };
    const rowLead = (st) => st === "not-checked" ? `${say("trust.lead.not-checked")} ` : `${say(`trust.state.${st}`)}: `;
    const trustRows = [
      ...drawRows && !noTotals ? [
        [
          "signed",
          // Only when no row carries a signed agreement and no check ran does the line say the copy holds none (#753).
          // "Carry it" counts the rows whose own slot says they carry the agreement, whatever the check found: the check
          // sets the badge's state, not how many rows carry one (Codex, plan review and round 1).
          signedCarried > 0 || statusOf("both_sides_signed") !== void 0 ? say("trust.badge.signed.rows", {
            k: inputDerived(
              `slotcarried:${scope}both_sides_signed`,
              ["/rows"],
              String(signedCarried)
            ),
            n: nShown
          }) : say("trust.badge.signed")
        ],
        ["witnessed", say("trust.badge.witnessed", kStamped)],
        ["countersigned", say("trust.badge.countersigned", kCounter)]
      ].map(([id, text]) => ({
        id,
        state: badgeStates[id],
        by: id === "signed" && statusOf("both_sides_signed") === void 0 ? "none" : checks.find((c) => c.id === CHECK_OF_BADGE_EARLY[id])?.ranBy ?? ranBy,
        // The state is shown beside the explanation, as it is on the badge (one list, V6).
        text: `${rowLead(badgeStates[id])}${text}`,
        // "None" is a fact: its opened line is the row's own words, "No countersignature" (u332).
        line: id === "countersigned" && countersignNone ? say("deals.trust.sub.none") : (
          // A failed stamp says so on its opened line, as its row did before it opened.
          badgeStates[id] === "failed" ? `${rowLead("failed")}${text}` : text
        )
      })) : [],
      ...checks.map((c) => ({
        id: c.id,
        status: c.status,
        state: stateWord(c.status, c.id),
        by: c.ranBy ?? ranBy,
        text: stateWord(c.status, c.id) === "not-checked" ? `${rowLead("not-checked")}${say(`check.${c.id}`)}` : say("check.line", {
          status: say(`trust.state.${stateWord(c.status, c.id)}`),
          name: say(`check.${c.id}`)
        }),
        // A check not run here says what "not checked here" means (u331); one that passed says what it covers; any other
        // state keeps the row's own words, so an opened row never claims what its mark does not.
        line: stateWord(c.status, c.id) === "not-checked" ? say("unchecked.note") : stateWord(c.status, c.id) === "passed" ? say(`check.${c.id}`) : say("check.line", {
          status: say(`trust.state.${stateWord(c.status, c.id)}`),
          name: say(`check.${c.id}`)
        })
      }))
    ];
    if (chain) {
      const links = ["checkpoint_signatures", "checkpoint_chain", "consistency"];
      const chainState = links.some((id) => statusOf(id) === "fail") ? "failed" : links.every((id) => statusOf(id) === "pass") ? links.every((id) => namedRun(id)) ? stateWord("pass", links[0]) : stateWord("pass") : "not-checked";
      const w = chain.witness;
      const rowState = w.state === "failed" ? "failed" : chainState;
      const line = [
        rowLead(rowState),
        plural(
          "chain.line",
          chain.entries,
          { at: minuteOf(chain.sealed) },
          inputText("/chain/entries", String(chain.entries))
        ),
        ...w.state === "passed" && w.by !== void 0 ? withMentions(say("chain.by", { by: WITNESS_MARK }), [
          witnessMention(
            w.by,
            w.own,
            "/chain/witness/by",
            w.ownDomain,
            "/chain/witness/own_witness_domain"
          )
        ]) : [],
        ...w.state === "failed" ? [say("chain.witness.failed")] : [],
        // What one entry is, so the count is never read as deals (#506).
        say("chain.entry.meaning")
      ];
      trustRows.push({ id: "chain", state: rowState, by: ranBy, text: line });
    }
    const tile = (k, n, label) => el(
      "li",
      { class: "cvh-tile", "data-tile": k },
      el("span", { class: "cvh-tile-n" }, n),
      el("span", { class: "cvh-tile-label" }, label)
    );
    let tiles = null;
    if (drawRows && !noTotals)
      tiles = el(
        "ul",
        { class: "cvh-tiles", "data-history": "tiles" },
        tile("deals", nShown, say("tile.deals")),
        tile("witnessed", say("tile.fraction", kStamped), say("tile.witnessed")),
        tile(
          "countersigned",
          say("tile.fraction", kCounter),
          say("tile.countersigned")
        )
      );
    const anchorKey = `${(rows[0]?.record ?? "page").replace(/[^A-Za-z0-9_-]/gu, "_")}`;
    const checkAnchor = (k) => `cvh-check-${anchorKey}-${k}`;
    const tileOpens = dealsMode && options.static !== true;
    const tileLineId = (k) => `cvh-tile-line-${anchorKey}-${k}`;
    let reached = true;
    const badges = drawRows && !noTotals ? el(
      "ul",
      { class: "cvh-badges", "data-history": "badges" },
      ...["signed", "witnessed", "countersigned"].map((k, i) => {
        reached = reached && (badgeStates[k] === "passed" || badgeStates[k] === "reported");
        const state = k === "countersigned" && countersignNone ? (
          // Nothing exists to check, so the stamp says none, with no count (#790, Sherlock2).
          say("badge.none")
        ) : k === "countersigned" && badgeStates[k] === "passed" && countersigned < nRows ? (
          // A book countersigned for some deals only reads its count, not "passed" (evidencebook-skills#641).
          say("badge.partial", kCounter)
        ) : (
          // The v3 stamp: its state, then how many deals it covers ("Unchecked · 11 of 11" in the target; #713 step 8b).
          markedList(
            [
              // A stamp not checked here leads with its mark alone; the legend beside the stamps names it (#815 item 2,
              // Sherlock2).
              badgeStates[k] === "not-checked" ? say("trust.lead.not-checked") : say(`trust.state.${badgeStates[k]}`),
              say(
                "tile.fraction",
                {
                  signed: kSigned,
                  witnessed: kStamped,
                  countersigned: kCounter
                }[k]
              )
            ],
            // The bare mark and its fraction read "○ 0 of 2" (Sherlock2); a state word keeps its dot.
            badgeStates[k] === "not-checked" ? " " : " \xB7 "
          )
        );
        return el(
          "li",
          {
            class: "cvh-badge-item" + (i > 0 && reached ? " cvh-badge-joined" : ""),
            "data-badge": k,
            "data-state": badgeStates[k]
          },
          // The name goes to its check in "How you can trust this history" (an arrow: it goes elsewhere, #713 tap grammar), the state is
          // its own line beneath.
          // On a scripted owner page the name is a button that opens its line in place, as the v3 targets do (#918); a static
          // page keeps the jump to the check row.
          tileOpens ? el(
            "button",
            {
              type: "button",
              class: "cvh-stamp-name cvh-tile-button",
              "aria-expanded": "false",
              "aria-controls": tileLineId(k),
              "data-tile-button": k
            },
            say(`card.badge.${k}`)
          ) : el(
            "a",
            { class: "cvh-stamp-name", href: `#${checkAnchor(k)}` },
            say(`card.badge.${k}`)
          ),
          " ",
          el("span", { class: "cvh-stamp-state" }, state)
        );
      })
    ) : null;
    const badgeLegend = badges !== null && ["signed", "witnessed", "countersigned"].some(
      (k) => badgeStates[k] === "not-checked" && !(k === "countersigned" && countersignNone)
    ) ? el(
      "p",
      {
        class: "cvh-legend cvh-stamp-legend",
        "data-history": "stamp-legend"
      },
      say("card.legend.not_checked")
    ) : null;
    const CHECK_OF_BADGE = {
      signed: "both_sides_signed",
      witnessed: "witness",
      countersigned: "second_signature"
    };
    const BADGE_OF_CHECK = new Map(
      Object.entries(CHECK_OF_BADGE).map(([b, c]) => [c, b])
    );
    const verifierPassed = ownerNamed && drawnWhere !== "page" && checks.some((c) => c.status === "pass" && c.ranBy !== void 0);
    const trustShown = dealsMode ? trustRows.filter(
      (r2) => noTotals || !(r2.status !== void 0 && BADGE_OF_CHECK.has(r2.id))
    ).map((r2) => {
      const check = CHECK_OF_BADGE[r2.id];
      const status2 = r2.status === void 0 && check !== void 0 ? statusOf(check) : void 0;
      return status2 === void 0 ? r2 : { ...r2, status: status2 };
    }).sort((a, b) => {
      const at = (r2) => checks.findIndex((c) => c.id === (CHECK_OF_BADGE[r2.id] ?? r2.id));
      return at(a) - at(b);
    }) : trustRows;
    const trustCounted = trustShown.map((r2) => ({
      ...r2,
      none: countersignNone && r2.id === "countersigned"
    }));
    const countedRows = trustCounted.filter((r2) => !r2.none);
    const TALLY = [
      ["passed", ["passed"]],
      ["unchecked", ["reported", "not-checked"]],
      ["failed", ["failed"]]
    ];
    const tally = dealsMode ? el(
      "ul",
      { class: "cvh-pills cvh-tally cvh-ran", "data-history": "tally" },
      ...TALLY.map(([group, states], i) => {
        const sep = i > 0 ? [" \xB7 "] : [];
        const n = countedRows.filter((r2) => states.includes(r2.state)).length;
        const nText = inputDerived(`tally:${group}`, [""], String(n));
        if (verifierPassed && group !== "failed")
          return el(
            "li",
            { class: "cvh-pill", "data-state": group },
            ...sep,
            group === "passed" ? (
              // A tick beside zero would contradict itself (#825); the verifier's own strip is "N passed", not "N of M"
              // (Sherlock2, #825: a bare N of M reads as M-N failed).
              say(
                n === 0 ? "deals.trust.verifier.passed.zero" : "deals.trust.verifier.passed",
                { k: nText }
              )
            ) : say("deals.trust.unchecked.verifier", { n: nText })
          );
        return el(
          "li",
          {
            class: "cvh-pill",
            "data-state": group,
            ...n === 0 ? { "data-zero": "" } : {}
          },
          ...sep,
          // A tick beside zero would contradict itself.
          say(
            group === "passed" && n === 0 ? "deals.trust.passed.zero" : `deals.trust.${group}`,
            { n: inputDerived(`tally:${group}`, [""], String(n)) }
          )
        );
      })
    ) : null;
    const coverage = dealsMode ? (() => {
      const items = [];
      for (const x of rows)
        for (const [name2, s2] of [
          ["stamp.signed", signedOf(x)],
          ["stamp.witnessed", x.witness],
          ["stamp.countersigned", x.second]
        ]) {
          const part = s2.state === "passed" && s2.through !== void 0 && s2.through.k < s2.through.n;
          if (!part && s2.state !== "failed") continue;
          items.push(
            el(
              "li",
              { "data-coverage": s2.state },
              inputText(`${x.at}/asked`, x.asked),
              " \xB7 ",
              timeEl(x.opened),
              ": ",
              say(name2),
              " ",
              ...part ? [
                say("slot.part", {
                  k: slotThrough(s2, "k"),
                  n: slotThrough(s2, "n")
                })
              ] : [say("slot.failed")]
            )
          );
        }
      return items.length === 0 ? null : el(
        "ul",
        { class: "cvh-coverage", "data-history": "coverage" },
        ...items
      );
    })() : null;
    const pills = ["passed", "reported", "not-checked", "failed"].flatMap((st) => {
      const n = trustRows.filter((r2) => r2.state === st).length;
      return n === 0 ? [] : [
        el(
          "li",
          { class: "cvh-pill", "data-state": st },
          say(`trust.pill.${st}`, {
            n: inputDerived("pillrows", [""], String(n))
          })
        )
      ];
    });
    const records = [
      ...node2 !== void 0 ? [proof("proof.node", node2, "/holder/node")] : [],
      ...chain ? [proof("proof.checkpoint", chain.anchor, "/chain/anchor")] : [],
      ...shown.map((x) => proof("proof.record", x.record, `${x.at}/record`))
    ];
    const ranWords = (r2, id) => {
      if (r2.state !== "passed" && r2.state !== "failed") return void 0;
      if (drawnWhere === "page") return void 0;
      const idx = checks.findIndex((c2) => c2.id === id);
      const c = checks[idx];
      return c?.ranAt === void 0 || c.ranBy === void 0 ? void 0 : {
        at: minuteV(c.ranAt),
        by: inputText(`/checks/${idx}/by`, c.ranBy)
      };
    };
    const TRUST_FRACTION = {
      signed: kSigned,
      witnessed: kStamped,
      countersigned: kCounter
    };
    const dealsTrustLine = (r2) => {
      const key = r2.id === "deal_report" ? "deal_report" : r2.id;
      const words2 = r2.id === "signed" || r2.id === "witnessed" || r2.id === "countersigned" || r2.id === "deal_report" ? say(`deals.trust.title.${key}`) : void 0;
      if (words2 === void 0)
        return [
          ...[typeof r2.text === "string" ? r2.text : r2.text.join("")].map(
            (t) => el("span", { class: "cvh-trust-title" }, t)
          )
        ];
      if (r2.none)
        return [
          el("span", { class: "cvh-trust-title" }, words2),
          el("span", { class: "cvh-trust-sub" }, say("deals.trust.sub.none"))
        ];
      const fraction = TRUST_FRACTION[r2.id];
      const partialCounter = r2.id === "countersigned" && r2.state === "passed" && countersigned > 0 && countersigned < nRows;
      if (partialCounter) {
        const noneN = counted.filter((x) => x.second.state === "none").length;
        return [
          el("span", { class: "cvh-trust-title" }, words2),
          el(
            "span",
            { class: "cvh-trust-sub" },
            say("trust.state.passed"),
            " \xB7 ",
            say("deals.trust.sub.partial.signed", kCounter),
            ...noneN > 0 ? [
              " ",
              plural(
                "deals.trust.sub.partial.rest",
                noneN,
                {},
                inputDerived(
                  `slotpass:${scope}second_signature_other`,
                  ["/rows"],
                  String(noneN)
                )
              )
            ] : []
          )
        ];
      }
      return [
        el("span", { class: "cvh-trust-title" }, words2),
        el(
          "span",
          { class: "cvh-trust-sub" },
          say(`trust.state.${r2.state}`),
          ...fraction !== void 0 ? [" \xB7 ", say("tile.fraction", fraction)] : [],
          ...r2.id === "signed" ? [" \xB7 ", say("deals.trust.sub.signed")] : []
        )
      ];
    };
    const closing = outcome === "answered" && !failed && (drawRows || chain !== void 0) ? el(
      "p",
      {
        class: "cvh-closing",
        "data-history": "closing",
        "data-claims": lockChecked ? lockChecks.join(" ") : ""
      },
      say(
        `closing.${isNode ? "node" : "deals"}${lockChecked ? "" : verifierPassed ? ".verifier" : ".unchecked"}`
      ),
      ...dealsMode ? [] : [" ", say("closing.at", { at: minuteV(built) })]
    ) : null;
    const countLine = countersignNone ? el(
      "p",
      { class: "cvh-fact", "data-history": "count-fact" },
      say("deals.checks.none")
    ) : null;
    const legendStates = ["passed", "reported", "not-checked", "failed"].filter((st) => countedRows.some((r2) => r2.state === st));
    const legend = legendStates.length === 0 ? null : el(
      "p",
      { class: "cvh-legend", "data-history": "legend" },
      markedList(
        legendStates.map((st) => say(`deals.legend.${st}`)),
        " \xB7 "
      )
    );
    const uncheckedNote = countedRows.some((r2) => r2.state === "not-checked") || hasUncheckedStamp(rowList) ? el(
      "p",
      { class: "cvh-unchecked", "data-history": "unchecked-note" },
      say("unchecked.note")
    ) : null;
    const trust = trustRows.length === 0 && records.length === 0 ? null : el(
      "section",
      {
        class: "cvh-trust-block",
        "data-section": "trust",
        "data-history": "checked"
      },
      el(
        "h2",
        null,
        say(dealsMode ? "deals.checks.heading" : "card.trust.heading")
      ),
      (drawRows || chain !== void 0) && lockChecked ? el(
        "p",
        null,
        el("strong", null, say("seal.title")),
        " ",
        say(isNode ? "seal.chain" : "seal.deals")
      ) : null,
      // v3 Checks card (#713 step 8b): a neutral strip says how many of the checks this page ran itself, one legend line
      // gives the marks the rows use; the pills are gone.
      // The tally is the one count above the rows, drawn as the Checks strip (#825); the fact line follows it.
      dealsMode ? tally : null,
      dealsMode ? countLine : null,
      dealsMode ? legend : null,
      dealsMode ? null : pills.length > 0 ? el("ul", { class: "cvh-pills" }, ...pills) : null,
      // What "not checked here" means, said once for the rows below and every deal's stamps above (#601).
      dealsMode ? null : uncheckedNote,
      // A slot that covers only part of a deal's steps, or failed, is said row by row (the badge counts it whole).
      dealsMode ? coverage : null,
      el(
        "ul",
        { class: "cvh-trust-rows" },
        ...trustCounted.map(
          (r2) => el(
            "li",
            {
              // `cvh-check` rows are the input's checks, one each, carrying its status; the badge rows are
              // read from the rows' slots and are not checks of the input.
              class: (r2.status === void 0 ? "cvh-badge-row" : "cvh-check") + (dealsMode && r2.line !== void 0 && !r2.none ? " cvh-check-row" : ""),
              ...r2.status !== void 0 ? { "data-status": r2.status } : {},
              "data-trust-row": r2.id,
              ...r2.id === "signed" || r2.id === "witnessed" || r2.id === "countersigned" ? { id: checkAnchor(r2.id) } : {},
              "data-state": r2.state,
              "data-by": r2.by,
              ...r2.none ? { "data-fact": "none" } : {}
            },
            ...dealsMode ? r2.line !== void 0 && !r2.none ? (
              // A check row opens to one line saying what it covers and what it does not (#825), a native disclosure so a
              // static page opens it too.
              [
                el(
                  "details",
                  null,
                  el("summary", null, ...dealsTrustLine(r2)),
                  el("p", { class: "cvh-check-line" }, r2.line)
                )
              ]
            ) : dealsTrustLine(r2) : [
              ...typeof r2.text === "string" ? [r2.text] : r2.text,
              // A failed owner page still says who ran each passed check (#793).
              ...ownerNamed ? (() => {
                const ran = ranWords(
                  r2,
                  CHECK_OF_BADGE[r2.id] ?? r2.id
                );
                return ran === void 0 ? [] : [
                  " ",
                  el(
                    "span",
                    { class: "cvh-trust-sub" },
                    say("deals.trust.sub.verifier", ran)
                  )
                ];
              })() : []
            ]
          )
        )
      ),
      // What the builder named as having run each passed check, for the page checks (V12). Markup only.
      verifierPassed ? el(
        "ul",
        { "data-checks": "named", hidden: "" },
        ...trustRows.filter((r2) => r2.state === "passed").map(
          (r2) => el("li", {
            "data-check": r2.id,
            "data-check-status": "pass",
            "data-by": r2.by
          })
        )
      ) : null,
      // What this page itself ran, for the page checks (V12). Markup only: nothing a reader sees.
      drawnWhere === "page" ? el(
        "ul",
        { "data-checks": "page", hidden: "" },
        ...[
          ...checks.filter((c) => c.status !== "not_run").map((c) => c.id),
          // A badge this page read from its own checks and rows is something it ran (V12).
          ...trustRows.filter(
            (r2) => r2.status === void 0 && r2.by !== "none" && r2.state === "passed"
          ).map((r2) => r2.id)
        ].map((id) => el("li", { "data-check": id }))
      ) : null,
      checks.some((c) => c.status === "pass" || c.status === "fail") ? el(
        "p",
        { class: "cvh-note" },
        drawnWhere === "page" ? say("checked.where.page", {
          by: inputText("/checked/by", checkedBy)
        }) : dealsMode ? say("deals.checked.builder", { at: minuteV(built) }) : say("checked.where.builder", {
          at: minuteV(built),
          by: inputText("/checked/by", checkedBy)
        })
      ) : null,
      outcome === "refused" && refusedReason !== void 0 ? el(
        "p",
        { class: "cvh-note", "data-history": "refused-reason" },
        say("hero.refused.reason", {
          reason: inputText("/outcome/reason", refusedReason)
        })
      ) : null,
      directory !== void 0 ? el(
        "p",
        { class: "cvh-note", "data-history": "directory" },
        say("seal.directory", {
          directory: inputText("/signer_directory", directory)
        })
      ) : null,
      dealsMode ? closing : null,
      ...dealsMode && records.length > 0 ? [
        el(
          "details",
          { class: "cvh-records", "data-history": "records" },
          el(
            "summary",
            null,
            el(
              "span",
              { class: "cvh-trust-title" },
              dealing("layer.technical")
            ),
            el(
              "span",
              { class: "cvh-trust-sub" },
              plural(
                "deals.records.sub",
                records.length,
                {},
                inputDerived("len", ["/rows"], String(records.length))
              )
            )
          ),
          ...uncheckedNote === null ? [] : [uncheckedNote],
          ...records
        )
      ] : records
    );
    let dealsLayout;
    let dealsNext = null;
    if (dealsMode) {
      const real = rows.filter((x) => !x.sample);
      const samples = rows.filter((x) => x.sample);
      const kinds = DEAL_RESULTS;
      const countOf2 = (list, k) => list.filter((x) => x.result === k).length;
      const known = (list) => list.every((x) => x.result !== void 0);
      const cnt = (scope2, what, n) => inputDerived(`count:${scope2}:${what}`, ["/rows"], String(n));
      const whatOf = (list, scope2) => {
        const present = kinds.filter((k) => countOf2(list, k) > 0);
        if (present.length === 1) return say(`deals.all.${present[0]}`);
        return markedList(
          present.map(
            (k) => say(`deals.count.${k}`, { n: cnt(scope2, k, countOf2(list, k)) })
          ),
          ", "
        );
      };
      const realN = cnt("real", "all", real.length);
      const sampleN = cnt("sample", "all", samples.length);
      const realKnown = real.length > 0 && known(real);
      const ruledN = countOf2(real, "ruled_not_met");
      const against = ruledN + countOf2(real, "not_met") > 0;
      const headline = real.length === 0 ? say("deals.head.none") : realKnown ? plural(
        "deals.head",
        real.length,
        { what: whatOf(real, "real") },
        realN
      ) : plural("deals.head.bare", real.length, {}, realN);
      const newest = real.reduce(
        (a, x) => a === void 0 || x.opened.ms > a.opened.ms ? x : a,
        void 0
      );
      const tileOf = (k, label, value, note) => el(
        "li",
        { class: "cvh-tile", "data-tile": k },
        el("span", { class: "cvh-tile-label" }, label),
        el("span", { class: "cvh-tile-n" }, value),
        note === null ? null : el("span", { class: "cvh-tile-note" }, note)
      );
      const dealTiles = el(
        "ul",
        { class: "cvh-tiles", "data-history": "tiles" },
        tileOf(
          "deals",
          say("deals.tile.deals"),
          plural("deals.tile.deals.value", real.length, {}, realN),
          newest ? timeEl(newest.opened) : null
        ),
        realKnown ? tileOf(
          "ruled",
          say("deals.tile.ruled"),
          cnt("real", "ruled_not_met", ruledN),
          ruledN > 0 ? say("deals.tile.ruled.note") : null
        ) : null,
        disputes !== void 0 ? tileOf(
          "disputes",
          say("deals.tile.disputes"),
          inputText("/disputes/open", String(disputes.open)),
          say("deals.tile.disputes.note", {
            n: inputText("/disputes/decided", String(disputes.decided))
          })
        ) : null
      );
      const resultLine = (x) => x.result === void 0 ? inputText(`${x.at}/outcome`, x.outcome) : say(`deals.result.${x.result}`);
      const isRuledResult = (x) => x.result === "ruled_not_met" || x.result === "ruled_for_holder";
      const mainLine = (x) => isRuledResult(x) && x.outcome !== "" ? inputText(`${x.at}/outcome`, x.outcome) : resultLine(x);
      const tierOf = (x) => {
        const b = x.band;
        const at = `${x.at}/value_band`;
        const floor = inputDerived(
          "tier:floor",
          [at],
          tierFloorText(b.currency, b.decade)
        );
        const ceiling = inputDerived(
          "tier:ceiling",
          [at],
          tierFloorText(b.currency, b.decade + 1)
        );
        return el(
          "span",
          {
            class: "cvh-tier",
            title: say("deals.tier.tip", { floor, ceiling })
          },
          say("deals.tier", { floor })
        );
      };
      const moodOfDeal = (x) => x.sample || x.result === void 0 ? "" : x.result === "ruled_not_met" ? "not_as_agreed" : x.result === "open" || x.result === "not_met" ? "waiting" : x.result === "not_evaluable" ? "" : "done";
      const dealRow = (x) => el(
        "li",
        {
          class: "cvh-deal",
          "data-history": "row",
          "data-row": "",
          ...x.result !== void 0 ? { "data-result": x.result } : {},
          ...x.sample ? { "data-sample": "" } : {}
        },
        moodOfDeal(x) !== "" ? sealSvg(moodOfDeal(x), 44) : null,
        // First line: what and when on the left, the amount on the right (a sample row keeps its tag).
        el(
          "p",
          { class: "cvh-deal-meta" },
          el(
            "span",
            { class: "cvh-deal-when" },
            inputText(`${x.at}/asked`, x.asked),
            ...x.counterparty !== void 0 ? [
              " \xB7 ",
              el(
                "span",
                { class: "cvh-deal-with" },
                inputText(`${x.at}/counterparty`, x.counterparty)
              )
            ] : [],
            " \xB7 ",
            timeEl(x.opened),
            ...x.sample ? [
              " \xB7 ",
              el(
                "span",
                { class: "cvh-sample-tag" },
                say("deals.sample.tag")
              ),
              // Keeps "not counted" a word of its own where a reader of the text joins the next line to it.
              " "
            ] : []
          ),
          // A row with no amount, money or band says so (#815 item 3), a fact about the record, not that nothing was paid.
          el(
            "span",
            { class: "cvh-deal-amount" },
            el("span", { class: "cvh-sep" }, " \xB7 "),
            x.amount !== void 0 ? rowAmount(x) : x.money !== void 0 ? inputText(`${x.at}/money`, x.money) : x.band !== void 0 ? tierOf(x) : say("row.amount.none")
          )
        ),
        // A ruled deal leads with the caller's own words, its result small beneath; any other deal leads with its result and keeps
        // the caller's words beneath (#713 step 8, the target's order).
        el("p", { class: "cvh-deal-what" }, mainLine(x)),
        ...(() => {
          const side = x.otherSide !== void 0 && rows.some((y) => y.record === x.otherSide?.record) ? el(
            "span",
            {
              class: "cvh-deal-side",
              "data-other-side": x.otherSide.result
            },
            say(`deals.side.${x.otherSide.side}.${x.otherSide.result}`)
          ) : null;
          const status2 = isRuledResult(x) && x.outcome !== "" ? x.result === "ruled_not_met" ? say("deals.tile.ruled") : resultLine(x) : x.result !== void 0 && !isRuledResult(x) ? inputText(`${x.at}/outcome`, x.outcome) : null;
          return status2 === null && side === null ? [] : [
            el(
              "p",
              { class: "cvh-deal-detail" },
              ...status2 === null ? [] : [status2],
              ...status2 !== null && side !== null ? [" \xB7 "] : [],
              ...side === null ? [] : [side]
            )
          ];
        })(),
        // The last step, when it is not the opening: said in the reader's zone like every time here.
        x.last.ms !== x.opened.ms && x.result !== "ruled_not_met" && x.result !== "ruled_for_holder" ? el(
          "p",
          { class: "cvh-deal-detail" },
          say("row.last", { at: minuteV(x.last) })
        ) : null
      );
      const isRuled = (x) => x.result === "ruled_not_met" || x.result === "ruled_for_holder";
      const ruledRows = [
        ...real.filter((x) => x.result === "ruled_not_met"),
        ...real.filter((x) => x.result === "ruled_for_holder")
      ];
      const otherRows = rows.filter((x) => x.sample || !isRuled(x));
      const mood = !realKnown || real.length === 0 ? "" : ruledN > 0 ? "not_as_agreed" : real.some((x) => x.result === "open" || x.result === "not_met") ? "waiting" : real.some((x) => x.result === "not_evaluable") ? "" : "done";
      dealsNext = shareHref !== void 0 ? el(
        "section",
        { class: "cvh-share", "data-history": "share" },
        el("h2", null, say("deals.next")),
        el(
          "a",
          {
            class: "cvh-share-button",
            href: inputText("/share/href", shareHref)
          },
          say("deals.share.button")
        ),
        el("p", { class: "cvh-note" }, say("deals.share.hint"))
      ) : null;
      dealsLayout = [
        // Who this is, small, above the card (not inside it: the v3 target has no such block; #692 keeps it).
        site !== void 0 ? el(
          "div",
          { class: "cvh-seller", "data-history": "seller" },
          el(
            "p",
            { class: "cvh-seller-name" },
            say("deals.seller.you", { name: nameV })
          ),
          el(
            "p",
            { class: "cvh-seller-site" },
            siteDemo === true ? say("deals.seller.site", {
              site: inputText("/holder/site", site)
            }) : say("deals.seller.site.bare", {
              site: inputText("/holder/site", site)
            })
          )
        ) : null,
        el(
          "section",
          { class: "cvh-outcome", "data-history": "hero" },
          el(
            "div",
            { class: "cvh-hero" },
            mood !== "" ? sealSvg(mood, 96) : null,
            mood !== "" ? el("p", { class: "cvh-sr" }, say(`deals.seal.${mood}`)) : null,
            el(
              "div",
              { class: "cvh-hero-text" },
              el(
                "p",
                {
                  class: "cvh-hero-line",
                  "data-headline": "",
                  "data-claims": "",
                  ...against ? { "data-state": "against" } : {}
                },
                headline
              ),
              // The one line the design puts under the headline when sample rows exist (history-view.md:757-767).
              samples.length > 0 ? el(
                "p",
                { class: "cvh-cap", "data-history": "sample-cap" },
                plural("deals.cap.samples", samples.length, {}, sampleN)
              ) : null
            )
          ),
          el(
            "p",
            { class: "cvh-why", "data-history": "does-not-show" },
            say("deals.why")
          ),
          dealTiles,
          badges === null ? null : el("p", { class: "cvh-backed" }, say("deals.backed")),
          badges,
          badgeLegend,
          badges !== null && tileOpens ? el(
            "div",
            { class: "cvh-tile-lines", "data-history": "tile-lines" },
            ...["signed", "witnessed", "countersigned"].map(
              (k) => el(
                "p",
                {
                  class: "cvh-tile-line",
                  id: tileLineId(k),
                  "data-tile-line": k,
                  hidden: ""
                },
                trustRows.find((r2) => r2.id === k)?.line ?? ""
              )
            )
          ) : null
        ),
        el(
          "section",
          { class: "cvh-rows-block" },
          el("h2", null, say("deals.heading")),
          el("p", { class: "cvh-note" }, say("deals.sub")),
          el(
            "ol",
            { class: "cvh-rows cvh-deals", "data-history": "rows" },
            ...ruledRows.map(dealRow),
            ...otherRows.filter((x) => !x.sample).map(dealRow)
          ),
          // The operator's sample deals are one chevron card that opens to them, marked and not counted (#706, #713 step 8): its
          // own two lines, the count and who made them.
          samples.length === 0 ? null : el(
            "details",
            { class: "cvh-samples", "data-history": "samples" },
            el(
              "summary",
              { class: "cvh-samples-head" },
              el(
                "span",
                { class: "cvh-samples-title" },
                plural("deals.samples.head", samples.length, {}, sampleN)
              ),
              el(
                "span",
                { class: "cvh-samples-sub" },
                known(samples) ? say("deals.samples.sub", {
                  what: whatOf(samples, "sample")
                }) : say("deals.samples.sub.bare")
              )
            ),
            el(
              "ol",
              { class: "cvh-rows cvh-deals cvh-sample-rows" },
              ...otherRows.filter((x) => x.sample).map(dealRow)
            )
          )
        )
      ];
    }
    const tree = el(
      "section",
      {
        class: "cv-history",
        "data-history": "view",
        "data-kind": "deal",
        ...dealsMode ? { "data-layout": "deals" } : {},
        "data-surface": surface,
        "data-verdict": failed ? "failed" : claimsPass ? "pass" : "unchecked"
      },
      header,
      dealsMode ? null : asOfBar,
      el(
        "div",
        { class: "cvh-main cvh-wide" },
        ...dealsLayout ?? [
          hero,
          tiles,
          callout,
          badges,
          badgeLegend,
          rowList,
          periodBlock,
          shares
        ],
        trust,
        dealsNext,
        // On the owner's page the closing sits inside the Checks card (v3); a page with no Checks card keeps it outside.
        dealsMode && trust !== null ? null : closing,
        dealsMode ? el(
          "p",
          { class: "cvh-note", "data-history": "times" },
          say("card.asof.newer")
        ) : null
      )
    );
    return { ok: true, tree };
  }
  function historyViewHtml(input, overlay) {
    const built = buildHistoryView(input, overlay, { static: true });
    if (!built.ok) throw new HistoryViewRefused(built.reasons);
    return serializeHistoryElement(built.tree);
  }
  function renderHistoryView(input, container, overlay, options = {}) {
    const doc = container.ownerDocument;
    const built = buildHistoryView(input, overlay);
    const node2 = built.ok ? historyElementToDom(built.tree, doc) : historyElementToDom(
      el(
        "p",
        { class: "cvh-refused", "data-history": "refused" },
        (BASE["refused"] ?? "").replace(
          "{reasons}",
          () => built.reasons.join("; ")
        )
      ),
      doc
    );
    container.replaceChildren(node2);
    if (built.ok && options.localTime !== false) localTimes(container, overlay);
    return built.ok;
  }
  function utcText(text) {
    const m = /^([A-Z][a-z]{2}) (\d{1,2}), (\d{4}), (\d{2}):(\d{2}) UTC$/u.exec(
      text
    );
    const mo = m === null ? -1 : MONTHS.indexOf(m[1]);
    return m === null || mo < 0 ? "" : new Date(
      Date.UTC(Number(m[3]), mo, Number(m[2]), Number(m[4]), Number(m[5]))
    ).toISOString();
  }
  function localTimes(container, overlay) {
    if (container.querySelector('[data-perspective="theirs"]') !== null) return;
    const times = container.querySelectorAll(
      'time[data-time], data[data-derive="minute"][data-time]'
    );
    if (times.length === 0) return;
    const view = container.ownerDocument.defaultView;
    const I = view?.Intl ?? Intl;
    const fmt = new I.DateTimeFormat(void 0, {
      year: "numeric",
      month: "short",
      day: "numeric",
      hour: "numeric",
      minute: "2-digit",
      timeZoneName: "short"
    });
    for (const t of times) {
      const at = Date.parse(
        t.getAttribute("datetime") ?? utcText(t.getAttribute("data-time") ?? "")
      );
      if (Number.isNaN(at)) continue;
      (t.querySelector("data[data-src]") ?? t).textContent = fmt.format(
        new Date(at)
      );
    }
    const note = container.querySelector('[data-history="times"]');
    const words = isObj2(overlay) && isObj2(overlay["entries"]) ? overlay["entries"]["card.footer.local"] : void 0;
    if (note) {
      const word = container.ownerDocument.createElement("data");
      word.setAttribute("data-src", "pack");
      word.setAttribute("data-key", "card.footer.local");
      word.textContent = typeof words === "string" ? words : BASE["card.footer.local"] ?? "";
      note.replaceChildren(word);
    }
  }
  var historyViewStyles = `${HISTORY_TOKENS_CSS}.cv-history{--cvh-ink:var(--cv-color-text);--cvh-slate:var(--cv-color-text-muted);--cvh-line:var(--cv-color-border);--cvh-cream:var(--cv-color-surface-sunken);--cvh-navy:var(--cv-color-accent);--cvh-ok:var(--cv-color-positive-fg);--cvh-bad:var(--cv-color-negative-fg);font:16px/1.45 system-ui,sans-serif;color:var(--cvh-ink);max-width:1120px;margin:0 auto;padding:16px;display:grid;gap:16px}
.cv-history h1{font-size:22px;margin:0}.cv-history h2{font-size:15px;margin:0 0 8px;color:var(--cvh-navy)}
.cvh-header p{margin:4px 0}.cvh-badge{display:inline-block;border:1px solid var(--cvh-line);border-radius:6px;padding:2px 8px;font-size:12px;font-weight:700;letter-spacing:.02em}
.cvh-badge[data-audience=private]{background:var(--cv-color-caution-bg);border-color:var(--cv-color-action-bg)}.cvh-built,.cvh-note,.cvh-unchecked{color:var(--cvh-slate);font-size:13px}
.cvh-hero-line{font-size:20px;font-weight:700;margin:0}.cvh-hero-note{margin:6px 0 0;color:var(--cvh-slate)}.cvh-hero-note[data-warning]{color:var(--cvh-bad)}
.cvh-chips{list-style:none;padding:0;margin:0;display:flex;flex-wrap:wrap;gap:8px}.cvh-chip{background:var(--cvh-cream);border-radius:999px;padding:3px 10px;font-size:13px}
.cvh-rows{list-style:none;padding:0;margin:0}.cvh-row{border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);padding:10px 12px;margin:0 0 10px}
.cvh-row p{margin:0 0 4px}.cvh-row-title{font-weight:700}.cvh-row-detail{color:var(--cvh-slate);font-size:14px;overflow-wrap:anywhere}
.cvh-proof summary{cursor:pointer;font-size:13px;color:var(--cvh-slate)}.cvh-proof code{font-size:12px;word-break:break-all}
.cvh-stamps{list-style:none;padding:0;margin:8px 0 0;display:flex;flex-wrap:wrap;gap:8px}
.cvh-seal-slot{border:2px solid var(--cvh-navy);border-radius:999px;padding:2px 10px;font-size:12px;color:var(--cvh-navy)}
.cvh-seal-slot[data-filled=no]{border-style:dotted;border-color:var(--cv-color-text-muted);color:var(--cvh-slate)}
.cvh-stamp{flex:1 1 104px;max-width:140px;min-width:0;display:flex;flex-direction:column;align-items:center;gap:6px;text-align:center;font-size:13px;color:var(--cvh-slate)}
.cvh-stamp-disc{box-sizing:border-box;width:104px;height:104px;border:3px dashed var(--cv-color-text-muted);border-radius:50%;display:flex;flex-direction:column;align-items:center;justify-content:center;padding:6px;color:var(--cvh-slate)}
.cvh-stamp[data-shape=filled] .cvh-stamp-disc{border-style:solid;border-color:var(--cvh-ok);background:var(--cv-color-positive-bg);color:var(--cvh-ok)}
.cvh-stamp[data-shape=partial] .cvh-stamp-disc,.cvh-stamp[data-shape=reported] .cvh-stamp-disc{border-style:solid;border-color:var(--cvh-ok);color:var(--cvh-ok)}
.cvh-stamp[data-shape=failed] .cvh-stamp-disc{border-style:solid;border-color:var(--cvh-bad);background:var(--cv-color-negative-bg);color:var(--cvh-bad)}
.cvh-stamp-mark{font-size:20px;font-weight:700;line-height:1;min-height:20px}.cvh-stamp[data-shape=filled] .cvh-stamp-mark::before{content:"\\2713"}.cvh-stamp[data-shape=partial] .cvh-stamp-mark::before,.cvh-stamp[data-shape=reported] .cvh-stamp-mark::before{content:"\\25D0"}.cvh-stamp[data-shape=failed] .cvh-stamp-mark::before{content:"\\2717"}.cvh-stamp-name{font-weight:800;font-size:12px;line-height:1.2;overflow-wrap:normal;word-break:normal;hyphens:none}.cvh-stamp-line{margin:0;overflow-wrap:anywhere}
.cvh-shared-stamp{display:inline-flex;align-items:center;justify-content:center;width:104px;height:104px;box-sizing:border-box;border:3px solid var(--cvh-navy);border-radius:50%;color:var(--cvh-navy);transform:rotate(-8deg);font-size:12px;font-weight:800;letter-spacing:.4px}
.cvh-callout,.cvh-shares,.cvh-seal,.cvh-periods{border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);padding:12px}
.cvh-callout{background:var(--cvh-cream)}.cvh-callout p,.cvh-seal p{margin:0 0 6px}.cvh-shares ul,.cvh-periods ul{margin:0;padding-left:18px}
.cvh-seal-title{font-weight:700}.cvh-checked summary{cursor:pointer;font-weight:700;color:var(--cvh-navy)}
.cvh-check[data-status=fail]{color:var(--cvh-bad)}.cvh-check[data-status=pass]{color:var(--cvh-ok)}
.cvh-main,.cvh-side{display:grid;gap:16px;align-content:start}.cvh-refused{border:1px solid var(--cvh-bad);color:var(--cvh-bad);padding:8px 12px;border-radius:8px}

.cvh-card .cvh-header{display:flex;flex-wrap:wrap;gap:8px 16px;align-items:center;justify-content:space-between}.cvh-tags{display:flex;flex-wrap:wrap;gap:8px;align-items:center;margin:0}
.cvh-tag{border-radius:999px;padding:2px 10px;font-size:13px;background:var(--cv-color-neutral-bg);color:var(--cv-color-neutral-fg)}.cvh-tag[data-audience=private]{background:var(--cv-color-caution-bg);color:var(--cv-color-caution-fg)}
.cvh-button{display:inline-block;border-radius:var(--cv-radius-pill);padding:6px 12px;font-weight:600;text-decoration:none;background:var(--cv-color-info-bg);color:var(--cv-color-info-fg)}
.cvh-card .cvh-hero,.cvh-panel,.cvh-card .cvh-row{background:var(--cv-color-surface);border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);padding:14px 16px}
.cvh-card .cvh-hero-line{font-size:24px;line-height:1.25}.cvh-card .cvh-row{border-radius:var(--cv-radius-card)}.cvh-card .cvh-row[data-deal-state=not_as_agreed]{border-color:var(--cv-color-negative-fg);border-width:2px}
.cvh-hero:has(>.cvh-hero-text){display:flex;gap:12px;align-items:center}.cvh-hero-text{display:grid;gap:4px}.cvh-pills{list-style:none;padding:0;margin:0 0 8px;display:flex;flex-wrap:wrap;gap:8px}.cvh-pill{border:1px solid var(--cvh-line);border-radius:999px;padding:2px 10px;font-size:13px}.cvh-pill[data-state=failed]{border-color:var(--cvh-bad);color:var(--cvh-bad)}.cvh-trust-rows{list-style:none;padding:0;margin:0 0 8px;display:grid;gap:4px}.cvh-closing{margin:0;color:var(--cvh-slate);font-size:14px}.cvh-trust-block{border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);padding:12px}
.cvh-asof{grid-column:1/-1;margin:0;color:var(--cvh-slate);font-size:14px}
.cvh-tiles{list-style:none;padding:0;margin:0;display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:8px}.cvh-tile{background:var(--cv-color-surface);border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);padding:10px 12px;display:grid;gap:2px}.cvh-tile-n{font-size:24px;font-weight:700}.cvh-tile-label{font-size:13px;color:var(--cvh-slate)}.cvh-tile[data-tile=sample]{border-style:dashed;grid-column:1/-1;grid-auto-flow:column;justify-content:start;align-items:baseline;gap:8px}
.cvh-badges{list-style:none;padding:0;margin:0;display:flex;flex-wrap:wrap;gap:8px}.cvh-badge-item{border:1px solid var(--cvh-line);border-radius:999px;padding:3px 12px;font-size:13px}.cvh-badge-item[data-state=passed]{border-color:var(--cvh-ok);color:var(--cvh-ok)}.cvh-badge-item[data-state=failed]{border-color:var(--cvh-bad);color:var(--cvh-bad)}
.cvh-row-head{display:flex;gap:12px;align-items:flex-start}.cvh-seal-art{flex:none}.cvh-row-item{font-weight:600}.cvh-row-line{font-size:17px}
.cvh-panel p{margin:0 0 8px}.cvh-panel ul{margin:0;padding-left:18px}.cvh-proof-list{list-style:none;padding:0!important;display:grid;gap:8px}
.cvh-proof-row{display:grid;grid-template-columns:20px minmax(0,1fr);gap:8px}.cvh-proof-row span span{display:block}.cvh-mark{font-weight:700;text-align:center}
.cvh-mark[data-status=pass]{color:var(--cvh-ok)}.cvh-mark[data-status=fail]{color:var(--cvh-bad)}.cvh-code{display:block;font-size:12px;color:var(--cvh-slate)}
.cvh-sr{position:absolute;width:1px;height:1px;overflow:hidden;clip:rect(0 0 0 0);white-space:nowrap}
.cvh-card .cvh-check{background:var(--cvh-cream);border-radius:8px;padding:10px 12px;margin-top:12px}.cvh-check-title{font-weight:700}
.cvh-command{margin:0 0 8px;white-space:pre-wrap;overflow-wrap:anywhere;font:13px ui-monospace,Menlo,monospace}
.cvh-wide{display:grid;gap:12px}.cvh-technical summary{cursor:pointer;font-weight:700;color:var(--cvh-navy)}.cvh-technical dd{margin:0 0 8px;overflow-wrap:anywhere}.cvh-id{display:block}
.cvh-footer{font-size:13px;color:var(--cvh-slate)}.cvh-footer p{margin:0 0 4px}.cvh-link{color:var(--cvh-navy);font-weight:600}
.cvh-outcome{background:var(--cv-color-surface);border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);padding:16px;display:grid;gap:12px}.cvh-outcome .cvh-hero{display:flex;gap:12px;align-items:center}.cvh-outcome .cvh-seal-art{width:56px;height:56px;flex:none}.cvh-outcome .cvh-hero-line{font-size:24px;line-height:1.2}.cvh-outcome .cvh-hero-line[data-state=against]{color:var(--cvh-bad)}.cvh-why{margin:0;color:var(--cvh-slate)}.cvh-cap{margin:4px 0 0;font-size:14px;color:var(--cvh-slate)}.cvh-outcome .cvh-badge-item .cvh-stamp-state{padding:0 8px;text-wrap:balance}
.cvh-outcome .cvh-tiles{grid-template-columns:repeat(2,minmax(0,1fr))}.cvh-tile-note{font-size:12px;color:var(--cvh-slate)}
.cvh-outcome .cvh-badges{list-style:none;padding:0;margin:0;display:flex;flex-wrap:wrap;gap:8px}
.cvh-deals .cvh-deal{border:1px solid var(--cvh-line);border-left-width:4px;border-radius:var(--cv-radius-card);padding:10px 12px;margin:0 0 10px;background:var(--cv-color-surface)}.cvh-deal[data-result=ruled_not_met],.cvh-deal[data-result=not_met]{border-left-color:var(--cvh-bad)}.cvh-deal[data-result=met]{border-left-color:var(--cvh-ok)}
.cvh-deal-meta{margin:0;font-size:13px;color:var(--cvh-slate)}.cvh-deal-what{margin:2px 0 0;font-weight:700}.cvh-deal[data-result=ruled_not_met] .cvh-deal-what,.cvh-deal[data-result=not_met] .cvh-deal-what{color:var(--cvh-bad)}.cvh-deal-detail{margin:2px 0 0;font-size:14px;color:var(--cvh-slate)}
.cvh-signer{font-size:13px;color:var(--cvh-slate)}
.cvh-panel,.cvh-outcome,.cvh-deals .cvh-deal{box-shadow:var(--cv-shadow-card)}
.cv-history summary{list-style:none;cursor:pointer}.cv-history summary::-webkit-details-marker{display:none}
.cvh-proof>summary::after,.cvh-technical>summary::after,.cvh-checked>summary::after{content:"\\203A";content:"\\203A" / "";color:var(--cvh-slate);font-size:20px;line-height:1;margin-left:8px}
.cvh-proof>summary,.cvh-technical>summary,.cvh-checked>summary{display:flex;align-items:center;justify-content:space-between;gap:8px}
.cv-history details[open]>summary::after{transform:rotate(90deg)}
.cvh-link{text-decoration:underline}.cvh-link::after{content:"\\00a0\\2192";content:"\\00a0\\2192" / ""}
.cv-history a:focus-visible,.cv-history button:focus-visible,.cv-history summary:focus-visible{outline:none;box-shadow:var(--cv-focus-ring);border-radius:var(--cv-radius-chip)}
.cvh-sample-tag{border:1px solid var(--cvh-line);border-radius:999px;padding:0 8px;font-size:12px;color:var(--cvh-slate)}
.cvh-tally{list-style:none;padding:0;margin:0 0 8px;display:flex;flex-wrap:wrap;gap:8px}
.cvh-tally .cvh-pill[data-state][data-zero]{border-color:var(--cvh-line);color:var(--cvh-slate)}
.cvh-seller{display:grid;gap:2px}.cvh-seller-name{margin:0;font-weight:700}.cvh-seller-site{margin:0;font-size:13px;color:var(--cvh-slate);overflow-wrap:anywhere}.cvh-deal-side{margin:2px 0 0;font-size:13px;color:var(--cvh-slate)}.cvh-share{display:grid;gap:6px}.cvh-share-button{display:block;text-align:center;padding:13px;border-radius:var(--cv-radius-pill);background:var(--cv-color-action-bg);color:var(--cv-color-action-fg);font-weight:700;text-decoration:none}.cvh-share .cvh-note{margin:0;text-align:center}
.cvh-deal[data-result=ruled_for_holder]{border-left-color:var(--cv-color-judged-fg)}
.cvh-trust-rows li{display:grid;gap:1px}.cvh-trust-rows li[data-status]{color:var(--cvh-ink)}.cvh-trust-title{font-weight:600}.cvh-trust-sub{font-size:13px;color:var(--cvh-slate)}.cvh-trust-rows li[data-state=passed] .cvh-trust-sub{color:var(--cvh-ok)}.cvh-trust-rows li[data-state=failed] .cvh-trust-sub{color:var(--cvh-bad)}
.cvh-records{margin-top:8px}.cvh-records summary{cursor:pointer;position:relative;display:grid;gap:1px;list-style:none;padding-right:22px}.cvh-records summary::-webkit-details-marker{display:none}.cvh-records summary::after{content:"\\203A";content:"\\203A" / "";position:absolute;right:4px;top:50%;margin-top:-14px;font-size:24px;color:var(--cvh-slate)}.cvh-records[open] summary::after{transform:rotate(90deg)}.cvh-tally .cvh-pill[data-state=passed]{color:var(--cvh-ok)}.cv-history{overflow-wrap:break-word}.cv-history,.cvh-main{min-width:0}
@media screen and (prefers-color-scheme:dark){.cv-history{background:var(--cv-color-surface);color-scheme:dark}}
@media (min-width:900px){.cv-history{grid-template-columns:minmax(0,3fr) minmax(0,2fr)}.cvh-header{grid-column:1/-1}.cvh-wide{grid-column:1/-1}}
/* The v3 owner page (#713 step 8): one narrow centred column on paper edge to edge, a header of title then tag and time, the outcome as one centred card with its seal at 96 px, the three stamps as big circles on a line, one card per deal with a 44 px seal, the sample deals as one chevron card. */
.cv-history:is([data-layout=deals],[data-layout=card]){max-width:none;margin:0;padding:16px 16px 32px;box-sizing:border-box;min-height:100vh;display:grid;grid-template-columns:minmax(0,480px);justify-content:center;align-content:start;background:var(--cv-color-paper)}
.cv-history:is([data-layout=deals],[data-layout=card]) :is(.cvh-header,.cvh-wide,.cvh-main){grid-column:auto}
/* The v3 Checks card (#713 step 8b): one card holding a neutral strip, one legend line, plain rows with the mark on the left and the count on the right, the closing paragraph and Technical details as a chevron row. */
:is([data-layout=deals],[data-layout=card]) .cvh-trust-block{background:var(--cv-color-surface);border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);box-shadow:var(--cv-shadow-card);padding:18px 16px 6px}:is([data-layout=deals],[data-layout=card]) .cvh-trust-block>h2{margin:0 0 12px;font-size:18px}.cvh-tally.cvh-ran{list-style:none;display:flex;flex-wrap:wrap;gap:0 6px}.cvh-tally.cvh-ran .cvh-pill{border:0;padding:0;font-size:inherit;color:inherit}.cvh-fact{margin:0 0 8px;font-size:13px;color:var(--cvh-slate)}.cvh-ran{margin:0 0 8px;border:1.5px solid var(--cv-color-text);border-radius:var(--cv-radius-pill);padding:8px 16px;font-weight:600;font-size:14px;background:var(--cv-color-surface)}.cvh-legend{margin:0 0 4px;font:12px ui-monospace,SFMono-Regular,Menlo,monospace;color:var(--cvh-slate)}:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows{gap:0;margin:0}:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows>li{display:grid;grid-template-columns:1.25rem minmax(0,1fr) auto;column-gap:10px;align-items:baseline;padding:12px 0;border-top:1px solid var(--cvh-line)}:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows>li::before{grid-column:1;grid-row:1/span 3;font-size:14px;color:var(--cvh-slate);content:"\\25CB";content:"\\25CB" / ""}:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows>li[data-fact=none]::before{content:"";content:"" / ""}:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows>li[data-state=passed]::before{content:"\\2713";content:"\\2713" / "";color:var(--cv-color-positive-fg)}:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows>li[data-state=reported]::before{content:"\\25D0";content:"\\25D0" / "";color:var(--cv-color-text)}:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows>li[data-state=failed]::before{content:"\\2717";content:"\\2717" / "";color:var(--cv-color-negative-fg)}:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows>li>.cvh-trust-title{grid-column:2;font-weight:600}:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows>li>.cvh-trust-sub{grid-column:3;text-align:right;font:12px ui-monospace,SFMono-Regular,Menlo,monospace;max-width:16rem}@media (max-width:480px){:is([data-layout=deals],[data-layout=card]) .cvh-trust-rows>li>.cvh-trust-sub{grid-column:2;text-align:left;max-width:none}}:is([data-layout=deals],[data-layout=card]) .cvh-trust-block .cvh-closing{border-top:1px solid var(--cvh-line);padding:12px 0;font-size:13px}:is([data-layout=deals],[data-layout=card]) .cvh-trust-block .cvh-records{margin:0;border-top:1px solid var(--cvh-line);padding:12px 0}
/* The card page (#713 step 8b): the outcome as 8a's centred card; the SHARED mark a small chip beside the tag; Download a text link; the sample count one quiet line. */
.cv-history[data-layout=card] .cvh-main{display:grid;gap:12px;min-width:0}.cvh-checks .cvh-trust-block,.cvh-checks .cvh-callout{border:0;border-top:1px solid var(--cvh-line);border-radius:0;box-shadow:none;background:transparent;padding:12px 0;margin:0}.cvh-checks .cvh-trust-block>h2{display:none}.cvh-checks .cvh-callout>h2{font-size:14px;margin:0 0 4px}.cvh-checks .cvh-callout ul{margin:0;padding-left:18px;font-size:13px;color:var(--cvh-slate)}.cvh-checks .cvh-technical{border-top:1px solid var(--cvh-line);padding:12px 0;margin:0}.cv-history[data-layout=card] .cvh-outcome{display:grid;gap:12px;border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);background:var(--cv-color-surface);box-shadow:var(--cv-shadow-card);padding:20px 16px}.cv-history[data-layout=card] .cvh-outcome>.cvh-seal-art{width:96px;height:96px;justify-self:center}.cv-history[data-layout=card] .cvh-outcome>.cvh-hero{border:0;box-shadow:none;background:transparent;padding:0;margin:0;display:grid;justify-items:center;text-align:center}.cv-history[data-layout=card] .cvh-tags{display:flex;flex-wrap:wrap;align-items:center;gap:6px 10px;margin:4px 0 0}@media (min-width:560px){.cv-history[data-layout=card] .cvh-header{display:flex;flex-wrap:wrap;justify-content:space-between;align-items:baseline;gap:4px 16px}.cv-history[data-layout=card] .cvh-header .cvh-tags{margin:0;justify-content:flex-end}}.cv-history[data-layout=card] .cvh-shared-stamp{width:auto;height:auto;border:1px solid var(--cvh-line);border-radius:var(--cv-radius-pill);padding:2px 10px;font-size:11px;letter-spacing:.12em;transform:none;box-shadow:none}.cv-history[data-layout=card] .cvh-button{background:none;border:0;padding:0;color:var(--cv-color-link);text-decoration:underline;font-size:13px;font-weight:400}.cv-history[data-layout=card] .cvh-stamp-name::after{content:none}.cv-history[data-layout=card] .cvh-outcome .cvh-tiles{gap:1px;background:var(--cvh-line)}.cv-history[data-layout=card] .cvh-outcome .cvh-tile{background:var(--cv-color-surface)}.cv-history[data-layout=card] .cvh-outcome .cvh-tile+.cvh-tile{border-left:0}.cv-history[data-layout=card] .cvh-tile[data-tile=sample]{grid-column:1/-1;border:0;border-top:1px solid var(--cvh-line);border-radius:0;background:var(--cv-color-surface);padding:10px 14px 12px;color:var(--cvh-slate)}
.cvh-header-side{display:block;text-align:left;color:var(--cvh-slate);font-size:13px}.cvh-header-side p{display:inline;margin:0}.cvh-header-side .cvh-badge+.cvh-asof::before{content:" \xB7 "}.cvh-header-side .cvh-badge{border:0;background:none;padding:0;border-radius:0;font-size:13px;font-weight:400;color:var(--cvh-slate)}
.cvh-outcome{text-align:center;justify-items:center}.cvh-outcome .cvh-hero{flex-direction:column;text-align:center}.cvh-outcome .cvh-hero-text{justify-items:center}.cvh-outcome .cvh-seal-art{width:96px;height:96px}.cvh-outcome .cvh-tiles{width:100%;text-align:left}
.cvh-outcome .cvh-tiles{gap:0;border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);overflow:hidden}.cvh-outcome .cvh-tile{border:0;border-radius:0;background:transparent;box-shadow:none;padding:12px 14px}.cvh-outcome .cvh-tile+.cvh-tile{border-left:1px solid var(--cvh-line)}
.cvh-backed{margin:6px 0 0;font:600 11px ui-monospace,SFMono-Regular,Menlo,monospace;letter-spacing:.14em;text-transform:uppercase;color:var(--cvh-slate);text-align:center}
.cvh-outcome .cvh-badges{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:0;width:100%}
.cvh-outcome .cvh-badge-item{border:0;border-radius:0;padding:0;display:grid;justify-items:center;align-content:start;gap:2px;text-align:center;font-size:13px;color:inherit;position:relative}
.cvh-outcome .cvh-badge-item::before{content:"";display:grid;place-items:center;width:56px;height:56px;border-radius:50%;box-sizing:border-box;border:2.5px dashed var(--cvh-line);background:var(--cv-color-surface);position:relative;z-index:1;font-size:20px;font-weight:700;line-height:1;margin-bottom:6px}
.cvh-outcome .cvh-badge-item::after{content:"";position:absolute;top:27px;right:50%;width:100%;border-top:2px dashed var(--cvh-line);z-index:0}.cvh-outcome .cvh-badge-item:first-child::after{display:none}.cvh-outcome .cvh-badge-joined::after{border-top-style:solid;border-top-color:var(--cv-color-text)}
.cvh-outcome .cvh-badge-item[data-state=passed]::before{content:"\\2713";border:2.5px solid var(--cv-color-positive-fg);background:var(--cv-color-positive-bg);color:var(--cv-color-positive-fg)}.cvh-outcome .cvh-badge-item[data-state=reported]::before{content:"\\25D0";border:2.5px solid var(--cv-color-text);color:var(--cv-color-text-muted)}.cvh-outcome .cvh-badge-item[data-state=failed]::before{content:"\\2717";border:2.5px solid var(--cv-color-negative-fg);background:var(--cv-color-negative-bg);color:var(--cv-color-negative-fg)}
.cvh-stamp-name{display:block;color:inherit;text-decoration:none;font-weight:600}.cvh-stamp-name::after{content:"\\00a0\\203A";content:"\\00a0\\203A" / ""}.cvh-outcome .cvh-badge-item .cvh-stamp-name::before{content:"";position:absolute;left:50%;top:9px;width:38px;height:38px;margin-left:-19px;border-radius:50%;z-index:1;pointer-events:none;background:repeating-conic-gradient(var(--cvh-line) 0 8deg,transparent 8deg 16deg);-webkit-mask:radial-gradient(circle,transparent 0 17px,var(--cv-color-text) 17.5px 19px,transparent 19.5px);mask:radial-gradient(circle,transparent 0 17px,var(--cv-color-text) 17.5px 19px,transparent 19.5px)}.cvh-badge-item[data-state=passed] .cvh-stamp-name::before{background:repeating-conic-gradient(var(--cv-color-positive-fg) 0 8deg,transparent 8deg 16deg)}.cvh-badge-item[data-state=failed] .cvh-stamp-name::before{background:repeating-conic-gradient(var(--cv-color-negative-fg) 0 8deg,transparent 8deg 16deg)}.cvh-badge-item[data-state=reported] .cvh-stamp-name::before{background:repeating-conic-gradient(var(--cv-color-text) 0 8deg,transparent 8deg 16deg)}.cvh-stamp-state{display:block;color:var(--cvh-slate);font-size:12px}
/* A deal row's three stamps in the v3 form (#713 step 8b): a small circle mark with the name beside it and what its check found under the name, the three on one line and wrapping where they do not fit, not the 104 px discs the Backed by row keeps. */
.cvh-row .cvh-stamps{display:flex;flex-wrap:wrap;align-items:center;gap:6px 10px;margin:8px 0 0}
.cvh-row .cvh-stamp{display:contents}
.cvh-row .cvh-stamp .cvh-stamp-disc{order:1;display:inline-flex;flex-direction:row;align-items:center;gap:4px;width:auto;height:auto;border:0;border-radius:0;background:none;padding:0}
.cvh-row .cvh-stamp-mark{box-sizing:border-box;width:18px;height:18px;min-height:0;border:2px dashed var(--cv-color-text-muted);border-radius:50%;display:flex;align-items:center;justify-content:center;font-size:11px;color:var(--cvh-slate);flex:none}
.cvh-row .cvh-stamp[data-shape=filled] .cvh-stamp-mark{border-style:solid;border-color:var(--cvh-ok);background:var(--cv-color-positive-bg);color:var(--cvh-ok)}
.cvh-row .cvh-stamp[data-shape=partial] .cvh-stamp-mark,.cvh-row .cvh-stamp[data-shape=reported] .cvh-stamp-mark{border-style:solid;border-color:var(--cvh-ok);color:var(--cvh-ok)}
.cvh-row .cvh-stamp[data-shape=failed] .cvh-stamp-mark{border-style:solid;border-color:var(--cvh-bad);background:var(--cv-color-negative-bg);color:var(--cvh-bad)}
.cvh-row .cvh-stamp-name{text-align:left;font-size:13px;font-weight:700;color:var(--cv-color-text)}
.cvh-row .cvh-stamp-name::after{content:none}
.cvh-row .cvh-stamp-line{order:2;flex:0 0 100%;text-align:left;color:var(--cvh-slate);font-size:13px}
.cvh-deals .cvh-deal{border-left-width:1px}.cvh-deals .cvh-deal:has(>.cvh-seal-art){display:grid;grid-template-columns:44px minmax(0,1fr);column-gap:12px}.cvh-deals .cvh-deal>.cvh-seal-art{grid-row:1/span 6;width:44px;height:44px}.cvh-deals .cvh-deal:has(>.cvh-seal-art)>:not(.cvh-seal-art){grid-column:2}
.cvh-deal-meta{display:flex;flex-wrap:wrap;justify-content:space-between;align-items:baseline;gap:2px 8px}.cvh-deal-when{min-width:0;overflow-wrap:anywhere}.cvh-deal-amount{min-width:0;overflow-wrap:anywhere;text-align:right;margin-left:auto;font-family:ui-monospace,SFMono-Regular,Menlo,monospace;font-size:12px}.cvh-sep{display:none}.cvh-deal-with{font-weight:600}
.cvh-deal[data-result^=ruled] .cvh-deal-what{color:var(--cvh-bad)}.cvh-deal[data-sample] .cvh-deal-what{color:var(--cvh-slate);font-weight:400}.cvh-sample-rows .cvh-deal{box-shadow:none;background:transparent}
.cvh-samples{border:1px solid var(--cvh-line);border-radius:var(--cv-radius-card);background:var(--cv-color-surface);box-shadow:var(--cv-shadow-card);padding:10px 12px;margin-top:12px}.cvh-samples>summary{display:flex;align-items:center;justify-content:space-between;gap:8px;color:var(--cvh-slate)}.cvh-samples>summary::after{content:"\\203A";content:"\\203A" / "";font-size:20px;line-height:1;margin-left:8px}.cvh-samples[open]>summary::after{transform:rotate(90deg)}.cvh-sample-rows{margin-top:10px}
@media (min-width:560px){.cv-history[data-layout=deals] .cvh-header:has(>.cvh-header-side){display:flex;flex-wrap:wrap;justify-content:space-between;align-items:baseline;gap:4px 16px}.cv-history[data-layout=deals] .cvh-header-side{max-width:none;text-align:right}}
.cv-history[data-layout=deals] .cvh-rows-block{display:grid;grid-template-columns:auto minmax(0,1fr);gap:0 12px;align-items:baseline}.cv-history[data-layout=deals] .cvh-rows-block>h2{grid-column:1}.cv-history[data-layout=deals] .cvh-rows-block>.cvh-note:first-of-type{grid-column:2;text-align:right;font-size:12px;margin:0}.cv-history[data-layout=deals] .cvh-rows-block>ol,.cv-history[data-layout=deals] .cvh-rows-block>details{grid-column:1/-1}
/* The owner page draws its headings and numbers in the mono face, as the v3 targets do (#713 step 8b). */
.cv-history[data-layout=deals] .cvh-deal{border-left-color:var(--cvh-line)}
.cv-history[data-layout=deals]{grid-template-columns:minmax(0,600px);--cvh-mono:ui-monospace,"SF Mono",SFMono-Regular,Menlo,monospace}.cv-history[data-layout=deals] :is(h1,h2,h3,h4,.cvh-tile-n,.cvh-hero-line){font-family:var(--cvh-mono);font-weight:600}
.cv-history[data-layout=deals] .cvh-seller{display:block;margin:0}.cv-history[data-layout=deals] .cvh-seller p{display:inline;margin:0;font-size:12px;font-weight:400;color:var(--cvh-slate)}.cv-history[data-layout=deals] .cvh-seller-name::after{content:" \xB7 "}
.cv-history[data-layout=deals] .cvh-share{display:flex;flex-wrap:wrap;align-items:center;gap:6px 12px}.cv-history[data-layout=deals] .cvh-share-button{display:inline-block;padding:7px 18px;font-size:14px}.cv-history[data-layout=deals] .cvh-share .cvh-note{text-align:left;font-size:12px;flex:1 1 14rem}
.cvh-samples>summary.cvh-samples-head{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:2px 8px;align-items:baseline}.cvh-samples-title{grid-column:1;font-weight:600;color:var(--cv-color-text)}.cvh-samples-sub{grid-column:1;font-size:12px;color:var(--cvh-slate)}.cvh-samples>summary::after{grid-column:2;grid-row:1/span 2;align-self:center}
/* The card page built on the v3 target's structure (targets-v3/kestrel-history.html; #713 step 8b): a 600 px column, the mono face for headings, numbers and labels, the header on one row, label-over-value tiles on hairlines, the Backed by row, and one Checks card. */
.cv-history[data-layout=card]{grid-template-columns:minmax(0,600px);padding:20px 16px 64px;row-gap:12px;--cvh-mono:ui-monospace,"SF Mono",SFMono-Regular,Menlo,monospace;color:var(--cv-color-text)}[data-layout=card] :is(h1,h2,h3,h4){font-family:var(--cvh-mono);font-weight:600;color:var(--cv-color-text)}[data-layout=card] .cvh-top{display:flex;flex-wrap:wrap;align-items:baseline;justify-content:space-between;gap:4px 12px;padding:4px 4px 0}[data-layout=card] .cvh-top .cvh-header{display:flex;flex-wrap:wrap;align-items:baseline;gap:4px 10px;margin:0;padding:0;border:0}[data-layout=card] .cvh-top .cvh-title{font-size:20px;margin:0;overflow-wrap:anywhere}.cv-history [data-ptr^="input:/holder/"]{unicode-bidi:isolate}[data-layout=card] .cvh-top .cvh-tags{margin:0;gap:4px 8px;font-size:12px}[data-layout=card] .cvh-top .cvh-tag{background:none;border:0;padding:0;font-size:12px;color:var(--cvh-slate)}[data-layout=card] .cvh-top .cvh-asof{margin:0;font-size:12px;color:var(--cvh-slate)}[data-layout=card] .cvh-outcome{padding:28px 24px 24px;gap:22px;border-radius:var(--cv-radius-card);box-shadow:var(--cv-shadow-card)}[data-layout=card] .cvh-outcome .cvh-mood-words{margin:0;font-size:15px;font-weight:600;text-align:center;color:var(--cv-color-text)}[data-layout=card] .cvh-outcome .cvh-hero-line{font-family:var(--cvh-mono);font-size:23px;line-height:1.25;font-weight:600;text-wrap:balance;text-align:center;color:var(--cv-color-text)}[data-layout=card] .cvh-outcome .cvh-hero-line[data-outcome="not met"]{color:var(--cv-color-negative-fg)}[data-layout=card] .cvh-outcome .cvh-tiles{grid-template-columns:repeat(2,minmax(0,1fr));border:1px solid var(--cvh-line);border-radius:8px}[data-layout=card] .cvh-outcome .cvh-tile{display:flex;flex-direction:column-reverse;justify-content:flex-end;gap:2px;padding:12px 14px;min-height:0}[data-layout=card] .cvh-outcome .cvh-tile-n{font-family:var(--cvh-mono);font-size:17px;font-weight:600;color:var(--cv-color-text)}[data-layout=card] .cvh-outcome .cvh-tile-label{font-size:12px;color:var(--cvh-slate)}[data-layout=card] .cvh-backed{font:600 11px var(--cvh-mono);letter-spacing:.14em;text-transform:uppercase;color:var(--cvh-slate);text-align:center;margin:0}[data-layout=card] .cvh-outcome .cvh-badge-item{font-size:13.5px}[data-layout=card] .cvh-outcome .cvh-stamp-name{font-weight:500}[data-layout=card] .cvh-outcome .cvh-stamp-state{font-size:12px}[data-layout=card] .cvh-checks{padding:0;overflow:hidden;border-radius:var(--cv-radius-card);box-shadow:var(--cv-shadow-card)}[data-layout=card] .cvh-checks>h2{font-size:17px;margin:0;padding:20px 24px 10px}[data-layout=card] .cvh-checks>.cvh-ran{margin:0 24px 10px;border:2.5px solid var(--cv-color-accent);padding:10px 14px;font-size:13.5px;font-weight:500}[data-layout=card] .cvh-checks>.cvh-ran::before{content:"\\25CB\\00a0\\00a0";content:"\\25CB\\00a0\\00a0" / "";font-family:var(--cvh-mono);color:var(--cvh-slate)}[data-layout=card] .cvh-checks>.cvh-technical>.cvh-trust-block{border:0;padding:0 24px 12px}[data-layout=card] .cvh-checks>.cvh-legend{margin:0;padding:0 24px 14px;font:12px var(--cvh-mono);color:var(--cvh-slate)}[data-layout=card] .cvh-checks>.cvh-unchecked{margin:0;padding:0 24px 14px;font-size:12px;line-height:1.5;color:var(--cvh-slate)}[data-layout=card] .cvh-checks>.cvh-trust-rows>li{grid-template-columns:16px minmax(0,1fr) auto;column-gap:12px;padding:12px 24px;border-top:1px solid var(--cv-color-neutral-bg)}[data-layout=card] .cvh-checks>.cvh-trust-rows>li::before{font-family:var(--cvh-mono);font-weight:600}[data-layout=card] .cvh-checks>.cvh-trust-rows>li>.cvh-trust-title{font-size:13.5px;font-weight:500}[data-layout=card] .cvh-checks>.cvh-trust-rows>li>.cvh-trust-sub{grid-column:3;font:12px var(--cvh-mono);color:var(--cvh-slate);text-align:right}@media (max-width:480px){[data-layout=card] .cvh-checks>.cvh-trust-rows>li>.cvh-trust-sub{grid-column:2;text-align:left}}[data-layout=card] .cvh-checks>.cvh-trust-rows>li>.cvh-trust-title{overflow-wrap:normal;word-break:normal}[data-layout=card] .cvh-checks>.cvh-trust-block,[data-layout=card] .cvh-checks>.cvh-callout{margin:0;padding:0 24px;border:0;font-size:12px;line-height:1.5;color:var(--cvh-slate);display:inline}[data-layout=card] .cvh-checks>.cvh-trust-block{display:block;border-top:1px solid var(--cvh-line);padding-top:14px}[data-layout=card] .cvh-checks>.cvh-trust-block>*,[data-layout=card] .cvh-checks>.cvh-callout>*,[data-layout=card] .cvh-checks>.cvh-callout li{display:inline;margin:0;padding:0;font-size:12px;color:var(--cvh-slate);font-weight:400}[data-layout=card] .cvh-checks>.cvh-trust-block>h2{display:none}[data-layout=card] .cvh-checks>.cvh-callout>h2{display:block;margin:0 0 4px;font-weight:600;color:var(--cv-color-text)}[data-layout=card] .cvh-checks>.cvh-callout{display:block;padding:14px 24px;border-top:1px solid var(--cvh-line)}[data-layout=card] .cvh-checks>.cvh-callout li::after{content:" "}[data-layout=card] .cvh-checks>.cvh-trust-block>p+p::before{content:" "}[data-layout=card] .cvh-checks>.cvh-technical{margin:0;border-top:1px solid var(--cvh-line);padding:0}[data-layout=card] .cvh-checks>.cvh-technical>summary{display:flex;align-items:center;gap:12px;min-height:56px;padding:10px 24px;font-size:13.5px;font-weight:600;font-family:inherit;cursor:pointer;list-style:none}[data-layout=card] .cvh-checks>.cvh-technical>summary::before{content:"\\2699";content:"\\2699" / "";width:16px;font-family:var(--cvh-mono);color:var(--cvh-slate)}[data-layout=card] .cvh-checks>.cvh-technical>summary::after{content:"\\203A";content:"\\203A" / "";margin-left:auto;font:20px var(--cvh-mono);color:var(--cv-color-text-muted)}[data-layout=card] .cvh-checks>.cvh-technical[open]>summary::after{transform:rotate(90deg)}[data-layout=card] .cvh-checks>.cvh-technical>:not(summary){padding:0 24px}[data-layout=card] .cvh-footer,[data-layout=card] [data-history=footer]{text-align:center;font-size:12px;color:var(--cvh-slate)}
/* An owner-page check row is a disclosure (#825): the row's grid moves from the li to its summary, one chevron says it opens (#713 step 2), and the opened line sits under the title. A Backed-by tile is a button that opens its line in place (#918). */
.cv-history .cvh-trust-rows>li.cvh-check-row{display:block;padding:0}
.cv-history .cvh-trust-rows>li.cvh-check-row[data-state]::before{content:none}
.cvh-check-row>details>summary{display:grid;grid-template-columns:1.25rem minmax(0,1fr) auto 1rem;column-gap:10px;align-items:baseline;padding:12px 0;list-style:none;cursor:pointer}
.cvh-check-row>details>summary::-webkit-details-marker{display:none}
.cvh-check-row>details>summary::before{grid-column:1;grid-row:1/span 3;font-size:14px;color:var(--cvh-slate);content:"\\25CB";content:"\\25CB" / ""}
.cvh-check-row[data-state=passed]>details>summary::before{content:"\\2713";content:"\\2713" / "";color:var(--cv-color-positive-fg)}
.cvh-check-row[data-state=reported]>details>summary::before{content:"\\25D0";content:"\\25D0" / "";color:var(--cv-color-text)}
.cvh-check-row[data-state=failed]>details>summary::before{content:"\\2717";content:"\\2717" / "";color:var(--cv-color-negative-fg)}
.cvh-check-row>details>summary::after{content:"\\203A";content:"\\203A" / "";grid-column:4;grid-row:1;color:var(--cv-color-text-muted);font-size:20px;line-height:1}
.cvh-check-row>details[open]>summary::after{transform:rotate(90deg)}
.cvh-check-row>details>summary>.cvh-trust-title{grid-column:2;font-weight:600}
.cvh-check-row>details>summary>.cvh-trust-sub{grid-column:3;text-align:right;font:12px ui-monospace,SFMono-Regular,Menlo,monospace;max-width:16rem}
.cvh-check-row[data-state=passed]>details>summary>.cvh-trust-sub{color:var(--cvh-ok)}
.cvh-check-row[data-state=failed]>details>summary>.cvh-trust-sub{color:var(--cvh-bad)}
.cvh-check-line{margin:0;padding:0 0 12px calc(1.25rem + 10px);font-size:12px;line-height:1.5;color:var(--cvh-slate)}
@media (max-width:480px){.cvh-check-row>details>summary>.cvh-trust-sub{grid-column:2;grid-row:2;text-align:left;max-width:none}}
.cvh-badge-item:has(>.cvh-tile-button){cursor:pointer}
.cvh-tile-button{width:100%;padding:0;background:none;border:0;font:inherit;color:inherit;cursor:pointer;text-align:inherit}
.cvh-tile-line{margin:0;font-size:13px;line-height:1.5;color:var(--cvh-slate);text-align:center}
.cvh-tile-lines{display:contents}
.cvh-stamp-legend{margin:0;font-size:12px;color:var(--cvh-slate);text-align:center}
@media print{.cv-history{max-width:none;grid-template-columns:1fr}.cvh-proof code{display:block}}
`;
  function historyViewDocument(input, overlay, title = "History") {
    const body = historyViewHtml(input, overlay);
    return `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escapeText(title)}</title><style>body{margin:0}${historyViewStyles}</style></head><body>${body}</body></html>
`;
  }
  return __toCommonJS(history_view_exports);
})();
