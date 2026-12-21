// SPDX-License-Identifier: Apache-2.0

//! The deal corpus's `standard_history/1` cards against Go's
//! `standardhistory.Derive`: the cards in
//! `deal/go/dealprofile/testdata/parity-vectors.json` (derived by Go's
//! `TestParityVectors`, and by the Python package) are derived here, byte
//! for byte. The card's other cases are in
//! `evidencebook-deal`'s `tests/standard_history.rs`.

use evidencebook::standard_history as store;
use evidencebook_deal::standard_history_card::{derive_card, AsOf, Policy, Window};
use serde_json::{json, Value};

fn vectors() -> Value {
    serde_json::from_str(include_str!(
        "../../../deal/go/dealprofile/testdata/parity-vectors.json"
    ))
    .unwrap()
}

#[test]
fn a_card_is_the_one_go_derives() {
    let v = vectors();
    let cards = v["cards"].as_array().unwrap();
    assert!(cards.len() >= 5);
    for c in cards {
        let window = &c["policy"]["window"];
        let window = match window["months"].as_u64() {
            Some(n) => Window::Months(n),
            None => {
                assert_eq!(window, &json!({"all": true}));
                Window::All
            }
        };
        let deals: Vec<Value> = c["deals"]
            .as_array()
            .into_iter()
            .flatten()
            .map(|d| serde_json::from_str(d.as_str().unwrap()).unwrap())
            .collect();
        let got = derive_card(
            "person",
            "holder",
            &AsOf {
                anchor: c["as_of"]["anchor"].as_str().unwrap().into(),
                anchor_time: c["as_of"]["anchor_time"].as_str().unwrap().into(),
                first_checkpoint_time: c["as_of"]["first_checkpoint_time"].as_str().unwrap().into(),
                coverage_start_time: None,
            },
            &Policy {
                digest: c["policy"]["digest"].as_str().unwrap().into(),
                window,
            },
            &deals,
        )
        .unwrap();
        // TEMPORARY (evidencebook#1624): the store's copy derives the same
        // octets until capsule-evidence removes it.
        let theirs = store::derive_card(
            "person",
            "holder",
            &store::AsOf {
                anchor: c["as_of"]["anchor"].as_str().unwrap().into(),
                anchor_time: c["as_of"]["anchor_time"].as_str().unwrap().into(),
                first_checkpoint_time: c["as_of"]["first_checkpoint_time"].as_str().unwrap().into(),
            },
            &store::Policy {
                digest: c["policy"]["digest"].as_str().unwrap().into(),
                window: match window {
                    Window::All => store::Window::All,
                    Window::Months(n) => store::Window::Months(n),
                },
            },
            &deals,
        )
        .unwrap();
        assert_eq!(got, theirs, "{}", c["name"]);
        assert_eq!(
            String::from_utf8(got).unwrap(),
            c["card"].as_str().unwrap(),
            "{}",
            c["name"]
        );
    }
}
