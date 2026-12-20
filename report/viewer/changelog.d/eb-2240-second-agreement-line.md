### Added

- The deal receipt page says when the other side signed a second agreement for the same offer (`rests_on.counterparty.conflict`): one sentence by basis (the first received is counted, or the one the holder's own records name, or none of them counts), the counted agreement's record id and each other agreement's, beside the existing "log forks" line and never in its place. A report without a second agreement reads as before; a malformed `conflict` member declines the page (evidencebook#2240).
