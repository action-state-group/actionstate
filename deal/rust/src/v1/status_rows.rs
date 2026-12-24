// SPDX-License-Identifier: Apache-2.0

//! The two books projected onto one rowstatus input per agreed row (design
//! §6.1), as Go's `xdealv1.RowInputs` does (`status_rows.go`).

use std::collections::BTreeMap;

use serde::{Deserialize, Serialize};

use super::check::record_digest;
use super::names::*;
use super::record::{Body, Record};
use super::types::*;
use crate::row_status::{self, Input, Named as RsNamed};
use crate::Error;

/// A deal-book or case-book record and its record time, none while it has
/// none.
#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct TimedRecord {
    pub record: Record,
    #[serde(default)]
    pub record_id: String,
    #[serde(default)]
    pub time: Option<String>,
}

/// What the row inputs are built from (design §6.1): the offer whose
/// terms_rows the deal agreed, the holder's deal book, the counted prefix
/// of the counterparty's, and the adjudicator's case book, each in book
/// order; the rows whose case book forked with different first final
/// rulings; and the recomputed rows' check results by row id.
#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct RowBooks {
    pub offer: Record,
    #[serde(default, deserialize_with = "null_as_empty")]
    pub own: Vec<TimedRecord>,
    #[serde(default, deserialize_with = "null_as_empty")]
    pub counterpart: Vec<TimedRecord>,
    #[serde(default, deserialize_with = "null_as_empty")]
    pub case_book: Vec<TimedRecord>,
    #[serde(default, skip_serializing_if = "Vec::is_empty")]
    pub conflicting_final_rulings: Vec<String>,
    #[serde(default, skip_serializing_if = "BTreeMap::is_empty")]
    pub checks: BTreeMap<String, String>,
}

/// Which book a record a row input read is in, and where.
#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord, Hash)]
pub(crate) struct RecRef {
    pub(crate) book: BookKind,
    pub(crate) i: usize,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord, Hash)]
pub(crate) enum BookKind {
    Own,
    Counterpart,
    Case,
}

/// For one row's input, the record each element came from, in the input's
/// order; named maps a name to the first marked record, when one is.
#[derive(Clone, Debug, Default)]
pub(crate) struct RowSources {
    pub(crate) statements: Vec<RecRef>,
    pub(crate) disputes: Vec<RecRef>,
    pub(crate) withdrawals: Vec<RecRef>,
    pub(crate) rulings: Vec<RecRef>,
    pub(crate) remedies: Vec<RecRef>,
    pub(crate) named: BTreeMap<String, RecRef>,
    /// Each ruling's challenge_by ("" for none) and the challenge records that
    /// name it by record digest, in the order of `rulings` (SH §16.1).
    pub(crate) ruling_challenge_by: Vec<String>,
    pub(crate) ruling_challenges: Vec<Vec<RecRef>>,
    /// The adjudicator's challenge decisions (PROFILE.md section 5), in the
    /// order of `rulings`: the decision on each of a ruling's challenges, the
    /// one that replaced the ruling and the one that put it in place.
    pub(crate) decided: Vec<Vec<Option<RecRef>>>,
    pub(crate) replaced: Vec<Option<RecRef>>,
    pub(crate) replaces: Vec<Option<RecRef>>,
    /// For each of `disputes`, in the same order, the records that answer it
    /// (SH §17.1): see `answers_to`.
    pub(crate) dispute_answers: Vec<Vec<RecRef>>,
}

/// Projects the two books onto one rowstatus input per agreed row, as of
/// `at` (Go `RowInputs`).
pub fn row_inputs(b: &RowBooks, at: &str) -> Result<Vec<Input>, Error> {
    let (mut ins, mut srcs) = row_inputs_with(b, at)?;
    for (input, src) in ins.iter_mut().zip(srcs.iter_mut()) {
        rulings_at(input, src, |r| time_in(b, r), at);
    }
    Ok(ins)
}

/// The challenge records, in the order of the buyer's book then the seller's,
/// each in book order, that name the ruling with record digest `id` (SH
/// §16.1; a challenge is a dispute record of a party's book).
fn challenges_to<'a>(
    id: &str,
    book: &impl Fn(&str) -> (&'a [TimedRecord], BookKind),
) -> Vec<RecRef> {
    let mut out = Vec::new();
    for side in [ROLE_BUYER, ROLE_SELLER] {
        let (recs, kind) = book(side);
        for (i, r) in recs.iter().enumerate() {
            if let Body::Dispute(d) = &r.record.body {
                if d.kind == KIND_CHALLENGE && d.ruling.as_ref().is_some_and(|f| f.digest == id) {
                    out.push(RecRef { book: kind, i });
                }
            }
        }
    }
    out
}

/// A case book's challenge decisions of one deal: by challenge digest the
/// (ruling digest, record) of the first decision on it, and by ruling digest
/// the decision that first replaced it and the one that put it in place (Go
/// `decisionsOf`).
#[derive(Default)]
struct CaseDecisions {
    by_challenge: BTreeMap<String, (String, RecRef)>,
    replaced: BTreeMap<String, RecRef>,
    replaces: BTreeMap<String, RecRef>,
}

fn decisions_of(case_book: &[TimedRecord], deal_id: &str) -> CaseDecisions {
    let mut out = CaseDecisions::default();
    for (i, r) in case_book.iter().enumerate() {
        let Body::ChallengeDecision(d) = &r.record.body else {
            continue;
        };
        if r.record.block.deal_id != deal_id || out.by_challenge.contains_key(&d.challenge.digest) {
            continue;
        }
        let rf = RecRef {
            book: BookKind::Case,
            i,
        };
        out.by_challenge
            .insert(d.challenge.digest.clone(), (d.ruling.digest.clone(), rf));
        if let Some(new) = &d.replacement {
            if d.outcome == "replaced" && !out.replaced.contains_key(&d.ruling.digest) {
                out.replaced.insert(d.ruling.digest.clone(), rf);
                out.replaces.insert(new.digest.clone(), rf);
            }
        }
    }
    out
}

/// `input` and `src` with the rulings that do not stand at `at` left out: one
/// a decision made by then replaced, and a replacement whose decision is not
/// made by then (Go `rulingsAt`).
pub(crate) fn rulings_at(
    input: &mut Input,
    src: &mut RowSources,
    time: impl Fn(RecRef) -> Option<String>,
    at: &str,
) {
    let made = |r: Option<RecRef>| r.and_then(&time).is_some_and(|t| t.as_str() <= at);
    let keep: Vec<bool> = (0..src.rulings.len())
        .map(|k| !(made(src.replaced[k]) || (src.replaces[k].is_some() && !made(src.replaces[k]))))
        .collect();
    fn filter<T>(v: &mut Vec<T>, keep: &[bool]) {
        let mut k = keep.iter();
        v.retain(|_| *k.next().unwrap_or(&true));
    }
    filter(&mut input.rulings, &keep);
    filter(&mut src.rulings, &keep);
    filter(&mut src.ruling_challenge_by, &keep);
    filter(&mut src.ruling_challenges, &keep);
    filter(&mut src.decided, &keep);
    filter(&mut src.replaced, &keep);
    filter(&mut src.replaces, &keep);
}

/// The record time of a record the row inputs read from `b`.
pub(crate) fn time_in(b: &RowBooks, r: RecRef) -> Option<String> {
    let book = match r.book {
        BookKind::Own => &b.own,
        BookKind::Counterpart => &b.counterpart,
        BookKind::Case => &b.case_book,
    };
    book[r.i].time.clone()
}

/// The records that are a valid answer to the dispute of `side` with record
/// digest `id` on `row` (SH §17.1): a statement record of the other side whose
/// `names.dispute` is `id`, with at least one statement, each on `row`. They
/// come in the buyer's book then the seller's, each in book order. A dispute
/// is matched by its record digest, so two disputes on one row never share an
/// answer.
fn answers_to<'a>(
    id: &str,
    row: &str,
    side: &str,
    book: &impl Fn(&str) -> (&'a [TimedRecord], BookKind),
) -> Vec<RecRef> {
    let mut out = Vec::new();
    for other in [ROLE_BUYER, ROLE_SELLER] {
        if other == side {
            continue;
        }
        let (recs, kind) = book(other);
        for (i, r) in recs.iter().enumerate() {
            if let Body::Statement(b) = &r.record.body {
                let names_it = b
                    .names
                    .as_ref()
                    .and_then(|n| n.dispute.as_ref())
                    .is_some_and(|f| f.digest == id);
                if names_it
                    && !b.statements.is_empty()
                    && b.statements.iter().all(|it| it.row == row)
                {
                    out.push(RecRef { book: kind, i });
                }
            }
        }
    }
    out
}

fn bad(m: String) -> Error {
    Error::Invalid(format!("xdealv1: row inputs: {m}"))
}

pub(crate) fn statement_items(r: &Record) -> &[StatementItem] {
    match &r.body {
        Body::Perform(b) => &b.statements,
        Body::Settle(b) => &b.statements,
        Body::Statement(b) => &b.statements,
        _ => &[],
    }
}

fn row_items<'a>(r: &'a Record, row: &str) -> Vec<&'a StatementItem> {
    statement_items(r)
        .iter()
        .filter(|it| it.row == row)
        .collect()
}

fn project_date(d: &Date) -> row_status::Date {
    row_status::Date {
        at: (!d.at.is_empty()).then(|| d.at.clone()),
        after: d.after.clone(),
        seconds: d.seconds.unwrap_or(0),
    }
}

pub(crate) fn row_inputs_with(
    b: &RowBooks,
    at: &str,
) -> Result<(Vec<Input>, Vec<RowSources>), Error> {
    let Some(of) = b.offer.propose() else {
        return Err(bad(format!(
            "the offer is a {} record",
            b.offer.block.record_type
        )));
    };
    let Some(first) = b.own.first() else {
        return Err(bad("the holder's book is empty".into()));
    };
    let own = match first.record.agree() {
        Some(a) if a.kind == KIND_AGREEMENT => a,
        _ => {
            return Err(bad(
                "the holder's book does not open with its agreement".into()
            ))
        }
    };
    let own_role = own.role.as_str();
    let other_role = if own_role == ROLE_BUYER {
        ROLE_SELLER
    } else {
        ROLE_BUYER
    };
    // Go's map {own role: own book, other role: counterpart}: a role that
    // is neither reads no book.
    let book = |role: &str| -> (&[TimedRecord], BookKind) {
        if role == own_role {
            (&b.own, BookKind::Own)
        } else if role == other_role {
            (&b.counterpart, BookKind::Counterpart)
        } else {
            (&[], BookKind::Counterpart)
        }
    };
    let tr = &of.terms_rows;

    let mut named = BTreeMap::new();
    let mut named_src = BTreeMap::new();
    for (name, n) in &tr.named {
        let mut t = None;
        let (recs, kind) = book(&n.side);
        for (i, r) in recs.iter().enumerate() {
            if r.record
                .block
                .marks
                .as_ref()
                .is_some_and(|m| m.contains(name))
            {
                t = r.time.clone();
                named_src.insert(name.clone(), RecRef { book: kind, i });
                break;
            }
        }
        named.insert(
            name.clone(),
            RsNamed {
                time: t,
                latest: n.latest.clone(),
            },
        );
    }

    let mut rulings: Vec<(usize, &RulingBody, &TimedRecord)> = Vec::new();
    if own.adjudicator.value().is_some() {
        for (i, r) in b.case_book.iter().enumerate() {
            if r.record.block.record_type == TYPE_RULING
                && r.record.block.deal_id == b.offer.block.deal_id
            {
                if let Body::Ruling(rb) = &r.record.body {
                    rulings.push((i, rb, r));
                }
            }
        }
    }

    for id in b.checks.keys() {
        if !tr.rows.iter().any(|r| &r.id == id) {
            return Err(bad(format!(
                "a check given for row {id:?}, which the terms do not have"
            )));
        }
    }
    let mut out = Vec::new();
    let mut srcs = Vec::new();
    let decisions = decisions_of(&b.case_book, &b.offer.block.deal_id);
    for row in &tr.rows {
        let mut src = RowSources {
            named: named_src.clone(),
            ..Default::default()
        };
        let mut input = Input {
            at: at.into(),
            parties: vec![ROLE_BUYER.into(), ROLE_SELLER.into()],
            row: row_status::Row {
                id: row.id.clone(),
                owed_by: row.owed_by.clone(),
                due: project_date(&row.due),
                window_end: project_date(&row.window_end),
                recomputed: row.recomputed,
            },
            named: named.clone(),
            no_concession: false,
            statements: Vec::new(),
            check: String::new(),
            disputes: Vec::new(),
            withdrawals: Vec::new(),
            rulings: Vec::new(),
            conflicting_final_rulings: b.conflicting_final_rulings.contains(&row.id),
            remedies: Vec::new(),
        };
        if let Some(c) = b.checks.get(&row.id) {
            if !row.recomputed {
                return Err(bad(format!(
                    "a check given for row {:?}, which is not recomputed",
                    row.id
                )));
            }
            input.check = c.clone();
        }
        for side in [ROLE_BUYER, ROLE_SELLER] {
            let (recs, kind) = book(side);
            for (i, r) in recs.iter().enumerate() {
                let rf = RecRef { book: kind, i };
                for it in statement_items(&r.record) {
                    if it.row == row.id {
                        input.statements.push(row_status::Statement {
                            side: side.into(),
                            value: it.value.clone(),
                            time: r.time.clone(),
                        });
                        src.statements.push(rf);
                    }
                }
                if let Body::Dispute(d) = &r.record.body {
                    if d.row == row.id {
                        if d.kind == KIND_DISPUTE {
                            input.disputes.push(row_status::Dispute {
                                side: side.into(),
                                time: r.time.clone(),
                                seen_in_time: false,
                            });
                            src.disputes.push(rf);
                            src.dispute_answers.push(answers_to(
                                &record_digest(&r.record)?,
                                &row.id,
                                side,
                                &book,
                            ));
                        } else if d.kind == KIND_WITHDRAWAL {
                            input.withdrawals.push(row_status::Withdrawal {
                                side: side.into(),
                                time: r.time.clone(),
                            });
                            src.withdrawals.push(rf);
                        }
                    }
                }
            }
        }
        let mut effective: Option<&RulingBody> = None;
        for (i, rb, r) in &rulings {
            if rb.row != row.id {
                continue;
            }
            input.rulings.push(row_status::Ruling {
                r#final: rb.r#final,
                value: rb.value.clone(),
                time: r.time.clone(),
                remedy_due: rb.remedy.as_ref().map(|m| m.due.clone()),
            });
            src.rulings.push(RecRef {
                book: BookKind::Case,
                i: *i,
            });
            src.ruling_challenge_by.push(rb.challenge_by.clone());
            let rd = record_digest(&r.record)?;
            let challenges = challenges_to(&rd, &book);
            let mut decided = Vec::new();
            for c in &challenges {
                let mut x = None;
                if !decisions.by_challenge.is_empty() {
                    let side = if book(ROLE_BUYER).1 == c.book {
                        ROLE_BUYER
                    } else {
                        ROLE_SELLER
                    };
                    let cd = record_digest(&book(side).0[c.i].record)?;
                    x = decisions
                        .by_challenge
                        .get(&cd)
                        .filter(|(ruling, _)| *ruling == rd)
                        .map(|(_, rf)| *rf);
                }
                decided.push(x);
            }
            src.ruling_challenges.push(challenges);
            src.decided.push(decided);
            src.replaced.push(decisions.replaced.get(&rd).copied());
            src.replaces.push(decisions.replaces.get(&rd).copied());
            // The ruling that applies: the first final one, moved on by each
            // replacement.
            if rb.r#final
                && !input.conflicting_final_rulings
                && !decisions.replaced.contains_key(&rd)
                && (effective.is_none() || decisions.replaces.contains_key(&rd))
            {
                effective = Some(rb);
            }
        }
        if let Some(eff) = effective {
            if let (Some(against), Some(remedy)) = (eff.against.value(), &eff.remedy) {
                let (recs, kind) = book(against);
                for (i, r) in recs.iter().enumerate() {
                    if let Body::Perform(p) = &r.record.body {
                        if p.remedy_for.as_ref().is_some_and(|f| f.row == row.id)
                            && p.act == remedy.kind
                        {
                            input.remedies.push(row_status::Remedy {
                                time: r.time.clone(),
                            });
                            src.remedies.push(RecRef { book: kind, i });
                        }
                    }
                }
            }
        }
        seen_in_time(&mut input, &b.own, &b.counterpart, own_role, &row.id)?;
        out.push(input);
        srcs.push(src);
    }
    Ok((out, srcs))
}

/// Sets each dispute's seen_in_time (design §6.2), as Go's `seenInTime`.
fn seen_in_time(
    input: &mut Input,
    own: &[TimedRecord],
    counterpart: &[TimedRecord],
    own_role: &str,
    row_id: &str,
) -> Result<(), Error> {
    if input.disputes.is_empty() {
        return Ok(());
    }
    let mut plain = input.clone();
    plain.disputes.clear();
    plain.withdrawals.clear();
    plain.rulings.clear();
    plain.remedies.clear();
    let res = row_status::compute(&plain).map_err(|e| Error::Invalid(e.to_string()))?;
    if res.window_end.is_empty() {
        return Ok(());
    }
    let end = res.window_end;
    let other_role = if own_role == ROLE_BUYER {
        ROLE_SELLER
    } else {
        ROLE_BUYER
    };
    let books = |role: &str| -> &[TimedRecord] {
        if role == own_role {
            own
        } else if role == other_role {
            counterpart
        } else {
            &[]
        }
    };
    for d in input.disputes.iter_mut() {
        let other = if d.side == ROLE_BUYER {
            ROLE_SELLER
        } else {
            ROLE_BUYER
        };
        let mut standing: Option<usize> = None;
        let mut floor: Option<&String> = None;
        for (j, r) in books(other).iter().enumerate() {
            if row_items(&r.record, row_id).is_empty() {
                continue;
            }
            let late = match &r.time {
                Some(t) => *t > end,
                None => floor.is_some_and(|f| *f > end),
            };
            if !late {
                standing = Some(j);
            }
            if let Some(t) = &r.time {
                if floor.is_none_or(|f| t > f) {
                    floor = Some(t);
                }
            }
        }
        let Some(standing) = standing else {
            continue;
        };
        let ids: BTreeMap<&str, usize> = books(other)
            .iter()
            .enumerate()
            .map(|(j, r)| (r.record_id.as_str(), j))
            .collect();
        for r in books(&d.side) {
            let (Some(s), Some(t)) = (r.record.block.seen.value(), &r.time) else {
                continue;
            };
            if *t > end {
                continue;
            }
            if ids.get(s.as_str()).is_some_and(|&j| j >= standing) {
                d.seen_in_time = true;
                break;
            }
        }
    }
    Ok(())
}
