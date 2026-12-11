# Agent Action Capsule vectors

Byte copies of files in agent-action-capsule, kept at the same path below
`aac-vectors/`: files under its `vectors/` at their path below `vectors/`.
The table names the agent-action-capsule revision each was copied at and
the revision that last changed it there. Copy a newer version over the file
rather than editing it here, and update its row:
`test/aac-vectors-inventory.test.ts` fails when a file and its row differ
or a file has no row.

| File | Copied at | Last changed | Read by | SHA-256 |
| --- | --- | --- | --- | --- |
| `bundle/composed/vectors.json` | `441ffae` | `8f169a6` | `test/composed-view.test.ts`, the resolution corpus | `b5315778f30c01d6f78bc9926234aa6f249eefac44f5793c7ec35f16650d3c0e` |
| `bundle/producer-key/vectors.json` | `441ffae` | `1dbfadb` | `test/presentation-registry.test.ts`, `test/registry-core.test.ts`, the resolution corpus | `40c3b729071a1d82f1f14b18a9b67143e3164112dacc05d9a4ecc5fb5dd75fc0` |
| `bundle/report-single-record.json` | `60a5b11` | `d8f4a58` | the resolution corpus, `test/presentation-oracle.test.ts` | `5d679543af4b8592f2949690abbb65320c96056faae381cdbb1dd142e05d7e55` |
| `bundle/strict/vectors.json` | `441ffae` | `8f169a6` | the resolution corpus (its producer-selected cases) | `80413be3354d4c1230fe2f72bdfc215e640487b0b8ecd409f731fa5423528fea` |
| `minimum-necessary/bundle-internal-audit/input.json` | `f154515` | `7204edc` | `test/verification-check-lists-browser.test.ts` | `632ffa74d1e724495bebfcc37a39494601866979748670e132e7eb5c7f45e96f` |
| `bundle/fragment/vectors.json` | `b646f94` | `b646f94` | `test/presentation-fragment.test.ts`, Go `emitter`, `js-tests/fragment_codec.test.js`, `tests/test_fragment.py` | `9d8d8fbc54b44794d6bea679bf9697b04cad3d3cfbf81cc5c576a8e954388861` |

`viewer-core-text/` (not in the table) holds the shared display cases, a byte
copy of evidencebook's `testdata/viewer-core-text/` at
`c4877fb2820f84763cfeca1c75a63ece782706b2` (the merge of evidencebook#1567),
with its own `SHA256SUMS`. `scripts/check-vendored-aac.py --evidencebook` holds
it to that revision. It is read by `test/viewer-core-text-vectors.test.ts`,
which also checks every file against those sums.
