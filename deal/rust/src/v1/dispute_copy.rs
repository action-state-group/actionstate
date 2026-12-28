//! The dispute copy (PROFILE §10, actionstate#3542): a copy the holder makes
//! for one named decider, under the person's recorded yes. Nothing writes
//! one yet; these are what a reader reads.

use std::collections::{BTreeMap, BTreeSet};

use serde::{Deserialize, Serialize};
use serde_json::Value;
use sha2::{Digest, Sha256};

use super::book::verify_book;
use super::check::{check_text, no_floats, stage_err};
use super::names::{LEG_PAYER, PROFILE, ROLE_BUYER, ROLE_SELLER};
use super::record::{decode, Body, Record};
use super::report_bundle::{journal_record, object, verify_bundle, words_checkpoint, ReportBundle};
use super::report_verify::{ReportRead, STAGE_REPORT};
use super::sent::verify_sent;
use super::types::{Row, StatementItem};
use crate::names::REPORT_EXTENSION;
use crate::Error;
use crate::Ref;
use boon::{Compiler, Schemas};
use capsule_evidence_store::canonical::jcs;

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

/// A dispute report's rows, apart from the agreement's status rows.
#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct ReportReadiness {
    pub pack: DisputePack,
    pub rulebook_edition: String,
    pub reason: String,
    pub side: String,
    pub rows: Vec<ReadinessRow>,
}

/// One dispute row: the holder's verdict, and the records that are evidence
/// for it when the copy discloses them.
#[derive(Clone, Debug, PartialEq, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
pub struct ReadinessRow {
    pub id: String,
    pub verdict: String,
    pub disclosed: bool,
    #[serde(default, skip_serializing_if = "Option::is_none")]
    pub records: Option<Vec<String>>,
}

/// The rows are the definition's for the reason and side.
pub const ROW_SET_MATCHED: &str = "matched";
/// The reader holds no definition.
pub const ROW_SET_NOT_EVALUABLE: &str = "not_evaluable";

/// A verified dispute copy (Go `DisputeRead`). `yes` is the holder's record of
/// an answer, not proof a person gave it.
#[derive(Clone, Debug)]
pub struct DisputeRead {
    pub report: ReportRead,
    pub yes: DisclosureYesBody,
    pub at: String,
    pub row_set: &'static str,
    /// The ids of the rows whose verdict is checked against the copy's records
    /// (rule 17). Each row is here or in `stated`.
    pub checked: Vec<String>,
    /// The ids of the rows whose verdict is stated by the sender, not checked.
    pub stated: Vec<String>,
}

const MAX_READINESS_ROWS: usize = 256;
const MAX_ROW_RECORDS: usize = 64;
const PAYLOADS_EXTENSION: &str = "evidencebook/payloads";
const BUNDLE_MEMBERS: [&str; 9] = [
    "bundle_kind",
    "bundle_version",
    "checkpoint",
    "completeness",
    "disclosures",
    "extensions",
    "records",
    "root",
    "verification",
];

fn bad(m: impl std::fmt::Display) -> Error {
    stage_err(STAGE_REPORT, format!("the dispute copy: {m}"))
}

fn sha256_hex(b: &[u8]) -> String {
    hex::encode(Sha256::digest(b))
}

/// Reads a whole dispute copy (Go `VerifyDisputeCopy`, PROFILE §10): the
/// report and its extension, the recorded yes and its proof, that the file is
/// the one the yes names, and that it carries nothing the yes does not.
/// `definition` is the compiled readiness pack the reader holds. The Evidence
/// Bundle's own proofs are the bundle verifier's.
pub fn verify_dispute_copy(bundle: &[u8], definition: Option<&[u8]>) -> Result<DisputeRead, Error> {
    check_text(bundle)?;
    let mut doc: Value = serde_json::from_slice(bundle).map_err(bad)?;
    let top = doc.as_object().ok_or_else(|| bad("not an object"))?;
    if let Some(name) = top.keys().find(|n| !BUNDLE_MEMBERS.contains(&n.as_str())) {
        return Err(bad(format!("the bundle has a member {name:?}")));
    }
    let exts = top.get("extensions").and_then(Value::as_object);
    let allowed = [PROFILE, REPORT_EXTENSION, PAYLOADS_EXTENSION];
    if let Some(name) = exts
        .into_iter()
        .flat_map(|e| e.keys())
        .find(|n| !allowed.contains(&n.as_str()))
    {
        return Err(bad(format!("the bundle has an extension {name:?}")));
    }
    let (Some(ext), Some(report)) = (
        exts.and_then(|e| e.get(PROFILE)),
        exts.and_then(|e| e.get(REPORT_EXTENSION)),
    ) else {
        return Err(bad(format!(
            "the bundle carries no {PROFILE} or no {REPORT_EXTENSION} extension"
        )));
    };
    no_floats(&doc, "$")?;
    shape(&doc).map_err(bad)?;
    let ext_bytes = serde_json::to_vec(ext).map_err(bad)?;
    let report_bytes = serde_json::to_vec(report).map_err(bad)?;
    let read = verify_bundle(&report_bytes, &ext_bytes, true)?;
    let r = &read.report;
    let x = ReportBundle::deserialize(ext).map_err(bad)?;
    let book = x.book.unwrap_or_default();
    let agreement = book.agreement.as_ref().ok_or_else(|| bad("no agreement"))?;
    let first = verify_book(&serde_json::to_vec(agreement).map_err(bad)?)?;
    let Body::Agree(ag) = &first.record.body else {
        return Err(bad("the first record is not an agreement"));
    };

    let d = object(
        book.disclosure.as_ref().unwrap_or(&Value::Null),
        &[
            "checkpoint",
            "record_id",
            "record",
            "header",
            "capsule",
            "inclusion",
        ],
        &[],
        "book.disclosure",
    )
    .map_err(bad)?;
    let checkpoint = words_checkpoint(&d["checkpoint"], &ag.checkpoint_key)
        .map_err(|e| bad(format!("the yes's checkpoint: {e}")))?;
    journal_record(d, &checkpoint).map_err(|e| bad(format!("the yes: {e}")))?;
    let raw = serde_json::to_vec(&d["record"]).map_err(bad)?;
    let rec = decode(&raw).map_err(|e| bad(format!("the yes: {e}")))?;
    let Body::DisclosureYes(yes) = &rec.body else {
        return Err(bad(format!(
            "book.disclosure holds a {} record",
            rec.block.record_type
        )));
    };

    // The file is the one the yes names. The yes's header goes with it, so it
    // is read first: the journal writes no subject_ref, and one that is there
    // names this deal.
    if let Some(book) = doc
        .pointer_mut("/extensions/x-deal-v1/book")
        .and_then(Value::as_object_mut)
    {
        let subject = book
            .get("disclosure")
            .and_then(|d| d["header"].get("subject_ref"));
        if subject.is_some_and(|s| *s != *r.deal_id) {
            return Err(bad("the yes is filed under another deal"));
        }
        book.remove("disclosure");
    }
    if sha256_hex(&jcs(&doc)?) != yes.copy_digest {
        return Err(bad("the file is not the copy the yes names (copy_digest)"));
    }

    if rec.block.deal_id != r.deal_id {
        return Err(bad("the yes is of another deal than the report's"));
    }
    if yes.agreement.digest != first.digest {
        return Err(bad("the yes names another agreement"));
    }
    let at = &r.deal_checkpoint;
    if !yes
        .checkpoints
        .iter()
        .any(|c| c.log_id == at.log_id && c.mmr_size == at.mmr_size && c.root == at.root)
    {
        return Err(bad(
            "the report rests on a checkpoint the yes does not name",
        ));
    }
    if !yes.reader.key.is_empty() && ag.counterparty_key.value() == Some(&yes.reader.key) {
        return Err(bad(
            "the reader the yes names is the other party of the deal",
        ));
    }

    // Every record the copy carries is one the yes names, and no other.
    let mut carried = BTreeSet::from([first.digest.clone()]);
    let other = if ag.role == ROLE_BUYER {
        ROLE_SELLER
    } else {
        ROLE_BUYER
    };
    let mut pairs: Vec<_> = book.relied_on.iter().flatten().collect();
    pairs.sort_by_key(|(id, _)| *id);
    let mut records = Vec::new();
    for (_, pair) in pairs {
        let b = verify_book(&serde_json::to_vec(pair).map_err(bad)?)?;
        carried.insert(b.digest);
        // A record of neither party states no fact.
        // The counterparty's key first, as Go's role map has it.
        if ag.counterparty_key.value() == Some(&b.key_id) {
            records.push((other.to_string(), b.record));
        } else if b.key_id == first.key_id {
            records.push((ag.role.clone(), b.record));
        }
    }
    let mut offered = Vec::new();
    if let Some(offer) = &book.offer {
        let sent = verify_sent(&serde_json::to_vec(offer).map_err(bad)?, None)?;
        carried.insert(sent.digest);
        if let Body::Propose(p) = sent.record.body {
            offered = p.terms_rows.rows;
        }
    }
    let mut named = BTreeSet::new();
    for m in &yes.manifest {
        if m.content.is_some() {
            return Err(bad(
                "the manifest says whether bytes go of a record that has none",
            ));
        }
        if !carried.contains(&m.digest) {
            return Err(bad(format!(
                "the yes names the record {}, which the copy does not carry",
                m.digest
            )));
        }
        named.insert(m.digest.clone());
    }
    if let Some(digest) = carried.difference(&named).next() {
        return Err(bad(format!(
            "the copy carries the record {digest}, which the yes does not name"
        )));
    }
    disclosures(&doc, &named, &r.deal_id).map_err(bad)?;
    capsules(&doc).map_err(bad)?;
    payloads(doc["extensions"].get(PAYLOADS_EXTENSION), &named).map_err(bad)?;
    let readiness = r.readiness.as_ref().ok_or_else(|| bad("no readiness"))?;
    let (row_set, rows) =
        check_readiness(readiness, yes, &first.digest, definition).map_err(bad)?;
    let (checked, stated) = check_verdicts(
        &readiness.rows,
        &rows,
        &dispute_facts(&yes.reason, &offered, &records),
    )
    .map_err(bad)?;
    Ok(DisputeRead {
        checked,
        stated,
        yes: yes.clone(),
        at: rec.block.at.clone(),
        row_set,
        report: read,
    })
}

const SCHEMA: &[u8] =
    include_bytes!("../../schemas/vendor/x-deal-v1/x-deal-v1-dispute-copy.schema.json");
const SCHEMA_ID: &str =
    "https://agentactioncapsule.org/profiles/x-deal-v1/dispute-copy.schema.json";

/// Refuses a container of the copy that is not its closed shape.
fn shape(doc: &Value) -> Result<(), String> {
    let mut schema: Value = serde_json::from_slice(SCHEMA).map_err(|e| e.to_string())?;
    crate::schema::re2_patterns(&mut schema)?;
    let mut schemas = Schemas::new();
    let mut compiler = Compiler::new();
    compiler
        .add_resource(SCHEMA_ID, schema)
        .map_err(|e| e.to_string())?;
    let index = compiler
        .compile(SCHEMA_ID, &mut schemas)
        .map_err(|e| e.to_string())?;
    schemas
        .validate(doc, index)
        .map_err(|e| format!("its shape: {e}"))
}

/// Each Capsule in records is its pair's, which the pair's verification reads.
fn capsules(doc: &Value) -> Result<(), String> {
    let book = &doc["extensions"][PROFILE]["book"];
    let pairs: BTreeMap<&str, &Value> = [&book["agreement"], &book["offer"]]
        .into_iter()
        .chain(
            book["relied_on"]
                .as_object()
                .into_iter()
                .flat_map(|m| m.values()),
        )
        .filter_map(|p| Some((p["record"]["capsule_id"].as_str()?, &p["record"])))
        .collect();
    for capsule in doc["records"].as_array().into_iter().flatten() {
        let id = capsule["capsule_id"].as_str().unwrap_or_default();
        // The bundle's Capsule is the pair's, with or without the two members
        // the pair's signature adds.
        let same = pairs.get(id).is_some_and(|pair| {
            let mut unsigned = (*pair).clone();
            if let Some(o) = unsigned.as_object_mut() {
                o.remove("signature");
                o.remove("key_id");
            }
            *pair == capsule || unsigned == *capsule
        });
        if !same {
            return Err(format!(
                "the Capsule {id} is not the one its record is carried with"
            ));
        }
    }
    Ok(())
}

/// The log's records are those the bundle discloses, and
/// each disclosed header is of a named record of this deal.
fn disclosures(doc: &Value, named: &BTreeSet<String>, deal_id: &str) -> Result<(), String> {
    let all = doc["disclosures"]
        .as_object()
        .ok_or("no disclosures object")?;
    for (id, one) in all {
        let header = &one["agent_input"];
        if header["payload_commitments"]
            .as_array()
            .into_iter()
            .flatten()
            .any(|p| p.as_str().is_none_or(|p| !named.contains(p)))
        {
            return Err(format!(
                "the disclosure {id} is of a record the yes does not name"
            ));
        }
        if header["subject_ref"] != *deal_id || header["book_id"] != doc["checkpoint"]["log_id"] {
            return Err(format!("the disclosure {id} is of another deal or log"));
        }
    }
    let mut carried = BTreeSet::new();
    for capsule in doc["records"].as_array().into_iter().flatten() {
        let id = capsule["capsule_id"].as_str().unwrap_or_default();
        if !all.contains_key(id) || !carried.insert(id) {
            return Err(format!(
                "the bundle carries the Capsule {id} of a record it does not disclose, or twice"
            ));
        }
    }
    if doc["root"].as_str().is_none_or(|r| !carried.contains(r)) {
        return Err("the bundle's root is no record it carries".into());
    }
    Ok(())
}

/// Each carried payload is of a named record, keyed by its digest.
fn payloads(v: Option<&Value>, named: &BTreeSet<String>) -> Result<(), String> {
    use base64::Engine as _;
    let Some(v) = v else { return Ok(()) };
    let all = v
        .as_object()
        .ok_or("evidencebook/payloads is not an object")?;
    for (digest, one) in all {
        let raw = one.as_str().and_then(|s| {
            base64::engine::general_purpose::URL_SAFE_NO_PAD
                .decode(s)
                .ok()
        });
        if raw.is_none_or(|raw| sha256_hex(&raw) != *digest) || !named.contains(digest) {
            return Err("the bundle carries a payload of a record the yes does not name".into());
        }
    }
    Ok(())
}

fn check_readiness(
    rd: &ReportReadiness,
    yes: &DisclosureYesBody,
    agreement: &str,
    definition: Option<&[u8]>,
) -> Result<(&'static str, Vec<DefinitionRow>), String> {
    if rd.pack != yes.pack
        || rd.rulebook_edition != yes.rulebook_edition
        || rd.reason != yes.reason
        || rd.side != yes.side
    {
        return Err("the readiness member's pack, edition, reason or side is not the yes's".into());
    }
    if rd.rows.len() > MAX_READINESS_ROWS {
        return Err(format!(
            "readiness.rows is a list of 0 to {MAX_READINESS_ROWS} rows"
        ));
    }
    let manifest: BTreeSet<&str> = yes.manifest.iter().map(|m| m.digest.as_str()).collect();
    let mut used = BTreeSet::from([agreement]);
    let mut ids = BTreeSet::new();
    for row in &rd.rows {
        let id = row.id.as_str();
        if id.is_empty() || !ids.insert(id) {
            return Err(format!("a readiness row has no id or the id {id:?} twice"));
        }
        if !["met", "not_met", "not_evaluable", "does_not_apply"].contains(&row.verdict.as_str()) {
            return Err(format!("row {id:?}: verdict {:?}", row.verdict));
        }
        if !row.disclosed && row.records.is_some() {
            return Err(format!(
                "row {id:?}: records on a row that is not disclosed"
            ));
        }
        let records = row.records.as_deref().unwrap_or_default();
        if row.disclosed && (records.is_empty() || records.len() > MAX_ROW_RECORDS) {
            return Err(format!(
                "row {id:?}: a disclosed row has 1 to {MAX_ROW_RECORDS} records"
            ));
        }
        let mut seen = BTreeSet::new();
        for digest in records {
            if !seen.insert(digest) || !manifest.contains(digest.as_str()) {
                return Err(format!(
                    "row {id:?}: the record {digest} is named twice or not in the manifest"
                ));
            }
            used.insert(digest);
        }
    }
    if let Some(m) = yes
        .manifest
        .iter()
        .find(|m| !used.contains(m.digest.as_str()))
    {
        return Err(format!("the record {} is evidence for no row", m.digest));
    }
    let Some(definition) = definition else {
        return Ok((ROW_SET_NOT_EVALUABLE, Vec::new()));
    };
    let want = definition_rows(definition, yes)?;
    if !want.iter().map(|w| &w.0).eq(rd.rows.iter().map(|r| &r.id)) {
        return Err(format!(
            "the rows are not the definition's for reason {:?} and side {:?}, each once, in its order",
            rd.reason, rd.side
        ));
    }
    Ok((ROW_SET_MATCHED, want))
}

/// A row of a compiled pack: its id and the check it names.
type DefinitionRow = (String, String);

/// The checks whose fact the disclosed records hold on their own, so that no
/// record left out of the copy can undo it (PROFILE rule 17). They are the
/// readiness evaluator's (Go deal/go/readiness) for these checks. Each record
/// comes with the role of the party that signed it.
fn dispute_facts(
    reason: &str,
    offered: &[Row],
    records: &[(String, Record)],
) -> BTreeSet<&'static str> {
    let mut held = BTreeSet::new();
    let mut delivery = BTreeSet::new();
    for row in offered.iter().filter(|r| r.kind == "delivery") {
        delivery.insert(row.id.as_str());
        if !row.due.at.is_empty() {
            held.insert("expected_date_or_address");
            // Under 13.7 (a cancelled order) the day it was expected answers
            // the date received row.
            if reason == "13.7" {
                held.insert("date_received");
            }
        }
    }
    let received = |items: &[StatementItem]| {
        items
            .iter()
            .any(|s| s.value == "met" && delivery.contains(s.row.as_str()))
    };
    for (role, record) in records {
        let buyer = role == ROLE_BUYER;
        match &record.body {
            Body::Settle(b) => {
                if !buyer && b.leg == LEG_PAYER && (b.reverses.is_some() || b.remedy_for.is_some())
                {
                    held.insert("credit_due");
                }
                if buyer && b.reverses.is_none() && received(&b.statements) {
                    held.insert("date_received");
                }
            }
            Body::Perform(b) if buyer => {
                if received(&b.statements) {
                    held.insert("date_received");
                }
                if b.act == "return_used" || b.act == "return_unused" {
                    held.insert("return_made");
                    if !b.carrier.is_empty() && !b.tracking.is_empty() {
                        held.insert("return_details");
                    }
                }
            }
            Body::Statement(b) if buyer => {
                if received(&b.statements) {
                    held.insert("date_received");
                }
                if b.cancel_request {
                    held.insert("cancellation_date");
                }
            }
            _ => {}
        }
    }
    held
}

/// The checks a record decides (rule 17): those `dispute_facts` can report.
const RECORDED_CHECKS: [&str; 6] = [
    "expected_date_or_address",
    "date_received",
    "return_made",
    "return_details",
    "cancellation_date",
    "credit_due",
];

/// The rows checked against the records, and the rows stated by the sender.
type Verdicts = (Vec<String>, Vec<String>);

/// Lists each row once, as checked against the disclosed records or as stated
/// by the sender, and refuses a verdict they contradict (rule 17). `held` are
/// the checks whose record the copy carries. `rows` is empty without the
/// pack's definition: every row is stated then.
fn check_verdicts(
    verdicts: &[ReadinessRow],
    rows: &[DefinitionRow],
    held: &BTreeSet<&str>,
) -> Result<Verdicts, String> {
    let (mut checked, mut stated) = (Vec::new(), Vec::new());
    for (i, row) in verdicts.iter().enumerate() {
        let check = rows.get(i).map_or("", |(_, check)| check.as_str());
        if !RECORDED_CHECKS.contains(&check) || row.verdict == "does_not_apply" {
            stated.push(row.id.clone());
            continue;
        }
        let has = held.contains(check);
        match (has, row.verdict.as_str()) {
            (true, "met") | (false, "not_evaluable") => checked.push(row.id.clone()),
            (false, "not_met") => stated.push(row.id.clone()),
            (_, verdict) => {
                let none = if has {
                    ""
                } else {
                    ", which hold no record that shows it"
                };
                return Err(format!(
                    "row {:?}: the verdict {verdict} contradicts the disclosed records{none}",
                    row.id
                ));
            }
        }
    }
    Ok((checked, stated))
}

/// The ids of a compiled pack's rows for the yes's reason and side, after the
/// pack's digest, id, version and edition are checked against the yes.
fn definition_rows(
    definition: &[u8],
    yes: &DisclosureYesBody,
) -> Result<Vec<DefinitionRow>, String> {
    let pack: Value =
        serde_json::from_slice(definition).map_err(|e| format!("the definition: {e}"))?;
    let mut body = serde_json::Map::new();
    body.insert("pack_id".into(), yes.pack.pack_id.clone().into());
    body.insert("pack_version".into(), yes.pack.pack_version.clone().into());
    for key in ["judge", "sample_policy", "rulebook_edition"] {
        if let Some(v) = pack.get(key) {
            body.insert(key.into(), v.clone());
        }
    }
    let mut ids = Vec::new();
    let mut rows = Vec::new();
    for row in pack["rows"].as_array().into_iter().flatten() {
        let mut row = row
            .as_object()
            .ok_or("the definition: a row is not an object")?
            .clone();
        row.remove("row_digest");
        let is = |k: &str, want: &str| row.get(k).and_then(Value::as_str) == Some(want);
        if is("reason", &yes.reason) && is("side", &yes.side) {
            let text = |k: &str| row.get(k).and_then(Value::as_str).unwrap_or_default();
            if text("id").is_empty() {
                return Err("the definition: a row of this reason and side has no id".into());
            }
            ids.push((text("id").to_string(), text("check").to_string()));
        }
        rows.push(Value::Object(row));
    }
    body.insert("rows".into(), rows.into());
    let canon = jcs(&Value::Object(body)).map_err(|e| format!("the definition: {e}"))?;
    if sha256_hex(&canon) != yes.pack.definition_digest {
        return Err("the definition is not the one the yes names (definition_digest)".into());
    }
    if pack["contract_ref"] != format!("{}@{}", yes.pack.pack_id, yes.pack.pack_version) {
        return Err("the definition's contract_ref is not the yes's pack".into());
    }
    if pack["rulebook_edition"] != yes.rulebook_edition {
        return Err("the definition's rulebook_edition is not the yes's".into());
    }
    Ok(ids)
}

#[cfg(test)]
mod tests {
    use std::collections::BTreeMap;

    use serde_json::Value;

    use super::{check_verdicts, dispute_facts, verify_dispute_copy, DefinitionRow, ReadinessRow};
    use crate::v1::types::Row;
    use crate::v1::{check, decode, Record};
    use crate::Error;

    /// Replays Go's copies: each is accepted or refused for the same reason.
    #[test]
    fn dispute_copies_match_go() {
        let definition = include_bytes!("../../../go/readiness/pack.json");
        let cases: Vec<serde_json::Value> = serde_json::from_slice(include_bytes!(
            "../../../../testdata/deal-v1/dispute-copy/copies.json"
        ))
        .unwrap();
        assert!(cases.len() >= 39);
        for c in cases {
            let name = c["name"].as_str().unwrap();
            let bundle = serde_json::to_vec(&c["bundle"]).unwrap();
            let got = verify_dispute_copy(&bundle, Some(definition));
            match c["want"].as_str() {
                None => assert!(got.is_ok(), "{name}: {:?}", got.err()),
                Some(want) => {
                    let err = got.err().unwrap_or_else(|| panic!("{name}: passed"));
                    assert!(err.to_string().contains(want), "{name}: {err}");
                }
            }
        }
    }

    /// The cases of rule 17 and the referee's ruling, one file each, which
    /// Go writes (testdata/deal-v1/dispute-copy/cases).
    #[test]
    fn shared_cases_match_go() {
        let definition = include_bytes!("../../../go/readiness/pack.json");
        let dir = std::path::Path::new(env!("CARGO_MANIFEST_DIR"))
            .join("../../testdata/deal-v1/dispute-copy/cases");
        let mut kinds = BTreeMap::new();
        for entry in std::fs::read_dir(dir).unwrap() {
            let path = entry.unwrap().path();
            let name = path.file_stem().unwrap().to_string_lossy().into_owned();
            let c: Value = serde_json::from_slice(&std::fs::read(&path).unwrap()).unwrap();
            let kind = c["kind"].as_str().unwrap().to_string();
            let want = c["want"].as_str();
            let record = |v: &Value| decode(&serde_json::to_vec(v).unwrap()).unwrap();
            let strings = |v: &Value| -> Vec<String> {
                serde_json::from_value(v.clone()).unwrap_or_default()
            };
            let failed = |err: Option<String>| match (want, err) {
                (None, None) => {}
                (Some(want), Some(err)) => assert!(err.contains(want), "{name}: {err}"),
                (want, err) => panic!("{name}: want {want:?}, got {err:?}"),
            };
            match kind.as_str() {
                "copy" => {
                    let bundle = serde_json::to_vec(&c["bundle"]).unwrap();
                    let own = c.get("definition").map(|d| serde_json::to_vec(d).unwrap());
                    let got = verify_dispute_copy(
                        &bundle,
                        Some(own.as_deref().unwrap_or(definition.as_slice())),
                    );
                    if let Ok(read) = &got {
                        assert_eq!(read.checked, strings(&c["checked"]), "{name}");
                        assert_eq!(read.stated, strings(&c["stated"]), "{name}");
                    }
                    failed(got.err().map(|e| e.to_string()));
                }
                "verdicts" => {
                    let stated: Vec<ReadinessRow> =
                        serde_json::from_value(c["verdicts"].clone()).unwrap();
                    let rows: Vec<DefinitionRow> = c["definition_rows"]
                        .as_array()
                        .into_iter()
                        .flatten()
                        .map(|r| {
                            let text = |k: &str| r[k].as_str().unwrap().to_string();
                            (text("id"), text("check"))
                        })
                        .collect();
                    let held = strings(&c["held"]);
                    let held = held.iter().map(String::as_str).collect();
                    let got = check_verdicts(&stated, &rows, &held);
                    if let Ok((checked, rest)) = &got {
                        assert_eq!(checked, &strings(&c["checked"]), "{name}");
                        assert_eq!(rest, &strings(&c["stated"]), "{name}");
                    }
                    failed(got.err());
                }
                "facts" => {
                    let offered: Vec<Row> = c
                        .get("offered")
                        .map(|v| serde_json::from_value(v.clone()).unwrap())
                        .unwrap_or_default();
                    let records: Vec<(String, Record)> = c["records"]
                        .as_array()
                        .into_iter()
                        .flatten()
                        .map(|r| (r["role"].as_str().unwrap().into(), record(&r["record"])))
                        .collect();
                    let got: Vec<&str> =
                        dispute_facts(c["reason"].as_str().unwrap_or_default(), &offered, &records)
                            .into_iter()
                            .collect();
                    assert_eq!(got, strings(&c["facts"]), "{name}");
                }
                "ruling" => {
                    let got =
                        crate::v1::check_ruling(&record(&c["ruling"]), &record(&c["agreement"]));
                    failed(got.err().map(|e| e.to_string()));
                }
                "status" => {
                    let books: crate::v1::StatusBooks =
                        serde_json::from_value(c["books"].clone()).unwrap();
                    let stamps: BTreeMap<u64, String> = c
                        .get("stamps")
                        .map(|s| serde_json::from_value(s.clone()).unwrap())
                        .unwrap_or_default();
                    let at = c["at"].as_str().unwrap();
                    for row in &crate::v1::build_status(&books).unwrap().rows {
                        let input = crate::v1::resolve_row(row, at, &stamps).unwrap();
                        let got = crate::row_status::compute(&input).unwrap();
                        assert_eq!(
                            Some(got.status.as_str()),
                            c["rows"][&row.id].as_str(),
                            "{name}, row {}",
                            row.id
                        );
                    }
                }
                other => panic!("{name}: kind {other}"),
            }
            *kinds.entry(kind).or_insert(0) += 1;
        }
        assert_eq!(kinds.len(), 5, "{kinds:?}");
    }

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
