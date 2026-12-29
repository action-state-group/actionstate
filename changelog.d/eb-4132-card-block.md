### Changed: `deal verify --bundle` reads a History card block

On a History card, `say` now states what was checked in the card's `x-standard-history/v0` block and what only the holder states, in place of "Not checked here: x-standard-history/v0". A block that disagrees with its card is now `fail`, and the file INVALID. A card that agrees keeps its verdict and exit code.
