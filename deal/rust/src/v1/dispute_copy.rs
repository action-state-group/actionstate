//! The dispute copy (PROFILE §10, actionstate#3542): a copy the holder makes
//! for one named decider, under the person's recorded yes. Nothing writes
//! one yet; these are what a reader reads.

use std::collections::BTreeSet;

use serde::{Deserialize, Serialize};

use crate::Ref;

/// The journal record of the yes (Go `TypeDisclosureYes`): inert for act
/// authorization, it travels only as `book.disclosure` of its copy.
pub const TYPE_DISCLOSURE_YES: &str = "disclosure_yes";

/// The body of a disclosure_yes record.
#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct DisclosureYesBody {
    pub agreement: Ref,
    pub reader: DisputeReader,
    pub not_other_party: bool,
    pub reason: String,
    pub side: String,
    pub pack: DisputePack,
    pub rulebook_edition: String,
    pub checkpoints: Vec<DisclosedCheckpoint>,
    pub manifest: Vec<ManifestEntry>,
    pub copy_digest: String,
}

/// The reader: a name, a key, or both.
#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct DisputeReader {
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub name: String,
    #[serde(default, skip_serializing_if = "String::is_empty")]
    pub key: String,
}

/// The readiness pack a copy is cut by.
#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct DisputePack {
    pub pack_id: String,
    pub pack_version: String,
    pub definition_digest: String,
}

/// An evidence checkpoint the yes names.
#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct DisclosedCheckpoint {
    pub log_id: String,
    pub mmr_size: u64,
    pub root: String,
}

/// A record the copy carries; `content` is set on an attachment line only.
#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct ManifestEntry {
    pub digest: String,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub content: Option<bool>,
}

/// Bounds the yes record's JCS bytes.
pub(crate) const MAX_DISCLOSURE_YES: usize = 262_144;

/// Whether the manifest names a record twice.
pub(crate) fn repeated(manifest: &[ManifestEntry]) -> Option<&str> {
    let mut seen = BTreeSet::new();
    manifest
        .iter()
        .find(|m| !seen.insert(m.digest.as_str()))
        .map(|m| m.digest.as_str())
}

#[cfg(test)]
mod tests {
    use crate::v1::check;
    use crate::Error;

    /// Replays Go's vectors (testdata/deal-v1/dispute-copy/disclosure-yes.json).
    #[test]
    fn disclosure_yes_records_match_go() {
        let cases: Vec<serde_json::Value> = serde_json::from_slice(include_bytes!(
            "../../../../testdata/deal-v1/dispute-copy/disclosure-yes.json"
        ))
        .unwrap();
        assert!(cases.len() >= 12);
        for c in cases {
            let name = c["name"].as_str().unwrap();
            let raw = serde_json::to_vec(&c["record"]).unwrap();
            match (c["valid"].as_bool().unwrap(), check(&raw)) {
                (true, got) => assert!(got.is_ok(), "{name}: {got:?}"),
                (false, Ok(())) => panic!("{name}: passed"),
                (false, Err(Error::Stage(e))) => assert_eq!(e.stage, c["stage"], "{name}: {e}"),
                (false, Err(e)) => panic!("{name}: not a stage refusal: {e}"),
            }
        }
    }
}
