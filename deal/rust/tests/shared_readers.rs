//! The `readers` marker of shared cases (`support/readers.rs`): the mechanism,
//! and that no case is marked in a set whose Rust replay would not hold it to a
//! refusal.

use std::fs;
use std::path::{Path, PathBuf};

use serde_json::{json, Value};

#[path = "support/readers.rs"]
mod readers;

const RECORDS: &str = "testdata/deal-v1/records/made-up.json";

fn record(valid: bool) -> Value {
    let path = readers::repo().join("testdata/deal-v1/records/settle-rail.json");
    let v: Value = serde_json::from_slice(&fs::read(path).unwrap()).unwrap();
    v["cases"]
        .as_array()
        .unwrap()
        .iter()
        .find(|c| c["valid"].as_bool() == Some(valid))
        .unwrap()["record"]
        .clone()
}

fn case(valid: bool, readers: Option<Value>) -> Value {
    let mut c = json!({"name": "made-up", "record": record(valid)});
    if let Some(r) = readers {
        c["readers"] = r;
    }
    c
}

#[test]
fn an_unmarked_case_and_one_listing_rust_run_as_usual() {
    let cases = [
        case(true, None),
        case(false, Some(json!(["go", "python", "rust"]))),
    ];
    assert_eq!(readers::listed(RECORDS, &cases).len(), 2);
}

#[test]
fn a_marked_case_rust_refuses_passes_and_is_counted() {
    let cases = [case(false, Some(json!(["go", "python"]))), case(true, None)];
    assert_eq!(readers::listed(RECORDS, &cases), [cases[1].clone()]);
    assert_eq!(
        readers::count_line(RECORDS, 1, 2),
        format!("readers: {RECORDS}: 1 of 2 cases are not Rust's")
    );
}

#[test]
#[should_panic(expected = "Rust accepts it")]
fn a_marked_case_rust_accepts_fails() {
    readers::listed(RECORDS, &[case(true, Some(json!(["go", "python"])))]);
}

#[test]
#[should_panic(expected = "without saying what")]
fn a_refusal_that_says_nothing_fails() {
    readers::refused(RECORDS, "made-up", Err(String::new()));
}

/// What a case expects back is not read: only Go's answer holds it.
#[test]
#[should_panic(expected = "Rust accepts it")]
fn a_record_in_the_expected_output_is_not_a_refusal() {
    let mut c = case(true, Some(json!(["go"])));
    c["expect"] = json!({"record": record(false)});
    readers::listed(RECORDS, &[c]);
}

#[test]
#[should_panic(expected = "the case has no")]
fn a_case_the_harness_cannot_put_to_rust_fails() {
    readers::read_normally(
        "testdata/deal-v1/status/vectors.json",
        &json!({"name": "made-up", "readers": ["go"]}),
    );
}

#[test]
#[should_panic(expected = "needs a Rust read")]
fn a_marked_case_of_an_unread_set_fails() {
    readers::read_normally(
        "testdata/no-such/set.json",
        &case(true, Some(json!(["go"]))),
    );
}

#[test]
#[should_panic(expected = "names go, and only")]
fn an_unknown_reader_name_fails() {
    readers::read_normally(RECORDS, &case(true, Some(json!(["go", "ruby"]))));
}

#[test]
#[should_panic(expected = "names go, and only")]
fn readers_without_go_fail() {
    readers::read_normally(RECORDS, &case(true, Some(json!([]))));
}

fn files(dir: &Path, out: &mut Vec<PathBuf>) {
    for e in fs::read_dir(dir).unwrap() {
        let p = e.unwrap().path();
        if p.is_dir() {
            files(&p, out);
        } else {
            out.push(p);
        }
    }
}

/// A case is the file's object, an item of its array, or an item of an array
/// member of its object.
fn marked(v: &Value) -> usize {
    let has = |c: &Value| usize::from(c.get("readers").is_some());
    let items = |a: &Value| a.as_array().map_or(0, |a| a.iter().map(has).sum());
    let members: usize = v.as_object().map_or(0, |o| o.values().map(items).sum());
    has(v) + items(v) + members
}

#[test]
fn a_marker_is_found_at_each_place_a_case_stands() {
    let c = json!({"readers": ["go"]});
    for v in [c.clone(), json!([c]), json!({"cases": [c, {}]})] {
        assert_eq!(marked(&v), 1, "{v}");
    }
}

#[test]
fn a_case_added_for_the_other_readers_keeps_the_count() {
    let (all, added) = (case(true, None), case(false, Some(json!(["go"]))));
    readers::assert_count(RECORDS, std::slice::from_ref(&all), 1);
    readers::assert_count(RECORDS, &[all.clone(), added.clone()], 1);
    readers::assert_count(RECORDS, &[added], 1);
}

#[test]
#[should_panic(expected = "want 1")]
fn an_unmarked_case_added_breaks_the_count() {
    readers::assert_count(RECORDS, &[case(true, None), case(true, None)], 1);
}

/// Every shared set, so a marked case is never run as an ordinary one.
#[test]
fn every_marked_case_is_in_an_enforced_set() {
    let repo = readers::repo();
    let mut all = Vec::new();
    for dir in ["testdata", "deal/go/dealprofile"] {
        files(&repo.join(dir), &mut all);
    }
    let mut total = 0;
    let mut loose = Vec::new();
    for p in all {
        let rel = p.strip_prefix(&repo).unwrap().to_string_lossy().to_string();
        let (set, n) = if let Some(set) = rel.strip_suffix(".readers") {
            (set.to_string(), 1)
        } else if rel.ends_with(".json") {
            // Text that is not JSON holds no case for any reader.
            let v: Option<Value> = serde_json::from_slice(&fs::read(&p).unwrap()).ok();
            (rel.clone(), v.as_ref().map_or(0, marked))
        } else {
            continue;
        };
        total += n;
        let enforced = readers::ENFORCED
            .iter()
            .any(|e| set == *e || (e.ends_with('/') && set.starts_with(e)));
        if n > 0 && !enforced && !readers::NOT_READ.contains(&set.as_str()) {
            loose.push(set);
        }
    }
    readers::say(&format!("readers: {total} marked cases in the shared sets"));
    assert!(
        loose.is_empty(),
        "marked cases whose Rust replay does not require a refusal: {loose:?}"
    );
}
