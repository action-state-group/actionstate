- `report/viewer/go`: on a fresh clone, `go test ./emitter` skips, rather than fails, the comparisons with TypeScript's goldens that differ
  while the committed page runtime is older than `ts/`, and names `scripts/pageruntime.sh --stage` (actionstate#3310).
  CI builds the runtime first and still fails on any difference.
- `report/viewer/RELEASING.md` is gone: the viewer's release rules are in `RELEASING.md`, "The viewer's packages"
  (actionstate#3316).
