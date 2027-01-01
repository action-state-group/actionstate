### Added

- A first payment from an errand no longer needs the assistant to seal an intent, an admission and an agreement first: `deal check` seals the intent and the admission decision from what the errand holds and asks, and `deal settle --sent` seals the agreement on the person's yes. `deal note --from person` also takes `--input` with the item, quantity and top amount read from their words (#4567).
- Errand: sharing the person's details before paying no longer makes the payment impossible. The rules decision is sealed at the payment check, from the way to pay that check states. An errand's first check names the shop.
