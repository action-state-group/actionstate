# asg/admission_seller/1.0.0

The selling rules a shop approves once; the rows and their words are in [pack-source.yaml](pack-source.yaml).

A buyer's History card shows only what was recorded up to its own time and may be up to 7 days old when an order is weighed, so a dispute the buyer raised after that time is not on it.

A shop does not set that age: it is the `card-fresh` row of this pack (`max_age_s: 604800`), and the amounts are all a shop sets when it approves.

A History card lifts the limit only when it shows history (the `card-history` row). A deposit cannot replace history, and an empty card costs nothing to make, so neither lifts. Three deals can be made up with a friend: the row asks for deals the buyer's card records, not for deals with people you know.

Your own records of a buyer's earlier deals with you do not lift the limit: the lift reads their card alone ([actionstate#4230](https://github.com/action-state-group/actionstate/issues/4230)).
