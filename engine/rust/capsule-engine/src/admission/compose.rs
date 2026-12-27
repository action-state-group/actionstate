// SPDX-License-Identifier: Apache-2.0

//! Two packs composed on one node (go/admission/compose.go Compose;
//! evidencebook#1727 part B, as Sherlock answered it under Steven's
//! 2026-12-19 ruling).

use std::collections::BTreeSet;
use std::fmt;

use super::decision::{Composition, Decision, Effect, PackRef};
use super::evaluate::{evaluate, evaluate_forced};
use super::pack::{OnFail, Pack, SOURCE_BOUND, SOURCE_CARD, SOURCE_DEAL, SOURCE_JUDGED, SOURCE_STAKE, SOURCE_VOUCH};
use super::{Inputs, Verdict};
use crate::canon;
use crate::canon::Value;

/// A set of packs that cannot be composed: none, more than two, or a pair
/// with a shared row id that is NO in one pack and a card, judged, vouch,
/// stake or bound row in the other. Refused when the packs are combined,
/// never from a deal's inputs.
#[derive(Clone, Debug, PartialEq, Eq)]
pub struct ComposeError(String);

impl fmt::Display for ComposeError {
    fn fmt(&self, f: &mut fmt::Formatter<'_>) -> fmt::Result {
        f.write_str(&self.0)
    }
}

impl std::error::Error for ComposeError {}

/// Decides admission under one or two packs, the baseline first. One pack is
/// [`evaluate`]'s decision, unchanged in every byte.
///
/// With two packs: each keeps its own trust roots and its own ladder; a row
/// id both packs carry that fails in either copy counts as failed in both,
/// and each pack then applies its own on_fail; the outcome is the stricter
/// of the two, in this order: NO; a LIMIT that does not admit the deal (no
/// ask is sent, since the answer could not change it); ASK; a LIMIT that
/// admits the deal; GO. When both say LIMIT (or both a non-admitting LIMIT)
/// the lower ceiling in the deal's currency applies, and the decision names
/// the pack its tier belongs to.
pub fn compose(packs: &[&Pack], input: &Inputs) -> Result<Decision, ComposeError> {
    composable(packs)?;
    let (a, b) = match packs {
        [one] => return Ok(evaluate(one, input)),
        [a, b] => (*a, *b),
        _ => unreachable!("composable admits one or two packs"),
    };
    let mut ds = [evaluate(a, input), evaluate(b, input)];
    // A shared row that fails in either copy fails in both.
    let has = |p: &Pack, id: &str| p.rows.iter().any(|r| r.id == id);
    // A forced failure can take back an amount lift, which moves the deal up
    // a tier and reads more rows, so this repeats until none newly fails.
    let mut failed = BTreeSet::new();
    loop {
        let mut more = false;
        for (d, other) in [(&ds[0], b), (&ds[1], a)] {
            for r in &d.rows {
                if r.result == super::RowStatus::Fail && has(other, &r.row) {
                    more |= failed.insert(r.row.clone());
                }
            }
        }
        if !more {
            break;
        }
        ds = [evaluate_forced(a, input, &failed), evaluate_forced(b, input, &failed)];
    }

    // The outcome class: the lower the stricter.
    let class = |d: &Decision| match d.verdict {
        Verdict::No => 0,
        Verdict::Limit if !d.admits_deal => 1,
        Verdict::Ask => 2,
        Verdict::Limit => 3,
        Verdict::Go => 4,
    };
    let win = class(&ds[0]).min(class(&ds[1]));
    let ps = [a, b];
    let mut pick: Option<usize> = None;
    for i in 0..2 {
        if class(&ds[i]) != win {
            continue;
        }
        if pick.is_none_or(|j| (win == 1 || win == 3) && lower_ceiling(ps[i], &ds[i], ps[j], &ds[j], &input.currency)) {
            pick = Some(i);
        }
    }
    let pick = pick.unwrap_or(0);
    let mut out = ds[pick].clone();
    out.pack = ds[0].pack.clone();
    out.asks = Vec::new();
    if win == 2 {
        let mut seen = BTreeSet::new();
        for d in ds.iter().filter(|d| d.verdict == Verdict::Ask) {
            for ask in &d.asks {
                if seen.insert(ask.derivation.clone()) {
                    out.asks.push(ask.clone());
                }
            }
        }
    }
    let mut comp = Composition {
        packs: ds.iter().map(|d| d.pack.clone()).collect(),
        digest: String::new(),
        row_packs: Vec::new(),
        tier_pack: ps[pick].id.clone(),
    };
    // Both packs' rows, baseline first; a row whose ask was not sent limits.
    out.rows = Vec::new();
    for (i, d) in ds.iter().enumerate() {
        for r in &d.rows {
            let mut r = r.clone();
            if r.effect == Effect::Ask && win != 2 {
                r.effect = Effect::Limit;
            }
            out.rows.push(r);
            comp.row_packs.push(ps[i].id.clone());
        }
    }
    if out.coverage.is_none() {
        out.coverage = ds[1 - pick].coverage.clone();
    }
    if out.card_received.is_none() {
        out.card_received = ds[1 - pick].card_received;
    }
    let pair = Value::Arr(comp.packs.iter().map(ref_value).collect());
    comp.digest = canon::digest(&canon::obj([("packs", pair)]))
        .map_err(|e| ComposeError(format!("compose: the composed digest: {e}")))?;
    out.composed = Some(comp);
    Ok(out)
}

fn ref_value(p: &PackRef) -> Value {
    canon::obj([("id", canon::s(&p.id)), ("digest", canon::s(&p.digest))])
}

/// Whether a row of this source may not decide NO: a card, judged, vouch,
/// stake, bound or deal row failing limits, never bans.
fn cannot_decide_no(source: &str) -> bool {
    [SOURCE_CARD, SOURCE_JUDGED, SOURCE_VOUCH, SOURCE_STAKE, SOURCE_BOUND, SOURCE_DEAL].contains(&source)
}

/// Refuses a set of packs [`compose`] would refuse, from the packs alone:
/// none, more than two, or a pair with a shared row id that is NO in one pack
/// and a card, judged, vouch, stake, bound or deal row in the other (a failure there
/// would ban on a source that may only limit). The error names the row and
/// both packs. A caller can check before it reads a deal.
pub fn composable(packs: &[&Pack]) -> Result<(), ComposeError> {
    match packs {
        [] => Err(ComposeError("no pack to compose".into())),
        [_] => Ok(()),
        [a, b] => composable_pair(a, b),
        _ => Err(ComposeError(format!("compose: {} packs; at most two (a baseline and the node's)", packs.len()))),
    }
}

fn composable_pair(a: &Pack, b: &Pack) -> Result<(), ComposeError> {
    for ra in &a.rows {
        for rb in b.rows.iter().filter(|rb| rb.id == ra.id) {
            let (no_pack, other_pack, other_source) = if ra.on_fail == OnFail::No && cannot_decide_no(&rb.source) {
                (a, b, &rb.source)
            } else if rb.on_fail == OnFail::No && cannot_decide_no(&ra.source) {
                (b, a, &ra.source)
            } else {
                continue;
            };
            return Err(ComposeError(format!(
                "compose: row {:?} is NO in pack {} but a {} row in pack {}, which may not decide NO",
                ra.id, no_pack.id, other_source, other_pack.id
            )));
        }
    }
    Ok(())
}

/// Whether decision `d` of pack `p` admits at a lower ceiling, in the
/// deal's currency, than `e` of `q`; without a band to read, by tier index.
fn lower_ceiling(p: &Pack, d: &Decision, q: &Pack, e: &Decision, currency: &str) -> bool {
    match (ceiling(p, d, currency), ceiling(q, e, currency)) {
        (Some(x), Some(y)) => x < y,
        _ => tier_index(p, d) < tier_index(q, e),
    }
}

/// The decade, in the deal's own currency, of the largest amount the
/// decision's tier holds: the tier's ceiling in the pack's band unit less the
/// scale the pack gives the deal's currency. Two packs may name their bands
/// and scales differently, so their bare ceilings do not compare.
fn ceiling(p: &Pack, d: &Decision, currency: &str) -> Option<i64> {
    let band = d.band.as_ref()?;
    let i = usize::try_from(tier_index(p, d)).ok()?;
    let unit = p.accept.get(currency)?;
    // A tier that does not name the band holds no amount in it (profile §3),
    // so it is below any ceiling another pack names (an empty tier,
    // evidencebook#1715).
    let Some(mut c) = p.tiers[i].max_decade.get(&band.currency).copied() else { return Some(NO_CEILING) };
    // An amount lift that took effect raised the tier's ceiling: its row
    // reads "lift" in the decision.
    for r in &p.rows {
        let up = r.lift.as_ref().filter(|l| l.tier == i).and_then(|l| l.max_decade.as_ref()?.get(&band.currency));
        if let Some(up) = up.filter(|_| d.rows.iter().any(|x| x.row == r.id && x.effect == Effect::Lift)) {
            c = *up;
        }
    }
    Some(c - unit.scale)
}

/// The ceiling of a tier that holds no amount of the deal's band: below
/// every decade a tier can name (compose.go noCeiling).
const NO_CEILING: i64 = i32::MIN as i64;

fn tier_index(p: &Pack, d: &Decision) -> i64 {
    d.tier.as_deref().and_then(|id| p.tiers.iter().position(|t| t.id == id)).map_or(-1, |i| i as i64)
}
