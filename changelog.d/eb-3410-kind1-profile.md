- x-deal-v1 readers (Go, Rust, Python) take a signed message sent to the other side
  (`sent_message`), `conversation`, `messages` and `replaces` on an offer, and `messages` and
  `journal_pin` on an agreement (actionstate#3410). Nothing writes them yet. A release that reads
  them ships before one that writes them: an earlier reader refuses a record that carries them.
