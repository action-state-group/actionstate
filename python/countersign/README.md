# capsule-countersign

The countersign extension for capsule-anchor: the witness recomputes, from a withheld evidence bundle
(a bundle with its content withheld, as `capsulectl deal report --withheld` writes it), checks the submitter's
own report does not decide, and returns a signed statement. It is mounted on a capsule-anchor witness through
the `capsule_anchor.extensions` entry-point group (`capsule_countersign.extension:mount`). It moved here from
capsule-anchor (capsule-anchor#188); the protocol and its checks are described in
[COUNTERSIGN.md](COUNTERSIGN.md), and a round trip in
[COUNTERSIGN_ROUNDTRIP_2026-09-17.md](COUNTERSIGN_ROUNDTRIP_2026-09-17.md).

The statements it returns are signed with the witness's own key; install it knowingly
(capsule-anchor `docs/extensions.md`).

It mounts nothing unless both `CAPSULE_ANCHOR_REGISTRATION_POLICY=strict` and
`CAPSULE_ANCHOR_COUNTERSIGN=1` are set.

```bash
pip install capsule-anchor "./python/countersign[dev]"   # capsule-anchor with its extension hook
python -m pytest -q python/countersign/tests
```

Python 3.11 or later (capsule-anchor's floor).
