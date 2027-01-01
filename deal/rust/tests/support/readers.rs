//! Which readers have a shared case (docs/PORT-PARITY.md, "A case one reader
//! does not have").
//!
//! A case of a shared set may carry `"readers": ["go","python"]`; without it,
//! every reader has the case. A case that does not list `rust` is not skipped:
//! Rust reads it and must refuse it by name, so a "valid" from Rust fails. A
//! set whose case is a whole file, with no object to hold the member, lists its
//! readers in `<file>.readers` beside it.

// Each test program that includes this file uses its own part of it.
#![allow(dead_code)]

use std::fs;
use std::io::Write;
use std::path::{Path, PathBuf};

use actionstate_deal::{row_status, v1};
use serde_json::Value;

const NAMES: [&str; 3] = ["go", "python", "rust"];
const FIXTURES: &str = "deal/go/dealprofile/x-deal-v1/fixtures/";

/// The sets whose Rust replay tests hold a marked case to a refusal, from the
/// repository root; one ending in `/` is every file under it. A marked case
/// anywhere else fails `shared_readers.rs` until its replay does.
pub const ENFORCED: &[&str] = &[
    FIXTURES,
    "testdata/deal-v1/approval-notice/match.json",
    "testdata/deal-v1/approval-notice/records.json",
    "testdata/deal-v1/authorization/approval-migration.json",
    "testdata/deal-v1/decline/vectors.json",
    "testdata/deal-v1/holder/transcripts.json",
    "testdata/deal-v1/own-words/cases.json",
    "testdata/deal-v1/own-words/chain.json",
    "testdata/deal-v1/own-words/copy-null-words.json",
    "testdata/deal-v1/own-words/copy.json",
    "testdata/deal-v1/pair-names/vectors.json",
    "testdata/deal-v1/payment/vectors.json",
    "testdata/deal-v1/records/admit-no-card.json",
    "testdata/deal-v1/records/admit-rows.json",
    "testdata/deal-v1/records/challenge-by.json",
    "testdata/deal-v1/records/deal-id-presence.json",
    "testdata/deal-v1/records/dispute-fields.json",
    "testdata/deal-v1/records/settle-counterparty-class.json",
    "testdata/deal-v1/records/settle-rail.json",
    "testdata/deal-v1/report/vectors.json",
    "testdata/deal-v1/report-bundle/vectors.json",
    "testdata/deal-v1/report-verify/vectors.json",
    "testdata/deal-v1/sent-message/vectors.json",
    "testdata/deal-v1/sharing/vectors.json",
    "testdata/deal-v1/start/books.json",
    "testdata/deal-v1/start/vectors.json",
    "testdata/deal-v1/status/vectors.json",
    "testdata/row-status/late.json",
    "testdata/row-status/vectors.json",
    // By the subject differential (test/interop/subject/diff.py).
    "testdata/subject/vectors.json",
    "testdata/x-deal-v1-mldsa/payment.json",
    "testdata/x-deal-v1-mldsa/vectors.json",
];

/// Shared files Rust has no replay of at all, so there is nothing in Rust to
/// refuse with: a marker there is only counted. A file any Rust test reads never
/// belongs here.
pub const NOT_READ: &[&str] = &[
    "testdata/deal-v1/referee/vectors.json",
    "testdata/deal-v1/report-verify/backup.json",
];

pub fn repo() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR")).join("../..")
}

fn names(set: &str, list: &Value) -> Vec<String> {
    let out: Vec<String> = serde_json::from_value(list.clone())
        .unwrap_or_else(|e| panic!("{set}: readers is a list of names: {e}"));
    assert!(
        out.iter().all(|n| NAMES.contains(&n.as_str())) && out.iter().any(|n| n == "go"),
        "{set}: readers {out:?} names go, and only {NAMES:?}"
    );
    out
}

pub fn rust_reads(set: &str, case: &Value) -> bool {
    case.get("readers")
        .is_none_or(|r| names(set, r).iter().any(|n| n == "rust"))
}

/// Holds a case Rust does not have to a refusal that says what it refuses.
pub fn refused(set: &str, name: &str, got: Result<(), String>) {
    match got {
        Err(e) if !e.is_empty() => say(&format!("readers: rust refuses {set} {name}: {e}")),
        Err(_) => panic!("{set} {name}: Rust refuses it without saying what"),
        Ok(()) => panic!("{set} {name}: its readers do not list rust, and Rust accepts it"),
    }
}

/// Past the test harness's capture, so a passing run shows it.
pub fn say(line: &str) {
    std::io::stderr()
        .write_all(format!("{line}\n").as_bytes())
        .unwrap();
}

pub fn count_line(set: &str, marked: usize, total: usize) -> String {
    format!("readers: {set}: {marked} of {total} cases are not Rust's")
}

/// Whether a replay runs `case` as usual. If Rust does not have it, it is read
/// here and must be refused.
pub fn read_normally(set: &str, case: &Value) -> bool {
    if rust_reads(set, case) {
        return true;
    }
    refused(set, name(case), read(set, case));
    false
}

/// The cases a replay runs as usual; the others are held to a refusal. Prints
/// how many those are.
pub fn listed(set: &str, cases: &[Value]) -> Vec<Value> {
    listed_by(set, cases, |c| read(set, c))
}

/// [`listed`] for a set whose reading is the test's own, as a replay is.
pub fn listed_by(
    set: &str,
    cases: &[Value],
    read: impl Fn(&Value) -> Result<(), String>,
) -> Vec<Value> {
    let mut out = Vec::new();
    for c in cases {
        if rust_reads(set, c) {
            out.push(c.clone());
        } else {
            refused(set, name(c), read(c));
        }
    }
    say(&count_line(set, cases.len() - out.len(), cases.len()));
    out
}

pub fn name(case: &Value) -> &str {
    case["name"]
        .as_str()
        .or_else(|| case["fixture"].as_str())
        .unwrap_or("(unnamed)")
}

/// Holds a set to its number of cases: exactly `n` with nothing marked. A
/// marked case is either one of the `n` or one added for the other readers.
pub fn assert_count(set: &str, cases: &[Value], n: usize) {
    let marked = cases.iter().filter(|c| c.get("readers").is_some()).count();
    assert!(
        (n..=n + marked).contains(&cases.len()),
        "{set}: {} cases, {marked} of them marked, want {n}",
        cases.len()
    );
}

/// [`read_normally`] for a set whose case is the whole file `set`.
pub fn file_read_normally(set: &str, case: &Value) -> bool {
    match fs::read(repo().join(format!("{set}.readers"))) {
        Ok(raw) => {
            let mut case = case.clone();
            case["readers"] = serde_json::from_slice(&raw).unwrap();
            read_normally(set, &case)
        }
        Err(e) if e.kind() == std::io::ErrorKind::NotFound => true,
        Err(e) => panic!("{set}.readers: {e}"),
    }
}

fn text(v: &Value) -> Vec<u8> {
    serde_json::to_vec(v).unwrap()
}

fn typed<T: serde::de::DeserializeOwned>(v: &Value) -> Result<T, String> {
    serde_json::from_value(v.clone()).map_err(|e| e.to_string())
}

fn ok<T, E: std::fmt::Display>(got: Result<T, E>) -> Result<(), String> {
    got.map(|_| ()).map_err(|e| e.to_string())
}

// A case the harness cannot put to Rust panics: only Rust's own reading is a
// refusal.
fn member<'a>(v: &'a Value, key: &str) -> &'a Value {
    v.get(key)
        .unwrap_or_else(|| panic!("the case has no {key:?}: {v}"))
}

fn unhex(v: &Value) -> Vec<u8> {
    hex::decode(v.as_str().expect("hex text")).expect("hex text")
}

/// Every x-deal-v1 record held anywhere in `v` passes the record checks.
fn records(v: &Value) -> Result<(), String> {
    match v {
        Value::Object(o) if o.contains_key("x-deal-v1") && o.contains_key("body") => {
            ok(v1::check(&text(v)))
        }
        Value::Object(o) => o.values().try_for_each(records),
        Value::Array(a) => a.iter().try_for_each(records),
        _ => Ok(()),
    }
}

fn decode(v: &Value) -> Result<v1::Record, String> {
    v1::decode(&text(v)).map_err(|e| e.to_string())
}

fn fixture(c: &Value) -> Result<(), String> {
    let record = match c.get("record_text") {
        Some(t) => t.as_str().expect("record_text").as_bytes().to_vec(),
        None => text(member(c, "record")),
    };
    let check = c["check"].as_str().unwrap_or("record");
    if check == "record" {
        return match c.get("seal_context") {
            Some(ctx) => ok(v1::check_sealed(&record, typed(ctx)?)),
            None => ok(v1::check(&record)),
        };
    }
    let r = v1::decode(&record).map_err(|e| e.to_string())?;
    let with = repo()
        .join(FIXTURES)
        .join(member(c, "with").as_str().expect("with"));
    let with: Value = serde_json::from_slice(&fs::read(with).expect("with")).expect("with");
    let with = decode(member(&with, "record"))?;
    match check {
        "agreement" => ok(v1::check_agreement(
            &r,
            &with,
            c["held_acceptor_agreement"].as_str().unwrap_or(""),
        )),
        "dispute" => ok(v1::check_dispute(&r, &with)),
        "ruling" => ok(v1::check_ruling(&r, &with)),
        other => panic!("unknown check {other}"),
    }
}

fn payment(input: &Value) -> Result<(), String> {
    ok(v1::payment_check(&v1::PaymentInput {
        offer: text(member(input, "offer")),
        offer_digest: typed(member(input, "offer_digest"))?,
        acceptor_key: typed(member(input, "acceptor_key"))?,
        row: typed(member(input, "row"))?,
        legs: member(input, "legs")
            .as_array()
            .expect("legs")
            .iter()
            .map(text)
            .collect(),
    }))
}

fn sharing(c: &Value) -> Result<(), String> {
    if let Some(record) = c.get("record") {
        return ok(v1::check(&text(record)));
    }
    for ask in c["asks"].as_array().into_iter().flatten() {
        typed::<v1::AskBody>(ask)?;
    }
    let input = c.get("input").unwrap_or(&c["match"]);
    if input.is_null() {
        return Ok(());
    }
    typed::<Vec<v1::SharingEntry>>(&input["offer"]["sharing"])?;
    typed::<v1::TermsRows>(&input["offer"]["terms_rows"])?;
    if let Some(ask) = input.get("ask") {
        typed::<v1::AskBody>(ask)?;
    }
    Ok(())
}

/// The records a case hands to a call that takes them already checked: its
/// inputs, never what it expects back.
fn input_records(c: &Value) -> Result<(), String> {
    ["books", "journal", "acts", "offer", "input"]
        .iter()
        .try_for_each(|key| records(&c[*key]))
}

/// Rust's reading of one case of `set`: the records among its inputs are
/// checked, then the set's own call is made. A set with no call here and no
/// input record Rust refuses panics: nothing was read.
pub fn read(set: &str, c: &Value) -> Result<(), String> {
    if set.starts_with(FIXTURES) {
        return fixture(c);
    }
    input_records(c)?;
    let rel = set.strip_prefix("testdata/").unwrap_or(set);
    let (dir, file) = rel.rsplit_once('/').unwrap_or(("", rel));
    match (dir, file) {
        ("row-status", _) => {
            let input =
                row_status::parse_input(&text(member(c, "input"))).map_err(|e| e.to_string())?;
            if file == "late.json" {
                ok(row_status::compute_late(&input))
            } else {
                ok(row_status::compute(&input))
            }
        }
        ("deal-v1/start", "books.json") => ok(v1::start_from_books(&typed::<v1::StartBooks>(
            member(c, "books"),
        )?)),
        ("deal-v1/start", _) => ok(v1::start(&typed::<v1::StartInput>(member(c, "input"))?)),
        ("deal-v1/status", _) => ok(v1::build_status(&typed::<v1::StatusBooks>(member(
            c, "books",
        ))?)),
        ("deal-v1/report", _) => {
            let books: v1::ReportBooks = typed(member(c, "books"))?;
            let copy = member(c, "copy");
            let s = |k: &str| copy[k].as_str().unwrap_or("").to_string();
            let copy = v1::ReportCopy {
                audience: s("audience"),
                nonce: s("nonce"),
                referee: s("referee"),
                as_of: s("as_of"),
                text: copy.get("report").and_then(Value::as_object).cloned(),
            };
            ok(v1::build_report(&books, &copy))
        }
        ("deal-v1/decline", _) => {
            let ctx = match c.get("offer") {
                Some(o) => Some(v1::OfferContext {
                    offer: decode(o)?,
                    signer: c["offer_signer"].as_str().unwrap_or("").into(),
                }),
                None => None,
            };
            ok(v1::verify_sent(&text(member(c, "pair")), ctx.as_ref()))
        }
        ("deal-v1/authorization", _) => {
            let list = |k: &str| -> Result<Vec<v1::Record>, String> {
                c[k].as_array().into_iter().flatten().map(decode).collect()
            };
            ok(v1::check_authorizations(&list("journal")?, &list("acts")?))
        }
        ("deal-v1/report-verify", _) => ok(v1::verify_report(
            &unhex(member(c, "report")),
            &unhex(member(c, "first")),
        )),
        ("deal-v1/report-bundle", _) => ok(v1::verify_report_bundle(
            &unhex(member(c, "report")),
            &text(member(c, "extension")),
        )),
        ("deal-v1/pair-names", _) => {
            let pair = unhex(member(c, "pair"));
            if c["kind"] == "sent" {
                ok(v1::verify_sent(&pair, None))
            } else {
                ok(v1::verify_book(&pair))
            }
        }
        ("deal-v1/payment", _) => match c.get("input") {
            Some(input) => payment(input),
            // A book pair as written, or the parts of one in hex.
            None if c["pair"].is_object() => ok(v1::verify_book(&text(member(c, "pair")))),
            None => ok(v1::verify_book(&unhex(member(c, "pair")))),
        },
        ("deal-v1/records", _) => match c.get("context") {
            Some(ctx) => ok(v1::check_sealed(&text(member(c, "record")), typed(ctx)?)),
            None => ok(v1::check(&text(member(c, "record")))),
        },
        ("deal-v1/sent-message", _) => match c.get("pair") {
            Some(p) => ok(v1::verify_sent(&text(p), None)),
            None => ok(v1::check(&text(member(c, "record")))),
        },
        ("deal-v1/approval-notice", "records.json") => ok(v1::check(&text(member(c, "record")))),
        ("deal-v1/approval-notice", _) => {
            ok(typed::<Vec<v1::NoticePayment>>(member(c, "payments")))
        }
        ("deal-v1/sharing", _) => sharing(c),
        ("deal-v1/own-words", "cases.json" | "chain.json") => {
            let s = |k: &str| c[k].as_str().unwrap_or("");
            ok(v1::verify_words_agreed(
                member(c, "words"),
                s("audience"),
                s("deal_id"),
                s("checkpoint_key"),
                s("intent"),
                s("agreed_at"),
            ))
        }
        // A whole keep copy.
        ("deal-v1/own-words", _) => ok(v1::verify_report_bundle(
            &text(member(member(c, "extensions"), "x-deal-report/v0")),
            &text(member(member(c, "extensions"), "x-deal-v1")),
        )),
        ("x-deal-v1-mldsa", "payment.json") => payment(c),
        ("x-deal-v1-mldsa", _) => {
            let pair = text(member(c, "pair"));
            match c["kind"].as_str() {
                Some("sent") => ok(v1::verify_sent(&pair, None)),
                Some("book") => ok(v1::verify_book(&pair)),
                Some("report") => ok(v1::verify_report(&pair, &text(member(c, "first")))),
                other => panic!("unknown kind {other:?}"),
            }
        }
        _ => panic!("{set}: a marked case here needs a Rust read in support/readers.rs"),
    }
}
