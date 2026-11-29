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
`ts/` the refresh is a by-hand pull request (`scripts/pageruntime.sh --write`
on a clean main; `ci.yml`'s `pageruntime-refresh` job would commit it on its
own, but it is off, because GitHub rejects its push to main: #623). If your branch still carries them and a rebase conflicts
there, run `scripts/pageruntime.sh --reset`, `git add go/pageruntime`, and
continue the rebase. Run `scripts/pageruntime.sh --stage` only to test locally,
and never commit what it writes. Only a refresh pull request, one that
changes nothing but `go/pageruntime/` (the by-hand refresh above, or the release
refresh in `RELEASING.md`), commits the runtime; a page-code pull request never
does.
