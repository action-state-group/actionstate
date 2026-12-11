### Changed

- "What this node shares" can say a setting is for requesters who sign (`sharing.standard_history` and `exchange_corroboration`: `"signed_requesters"`), that a rule may refuse what a stranger asks for (`sharing.stranger_may_be_refused`), and that a verdict is given when asked (`sharing.adjudications: "when_asked"`). The checkpoint summary is drawn only when a stated `stranger_safe` list names `checkpoints`; a node that states no list keeps it (#1391).
- A received History card built for the reader whose own agent ran the checks (`checked.readers_own`) shows them as "your verifier's answer" (#872).
- On the owner's History page a ruled deal opens to the ruling, the record and when the other side signed, and the trust rows say what they do not prove (#685). A stamp's "1 of 1" no longer breaks across lines (#872).
- "About this file" names the card's format and shortens the key, with the raw values one tap away, and a deal the card leaves out says why (#1352).
- On a received History card the header tags and check statuses are left-aligned, and one line, not two, sits above the sample deals tile (#1393).
- The card's check count says how many checks failed instead of counting them as not checked.
