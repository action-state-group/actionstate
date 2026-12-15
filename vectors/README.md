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

`python3 scripts/check_vector_index.py` recomputes the case count of each `testdata/` set from its
files and checks it against `VECTORS.md`; the `company-specs` job runs it.

## agent-action-capsule's vectors

`aac-vectors` checks out agent-action-capsule at its default branch head, prints the commit and
writes it to the job summary, vendors its Go dependencies, and runs
`python3 scripts/run_vectors.py go` in that checkout. The runner prints PASS, FAIL or SKIP per set
with the case count and exits nonzero when a set fails. A set the Go side has no tests for is SKIP,
never omitted. The sets this repository holds copies of name their source in `VECTORS.md`; this job adds agent-action-capsule's own runner over its own sets, so a change on its side shows here.

To run it locally, `scripts/pre-push.sh` runs the same steps when a change touches `vectors/` or
`testdata/`; it caches the agent-action-capsule clone under `~/.cache/evidencebook-aac-vectors`.

## One set changes, a required check goes red

Every job that reads a shared set is in its workflow's aggregate (`CI result`, `Rust result`,
`engine result`, `skills result`), and `.github/scripts/ci-scripts_test.sh` fails when a job is added
that is not. The demonstration pull requests on evidencebook#1295 show it: one changes a single shared vector, one breaks only the engine's `pack-sources`; each turns its required check red and is closed unmerged.
