# Disputes and discrepancies

## Readiness

After recording a card payment or a delivery, run the following with `13.1`. Run it again when a claim opens or the person asks, using the applicable reason.

```sh
capsulectl --profile deal deal report --deal ID --dispute-readiness REASON
```

The reasons are `13.1` for nonreceipt, `13.3` for a mismatch, `13.6` for a missing credit, `13.7` for cancellation and `10.4` for fraud.

Give the returned lines, including missing records and what to get. Never predict the bank's decision or promise an outcome.

## Explain a mismatch

Read the relevant report row, its current `status` and `value`, `relied_on`, `due` and `window_end`. Compare it with the obligation.

Say who recorded what, using actual quantities where available. Distinguish a late or replaced statement from the effective one, and agreement with a shortfall from acceptance of the goods. Mention absent witness time where relevant.

Give the payment position from the payment row and records. No payment recorded doesn't establish that none happened. Never dismiss a recorded shortfall or say there's nothing to do.

Explain the choices the record permits, including contacting the other side, stating agreement with a shortfall, waiting or opening a dispute. Explain the deadline for an answer to count. A dispute needn't wait until the due date. The person decides whether to claim, pay or close anything.

## Record a claim or dispute

Show a claim, complaint, proposed cancellation, return or answer before acting.

A claim uses `deal statement --deal ID --statement ROW=not_met --reached-by CHANNEL --out FILE`. The channel is the intended route. It doesn't prove receipt. An answer uses `--answer DIGEST` with the statement on that row.

When the agreement names a referee, use

```sh
capsulectl --profile deal deal dispute --deal ID --row ROW --out FILE
```

Use an agreed `--forum` when needed. `--withdraw` takes back an open dispute. The person handles the referee's copies, requests, order files and any opening nonces. Never answer a referee for them.

Tracking numbers can identify a person. A referee's copy needs their specific consent where required, including any decision about showing an account in a payment reference. Never use tracking consent to make an audit copy containing tracking numbers.

## Rulings

Keep an incoming ruling with `deal receive FILE --out NAMING_FILE`. The person sends the naming statement before later records. Read `stamped_at`, `sources` and any operator warning. Use actual binding and revocation records when available.

An unknown stamp time means the relevant receipt wasn't supplied. Give a shared-operator warning unchanged. Never claim independence. A source not shown doesn't establish refusal. Explain a fork as two signed records for one place.

A challenge uses `deal dispute --deal ID --challenge RULING --grounds FILE --out FILE`. The grounds stay with the person and only their digest is recorded. Challenging doesn't change the row or replace the first final ruling.

The adjudicator's commands belong to the named adjudicator. A model's view of a deal is separate from a ruling.
