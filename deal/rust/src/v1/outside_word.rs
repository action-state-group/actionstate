//! An outside party's word (PROFILE, "An outside party's word"; proposed,
//! actionstate#3559): a journal evidence record whose body names the party's
//! role. It is shown with its name and never changes a row's status.

use serde::{Deserialize, Serialize};

/// The body of such a record (Go `OutsideWordBody`).
#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct OutsideWordBody {
    pub source: String,
    pub verified: bool,
    pub role: String,
    /// Left out when empty, as Go's `omitzero`.
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub row: String,
    pub basis: String,
    pub checked: String,
    pub tie: OutsideTie,
    pub detail_commitment: String,
}

/// How the word is tied to the deal: `fields` names the kinds of field that
/// matched, never their values.
#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct OutsideTie {
    pub how: String,
    /// `None` is Go's nil slice, which reads and writes `null`.
    pub fields: Option<Vec<String>>,
}

/// The one basis a check goes with (Go `checkedBasis`); `holder_record_only`
/// goes with any.
pub(crate) fn checked_basis(checked: &str) -> Option<&'static str> {
    match checked {
        "signed_by_them" => Some("signed"),
        "sender_signature_checked" => Some("email"),
        _ => None,
    }
}

#[cfg(test)]
mod tests {
    use crate::v1::{check, decode};
    use crate::Error;

    /// Replays Go's vectors (testdata/deal-v1/outside-word/records.json).
    #[test]
    fn outside_word_records_match_go() {
        let cases: Vec<serde_json::Value> = serde_json::from_slice(include_bytes!(
            "../../../../testdata/deal-v1/outside-word/records.json"
        ))
        .unwrap();
        assert!(cases.len() >= 11);
        for c in cases {
            let name = c["name"].as_str().unwrap();
            let raw = serde_json::to_vec(&c["record"]).unwrap();
            assert_eq!(
                decode(&raw).is_ok(),
                c["decodes"].as_bool().unwrap(),
                "{name}: decode"
            );
            match (c["valid"].as_bool().unwrap(), check(&raw)) {
                (true, got) => assert!(got.is_ok(), "{name}: {got:?}"),
                (false, Ok(())) => panic!("{name}: passed"),
                (false, Err(Error::Stage(e))) => assert_eq!(e.stage, c["stage"], "{name}: {e}"),
                (false, Err(e)) => panic!("{name}: not a stage refusal: {e}"),
            }
        }
    }
}
