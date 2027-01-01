# Cancellation, returns and refunds

## Change or end an order

Before agreement, withdraw your offer with `deal offer cancel OFFER --out FILE` or decline theirs with `deal offer decline OFFER --out FILE`. Use `--unsent` only when you know your offer really never left the device.

A different seller means a different offer on v1. Withdraw the open offer first. Carry forward the person's actual instructions, not an assumption that a refusal disappeared.

After agreement, check the proposed cancellation with `action:cancel`, show its terms and obtain any required answer. Only then cancel with the merchant. Keep the resulting evidence.

A buyer's request can also be recorded with `deal statement --deal ID --cancel-request --out FILE`. Show the preview, then add `--confirm` after agreement. A seller's answer uses `--answer-cancel DIGEST=accepted` or `DIGEST=refused`. Neither step cancels or refunds anything by itself.

## Return

Show the proposed return first. Ask “Is it used or unused?” Record their plain answer with `deal note --deal ID --kind message --input FILE`, using `{"from":"user","text":"THEIR WORDS"}`. One answer covers one return.

Use `deal perform --deal ID --act return_unused --observed HOW --out FILE`, or `return_used`. An unchanged return needs no commit check. Check any changed party, destination or fee first and include `--check CHECK_ID`.

For a carrier scan include `--carrier NAME --tracking NUMBER --confirm` after explaining that the tracking number stays with the record and can travel in copies. Get their agreement first. It cannot be added later. For an in-person handover omit these fields.

When the other side recorded the same return first, receive its file and name its `record_id` with `--answers RECORD_ID`.

## Refund

A refund paid by the person uses a passing cancellation check and the original leg's digest.

```sh
capsulectl --profile deal deal settle --deal ID --sent --check CHECK_ID --reverses LEG --payment-ref-type TYPE --payment-ref REF
```

Follow the payment procedure. Repeat `--reverses LEG` on the result and give the actual rail, including `--rail card` for a card refund.

A refund received uses

```sh
capsulectl --profile deal deal settle --deal ID --reverses LEG --received N --receive-fee N --status settled --payment-ref-type TYPE --payment-ref REF --out FILE
```

Use the actual status. A repeat refund requires confirmation that it is another refund before using `--second-refund-after` with the returned value. Never decide this yourself.

The payment comparison doesn't settle refund terms. State what was recorded and what remains unresolved. Never promise a refund.
