- A report over case books checks the producer signature of every record in each case bundle and in the set's own bundle
  (actionstate#2213): an invalid or missing signature refuses the report, and an ML-DSA record whose public key was not given
  is a finding, not a pass. `book report coverage` takes `--candidate-key-file` on a case set, and `book report fetch` takes it too.
- `book serve` checks a page of an ML-DSA store under the record keys of the profile's `trusted_cose_keys`; before, it refused it.
