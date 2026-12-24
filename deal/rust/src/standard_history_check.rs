//! What a reader checks of a `standard_history/1` to `/7` card it was handed
//! (SH §6, and §11 to §16 for `/3` on): [`check_card`] reports `card_form`,
//! `counts_integral` and `denominator`, the three properties that need nothing
//! but the card, and [`check_as`] all six of SH §6 from whatever the caller
//! holds beside it, as Go's `standardhistory.CheckAs` does (evidencebook#1624,
//! #2188), which Go's and Python's staple checks apply.
//!
//! [`check_staple`] is the crate's staple check with them, through the
//! store's `check_staple_with`: the store's own `check_staple` has no checker,
//! so it never passes a `/1` or `/3` card ([`CardCheckError::NoCardChecker`]).
//! Every verdict here is Go's for the same card octets,
//! which the shared vectors `testdata/staple/card-check.json` hold. No policy,
//! anchor or deals are taken, so `window_from_policy`, `as_of` and
//! `counts_recompute` are never checked.

use capsule_evidence_store::staple::{
    CardCheckerError, CardState, CardVerdict, PropertyRow, StapleCheck,
};
use serde_json::{Map, Value};

use crate::check::no_reserved_members;
use crate::standard_history_card::{
    counts, counts_all, currency, dispute_outcomes, finalitied, is_derivation, kinded,
    seller_tallied, shelf, time, StandardHistoryError, Window, AGREED_FORUM_PARTS, COUNTS_LABEL,
    DELIVERY_PARTS, DERIVATION_3, DERIVATION_9, FORUMS, HAPPENED, HOLDER_BUSINESS, MAX_COUNT,
    OUTCOMES, OUTSIDE_PAYMENT_PARTS, RETURN_PARTS, ROLES, SIDES, UNANSWERED_PARTS,
};

/// The deepest a value may nest, as the store reads a card.
const MAX_NESTING: usize = 32;

const DERIVATION_1: &str = capsule_evidence_store::staple::DERIVATION_STANDARD_HISTORY;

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
/// What a card of the token has beside [`CARD_MEMBERS`] (SH §4, §11.6, §12,
/// §14, §15.3).
fn extra_members(derivation: &str) -> Vec<&'static str> {
    let mut m = Vec::new();
    if derivation != DERIVATION_1 {
        m.push("unpriced");
    }
    if shelf(derivation) {
        m.extend(["coverage_start", "remedied", "not_honoured", "local_times"]);
    }
    if derivation == DERIVATION_3 {
        m.push("not_counted");
    }
    if counts_all(derivation) {
        m.push("shop_preauth");
    }
    if kinded(derivation) {
        m.extend([
            "returns",
            "condition_claims",
            "deliveries",
            "kind_not_stated",
        ]);
    }
    if seller_tallied(derivation) {
        m.extend(["unanswered", "agreed_forums"]);
    }
    if derivation == DERIVATION_9 {
        m.push("counts_label");
    }
    m
}
/// SH §11.6: the parts of `not_counted`.
const NOT_COUNTED_PARTS: [&str; 2] = ["shop_preauth", "no_witness_time"];
/// The tallies whose `count` is at most their `of`; every other tally's parts
/// add up to it, except `returns` and `condition_claims` (SH §15.3).
const COUNTS: [&str; 6] = [
    "class_missing",
    "remedied",
    "not_honoured",
    "local_times",
    "shop_preauth",
    "kind_not_stated",
];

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

/// Why [`check_staple`] does not pass a staple: the store's own error type,
/// where a card that fails a property is [`CardCheckError::CardRefused`] with
/// the property rows [`card_checker`] reported.
pub use capsule_evidence_store::staple::CardCheckError;

/// The company card checker for the store's `check_staple_with`: for a
/// `standard_history/1` to `/7` card, [`check_card`]'s three properties as
/// rows named `card_form`, `counts_integral` and `denominator` (each `PASS`,
/// `FAIL` or `NOT_CHECKED`), accepted only when none fails. A token it does
/// not check is not checked, never a pass.
pub fn card_checker(token: &str, card: &[u8]) -> Result<CardVerdict, CardCheckerError> {
    // The store hands a checker the signed octets undecoded, so the card's
    // canonical form is the checker's to enforce: a duplicate member, a number
    // that is not an integer or is past 2^53 - 1, or text that is no JSON is
    // refused here, before any property is read.
    let p = if is_strict(card) {
        check_card(token, card)
    } else {
        check_card(token, b"")
    };
    let Some(p) = p else {
        return Ok(CardVerdict {
            state: CardState::NotChecked,
            properties: Vec::new(),
        });
    };
    let row = |name: &str, ok: Option<bool>| PropertyRow {
        name: name.to_string(),
        status: match ok {
            Some(true) => "PASS",
            Some(false) => "FAIL",
            None => "NOT_CHECKED",
        }
        .to_string(),
    };
    Ok(CardVerdict {
        state: if p.pass() {
            CardState::Accept
        } else {
            CardState::Refuse
        },
        properties: vec![
            row("card_form", Some(p.card_form)),
            row("counts_integral", Some(p.counts_integral)),
            row("denominator", p.denominator),
        ],
    })
}

/// [`capsule_evidence_store::staple::check_staple_with`] with [`card_checker`]: the
/// staple check this crate offers a reader. A `standard_history/1` or `/3`
/// card (the tokens the store hands its checker) that fails a property is refused, and one that passes is returned
/// with its property rows. Every other
/// derivation's result is the store's, unchanged.
pub fn check_staple(
    request: &[u8],
    reply: &[u8],
    holder: &str,
) -> Result<StapleCheck, CardCheckError> {
    capsule_evidence_store::staple::check_staple_with(request, reply, holder, Some(&card_checker))
}

/// Whether `raw` is JSON whose objects have no duplicate member and whose
/// numbers are integers written plainly (no fraction, exponent or leading
/// zero; `-0` is 0) of at most 2^53 - 1 in magnitude, none deeper than
/// [`MAX_NESTING`] (the document is depth 0), as the store's strict decoder
/// reads a card. The store hands `check_staple_with`'s checker the signed
/// octets undecoded, so this layer, not the store, enforces it.
fn is_strict(raw: &[u8]) -> bool {
    if serde_json::from_slice::<Value>(raw).is_err() {
        return false;
    }
    // The text is valid JSON: scan it for the two things `Value` loses.
    fn ws(raw: &[u8], mut i: usize) -> usize {
        while matches!(raw.get(i), Some(b' ' | b'\t' | b'\n' | b'\r')) {
            i += 1;
        }
        i
    }
    fn string(raw: &[u8], start: usize) -> (usize, String) {
        let mut i = start + 1;
        while raw[i] != b'"' {
            i += if raw[i] == b'\\' { 2 } else { 1 };
        }
        let name = serde_json::from_slice(&raw[start..=i]).unwrap_or_default();
        (i + 1, name)
    }
    fn value(raw: &[u8], i: usize, depth: usize) -> Option<usize> {
        if depth > MAX_NESTING {
            return None;
        }
        let i = ws(raw, i);
        match raw[i] {
            b'{' => {
                let mut seen = std::collections::HashSet::new();
                let mut i = ws(raw, i + 1);
                if raw[i] == b'}' {
                    return Some(i + 1);
                }
                loop {
                    let (after, name) = string(raw, ws(raw, i));
                    if !seen.insert(name) {
                        return None;
                    }
                    i = value(raw, ws(raw, after) + 1, depth + 1)?;
                    i = ws(raw, i);
                    match raw[i] {
                        b',' => i += 1,
                        _ => return Some(i + 1),
                    }
                }
            }
            b'[' => {
                let mut i = ws(raw, i + 1);
                if raw[i] == b']' {
                    return Some(i + 1);
                }
                loop {
                    i = ws(raw, value(raw, i, depth + 1)?);
                    match raw[i] {
                        b',' => i += 1,
                        _ => return Some(i + 1),
                    }
                }
            }
            b'"' => Some(string(raw, i).0),
            b't' => Some(i + 4),
            b'f' => Some(i + 5),
            b'n' => Some(i + 4),
            _ => {
                let end = raw[i..]
                    .iter()
                    .position(|c| !matches!(c, b'-' | b'+' | b'.' | b'e' | b'E' | b'0'..=b'9'))
                    .map_or(raw.len(), |n| i + n);
                let n = std::str::from_utf8(&raw[i..end]).ok()?;
                let digits = n.strip_prefix('-').unwrap_or(n);
                let plain = !digits.is_empty()
                    && digits.bytes().all(|c| c.is_ascii_digit())
                    && (digits == "0" || !digits.starts_with('0'))
                    && digits.parse::<u64>().ok()? <= MAX_COUNT;
                plain.then_some(end)
            }
        }
    }
    value(raw, 0, 0).is_some_and(|end| ws(raw, end) == raw.len())
}

/// The properties of a card under the token `derivation`, the one the request
/// named. `card` is the card's canonical (JCS) octets: [`card_checker`] checks
/// that of the signed octets the store hands it undecoded, and a direct caller
/// gives such octets. For
/// those, [`CardProperties::pass`] is Go's verdict. A card serde_json does not
/// read (a member name it reserves, or nesting of 128 levels or more) reads
/// `card_form` and `counts_integral` as failed and `denominator` as not
/// checked, where Go may pass `counts_integral`; Go refuses it too.
/// Bytes that are not canonical may be refused where Go's `CheckAs` reads
/// them. `None` for a token this module does not check: that is no verdict,
/// and never a pass.
pub fn check_card(derivation: &str, card: &[u8]) -> Option<CardProperties> {
    if !is_derivation(derivation) {
        return None;
    }
    // A reserved member name would make serde_json read an object as a
    // number, where Go reads the object: such a card is not read at all.
    let parsed: Option<Value> = no_reserved_members(card)
        .ok()
        .and_then(|()| serde_json::from_slice(card).ok());
    Some(card_properties(parsed.as_ref(), derivation))
}

/// The three card-only properties of `card`, `None` for a card not read.
fn card_properties(card: Option<&Value>, derivation: &str) -> CardProperties {
    let form = card.is_some_and(|v| card_form(v, derivation).is_some());
    let integral = card.is_some_and(counts_integral);
    let denominator = match card {
        Some(v) if form && integral => Some(denominator(v, derivation).is_some()),
        _ => None,
    };
    CardProperties {
        card_form: form,
        counts_integral: integral,
        denominator,
    }
}

/// `Some` when `ok`, for `?`.
fn need(ok: bool) -> Option<()> {
    ok.then_some(())
}

/// The token's tallies of SH §4 (§11.6 for `/3`, §14, §15.3) and their parts.
fn tallies(derivation: &str) -> Vec<(&'static str, &'static [&'static str])> {
    let mut out: Vec<(&str, &[&str])> = vec![
        ("in_window", &["counted", "not_counted"]),
        ("class_missing", &["count"]),
        ("outcomes", &OUTCOMES),
        ("roles", &ROLES),
        ("happened", &HAPPENED),
    ];
    if derivation == DERIVATION_3 {
        out.push(("not_counted", &NOT_COUNTED_PARTS[..]));
    }
    if shelf(derivation) {
        out.extend([
            ("remedied", &["count"][..]),
            ("not_honoured", &["count"][..]),
            ("local_times", &["count"][..]),
        ]);
    }
    if counts_all(derivation) {
        out.push(("shop_preauth", &["count"][..]));
    }
    if kinded(derivation) {
        out.extend([
            ("returns", &RETURN_PARTS[..]),
            ("condition_claims", &["lost"][..]),
            ("deliveries", &DELIVERY_PARTS[..]),
            ("kind_not_stated", &["count"][..]),
        ]);
    }
    if seller_tallied(derivation) {
        out.extend([
            ("unanswered", &UNANSWERED_PARTS[..]),
            ("agreed_forums", &AGREED_FORUM_PARTS[..]),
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
    let card = v.as_object()?;
    let mut extra = extra_members(derivation);
    // SH §18.3: a business holder's /9 card adds both members or neither.
    let business = derivation == DERIVATION_9
        && (card.contains_key("holder_business") || card.contains_key("outside_payment"));
    if business {
        extra.extend(["holder_business", "outside_payment"]);
    }
    need(
        card.len() == CARD_MEMBERS.len() + extra.len()
            && CARD_MEMBERS
                .iter()
                .chain(&extra)
                .all(|k| card.contains_key(*k)),
    )?;
    need(card["derivation"] == derivation)?;
    let kind = card["holder_kind"].as_str()?;
    let (_, class) = HOLDERS.iter().find(|(k, _)| *k == kind)?;
    need(card["controller_class"] == *class)?;
    if derivation == DERIVATION_9 {
        need(card["counts_label"] == COUNTS_LABEL)?;
    }
    if business {
        need(card["holder_business"] == HOLDER_BUSINESS && kind == "node")?;
        need(tally_value(
            card.get("outside_payment"),
            &OUTSIDE_PAYMENT_PARTS,
        ))?;
    }
    need(hex64(&card["anchor"]) && hex64(&card["policy"]))?;
    let since = month(&card["since"])?;
    need(window_form(&card["window"]))?;
    for (name, parts) in tallies(derivation) {
        need(tally_value(card.get(name), parts))?;
    }
    if derivation != DERIVATION_1 {
        need(tally_value(card.get("unpriced"), &OUTCOMES))?;
    }
    if shelf(derivation) {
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
        need(tally_value(
            side.get("by_outcome"),
            dispute_outcomes(derivation),
        ))?;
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

/// SH §4 "Denominators" (§11.6 for `/3`, §14, §15.3, §16.3), on a card whose
/// form and counts pass: `Some` when they hold.
fn denominator(card: &Value, derivation: &str) -> Option<()> {
    let shelf = shelf(derivation);
    let of = |name: &str| field(&card[name], "of");
    for (name, parts) in tallies(derivation) {
        let tally = &card[name];
        // `of` is required of every tally.
        field(tally, "of")?;
        if COUNTS.contains(&name) {
            need(field(tally, "count")? <= field(tally, "of")?)?;
        } else if name == "returns" {
            // SH §15.3: three parts partition it; used_both and
            // condition_differs are among both.
            partitions(tally, &RETURN_PARTS[..3])?;
            need(
                field(tally, "used_both")? + field(tally, "condition_differs")?
                    <= field(tally, "both")?,
            )?;
        } else if name == "condition_claims" {
            need(field(tally, "lost")? <= field(tally, "of")?)?;
        } else if name == "unanswered" {
            // SH §17.3: answered and withdrawn disputes are in neither part.
            need(field(tally, "count")? + field(tally, "waiting")? <= field(tally, "of")?)?;
        } else if name == "agreed_forums" {
            // SH §17.3: a sale names no forum or at least one class, and may
            // name several, so the classes do not partition `of`.
            let named = field(tally, "of")? - field(tally, "none")?;
            need(named >= 0.0)?;
            let mut sum = 0.0;
            for f in FORUMS {
                let n = field(tally, f)?;
                need(n <= named)?;
                sum += n;
            }
            need(sum >= named)?;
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
    }
    if derivation == DERIVATION_3 {
        need(of("not_counted")? == field(&card["in_window"], "not_counted")?)?;
    }
    // SH §14: every deal in the window is counted, none is not counted, and a
    // deal of the class shop_preauth carries a class, so it is never in
    // class_missing.
    if counts_all(derivation) {
        need(
            field(&card["in_window"], "not_counted")? == 0.0
                && of("shop_preauth")? == counted
                && field(&card["shop_preauth"], "count")? + field(&card["class_missing"], "count")?
                    <= counted,
        )?;
    }
    // SH §15.3: a condition claim the holder raised is one of its raised
    // disputes. A raised tally with no `of` fails on its own below.
    if kinded(derivation) {
        need(of("condition_claims")? <= field(&card["disputes"]["raised"], "of")?)?;
    }
    // SH §16.3: a loss counted is a final one the raised disputes hold.
    if finalitied(derivation) {
        need(
            field(&card["condition_claims"], "lost")?
                <= field(&card["disputes"]["raised"]["by_outcome"], "against_final")?,
        )?;
    }
    // SH §17.3: agreed_forums counts the deals the holder provided, and
    // unanswered some of the disputes it received, none when it provided no
    // deal. A received tally with no `of` fails on its own below.
    if seller_tallied(derivation) {
        let received = field(&card["disputes"]["received"], "of")?;
        let provided = field(&card["roles"], "provided")?;
        need(
            of("agreed_forums")? == provided
                && of("unanswered")? <= received
                && (provided != 0.0 || of("unanswered")? == 0.0),
        )?;
    }
    // SH §18.3: outside_payment's two parts partition it, among the counted
    // deals.
    if let Some(paid) = card.get("outside_payment") {
        partitions(paid, &OUTSIDE_PAYMENT_PARTS)?;
        need(field(paid, "of")? <= field(&card["outcomes"], "of")?)?;
    }
    let bands = card["bands"].as_array()?;
    for band in bands {
        partitions(band, &OUTCOMES)?;
        need(field(band, "of")? >= 1.0)?;
    }
    // On a /2 or later card the bands and `unpriced` together partition the
    // outcomes.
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
        partitions(&side["by_outcome"], dispute_outcomes(derivation))?;
        partitions(&side["by_forum"], &FORUMS)?;
        need(field(&side["by_outcome"], "of")? == total)?;
        need(field(&side["by_forum"], "of")? == total)?;
    }
    Some(())
}

/// A property's status, SH §6 and IP §7.1.
pub const PASS: &str = "PASS";
pub const FAIL: &str = "FAIL";
pub const NOT_CHECKED: &str = "NOT_CHECKED";

/// SH §6, in the order a verifier reports them.
pub const PROPERTIES: [&str; 6] = [
    "card_form",
    "counts_integral",
    "denominator",
    "window_from_policy",
    "as_of",
    "counts_recompute",
];

fn status(ok: bool) -> &'static str {
    if ok {
        PASS
    } else {
        FAIL
    }
}

/// Whether two JSON values are equal as Go compares them after decoding: a
/// number by its value (a card travels as JCS, which writes 75.0 as 75), every
/// other value as written.
fn same(a: &Value, b: &Value) -> bool {
    match (a, b) {
        (Value::Number(_), Value::Number(_)) => num(a) == num(b),
        (Value::Object(x), Value::Object(y)) => {
            x.len() == y.len() && x.iter().all(|(k, v)| y.get(k).is_some_and(|w| same(v, w)))
        }
        (Value::Array(x), Value::Array(y)) => {
            x.len() == y.len() && x.iter().zip(y).all(|(v, w)| same(v, w))
        }
        _ => a == b,
    }
}

/// A policy's window (SH §5.1): `{"all": true}`, or a whole number of months
/// from 1 to 2^53 - 1.
fn policy_window(w: &Value) -> Option<Window> {
    if !window_form(w) {
        return None;
    }
    let m = w.as_object()?;
    if m.contains_key("all") {
        return Some(Window::All);
    }
    let months = num(&m["months"]);
    (months == months.trunc() && months <= MAX_COUNT as f64)
        .then_some(Window::Months(months as u64))
}

/// A malformed input, never a malformed card, as Go's `CheckAs` reports it.
fn malformed<T>(what: impl Into<String>) -> Result<T, StandardHistoryError> {
    Err(StandardHistoryError(what.into()))
}

/// The six card properties of SH §6, in the order of [`PROPERTIES`], for `card`
/// checked under the token `derivation`, the one the request named, as Go's
/// `CheckAs` reports them.
///
/// `policy` is `{"digest", "window"}` (SH §5.1); `as_of` is `{"anchor",
/// "anchor_time", "first_checkpoint_time"}`, and under `/3` to `/7` also
/// `"coverage_start_time"` (SH §11.7); `deals` is every deal entry the stream
/// holds at the anchor, passed only when the verifier has shown coverage and
/// no payload member the mapping reads is withheld (SH §6 "Handing the
/// material"). The counts are recomputed over the card's own window, so the
/// policy is not needed for them. Each is optional; a property that needs a
/// missing one is `NOT_CHECKED`.
///
/// An unknown token, or an input that is malformed (a window that is none, a
/// time that is not one, a malformed deal entry), is an error, never a
/// verdict.
///
/// A business holder's `/9` card whose entries name a settlement is checked
/// with [`check_reported`], which takes the check reports handed over; here
/// none are, so its `counts_recompute` is `NOT_CHECKED` (SH §18.3).
pub fn check_as(
    derivation: &str,
    card: &Value,
    policy: Option<&Value>,
    as_of: Option<&Value>,
    deals: Option<&[Value]>,
) -> Result<Vec<(&'static str, &'static str)>, StandardHistoryError> {
    check_reported(derivation, card, policy, as_of, deals, &[])
}

/// [`check_as`] with `settlement_reports`, the settlements whose check reports
/// were handed over with the deal entries (SH §18.3).
pub fn check_reported(
    derivation: &str,
    card: &Value,
    policy: Option<&Value>,
    as_of: Option<&Value>,
    deals: Option<&[Value]>,
    settlement_reports: &[&str],
) -> Result<Vec<(&'static str, &'static str)>, StandardHistoryError> {
    if !is_derivation(derivation) {
        return malformed(format!("not a standard_history token: {derivation:?}"));
    }
    let p = card_properties(Some(card), derivation);
    let denominator = p.denominator.map_or(NOT_CHECKED, status);
    let window_from_policy = match policy {
        None => NOT_CHECKED,
        Some(policy) => {
            if policy.get("window").and_then(policy_window).is_none() {
                return malformed(format!("not a policy window: {:?}", policy.get("window")));
            }
            status(
                card.get("window")
                    .is_some_and(|w| window_form(w) && same(w, &policy["window"]))
                    && card.get("policy") == policy.get("digest"),
            )
        }
    };
    let as_of_status = match as_of {
        None => NOT_CHECKED,
        Some(as_of) => {
            let first = as_of
                .get("first_checkpoint_time")
                .and_then(Value::as_str)
                .unwrap_or_default();
            time(first)?;
            let mut ok = card.get("anchor") == as_of.get("anchor")
                && card.get("since").and_then(Value::as_str) == Some(&first[..7]);
            if shelf(derivation) {
                let start = as_of
                    .get("coverage_start_time")
                    .and_then(Value::as_str)
                    .unwrap_or_default();
                let anchor_time = as_of
                    .get("anchor_time")
                    .and_then(Value::as_str)
                    .unwrap_or_default();
                time(start)?;
                time(anchor_time)?;
                // SH §11.1: the anchor is at or after the coverage start.
                ok = ok
                    && card.get("coverage_start").and_then(Value::as_str) == Some(&start[..7])
                    && start <= anchor_time;
            }
            status(ok)
        }
    };
    let ready = deals.is_some()
        && as_of.is_some()
        && p.card_form
        && p.counts_integral
        && p.denominator == Some(true);
    let counts_recompute = match (ready, as_of, deals) {
        (true, Some(as_of), Some(deals)) => {
            let anchor = time(
                as_of
                    .get("anchor_time")
                    .and_then(Value::as_str)
                    .unwrap_or_default(),
            )?;
            let window = card
                .get("window")
                .and_then(policy_window)
                .ok_or_else(|| StandardHistoryError("the card's window is not one".into()))?;
            let mut derived = Map::new();
            counts(deals, window, &anchor, derivation, &mut derived)?;
            let business = card.get("holder_business").is_some();
            if !business {
                derived.remove("outside_payment");
            }
            // SH §18.3: without a settlement's check report the card's
            // outside_payment is not recomputed.
            let unreported = business
                && deals.iter().any(|d| {
                    d["rows"].as_array().is_some_and(|rows| {
                        rows.iter().any(|r| {
                            r["settlement"]
                                .as_str()
                                .is_some_and(|id| !settlement_reports.contains(&id))
                        })
                    })
                });
            if unreported {
                NOT_CHECKED
            } else {
                status(
                    derived
                        .iter()
                        .all(|(k, v)| card.get(k).is_some_and(|c| same(c, v))),
                )
            }
        }
        _ => NOT_CHECKED,
    };
    Ok(vec![
        ("card_form", status(p.card_form)),
        ("counts_integral", status(p.counts_integral)),
        ("denominator", denominator),
        ("window_from_policy", window_from_policy),
        ("as_of", as_of_status),
        ("counts_recompute", counts_recompute),
    ])
}

/// SH §6: a standard card has no `FAIL`, and its form, counts and denominators
/// `PASS`.
pub fn is_standard(properties: &[(&str, &str)]) -> bool {
    let status = |name: &str| properties.iter().find(|(k, _)| *k == name).map(|(_, s)| *s);
    // Exactly the six, so a repeated name cannot hide a failure behind its
    // first row.
    properties.len() == PROPERTIES.len()
        && PROPERTIES
            .iter()
            .all(|k| matches!(status(k), Some(PASS | NOT_CHECKED)))
        && ["card_form", "counts_integral", "denominator"]
            .iter()
            .all(|k| status(k) == Some(PASS))
}
