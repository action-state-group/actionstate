# Cash receipts (actionstate#3433)

Each is a `bundle.json` with its `verify.json`, made with test keys. The payment reference is
`x-deal-v1.cash` with an empty value.

- `cash-two`: a seller owed $40 who records two cash receipts of $40; the seller's own copy.
- `cash-one` and `cash-one-shared`: the same seller with one receipt; the seller's own copy and the copy made
  for the buyer.
- `cash-signed-seller` and `cash-buyer`: a sale the buyer signed, with one cash receipt of $40; the seller's own
  copy and the buyer's own copy.
- `refund-buyer` and `refund-seller`: a sale paid by merchant order whose refund the buyer records received in cash;
  the buyer's own copy and the seller's own copy.
- `cash-owed-buyer` and `cash-owed-seller`: a deal with a $5.00 cashback row the seller owes, which the buyer records
  received in cash; each side's own copy.
- `cash-payer`: a buyer's own copy whose payer leg names cash, which only a payee leg may carry.

`deal settle` does not accept `x-deal-v1.cash` yet, so the files were made with a throwaway build of
`capsulectl-deal` that did.
