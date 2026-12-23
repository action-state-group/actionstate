### Changed

- **`deal standard-history card` builds no new `standard_history/3` or `/4` card.** It builds `/5` (the default), `/6`, `/7` or `/8` for x-deal-v1 deals and `/1` for x-deal-v0 deals. `/3` and `/4` cards already made still verify. (actionstate#2740)
