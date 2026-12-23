- A report over case books checks the producer signature of every record in each case bundle and in the set's own bundle
  (actionstate#2213): an invalid or missing signature, or an ML-DSA record whose public key was not given, refuses the report.
  Give the key with `--candidate-key-file` on `book report build`, `book report coverage` (now also on a case set) or
  `book report fetch`.
- `book serve` checks a page of an ML-DSA store under the record keys of the profile's `trusted_cose_keys`; before, it refused it.
