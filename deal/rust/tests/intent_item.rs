//! The typed intent body reads and writes the item's place and commitment back
//! unchanged (evidencebook#1573), and says the item is named.

use evidencebook_deal::IntentBody;
use serde_json::{json, Value};

const HEX: &str = "aa00000000000000000000000000000000000000000000000000000000000001";

#[test]
fn an_intent_body_round_trips_the_items_place_and_commitment() {
    for input in [
        json!({"verbatim_commitment": HEX, "asked_option": 2, "move": "picked"}),
        json!({"verbatim_commitment": HEX, "asked_item_commitment": HEX, "move": "picked"}),
    ] {
        let body: IntentBody = serde_json::from_value(input.clone()).unwrap();
        assert!(body.names_item());
        assert_eq!(serde_json::to_value(&body).unwrap(), input);
    }
    let plain: IntentBody = serde_json::from_value(json!({"verbatim_commitment": HEX})).unwrap();
    assert!(!plain.names_item());
    let unknown: Result<IntentBody, _> =
        serde_json::from_value::<Value>(json!({"verbatim_commitment": HEX, "asked_places": 2}))
            .and_then(serde_json::from_value);
    assert!(unknown.is_err());
}
