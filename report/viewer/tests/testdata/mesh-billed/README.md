# Mesh payer receipts with the provider's billed token count (capsule-viewer#1475) and final amount (actionstate#2378)

Each `*.verify.json` is `capsulectl verify --bundle` of its bundle (capsulectl main-062227b); `INCOMPLETE` is what a
producer-selected bundle gets. The records are sealed and signed by capsules-plugin's evidence plugin on a throwaway
test node (its branch `claude/caps-571-billed-usage-bundle`).

| Bundle | What it holds |
|---|---|
| `deal-receipt-billed-usage.bundle.json` | the plugin's own fixture (`crates/evidence-plugin/tests/fixtures/`): 12 prompt, 0 completion |
| `deal-receipt-billed-usage-cached.bundle.json` | the same flow with a bill of 4 cached tokens |
| `deal-receipt-no-bill.bundle.json` | the same flow before any bill: no `billed_usage` pointer |
| `deal-receipt-unusable-bill.bundle.json` | a bill of 13 cached tokens against 12 prompt tokens, which the page does not read |

The last three were written by a scratch test beside
`the_bill_joins_the_receipt_only_once_a_checkpoint_covers_it` (`src/deal_receipt.rs`), which seals the bill with that
file's `billed_obs` helper and `cached_tokens` set, checkpoints, and writes what `bundle` returns.

The `deal-receipt-final-*` bundles were written the same way from capsules-plugin at `ebb00b3`, by a scratch test beside
`the_final_bill_is_carried_next_to_the_billed_usage`, with its `final_obs` helper; their reports are
`capsulectl verify --bundle` (main-062227b).

| Bundle | What it holds |
|---|---|
| `deal-receipt-final-amount.bundle.json` | billed usage and a final accounting of 1,500,000 msat |
| `deal-receipt-final-amount-msat.bundle.json` | a final accounting of 17 msat, no billed usage |
| `deal-receipt-final-amount-zero.bundle.json` | billed usage and a final accounting of 0 msat |
| `deal-receipt-final-other-terms.bundle.json` | a final accounting whose terms digest differs from the billed usage's |
