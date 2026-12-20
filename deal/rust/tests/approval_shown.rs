//! The typed approval body reads and writes the labels the host showed back
//! unchanged (evidencebook#1569).

use evidencebook_deal::ApprovalBody;
use serde_json::json;

const HEX: &str = "aa00000000000000000000000000000000000000000000000000000000000001";

#[test]
fn an_approval_body_round_trips_the_shown_options() {
    let input = json!({"choice": "proceed", "proceed": true, "approver": "user", "said_commitment": HEX,
        "shown_options": {"hold": "Don't buy", "proceed": "Buy anyway"}});
    let body: ApprovalBody = serde_json::from_value(input.clone()).unwrap();
    assert_eq!(
        body.shown_options.as_ref().unwrap()["proceed"],
        "Buy anyway"
    );
    assert_eq!(serde_json::to_value(&body).unwrap(), input);
}
