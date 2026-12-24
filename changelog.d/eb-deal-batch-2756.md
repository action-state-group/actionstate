### Fixed

- **The pay card no longer suggests your other rules passed when it shows a limit** ([#2756](https://github.com/action-state-group/actionstate/issues/2756)). When the rules checker gives no answer and the card shows "within your" or "over your" a limit, the reason now says "I couldn't check the rest of your rules, including any other spending limits". The card still asks for your OK.
- When the rules check gave no answer for a card, a yes no longer says "Paying now", and a payment held by the last check before sending says that nothing was paid (#2756).
- A time with fractions of a second or a time-zone offset stays in a shared copy, and a date or time is never read from an email as an order number (#2787).
- `deal history --out` refuses an existing file by name before it records anything (#2781).
- A check that stops on a record it cannot read names the record and its deal and says what to do (#2842).
- No text tells the user to put an older copy of the deal store back: going on from one signs a second history. A store an older release made gets the new words too (#2889).
- `deal checkpoint status` says `refused` when the witness turns down this store because its history no longer matches, for example after an older copy was put back. What the witness checked earlier is still shown. It used to say `witnessed` (#2894).

### Added

- `capsulectl deal found-later add` records the new outcome of a row first recorded as outcome not known or approval seen: a second record, the earlier one kept, and a card that says when it changed (#2814).

### Removed

- `capsulectl deal set-version x-deal-v0` is gone. Only capsulectl-deal v0.1.4 and earlier could still start an x-deal-v0 deal; stores they wrote still open, verify and finish their deals (#656).
