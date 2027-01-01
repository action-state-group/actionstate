//! The x-deal-v1 fixtures (`dealprofile/x-deal-v1/fixtures`) through
//! `actionstate_deal::v1`, as Go's `TestFixtures` runs them: each positive
//! decodes, encodes to the same bytes, has its expected digest and
//! placement and passes the record checks (and, for a journal record with a
//! seal context, the seal-time deal_id rule); each negative is refused by
//! its check at its stage, with its text past the schema stage.

use std::collections::BTreeMap;
use std::fs;
use std::path::{Path, PathBuf};

use actionstate_deal::v1;
use capsule_evidence_store::canonical::jcs;
use serde_json::Value;
use sha2::{Digest, Sha256};

#[path = "support/readers.rs"]
mod readers;

const FIXTURES_SET: &str = "deal/go/dealprofile/x-deal-v1/fixtures/";

fn fixtures() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR")).join("../../deal/go/dealprofile/x-deal-v1/fixtures")
}

fn read(path: &Path) -> Value {
    let raw = fs::read(path).unwrap_or_else(|e| panic!("{}: {e}", path.display()));
    serde_json::from_slice(&raw).unwrap_or_else(|e| panic!("{}: {e}", path.display()))
}

fn json_files(dir: &Path, out: &mut Vec<PathBuf>) {
    for e in fs::read_dir(dir).unwrap() {
        let p = e.unwrap().path();
        if p.is_dir() {
            json_files(&p, out);
        } else if p.extension().is_some_and(|x| x == "json") {
            out.push(p);
        }
    }
    out.sort();
}

fn record_of(rel: &str) -> v1::Record {
    let f = read(&fixtures().join(rel));
    v1::decode(&serde_json::to_vec(&f["record"]).unwrap()).unwrap_or_else(|e| panic!("{rel}: {e}"))
}

#[test]
fn positives_pass_and_keep_their_bytes() {
    let mut files = Vec::new();
    json_files(&fixtures(), &mut files);
    let (mut n, mut marked) = (0, 0);
    for path in files {
        let rel = path
            .strip_prefix(fixtures())
            .unwrap()
            .to_string_lossy()
            .to_string();
        if rel.starts_with("negative/") || !rel.contains('/') {
            continue;
        }
        let f = read(&path);
        if f.get("expect").and_then(Value::as_str) != Some("valid") {
            continue;
        }
        n += 1;
        if !readers::read_normally(&format!("{FIXTURES_SET}{rel}"), &f) {
            marked += 1;
            continue;
        }
        let text = serde_json::to_vec(&f["record"]).unwrap();
        let r = v1::decode(&text).unwrap_or_else(|e| panic!("{rel}: decode: {e}"));
        assert_eq!(
            jcs(&serde_json::to_value(&r).unwrap()).unwrap(),
            jcs(&f["record"]).unwrap(),
            "{rel}: encodes to the same bytes"
        );
        let (_, digest) = v1::encode(&text).unwrap_or_else(|e| panic!("{rel}: {e}"));
        assert_eq!(
            digest,
            f["expected_digest"].as_str().unwrap(),
            "{rel}: digest"
        );
        assert_eq!(
            v1::placement_of(&r).as_str(),
            f["placement"].as_str().unwrap(),
            "{rel}: placement"
        );
        if let Some(ctx) = f.get("seal_context") {
            let ctx: v1::SealContext = serde_json::from_value(ctx.clone()).unwrap();
            v1::check_sealed(&text, ctx).unwrap_or_else(|e| panic!("{rel}: sealed: {e}"));
        }
    }
    readers::say(&readers::count_line(FIXTURES_SET, marked, n));
    assert!(n >= 38, "every positive fixture is run ({n})");
}

#[test]
fn negatives_are_refused_at_their_stage() {
    let mut files = Vec::new();
    json_files(&fixtures().join("negative"), &mut files);
    assert!(!files.is_empty());
    let (total, mut marked) = (files.len(), 0);
    for path in files {
        let f = read(&path);
        let rel = path.strip_prefix(fixtures()).unwrap().display();
        if !readers::read_normally(&format!("{FIXTURES_SET}{rel}"), &f) {
            marked += 1;
            continue;
        }
        let name = f["fixture"].as_str().unwrap().to_string();
        let text: Vec<u8> = match f.get("record_text") {
            Some(t) => t.as_str().unwrap().as_bytes().to_vec(),
            None => serde_json::to_vec(&f["record"]).unwrap(),
        };
        let stage = f["expected_stage"].as_str().unwrap();
        let contains = f["expected_error_contains"].as_str().unwrap_or("");
        let err = match f["check"].as_str().unwrap() {
            "record" => match f.get("seal_context") {
                Some(ctx) => v1::check_sealed(&text, serde_json::from_value(ctx.clone()).unwrap()),
                None => v1::check(&text),
            },
            kind => {
                let r = v1::decode(&text).unwrap_or_else(|e| panic!("{name}: decode: {e}"));
                let with = record_of(f["with"].as_str().unwrap());
                match kind {
                    "agreement" => v1::check_agreement(
                        &r,
                        &with,
                        f.get("held_acceptor_agreement")
                            .and_then(Value::as_str)
                            .unwrap_or(""),
                    ),
                    "dispute" => v1::check_dispute(&r, &with),
                    "ruling" => v1::check_ruling(&r, &with),
                    other => panic!("{name}: unknown check {other}"),
                }
            }
        }
        .expect_err(&name);
        let se = err
            .stage()
            .unwrap_or_else(|| panic!("{name}: not a stage refusal: {err}"));
        assert_eq!(se.stage, stage, "{name}: stage ({err})");
        if stage != "canonicalization" && stage != "schema" {
            assert!(
                se.detail.contains(contains),
                "{name}: {:?} contains {contains:?}",
                se.detail
            );
        }
    }
    readers::say(&readers::count_line(
        &format!("{FIXTURES_SET}negative/"),
        marked,
        total,
    ));
}

/// The last x-deal-v1 schema Rust reads. It is pinned, not compared with Go's:
/// Rust takes no port of new function until Go's simplification, hardening and
/// adoption are done (Steven), so Go's schema moves on without it. A record Go
/// writes past it belongs in a shared case whose `readers` leave rust out.
const SCHEMA_SHA256: &str = "a522d0f6b2f6340b959a3d80d5c4b516c6a4eb43a304152d74cdbcdb2ae3e860";

#[test]
fn vendored_schema_is_the_last_one_rust_reads() {
    assert_eq!(
        hex::encode(Sha256::digest(v1::profile_schema())),
        SCHEMA_SHA256,
        "x-deal-v1.schema.json changes only with Rust's readers"
    );
}

/// deal-id-presence (`testdata/deal-v1/records/`): each record passes or is
/// refused at its stage, checked with its seal context when it has one.
#[test]
fn deal_id_presence_vectors() {
    let v = read(
        &Path::new(env!("CARGO_MANIFEST_DIR"))
            .join("../../testdata/deal-v1/records/deal-id-presence.json"),
    );
    let cases = v["cases"].as_array().unwrap();
    assert!(!cases.is_empty());
    for c in &readers::listed("testdata/deal-v1/records/deal-id-presence.json", cases) {
        let name = c["name"].as_str().unwrap();
        let text = serde_json::to_vec(&c["record"]).unwrap();
        let got = match c.get("context") {
            Some(ctx) => v1::check_sealed(&text, serde_json::from_value(ctx.clone()).unwrap()),
            None => v1::check(&text),
        };
        if c["valid"].as_bool().unwrap() {
            got.unwrap_or_else(|e| panic!("{name}: {e}"));
        } else {
            let err = got.expect_err(name);
            assert_eq!(
                err.stage().map(|s| s.stage),
                c["stage"].as_str(),
                "{name}: {err}"
            );
        }
    }
}

/// admit-rows (`testdata/deal-v1/records/`): an admit's rows are admission
/// pack row ids, hyphens included; each record passes or is refused at its
/// stage (capsule-engine#303).
#[test]
fn admit_row_vectors() {
    let v = read(
        &Path::new(env!("CARGO_MANIFEST_DIR"))
            .join("../../testdata/deal-v1/records/admit-rows.json"),
    );
    let cases = v["cases"].as_array().unwrap();
    assert!(!cases.is_empty());
    for c in &readers::listed("testdata/deal-v1/records/admit-rows.json", cases) {
        let name = c["name"].as_str().unwrap();
        let text = serde_json::to_vec(&c["record"]).unwrap();
        let got = v1::check(&text);
        if c["valid"].as_bool().unwrap() {
            got.unwrap_or_else(|e| panic!("{name}: {e}"));
        } else {
            let err = got.expect_err(name);
            assert_eq!(
                err.stage().map(|s| s.stage),
                c["stage"].as_str(),
                "{name}: {err}"
            );
        }
    }
}

/// admit-no-card (`testdata/deal-v1/records/`): an admit's card_digest is
/// required, a digest or null when no card was received (evidencebook#1715);
/// each record passes or is refused at its stage. A record that passes reads
/// into the typed body and writes back as it came.
#[test]
fn admit_no_card_vectors() {
    let v = read(
        &Path::new(env!("CARGO_MANIFEST_DIR"))
            .join("../../testdata/deal-v1/records/admit-no-card.json"),
    );
    let cases = v["cases"].as_array().unwrap();
    assert!(!cases.is_empty());
    for c in &readers::listed("testdata/deal-v1/records/admit-no-card.json", cases) {
        let name = c["name"].as_str().unwrap();
        let text = serde_json::to_vec(&c["record"]).unwrap();
        let got = v1::check(&text);
        if c["valid"].as_bool().unwrap() {
            got.unwrap_or_else(|e| panic!("{name}: {e}"));
            let body = &c["record"]["body"];
            let typed: v1::AdmitBody = serde_json::from_value(body.clone()).unwrap();
            assert_eq!(
                typed.card_digest.is_null(),
                body["card_digest"].is_null(),
                "{name}"
            );
            assert_eq!(&serde_json::to_value(&typed).unwrap(), body, "{name}");
        } else {
            let err = got.expect_err(name);
            assert_eq!(
                err.stage().map(|s| s.stage),
                c["stage"].as_str(),
                "{name}: {err}"
            );
        }
    }
}

/// settle-rail (`testdata/deal-v1/records/`): a settle record's optional rail
/// is a token, absent when the producer did not know it; each record passes
/// or is refused at its stage (evidencebook#1185). A record that passes also
/// reads into the typed body and writes back as it came.
#[test]
fn settle_rail_vectors() {
    let v = read(
        &Path::new(env!("CARGO_MANIFEST_DIR"))
            .join("../../testdata/deal-v1/records/settle-rail.json"),
    );
    let cases = v["cases"].as_array().unwrap();
    assert!(!cases.is_empty());
    for c in &readers::listed("testdata/deal-v1/records/settle-rail.json", cases) {
        let name = c["name"].as_str().unwrap();
        let text = serde_json::to_vec(&c["record"]).unwrap();
        let got = v1::check(&text);
        if c["valid"].as_bool().unwrap() {
            got.unwrap_or_else(|e| panic!("{name}: {e}"));
            let body = &c["record"]["body"];
            let typed: v1::SettleBody = serde_json::from_value(body.clone()).unwrap();
            assert_eq!(typed.rail.as_deref(), body["rail"].as_str(), "{name}");
            assert_eq!(&serde_json::to_value(&typed).unwrap(), body, "{name}");
        } else {
            let err = got.expect_err(name);
            assert_eq!(
                err.stage().map(|s| s.stage),
                c["stage"].as_str(),
                "{name}: {err}"
            );
        }
    }
}

/// settle-counterparty-class (`testdata/deal-v1/records/`): counterparty_class
/// is a top-level member of a payer settle record of a payment and of no other
/// record, one of three values (evidencebook#1349, SH section 7). A record that
/// passes also reads into the typed record and writes back as it came; the
/// values Go's Decode refuses are refused here too.
#[test]
fn settle_counterparty_class_vectors() {
    let v = read(
        &Path::new(env!("CARGO_MANIFEST_DIR"))
            .join("../../testdata/deal-v1/records/settle-counterparty-class.json"),
    );
    let cases = v["cases"].as_array().unwrap();
    assert!(!cases.is_empty());
    for c in &readers::listed(
        "testdata/deal-v1/records/settle-counterparty-class.json",
        cases,
    ) {
        let name = c["name"].as_str().unwrap();
        let text = serde_json::to_vec(&c["record"]).unwrap();
        let got = v1::check(&text);
        if c["valid"].as_bool().unwrap() {
            got.unwrap_or_else(|e| panic!("{name}: {e}"));
            let typed = v1::decode(&text).unwrap_or_else(|e| panic!("{name}: {e}"));
            assert_eq!(
                typed.counterparty_class.as_deref(),
                c["record"]["counterparty_class"].as_str(),
                "{name}"
            );
            assert_eq!(
                &serde_json::to_value(&typed).unwrap(),
                &c["record"],
                "{name}"
            );
        } else {
            let err = got.expect_err(name);
            assert_eq!(
                err.stage().map(|s| s.stage),
                c["stage"].as_str(),
                "{name}: {err}"
            );
        }
    }
}

/// Decode reads only the three values of counterparty_class; null reads as
/// none and the round trip refuses the text.
#[test]
fn decode_refuses_a_counterparty_class_outside_the_three() {
    let v = read(
        &Path::new(env!("CARGO_MANIFEST_DIR"))
            .join("../../testdata/deal-v1/records/settle-counterparty-class.json"),
    );
    let base = v["cases"][0]["record"].clone();
    for bad in [
        serde_json::json!("shop"),
        serde_json::json!(""),
        serde_json::json!("Shop_Preauth"),
        serde_json::json!(null),
        serde_json::json!(1),
    ] {
        let mut rec = base.clone();
        rec["counterparty_class"] = bad.clone();
        let text = serde_json::to_vec(&rec).unwrap();
        assert!(v1::decode(&text).is_err(), "{bad}");
    }
}

/// A member named as serde_json's arbitrary_precision names its private
/// number would be read as a number, not as written: it is refused at the
/// canonicalization stage, so no two texts share one digest (Codex, #533).
#[test]
fn reserved_number_member_is_refused() {
    let f = read(&fixtures().join("appendix-a/buyer-journal/05-offer.json"));
    // serde_json itself would fold the member: the text is written by hand.
    let raw = serde_json::to_string(&f["record"]).unwrap().replacen(
        "\"owed\":{",
        "\"owed\":{\"detail\":{\"$serde_json::private::Number\":\"1\"},",
        1,
    );
    let err = v1::check(raw.as_bytes()).expect_err("refused");
    assert_eq!(
        err.stage().map(|s| s.stage),
        Some("canonicalization"),
        "{err}"
    );
    assert!(
        v1::digest(raw.as_bytes()).is_err(),
        "no digest for text not read as written"
    );
}

/// Go's zero values: a status time "" is no time, and books may leave out
/// the counterpart, the case book and proof_held.
#[test]
fn status_books_read_go_zero_values() {
    let v: Value = serde_json::from_slice(
        &fs::read(
            Path::new(env!("CARGO_MANIFEST_DIR"))
                .join("../../testdata/deal-v1/status/vectors.json"),
        )
        .unwrap(),
    )
    .unwrap();
    let mut books = v["cases"][0]["books"].clone();
    let o = books.as_object_mut().unwrap();
    o.remove("proof_held");
    o.remove("case_book");
    let b: v1::StatusBooks = serde_json::from_value(books.clone()).expect("zero values");
    assert!(!b.proof_held);
    assert!(b.case_book.is_empty());
    books["own"][1]["time"] = Value::String(String::new());
    let b: v1::StatusBooks = serde_json::from_value(books).unwrap();
    assert_eq!(b.own[1].time, v1::StatusTime::None);
    v1::build_status(&b).expect("an untimed record, as Go reads it");
}

/// `-0`, which serde_json hands its readers as a number through the
/// reserved member, is a number as written and passes; the member written
/// with escapes is still refused.
#[test]
fn minus_zero_passes_and_escaped_reserved_member_is_refused() {
    let f = read(&fixtures().join("appendix-a/buyer-journal/05-offer.json"));
    let text = serde_json::to_string(&f["record"]).unwrap();
    let zero = text.replacen("\"owed\":{", "\"owed\":{\"zero\":-0,", 1);
    v1::check(zero.as_bytes()).expect("-0 passes, as Go reads it");
    let escaped = text.replacen(
        "\"owed\":{",
        "\"owed\":{\"detail\":{\"\\u0024serde_json::private::Number\":\"1\"},",
        1,
    );
    let err = v1::check(escaped.as_bytes()).expect_err("refused");
    assert_eq!(
        err.stage().map(|s| s.stage),
        Some("canonicalization"),
        "{err}"
    );
}

/// testdata/deal-v1/records/challenge-by.json: the port is frozen
/// (evidencebook#782) and its closed ruling body has no `challenge_by`, so it
/// refuses every ruling that carries one, at the schema stage
/// (evidencebook#2006).
#[test]
fn challenge_by_is_refused_by_the_frozen_port() {
    let v = read(
        &Path::new(env!("CARGO_MANIFEST_DIR"))
            .join("../../testdata/deal-v1/records/challenge-by.json"),
    );
    let cases = v["cases"].as_array().unwrap();
    assert!(!cases.is_empty());
    // The count; every case is still held to the schema stage below.
    readers::listed("testdata/deal-v1/records/challenge-by.json", cases);
    for c in cases {
        let name = c["name"].as_str().unwrap();
        let text = serde_json::to_vec(&c["record"]).unwrap();
        let err = v1::check(&text).expect_err(name);
        assert_eq!(
            err.stage().map(|s| s.stage),
            Some("schema"),
            "{name}: {err}"
        );
    }
}

/// A report's ruling carrying `challenge_by` is refused by the frozen port's
/// strict reader, as it refuses `independence` (evidencebook#2006, #782).
#[test]
fn a_report_ruling_with_challenge_by_is_refused_by_the_frozen_port() {
    let ruling = |extra: &str| {
        format!(
            r#"{{"record":"r","value":"met","against":null,"final":true,"remedy_due":null{extra}}}"#
        )
    };
    serde_json::from_str::<v1::ReportRuling>(&ruling("")).expect("the member's absence reads");
    let err = serde_json::from_str::<v1::ReportRuling>(&ruling(
        r#","challenge_by":"2026-11-20T10:00:00Z""#,
    ))
    .expect_err("challenge_by");
    assert!(err.to_string().contains("challenge_by"), "{err}");
}

/// dispute-fields (`testdata/deal-v1/records/`, evidencebook#3406): each
/// record passes or is refused at its stage, as in Go.
#[test]
fn dispute_field_vectors() {
    let v = read(
        &Path::new(env!("CARGO_MANIFEST_DIR"))
            .join("../../testdata/deal-v1/records/dispute-fields.json"),
    );
    let cases = v["cases"].as_array().unwrap();
    assert!(!cases.is_empty());
    for c in &readers::listed("testdata/deal-v1/records/dispute-fields.json", cases) {
        let name = c["name"].as_str().unwrap();
        let got = v1::check(&serde_json::to_vec(&c["record"]).unwrap());
        if c["valid"].as_bool().unwrap() {
            got.unwrap_or_else(|e| panic!("{name}: {e}"));
        } else {
            let err = got.expect_err(name);
            assert_eq!(
                err.stage().map(|s| s.stage),
                c["stage"].as_str(),
                "{name}: {err}"
            );
        }
    }
}

#[test]
fn sent_message_vectors() {
    let v = read(
        &Path::new(env!("CARGO_MANIFEST_DIR"))
            .join("../../testdata/deal-v1/sent-message/vectors.json"),
    );
    let cases = v["cases"].as_array().unwrap();
    assert!(!cases.is_empty());
    for c in &readers::listed("testdata/deal-v1/sent-message/vectors.json", cases) {
        let name = c["name"].as_str().unwrap();
        let got = match c.get("pair") {
            Some(p) => v1::verify_sent(&serde_json::to_vec(p).unwrap(), None).map(|_| ()),
            None => v1::check(&serde_json::to_vec(&c["record"]).unwrap()),
        };
        if c["valid"].as_bool().unwrap() {
            got.unwrap_or_else(|e| panic!("{name}: {e}"));
        } else {
            let err = got.expect_err(name);
            assert_eq!(
                err.stage().map(|s| s.stage),
                c["stage"].as_str(),
                "{name}: {err}"
            );
        }
    }
}

/// actionstate#4283: the records that are and are not an approval notice, and
/// how a notice is matched to the buyer's payments.
#[test]
fn approval_notice_vectors() {
    let dir = Path::new(env!("CARGO_MANIFEST_DIR")).join("../../testdata/deal-v1/approval-notice");
    let records = read(&dir.join("records.json"));
    let cases = records.as_array().unwrap();
    assert!(!cases.is_empty());
    for c in &readers::listed("testdata/deal-v1/approval-notice/records.json", cases) {
        let name = c["name"].as_str().unwrap();
        let raw = serde_json::to_vec(&c["record"]).unwrap();
        let got = v1::check(&raw);
        if c["valid"].as_bool().unwrap() {
            got.unwrap_or_else(|e| panic!("{name}: {e}"));
            let r = v1::decode(&raw).unwrap();
            assert_eq!(v1::placement_of(&r), v1::Placement::Journal, "{name}");
        } else {
            got.expect_err(name);
        }
    }
    let matching = read(&dir.join("match.json"));
    let notice: v1::ApprovalNoticeBody =
        serde_json::from_value(matching["notice"].clone()).unwrap();
    let cases = matching["cases"].as_array().unwrap();
    for c in &readers::listed("testdata/deal-v1/approval-notice/match.json", cases) {
        let payments: Vec<v1::NoticePayment> =
            serde_json::from_value(c["payments"].clone()).unwrap();
        assert_eq!(
            v1::match_notice(&notice, &payments),
            c["want"].as_str().unwrap(),
            "{}",
            c["name"]
        );
    }
}

/// actionstate#3185: the record the order refusals are made from, without what
/// each adds, passes.
#[test]
fn a_statement_that_commits_to_an_order_passes() {
    let mut record =
        read(&fixtures().join("negative/neg-statement-order-with-names.json"))["record"].take();
    record["body"].as_object_mut().unwrap().remove("names");
    v1::check(&jcs(&record).unwrap()).unwrap();
}

/// The sharing term (actionstate#3416): what an ask is inside, which asks are
/// replays, and the records that carry the term.
#[test]
fn sharing_vectors() {
    let v = read(
        &Path::new(env!("CARGO_MANIFEST_DIR")).join("../../testdata/deal-v1/sharing/vectors.json"),
    );
    let strings =
        |x: &serde_json::Value| -> Vec<String> { serde_json::from_value(x.clone()).unwrap() };
    let cases = |list: &str| {
        readers::listed(
            "testdata/deal-v1/sharing/vectors.json",
            v[list].as_array().unwrap(),
        )
    };
    for c in &cases("match") {
        let input = &c["input"];
        let sharing: Vec<v1::SharingEntry> =
            serde_json::from_value(input["offer"]["sharing"].clone()).unwrap();
        let terms_rows: v1::TermsRows =
            serde_json::from_value(input["offer"]["terms_rows"].clone()).unwrap();
        let happened: BTreeMap<String, String> =
            serde_json::from_value(input["named"].clone()).unwrap();
        let ask: v1::AskBody = serde_json::from_value(input["ask"].clone()).unwrap();
        let got = v1::match_ask(&v1::SharedAsk {
            deal_id: input["deal_id"].as_str().unwrap(),
            sharing: &sharing,
            terms_rows: &terms_rows,
            holder: input["holder"].as_str().unwrap(),
            counterparty: input["counterparty"].as_str().unwrap(),
            adjudicator: input["adjudicator"].as_str().unwrap(),
            ask: &ask,
            at: input["at"].as_str().unwrap(),
            request: input["request"].as_str().unwrap().as_bytes(),
            happened: &happened,
        });
        let (name, want) = (c["name"].as_str().unwrap(), &c["want"]);
        assert_eq!(got.result, want["result"].as_str().unwrap(), "{name}");
        assert_eq!(got.rows, strings(&want["rows"]), "{name}");
        assert_eq!(
            got.unchecked_rows,
            strings(&want["unchecked_rows"]),
            "{name}"
        );
        assert_eq!(got.reason, want["reason"].as_str().unwrap(), "{name}");
    }
    for c in &cases("distinct") {
        let asks: Vec<v1::AskBody> = serde_json::from_value(c["asks"].clone()).unwrap();
        let want: Vec<usize> = serde_json::from_value(c["want"].clone()).unwrap();
        let at = strings(&c["at"]);
        let got = v1::distinct_asks(&asks, &at);
        assert_eq!(got, want, "{}", c["name"]);
        let input = &c["match"];
        if input.is_null() {
            continue;
        }
        let sharing: Vec<v1::SharingEntry> =
            serde_json::from_value(input["offer"]["sharing"].clone()).unwrap();
        let terms_rows: v1::TermsRows =
            serde_json::from_value(input["offer"]["terms_rows"].clone()).unwrap();
        let happened: BTreeMap<String, String> =
            serde_json::from_value(input["named"].clone()).unwrap();
        let read = v1::match_ask(&v1::SharedAsk {
            deal_id: input["deal_id"].as_str().unwrap(),
            sharing: &sharing,
            terms_rows: &terms_rows,
            holder: input["holder"].as_str().unwrap(),
            counterparty: input["counterparty"].as_str().unwrap(),
            adjudicator: input["adjudicator"].as_str().unwrap(),
            ask: &asks[got[0]],
            at: &at[got[0]],
            request: input["request"].as_str().unwrap().as_bytes(),
            happened: &happened,
        });
        assert_eq!(read.result, c["result"].as_str().unwrap(), "{}", c["name"]);
    }
    for c in &cases("records") {
        let name = c["name"].as_str().unwrap();
        let got = v1::check(&serde_json::to_vec(&c["record"]).unwrap());
        if c["valid"].as_bool().unwrap() {
            got.unwrap_or_else(|e| panic!("{name}: {e}"));
        } else {
            let err = got.expect_err(name);
            assert_eq!(
                err.stage().map(|s| s.stage),
                c["stage"].as_str(),
                "{name}: {err}"
            );
        }
    }
}

/// A keep copy's words (actionstate#3405): what a reader decides on each.
#[test]
fn own_words_vectors() {
    // chain.json is the chain of a deal's intents (actionstate#3472).
    let dir = Path::new(env!("CARGO_MANIFEST_DIR")).join("../../testdata/deal-v1/own-words");
    let (cases, chain) = (read(&dir.join("cases.json")), read(&dir.join("chain.json")));
    let listed = |file: &str, cases: &Value| {
        readers::listed(
            &format!("testdata/deal-v1/own-words/{file}"),
            cases.as_array().unwrap(),
        )
    };
    for c in listed("cases.json", &cases)
        .iter()
        .chain(&listed("chain.json", &chain))
    {
        let text = |name: &str| c[name].as_str().unwrap();
        let got = v1::verify_words_agreed(
            &c["words"],
            text("audience"),
            text("deal_id"),
            text("checkpoint_key"),
            text("intent"),
            c["agreed_at"].as_str().unwrap_or_default(),
        );
        assert_eq!(got.is_ok(), c["ok"] == true, "{}: {got:?}", c["name"]);
    }
}

/// The same copy with `"words": null`: a null member reads as left out
/// (actionstate#3405), so the answer is that of the copy without it.
#[test]
fn own_words_null_reads_as_left_out() {
    let mut copied = read(
        &Path::new(env!("CARGO_MANIFEST_DIR"))
            .join("../../testdata/deal-v1/own-words/copy-null-words.json"),
    );
    let set = "testdata/deal-v1/own-words/copy-null-words.json";
    if !readers::file_read_normally(set, &copied) {
        return;
    }
    assert!(copied["extensions"]["x-deal-v1"]["book"]["words"].is_null());
    let verify = |copied: &serde_json::Value| {
        let bytes = |name: &str| serde_json::to_vec(&copied["extensions"][name]).unwrap();
        format!(
            "{:?}",
            v1::verify_report_bundle(&bytes("x-deal-report/v0"), &bytes("x-deal-v1")).unwrap()
        )
    };
    let null = verify(&copied);
    copied["extensions"]["x-deal-v1"]["book"]
        .as_object_mut()
        .unwrap()
        .remove("words");
    assert_eq!(verify(&copied), null);
}

/// One whole keep copy with words, the file every reader and the page accept
/// (actionstate#3405).
#[test]
fn own_words_shared_copy() {
    let copied = read(
        &Path::new(env!("CARGO_MANIFEST_DIR")).join("../../testdata/deal-v1/own-words/copy.json"),
    );
    if !readers::file_read_normally("testdata/deal-v1/own-words/copy.json", &copied) {
        return;
    }
    let bytes = |name: &str| serde_json::to_vec(&copied["extensions"][name]).unwrap();
    let ext = bytes("x-deal-v1");
    assert!(String::from_utf8_lossy(&ext).contains("\"words\""));
    v1::verify_report_bundle(&bytes("x-deal-report/v0"), &ext).unwrap();
}
