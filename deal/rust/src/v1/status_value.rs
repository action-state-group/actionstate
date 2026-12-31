// SPDX-License-Identifier: Apache-2.0

//! The v1 deal book's status value (design §8.1), as Go's
//! `xdealv1.BuildStatus` and `ResolveRow` build and read it
//! (`status_value.go`, `status_select.go`). It holds inputs, never a
//! computed status, and no shared identifier.

use super::payment::{PAYMENT_FAIL, REASON_PENDING_WINDOW};
use std::collections::BTreeMap;

use serde::de::Error as _;
use serde::{Deserialize, Deserializer, Serialize, Serializer};
use serde_json::Value;

use super::check::record_digest;
use super::names::*;
use super::record::{Body, Record};
use super::start::{act_check, start_input};
use super::start::{BookRecord, StartBooks};
use super::status_rows::{row_inputs_with, BookKind, RecRef, RowBooks, TimedRecord};
use super::types::*;
use crate::row_status::{self, Input};
use crate::{Error, Terms};

/// A time in a status value (design §8.1, "Times"): a record's known time,
/// none (no such record), or the holder's first stamp covering a record
/// whose time is not known yet. It encodes as a string, `null` or
/// `{"stamp": n}`.
#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub enum StatusTime {
    /// No such record.
    #[default]
    None,
    /// A record's known time, RFC 3339 UTC.
    Known(String),
    /// A record first covered by stamp n (n >= 1), its time not known yet.
    Stamp(u64),
}

impl StatusTime {
    /// The time as rowstatus reads it: known, or none.
    pub fn known(&self) -> Option<String> {
        match self {
            StatusTime::Known(t) => Some(t.clone()),
            _ => None,
        }
    }
    fn known_str(&self) -> &str {
        match self {
            StatusTime::Known(t) => t,
            _ => "",
        }
    }
}

impl Serialize for StatusTime {
    fn serialize<S: Serializer>(&self, s: S) -> Result<S::Ok, S::Error> {
        match self {
            StatusTime::None => s.serialize_none(),
            StatusTime::Known(t) => s.serialize_str(t),
            StatusTime::Stamp(n) => {
                let mut m = BTreeMap::new();
                m.insert("stamp", *n);
                m.serialize(s)
            }
        }
    }
}

impl<'de> Deserialize<'de> for StatusTime {
    fn deserialize<D: Deserializer<'de>>(d: D) -> Result<StatusTime, D::Error> {
        let bad = || {
            D::Error::custom(
                "xdealv1: a status time is a string, null or {\"stamp\": n} with n >= 1",
            )
        };
        match Value::deserialize(d)? {
            Value::Null => Ok(StatusTime::None),
            // Go's zero Known is no time: "" reads as null.
            Value::String(s) if s.is_empty() => Ok(StatusTime::None),
            Value::String(s) => Ok(StatusTime::Known(s)),
            Value::Object(m) if m.len() == 1 => match m.get("stamp").and_then(Value::as_u64) {
                Some(n) if n >= 1 => Ok(StatusTime::Stamp(n)),
                _ => Err(bad()),
            },
            _ => Err(bad()),
        }
    }
}

/// A record of a deal book or case book as a status value is built from
/// it: the record, its record id, and its time as the fact states it.
#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatusRecord {
    pub record: Record,
    #[serde(default)]
    pub record_id: String,
    #[serde(default)]
    pub time: StatusTime,
}

/// A payment row's check (design §6.3), as Go's `PaymentResult` writes it.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct PaymentResult {
    #[serde(default)]
    pub check: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason: String,
    #[serde(default, deserialize_with = "null_as_empty")]
    pub checked_over: Vec<String>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub excluded: Vec<String>,
    /// The refund and remedy legs citing the offer's terms leg, not
    /// superseded: the check reads none of them (evidencebook#722).
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub not_checked: Vec<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub settlement: Option<Value>,
}

/// What a status value is built from (design §8.1).
#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatusBooks {
    pub offer: Record,
    #[serde(default, deserialize_with = "null_as_empty")]
    pub own: Vec<StatusRecord>,
    #[serde(default, deserialize_with = "null_as_empty")]
    pub counterpart: Vec<StatusRecord>,
    #[serde(default, deserialize_with = "null_as_empty")]
    pub case_book: Vec<StatusRecord>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub conflicting_final_rulings: Vec<String>,
    #[serde(default, skip_serializing_if = "BTreeMap::is_empty")]
    pub payments: BTreeMap<String, PaymentResult>,
    /// The settles held that do not answer the offer's terms leg (Go
    /// `StatusBooks.OtherTerms`; actionstate#3473).
    #[serde(default, deserialize_with = "null_as_empty")]
    #[serde(skip_serializing_if = "Vec::is_empty")]
    pub other_terms: Vec<String>,
    #[serde(default)]
    pub proof_held: bool,
    #[serde(default, skip_serializing_if = "is_zero_usize")]
    pub rulings_unnamed: usize,
    #[serde(default, skip_serializing_if = "is_zero_usize")]
    pub challenge_decisions_unnamed: usize,
}

fn is_zero_usize(v: &usize) -> bool {
    *v == 0
}

fn is_zero_i64(v: &i64) -> bool {
    *v == 0
}

fn is_false(v: &bool) -> bool {
    !*v
}

/// The agreed price's currency and power of ten, or none.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct ValueBand {
    pub currency: String,
    pub decade: i64,
}

/// The agreement's adjudicator as a status value names it.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatusAdjud {
    pub key_id: String,
    pub rules_digest: String,
}

/// Start's input without at, its offerer's agreement time a [`StatusTime`].
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatusStart {
    pub side: String,
    pub counterparty_layer: bool,
    pub agree_by: String,
    pub counterpart_agreement_held: bool,
    pub same_offer_and_rows: Option<bool>,
    pub offerer_names_acceptor: Option<bool>,
    pub offerer_agreement_time: StatusTime,
    pub acceptor_names_offerer: bool,
    pub cancellation_named_first: bool,
    /// The holder's first act with a counterparty that runs no layer; null
    /// before it, and when the counterparty runs the layer (#575).
    pub first_act: Option<StatusFirstAct>,
}

/// The holder's first perform or settle record in a status value: its time.
/// None says the record has no time yet, which `start` reads as local.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatusFirstAct {
    pub time: StatusTime,
}

/// A named record's time and latest date.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatusNamed {
    pub time: StatusTime,
    pub latest: String,
}

/// A statement and its record's time.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatusStatement {
    pub side: String,
    pub value: String,
    pub time: StatusTime,
}

/// A dispute, its time and seen_in_time.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatusRowDispute {
    pub side: String,
    pub time: StatusTime,
    pub seen_in_time: bool,
    /// The times of the valid answers held to this dispute (SH §17.1), in the
    /// buyer's book then the seller's; times only. Version 3 and later.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub answers: Vec<StatusTime>,
}

/// A withdrawal's side and time.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatusSideTime {
    pub side: String,
    pub time: StatusTime,
}

/// A ruling, its time and remedy due date.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatusRuling {
    pub r#final: bool,
    pub value: String,
    pub time: StatusTime,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub remedy_due: Option<String>,
    /// The ruling's challenge_by and the times of the challenges made to it,
    /// in the buyer's book then the seller's (SH §16.1). Times only. Version 2
    /// and later.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub challenge_by: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub challenges: Vec<StatusTime>,
    /// In the order of `challenges`, the time of the "upheld" or "not_taken"
    /// decision made on each (none for none), omitted when none is made; and
    /// when a "replaced" decision on the ruling was made, which this version
    /// does not apply (#3279). Each is a time, never a stamp. Version 4 and
    /// later.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub challenges_decided: Vec<Option<String>>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub replacement_decided_at: Option<String>,
}

/// The status value's version. Version 2 adds each ruling's challenge_by and
/// the times of its challenges (SH §16.1); a version 1 value carries neither,
/// so a /7 card cannot be derived from it. Version 3 adds the agreed forum
/// classes and the times of each dispute's valid answers (SH §17); a version 1
/// or 2 value carries neither, so a /8 card cannot be derived from it.
pub const STATUS_VERSION: i64 = 4;

/// A remedy's time.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatusTimeOnly {
    pub time: StatusTime,
}

/// rowstatus's input without at, its times [`StatusTime`]s.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatusRowInput {
    pub parties: Vec<String>,
    pub row: row_status::Row,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub named: Option<BTreeMap<String, StatusNamed>>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub statements: Vec<StatusStatement>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub check: String,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub disputes: Vec<StatusRowDispute>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub withdrawals: Vec<StatusSideTime>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub rulings: Vec<StatusRuling>,
    #[serde(default, skip_serializing_if = "is_false")]
    pub conflicting_final_rulings: bool,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub remedies: Vec<StatusTimeOnly>,
}

/// One agreed row of the status value (design §8.1).
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatusRow {
    pub id: String,
    /// The agreed row's kind, empty when it states none (Go `StatusRow.Kind`).
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub kind: String,
    pub input: StatusRowInput,
    pub statement_named_by_other: Vec<StatusTime>,
    pub ruling_against: Option<String>,
    pub remedy_made: StatusTime,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub check_reason: String,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub check_excluded: i64,
    /// How many refund or remedy legs the check did not read (evidencebook#722).
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub check_not_checked: i64,
}

/// One dispute record of either side, with its outcome.
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatusDispute {
    pub row: String,
    pub claimant: String,
    pub outcome: String,
    pub forum: String,
}

/// Dispute outcomes in a status value (design §8.1).
pub const OUTCOME_OPEN: &str = "open";
pub const OUTCOME_FOR_CLAIMANT: &str = "for_claimant";
pub const OUTCOME_AGAINST_CLAIMANT: &str = "against_claimant";
pub const OUTCOME_NO_FINDING: &str = "no_finding";
pub const OUTCOME_WITHDRAWN: &str = "withdrawn";

/// Reads a status value's version: 1 to 4 (`STATUS_VERSION`); any other is
/// refused, so a value of a later version is never read as one it is not.
fn known_version<'de, D: serde::Deserializer<'de>>(d: D) -> Result<i64, D::Error> {
    let v = i64::deserialize(d)?;
    if (1..=STATUS_VERSION).contains(&v) {
        Ok(v)
    } else {
        Err(serde::de::Error::custom(format!(
            "a status value of version {v}: this reader knows versions 1 to {STATUS_VERSION}"
        )))
    }
}

/// The classes of an agreement's forums (SH §17.2): each forum's prefix before
/// ":" (auto, network, rail or external), sorted, each once.
fn forum_classes(forums: &[String]) -> Vec<String> {
    let mut out: Vec<String> = forums
        .iter()
        .map(|f| f.split_once(':').map_or(f.as_str(), |(c, _)| c).to_string())
        .collect();
    out.sort();
    out.dedup();
    out
}

/// The v1 deal book's status value (design §8.1).
#[derive(Clone, Debug, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatusValue {
    #[serde(deserialize_with = "known_version")]
    pub v: i64,
    pub role: String,
    pub side: String,
    pub agreed_at: String,
    pub counterparty_layer: bool,
    pub counterparty_kind: Option<String>,
    pub value_band: Option<ValueBand>,
    pub witnesses: Vec<Witness>,
    pub adjudicator: Option<StatusAdjud>,
    pub counterparty_proof_held: bool,
    pub start: StatusStart,
    pub rows: Vec<StatusRow>,
    pub disputes: Vec<StatusDispute>,
    /// The forum classes the agreement names (SH §17.2): the prefix of each of
    /// its forums, sorted, each once. Version 3 and later.
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub forums: Vec<String>,
    #[serde(default, skip_serializing_if = "is_zero_usize")]
    pub rulings_unnamed: usize,
    #[serde(default, skip_serializing_if = "is_zero_usize")]
    pub challenge_decisions_unnamed: usize,
    /// The deal's returns, paired by `answers` (Go `StatusValue.Returns`).
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub returns: Vec<StatusReturn>,
}

/// One return: the buyer's return, the seller's receipt, or both when they
/// pair (Go `StatusReturn`).
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
pub struct StatusReturn {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub buyer: Option<StatusReturnSide>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub seller: Option<StatusReturnSide>,
}

/// One side's record of a return: its condition and time, and what pairing
/// reads, in book-local places only (a status opening carries no record id):
/// `index`, its place in its own book; `answers`, the place in the other
/// side's book of the return or receipt its `answers` names; and
/// `answers_other`, set when it names a record that is none of them (Go
/// `StatusReturnSide`).
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
pub struct StatusReturnSide {
    pub condition: String,
    pub time: StatusTime,
    pub index: usize,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub answers: Option<usize>,
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub answers_other: bool,
}

impl StatusReturnSide {
    /// Whether the record names another in its `answers`.
    fn answers_any(&self) -> bool {
        self.answers.is_some() || self.answers_other
    }
}

fn status_err(m: &str) -> Error {
    Error::Invalid(format!("xdealv1: status: {m}"))
}

fn timed(rs: &[StatusRecord]) -> Vec<TimedRecord> {
    rs.iter()
        .map(|r| TimedRecord {
            record: r.record.clone(),
            record_id: r.record_id.clone(),
            time: r.time.known(),
        })
        .collect()
}

/// The payment rows' checks that ran, by row id: a check not run is left
/// out, so RowInputs reads that row as not run.
pub(crate) fn payment_checks(
    payments: &BTreeMap<String, PaymentResult>,
) -> BTreeMap<String, String> {
    payments
        .iter()
        .filter(|(_, p)| !p.check.is_empty())
        .map(|(k, p)| (k.clone(), p.check.clone()))
        .collect()
}

/// The deal's counterparty class (AAC standard-history §7; Go `statedClass`):
/// the value of the one record of the buyer's book that carries it, `None`
/// when none does and when two or more different records do. It is the
/// buyer's own statement, so only the buyer's book is read: the holder's own
/// when the holder is the buyer, the counted prefix of the counterparty's
/// when it is the seller (evidencebook#1349). Records are told apart by
/// record digest.
fn stated_class(b: &StatusBooks, own_role: &str) -> Result<Option<String>, Error> {
    let book = if own_role == ROLE_BUYER {
        &b.own
    } else {
        &b.counterpart
    };
    let mut seen = std::collections::BTreeSet::new();
    let mut class = String::new();
    for r in book {
        if let Some(c) = &r.record.counterparty_class {
            let raw = serde_json::to_vec(&r.record)?;
            seen.insert(super::check::digest(&raw)?);
            class = c.clone();
        }
    }
    Ok(if seen.len() == 1 { Some(class) } else { None })
}

/// Builds the status value from the books (Go `BuildStatus`).
pub fn build_status(b: &StatusBooks) -> Result<StatusValue, Error> {
    let Some(of) = b.offer.propose() else {
        return Err(status_err(&format!(
            "the offer is a {} record",
            b.offer.block.record_type
        )));
    };
    let Some(first) = b.own.first() else {
        return Err(status_err("the holder's book is empty"));
    };
    let own = match first.record.agree() {
        Some(a) if a.kind == KIND_AGREEMENT => a,
        _ => {
            return Err(status_err(
                "the holder's book does not open with its agreement",
            ))
        }
    };
    let time_of = |r: RecRef| -> StatusTime {
        match r.book {
            BookKind::Own => b.own[r.i].time.clone(),
            BookKind::Counterpart => b.counterpart[r.i].time.clone(),
            BookKind::Case => b.case_book[r.i].time.clone(),
        }
    };
    // A made decision's time is known.
    let made_at = |r: RecRef| match time_of(r) {
        StatusTime::Known(t) => Some(t),
        _ => None,
    };
    let rb = RowBooks {
        offer: b.offer.clone(),
        own: timed(&b.own),
        counterpart: timed(&b.counterpart),
        case_book: timed(&b.case_book),
        conflicting_final_rulings: b.conflicting_final_rulings.clone(),
        checks: payment_checks(&b.payments),
    };
    let agreed_at = first.record.block.at.clone();
    let mut as_of = agreed_at.clone();
    for rs in [&b.own, &b.counterpart, &b.case_book] {
        for r in rs {
            if r.time.known_str() > as_of.as_str() {
                as_of = r.time.known_str().to_string();
            }
        }
    }
    let (ins, srcs) = row_inputs_with(&rb, &as_of)?;
    let mut v = StatusValue {
        v: STATUS_VERSION,
        role: own.role.clone(),
        side: own.side.clone(),
        agreed_at,
        counterparty_layer: own.layer(),
        counterparty_kind: stated_class(b, &own.role)?,
        value_band: value_band(&of.terms, &of.terms_rows.rows),
        witnesses: own.witness_list().to_vec(),
        adjudicator: own.adjudicator.value().map(|a| StatusAdjud {
            key_id: a.key_id.clone(),
            rules_digest: a.rules_digest.clone(),
        }),
        counterparty_proof_held: b.proof_held,
        start: status_start(b)?,
        rows: Vec::new(),
        disputes: Vec::new(),
        forums: forum_classes(own.forum_list()),
        rulings_unnamed: b.rulings_unnamed,
        challenge_decisions_unnamed: b.challenge_decisions_unnamed,
        returns: Vec::new(),
    };
    let own_role = own.role.as_str();
    let other_role = if own_role == ROLE_BUYER {
        ROLE_SELLER
    } else {
        ROLE_BUYER
    };
    // Go's bookOfRole map: a role that is neither side's reads no book.
    let book_of_role = |role: &str| -> (&[StatusRecord], BookKind) {
        if role == own_role {
            (&b.own, BookKind::Own)
        } else if role == other_role {
            (&b.counterpart, BookKind::Counterpart)
        } else {
            (&[], BookKind::Counterpart)
        }
    };
    let kinds: BTreeMap<&str, &str> = of
        .terms_rows
        .rows
        .iter()
        .map(|r| (r.id.as_str(), r.kind.as_str()))
        .collect();
    v.returns = returns_of(
        book_of_role(ROLE_BUYER).0,
        book_of_role(ROLE_SELLER).0,
        own_role,
    );
    for (k, input) in ins.iter().enumerate() {
        let src = &srcs[k];
        let res = row_status::compute(input).map_err(|e| Error::Invalid(e.to_string()))?;
        let kept = carried_statements(&input.statements, &res.window_end);
        let mut row = StatusRow {
            id: input.row.id.clone(),
            kind: kinds
                .get(input.row.id.as_str())
                .copied()
                .unwrap_or_default()
                .to_string(),
            input: StatusRowInput {
                parties: input.parties.clone(),
                row: input.row.clone(),
                named: None,
                statements: Vec::new(),
                check: input.check.clone(),
                disputes: Vec::new(),
                withdrawals: Vec::new(),
                rulings: Vec::new(),
                conflicting_final_rulings: input.conflicting_final_rulings,
                remedies: Vec::new(),
            },
            statement_named_by_other: Vec::new(),
            ruling_against: None,
            remedy_made: StatusTime::None,
            check_reason: String::new(),
            check_excluded: 0,
            check_not_checked: 0,
        };
        if !input.named.is_empty() {
            let mut named = BTreeMap::new();
            for (name, n) in &input.named {
                let t = src.named.get(name).map(|r| time_of(*r)).unwrap_or_default();
                named.insert(
                    name.clone(),
                    StatusNamed {
                        time: t,
                        latest: n.latest.clone(),
                    },
                );
            }
            row.input.named = Some(named);
        }
        for i in kept {
            let s = &input.statements[i];
            let rf = src.statements[i];
            row.input.statements.push(StatusStatement {
                side: s.side.clone(),
                value: s.value.clone(),
                time: time_of(rf),
            });
            row.statement_named_by_other
                .push(named_by_other(&b.own, &b.counterpart, rf));
        }
        for (i, d) in input.disputes.iter().enumerate() {
            row.input.disputes.push(StatusRowDispute {
                side: d.side.clone(),
                time: time_of(src.disputes[i]),
                seen_in_time: d.seen_in_time,
                answers: src.dispute_answers[i].iter().map(|a| time_of(*a)).collect(),
            });
        }
        for (i, w) in input.withdrawals.iter().enumerate() {
            row.input.withdrawals.push(StatusSideTime {
                side: w.side.clone(),
                time: time_of(src.withdrawals[i]),
            });
        }
        for (i, r) in input.rulings.iter().enumerate() {
            row.input.rulings.push(StatusRuling {
                r#final: r.r#final,
                value: r.value.clone(),
                time: time_of(src.rulings[i]),
                remedy_due: r.remedy_due.clone(),
                challenge_by: src.ruling_challenge_by[i].clone(),
                challenges: src.ruling_challenges[i]
                    .iter()
                    .map(|c| time_of(*c))
                    .collect(),
                challenges_decided: if src.decided[i].iter().any(Option::is_some) {
                    src.decided[i].iter().map(|d| d.and_then(made_at)).collect()
                } else {
                    Vec::new()
                },
                replacement_decided_at: src.replaced[i].and_then(made_at),
            });
        }
        for rf in src.remedies.iter().take(input.remedies.len()) {
            row.input
                .remedies
                .push(StatusTimeOnly { time: time_of(*rf) });
        }
        let effective = effective_ruling(b, &input.row.id, input.conflicting_final_rulings);
        if let Some(e) = effective {
            row.ruling_against = e.against.value().cloned();
        }
        let (owing, _) = book_of_role(&input.row.owed_by);
        row.remedy_made = remedy_made(owing, &input.row.id);
        if let Some(p) = b.payments.get(&input.row.id) {
            row.check_reason = p.reason.clone();
            row.check_excluded = p.excluded.len() as i64;
            row.check_not_checked = p.not_checked.len() as i64;
        }
        v.rows.push(row);
        v.disputes
            .extend(disputes_of(&book_of_role, &input.row.id, effective));
    }
    Ok(v)
}

/// The band of the deal's amount: its currency and decade. The amount is the
/// smaller of the price times the quantity (1 when none is stated) and what
/// the buyer's rows owe, either alone when there is no other
/// (actionstate#4384). None for a zero or missing amount, amounts in two
/// currencies, a total past the type, or a currency with no known scale (Go
/// `valueBand`).
fn value_band(t: &Terms, rows: &[Row]) -> Option<ValueBand> {
    let listed = match t.price_minor {
        Some(price) if price < 0 => return None,
        Some(price) => Some(price.checked_mul(t.quantity.unwrap_or(1).max(1))?),
        None => None,
    };
    let (owed, currency) = buyer_owed(t.currency.as_deref().unwrap_or(""), rows)?;
    let total = [listed, owed].into_iter().flatten().min()?;
    if total <= 0 || currency.is_empty() {
        return None;
    }
    let scale = crate::standard_history::history_asset_scale(&currency)? as i64;
    Some(ValueBand {
        currency,
        decade: total.to_string().len() as i64 - scale - 1,
    })
}

/// The sum of the amounts the buyer's rows owe, none when they owe none, and
/// the one currency of the terms and those rows (empty when none names one);
/// none at all for two currencies or a sum past the type (Go `buyerOwed`).
fn buyer_owed(currency: &str, rows: &[Row]) -> Option<(Option<i64>, String)> {
    let mut sum: Option<i64> = None;
    let mut one = currency.to_string();
    for r in rows.iter().filter(|r| r.owed_by == "buyer") {
        let Some(amount) = r.owed.get("amount_minor") else {
            continue;
        };
        let Some(minor) = amount.as_i64() else {
            // A number past the type gives no class; anything else is no
            // amount.
            if amount.is_number()
                && amount
                    .to_string()
                    .parse::<f64>()
                    .is_ok_and(|f| f >= i64::MAX as f64)
            {
                return None;
            }
            continue;
        };
        if minor < 0 {
            continue;
        }
        let named = match r.owed.get("currency") {
            None | Some(Value::Null) => "",
            Some(Value::String(c)) => c,
            Some(_) => continue,
        };
        if one.is_empty() {
            one = named.to_ascii_uppercase();
        } else if !named.is_empty() && !named.eq_ignore_ascii_case(&one) {
            return None;
        }
        sum = Some(sum.unwrap_or(0).checked_add(minor)?);
    }
    Some((sum, one))
}

fn status_start(b: &StatusBooks) -> Result<StatusStart, Error> {
    let conv = |rs: &[StatusRecord]| -> Vec<BookRecord> {
        rs.iter()
            .map(|r| BookRecord {
                record: r.record.clone(),
                record_id: r.record_id.clone(),
                times: BTreeMap::new(),
            })
            .collect()
    };
    let input = start_input(&StartBooks {
        at: b.own[0].record.block.at.clone(),
        offer: b.offer.clone(),
        own: conv(&b.own),
        counterpart: conv(&b.counterpart),
    })?;
    let offerer_time = if input.side == SIDE_OFFERER {
        b.own[0].time.clone()
    } else {
        b.counterpart
            .first()
            .map(|r| r.time.clone())
            .unwrap_or_default()
    };
    let first_act = if input.counterparty_layer {
        None
    } else {
        b.own
            .iter()
            .find(|r| act_check(&r.record).is_some())
            .map(|r| StatusFirstAct {
                time: r.time.clone(),
            })
    };
    Ok(StatusStart {
        side: input.side,
        counterparty_layer: input.counterparty_layer,
        agree_by: input.agree_by,
        counterpart_agreement_held: input.counterpart_agreement_held,
        same_offer_and_rows: input.same_offer_and_rows,
        offerer_names_acceptor: input.offerer_names_acceptor,
        offerer_agreement_time: offerer_time,
        acceptor_names_offerer: input.acceptor_names_offerer,
        cancellation_named_first: input.cancellation_named_first,
        first_act,
    })
}

/// When the other side's book first named the record at `rf`: the time of
/// its first record whose seen is that record or a later one of `rf`'s book
/// (Go `namedByOther`).
fn named_by_other(own: &[StatusRecord], counterpart: &[StatusRecord], rf: RecRef) -> StatusTime {
    let (mine, other) = match rf.book {
        BookKind::Counterpart => (counterpart, own),
        _ => (own, counterpart),
    };
    let at: BTreeMap<&str, usize> = mine
        .iter()
        .enumerate()
        .map(|(i, r)| (r.record_id.as_str(), i))
        .collect();
    for r in other {
        if let Some(s) = r.record.block.seen.value() {
            if at.get(s.as_str()).is_some_and(|&i| i >= rf.i) {
                return r.time.clone();
            }
        }
    }
    StatusTime::None
}

/// The adjudicator's first final ruling on the row in the case book that can
/// apply (`never_applies`), none when its case book forked with different
/// ones.
pub(crate) fn effective_ruling<'a>(
    b: &'a StatusBooks,
    row: &str,
    conflicting: bool,
) -> Option<&'a RulingBody> {
    if conflicting {
        return None;
    }
    let mut entries: Vec<(&Record, String)> = Vec::new();
    let mut rulings: Vec<(&'a RulingBody, String)> = Vec::new();
    for r in &b.case_book {
        if r.record.block.deal_id != b.offer.block.deal_id {
            continue;
        }
        let Ok(digest) = record_digest(&r.record) else {
            continue;
        };
        if let Body::Ruling(rb) = &r.record.body {
            if rb.row == row && rb.r#final {
                rulings.push((rb, digest.clone()));
            }
        }
        entries.push((&r.record, digest));
    }
    // A challenge that does not digest is one no decision can name.
    let books = b.own.iter().chain(&b.counterpart).map(|r| &r.record);
    let challenged = crate::v1::status_rows::challenged_of(books).ok()?;
    let never =
        crate::v1::status_rows::decisions_in(&entries, &challenged, &Default::default()).never;
    rulings
        .into_iter()
        .find(|(_, d)| !never.contains(d))
        .map(|(rb, _)| rb)
}

/// A deal's returns (Go `returnsOf`): the buyer's returns from the buyer's
/// book and the seller's receipts from the seller's, each in book order,
/// paired and ordered by `pair_returns` for the holder of `role`.
fn returns_of(buyer: &[StatusRecord], seller: &[StatusRecord], role: &str) -> Vec<StatusReturn> {
    struct Rec {
        side: StatusReturnSide,
        id: String,
        answers: String,
    }
    fn read(book: &[StatusRecord], buyers: bool) -> Vec<Rec> {
        let mut out = Vec::new();
        for (index, r) in book.iter().enumerate() {
            let Body::Perform(p) = &r.record.body else {
                continue;
            };
            let Some((is_buyers, condition)) = return_act(&p.act) else {
                continue;
            };
            if is_buyers != buyers {
                continue;
            }
            out.push(Rec {
                side: StatusReturnSide {
                    condition: condition.to_string(),
                    time: r.time.clone(),
                    index,
                    ..Default::default()
                },
                id: r.record_id.clone(),
                answers: p.answers.clone(),
            });
        }
        out
    }
    // Each `answers` is resolved to the named record's place in the other
    // side's book here, while the record ids are at hand; none is kept.
    fn resolve(from: &[Rec], to: &[Rec]) -> Vec<StatusReturnSide> {
        let place: BTreeMap<&str, usize> =
            to.iter().map(|t| (t.id.as_str(), t.side.index)).collect();
        from.iter()
            .map(|f| {
                let mut side = f.side.clone();
                if !f.answers.is_empty() {
                    match place.get(f.answers.as_str()) {
                        Some(&j) => side.answers = Some(j),
                        None => side.answers_other = true,
                    }
                }
                side
            })
            .collect()
    }
    let returns = read(buyer, true);
    let receipts = read(seller, false);
    pair_returns(
        &resolve(&returns, &receipts),
        &resolve(&receipts, &returns),
        role,
    )
}

/// A status value's returns as of a reader's time (Go `ReturnsAsOf`,
/// standard-history §15.2): the records `held` says exist, paired again by
/// the status value's pairing (`pair_returns`), so a record that does not yet exist is in no pair and a
/// record it kept from pairing pairs in its place. `role` is the status
/// value's (the holder's) role.
pub fn returns_as_of(
    returns: &[StatusReturn],
    role: &str,
    held: impl Fn(&StatusTime) -> bool,
) -> Vec<StatusReturn> {
    let mut buyer: Vec<StatusReturnSide> = returns
        .iter()
        .filter_map(|r| r.buyer.clone())
        .filter(|s| held(&s.time))
        .collect();
    let mut seller: Vec<StatusReturnSide> = returns
        .iter()
        .filter_map(|r| r.seller.clone())
        .filter(|s| held(&s.time))
        .collect();
    buyer.sort_by_key(|s| s.index);
    seller.sort_by_key(|s| s.index);
    pair_returns(&buyer, &seller, role)
}

/// The buyer's returns and the seller's receipts, each in its book's order,
/// paired (Go `pairReturns`): a record pairs with the one its `answers`
/// names (by its place in the other side's book) when that one carries no
/// `answers` itself; when two records name the same one, the
/// first in their book's order pairs. A record that answers is never claimed
/// by a record naming it, and records never pair by position. The results
/// are in the holder's book's order: each result with a record of the
/// holder's side (`role`) at that record's place, then the results the other
/// side recorded alone, in its book's order.
fn pair_returns(
    returns: &[StatusReturnSide],
    receipts: &[StatusReturnSide],
    role: &str,
) -> Vec<StatusReturn> {
    fn pair(
        from: &[StatusReturnSide],
        to: &[StatusReturnSide],
        from_p: &mut [Option<usize>],
        to_p: &mut [Option<usize>],
    ) {
        for (i, f) in from.iter().enumerate() {
            let Some(target) = f.answers else {
                continue;
            };
            if let Some(j) = (0..to.len())
                .find(|&j| to[j].index == target && !to[j].answers_any() && to_p[j].is_none())
            {
                from_p[i] = Some(j);
                to_p[j] = Some(i);
            }
        }
    }
    let mut rp = vec![None; returns.len()];
    let mut sp = vec![None; receipts.len()];
    pair(returns, receipts, &mut rp, &mut sp);
    pair(receipts, returns, &mut sp, &mut rp);
    let seller = role == ROLE_SELLER;
    let (own, other, own_p, other_p) = if seller {
        (receipts, returns, &sp, &rp)
    } else {
        (returns, receipts, &rp, &sp)
    };
    let result = |own_side: Option<StatusReturnSide>, other_side: Option<StatusReturnSide>| {
        if seller {
            StatusReturn {
                buyer: other_side,
                seller: own_side,
            }
        } else {
            StatusReturn {
                buyer: own_side,
                seller: other_side,
            }
        }
    };
    let mut out: Vec<StatusReturn> = own
        .iter()
        .zip(own_p)
        .map(|(o, p)| result(Some(o.clone()), p.map(|j| other[j].clone())))
        .collect();
    out.extend(
        other
            .iter()
            .zip(other_p)
            .filter(|(_, p)| p.is_none())
            .map(|(o, _)| result(None, Some(o.clone()))),
    );
    out
}

/// The time of the owing side's first remedy for the row (Go `remedyMade`).
fn remedy_made(book: &[StatusRecord], row: &str) -> StatusTime {
    match first_remedy(book.iter().map(|r| &r.record), row) {
        Some(i) => book[i].time.clone(),
        None => StatusTime::None,
    }
}

/// The index of the first record that is a settle or perform whose
/// remedy_for is the row (Go `firstRemedy`).
pub(crate) fn first_remedy<'a>(
    records: impl Iterator<Item = &'a Record>,
    row: &str,
) -> Option<usize> {
    for (i, r) in records.enumerate() {
        let rf = match &r.body {
            Body::Perform(p) => p.remedy_for.as_ref(),
            Body::Settle(s) => s.remedy_for.as_ref(),
            _ => None,
        };
        if rf.is_some_and(|f| f.row == row) {
            return Some(i);
        }
    }
    None
}

/// Each dispute record of kind dispute on the row, of either side, with its
/// outcome (Go `disputesOf`).
fn disputes_of<'a>(
    book_of_role: &dyn Fn(&str) -> (&'a [StatusRecord], BookKind),
    row: &str,
    effective: Option<&RulingBody>,
) -> Vec<StatusDispute> {
    let mut out = Vec::new();
    for side in [ROLE_BUYER, ROLE_SELLER] {
        let (book, _) = book_of_role(side);
        for (i, r) in book.iter().enumerate() {
            let Body::Dispute(d) = &r.record.body else {
                continue;
            };
            if d.kind != KIND_DISPUTE || d.row != row {
                continue;
            }
            let withdrawn = book[i + 1..].iter().any(|w| {
                matches!(&w.record.body, Body::Dispute(wd) if wd.kind == KIND_WITHDRAWAL && wd.row == row)
            });
            let outcome = if withdrawn {
                OUTCOME_WITHDRAWN
            } else {
                match effective {
                    None => OUTCOME_OPEN,
                    Some(e) => match e.against.value() {
                        None => OUTCOME_NO_FINDING,
                        Some(a) if a == side => OUTCOME_AGAINST_CLAIMANT,
                        Some(_) => OUTCOME_FOR_CLAIMANT,
                    },
                }
            };
            out.push(StatusDispute {
                row: row.into(),
                claimant: side.into(),
                outcome: outcome.into(),
                forum: d.forum.clone(),
            });
        }
    }
    out
}

/// A status time as a reader resolves it: a known time, a stamp's time
/// from `stamps`, or none.
pub(crate) fn resolve_time(t: &StatusTime, stamps: &BTreeMap<u64, String>) -> Option<String> {
    match t {
        StatusTime::Known(k) => Some(k.clone()),
        StatusTime::Stamp(n) => stamps.get(n).cloned(),
        StatusTime::None => None,
    }
}

/// Whether a payee record still pending fails the payment check at `at`
/// (actionstate#713): at is after window_end, `end`. Unset, the check waits
/// until the latest date of the named record window_end hangs on, after which
/// the window can no longer be set.
pub(super) fn pending_window_closed(end: &str, latest: Option<&str>, at: &str) -> bool {
    let deadline = if end.is_empty() {
        latest.unwrap_or("")
    } else {
        end
    };
    !deadline.is_empty() && at > deadline
}

/// A status row's input as a reader computes it at `at`, each stamp it can
/// resolve given its time, and each dispute's seen_in_time recomputed from
/// those times (Go `ResolveRow`).
pub fn resolve_row(
    row: &StatusRow,
    at: &str,
    stamps: &BTreeMap<u64, String>,
) -> Result<Input, Error> {
    let r = |st: &StatusTime| resolve_time(st, stamps);
    let input = &row.input;
    let mut out = Input {
        at: at.into(),
        parties: input.parties.clone(),
        row: input.row.clone(),
        named: BTreeMap::new(),
        no_concession: false,
        statements: Vec::new(),
        check: input.check.clone(),
        disputes: Vec::new(),
        withdrawals: Vec::new(),
        rulings: Vec::new(),
        conflicting_final_rulings: input.conflicting_final_rulings,
        remedies: Vec::new(),
    };
    if let Some(named) = &input.named {
        for (k, n) in named {
            out.named.insert(
                k.clone(),
                row_status::Named {
                    time: r(&n.time),
                    latest: n.latest.clone(),
                },
            );
        }
    }
    for s in &input.statements {
        out.statements.push(row_status::Statement {
            side: s.side.clone(),
            value: s.value.clone(),
            time: r(&s.time),
        });
    }
    for w in &input.withdrawals {
        out.withdrawals.push(row_status::Withdrawal {
            side: w.side.clone(),
            time: r(&w.time),
        });
    }
    for ru in &input.rulings {
        out.rulings.push(row_status::Ruling {
            r#final: ru.r#final,
            value: ru.value.clone(),
            time: r(&ru.time),
            remedy_due: ru.remedy_due.clone(),
        });
    }
    for m in &input.remedies {
        out.remedies.push(row_status::Remedy { time: r(&m.time) });
    }
    let waits = row.check_reason == REASON_PENDING_WINDOW && out.check.is_empty();
    if input.disputes.is_empty() && !waits {
        return Ok(out);
    }
    let mut plain = out.clone();
    plain.withdrawals.clear();
    plain.rulings.clear();
    plain.remedies.clear();
    let res = row_status::compute(&plain).map_err(|e| Error::Invalid(e.to_string()))?;
    let end = res.window_end;
    if waits
        && pending_window_closed(
            &end,
            input
                .named
                .as_ref()
                .and_then(|m| m.get(&input.row.window_end.after))
                .map(|n| n.latest.as_str()),
            at,
        )
    {
        out.check = PAYMENT_FAIL.into();
    }
    for d in &input.disputes {
        let mut seen = d.seen_in_time;
        if !end.is_empty() {
            seen = false;
            let mut standing: Option<usize> = None;
            let mut floor: Option<&String> = None;
            for (i, s) in out.statements.iter().enumerate() {
                if s.side == d.side {
                    continue;
                }
                let late = match &s.time {
                    Some(t) => *t > end,
                    None => floor.is_some_and(|f| *f > end),
                };
                if !late {
                    standing = Some(i);
                }
                if let Some(t) = &s.time {
                    if floor.is_none_or(|f| t > f) {
                        floor = Some(t);
                    }
                }
            }
            if let Some(st) = standing {
                if let Some(t) = row.statement_named_by_other.get(st).and_then(r) {
                    if t <= end {
                        seen = true;
                    }
                }
            }
        }
        out.disputes.push(row_status::Dispute {
            side: d.side.clone(),
            time: r(&d.time),
            seen_in_time: seen,
        });
    }
    Ok(out)
}

/// The indexes, in order, of the statements of one row a fact carries
/// (design §8.1, invariant A; Go `carriedStatements`).
fn carried_statements(stmts: &[row_status::Statement], window_end: &str) -> Vec<usize> {
    if window_end.is_empty() {
        return (0..stmts.len()).collect();
    }
    let mut keep = vec![false; stmts.len()];
    let mut possible: BTreeMap<&str, Vec<&str>> = BTreeMap::new();
    for side in [ROLE_BUYER, ROLE_SELLER] {
        let mut latest_in: Option<usize> = None;
        let pos = possible.entry(side).or_default();
        for (i, s) in stmts.iter().enumerate() {
            if s.side != side {
                continue;
            }
            match &s.time {
                None => {
                    keep[i] = true;
                    pos.push(&s.value);
                    let mut best: Option<usize> = None;
                    for (j, sj) in stmts.iter().enumerate().take(i) {
                        if sj.side == side {
                            if let Some(tj) = &sj.time {
                                if best.is_none_or(|b| tj >= stmts[b].time.as_ref().unwrap()) {
                                    best = Some(j);
                                }
                            }
                        }
                    }
                    if let Some(b) = best {
                        keep[b] = true;
                    }
                }
                Some(t) if t.as_str() <= window_end => latest_in = Some(i),
                Some(_) => {}
            }
        }
        if let Some(i) = latest_in {
            keep[i] = true;
            pos.push(&stmts[i].value);
        }
    }
    for (i, s) in stmts.iter().enumerate() {
        let Some(t) = &s.time else { continue };
        if t.as_str() <= window_end {
            continue;
        }
        let other = if s.side == ROLE_BUYER {
            ROLE_SELLER
        } else {
            ROLE_BUYER
        };
        if possible
            .get(other)
            .is_some_and(|p| p.contains(&s.value.as_str()))
        {
            keep[i] = true;
        }
    }
    keep.iter()
        .enumerate()
        .filter(|(_, k)| **k)
        .map(|(i, _)| i)
        .collect()
}

#[cfg(test)]
mod returns_tests {
    use super::*;

    fn side(
        cond: &str,
        time: StatusTime,
        index: usize,
        answers: Option<usize>,
    ) -> StatusReturnSide {
        StatusReturnSide {
            condition: cond.into(),
            time,
            index,
            answers,
            answers_other: false,
        }
    }

    /// Go's TestReturnsAsOfPairsOnlyHeldRecords: two receipts name return A,
    /// the first dated after T and the second untimed; as of T, A pairs with
    /// the second, and a return none of whose records exist is no result.
    #[test]
    fn returns_as_of_pairs_only_held_records() {
        let at = "2026-11-20T00:00:00Z";
        let held = |t: &StatusTime| match t {
            StatusTime::Known(k) => k.as_str() <= at,
            _ => true,
        };
        let ret_a = side(
            "used",
            StatusTime::Known("2026-11-10T00:00:00Z".into()),
            3,
            None,
        );
        let rec_late = side(
            "used",
            StatusTime::Known("2026-11-25T00:00:00Z".into()),
            4,
            Some(3),
        );
        let rec_untimed = side("unused", StatusTime::None, 5, Some(3));
        let ret_late = side(
            "unused",
            StatusTime::Known("2026-11-26T00:00:00Z".into()),
            6,
            None,
        );
        let returns = vec![
            StatusReturn {
                buyer: Some(ret_a.clone()),
                seller: Some(rec_late),
            },
            StatusReturn {
                buyer: Some(ret_late),
                seller: None,
            },
            StatusReturn {
                buyer: None,
                seller: Some(rec_untimed.clone()),
            },
        ];
        let want = vec![StatusReturn {
            buyer: Some(ret_a),
            seller: Some(rec_untimed),
        }];
        assert_eq!(returns_as_of(&returns, ROLE_BUYER, held), want);
        assert_eq!(returns_as_of(&returns, ROLE_SELLER, held), want);
        assert!(returns_as_of(&[], ROLE_BUYER, held).is_empty());
    }
}

#[cfg(test)]
mod version_tests {
    use super::*;

    fn value(v: i64) -> serde_json::Value {
        serde_json::json!({
            "v": v, "role": "buyer", "side": "offerer", "agreed_at": "2026-11-01T10:00:00Z",
            "counterparty_layer": true, "counterparty_kind": null, "value_band": null,
            "witnesses": [], "adjudicator": null, "counterparty_proof_held": false,
        })
    }

    /// Versions 1, 2 and 3 are read; version 3 carries forums and per-dispute
    /// answers, and the older ones neither (SH §17).
    #[test]
    fn versions_one_to_three_are_known() {
        for v in [1, 2, 3] {
            // The fixture is not a whole value, so it fails later, on a missing
            // member, never on its version.
            let err = serde_json::from_value::<StatusValue>(value(v))
                .expect_err("a value with no start")
                .to_string();
            assert!(!err.contains("status value of version"), "{err}");
        }
    }

    #[test]
    fn forum_classes_are_prefixes_sorted_once() {
        let f = |xs: &[&str]| -> Vec<String> {
            forum_classes(&xs.iter().map(|x| x.to_string()).collect::<Vec<_>>())
        };
        assert!(f(&[]).is_empty());
        assert_eq!(
            f(&["rail:x", "auto:twin", "auto:other", "external:y"]),
            ["auto", "external", "rail"]
        );
    }

    /// A status value of a version this reader does not know is refused, never
    /// read as one it is not (evidencebook#2189).
    #[test]
    fn an_unknown_status_version_is_refused() {
        for v in [0, 5, 99, -1] {
            let got = serde_json::from_value::<StatusValue>(value(v));
            let err = got
                .expect_err("a version this reader does not know")
                .to_string();
            assert!(err.contains(&format!("version {v}")), "{err}");
        }
    }
}

#[cfg(test)]
mod value_band_tests {
    use super::*;

    /// The shared value_band cases (actionstate#4384).
    #[test]
    fn value_band_cases() {
        let path = concat!(
            env!("CARGO_MANIFEST_DIR"),
            "/../../testdata/deal-v1/value-band/cases.json"
        );
        let file: Value = serde_json::from_str(&std::fs::read_to_string(path).unwrap()).unwrap();
        let cases = file["cases"].as_array().unwrap();
        assert!(!cases.is_empty());
        for c in cases {
            let terms: Terms = serde_json::from_value(c["terms"].clone()).unwrap();
            let rows: Vec<Row> = serde_json::from_value(c["rows"].clone()).unwrap();
            let got = serde_json::to_value(value_band(&terms, &rows)).unwrap();
            assert_eq!(got, c["value_band"], "{}", c["name"]);
        }
    }
}
