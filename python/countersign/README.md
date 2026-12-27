# actionstate-countersign

The countersign extension for capsule-anchor. Given an evidence bundle with its content withheld, such as
`capsulectl deal report --withheld` writes, the witness runs its own checks instead of relying on the submitter's
report, and returns a signed statement of each result. The statement does not say that everything was recorded,
or that the outcome was correct.

Its statements are signed with the witness's own key, so install it only on a witness that should countersign
([capsule-anchor `docs/extensions.md`](https://github.com/action-state-group/capsule-anchor/blob/main/docs/extensions.md)).

It is mounted on a capsule-anchor witness through the `capsule_anchor.extensions` entry-point group
(`actionstate_countersign.extension:mount`). It moved here from capsule-anchor (capsule-anchor#188); the protocol and
its checks are described in [COUNTERSIGN.md](COUNTERSIGN.md), and a round trip in
[COUNTERSIGN_ROUNDTRIP_2026-09-17.md](COUNTERSIGN_ROUNDTRIP_2026-09-17.md).

It mounts nothing unless both `CAPSULE_ANCHOR_REGISTRATION_POLICY=strict` and
`CAPSULE_ANCHOR_COUNTERSIGN=1` are set.

```bash
pip install "capsule-anchor @ git+https://github.com/action-state-group/capsule-anchor@2f98310bc3c11795ffcad516890991bc5adec914" "./python/countersign[dev]"
python -m pytest -q python/countersign/tests
```

Python 3.11 or later (capsule-anchor's floor).
