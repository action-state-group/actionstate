### Fixed

- Receipt page: a payment term is shown as paid when the payee's leg reports the amount net of a receive fee. The leg settles `received` plus `receive_fee`, compared at the larger scale (x-deal-v1 section 8, #3502).
- A receipt says "not checked" beside a refund or remedy payment its payment check does not read, and under its step that the payment check does not read it (#3473).
- A receipt words a settlement's fee "Fee taken on receipt" instead of the record's member name (#3551).
