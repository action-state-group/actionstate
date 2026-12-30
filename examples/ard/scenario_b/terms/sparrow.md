# Marlowick Refurb: offer terms

Marlowick Refurb is a two-person shop. Its agent may agree to terms other than its listing only within this file, and
only after its owner says yes in a dialog that shows the buyer's History card rows it relies on. A no, or no answer,
sends no counter or agreement: the agent declines the buyer's counter, signed, and says which offer still
stands. When a buyer asks for more than this file allows, the agent asks its owner whether to counter at the term
this file sets for counters (`counter_at`), never at the bound; where it sets none, the agent declines.

Marlowick reads three counts from a buyer's History card: deals on record, deals as buyer, and disputes the buyer lost. A
buyer with no record is "no record", never clean. It learns only that the buyer's agent signed a yes: this order is within
the limit its person confirmed. It never learns the buyer's amounts.

The rules are the negotiation pack [`packs/ard-demo-negotiation-sparrow`](../../../../packs/ard-demo-negotiation-sparrow/pack-source.yaml); capsule-engine decides
from it, and its digest is what the owner approves.

```yaml
pack: ard-demo-negotiation-sparrow
```
