- A report over case books checks the producer signature of every record in each case bundle and in the set's own bundle
  (actionstate#2213): an invalid or missing signature refuses the report, and an ML-DSA record whose public key was not given
  is a finding, not a pass. `book report coverage` takes `--candidate-key-file` on a case set, and `book report fetch` takes it too.
