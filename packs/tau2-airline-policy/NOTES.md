# tau2-airline-policy notes

Hand-authored example pack (no `pack-source.yaml`); `compiled/` is edited by hand.

## Judge pin changes

- 2026-12-02 (#752): `compiled/judge-prompt.md` no longer lists the booking database
  (airline-data/db.json) as evidence the judge may use. `scripts/judges/jev_judge.py`
  (`_transcript_sample`) sends only the conversation and the policy text, so the prompt
  promised evidence the judge never saw.
  - `prompt_digest` (sha256 of `judge-prompt.md`, an input of `capsulectl judge pin`):
    `582dcc348d61459cd9a2e25b7dadec708ccf6827ca0570aed44066f3fe0acfd4` -> `244c1378396683559eb5effd27842ed1f6c7302f15db3c66e1ce892d9a440b08`.
  - `axes_digest`, `compiled.json` and so `packs/catalog.json`'s `definition_digest` are unchanged.
  - Clause reports sealed under the old judge pin are left out of `scripts/rollup_day.py`'s
    current-pin scoping; they are counted as `judge_pin_mismatch`.
