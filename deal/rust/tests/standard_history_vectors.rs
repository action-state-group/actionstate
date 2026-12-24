// SPDX-License-Identifier: Apache-2.0
//! The standard history vectors (`testdata/standard-history-v0`, evidencebook#2188):
//! every case of `standard_history/1` to `/7` runs from its inputs alone through
//! `check_as`, whose six properties must equal the case's `expected` block, and,
//! for every standard card given its policy, anchor and deal entries, through
//! `derive_card_as`, which must rebuild the case's card. Go's
//! `standardhistory/vectors_test.go` and Python's
//! `test_standard_history_v0_vectors.py` run the same cases.

use actionstate_deal::standard_history_card::{
    derive_business_card, derive_card_as, finality, is_derivation, outcome, AsOf, Challenge,
    Policy, Window, DERIVATIONS, DERIVATION_4, DERIVATION_5, DERIVATION_6, DERIVATION_7,
    DERIVATION_8, DERIVATION_9,
};
use actionstate_deal::standard_history_check::{check_as, check_reported, is_standard, PROPERTIES};
use serde_json::{json, Value};

const FILES: [&str; 10] = [
    "vectors.json",
    "vectors-2.json",
    "vectors-3.json",
    "vectors-4.json",
    "vectors-5.json",
    "vectors-6.json",
    "vectors-7.json",
    "vectors-8.json",
    "vectors-9.json",
    "finality-7.json",
];

fn load(file: &str) -> Value {
    let path = format!(
        "{}/../../testdata/standard-history-v0/{file}",
        env!("CARGO_MANIFEST_DIR")
    );
    serde_json::from_slice(&std::fs::read(&path).expect(&path)).expect("JSON")
}

fn cases(file: &str) -> Vec<Value> {
    load(file)["cases"].as_array().expect("cases").clone()
}

fn all_cases() -> Vec<Value> {
    FILES[..9].iter().flat_map(|f| cases(f)).collect()
}

fn case(file: &str, id: &str) -> Value {
    cases(file)
        .into_iter()
        .find(|c| c["id"] == id)
        .unwrap_or_else(|| panic!("no case {id}"))
}

fn token(c: &Value) -> &str {
    c["inputs"]["derivation"]
        .as_str()
        .unwrap_or("standard_history/1")
}

type Edit = Box<dyn Fn(&mut Value)>;
type Props = Result<Vec<(&'static str, &'static str)>, String>;

fn check(c: &Value) -> Props {
    let i = &c["inputs"];
    let deals = i
        .get("deals")
        .map(|d| d.as_array().expect("deals").as_slice());
    let reports: Vec<&str> = i["settlement_reports"]
        .as_array()
        .into_iter()
        .flatten()
        .filter_map(Value::as_str)
        .collect();
    check_reported(
        token(c),
        &i["card"],
        i.get("policy"),
        i.get("as_of"),
        deals,
        &reports,
    )
    .map_err(|e| e.to_string())
}

fn derivable(c: &Value) -> bool {
    c["expected"]["standard"] == true
        && ["policy", "as_of", "deals"]
            .iter()
            .all(|k| c["inputs"].get(k).is_some())
}

fn derive_as(derivation: &str, c: &Value) -> Result<Value, String> {
    let i = &c["inputs"];
    let window = &i["policy"]["window"];
    let window = if window.get("all").is_some() {
        Window::All
    } else {
        Window::Months(window["months"].as_u64().expect("months"))
    };
    let text = |v: &Value| v.as_str().map(str::to_string);
    let as_of = AsOf {
        anchor: text(&i["as_of"]["anchor"]).unwrap(),
        anchor_time: text(&i["as_of"]["anchor_time"]).unwrap(),
        first_checkpoint_time: text(&i["as_of"]["first_checkpoint_time"]).unwrap(),
        coverage_start_time: text(&i["as_of"]["coverage_start_time"]),
    };
    let policy = Policy {
        digest: text(&i["policy"]["digest"]).unwrap(),
        window,
    };
    let deals = i["deals"].as_array().unwrap();
    let bytes = if i["card"].get("holder_business").is_some() {
        derive_business_card(&as_of, &policy, deals)
    } else {
        derive_card_as(
            derivation,
            i["card"]["holder_kind"].as_str().unwrap(),
            i["card"]["controller_class"].as_str().unwrap(),
            &as_of,
            &policy,
            deals,
        )
    }
    .map_err(|e| e.to_string())?;
    Ok(serde_json::from_slice(&bytes).expect("a card is JSON"))
}

fn derive(c: &Value) -> Result<Value, String> {
    derive_as(token(c), c)
}

#[test]
fn the_corpus_headers_are_as_the_vectors_state() {
    for file in &FILES[..9] {
        let data = load(file);
        assert_eq!(data["spec"], "spec/standard-history-v0.md", "{file}");
        let properties: Vec<&str> = data["properties"]
            .as_array()
            .unwrap()
            .iter()
            .map(|p| p.as_str().unwrap())
            .collect();
        assert_eq!(properties, PROPERTIES, "{file}");
        assert_eq!(
            data["count"],
            data["cases"].as_array().unwrap().len(),
            "{file}"
        );
    }
    for (file, want) in [
        ("vectors-2.json", "standard_history/2"),
        ("vectors-3.json", "standard_history/3"),
        ("vectors-4.json", DERIVATION_4),
        ("vectors-5.json", DERIVATION_5),
        ("vectors-6.json", DERIVATION_6),
        ("vectors-7.json", DERIVATION_7),
        ("vectors-8.json", DERIVATION_8),
        ("vectors-9.json", DERIVATION_9),
    ] {
        assert_eq!(load(file)["derivation"], want, "{file}");
    }
    assert!(all_cases().iter().all(|c| is_derivation(token(c))));
    assert_eq!(DERIVATIONS.len(), 9);
    // Every token has vectors, `/4` to `/8` included.
    let tokens: std::collections::BTreeSet<&str> = DERIVATIONS.into_iter().collect();
    let seen: Vec<Value> = all_cases();
    let seen: std::collections::BTreeSet<&str> = seen.iter().map(token).collect();
    assert_eq!(seen.len(), 9, "{seen:?} of {tokens:?}");
}

#[test]
fn every_case_has_the_properties_the_vectors_state() {
    let mut derived = 0;
    for c in all_cases() {
        let id = c["id"].as_str().unwrap();
        let got = check(&c).unwrap_or_else(|e| panic!("{id}: {e}"));
        let want: Vec<(&str, &str)> = c["expected"]["properties"]
            .as_object()
            .unwrap()
            .iter()
            .map(|(k, v)| (k.as_str(), v.as_str().unwrap()))
            .collect();
        // The properties are in the order a verifier reports them.
        let names: Vec<&str> = got.iter().map(|(k, _)| *k).collect();
        assert_eq!(names, PROPERTIES, "{id}");
        for (name, status) in &got {
            let expected = want.iter().find(|(k, _)| k == name).expect(name).1;
            assert_eq!(*status, expected, "{id}: {name}");
        }
        assert_eq!(is_standard(&got), c["expected"]["standard"] == true, "{id}");
        let fails: Vec<&str> = got
            .iter()
            .filter(|(_, s)| *s == "FAIL")
            .map(|(k, _)| *k)
            .collect();
        let want_fails: Vec<&str> = c["expected"]["fails"]
            .as_array()
            .unwrap()
            .iter()
            .map(|f| f.as_str().unwrap())
            .collect();
        assert_eq!(fails, want_fails, "{id}");
        if derivable(&c) {
            assert_eq!(
                derive(&c).unwrap_or_else(|e| panic!("{id}: {e}")),
                c["inputs"]["card"],
                "{id}"
            );
            derived += 1;
        }
    }
    // The standard cases that carry a policy, anchor and deals: 33 of 182.
    assert_eq!(derived, 33);
}

#[test]
fn a_card_of_another_token_is_not_the_requested_one() {
    // SH §12, §14: a /4 request is not answered by a /3 card, nor the reverse.
    let c = case("vectors-5.json", "shop-purchases-counted");
    let v4 = derive_as(DERIVATION_4, &c).unwrap();
    let v5 = derive(&c).unwrap();
    assert_eq!(
        v4["in_window"],
        json!({"of": 16, "counted": 14, "not_counted": 2})
    );
    assert!(v4.get("shop_preauth").is_none());
    assert_eq!(
        v5["in_window"],
        json!({"of": 16, "counted": 16, "not_counted": 0})
    );
    assert_eq!(v5["shop_preauth"]["of"], 16);
}

#[test]
fn an_unknown_token_is_an_error_not_a_verdict() {
    let c = cases("vectors.json")[0].clone();
    let i = &c["inputs"];
    for bad in [
        "standard_history/10",
        "standard_history/0",
        "history_card/1",
        "",
    ] {
        assert!(
            check_as(bad, &i["card"], None, None, None).is_err(),
            "{bad}"
        );
        assert!(derive_as(bad, &c).is_err(), "{bad}");
    }
}

/// `c` with `deals` changed by `edit`; the case's own `deal` is `deal`.
fn mutated(file: &str, id: &str, edit: impl Fn(&mut Value)) -> Value {
    let mut c = case(file, id);
    edit(&mut c["inputs"]["deals"]);
    c
}

fn deal<'a>(deals: &'a mut Value, reference: &str) -> &'a mut Value {
    deals
        .as_array_mut()
        .unwrap()
        .iter_mut()
        .find(|d| d["deal"] == reference)
        .unwrap_or_else(|| panic!("no deal {reference}"))
}

fn assert_refused(c: &Value, what: &str) {
    assert!(check(c).is_err(), "{what}: check");
    assert!(derive(c).is_err(), "{what}: derive");
}

#[test]
fn a_malformed_v3_deal_entry_is_an_error() {
    let changes = [
        json!({"outcome": "held"}),
        json!({"rows": []}),
        json!({"rows": [{"owed_by": "holder", "status": "agreed"}]}),
        json!({"rows": [{"owed_by": "holder", "status": "not_due", "value": "met"}]}),
        json!({"rows": [{"owed_by": "holder", "status": "ruled", "value": "met"}]}),
        json!({"rows": [{"owed_by": "seller", "status": "not_due"}]}),
        json!({"left_out": "late"}),
        json!({"rows": [{"owed_by": "holder", "status": "agreed", "value": "not_met"}]}),
        json!({"rows": [{"owed_by": "holder", "status": "agreed", "value": "not_met", "remedy": "due"}]}),
        json!({"rows": [{"owed_by": "holder", "status": "not_due", "local": false}]}),
        json!({"rows": [{"owed_by": "holder", "status": "not_due", "value": ""}]}),
        json!({"rows": [{"owed_by": ["x"], "status": []}]}),
    ];
    for change in changes {
        let c = mutated("vectors-3.json", "outcomes-from-rows", |d| {
            let first = &mut d[0];
            for (k, v) in change.as_object().unwrap() {
                first[k] = v.clone();
            }
        });
        assert_refused(&c, &change.to_string());
    }
}

#[test]
fn a_malformed_v4_or_v5_deal_entry_is_an_error() {
    for change in [
        json!({"left_out": "no_witness_time"}),
        json!({"no_witness_time": false}),
        json!({"no_witness_time": "true"}),
    ] {
        for (file, id) in [
            ("vectors-4.json", "no-witness-time-counted"),
            ("vectors-5.json", "shop-purchases-counted"),
        ] {
            let c = mutated(file, id, |d| {
                for (k, v) in change.as_object().unwrap() {
                    d[0][k] = v.clone();
                }
            });
            assert_refused(&c, &format!("{id} {change}"));
        }
    }
}

#[test]
fn a_malformed_v6_entry_is_an_error() {
    let c0 = case("vectors-6.json", "counts-by-kind");
    let first = c0["inputs"]["deals"][0]["deal"]
        .as_str()
        .unwrap()
        .to_string();
    let edits: Vec<(&str, &str, Edit)> = vec![
        (
            "row without kind",
            &first,
            Box::new(|d| {
                d["rows"][0].as_object_mut().unwrap().remove("kind");
            }),
        ),
        (
            "row kind unknown",
            &first,
            Box::new(|d| d["rows"][0]["kind"] = json!("shipping")),
        ),
        (
            "row without stated_by",
            &first,
            Box::new(|d| {
                d["rows"][0].as_object_mut().unwrap().remove("stated_by");
            }),
        ),
        (
            "agreed stated by one",
            &first,
            Box::new(|d| d["rows"][0]["stated_by"] = json!("holder")),
        ),
        (
            "no_statement by holder",
            "deal-316",
            Box::new(|d| d["rows"][0]["stated_by"] = json!("holder")),
        ),
        (
            "waiting stated by both",
            "deal-601",
            Box::new(|d| d["rows"][1]["stated_by"] = json!("both")),
        ),
        (
            "dispute without row_kind",
            "deal-602",
            Box::new(|d| {
                d["disputes"][0].as_object_mut().unwrap().remove("row_kind");
            }),
        ),
        (
            "no returns",
            &first,
            Box::new(|d| {
                d.as_object_mut().unwrap().remove("returns");
            }),
        ),
        (
            "return one side differs",
            "deal-603",
            Box::new(|d| d["returns"][1]["condition"] = json!("differs")),
        ),
        (
            "return recorded_by unknown",
            "deal-603",
            Box::new(|d| d["returns"][1]["recorded_by"] = json!("witness")),
        ),
        (
            "return at not a time",
            "deal-603",
            Box::new(|d| d["returns"][1]["at"] = json!("2026-10-11")),
        ),
        (
            "return without at",
            "deal-603",
            Box::new(|d| {
                d["returns"][1].as_object_mut().unwrap().remove("at");
            }),
        ),
        (
            "row status a list",
            &first,
            Box::new(|d| d["rows"][0]["status"] = json!([])),
        ),
        (
            "row status an object",
            &first,
            Box::new(|d| d["rows"][0]["status"] = json!({})),
        ),
        (
            "return with an extra member",
            "deal-603",
            Box::new(|d| d["returns"][1]["x"] = json!(1)),
        ),
    ];
    for (name, reference, edit) in edits {
        let mut c = c0.clone();
        edit(deal(&mut c["inputs"]["deals"], reference));
        assert_ne!(c, c0, "{name}: the edit changed nothing");
        assert_refused(&c, name);
    }
}

fn row(owed_by: &str, status: &str, value: Option<&str>, remedy: Option<&str>) -> Value {
    let mut r = json!({"owed_by": owed_by, "status": status});
    if let Some(v) = value {
        r["value"] = json!(v);
    }
    if let Some(v) = remedy {
        r["remedy"] = json!(v);
    }
    r
}

#[test]
fn the_v3_outcome_rules_hold() {
    // SH §11.3: only rows the holder owed make a deal did_not_hold, a ruling
    // the holder did not honour comes first, and a row not reached or not
    // final makes it undecided unless did_not_hold applies.
    let cases: Vec<(Vec<Value>, &str)> = vec![
        (
            vec![row(
                "counterparty",
                "uncontested",
                Some("not_met"),
                Some("none"),
            )],
            "held",
        ),
        (
            vec![
                row(
                    "counterparty",
                    "ruled",
                    Some("not_met"),
                    Some("not_honoured"),
                ),
                row("holder", "agreed", Some("met"), None),
            ],
            "held",
        ),
        (
            vec![row(
                "counterparty",
                "agreed_so_far",
                Some("not_met"),
                Some("none"),
            )],
            "undecided",
        ),
        (
            vec![row("counterparty", "waiting", Some("not_met"), None)],
            "undecided",
        ),
        (
            vec![
                row("holder", "agreed", Some("met"), None),
                row("counterparty", "not_reached", None, None),
            ],
            "undecided",
        ),
        (
            vec![
                row("holder", "agreed", Some("not_met"), Some("none")),
                row("counterparty", "not_reached", None, None),
            ],
            "did_not_hold",
        ),
        (
            vec![
                row("holder", "ruled", Some("not_met"), Some("not_honoured")),
                row("counterparty", "in_dispute", None, None),
            ],
            "did_not_hold",
        ),
        (
            vec![
                row("holder", "agreed", Some("not_met"), Some("none")),
                row("counterparty", "in_dispute", None, None),
            ],
            "did_not_hold",
        ),
        (
            vec![
                row("holder", "agreed_so_far", Some("not_met"), Some("none")),
                row("counterparty", "in_dispute", None, None),
            ],
            "undecided",
        ),
        (
            vec![
                row("holder", "agreed_so_far", Some("not_met"), Some("none")),
                row("counterparty", "not_due", None, None),
            ],
            "did_not_hold",
        ),
        (
            vec![
                row("holder", "agreed_so_far", Some("met"), None),
                row("counterparty", "agreed", Some("met"), None),
            ],
            "undecided",
        ),
    ];
    for (rows, want) in cases {
        assert_eq!(outcome(&rows).0, want, "{rows:?}");
    }
}

#[test]
fn a_did_not_hold_deal_is_remedied_only_when_every_unmet_row_is() {
    // SH §11.4, whatever the order of the rows.
    for (remedies, detail) in [
        (["none", "made"], None),
        (["due", "made"], None),
        (["made", "made"], Some("remedied")),
        (["made", "not_honoured"], Some("not_honoured")),
        (["none", "not_honoured"], Some("not_honoured")),
        (["due", "not_honoured"], Some("not_honoured")),
    ] {
        let rows: Vec<Value> = remedies
            .iter()
            .map(|r| row("holder", "ruled", Some("not_met"), Some(r)))
            .collect();
        let reversed: Vec<Value> = rows.iter().rev().cloned().collect();
        let unruled = row("holder", "agreed", Some("not_met"), Some("made"));
        let mixed: Vec<Value> = std::iter::once(unruled)
            .chain(rows.iter().cloned())
            .collect();
        for rs in [rows, reversed, mixed] {
            assert_eq!(outcome(&rs), ("did_not_hold", detail), "{rs:?}");
        }
    }
}

#[test]
fn a_shelf_as_of_without_its_anchor_time_is_an_error() {
    let c = case("vectors-3.json", "outcomes-without-shelf");
    let mut as_of = c["inputs"]["as_of"].clone();
    as_of.as_object_mut().unwrap().remove("anchor_time");
    assert!(check_as(
        "standard_history/3",
        &c["inputs"]["card"],
        None,
        Some(&as_of),
        None
    )
    .is_err());
}

#[test]
fn an_asset_scale_is_a_json_integer_from_0_to_255() {
    // SR "Amounts": `-0` is 0; a fraction, an exponent, a negative scale and
    // 256 are not a scale.
    let c = cases("vectors.json")[0].clone();
    assert!(c["inputs"]["deals"][0]["amount"]
        .get("assetScale")
        .is_some());
    for (text, ok) in [
        ("-0", true),
        ("0", true),
        ("255", true),
        ("256", false),
        ("-1", false),
        ("0.0", false),
        ("1e0", false),
    ] {
        let mut c = c.clone();
        c["inputs"]["deals"][0]["amount"]["assetScale"] = serde_json::from_str(text).unwrap();
        assert_eq!(derive(&c).is_ok(), ok, "{text}");
    }
}

#[test]
fn a_property_report_is_standard_only_when_every_property_is_there_and_not_failed() {
    let pass = [
        ("card_form", "PASS"),
        ("counts_integral", "PASS"),
        ("denominator", "PASS"),
        ("window_from_policy", "NOT_CHECKED"),
        ("as_of", "PASS"),
        ("counts_recompute", "NOT_CHECKED"),
    ];
    assert!(is_standard(&pass));
    // A property missing, failed, unknown or not checked where it must pass.
    assert!(!is_standard(&pass[..5]));
    // A repeated name cannot hide a failed row behind the first.
    let mut repeated = pass.to_vec();
    repeated.push(("as_of", "FAIL"));
    assert!(!is_standard(&repeated));
    let mut failed = pass;
    failed[3].1 = "FAIL";
    assert!(!is_standard(&failed));
    let mut unknown = pass;
    unknown[4].1 = "UNKNOWN";
    assert!(!is_standard(&unknown));
    let mut unchecked = pass;
    unchecked[2].1 = "NOT_CHECKED";
    assert!(!is_standard(&unchecked));
}

#[test]
fn a_malformed_v7_dispute_finality_is_an_error() {
    let edits: Vec<(&str, &str, Edit)> = vec![
        (
            "missing",
            "deal-302",
            Box::new(|d| {
                d["disputes"][0].as_object_mut().unwrap().remove("finality");
            }),
        ),
        (
            "in another case",
            "deal-302",
            Box::new(|d| {
                let f = d["disputes"][0]
                    .as_object_mut()
                    .unwrap()
                    .remove("finality")
                    .unwrap();
                d["disputes"][0]["FINALITY"] = f;
            }),
        ),
        (
            "unknown",
            "deal-302",
            Box::new(|d| d["disputes"][0]["finality"] = json!("pending")),
        ),
        (
            "not a string",
            "deal-302",
            Box::new(|d| d["disputes"][0]["finality"] = json!([])),
        ),
        (
            "final on an open one",
            "deal-307",
            Box::new(|d| d["disputes"][0]["finality"] = json!("final")),
        ),
        (
            "none on a ruled one",
            "deal-302",
            Box::new(|d| d["disputes"][0]["finality"] = json!("none")),
        ),
        (
            "provisional on withdrawn",
            "deal-307",
            Box::new(|d| {
                d["disputes"][0]["outcome"] = json!("withdrawn");
                d["disputes"][0]["finality"] = json!("provisional");
            }),
        ),
    ];
    for (name, reference, edit) in edits {
        let c = mutated("vectors-7.json", "provisional-and-final", |d| {
            edit(deal(d, reference))
        });
        assert_refused(&c, name);
    }
}

#[test]
fn a_return_with_no_time_is_in_the_window() {
    // SH §15.3.
    let id = "provisional-and-final";
    let mut c = case("vectors-7.json", id);
    let before = derive(&c).unwrap()["returns"].clone();
    let bought = c["inputs"]["deals"]
        .as_array_mut()
        .unwrap()
        .iter_mut()
        .find(|d| d["role"] == "bought")
        .expect("a bought deal");
    bought["returns"]
        .as_array_mut()
        .unwrap()
        .push(json!({"at": null, "recorded_by": "buyer", "condition": "used"}));
    let after = derive(&c).unwrap()["returns"].clone();
    assert_eq!(
        after["of"].as_u64(),
        Some(before["of"].as_u64().unwrap() + 1)
    );
    assert_eq!(
        after["buyer_only"].as_u64(),
        Some(before["buyer_only"].as_u64().unwrap() + 1)
    );
}

#[test]
fn finality_follows_the_vectors() {
    for c in cases("finality-7.json") {
        let r = &c["inputs"]["ruling"];
        let challenges: Vec<Challenge> = r["challenges"]
            .as_array()
            .unwrap()
            .iter()
            .map(|x| Challenge {
                at: x["at"].as_str().unwrap().into(),
                decided_at: x["decided_at"].as_str().map(str::to_string),
            })
            .collect();
        let got = finality(
            r["final"] == true,
            r["challenge_by"].as_str(),
            &challenges,
            c["inputs"]["at"].as_str().unwrap(),
        );
        assert_eq!(got.unwrap(), c["expected"], "{}", c["id"]);
    }
}

#[test]
fn finality_refuses_a_time_that_is_not_one_whatever_the_mark() {
    let at = "2026-10-01T00:00:00Z";
    let by = "2026-10-20T12:00:00Z";
    let soon = |decided: Option<&str>, made: &str| {
        vec![Challenge {
            at: made.into(),
            decided_at: decided.map(str::to_string),
        }]
    };
    for is_final in [true, false] {
        assert!(finality(is_final, Some("tomorrow"), &[], at).is_err());
        assert!(finality(is_final, Some(by), &soon(None, "soon"), at).is_err());
        assert!(finality(is_final, Some(by), &[], "tomorrow").is_err());
        for bad in ["tomorrow", ""] {
            assert!(finality(is_final, Some(bad), &[], at).is_err(), "{bad:?}");
            assert!(
                finality(
                    is_final,
                    Some(by),
                    &soon(Some(bad), "2026-10-18T12:00:00Z"),
                    at
                )
                .is_err(),
                "{bad:?}"
            );
        }
    }
    // A challenge with no challenge_by cannot keep a ruling provisional.
    assert_eq!(
        finality(true, None, &soon(None, "2026-10-18T12:00:00Z"), at).unwrap(),
        "final"
    );
}

/// SH §17.1, §17.2: a /8 entry whose forums is missing, not the sorted forum
/// classes each once, or names a forum id, or whose dispute has no `answer`
/// of §17.1's values, or `withdrawn` for a dispute not withdrawn, is the
/// caller's error; /7 refuses the /8 member `forums`.
#[test]
fn a_malformed_v8_deal_entry_is_an_error() {
    type Edit = Box<dyn Fn(&mut Value)>;
    let edits: Vec<(&str, &str, Edit)> = vec![
        (
            "forums unsorted",
            "deal-305",
            Box::new(|d| d["forums"] = json!(["external", "auto"])),
        ),
        (
            "forums repeated",
            "deal-305",
            Box::new(|d| d["forums"] = json!(["auto", "auto"])),
        ),
        (
            "forums a forum id",
            "deal-306",
            Box::new(|d| d["forums"] = json!(["forum-7f3a"])),
        ),
        (
            "forums not an array",
            "deal-306",
            Box::new(|d| d["forums"] = json!("rail")),
        ),
        (
            "forums null",
            "deal-306",
            Box::new(|d| d["forums"] = Value::Null),
        ),
        (
            "forums missing",
            "deal-306",
            Box::new(|d| {
                d.as_object_mut().unwrap().remove("forums");
            }),
        ),
        (
            "answer missing",
            "deal-308",
            Box::new(|d| {
                d["disputes"][0].as_object_mut().unwrap().remove("answer");
            }),
        ),
        (
            "answer unknown",
            "deal-308",
            Box::new(|d| d["disputes"][0]["answer"] = json!("late")),
        ),
        (
            "answer a boolean",
            "deal-308",
            Box::new(|d| d["disputes"][0]["answer"] = json!(true)),
        ),
        (
            "answer null",
            "deal-308",
            Box::new(|d| d["disputes"][0]["answer"] = Value::Null),
        ),
        (
            "withdrawn not withdrawn",
            "deal-308",
            Box::new(|d| d["disputes"][0]["answer"] = json!("withdrawn")),
        ),
        (
            "withdrawn and waiting",
            "deal-308",
            Box::new(|d| {
                let x = &mut d["disputes"][0];
                x["outcome"] = json!("withdrawn");
                x["finality"] = json!("none");
                x["answer"] = json!("waiting");
            }),
        ),
    ];
    for (name, reference, edit) in edits {
        let c = mutated("vectors-8.json", "seller-tallies", |d| {
            edit(deal(d, reference))
        });
        assert_refused(&c, name);
    }
    let mut c = case("vectors-8.json", "seller-tallies");
    c["inputs"]["derivation"] = json!(DERIVATION_7);
    assert!(derive(&c).is_err(), "a /7 entry with forums");
}

/// SH §18.2: at one `agreed_at` the lowest deal reference holds the settlement,
/// whatever the order given, and an entry given twice holds it once.
#[test]
fn one_settlement_one_row_on_a_tie_and_on_a_repeated_entry() {
    let mut c = cases("vectors-9.json")[0].clone();
    let (mut first, row) = c["inputs"]["deals"]
        .as_array()
        .unwrap()
        .iter()
        .find_map(|d| {
            let rows = d["rows"].as_array()?;
            let row = rows.iter().find(|r| r["settlement"].is_string())?;
            Some((d.clone(), row.clone()))
        })
        .expect("a settled row");
    first["deal"] = "a".into();
    first["rows"] = Value::Array(vec![row.clone()]);
    first["disputes"] = Value::Array(Vec::new());
    let mut unsettled = row.clone();
    unsettled["settlement"] = Value::Null;
    let mut second = first.clone();
    second["deal"] = "b".into();
    second["rows"] = Value::Array(vec![row, unsettled]);
    c["inputs"]["card"]["holder_business"] = "declared".into();
    for deals in [
        vec![second, first.clone()],
        vec![first.clone(), first.clone()],
    ] {
        c["inputs"]["deals"] = Value::Array(deals);
        let card = derive_as(DERIVATION_9, &c).unwrap();
        assert_eq!(
            card["outside_payment"],
            serde_json::json!({"of": 2, "settled_outside": 1, "no_outside_record": 1})
        );
    }
}
