- An ordinary shop purchase needs fewer steps:
  - a payment check takes a link to the shop's own page as the offer states it,
    in any condition, instead of refusing it as an identifier;
  - a second order at the same shop no longer waits for a checkpoint of the
    first;
  - with no witness and no host, `deal report` and `deal settlement` make a
    missing checkpoint themselves, on your computer, instead of asking;
  - `deal report` says that a payment is recorded as settled where its line
    still reads `not_due`;
  - `deal tick --unless-scheduled`, which a report asks for, no longer looks up
    the sender's domain of an email that waits for its key. Any other tick does.
- An order is no longer admitted when a record received on an earlier deal with
  the shop was changed on this computer afterwards. It was left out of the count
  before, which could turn a `LIMIT` or a `NO` into a `GO`.
