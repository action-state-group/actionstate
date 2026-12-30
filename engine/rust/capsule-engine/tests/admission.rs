// SPDX-License-Identifier: Apache-2.0

//! The shared admission vectors (vectors/engine/admission/v0), decided
//! as go/admission/conformance_test.go decides them: each case's verdict,
//! source and tier, and the SHA-256 of its decision block's JCS bytes; the
//! loader's shared refusals (pack_test.go TestRefusalVectors, TestLoadPinned);
//! and the admission-baseline@1 fixtures (baseline_test.go).

use std::collections::BTreeMap;
use std::path::{Path, PathBuf};

use capsule_engine::admission::{
    compose, evaluate, inference_service_history_counts_for, standard_history_3_counts, standard_history_5_counts,
    standard_history_6_counts, standard_history_7_counts, standard_history_8_counts, standard_history_9_counts,
    standard_history_counts, AdjudicationVerdict, AdmitError, AdmitRefs, BandCount, BuyerLimit, Card, CardCheckpoint,
    CardCheckpoints, Checkpoint, Claims, ContradictedPeriod, CoverageAsk, Decided, Decision, Disputes, Inputs,
    Judgement, Operator, OwnHistory, Pack, PackRef, Payment, Pin, Platform, RailPin, Raised, Receipts, Selection,
    Served, ServedPeriod, Stake, Streams, Timestamp, Verdict, Vouch, INFERENCE_SERVICE_HISTORY_PROPERTIES,
};
use capsule_engine::canon;
use serde_json::{Map, Value};

fn vector_dir() -> PathBuf {
    Path::new(env!("CARGO_MANIFEST_DIR")).join("../../../vectors/engine/admission/v0")
}

/// conformance_test.go's DisallowUnknownFields, for one object of a vector.
fn object<'a>(v: &'a Value, allowed: &[&str], what: &str) -> &'a Map<String, Value> {
    let m = v.as_object().unwrap_or_else(|| panic!("{what} is not an object"));
    for k in m.keys() {
        assert!(allowed.contains(&k.as_str()), "{what}: unknown field {k:?}");
    }
    m
}

fn text(m: &Map<String, Value>, k: &str) -> String {
    m.get(k).and_then(Value::as_str).unwrap_or_default().to_string()
}

fn int(m: &Map<String, Value>, k: &str) -> i64 {
    m.get(k).map_or(0, |v| v.as_i64().unwrap_or_else(|| panic!("{k} is not an integer")))
}

fn opt_bool(m: &Map<String, Value>, k: &str) -> Option<bool> {
    m.get(k).and_then(Value::as_bool)
}

/// conformance_test.go parseTime: "" is Go's zero time.
fn time(s: &str) -> Timestamp {
    if s.is_empty() {
        Timestamp::go_zero()
    } else {
        Timestamp::parse_rfc3339(s).unwrap()
    }
}

fn opt_time(s: &str) -> Option<Timestamp> {
    (!s.is_empty()).then(|| time(s))
}

fn null_or<'a>(m: &'a Map<String, Value>, k: &str) -> Option<&'a Value> {
    m.get(k).filter(|v| !v.is_null())
}

/// inference_service_history_test.go servedOf: served periods as a vector
/// writes them.
fn served(v: &Value) -> Served {
    let v = object(v, &["length_s", "floor", "periods", "verdicts", "contradicted", "verdicts_only"], "served");
    let periods = |list: &Value| -> Vec<ServedPeriod> {
        list.as_array()
            .unwrap()
            .iter()
            .map(|p| {
                let p = object(p, &["from", "to", "total", "suppressed"], "served.periods[]");
                ServedPeriod {
                    from: time(&text(p, "from")),
                    to: time(&text(p, "to")),
                    total: null_or(p, "total").map(|t| t.as_i64().unwrap()),
                    suppressed: text(p, "suppressed"),
                }
            })
            .collect()
    };
    Served {
        length_s: int(v, "length_s"),
        floor: int(v, "floor"),
        periods: periods(&v["periods"]),
        verdicts: null_or(v, "verdicts").map(periods),
        contradicted: null_or(v, "contradicted").map(|list| {
            list.as_array()
                .unwrap()
                .iter()
                .map(|p| {
                    let p =
                        object(p, &["from", "to", "total", "suppressed", "other_published"], "served.contradicted[]");
                    ContradictedPeriod {
                        cell: ServedPeriod {
                            from: time(&text(p, "from")),
                            to: time(&text(p, "to")),
                            total: null_or(p, "total").map(|t| t.as_i64().unwrap()),
                            suppressed: text(p, "suppressed"),
                        },
                        other_published: opt_bool(p, "other_published").unwrap_or(false),
                    }
                })
                .collect()
        }),
        verdicts_only: v.get("verdicts_only").and_then(Value::as_bool).unwrap_or(false),
    }
}

/// inference_service_history_test.go toVectorServed: served periods as a
/// vector writes them.
fn served_json(s: &Served) -> Value {
    let periods = |list: &[ServedPeriod]| -> Value {
        Value::Array(
            list.iter()
                .map(|p| {
                    let mut m = Map::new();
                    m.insert("from".into(), Value::String(rfc3339(p.from)));
                    m.insert("to".into(), Value::String(rfc3339(p.to)));
                    m.insert("total".into(), p.total.map_or(Value::Null, Value::from));
                    if !p.suppressed.is_empty() {
                        m.insert("suppressed".into(), Value::String(p.suppressed.clone()));
                    }
                    Value::Object(m)
                })
                .collect(),
        )
    };
    let mut out = serde_json::json!({"length_s": s.length_s, "floor": s.floor, "periods": periods(&s.periods)});
    if let Some(v) = &s.verdicts {
        out["verdicts"] = periods(v);
    }
    if s.verdicts_only {
        out["verdicts_only"] = Value::Bool(true);
    }
    out
}

/// A whole-second instant as YYYY-MM-DDTHH:MM:SSZ (civil from days, Howard
/// Hinnant's algorithm).
fn rfc3339(t: Timestamp) -> String {
    let secs = t.unix_nanos().div_euclid(1_000_000_000) as i64;
    let (days, rem) = (secs.div_euclid(86_400), secs.rem_euclid(86_400));
    let z = days + 719_468;
    let era = z.div_euclid(146_097);
    let doe = z - era * 146_097;
    let yoe = (doe - doe / 1460 + doe / 36_524 - doe / 146_096) / 365;
    let doy = doe - (365 * yoe + yoe / 4 - yoe / 100);
    let mp = (5 * doy + 2) / 153;
    let day = doy - (153 * mp + 2) / 5 + 1;
    let month = if mp < 10 { mp + 3 } else { mp - 9 };
    let year = yoe + era * 400 + i64::from(month <= 2);
    format!("{year:04}-{month:02}-{day:02}T{:02}:{:02}:{:02}Z", rem / 3600, rem % 3600 / 60, rem % 60)
}

/// conformance_test.go decodeInput: vectorInput as Inputs.
fn decode_input(raw: &Value) -> Inputs {
    let v = object(
        raw,
        &[
            "now",
            "amount",
            "currency",
            "platform",
            "card",
            "selection",
            "own",
            "operator",
            "vouches",
            "stake",
            "subject",
            "judged",
            "asks",
            "asks_made",
            "pin",
            "streams",
            "payment",
            "buyer_limit",
        ],
        "input",
    );
    let empty = Value::Object(Map::new());
    let platform = object(v.get("platform").unwrap_or(&empty), &["release_attestation", "owner_signed"], "platform");
    let card = object(
        v.get("card").unwrap_or(&empty),
        &[
            "state",
            "reason",
            "first_checkpoint_at",
            "latest_checkpoint_at",
            "witness",
            "controller",
            "claims",
            "bands",
            "disputes",
            "served",
            "receipts",
            "stapled",
            "log_key_accepted",
            "checkpoints",
        ],
        "card",
    );
    let selection = object(v.get("selection").unwrap_or(&empty), &["state", "unanswered_disputes"], "selection");
    let operator = object(v.get("operator").unwrap_or(&empty), &["deny_listed", "allow_listed"], "operator");
    let mut input = Inputs::at(time(&text(v, "now")));
    input.amount = text(v, "amount");
    input.currency = text(v, "currency");
    input.platform = Platform {
        release_attestation: text(platform, "release_attestation"),
        owner_signed: opt_bool(platform, "owner_signed"),
    };
    input.card = Card {
        state: text(card, "state"),
        reason: text(card, "reason"),
        served: null_or(card, "served").map(served),
        receipts: null_or(card, "receipts").map(|r| {
            let r = object(r, &["counted", "checkpoints", "presented"], "card.receipts");
            Receipts { counted: int(r, "counted"), checkpoints: int(r, "checkpoints"), presented: int(r, "presented") }
        }),
        first_checkpoint_at: opt_time(&text(card, "first_checkpoint_at")),
        latest_checkpoint_at: opt_time(&text(card, "latest_checkpoint_at")),
        witness: text(card, "witness"),
        controller: text(card, "controller"),
        claims: null_or(card, "claims").map(|c| {
            let c = object(c, &["held", "total"], "card.claims");
            Claims { held: int(c, "held"), total: int(c, "total") }
        }),
        bands: null_or(card, "bands").map(|bs| {
            bs.as_array()
                .unwrap()
                .iter()
                .map(|b| {
                    let b = object(b, &["currency", "decade", "subjects", "adverse"], "card.bands[]");
                    BandCount {
                        currency: text(b, "currency"),
                        decade: int(b, "decade"),
                        subjects: int(b, "subjects"),
                        adverse: int(b, "adverse"),
                    }
                })
                .collect()
        }),
        disputes: null_or(card, "disputes").map(|d| {
            let d = object(d, &["open", "of", "decided", "raised", "provisional"], "card.disputes");
            Disputes {
                provisional: if d.contains_key("provisional") { int(d, "provisional") } else { 0 },
                open: int(d, "open"),
                of: int(d, "of"),
                decided: null_or(d, "decided").map(|c| {
                    let c = object(c, &["against", "of"], "card.disputes.decided");
                    Decided { against: int(c, "against"), of: int(c, "of") }
                }),
                // json.go wireRaised: a tally with a count absent or negative is no tally.
                raised: null_or(d, "raised").and_then(|c| {
                    let keys = ["of", "open", "for", "against", "split", "no_finding", "withdrawn"];
                    let c = object(c, &keys, "card.disputes.raised");
                    let whole = keys.iter().all(|k| c.contains_key(*k) && int(c, k) >= 0);
                    whole.then(|| Raised {
                        of: int(c, "of"),
                        open: int(c, "open"),
                        for_holder: int(c, "for"),
                        against: int(c, "against"),
                        split: int(c, "split"),
                        no_finding: int(c, "no_finding"),
                        withdrawn: int(c, "withdrawn"),
                    })
                }),
            }
        }),
        stapled: opt_bool(card, "stapled").unwrap_or(false),
        log_key_accepted: opt_bool(card, "log_key_accepted"),
        checkpoints: null_or(card, "checkpoints")
            .map(|cs| {
                cs.as_array()
                    .unwrap()
                    .iter()
                    .map(|c| {
                        let c = object(c, &["log_size", "digest"], "card.checkpoints[]");
                        Checkpoint { log_size: int(c, "log_size"), digest: text(c, "digest") }
                    })
                    .collect()
            })
            .unwrap_or_default(),
    };
    // The deal source (evidencebook#1715): how it is paid, each member absent
    // when not recorded, and the buyer's limit, null when none was stated.
    let payment = object(v.get("payment").unwrap_or(&empty), &["rail", "refundable", "term"], "payment");
    input.payment = Payment {
        rail: null_or(payment, "rail").map(|r| r.as_str().unwrap().to_string()),
        refundable: opt_bool(payment, "refundable"),
        term: null_or(payment, "term").map(|r| r.as_str().unwrap().to_string()),
    };
    input.buyer_limit = null_or(v, "buyer_limit").map(|l| {
        let l = object(l, &["amount", "currency"], "buyer_limit");
        BuyerLimit { amount: text(l, "amount"), currency: text(l, "currency") }
    });
    input.pin = null_or(v, "pin").map(|p| {
        let p = object(p, &["log_size", "digest"], "pin");
        Pin { log_size: int(p, "log_size"), digest: text(p, "digest") }
    });
    input.streams = null_or(v, "streams").map(|s| {
        let s = object(s, &["pinned", "dropped"], "streams");
        Streams { pinned: int(s, "pinned"), dropped: int(s, "dropped") }
    });
    input.selection = Selection {
        state: text(selection, "state"),
        unanswered_disputes: null_or(selection, "unanswered_disputes")
            .map(|d| d.as_array().unwrap().iter().map(|at| time(at.as_str().unwrap())).collect())
            .unwrap_or_default(),
    };
    input.own = null_or(v, "own").map(|o| {
        let o = object(o, &["exchanges", "settled", "held_halves", "conflicting", "verdicts"], "own");
        OwnHistory {
            exchanges: int(o, "exchanges"),
            settled: int(o, "settled"),
            held_halves: int(o, "held_halves"),
            conflicting: int(o, "conflicting"),
            verdicts: null_or(o, "verdicts")
                .map(|vs| {
                    vs.as_array()
                        .unwrap()
                        .iter()
                        .map(|vd| {
                            let vd = object(vd, &["at", "adverse", "final", "adjudicator"], "own.verdicts[]");
                            AdjudicationVerdict {
                                at: time(&text(vd, "at")),
                                adverse: opt_bool(vd, "adverse").unwrap_or(false),
                                // Absent reads as final, as the Go decoder does.
                                is_final: match vd.get("final") {
                                    None => true,
                                    Some(f) => f
                                        .as_bool()
                                        .unwrap_or_else(|| panic!("own.verdicts[].final must be true or false")),
                                },
                                adjudicator: vd.get("adjudicator").and_then(|a| a.as_str()).unwrap_or("").to_string(),
                            }
                        })
                        .collect()
                })
                .unwrap_or_default(),
        }
    });
    input.operator = Operator {
        deny_listed: opt_bool(operator, "deny_listed").unwrap_or(false),
        allow_listed: opt_bool(operator, "allow_listed"),
    };
    input.vouches = null_or(v, "vouches")
        .map(|vs| {
            vs.as_array()
                .unwrap()
                .iter()
                .map(|vc| Vouch { controller: text(object(vc, &["controller"], "vouches[]"), "controller") })
                .collect()
        })
        .unwrap_or_default();
    input.stake = null_or(v, "stake").map(|s| {
        let s = object(s, &["amount", "currency", "rail"], "stake");
        let rail = null_or(s, "rail").map_or_else(RailPin::default, |r| {
            let r = object(r, &["id", "digest"], "stake.rail");
            RailPin { id: text(r, "id"), digest: text(r, "digest") }
        });
        Stake { amount: text(s, "amount"), currency: text(s, "currency"), rail }
    });
    input.subject = text(v, "subject");
    input.judged = null_or(v, "judged")
        .map(|j| {
            // Keyed by row id, so any key; each value is {met, judge}.
            j.as_object()
                .unwrap()
                .iter()
                .map(|(row, jv)| {
                    let jv = object(jv, &["met", "judge"], "judged[]");
                    (row.clone(), Judgement { met: opt_bool(jv, "met").unwrap_or(false), judge: text(jv, "judge") })
                })
                .collect()
        })
        .unwrap_or_default();
    input.asks = null_or(v, "asks")
        .map(|a| a.as_object().unwrap().iter().map(|(k, s)| (k.clone(), s.as_str().unwrap().to_string())).collect())
        .unwrap_or_default();
    input.asks_made = int(v, "asks_made");
    input
}

#[test]
fn admission_conformance_vectors() {
    let raw = std::fs::read(vector_dir().join("cases.json")).unwrap();
    let set: Value = serde_json::from_slice(&raw).unwrap();
    let cases = set["cases"].as_array().unwrap();
    assert!(!cases.is_empty(), "no admission vectors");
    let mut packs: BTreeMap<String, Pack> = BTreeMap::new();
    let mut failures = Vec::new();
    for c in cases {
        let name = c["case"].as_str().unwrap();
        let pack_path = c["pack"].as_str().unwrap();
        let p = packs.entry(pack_path.to_string()).or_insert_with(|| {
            let src = std::fs::read(vector_dir().join(pack_path)).unwrap();
            Pack::load(&src).unwrap_or_else(|e| panic!("{pack_path}: {e}"))
        });
        let d = evaluate(p, &decode_input(&c["input"]));
        let jcs = canon::jcs(&d.block()).unwrap();
        let got = canon::sha256_hex(jcs.as_bytes());
        let e = &c["expected"];
        let tier = d.tier.as_deref();
        if d.verdict.as_str() != e["verdict"] || d.source != e["source"].as_str().unwrap() || tier != e["tier"].as_str()
        {
            failures.push(format!(
                "{name}: got {} from {} at {tier:?}; want {} from {} at {}\n{jcs}",
                d.verdict.as_str(),
                d.source,
                e["verdict"],
                e["source"],
                e["tier"]
            ));
            continue;
        }
        if got != e["block_sha256"].as_str().unwrap() {
            failures.push(format!("{name}: block_sha256 {got}, want {}\n{jcs}", e["block_sha256"]));
        }
    }
    assert!(failures.is_empty(), "{} of {} cases differ:\n{}", failures.len(), cases.len(), failures.join("\n"));
}

/// The shared composition vectors (compose.json, evidencebook#1727 part B),
/// decided as go/admission/compose_test.go decides them: the decision, the
/// pack its tier belongs to, the asks and the block's SHA-256; and the pairs
/// the vectors refuse.
#[test]
fn compose_vectors() {
    let raw = std::fs::read(vector_dir().join("compose.json")).unwrap();
    let set: Value = serde_json::from_slice(&raw).unwrap();
    let load = |paths: &Value| -> Vec<Pack> {
        paths
            .as_array()
            .unwrap()
            .iter()
            .map(|p| {
                let src = std::fs::read(vector_dir().join(p.as_str().unwrap())).unwrap();
                Pack::load(&src).unwrap_or_else(|e| panic!("{p}: {e}"))
            })
            .collect()
    };
    let mut failures = Vec::new();
    for c in set["cases"].as_array().unwrap() {
        let name = c["case"].as_str().unwrap();
        let packs = load(&c["packs"]);
        let refs: Vec<&Pack> = packs.iter().collect();
        let d = compose(&refs, &decode_input(&c["input"])).unwrap_or_else(|e| panic!("{name}: {e}"));
        let jcs = canon::jcs(&d.block()).unwrap();
        let got = canon::sha256_hex(jcs.as_bytes());
        let e = &c["expected"];
        let comp = d.composed.as_ref().expect("composed");
        let ok = d.verdict.as_str() == e["verdict"]
            && d.source == e["source"].as_str().unwrap()
            && d.tier.as_deref() == e["tier"].as_str()
            && comp.tier_pack == e["tier_pack"].as_str().unwrap()
            && d.asks.len() as u64 == e["asks"].as_u64().unwrap()
            && comp.row_packs.len() == d.rows.len()
            && got == e["block_sha256"].as_str().unwrap();
        if !ok {
            failures.push(format!(
                "{name}: got {} from {} at {:?} ({}); block {got}\n{jcs}",
                d.verdict.as_str(),
                d.source,
                d.tier,
                comp.tier_pack
            ));
        }
    }
    for r in set["refusals"].as_array().unwrap() {
        let packs = load(&r["packs"]);
        let refs: Vec<&Pack> = packs.iter().collect();
        match compose(&refs, &Inputs::at(Timestamp::go_zero())) {
            Err(e) if e.to_string().contains(r["error"].as_str().unwrap()) => {}
            other => failures.push(format!("{}: {other:?}", r["case"])),
        }
    }
    assert!(failures.is_empty(), "{}", failures.join("\n"));
}

/// One pack composes to evaluate's decision, byte for byte; no pack is
/// refused.
#[test]
fn compose_one_pack_is_evaluate() {
    let p = Pack::load(&ladder_source()).unwrap();
    let inputs = Inputs::at(Timestamp::parse_rfc3339("2026-10-30T12:00:00Z").unwrap());
    let d = compose(&[&p], &inputs).unwrap();
    assert!(d.composed.is_none());
    assert_eq!(d, evaluate(&p, &inputs));
    assert!(compose(&[], &inputs).is_err());
}

fn ladder_source() -> Vec<u8> {
    std::fs::read(vector_dir().join("packs/ladder.json")).unwrap()
}

// pack_test.go TestLoadPinned.
#[test]
fn load_pinned() {
    let src = ladder_source();
    let p = Pack::load(&src).unwrap();
    assert!(Pack::load_pinned(&src, p.id(), p.digest()).is_ok(), "the pinned bytes");
    let other = String::from_utf8(src.clone()).unwrap().replacen(r#""deadline_s":86400"#, r#""deadline_s":86401"#, 1);
    assert_ne!(other.as_bytes(), &src[..]);
    assert!(Pack::load_pinned(other.as_bytes(), p.id(), p.digest()).is_err(), "changed bytes under the same pin load");
    assert!(Pack::load_pinned(&src, "asg/other/0.1.0", p.digest()).is_err(), "another pack id loads under this pin");
    assert_eq!(p.digest(), canon::sha256_hex(&src));
}

/// pack_test.go applyOp: sets or deletes the member at `path` (object keys
/// and array indexes) in `doc`.
fn apply_op(doc: &mut Value, path: &[Value], value: Option<&Value>) {
    let (last, parents) = path.split_last().expect("refusals.json: an empty path");
    let mut node = doc;
    for step in parents {
        node = match step {
            Value::String(k) => node.get_mut(k.as_str()).expect("refusals.json: a path through a missing key"),
            Value::Number(n) => node
                .get_mut(n.as_u64().expect("an array index") as usize)
                .expect("refusals.json: an index out of range"),
            _ => panic!("refusals.json: a path step that is neither a key nor an index"),
        };
    }
    match (last, value) {
        (Value::String(k), None) => {
            node.as_object_mut().expect("refusals.json: a delete through a scalar").remove(k);
        }
        (Value::String(k), Some(v)) => {
            node.as_object_mut().expect("refusals.json: a set through a scalar").insert(k.clone(), v.clone());
        }
        (Value::Number(n), Some(v)) => node[n.as_u64().expect("an array index") as usize] = v.clone(),
        _ => panic!("refusals.json: an op this test does not apply"),
    }
}

// pack_test.go TestRefusalVectors: vectors/engine/admission/v0/
// refusals.json, the admission design rules (capsule-engine#265) as the
// loader holds them, and the exact-JCS rule. Each case applies its ops to
// the parsed base pack and re-encodes it as JCS, or gives its bytes outright;
// load must refuse it with an error containing want.
#[test]
fn refusal_vectors() {
    let raw = std::fs::read(vector_dir().join("refusals.json")).unwrap();
    let v: Value = serde_json::from_slice(&raw).unwrap();
    let (cases, raws) = (v["cases"].as_array().unwrap(), v["raw"].as_array().unwrap());
    assert!(!cases.is_empty() && !raws.is_empty(), "no refusal vectors");
    let mut failures = Vec::new();
    let mut refused = |name: &str, src: &[u8], want: &str| match Pack::load(src) {
        Err(e) if e.to_string().contains(want) => {}
        got => failures
            .push(format!("{name}: got {:?}; want an error containing {want:?}", got.map(|p| p.id().to_string()))),
    };
    for c in cases {
        let name = c["case"].as_str().unwrap();
        let base = std::fs::read(vector_dir().join(c["base"].as_str().unwrap())).unwrap();
        let mut doc: Value = serde_json::from_slice(&base).unwrap();
        for op in c["ops"].as_array().unwrap() {
            match (op.get("delete"), op.get("set")) {
                (Some(Value::Array(path)), _) => apply_op(&mut doc, path, None),
                (_, Some(Value::Array(path))) => apply_op(&mut doc, path, Some(&op["value"])),
                _ => panic!("{name}: an op that neither sets nor deletes"),
            }
        }
        let jcs = canon::jcs(&canon::from_json(&doc).unwrap()).unwrap();
        refused(name, jcs.as_bytes(), c["want"].as_str().unwrap());
    }
    for c in raws {
        refused(c["case"].as_str().unwrap(), c["bytes"].as_str().unwrap().as_bytes(), c["want"].as_str().unwrap());
    }
    assert!(failures.is_empty(), "{}", failures.join("\n"));
}

/// baseline_test.go TestBaselineFixtures: admission-baseline@1 and its
/// fixtures (evidencebook-skills#51), copied byte for byte with the commit
/// they came from in PROVENANCE.json. The fixtures' verdict, source and
/// tier are written by hand in evidencebook-skills and carry no block
/// digest; this evaluator and the Go one decide each the same.
#[test]
fn baseline_fixtures() {
    check_pack_fixtures("admission-baseline-1.0.0");
}

/// baseline_test.go TestMuseBuyerFixtures: admission-muse-buyer@1
/// (evidencebook-skills#154), the baseline without platform rows plus the
/// own-settled lift of profile section 4.1.
#[test]
fn muse_buyer_fixtures() {
    check_pack_fixtures("admission-muse-buyer-1.0.0");
}

/// baseline_test.go TestBaseline110Fixtures and TestMuseBuyer110Fixtures: the
/// 1.1.0 packs add the lost-disputes rows (evidencebook-skills#280); the 1.0.0
/// copies stay while consumers pin them.
#[test]
fn packs_1_1_0_fixtures() {
    check_pack_fixtures("admission-baseline-1.1.0");
    check_pack_fixtures("admission-muse-buyer-1.1.0");
}

/// baseline_test.go TestBaseline120Fixtures and TestMuseBuyer120Fixtures: the
/// 1.2.0 packs ask for no served summary (evidencebook-skills#380); the older
/// copies stay while consumers pin them.
#[test]
fn packs_1_2_0_fixtures() {
    check_pack_fixtures("admission-baseline-1.2.0");
    check_pack_fixtures("admission-muse-buyer-1.2.0");
}

/// retail_test.go TestRetailFixtures: admission-retail@1 (evidencebook#1715),
/// the decision cases of docs/design/retail-rules-pack.md section 10.
#[test]
fn retail_fixtures() {
    check_pack_fixtures("admission-retail-1.0.0");
}

/// actionstate#3836: admission-business@1, the decision cases of
/// docs/design/business-rules-pack.md section 4.
#[test]
fn business_fixtures() {
    check_pack_fixtures("admission-business-1.0.0");
}

/// retail_test.go TestRetailCardReceived: under a pack with an on_unread
/// no_card row the decision records whether a card was received, and a
/// card row recorded for no card lowers no tier; under any other pack the
/// block carries no card_received.
#[test]
fn retail_card_received() {
    let dir = vector_dir().join("admission-retail-1.0.0");
    let p = Pack::load(&std::fs::read(dir.join("pack-definition.json")).unwrap()).unwrap();
    let set: Value = serde_json::from_slice(&std::fs::read(dir.join("cases.json")).unwrap()).unwrap();
    let case = |name: &str| {
        let c = set["cases"].as_array().unwrap().iter().find(|c| c["case"] == name).unwrap();
        evaluate(&p, &decode_input(&c["input"]))
    };
    for (name, received) in [
        ("card-40-within-limit-no-card-goes", false),
        ("card-refused-goes", false),
        ("card-unanswered-goes", false),
        ("card-verifies-goes", true),
        ("card-fails-verification-40-is-not-admitted", true),
        ("free-deal-goes-at-t0", true),
    ] {
        let d = case(name);
        assert_eq!(d.card_received, Some(received), "{name}");
        let block = canon::jcs(&d.block()).unwrap();
        assert!(block.contains(&format!("\"card_received\":{received}")), "{name}: {block}");
    }
    // A card state the evaluator does not know counts as received: the card
    // rows limit, never recorded as no card.
    let c = set["cases"].as_array().unwrap().iter().find(|c| c["case"] == "card-40-within-limit-no-card-goes").unwrap();
    let mut unknown = decode_input(&c["input"]);
    unknown.card.state = "invalid".into();
    let d = evaluate(&p, &unknown);
    assert_eq!((d.verdict.as_str(), d.tier.as_deref(), d.card_received), ("LIMIT", Some("T0"), Some(true)));
    // Under the retail pack only GO admits a priced deal: no LIMIT tier there
    // holds one (above_tier included); a free deal sits in T0, where a LIMIT
    // also admits it. retail_test.go TestRetailAdmitsDeal.
    for c in set["cases"].as_array().unwrap().iter().filter(|c| c["input"]["amount"] != "0") {
        let d = evaluate(&p, &decode_input(&c["input"]));
        assert_eq!(d.admits_deal, c["expected"]["verdict"] == "GO", "{}", c["case"]);
    }
    let d = case("card-40-within-limit-no-card-goes");
    for row in ["card-verified", "card-fresh", "disputes-against"] {
        let r = d.rows.iter().find(|r| r.row == row).unwrap();
        assert_eq!((r.result.as_str(), r.effect.as_str()), ("not_read", "none"), "{row}");
    }
    let base = Pack::load(&ladder_source()).unwrap();
    let mut input = Inputs::at(Timestamp::parse_rfc3339("2026-10-30T12:00:00Z").unwrap());
    input.amount = "500".into();
    input.currency = "sat".into();
    let d = evaluate(&base, &input);
    assert_eq!(d.card_received, None);
    assert!(!canon::jcs(&d.block()).unwrap().contains("card_received"));
}

fn check_pack_fixtures(name: &str) {
    let dir = vector_dir().join(name);
    let prov: Value = serde_json::from_slice(&std::fs::read(dir.join("PROVENANCE.json")).unwrap()).unwrap();
    let read = |name: &str| {
        let b = std::fs::read(dir.join(name)).unwrap();
        assert_eq!(
            Some(canon::sha256_hex(&b).as_str()),
            prov["files"][name].as_str(),
            "{name} is not the copy PROVENANCE.json pins (evidencebook-skills {})",
            prov["commit"]
        );
        b
    };
    let p = Pack::load(&read("pack-definition.json")).unwrap_or_else(|e| panic!("{e}"));
    let set: Value = serde_json::from_slice(&read("cases.json")).unwrap();
    let cases = set["cases"].as_array().unwrap();
    assert!(
        set["pack"].as_str() == Some(p.id()) && !cases.is_empty(),
        "the fixtures name {} with {} cases; the pack is {}",
        set["pack"],
        cases.len(),
        p.id()
    );
    let mut failures = Vec::new();
    for c in cases {
        let d = evaluate(&p, &decode_input(&c["input"]));
        let e = &c["expected"];
        let tier = d.tier.as_deref();
        if d.verdict.as_str() != e["verdict"] || d.source != e["source"].as_str().unwrap() || tier != e["tier"].as_str()
        {
            failures.push(format!(
                "{}: got {} from {} at {tier:?}; want {} from {} at {}",
                c["case"],
                d.verdict.as_str(),
                d.source,
                e["verdict"],
                e["source"],
                e["tier"]
            ));
        }
    }
    assert!(failures.is_empty(), "{} of {} cases differ:\n{}", failures.len(), cases.len(), failures.join("\n"));
}

/// evaluate.go card.key_age: a verified card that states no first
/// checkpoint (Go's zero time) shows no age, and fails, whatever min_days is.
#[test]
fn key_age_fails_without_a_first_checkpoint() {
    let p = Pack::load(&ladder_source()).unwrap();
    let now = Timestamp::parse_rfc3339("2026-10-30T12:00:00Z").unwrap();
    for first in [None, Some(Timestamp::go_zero())] {
        let mut input = Inputs::at(now);
        // 50,000 sat is decade 4, T1, where the key-age row applies.
        input.amount = "50000".into();
        input.currency = "sat".into();
        input.card = Card { state: "verified".into(), first_checkpoint_at: first, ..Card::default() };
        let d = evaluate(&p, &input);
        let row = d.rows.iter().find(|r| r.row == "key-age").unwrap();
        assert_eq!(row.result.as_str(), "fail", "{first:?}");
    }
}

/// standard_history_test.go TestStandardHistoryVectors: the shared
/// standard_history/1 mapping vectors.
#[test]
fn standard_history_vectors() {
    run_standard_history_vectors("standard-history.json", standard_history_counts);
}

/// standard_history_test.go TestStandardHistory3Vectors.
#[test]
fn standard_history_3_vectors() {
    run_standard_history_vectors("standard-history-3.json", standard_history_3_counts);
}

/// standard_history_test.go TestStandardHistory5Vectors.
#[test]
fn standard_history_5_vectors() {
    run_standard_history_vectors("standard-history-5.json", standard_history_5_counts);
}

/// standard_history_test.go TestStandardHistory6Vectors.
#[test]
fn standard_history_6_vectors() {
    run_standard_history_vectors("standard-history-6.json", standard_history_6_counts);
}

/// standard_history_test.go TestStandardHistoryReadersRefuseTheOtherToken.
#[test]
fn standard_history_readers_refuse_the_other_token() {
    type Reader = fn(&[u8]) -> Result<(Vec<BandCount>, Disputes), capsule_engine::admission::Error>;
    let pairs: [(&str, Reader); 13] = [
        ("standard-history.json", standard_history_3_counts),
        ("standard-history.json", standard_history_5_counts),
        ("standard-history-3.json", standard_history_counts),
        ("standard-history-3.json", standard_history_5_counts),
        ("standard-history-5.json", standard_history_counts),
        ("standard-history-5.json", standard_history_3_counts),
        ("standard-history-5.json", standard_history_6_counts),
        ("standard-history-6.json", standard_history_5_counts),
        ("standard-history-6.json", standard_history_counts),
        ("standard-history-6.json", standard_history_3_counts),
        ("standard-history-6.json", standard_history_7_counts),
        ("standard-history-6.json", standard_history_8_counts),
        ("standard-history-6.json", standard_history_9_counts),
    ];
    for (file, read) in pairs {
        let set: Value = serde_json::from_slice(&std::fs::read(vector_dir().join(file)).unwrap()).unwrap();
        let mut n = 0;
        for c in set["cases"].as_array().unwrap() {
            if c.get("expected").is_none() {
                continue;
            }
            n += 1;
            match read(c["artifact"].as_str().unwrap().as_bytes()) {
                Err(e) => assert!(e.0.contains("derivation is"), "{file} {}: {e}", c["case"]),
                Ok(_) => panic!("{file} {}: read, want a derivation refusal", c["case"]),
            }
        }
        assert!(n > 0, "{file}: no passing cards");
    }
}

type Reader = fn(&[u8]) -> Result<(Vec<BandCount>, Disputes), capsule_engine::admission::Error>;

fn run_standard_history_vectors(file: &str, read: Reader) {
    let raw = std::fs::read(vector_dir().join(file)).unwrap();
    let set: Value = serde_json::from_slice(&raw).unwrap();
    let cases = set["cases"].as_array().unwrap();
    assert!(!cases.is_empty(), "no vectors in {file}");
    for c in cases {
        let name = c["case"].as_str().unwrap();
        let got = read(c["artifact"].as_str().unwrap().as_bytes());
        match c.get("expected") {
            None => {
                let want = c["want"].as_str().unwrap();
                match got {
                    Err(e) => assert!(e.0.contains(want), "{name}: error {e}, want one containing {want:?}"),
                    Ok(_) => panic!("{name}: read, want an error containing {want:?}"),
                }
            }
            Some(e) => {
                let (bands, disputes) = got.unwrap_or_else(|err| panic!("{name}: {err}"));
                let want: Vec<BandCount> = e["bands"]
                    .as_array()
                    .unwrap()
                    .iter()
                    .map(|b| BandCount {
                        currency: b["currency"].as_str().unwrap().into(),
                        decade: b["decade"].as_i64().unwrap(),
                        subjects: b["subjects"].as_i64().unwrap(),
                        adverse: b["adverse"].as_i64().unwrap(),
                    })
                    .collect();
                assert_eq!(bands, want, "{name}: bands");
                let d = &e["disputes"];
                assert_eq!(
                    disputes,
                    Disputes {
                        open: d["open"].as_i64().unwrap(),
                        of: d["of"].as_i64().unwrap(),
                        decided: Some(Decided {
                            against: d["decided"]["against"].as_i64().unwrap(),
                            of: d["decided"]["of"].as_i64().unwrap(),
                        }),
                        // Not part of the pinned form (evaluate.go Raised).
                        raised: disputes.raised,
                        provisional: 0,
                    },
                    "{name}: disputes"
                );
            }
        }
    }
}

/// inference_service_history_test.go TestInferenceServiceHistoryVectors: the
/// shared inference-service-history/0 vectors.
#[test]
fn inference_service_history_vectors() {
    let raw = std::fs::read(vector_dir().join("inference-service-history.json")).unwrap();
    let set: Value = serde_json::from_slice(&raw).unwrap();
    let cases = set["cases"].as_array().unwrap();
    assert!(!cases.is_empty(), "no inference-service-history/0 vectors");
    for c in cases {
        let name = c["case"].as_str().unwrap();
        let card = CardCheckpoints {
            checkpoints: c["card"]["checkpoints"]
                .as_array()
                .unwrap()
                .iter()
                .map(|cp| CardCheckpoint {
                    at: time(cp["at"].as_str().unwrap()),
                    records: cp["records"].as_i64().unwrap(),
                })
                .collect(),
        };
        let mf = &c["min_freshness"];
        let ask = CoverageAsk {
            expected_pin: c["pin"].as_str().unwrap().to_string(),
            min_size: mf["size"].as_i64(),
            min_at: mf["at"].as_str().filter(|s| !s.is_empty()).map(time),
        };
        let got = inference_service_history_counts_for(
            c["definition"].as_str().unwrap().as_bytes(),
            c["artifact"].as_str().unwrap().as_bytes(),
            &card,
            &ask,
        );
        match c.get("want") {
            Some(want) => {
                let want = want.as_str().unwrap();
                match got {
                    Err(e) => assert!(
                        e.to_string().contains(want)
                            && Some(e.property) == c["property"].as_str()
                            && INFERENCE_SERVICE_HISTORY_PROPERTIES.contains(&e.property),
                        "{name}: error {e}, want one containing {want:?} naming {}",
                        c["property"]
                    ),
                    Ok(_) => panic!("{name}: read, want an error containing {want:?}"),
                }
            }
            None => {
                let got = got.unwrap_or_else(|err| panic!("{name}: {err}"));
                assert_eq!(
                    got.as_ref().map(served_json),
                    c["expected"].as_object().map(|_| c["expected"].clone()),
                    "{name}"
                );
            }
        }
    }
}

/// The shared admit vectors (vectors/engine/admission/v0/admit.json,
/// capsule-engine#303): each names a case of cases.json and the caller's
/// refs, and gives the x-deal-v1 admit body as JCS text (null for a decision
/// without a tier) and whether an agreement may cite it.
#[test]
fn admit_vectors() {
    let cases: Value = serde_json::from_slice(&std::fs::read(vector_dir().join("cases.json")).unwrap()).unwrap();
    let by_name: BTreeMap<&str, &Value> =
        cases["cases"].as_array().unwrap().iter().map(|c| (c["case"].as_str().unwrap(), c)).collect();
    let set: Value = serde_json::from_slice(&std::fs::read(vector_dir().join("admit.json")).unwrap()).unwrap();
    let vectors = set["cases"].as_array().unwrap();
    assert!(!vectors.is_empty(), "no admit vectors");
    let strings =
        |v: &Value| -> Vec<String> { v.as_array().unwrap().iter().map(|s| s.as_str().unwrap().to_string()).collect() };
    for a in vectors {
        let name = a["case"].as_str().unwrap();
        let c = by_name.get(name).unwrap_or_else(|| panic!("{name}: no such case in cases.json"));
        let src = std::fs::read(vector_dir().join(c["pack"].as_str().unwrap())).unwrap();
        let p = Pack::load(&src).unwrap();
        let d = evaluate(&p, &decode_input(&c["input"]));
        let refs = AdmitRefs {
            asks: strings(&a["asks"]),
            answers: strings(&a["answers"]),
            // null: no card was received (evidencebook#1715).
            card_digest: a["card_digest"].as_str().unwrap_or_default().into(),
            no_card: a["card_digest"].is_null(),
            nonce: a["nonce"].as_str().unwrap().into(),
        };
        let got = match d.admit(&refs) {
            Ok(body) => Some(canon::jcs(&body).unwrap()),
            Err(AdmitError::NoTier) => {
                assert!(d.tier.is_none(), "{name}: NoTier at a tier");
                None
            }
            Err(e) => panic!("{name}: {e}"),
        };
        assert_eq!(got.as_deref(), a["admit"].as_str(), "{name}: admit");
        assert_eq!(Some(d.admits_deal), a["admits_deal"].as_bool(), "{name}: admits_deal");
    }
}

#[test]
fn admit_refuses_a_member_that_is_not_hex() {
    let mut d = Decision {
        verdict: Verdict::Go,
        source: "rows".into(),
        tier: Some("T1".into()),
        admits_deal: true,
        band: None,
        rows: Vec::new(),
        asks: Vec::new(),
        pack: PackRef { id: "asg/x/1.0.0".into(), digest: "a".repeat(64) },
        coverage: None,
        composed: None,
        card_received: None,
    };
    let ok = AdmitRefs { card_digest: "c".repeat(64), nonce: "e".repeat(64), ..Default::default() };
    // No refs are written as empty arrays, as the profile requires.
    let body = canon::jcs(&d.admit(&ok).unwrap()).unwrap();
    assert!(body.contains(r#""asks":[]"#) && body.contains(r#""answers":[]"#), "{body}");
    for (what, edit) in [
        ("asks[0]", Box::new(|r: &mut AdmitRefs| r.asks = vec!["x".into()]) as Box<dyn Fn(&mut AdmitRefs)>),
        ("answers[0]", Box::new(|r: &mut AdmitRefs| r.answers = vec!["A".repeat(64)])),
        ("card_digest", Box::new(|r: &mut AdmitRefs| r.card_digest = "c".repeat(63))),
        ("nonce", Box::new(|r: &mut AdmitRefs| r.nonce = String::new())),
    ] {
        let mut r = ok.clone();
        edit(&mut r);
        assert_eq!(d.admit(&r), Err(AdmitError::NotHex(what.into())), "{what}");
    }
    d.tier = None;
    assert_eq!(d.admit(&ok), Err(AdmitError::NoTier));
    // Malformed refs are refused whatever the verdict, a NO included.
    assert_eq!(d.admit(&AdmitRefs::default()), Err(AdmitError::NotHex("card_digest".into())));
}

/// admit_test.go TestAdmitNoCard: card_digest is null only for a decision
/// that records no card received (evidencebook#1715).
#[test]
fn admit_no_card() {
    let mut d = Decision {
        verdict: Verdict::Go,
        source: "rows".into(),
        tier: Some("T2".into()),
        admits_deal: true,
        band: None,
        rows: Vec::new(),
        asks: Vec::new(),
        pack: PackRef { id: "asg/x/1.0.0".into(), digest: "a".repeat(64) },
        coverage: None,
        composed: None,
        card_received: Some(false),
    };
    let no_card = AdmitRefs { no_card: true, nonce: "e".repeat(64), ..Default::default() };
    let body = canon::jcs(&d.admit(&no_card).unwrap()).unwrap();
    assert!(body.contains(r#""card_digest":null"#), "{body}");
    // A digest stays allowed for such a decision, as for any other.
    let digest = AdmitRefs { card_digest: "c".repeat(64), nonce: "e".repeat(64), ..Default::default() };
    assert!(d.admit(&digest).is_ok());
    // no_card with a digest is malformed refs, refused whatever the decision.
    let both = AdmitRefs { card_digest: "c".repeat(64), ..no_card.clone() };
    assert_eq!(d.admit(&both), Err(AdmitError::DigestWithNoCard));
    // A decision that received a card, or that records nothing about it,
    // names the card's digest.
    for received in [Some(true), None] {
        d.card_received = received;
        assert_eq!(d.admit(&no_card), Err(AdmitError::CardReceived), "{received:?}");
        // A NO too: the contradiction is refused before the missing tier.
        let mut no = d.clone();
        no.verdict = Verdict::No;
        no.tier = None;
        assert_eq!(no.admit(&no_card), Err(AdmitError::CardReceived), "{received:?}, a NO");
    }
    // A NO with no card received is not sealed, as any NO.
    d.card_received = Some(false);
    d.verdict = Verdict::No;
    d.tier = None;
    assert_eq!(d.admit(&no_card), Err(AdmitError::NoTier));
}

/// A composed decision is not sealed as an admit, and `composable` refuses a
/// pair, a third pack and no pack from the packs alone.
#[test]
fn composed_decision_is_not_an_admit_and_composable_refuses_from_the_packs() {
    let load = |p: &str| Pack::load(&std::fs::read(vector_dir().join(p)).unwrap()).unwrap();
    let (ladder, node, bad) =
        (load("packs/ladder.json"), load("packs/compose-node.json"), load("packs/compose-node-bad.json"));
    let inputs = Inputs::at(Timestamp::parse_rfc3339("2026-10-30T12:00:00Z").unwrap());
    let d = compose(&[&ladder, &node], &inputs).unwrap();
    let h = "a".repeat(64);
    let refs = AdmitRefs { card_digest: h.clone(), nonce: h, ..Default::default() };
    assert_eq!(d.admit(&refs), Err(AdmitError::Composed));
    assert!(capsule_engine::admission::composable(&[]).is_err());
    assert!(capsule_engine::admission::composable(&[&ladder, &ladder, &ladder]).is_err());
    assert!(capsule_engine::admission::composable(&[&ladder, &bad]).is_err());
    assert!(capsule_engine::admission::composable(&[&ladder, &ladder]).is_ok());
}

/// standard_history_test.go shCards: each passing case of a shared
/// standard_history vector file, with its card as JCS bytes.
fn passing_cards(file: &str) -> Vec<(String, Vec<u8>, Value)> {
    let path = Path::new(env!("CARGO_MANIFEST_DIR")).join("../../../testdata/standard-history-v0").join(file);
    let set: Value = serde_json::from_slice(&std::fs::read(&path).unwrap()).unwrap();
    let cards: Vec<_> = set["cases"]
        .as_array()
        .unwrap()
        .iter()
        .filter(|c| c["expected"]["fails"].as_array().is_none_or(Vec::is_empty))
        .map(|c| {
            let card = c["inputs"]["card"].clone();
            let jcs = canon::jcs(&canon::from_json(&card).unwrap()).unwrap();
            (c["id"].as_str().unwrap().to_string(), jcs.into_bytes(), card)
        })
        .collect();
    assert!(!cards.is_empty(), "no passing cards in {file}");
    cards
}

/// standard_history_test.go TestStandardHistory7Vectors, ...8Vectors and
/// ...9Vectors: only the `_final` parts are decided.
#[test]
fn standard_history_7_to_9_vectors() {
    let readers: [(&str, Reader); 3] = [
        ("vectors-7.json", standard_history_7_counts),
        ("vectors-8.json", standard_history_8_counts),
        ("vectors-9.json", standard_history_9_counts),
    ];
    for (i, (file, read)) in readers.iter().enumerate() {
        for (id, artifact, card) in passing_cards(file) {
            let (bands, d) = read(&artifact).unwrap_or_else(|e| panic!("{file} {id}: {e}"));
            let banded = card["bands"].as_array().unwrap().iter().filter(|b| !b["decade"].is_null()).count();
            assert!(banded > 0 && bands.len() == banded, "{file} {id}: {} bands, want {banded}", bands.len());
            let received = &card["disputes"]["received"];
            let part = |k: String| received["by_outcome"][k.as_str()].as_i64().unwrap();
            let sum = |suffix: &str| {
                ["for", "against", "split", "no_finding"].map(|o| part(format!("{o}_{suffix}"))).iter().sum()
            };
            let want = Decided { against: part("against_final".into()), of: sum("final") };
            assert_eq!(d.decided, Some(want), "{file} {id}: decided");
            assert_eq!(d.provisional, sum("provisional"), "{file} {id}: provisional");
            assert_eq!((d.open, d.of), (part("open".into()), received["of"].as_i64().unwrap()), "{file} {id}");
            for (j, (other, read)) in readers.iter().enumerate() {
                if i != j {
                    let e = read(&artifact).expect_err("another reader read it");
                    assert!(e.0.contains("derivation is"), "{file} {id} by {other}'s reader: {e}");
                }
            }
            for read in [
                standard_history_counts,
                standard_history_3_counts,
                standard_history_5_counts,
                standard_history_6_counts,
            ] {
                let e = read(&artifact).expect_err("an earlier reader read it");
                assert!(e.0.contains("derivation is"), "{file} {id}: {e}");
            }
        }
    }
}

/// standard_history.go finalDisputes: each total is held to 2^53 - 1, a
/// missing part refuses the card, and the parts are read outcome by outcome,
/// `_final` before `_provisional`.
#[test]
fn standard_history_7_totals_and_missing_parts() {
    const MAX: i64 = 9_007_199_254_740_991;
    let outcomes = ["for", "against", "split", "no_finding"];
    let mut by = Map::new();
    by.insert("open".into(), 0.into());
    for o in outcomes {
        by.insert(format!("{o}_final"), MAX.into());
        by.insert(format!("{o}_provisional"), MAX.into());
    }
    let read = |by: &Map<String, Value>| {
        let card = serde_json::json!({"derivation": "standard_history/7", "bands": [],
            "disputes": {"received": {"of": 0, "by_outcome": by}}});
        standard_history_7_counts(canon::jcs(&canon::from_json(&card).unwrap()).unwrap().as_bytes())
    };
    let (_, d) = read(&by).unwrap();
    assert_eq!((d.decided, d.provisional), (Some(Decided { against: MAX, of: MAX }), MAX));

    for o in outcomes {
        for part in ["final", "provisional"] {
            let key = format!("{o}_{part}");
            let mut less = by.clone();
            less.remove(&key);
            let e = read(&less).unwrap_err();
            assert!(e.0.contains(&format!("by_outcome.{key}:")), "{key}: {e}");
        }
    }
    let mut two = by.clone();
    two.remove("for_provisional");
    two.remove("against_final");
    let e = read(&two).unwrap_err();
    assert!(e.0.contains("by_outcome.for_provisional:"), "{e}");
}

/// standard_history_test.go TestStandardHistory7CountsOnlyFinalRulings and
/// the refusals of TestStandardHistory7Refusals.
#[test]
fn standard_history_7_counts_only_final_rulings() {
    let card = |parts: &[(&str, i64)]| {
        let mut by = Map::new();
        for k in ["open", "withdrawn"] {
            by.insert(k.into(), 0.into());
        }
        for o in ["for", "against", "split", "no_finding"] {
            by.insert(format!("{o}_provisional"), 0.into());
            by.insert(format!("{o}_final"), 0.into());
        }
        for (k, n) in parts {
            by.insert((*k).into(), (*n).into());
        }
        let card = serde_json::json!({"derivation": "standard_history/7", "bands": [],
            "disputes": {"received": {"of": 0, "by_outcome": by}}});
        canon::jcs(&canon::from_json(&card).unwrap()).unwrap().into_bytes()
    };
    for (parts, against, of, provisional) in [
        (&[("against_final", 3), ("for_final", 2), ("split_final", 1), ("no_finding_final", 4)][..], 3, 10, 0),
        (&[("against_provisional", 5), ("for_final", 1)][..], 0, 1, 5),
        (&[("against_provisional", 2), ("for_provisional", 1), ("split_provisional", 1)][..], 0, 0, 4),
        (&[("against_final", 1), ("against_provisional", 2), ("for_final", 1), ("for_provisional", 3)][..], 1, 2, 5),
    ] {
        let (_, d) = standard_history_7_counts(&card(parts)).unwrap();
        assert_eq!((d.decided, d.provisional), (Some(Decided { against, of }), provisional), "{parts:?}");
    }
    let e = standard_history_7_counts(&card(&[("open", -1)])).unwrap_err();
    assert!(e.0.contains("by_outcome.open"), "{e}");
    // A /6 shaped by_outcome (no _final parts) is not a /7 tally.
    let six = serde_json::json!({"derivation": "standard_history/7", "bands": [],
        "disputes": {"received": {"of": 2, "by_outcome": {"open": 0, "for": 0, "against": 2, "split": 0, "no_finding": 0}}}});
    let e = standard_history_7_counts(canon::jcs(&canon::from_json(&six).unwrap()).unwrap().as_bytes()).unwrap_err();
    assert!(e.0.contains("for_final"), "{e}");
}
