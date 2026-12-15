### Fixed: capsulectl holds a change of currency for confirmation and reads each amount in its own currency

- An intent note that changes the asked currency while a limit or floor stands now waits whole for the user's confirmation (journey version 2): the asked currency and the bounds stay as they were, and the old amounts are never offered in the new currency. The user gives the limit again in the new currency, in a note that says nothing else (a note that also changes the ask, the merchant or the actions is refused), before `confirm_limits` applies it. Records sealed before keep their rebuild.
- Approval and receipt lines and the journey's within-limit check read the limit in the currency it was set in and a snapshot's amount in its own; "within your limit" is said only when both are in one currency.
- Merchant reconciliation reads a limit that is the approval basis in the currency it was set in, so a KWD limit of 1500 no longer matches a KRW charge of 1500.
- The shared-copy protection of the limit and floor reads each bound at its own currency's decimals, and an amount the copy shows exempts a bound only in the same currency (evidencebook#1872).
