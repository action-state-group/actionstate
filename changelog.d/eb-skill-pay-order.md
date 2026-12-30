### Changed: the order of a payment in the buy-with-evidence and deal skills

- `buy-with-evidence` step 6 on a capsule host: `deal admit`, `deal agree`, `deal check` for the payment, `deal settle --sent`, then the payment, then `deal settle --status` when it answers. The deal skill's approval rule says a payment also waits for `deal settle --sent`.
