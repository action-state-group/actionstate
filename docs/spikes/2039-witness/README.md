# W1 witness spike (evidencebook#2039)

Question (design note `docs/design/2011-ard-ucp-ap2.md` section 4, item 1): does ts.isoluce.net return, for
the checkpoint digest of a test record's log, a receipt that is a stamp AAC `docs/interop/ucp-extension.md`
section 13.2 accepts, and what does the service guarantee about checkpoint continuity? The answer decides
W2 (#2040).

**Status: offline half done; the live step is NOT RUN.** The live step (submit one Signed Statement, verify
the receipt) needs a test endpoint and an issuer key the service admits. Reason it was not run: the hosted log
refuses unknown issuers (`interop/registration-vectors/README.md` lines 74-83 of dps-scitt-decision-layer,
commit `c2323c0`); the service's code is not published (the same README, line 60: the HTTP interface, log
store and Merkle tree "are not in this repository"), so no local instance exists; and Ethan declined, on
2026-12-17, to ask the operator for a test endpoint. Nothing was POSTed to any log.

## What was run

Pinned: AAC `9964193cd73773c709a6353ee01f4d5cf8ba7e37`; dps-scitt-decision-layer `c2323c0dc49b904f12c22a8e7acc524d8512b9de`.
Python with `cbor2`, `cryptography` and `pytest`:

```sh
cd docs/spikes/2039-witness
DPS_SERVICE_DIR=<dps checkout>/interop/registration-vectors/service python -m pytest -q test_verifier.py test_admission.py
```

- `verifier.py`: a verifier for COSE Receipts of an RFC 9162 log, written from RFC 9162 section 2.1.3.2,
  RFC 9942/9052 and AAC interop-profile-v2 section 6.2.2 (encoding rule, header form, strict Ed25519). It
  imports nothing from AAC or scitt-cose. `public=True` adds the 13.2 header restrictions.
- `test_verifier.py` (28 tests): every leaf of trees of 1, 2, 3, 5 and 7 leaves; twelve mutants (wrong entry,
  wrong key, altered or short path, `crit`, extra labels, wrong `vds`, wrong `alg`, trailing octet,
  non-shortest head, high-S signature); AAC's own stamp receipts (`vectors/ucp-extension/proofs`) pass under
  AAC's leaf rule and fail under the service's.
- `statement.py`, `test_admission.py`: the W1 statement (payload only the 32-octet digest) accepted by the
  service's own `policy.py` with our test issuer as the only anchor, and refused without it.

## What the recorded receipts of ts.isoluce.net show (read-only GETs, 2026-12-17)

The two receipts are for an already-registered entry (the peer statement of scitt-cose
`tests/fixtures/rfc9864_peer`); they say nothing about our own statement.

| Check | Result |
|---|---|
| Receipt verifies under the service's key (`/jwks`), leaf = SHA-256(0x00 \|\| statement bytes) (the service's rule, `transparency-configuration` `leaf_definition`) | PASS, both receipts |
| Same receipt, leaf = SHA-256(0x00 \|\| 32-octet digest) (AAC 6.2.2, "The entry") | FAIL: the root differs, so no digest-only entry can be a leaf of this log |
| AAC public-file header restrictions (13.2) | FAIL, two separate breaks: `kid` is 43 octets of base64url text, not the 32 raw key octets; CWT_Claims carry `iss` and `sub` beside `iat` |

So as served today a receipt of this service is not a stamp AAC 13.2 accepts, for two reasons that are
independent of each other: what the leaf covers (the whole registered statement) and the receipt's protected
header. The private labels -65537/-65538 of the default receipt are a third difference; the recorded
receipts are the `?signed-size=0` form and the 2026-11-08 form, without them.

Not shown: that our own statement, registered live, would get such a receipt. The service registers the
statement bytes (RFC 9943), so a digest-only payload changes the payload, not the leaf rule.

## Continuity guarantees of the service (cited, 2026-12-17)

- The service is a log of Signed Statements. `transparency-configuration` (`vectors/`) says RFC9162_SHA256,
  signed `/checkpoint`, "demonstration log; no witness, no gossip; checkpoints anchored by OpenTimestamps out of
  band". Its repository's `READERS-AND-WITNESSES.md` lines 29-38 lists two observers, both of which only
  watch: the operator's own hourly sampler (not independent of the operator) and OpenTimestamps proofs of
  checkpoints (time only), and says "No independent watcher is listed on this page yet."
- The service's append-only property concerns its own log. Registration (`/entries`) takes a statement and
  checks the issuer's signature (`policy.py`); it takes no checkpoint of ours, so it checks no continuity
  between successive checkpoints of our log. Continuity of a merchant's checkpoints is therefore not something
  this service guarantees. The `/checkpoints` path of capsule-anchor's service does check the previous accepted
  checkpoint, but that is the other witness, not this one.

## Which W2 follows (on the offline evidence)

W2 is not "our SCRAPI transport and continuity policy" alone. Two properties of the receipts the service serves
differ from AAC 13.2 and no client-side adapter can change either: the leaf covers the whole registered
statement (the service's published `leaf_definition`), so a receipt can never show a 32-octet digest as a leaf;
and the receipt header carries a text `kid` and extra CWT_Claims. A W2 that makes this service's receipts
verify as stamps is therefore a change on the service side (a leaf over the digest, a public-form receipt),
that is a PR into the service's repository, or a change to AAC's stamp rule, which is not ours to decide here.
Our own SCRAPI transport and a continuity policy are needed in any case, because this service checks no
continuity of our checkpoints.

## What a live run would add

That the service accepts a digest-only payload under an enrolled issuer and returns a receipt for it; whether
the live receipt differs from the recorded ones in header form (the recorded ones are for an entry already
registered); and the real latency and rate limits of registration. It could not change the two differences
above, which come from the service's published leaf rule and from header forms of receipts it already serves.
