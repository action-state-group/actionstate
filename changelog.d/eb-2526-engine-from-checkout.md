- ARD demo: `setup.sh --main` builds capsule-engine from `engine/go` of the same actionstate checkout and no longer
  clones the retired capsule-engine repository. Under a pack that lists no adjudicator, the buyer no longer sends the
  engine the `final` and `adjudicator` members of a ruling, so a release set-up whose engine predates them still
  assesses a seller with a ruling (#2526).
