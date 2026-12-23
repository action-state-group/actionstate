<!-- SPDX-License-Identifier: Apache-2.0 -->
# Releasing

The viewer is released with the rest of the company packages by the one company release in
[RELEASING.md](../../RELEASING.md) (evidencebook#1628): Release · Prepare with `company`, merge, and a maintainer
pushes `actionstate/v<V>`. This file keeps what is specific to the viewer's two packages:

- the TypeScript package `@action-state-group/capsule-viewer` (`ts/`), tagged `report/viewer/ts/v<V>` and published by
  [`publish-ts.yml`](../../.github/workflows/publish-ts.yml) (environment `npm`);
- the Go module `github.com/action-state-group/actionstate/report/viewer/go` (`go/`), tagged
  `report/viewer/go/v<V>` by the company release's phase 5.

A viewer release `V` is both, on the commit that ships the page runtime built from the same `ts/`. The runtime states `V`
as its viewer version, so the version a report page names is the release's. The design is that the Go module's runtime is the same
bytes as the npm package's (publish-ts builds with the recorded commit as its pin). The old standalone flow (Release · Prepare, Release · Tag, Release · Go in the
capsule-viewer repository, and the `ts/v*` and `go/v*` tags) is closed: those workflows under
`report/viewer/.github/workflows/` do not run here.

## What a viewer release needs

1. **The version stamp.** `viewerVersion` in [`ts/src/viewer-build.ts`](ts/src/viewer-build.ts) equals
   `ts/package.json`'s version (`npm run check` fails until it does), and the receipt goldens that embed it are
   regenerated (`npm run goldens:pages`, and `UPDATE_GOLDENS=1 npx vitest run test/receipt-deal-v1-text.test.ts`). A
   dependency bump of `@action-state-group/agent-action-capsule` or `@action-state-group/cll` sets `verifierVersion` or
   `cllVersion` there the same way. The [CHANGELOG](CHANGELOG.md) entry comes from a `changelog.d` fragment.
2. **The page runtime, once per release.** On a clean checkout, from this directory, run
   `CAPSULE_VIEWER_RELEASE=<version> scripts/pageruntime.sh --write` and commit the refreshed `go/pageruntime` and
   `go/emitter/runtime-style-hashes.txt`. The build refuses a value that is not `ts/package.json`'s version, and this is
   the only refresh of the release: nothing refreshes after other merges. If the refresh ships a name listed in
   `NOT_YET_SHIPPED` in `ts/test/emitter-iife.test.ts`, drop it there in the same pull request: the runtime's contract
   test fails until you do.
3. **The check.** [`scripts/go-release-check.sh`](scripts/go-release-check.sh) `<version>` on the commit to tag
   (`--dry-run` on a release branch before it is on `main`). The company release's phase 1 (`viewer-check`) runs it,
   with `--dry-run` for a manual or pull-request run, and approval waits for it.
4. **Publish.** `publish-ts.yml` builds the package with a page runtime staged from the tag's own `ts/`
   (`pageruntime.sh --stage`), states the release to the build (`CAPSULE_VIEWER_RELEASE` from `package.json`'s
   version), compares a version npm already has with the rebuild (the same files skip the upload, different files are
   refused), runs the same `npm run check` as CI including a packed-consumer
   import, and uploads through OIDC trusted publishing. It builds with the page runtime's recorded commit as its pin
   (`go-release-check.sh --print-pin`, as `CAPSULE_VIEWER_PIN_COMMIT`), so the npm bundle and the Go module carry the
   same runtime bytes, and it refuses a `ts/` tree the record was not built from. The Go module is a tag: the company release pushes it in phase 5 and
   fetches it through the proxy.

If a publish fails after the tag exists, [RELEASING.md](../../RELEASING.md) ("If a run stops") says what to re-run. A
defect in the code or the workflow needs a new version: a re-run uses the tagged commit again.

## Go

The company release pushes `report/viewer/go/v<version>` on a `main` commit whose CI passed, after
[`scripts/go-release-check.sh`](scripts/go-release-check.sh) `<version>` passes on it (phase 1's `viewer-check` runs it; on a
dry run `--dry-run` skips the check that the commit is on `main`). The version is fetchable as soon
as the tag exists, so a bad release can only be withdrawn with a `retract` directive in a later version. The check
(content, not a tag: no `ts/v<version>` tag is read) refuses the commit unless it is on
`origin/main` (`--dry-run` skips this on a prepared branch), `pageruntime.TsTree` is
HEAD's `ts/` tree, `pageruntime.Release` and the runtime's `viewerVersion` are
`<version>`, `scripts/pageruntime.sh --release` rebuilds the runtime from HEAD's `ts/`
byte for byte, and the module's vet and tests pass.

The runtime's build provenance is attested by the company release (`release.yml`), whose signer identity is
`action-state-group/actionstate` with `.github/workflows/release.yml`.

If the check or the release refuses a Go tag after it exists, the module version still exists. Release the next
version as a full viewer release, with a `retract` of the refused version in `go/go.mod`.

The module ships the page runtime as built (`go/pageruntime`). Pull requests
do not commit it (#623): CI builds one from a pull request's tree for its
tests (`scripts/pageruntime.sh --stage`), so parallel `ts/` pull requests do not
conflict on it. `main` is not refreshed after a merge: the committed runtime is
refreshed once per release, by the release flow (asg-agent-team-ethan#1553), and
between releases it is older than `ts/`. `scripts/pageruntime.sh` (the plain check
CI runs on `main`) still passes then: when `pageruntime.Commit` is no longer an
ancestor (a squash dropped it), it rebuilds at the newest commit whose `ts/` tree
is `pageruntime.TsTree` and compares byte for byte. `scripts/pageruntime.sh
--release` is the release check (`scripts/go-release-check.sh` runs it): the
record must be for HEAD's `ts/` and the runtime must be the build of HEAD stating
the recorded `Commit`. `scripts/go-release-check.sh --print-pin` prints that
`Commit` for the npm build (`CAPSULE_VIEWER_PIN_COMMIT`). The page says "plus unreleased
changes" unless the release flow states the release: it builds with
`CAPSULE_VIEWER_RELEASE=<version>` (refused when it is not `ts/package.json`'s
version; `pageruntime.go`'s `Release` records it, every later rebuild reuses it,
and `go-release-check.sh` requires it to be the released version). The tag
`report/viewer/ts/v<version>` (and the old `ts/v<version>`) still states a release for builds already published under it.

## Pinning a viewer release

Go consumers pin `report/viewer/go v<version>` (the module
`github.com/action-state-group/actionstate/report/viewer/go`); npm consumers pin `<version>` of
`@action-state-group/capsule-viewer`. Both carry the same page runtime. capsulectl embeds the runtime through
`report/go`, which is part of the same company release, so the viewer's version is whatever the company release's
commit holds. The Go checksum database fixes the module's hash for the tag, and passing `pageruntime.IIFE` with
`pageruntime.SHA256` as the emitter's `CoreRuntimeSHA256` makes the emitter re-check the runtime against its digest on
every page it builds.
