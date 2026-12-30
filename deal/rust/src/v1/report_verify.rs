//! A sealed v1 report read against its deal's first record (Go
//! `VerifyReport`, design §9 "Verifying a report").

use serde_json::Value;
use sha2::{Digest as _, Sha256};

use super::book::verify_book;
use super::book_links::{NOT_COUNTED_AFTER, NOT_COUNTED_AGREEMENT, NOT_COUNTED_PREV};
use super::check::{check_text, stage_err};
use super::names::*;
use super::report::{Report, CONFLICT_FIRST_RECEIVED, CONFLICT_NAMED};
use super::sent::{pair, verify_capsule};
use super::status_rows::backup_named;
use crate::names::{AUDIENCE_AUDIT, AUDIENCE_DISPUTE, REPORT_ACTION_ID, REPORT_TYPE};
use crate::Error;
use capsule_evidence_store::canonical::jcs;

/// A sealed report read against its deal's first record (Go `StageReport`).
pub const STAGE_REPORT: &str = "report";

fn bad(m: String) -> Error {
    stage_err(STAGE_REPORT, m)
}

/// A sealed report as it travels (Go `ReportPair`): the report Capsule with
/// its signature and key_id, and the payload as its agent_input, the form of
/// a sent pair.
pub fn report_pair(capsule: &[u8], envelope: &[u8], payload: &[u8]) -> Result<Vec<u8>, Error> {
    pair(capsule, envelope, payload)
}

/// What a verified report shows (Go `ReportRead`): the report, its Capsule
/// id and the key that signed it, the key that signed its deal's first
/// record.
#[derive(Clone, Debug, PartialEq)]
pub struct ReportRead {
    pub report: Report,
    pub capsule_id: String,
    pub key_id: String,
    /// The ids, rising, of the records a bundle carries whose book's
    /// agreement it does not carry: their agreement_ref was not checked.
    pub agreement_unchecked: Vec<String>,
}

/// Checks a sealed v1 report against its deal's first record (Go
/// `VerifyReport`): `first` is the book pair of the record at seq 1 of the
/// holder's deal book. The report Capsule verifies under its key_id, is a
/// report Capsule and commits its payload; the payload is a `deal_report`
/// of x-deal-v1 that reads as [`Report`] and would encode to the same bytes,
/// with none of the values [`build_report`](super::build_report) never
/// writes; each row's ruling is against buyer, seller or null; the first
/// record is the agreement at seq 1 of the report's deal, in the log the
/// report rests on; and the report is signed by the key that signed it.
pub fn verify_report(report: &[u8], first: &[u8]) -> Result<ReportRead, Error> {
    check_text(report)?;
    let p: Value = serde_json::from_slice(report)
        .map_err(|e| bad(format!("not a report pair {{record, agent_input}}: {e}")))?;
    super::exact::exact_object(&p, &super::exact::SENT_PAIR, false, "the pair")
        .map_err(|e| bad(format!("not a report pair {{record, agent_input}}: {e}")))?;
    let ok_shape = p.as_object().is_some_and(|o| {
        o.get("record").is_some_and(Value::is_object) && o.contains_key("agent_input")
    });
    if !ok_shape {
        return Err(bad("not a report pair {record, agent_input}".into()));
    }
    let record = p["record"].as_object().cloned().unwrap_or_default();
    let (capsule, _, capsule_id, key_id) =
        verify_capsule(STAGE_REPORT, &record, p.get("public_key"))?;
    let action_id = capsule
        .get("action_id")
        .and_then(Value::as_str)
        .unwrap_or("");
    let action_type = capsule
        .get("action_type")
        .and_then(Value::as_str)
        .unwrap_or("");
    if action_id != REPORT_ACTION_ID || action_type != "fyi" {
        return Err(bad(format!(
            "not a report Capsule: action_id {action_id:?}, action_type {action_type:?}"
        )));
    }
    let payload = jcs(&p["agent_input"]).map_err(|e| bad(format!("the payload: {e}")))?;
    let attestation = capsule.get("model_attestation"); // vocabulary-gate: AAC capsule member
    let committed = attestation
        .and_then(|a| a.pointer("/compute_attestation/agent_input_digest"))
        .and_then(Value::as_str);
    if committed != Some(hex::encode(Sha256::digest(&payload)).as_str()) {
        return Err(bad(
            "the payload is not the one the Capsule commits (agent_input_digest)".into(),
        ));
    }
    let r = read_report(&payload)?;
    if r.r#type != REPORT_TYPE || r.profile != PROFILE {
        return Err(bad(format!("not a deal_report of {PROFILE}")));
    }
    // Whether the deal names a backup adjudicator is read from its agreement,
    // verified below; a first record that does not verify is refused there.
    let backup = verify_book(first).is_ok_and(|b| backup_named(&b.record));
    for row in &r.rows {
        // With a backup named no ruling counts, so no row is ruled, with a
        // ruling line or without one.
        if backup && row.status == "ruled" {
            return Err(bad(format!(
                "row {:?}: a ruled row with a backup adjudicator named: this version cannot tell which ruling counts",
                row.id
            )));
        }
        if let Some(ru) = &row.ruling {
            // A final ruling only on a ruled row; a provisional one (final
            // false) only on a row that is not, always with its record digest
            // (evidencebook#2550), which a final ruling from before may lack.
            // With a backup named a ruling marked final shows on a row that
            // is not ruled, stated provisional.
            let ruled = row.status == "ruled";
            if backup && ru.r#final && ru.finality.as_deref() != Some("provisional") {
                return Err(bad(format!(
                    "row {:?}: ruling.finality is {:?} with a backup adjudicator named, not \"provisional\": this version cannot tell which ruling counts",
                    row.id, ru.finality
                )));
            }
            if ru.r#final && !ruled && !backup {
                return Err(bad(format!(
                    "row {:?}: a final ruling on a row whose status is {:?}, not \"ruled\"",
                    row.id, row.status
                )));
            }
            if !ru.r#final && ruled {
                return Err(bad(format!(
                    "row {:?}: a ruled row's ruling is not final",
                    row.id
                )));
            }
            if !ru.r#final && ru.digest.is_none() {
                return Err(bad(format!(
                    "row {:?}: a provisional ruling has no digest",
                    row.id
                )));
            }
            // The finality is the producer's finding, which a reader cannot
            // recompute; refused only where impossible (evidencebook#2593).
            match ru.finality.as_deref() {
                None | Some("provisional") => {}
                Some("final") if ru.r#final => {}
                Some("final") => {
                    return Err(bad(format!(
                        "row {:?}: ruling.finality is \"final\" on a ruling that is not final",
                        row.id
                    )));
                }
                Some(f) => {
                    return Err(bad(format!(
                        "row {:?}: ruling.finality is {f:?}, not \"final\", \"provisional\" or absent",
                        row.id
                    )));
                }
            }
            if let Some(d) = &ru.digest {
                if d.len() != 64 || !d.bytes().all(|c| matches!(c, b'0'..=b'9' | b'a'..=b'f')) {
                    return Err(bad(format!(
                        "row {:?}: ruling.digest {d:?} is not 64 lowercase hex",
                        row.id
                    )));
                }
            }
        }
        if let Some(a) = row.ruling.as_ref().and_then(|ru| ru.against.as_deref()) {
            if a != ROLE_BUYER && a != ROLE_SELLER {
                return Err(bad(format!(
                    "row {:?}: a ruling is against buyer, seller or null, not {a:?}",
                    row.id
                )));
            }
        }
    }
    if r.readiness.is_some() != (r.audience == AUDIENCE_DISPUTE) {
        return Err(bad(
            "a dispute report, and only it, has a readiness member".into()
        ));
    }
    if r.audience == AUDIENCE_AUDIT {
        audit_withholds(&r).map_err(bad)?;
    }
    conflict_check(&r).map_err(bad)?;
    not_counted_check(&r).map_err(bad)?;
    let b = verify_book(first)?;
    let agreement = b.record.agree().is_some_and(|a| a.kind == KIND_AGREEMENT);
    if !agreement || b.seq != 1 {
        return Err(bad(
            "the first record is not the agreement at seq 1 of a deal book".into(),
        ));
    }
    if b.record.block.deal_id != r.deal_id || b.log_id != r.rests_on.own.log_id {
        return Err(bad(
            "the first record is not of the book the report rests on".into(),
        ));
    }
    if key_id != b.key_id {
        return Err(bad(
            "the report is signed by another key than its deal's first record".into(),
        ));
    }
    Ok(ReportRead {
        agreement_unchecked: Vec::new(),
        report: r,
        capsule_id,
        key_id,
    })
}

/// The payload read as [`Report`] (Go `strictUnmarshal`, `sameRecord` and
/// `reportNulls`): a member the type does not name, a value of another
/// kind, a null where the type holds a value, a list or an object, and text
/// that would encode to other bytes are refused. So are what the Go round
/// trip keeps but `BuildReport` never writes: an owed that is not an
/// object, and a relied_on record whose witnessed is not whether it has a
/// time.
fn read_report(payload: &[u8]) -> Result<Report, Error> {
    let not_a_report = |e: String| bad(format!("the payload does not read as a report: {e}"));
    let doc: Value = serde_json::from_slice(payload).map_err(|e| not_a_report(e.to_string()))?;
    let r: Report = serde_json::from_value(doc.clone()).map_err(|e| not_a_report(e.to_string()))?;
    let back = serde_json::to_value(&r).map_err(|e| not_a_report(e.to_string()))?;
    if jcs(&back).map_err(|e| not_a_report(e.to_string()))? != payload {
        return Err(not_a_report(
            "the record's text does not read as its type: it would encode to other bytes".into(),
        ));
    }
    for row in &r.rows {
        if !row.owed.is_object() {
            return Err(not_a_report(format!(
                "row {:?}: owed is not an object",
                row.id
            )));
        }
        for src in &row.relied_on {
            if src.witnessed != src.time.is_some() {
                return Err(not_a_report(format!(
                    "row {:?}: relied_on {:?} is witnessed exactly when it has a time",
                    row.id, src.record
                )));
            }
        }
    }
    Ok(r)
}

/// Refuses an audit copy's report that carries witness evidence
/// (evidencebook#1058, u219): a witness, a relied_on record's witnessed
/// time, or a referee (Go `auditWithholds`).
fn audit_withholds(r: &Report) -> Result<(), String> {
    if !r.referee.is_empty() {
        return Err("an audit copy names no referee".into());
    }
    if !r.rests_on.witnesses.is_empty() {
        return Err("an audit copy names no witnesses".into());
    }
    for row in &r.rows {
        for src in &row.relied_on {
            if src.time.is_some() || src.witnessed {
                return Err(format!(
                    "an audit copy gives no witnessed time: row {:?}, relied_on {}",
                    row.id, src.record
                ));
            }
        }
    }
    Ok(())
}

/// Refuses a conflict member that contradicts the report (Go `conflictCheck`):
/// a basis other than the two named, an agreement named when nothing counts
/// or left out when something does, an empty or unordered others list, an
/// other agreement in the counted log, a record id that is not one, or one
/// repeated.
fn conflict_check(r: &Report) -> Result<(), String> {
    let Some(cp) = r.rests_on.counterparty.as_ref() else {
        return Ok(());
    };
    let Some(c) = cp.conflict.as_ref() else {
        return Ok(());
    };
    if c.basis != CONFLICT_FIRST_RECEIVED && c.basis != CONFLICT_NAMED {
        return Err(format!(
            "conflict.basis is {:?}, not {CONFLICT_FIRST_RECEIVED:?} or {CONFLICT_NAMED:?}",
            c.basis
        ));
    }
    if (cp.counted > 0) != !c.agreement.is_empty() {
        return Err(
            "conflict.agreement is named exactly when the counterparty book counts a record".into(),
        );
    }
    if !c.agreement.is_empty() && !is_record_id(&c.agreement) {
        return Err(format!(
            "conflict.agreement {:?} is not a record id",
            c.agreement
        ));
    }
    if c.others.is_empty() {
        return Err("conflict.others is empty".into());
    }
    let mut seen: Vec<&str> = Vec::new();
    if !c.agreement.is_empty() {
        seen.push(&c.agreement);
    }
    for (i, o) in c.others.iter().enumerate() {
        if o.log_id.is_empty() || o.log_id == cp.log_id {
            return Err(format!(
                "conflict.others[{i}].log_id {:?} is empty or the counted log",
                o.log_id
            ));
        }
        if i > 0 && o.log_id <= c.others[i - 1].log_id {
            return Err("conflict.others is not in rising log id order".into());
        }
        if !is_record_id(&o.record_id) {
            return Err(format!(
                "conflict.others[{i}].record_id {:?} is not a record id",
                o.record_id
            ));
        }
        if seen.contains(&o.record_id.as_str()) {
            return Err(format!(
                "conflict.others[{i}].record_id repeats another agreement"
            ));
        }
        seen.push(&o.record_id);
    }
    Ok(())
}

/// Refuses a `not_counted` member `build_report` never writes.
fn not_counted_check(r: &Report) -> Result<(), String> {
    for (i, n) in r.not_counted.iter().enumerate() {
        if !is_record_id(&n.record_id) || i > 0 && n.record_id <= r.not_counted[i - 1].record_id {
            return Err("not_counted is not record ids in rising order".into());
        }
        if ![NOT_COUNTED_PREV, NOT_COUNTED_AGREEMENT, NOT_COUNTED_AFTER].contains(&n.why.as_str()) {
            return Err(format!("not_counted[{i}].why is not one of the reasons"));
        }
    }
    for row in &r.rows {
        for src in &row.relied_on {
            if r.not_counted.iter().any(|n| n.record_id == src.record) {
                return Err(format!(
                    "row {:?}: relied_on {:?} is in not_counted",
                    row.id, src.record
                ));
            }
        }
    }
    Ok(())
}

/// Whether `s` is a record id: 64 lowercase hex characters.
fn is_record_id(s: &str) -> bool {
    s.len() == 64
        && s.bytes()
            .all(|b| b.is_ascii_digit() || (b'a'..=b'f').contains(&b))
}
