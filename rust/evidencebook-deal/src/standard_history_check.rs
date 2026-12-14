//! What a reader checks of a `standard_history/1` or `/3` card it was handed
//! (SH §6, and §11 for `/3`): `card_form`, `counts_integral` and
//! `denominator`, the three properties that need nothing but the card. A port
//! of those parts of Go's `standardhistory.CheckAs`
//! (evidencebook#1624), which Go's and Python's staple checks apply.
//!
//! [`check_staple`] is the crate's staple check with them: the store's own
//! `check_staple` reads only the card's members
//! ([`StapleCheck::card_form_checked`] is false), so a card with a malformed
//! value passes it. Every verdict here is Go's for the same card octets,
//! which the shared vectors `testdata/staple/card-check.json` hold. No policy,
//! anchor or deals are taken, so `window_from_policy`, `as_of` and
//! `counts_recompute` are never checked.

use evidencebook::staple::{StapleCheck, StapleError};
use serde_json::{Map, Value};

use crate::check::no_reserved_members;
use crate::standard_history_card::{
    currency, DISPUTE_OUTCOMES, FORUMS, HAPPENED, MAX_COUNT, OUTCOMES, ROLES, SIDES,
};

const DERIVATION_1: &str = evidencebook::staple::DERIVATION_STANDARD_HISTORY;
const DERIVATION_3: &str = evidencebook::staple::DERIVATION_STANDARD_HISTORY_3;

const HOLDERS: [(&str, &str); 2] = [("person", "person_declared"), ("node", "node_declared")];
const CARD_MEMBERS: [&str; 14] = [
    "derivation",
    "holder_kind",
    "controller_class",
    "anchor",
    "since",
    "window",
    "policy",
    "bands",
    "disputes",
    "in_window",
    "class_missing",
    "outcomes",
    "roles",
    "happened",
];
/// What a `/3` card has beside [`CARD_MEMBERS`] (SH §11).
const SHELF_MEMBERS: [&str; 6] = [
    "unpriced",
    "coverage_start",
    "not_counted",
    "remedied",
    "not_honoured",
    "local_times",
];
/// SH §11.6: the parts of `not_counted`.
const NOT_COUNTED_PARTS: [&str; 2] = ["shop_preauth", "no_witness_time"];
/// The tallies whose `count` is at most their `of`; every other tally's parts
/// add up to it.
const COUNTS: [&str; 4] = ["class_missing", "remedied", "not_honoured", "local_times"];

/// The three properties of SH §6 that a card shows on its own.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub struct CardProperties {
    pub card_form: bool,
    pub counts_integral: bool,
    /// `None` when the form or the counts fail, so it is not checked.
    pub denominator: Option<bool>,
}

impl CardProperties {
    /// Whether no property fails.
    pub fn pass(&self) -> bool {
        self.card_form && self.counts_integral && self.denominator == Some(true)
    }
}

/// Why [`check_staple`] does not pass a staple.
#[derive(Debug, thiserror::Error, PartialEq, Eq)]
pub enum CardCheckError {
    /// The store's staple check refused it.
    #[error(transparent)]
    Staple(#[from] StapleError),
    /// The stapled card fails the named property.
    #[error("staple: the stapled card fails {0}")]
    Refused(&'static str),
}

/// [`evidencebook::staple::check_staple`], and then, for a `standard_history/1`
/// or `/3` card, [`check_card`]: a card that fails a property is refused, and
/// one that passes is returned with `card_form_checked` true. Every other
/// derivation's result is the store's, unchanged.
pub fn check_staple(
    request: &[u8],
    reply: &[u8],
    holder: &str,
) -> Result<StapleCheck, CardCheckError> {
    let mut checked = evidencebook::staple::check_staple(request, reply, holder)?;
    if let Some(properties) = check_card(&checked.derivation, &checked.artifact) {
        if !properties.card_form {
            return Err(CardCheckError::Refused("card_form"));
        }
        if !properties.counts_integral {
            return Err(CardCheckError::Refused("counts_integral"));
        }
        if properties.denominator != Some(true) {
            return Err(CardCheckError::Refused("denominator"));
        }
        checked.card_form_checked = true;
    }
    Ok(checked)
}

/// The properties of a card under the token `derivation`, the one the request
/// named. [`check_staple`] passes the signed octets the store's strict decode
/// accepted; a direct caller gives the card's canonical (JCS) octets. For
/// those, [`CardProperties::pass`] is Go's verdict. A card serde_json does not
/// read (a member name it reserves, or nesting of 128 levels or more) reads
/// `card_form` and `counts_integral` as failed and `denominator` as not
/// checked, where Go may pass `counts_integral`; Go refuses it too.
/// Bytes that are not canonical may be refused where Go's `CheckAs` reads
/// them. `None` for a token this module does not check: that is no verdict,
/// and never a pass.
pub fn check_card(derivation: &str, card: &[u8]) -> Option<CardProperties> {
    if derivation != DERIVATION_1 && derivation != DERIVATION_3 {
        return None;
    }
    // A reserved member name would make serde_json read an object as a
    // number, where Go reads the object: such a card is not read at all.
    let parsed: Option<Value> = no_reserved_members(card)
        .ok()
        .and_then(|()| serde_json::from_slice(card).ok());
    let form = parsed
        .as_ref()
        .is_some_and(|v| card_form(v, derivation).is_some());
    let integral = parsed.as_ref().is_some_and(counts_integral);
    let denominator = match &parsed {
        Some(v) if form && integral => Some(denominator(v, derivation).is_some()),
        _ => None,
    };
    Some(CardProperties {
        card_form: form,
        counts_integral: integral,
        denominator,
    })
}

/// `Some` when `ok`, for `?`.
fn need(ok: bool) -> Option<()> {
    ok.then_some(())
}

/// The token's tallies of SH §4 (§11.6 for `/3`) and their parts.
fn tallies(derivation: &str) -> Vec<(&'static str, &'static [&'static str])> {
    let mut out: Vec<(&str, &[&str])> = vec![
        ("in_window", &["counted", "not_counted"]),
        ("class_missing", &["count"]),
        ("outcomes", &OUTCOMES),
        ("roles", &ROLES),
        ("happened", &HAPPENED),
    ];
    if derivation == DERIVATION_3 {
        out.extend([
            ("not_counted", &NOT_COUNTED_PARTS[..]),
            ("remedied", &["count"][..]),
            ("not_honoured", &["count"][..]),
            ("local_times", &["count"][..]),
        ]);
    }
    out
}

/// A number's value. One out of f64's range is +infinity, whatever its sign,
/// as Go's checker reads it; no count accepts it.
fn num(v: &Value) -> f64 {
    v.as_number()
        .and_then(|n| n.to_string().parse::<f64>().ok())
        .filter(|f| f.is_finite())
        .unwrap_or(f64::INFINITY)
}

fn exactly(m: &Map<String, Value>, members: &[&str]) -> bool {
    m.len() == members.len() && members.iter().all(|k| m.contains_key(*k))
}

/// Exactly the parts, each a number, and optionally `of`.
fn tally_form<'a>(members: impl Iterator<Item = (&'a String, &'a Value)>, parts: &[&str]) -> bool {
    let mut seen = 0;
    for (name, count) in members {
        if !count.is_number() {
            return false;
        }
        if parts.contains(&name.as_str()) {
            seen += 1;
        } else if name != "of" {
            return false;
        }
    }
    seen == parts.len()
}

fn tally_value(v: Option<&Value>, parts: &[&str]) -> bool {
    v.and_then(Value::as_object)
        .is_some_and(|m| tally_form(m.iter(), parts))
}

fn hex64(v: &Value) -> bool {
    v.as_str()
        .is_some_and(|s| s.len() == 64 && s.bytes().all(|c| matches!(c, b'0'..=b'9' | b'a'..=b'f')))
}

/// `YYYY-MM`.
fn month(v: &Value) -> Option<&str> {
    let s = v.as_str()?;
    let b = s.as_bytes();
    let ok = b.len() == 7
        && b[..4].iter().all(u8::is_ascii_digit)
        && b[4] == b'-'
        && matches!((b[5], b[6]), (b'0', b'1'..=b'9') | (b'1', b'0'..=b'2'));
    ok.then_some(s)
}

/// `{"all": true}` or `{"months": n}` with `n >= 1`. A month count that is no
/// integer is `counts_integral`'s failure.
fn window_form(v: &Value) -> bool {
    let Some(m) = v.as_object().filter(|m| m.len() == 1) else {
        return false;
    };
    match (m.get("all"), m.get("months")) {
        (Some(all), _) => all == &Value::Bool(true),
        (None, Some(months)) => months.is_number() && num(months) >= 1.0,
        (None, None) => false,
    }
}

/// SH §6 `card_form`: `Some` when the card is of the token's form.
fn card_form(v: &Value, derivation: &str) -> Option<()> {
    let shelf = derivation == DERIVATION_3;
    let card = v.as_object()?;
    let extra: &[&str] = if shelf { &SHELF_MEMBERS } else { &[] };
    need(
        card.len() == CARD_MEMBERS.len() + extra.len()
            && CARD_MEMBERS
                .iter()
                .chain(extra)
                .all(|k| card.contains_key(*k)),
    )?;
    need(card["derivation"] == derivation)?;
    let kind = card["holder_kind"].as_str()?;
    let (_, class) = HOLDERS.iter().find(|(k, _)| *k == kind)?;
    need(card["controller_class"] == *class)?;
    need(hex64(&card["anchor"]) && hex64(&card["policy"]))?;
    let since = month(&card["since"])?;
    need(window_form(&card["window"]))?;
    for (name, parts) in tallies(derivation) {
        need(tally_value(card.get(name), parts))?;
    }
    if shelf {
        need(tally_value(card.get("unpriced"), &OUTCOMES))?;
        need(month(&card["coverage_start"])? >= since)?;
    }
    // Bands run by currency, then decade, a null decade first.
    let mut previous: Option<(&str, Option<f64>)> = None;
    for band in card["bands"].as_array()? {
        let band = band.as_object()?;
        let code = band.get("currency")?.as_str().filter(|c| currency(c))?;
        let decade = match band.get("decade")? {
            Value::Null => None,
            n @ Value::Number(_) => Some(num(n)),
            _ => return None,
        };
        need(tally_form(
            band.iter()
                .filter(|(k, _)| *k != "currency" && *k != "decade"),
            &OUTCOMES,
        ))?;
        if let Some((last_code, last)) = previous {
            let decade_runs_back = match (last, decade) {
                (Some(_), None) => true,
                (None, Some(_)) => false,
                (None, None) => true,
                (Some(a), Some(b)) => b <= a,
            };
            need(!(code < last_code || (code == last_code && decade_runs_back)))?;
        }
        previous = Some((code, decade));
    }
    let disputes = card["disputes"].as_object()?;
    need(exactly(disputes, &SIDES))?;
    for side in disputes.values() {
        let side = side.as_object()?;
        need(side.len() == 2 + usize::from(side.contains_key("of")))?;
        need(side.get("of").is_none_or(Value::is_number))?;
        need(tally_value(side.get("by_outcome"), &DISPUTE_OUTCOMES))?;
        need(tally_value(side.get("by_forum"), &FORUMS))?;
    }
    Some(())
}

/// Whether every number under `v` is an integer from `low` to 2^53 - 1.
fn integral(v: &Value, low: f64) -> bool {
    match v {
        Value::Object(m) => m.values().all(|v| integral(v, low)),
        Value::Array(a) => a.iter().all(|v| integral(v, low)),
        Value::Number(_) => {
            let f = num(v);
            f == f.trunc() && f >= low && f <= MAX_COUNT as f64
        }
        _ => true,
    }
}

/// SH §6 `counts_integral`: every number an integer of at most 2^53 - 1 in
/// magnitude, and 0 or more except a band's decade.
fn counts_integral(card: &Value) -> bool {
    let low = -(MAX_COUNT as f64);
    let Some(members) = card.as_object() else {
        return integral(card, 0.0);
    };
    members
        .iter()
        .all(|(name, v)| match v.as_array().filter(|_| name == "bands") {
            Some(bands) => bands.iter().all(|band| match band.as_object() {
                Some(b) => b
                    .iter()
                    .all(|(k, v)| integral(v, if k == "decade" { low } else { 0.0 })),
                None => integral(band, 0.0),
            }),
            None => integral(v, 0.0),
        })
}

fn field(t: &Value, name: &str) -> Option<f64> {
    t.get(name).map(num)
}

/// The parts add up to `of`.
fn partitions(t: &Value, parts: &[&str]) -> Option<()> {
    let of = field(t, "of")?;
    let mut sum = 0.0;
    for part in parts {
        sum += field(t, part)?;
    }
    need(sum == of)
}

/// SH §4 "Denominators" (§11.6 for `/3`), on a card whose form and counts
/// pass: `Some` when they hold.
fn denominator(card: &Value, derivation: &str) -> Option<()> {
    let shelf = derivation == DERIVATION_3;
    let of = |name: &str| field(&card[name], "of");
    for (name, parts) in tallies(derivation) {
        let tally = &card[name];
        if COUNTS.contains(&name) {
            need(field(tally, "count")? <= field(tally, "of")?)?;
        } else {
            partitions(tally, parts)?;
        }
    }
    let counted = field(&card["in_window"], "counted")?;
    for name in ["class_missing", "outcomes", "roles", "happened"] {
        need(of(name)? == counted)?;
    }
    if shelf {
        need(of("local_times")? == counted)?;
        need(of("not_counted")? == field(&card["in_window"], "not_counted")?)?;
    }
    let bands = card["bands"].as_array()?;
    for band in bands {
        partitions(band, &OUTCOMES)?;
        need(field(band, "of")? >= 1.0)?;
    }
    // On a /3 card the bands and `unpriced` together partition the outcomes.
    let unpriced = card.get("unpriced");
    if let Some(u) = unpriced {
        partitions(u, &OUTCOMES)?;
    }
    for outcome in std::iter::once("of").chain(OUTCOMES) {
        let mut sum = 0.0;
        for band in bands.iter().chain(unpriced) {
            sum += field(band, outcome)?;
        }
        need(sum == field(&card["outcomes"], outcome)?)?;
    }
    if shelf {
        // SH §11.4: a did_not_hold deal is in at most one of the two counts.
        let did_not_hold = field(&card["outcomes"], "did_not_hold")?;
        need(of("remedied")? == did_not_hold && of("not_honoured")? == did_not_hold)?;
        need(
            field(&card["remedied"], "count")? + field(&card["not_honoured"], "count")?
                <= did_not_hold,
        )?;
    }
    for side in card["disputes"].as_object()?.values() {
        let total = field(side, "of")?;
        partitions(&side["by_outcome"], &DISPUTE_OUTCOMES)?;
        partitions(&side["by_forum"], &FORUMS)?;
        need(field(&side["by_outcome"], "of")? == total)?;
        need(field(&side["by_forum"], "of")? == total)?;
    }
    Some(())
}
