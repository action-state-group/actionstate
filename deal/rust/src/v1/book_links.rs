// SPDX-License-Identifier: Apache-2.0

//! What a book record past seq 1 names of its own book (Go `book_links.go`):
//! `prev`, the record digest of the record its header cites, and, in a deal
//! book, `agreement_ref`, the record digest of the agreement the book opens
//! with (PROFILE.md "The block"). Every reader that has the named record
//! holds the record to them.

use std::collections::{BTreeMap, BTreeSet};

#[cfg(feature = "shelf")]
use capsule_evidence_store::shelf::HeldRecord;

#[cfg(feature = "shelf")]
use super::book::verify_book;
use super::book::BookRead;
#[cfg(feature = "shelf")]
use super::report::ReportNotCounted;

/// Whether `b`'s prev is the record digest of `p`, the record its header
/// cites.
pub(super) fn names_prev(p: &BookRead, b: &BookRead) -> bool {
    b.record
        .block
        .prev
        .as_ref()
        .is_some_and(|r| r.digest == p.digest)
}

/// Whether `b`'s agreement_ref is `agreement`. A case book's records carry
/// none.
pub(super) fn names_agreement(b: &BookRead, agreement: &str) -> bool {
    b.record
        .block
        .agreement_ref
        .as_ref()
        .is_none_or(|r| r.digest == agreement)
}

/// Whether `b` is the record after `p` in `p`'s book.
#[cfg(feature = "shelf")]
pub(super) fn follows(p: &BookRead, b: &BookRead) -> bool {
    if b.prev != p.record_id || !names_prev(p, b) {
        return false;
    }
    let agreement = match &p.record.block.agreement_ref {
        Some(r) if p.seq > 1 => &r.digest,
        _ => &p.digest,
    };
    names_agreement(b, agreement)
}

/// Removes the records that are not the record after the one they cite, where
/// `reads` (by record id) holds that one.
#[cfg(feature = "shelf")]
pub(super) fn drop_unlinked(reads: &mut BTreeMap<String, BookRead>) {
    let drop: Vec<String> = reads
        .iter()
        .filter(|(_, b)| b.seq > 1 && reads.get(&b.prev).is_some_and(|p| !follows(p, b)))
        .map(|(id, _)| id.clone())
        .collect();
    for id in drop {
        reads.remove(&id);
    }
}

/// Why a received record of the other side's book is kept and not counted.
pub(super) const NOT_COUNTED_PREV: &str = "kept, but not counted: this record does not follow the record before it in the other side's book; keep the file, and if there is a dispute, show it to the referee";
pub(super) const NOT_COUNTED_AFTER: &str = "kept, but not counted: it follows a record in the other side's book that is itself not counted; keep the file, and if there is a dispute, show it to the referee";
pub(super) const NOT_COUNTED_AGREEMENT: &str = "kept, but not counted: this record names a different agreement, not this deal's; keep the file, and if there is a dispute, show it to the referee";

/// The held records signed by one of `signers` that are kept and not
/// counted, rising by record id, each with why (Go `NotCountedRecords`).
#[cfg(feature = "shelf")]
pub(super) fn not_counted_records(
    held: &[HeldRecord],
    signers: &[String],
) -> Vec<ReportNotCounted> {
    let reads: BTreeMap<String, BookRead> = held
        .iter()
        .filter(|h| signers.contains(&h.received.sender_key))
        .filter_map(|h| {
            let b = verify_book(&h.record).ok()?;
            (b.record_id == h.received.digest).then(|| (b.record_id.clone(), b))
        })
        .collect();
    let mut agreements: BTreeMap<(&str, &str), Vec<&str>> = BTreeMap::new();
    for b in reads.values().filter(|b| b.seq == 1) {
        agreements
            .entry((&b.key_id, &b.log_id))
            .or_default()
            .push(&b.digest);
    }
    let mut by_seq: Vec<&BookRead> = reads.values().filter(|b| b.seq > 1).collect();
    by_seq.sort_by_key(|b| b.seq);
    let mut why: BTreeMap<&str, &str> = BTreeMap::new();
    for b in by_seq {
        let p = reads
            .get(&b.prev)
            .filter(|p| p.key_id == b.key_id && p.log_id == b.log_id);
        let other_agreement = agreements
            .get(&(b.key_id.as_str(), b.log_id.as_str()))
            .is_some_and(|a| !a.iter().any(|d| names_agreement(b, d)));
        let reason = if other_agreement {
            NOT_COUNTED_AGREEMENT
        } else if p.is_some_and(|p| !names_prev(p, b)) {
            NOT_COUNTED_PREV
        } else if p.is_some_and(|p| why.contains_key(p.record_id.as_str())) {
            NOT_COUNTED_AFTER
        } else {
            continue;
        };
        why.insert(&b.record_id, reason);
    }
    why.into_iter()
        .map(|(id, reason)| ReportNotCounted {
            record_id: id.into(),
            why: reason.into(),
        })
        .collect()
}

/// Holds the records a copy carries to each other (Go `verifyReliedLinks`).
/// Returns the ids, rising, of the records whose book's agreement the copy
/// does not show; refuses one that names another agreement or another record
/// as prev.
pub(super) fn verify_relied_links<'a>(
    carried: impl Iterator<Item = &'a BookRead>,
    side_of: impl Fn(&str) -> bool,
    holder_agreement: &str,
) -> Result<Vec<String>, String> {
    let by_id: BTreeMap<&str, &BookRead> = carried.map(|b| (b.record_id.as_str(), b)).collect();
    let mut agreements: BTreeMap<(&str, &str), Vec<&str>> = BTreeMap::new();
    for b in by_id.values().filter(|b| b.seq == 1) {
        agreements
            .entry((&b.key_id, &b.log_id))
            .or_default()
            .push(&b.digest);
    }
    let mut unchecked = BTreeSet::new();
    for (id, b) in &by_id {
        if b.seq <= 1 {
            continue;
        }
        if let Some(p) = by_id.get(b.prev.as_str()) {
            if p.key_id == b.key_id && p.log_id == b.log_id && !names_prev(p, b) {
                return Err(format!(
                    "relied_on {id}: prev is not the record digest of the record its header cites"
                ));
            }
        }
        if b.record.block.agreement_ref.is_none() {
            continue;
        }
        let agreement = if side_of(&b.key_id) {
            Some(vec![holder_agreement])
        } else {
            agreements
                .get(&(b.key_id.as_str(), b.log_id.as_str()))
                .cloned()
        };
        match agreement {
            None => {
                unchecked.insert(id.to_string());
            }
            Some(a) if !a.iter().any(|d| names_agreement(b, d)) => {
                return Err(format!(
                    "relied_on {id}: agreement_ref is not the record digest of the agreement its book opens with"
                ));
            }
            Some(_) => {}
        }
    }
    Ok(unchecked.into_iter().collect())
}

#[cfg(all(test, feature = "shelf"))]
mod tests {
    use base64::Engine as _;
    use capsule_evidence_store::shelf::{HeldRecord, ReceivedRecord, Time};
    use serde_json::Value;

    use super::*;

    #[test]
    fn book_links_vectors() {
        let v: Value = serde_json::from_str(include_str!(
            "../../../../testdata/deal-v1/holder/book-links.json"
        ))
        .unwrap();
        let pair = |name: &Value| {
            base64::engine::general_purpose::STANDARD
                .decode(v["records"][name.as_str().unwrap()].as_str().unwrap())
                .unwrap()
        };
        let read = |name: &Value| verify_book(&pair(name)).unwrap();
        let names = |list: &Value| list.as_array().unwrap().clone();
        for f in names(&v["follows"]) {
            assert_eq!(
                follows(&read(&f["prev"]), &read(&f["next"])),
                f["want"].as_bool().unwrap(),
                "{f}"
            );
        }
        for c in names(&v["relied"]) {
            let carried: Vec<BookRead> = names(&c["carried"]).iter().map(read).collect();
            let holder = c["holder_is_signer"].as_bool().unwrap();
            let agreement = c["holder_agreement"].as_str().unwrap();
            let got = verify_relied_links(carried.iter(), |_| holder, agreement);
            let why = c["error"].as_str().unwrap();
            if why.is_empty() {
                let mut want: Vec<String> = serde_json::from_value(c["unchecked"].clone()).unwrap();
                want.sort();
                assert_eq!(got.unwrap(), want, "{c}");
            } else {
                assert!(got.unwrap_err().contains(why), "{c}");
            }
        }
        for c in names(&v["not_counted"]) {
            let held: Vec<HeldRecord> = names(&c["held"])
                .iter()
                .map(|name| {
                    let b = read(name);
                    HeldRecord {
                        received: ReceivedRecord {
                            digest: b.record_id,
                            sender_key: b.key_id,
                            log_id: b.log_id,
                            position: b.seq,
                            prev: b.prev,
                            deal_id: b.record.block.deal_id,
                            offer: false,
                        },
                        record: pair(name),
                        received_at: Time::parse("2026-11-13T10:00:00Z").unwrap(),
                    }
                })
                .collect();
            let signer = read(&Value::from("agreement")).key_id;
            let mut want: Vec<ReportNotCounted> =
                serde_json::from_value(c["want"].clone()).unwrap();
            want.sort_by(|a, b| a.record_id.cmp(&b.record_id));
            assert_eq!(not_counted_records(&held, &[signer]), want, "{c}");
        }
    }
}
