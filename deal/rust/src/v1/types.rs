// SPDX-License-Identifier: Apache-2.0

//! The x-deal-v1 record types, as Go's `xdealv1` types them (`types.go`),
//! member for member with `x-deal-v1.schema.json`.
//!
//! A required member is a plain field. An optional member Go leaves out
//! when it is zero (`omitzero`) is an `Option` left out when `None`; an
//! optional list Go holds as a nil slice is an `Option<Vec<_>>`, so a
//! present empty list stays present. A member that may be null is a
//! [`Null`]: absent, null or a value. A member the schema leaves open is a
//! [`Value`]. They carry no rule: [`check`](super::check) reads a record
//! against the schema and the record checks, and [`decode`](super::decode)
//! refuses text the types would not encode back to.

use std::collections::BTreeMap;

use serde::de::Error as _;
use serde::ser::Error as _;
use serde::{Deserialize, Deserializer, Serialize, Serializer};
use serde_json::{Map, Value};

use crate::{
    ApprovalBody as V0ApprovalBody, CheckBody as V0CheckBody, Counterparty,
    IntentBody as V0IntentBody, Producer, Ref, RelRef, Terms, VerdictBody as V0VerdictBody,
};

/// A member that is present and may be null, or absent. Its default is
/// absent. It serializes as its value or `null`; an optional one is left
/// out when absent (`skip_serializing_if = "Null::is_absent"`).
#[derive(Clone, Debug, Default, PartialEq, Eq)]
pub enum Null<T> {
    /// The member is absent.
    #[default]
    Absent,
    /// The member is present and null.
    Null,
    /// The member holds a value.
    Some(T),
}

impl<T> Null<T> {
    /// Says the member is absent.
    pub fn is_absent(&self) -> bool {
        matches!(self, Null::Absent)
    }
    /// Says the member is present.
    pub fn is_present(&self) -> bool {
        !self.is_absent()
    }
    /// Says the member is present and null.
    pub fn is_null(&self) -> bool {
        matches!(self, Null::Null)
    }
    /// The value, if the member holds one.
    pub fn value(&self) -> Option<&T> {
        match self {
            Null::Some(v) => Some(v),
            _ => None,
        }
    }
}

impl<T: Serialize> Serialize for Null<T> {
    fn serialize<S: Serializer>(&self, s: S) -> Result<S::Ok, S::Error> {
        match self {
            Null::Some(v) => v.serialize(s),
            _ => s.serialize_none(),
        }
    }
}

impl<'de, T: Deserialize<'de>> Deserialize<'de> for Null<T> {
    fn deserialize<D: Deserializer<'de>>(d: D) -> Result<Null<T>, D::Error> {
        Ok(match Option::<T>::deserialize(d)? {
            Some(v) => Null::Some(v),
            None => Null::Null,
        })
    }
}

fn is_zero_i64(v: &i64) -> bool {
    *v == 0
}

fn is_false(v: &bool) -> bool {
    !*v
}

/// The x-deal-v1 block every v1 record carries (§3.1). `seq`, `prev` and
/// `agreement_ref` are a book's, `seen` a deal book's; journal records carry
/// none of them.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct Block {
    pub profile: String,
    pub canonicalization: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub deal_id: String,
    pub record_type: String,
    pub at: String,
    #[serde(default, skip_serializing_if = "is_zero_i64")]
    pub seq: i64,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub prev: Option<Ref>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub agreement_ref: Option<Ref>,
    #[serde(default, skip_serializing_if = "Null::is_absent")]
    pub seen: Null<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub refs: Option<Vec<RelRef>>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub marks: Option<Vec<String>>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub counterparty: Option<Counterparty>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub producer: Option<Producer>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub commit_alg: String,
}

/// One statement on a row (§3.3).
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatementItem {
    pub row: String,
    pub value: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub remedy: String,
}

/// A row date: a fixed time, or a number of seconds after the time of a
/// named record (rowstatus's `Date`).
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct Date {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub at: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub after: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub seconds: Option<i64>,
}

/// A remedy a row allows, and the seconds it must be made within.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct RowRemedy {
    pub id: String,
    pub within_seconds: i64,
}

/// One term row of an offer (§4.2).
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct Row {
    pub id: String,
    pub owed_by: String,
    pub owed: Value,
    pub due: Date,
    pub window_end: Date,
    #[serde(default, skip_serializing_if = "is_false")]
    pub recomputed: bool,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub remedies: Option<Vec<RowRemedy>>,
    /// What the row is about (AAC standard-history §15.1); empty when the
    /// offer states none (Go `Row.Kind`).
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub kind: String,
}

/// A record a row date hangs on: the side that writes it and its latest
/// date.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct Named {
    pub side: String,
    pub latest: String,
}

/// An offer's rows and the named records they hang on (§4.2).
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct TermsRows {
    pub rows: Vec<Row>,
    pub named: BTreeMap<String, Named>,
}

/// An adjudicator: its key, and the digest and location of its rules.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct Adjudicator {
    pub key_id: String,
    pub rules_digest: String,
    pub rules_url: String,
}

/// A file a record's author commits to and keeps (actionstate#3420). The
/// kind is an open token.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct CommittedFile {
    pub kind: String,
    pub commitment: String,
}

/// What the party that proposes a referee states about it (actionstate#668).
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct RefereeStatement {
    pub operator: String,
    pub ties: String,
    pub fee_payer: String,
    pub record_url: String,
}

/// One side's own ties to each referee.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct OwnTies {
    pub adjudicator: String,
    pub backup_adjudicator: Null<String>,
}

/// A witness, named by its verified key id, with its URL only a hint.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct Witness {
    pub key_id: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub url: String,
}

/// How to ask the offerer for evidence.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct AskAddress {
    pub url: String,
    pub digest: String,
}

/// A propose record's body: an offer or a counter-offer (§3.3). `to` and
/// `adjudicator` are required and may be null.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct ProposeBody {
    pub role: String,
    pub to: Null<String>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub counter_to: Option<Ref>,
    pub terms: Terms,
    pub pack_digest: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub pack_url: String,
    pub stated_at: String,
    pub agree_by: String,
    pub terms_rows: TermsRows,
    pub adjudicator: Null<Adjudicator>,
    pub forums: Vec<String>,
    pub witnesses: Vec<Witness>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub ask: Option<AskAddress>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub profiles: Option<Vec<String>>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub listing_digest: String,
    /// The conversation the offer belongs to (#3410).
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub conversation: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub messages: Option<Messages>,
    /// The offerer's own agreement this offer ends.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub replaces: Option<Ref>,
    /// The sharing term: who may ask for which records.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub sharing: Option<Vec<SharingEntry>>,
    #[serde(default, skip_serializing_if = "Null::is_absent")]
    pub backup_adjudicator: Null<Adjudicator>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub adjudicator_statement: Option<RefereeStatement>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub backup_adjudicator_statement: Option<RefereeStatement>,
    /// The files the author commits to (actionstate#3420).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub files: Option<Vec<CommittedFile>>,
}

/// The author's own last sent message and the last one held from the other
/// side, as record digests, each null when there is none.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct Messages {
    pub sent: Null<String>,
    pub seen: Null<String>,
}

/// The root over the deal's journal records at the agreement, with no count.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct JournalPin {
    pub root: String,
}

/// A sent_message record's body: a message sent whole, signed by its sender.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct SentMessageBody {
    pub conversation: String,
    pub previous: Null<String>,
    pub seen: Null<String>,
    pub to: Null<String>,
    pub content_commitment: String,
}

/// An approval_notice record's body (PROFILE §5): the buyer's own agreement,
/// the check of the payment, the approval that authorized it, what the check
/// was about to pay, and what the buyer's agent says of the person's
/// approval. It holds no limit.
#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct ApprovalNoticeBody {
    pub agreement: Ref,
    pub check: Ref,
    pub approval: Ref,
    pub amount_minor: i64,
    pub currency: String,
    pub says: String,
}

/// An agree record's body: an agreement, a decline or a cancellation, told
/// apart by `kind` (§3.3, §3.5).
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct AgreeBody {
    pub kind: String,
    pub offer: Ref,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub rows_digest: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub side: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub role: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub admit: Option<Ref>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub intent: Option<Ref>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub witnesses: Option<Vec<Witness>>,
    #[serde(default, skip_serializing_if = "Null::is_absent")]
    pub adjudicator: Null<Adjudicator>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub forums: Option<Vec<String>>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub counterparty_layer: Option<bool>,
    #[serde(default, skip_serializing_if = "Null::is_absent")]
    pub counterparty_key: Null<String>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub checkpoint_key: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub shelf_log_id: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub messages: Option<Messages>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub journal_pin: Option<JournalPin>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reason_commitment: String,
    #[serde(default, skip_serializing_if = "Null::is_absent")]
    pub backup_adjudicator: Null<Adjudicator>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub adjudicator_statement: Option<RefereeStatement>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub backup_adjudicator_statement: Option<RefereeStatement>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub own_ties: Option<OwnTies>,
}

impl AgreeBody {
    /// The agreement's witnesses, none when absent.
    pub fn witness_list(&self) -> &[Witness] {
        self.witnesses.as_deref().unwrap_or(&[])
    }
    /// The agreement's forums, none when absent.
    pub fn forum_list(&self) -> &[String] {
        self.forums.as_deref().unwrap_or(&[])
    }
    /// Says the counterparty runs the layer.
    pub fn layer(&self) -> bool {
        self.counterparty_layer == Some(true)
    }
}

/// The row a remedy is for and, optionally, the ruling it points at.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct RemedyFor {
    pub row: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub ruling: Option<Ref>,
}

/// A perform record's body (§3.3).
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct PerformBody {
    pub act: String,
    pub observed: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub detail_commitment: String,
    pub statements: Vec<StatementItem>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub check: Option<Ref>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub remedy_for: Option<RemedyFor>,
    /// On a return or a receipt only: the record id of the other side's
    /// return or receipt this one answers (Go `PerformBody.Answers`).
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub answers: String,
    /// The carrier's name, as the side that shipped states it.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub carrier: String,
    /// The tracking number, as the side that shipped states it.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub tracking: String,
    /// The files the author commits to (actionstate#3420).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub files: Option<Vec<CommittedFile>>,
}

/// Whether `act` is a return act, whether it is the buyer's return (else
/// the seller's receipt), and the condition it states (Go `ReturnAct`).
pub fn return_act(act: &str) -> Option<(bool, &'static str)> {
    match act {
        "return_used" => Some((true, "used")),
        "return_unused" => Some((true, "unused")),
        "return_received_used" => Some((false, "used")),
        "return_received_unused" => Some((false, "unused")),
        _ => None,
    }
}

/// A settle record's body: a payment leg, a refund or another remedy that
/// is a payment (§3.3).
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct SettleBody {
    pub leg: String,
    pub statements: Vec<StatementItem>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub check: Option<Ref>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub supersedes: Option<Ref>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub reverses: Option<Ref>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub remedy_for: Option<RemedyFor>,
    /// The rail the payment ran on: `simulated` (no money moved) or a real
    /// rail id; absent when the producer did not know (evidencebook#1185).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub rail: Option<String>,
    /// The files the author commits to (actionstate#3420).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub files: Option<Vec<CommittedFile>>,
}

/// The arrived record a statement names: a cancellation, a ruling or a dispute
/// (the other side's answer to it, evidencebook#404).
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatementNames {
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub cancellation: Option<Ref>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub ruling: Option<Ref>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub dispute: Option<Ref>,
    /// The other side's claim statement this one answers.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub claim: Option<Ref>,
    /// The other side's cancel request this one answers.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub cancel_request: Option<Ref>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub challenge_decision: Option<Ref>,
}

/// A statement record's body (§3.3).
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatementBody {
    pub statements: Vec<StatementItem>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub names: Option<StatementNames>,
    /// On a claim: how the claimant says it will reach the other side.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reached_by: String,
    /// On a claim: the date the claimant looks for an answer by.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub answer_by: String,
    /// Asks to cancel the placed order.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub cancel_request: bool,
    /// `accepted` or `refused`, only with `names.cancel_request`.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub answer: String,
    /// The commitment to an order file the buyer received, in a deal whose
    /// agreement names an adjudicator (actionstate#3185).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub order: Option<StatementOrder>,
}

/// The commitment to an order file's SHA-256.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct StatementOrder {
    pub protocol: String,
    pub commitment: String,
}

/// A dispute record's body: a dispute, a withdrawal or a challenge (§3.3).
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct DisputeBody {
    pub kind: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub row: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub statements: Option<Vec<Ref>>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub adjudicator: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub forum: String,
    /// On a dispute, as on a claim statement.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub reached_by: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub answer_by: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub ruling: Option<Ref>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub grounds_commitment: String,
}

/// The record keys of a deal's two sides.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct RulingKeys {
    pub buyer: String,
    pub seller: String,
}

/// The remedy a ruling orders.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct RulingRemedy {
    pub kind: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub amount_minor: Option<i64>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub currency: String,
    pub due: String,
}

/// The last record id of each deal book the adjudicator read, null for a
/// book it did not read.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct RulingRead {
    pub buyer: Null<String>,
    pub seller: Null<String>,
}

/// A ruling record's body (§3.3; design §8).
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct RulingBody {
    pub row: String,
    pub keys: RulingKeys,
    pub against: Null<String>,
    pub value: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub remedy: Option<RulingRemedy>,
    pub read: RulingRead,
    pub forum: String,
    pub rules_digest: String,
    pub r#final: bool,
    /// The adjudicator's stated deadline for challenging the ruling (RFC 3339
    /// UTC to the second with `Z`); absent states none.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub challenge_by: String,
    /// Read, with no rule of theirs yet (actionstate#668).
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub dispute: Option<Ref>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub stepped_in: String,
}

/// An ask record's body (§3.3).
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct AskBody {
    pub request: Ref,
    pub to: String,
    /// Of a request the holder received (`to` is holder): the entry it
    /// cites, who asked, and the asker's signature over the request digest.
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub term: Option<AskTerm>,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub asker: Option<Party>,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub signature: String,
}

/// Who may ask, or who asked: a role, or an Ed25519 key in lowercase hex.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct Party {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub role: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub key_id: String,
}

/// The entry an ask cites: a pointer only.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct AskTerm {
    pub row: String,
}

/// One entry of an offer's sharing term (actionstate#3416).
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct SharingEntry {
    pub row: String,
    pub who: Party,
    pub what: Vec<String>,
    pub until: Date,
}

/// An answer record's body (§3.3).
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct AnswerBody {
    pub request: Ref,
    pub outcome: String,
    pub answer: Ref,
}

/// A challenge_decision record's body: the adjudicator's decision on one
/// challenge of one of its rulings (PROFILE.md section 5). `replacement` is
/// present exactly when `outcome` is `replaced`.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct ChallengeDecisionBody {
    pub ruling: Ref,
    pub challenge: Ref,
    pub outcome: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub replacement: Option<Ref>,
}

/// An admit record's body: an admission decision (§3.3), with its nonce
/// (u528).
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct AdmitBody {
    pub outcome: String,
    pub tier: String,
    pub rows: Vec<String>,
    pub asks: Vec<Ref>,
    pub pack_digest: String,
    /// The SHA-256 of the JCS bytes of the counterparty's card document the
    /// decision read, or null when no card was received (absent, refused or
    /// unanswered; evidencebook#1715). Required.
    pub card_digest: Null<String>,
    pub answers: Vec<Ref>,
    pub nonce: String,
}

/// Splits `extra` members off a body object and reads the rest as v0's
/// closed body `T`; Go embeds v0's body type and adds the members.
fn split_v0<'de, D: Deserializer<'de>, T: serde::de::DeserializeOwned>(
    d: D,
    extra: &[&str],
) -> Result<(T, Map<String, Value>), D::Error> {
    let mut m = Map::<String, Value>::deserialize(d)?;
    let mut out = Map::new();
    for k in extra {
        if let Some(v) = m.remove(*k) {
            out.insert((*k).to_string(), v);
        }
    }
    let v0 = serde_json::from_value(Value::Object(m)).map_err(D::Error::custom)?;
    Ok((v0, out))
}

/// Writes v0's body with the extra members beside it.
fn join_v0<S: Serializer, T: Serialize>(
    s: S,
    v0: &T,
    extra: Vec<(&str, Option<Value>)>,
) -> Result<S::Ok, S::Error> {
    let mut m = match serde_json::to_value(v0).map_err(S::Error::custom)? {
        Value::Object(m) => m,
        _ => return Err(S::Error::custom("a v0 body is an object")),
    };
    for (k, v) in extra {
        if let Some(v) = v {
            m.insert(k.to_string(), v);
        }
    }
    Value::Object(m).serialize(s)
}

fn string_member<E: serde::de::Error>(
    m: &mut Map<String, Value>,
    k: &str,
    required: bool,
) -> Result<String, E> {
    match m.remove(k) {
        Some(Value::String(s)) => Ok(s),
        Some(_) => Err(E::custom(format!("{k} is a string"))),
        None if required => Err(E::custom(format!("missing field `{k}`"))),
        None => Ok(String::new()),
    }
}

/// The journal overlay's check: v0's body, `payment_ref` (§3.2) and its
/// nonce (u528).
#[derive(Clone, Debug, Default, PartialEq)]
pub struct CheckBody {
    pub v0: V0CheckBody,
    /// Empty when absent.
    pub payment_ref: String,
    pub nonce: String,
}

impl Serialize for CheckBody {
    fn serialize<S: Serializer>(&self, s: S) -> Result<S::Ok, S::Error> {
        let pr = (!self.payment_ref.is_empty()).then(|| Value::String(self.payment_ref.clone()));
        join_v0(
            s,
            &self.v0,
            vec![
                ("payment_ref", pr),
                ("nonce", Some(Value::String(self.nonce.clone()))),
            ],
        )
    }
}

impl<'de> Deserialize<'de> for CheckBody {
    fn deserialize<D: Deserializer<'de>>(d: D) -> Result<CheckBody, D::Error> {
        let (v0, mut m) = split_v0::<D, V0CheckBody>(d, &["payment_ref", "nonce"])?;
        Ok(CheckBody {
            v0,
            payment_ref: string_member::<D::Error>(&mut m, "payment_ref", false)?,
            nonce: string_member::<D::Error>(&mut m, "nonce", true)?,
        })
    }
}

/// The journal overlay's intent: v0's body and, on a buyer's
/// intent, `seller` (evidencebook#1031), read beside v0's closed body as a
/// verdict's `received_history` is (Go `xdealv1.IntentBody`).
#[derive(Clone, Debug, Default, PartialEq)]
pub struct IntentBody {
    pub v0: V0IntentBody,
    /// `None` when absent.
    pub seller: Option<Seller>,
}

/// The seller a buyer's book names, by commitment only (Go
/// `xdealv1.Seller`): its record key as the citing agreement's
/// `counterparty_key` names it (null with no layer), and sha256-jcs-nonce256
/// commitments of its name and, when given, its domain.
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct Seller {
    #[serde(default)]
    pub key: Null<String>,
    pub name_commitment: String,
    /// Empty when absent.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub domain_commitment: String,
}

impl Serialize for IntentBody {
    fn serialize<S: Serializer>(&self, s: S) -> Result<S::Ok, S::Error> {
        let seller = match &self.seller {
            Some(v) => Some(serde_json::to_value(v).map_err(S::Error::custom)?),
            None => None,
        };
        join_v0(s, &self.v0, vec![("seller", seller)])
    }
}

impl<'de> Deserialize<'de> for IntentBody {
    fn deserialize<D: Deserializer<'de>>(d: D) -> Result<IntentBody, D::Error> {
        let (v0, mut m) = split_v0::<D, V0IntentBody>(d, &["seller"])?;
        let seller = match m.remove("seller") {
            Some(v) => Some(serde_json::from_value(v).map_err(D::Error::custom)?),
            None => None,
        };
        Ok(IntentBody { v0, seller })
    }
}

/// The journal overlay's verdict: v0's body, `received_history` when the
/// rules checker read the counterparty's History (capsule-cli#327),
/// `rules_input` when what the checker read is kept (evidencebook#1379), and
/// a nonce (u528).
#[derive(Clone, Debug, Default, PartialEq)]
pub struct VerdictBody {
    pub v0: V0VerdictBody,
    /// `None` when absent.
    pub received_history: Option<ReceivedHistoryDigests>,
    /// The record id of the `rules_check_input` record; empty when absent.
    pub rules_input: String,
    pub nonce: String,
}

/// A verdict's `received_history`: each History document's SHA-256, in the
/// order the checker was given them, and `input_sha256`, the SHA-256 of the
/// JCS form of the checker input's `received_history` member (Go
/// `xdealv1.ReceivedHistoryDigests`).
#[derive(Clone, Debug, Default, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct ReceivedHistoryDigests {
    pub history_sha256: Vec<String>,
    pub input_sha256: String,
    /// Set exactly when the checker denied given the History and did not
    /// deny without it (capsule-cli#327 design §3, condition 1): the verdict asks over rules that
    /// keep the checker's deny. Absent when false, as Go writes it.
    #[serde(default, skip_serializing_if = "std::ops::Not::not")]
    pub alone_deny: bool,
}

impl Serialize for VerdictBody {
    fn serialize<S: Serializer>(&self, s: S) -> Result<S::Ok, S::Error> {
        let rh = match &self.received_history {
            Some(h) => Some(serde_json::to_value(h).map_err(S::Error::custom)?),
            None => None,
        };
        join_v0(
            s,
            &self.v0,
            vec![
                ("received_history", rh),
                (
                    "rules_input",
                    (!self.rules_input.is_empty()).then(|| Value::String(self.rules_input.clone())),
                ),
                ("nonce", Some(Value::String(self.nonce.clone()))),
            ],
        )
    }
}

impl<'de> Deserialize<'de> for VerdictBody {
    fn deserialize<D: Deserializer<'de>>(d: D) -> Result<VerdictBody, D::Error> {
        let (v0, mut m) =
            split_v0::<D, V0VerdictBody>(d, &["received_history", "rules_input", "nonce"])?;
        let received_history = match m.remove("received_history") {
            Some(v) => Some(serde_json::from_value(v).map_err(D::Error::custom)?),
            None => None,
        };
        Ok(VerdictBody {
            v0,
            received_history,
            rules_input: string_member::<D::Error>(&mut m, "rules_input", false)?,
            nonce: string_member::<D::Error>(&mut m, "nonce", true)?,
        })
    }
}

/// The journal overlay's approval: v0's body and a nonce (u528).
#[derive(Clone, Debug, Default, PartialEq)]
pub struct ApprovalBody {
    pub v0: V0ApprovalBody,
    pub nonce: String,
}

impl Serialize for ApprovalBody {
    fn serialize<S: Serializer>(&self, s: S) -> Result<S::Ok, S::Error> {
        join_v0(
            s,
            &self.v0,
            vec![("nonce", Some(Value::String(self.nonce.clone())))],
        )
    }
}

impl<'de> Deserialize<'de> for ApprovalBody {
    fn deserialize<D: Deserializer<'de>>(d: D) -> Result<ApprovalBody, D::Error> {
        let (v0, mut m) = split_v0::<D, V0ApprovalBody>(d, &["nonce"])?;
        Ok(ApprovalBody {
            v0,
            nonce: string_member::<D::Error>(&mut m, "nonce", true)?,
        })
    }
}

/// Reads a list Go may write as `null` (a nil slice) as an empty list.
pub(crate) fn null_as_empty<'de, D: Deserializer<'de>, T: Deserialize<'de>>(
    d: D,
) -> Result<Vec<T>, D::Error> {
    Ok(Option::<Vec<T>>::deserialize(d)?.unwrap_or_default())
}
