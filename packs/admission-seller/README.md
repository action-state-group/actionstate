# asg/admission_seller/1.0.0

The selling rules a shop approves once; the rows and their words are in [pack-source.yaml](pack-source.yaml).

A buyer's History card shows only what was recorded up to its own time and may be up to 7 days old when an order is weighed, so a dispute the buyer raised after that time is not on it.

A shop does not set that age: it is the `card-fresh` row of this pack (`max_age_s: 604800`), and the amounts are all a shop sets when it approves.
