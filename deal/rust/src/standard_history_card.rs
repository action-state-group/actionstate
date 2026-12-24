//! The `standard_history/1` to `/7` cards (agent-action-capsule
//! `spec/standard-history-v0.md`, cited as SH; `/3` is SH §11, `/4` §12, `/5`
//! §14, `/6` §15 and `/7` §16): a card, as of one anchor, that counts the
//! holder's deals in the window its policy sets. It is recipient-free: every
//! requester answered gets the same bytes.
//!
//! A port of the Go `standardhistory.DeriveAs`, byte for byte, moved here from
//! capsule-evidence's Rust store (evidencebook#1624) and extended past `/1`
//! (evidencebook#2188). Inputs that make no card are [`StandardHistoryError`]
//! before any count, as in Go. The card is not checked against its own inputs
//! afterwards (SH §6, `CheckAs`); what a reader checks of a card it was
//! handed is [`standard_history_check`](crate::standard_history_check).

use capsule_evidence_store::canonical::jcs;
use capsule_evidence_store::respond::{CardDerivation, DeriveInput};
use serde_json::{json, Map, Value};
use std::collections::BTreeMap;
use std::fmt;

/// The registered token of the standard card.
pub const DERIVATION: &str = "standard_history/1";
/// SH §4, §5.3: `/2` also counts the counted deals with no recorded amount, in
/// `unpriced`.
pub const DERIVATION_2: &str = "standard_history/2";
/// SH §11: `/3` counts each deal's outcome from its term rows, the deals that
/// did not hold that were remedied or whose ruling was not honoured, and
/// carries the shelf log's coverage start.
pub const DERIVATION_3: &str = "standard_history/3";
/// SH §12: `/3` with no deal left out for want of a witness time.
pub const DERIVATION_4: &str = "standard_history/4";
/// SH §14: `/4` counting every deal in the window, shop purchases included.
pub const DERIVATION_5: &str = "standard_history/5";
/// SH §15: `/5` with the counts by kind.
pub const DERIVATION_6: &str = "standard_history/6";
/// SH §16: `/6` with each dispute's outcome counted as provisional or final.
pub const DERIVATION_7: &str = "standard_history/7";
/// SH §17: `/7` with two seller tallies: the disputes received on the
/// holder's sales still unanswered with the response window passed, or that
/// still wait for an answer, and its sales by the forum classes their
/// agreements name.
pub const DERIVATION_8: &str = "standard_history/8";
/// SH §18: `/8` with the card's counts labelled self reported, a business
/// holder's declaration, and, on such a card, its deals with a payment tallied
/// by whether a record neither party made shows each payment settled.
pub const DERIVATION_9: &str = "standard_history/9";
/// SH §18.1: the one value of a `/9` card's `counts_label`.
pub(crate) const COUNTS_LABEL: &str = "self_reported";
/// SH §18.3: the one value of `holder_business`.
pub(crate) const HOLDER_BUSINESS: &str = "declared";
/// SH §18.3: a business holder's `outside_payment` parts.
pub(crate) const OUTSIDE_PAYMENT_PARTS: [&str; 2] = ["settled_outside", "no_outside_record"];
/// Every token of this module, `/1` to `/9`.
pub const DERIVATIONS: [&str; 9] = [
    DERIVATION,
    DERIVATION_2,
    DERIVATION_3,
    DERIVATION_4,
    DERIVATION_5,
    DERIVATION_6,
    DERIVATION_7,
    DERIVATION_8,
    DERIVATION_9,
];

/// Whether `derivation` is one of [`DERIVATIONS`].
pub fn is_derivation(derivation: &str) -> bool {
    DERIVATIONS.contains(&derivation)
}

/// Whether the token has the counts by kind of `/6` (SH §15, §16, §17).
pub(crate) fn kinded(derivation: &str) -> bool {
    derivation == DERIVATION_6 || finalitied(derivation)
}

/// Whether the token counts a ruled dispute as provisional or final (SH §16,
/// §17).
pub(crate) fn finalitied(derivation: &str) -> bool {
    derivation == DERIVATION_7 || seller_tallied(derivation)
}

/// Whether the token has the seller tallies of `/8` (SH §17, §18).
pub(crate) fn seller_tallied(derivation: &str) -> bool {
    derivation == DERIVATION_8 || derivation == DERIVATION_9
}

/// Whether the token counts every deal in the window, shop purchases paid up
/// front included (SH §14, §15).
pub(crate) fn counts_all(derivation: &str) -> bool {
    derivation == DERIVATION_5 || kinded(derivation)
}

/// Whether the token counts a shelf log's deals from their term rows (SH §11,
/// §12, §14).
pub(crate) fn shelf(derivation: &str) -> bool {
    derivation == DERIVATION_3 || derivation == DERIVATION_4 || counts_all(derivation)
}

/// Inputs that make no standard card.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct StandardHistoryError(pub String);

impl fmt::Display for StandardHistoryError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(f, "standard history: {}", self.0)
    }
}

impl std::error::Error for StandardHistoryError {}

fn bad<T>(message: impl Into<String>) -> Result<T, StandardHistoryError> {
    Err(StandardHistoryError(message.into()))
}

/// The most a count or a window's months can be (2^53 - 1, SH §6).
pub(crate) const MAX_COUNT: u64 = (1 << 53) - 1;

/// SH §7: the counterparty classes an entry may name.
pub(crate) const COUNTERPARTY_CLASSES: [&str; 3] =
    ["person_agent", "business_agent", "shop_preauth"];
pub(crate) const NOT_COUNTED: &str = "shop_preauth";
pub(crate) const ROLES: [&str; 2] = ["provided", "bought"];
pub(crate) const OUTCOMES: [&str; 3] = ["held", "did_not_hold", "undecided"];
pub(crate) const HAPPENED: [&str; 3] = ["stamped_by_both", "receipt_only", "no_record"];
pub(crate) const SIDES: [&str; 2] = ["raised", "received"];
pub(crate) const DISPUTE_OUTCOMES: [&str; 6] =
    ["open", "for", "against", "split", "no_finding", "withdrawn"];
/// SH §16.2: a `/7` card's `by_outcome` parts; `open` and `withdrawn` are not
/// split, each other outcome is provisional or final.
pub(crate) const DISPUTE_OUTCOMES_7: [&str; 10] = [
    "open",
    "withdrawn",
    "for_provisional",
    "for_final",
    "against_provisional",
    "against_final",
    "split_provisional",
    "split_final",
    "no_finding_provisional",
    "no_finding_final",
];
pub(crate) const FINALITIES: [&str; 3] = ["provisional", "final", "none"];
pub(crate) const FORUMS: [&str; 4] = ["auto", "network", "rail", "external"];
/// SH §11.2: the members of a row result's values.
const ROW_STATUSES: [&str; 10] = [
    "not_reached",
    "not_due",
    "no_statement",
    "waiting",
    "uncontested",
    "agreed_so_far",
    "agreed",
    "in_disagreement",
    "in_dispute",
    "ruled",
];
const VALUED: [&str; 5] = ["waiting", "uncontested", "agreed_so_far", "agreed", "ruled"];
const ROW_VALUES: [&str; 2] = ["met", "not_met"];
const REMEDIES: [&str; 4] = ["none", "due", "made", "not_honoured"];
/// SH §11.2: the remedy states of an unmet row that is not ruled.
const UNRULED_REMEDIES: [&str; 2] = ["none", "made"];
const UNMET_STATUSES: [&str; 3] = ["agreed_so_far", "agreed", "uncontested"];
const OWED_BY: [&str; 2] = ["holder", "counterparty"];
const LEFT_OUT: [&str; 1] = ["no_witness_time"];
/// SH §15.1, §15.2: a `/6` row result's kind, whose statements its status
/// rests on, and a return result's sides and conditions.
const ROW_KINDS: [&str; 6] = [
    "delivery",
    "condition",
    "warranty",
    "payment",
    "other",
    "not_stated",
];
const STATED_BY: [&str; 4] = ["none", "holder", "counterparty", "both"];
const RETURN_SIDES: [&str; 3] = ["both", "buyer", "seller"];
const RETURN_CONDITIONS: [&str; 3] = ["used", "unused", "differs"];
/// SH §15.3: the `/6` tallies' parts.
pub(crate) const RETURN_PARTS: [&str; 5] = [
    "both",
    "buyer_only",
    "seller_only",
    "used_both",
    "condition_differs",
];
pub(crate) const DELIVERY_PARTS: [&str; 3] = ["confirmed_by_buyer", "seller_only", "other"];
/// SH §17.3: a `/8` card's `agreed_forums` parts: the sales naming no forum,
/// then each forum class. A sale naming several classes is in each, so the
/// parts do not partition `of`.
pub(crate) const AGREED_FORUM_PARTS: [&str; 5] = ["none", "auto", "network", "rail", "external"];
/// SH §17.1: a `/8` dispute entry's answer: a valid answer held as of the
/// card's time, however late; none yet with the response window open; none
/// with the window passed; withdrawn within the window before any answer.
const ANSWERS: [&str; 4] = ["answered", "waiting", "unanswered", "withdrawn"];
/// SH §17.3: a `/8` card's `unanswered` parts; answered and withdrawn disputes
/// are in neither.
pub(crate) const UNANSWERED_PARTS: [&str; 2] = ["count", "waiting"];

/// SH §15.2: who may state a row of each status.
fn stated_by_status(status: &str) -> &'static [&'static str] {
    match status {
        "not_due" | "no_statement" => &["none"],
        "waiting" | "uncontested" => &["holder", "counterparty"],
        "agreed_so_far" | "agreed" => &["both"],
        _ => &STATED_BY,
    }
}

/// SH §16.2: the parts of a card's `by_outcome`.
pub(crate) fn dispute_outcomes(derivation: &str) -> &'static [&'static str] {
    if finalitied(derivation) {
        &DISPUTE_OUTCOMES_7
    } else {
        &DISPUTE_OUTCOMES
    }
}

/// SH §5.1: the policy's window.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Window {
    /// Every deal up to the anchor.
    All,
    /// The last `n` calendar months, `1 <= n <= 2^53 - 1`.
    Months(u64),
}

/// The two members of the policy in force at the anchor (SH §5.1): its
/// digest and its window.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Policy {
    pub digest: String,
    pub window: Window,
}

/// The anchor the card is as of: its digest, its time and the time of the
/// stream's first checkpoint, each time in the profile's form
/// (`YYYY-MM-DDTHH:MM:SSZ`).
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct AsOf {
    pub anchor: String,
    pub anchor_time: String,
    pub first_checkpoint_time: String,
    /// The time of the shelf log's coverage start (SH §11.5), read by `/3` to
    /// `/7` only.
    pub coverage_start_time: Option<String>,
}

/// SH §4: the one controller class `/1` allows for each holder kind.
pub fn controller_class(holder_kind: &str) -> Result<&'static str, StandardHistoryError> {
    match holder_kind {
        "person" => Ok("person_declared"),
        "node" => Ok("node_declared"),
        _ => bad(format!(
            "holder kind {holder_kind:?} is neither person nor node"
        )),
    }
}

/// The `standard_history/1` card SH §4 states for these inputs, in its JCS
/// octets. `controller_class` is the card's member as given (see
/// [`controller_class`] for the one a holder kind allows).
pub fn derive_card(
    holder_kind: &str,
    controller_class: &str,
    as_of: &AsOf,
    policy: &Policy,
    deals: &[Value],
) -> Result<Vec<u8>, StandardHistoryError> {
    derive_card_as(
        DERIVATION,
        holder_kind,
        controller_class,
        as_of,
        policy,
        deals,
    )
}

/// The card of the token `derivation` (one of [`DERIVATIONS`]) that SH §4
/// states for these inputs (§11.6 for `/3` and on), in its JCS octets, as Go's
/// `DeriveAs` writes it. An unknown token, or a `/3` to `/7` card without a
/// coverage start between the first checkpoint and the anchor, is an error.
pub fn derive_card_as(
    derivation: &str,
    holder_kind: &str,
    controller_class: &str,
    as_of: &AsOf,
    policy: &Policy,
    deals: &[Value],
) -> Result<Vec<u8>, StandardHistoryError> {
    if !is_derivation(derivation) {
        return bad(format!("not a standard_history token: {derivation:?}"));
    }
    if let Window::Months(n) = policy.window {
        if !(1..=MAX_COUNT).contains(&n) {
            return bad(format!("not a policy window: {n} months"));
        }
    }
    let first = time(&as_of.first_checkpoint_time)?;
    let anchor_time = time(&as_of.anchor_time)?;
    let window = match policy.window {
        Window::All => json!({"all": true}),
        Window::Months(n) => json!({"months": n}),
    };
    let mut card = Map::new();
    card.insert("derivation".into(), json!(derivation));
    card.insert("holder_kind".into(), json!(holder_kind));
    card.insert("controller_class".into(), json!(controller_class));
    card.insert("anchor".into(), json!(as_of.anchor));
    card.insert("since".into(), json!(&first.text[..7]));
    card.insert("window".into(), window);
    card.insert("policy".into(), json!(policy.digest));
    if shelf(derivation) {
        let start = time(as_of.coverage_start_time.as_deref().unwrap_or_default())?;
        if !(first.text <= start.text && start.text <= anchor_time.text) {
            return bad("the coverage start is not between the first checkpoint and the anchor");
        }
        card.insert("coverage_start".into(), json!(&start.text[..7]));
    }
    counts(deals, policy.window, &anchor_time, derivation, &mut card)?;
    if derivation == DERIVATION_9 {
        card.insert("counts_label".into(), json!(COUNTS_LABEL));
        card.remove("outside_payment");
    }
    jcs(&Value::Object(card)).map_err(|e| StandardHistoryError(e.to_string()))
}

/// The `standard_history/9` card of a node holder that declares itself a
/// business (SH §18.3): [`derive_card_as`]'s card for a node, with
/// `holder_business` and `outside_payment`.
pub fn derive_business_card(
    as_of: &AsOf,
    policy: &Policy,
    deals: &[Value],
) -> Result<Vec<u8>, StandardHistoryError> {
    let class = controller_class("node")?;
    let base = derive_card_as(DERIVATION_9, "node", class, as_of, policy, deals)?;
    let mut card: Map<String, Value> =
        serde_json::from_slice(&base).map_err(|e| StandardHistoryError(e.to_string()))?;
    card.insert("holder_business".into(), json!(HOLDER_BUSINESS));
    let anchor_time = time(&as_of.anchor_time)?;
    card.insert(
        "outside_payment".into(),
        outside_payment(deals, policy.window, &anchor_time),
    );
    jcs(&Value::Object(card)).map_err(|e| StandardHistoryError(e.to_string()))
}

/// A time in the profile's form (IP §5.2), read as its parts.
pub(crate) struct Time {
    pub(crate) text: String,
    year: i64,
    month: i64,
    day: i64,
}

pub(crate) fn time(text: &str) -> Result<Time, StandardHistoryError> {
    let b = text.as_bytes();
    let digits = |from: usize, to: usize| -> Option<i64> {
        let part = b.get(from..to)?;
        part.iter()
            .all(u8::is_ascii_digit)
            .then(|| part.iter().fold(0, |n, d| n * 10 + i64::from(d - b'0')))
    };
    let shape = b.len() == 20
        && [
            (4, b'-'),
            (7, b'-'),
            (10, b'T'),
            (13, b':'),
            (16, b':'),
            (19, b'Z'),
        ]
        .iter()
        .all(|&(i, c)| b[i] == c);
    let parts = shape.then(|| {
        Some((
            digits(0, 4)?,
            digits(5, 7)?,
            digits(8, 10)?,
            digits(11, 13)?,
            digits(14, 16)?,
            digits(17, 19)?,
        ))
    });
    let Some(Some((year, month, day, hour, minute, second))) = parts else {
        return bad(format!("not an IP §5.2 time: {text:?}"));
    };
    if year < 1
        || !(1..=12).contains(&month)
        || day < 1
        || day > days_in_month(year, month)
        || hour > 23
        || minute > 59
        || second > 59
    {
        return bad(format!("not an IP §5.2 time: {text:?}"));
    }
    Ok(Time {
        text: text.to_string(),
        year,
        month,
        day,
    })
}

fn days_in_month(year: i64, month: i64) -> i64 {
    match month {
        2 if year % 4 == 0 && (year % 100 != 0 || year % 400 == 0) => 29,
        2 => 28,
        4 | 6 | 9 | 11 => 30,
        _ => 31,
    }
}

/// SH §5.1: the same time of day and day of the month, `months` calendar
/// months earlier, clamped to the last day of a shorter month. `None` when
/// that is before year 1, the first year a time can name: every deal is then
/// after the start. Times of one form compare as their text does.
fn window_start(anchor: &Time, months: u64) -> Option<String> {
    let total = i128::from(anchor.year) * 12 + i128::from(anchor.month - 1) - i128::from(months);
    let (year, month) = (total.div_euclid(12), total.rem_euclid(12) + 1);
    if year < 1 {
        return None;
    }
    let (year, month) = (year as i64, month as i64);
    let day = anchor.day.min(days_in_month(year, month));
    Some(format!(
        "{year:04}-{month:02}-{day:02}{}",
        &anchor.text[10..]
    ))
}

pub(crate) fn in_window(agreed_at: &str, window: Window, anchor: &Time) -> bool {
    if agreed_at > anchor.text.as_str() {
        return false;
    }
    match window {
        Window::All => true,
        Window::Months(n) => {
            window_start(anchor, n).is_none_or(|start| agreed_at >= start.as_str())
        }
    }
}

/// SH §5.3: floor(log10(value / 10^assetScale)), exactly
/// `digits(value) - assetScale - 1`; `None` for a zero amount.
pub(crate) fn decade(amount: &Value) -> Result<Option<i64>, StandardHistoryError> {
    let value = amount.get("value").and_then(Value::as_str);
    let exact = value.is_some_and(|v| {
        v == "0" || (!v.starts_with('0') && !v.is_empty() && v.bytes().all(|c| c.is_ascii_digit()))
    });
    let Some(value) = value.filter(|_| exact) else {
        return bad(format!(
            "amount value is not an exact integer string: {:?}",
            amount.get("value")
        ));
    };
    // A JSON integer literal, `-0` included (it is 0, as Go and Python read it).
    let scale = match amount.get("assetScale") {
        Some(Value::Number(n)) => n.to_string().parse::<i64>().ok(),
        _ => None,
    };
    let Some(scale) = scale.filter(|s| (0..=255).contains(s)) else {
        return bad(format!(
            "amount assetScale out of range: {:?}",
            amount.get("assetScale")
        ));
    };
    Ok((value != "0").then(|| value.len() as i64 - scale - 1))
}

/// SR "Amounts" assetCode: an ISO 4217 alphabetic code (BTC included), or a
/// CAIP-19 asset type.
pub(crate) fn currency(code: &str) -> bool {
    if code.len() == 3 && code.bytes().all(|c| c.is_ascii_uppercase()) {
        return true;
    }
    let part = |s: &str, min: usize, max: usize, extra: &str| {
        (min..=max).contains(&s.len())
            && s.bytes()
                .all(|c| c.is_ascii_alphanumeric() || extra.as_bytes().contains(&c))
    };
    let lower = |s: &str| s.bytes().all(|c| !c.is_ascii_uppercase());
    let Some((chain, asset)) = code.split_once('/') else {
        return false;
    };
    let (Some((namespace, reference)), Some((asset_namespace, asset_reference))) =
        (chain.split_once(':'), asset.split_once(':'))
    else {
        return false;
    };
    part(namespace, 3, 8, "-")
        && lower(namespace)
        && part(reference, 1, 32, "-_")
        && part(asset_namespace, 3, 8, "-")
        && lower(asset_namespace)
        && part(asset_reference, 1, 128, "-.%")
}

fn member<'a>(
    deal: &'a Value,
    name: &str,
    allowed: &[&str],
) -> Result<&'a str, StandardHistoryError> {
    match deal.get(name).and_then(Value::as_str) {
        Some(v) if allowed.contains(&v) => Ok(v),
        other => bad(format!(
            "deal {}: {name} {other:?}",
            deal.get("deal").and_then(Value::as_str).unwrap_or_default()
        )),
    }
}

/// SH §11.2: the members a `/3` to `/7` deal entry may carry; a `/4` or later
/// entry has `no_witness_time` in place of `left_out` (SH §12, §14), and a `/6`
/// or `/7` entry also `returns` (SH §15.2).
fn entry_members(derivation: &str) -> Vec<&'static str> {
    let mut m = vec![
        "deal",
        "agreed_at",
        "counterparty_class",
        "role",
        "amount",
        "rows",
        "happened",
        "disputes",
    ];
    m.push(if derivation == DERIVATION_3 {
        "left_out"
    } else {
        "no_witness_time"
    });
    if kinded(derivation) {
        m.push("returns");
    }
    if seller_tallied(derivation) {
        m.push("forums");
    }
    m
}

/// SH §11.2, §15.2: a row result, with `value` and `remedy` exactly where the
/// status carries them, and `local` only as `true`; under `/6` and `/7` also
/// its `kind` and `stated_by`.
fn check_row(reference: &str, row: &Value, derivation: &str) -> Result<(), StandardHistoryError> {
    let six = kinded(derivation);
    let malformed = || bad(format!("deal {reference}: malformed row result {row}"));
    let Some(m) = row.as_object() else {
        return malformed();
    };
    let known = ["owed_by", "status", "value", "remedy", "local"];
    let nine = derivation == DERIVATION_9;
    if !m.keys().all(|k| {
        known.contains(&k.as_str())
            || (six && (k == "kind" || k == "stated_by"))
            || (nine && k == "settlement")
    }) {
        return malformed();
    }
    let text = |name: &str| m.get(name).and_then(Value::as_str);
    let (Some(status), Some(owed)) = (text("status"), text("owed_by")) else {
        return malformed();
    };
    if !OWED_BY.contains(&owed) || !ROW_STATUSES.contains(&status) {
        return malformed();
    }
    if six {
        let stated = text("stated_by");
        let ok = text("kind").is_some_and(|k| ROW_KINDS.contains(&k))
            && stated
                .is_some_and(|s| STATED_BY.contains(&s) && stated_by_status(status).contains(&s));
        if !ok {
            return bad(format!("deal {reference}: row kind or stated_by {row}"));
        }
    }
    // SH §18.2: every /9 row result states its settlement, null for a row
    // that is not a payment.
    if nine {
        let ok = match m.get("settlement") {
            Some(Value::Null) => true,
            Some(Value::String(id)) => {
                text("kind") == Some("payment")
                    && id.len() == 64
                    && id.bytes().all(|b| matches!(b, b'0'..=b'9' | b'a'..=b'f'))
            }
            _ => false,
        };
        if !ok {
            return bad(format!("deal {reference}: row settlement {row}"));
        }
    }
    if m.contains_key("value") != VALUED.contains(&status)
        || text("value").is_none() != !m.contains_key("value")
        || text("value").is_some_and(|v| !ROW_VALUES.contains(&v))
    {
        return bad(format!("deal {reference}: row value {row}"));
    }
    let unmet = UNMET_STATUSES.contains(&status) && text("value") == Some("not_met");
    let allowed: &[&str] = if status == "ruled" {
        &REMEDIES
    } else if unmet {
        &UNRULED_REMEDIES
    } else {
        &[]
    };
    if m.contains_key("remedy") != !allowed.is_empty()
        || text("remedy").is_none() != !m.contains_key("remedy")
        || text("remedy").is_some_and(|r| !allowed.contains(&r))
    {
        return bad(format!("deal {reference}: row remedy {row}"));
    }
    if m.get("local").is_some_and(|l| l != &Value::Bool(true)) {
        return bad(format!("deal {reference}: row local {row}"));
    }
    Ok(())
}

/// The deal entry's form (SH §5.2; under `/3` to `/7`, §11.2 and on). A
/// malformed entry is the caller's error, never a count. `amount` may be
/// absent except under `/1`: a `/1` entry cannot be filled without it (SH §3).
fn check_entry(deal: &Value, derivation: &str) -> Result<(), StandardHistoryError> {
    let Some(entry) = deal.as_object() else {
        return bad("a deal entry is not an object");
    };
    let reference = match entry.get("deal").and_then(Value::as_str) {
        Some(r) if !r.is_empty() => r,
        _ => return bad("deal entry without a deal reference"),
    };
    let shelf = shelf(derivation);
    if shelf {
        let allowed = entry_members(derivation);
        if !entry.keys().all(|k| allowed.contains(&k.as_str())) {
            return bad(format!(
                "deal {reference}: a member a {derivation} entry does not have"
            ));
        }
    }
    time(
        deal.get("agreed_at")
            .and_then(Value::as_str)
            .unwrap_or_default(),
    )?;
    if let Some(class) = deal.get("counterparty_class") {
        if !class
            .as_str()
            .is_some_and(|c| COUNTERPARTY_CLASSES.contains(&c))
        {
            return bad(format!("unknown counterparty_class: {class}"));
        }
    }
    member(deal, "role", &ROLES)?;
    member(deal, "happened", &HAPPENED)?;
    if !shelf {
        member(deal, "outcome", &OUTCOMES)?;
    }
    if shelf {
        if let Some(left_out) = entry.get("left_out") {
            if !left_out.as_str().is_some_and(|l| LEFT_OUT.contains(&l)) {
                return bad(format!("deal {reference}: left_out {left_out}"));
            }
        }
        if let Some(flag) = entry.get("no_witness_time") {
            if flag != &Value::Bool(true) {
                return bad(format!("deal {reference}: no_witness_time {flag}"));
            }
        }
        let rows = entry.get("rows").and_then(Value::as_array);
        let Some(rows) = rows.filter(|r| !r.is_empty()) else {
            return bad(format!("deal {reference}: rows is not a non-empty array"));
        };
        for row in rows {
            check_row(reference, row, derivation)?;
        }
    }
    if entry.contains_key("amount") || derivation == DERIVATION {
        let amount = deal.get("amount");
        let code = amount
            .and_then(|a| a.get("assetCode"))
            .and_then(Value::as_str);
        if !code.is_some_and(currency) {
            return bad(format!("deal {reference}: amount without an SR assetCode"));
        }
        decade(amount.expect("an amount with an assetCode is an object"))?;
    }
    let Some(disputes) = deal.get("disputes").and_then(Value::as_array) else {
        return bad(format!("deal {reference}: disputes is not an array"));
    };
    for d in disputes {
        let named = |name: &str, allowed: &[&str]| {
            d.get(name)
                .and_then(Value::as_str)
                .is_some_and(|v| allowed.contains(&v))
        };
        if !(named("side", &SIDES)
            && named("outcome", &DISPUTE_OUTCOMES)
            && named("forum", &FORUMS))
        {
            return bad(format!("deal {reference}: malformed dispute {d}"));
        }
        if kinded(derivation) && !named("row_kind", &ROW_KINDS) {
            return bad(format!("deal {reference}: dispute row_kind {d}"));
        }
        // SH §16.1: a ruling's finality; `none` exactly for an open or
        // withdrawn dispute.
        if finalitied(derivation) {
            let open = matches!(d["outcome"].as_str(), Some("open" | "withdrawn"));
            if !named("finality", &FINALITIES) || (d["finality"] == "none") != open {
                return bad(format!("deal {reference}: dispute finality {d}"));
            }
        }
        // SH §17.1: every /8 dispute states its answer, withdrawn only for a
        // withdrawn dispute, and a withdrawn dispute never waits for one.
        if seller_tallied(derivation)
            && !(named("answer", &ANSWERS)
                && (d["answer"] != "withdrawn" || d["outcome"] == "withdrawn")
                && (d["answer"] != "waiting" || d["outcome"] != "withdrawn"))
        {
            return bad(format!("deal {reference}: dispute answer {d}"));
        }
    }
    if seller_tallied(derivation) {
        // SH §17.2: the forum classes the agreement names, sorted, each once.
        let classes: Option<Vec<&str>> = deal
            .get("forums")
            .and_then(Value::as_array)
            .and_then(|a| a.iter().map(Value::as_str).collect());
        let Some(classes) = classes else {
            return bad(format!(
                "deal {reference}: forums is not an array of forum classes"
            ));
        };
        if !classes.iter().all(|f| FORUMS.contains(f)) || !classes.windows(2).all(|w| w[0] < w[1]) {
            return bad(format!(
                "deal {reference}: forums is not the sorted forum classes, each once"
            ));
        }
    }
    if kinded(derivation) {
        let Some(returns) = deal.get("returns").and_then(Value::as_array) else {
            return bad(format!("deal {reference}: returns is not an array"));
        };
        for x in returns {
            let malformed = || bad(format!("deal {reference}: malformed return result {x}"));
            let Some(m) = x.as_object().filter(|m| {
                m.len() == 3
                    && ["at", "recorded_by", "condition"]
                        .iter()
                        .all(|k| m.contains_key(*k))
            }) else {
                return malformed();
            };
            let (Some(by), Some(condition)) = (m["recorded_by"].as_str(), m["condition"].as_str())
            else {
                return malformed();
            };
            if !RETURN_SIDES.contains(&by) || !RETURN_CONDITIONS.contains(&condition) {
                return malformed();
            }
            // SH §15.2: a return one side recorded alone states one condition.
            if condition == "differs" && by != "both" {
                return bad(format!(
                    "deal {reference}: a return recorded by one side cannot differ"
                ));
            }
            match &m["at"] {
                Value::Null => {}
                Value::String(at) => {
                    time(at)?;
                }
                _ => return malformed(),
            }
        }
    }
    Ok(())
}

/// A challenge to a ruling (SH §16.1): its time and the time of its decision
/// (`None` for none).
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Challenge {
    pub at: String,
    pub decided_at: Option<String>,
}

/// SH §16.1: `"provisional"` or `"final"` for a ruling as of the card's time
/// `at`, from whether it is marked final, its `challenge_by` and the
/// challenges made to it. A challenge or decision made after `at` does not yet
/// exist. Every time is read, so a malformed one is an error whatever the mark.
pub fn finality(
    is_final: bool,
    challenge_by: Option<&str>,
    challenges: &[Challenge],
    at: &str,
) -> Result<&'static str, StandardHistoryError> {
    let t = time(at)?.text;
    let by = challenge_by.map(time).transpose()?.map(|b| b.text);
    let mut open = false;
    for c in challenges {
        let made = time(&c.at)?.text;
        let decided = match &c.decided_at {
            Some(d) => time(d)?.text <= t,
            None => false,
        };
        // A challenge made in time and not decided as of `at` keeps the
        // ruling provisional.
        if by.as_ref().is_some_and(|by| made <= *by) && made <= t && !decided {
            open = true;
        }
    }
    Ok(match (is_final, &by) {
        (false, _) => "provisional",
        (true, None) => "final",
        (true, Some(by)) if t <= *by || open => "provisional",
        (true, Some(_)) => "final",
    })
}

/// SH §15.3: the class of a delivery row the holder owed as a seller.
fn delivery(row: &Value) -> &'static str {
    let (value, status) = (row["value"].as_str(), row["status"].as_str());
    if value == Some("met") && matches!(status, Some("agreed" | "agreed_so_far")) {
        "confirmed_by_buyer"
    } else if value == Some("met")
        && matches!(status, Some("waiting" | "uncontested"))
        && row["stated_by"] == "holder"
    {
        "seller_only"
    } else {
        "other"
    }
}

/// SH §15.3 `returns`: a bought deal's return results whose own time is in the
/// window, whatever the deal's `agreed_at`; a return with no time is in the
/// window (SH §11.1).
fn count_returns(
    t: &mut Tally,
    returns: &[Value],
    window: Window,
    anchor: &Time,
) -> Result<(), StandardHistoryError> {
    for x in returns {
        if let Some(at) = x["at"].as_str() {
            time(at)?;
            if !in_window(at, window, anchor) {
                continue;
            }
        }
        t.add("of");
        let by = x["recorded_by"].as_str().unwrap_or_default();
        if by == "both" {
            t.add("both");
            if x["condition"] == "used" {
                t.add("used_both");
            }
            if x["condition"] == "differs" {
                t.add("condition_differs");
            }
        } else {
            t.add(&format!("{by}_only"));
        }
    }
    Ok(())
}

/// SH §11.3 and §11.4: a counted `/3` to `/7` deal's outcome, the first rule
/// that applies, and for a `did_not_hold` deal whether the holder did not
/// honour a ruling (`"not_honoured"`) or remedied its unmet rows
/// (`"remedied"`); `None` otherwise. Only rows the holder owed can make a deal
/// `did_not_hold`; the counterparty's unmet rows are read as met. `rows` are
/// checked row results.
pub fn outcome(rows: &[Value]) -> (&'static str, Option<&'static str>) {
    let status = |r: &Value| r["status"].as_str().unwrap_or_default().to_string();
    let own: Vec<&Value> = rows.iter().filter(|r| r["owed_by"] == "holder").collect();
    if own
        .iter()
        .any(|r| r["status"] == "ruled" && r["remedy"] == "not_honoured")
    {
        return ("did_not_hold", Some("not_honoured"));
    }
    let unmet: Vec<&&Value> = own
        .iter()
        .filter(|r| {
            (UNMET_STATUSES.contains(&status(r).as_str()) || r["status"] == "ruled")
                && r["value"] == "not_met"
        })
        .collect();
    // Remedied when every unmet row has its remedy made, by a ruling or
    // without one.
    let failed = (
        "did_not_hold",
        unmet
            .iter()
            .all(|r| r["remedy"] == "made")
            .then_some("remedied"),
    );
    // A final unmet row comes before the rows still open, so a dispute cannot
    // hide it.
    if unmet.iter().any(|r| r["status"] != "agreed_so_far") {
        return failed;
    }
    if rows.iter().any(|r| {
        matches!(
            status(r).as_str(),
            "in_disagreement" | "in_dispute" | "no_statement"
        ) || (r["status"] == "waiting" && r["value"] == "not_met")
    }) {
        return ("undecided", None);
    }
    if !unmet.is_empty() {
        return failed;
    }
    // A row not reached comes after did_not_hold, so it cannot hide an unmet
    // row.
    if rows.iter().any(|r| {
        matches!(
            status(r).as_str(),
            "not_reached" | "not_due" | "waiting" | "agreed_so_far"
        )
    }) {
        return ("undecided", None);
    }
    ("held", None)
}

/// A tally: `of`, then each part.
#[derive(Clone)]
struct Tally(BTreeMap<&'static str, u64>);

impl Tally {
    fn new(parts: &[&'static str]) -> Tally {
        Tally(
            std::iter::once("of")
                .chain(parts.iter().copied())
                .map(|p| (p, 0))
                .collect(),
        )
    }
    fn add(&mut self, part: &str) {
        for (name, count) in self.0.iter_mut() {
            if *name == part {
                *count += 1;
            }
        }
    }
    fn value(&self) -> Value {
        Value::Object(
            self.0
                .iter()
                .map(|(k, v)| ((*k).to_string(), json!(v)))
                .collect(),
        )
    }
}

/// SH §18.2 and §18.3: one settlement supports one payment row, that of the
/// deal agreed earliest (then the lowest deal reference), over every entry
/// held; the tally is over the counted deals with a payment row. Run over
/// entries already checked.
fn outside_payment(deals: &[Value], window: Window, anchor: &Time) -> Value {
    let text = |v: &Value| v.as_str().unwrap_or_default().to_string();
    let rows = |d: &Value| d["rows"].as_array().cloned().unwrap_or_default();
    // A row is its entry's position and its own, so an entry given twice never
    // holds a settlement twice.
    let mut order: Vec<usize> = (0..deals.len()).collect();
    order.sort_by_key(|&n| (text(&deals[n]["agreed_at"]), text(&deals[n]["deal"])));
    let mut holds: BTreeMap<String, (usize, usize)> = BTreeMap::new();
    for n in order {
        for (i, r) in rows(&deals[n]).iter().enumerate() {
            if let Some(id) = r["settlement"].as_str().filter(|_| r["kind"] == "payment") {
                holds.entry(id.to_string()).or_insert((n, i));
            }
        }
    }
    let mut tally = Tally::new(&OUTSIDE_PAYMENT_PARTS);
    for (n, d) in deals.iter().enumerate() {
        if !in_window(d["agreed_at"].as_str().unwrap_or_default(), window, anchor) {
            continue;
        }
        let mut paid = false;
        let mut settled = true;
        for (i, r) in rows(d).iter().enumerate() {
            if r["kind"] == "payment" {
                paid = true;
                settled &= r["settlement"]
                    .as_str()
                    .is_some_and(|id| holds.get(id) == Some(&(n, i)));
            }
        }
        if paid {
            tally.add("of");
            tally.add(if settled {
                "settled_outside"
            } else {
                "no_outside_record"
            });
        }
    }
    tally.value()
}

/// The tallies SH §5 derives from the deal entries, written into `card`, for
/// the token's card.
pub(crate) fn counts(
    deals: &[Value],
    window: Window,
    anchor: &Time,
    derivation: &str,
    card: &mut Map<String, Value>,
) -> Result<(), StandardHistoryError> {
    let all = counts_all(derivation);
    let (shelf, kinded) = (shelf(derivation), kinded(derivation));
    let mut in_window_tally = Tally::new(&["counted", "not_counted"]);
    let mut class_missing = Tally::new(&["count"]);
    let mut outcomes = Tally::new(&OUTCOMES);
    let mut roles = Tally::new(&ROLES);
    let mut happened = Tally::new(&HAPPENED);
    let mut not_counted = Tally::new(&["shop_preauth", "no_witness_time"]);
    let mut unpriced = Tally::new(&OUTCOMES);
    let (mut remedied, mut not_honoured, mut local_times) = (
        Tally::new(&["count"]),
        Tally::new(&["count"]),
        Tally::new(&["count"]),
    );
    let mut shop_preauth = Tally::new(&["count"]);
    let mut returns = Tally::new(&RETURN_PARTS);
    let mut condition_claims = Tally::new(&["lost"]);
    let mut deliveries = Tally::new(&DELIVERY_PARTS);
    let mut kind_not_stated = Tally::new(&["count"]);
    let mut unanswered = Tally::new(&UNANSWERED_PARTS);
    let mut agreed_forums = Tally::new(&AGREED_FORUM_PARTS);
    // (currency, decade) -> its outcome tally; a zero amount's decade is None,
    // which sorts first (SH §4).
    let mut bands: BTreeMap<(String, Option<i64>), Tally> = BTreeMap::new();
    let mut disputes: BTreeMap<&str, (Tally, Tally, Tally)> = SIDES
        .iter()
        .map(|s| {
            (
                *s,
                (
                    Tally::new(&[]),
                    Tally::new(dispute_outcomes(derivation)),
                    Tally::new(&FORUMS),
                ),
            )
        })
        .collect();
    for deal in deals {
        check_entry(deal, derivation)?;
        if kinded && deal["role"] == "bought" {
            // SH §15.3: a return counts by its own time, so a deal agreed
            // before the window is read for its returns too.
            count_returns(
                &mut returns,
                deal["returns"].as_array().map_or(&[], Vec::as_slice),
                window,
                anchor,
            )?;
        }
        let agreed_at = deal["agreed_at"].as_str().unwrap_or_default();
        if !in_window(agreed_at, window, anchor) {
            continue;
        }
        in_window_tally.add("of");
        let class = deal.get("counterparty_class").and_then(Value::as_str);
        let shop = class == Some(NOT_COUNTED);
        // SH §11.2: under /3 a deal left out is not counted either; /4 leaves
        // none out (SH §12), and /5 counts shop purchases too (SH §14).
        let left_out = derivation == DERIVATION_3 && deal.get("left_out").is_some();
        if (shop && !all) || left_out {
            in_window_tally.add("not_counted");
            if derivation == DERIVATION_3 {
                not_counted.add("of");
                not_counted.add(if shop {
                    "shop_preauth"
                } else {
                    "no_witness_time"
                });
            }
            continue;
        }
        in_window_tally.add("counted");
        class_missing.add("of");
        if class.is_none() {
            class_missing.add("count");
        }
        if all {
            shop_preauth.add("of");
            if shop {
                shop_preauth.add("count");
            }
        }
        let empty = Vec::new();
        let rows = deal["rows"].as_array().unwrap_or(&empty);
        if kinded {
            for row in rows {
                kind_not_stated.add("of");
                if row["kind"] == "not_stated" {
                    kind_not_stated.add("count");
                }
                if deal["role"] == "provided"
                    && row["owed_by"] == "holder"
                    && row["kind"] == "delivery"
                {
                    deliveries.add("of");
                    deliveries.add(delivery(row));
                }
            }
            for d in deal["disputes"].as_array().into_iter().flatten() {
                if d["side"] == "raised" && d["row_kind"] == "condition" {
                    condition_claims.add("of");
                    // SH §16.3: a loss still provisional is not yet a loss.
                    if d["outcome"] == "against"
                        && (!finalitied(derivation) || d["finality"] == "final")
                    {
                        condition_claims.add("lost");
                    }
                }
            }
        }
        if seller_tallied(derivation) && deal["role"] == "provided" {
            // SH §17.3: the seller tallies, over the deals the holder provided.
            agreed_forums.add("of");
            let classes = deal["forums"]
                .as_array()
                .map(Vec::as_slice)
                .unwrap_or_default();
            if classes.is_empty() {
                agreed_forums.add("none");
            }
            for f in classes {
                agreed_forums.add(f.as_str().unwrap_or_default());
            }
            for d in deal["disputes"].as_array().into_iter().flatten() {
                if d["side"] == "received" {
                    unanswered.add("of");
                    match d["answer"].as_str() {
                        Some("unanswered") => unanswered.add("count"),
                        Some("waiting") => unanswered.add("waiting"),
                        _ => {}
                    }
                }
            }
        }
        let result = if shelf {
            let (result, detail) = outcome(rows);
            if result == "did_not_hold" {
                remedied.add("of");
                not_honoured.add("of");
                match detail {
                    Some("remedied") => remedied.add("count"),
                    Some("not_honoured") => not_honoured.add("count"),
                    _ => {}
                }
            }
            local_times.add("of");
            // SH §12: under /4 and later a deal with no witnessed time is in
            // local_times whatever its rows say.
            if rows.iter().any(|r| r["local"] == true) || deal.get("no_witness_time").is_some() {
                local_times.add("count");
            }
            result
        } else {
            deal["outcome"].as_str().unwrap_or_default()
        };
        for (tally, value) in [
            (&mut outcomes, result),
            (&mut roles, deal["role"].as_str().unwrap_or_default()),
            (&mut happened, deal["happened"].as_str().unwrap_or_default()),
        ] {
            tally.add("of");
            tally.add(value);
        }
        let band = match deal.get("amount") {
            // SH §5.3: an unpriced deal (/2 and later) is in `unpriced` and in
            // no band.
            None => &mut unpriced,
            Some(amount) => {
                let key = (
                    amount["assetCode"].as_str().unwrap_or_default().to_string(),
                    decade(amount)?,
                );
                bands.entry(key).or_insert_with(|| Tally::new(&OUTCOMES))
            }
        };
        band.add("of");
        band.add(result);
        for d in deal["disputes"].as_array().into_iter().flatten() {
            let (of, by_outcome, by_forum) = disputes
                .get_mut(d["side"].as_str().unwrap_or_default())
                .expect("a checked side");
            of.add("of");
            by_outcome.add("of");
            let outcome = d["outcome"].as_str().unwrap_or_default();
            match d["finality"].as_str() {
                Some(f) if finalitied(derivation) && f != "none" => {
                    by_outcome.add(&format!("{outcome}_{f}"))
                }
                _ => by_outcome.add(outcome),
            }
            by_forum.add("of");
            by_forum.add(d["forum"].as_str().unwrap_or_default());
        }
    }
    card.insert("in_window".into(), in_window_tally.value());
    card.insert("class_missing".into(), class_missing.value());
    card.insert("outcomes".into(), outcomes.value());
    card.insert("roles".into(), roles.value());
    card.insert("happened".into(), happened.value());
    if derivation != DERIVATION {
        card.insert("unpriced".into(), unpriced.value());
    }
    if derivation == DERIVATION_3 {
        card.insert("not_counted".into(), not_counted.value());
    }
    if shelf {
        card.insert("remedied".into(), remedied.value());
        card.insert("not_honoured".into(), not_honoured.value());
        card.insert("local_times".into(), local_times.value());
    }
    if all {
        card.insert("shop_preauth".into(), shop_preauth.value());
    }
    if kinded {
        card.insert("returns".into(), returns.value());
        card.insert("condition_claims".into(), condition_claims.value());
        card.insert("deliveries".into(), deliveries.value());
        card.insert("kind_not_stated".into(), kind_not_stated.value());
    }
    if derivation == DERIVATION_9 {
        card.insert(
            "outside_payment".into(),
            outside_payment(deals, window, anchor),
        );
    }
    if seller_tallied(derivation) {
        card.insert("unanswered".into(), unanswered.value());
        card.insert("agreed_forums".into(), agreed_forums.value());
    }
    let bands: Vec<Value> = bands
        .into_iter()
        .map(|((code, decade), tally)| {
            let Value::Object(mut band) = tally.value() else {
                unreachable!("a tally is an object")
            };
            band.insert("currency".into(), json!(code));
            band.insert("decade".into(), json!(decade));
            Value::Object(band)
        })
        .collect();
    card.insert("bands".into(), Value::Array(bands));
    let disputes: Map<String, Value> = disputes
        .into_iter()
        .map(|(side, (of, by_outcome, by_forum))| {
            (
                side.to_string(),
                json!({
                    "of": of.0["of"],
                    "by_outcome": by_outcome.value(),
                    "by_forum": by_forum.value(),
                }),
            )
        })
        .collect();
    card.insert("disputes".into(), Value::Object(disputes));
    Ok(())
}

/// What a host supplies to register the derivation: from what the store hands
/// it (the anchor, its time, the first checkpoint's time and the servable
/// records the anchor covers, in log order), the policy in force at the anchor
/// and one deal entry per deal the stream holds. Its result must depend on its
/// argument only, so the card does not depend on who asks (ER §5).
pub type InputsFn =
    Box<dyn Fn(&DeriveInput) -> Result<(Policy, Vec<Value>), StandardHistoryError> + Send + Sync>;

/// The derivation to put in the store's `Responder::card_derivation`: it
/// answers `standard_history/1` with [`derive_card`] over what `inputs`
/// returns, for a holder of `holder_kind` (`person` or `node`). The store keeps
/// the gate, the anchor, the envelope and the seal.
pub fn card_derivation(
    holder_kind: &str,
    inputs: InputsFn,
) -> Result<Box<CardDerivation>, StandardHistoryError> {
    let holder_kind = holder_kind.to_string();
    let class = controller_class(&holder_kind)?;
    Ok(Box::new(move |input: &DeriveInput| {
        let (policy, deals) = inputs(input)?;
        let as_of = AsOf {
            anchor: input.anchor.clone(),
            anchor_time: input.anchor_time.clone(),
            first_checkpoint_time: input.first_checkpoint_time.clone(),
            coverage_start_time: None,
        };
        Ok(derive_card(&holder_kind, class, &as_of, &policy, &deals)?)
    }))
}
