# Vendored schemas

These files are copies of schemas that another project owns. They are not
defined here. A change to an owning schema is drift that must be re-vendored
here, never re-derived by hand.

## `evidence-result-v0.json`

- **Owner:** agent-action-capsule, `schemas/evidence-result-v0.json` (spec:
  `spec/evidence-result-v0.md`)
- **Copied from commit:** `f83c10c4a5a37fd076c6c6b6e93b528643cc9135` (agent-action-capsule
  `main` head, 2026-12-15, refreshed for evidencebook#1944: applicability, `applicability_as_of`,
  calibration, dataset, reason, subject bundle and requirements-covered members, and evidence
  required on every claim).
- **Copied on:** 2026-12-15
- **sha256:** `45f64c073b20dca3af35bc7ca38bca19dcf28d1780b939a2279536f7babb3c4e`
  (pinned by `tests/test_report_result_extension_slot.py`)
- **Form:** byte-for-byte; the file carries no local additions. Check with
  `git -C <agent-action-capsule checkout> cat-file blob f83c10c4a5a37fd076c6c6b6e93b528643cc9135:schemas/evidence-result-v0.json | cmp - capsule_engine/schemas/vendor/evidence-result-v0.json`.
- **Why it is vendored:** the agent-action-capsule release this repository pins
  does not ship the schema as an importable resource. Drop this copy and import
  the schema from agent-action-capsule once it does (see
  `capsule_engine/report/result.py`'s module docstring).

## `epistemic-types.json`

A transcription of the closed `epistemic_type` value set owned by the
Internet-Draft `draft-mih-agent-evidence-layer-00`, section 4.1 "Epistemic
Type", posted to the IETF datatracker as revision 00
(<https://datatracker.ietf.org/doc/draft-mih-agent-evidence-layer/>). Until
IANA creates its registry, the interim registry is agent-action-capsule
`spec/REGISTRY.md` section 17. Its provenance is recorded inside the file (the
`$comment` and `source` fields), because no machine-readable copy exists
upstream to copy byte-for-byte.

## `external-check-input-v0.json` and `external-check-result-v0.json`

- **Input, source:** `deal/go/dealprofile/x-deal-v0/external-check-input-v0.schema.json` in this
  repository, the deal profile's own schema (`capsulectl deal` builds what it describes).
  `deal/go/dealprofile/external_check_input_test.go` compares this copy with it, byte for byte:
  after a change there, copy the file over and move the sha256 below and in
  `tests/test_engine_plugin.py`.
- **Result, owner:** capsule-cli, `skills/deal/profile/external-check-result-v0.schema.json`
  (byte-identical to the copy capsulectl embeds,
  `plugins/internal/plugin/assets/external-check-result-v0.schema.json`), copied from the
  `v0.1.0-rc22` release, commit `e66369627c41ff54a8318b39b7d835c16181beba`, on 2026-10-23.
- **sha256:** input `68b07a8f906a7154f86a5dcf77ae2bb5fada41e2f07d8bf794cb8098b9afc053`, result
  `61e5ffe59b2abc8390e69228c7d7e5ba86562c6550a59008c15fb3990a24dd4d` (pinned by
  `tests/test_engine_plugin.py`)
- **Form:** the files are byte-for-byte, with no local additions. The checker applies the input
  schema in memory without any `additionalProperties: false` (below), so it does not behave
  exactly as shipped there.
- **Why it is vendored:** `capsulectl engine check` (`capsule_engine/rulesets/`) validates what it
  reads and what it prints against them. A finding carries only the members the result schema
  lists, because capsulectl refuses any other. Re-vendor the result schema from a capsulectl
  release that ships capsule-cli#257 to print `limit_source` and `profile_digest`. That is a
  breaking change for capsulectl releases before it, which refuse both, so it ships in an
  engine release that says so.
  The input schema is applied with every `additionalProperties: false`
  dropped: a member a later capsulectl adds, at the top or inside, is no reason to refuse.
