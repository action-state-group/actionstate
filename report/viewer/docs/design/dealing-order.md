<!-- SPDX-License-Identifier: Apache-2.0 -->
# One layer order and one set of status words for every deal surface (design note)

Status: capsule-viewer#448. Sherlock2 ruled the words under the wording delegation on
2026-11-28, and ruled the first answer's states and the not-independent form in a follow-up the
same day. Source: Steven's request of 2026-11-26 on #448.

**What it is for.** A deal is shown in three places: the receipt (`go/receipt`), the History view
(`ts/src/history-view.ts`) and the Mesh plugin's Evidence rows (Mesh-LLM/capsules-plugin). Each
keeps its own styling. All three share one order and one set of words, so someone who has read one
receipt recognises the others.

**The contract** is one wording pack, `ts/src/wording/dealing.en.json`
(`capsuleviewer.dealing.wording/v0`). The npm package publishes it in two forms: as
`@action-state-group/capsule-viewer/dealing-wording` (the pack plus `dealingSay`) and as the raw
`/wording/dealing.en.json`. Words live there and nowhere else. A surface pack that still holds one
of these words loses it when that surface moves to the order. The pack holds words and layer ids
only, never verdict, tier or grade words. It sits beside the package's other wording packs because
the plugin already depends on this package; `docs/design/one-viewer.md` keeps each surface's own
words in its own pack, and this pack takes only the shared ones out of them.

## The order (`layers`)

1. **Verdict**: one sentence that includes the amount, in the largest text. Warnings appear only
   here. A trust answer in its not-met form (Doesn't match its log, They recorded something
   different, "{k} deals didn't go as agreed") also raises a warning here, in words alone in the not-met colour, with no emoji (capsule-viewer#959, Sherlock2 ops u712); a not-checked or absent answer does not.
2. **Facts**: who, to whom, what, how much and when, by friendly name. The owner's own copy shows
   the exact amount; a copy made for others shows the value band. A receipt also gives the
   dispute window.
3. **Trust**: one line that answers the four questions (`trust`) in the same order everywhere,
   then one panel, "What this does not show".
4. **Technical details**: one collapsed disclosure, the outermost label on every surface. Its
   parts always come in this order (`technical`): content, then payment steps, then checks (ids,
   hashes). The receipt's "For checkers" stays a labelled section inside it.

## The trust line

| Question | Met | Not met (raises the layer-1 warning) | Not checked or absent (neutral, no warning) |
|---|---|---|---|
| Rewritten? | Unchanged since it was logged | Doesn't match its log | Not logged yet; Log not checked here |
| Same story on both sides? | Confirmed by them | They recorded something different; Their agreement didn't verify | Other side's records not checked here |
| As offered? | Every deal went as agreed; one deal: The deal went as agreed | {k} deals didn't go as agreed; one: 1 deal didn't go as agreed | No offer in this copy; No term came due; Terms not settled yet |
| Who stands behind it? | Countersigned by {name}; "Countersigned by {name} · not listed as independent" when the signer's directory entry does not list it as independent of the parties (the receipt keeps its full sentence where it shows it today). {name} is "{role} · {short_key}" (the shortened key id the receipt already draws, never a full key) until a sealed record names the signer (evidencebook#1031) | Countersignature didn't verify | Only your own signature (owner's copy); Only the sender signed it (copies for others); Countersignature not checked; on a History card with no signature or an unchecked one: No signature on this card, Signature not checked |

Only the not-met forms raise the warning in the verdict layer: a failed signature check is a failed form, not a not-checked one (Sherlock2, ops 2cea6e0f). Each slot's words name its question, so the line never falls back to a bare "Didn't verify" or "Not checked here". On the History card the as-offered answer reads the card's outcome counts: "{k} deals didn't go as agreed", k the counted deals that did not hold, when any did, whatever else is undecided (Sherlock2, ops u711, capsule-viewer#913); otherwise "Terms not settled yet" while any is undecided. The receipt draws none of the four answers: its verdict line and its check rows say the same things in its own words (`go/receipt/wording-en.json`).
One gloss, `trust.rewritten.gloss` ("Logged: added to a log, so a later change would show."), is shown once under the trust line on the History card; the receipt's check list carries no gloss (#682) (Sherlock2, ops a556a39b; its words and the Rewritten? and other #913 answers replaced in plain words, capsule-viewer#913). A witness adds "· Time-stamped {at}" to the end of the first answer; it is not a fifth slot.
"Sealed" (`word.sealed`) stays the word for the signed step itself, so the Mesh steps line reads
Sealed, then In a checkpoint (`word.in_checkpoint`), then Confirmed by them. One word per idea does not make
different evidence equal. Each surface answers from its own check and keeps its existing states:
partial, open, not checked, failed, and the attributed form "as capsulectl verify reported"
wherever the page did not run the check itself. A deal is a "Deal" on every surface, the Mesh rows
included.

## Surfaces

- Receipt (#547): the v1 surface draws the order. `go generate` composes this pack with
  `go/receipt/wording-en.json` in a fixed order, refuses a key present in both, and names both packs
  (id and sha256) on the page. The frozen Python twin is unchanged.
- History card (the deal card page and the x-standard-history module, this change): the counts line
  is the verdict (a not-as-offered count also warns there), the deals are the facts, then the trust
  line and "What this does not show", then one Technical details disclosure holding Checks (who
  signed it, the checks, the ids and hashes). A card has no content or payment steps of its own. Its
  trust answers read the card: unchanged since it was logged from capsulectl verify's checkpoint check on
  the caller's page (not checked on a module page, which has no checkpoint answer, nor when the check was
  withheld); "Confirmed by them" only when the card verified (signature, links, membership) and every deal
  carries the other side's stamp, and a deal whose terms show a disagreement warns instead; the as-offered answer from the card's
  outcome counts; the signer as "Only your own signature" or "Only the sender signed it" only where the signature check
  passed. The
  deals' rows do not name the other party: no sealed record carries the name yet (evidencebook#1031).
  The generic History selection view takes only the caveats heading from the shared pack.
- Mesh Evidence rows: tracked in Mesh-LLM/capsules-plugin#423, pinning this package by version.
