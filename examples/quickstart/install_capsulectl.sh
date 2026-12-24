#!/usr/bin/env bash
# install_capsulectl.sh -- capsulectl, its plugins and capsule-engine, from the latest release (examples/latest_release.sh), into
# ~/.local/bin. From a company release actionstate/vX.Y.Z everything comes from that one release, as its pairing.json
# lists it: needs curl, jq, shasum; gh 2.68 or later, if installed (no sign-in needed), also checks the signature. Until a company release exists:
# capsulectl-book from evidencebook's latest capsulectl release and capsule-cli's plugins (judge, calibration, ...) from
# the newest capsule-cli release built for that release's core; needs gh signed in too.
# Stops, and installs nothing, if GitHub cannot say which release or a checksum fails; installs nothing when that release
# is already installed. Run again after a new release, it replaces the binaries in place and touches nothing else. Run it with bash (examples/quickstart/setup.sh runs it for the runbook).
#
#   bash examples/quickstart/install_capsulectl.sh && export PATH=~/.local/bin:$PATH
#
# --main DIR (setup.sh --main, our own runs; evidencebook-skills#1007): no release. Builds capsulectl from capsule-evidence's main
# (a go -modfile copy of DIR/evidencebook/capsulectl's module files), the plugins that were capsule-cli's from DIR/evidencebook, and capsulectl-book from DIR/evidencebook/report/go (its own module since evidencebook#1293), with every module those
# checkouts and the viewer's own folder (DIR/evidencebook/report/viewer) supply replaced by it, so the page is drawn by that commit's viewer. Needs Go, Node, npm and jq. A build that fails names the
# repository and installs nothing; the set it built is load-checked in a scratch HOME before it replaces the installed one.
set -euo pipefail
EC=$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)
# The book plugin capsulectl loads (through its own trust checks, never by running a launcher directly) is the one
# installed here, at this release, with the view it declares; a launcher on another plugin root would shadow it.
# Here and below output is captured before grep -q reads it: grep -q stops at its match, and under pipefail a writer
# still writing then dies of SIGPIPE, so a match reads as none (evidencebook#2230).
book_ok() {
  local got
  got=$("$HOME/.local/bin/capsulectl" book --version 2>/dev/null) || return 1
  grep -qF "capsulectl-book $V (commit $EVIDENCEBOOK_COMMIT)" <<<"$got" || return 1
  "$HOME/.local/bin/capsulectl" plugin ls 2>/dev/null | jq -e --arg path "$HOME/.local/lib/capsulectl/plugins/capsulectl-book" --arg v "$V" '
    [.plugins[] | select(.name == "book")] | length == 1 and .[0].path == $path and .[0].version == $v
      and (.[0].presentations_refused // [] | length == 0)
      and any(.[0].presentations[]?; .id | startswith("capsuleviewer.standard-history/"))' >/dev/null
}
# version_check_line: the `version_check` field of `capsulectl plugin install` (stdin), as the line this script prints. A
# development build's "not checked: ..." says not what was not checked: the plugin's core_version (the capsulectl version it
# was built for) against this capsulectl's.
# Any other value is printed as it is (only `plugin install`'s output goes through here).
version_check_line() {
  jq -r '.version_check | if type == "string" and startswith("not checked: this capsulectl is a development build")
    then . + "; the capsulectl version this plugin was built for was not compared with this capsulectl'"'"'s" else . end'
}
# logged <command...>: the command's output goes to $BUILD_LOG (go's and npm's download lines, npm's notices), so the
# set-up's own lines stay readable; a command that fails prints what it wrote to stderr (the log's last lines) and fails.
logged() {
  local mark rc=0
  mark=$(wc -c <"$BUILD_LOG")  # bytes, so an earlier step's last line with no newline is not joined to this one's
  "$@" >&3 2>&1 || rc=$?  # fd 3 is the log opened once, so a link put at its name later is not followed
  if [ "$rc" -ne 0 ]; then
    echo "--- the failed step's output (last 40 distinct lines, without download lines; full output: $BUILD_LOG) ---" >&2
    # the download lines are not the cause, and a failure that repeats one line per module is shown once
    tail -c +"$((mark + 1))" "$BUILD_LOG" | grep -v '^go: downloading ' | awk '{ a[NR] = $0; last[$0] = NR } END { for (i = 1; i <= NR; i++) if (last[a[i]] == i) print a[i] }' | tail -n 40 >&2
  fi
  return "$rc"
}
# A plugin capsulectl refuses that is not one the install needs (the book plugin, judge, calibration) is named, not fatal.
refused_note() {
  "$HOME/.local/bin/capsulectl" plugin ls 2>/dev/null | jq -r '.refused // [] | .[] | "note: capsulectl refuses another plugin: \(.)"' >&2 || true
}

# ---- --main --------------------------------------------------------------------------------------------------------
die() { echo "install_capsulectl.sh: $*" >&2; exit 1; }
# linked <go version -m output> <module> <folder>: the binary was built with that module replaced by that folder
# main_module <go version -m output> <module>: the binary's main module is that module (report/go is the book plugin's own, not a
# replaced dependency: a build from another module would carry the launcher's name and not its code)
main_module() {  # the fields are tab-separated, as in linked
  printf '%s\n' "$1" | awk -F'\t' -v m="$2" '$2 == "mod" && $3 == m { found = 1 } END { exit !found }'
}
linked() {  # the fields are tab-separated, and a folder's name may hold spaces
  printf '%s\n' "$1" | awk -F'\t' -v m="$2" -v p="$3" '
    $2 == "dep" { dep = $3; next }
    $2 == "=>" && dep == m && $3 == p { found = 1 }
    { dep = "" }
    END { exit !found }'
}
# shared_replace GOMOD SHARED_DIR: the `MODULE=FOLDER` replace of the shared helper module (internal/plugin) for the book plugin's
# build, or nothing. MODULE is the path SHARED_DIR/go.mod declares, and the replace is made only when GOMOD requires that path:
# while the launcher modules still require the module under its old path (evidencebook#1294, between the renames of internal/plugin
# and of report/go) a replace of the old path into a folder that declares the new one cannot build, so the plugin is built against
# the pinned version instead. Once report/go requires the declared path the replace returns with no edit here.
shared_replace() {
  local declared
  [ -f "$2/go.mod" ] || return 0  # no module there, nothing to replace
  declared=$(awk '$1 == "module" { print $2; exit }' "$2/go.mod") || return 1
  [ -n "$declared" ] || return 1
  if grep -Eq "^[[:space:]]*(require[[:space:]]+)?${declared//./\\.}[[:space:]]+v" "$1"; then printf '%s=%s\n' "$declared" "$2"; fi
  return 0
}
# cli_plugins_install: each capsule-cli plugin built into $D/bin, installed as a person installs one, then checked: capsulectl
# lists each from this HOME's plugin folder (an older same-name plugin on /usr/local/lib would shadow it; a plugin of this machine's own that capsulectl refuses is refused_note's to name, not a failure here).
cli_plugins_install() {
  local f names=()
  for f in "$D"/bin/capsulectl-*; do
    [ "${f##*/}" = capsulectl-book ] && continue
    "$HOME/.local/bin/capsulectl" plugin install "$f" >/dev/null || return 1
    names+=("${f##*/capsulectl-}")
  done
  [ "${#names[@]}" -gt 0 ] || return 1
  cli_plugins_listed "${names[@]}"
}
# cli_plugins_listed <name>...: capsulectl lists each from this HOME's plugin folder, and, when CLI_PLUGIN_V is set (the release
# path), at that version: an older plugin of the same name in the right folder is not this release's.
cli_plugins_listed() {
  "$HOME/.local/bin/capsulectl" plugin ls 2>/dev/null | jq -e --arg root "$HOME/.local/lib/capsulectl/plugins" --arg v "${CLI_PLUGIN_V:-}" --args '
    ([.plugins[] | {(.name): .}] | add) as $at
      | all($ARGS.positional[]; $at[.].path == ($root + "/capsulectl-" + .) and ($v == "" or $at[.].version == $v))' "$@" >/dev/null
}
# install_set: what was built in $D, into $HOME/.local, then load-checked. $HOME, not ~, here and in the checks it calls:
# bash 5.3 can expand ~ to the HOME from before the scratch one was set.
install_set() {
  local got
  mkdir -p "$HOME/.local/bin" "$HOME/.local/lib/capsulectl/plugins" \
    && rm -rf "$HOME/.local/lib/capsulectl/plugins/standard-history-module" \
    && cp -R "$D/standard-history-module" "$HOME/.local/lib/capsulectl/plugins/" \
    && install -m 755 "$D/bin/capsulectl" "$HOME/.local/bin/capsulectl" \
    && "$HOME/.local/bin/capsulectl" plugin install "$D/bin/capsulectl-book" | version_check_line \
    && cli_plugins_install \
    && got=$("$HOME/.local/bin/capsulectl" --version) \
    && grep -qF "capsulectl $CORE_V (commit $CAPSULE_CLI_COMMIT" <<<"$got" \
    && book_ok
}
install_main() {
  local VIEWER_ALREADY_STAGED=1 dir=$1 eb ctl main_mod shared_dir shared_rep assets f files info pkg=github.com/action-state-group/capsule-evidence/capsulectl/cli org=github.com/action-state-group
  # the builds need no GitHub sign-in, and the viewer's npm scripts must not see one
  unset GH_TOKEN GITHUB_TOKEN GH_ENTERPRISE_TOKEN
  export GOTOOLCHAIN=auto
  umask 022  # capsulectl refuses a plugin folder others in the group can write, the scratch HOME's included
  dir=$(cd "$dir" && pwd -P) || die "$1 is not a folder"
  EVIDENCEBOOK_COMMIT=$(git -C "$dir/evidencebook" rev-parse HEAD)
  eb=$EVIDENCEBOOK_COMMIT
  # evidencebook#1293 moved the book plugin into its own module, report/go; a main from before the move has it in capsulectl/
  # (transitional: drop the else once no main without report/go is built)
  if [ -f "$dir/evidencebook/report/go/go.mod" ]; then
    ctl="$dir/evidencebook/report/go" main_mod=$(awk '$1 == "module" { print $2; exit }' "$dir/evidencebook/report/go/go.mod") shared_dir="$dir/evidencebook/internal/plugin"
    shared_rep=$(shared_replace "$ctl/go.mod" "$shared_dir") || die "could not read the module path of $shared_dir/go.mod"
  else
    ctl="$dir/evidencebook/capsulectl" main_mod="$org/evidencebook/capsulectl" shared_dir="$dir/evidencebook/report" shared_rep="$org/evidencebook/report=$dir/evidencebook/report"
  fi
  # the launcher module: plugin/go, or capsulectl/ in a main from before the move (transitional: drop once no such main is built)
  cdir="$dir/evidencebook/plugin/go"; [ -f "$cdir/go.mod" ] || cdir="$dir/evidencebook/capsulectl"
  V="main-${eb:0:7}"
  # this run's own log, in a folder of its own in the temp folder (a per-user 0700 folder on macOS; /tmp is sticky, so no one
  # else can rename or replace our 0700 entry): mktemp -d makes a new folder or fails, so nothing shared is opened by name
  LOG_DIR=$(mktemp -d "${TMPDIR:-/tmp}/evidencebook-setup.XXXXXX" 2>/dev/null) || die "could not make a folder for the build log in ${TMPDIR:-/tmp}"
  BUILD_LOG="$LOG_DIR/build.log"
  exec 3>"$BUILD_LOG"
  echo "  The builds' own output (go and npm downloads, notices) goes to $BUILD_LOG; a failed step prints its last 40 distinct lines here."
  D=$(mktemp -d)
  trap 'rm -rf "$D"' EXIT  # replaced below by the one that also removes the viewer's work tree
  # The core is capsule-evidence's capsulectl at its main (asg-rules standing rule 3, evidencebook#2002; capsule-cli's cmd/capsulectl,
  # a main.go over the same package, moved here with evidencebook#1917). This checkout's capsulectl module pins a release, so
  # the change to main is made in a copy of its module files in $D (go -modfile) and the checkout, which setup.sh requires
  # clean, is never touched. CAPSULE_CLI_COMMIT keeps its name for the released paths; here it is that core commit.
  ce=github.com/action-state-group/capsule-evidence/capsulectl
  CE_MODFILE="$D/capsulectl-main.mod"
  cp "$cdir/go.mod" "$CE_MODFILE" && cp "$cdir/go.sum" "${CE_MODFILE%.mod}.sum" || die "could not copy capsulectl's module files"
  logged bash -c 'cd "$1" && go get -modfile="$3" "$2/cmd/capsulectl@main"' _ "$cdir" "$ce" "$CE_MODFILE" || die "could not resolve capsule-evidence's capsulectl module at main"
  ce_version=$(cd "$cdir" && go list -modfile="$CE_MODFILE" -m -f '{{.Version}}' "$ce") || die "could not read the capsule-evidence version it resolved"
  ce_json=$(cd "$cdir" && go mod download -modfile="$CE_MODFILE" -json "$ce@$ce_version") || die "could not download capsule-evidence $ce_version"
  ce_commit=$(jq -er '.Origin.Hash' <<<"$ce_json") || die "capsule-evidence $ce_version names no commit"
  [[ "$ce_commit" =~ ^[0-9a-f]{40}$ ]] || die "capsule-evidence main resolved to no full commit ($ce_commit)"
  echo "  capsule-evidence main at $ce_commit (capsulectl $ce_version)"
  CAPSULE_CLI_COMMIT=$ce_commit CORE_V="main-${ce_commit:0:7}"
  # the viewer is report/viewer of the evidencebook checkout (evidencebook#1629); the page runtime is brought up to its ts/ in a
  # work tree of that checkout of its own, so the checkout is never changed
  VIEWER_CHECKOUT="$dir/evidencebook"
  VIEWER_TREE=$(mktemp -d "$dir/.viewer-build.XXXXXX")
  VIEWER_BUILD="$VIEWER_TREE/report/viewer"
  # removes that one work tree and its registration; any other of the checkout's is left alone
  trap 'git -C "$VIEWER_CHECKOUT" worktree remove --force "$VIEWER_TREE" 2>/dev/null; rm -rf "$D" "$VIEWER_TREE"' EXIT
  git -C "$VIEWER_CHECKOUT" worktree add -q --detach "$VIEWER_TREE" "$eb" \
    || die "could not make a work tree of evidencebook main ($eb)"
  echo "  Building the page runtime of the viewer in evidencebook ${eb:0:7} ..."
  (cd "$VIEWER_BUILD" && logged scripts/pageruntime.sh --stage) || die "the viewer in evidencebook main ($eb) did not build its page runtime"
  mkdir -p "$D/bin" "$D/home" "$D/standard-history-module"
  echo "  Building capsulectl from capsule-evidence ${ce_commit:0:7} ..."
  (cd "$cdir" && logged go build -modfile="$CE_MODFILE" -trimpath -ldflags "-X $pkg.CLIVersion=$CORE_V -X $pkg.CLICommit=$CAPSULE_CLI_COMMIT" \
    -o "$D/bin/capsulectl" "$ce/cmd/capsulectl") || die "capsule-evidence main ($CAPSULE_CLI_COMMIT) did not build"
  echo "  Building evidencebook ${eb:0:7}'s own plugins (judge, contract, result, ...) ..."
  PLUGIN_LDFLAGS="-X $pkg.CLIVersion=$CORE_V -X $pkg.CLICommit=$CAPSULE_CLI_COMMIT" \
    logged bash "$EC/judge/install-capsulectl-plugins.sh" build "$dir/evidencebook" "$D/bin" || die "evidencebook main ($eb) did not build its plugins"
  echo "  Building capsulectl-book from evidencebook ${eb:0:7} with its viewer and capsule-evidence ${ce_commit:0:7} ..."
  # shellcheck disable=SC1091  # the helper is checked on its own (examples/ard/tests/test_setup.py)
  . "$EC/examples/ard/main_viewer.sh"
  # report/go requires no root evidencebook module since evidencebook#1294 stage c; only the shared module is replaced
  logged viewer_modfile "$ctl" "$VIEWER_BUILD" "$D/mods" ${shared_rep:+"$shared_rep"} \
    && (cd "$ctl" && logged go build -modfile="$D/mods/go.mod" -mod=mod -trimpath -buildvcs=false \
      -ldflags "-X $pkg.CLIVersion=$CORE_V -X $pkg.CLICommit=$CAPSULE_CLI_COMMIT -X $pkg.PluginVersion=$V -X $pkg.PluginCommit=$eb" \
      -o "$D/bin/capsulectl-book" ./cmd/capsulectl-book) \
    || die "capsulectl-book did not build from evidencebook main ($eb) with its viewer and capsule-evidence main ($CAPSULE_CLI_COMMIT); the lines above say which"
  echo "  Building capsule-engine from evidencebook ${eb:0:7} ..."
  (cd "$dir/evidencebook/engine/go" && logged go build -trimpath -o "$D/bin/capsule-engine" ./cmd/capsule-engine) \
    || die "evidencebook main ($eb) did not build capsule-engine"
  info=$(go version -m "$D/bin/capsulectl-book")
  main_module "$info" "$main_mod" \
    && linked "$info" "$VIEWER_GO_MODULE_NEW" "$VIEWER_BUILD/go" \
    && { [ -z "$shared_rep" ] || linked "$info" "${shared_rep%%=*}" "$shared_dir"; } \
    || die "capsulectl-book was not built from the checkouts (go version -m does not show report/go as its main module and the two replaces)"
  # the History view's module, the files the plugin's handshake names, as evidencebook's release build packs them
  assets="$ctl/internal/book/assets/standard-history"
  files=$(jq -er '.files[].path | sub("^standard-history-module/"; "")' "$assets/presentation.json") \
    || die "evidencebook main ($eb) names no History module file"
  for f in $files; do
    cp "$assets/$f" "$D/standard-history-module/" || die "evidencebook main ($eb) is missing the History module file $f"
  done
  (export HOME="$D/home"; unset CAPSULECTL_PLUGIN_ROOTS; install_set) >/dev/null \
    || die "capsulectl does not load the book plugin built from evidencebook main ($eb) on capsule-evidence main ($CAPSULE_CLI_COMMIT); the installed one is unchanged"
  install_set || die "capsulectl does not load the book plugin just installed, or refuses its view (capsulectl plugin ls says why)"
  install -m 755 "$D/bin/capsule-engine" "$HOME/.local/bin/capsule-engine" || die "could not install capsule-engine into ~/.local/bin"
  refused_note
  echo "capsulectl $CORE_V and the capsulectl-book plugin $V: built from main and installed in ~/.local/bin; evidencebook's own plugins (judge, contract, result, ...) built with it and installed in ~/.local/lib/capsulectl/plugins"
}
# ---- A company release ----------------------------------------------------------------------------------------------
# Who signs a company release. Written here, never read from pairing.json, which cannot say whom to trust.
SIGNER_REPO=action-state-group/actionstate
SIGNER_WORKFLOW=.github/workflows/release.yml
COMPANY_PLUGINS=(judge calibration contract discover map result settlement presentation)

sha_of() { local out; out=$(shasum -a 256 "$1") || return 1; printf '%s\n' "${out%% *}"; }
# pairing_sha <name> <origin>: the sha256 pairing.json lists for that one asset; exactly one entry, or it stops
pairing_sha() {
  jq -er --arg n "$1" --arg o "$2" '[.assets[] | select(.name == $n and .origin == $o)] | if length == 1 then .[0].sha256 else empty end' "$D/pairing.json" \
    || die "release $CAPSULECTL_TAG's pairing.json does not list $1 (from $2) exactly once; nothing was installed"
}
# fetch_asset <name> <origin>: download it into $D/dl and hold it to pairing.json's digest
fetch_asset() {
  local want got
  want=$(pairing_sha "$1" "$2") || exit 1
  curl -fsSL -o "$D/dl/$1" "$BASE/$1" || die "could not download $1 from $CAPSULECTL_TAG; nothing was installed"
  got=$(sha_of "$D/dl/$1") || die "could not hash $1; nothing was installed"
  [ "$got" = "$want" ] || die "$1: sha256 $got, but pairing.json lists $want; nothing was installed"
}
check_signature() {
  local cmd="gh attestation verify pairing.json --bundle pairing.json.sigstore.json --repo $SIGNER_REPO --signer-workflow $SIGNER_REPO/$SIGNER_WORKFLOW --source-ref refs/tags/$CAPSULECTL_TAG --source-digest $EVIDENCEBOOK_COMMIT"
  # A bundle is checked with no sign-in. --source-ref and --source-digest came in gh 2.68: an older gh cannot run this check,
  # which is "not checked", never "not signed".
  local help
  help=$(gh attestation verify --help 2>/dev/null) || help=
  if [[ $help == *--source-ref* && $help == *--source-digest* ]]; then
    (cd "$D" && $cmd >/dev/null) || die "could not confirm that pairing.json was signed by $SIGNER_REPO's release workflow at $CAPSULECTL_TAG; nothing was installed"
    echo "signature checked: pairing.json was signed by $SIGNER_REPO/$SIGNER_WORKFLOW"
  else
    echo "signature not checked: gh is not installed, or is older than 2.68. Every file is still checked against pairing.json, but not who published pairing.json. To have it checked, install or update gh and run the install again. Or check it yourself with gh 2.68 or later:"
    echo "  curl -fsSLO $BASE/pairing.json && curl -fsSLO $BASE/pairing.json.sigstore.json && $cmd"
  fi
}
# company_installed: this release is already installed, by the digests pairing.json lists
company_installed() {
  local n want got
  got=$(sha_of "$HOME/.local/bin/capsulectl" 2>/dev/null) || return 1
  want=$(pairing_sha "capsulectl-$CORE_V-$P" core) || exit 1
  [ "$got" = "$want" ] || return 1
  [ -x "$HOME/.local/bin/capsule-engine" ] || return 1
  got=$(sha_of "$HOME/.local/bin/capsule-engine" 2>/dev/null) || return 1
  want=$(pairing_sha "capsule-engine-$V-$P" company) || exit 1
  [ "$got" = "$want" ] || return 1
  for n in book "${COMPANY_PLUGINS[@]}"; do
    got=$(sha_of "$HOME/.local/lib/capsulectl/plugins/capsulectl-$n" 2>/dev/null) || return 1
    want=$(pairing_sha "capsulectl-$n-$V-$P" company) || exit 1
    [ "$got" = "$want" ] || return 1
  done
  [ -d "$HOME/.local/lib/capsulectl/plugins/standard-history-module" ] || return 1
  cli_plugins_listed "${COMPANY_PLUGINS[@]}" && book_ok
}
# company_put: the checked files in $D, into $HOME/.local, then load-checked
company_put() {
  mkdir -p "$HOME/.local/bin" "$HOME/.local/lib/capsulectl/plugins" \
    && rm -rf "$HOME/.local/lib/capsulectl/plugins/standard-history-module" \
    && tar -xzf "$D/dl/standard-history-$V.tar.gz" -C "$HOME/.local/lib/capsulectl/plugins" \
    && install -m 755 "$D/bin/capsulectl" "$HOME/.local/bin/capsulectl" \
    && install -m 755 "$D/dl/capsule-engine-$V-$P" "$HOME/.local/bin/capsule-engine" \
    && "$HOME/.local/bin/capsulectl" plugin install "$D/bin/capsulectl-book" | version_check_line \
    && cli_plugins_install \
    && book_ok
}
install_company() {
  local n f seen
  BASE="$ORG/actionstate/releases/download/$CAPSULECTL_TAG"
  mkdir "$D/dl"
  curl -fsSL -o "$D/pairing.json" "$BASE/pairing.json" || die "could not download pairing.json from $CAPSULECTL_TAG; nothing was installed"
  curl -fsSL -o "$D/pairing.json.sigstore.json" "$BASE/pairing.json.sigstore.json" || die "could not download pairing.json's signature from $CAPSULECTL_TAG; nothing was installed"
  check_signature
  jq -e --arg tag "$CAPSULECTL_TAG" --arg v "${V#v}" --arg c "$EVIDENCEBOOK_COMMIT" --arg r "$SIGNER_REPO" --arg w "$SIGNER_WORKFLOW" '
    .schema == "actionstate-pairing/1" and .tag == $tag and .company_version == $v and .commit == $c
    and .signer == {repository: $r, workflow: $w}
    and (.core.version | test("^v[0-9]+[.][0-9]+[.][0-9]+$"))
    and .core.release_tag == "capsulectl/" + .core.version and .core.repository == "action-state-group/capsule-evidence"
    and .core.signer == {repository: "action-state-group/capsule-evidence", workflow: ".github/workflows/capsulectl-release.yml"}
    and all(.assets[]; (.name | test("^[A-Za-z0-9._-]+$")) and (.sha256 | test("^[0-9a-f]{64}$")))' "$D/pairing.json" >/dev/null \
    || die "release $CAPSULECTL_TAG's pairing.json is not one this installer accepts (schema, tag, commit, version, signer, core or an asset entry); nothing was installed"
  CORE_V=$(jq -r .core.version "$D/pairing.json")
  CLI_PLUGIN_V=$V
  if company_installed; then
    refused_note
    echo "capsulectl $CORE_V and capsule-engine (~/.local/bin) and nine plugins at $V (~/.local/lib/capsulectl/plugins), from release $CAPSULECTL_TAG: already installed. Not included: deal, actionstate"
    return 0
  fi
  fetch_asset "capsulectl-$CORE_V-$P" core
  for n in book "${COMPANY_PLUGINS[@]}"; do
    fetch_asset "capsulectl-$n-$V-$P" company
  done
  fetch_asset "standard-history-$V.tar.gz" company
  fetch_asset "capsule-engine-$V-$P" company
  install -m 755 "$D/dl/capsulectl-$CORE_V-$P" "$D/bin/capsulectl"
  seen=$("$D/bin/capsulectl" --version) || die "the core in $CAPSULECTL_TAG does not run; nothing was installed"
  case $seen in "capsulectl $CORE_V "*) ;; *) die "the core in $CAPSULECTL_TAG reports \"$seen\", not $CORE_V; nothing was installed" ;; esac
  for n in book "${COMPANY_PLUGINS[@]}"; do
    f="$D/bin/capsulectl-$n"
    install -m 755 "$D/dl/capsulectl-$n-$V-$P" "$f"
    seen=$("$f" cli-plugin-metadata | jq -r '.core_version // empty')
    [ "$seen" = "$CORE_V" ] || die "capsulectl-$n was built for capsulectl ${seen:-no core}, not $CORE_V; nothing was installed"
  done
  install -m 755 "$D/dl/capsulectl-$CORE_V-$P" "$D/bin/capsulectl"
  # loaded in a scratch HOME first: a release capsulectl does not load leaves the installed one as it was
  (export HOME="$D/home"; unset CAPSULECTL_PLUGIN_ROOTS; company_put) >/dev/null \
    || die "capsulectl does not load release $CAPSULECTL_TAG's plugins; nothing was installed"
  company_put || die "capsulectl does not load release $CAPSULECTL_TAG's plugins just installed (capsulectl plugin ls says why)"
  refused_note
  echo "capsulectl $CORE_V and capsule-engine (~/.local/bin) and nine plugins at $V (~/.local/lib/capsulectl/plugins), from release $CAPSULECTL_TAG: installed. Not included: deal, actionstate"
}

if [ "${1:-}" = --main ]; then
  install_main "${2:?--main needs the folder that holds the checkouts}"
  exit 0
fi
[ $# -eq 0 ] || die "unknown option $1 (the only one is --main DIR)"

# ---- The latest release --------------------------------------------------------------------------------------------
# The core and the book plugin come from evidencebook's latest capsulectl release (its core has its own version, CORE_V), and
# capsule-cli's own plugins (judge, calibration, ...) from the newest capsule-cli release built for that core: each plugin
# reports the core it was built for as core_version, and `capsulectl plugin install` refuses a mismatch (evidencebook#2048).
. "$EC/examples/latest_release.sh"; resolve_latest_capsulectl_release     # sets CAPSULECTL_VERSION, EVIDENCEBOOK_COMMIT
V=$CAPSULECTL_VERSION
case "$(uname -s)-$(uname -m)" in
  Darwin-arm64) P=darwin-arm64 ;; Linux-x86_64) P=linux-amd64 ;; Linux-aarch64|Linux-arm64) P=linux-arm64 ;;
  *) echo "no released capsulectl for this machine" >&2; exit 1 ;;
esac
D=$(mktemp -d); trap 'rm -rf "$D"' EXIT; mkdir "$D/book" "$D/bin"
case $CAPSULECTL_TAG in actionstate/*) install_company; exit 0 ;; esac
# Releases before the company one are downloaded with gh.
gh auth status >/dev/null 2>&1 || { echo "Stopped: gh is not signed in to GitHub. Run: gh auth login, then run this again." >&2; exit 1; }
# The release's own list names its core (capsulectl-<core version>-<platform>, the one file of that shape).
gh release download "capsulectl/$V" -R action-state-group/evidencebook -D "$D/book" -p SHA256SUMS
CORE_V=$(awk -v suf="-$P" '
  NF == 2 && substr($2, 1, 12) == "capsulectl-v" && substr($2, length($2) - length(suf) + 1) == suf {
    v = substr($2, 12, length($2) - 11 - length(suf)); if (v ~ /^v[0-9]+\.[0-9]+\.[0-9]+$/) print v }' "$D/book/SHA256SUMS")
[ -n "$CORE_V" ] && [ "$(printf '%s\n' "$CORE_V" | wc -l)" -eq 1 ] \
  || { echo "evidencebook capsulectl/$V lists no single capsulectl core for $P in its SHA256SUMS" >&2; exit 1; }
# A machine that already has this release, its plugins and the view it declares installs nothing again (evidencebook-skills#837).
# The quickstart's steps call `judge` (step 8: judge pin), `calibration` (step 9: calibration summarize), `contract`, `result` and
# `presentation`; a release that does not ship all of them stops the install, whatever else its SHA256SUMS lists.
REQUIRED_PLUGINS=(judge calibration contract result presentation)
CLI_PLUGIN_V=
# plugins_match_core: each required plugin installed here was built for this core (its handshake says so)
plugins_match_core() {
  local n
  for n in "${REQUIRED_PLUGINS[@]}"; do
    [ "$("$HOME/.local/lib/capsulectl/plugins/capsulectl-$n" cli-plugin-metadata 2>/dev/null | jq -r '.core_version // empty')" = "$CORE_V" ] || return 1
  done
}
installed() {
  local got
  got=$(~/.local/bin/capsulectl --version 2>/dev/null) || return 1
  grep -qF "capsulectl $CORE_V (commit " <<<"$got" || return 1
  [ -d ~/.local/lib/capsulectl/plugins/standard-history-module ] || return 1
  cli_plugins_listed "${REQUIRED_PLUGINS[@]}" || return 1
  plugins_match_core || return 1
  book_ok
}
if installed; then
  refused_note
  jv=$("$HOME/.local/lib/capsulectl/plugins/capsulectl-judge" cli-plugin-metadata 2>/dev/null | jq -r '.version // empty')
  echo "capsulectl $CORE_V, the capsulectl-book plugin $V and capsule-cli's plugins ($jv): already installed in ~/.local/bin"
  exit 0
fi
# capsule-cli's own plugins are the release's capsulectl-<name>-$T-$P assets (the glob does not match a core named
# capsulectl-$T-$P); which of them are installed is what its SHA256SUMS lists, so the list is capsule-cli's, not a copy here. $T
# is the newest of its releases whose judge was built for this core; each plugin is checked against SHA256SUMS, like the core,
# and against the core's version before anything is installed.
cli_releases=$(published_capsule_cli_releases) || exit 1
T=
for t in $cli_releases; do
  mkdir "$D/probe-$t"
  gh release download "$t" -R action-state-group/capsule-cli -D "$D/probe-$t" -p SHA256SUMS
  # an older release without a judge is no candidate; one that lists it has it checked like any other download
  if ! grep -q " capsulectl-judge-$t-$P\$" "$D/probe-$t/SHA256SUMS"; then tried="${tried:+$tried, }$t lists no judge"; continue; fi
  gh release download "$t" -R action-state-group/capsule-cli -D "$D/probe-$t" -p "capsulectl-judge-$t-$P"
  (cd "$D/probe-$t" && grep " capsulectl-judge-$t-$P\$" SHA256SUMS | shasum -a 256 -c)
  chmod +x "$D/probe-$t/capsulectl-judge-$t-$P"
  seen=$("$D/probe-$t/capsulectl-judge-$t-$P" cli-plugin-metadata | jq -r '.core_version // empty')
  if [ "$seen" = "$CORE_V" ]; then T=$t; break; fi
  tried="${tried:+$tried, }$t built for ${seen:-no core}"
done
[ -n "$T" ] || { echo "none of capsule-cli's published releases (${tried:-none}) has a judge built for capsulectl $CORE_V, the core of evidencebook capsulectl/$V" >&2; exit 1; }
CLI_PLUGIN_V=$T
gh release download "$T" -R action-state-group/capsule-cli -D "$D" -p SHA256SUMS -p "capsulectl-*-$T-$P"
PLUGINS=$(awk -v pre="capsulectl-" -v suf="-$T-$P" '
  { f = $2 }
  length(f) > length(pre) + length(suf) && substr(f, 1, length(pre)) == pre && substr(f, length(f) - length(suf) + 1) == suf {
    n = substr(f, length(pre) + 1, length(f) - length(pre) - length(suf))
    if (n ~ /^[a-z][a-z0-9-]*$/ && length(n) <= 63 && n != "book") print n
  }' "$D/SHA256SUMS")
for n in "${REQUIRED_PLUGINS[@]}"; do
  grep -qx "$n" <<<"$PLUGINS" || { echo "capsule-cli $T lists no capsulectl-$n plugin in its SHA256SUMS; the quickstart needs it (steps 8 and 9)" >&2; exit 1; }
done
for n in $PLUGINS; do
  (cd "$D" && grep " capsulectl-$n-$T-$P\$" SHA256SUMS | shasum -a 256 -c)
  install -m 755 "$D/capsulectl-$n-$T-$P" "$D/bin/capsulectl-$n"
  seen=$("$D/bin/capsulectl-$n" cli-plugin-metadata | jq -r '.core_version // empty')
  [ "$seen" = "$CORE_V" ] || { echo "capsule-cli $T's capsulectl-$n was built for capsulectl ${seen:-no core}, not $CORE_V; nothing is installed" >&2; exit 1; }
done
gh release download "capsulectl/$V" -R action-state-group/evidencebook -D "$D/book" -p "capsulectl-$CORE_V-$P" -p "capsulectl-book-$V-$P" -p "standard-history-$V.tar.gz"
(cd "$D/book" && grep " capsulectl-$CORE_V-$P\$" SHA256SUMS | shasum -a 256 -c)
(cd "$D/book" && grep " capsulectl-book-$V-$P\$" SHA256SUMS | shasum -a 256 -c)
(cd "$D/book" && grep " standard-history-$V.tar.gz\$" SHA256SUMS | shasum -a 256 -c)
mkdir -p ~/.local/bin ~/.local/lib/capsulectl/plugins
# the view the plugin declares goes in first, so `capsulectl plugin ls` has nothing refused
tar -xzf "$D/book/standard-history-$V.tar.gz" -C ~/.local/lib/capsulectl/plugins
install -m 755 "$D/book/capsulectl-$CORE_V-$P" ~/.local/bin/capsulectl
~/.local/bin/capsulectl plugin install "$D/book/capsulectl-book-$V-$P" | version_check_line
cli_plugins_install || { echo "capsulectl does not load capsule-cli $T's plugins just installed (capsulectl plugin ls says why)" >&2; exit 1; }
book_ok || { echo "capsulectl does not load the book plugin just installed at $V, or refuses its view (capsulectl plugin ls says why)" >&2; exit 1; }
refused_note
echo "capsulectl $CORE_V, the capsulectl-book plugin $V and capsule-cli $T's plugins: installed in ~/.local/bin"
