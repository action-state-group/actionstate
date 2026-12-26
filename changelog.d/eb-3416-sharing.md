- x-deal-v1 readers (Go, Rust, Python) take a sharing term on an offer (`sharing`, with its rows of
  kind `sharing`) and an ask the holder received, with its asker and signature, and match an ask
  against the term (actionstate#3416). Nothing writes them yet. A release that reads them ships
  before one that writes them: an earlier reader refuses a record that carries them.
