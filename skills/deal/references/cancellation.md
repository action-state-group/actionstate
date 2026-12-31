# Cancellation and refund

Part of the [deal skill](../SKILL.md): its [Rules](../SKILL.md#rules-never-break-these) and [Points of no return](../SKILL.md#points-of-no-return) bind every step here, and `ID`, `OFFER` and `--profile deal` are as its [Procedures](../SKILL.md#procedures) say.

- **Before the deal starts:** `deal offer cancel OFFER --out FILE` (your own
  offer) or `deal offer decline OFFER --out FILE` (one sent to you), and send
  the file.
- **After agreeing:** a cancel is checked like any act: `deal check` with
  `"action": "cancel"`, the user's answer, then cancel with the merchant.
  When the cancel button is the user's to press after a check that passed,
  ask them with the check's `approval_text`, exactly as returned; after a
  pause they said yes to, its card was already shown, so just name the button.
- **A refund the user pays** (the user is the seller) rests on that cancel
  check and names the leg of the user's own book it refunds:
  `deal settle --deal ID --sent --check CANCEL_CHECK_ID --reverses LEG
  --payment-ref-type TYPE --payment-ref REF` (the refund's own reference:
  a cancel check records none), then `--status` as in [Purchase](purchase.md#purchase) step 9, with
  `--reverses LEG` repeated on it (without it the command looks for what you received). When the
  money goes back to the card, give `--rail card` with `--status settled`: the
  dispute check counts no other refund.
  On a cancel check with a `fee_minor` other than 0, give the amount before the
  fee. The fee is taken off only when the buyer's `cancel_request` is held and
  accepted no later than the check; otherwise no refund is sent on that check: have the buyer
  send the request, accept it and check again, or refund in full with no fee.
- **A refund the user receives** is a payee leg that reverses the user's own
  payment: `deal settle --deal ID --reverses LEG --received N --receive-fee N
  --status settled --payment-ref-type TYPE --payment-ref REF --out
  refund-leg.json`.
- `LEG` is the `digest` `deal settle` printed for that leg of your own
  book.
- A refund leg is shown as not checked: refunds have no terms of their own
  yet, and the payment check covers the payment's own legs.
