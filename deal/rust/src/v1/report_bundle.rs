//! The x-deal-v1 bundle extension (Go `ReportBundle`, `ReportBook` and
//! `VerifyReportBundle`; design §9 "The bundle extension", PROFILE §10): what
//! a bundle carrying a v1 report adds so a reader can verify the report and
//! read the records its rows rely on, the payment legs a payment check read
//! included. The host builds and seals the bundle; this module defines the
//! extension and verifies it.

use std::collections::{BTreeMap, BTreeSet};

use serde::{Deserialize, Deserializer, Serialize};
use serde_json::Value;

use super::book::{verify_book, BookRead};
use super::book_links::verify_relied_links;
use super::case_book::CASE_LOG_PREFIX;
use super::check::{
    check, check_agreement, check_text, placement_of, record_digest, stage_err, Placement,
};
use super::check::{same_agreed_deal, same_referees};
use super::exact::{exact_object, Spec};
use super::gotime;
use super::names::*;
use super::payment::member_of;
use super::record::{decode, Body};
use super::report::{
    ReportReplacement, ReportRow, REPLACEMENT_NOT_AGREED, REPLACEMENT_REPLACED, ROWS_LISTED,
    ROWS_NOT_STARTED, ROWS_WITHHELD, SIDE_ADJUDICATOR,
};
use super::report_verify::{verify_report, ReportRead, STAGE_REPORT};
use super::sent::{verify_sent, SETTLEMENT_MEMBER};
use super::start::STATE_STARTED;
use super::types::{AgreeBody, Null, Seller};
use crate::keys::commit_text;
use crate::names::{
    AUDIENCE_ADJUDICATOR, AUDIENCE_AUDIT, AUDIENCE_COUNTERPARTY, AUDIENCE_DISPUTE, AUDIENCE_KEEP,
};
use crate::Error;
use agent_action_capsule::canonical::{compute_capsule_id, json_digest};

/// A member kept as written when it is `null`, as Go's `json.RawMessage`
/// keeps it (a null is the bytes `null`, not an absent member).
fn keep_null<'de, D: Deserializer<'de>>(d: D) -> Result<Option<Value>, D::Error> {
    Value::deserialize(d).map(Some)
}

/// The extension's book (Go `ReportBook`): the holder's deal book record at
/// seq 1, the agreement [`verify_report`] reads the report against, and every
/// record the report's rows rely on, by record id, each as its book pair
/// `{record, header, payload}`. The relied-on records are those of every row
/// the holder computed, so a copy whose rows are withheld (an adjudicator's)
/// or not started carries the same records as one that lists them.
///
/// A member left out or `null` is `None` (a `null` relied_on is a nil map in
/// Go), and a verified bundle carries both.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct ReportBook {
    #[serde(default, deserialize_with = "keep_null")]
    pub agreement: Option<Value>,
    #[serde(default)]
    pub relied_on: Option<BTreeMap<String, Value>>,
    /// The offer the agreement cites, as its sent pair `{record,
    /// agent_input}` (Go `ReportBook.Offer`); a `null` is kept, and refused.
    #[serde(
        default,
        deserialize_with = "keep_null",
        skip_serializing_if = "Option::is_none"
    )]
    pub offer: Option<Value>,
    /// A keep copy's opening (Go `ReportBook.Opening`; evidencebook#1174).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub opening: Option<ReportOpening>,
    /// A keep copy's words (Go `ReportBook.Words`; actionstate#3405).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub words: Option<Value>,
    /// The yes of a dispute copy (Go `ReportBook.Disclosure`).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub disclosure: Option<Value>,
    /// The records that show the report's replacement, carried exactly when
    /// the report has one (actionstate#3809).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub replacement: Option<ReportReplacementBook>,
}

/// The signed records of a replacement (Go `ReportReplacementBook`): `offer`
/// the new offer as its sent pair; `replaced`, only when the other side
/// proposed it, the book pair of that side's agreement of this deal, the one
/// `replaces` names; and `agreements`, only when replaced, the book pairs of
/// both sides' agreements to the new offer.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct ReportReplacementBook {
    #[serde(default, deserialize_with = "keep_null")]
    pub offer: Option<Value>,
    #[serde(
        default,
        deserialize_with = "keep_null",
        skip_serializing_if = "Option::is_none"
    )]
    pub replaced: Option<Value>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub agreements: Option<Vec<Value>>,
}

/// Checks the records of a replacement against the deal's agreement as the
/// holder sealed it, and returns the member they show (Go `replacementRead`).
/// Every party, link and time is read from a signed record.
fn replacement_read(
    first: &BookRead,
    ag: &AgreeBody,
    x: &ReportReplacementBook,
) -> Result<ReportReplacement, String> {
    let no = |m: String| format!("replacement: {m}");
    let holder = first.key_id.as_str();
    let Some(other) = ag.counterparty_key.value().map(String::as_str) else {
        return Err(no(
            "the agreement names no other key, so no offer replaces it".into(),
        ));
    };
    if holder == other {
        return Err(no("the agreement's two parties are one key".into()));
    }
    let other_role = if ag.role == ROLE_BUYER {
        ROLE_SELLER
    } else {
        ROLE_BUYER
    };
    let pair = |v: &Value| serde_json::to_vec(v).map_err(|e| no(e.to_string()));
    let offer = x.offer.as_ref().map_or(Ok(Vec::new()), pair)?;
    let sent = verify_sent(&offer, None).map_err(|e| no(format!("the offer: {e}")))?;
    let of = sent
        .record
        .propose()
        .filter(|of| sent.record.block.record_type == TYPE_PROPOSE && of.replaces.is_some());
    let Some(of) = of else {
        return Err(no(
            "the offer is not a propose that replaces an agreement".into()
        ));
    };
    let replaces = of.replaces.as_ref().map_or("", |r| r.digest.as_str());
    let (by, to) = if sent.key_id == holder {
        (ag.role.as_str(), other)
    } else if sent.key_id == other {
        (other_role, holder)
    } else {
        return Err(no("the offer is signed by no party of the agreement".into()));
    };
    if sent.record.block.deal_id == first.record.block.deal_id {
        return Err(no(
            "the offer is of the deal it would replace, not a new one".into(),
        ));
    }
    if of.to.value().map(String::as_str) != Some(to) {
        return Err(no("the offer is not addressed to the other side".into()));
    }
    if of.role != by {
        return Err(no("the offer's role is not the side of its signer".into()));
    }
    let target = match &x.replaced {
        Some(_) if sent.key_id == holder => {
            return Err(no(
                "an offer of the holder's names the holder's own agreement, so replaced is not carried"
                    .into(),
            ));
        }
        None if sent.key_id == holder => first.digest.clone(),
        None => {
            return Err(no(
                "the other side's offer is read against its agreement, which is not carried".into(),
            ));
        }
        Some(replaced) => {
            let t = verify_book(&pair(replaced)?).map_err(|e| no(format!("replaced: {e}")))?;
            // One with the holder, to the same rows, on the other side.
            let theirs = t.record.agree().is_some_and(|a| {
                a.kind == KIND_AGREEMENT
                    && same_agreed_deal(a, ag)
                    && a.rows_digest == ag.rows_digest
                    && a.role == other_role
                    && a.counterparty_layer == Some(true)
                    && a.counterparty_key.value().map(String::as_str) == Some(holder)
            });
            if !theirs
                || t.seq != 1
                || t.key_id != other
                || t.record.block.deal_id != first.record.block.deal_id
            {
                return Err(no(
                    "replaced is not the other side's agreement of this deal".into(),
                ));
            }
            t.digest
        }
    };
    if replaces != target {
        return Err(no(format!(
            "the offer replaces {replaces}, not the proposer's agreement of this deal"
        )));
    }
    let mut m = ReportReplacement {
        state: REPLACEMENT_NOT_AGREED.into(),
        offer: sent.digest.clone(),
        by: by.into(),
        at: sent.record.block.at.clone(),
        agreements: Vec::new(),
    };
    let Some(pairs) = &x.agreements else {
        return Ok(m);
    };
    if pairs.len() != 2 {
        return Err(no(
            "a replacement is agreed by both sides' agreements, or carries none".into(),
        ));
    }
    let mut books = Vec::new();
    let mut accepted = String::new(); // the acceptor's agreement, which the offerer's names
    for p in pairs {
        let b = verify_book(&pair(p)?).map_err(|e| no(format!("a new agreement: {e}")))?;
        let Some(a) = b
            .record
            .agree()
            .filter(|a| a.kind == KIND_AGREEMENT && b.seq == 1)
        else {
            return Err(no(format!(
                "{} is not an agreement that opens a book",
                b.record_id
            )));
        };
        if a.side == SIDE_ACCEPTOR {
            accepted = b.record_id.clone();
        }
        books.push(b);
    }
    let mut sides = BTreeSet::new();
    for b in &books {
        let side = b.record.agree().map_or("", |a| a.side.as_str());
        check_agreement(&b.record, &sent.record, &accepted)
            .map_err(|e| no(format!("{}: {e}", b.record_id)))?;
        // The check above asks this only of an agreement that states a layer.
        if side == SIDE_OFFERER
            && b.record.block.seen.value().map(String::as_str) != Some(accepted.as_str())
        {
            return Err(no(format!(
                "{}: the offerer's agreement names the acceptor's agreement it holds in seen",
                b.record_id
            )));
        }
        let signer = if side == SIDE_ACCEPTOR {
            to
        } else {
            sent.key_id.as_str()
        };
        if b.key_id != signer {
            return Err(no(format!(
                "{} is not signed by the {side}'s party of this deal",
                b.record_id
            )));
        }
        // And it is an agreement with the other side only when it names them.
        let peer = if side == SIDE_ACCEPTOR {
            sent.key_id.as_str()
        } else {
            to
        };
        if !b.record.agree().is_some_and(|a| {
            a.counterparty_layer == Some(true)
                && a.counterparty_key.value().map(String::as_str) == Some(peer)
        }) {
            return Err(no(format!(
                "{} does not name the other side's key in counterparty_key",
                b.record_id
            )));
        }
        sides.insert(side.to_string());
        m.agreements.push(b.record_id.clone());
        let at = &b.record.block.at;
        if m.state != REPLACEMENT_REPLACED || gotime::parse(at).ok() > gotime::parse(&m.at).ok() {
            m.state = REPLACEMENT_REPLACED.into();
            m.at = at.clone();
        }
    }
    if !sides.contains(SIDE_OFFERER) || !sides.contains(SIDE_ACCEPTOR) {
        return Err(no(
            "the two agreements are not the offerer's and the acceptor's".into(),
        ));
    }
    m.agreements.sort();
    Ok(m)
}

/// The replacement a report states, and its records (Go `replacementOf`): the
/// one offer both sides agreed to; with none agreed, the one offer still
/// open, else the latest of the closed ones. Two agreed, or two open, count
/// neither. `held` is each replacement offer the holder holds, and whether it
/// was declined or cancelled.
pub(super) fn replacement_of(
    first: &BookRead,
    ag: &AgreeBody,
    held: Vec<(ReportReplacementBook, bool)>,
) -> Option<(ReportReplacement, ReportReplacementBook)> {
    // One offer held more than once is one offer: a read with both agreements
    // stands for it, and it is closed if any of them is.
    let mut offers: Vec<(ReportReplacement, ReportReplacementBook, bool)> = Vec::new();
    for (mut b, is_closed) in held {
        if b.agreements.as_ref().is_some_and(|a| a.len() != 2) {
            b.agreements = None;
        }
        let mut read = replacement_read(first, ag, &b);
        if read.is_err() && b.agreements.is_some() {
            b.agreements = None;
            read = replacement_read(first, ag, &b);
        }
        let Ok(m) = read else { continue };
        match offers.iter_mut().find(|o| o.0.offer == m.offer) {
            None => offers.push((m, b, is_closed)),
            Some(o) => {
                o.2 |= is_closed;
                if m.state == REPLACEMENT_REPLACED && o.0.state != REPLACEMENT_REPLACED {
                    (o.0, o.1) = (m, b);
                }
            }
        }
    }
    let (mut agreed, mut open, mut closed) = (Vec::new(), Vec::new(), Vec::new());
    for (m, b, is_closed) in offers {
        if m.state == REPLACEMENT_REPLACED {
            agreed.push((m, b));
        } else if is_closed {
            closed.push((m, b));
        } else {
            open.push((m, b));
        }
    }
    if !agreed.is_empty() {
        return if agreed.len() == 1 {
            agreed.pop()
        } else {
            None
        };
    }
    if !open.is_empty() {
        return if open.len() == 1 { open.pop() } else { None };
    }
    closed
        .into_iter()
        .max_by(|a, b| (&a.0.at, &a.0.offer).cmp(&(&b.0.at, &b.0.offer)))
}

/// The member only a holder's stand-alone keep copy may carry (Go
/// `ReportOpening`; evidencebook#1174, Steven's u561 item 3, ops u565): the
/// buyer's opening intent record as the journal holds it, bound to the
/// agreement by its digest, and the openings of the seller's name (and
/// domain) commitments that intent holds. It is read as Go's
/// `strictUnmarshal` reads it: a member left out or `null` is the zero value
/// (a left-out string is `""`), a member of another JSON type is refused, and
/// a member the types do not name is refused.
#[derive(Clone, Debug, Default, PartialEq, Serialize)]
pub struct ReportOpening {
    pub intent: Value,
    pub seller: OpeningTexts,
}

/// The openings of an intent's seller commitments (Go `OpeningTexts`).
#[derive(Clone, Debug, Default, PartialEq, Serialize)]
pub struct OpeningTexts {
    pub name: Opened,
    #[serde(skip_serializing_if = "Option::is_none")]
    pub domain: Option<Opened>,
}

/// An opening `{nonce, text}` of a sha256-jcs-nonce256 commitment (Go
/// `Opened`).
#[derive(Clone, Debug, Default, PartialEq, Serialize)]
pub struct Opened {
    pub nonce: String,
    pub text: String,
}

fn kind_of(v: &Value) -> &'static str {
    match v {
        Value::Null => "null",
        Value::Bool(_) => "bool",
        Value::Number(_) => "number",
        Value::String(_) => "string",
        Value::Array(_) => "array",
        Value::Object(_) => "object",
    }
}

/// The members of a JSON object read into a Go struct that has `fields`: a
/// `null` (or a member left out) is the zero value (`None`), a member the
/// struct does not name is Go's `unknown field`, and any other JSON type is
/// refused (as `json: cannot unmarshal`).
fn go_members<'a>(
    v: &'a Value,
    fields: &[&str],
    at: &str,
) -> Result<Option<Vec<(&'static str, &'a Value)>>, String> {
    let m = match v {
        Value::Null => return Ok(None),
        Value::Object(m) => m,
        other => {
            return Err(format!(
                "json: cannot unmarshal {} into Go struct field {at}",
                kind_of(other)
            ))
        }
    };
    let mut out = Vec::new();
    for (k, e) in m {
        let Some(f) = fields.iter().find(|f| f.eq_ignore_ascii_case(k)) else {
            return Err(format!("json: unknown field {k:?}"));
        };
        // `fields` are 'static in every caller.
        let f: &'static str = match *f {
            "intent" => "intent",
            "seller" => "seller",
            "name" => "name",
            "domain" => "domain",
            "nonce" => "nonce",
            _ => "text",
        };
        out.push((f, e));
    }
    Ok(Some(out))
}

fn go_string(v: &Value, at: &str) -> Result<String, String> {
    match v {
        Value::Null => Ok(String::new()),
        Value::String(s) => Ok(s.clone()),
        other => Err(format!(
            "json: cannot unmarshal {} into Go struct field {at} of type string",
            kind_of(other)
        )),
    }
}

fn go_opened(v: &Value, at: &str) -> Result<Opened, String> {
    let mut o = Opened::default();
    for (f, e) in go_members(v, &["nonce", "text"], at)?.unwrap_or_default() {
        match f {
            "nonce" => o.nonce = go_string(e, &format!("{at}.nonce"))?,
            _ => o.text = go_string(e, &format!("{at}.text"))?,
        }
    }
    Ok(o)
}

impl<'de> Deserialize<'de> for ReportOpening {
    fn deserialize<D: Deserializer<'de>>(d: D) -> Result<Self, D::Error> {
        let v = Value::deserialize(d)?;
        let mut out = ReportOpening::default();
        for (f, e) in go_members(&v, &["intent", "seller"], "ReportOpening")
            .map_err(serde::de::Error::custom)?
            .unwrap_or_default()
        {
            if f == "intent" {
                out.intent = e.clone();
                continue;
            }
            for (g, x) in go_members(e, &["name", "domain"], "ReportOpening.seller")
                .map_err(serde::de::Error::custom)?
                .unwrap_or_default()
            {
                if g == "name" {
                    out.seller.name = go_opened(x, "ReportOpening.seller.name")
                        .map_err(serde::de::Error::custom)?;
                } else if !x.is_null() {
                    out.seller.domain = Some(
                        go_opened(x, "ReportOpening.seller.domain")
                            .map_err(serde::de::Error::custom)?,
                    );
                }
            }
        }
        Ok(out)
    }
}

/// The x-deal-v1 bundle extension (Go `ReportBundle`): the sealed report's
/// Capsule id, as x-deal-v0's `sealed_report`, and the book.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct ReportBundle {
    #[serde(default)]
    pub sealed_report: Option<String>,
    #[serde(default)]
    pub book: Option<ReportBook>,
}

const EXTENSION: Spec = Spec::Obj(&[
    ("sealed_report", Spec::Leaf),
    (
        "book",
        Spec::Obj(&[
            ("agreement", Spec::Leaf),
            ("relied_on", Spec::Leaf),
            ("offer", Spec::Leaf),
            ("words", Spec::Leaf),
            ("disclosure", Spec::Leaf),
            (
                "replacement",
                Spec::Obj(&[
                    ("offer", Spec::Leaf),
                    ("replaced", Spec::Leaf),
                    ("agreements", Spec::Leaf),
                ]),
            ),
            (
                "opening",
                Spec::Obj(&[
                    ("intent", Spec::Leaf),
                    (
                        "seller",
                        Spec::Obj(&[
                            (
                                "name",
                                Spec::Obj(&[("nonce", Spec::Leaf), ("text", Spec::Leaf)]),
                            ),
                            (
                                "domain",
                                Spec::Obj(&[("nonce", Spec::Leaf), ("text", Spec::Leaf)]),
                            ),
                        ]),
                    ),
                ]),
            ),
        ]),
    ),
]);

fn bad(m: String) -> Error {
    stage_err(STAGE_REPORT, format!("the x-deal-v1 extension: {m}"))
}

/// Checks a sealed v1 report (its pair, as [`verify_report`] reads it) with
/// the x-deal-v1 bundle extension that carries it, `ext` (Go
/// `VerifyReportBundle`), so every host and page applies one rule. `ext` is
/// exactly `{sealed_report, book: {agreement, relied_on}}`, `relied_on` an
/// object (empty when no row relies on a record), its book optionally also
/// carrying `offer`. It is refused unless:
///
/// - the report passes [`verify_report`] against `book.agreement`, and
///   `sealed_report` is the report Capsule's id;
/// - the copy's audience and rows agree: an adjudicator's copy is withheld
///   with no rows, no other copy is withheld, rows appear only when listed,
///   and a keep or counterparty copy is listed exactly when its deal has
///   started;
/// - each relied_on pair passes [`verify_book`], is of the report's deal, has
///   its record id as its key, and is signed by a party of the agreement: the
///   agreement's own key (the holder), its counterparty_key, or its
///   adjudicator's key; the holder's sit in rests_on.own's log at a seq no
///   greater than its size, and, where the copy names rests_on.counterparty,
///   the counterparty's sit in that log at a seq no greater than its
///   counted; a keep or counterparty copy that names none carries no
///   counterparty record, and in an adjudicator's copy the counterparty's
///   records sit in one log;
/// - an adjudicator's copy, and only it, names a referee;
/// - when the rows are listed, the keys are exactly the records the rows name
///   in relied_on, each named with the side of its pair's signer;
/// - an offer, on any copy (the producer leaves it off an adjudicator's,
///   unruled), passes
///   [`verify_sent`], is a propose whose record digest is the offer the
///   agreement cites, and is signed by the offerer: the agreement's own key
///   when the holder made the offer, else its counterparty_key.
///
/// A bundle that passes shows the records the holder says its rows rest on,
/// signed by the deal's parties; like the report, it is not a recomputation.
/// In a copy whose rows are not listed nothing ties the keys to rows; an
/// adjudicator's records have no log bound, and in an adjudicator's copy,
/// which names no counterparty prefix, the counterparty's records are bound
/// only to one log.
pub fn verify_report_bundle(report: &[u8], ext: &[u8]) -> Result<ReportRead, Error> {
    verify_bundle(report, ext, false)
}

/// `dispute` says the caller is `verify_dispute_copy`, which alone reads a
/// dispute copy.
pub(super) fn verify_bundle(report: &[u8], ext: &[u8], dispute: bool) -> Result<ReportRead, Error> {
    check_text(ext)?;
    let doc: Value = serde_json::from_slice(ext).map_err(|e| bad(e.to_string()))?;
    // serde reads a list into a struct by field order; Go reads only an
    // object (or null) into a struct, the extension and its book both.
    let struct_like = |v: &Value| matches!(v, Value::Object(_) | Value::Null);
    if !struct_like(&doc)
        || !doc.get("book").is_none_or(struct_like)
        || !doc.pointer("/book/replacement").is_none_or(struct_like)
    {
        return Err(bad(
            "json: cannot unmarshal a value that is not an object into a Go struct".into(),
        ));
    }
    let x = ReportBundle::deserialize(&doc).map_err(|e| bad(e.to_string()))?;
    exact_object(&doc, &EXTENSION, false, "the extension").map_err(bad)?;
    let book = x.book.unwrap_or_default();
    let (Some(agreement), Some(relied_on)) = (book.agreement, book.relied_on) else {
        return Err(bad(
            "the book carries an agreement and a relied_on object".into()
        ));
    };
    let agreement = to_bytes(&agreement)?;
    let read = verify_report(report, &agreement)?;
    let r = &read.report;
    let sealed = x.sealed_report.unwrap_or_default();
    if sealed != read.capsule_id {
        return Err(bad(format!(
            "sealed_report {sealed:?} is not the report Capsule's id {}",
            read.capsule_id
        )));
    }
    let adj = r.audience == AUDIENCE_ADJUDICATOR;
    if dispute != (r.audience == AUDIENCE_DISPUTE) {
        return Err(bad(format!(
            "audience {:?}: a dispute copy is read whole, by VerifyDisputeCopy, and it alone reads nothing else",
            r.audience
        )));
    }
    if dispute != book.disclosure.is_some() {
        return Err(bad(
            "a dispute copy, and only it, carries book.disclosure".into()
        ));
    }
    if dispute && (book.opening.is_some() || book.words.is_some()) {
        return Err(bad(
            "a dispute copy carries no whole book, no opening and no words".into(),
        ));
    }
    if !dispute
        && r.audience != AUDIENCE_KEEP
        && r.audience != AUDIENCE_COUNTERPARTY
        && r.audience != AUDIENCE_AUDIT
        && !adj
    {
        return Err(bad(format!(
            "audience {:?} is not a copy audience",
            r.audience
        )));
    }
    if adj != !r.referee.is_empty() {
        return Err(bad(
            "an adjudicator's copy, and only it, names a referee".into()
        ));
    }
    if adj != (r.rows_state == ROWS_WITHHELD) {
        return Err(bad(format!(
            "an adjudicator's copy, and only it, is withheld; this {} copy is {:?}",
            r.audience, r.rows_state
        )));
    }
    if r.rows_state != ROWS_LISTED && !r.rows.is_empty() {
        return Err(bad(format!("a {} copy lists no rows", r.rows_state)));
    }
    let listed = r.rows_state == ROWS_LISTED;
    if !adj && listed != (r.start.state == STATE_STARTED) {
        return Err(bad(format!(
            "a keep, counterparty or audit copy is listed exactly when its deal has started; this one is {:?} at start {:?}",
            r.rows_state, r.start.state
        )));
    }
    if !adj && !listed && r.rows_state != ROWS_NOT_STARTED {
        return Err(bad(format!(
            "rows_state {:?} is not one of listed, not_started, withheld",
            r.rows_state
        )));
    }

    let first = verify_book(&agreement)?;
    // verify_report checked it is the agreement.
    let ag = first.record.agree().cloned().unwrap_or_default();
    let other = if ag.role == ROLE_BUYER {
        ROLE_SELLER
    } else {
        ROLE_BUYER
    };
    if let Some(op) = &book.opening {
        verify_opening(op, &r.audience, &ag).map_err(bad)?;
    }
    if let Some(words) = &book.words {
        let intent = ag.intent.as_ref().map_or("", |i| i.digest.as_str());
        verify_words_agreed(
            words,
            &r.audience,
            &first.record.block.deal_id,
            &ag.checkpoint_key,
            intent,
            &first.record.block.at,
        )
        .map_err(bad)?;
    }
    match (&book.replacement, &r.replacement) {
        (None, None) => {}
        (Some(rep), Some(want)) => {
            if r.audience != AUDIENCE_KEEP && r.audience != AUDIENCE_COUNTERPARTY {
                return Err(bad(format!(
                    "only a keep or counterparty copy states a replacement, not a {} copy",
                    r.audience
                )));
            }
            if &replacement_read(&first, &ag, rep).map_err(bad)? != want {
                return Err(bad(
                    "the report's replacement is not what its records show".into()
                ));
            }
        }
        _ => {
            return Err(bad(
                "book.replacement is carried exactly when the report has a replacement".into(),
            ));
        }
    }
    // The terms' named records, None when the copy carries no offer.
    let mut term_names = None;
    let mut side_of: BTreeMap<String, &str> = BTreeMap::new();
    side_of.insert(first.key_id.clone(), ag.role.as_str());
    if let Some(k) = ag.counterparty_key.value() {
        side_of.insert(k.clone(), other);
    }
    if let Some(a) = ag.adjudicator.value() {
        side_of.insert(a.key_id.clone(), SIDE_ADJUDICATOR);
    }
    if let Some(offer) = &book.offer {
        let sent =
            verify_sent(&to_bytes(offer)?, None).map_err(|e| bad(format!("the offer: {e}")))?;
        let offerer = if ag.side == SIDE_OFFERER {
            first.key_id.clone()
        } else {
            ag.counterparty_key.value().cloned().unwrap_or_default()
        };
        if sent.record.block.record_type != TYPE_PROPOSE {
            return Err(bad(format!(
                "the offer is a {} record, not a propose",
                sent.record.block.record_type
            )));
        }
        if sent.record.block.deal_id != r.deal_id {
            return Err(bad(format!(
                "the offer is of deal {:?}, not the report's",
                sent.record.block.deal_id
            )));
        }
        if sent.digest != ag.offer.digest {
            return Err(bad(format!(
                "the offer {} is not the offer {} the agreement cites",
                sent.digest, ag.offer.digest
            )));
        }
        if let Body::Propose(offer) = &sent.record.body {
            if !same_referees(&ag, offer) {
                return Err(bad(
                    "the agreement's backup adjudicator and referee statements are not the offer's"
                        .into(),
                ));
            }
            term_names = Some(offer.terms_rows.named.clone());
        }
        if sent.key_id != offerer {
            return Err(bad("the offer is not signed by the deal's offerer".into()));
        }
        // The offer travels whole, and an ask is a way to reach the offerer:
        // an audit copy never carries such an offer (evidencebook#1058).
        if r.audience == AUDIENCE_AUDIT && sent.record.propose().is_some_and(|p| p.ask.is_some()) {
            return Err(bad(
                "an audit copy carries no offer that names an ask".into()
            ));
        }
    }
    let mut sides: BTreeMap<&str, &str> = BTreeMap::new();
    let mut counterpart_log = String::new();
    // Each relied-on record by its digest, with its pair's id and terms leg.
    let mut carried: BTreeMap<String, (BookRead, String)> = BTreeMap::new();
    for (id, pair) in &relied_on {
        let b = verify_book(&to_bytes(pair)?)?;
        if &b.record_id != id {
            return Err(bad(format!(
                "relied_on {id} holds the record {}",
                b.record_id
            )));
        }
        if b.record.block.deal_id != r.deal_id {
            return Err(bad(format!(
                "relied_on {id} is of deal {:?}, not the report's",
                b.record.block.deal_id
            )));
        }
        // A dispute copy carries deal-book records only (PROFILE §10, rule 2):
        // an adjudicator's case book is not disclosed by a party's yes.
        if dispute
            && (placement_of(&b.record) != Placement::DealBook
                || b.log_id.starts_with(CASE_LOG_PREFIX))
        {
            return Err(bad(format!(
                "relied_on {id} is a case book record, which a dispute copy does not carry"
            )));
        }
        let Some(&side) = side_of.get(&b.key_id) else {
            return Err(bad(format!(
                "relied_on {id} is signed by no party of the agreement"
            )));
        };
        let theirs = side == other;
        // By key, not side: a counterparty that is also the adjudicator
        // signs with one key.
        if let Some(a) = b.record.agree() {
            if b.key_id != first.key_id && a.kind == KIND_AGREEMENT {
                if !same_agreed_deal(a, &ag) {
                    return Err(bad(format!(
                        "relied_on {id} is an agreement to other terms than the holder's"
                    )));
                }
                // And it is the other side of this deal only when it names the holder.
                if a.counterparty_layer != Some(true)
                    || a.counterparty_key.value() != Some(&first.key_id)
                {
                    return Err(bad(format!(
                        "relied_on {id} is an agreement that does not name the holder"
                    )));
                }
            }
        }
        if side == ag.role && (b.log_id != r.rests_on.own.log_id || b.seq > r.rests_on.own.size) {
            return Err(bad(format!(
                "relied_on {id} is not in the holder's book the report rests on"
            )));
        }
        let cp = &r.rests_on.counterparty;
        if theirs
            && cp
                .as_ref()
                .is_some_and(|c| b.log_id != c.log_id || b.seq > c.counted)
        {
            return Err(bad(format!(
                "relied_on {id} is not in the counterparty's prefix the report rests on"
            )));
        }
        if theirs && cp.is_none() && !adj {
            return Err(bad(format!(
                "relied_on {id} is the counterparty's, and the report counted none of its book"
            )));
        }
        // An adjudicator's copy names no counterparty prefix: its records
        // sit in one book at least.
        if theirs && !counterpart_log.is_empty() && b.log_id != counterpart_log {
            return Err(bad(format!(
                "relied_on {id} is in another counterparty book than {counterpart_log}"
            )));
        }
        if theirs {
            counterpart_log = b.log_id.clone();
        }
        sides.insert(id, side);
        let terms_ref = pair
            .get("record")
            .and_then(|record| record.get(SETTLEMENT_MEMBER))
            .and_then(member_of)
            .map(|m| m.terms_ref)
            .unwrap_or_default();
        carried.insert(b.digest.clone(), (b, terms_ref));
    }
    // A record the report lists as not counted is not one the copy relies on,
    // whether or not its rows are listed.
    if let Some(n) = r
        .not_counted
        .iter()
        .find(|n| relied_on.contains_key(&n.record_id))
    {
        return Err(bad(format!("relied_on {} is in not_counted", n.record_id)));
    }
    let agreement_unchecked = verify_relied_links(
        carried.values().map(|(b, _)| b).chain([&first]),
        |key| side_of.get(key).is_some_and(|&s| s == ag.role),
        &first.digest,
    )
    .map_err(bad)?;
    let read = ReportRead {
        agreement_unchecked,
        ..read.clone()
    };
    if listed {
        verify_unchecked_legs(&carried, &r.rows, &side_of, term_names.as_ref())?;
    }
    if !listed {
        return Ok(read);
    }
    let mut named: BTreeSet<&str> = BTreeSet::new();
    for row in &r.rows {
        for src in &row.relied_on {
            let Some(&side) = sides.get(src.record.as_str()) else {
                return Err(bad(format!(
                    "row {:?} relies on {}, which relied_on does not carry",
                    row.id, src.record
                )));
            };
            if side != src.side {
                return Err(bad(format!(
                    "row {:?} names {} as the {}'s, and it is signed by the {}",
                    row.id, src.record, src.side, side
                )));
            }
            named.insert(src.record.as_str());
        }
    }
    for id in sides.keys() {
        if !named.contains(id) {
            return Err(bad(format!(
                "relied_on carries {id}, on which no row relies"
            )));
        }
    }
    Ok(read)
}

/// Whether `leg` is a named record of the terms (PROFILE 4.4), which every row
/// lists: the first carried record of the named side's book with the name's
/// mark (Go `isNamedRecord`). A copy that carries no offer (`named` None)
/// names none, so any mark is read as a name there.
fn is_named_record(
    leg: &BookRead,
    carried: &BTreeMap<String, (BookRead, String)>,
    rows: &[ReportRow],
    side: Option<&str>,
    named: Option<&BTreeMap<String, super::types::Named>>,
) -> bool {
    if !rows
        .iter()
        .all(|row| row.relied_on.iter().any(|s| s.record == leg.record_id))
    {
        return false;
    }
    leg.record.block.marks.iter().flatten().any(|mark| {
        if let Some(named) = named {
            if named
                .get(mark)
                .is_none_or(|n| Some(n.side.as_str()) != side)
            {
                return false;
            }
        }
        !carried.values().any(|(o, _)| {
            o.key_id == leg.key_id
                && o.log_id == leg.log_id
                && o.seq < leg.seq
                && o.record.block.marks.iter().flatten().any(|m| m == mark)
        })
    })
}

/// Whether `leg` is `row`'s first remedy, which the row lists: of the owing
/// side, and no carried record of its book before it is a remedy for the row
/// (Go `isFirstRemedyOf`).
fn is_first_remedy(
    leg: &BookRead,
    carried: &BTreeMap<String, (BookRead, String)>,
    side_of: &BTreeMap<String, &str>,
    row: &ReportRow,
) -> bool {
    let remedies = |read: &BookRead| match &read.record.body {
        Body::Settle(s) => s.remedy_for.as_ref().is_some_and(|r| r.row == row.id),
        Body::Perform(p) => p.remedy_for.as_ref().is_some_and(|r| r.row == row.id),
        _ => false,
    };
    side_of.get(&leg.key_id).copied() == Some(row.owed_by.as_str())
        && remedies(leg)
        && !carried.values().any(|(o, _)| {
            o.key_id == leg.key_id && o.log_id == leg.log_id && o.seq < leg.seq && remedies(o)
        })
}

/// The checks of the relied-on refunds and remedy payments, which the payment
/// check read none of (actionstate#3473; Go `verifyUncheckedLegs`): a refund
/// reverses a payment leg the copy carries, of its signer's own book and the
/// same terms leg, and a remedy names a row of the report. A row that a refund
/// states or is a remedy for relied on it before this rule and is not held to
/// it.
fn verify_unchecked_legs(
    carried: &BTreeMap<String, (BookRead, String)>,
    rows: &[ReportRow],
    side_of: &BTreeMap<String, &str>,
    named: Option<&BTreeMap<String, super::types::Named>>,
) -> Result<(), Error> {
    let by_id: BTreeMap<&str, &(BookRead, String)> = carried
        .values()
        .map(|c| (c.0.record_id.as_str(), c))
        .collect();
    for row in rows {
        for src in &row.relied_on {
            let Some((leg, terms_ref)) = by_id.get(src.record.as_str()).copied() else {
                continue;
            };
            let Body::Settle(body) = &leg.record.body else {
                continue;
            };
            // Relied on before this rule, and read as it was then.
            if is_named_record(leg, carried, rows, side_of.get(&leg.key_id).copied(), named)
                || body.statements.iter().any(|s| s.row == row.id)
            {
                continue;
            }
            if let Some(remedy) = &body.remedy_for {
                if !rows.iter().any(|r| r.id == remedy.row) {
                    return Err(bad(format!(
                        "relied_on {} is a remedy for {:?}, which is no row of the report",
                        leg.record_id, remedy.row
                    )));
                }
            }
            let Some(reverses) = &body.reverses else {
                continue;
            };
            if is_first_remedy(leg, carried, side_of, row) {
                continue;
            }
            let refused = || {
                bad(format!(
                    "the refund {} reverses {}, which this copy does not carry as a payment leg of the same side",
                    leg.record_id, reverses.digest
                ))
            };
            let Some((target, paid_ref)) = carried.get(&reverses.digest) else {
                return Err(refused());
            };
            if target.key_id != leg.key_id || target.log_id != leg.log_id {
                return Err(refused());
            }
            match &target.record.body {
                Body::Settle(t) if t.reverses.is_none() && t.remedy_for.is_none() => {}
                _ => return Err(refused()),
            }
            if terms_ref.is_empty() || terms_ref != paid_ref {
                return Err(refused());
            }
        }
    }
    Ok(())
}

fn to_bytes(v: &Value) -> Result<Vec<u8>, Error> {
    serde_json::to_vec(v).map_err(|e| bad(e.to_string()))
}

/// Whether the seller an intent names is the counterparty the agreement
/// citing it names: the same key or, with no layer, both null (Go
/// `SellerMatches`).
fn seller_matches(s: &Seller, counterparty_key: &Null<String>) -> bool {
    if s.key.is_null() != counterparty_key.is_null() {
        return false;
    }
    counterparty_key.is_null() || s.key.value() == counterparty_key.value()
}

fn nonce_hex(n: &str) -> bool {
    n.len() == 64
        && n.bytes()
            .all(|b| b.is_ascii_digit() || (b'a'..=b'f').contains(&b))
}

/// The checks of a keep copy's opening member (Go `verifyOpening`): the copy
/// is a keep copy, the agreement is the buyer's and cites the intent by its
/// digest, the intent is a buyer's that names a seller the agreement binds,
/// and each opening hashes to its commitment, the domain's present exactly
/// when the intent commits to one.
fn verify_opening(op: &ReportOpening, audience: &str, ag: &AgreeBody) -> Result<(), String> {
    if audience != AUDIENCE_KEEP {
        return Err(format!(
            "the opening is carried on a keep copy only, not a {audience} copy"
        ));
    }
    if ag.role != ROLE_BUYER {
        return Err("the opening is the buyer's: this agreement is the seller's".into());
    }
    let raw = serde_json::to_vec(&op.intent).map_err(|e| e.to_string())?;
    check(&raw).map_err(|e| format!("the opening's intent: {e}"))?;
    let rec = decode(&raw).map_err(|e| format!("the opening's intent: {e}"))?;
    let Body::Intent(body) = &rec.body else {
        return Err("the opening's intent names no seller".into());
    };
    let Some(seller) = &body.seller else {
        return Err("the opening's intent names no seller".into());
    };
    let digest = record_digest(&rec).map_err(|e| e.to_string())?;
    if ag.intent.as_ref().is_none_or(|i| i.digest != digest) {
        return Err(format!(
            "the opening's intent {digest} is not the intent the agreement cites"
        ));
    }
    if !seller_matches(seller, &ag.counterparty_key) {
        return Err(
            "the opening's intent names a seller by another key than the agreement's counterparty"
                .into(),
        );
    }
    let open = |what: &str, o: &Opened, commitment: &str| -> Result<(), String> {
        if !nonce_hex(&o.nonce) {
            return Err(format!(
                "the {what} opening's nonce is not 64 lowercase hex"
            ));
        }
        if commit_text(&o.nonce, &o.text) != commitment {
            return Err(format!(
                "the {what} opening does not open the intent's {what} commitment"
            ));
        }
        Ok(())
    };
    open("name", &op.seller.name, &seller.name_commitment)?;
    match (seller.domain_commitment.as_str(), &op.seller.domain) {
        ("", Some(_)) => {
            Err("a domain opening is carried, and the intent commits to no domain".into())
        }
        (_, None) if !seller.domain_commitment.is_empty() => {
            Err("the intent commits to a domain and its opening is not carried".into())
        }
        (c, Some(d)) => open("domain", d, c),
        _ => Ok(()),
    }
}

pub(super) type Object = serde_json::Map<String, Value>;

/// `v` as an object with every member of `members` and no other than those
/// and `optional`.
pub(super) fn object<'a>(
    v: &'a Value,
    members: &[&str],
    optional: &[&str],
    what: &str,
) -> Result<&'a Object, String> {
    v.as_object()
        .filter(|o| {
            members.iter().all(|m| o.contains_key(*m))
                && o.keys()
                    .all(|k| members.contains(&k.as_str()) || optional.contains(&k.as_str()))
        })
        .ok_or_else(|| format!("the words' {what} does not carry exactly its members"))
}

const NOT_INCLUDED: &str = "a line's inclusion proof does not show it under the checkpoint";

/// The checks of a keep copy's words member (Go `verifyWords`): every
/// checkpoint is signed by the agreement's `checkpoint_key`; every line's
/// record is this deal's intent or approval, the payload its journal header
/// commits to; the header is the one the Capsule commits to; the Capsule is
/// included under its checkpoint; and each text opens its commitment.
pub fn verify_words(
    words: &Value,
    audience: &str,
    deal_id: &str,
    checkpoint_key: &str,
    intent: &str,
) -> Result<(), String> {
    verify_words_agreed(words, audience, deal_id, checkpoint_key, intent, "")
}

/// [`verify_words`] with the agreement's time, `""` for none (Go
/// `verifyWords`'s `agreedAt`).
pub fn verify_words_agreed(
    words: &Value,
    audience: &str,
    deal_id: &str,
    checkpoint_key: &str,
    intent: &str,
    agreed_at: &str,
) -> Result<(), String> {
    if audience != AUDIENCE_KEEP {
        return Err(format!(
            "the words are carried on a keep copy only, not a {audience} copy"
        ));
    }
    let words = object(
        words,
        &["checkpoints", "lines"],
        &["limit_changed_outside"],
        "member",
    )?;
    if words
        .get("limit_changed_outside")
        .is_some_and(|v| *v != Value::Bool(true))
    {
        return Err("the words' limit_changed_outside is true or left out".into());
    }
    let (Some(listed), Some(lines)) = (words["checkpoints"].as_array(), words["lines"].as_array())
    else {
        return Err("the words carry no checkpoint or no line".into());
    };
    if listed.is_empty() || lines.is_empty() {
        return Err("the words carry no checkpoint or no line".into());
    }
    let checkpoints = listed
        .iter()
        .map(|c| words_checkpoint(c, checkpoint_key))
        .collect::<Result<Vec<_>, _>>()?;
    // The intents the copy carries, so that a confirmation of any of them is
    // read as this deal's; words_chain says which it may carry.
    let mut intents = BTreeSet::new();
    if !intent.is_empty() {
        intents.insert(intent.to_string());
    }
    for line in lines {
        if line["record"]["x-deal-v1"]["record_type"] == "intent" {
            intents.insert(line["record_id"].as_str().unwrap_or_default().to_string());
        }
    }
    let mut seen = BTreeSet::new();
    let mut records = Vec::new();
    for line in lines {
        let line = object(
            line,
            &[
                "checkpoint",
                "record_id",
                "record",
                "header",
                "capsule",
                "inclusion",
                "openings",
            ],
            &[],
            "line",
        )?;
        let checkpoint = line["checkpoint"]
            .as_u64()
            .and_then(|i| usize::try_from(i).ok())
            .and_then(|i| checkpoints.get(i))
            .ok_or("a line of the words names no checkpoint")?;
        if !seen.insert(line["record_id"].as_str().unwrap_or_default().to_string()) {
            return Err("the words repeat a record".into());
        }
        words_line(line, checkpoint, deal_id, &intents)?;
        let record = &line["record"];
        let at = gotime::parse(record["x-deal-v1"]["at"].as_str().unwrap_or_default())
            .map_err(|_| "a line's record states no time")?;
        records.push(WordsRecord {
            digest: line["record_id"].as_str().unwrap_or_default(),
            block: &record["x-deal-v1"],
            body: &record["body"],
            at,
            log: checkpoint.log_id.clone(),
            leaf: line["inclusion"]["leaf_index"].as_u64().unwrap_or_default(),
        });
    }
    let agreed = match agreed_at {
        "" => None,
        at => Some(gotime::parse(at).map_err(|_| "the agreement states no time")?),
    };
    words_chain(&records, deal_id, intent, agreed)
}

/// One verified line of the words with its place in the journal.
struct WordsRecord<'a, T> {
    digest: &'a str,
    block: &'a Value,
    body: &'a Value,
    at: T,
    log: String,
    leaf: u64,
}

impl<T: PartialOrd> WordsRecord<'_, T> {
    /// Earlier in the journal: by time, which never goes back in a journal,
    /// then by place in one window's log.
    fn before(&self, other: &Self) -> bool {
        if self.at != other.at {
            return self.at < other.at;
        }
        self.log == other.log && self.leaf < other.leaf
    }

    fn is(&self, record_type: &str) -> bool {
        self.block["record_type"] == record_type
    }

    fn deal(&self) -> &str {
        self.block["deal_id"].as_str().unwrap_or_default()
    }

    fn refs(&self, rel: &str) -> Vec<&str> {
        self.block["refs"]
            .as_array()
            .into_iter()
            .flatten()
            .filter(|r| r["rel"] == rel)
            .map(|r| r["digest"].as_str().unwrap_or_default())
            .collect()
    }

    /// The digest a later intent replaces, "" for none.
    fn replaced(&self) -> &str {
        self.refs("replaces").first().copied().unwrap_or_default()
    }
}

/// Whether an intent asks for more than the one it replaces, by what a copy
/// shows (Go `raises`).
fn raises(body: &Value, over: &Value) -> bool {
    let total = |v: &Value| v["max_total_minor"].as_i64();
    if total(body).zip(total(over)).is_some_and(|(a, b)| a > b) {
        return true;
    }
    body["allowed"]
        .as_array()
        .zip(over["allowed"].as_array())
        .is_some_and(|(a, b)| a.iter().any(|action| !b.contains(action)))
}

/// The checks of the deal's chain of intents on its own copy (Go
/// `verifyWordsChain`; actionstate#3472).
fn words_chain<T: PartialOrd>(
    records: &[WordsRecord<'_, T>],
    deal_id: &str,
    cited: &str,
    agreed_at: Option<T>,
) -> Result<(), String> {
    let intents: BTreeMap<&str, &WordsRecord<'_, T>> = records
        .iter()
        .filter(|r| r.is("intent"))
        .map(|r| (r.digest, r))
        .collect();
    // The cited one may serve more than one deal, never another deal.
    if intents
        .get(cited)
        .is_some_and(|r| !r.deal().is_empty() && r.deal() != deal_id)
    {
        return Err("the intent the agreement cites is another deal's".into());
    }
    let later: Vec<_> = intents
        .values()
        .filter(|r| r.digest != cited && !r.replaced().is_empty())
        .collect();
    if later.iter().any(|r| r.deal() != deal_id) {
        return Err("a later intent the agreement does not cite is not this deal's".into());
    }
    let named: BTreeSet<&str> = intents
        .values()
        .filter(|r| r.deal() == deal_id && !r.replaced().is_empty())
        .map(|r| r.replaced())
        .collect();
    let openings: Vec<_> = intents
        .values()
        .filter(|r| r.replaced().is_empty())
        .collect();
    if openings
        .iter()
        .any(|r| r.digest != cited && !named.contains(r.digest))
    {
        return Err("a line's intent is not the intent the agreement cites, and no later intent of the deal replaces it".into());
    }
    if openings.len() > 1 {
        return Err("the words carry two opening intents".into());
    }
    if !later.is_empty() && !intents.contains_key(cited) {
        return Err("the words carry a later intent without the intent the agreement cites".into());
    }

    // The confirmations of each intent that said yes, and the intents that
    // were only answered too late.
    let mut yes: BTreeMap<&str, Vec<&WordsRecord<'_, T>>> = BTreeMap::new();
    let mut answered = BTreeSet::new();
    for r in records {
        if !r.is("approval") || r.body["choice"] != "confirm_limits" {
            continue;
        }
        for &digest in intents.keys() {
            if r.refs("approves") == [digest] {
                answered.insert(digest);
                if r.body["proceed"] == true {
                    yes.entry(digest).or_default().push(r);
                }
            }
        }
    }

    // The agreement cites an intent that waits for no yes when it is sealed.
    if let Some(c) = intents.get(cited) {
        let raised = intents
            .get(c.replaced())
            .is_some_and(|over| raises(c.body, over.body));
        let in_time = yes.get(cited).is_some_and(|all| {
            all.iter()
                .any(|a| agreed_at.as_ref().is_none_or(|sealed| a.at <= *sealed))
        });
        // The opening intent never waits, whatever was asked about it later.
        if !in_time && (answered.contains(cited) && !c.replaced().is_empty() || raised) {
            return Err("the agreement cites a change that never had its yes".into());
        }
    }

    for new in intents.values() {
        if new.deal() != deal_id {
            continue;
        }
        let Some(old) = intents.get(new.replaced()) else {
            continue;
        };
        if !old.before(new) {
            return Err("a later intent replaces one the journal does not hold before it".into());
        }
        if answered.contains(old.digest)
            && !old.replaced().is_empty()
            && !yes.contains_key(old.digest)
        {
            return Err("a later intent replaces one that never took effect".into());
        }
        // One that raised what it replaced waited for its yes.
        let had_yes = yes
            .get(old.digest)
            .is_some_and(|all| all.iter().any(|a| a.before(new)));
        if intents
            .get(old.replaced())
            .is_some_and(|over| raises(old.body, over.body))
            && !had_yes
        {
            return Err("a later intent replaces a raise that had no yes before it".into());
        }
        let passed_over = intents.values().any(|between| {
            old.before(between)
                && between.before(new)
                && yes
                    .get(between.digest)
                    .is_some_and(|all| all.iter().any(|a| a.before(new)))
        });
        if passed_over {
            return Err("a later intent replaces one that was no longer in force: another of the chain had its yes".into());
        }
    }
    Ok(())
}

pub(super) fn words_checkpoint(
    listed: &Value,
    pinned: &str,
) -> Result<cll::checkpoint::DecodedCheckpointCose, String> {
    use base64::Engine as _;
    let o = object(
        listed,
        &[
            "kind",
            "log_id",
            "id",
            "entries",
            "root",
            "tree_size",
            "key_id",
            "issued_at",
            "statement",
        ],
        &[],
        "checkpoint",
    )?;
    let statement = o["statement"]
        .as_str()
        .and_then(|s| base64::engine::general_purpose::STANDARD.decode(s).ok())
        .ok_or("the words' checkpoint carries no signed statement")?;
    let verified = cll::checkpoint::verify_checkpoint_cose_offline(&statement);
    let signed = verified
        .decoded
        .filter(|_| verified.ok)
        .ok_or("the words' checkpoint signature does not verify")?;
    if pinned.is_empty() || signed.key_id != pinned {
        return Err(format!(
            "the words' checkpoint is signed by {}, not the agreement's checkpoint_key",
            signed.key_id
        ));
    }
    let entries = cll::mmr::leaf_count(signed.mmr_size)
        .map_err(|_| "the words' checkpoint size is not a complete MMR")?;
    let text = |name: &str| o[name].as_str().unwrap_or_default();
    let issued = gotime::parse(text("issued_at"));
    if text("kind") != "cll"
        || text("log_id") != signed.log_id
        || text("id") != format!("{}:{}", signed.root, signed.mmr_size)
        || o["entries"].as_u64() != Some(entries)
        || text("root") != signed.root
        || o["tree_size"].as_u64() != Some(signed.mmr_size)
        || text("key_id") != signed.key_id
        || issued.is_err()
        || issued.ok() != gotime::parse(&signed.timestamp).ok()
    {
        return Err("the words' checkpoint lists what its statement does not sign".into());
    }
    Ok(signed)
}

/// Checks that the Capsule commits to the header of the journal record of the
/// payload, under `checkpoint`; returns the record's digest. `book.words` and
/// `book.disclosure` share it.
pub(super) fn journal_record(
    line: &Object,
    checkpoint: &cll::checkpoint::DecodedCheckpointCose,
) -> Result<String, String> {
    let record = &line["record"];
    let raw = serde_json::to_vec(record).map_err(|e| e.to_string())?;
    check(&raw).map_err(|e| format!("a line's record: {e}"))?;
    let decoded = decode(&raw).map_err(|e| format!("a line's record: {e}"))?;
    let digest = record_digest(&decoded).map_err(|e| e.to_string())?;
    if line["record_id"].as_str() != Some(digest.as_str()) {
        return Err("a line's record_id is not the record's digest".into());
    }
    let header = &line["header"];
    let links = match header.get("links") {
        None | Some(Value::Null) => false,
        Some(Value::Array(l)) => !l.is_empty(),
        Some(_) => true,
    };
    if header["book_id"].as_str() != Some(checkpoint.log_id.as_str())
        || header["record_type"] != "deal_step"
        || links
        || header["payload_commitments"] != serde_json::json!([digest])
    {
        return Err("a line's header is not the journal record of this payload".into());
    }
    let capsule = line["capsule"]
        .as_object()
        .ok_or("a line's Capsule is not an object")?;
    // The id recomputes without these members, so one would carry anything.
    if let Some(name) = ["signature", "key_id"]
        .into_iter()
        .find(|name| capsule.contains_key(*name))
    {
        return Err(format!(
            "a line's Capsule carries {name:?}, which its id does not commit to"
        ));
    }
    let header_digest = json_digest(header).map_err(|e| e.to_string())?;
    if line["capsule"]["model_attestation"]["compute_attestation"]["agent_input_digest"].as_str()
        != Some(header_digest.as_str())
    {
        return Err("a line's Capsule does not commit to its header".into());
    }
    let capsule_id = compute_capsule_id(capsule).map_err(|e| e.to_string())?;
    if line["capsule"]["capsule_id"].as_str() != Some(capsule_id.as_str()) {
        return Err("a line's Capsule id does not recompute".into());
    }
    words_inclusion(&line["inclusion"], checkpoint, &capsule_id)?;
    Ok(digest)
}

fn words_line(
    line: &Object,
    checkpoint: &cll::checkpoint::DecodedCheckpointCose,
    deal_id: &str,
    intents: &BTreeSet<String>,
) -> Result<(), String> {
    journal_record(line, checkpoint)?;
    let record = &line["record"];

    let block = &record["x-deal-v1"];
    let body = &record["body"];
    let member = match block["record_type"].as_str() {
        Some("intent") => "verbatim_commitment",
        Some("approval") => {
            // The limits confirmed for an intent of the chain may precede the
            // deal's id.
            let approved: Vec<&Value> = block["refs"]
                .as_array()
                .into_iter()
                .flatten()
                .filter(|r| r["rel"] == "approves")
                .collect();
            let cites = body["choice"] == "confirm_limits"
                && approved.len() == 1
                && approved[0]["digest"]
                    .as_str()
                    .is_some_and(|d| intents.contains(d));
            if block["deal_id"].as_str().unwrap_or_default() != deal_id && !cites {
                return Err("a line's approval is another deal's".into());
            }
            "said_commitment"
        }
        _ => return Err("a line's record carries no words".into()),
    };
    let opening = match line["openings"].as_array().map(Vec::as_slice) {
        Some([one]) => object(one, &["member", "nonce", "text"], &[], "opening")?,
        _ => {
            return Err(format!(
                "a line opens something other than the record's {member}"
            ))
        }
    };
    let (nonce, said) = (
        opening["nonce"].as_str().unwrap_or_default(),
        opening["text"].as_str(),
    );
    if opening["member"] != member
        || !nonce_hex(nonce)
        || said.is_none_or(|t| Some(commit_text(nonce, t).as_str()) != body[member].as_str())
    {
        return Err(format!("a line's text does not open the record's {member}"));
    }
    Ok(())
}

fn words_inclusion(
    proof: &Value,
    checkpoint: &cll::checkpoint::DecodedCheckpointCose,
    capsule_id: &str,
) -> Result<(), String> {
    let o = object(
        proof,
        &[
            "v",
            "kind",
            "size",
            "leaf_index",
            "witness",
            "peaks_left",
            "peaks_right",
        ],
        &["leaf"],
        "inclusion proof",
    )?;
    // A proof that names no leaf format is a cll-02 one; a journal whose log
    // has the mmr-profile-01 leaf names it.
    let format = match o.get("leaf").map(|l| l.as_str()) {
        None | Some(Some("cll-02")) => cll::mmr::LeafFormat::Cll02,
        Some(Some("mmr-profile-01")) => cll::mmr::LeafFormat::Mmr01,
        _ => return Err(NOT_INCLUDED.into()),
    };
    // Lowercase hex only, as the other readers take a proof's hashes.
    let list = |name: &str| -> Result<Vec<String>, String> {
        serde_json::from_value::<Vec<String>>(o[name].clone())
            .ok()
            .filter(|l| l.iter().all(|h| !h.bytes().any(|c| c.is_ascii_uppercase())))
            .ok_or_else(|| NOT_INCLUDED.into())
    };
    let number = |name: &str| o[name].as_u64().ok_or_else(|| NOT_INCLUDED.to_string());
    let built = cll::mmr::InclusionProof {
        v: u32::try_from(number("v")?).map_err(|_| NOT_INCLUDED)?,
        kind: o["kind"].as_str().unwrap_or_default().to_string(),
        size: number("size")?,
        leaf_index: number("leaf_index")?,
        witness: list("witness")?,
        peaks_left: list("peaks_left")?,
        peaks_right: list("peaks_right")?,
    };
    let hash = |h: &str| -> Result<cll::mmr::Hash, String> {
        hex::decode(h)
            .ok()
            .filter(|b| hex::encode(b) == h)
            .and_then(|b| b.try_into().ok())
            .ok_or_else(|| NOT_INCLUDED.into())
    };
    if !cll::mmr::verify_inclusion_with_format(
        format,
        &hash(&checkpoint.root)?,
        checkpoint.mmr_size,
        built.leaf_index,
        &hash(capsule_id)?,
        &built,
    ) {
        return Err(NOT_INCLUDED.into());
    }
    Ok(())
}

#[cfg(test)]
mod replacement_tests {
    use super::*;

    // One offer held twice reads as the fuller of the two, in either order
    // (Go TestReportReplacement).
    #[test]
    fn the_fuller_read_stands_for_an_offer_held_twice() {
        let path = concat!(
            env!("CARGO_MANIFEST_DIR"),
            "/../../testdata/deal-v1/replaced/vectors.json"
        );
        let file: Value = serde_json::from_slice(&std::fs::read(path).unwrap()).unwrap();
        let case = file["cases"]
            .as_array()
            .unwrap()
            .iter()
            .find(|c| c["name"] == "replaced, the holder's offer")
            .unwrap();
        let book = &case["extension"]["book"];
        let first = verify_book(&serde_json::to_vec(&book["agreement"]).unwrap()).unwrap();
        let ag = first.record.agree().unwrap().clone();
        let full: ReportReplacementBook =
            serde_json::from_value(book["replacement"].clone()).unwrap();
        let mut half = full.clone();
        half.agreements = None;
        for held in [[&half, &full], [&full, &half]] {
            let held = held.iter().map(|b| ((*b).clone(), false)).collect();
            let (m, _) = replacement_of(&first, &ag, held).unwrap();
            assert_eq!(m.state, REPLACEMENT_REPLACED);
        }
    }
}
