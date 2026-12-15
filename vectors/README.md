# Vectors

Conformance vectors this repository holds or runs, and the CI job that runs each. A vector set is a
directory of inputs and expected results that more than one implementation reads; a change to one
must turn a required check red (evidencebook#1295).

| Set | Where | Read by | Required check that runs it |
|---|---|---|---|
| Engine admission, guard and referee vectors | `vectors/engine/` | the engine's Python, Go and Rust (`engine/`) | `engine result` (`engine.yml`: `vectors`, `go`, `rust`, `packs`, `pack-sources`) |
| Skills fixtures | `vectors/skills/` | the skills tests (`compiler/tests`, `judge/tests`) | `skills result` (`skills.yml`) |
| The root module's sets | `testdata/` (`VECTORS.md`) | Go, Rust and Python | `CI result` (`ci.yml`: `shelf-interlock`, `row-status-diff`, `deal-v1-diff`, `subject-diff`, `company-specs`), `Rust result` |
| agent-action-capsule's sets | agent-action-capsule (not copied here) | its own runner, `scripts/run_vectors.py` | `CI result` (`ci.yml`: `aac-vectors`) |

`python3 scripts/check_vector_index.py` recomputes the case count of the 18 company-side `testdata/`
sets it lists (489 cases) from their files and checks them against `VECTORS.md`; the `company-specs` job
runs it. The other `testdata/` sets (shelf, row-status, subject, x-deal-v1) have their own jobs, named above.

## agent-action-capsule's vectors

`aac-vectors` checks out agent-action-capsule at its default branch head, prints the commit and
writes it to the job summary, vendors its Go dependencies, and runs
`python3 scripts/run_vectors.py go` in that checkout. The runner prints PASS, FAIL or SKIP per set
with the case count and exits nonzero when a set fails. A set the Go side has no tests for is SKIP,
never omitted. The sets this repository holds copies of name their source in `VECTORS.md`; this job adds agent-action-capsule's own runner over its own sets, so a change on its side shows here.

To run it locally, `scripts/pre-push.sh` runs the same steps when a change touches `testdata/` or `ci.yml`, in a fresh
shallow clone of agent-action-capsule each time. A change confined to `vectors/engine/` selects no
`ci.yml` job on a pull request, so it does not run this one; `engine.yml` holds those vectors.

## One set changes, a required check goes red

Every job that reads a shared set is in its workflow's aggregate (`CI result`, `Rust result`,
`engine result`, `skills result`), and `.github/scripts/ci-scripts_test.sh` fails when a job is added
that is not. The demonstration pull requests on evidencebook#1295 show it: one changes a single shared vector, one breaks only the engine's `pack-sources`; each turns its required check red and is closed unmerged.
