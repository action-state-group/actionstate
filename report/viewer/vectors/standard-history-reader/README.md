# Standard history card check: input handling vectors

`../standard-history-v0/` states what `spec/standard-history-v0.md` (SH) says of a card: its
six properties (SH §6) for the tokens `standard_history/1` to `/9`. These vectors pin what the
reference card checks do with input SH does not describe, so a card reads the same in Python,
Go and TypeScript. They record the reference implementations' input handling; they are not a
requirement of SH.

`vectors.json` holds the cases:

- a request token that is not one of `standard_history/1` to `/9` (`/0`, `/10`, the empty
  string, another case, a trailing space): refused;
- a card whose own `derivation` is unknown or missing, checked under each token, and a value
  that is not a card (`null`, an array, a string): `card_form` fails;
- a value nested 128 levels deep, the shared JSON limit of `../json-nesting/`, is read; one
  nested 129 levels deep reads as no card, so `counts_integral` and `window_from_policy` fail
  too;
- a policy window that is not a policy window (`months` 0 or 2.5, `all` false): refused; a
  window of `3.0` months is the window of 3;
- an as-of time that is not an IP §5.2 time (30 February, second 60), and a `/3` as-of without
  the `anchor_time` the coverage-start rule reads: refused;
- a malformed deal entry: refused when the counts are recomputed, not read when they are not;
- a `/1` deal entry carrying `/6` members (`returns`, a dispute's `row_kind`) that `/1` does not
  read: the entry reads as it always has;
- a deal amount's `assetScale` written `2.0`: refused by a check that keeps number spellings.
  A reader that parses JSON numbers into one numeric type cannot tell `2.0` from `2`, so the
  TypeScript test runs this case only on `decodeStrictJson` values.

Each case's `inputs` has the card, as a JSON value in `card` or, for the two nesting cases, as
JSON text in `card_text`, so the file itself stays within the limit for a strict decoder. Hand
`card_text` to the check so that the check sees the depth: Go passes the text to `CheckAs` as
the card's octets; Python and TypeScript parse it with a decoder that keeps the nesting
(`json.loads`, `JSON.parse`). Do not replace a card a strict decoder refuses with `null`: a
`null` card passes `counts_integral`, while the 129-level card must fail it. Then the request
token `derivation` (always given), and, where
the case needs them, `policy`, `as_of` and `deals`, as in `../standard-history-v0/README.md`.
`expected` is either the six properties with `standard` and the `fails` list, or `error: true`:
the check refuses the input before reporting (Python `ValueError`; Go an error from decoding
the inputs into its types or from `CheckAs`; TypeScript `StandardHistoryInputError`).

## Derivation

`python/scripts/generate_standard_history_reader_vectors.py` writes every expectation by hand.
Its base cards are standard-history-v0 cards built by that set's generator. Run by
`python/tests/test_standard_history_reader_vectors.py`, `go/standardhistory`
(`reader_vectors_test.go`) and `ts/test/standard-history-reader.test.ts`. Rust has no
standard_history check, so `scripts/run_vectors.py` reports it SKIP.

`manifest.json` lists the file with its SHA-256 and case count; `SHA256SUMS` lists every file
in this directory.
