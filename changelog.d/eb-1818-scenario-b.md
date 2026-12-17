### Added: the ARD demo's scenario B, negotiated terms (evidencebook#1818)

- `ARD_SCENARIO=b` casts Becket (the buyer), Tallbrook and Sparrow Refurb (the sellers) and the adjudicator; unset, the demo runs scenario A as before. The seed gives Tallbrook and Sparrow their sample deals and backfills Becket's purchases from an operator's sample seller, sealed as "sample history, backfilled by the demo operator".
- A seller answers a buyer's ask with an offer of its own from its owner's offer-terms file (`examples/ard/scenario_b/terms/`), whose terms can depend on the buyer's History card. It agrees to a counter only inside the file's hard bounds: on its own inside `auto_agree` of a file its owner sealed (Tallbrook), or after its owner says yes in a dialog that shows the card rows it relies on (Sparrow, `ard_seller_watch`). Otherwise it declines, signed, and its offer stands.
- The buyer's window asks for an offer (`ard_ask_offer`), counters with only the terms asked for (`ard_counter`, `ard_counter_answer`), agrees (`ard_accept`) and pays the agreed deal (`ard_pay`). It sends the person's signed yes that an amount is within their mandate only for an amount it asks for or is ready to accept, and never a signed no.
- Scenario B's sellers take the MCP endpoint's ask, counter and accept files, each bound to the buyer's key, and the stage serves their listed products and terms.
- `open-windows.py` opens scenario B's four windows (`ARD_NARRATE=1` for first-person narration), and [RUNBOOK-B.md](examples/ard/RUNBOOK-B.md) is the person's run. Tallbrook's owner approves its offer-terms file once in its window: only that yes seals it.
- Becket's backfilled sample purchases are free (0 msat), so they never count toward his 7-day spending limit.
- A ruling against Sparrow on the battery warranty orders a repair, due 14 days after the ruling (`deal ruling --remedy-kind repair --remedy-due`). The case and Sparrow's ruling line name it.

### Fixed: ARD demo lines (evidencebook#1832, evidencebook#1833)

- A seller's payment and delivery lines name their deal, so two deals at one price read as two lines.
- A dispute is dated by the try that sealed it, so a card cut before a later try is said to leave it out.
- "You approved this held order. Paying now." comes before the payment's lines in the payment's answer, not after them.
