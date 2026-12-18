# capsule-evidencebook-deal

The x-deal-v0 and x-deal-v1 deal record profiles over
[`capsule-evidencebook`](../../python/README.md), byte for byte with Go's `dealprofile` and
`dealprofile/xdealv1` and the Rust crate `evidencebook-deal`. They are a separate
distribution so the core book installs without them or their dependencies
(`jsonschema`, `idna`).

## Development

```bash
python -m venv .venv && .venv/bin/pip install -e "../../python" -e ".[test]"
.venv/bin/python -m pytest -q
```

## x-deal-v0

`evidencebook_deal` is the x-deal-v0 deal record profile, at byte parity with Go's
`dealprofile` (see `../go/dealprofile/x-deal-v0/PROFILE.md`): counterparty fingerprints, a record's
payload and digest (`encode`, `check`), the sealed report and step members, and the
`standard_history/1` deal entry (`standard_history_deal`) that
`evidencebook.standard_history.derive_card` counts.

```python
import evidencebook_deal as deal

payload, digest = deal.encode(record_json, local_values)  # raises deal.StageError
key = deal.deal_key(store_secret, deal_id)
fp = deal.fingerprint(key, "domain", "https://www.Example.com/")
```

It holds no deal logic and seals nothing: it returns bytes and plain Capsule members, and the
producer seals them with its own key.

## x-deal-v1

`evidencebook_deal.v1` is the x-deal-v1 deal record profile, at byte parity with Go's
`dealprofile/xdealv1` (see `../go/dealprofile/x-deal-v1/PROFILE.md`): a record's strict reading
(`decode`, which refuses text Go's types would not write back), its checks (`check`,
`check_sealed`, and `check_agreement`, `check_dispute` and `check_ruling`, which read one record
against another), its payload and digest (`encode`, `digest`, `rows_digest`), where it is sealed
(`placement_of`), when a deal has started (`start`, `start_from_books`), the deal book's status
value (`build_status`, `resolve_row`) and a copy of the report built from books (`build_report`).
The holder's `ReceiveProfile` is the shelf's receive profile for x-deal-v1 records
(`ReceiveConfig(profile=...)`): it reads and admits records and proofs, answers whether a
counterparty's record is answered, and gates the holder's own acts (`can_act`, `gate_act`).
`verify_report` checks a sealed report against its deal's first record, as Go's `VerifyReport`.
The profile's `after_receive` names each counted ruling the holder's book does not name yet (`name_rulings`), as a receiving library must (PROFILE §5).
`StatusProvider` is the shelf's status provider for v1 deal books: `CadenceConfig(status=...)` stamps each book's status value, and `StatusProvider.report` computes a copy of the v1 report from what the shelf holds.

```python
from evidencebook_deal import v1

payload, digest = v1.encode(record_json)  # raises v1.StageError
v1.check_agreement(agreement_json, offer_json, held_acceptor_agreement_id)
```

A record is read as Go's `encoding/json` reads it into the profile's types, through a table of
those types that `dealprofile/xdealv1`'s `TestTypesTable` writes by reflection. The CI
differential check (`test/interop/deal-v1`) compares it with Go on random records.
