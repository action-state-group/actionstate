### Fixed

- When the rules check gave no answer for a card, a yes no longer says "Paying now", and a payment
  held by the last check before sending says that nothing was paid (#2756).
- A whole time with a fraction or an offset stays in a shared copy, and a date or time is never read
  from an email as an order number (#2787).
- `deal history --out` refuses an existing file by name before it records anything (#2781).
- A check that stops on a record it cannot read names the record and its deal and says what to do (#2842).
