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
   here. A trust answer in its not-met form (Changed after sealing, They recorded something
   different, Not as offered) also raises a warning here; a not-checked or absent answer does not.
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
| Rewritten? | Sealed and checkpointed | Changed after sealing | Sealed, not yet checkpointed; Checkpoint not checked |
| Same story on both sides? | Confirmed by them | They recorded something different; Their agreement didn't verify | Their copy not checked |
| As offered? | As offered | Not as offered | No offer in this copy; No term came due; Terms not settled yet |
| Who stands behind it? | Countersigned by {name}; "Countersigned by {name} · not listed as independent" when the signer's directory entry does not list it as independent of the parties (the receipt keeps its full sentence where it shows it today). {name} is "{role} · {short_key}" (the shortened key id the receipt already draws, never a full key) until a sealed record names the signer (evidencebook#1031) | Countersignature didn't verify | Only your own signature (owner's copy); Only the holder's signature (copies for others); Countersignature not checked; on a History card with no signature or an unchecked one: No signature on this card, Signature not checked |

Only the not-met forms raise the warning in the verdict layer: a failed signature check is a failed form, not a not-checked one (Sherlock2, ops 2cea6e0f). Each slot's words name its question, so the line never falls back to a bare "Didn't verify" or "Not checked here". On the receipt, "As offered" is read from a settled deal with every listed term met; a settled deal with a term not met reads "Not as offered", and "Not final yet" is only for a deal not yet settled.
One gloss, `trust.rewritten.gloss` ("Sealed: signed when it was made. Checkpointed: logged, so a later change would show."), is shown once under the trust line on the receipt and the card (Sherlock2, ops a556a39b). A witness adds "· Time-stamped {at}" to the end of the first answer; it is not a fifth slot.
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
  trust answers read the card: sealed and checkpointed from capsulectl verify's checkpoint check on
  the caller's page (not checked on a module page, which has no checkpoint answer, nor when the check was
  withheld); "Confirmed by them" only when the card verified (signature, links, membership) and every deal
  carries the other side's stamp, and a deal whose terms show a disagreement warns instead; the as-offered answer from the card's
  outcome counts; the signer as "Only your own signature" or "Only the holder's signature" only where the signature check
  passed. The
  deals' rows do not name the other party: no sealed record carries the name yet (evidencebook#1031).
  The generic History selection view takes only the caveats heading from the shared pack.
- Mesh Evidence rows: tracked in Mesh-LLM/capsules-plugin#423, pinning this package by version.
