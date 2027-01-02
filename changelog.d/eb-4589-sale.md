- A sale refused under the selling rules is told as a sale, to you and to your agent; it was
  told as a purchase from a shop. An opening of type `sale` is refused with the way to write
  it: the type is what is sold, and the offer's `"role": "seller"` says who sells. The deal
  skill shows how a sale to a buyer who keeps no records is recorded.
- After you agreed to a sale, withdrawing your selling rules or putting the buyer on your
  deny list no longer makes `deal admit` stop that order: what you agreed to goes on.
  Withdrawing the selling rules now says so. An agreed purchase still stops, and your agent is
  told to pay nothing and to order nothing a second time.
- A person who was never shown any selling rules can record a sale to a buyer who keeps no
  records: `deal agree` records that no selling rules were run, and every copy of the report
  says so. Once selling rules were shown, answered, approved or withdrawn, a sale is decided
  under them only. Showing a selling card (`deal pack approve --show-card`) is now noted in
  the person's own log on their computer. "Never shown" is what that log holds, from this
  release on: a card an earlier release showed, or rules kept under another profile, don't
  count. A sale by whose terms the person owes money too
  still needs selling rules. A check to pay on a sale is refused, unless its terms have the
  seller owe money.
- `deal verify` reads a copy whose `selling_rules` holds a value it doesn't know as INCOMPLETE,
  never as VALID; so too one with only `selling_rules_note`, or with either on a purchase. So a
  later value is a release that both sides need: until the reader updates, copies with it read
  INCOMPLETE there. A report with neither member reads as before.
- A release older than this one knows neither member: it shows a copy of such a sale as before,
  without the sentence that no selling rules were run.
