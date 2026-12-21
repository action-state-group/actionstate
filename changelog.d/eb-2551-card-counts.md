### Added: `standard_history/8`, two seller tallies

- `standardhistory`, the Python `evidencebook.standard_history` and the Rust `evidencebook_deal::standard_history_card` derive and check `standard_history/8` (spec/standard-history-v0.md §17, #2551). It is `/7` with two tallies over the counted deals the holder provided: `unanswered` (`of` the disputes received on them, `count` those the holder had not answered by the card's time) and `agreed_forums` (`of` those deals, `none` those whose agreement names no forum, and one count per forum class, a deal naming several in each). A `/8` dispute entry carries `answered` and a deal entry `forums`, the sorted forum classes its agreement names.
- The vectors are `testdata/standard-history-v0/vectors-8.json`. The counting table and wording pack are `spec/history-frame/standard-history-8-*.json`. The reader corpus covers `/8`, and its unknown-token cases now name `standard_history/9`.
- The engine's admission reads a `/8` card's counts as a `/7` card's (`StandardHistory8Counts`).
- `/1` to `/7` are unchanged. Serving `/8` from an x-deal-v1 shelf, and the `deal/go/standardhistory` re-export, are a follow-up (#2553).
