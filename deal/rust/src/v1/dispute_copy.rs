//! The dispute copy (PROFILE §10, actionstate#3542): a copy the holder makes
//! for one named decider, under the person's recorded yes. Nothing writes
//! one yet; these are what a reader reads.

use std::collections::{BTreeMap, BTreeSet};

use serde::{Deserialize, Serialize};
use serde_json::Value;
use sha2::{Digest, Sha256};

use super::book::verify_book;
use super::check::{check_text, no_floats, stage_err};
use super::names::PROFILE;
use super::record::{decode, Body};
use super::report_bundle::{journal_record, object, verify_bundle, words_checkpoint, ReportBundle};
use super::report_verify::{ReportRead, STAGE_REPORT};
use super::sent::verify_sent;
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
    doc.as_object().ok_or_else(|| bad("not an object"))?;
    no_floats(&doc, "$")?;
    if let Some((at, name)) = shape(&doc).map_err(bad)?.first() {
        return Err(bad(newer_copy(&doc, at, name)));
    }
    let exts = doc.get("extensions").and_then(Value::as_object);
    let (Some(ext), Some(report)) = (
        exts.and_then(|e| e.get(PROFILE)),
        exts.and_then(|e| e.get(REPORT_EXTENSION)),
    ) else {
        return Err(bad(format!(
            "the bundle carries no {PROFILE} or no {REPORT_EXTENSION} extension"
        )));
    };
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

    let d = book.disclosure.as_ref().unwrap_or(&Value::Null);
    let (rec, yes) = open_yes(&ag.checkpoint_key, d).map_err(bad)?;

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
    for pair in book.relied_on.iter().flatten().map(|(_, v)| v) {
        carried.insert(verify_book(&serde_json::to_vec(pair).map_err(bad)?)?.digest);
    }
    if let Some(offer) = &book.offer {
        carried.insert(verify_sent(&serde_json::to_vec(offer).map_err(bad)?, None)?.digest);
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
    let row_set = check_readiness(readiness, &yes, &first.digest, definition).map_err(bad)?;
    Ok(DisputeRead {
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

/// The recorded yes: its proof under a journal checkpoint signed by the
/// agreement's `checkpoint_key`.
fn open_yes(
    checkpoint_key: &str,
    d: &Value,
) -> Result<(super::record::Record, DisclosureYesBody), String> {
    let d = object(
        d,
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
    )?;
    let checkpoint = words_checkpoint(&d["checkpoint"], checkpoint_key)
        .map_err(|e| format!("the yes's checkpoint: {e}"))?;
    journal_record(d, &checkpoint).map_err(|e| format!("the yes: {e}"))?;
    let raw = serde_json::to_vec(&d["record"]).map_err(|e| e.to_string())?;
    let rec = decode(&raw).map_err(|e| format!("the yes: {e}"))?;
    let Body::DisclosureYes(yes) = &rec.body else {
        return Err(format!(
            "book.disclosure holds a {} record",
            rec.block.record_type
        ));
    };
    let yes = yes.clone();
    Ok((rec, yes))
}

/// A field of the copy that no closed shape of it names: its place, then name.
type Unknown = (Vec<String>, String);

fn drop_field(doc: &mut Value, at: &[String], name: &str) {
    let mut node = doc;
    for step in at {
        let next = match node {
            Value::Array(a) => step.parse::<usize>().ok().and_then(|i| a.get_mut(i)),
            other => other.get_mut(step.as_str()),
        };
        let Some(next) = next else { return };
        node = next;
    }
    if let Some(o) = node.as_object_mut() {
        o.remove(name);
    }
}

/// The names an "additional properties" refusal under `e` holds that are not
/// declared, place by place.
fn unnamed_fields(
    e: &boon::ValidationError,
    declared: &BTreeSet<String>,
    out: &mut BTreeMap<Vec<String>, BTreeSet<String>>,
) {
    if let boon::ErrorKind::AdditionalProperties { got } = &e.kind {
        let at: Vec<String> = e
            .instance_location
            .tokens
            .iter()
            .map(|t| match t {
                boon::InstanceToken::Prop(p) => p.to_string(),
                boon::InstanceToken::Item(i) => i.to_string(),
            })
            .collect();
        out.entry(at).or_default().extend(
            got.iter()
                .map(ToString::to_string)
                .filter(|n| !declared.contains(n)),
        );
    }
    for cause in &e.causes {
        unnamed_fields(cause, declared, out);
    }
}

/// The property names the copy's schema declares anywhere.
fn declared_names(node: &Value, out: &mut BTreeSet<String>) {
    match node {
        Value::Object(o) => {
            if let Some(props) = o.get("properties").and_then(Value::as_object) {
                out.extend(props.keys().cloned());
            }
            o.values().for_each(|v| declared_names(v, out));
        }
        Value::Array(a) => a.iter().for_each(|v| declared_names(v, out)),
        _ => {}
    }
}

/// A field's name, written the one way all three readers write it.
fn quoted(name: &str) -> String {
    let mut out = String::from("\"");
    for c in name.chars() {
        match c {
            '"' | '\\' => {
                out.push('\\');
                out.push(c);
            }
            ' '..='~' => out.push(c),
            _ => out.push_str(&format!("\\u{{{:x}}}", u32::from(c))),
        }
    }
    out.push('"');
    out
}

/// Refuses a container of the copy that is not its closed shape. Fields no
/// shape names are returned instead, when the copy is well shaped without them
/// (Go `disputeShape`); the one place any name is read is an offer's
/// `conditions`, free text inside the offer's payload.
fn shape(doc: &Value) -> Result<Vec<Unknown>, String> {
    let mut schema: Value = serde_json::from_slice(SCHEMA).map_err(|e| e.to_string())?;
    crate::schema::re2_patterns(&mut schema)?;
    let mut declared = BTreeSet::new();
    declared_names(&schema, &mut declared);
    let mut schemas = Schemas::new();
    let mut compiler = Compiler::new();
    compiler
        .add_resource(SCHEMA_ID, schema)
        .map_err(|e| e.to_string())?;
    let index = compiler
        .compile(SCHEMA_ID, &mut schemas)
        .map_err(|e| e.to_string())?;

    let mut doc = doc.clone();
    let mut unknown: Vec<Unknown> = Vec::new();
    for name in doc.as_object().into_iter().flatten().map(|(n, _)| n) {
        if !BUNDLE_MEMBERS.contains(&name.as_str()) {
            unknown.push((Vec::new(), name.clone()));
        }
    }
    let exts = doc.get("extensions").and_then(Value::as_object);
    for name in exts.into_iter().flat_map(|e| e.keys()) {
        if ![PROFILE, REPORT_EXTENSION, PAYLOADS_EXTENSION].contains(&name.as_str()) {
            unknown.push((vec!["extensions".to_string()], name.clone()));
        }
    }
    if let Some((at, name)) = unknown.iter().find(|(_, n)| declared.contains(n)) {
        let what = if at.is_empty() {
            "a member"
        } else {
            "an extension"
        };
        return Err(format!("its shape: the bundle has {what} {}", quoted(name)));
    }
    for (at, name) in &unknown {
        drop_field(&mut doc, at, name);
    }

    let mut refused = BTreeMap::new();
    let why = match schemas.validate(&doc, index) {
        Ok(()) => None,
        Err(e) => {
            unnamed_fields(&e, &declared, &mut refused);
            Some(format!("its shape: {e}"))
        }
    };
    if let Some(why) = why {
        let mut stripped = doc.clone();
        for (at, names) in refused {
            for name in names {
                drop_field(&mut stripped, &at, &name);
                unknown.push((at.clone(), name));
            }
        }
        if schemas.validate(&stripped, index).is_err() {
            return Err(why);
        }
    }
    unknown.sort();
    Ok(unknown)
}

/// The refusal of a copy with a field this reader does not know (Go
/// `newerCopy`): it may need a newer reader only when the copy is the one the
/// holder's yes names.
fn newer_copy(doc: &Value, at: &[String], name: &str) -> String {
    let said = format!("This copy has a field I don't know: {}.", quoted(name));
    match named_by_yes(doc, at) {
        Err(e) => format!("{said} It could not be checked against the holder's yes: {e}"),
        Ok(false) => format!("{said} It is not the copy the holder's yes names."),
        Ok(true) => {
            format!("{said} It is the copy the holder's yes names. It may need a newer reader.")
        }
    }
}

/// Whether the copy is the one its recorded yes names, after checking the yes
/// and its proof; a field inside the yes's own proof, which `copy_digest` does
/// not cover, cannot be checked.
fn named_by_yes(doc: &Value, at: &[String]) -> Result<bool, String> {
    if at.len() >= 4 && at[1] == PROFILE && at[3] == "disclosure" {
        return Err("the field is in the yes's own proof".to_string());
    }
    let mut doc = doc.clone();
    let book = doc
        .pointer_mut("/extensions/x-deal-v1/book")
        .and_then(Value::as_object_mut)
        .ok_or("it carries no yes")?;
    let agreement = book.get("agreement").ok_or("it carries no yes")?;
    let first = verify_book(&serde_json::to_vec(agreement).map_err(|e| e.to_string())?)
        .map_err(|e| e.to_string())?;
    let Body::Agree(ag) = &first.record.body else {
        return Err("the first record is not an agreement".to_string());
    };
    let d = book.remove("disclosure").ok_or("it carries no yes")?;
    let (rec, yes) = open_yes(&ag.checkpoint_key, &d)?;
    // The yes is of this deal, as the reading of the whole copy checks.
    let deal_id = &first.record.block.deal_id;
    let subject = d["header"].get("subject_ref");
    if subject.is_some_and(|s| *s != **deal_id) || rec.block.deal_id != *deal_id {
        return Err("the yes is of another deal".to_string());
    }
    let proposed = jcs(&doc).map_err(|e| e.to_string())?;
    Ok(sha256_hex(&proposed) == yes.copy_digest && yes.agreement.digest == first.digest)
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
) -> Result<&'static str, String> {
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
        return Ok(ROW_SET_NOT_EVALUABLE);
    };
    let want = definition_rows(definition, yes)?;
    if !want.iter().eq(rd.rows.iter().map(|r| &r.id)) {
        return Err(format!(
            "the rows are not the definition's for reason {:?} and side {:?}, each once, in its order",
            rd.reason, rd.side
        ));
    }
    Ok(ROW_SET_MATCHED)
}

/// The ids of a compiled pack's rows for the yes's reason and side, after the
/// pack's digest, id, version and edition are checked against the yes.
fn definition_rows(definition: &[u8], yes: &DisclosureYesBody) -> Result<Vec<String>, String> {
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
            ids.push(row["id"].as_str().unwrap_or_default().to_string());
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
    use super::verify_dispute_copy;
    use crate::v1::check;
    use crate::Error;

    /// Replays Go's copies: each is accepted or refused for the same reason.
    #[test]
    fn dispute_copies_match_go() {
        let definition =
            include_bytes!("../../../../testdata/deal-v1/dispute-copy/definition.json");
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

    /// The copy Go's writer (`deal report --share dispute`) wrote, actionstate#4114.
    #[test]
    fn written_copy_is_read() {
        let bundle = include_bytes!("../../../../testdata/deal-v1/dispute-copy/written.json");
        let got = verify_dispute_copy(bundle, None);
        assert!(got.is_ok(), "{:?}", got.err());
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
