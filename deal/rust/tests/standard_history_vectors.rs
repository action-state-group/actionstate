// SPDX-License-Identifier: Apache-2.0
//! The standard history vectors (`testdata/standard-history-v0`, evidencebook#2188):
//! every case of `standard_history/1` to `/7` runs from its inputs alone through
//! `check_as`, whose six properties must equal the case's `expected` block, and,
//! for every standard card given its policy, anchor and deal entries, through
//! `derive_card_as`, which must rebuild the case's card. Go's
//! `standardhistory/vectors_test.go` and Python's
//! `test_standard_history_v0_vectors.py` run the same cases.

use evidencebook_deal::standard_history_card::{
    derive_card_as, finality, is_derivation, AsOf, Challenge, Policy, Window, DERIVATIONS,
    DERIVATION_4, DERIVATION_5, DERIVATION_6, DERIVATION_7,
};
use evidencebook_deal::standard_history_check::{check_as, is_standard, PROPERTIES};
use serde_json::{json, Value};

const FILES: [&str; 8] = [
    "vectors.json",
    "vectors-2.json",
    "vectors-3.json",
    "vectors-4.json",
    "vectors-5.json",
    "vectors-6.json",
    "vectors-7.json",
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
    FILES[..7].iter().flat_map(|f| cases(f)).collect()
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
    check_as(token(c), &i["card"], i.get("policy"), i.get("as_of"), deals)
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
    let bytes = derive_card_as(
        derivation,
        i["card"]["holder_kind"].as_str().unwrap(),
        i["card"]["controller_class"].as_str().unwrap(),
        &AsOf {
            anchor: text(&i["as_of"]["anchor"]).unwrap(),
            anchor_time: text(&i["as_of"]["anchor_time"]).unwrap(),
            first_checkpoint_time: text(&i["as_of"]["first_checkpoint_time"]).unwrap(),
            coverage_start_time: text(&i["as_of"]["coverage_start_time"]),
        },
        &Policy {
            digest: text(&i["policy"]["digest"]).unwrap(),
            window,
        },
        i["deals"].as_array().unwrap(),
    )
    .map_err(|e| e.to_string())?;
    Ok(serde_json::from_slice(&bytes).expect("a card is JSON"))
}

fn derive(c: &Value) -> Result<Value, String> {
    derive_as(token(c), c)
}

#[test]
fn the_corpus_headers_are_as_the_vectors_state() {
    for file in &FILES[..7] {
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
    ] {
        assert_eq!(load(file)["derivation"], want, "{file}");
    }
    assert!(all_cases().iter().all(|c| is_derivation(token(c))));
    assert_eq!(DERIVATIONS.len(), 7);
    // Every token has vectors, `/4` to `/7` included.
    let tokens: std::collections::BTreeSet<&str> = DERIVATIONS.into_iter().collect();
    let seen: Vec<Value> = all_cases();
    let seen: std::collections::BTreeSet<&str> = seen.iter().map(token).collect();
    assert_eq!(seen.len(), 7, "{seen:?} of {tokens:?}");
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
    // The standard cases that carry a policy, anchor and deals: 20 of 118.
    assert_eq!(derived, 20);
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
        "standard_history/8",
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
    let id = cases("vectors-6.json")[0]["id"]
        .as_str()
        .unwrap()
        .to_string();
    let first = case("vectors-6.json", &id);
    let reference = first["inputs"]["deals"][0]["deal"]
        .as_str()
        .unwrap()
        .to_string();
    let edits: Vec<(&str, Edit)> = vec![
        (
            "row status a list",
            Box::new(|d| d["rows"][0]["status"] = json!([])),
        ),
        (
            "row status an object",
            Box::new(|d| d["rows"][0]["status"] = json!({})),
        ),
        (
            "row kind unknown",
            Box::new(|d| d["rows"][0]["kind"] = json!("other_kind")),
        ),
        (
            "row without kind",
            Box::new(|d| {
                d["rows"][0].as_object_mut().unwrap().remove("kind");
            }),
        ),
        (
            "returns not an array",
            Box::new(|d| d["returns"] = json!("none")),
        ),
        (
            "returns missing",
            Box::new(|d| {
                d.as_object_mut().unwrap().remove("returns");
            }),
        ),
        (
            "a return with a bad side",
            Box::new(|d| {
                d["returns"] = json!([{"at": null, "recorded_by": "nobody", "condition": "used"}])
            }),
        ),
        (
            "a one-sided return that differs",
            Box::new(|d| {
                d["returns"] = json!([{"at": null, "recorded_by": "buyer", "condition": "differs"}])
            }),
        ),
        (
            "a return with an extra member",
            Box::new(|d| {
                d["returns"] =
                    json!([{"at": null, "recorded_by": "buyer", "condition": "used", "x": 1}])
            }),
        ),
        (
            "a return time that is not one",
            Box::new(|d| {
                d["returns"] = json!([{"at": "soon", "recorded_by": "buyer", "condition": "used"}])
            }),
        ),
        (
            "a dispute without row_kind",
            Box::new(|d| {
                if let Some(x) = d["disputes"].as_array_mut().and_then(|a| a.first_mut()) {
                    x.as_object_mut().unwrap().remove("row_kind");
                }
            }),
        ),
    ];
    for (name, edit) in edits {
        let mut c = first.clone();
        edit(deal(&mut c["inputs"]["deals"], &reference));
        // An edit that touches nothing the first deal has (no dispute) is no test.
        if name == "a dispute without row_kind" && c == first {
            continue;
        }
        assert_refused(&c, name);
    }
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
