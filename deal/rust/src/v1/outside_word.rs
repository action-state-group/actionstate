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
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub row: Option<String>,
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
    pub fields: Vec<String>,
}

pub(crate) const BASIS_API: &str = "api";
pub(crate) const CHECKED_HOLDER_ALONE: &str = "holder_record_only";

#[cfg(test)]
mod tests {
    use crate::v1::check;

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
            let got = check(&raw).map_err(|e| e.to_string());
            // A refusal's text starts with its stage (Display of StageError).
            let want = c["stage"].as_str().unwrap_or("");
            match (c["valid"].as_bool().unwrap(), got) {
                (true, got) => assert!(got.is_ok(), "{name}: {got:?}"),
                (false, Ok(())) => panic!("{name}: passed"),
                (false, Err(e)) => assert!(e.contains(want), "{name}: want {want}: {e}"),
            }
        }
    }
}
