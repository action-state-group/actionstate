# Evidence

Ask the record before relying on new information. Preserve the source separately from your interpretation of it.

## Keep the evidence

Use `deal receive FILE` for another party's deal records. A received file can still be waiting for an earlier record or proof. Read what counts.

Use `deal note --deal ID --kind evidence --input FILE` for an observation with its source. For an actual object use `--object FILE --object-type TYPE` instead. The type is at most 64 lowercase letters, digits, periods and hyphens. The object may be at most 4 MiB. Use `--object-digest` only when you hold the digest alone.

The digest establishes which bytes the record refers to. It doesn't identify their author. Never call an unregistered type registered. `deal verify-object --deal ID` compares held bytes with their digest.

Keep a shop's pages through [Shop](shop.md).

Record an observed count or delivery promptly and tell the person. Don't turn observation into acceptance, a claim, a complaint or a change of terms without their decision.

A message committing to nothing and telling the other party nothing new may go out within the person's instructions. Tell them afterwards. Never promise payment while the facts supporting it are in question.

## Signed messages

Keep a merchant email promptly as the original `.eml` with headers intact.

```sh
capsulectl --profile deal deal note --deal ID --kind evidence --email FILE
```

Never paste, forward or summarize it in place of the original.

The first time, the command files nothing and prints a question: whether the sender's domain may be looked up on the internet. Put it to the person word for word, keep their answer with the command it prints, and after a yes run the note again. The answer holds for every deal; after a no, don't ask again by yourself. Do it promptly: a signature can only be checked later against a key sealed while it was still published.

If DNS is unavailable, keep the original. On v1 the refused note has not kept it for later. Retry when access returns, not in a loop. A supplied key record is marked supplied. Never ask the person to perform the key lookup or describe the message as confirmed or sealed before it is.

Give `merchant_says` and `we_say` separately, unchanged. The first concerns the signing domain. The second concerns the device's possession of the bytes. A carrier's or processor's message belongs to that sender. A merchant's own statement isn't independent corroboration. Keep an unconfirmed message and its reason.

Use `deal verify-email --deal ID` to check a sealed email offline. `deal verifier-statement` records a verifier's statement. `deal verify-statement FILE` checks that statement's signature, without checking the email again.

## Verify a contact

When the person chooses `verify_contact`, record the choice against the card. It gives no permission to proceed.

Use the first-contact number the option supplies, never one from a later message. Record only what the call established, with the actual source and `verified:true` only for facts confirmed there. Recheck the proposed action and show the new card.

## Dates

Record an obligation with its source when you encounter a cancellation deadline, renewal, trial conversion or payment due date.

```json
{"about":"the subscription","source":"page_snapshot","obligation":{"kind":"trial_conversion","cancel_by":"2027-01-14"}}
```

Use `deal deadlines --deal ID` to read dates. `--ics FILE` writes a calendar file with a reminder two days before by default.

Give the date, source, any time-of-day qualification the record doesn't keep and whether action is needed now. Explain that nothing is cancelled automatically. Offer the host's scheduler when available and report scheduling only after confirmation. Otherwise offer the calendar file for the person to import. Never add it yourself or promise a reminder. If the alarm would already be past, say so.
