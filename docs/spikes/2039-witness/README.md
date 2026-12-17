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
DPS_SERVICE_DIR="<dps checkout>/interop/registration-vectors/service" AAC_PYTHON_DIR="<AAC checkout>/python" \
  python -m pytest -q test_verifier.py test_admission.py
```

- `verifier.py`: a verifier for COSE Receipts of an RFC 9162 log, written from RFC 9162 section 2.1.3.2,
  RFC 9942/9052 and AAC interop-profile-v2 section 6.2.2 (encoding rule, header form, strict Ed25519). It
  imports nothing from AAC or scitt-cose. `public=True` adds the 13.2 header restrictions.
- `test_verifier.py`: every leaf of trees of 1, 2, 3, 5 and 7 leaves; sixteen named mutants (wrong entry,
  wrong key, altered, short or too long path, `crit`, extra or text labels, wrong `vds`, `vds` true, `kid` or
  CWT_Claims of the wrong type, an integer below -2^63, a proof that is not an array, extra unprotected label,
  trailing octet); separate tests for a non-shortest array head, a high-S signature, small-order and
  non-canonical points, an iat outside its range, ES256 as NOT_CHECKED and a receipt over 64 KiB; AAC's own stamp receipts (`vectors/ucp-extension/proofs`) pass under AAC's leaf rule
  and fail under the service's; and, with `AAC_PYTHON_DIR`, a differential test against AAC's
  `check_anchor_receipt` over 3000 random byte mutations of AAC's receipt and the named mutants (same
  status for each); the high-S, small-order, iat and large-header cases are tested on this verifier alone.
- `statement.py`, `test_admission.py`: the W1 statement (payload only the 32-octet digest of the checkpoint of
  AAC's test deal record) accepted by the service's own `policy.py` with our test issuer as the only anchor,
  and refused without it.
- `cross_check.py`: a one-off run of AAC's `stamp_result` (13.2) and scitt-cose's `verify_receipt` over the
  recorded receipts; its output is quoted below.

## What the recorded receipts of ts.isoluce.net show (read-only GETs, 2026-12-17)

Scope: these hold for the two recorded receipts and the leaf rule the service publishes. The header of a receipt
for a new statement is what the live step would have answered.

The two receipts are for an already-registered entry (the peer statement of scitt-cose
`tests/fixtures/rfc9864_peer`); they say nothing about our own statement.

| Check | Result |
|---|---|
| Receipt verifies under the service's key (`/jwks`), leaf = SHA-256(0x00 \|\| statement bytes) (the service's rule, `transparency-configuration` `leaf_definition`) | PASS, both receipts |
| Same receipt, leaf = SHA-256(0x00 \|\| 32-octet digest) (AAC 6.2.2, "The entry") | FAIL: the root differs, so no digest-only entry can be a leaf of this log |
| AAC public-file header restrictions (13.2) (own verifier, `public=True`) | FAIL, two separate breaks: `kid` is 43 octets of base64url text, not the 32 raw key octets; CWT_Claims carry `iss` and `sub` beside `iat` |

So the recorded receipts of this service are not stamps AAC 13.2 accepts, for two reasons that are
independent of each other: what the leaf covers (the whole registered statement) and the receipt's protected
header. The private labels -65537/-65538 of the default receipt are a third difference; the recorded
receipts are the `?signed-size=0` form and the 2026-11-08 form, without them.

`cross_check.py` (AAC at `9964193`, scitt-cose `373e2a1`) printed:

```
AAC's own stamp: verified (witness-a, witnessed at 1796472030); log signature not attributed; receipt 0 witness-a verified at 1796472030
verdict-record.receipt.cbor | AAC stamp_result: does not verify; ...; receipt 0 does not verify (kid is not a key identifier)
verdict-record.receipt.cbor | scitt-cose, leaf = statement bytes: ok = True None
live-entry-signed-size-0.receipt.cbor | AAC stamp_result: does not verify; ...; receipt 0 does not verify (kid is not a key identifier)
live-entry-signed-size-0.receipt.cbor | scitt-cose, leaf = statement bytes: ok = True None
```

AAC's checker stops at the header, so it reports the `kid` and never reaches the leaf; the two causes are
separated by `verifier.py`.

Not shown: that our own statement, registered live, would get such a receipt. The service registers the
statement bytes (RFC 9943), so a digest-only payload changes the payload, not the leaf rule.

## Continuity guarantees of the service (cited, 2026-12-17)

- What the operator states: `transparency-configuration` (`vectors/`) says RFC9162_SHA256, signed `/checkpoint`,
  "demonstration log; no witness, no gossip; checkpoints anchored by OpenTimestamps out of band". The
  operator's `READERS-AND-WITNESSES.md` lines 29-38 lists two observers: its own hourly sampler (`temoin/`,
  "Independent of the log's operator? No") and OpenTimestamps proofs of checkpoints (time only, nothing about
  what a head holds), and says "No independent watcher is listed on this page yet."
- What the sampler checks (`temoin/README.md` lines 10-24, `temoin/temoin.py` lines 268-278): the signed head's
  signature under a pinned key and, when the log grew, the RFC 9162 consistency proof from the head it recorded
  before. It fails on a fork or a shrunk log, and it does not protect against a different view served to
  other readers (`temoin/README.md` "Ce qu'il ne fait pas"). That is continuity of the service's own log, seen
  by its operator.
- What registration checks: `/entries` takes a Signed Statement and checks the issuer's signature and header
  (`interop/registration-vectors/service/scitt/policy.py` lines 62-120). It takes no checkpoint of ours and
  checks no continuity between successive checkpoints of our log. A statement whose payload is our checkpoint
  digest is, to this service, a payload. Continuity of a merchant's checkpoints is therefore not something this
  service guarantees; a witness that does check it is another kind of service (capsule-anchor
  `packages/capsule_anchor/anchoring/service.py` lines 2117-2144 refuses a checkpoint that does not extend its
  last accepted one, and grades it "witnessed" only with a bridging proof).

## Which W2 follows (on the offline evidence)

W2 is not "our SCRAPI transport and continuity policy" alone. The leaf rule is established by the service's
published `leaf_definition`: the leaf covers the whole registered statement, so a receipt from this service can
never show a 32-octet digest as its leaf, and no client-side adapter can change that. A W2 that makes this
service's receipts verify as stamps is therefore a change on the service side (a leaf over the digest), that is
a PR into the service's repository, or a change to AAC's stamp rule, which is not ours to decide here. The
header differences (text `kid`, extra CWT_Claims) are shown only for the two recorded receipts; if a receipt for
a new statement has the same header form, the service side would also need a public-form receipt, and a live
run is what would show that. Our own SCRAPI transport and a continuity policy are needed in any case, because
this service checks no continuity of our checkpoints.

## What a live run would add

That the service accepts a digest-only payload under an enrolled issuer and returns a receipt for it; whether
the receipt for a new statement has the same header form as the recorded ones (which are for an entry already
registered); and the real latency and rate limits of registration. It could not change the leaf rule, which
is the service's published one.
