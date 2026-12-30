# capsulectl-book and capsulectl-deal

`capsulectl-book`, the `capsulectl` plugin over evidence books: the book verbs
(`capsulectl book close`, `reconcile`, `request`, `respond`, `remote`,
`result`, `report`, `backfill`, `migrate`, `doctor`, `policy`, `bundle-diff`, `card`) and a book profile's log, which the
core hands to this plugin (`publish`, `cll`, `store init`, `bundle`). It lives
in `report/go` (`report/go/cmd/capsulectl-book`, `report/go/internal/book`),
while `plugin/go` (`github.com/action-state-group/actionstate/plugin/go`) holds
`capsulectl-actionstate` (`cmd/capsulectl-actionstate`) and this install page.

`capsulectl-deal` lives in `deal/go` (`deal/go/cmd/capsulectl-deal`,
`deal/go/internal/deal`, with `skills/deal/` and `examples/` at the repository
root): the deal verbs (`capsulectl deal ...`) and a deal
profile's SQLite store, which `capsulectl verify` cannot check alone: the
core reports the x-deal-v1 report rule `NOT_CHECKED` until `capsulectl-deal` is
installed and runs it. They are separate launchers built from this repository
and released together under one tag, and neither links the other's
package, so each carries only its own commands, hooks and wording. It moved
here from [evidencebook-deal](https://github.com/action-state-group/evidencebook-deal)
(evidencebook#610) with its history; the deal changelog up to that move is
[CHANGELOG-deal.md](CHANGELOG-deal.md), and its earlier issue and PR numbers are evidencebook-deal’s.

capsulectl-book moved here from [capsule-cli](https://github.com/action-state-group/capsule-cli)
(capsule-cli#326); its history is capsule-cli's. The `cli-plugin/v1`
contract it implements is capsule-cli's
[docs/PLUGINS.md](https://github.com/action-state-group/capsule-cli/blob/main/docs/PLUGINS.md).

The source of capsule-cli's own plugins (result, presentation, contract, discover, map, settlement, judge and
calibration) is in this repository too since evidencebook#1917: `internal/plugin`, `deal/go` and `judge/go`. Their
releases stay capsule-cli's until the one company release (evidencebook#1628), which is why the install steps below
still name capsule-cli's assets and attestations.

## Install a release

The block below installs `actionstate/v0.52.2`.

**These plugins are built for capsulectl v0.1.32.** The block installs v0.1.32 as `~/.local/bin/capsulectl`, replacing one you have there; paste it whole into bash or zsh. It ends with `v0.52.2 installed.`; to keep `capsulectl` on your PATH, add `export PATH="$HOME/.local/bin:$PATH"` to `~/.bashrc` or `~/.zshrc`. It needs `curl`; checking the build attestations also needs `gh` 2.51 or later.

```bash
bash <<'INSTALL' && export PATH="$HOME/.local/bin:$PATH"
{
set -euo pipefail
trap 'rc=$?; if [ "$rc" != 0 ]; then echo "INSTALL FAILED (exit $rc): v0.52.2 is NOT installed completely. See the error above, fix it, and run the block again." >&2; fi' EXIT
V=v0.52.2 C=v0.1.32
case "$(uname -s)-$(uname -m)" in
  Linux-x86_64) P=linux-amd64 ;; Linux-aarch64|Linux-arm64) P=linux-arm64 ;; Darwin-arm64) P=darwin-arm64 ;;
  *) echo "no build for $(uname -s)-$(uname -m)" >&2; exit 1 ;;
esac
REL=https://github.com/action-state-group/actionstate/releases/download/actionstate/$V
cd "$(mktemp -d)"
PLUGINS="capsulectl-book-$V-$P capsulectl-deal-$V-$P capsulectl-result-$V-$P capsulectl-presentation-$V-$P capsulectl-actionstate-$V-$P"
ARCHIVES="standard-history-$V.tar.gz deal-view-$V.tar.gz actionstate-view-$V.tar.gz admission-packs-$V.tar.gz"
for f in "capsulectl-$C-$P" $PLUGINS $ARCHIVES SHA256SUMS; do curl -fsSLO "$REL/$f"; done

# checksums: every downloaded file must be listed and must match
: > want
for f in "capsulectl-$C-$P" $PLUGINS $ARCHIVES; do grep "  $f\$" SHA256SUMS >> want || { echo "SHA256SUMS does not list $f" >&2; exit 1; }; done
if command -v sha256sum >/dev/null; then sha256sum -c want; else shasum -a 256 -c want; fi

# build attestations (no GitHub account needed)
case "$REL" in
https://*)
  if gh attestation verify --help 2>/dev/null | grep -e --signer-workflow >/dev/null; then
    curl -fsSLO "$REL/capsulectl-$C.sigstore.json"
    curl -fsSLO "$REL/capsulectl-book-$V.sigstore.json"
    gh attestation verify "capsulectl-$C-$P" --bundle "capsulectl-$C.sigstore.json" \
      --repo action-state-group/capsule-evidence \
      --signer-workflow action-state-group/capsule-evidence/.github/workflows/capsulectl-release.yml
    for f in $PLUGINS $ARCHIVES; do
      gh attestation verify "$f" --bundle "capsulectl-book-$V.sigstore.json" \
        --repo action-state-group/actionstate \
        --signer-workflow action-state-group/actionstate/.github/workflows/release.yml
    done
  else
    echo "ATTESTATIONS NOT CHECKED: no gh that has 'attestation verify --signer-workflow' (2.51 or later). Only the checksums were checked." >&2
  fi ;;
*) echo "ATTESTATIONS NOT CHECKED: not downloading from the release." >&2 ;;
esac

# the core, then the plugins, then the archives
mkdir -p "$HOME/.local/bin"
install -m 0755 "capsulectl-$C-$P" "$HOME/.local/bin/capsulectl"
CTL="$HOME/.local/bin/capsulectl"
for n in book deal result presentation; do chmod +x "capsulectl-$n-$V-$P"; "$CTL" plugin install "./capsulectl-$n-$V-$P"; done
tar -xzf "standard-history-$V.tar.gz" -C "$HOME/.local/lib/capsulectl/plugins"
tar -xzf "deal-view-$V.tar.gz" -C "$HOME/.local/lib/capsulectl/plugins"
# The rules check a profile's rules_checker pin runs. It takes the plugin name "actionstate": if you installed
# the actionstate.ai page's plugin, delete the next three lines, or this replaces it.
chmod +x "capsulectl-actionstate-$V-$P"; "$CTL" plugin install "./capsulectl-actionstate-$V-$P"
tar -xzf "actionstate-view-$V.tar.gz" -C "$HOME/.local/lib/capsulectl/plugins"

# The retail purchase rules pack your agent needs before it agrees to a purchase. A pack already there is kept.
PACK="$HOME/.local/share/capsule-deal/admission-retail.json"
if [ -e "$PACK" ]; then
  echo "kept the rules pack already at $PACK"
else
  tar -xzOf "admission-packs-$V.tar.gz" admission-packs/admission-retail/pack-definition.json > admission-retail.json
  mkdir -p "${PACK%/*}"
  cp admission-retail.json "$PACK.new"
  mv "$PACK.new" "$PACK" # whole or not there, so a rerun never keeps half a pack
fi

"$CTL" --version
"$CTL" plugin ls
echo "v0.52.2 installed."
echo "Tell your agent: My purchase rules pack is $PACK"
} </dev/null
INSTALL
```

Expect: each plugin install prints `"version":"v0.52.2","version_check":"matches capsulectl v0.1.32"`, `--version` prints `capsulectl v0.1.32`, and `plugin ls` shows nothing under `refused` or `presentations_refused`.

Another release of `actionstate/vX.Y.Z`: change `V`, and `C` to the core version its release notes name.

## Releases tagged capsulectl/v*, and what every release holds

One release carries capsulectl. It is tagged `capsulectl/$V` on this repository
([RELEASING.md](../../RELEASING.md)) and has its own version `$V`. It holds the core
(capsule-evidence's published capsulectl release, carried unchanged, with its own
version `$C`), the book, deal and actionstate launchers at `$V`, and capsule-cli's
result and presentation launchers (carried unchanged, with capsule-cli's version
`$L`). Every launcher reports `$C` as its `core_version`: that is the number that
must match, not `$V`. The launchers are plugins that the core installs. The
core's version is in the release notes and in the names of the core's files.
A release whose assets include `capsulectl-$C-$OS-$ARCH` carries the core.
Releases made before this change name the core `capsulectl-$V-$OS-$ARCH`, a
capsule-cli build of the same version as the release.

Each release has, for linux/amd64, linux/arm64 and darwin/arm64:

- `capsulectl-$C-$OS-$ARCH`, the core, with its own attestation bundle
  `capsulectl-$C.sigstore.json` (built by capsule-evidence);
- `capsulectl-result-$L-$OS-$ARCH` and `capsulectl-presentation-$L-$OS-$ARCH`, the
  result and presentation launchers, with their attestation bundle
  `capsulectl-plugins-$L.sigstore.json` (built by capsule-cli);
- `capsulectl-book-$V-$OS-$ARCH`, `capsulectl-deal-$V-$OS-$ARCH` and
  `capsulectl-actionstate-$V-$OS-$ARCH`, the three launchers (the last answers
  capsule-cli's check-plugin/v0 contract with the published rules check, run by a
  profile's `rules_checker` pin, capsule-engine's `guard check` for a pin with
  no `protocol`, which `deal check` reads, and the verbs the actionstate.ai
  install page calls: `rules list`, `rules compare`, `rules commit-envelope`,
  `report`, `doctor --install-check`, `presentation install` and
  `check --emit external-check-result/v0`. It has no limits, checkup, statement,
  receipt, history or dispute verbs: if you installed through actionstate.ai, keep
  the plugin that install placed, which has them. It installs like the others,
  `capsulectl plugin install ./capsulectl-actionstate-$V-$P`);
- `standard-history-$V.tar.gz`, the History card's files, which `book card`
  pages read;
- `deal-view-$V.tar.gz`, the files of the receipt modules `capsulectl-deal`
  offers `capsulectl presentation build` (capsule-viewer's x-deal-v0 receipt
  modules);
- `actionstate-view-$V.tar.gz` (releases after v0.44.0), the file of the page
  module `capsulectl-actionstate` offers (`capsulectl-actionstate.d/`);
- `deal-skill-$V.tar.gz`, the `skills/deal` tree, which is the one agent
  skill for both plugins' commands that an agent's host reads. The commands below do not need it, and
  [actionstate.ai/install](https://actionstate.ai/install) places it for an agent;
- `admission-packs-$V.tar.gz`, the compiled `asg/` admission packs, each with
  its catalog entry (digest and label), under `admission-packs/`;
- one `SHA256SUMS` over every file;
- the plugins' attestation bundle, published under three names,
  `capsulectl-book-$V.sigstore.json`, `capsulectl-deal-$V.sigstore.json` and
  `capsulectl-actionstate-$V.sigstore.json`.

Those are the files of a `capsulectl/vX.Y.Z` release. A company release, tagged
`actionstate/vX.Y.Z` in `action-state-group/actionstate`, differs in this:

- every launcher is built from that repository and carries the release's own
  version, `capsulectl-<name>-$V-$OS-$ARCH`: `book`, `deal`, `actionstate`,
  `contract`, `discover`, `map`, `settlement`, `judge`, `calibration`,
  `presentation` and `result`. There is no capsule-cli file and no `L`;
- the core is still capsule-evidence's, at its own version `C`;
- `pairing.json`, with its bundle `pairing.json.sigstore.json`, lists the
  release's commit, the core and every file with its sha256.

In the commands below, set
`REL=https://github.com/action-state-group/actionstate/releases/download/actionstate/$V`,
use `$V` wherever a file name has `$L`, and verify every file except the core with
`--repo action-state-group/actionstate` and
`--signer-workflow action-state-group/actionstate/.github/workflows/release.yml`,
with the bundle `capsulectl-book-$V.sigstore.json` (one bundle covers them all).
There is no `capsulectl-plugins-$L.sigstore.json`: skip its download and the two
capsule-cli `gh attestation verify` commands.

Download the files, check them, then install:

```bash
# V: the release actionstate.ai/install names, e.g. v0.1.1. C and L: the core's and capsule-cli's versions, from the
# release notes. P: linux-amd64, linux-arm64 or darwin-arm64.
REL=https://github.com/action-state-group/actionstate/releases/download/capsulectl/$V
curl -fsSLO "$REL/capsulectl-$C-$P"
curl -fsSLO "$REL/capsulectl-result-$L-$P"
curl -fsSLO "$REL/capsulectl-presentation-$L-$P"
curl -fsSLO "$REL/capsulectl-book-$V-$P"
curl -fsSLO "$REL/capsulectl-deal-$V-$P"
curl -fsSLO "$REL/capsulectl-actionstate-$V-$P"   # optional: the rules check a profile's rules_checker pin runs
curl -fsSLO "$REL/standard-history-$V.tar.gz"
curl -fsSLO "$REL/deal-view-$V.tar.gz"
curl -fsSLO "$REL/actionstate-view-$V.tar.gz"     # releases after v0.44.0 only, with capsulectl-actionstate
curl -fsSLO "$REL/SHA256SUMS"
curl -fsSLO "$REL/capsulectl-$C.sigstore.json"
curl -fsSLO "$REL/capsulectl-plugins-$L.sigstore.json"
curl -fsSLO "$REL/capsulectl-book-$V.sigstore.json"
sha256sum --ignore-missing -c SHA256SUMS   # macOS: shasum -a 256 --ignore-missing -c SHA256SUMS
# Provenance, with no GitHub account (with --bundle). The core, built by capsule-evidence:
gh attestation verify "capsulectl-$C-$P" --bundle "capsulectl-$C.sigstore.json" \
  --repo action-state-group/capsule-evidence \
  --signer-workflow action-state-group/capsule-evidence/.github/workflows/capsulectl-release.yml
# The result and presentation launchers, built by capsule-cli:
gh attestation verify "capsulectl-result-$L-$P" --bundle "capsulectl-plugins-$L.sigstore.json" \
  --repo action-state-group/capsule-cli \
  --signer-workflow action-state-group/capsule-cli/.github/workflows/release.yml
gh attestation verify "capsulectl-presentation-$L-$P" --bundle "capsulectl-plugins-$L.sigstore.json" \
  --repo action-state-group/capsule-cli \
  --signer-workflow action-state-group/capsule-cli/.github/workflows/release.yml
# The plugins and archives, built here, each with the plugins' bundle (for v0.1.19 and earlier, made before the
# repository was renamed, write action-state-group/evidencebook in both options):
gh attestation verify "capsulectl-book-$V-$P" --bundle "capsulectl-book-$V.sigstore.json" \
  --repo action-state-group/actionstate \
  --signer-workflow action-state-group/actionstate/.github/workflows/release.yml
# ...and the same for capsulectl-deal-$V-$P, capsulectl-actionstate-$V-$P, standard-history-$V.tar.gz, deal-view-$V.tar.gz and
# (releases after v0.44.0) actionstate-view-$V.tar.gz.
mkdir -p ~/.local/bin && install -m 0755 "capsulectl-$C-$P" ~/.local/bin/capsulectl
export PATH="$HOME/.local/bin:$PATH"   # add this line to ~/.bashrc or ~/.zshrc to keep it
capsulectl --version                    # capsulectl $C (commit <40-hex commit>)
chmod +x "capsulectl-book-$V-$P" "capsulectl-deal-$V-$P" "capsulectl-actionstate-$V-$P" "capsulectl-result-$L-$P" "capsulectl-presentation-$L-$P"
capsulectl plugin install "./capsulectl-book-$V-$P"
capsulectl plugin install "./capsulectl-deal-$V-$P"
capsulectl plugin install "./capsulectl-result-$L-$P"
capsulectl plugin install "./capsulectl-presentation-$L-$P"
capsulectl plugin install "./capsulectl-actionstate-$V-$P"   # optional; skip it if you installed through actionstate.ai: it replaces that plugin. The reverse order replaces too: the actionstate.ai installer, run later, replaces this launcher, and a rules_checker pin naming the file then stops the check with an error; the actionstate.ai plugin does not answer the rules check, so pinning it does not restore the check: reinstall this launcher (which replaces the actionstate.ai plugin again) and pin it again if its version changed
# After the installs, which create the plugin folder, the archives unpack into it
# beside the launchers (standard-history-module/ and capsulectl-deal.d/):
tar -xzf "standard-history-$V.tar.gz" -C ~/.local/lib/capsulectl/plugins
tar -xzf "deal-view-$V.tar.gz" -C ~/.local/lib/capsulectl/plugins
# Only if you installed capsulectl-actionstate, its page module's folder (capsulectl-actionstate.d/).
# Releases after v0.44.0 carry it in an archive:
tar -xzf "actionstate-view-$V.tar.gz" -C ~/.local/lib/capsulectl/plugins
# For v0.44.0 and earlier, which have no such archive, this command writes it instead:
capsulectl actionstate presentation install
```

Without either of those two steps `capsulectl plugin ls` lists the actionstate launcher's
page module under `refused` ("missing_file capsulectl-actionstate.d/rules-wording.json").

These commands need gh 2.51 or later, for `--signer-workflow` (Ubuntu 24.04's
packaged gh, 2.45, has no `attestation` command). Without it, `SHA256SUMS` is the only check
(capsule-cli's README says which check applies).

`capsulectl plugin install` names a plugin by its handshake, not by the file
name, checks that it is built for the installed core, and refuses a mismatch.
`capsulectl plugin ls` then lists the plugins. `capsulectl-actionstate` installs under the name `actionstate`, so it replaces a plugin of that name in the same plugin folder, such as the one the actionstate.ai install page places (that plugin also answers the limits, checkup, statement, receipt, history and dispute verbs, which this one does not; this one answers the page's install verbs, `check-plugin/v0` and the hidden `guard check` a rules_checker pin with no `protocol` runs): install it only where that is wanted. When the actionstate.ai installer is run afterwards and writes its plugin to the same path, it replaces this launcher (that installer may stop first, leaving this launcher in place, if it finds a newer capsulectl core installed). A `rules_checker` pin that names the replaced file then no longer matches it: the check is not evaluated and is never read as an allow, and the error says the checker changed since it was pinned. The actionstate.ai plugin does not answer the rules check, so pinning it does not restore the check: reinstall this launcher, which replaces the actionstate.ai plugin again, and pin it again if its version changed (`capsulectl profile update --rules-checker FILE` for a `check-plugin/v0` pin, `capsulectl deal pin --rules-checker FILE` for a pin with no `protocol`). A core up to
`v0.1.0-rc53` also lists `capsulectl-deal.d` under `refused` ("not a regular
file"): that is the receipt modules' folder, not a plugin, and nothing is wrong
(capsule-cli#635).

## A deal report file that is not there

`capsulectl deal verify --bundle FILE` on a file that does not exist says so and stops; it verifies nothing. If
`deal report` wrote the file, you can write it again: `capsulectl --profile NAME deal report --deal ID`, on the
profile that holds the deal, with the options it was written with (`--bundle FILE`, or `--html FILE` for a page),
and for a copy for someone else the same `--share` and `--to`. `capsulectl profile list` shows the profiles, and
`capsulectl --profile NAME deal list` a profile's deals.

## The History card page

The plugin offers capsule-viewer's History card module
(`capsuleviewer.standard-history/v0`) to `capsulectl presentation list|build`
in its handshake. The release's `standard-history-VERSION.tar.gz` holds the
module's files; unpack it beside the launcher, and a standard_history/1, /3, /4
or /5 bundle resolves to the module (`deal standard-history card` builds a `/5`
card by default). Where the files came from is in
`report/go/internal/book/assets/standard-history/SOURCE.txt`; a release of capsule-viewer
is re-vendored by copying its `standard-history-module` bundle there.

The first card of a store takes two steps and a wait, so a first run looks stuck
when it is not: `deal standard-history card` first refuses with "no holder kind is
declared", and `deal standard-history declare --holder-kind person` (or `node`) fixes
that. The declaration counts as a change after the last checkpoint, so the card is
not built until the next checkpoint can be cut; the refusal prints that time, which
on a new store can be minutes away. Run `deal tick` then, and ask for the card again:
`capsulectl deal standard-history card --out card.json`. The card page is
`capsulectl presentation build --bundle card.json --out card.html`.

`capsulectl deal standard-history show` says whether this profile is declared a
person's or a node's, and whether `deal respond` answers a History card request;
it changes nothing.

## Conduct packs

A conduct pack is private to the book's owner. Any pack in `packs/*/pack-source.yaml` of the current
directory with `scope.kind: conduct` is private with no further step, and its `pack_id` may also be
listed (no `@version`) on its own line in `<profile database>/book/conduct-packs`. `bundle`,
`disclose`, `permalink` and a Close's `--bundle-out` then refuse a record that cites such a pack, in
its `subject_ref` or a `contract_ref` in its statement, whatever the record's type. `book respond` treats such a record as it does an unknown id. Run from a directory with no `packs/`, the verb warns on stderr that no workspace conduct packs were read. The list is local policy and is written into no record.

## Agent skill

[skills/deal](../../skills/deal/SKILL.md) is the one agent skill for both plugins.
It teaches five verbs, check, record, ask, verify and show, in one table that
maps each to the existing `deal` or `book` command; the book commands (`request`,
`respond`, `reconcile`, `result build`, `report derive`, `report build`) are in
[references/book.md](../../skills/deal/references/book.md) in full, with `close`,
`result derived-inputs` and the window commands as expert commands there.
`holder-page` writes the holder's own sharing pages, and `card register` and `card check` register a History card on a service the holder names and check `card_registered`; neither is in the skill yet.
`deal witness` prints the default witness this build uses (its endpoint and public key) and `book report cards` the cards a report may name, both as JSON and with no profile; they are expert commands for hosts that would otherwise keep a copy of these values, and are in no skill or install page.
It extends capsule-cli's `capsulectl` skill, which keeps the core verbs. It is
written by hand: capsule-cli's `skillgen` has `capsulectl`'s own sections built
in, so `skills/deal/scripts/check-book-verbs.sh` keeps the book commands it
names to the plugin's, and `skills/deal/scripts/run-book-demo.sh` runs them
against `capsulectl` and a `capsulectl-book` built here; CI runs both.

## Build and test

The plugin embeds the `capsulectl` core it builds against, and requires this
repository's library at a version, not the working tree: a change that needs
both lands as a library release first.

```sh
cd report/go
go build -o capsulectl-book ./cmd/capsulectl-book
capsulectl plugin install ./capsulectl-book
go test ./...
```

(`capsulectl-deal` builds from `deal/go` with `./cmd/capsulectl-deal`, and `capsulectl-actionstate` from `plugin/go` with `./cmd/capsulectl-actionstate`.)

`backfill` is documented in [BACKFILL.md](BACKFILL.md). CI
(`.github/workflows/capsulectl.yml`) also runs the Go and Python interop
round trip at the versions this module resolves, and a dry run of the release
build. Releases: [RELEASING.md](../../RELEASING.md).
