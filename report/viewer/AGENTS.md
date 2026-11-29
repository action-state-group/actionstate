# Working in capsule-viewer

## Before you push

Before every push: `scripts/ci-local.sh` (its target is under 10 min on an
Apple-silicon Mac; measured times are on #466). It needs Google Chrome or
Chromium, network access to github.com for the pinned agent-action-capsule
revisions, and npm's registry for Node 22 and 24. It runs every job pull
requests run, the whole `ts/` check on Node 22 and 24 included, and nothing
main or the nightly run checks is left out, so `scripts/ci-local.sh --full` is
the same command. The nightly `.github/workflows/ts-full.yml` runs the `ts/`
check again against the hosted runner's current Chrome.

## The built page runtime

`go/pageruntime/evidence-graph.iife.js`, its `.sha256` and `pageruntime.go`'s
`Commit` and `TsTree` lines are generated, and a pull request does not commit
them (capsule-viewer#623): CI builds a runtime from your tree for the Go and
`ts/` tests (`scripts/pageruntime.sh --stage`), and after a merge that changed
`ts/` the push-to-main workflow commits the refresh on its own (see `ci.yml`'s
`pageruntime-refresh`). If your branch still carries them and a rebase conflicts
there, run `scripts/pageruntime.sh --reset`, `git add go/pageruntime`, and
continue the rebase. Run `scripts/pageruntime.sh --stage` only to test locally,
and never commit what it writes. The release refresh in `RELEASING.md` is the
one pull request that commits the runtime.
