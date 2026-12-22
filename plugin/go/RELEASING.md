# Releasing capsulectl: the core and the book, deal and actionstate plugins

A release is a pushed `capsulectl/vX.Y.Z` tag (Go's tag form for this nested
module). It is the one capsulectl release a person installs
(evidencebook#895 item 4). It carries the `capsulectl` core and the launchers
of the module, `capsulectl-book`, `capsulectl-deal` and `capsulectl-actionstate`, at the release's own version, and capsule-cli's `capsulectl-result` and `capsulectl-presentation`: one
tag, one release, one `SHA256SUMS`. The core is capsule-evidence's published build
and the result and presentation launchers are capsule-cli's, each carried unchanged. The launchers stay plugins, which the core
installs; nothing is compiled into the core. (`capsulectl-deal` used to release
from evidencebook-deal, whose `v*` releases stay where they are,
evidencebook#610.) The release is built and published by
[`release.yml`](../../.github/workflows/release.yml)
through [`scripts/release-build.sh`](scripts/release-build.sh), after a
release reviewer approves the run. It follows capsule-cli's release process
([docs/RELEASING.md](https://github.com/action-state-group/capsule-cli/blob/main/docs/RELEASING.md)),
except who approves: the maintainers approve these releases themselves, and
whoever pushed the tag may approve its run (evidencebook#1049). A pushed tag
or a published release never changes. It is not a `release.py` package: those are
tagged by `tag-release.yml`, which publishes a release before its publisher
runs.

## One release, its own version, one core pin

A capsulectl release has its own version, set by this repository's tag. It does
not share the core's number (Steven's ruling u1669, evidencebook#1950). Three
versions are in play:

- `vX.Y.Z`, the capsulectl release: the tag `capsulectl/vX.Y.Z` here, the version
  of `capsulectl-book`, `capsulectl-deal` and `capsulectl-actionstate` and of the
  archives;
- the core's version `$CORE`, capsule-evidence's published `capsulectl/$CORE`
  release that `plugin/go/go.mod` requires;
- capsule-cli's version `$CLI`, the published release that `go.mod` requires for
  `capsulectl-result` and `capsulectl-presentation`.

What must match is the core pin: the plugin embeds the `capsulectl` core it builds
against, and the core's first-party check compares the plugin's `core_version` with
its own version (capsule-cli#326, design note section 4.2). So every launcher in
the release, ours and capsule-cli's, reports exactly `$CORE` as `core_version`. The
release workflow refuses a `go.mod` that requires a core or capsule-cli at anything
but a published release tag (and a `replace` of either), and
[`scripts/release-core-assets.sh`](scripts/release-core-assets.sh) refuses a
launcher whose handshake reports anything else, an absent value included, and
installs each launcher with the core. The release set holds the same pin: a set that
carries `capsule-evidence-capsulectl` names the core's version, and the cut
requires capsulectl's `go.mod` to require it
([docs/RELEASE-SET.md](../../docs/RELEASE-SET.md)).

**A person sees one capsulectl release** (evidencebook#895 item 4): the release
`capsulectl/vX.Y.Z` holds the core and every launcher, one `SHA256SUMS`. Install text
points a person only to it, and says which core and capsule-cli versions its file
names carry. A fix to the plugins ships with the next release.

Nothing in it is rebuilt but our launchers.
[`scripts/release-core-assets.sh`](scripts/release-core-assets.sh) does the following:
- downloads capsule-evidence `capsulectl/$CORE` and capsule-cli `$CLI`, each into a
  folder of its own;
- checks the files it takes against each release's `SHA256SUMS`;
- verifies each binary's attestation with its release's bundle, bound to that
  repository's release workflow (capsule-evidence's `capsulectl-release.yml`,
  capsule-cli's `release.yml`), the tag and the commit `go.mod` resolves;
- runs the core to check its version and commit, checks every launcher's
  `core_version` for this machine, and installs each with the core;
- copies the core's binaries and `capsulectl-$CORE.sigstore.json`, the result and
  presentation binaries and capsule-cli's bundle (as
  `capsulectl-plugins-$CLI.sigstore.json`, so it cannot share a name with the core's
  when the two versions are equal) into the release and adds them to its `SHA256SUMS`.

The release workflow runs it after the plugins' own attestation, which never names
these files. The `capsulectl` CI workflow runs the same script in its dry run against
what `go.mod` requires, so a defect in it shows before a tag is pushed.

The order is: capsule-evidence `capsulectl/$CORE` and capsule-cli `$CLI` published,
then the `go.mod` bump merged, then `capsulectl/vX.Y.Z` tagged. Tag only once both
releases are published, not only tagged. A run refused because one was not published
yet builds nothing; once it is published, the tag's pusher re-runs it. A re-run
cannot recover a tag at the wrong commit. A tag pushed at a commit whose `go.mod`
requires a pseudo-version of either is refused on every run and cannot be moved, so
tag only the merge commit that carries the bump (step 1 below).

A release's sealed deal records name it as their producer,
`capsulectl-deal <version> (<commit>)`, and a shared copy keeps a producer only
in a fixed shape, so the workflow refuses any other version:
`v<n>.<n>.<n>` with at most four digits each, optionally followed by `-rc`,
`-alpha`, `-beta` or `-dev` and up to three digits.

## capsule-engine

The release also carries capsule-engine's command, one binary per platform:
`capsule-engine-vX.Y.Z-{os-arch}`. The name has the release's version; the
code is the `actionstate/engine/go` module version that `plugin/go/go.mod` pins for
its `tool` line, which `go version -m FILE` prints on the binary's `mod` line.
[`scripts/release-build.sh`](scripts/release-build.sh) builds it,
[`scripts/check-engine-assets.sh`](scripts/check-engine-assets.sh) checks it in
the release and in CI's dry run, and it is verified like a launcher: its
`SHA256SUMS` line and the attestation built here (step 4 below).

## The cut

1. Merge a pull request that sets the requirement of capsule-evidence/capsulectl
   to its published release (`$CORE`) in `plugin/go/go.mod`, `deal/go/go.mod` and
   `report/go/go.mod` (the launcher modules of `capsulectl-deal` and `capsulectl-book`;
   since evidencebook#2131 they no longer live under `capsulectl/`), and in
   `internal/plugin/go.mod` and `judge/go/go.mod`, and the requirement of capsule-cli to its
   published release (`$CLI`) in `plugin/go/go.mod` alone (evidencebook#1917 moved
   the code of capsule-cli's deal and judge launchers into `deal/go` and `judge/go`,
   so those modules no longer require capsule-cli).
   [`scripts/check-core-pins.sh`](scripts/check-core-pins.sh) checks that those
   modules agree on `$CORE`; it does not check `$CLI`. It does not check the viewer, whose pin (the pages,
   `github.com/action-state-group/actionstate/report/viewer/go`) is in `deal/go/go.mod` and `report/go/go.mod`:
   both pin the same commit (step 2). The History card module is not
   that pin: it is the vendored copy in
   `report/go/internal/book/assets/standard-history`, which
   [`scripts/release-build.sh`](scripts/release-build.sh) copies as it is, so when
   the viewer pin is bumped, compare its `standard-history-module-vX.Y.Z.tar.gz`
   sha256 with `SOURCE.txt` there and refresh the files if it differs.
   The same pull request replaces the release-specific paragraph of the notes text
   in [`release.yml`](../../.github/workflows/release.yml) (`notes`, after the first
   sentence): the one that starts `New since vPREV:`, where `vPREV` is the last
   `capsulectl/v*` release. It says what a reader of the new release gains, in plain
   words (the viewer version, what the pages now do, and for someone coming from
   the release before `vPREV` the core and capsule-cli versions), and is written with
   Sherlock. `notes` is a double-quoted shell string: use single quotes inside it,
   no backticks or double quotes, and write a dollar amount as `\$10`. Without this step the next release repeats
   the previous one's lines.
2. Tag that merge commit with the release's own version. At that commit,
   `go -C plugin/go list -m -f '{{.Version}}' github.com/action-state-group/capsule-evidence/capsulectl github.com/action-state-group/capsule-cli`
   prints two release tags and never a pseudo-version (`$CLI` is required there
   alone), and
   `go -C deal/go list -m -f '{{.Version}}' github.com/action-state-group/actionstate/report/viewer/go`
   and the same in `report/go` print the same version. It is a pseudo-version, whose last
   12 characters are a commit of this repository that `git merge-base --is-ancestor`
   finds in the release commit. The pages embed the
   script committed in `report/viewer/go/pageruntime`, which is refreshed after the source it is
   built from, so pin a commit whose `pageruntime.go` `Commit` contains every change to
   `report/viewer/ts` the notes promise. That holds for a viewer release (a `report/viewer/ts/v*`
   tag) too: its own commit can still carry the previous script, so pin the refresh that follows it
   and name that release in the notes; with no such release the notes name none. The files in
   `report/go/internal/book/assets/standard-history` are the ones in
   `report/viewer/src/capsule_viewer` at the pinned commit (the script, the style sheets and the wording):
   `git tag -a capsulectl/vX.Y.Z <commit> -m "capsulectl vX.Y.Z" &&
   git push origin capsulectl/vX.Y.Z`. The version is the next one after the
   repository's last `capsulectl/v*` release; it is not the core's.
3. A release reviewer (one of the `capsulectl-release` environment's
   reviewers, the tag's pusher included) approves the run, after checking that
   the tag is the version intended (the workflow refuses a tag that is not a
   release version, and a `go.mod` that does not require two published releases,
   before anything is built).
   The release also carries `standard-history-vX.Y.Z.tar.gz`, the History card
   module's files (the viewer's release bundle, vendored in
   `report/go/internal/book/assets/standard-history`), unpacked beside the launcher so the
   core can read the files the handshake names. The workflow checks the archive
   against the handshake before it publishes. It also carries
   `deal-view-vX.Y.Z.tar.gz`, the files of the presentation modules
   `capsulectl-deal` offers (the viewer's x-deal-v0 receipt modules,
   written by `scripts/dealviewfiles`), unpacked
   into the plugin directory beside `capsulectl-deal` (checked against that
   handshake too), and
   `deal-skill-vX.Y.Z.tar.gz`, the `skills/deal` tree. And it carries the
   core, `capsulectl-$CORE-{os-arch}` with `capsulectl-$CORE.sigstore.json`, and
   capsule-cli's `capsulectl-result-$CLI-{os-arch}` and
   `capsulectl-presentation-$CLI-{os-arch}` with
   `capsulectl-plugins-$CLI.sigstore.json`, added by
   `scripts/release-core-assets.sh` (above).
4. Verify from the downloaded assets: `sha256sum -c SHA256SUMS`, then the two
   provenance identities.
   - The core's three binaries were built by capsule-evidence:
     `gh attestation verify` each with
     `--bundle capsulectl-$CORE.sigstore.json --repo action-state-group/capsule-evidence
     --signer-workflow action-state-group/capsule-evidence/.github/workflows/capsulectl-release.yml`.
   - The result and presentation binaries were built by capsule-cli:
     `gh attestation verify` each with
     `--bundle capsulectl-plugins-$CLI.sigstore.json --repo action-state-group/capsule-cli
     --signer-workflow action-state-group/capsule-cli/.github/workflows/release.yml`.
   - Every launcher's `cli-plugin-metadata` reports exactly `$CORE` as `core_version`
     (the short install check: install the core and each launcher from the
     downloaded assets, with no mismatch override).
   - Each launcher, each `capsule-engine` binary and each archive was built here:
     `gh attestation verify` with
     `--bundle capsulectl-book-vX.Y.Z.sigstore.json --repo action-state-group/actionstate
     --signer-workflow action-state-group/actionstate/.github/workflows/release.yml`.
     Releases up to v0.1.19 were made before the repository was renamed: verify those with
     `action-state-group/evidencebook` in both options.
   The bundle is published under three names, `capsulectl-book-vX.Y.Z.sigstore.json`,
   `capsulectl-deal-vX.Y.Z.sigstore.json` and `capsulectl-actionstate-vX.Y.Z.sigstore.json`; they are the same file, and the
   deal one keeps the name evidencebook-deal's releases used.
5. The install pages pin the core and the plugins from this one release. They do not install `capsulectl-actionstate` yet: the actionstate.ai install template fetches plugins separately and runs `actionstate doctor`, which this launcher does not have, so a person installs it by hand as the README's install block says until that page moves (a follow-up of evidencebook#1298). They also pin the deal plugin asset, the deal skill archive
   (`deal-skill-vX.Y.Z.tar.gz`) with its `skills/deal/SKILL.md`, and the deal
   view archive (`deal-view-vX.Y.Z.tar.gz`), which is unpacked into the plugin
   directory beside `capsulectl-deal`; the pins move to this release (the
   follow-up issues on evidencebook#610 name each page).

## Repository settings

[`scripts/release-settings.sh`](scripts/release-settings.sh) applies the
`capsulectl-release` and `capsulectl-release-candidate` environments, the
`capsulectl/v*` tag rulesets and immutable releases. A repository admin runs
it (`--apply`); without an argument it prints what it would set.
