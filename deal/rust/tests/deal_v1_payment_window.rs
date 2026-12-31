//! A row whose payment check waits for the window (actionstate#713) fails it
//! once `at` is after `window_end`: the shared cases Go and Python run too.
#![cfg(feature = "shelf")]

use std::collections::BTreeMap;
use std::path::Path;

use actionstate_deal::row_status;
use actionstate_deal::v1::{resolve_row, StatusRow};
use serde_json::Value;

#[test]
fn a_pending_payment_fails_after_the_window() {
    let file: Value = serde_json::from_str(
        &std::fs::read_to_string(
            Path::new(env!("CARGO_MANIFEST_DIR"))
                .join("../../testdata/deal-v1/payment-window/cases.json"),
        )
        .unwrap(),
    )
    .unwrap();
    let cases = file["cases"].as_array().unwrap();
    assert!(!cases.is_empty());
    for case in cases {
        let name = case["name"].as_str().unwrap();
        let row: StatusRow = serde_json::from_value(case["row"].clone()).unwrap();
        let input = resolve_row(&row, case["at"].as_str().unwrap(), &BTreeMap::new()).unwrap();
        assert_eq!(input.check, case["check"].as_str().unwrap(), "{name}");
        let result = row_status::compute(&input).unwrap();
        assert_eq!(result.status, case["status"].as_str().unwrap(), "{name}");
    }
}
