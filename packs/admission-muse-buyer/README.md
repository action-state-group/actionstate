# The Muse buyer admission pack

**As shipped, this pack trusts only placeholder names, so every real counterparty whose deal needs a History card
(tier T1 and up) gets LIMIT at best, never GO.** A micro deal (tier T0) needs no card. The lift for the person's own settled
deals with a merchant that served no card (profile §4.1) does not depend on these names. Before you use the
pack, put your own names in it.

A release from 0.45.0 on ships the compiled pack (`admission-packs-<version>.tar.gz`), with placeholder names in it.
To put yours in without a checkout, take `admission-packs/admission-muse-buyer/pack-definition.json` from that file and copy it
under an id of your own with your names, as
[`engine/go/README.md`](../../engine/go/README.md) shows:
`capsule-engine admission pack --from pack-definition.json --id you/rules/1.0.0 --witness NAME --controller NAME --judge NAME --out pack.json`.
To change anything else and recompile, you need a checkout of this repository, because no release ships the pack source
or the compiler ([#2881](https://github.com/action-state-group/actionstate/issues/2881)). In the checkout:

1. In `pack-source.yaml`, under `trust_roots`, replace `placeholder-witness` with the witness names you accept,
   `placeholder-controller` with the controllers you accept and `placeholder-judge` with your judges.
2. Recompile in place (the compiler writes only inside the repository; it needs `capsule-engine` on `PATH`):
   `python compiler/pack_compile.py compile packs/admission-muse-buyer/pack-source.yaml --out packs/admission-muse-buyer/compiled`
3. Evaluate with the new `compiled/pack-definition.json`. Its digest is new, so a `--digest` pin of the shipped
   pack no longer matches.

The numbers (ceilings, thresholds, windows, budget) are placeholders too. The rows are described in
[`docs/skills/admission-pack-profile-v0.md`](../../docs/skills/admission-pack-profile-v0.md).
