### Fixed: capsulectl says each amount in its own currency and scale

- A deal card's limit and floor are said in the currency the user asked in (else the deal's), the amount in the proposal's, and a check's changed terms (price, deposit) each in their own currency. A proposal in another currency is no longer compared to the limit or floor by its integer: it is asked as a changed currency.
- The shared copy's "About to ..." line says the amount in the snapshot's own currency.
- `capsulectl-book backfill` writes an approved ceiling at its currency's scale: 1500 KRW reads "1500 KRW" and 1500 KWD reads "1.500 KWD", not "15.00" (evidencebook#1865).
