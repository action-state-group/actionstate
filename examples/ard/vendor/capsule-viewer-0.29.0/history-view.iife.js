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
    sealSvg: () => sealSvg,
    serializeHistoryElement: () => serializeHistoryElement,
    sha256Hex: () => sha256Hex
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
      "proof.checkpoint": "\u{1F50F} checkpoint {id}\u2026",
      "proof.node": "\u{1F50F} node key {id}\u2026",
      "proof.record": "\u{1F50F} record {id}\u2026",
      "slot.timestamped.at": "{at}",
      "witness.short": "the witness",
      "witness.own": "Action State's witness",
      "witness.domain": " (witness.agentactioncapsule.org)",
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
      "shares.standard.on": "With anyone: the Service History.",
      "shares.standard.off": "The Service History: only the other side of an exchange gets it (off for anyone else on this node).",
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
      "shares.twins.on": "When two copies of a model answer differently, this node sends the question and both answers to a referee.",
      "shares.unstated": "This node's settings don't say: {items}.",
      "shares.unstated.one": "This node's settings don't say {item}.",
      "shares.unstated.standard": "whether its Service History goes to anyone",
      "shares.unstated.segments": "whether the other side of an exchange can ask for that exchange's record",
      "shares.unstated.corroboration": "whether it tells a node that asks by exchange id if it holds that exchange's half",
      "shares.unstated.completion": "whether it sends the sealed record when an exchange completes",
      "shares.unstated.adjudications": "whether its verdicts go to the nodes judged",
      "shares.unstated.twins": "whether it sends differing answers to a referee",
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
      "card.tag.private": "\u{1F512} Your private copy",
      "card.tag.shared": "Copy made for you",
      "card.tag.anyone": "Copy made for anyone who asks",
      "card.asof.owner": "Your copy as of",
      "card.asof.shared": "This copy as of",
      "card.asof.newer": "A newer copy may show more.",
      "card.trust.as_offered.sample": "Outcomes not shown here",
      "card.trust.heading": "How you can trust this history",
      "card.tile.counted": "Deals counted",
      "card.tile.held": "Met",
      "card.tile.did_not_hold": "Not met",
      "card.tile.undecided": "Not final yet",
      "card.tile.sample.one": "sample deal, not counted above",
      "card.tile.sample.other": "sample deals, not counted above",
      "card.counts.sample_unsplit": "Outcome counts not shown: this history includes sample deals.",
      "card.proof.badge.signed": "Both sides signed the agreement, not its outcome",
      "card.proof.badge.countersigned": "Countersigned: another key also signed these records. Its row says whether it is independent of the sides.",
      "card.badge.signed": "Both sides signed",
      "card.badge.witnessed": "Witnessed",
      "card.badge.countersigned": "Countersigned",
      "card.badge.state.reported": "\u25D0 reported, not checked here",
      "card.badge.state.fail": "\u2717 failed",
      "card.badge.state.not_checked": "\u25CB not checked here",
      "card.download": "Download card",
      "card.counts.none": "No deals yet.",
      "card.counts.one": "1 deal",
      "card.counts.other": "{n} deals",
      "card.counts.all.one": ", and it was met.",
      "card.counts.all": ", every one was met.",
      "card.counts.didnt": ", {k} not met",
      "card.counts.open": ", {u} not final yet",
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
      "card.row.agreed": "Agreed",
      "card.row.not_counted": "Not counted.",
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
      "card.proof.producer_signatures": "Signed by the agent's device",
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
      "card.not_proven.true.owner": "That what the agents said was true. Only that your records weren't changed after sealing.",
      "card.not_proven.true": "That the deals went as {name} counted them. Only that {name} signed these counts and they weren't changed since.",
      "card.not_proven.who.owner": "Who made the records. The signing key is on your agent's machine.",
      "card.not_proven.who": "Who made the records. The signing key is on the machine of whoever holds that key.",
      "card.not_proven.outside": "Anything outside these deals.",
      "card.technical.card": "Card",
      "card.technical.key": "Signing key",
      "card.technical.digest": "Proof fingerprint",
      "card.technical.deals": "Deal ids",
      "card.footer.utc": "Times are in UTC.",
      "card.footer.local": "Times are in your time zone.",
      "card.footer.private": "This page is your private copy, and so is the card it downloads: never send either. To show your History to someone, send them your counts-only card, made with capsulectl deal standard-history card --shared.",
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
      "card.not_proven.true.unnamed": "That the deals went as its holder counted them. Only that whoever holds the signing key signed these counts and they weren't changed since.",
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
      "trust.state.failed": "\u2717 failed",
      "trust.badge.signed": "Both sides signed: this covers an agreement, not its outcome. This page holds no agreement, so there is nothing here to check.",
      "trust.badge.witnessed": "Witnessed: {k} of {n} rows carry the witness's time stamp.",
      "trust.badge.countersigned": "Countersigned: another key also signed these records. {k} of {n} rows carry it.",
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
      "callout.node.summary": "These entries show when this node's log was sealed and how much it holds. They don't show what any deal said or how it went, and this is not a judgment of the node.",
      "callout.node.rows": "Each deal's outcome here is what this node recorded, not a confirmed outcome.",
      "chain.line.one": "{n} entry, last sealed {at}",
      "chain.line.other": "{n} entries, last sealed {at}",
      "chain.by": " by {by}",
      "check.both_sides_signed": "Both sides signed the agreement",
      "trust.badge.signed.rows": "Both sides signed: this covers an agreement, not its outcome. {k} of {n} rows carry it.",
      "seal.chain": "Each checkpoint is signed and extends the one before, so a change to what it covers shows.",
      "closing.node": "This shows what the node's log held and that it only grew. It does not show what any deal said or whether it went as agreed.",
      "closing.node.unchecked": "This page could not check that the node's log was recorded in order, so it shows what the node reports, not that it is unchanged. It does not show what any deal said or whether it went as agreed.",
      "chain.witness.failed": " \xB7 the witness's time stamp didn't verify",
      "deals.head.one": "{n} deal this run: {what}",
      "deals.head.other": "{n} deals this run: {what}",
      "deals.head.bare.one": "{n} deal this run",
      "deals.head.bare.other": "{n} deals this run",
      "deals.head.none": "No deals this run",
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
      "deals.cap.samples.one": "Plus {n} sample deal the operator made{what}",
      "deals.cap.samples.other": "Plus {n} sample deals the operator made{what}",
      "deals.cap.what": ", {what}",
      "deals.why": "Each deal's outcome is what your side recorded. The other side's record can differ.",
      "deals.tile.run": "This run",
      "deals.tile.run.value.one": "{n} deal",
      "deals.tile.run.value.other": "{n} deals",
      "deals.tile.ruled": "Ruled against you",
      "deals.tile.sample": "Sample deals",
      "deals.tile.sample.note": "not counted",
      "deals.tile.sample.note.met": "all met \xB7 not counted",
      "deals.flag.one": "The {n} sample deal was made by the operator before this run, so it doesn't count toward your record.",
      "deals.flag.other": "The {n} sample deals were made by the operator before this run, so they don't count toward your record.",
      "deals.heading": "Your deals",
      "deals.sub": "Ruled deals first, then newest first.",
      "deals.result.met": "Met",
      "deals.result.not_met": "Not met",
      "deals.result.ruled_not_met": "Ruled not met",
      "deals.result.open": "Still open",
      "deals.result.not_evaluable": "Can't be judged from the record",
      "deals.samples.title.one": "{n} sample deal \xB7 made by the operator before this run",
      "deals.samples.title.other": "{n} sample deals \xB7 made by the operator before this run",
      "deals.samples.line": "Not counted",
      "deals.samples.line.met": "All met \xB7 not counted",
      "deals.trust.sub": "Every check in plain words, and who ran it.",
      "deals.trust.passed": "\u2713 {n} of this page's checks passed",
      "deals.trust.unchecked": "\u25CB {n} not checked here",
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
      "deals.records.title": "Every sealed record",
      "deals.records.sub.one": "{n} record \xB7 fingerprints",
      "deals.records.sub.other": "{n} records \xB7 fingerprints",
      "deals.checked.builder": "These checks cover the records as of {at}.",
      "deals.trust.sub.none": "\u25CB none"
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
  function expandMarked(str) {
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
            ["data-src", "field"],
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
      "trust.warning": "\u26A0\uFE0F {answer}",
      "technical.content": "Content",
      "technical.payment_steps": "Payment steps",
      "technical.checks": "Checks",
      "trust.rewritten.met": "Sealed and checkpointed",
      "trust.rewritten.met.time_stamped": "Sealed and checkpointed \xB7 Time-stamped {at}",
      "trust.rewritten.not_checkpointed": "Sealed, not yet checkpointed",
      "trust.rewritten.not_checkpointed.time_stamped": "Sealed, not yet checkpointed \xB7 Time-stamped {at}",
      "trust.rewritten.not_met": "Changed after sealing",
      "trust.rewritten.not_checked": "Checkpoint not checked",
      "trust.rewritten.gloss": "Sealed: signed when it was made. Checkpointed: logged, so a later change would show.",
      "trust.same_story.met": "Confirmed by them",
      "trust.same_story.not_met": "They recorded something different",
      "trust.same_story.failed": "Their agreement didn't verify",
      "trust.same_story.not_checked": "Their copy not checked",
      "trust.as_offered.met": "As offered",
      "trust.as_offered.not_met": "Not as offered",
      "trust.as_offered.absent": "No offer in this copy",
      "trust.as_offered.none_due": "No term came due",
      "trust.as_offered.open": "Terms not settled yet",
      "trust.stands_behind.met": "Countersigned by {name}",
      "trust.stands_behind.met.not_independent": "Countersigned by {name} \xB7 not listed as independent",
      "trust.stands_behind.name_fallback": "{role} \xB7 {short_key}",
      "trust.stands_behind.not_met.owner": "Only your own signature",
      "trust.stands_behind.not_met": "Only the holder's signature",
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

  // src/seal-shapes.ts
  var SEAL_SHAPES = {
    "back": [
      [
        "path",
        {
          "d": "M22 106 C18 70 34 44 60 42 C86 44 102 70 98 106 Z",
          "fill": "#7F96A8"
        }
      ],
      [
        "ellipse",
        {
          "cx": "60",
          "cy": "88",
          "rx": "24",
          "ry": "19",
          "fill": "#C9D5DE"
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
          "fill": "#8FA5B6"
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
              "fill": "#13202B"
            }
          ],
          [
            "circle",
            {
              "cx": "70",
              "cy": "37",
              "r": "3.6",
              "fill": "#13202B"
            }
          ],
          [
            "circle",
            {
              "cx": "43",
              "cy": "46",
              "r": "3.4",
              "fill": "#E8A3A3",
              "opacity": "0.7"
            }
          ],
          [
            "circle",
            {
              "cx": "77",
              "cy": "46",
              "r": "3.4",
              "fill": "#E8A3A3",
              "opacity": "0.7"
            }
          ],
          [
            "ellipse",
            {
              "cx": "60",
              "cy": "48",
              "rx": "9",
              "ry": "6",
              "fill": "#C9D5DE"
            }
          ],
          [
            "ellipse",
            {
              "cx": "60",
              "cy": "45.5",
              "rx": "3.2",
              "ry": "2.2",
              "fill": "#13202B"
            }
          ],
          [
            "path",
            {
              "d": "M57 50 Q60 53 63 50",
              "stroke": "#13202B",
              "stroke-width": "1.6",
              "fill": "none",
              "stroke-linecap": "round"
            }
          ],
          [
            "path",
            {
              "d": "M76 76 Q92 70 95 82 Q88 86 79 82 Z",
              "fill": "#6E8597"
            }
          ],
          [
            "circle",
            {
              "cx": "96",
              "cy": "78",
              "r": "14",
              "fill": "#C2412D"
            }
          ],
          [
            "path",
            {
              "d": "M90.5 78.5 L94.5 82.5 L101.5 74.5",
              "stroke": "#FFFFFF",
              "stroke-width": "2.6",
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
              "fill": "#6E8597"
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
              "fill": "#13202B"
            }
          ],
          [
            "circle",
            {
              "cx": "70",
              "cy": "37",
              "r": "3.6",
              "fill": "#13202B"
            }
          ],
          [
            "ellipse",
            {
              "cx": "60",
              "cy": "48",
              "rx": "9",
              "ry": "6",
              "fill": "#C9D5DE"
            }
          ],
          [
            "ellipse",
            {
              "cx": "60",
              "cy": "45.5",
              "rx": "3.2",
              "ry": "2.2",
              "fill": "#13202B"
            }
          ],
          [
            "path",
            {
              "d": "M57 51 L63 51",
              "stroke": "#13202B",
              "stroke-width": "1.6",
              "stroke-linecap": "round"
            }
          ],
          [
            "path",
            {
              "d": "M76 76 Q92 70 95 82 Q88 86 79 82 Z",
              "fill": "#6E8597"
            }
          ],
          [
            "circle",
            {
              "cx": "96",
              "cy": "78",
              "r": "14",
              "fill": "#D97A1E"
            }
          ],
          [
            "path",
            {
              "d": "M92 72 L92 84 M100 72 L100 84",
              "stroke": "#FFFFFF",
              "stroke-width": "3",
              "stroke-linecap": "round"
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
              "stroke": "#13202B",
              "stroke-width": "1.8",
              "stroke-linecap": "round"
            }
          ],
          [
            "circle",
            {
              "cx": "50",
              "cy": "39",
              "r": "3.4",
              "fill": "#13202B"
            }
          ],
          [
            "circle",
            {
              "cx": "70",
              "cy": "39",
              "r": "3.4",
              "fill": "#13202B"
            }
          ],
          [
            "ellipse",
            {
              "cx": "60",
              "cy": "49",
              "rx": "9",
              "ry": "6",
              "fill": "#C9D5DE"
            }
          ],
          [
            "ellipse",
            {
              "cx": "60",
              "cy": "46.5",
              "rx": "3.2",
              "ry": "2.2",
              "fill": "#13202B"
            }
          ],
          [
            "path",
            {
              "d": "M56.5 53 Q60 50.5 63.5 53",
              "stroke": "#13202B",
              "stroke-width": "1.6",
              "fill": "none",
              "stroke-linecap": "round"
            }
          ],
          [
            "path",
            {
              "d": "M76 76 Q92 70 95 82 Q88 86 79 82 Z",
              "fill": "#6E8597"
            }
          ],
          [
            "circle",
            {
              "cx": "96",
              "cy": "78",
              "r": "14",
              "fill": "#D97A1E"
            }
          ],
          [
            "path",
            {
              "d": "M96 71 L96 79",
              "stroke": "#FFFFFF",
              "stroke-width": "2.8",
              "stroke-linecap": "round"
            }
          ],
          [
            "circle",
            {
              "cx": "96",
              "cy": "84.5",
              "r": "1.7",
              "fill": "#FFFFFF"
            }
          ]
        ]
      }
    }
  };
  function sealShapes(mood) {
    const m = SEAL_SHAPES.moods[mood] ?? { behind: [], front: [] };
    return [...SEAL_SHAPES.back, ...m.behind, ...SEAL_SHAPES.head, ...m.front];
  }

  // src/standard-history-card.ts
  var DERIVATION_3 = "standard_history/3";
  var NOT_COUNTED = "shop_preauth";
  var TIME = /^([0-9]{4})-([0-9]{2})-([0-9]{2})T([0-9]{2}):([0-9]{2}):([0-9]{2})Z$/u;
  var StandardHistoryInputError = class extends Error {
    constructor(message) {
      super(message);
      this.name = "StandardHistoryInputError";
    }
  };
  var InputError = StandardHistoryInputError;
  var own = (o, k) => Object.prototype.hasOwnProperty.call(o, k);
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
    if (deal.counterparty_class === NOT_COUNTED) return false;
    return !(derivation === DERIVATION_3 && own(deal, "left_out"));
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
      el("span", { class: "cvh-stamp-line" }, ...line)
    );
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
    return out;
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
  function readSlot(r, v, path, needBy, allowOwn = false, pointer) {
    const bp = pointer ?? pointerOf(path);
    const o = r.object(
      v,
      path,
      allowOwn ? ["state", "by", "at", "through", "own"] : ["state", "by", "at", "through"],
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
    if (state === "passed") {
      if (!o || !("at" in o)) r.refuse(path, "a passed slot needs at");
      if (needBy && !(o && "by" in o))
        r.refuse(path, "a passed second-signature slot needs by");
    }
    return { state, by, at, through, own: own2, src: `input:${bp}` };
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
    if (isObj(v) && v["kind"] === "checkpoint") {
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
        "opened_at",
        "last_at",
        "record",
        "both_sides_signed",
        "witness",
        "second_signature",
        "sample",
        "result"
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
    for (const m of ["sample", "result"])
      if (m in o && !ownerPage)
        r.refuse(
          `${path}.${m}`,
          "is only for the owner's own page, not a picked selection"
        );
    return {
      kind: "deal",
      sample: "sample" in o ? r.bool(o["sample"], `${path}.sample`) === true : false,
      result: "result" in o ? r.oneOf(o["result"], `${path}.result`, DEAL_RESULTS) : void 0,
      at: pointerOf(path),
      asked: r.string(o["asked"], `${path}.asked`) ?? "",
      outcome: r.string(o["outcome"], `${path}.outcome`, 200) ?? "",
      money: "money" in o ? r.string(o["money"], `${path}.money`, 200) : void 0,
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
  var HEX64 = /^[0-9a-f]{64}$/u;
  var DIGITS = /^(0|[1-9][0-9]{0,299})$/u;
  var CURRENCY = /^(?:[A-Z]{3}|[-a-z0-9]{3,8}:[-_a-zA-Z0-9]{1,32}\/[-a-z0-9]{3,8}:[-.%a-zA-Z0-9]{1,128})$/u;
  function isObj(v) {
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
    if (!DIGITS.test(value) || !CURRENCY.test(code) || typeof scale !== "number" || !Number.isSafeInteger(scale) || scale < 0 || scale > 255) {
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
    if (!isObj(doc)) return bad("is not a bundle");
    const records = doc["records"];
    const root = Array.isArray(records) ? records[0] : void 0;
    if (!isObj(root)) return bad("has no root record");
    const cid = root["capsule_id"];
    const disclosures = doc["disclosures"];
    const disclosed = typeof cid === "string" && isObj(disclosures) ? disclosures[cid] : void 0;
    const card = isObj(disclosed) ? disclosed["agent_input"] : void 0;
    if (!isObj(card)) return bad("discloses no card on its root record");
    const derivation = card["derivation"];
    if (typeof derivation !== "string" || !/^standard_history\/[1-4]$/u.test(derivation))
      return bad("its card is not a standard_history card");
    const oc = card["outcomes"];
    if (isObj(oc) && Object.keys(oc).some(
      (k) => !["of", "held", "did_not_hold", "undecided"].includes(k)
    ))
      return bad("its card's outcomes carry a member SH \xA74 does not have");
    const of = isObj(oc) ? count(oc["of"]) : void 0;
    const held = isObj(oc) ? count(oc["held"]) : void 0;
    const didNotHold = isObj(oc) ? count(oc["did_not_hold"]) : void 0;
    const undecided = isObj(oc) ? count(oc["undecided"]) : void 0;
    if (of === void 0 || held === void 0 || didNotHold === void 0 || undecided === void 0 || held + didNotHold + undecided !== of)
      return bad("its card's outcomes are not a tally");
    const nc = card["not_counted"];
    const waiting = isObj(nc) ? count(nc["no_witness_time"]) ?? 0 : 0;
    const keyId = typeof root["key_id"] === "string" ? root["key_id"] : "";
    const signedAt = typeof root["timestamp"] === "string" ? atCard(parseInstant(root["timestamp"]), "/records/0/timestamp") : void 0;
    const cardP = `/disclosures/${seg(cid)}/agent_input`;
    const extP = "/extensions/x-standard-history~1v0";
    const ext = isObj(doc["extensions"]) ? doc["extensions"]["x-standard-history/v0"] : void 0;
    const asOf = isObj(ext) && isObj(ext["as_of"]) && typeof ext["as_of"]["anchor_time"] === "string" ? atCard(
      parseInstant(ext["as_of"]["anchor_time"]),
      `${extP}/as_of/anchor_time`
    ) : void 0;
    const policyWindow = isObj(ext) && isObj(ext["policy"]) ? ext["policy"]["window"] : void 0;
    const windowFrom = derivation === "standard_history/1" ? policyWindow : card["window"];
    const anchorTime = isObj(ext) && isObj(ext["as_of"]) ? ext["as_of"]["anchor_time"] : void 0;
    const countedBy = (d) => {
      if (!isObj(windowFrom) || typeof anchorTime !== "string") return true;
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
    if (isObj(ext) && "deals" in ext) {
      deals = [];
      const list = ext["deals"];
      if (!Array.isArray(list)) return bad("its deals are not a list");
      for (const [i, d] of list.entries()) {
        const path = `input.machine.text deals[${i}]`;
        if (!isObj(d)) {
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
            const status = isObj(row) ? row["status"] : void 0;
            const value = isObj(row) ? row["value"] : void 0;
            const remedy = isObj(row) ? row["remedy"] : void 0;
            if (!isObj(row) || row["owed_by"] !== "holder" && row["owed_by"] !== "counterparty" || typeof status !== "string" || !ROW_STATUSES.includes(status) || value !== void 0 && value !== "met" && value !== "not_met" || remedy !== void 0 && typeof remedy !== "string") {
              r.refuse(path, "has a row that is not an SH \xA711.2 row result");
              continue;
            }
            terms.push({
              holder: row["owed_by"] === "holder",
              status,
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
        keyId: "card:/records/0/key_id",
        derivation: `card:${cardP}/derivation`,
        deals: `card:${extP}/deals`,
        of: `card:${cardP}/outcomes/of`,
        held: `card:${cardP}/outcomes/held`,
        didNotHold: `card:${cardP}/outcomes/did_not_hold`,
        undecided: `card:${cardP}/outcomes/undecided`,
        waiting: `card:${cardP}/not_counted/no_witness_time`
      },
      derivation,
      keyId,
      signedAt,
      outcomes: { of, held, didNotHold, undecided },
      waiting,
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
    const ho = r.object(o["holder"], "input.holder", ["name"], ["name"]);
    const name = ho ? r.string(ho["name"], "input.holder.name", 200) : void 0;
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
    if (digest !== void 0 && !HEX64.test(digest))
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
          if (settleDigest !== void 0 && !HEX64.test(settleDigest))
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
    if (r.reasons.length > 0 || !obj || name === void 0)
      return {
        ok: false,
        reasons: r.reasons.length > 0 ? r.reasons : ["input: no card"]
      };
    const parts = drawCardParts({
      owner: reader === "owner",
      words,
      name,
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
        "data-verdict": parts.failed ? "failed" : "pass"
      },
      parts.header,
      parts.asOfBar,
      // The shared order (#448): verdict (the hero), facts (the deals), trust (one line, then what this does not
      // show), then the one Technical details disclosure, and the footer. The tiles and badges follow the verdict
      // (#556 H1).
      el(
        "div",
        { class: "cvh-main" },
        parts.hero,
        parts.tiles,
        parts.badges,
        parts.rows,
        parts.trust,
        parts.notProven
      ),
      el("div", { class: "cvh-wide" }, parts.technical, parts.footer)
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
        name === void 0 ? say("card.title") : say("card.title.named", { name: nameV })
      ),
      el(
        "p",
        { class: "cvh-tags" },
        el(
          "span",
          { class: "cvh-tag", "data-audience": owner ? "private" : "shared" },
          say(owner ? "card.tag.private" : "card.tag.shared")
        ),
        // A card someone was sent also wears the round SHARED stamp (#481).
        owner ? null : el(
          "span",
          { class: "cvh-shared-stamp", "data-stamp": "shared" },
          say("card.stamp.shared")
        ),
        download
      )
    );
    const oc = real;
    const counts = unsplit ? say("card.counts.sample_unsplit") : oc.of === 0 ? say("card.counts.none") : plural("card.counts", oc.of, {}, cnt("of", oc.of)) + (oc.didNotHold === 0 && oc.undecided === 0 ? say(oc.of === 1 ? "card.counts.all.one" : "card.counts.all") : say("card.counts.didnt", { k: cnt("didNotHold", oc.didNotHold) }) + (oc.undecided > 0 ? say("card.counts.open", { u: cnt("undecided", oc.undecided) }) : ""));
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
        counts
      ),
      el(
        "p",
        { class: "cvh-hero-note" },
        owner ? say("card.reported.owner") : name === void 0 ? say("card.reported.unnamed") : say("card.reported", { name: nameV })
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
        as_offered: unsplit ? { state: "neutral", text: [say("card.trust.as_offered.sample")] } : oc2.didNotHold > 0 ? { state: "not_met", text: [say2("trust.as_offered.not_met")] } : oc2.undecided > 0 ? { state: "neutral", text: [say2("trust.as_offered.open")] } : oc2.of === 0 ? (
          // An empty tally says no term came due only when nothing was left out of it: deals still waiting
          // for a time-stamp are not counted, and may have had terms fall due.
          obj.waiting > 0 ? { state: "neutral", text: [say2("trust.as_offered.open")] } : {
            state: "neutral",
            text: [say2("trust.as_offered.none_due")]
          }
        ) : { state: "met", text: [say2("trust.as_offered.met")] },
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
      ].map(([k, c, n]) => tile(k, cnt(c, n), say(`card.tile.${k}`))),
      sampleN > 0 ? tile(
        "sample",
        inputDerived("grouped", ["/sample"], grouped(String(sampleN))),
        plural(
          "card.tile.sample",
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
        ([k, st]) => el(
          "li",
          {
            class: "cvh-badge-item",
            "data-badge": k,
            "data-state": STATE_WORD[st] ?? "not-checked"
          },
          say(`card.badge.${k}`),
          " ",
          say(`card.badge.state.${st}`)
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
        let mood = "";
        const t = d.terms;
        if (t !== void 0 && t.length > 0) {
          const ruled = t.find(
            (x2) => x2.status === "ruled" && x2.value === "not_met"
          );
          if (ruled) {
            mood = "not_as_agreed";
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
            if (x?.settle !== void 0) mood = "done";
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
            const has = (st) => t.some((x2) => x2.status === st);
            line = say(
              has("waiting") ? "card.row.open.waiting" : has("agreed_so_far") ? "card.row.open.contest" : has("no_statement") ? "card.row.open.no_statement" : has("not_due") ? "card.row.open.not_due" : has("not_reached") ? "card.row.open.not_reached" : "card.row.outcome.undecided"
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
            "data-deal-state": mood === "" ? "plain" : mood,
            "data-row": "",
            // A deal the card does not count (outside its window, left out) is marked and says so (V9).
            ...d.counted ? {} : { "data-sample": "" }
          },
          d.counted ? null : el(
            "p",
            { class: "cvh-row-detail", "data-history": "not-counted" },
            say("card.row.not_counted")
          ),
          el(
            "div",
            { class: "cvh-row-head" },
            mood !== "" ? sealSvg(mood) : null,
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
              mood !== "" ? el("p", { class: "cvh-sr" }, say(`card.seal.${mood}`)) : null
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
    const sig = m ? (m.proof["producer_signatures"] ?? "absent") === "pass" ? "pass" : m.proof["producer_signatures"] === "fail" ? "fail" : "absent" : mod?.signature.status === "PASS" ? "pass" : mod?.signature.status === "FAIL" ? "fail" : mod?.signature.status === "NOT_PRESENT" ? "none" : "absent";
    const signerKey = mod?.signature.status === "PASS" && mod.signature.key !== null ? mod.signature.key : obj.keyId;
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
    const proofRow = (code, status, label, row = {
      id: code,
      by: "capsulectl"
    }) => el(
      "li",
      {
        class: "cvh-proof-row",
        "data-check": code,
        "data-check-status": status,
        "data-trust-row": row.id,
        "data-state": STATE_WORD[status] ?? "not-checked",
        "data-by": row.by
      },
      el(
        "span",
        { class: "cvh-mark", "data-status": status },
        STATE_MARK[STATE_WORD[status] ?? "not-checked"] ?? "\u25CB"
      ),
      el(
        "span",
        null,
        // A reason begins with the state words itself (Sherlock2, #631), so the status line is not said twice.
        row.reason === void 0 ? el(
          "span",
          { class: "cvh-sr" },
          // A countersignature is read from the copy; the verifier did not report it.
          `${say(`card.proof.status.${status === "reported" && row.by === "copy" ? "reported_copy" : status}`)}: `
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
        owner ? say("card.footer.private") : say("card.footer.shared", { name: nameV })
      ),
      el(
        "p",
        null,
        say("card.footer.built.before"),
        time2(m.built),
        say("card.footer.built.after")
      )
    );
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
      footer
    };
  }
  function moduleChecks(mod, say, time2) {
    const mark2 = (status) => status === "PASS" ? "\u2713" : status === "FAIL" ? "\u2717" : "\u2013";
    const rows = Object.entries(mod.properties ?? {}).map(
      ([p, status]) => el(
        "li",
        { class: "cvh-proof-row", "data-check": p, "data-check-status": status },
        el("span", { class: "cvh-mark", "data-status": status }, mark2(status)),
        el(
          "span",
          null,
          el(
            "span",
            { class: "cvh-sr" },
            `${say(`card.module.status.${status}`)}: `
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
    const byRows = card["derivation"] === "standard_history/3" || card["derivation"] === "standard_history/4";
    const num = (v) => typeof v === "number" ? v : 0;
    const oc = isObj(card["outcomes"]) ? card["outcomes"] : {};
    const nc = isObj(card["not_counted"]) ? card["not_counted"] : {};
    const asOf = mc.asOf?.["anchor_time"];
    const deals = mc.deals === void 0 ? void 0 : mc.deals.filter(isObj).map((d) => {
      const amount = isObj(d["amount"]) ? d["amount"] : void 0;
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
        terms: byRows && Array.isArray(d["rows"]) ? d["rows"].filter(isObj).map((row) => ({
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
      asOf: typeof asOf === "string" ? parseInstant(asOf) : void 0,
      deals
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
  function sealSvg(mood) {
    const shapes = sealShapes(mood);
    return el(
      "svg",
      {
        viewBox: "0 0 120 120",
        width: "48",
        height: "48",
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
    "period"
  ];
  function buildHistoryView(input, overlay, options = {}) {
    const r = new Reader();
    if (isObj(input) && "machine" in input) {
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
    const ho = r.object(o["holder"], "input.holder", ["node", "name"], []);
    const node2 = ho && "node" in ho ? r.string(ho["node"], "input.holder.node", 200) : void 0;
    const name = ho && "name" in ho ? r.string(ho["name"], "input.holder.name", 200) : void 0;
    const isNode = node2 !== void 0;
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
          ["id", "status", "values"],
          ["id", "status"]
        );
        if (!co) return;
        const id = r.oneOf(co["id"], `${path}.id`, HISTORY_CHECK_IDS);
        const status = r.oneOf(co["status"], `${path}.status`, [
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
        if (id && status) checks.push({ id, status });
      });
      if (!isNode && !checks.some((x) => x.id === "deal_report"))
        checks.push({ id: "deal_report", status: "not_run" });
    } else r.refuse("input.checks", "is not a list");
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
      const keys = [
        "standard_history",
        "history_segments",
        "record_at_completion",
        "adjudications",
        "exchange_corroboration",
        "adjudicate_differing_twins",
        "witnesses",
        "own_witnesses",
        "share_deal_half",
        "stranger_safe"
      ];
      const so = r.object(o["sharing"], "input.sharing", keys, []);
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
    const say = (key, values = {}, ptr) => {
      const text = words[key] ?? BASE[key];
      if (text === void 0)
        throw new Error(`history-view: no words for ${key}`);
      return markedWord(key, text, values, PLACEHOLDER, void 0, ptr);
    };
    const plural = (key, n, values = {}, nText = String(n)) => say(`${key}.${n === 1 ? "one" : "other"}`, { n: nText, ...values });
    const short = (id) => id.length > 12 ? id.slice(0, 12) : id;
    const nameV = inputText("/holder/name", name ?? "");
    const rowsN = inputDerived("len", ["/rows"], String(rows.length));
    const failedCheck = checks.some(
      (c) => c.status === "fail" && !SLOT_CHECKS.has(c.id)
    );
    const failed = failedCheck;
    const dealsMode = reader === "owner" && !isNode && !picked && !failed && outcome === "answered" && rows.some((x) => x.sample || x.result !== void 0);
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
    const witnessMention = (raw, own2, ptr) => {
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
          say("witness.own") + say("witness.domain")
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
    const header = el(
      "header",
      { class: "cvh-header", "data-history": "header" },
      el("h1", { class: "cvh-title" }, title),
      period ? el(
        "p",
        { class: "cvh-scope" },
        say("scope.period", {
          from: dateOf(period.from),
          to: dateOf(period.to)
        })
      ) : null,
      el("p", { class: "cvh-badge", "data-audience": audienceKind }, badge),
      audienceKind === "anyone" ? el("p", { class: "cvh-subtitle" }, say("badge.anyone")) : null
    );
    const asOfBar = el(
      "p",
      { class: "cvh-asof", "data-history": "as-of" },
      say("card.asof.owner"),
      " ",
      dealsMode ? timeEl(built) : minuteV(built),
      " \xB7 ",
      say("card.asof.newer")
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
        const counts = /* @__PURE__ */ new Map();
        for (const x of rows) {
          const w = x.outcome.toLowerCase();
          counts.set(w, (counts.get(w) ?? 0) + 1);
        }
        heroLines.push(
          plural(
            "hero.node.deals",
            rows.length,
            {
              outcomes: inputDerived(
                "outcomes",
                ["/rows"],
                [...counts].map(([w, n]) => `${n} ${w}`).join(", ")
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
            s.src === void 0 ? void 0 : `${s.src.slice("input:".length)}/by`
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
          ...x.money !== void 0 ? [inputText(`${x.at}/money`, x.money)] : [],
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
                `/sharing/witnesses/${i}`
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
    const stateWord = (st) => st === "fail" ? "failed" : st === "not_run" ? "not-checked" : drawnWhere === "page" ? "passed" : "reported";
    const ranBy = drawnWhere === "page" ? "page" : checkedBy === "" ? "builder" : checkedBy;
    const shown = drawRows ? rows : [];
    const nRows = shown.length;
    const countOf = (pick) => shown.filter((x) => pick(x) === "passed").length;
    const signedBoth = countOf((x) => signedOf(x).state);
    const stamped = countOf((x) => x.witness.state);
    const countersigned = countOf((x) => x.second.state);
    const badgeState = (check, count2, slotOf) => statusOf(check) === "fail" || shown.some((x) => slotOf(x).state === "failed") ? "failed" : nRows > 0 && count2 === nRows && statusOf(check) === "pass" ? stateWord("pass") : "not-checked";
    const badgeStates = {
      signed: badgeState("both_sides_signed", signedBoth, signedOf),
      witnessed: badgeState("witness", stamped, (x) => x.witness),
      countersigned: badgeState(
        "second_signature",
        countersigned,
        (x) => x.second
      )
    };
    const nShown = inputDerived(
      drawRows ? "len" : "none",
      ["/rows"],
      String(nRows)
    );
    const kSigned = {
      k: inputDerived(
        "slotpass:both_sides_signed",
        ["/rows", "/checks"],
        String(signedBoth)
      ),
      n: nShown
    };
    const kStamped = {
      k: inputDerived("slotpass:witness", ["/rows"], String(stamped)),
      n: nShown
    };
    const kCounter = {
      k: inputDerived(
        "slotpass:second_signature",
        ["/rows"],
        String(countersigned)
      ),
      n: nShown
    };
    const trustRows = [
      ...drawRows ? [
        [
          "signed",
          // Rows that carry no signed agreement leave the badge as the old page had it: nothing here to check.
          say(
            signedBoth > 0 || statusOf("both_sides_signed") !== void 0 ? "trust.badge.signed.rows" : "trust.badge.signed",
            kSigned
          )
        ],
        ["witnessed", say("trust.badge.witnessed", kStamped)],
        ["countersigned", say("trust.badge.countersigned", kCounter)]
      ].map(([id, text]) => ({
        id,
        state: badgeStates[id],
        by: id === "signed" && statusOf("both_sides_signed") === void 0 ? "none" : ranBy,
        // The state is shown beside the explanation, as it is on the badge (one list, V6).
        text: `${say(`trust.state.${badgeStates[id]}`)}: ${text}`
      })) : [],
      ...checks.map((c) => ({
        id: c.id,
        status: c.status,
        state: stateWord(c.status),
        by: ranBy,
        text: say("check.line", {
          status: say(`trust.state.${stateWord(c.status)}`),
          name: say(`check.${c.id}`)
        })
      }))
    ];
    if (chain) {
      const links = ["checkpoint_signatures", "checkpoint_chain", "consistency"];
      const chainState = links.some((id) => statusOf(id) === "fail") ? "failed" : links.every((id) => statusOf(id) === "pass") ? stateWord("pass") : "not-checked";
      const w = chain.witness;
      const rowState = w.state === "failed" ? "failed" : chainState;
      const line = [
        `${say(`trust.state.${rowState}`)}: `,
        plural(
          "chain.line",
          chain.entries,
          { at: minuteOf(chain.sealed) },
          inputText("/chain/entries", String(chain.entries))
        ),
        ...w.state === "passed" && w.by !== void 0 ? withMentions(say("chain.by", { by: WITNESS_MARK }), [
          witnessMention(w.by, w.own, "/chain/witness/by")
        ]) : [],
        ...w.state === "failed" ? [say("chain.witness.failed")] : []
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
    if (drawRows)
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
    const badges = drawRows ? el(
      "ul",
      { class: "cvh-badges", "data-history": "badges" },
      ...["signed", "witnessed", "countersigned"].map(
        (k) => el(
          "li",
          {
            class: "cvh-badge-item",
            "data-badge": k,
            "data-state": badgeStates[k]
          },
          say(`card.badge.${k}`),
          " ",
          say(`trust.state.${badgeStates[k]}`)
        )
      )
    ) : null;
    const CHECK_OF_BADGE = {
      signed: "both_sides_signed",
      witnessed: "witness",
      countersigned: "second_signature"
    };
    const BADGE_OF_CHECK = new Map(
      Object.entries(CHECK_OF_BADGE).map(([b, c]) => [c, b])
    );
    const trustShown = dealsMode ? trustRows.filter((r2) => !(r2.status !== void 0 && BADGE_OF_CHECK.has(r2.id))).map((r2) => {
      const check = CHECK_OF_BADGE[r2.id];
      const status = r2.status === void 0 && check !== void 0 ? statusOf(check) : void 0;
      return status === void 0 ? r2 : { ...r2, status };
    }).sort((a, b) => {
      const at = (r2) => checks.findIndex((c) => c.id === (CHECK_OF_BADGE[r2.id] ?? r2.id));
      return at(a) - at(b);
    }) : trustRows;
    const TALLY = [
      ["passed", ["passed"]],
      ["unchecked", ["reported", "not-checked"]],
      ["failed", ["failed"]]
    ];
    const tally = dealsMode ? el(
      "ul",
      { class: "cvh-pills cvh-tally", "data-history": "tally" },
      ...TALLY.map(([group, states]) => {
        const n = trustShown.filter((r2) => states.includes(r2.state)).length;
        return el(
          "li",
          {
            class: "cvh-pill",
            "data-state": group,
            ...n === 0 ? { "data-zero": "" } : {}
          },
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
    const TRUST_FRACTION = {
      signed: kSigned,
      witnessed: kStamped,
      countersigned: kCounter
    };
    const dealsTrustLine = (r2) => {
      const key = r2.id === "deal_report" ? "deal_report" : r2.id;
      const words2 = r2.id === "signed" || r2.id === "witnessed" || r2.id === "countersigned" || r2.id === "deal_report" ? say(`deals.trust.title.${key}`) : void 0;
      if (words2 === void 0)
        return [typeof r2.text === "string" ? r2.text : r2.text.join("")].map(
          (t) => el("span", { class: "cvh-trust-title" }, t)
        );
      const fraction = TRUST_FRACTION[r2.id];
      return [
        el("span", { class: "cvh-trust-title" }, words2),
        el(
          "span",
          { class: "cvh-trust-sub" },
          // No row carries a countersignature: there is nothing left to check, so the line says none.
          r2.id === "countersigned" && shown.every((x) => x.second.state === "none") ? say("deals.trust.sub.none") : say(`trust.state.${r2.state}`),
          ...fraction !== void 0 ? [" \xB7 ", say("tile.fraction", fraction)] : [],
          ...r2.id === "signed" ? [" \xB7 ", say("deals.trust.sub.signed")] : []
        )
      ];
    };
    const trust = trustRows.length === 0 && records.length === 0 ? null : el(
      "section",
      {
        class: "cvh-trust-block",
        "data-section": "trust",
        "data-history": "checked"
      },
      el("h2", null, say("card.trust.heading")),
      (drawRows || chain !== void 0) && lockChecked ? el(
        "p",
        null,
        el("strong", null, say("seal.title")),
        " ",
        say(isNode ? "seal.chain" : "seal.deals")
      ) : null,
      dealsMode ? el("p", { class: "cvh-note" }, say("deals.trust.sub")) : null,
      dealsMode ? tally : pills.length > 0 ? el("ul", { class: "cvh-pills" }, ...pills) : null,
      // A slot that covers only part of a deal's steps, or failed, is said row by row (the badge counts it whole).
      dealsMode ? coverage : null,
      el(
        "ul",
        { class: "cvh-trust-rows" },
        ...trustShown.map(
          (r2) => el(
            "li",
            {
              // `cvh-check` rows are the input's checks, one each, carrying its status; the badge rows are
              // read from the rows' slots and are not checks of the input.
              class: r2.status === void 0 ? "cvh-badge-row" : "cvh-check",
              ...r2.status !== void 0 ? { "data-status": r2.status } : {},
              "data-trust-row": r2.id,
              "data-state": r2.state,
              "data-by": r2.by
            },
            ...dealsMode ? dealsTrustLine(r2) : typeof r2.text === "string" ? [r2.text] : r2.text
          )
        )
      ),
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
              say("deals.records.title")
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
          ...records
        )
      ] : records
    );
    const closing = outcome === "answered" && !failed && (drawRows || chain !== void 0) ? el(
      "p",
      {
        class: "cvh-closing",
        "data-history": "closing",
        "data-claims": lockChecked ? lockChecks.join(" ") : ""
      },
      say(
        `closing.${isNode ? "node" : "deals"}${lockChecked ? "" : ".unchecked"}`
      ),
      " ",
      say("closing.at", { at: minuteV(built) })
    ) : null;
    let dealsLayout;
    if (dealsMode) {
      const real = rows.filter((x) => !x.sample);
      const samples = rows.filter((x) => x.sample);
      const kinds = DEAL_RESULTS;
      const countOf2 = (list, k) => list.filter((x) => x.result === k).length;
      const known = (list) => list.every((x) => x.result !== void 0);
      const cnt = (scope, what, n) => inputDerived(`count:${scope}:${what}`, ["/rows"], String(n));
      const whatOf = (list, scope) => {
        const present = kinds.filter((k) => countOf2(list, k) > 0);
        if (present.length === 1) return say(`deals.all.${present[0]}`);
        return markedList(
          present.map(
            (k) => say(`deals.count.${k}`, { n: cnt(scope, k, countOf2(list, k)) })
          ),
          ", "
        );
      };
      const realN = cnt("real", "all", real.length);
      const sampleN = cnt("sample", "all", samples.length);
      const realKnown = real.length > 0 && known(real);
      const sampleKnown = samples.length > 0 && known(samples);
      const ruledN = countOf2(real, "ruled_not_met");
      const against = ruledN + countOf2(real, "not_met") > 0;
      const headline = real.length === 0 ? say("deals.head.none") : realKnown ? plural(
        "deals.head",
        real.length,
        { what: whatOf(real, "real") },
        realN
      ) : plural("deals.head.bare", real.length, {}, realN);
      const cap = samples.length > 0 ? plural(
        "deals.cap.samples",
        samples.length,
        {
          what: sampleKnown ? say("deals.cap.what", { what: whatOf(samples, "sample") }) : ""
        },
        sampleN
      ) : null;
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
      const sampleAllMet = samples.length > 0 && sampleKnown && countOf2(samples, "met") === samples.length;
      const dealTiles = el(
        "ul",
        { class: "cvh-tiles", "data-history": "tiles" },
        tileOf(
          "run",
          say("deals.tile.run"),
          plural("deals.tile.run.value", real.length, {}, realN),
          newest ? timeEl(newest.opened) : null
        ),
        realKnown ? tileOf(
          "ruled",
          say("deals.tile.ruled"),
          cnt("real", "ruled_not_met", ruledN),
          ruledN > 0 ? say("deals.tile.ruled.note") : null
        ) : null,
        samples.length > 0 ? tileOf(
          "sample",
          say("deals.tile.sample"),
          sampleN,
          say(
            sampleAllMet ? "deals.tile.sample.note.met" : "deals.tile.sample.note"
          )
        ) : null
      );
      const flag = samples.length > 0 ? el(
        "aside",
        { class: "cvh-callout", "data-history": "samples-note" },
        plural("deals.flag", samples.length, {}, sampleN)
      ) : null;
      const resultLine = (x) => x.result === void 0 ? inputText(`${x.at}/outcome`, x.outcome) : say(`deals.result.${x.result}`);
      const mainLine = (x) => x.result === "ruled_not_met" && x.outcome !== "" ? inputText(`${x.at}/outcome`, x.outcome) : resultLine(x);
      const dealRow = (x) => el(
        "li",
        {
          class: "cvh-deal",
          "data-history": "row",
          "data-row": "",
          ...x.result !== void 0 ? { "data-result": x.result } : {}
        },
        el(
          "p",
          { class: "cvh-deal-meta" },
          inputText(`${x.at}/asked`, x.asked),
          " \xB7 ",
          timeEl(x.opened),
          ...x.money !== void 0 ? [" \xB7 ", inputText(`${x.at}/money`, x.money)] : []
        ),
        el("p", { class: "cvh-deal-what" }, mainLine(x)),
        x.result !== void 0 && x.result !== "ruled_not_met" ? el(
          "p",
          { class: "cvh-deal-detail" },
          inputText(`${x.at}/outcome`, x.outcome)
        ) : null,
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
      const otherRows = real.filter((x) => !isRuled(x));
      const sampleRow = samples.length > 0 ? el(
        "li",
        {
          class: "cvh-deal cvh-deal-samples",
          "data-history": "samples",
          "data-sample": ""
        },
        el(
          "details",
          null,
          el(
            "summary",
            null,
            el(
              "span",
              { class: "cvh-deal-meta" },
              plural("deals.samples.title", samples.length, {}, sampleN)
            ),
            el(
              "span",
              { class: "cvh-deal-what" },
              say(
                sampleAllMet ? "deals.samples.line.met" : "deals.samples.line"
              )
            )
          ),
          el(
            "ul",
            { class: "cvh-sample-list" },
            ...samples.map(
              (x) => el(
                "li",
                null,
                inputText(`${x.at}/asked`, x.asked),
                " \xB7 ",
                resultLine(x),
                " \xB7 ",
                timeEl(x.opened),
                ...x.result !== void 0 ? [" \xB7 ", inputText(`${x.at}/outcome`, x.outcome)] : [],
                ...x.last.ms !== x.opened.ms ? [" \xB7 ", say("row.last", { at: minuteV(x.last) })] : []
              )
            )
          )
        )
      ) : null;
      const mood = against ? "not_as_agreed" : "";
      dealsLayout = [
        el(
          "section",
          { class: "cvh-outcome", "data-history": "hero" },
          el(
            "div",
            { class: "cvh-hero" },
            mood !== "" ? sealSvg(mood) : null,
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
              cap === null ? null : el("p", { class: "cvh-hero-note" }, cap)
            )
          ),
          el(
            "p",
            { class: "cvh-why", "data-history": "does-not-show" },
            say("deals.why")
          ),
          dealTiles,
          flag,
          badges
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
            ...otherRows.map(dealRow),
            sampleRow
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
        "data-surface": surface,
        "data-verdict": failed ? "failed" : claimsPass ? "pass" : "unchecked"
      },
      header,
      asOfBar,
      el(
        "div",
        { class: "cvh-main cvh-wide" },
        ...dealsLayout ?? [
          hero,
          tiles,
          callout,
          badges,
          rowList,
          periodBlock,
          shares
        ],
        trust,
        closing,
        dealsMode ? el(
          "p",
          { class: "cvh-note", "data-history": "times" },
          say("card.footer.utc")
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
    const words = isObj(overlay) && isObj(overlay["entries"]) ? overlay["entries"]["card.footer.local"] : void 0;
    if (note) {
      const word = container.ownerDocument.createElement("data");
      word.setAttribute("data-src", "pack");
      word.setAttribute("data-key", "card.footer.local");
      word.textContent = typeof words === "string" ? words : BASE["card.footer.local"] ?? "";
      note.replaceChildren(word);
    }
  }
  var historyViewStyles = `.cv-history{--cvh-ink:#1f2733;--cvh-slate:#6b7482;--cvh-line:#e3ded3;--cvh-cream:#f6f2ea;--cvh-navy:#232f42;--cvh-ok:#2e7d5b;--cvh-bad:#b5462f;font:16px/1.45 system-ui,sans-serif;color:var(--cvh-ink);max-width:1120px;margin:0 auto;padding:16px;display:grid;gap:16px}
.cv-history h1{font-size:22px;margin:0}.cv-history h2{font-size:15px;margin:0 0 8px;color:var(--cvh-navy)}
.cvh-header p{margin:4px 0}.cvh-badge{display:inline-block;border:1px solid var(--cvh-line);border-radius:6px;padding:2px 8px;font-size:12px;font-weight:700;letter-spacing:.02em}
.cvh-badge[data-audience=private]{background:#fbefd9;border-color:#e8a33d}.cvh-built,.cvh-note{color:var(--cvh-slate);font-size:13px}
.cvh-hero-line{font-size:20px;font-weight:700;margin:0}.cvh-hero-note{margin:6px 0 0;color:var(--cvh-slate)}
.cvh-chips{list-style:none;padding:0;margin:0;display:flex;flex-wrap:wrap;gap:8px}.cvh-chip{background:var(--cvh-cream);border-radius:999px;padding:3px 10px;font-size:13px}
.cvh-rows{list-style:none;padding:0;margin:0}.cvh-row{border:1px solid var(--cvh-line);border-radius:10px;padding:10px 12px;margin:0 0 10px}
.cvh-row p{margin:0 0 4px}.cvh-row-title{font-weight:700}.cvh-row-detail{color:var(--cvh-slate);font-size:14px}
.cvh-proof summary{cursor:pointer;font-size:13px;color:var(--cvh-slate)}.cvh-proof code{font-size:12px;word-break:break-all}
.cvh-stamps{list-style:none;padding:0;margin:8px 0 0;display:flex;flex-wrap:wrap;gap:8px}
.cvh-seal-slot{border:2px solid var(--cvh-navy);border-radius:999px;padding:2px 10px;font-size:12px;color:var(--cvh-navy)}
.cvh-seal-slot[data-filled=no]{border-style:dotted;border-color:#9aa1ab;color:var(--cvh-slate)}
.cvh-stamp{flex:1 1 104px;max-width:140px;min-width:0;display:flex;flex-direction:column;align-items:center;gap:6px;text-align:center;font-size:13px;color:var(--cvh-slate)}
.cvh-stamp-disc{box-sizing:border-box;width:104px;height:104px;border:3px dashed #9aa1ab;border-radius:50%;display:flex;flex-direction:column;align-items:center;justify-content:center;padding:6px;color:var(--cvh-slate)}
.cvh-stamp[data-shape=filled] .cvh-stamp-disc{border-style:solid;border-color:var(--cvh-ok);background:#e6f3eb;color:var(--cvh-ok)}
.cvh-stamp[data-shape=partial] .cvh-stamp-disc,.cvh-stamp[data-shape=reported] .cvh-stamp-disc{border-style:solid;border-color:var(--cvh-ok);color:var(--cvh-ok)}
.cvh-stamp[data-shape=failed] .cvh-stamp-disc{border-style:solid;border-color:var(--cvh-bad);background:#fbe9e9;color:var(--cvh-bad)}
.cvh-stamp-mark{font-size:20px;font-weight:700;line-height:1;min-height:20px}.cvh-stamp[data-shape=filled] .cvh-stamp-mark::before{content:"\\2713"}.cvh-stamp[data-shape=partial] .cvh-stamp-mark::before,.cvh-stamp[data-shape=reported] .cvh-stamp-mark::before{content:"\\25D0"}.cvh-stamp[data-shape=failed] .cvh-stamp-mark::before{content:"\\2717"}.cvh-stamp-name{font-weight:800;font-size:12px;line-height:1.2;overflow-wrap:normal;word-break:normal;hyphens:none}.cvh-stamp-line{margin:0;overflow-wrap:anywhere}
.cvh-shared-stamp{display:inline-flex;align-items:center;justify-content:center;width:104px;height:104px;box-sizing:border-box;border:3px solid var(--cvh-navy);border-radius:50%;color:var(--cvh-navy);transform:rotate(-8deg);font-size:12px;font-weight:800;letter-spacing:.4px}
.cvh-callout,.cvh-shares,.cvh-seal,.cvh-periods{border:1px solid var(--cvh-line);border-radius:10px;padding:12px}
.cvh-callout{background:var(--cvh-cream)}.cvh-callout p,.cvh-seal p{margin:0 0 6px}.cvh-shares ul,.cvh-periods ul{margin:0;padding-left:18px}
.cvh-seal-title{font-weight:700}.cvh-checked summary{cursor:pointer;font-weight:700;color:var(--cvh-navy)}
.cvh-check[data-status=fail]{color:var(--cvh-bad)}.cvh-check[data-status=pass]{color:var(--cvh-ok)}
.cvh-main,.cvh-side{display:grid;gap:16px;align-content:start}.cvh-refused{border:1px solid var(--cvh-bad);color:var(--cvh-bad);padding:8px 12px;border-radius:8px}
.cvh-card{--cvh-ink:#1b1f27;--cvh-slate:#4d5564;--cvh-line:#d3d7de;--cvh-cream:#f4f5f7;--cvh-navy:#2445a8;--cvh-ok:#17603a;--cvh-bad:#a31d1d}
.cvh-card .cvh-header{display:flex;flex-wrap:wrap;gap:8px 16px;align-items:center;justify-content:space-between}.cvh-tags{display:flex;flex-wrap:wrap;gap:8px;align-items:center;margin:0}
.cvh-tag{border-radius:999px;padding:2px 10px;font-size:13px;background:#eceef2;color:#3d4452}.cvh-tag[data-audience=private]{background:#fcf1dc;color:#6f4700}
.cvh-button{display:inline-block;border-radius:8px;padding:6px 12px;font-weight:600;text-decoration:none;background:#e7ecfb;color:#1f3c94}
.cvh-card .cvh-hero,.cvh-panel,.cvh-card .cvh-row{background:#fff;border:1px solid var(--cvh-line);border-radius:16px;padding:14px 16px}
.cvh-card .cvh-hero-line{font-size:24px;line-height:1.25}.cvh-card .cvh-row{border-radius:12px}.cvh-card .cvh-row[data-deal-state=not_as_agreed]{border-color:#d97a1e;border-width:2px}
.cvh-hero:has(>.cvh-hero-text){display:flex;gap:12px;align-items:center}.cvh-hero-text{display:grid;gap:4px}.cvh-pills{list-style:none;padding:0;margin:0 0 8px;display:flex;flex-wrap:wrap;gap:8px}.cvh-pill{border:1px solid var(--cvh-line);border-radius:999px;padding:2px 10px;font-size:13px}.cvh-pill[data-state=failed]{border-color:var(--cvh-bad);color:var(--cvh-bad)}.cvh-trust-rows{list-style:none;padding:0;margin:0 0 8px;display:grid;gap:4px}.cvh-closing{margin:0;color:var(--cvh-slate);font-size:14px}.cvh-trust-block{border:1px solid var(--cvh-line);border-radius:10px;padding:12px}
.cvh-asof{grid-column:1/-1;margin:0;color:var(--cvh-slate);font-size:14px}
.cvh-tiles{list-style:none;padding:0;margin:0;display:grid;grid-template-columns:repeat(auto-fit,minmax(120px,1fr));gap:8px}.cvh-tile{background:#fff;border:1px solid var(--cvh-line);border-radius:12px;padding:10px 12px;display:grid;gap:2px}.cvh-tile-n{font-size:24px;font-weight:700}.cvh-tile-label{font-size:13px;color:var(--cvh-slate)}.cvh-tile[data-tile=sample]{border-style:dashed;grid-column:1/-1;grid-auto-flow:column;justify-content:start;align-items:baseline;gap:8px}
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
.cvh-outcome{background:#fff;border:1px solid var(--cvh-line);border-radius:14px;padding:16px;display:grid;gap:12px}.cvh-outcome .cvh-hero{display:flex;gap:12px;align-items:center}.cvh-outcome .cvh-seal-art{width:56px;height:56px;flex:none}.cvh-outcome .cvh-hero-line{font-size:24px;line-height:1.2}.cvh-outcome .cvh-hero-line[data-state=against]{color:var(--cvh-bad)}.cvh-why{margin:0;color:var(--cvh-slate)}
.cvh-outcome .cvh-tiles{grid-template-columns:repeat(auto-fit,minmax(130px,1fr))}.cvh-tile-note{font-size:12px;color:var(--cvh-slate)}.cvh-outcome .cvh-callout{background:#fdf3e2;border-color:#e8c27a;color:#6f4700}.cvh-outcome .cvh-callout p{margin:0}
.cvh-outcome .cvh-badges{list-style:none;padding:0;margin:0;display:flex;flex-wrap:wrap;gap:8px}
.cvh-deals .cvh-deal{border:1px solid var(--cvh-line);border-left-width:4px;border-radius:10px;padding:10px 12px;margin:0 0 10px;background:#fff}.cvh-deal[data-result=ruled_not_met],.cvh-deal[data-result=not_met]{border-left-color:var(--cvh-bad)}.cvh-deal[data-result=met]{border-left-color:var(--cvh-ok)}
.cvh-deal-meta{margin:0;font-size:13px;color:var(--cvh-slate)}.cvh-deal-what{margin:2px 0 0;font-weight:700}.cvh-deal[data-result=ruled_not_met] .cvh-deal-what,.cvh-deal[data-result=not_met] .cvh-deal-what{color:var(--cvh-bad)}.cvh-deal-detail{margin:2px 0 0;font-size:14px;color:var(--cvh-slate)}
.cvh-deal-samples summary{cursor:pointer;display:grid;gap:2px;list-style:none}.cvh-deal-samples summary::-webkit-details-marker{display:none}.cvh-sample-list{margin:8px 0 0;padding-left:18px;font-size:14px;color:var(--cvh-slate)}
.cvh-tally{list-style:none;padding:0;margin:0 0 8px;display:flex;flex-wrap:wrap;gap:8px}
.cvh-tally .cvh-pill[data-state][data-zero]{border-color:var(--cvh-line);color:var(--cvh-slate)}
.cvh-outcome .cvh-tile[data-tile=sample]{border-style:solid;grid-column:auto;grid-auto-flow:row;justify-content:normal;align-items:stretch;gap:2px}
.cvh-deal[data-result=ruled_for_holder]{border-left-color:#d97a1e}
.cvh-deal-samples summary{position:relative;padding-right:22px}.cvh-deal-samples summary::after{content:"\\203A";position:absolute;right:4px;top:50%;margin-top:-14px;font-size:24px;color:var(--cvh-slate);transition:transform .15s}.cvh-deal-samples details[open] summary::after{transform:rotate(90deg)}
.cvh-trust-rows li{display:grid;gap:1px}.cvh-trust-rows li[data-status]{color:var(--cvh-ink)}.cvh-trust-title{font-weight:600}.cvh-trust-sub{font-size:13px;color:var(--cvh-slate)}.cvh-trust-rows li[data-state=passed] .cvh-trust-sub{color:var(--cvh-ok)}.cvh-trust-rows li[data-state=failed] .cvh-trust-sub{color:var(--cvh-bad)}
.cvh-records{margin-top:8px}.cvh-records summary{cursor:pointer;position:relative;display:grid;gap:1px;list-style:none;padding-right:22px}.cvh-records summary::-webkit-details-marker{display:none}.cvh-records summary::after{content:"\\203A";position:absolute;right:4px;top:50%;margin-top:-14px;font-size:24px;color:var(--cvh-slate)}.cvh-records[open] summary::after{transform:rotate(90deg)}.cvh-tally .cvh-pill[data-state=passed]{color:var(--cvh-ok)}.cv-history{overflow-wrap:break-word}.cv-history,.cvh-main{min-width:0}
@media screen and (prefers-color-scheme:dark){.cv-history{--cvh-ink:#e8eaee;--cvh-slate:#a3a9b3;--cvh-line:#33373e;--cvh-cream:#22262d;--cvh-navy:#c3d0e8;--cvh-ok:#5fcf90;--cvh-bad:#ff8f84;background:#16181c;color-scheme:dark}.cvh-badge[data-audience=private]{background:#3a2f1a;border-color:#e6b85c}.cvh-card .cvh-hero,.cvh-panel,.cvh-card .cvh-row,.cvh-tile{background:#1d2026}.cvh-outcome,.cvh-deals .cvh-deal{background:#1d2026}.cvh-outcome .cvh-callout{background:#3a2f1a;color:#f2d8a7}.cvh-tag,.cvh-button{background:#2a2f38;color:#dfe5f2}.cvh-tag[data-audience=private]{background:#3a2f1a;color:#f2d8a7}.cvh-stamp[data-shape=filled] .cvh-stamp-disc{background:#173325}.cvh-stamp[data-shape=failed] .cvh-stamp-disc{background:#3a1d1d}}
@media (min-width:900px){.cv-history{grid-template-columns:minmax(0,3fr) minmax(0,2fr)}.cvh-header{grid-column:1/-1}.cvh-wide{grid-column:1/-1}}
@media print{.cv-history{max-width:none;grid-template-columns:1fr}.cvh-proof code{display:block}}
`;
  function historyViewDocument(input, overlay, title = "History") {
    const body = historyViewHtml(input, overlay);
    return `<!doctype html>
<html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${escapeText(title)}</title><style>${historyViewStyles}</style></head><body>${body}</body></html>
`;
  }
  return __toCommonJS(history_view_exports);
})();
