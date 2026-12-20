# capsule-viewer's x-deal-v0 verify-report fixtures

Copied byte for byte from capsule-viewer `tests/testdata/deal-v0-report/` at
24e3088e8e0b75e90c39b49f2c11083a3a8ba7cd (capsule-viewer#449, CV3b; refreshed by capsule-viewer#1547 for capsulectl v0.1.15), the
field contract capsulectl's `deal verify --bundle` output is held to
(`TestV0VerifyCountersignMatchesTheViewerContract`). Refresh them from the
capsule-viewer commit `capsulectl/go.mod` pins when the contract changes.

- `countersigned-keep.bundle.json`: a keep copy carrying three countersign/v1
  entries signed by TEST-ONLY keys.
- `countersigned-keep.verify.json`: its report, with the `countersign` member
  the page reads (the `22…` key trusted as the producer's).
- `countersigners.json`: the countersigner directory, which lists the `11…` key.
