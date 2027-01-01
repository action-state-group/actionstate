# SPDX-License-Identifier: Apache-2.0
"""examples/ard/setup.sh (evidencebook-skills#364): shellcheck, and the script run with a temporary HOME and stand-in
commands on PATH (brew, git, go, npm, curl, Goose's tools), so each test sees what the script would install, build or
download, and what it leaves alone when everything is already at its pin. The curl stand-in serves a stand-in capsulectl
release (real files and a real SHA256SUMS, #435)."""
from __future__ import annotations

import hashlib
import io
import json
import os
import re
import shlex
import shutil
import stat
import subprocess
import sys
import tarfile
import time
from pathlib import Path

import pytest

HERE = Path(__file__).resolve().parents[1]
SCRIPT = HERE / "setup.sh"
TEXT = SCRIPT.read_text()
# What the stand-in GitHub says is the latest (setup.sh floats what is ours, #513); the third-party versions are the script's own.
PIN = {"CAPSULECTL_VERSION": "v0.1.7", "EVIDENCEBOOK_PIN": "e" * 40, "CAPSULE_CLI_PIN": "c" * 40,
       "CAPSULE_ENGINE_PIN": "d" * 40, "CAPSULE_ENGINE_TAG": "go/v0.9.0",
       **{k: re.search(rf"^{name}=(\S+)$", (HERE.parents[1] / "examples/release-set.pin").read_text(), re.M).group(1)
          for k, name in (("GOOSE_VERSION", "goose"), ("ACP_VERSION", "acp"))}}
CORE_V = PIN["CAPSULECTL_VERSION"]
OLD_V, OLD_CLI, OLD_EB = "v0.1.0-main.052a8a6a", "052a8a6a7de4360a9e18b1269ba558bf71d0fef2", "f" * 40  # the pins before #435
ORG = "https://github.com/action-state-group"
MAIN = "a" * 40  # where the stand-in origin/main of evidencebook-skills is

JQ = shutil.which("jq")
pytestmark = pytest.mark.skipif(not JQ or not Path("/bin/bash").exists(), reason="the script needs jq and /bin/bash")

# Each stand-in logs its arguments to $STUB_LOG, one line per call (brew also logs whether it may upgrade anything).
STUBS = {
    "uname": 'case "$1" in -s) echo Darwin ;; -m) echo arm64 ;; *) echo Darwin ;; esac',
    "lsof": "exit 0",
    # Goose runs while $STUB_DIR/running is there: open -a starts it, a quit through osascript ends it
    "pgrep": '[ -f "$STUB_DIR/running" ] && echo 4242',
    # reset reads the executable of each process pgrep lists (#1014)
    "ps": 'case "$*" in *"comm= -p 4242") echo /Applications/Goose.app/Contents/MacOS/Goose ;; *) exec /bin/ps "$@" ;; esac',
    "osascript": 'echo "osascript $*" >>"$STUB_LOG"; rm -f "$STUB_DIR/running"',
    # the person's step 8: the demo Goose starts, and the provider is chosen in it on the try $STUB_DIR/choose-on names
    "open": r'''echo "open $1 $2" >>"$STUB_LOG"; touch "$STUB_DIR/running"
n=$(( $(cat "$STUB_DIR/opened" 2>/dev/null || echo 0) + 1 )); echo $n >"$STUB_DIR/opened"
[ "$n" != "$(cat "$STUB_DIR/choose-on" 2>/dev/null)" ] \
  || echo "active_provider: google" >>"$HOME/.config/ard-commerce-goose/config/config.yaml"''',
    "ditto": 'echo "ditto $*" >>"$STUB_LOG"; exit 1',
    # a release file under $STUB_DIR/releases/<repository>/<tag>/ is served; anything else is not reached
    "curl": r'''echo "curl $*" >>"$STUB_LOG"
args=" $* "; url=${!#}; out=""; while [ $# -gt 0 ]; do [ "$1" != -o ] || out=$2; shift; done
# curl -O (or -fsSLO) saves the file under the URL's own name in the current folder
case "$args" in *" -O "*|*" -fsSLO "*) out=${url##*/} ;; esac
rel=${url#https://github.com/action-state-group/}; rel=${rel/\/releases\/download\//\/}
# the set's capsule-viewer npm package, served from $STUB_DIR/npm-registry/
case "$url" in https://registry.npmjs.org/*) f="$STUB_DIR/npm-registry/${url##*/}"; [ -f "$f" ] && { cp "$f" "$out"; exit 0; }; echo "curl: (6) no such package" >&2; exit 6 ;; esac
# $STUB_DIR/curl-fail holds a URL fragment that cannot be reached (no network); -w asks for the status code of a probe
[ ! -s "$STUB_DIR/curl-fail" ] || case "$url" in *"$(cat "$STUB_DIR/curl-fail")"*) echo "curl: (6) Could not resolve host" >&2; exit 6 ;; esac
# $STUB_DIR/curl-interrupt holds a URL fragment whose download the person stops with Ctrl-C: SIGINT to the whole process group
[ ! -s "$STUB_DIR/curl-interrupt" ] || case "$url" in *"$(cat "$STUB_DIR/curl-interrupt")"*) kill -INT 0; sleep 1; exit "$(cat "$STUB_DIR/curl-interrupt-status" 2>/dev/null || echo 130)" ;; esac
case "$args" in *" -w "*) if [ "$rel" != "$url" ] && [ -f "$STUB_DIR/releases/$rel" ]; then printf 200; else printf 404; fi; exit 0 ;; esac
if [ "$rel" != "$url" ] && [ -f "$STUB_DIR/releases/$rel" ]; then cp "$STUB_DIR/releases/$rel" "${out:-/dev/stdout}"; exit 0; fi
echo "curl: (6) Could not resolve host" >&2; exit 6''',
    # the viewer's `npm run build` (in report/viewer/ts/ of the evidencebook checkout) writes dist/history-view.iife.js and its
    # .sha256, here a script naming the commit the checkout is at; $STUB_DIR/fail-npm makes the build fail
    "npm": r'''echo "npm $*" >>"$STUB_LOG"
[ ! -f "$STUB_DIR/fail-npm" ] || { echo "npm: build failed" >&2; exit 1; }
case "$1 $2 $4" in "install --prefix @action-state-group/capsule-viewer@"*)  # the viewer's words command, installed under the prefix
  mkdir -p "$3/node_modules/.bin" "$3/node_modules/@action-state-group/capsule-viewer"
  printf '{"version": "%s"}' "${4##*@}" >"$3/node_modules/@action-state-group/capsule-viewer/package.json"
  printf '#!/bin/sh\necho words\n' >"$3/node_modules/.bin/capsule-viewer-words"; chmod +x "$3/node_modules/.bin/capsule-viewer-words" ;;
esac
case "$1 $2 $4" in "pack --ignore-scripts "*) : >"$4/words.tgz" ;; "install --prefix "*/words.tgz)
  # the package carries a release's version number; $STUB_DIR/stop-words-install fails it after the files are written
  mkdir -p "$3/node_modules/.bin" "$3/node_modules/@action-state-group/capsule-viewer"
  printf '{"version": "%s"}' "$(cat "$STUB_DIR/words-version" 2>/dev/null)" >"$3/node_modules/@action-state-group/capsule-viewer/package.json"; printf '#!/bin/sh\necho main-words\n' >"$3/node_modules/.bin/capsule-viewer-words"; chmod +x "$3/node_modules/.bin/capsule-viewer-words"
  [ ! -f "$STUB_DIR/stop-words-install" ] || exit 1 ;;
esac
if [ "$1 $2" = "run build" ] && [ -d ../../../.git ]; then mkdir -p dist
  printf 'script-%s' "$(cat ../../../.git/HEAD-stub)" >dist/history-view.iife.js
  (cd dist && shasum -a 256 history-view.iife.js >history-view.iife.js.sha256); fi''',
    "security": '[ ! -f "$STUB_DIR/no-keychain" ]',
    "plutil": 'cat "$STUB_DIR/goose-version" 2>/dev/null || exit 1',
    "claude": 'echo "claude $*" >>"$STUB_LOG"; [ "$1 $2" = "auth status" ] && echo \'{"loggedIn": true}\'',
    "python3": f'''[ "$1 $2" != "-m venv" ] || {{ echo "python3 $*" >>"$STUB_LOG"; exit 0; }}
exec {sys.executable} "$@"''',
    "jq": f'exec {JQ} "$@"',
    # brew install <formula> puts that formula's stand-in on PATH
    "brew": r'''echo "brew $*" >>"$STUB_LOG"
[ "$1" != install ] || [ "$HOMEBREW_NO_INSTALL_UPGRADE$HOMEBREW_NO_INSTALLED_DEPENDENTS_CHECK" = 11 ] \
  || echo "brew may upgrade" >>"$STUB_LOG"
case "$1" in
  --prefix) echo "$STUB_DIR/brew-prefix" ;;
  install) f=${!#}; for c in $(cat "$STUB_DIR/templates/formula-$f" 2>/dev/null || echo "$f"); do
             cp "$STUB_DIR/templates/$c" "$STUB_DIR/$c" 2>/dev/null || printf '#!/bin/bash\nexit 0\n' >"$STUB_DIR/$c"
             chmod +x "$STUB_DIR/$c"; done ;;
esac''',
    "go": r'''echo "go $*" >>"$STUB_LOG"
if [ "$1 $2" = "version -m" ]; then
  [ -f "$3" ] || exit 1
  case "$(cat "$3")" in
    v*) echo "	mod	github.com/action-state-group/actionstate/engine/go	$(cat "$3")	h1:stub=" ;;  # go install pkg@version
    *) echo "	build	vcs.revision=$(cat "$3")"; echo "	build	vcs.modified=false" ;;
  esac
fi
if [ "$1" = install ] && [ -n "${GOBIN:-}" ]; then  # go install pkg@version: the binary reports that module version
  mkdir -p "$GOBIN"; last=${!#}; case "$last" in *@*) printf '%s\n' "${last##*@}" >"$GOBIN/capsule-engine" ;; esac
fi
if [ "$1 $2" = "mod edit" ] && [ "$3" = -json ]; then  # go mod edit -json F: the replace lines the stand-in wrote, as Go prints them
  sed -n 's/^replace \(.*\) => \(.*\)$/{"Replace":[{"Old":{"Path":"\1"},"New":{"Path":"\2"}}]}/p' "$4" | head -1
elif [ "$1 $2" = "mod edit" ]; then  # go mod edit -modfile=F -replace M=P: F gets the replace line (or the edit fails)
  [ ! -f "$STUB_DIR/fail-modedit" ] || { echo "go: cannot edit" >&2; exit 1; }
  f=${3#-modfile=}; echo "replace ${5%%=*} => ${5#*=}" >>"$f"
fi
if [ "$1" = build ]; then
  repo=$(basename "$PWD"); [ "$repo" != go ] || repo=$(basename "$(dirname "$PWD")")
  [ ! -f "$STUB_DIR/fail-build-$repo" ] || { echo "go build: $repo does not compile" >&2; exit 1; }
  out=""; ld=""; shift
  while [ $# -gt 0 ]; do case "$1" in -o) out=$2; shift ;; -ldflags) ld=$2; shift ;; esac; shift; done
  if [ "$repo" = capsulectl ]; then  # capsulectl (capsule-evidence's, built in evidencebook/capsulectl): its version and commit are the -X flags
    v=$(sed -n 's/.*CLIVersion=\([^ ]*\).*/\1/p' <<<"$ld"); c=$(sed -n 's/.*CLICommit=\([^ ]*\).*/\1/p' <<<"$ld")
    mkdir -p "$(dirname "$out")"; printf '#!/bin/bash\n%s\n' "$(cat "$STUB_DIR/core-body" | sed "s/@V@/$v/; s/@C@/$c/")" >"$out"; chmod +x "$out"
  else  # capsule-engine, built in evidencebook/engine/go: the binary holds the commit it was built at
    cat ../../.git/HEAD-stub >"$out"
  fi
fi''',
    # a checkout is a folder with .git/HEAD-stub (its commit) and, when it has changes, .git/dirty
    "git": r'''echo "git $*" >>"$STUB_LOG"
if [ "$1" = clone ]; then d=${!#}; mkdir -p "$d/.git"; echo 0000 >"$d/.git/HEAD-stub"; exit 0; fi
if [ "$1" = ls-remote ] && [ "${!#}" = refs/heads/main ]; then  # a repository's main: $STUB_DIR/mains/<repo>
  repo=${@: -2:1}; repo=${repo##*/}; repo=${repo%.git}; c=$(cat "$STUB_DIR/mains/$repo" 2>/dev/null) && printf '%s\trefs/heads/main\n' "$c"; exit 0
fi
if [ "$1" = ls-remote ]; then  # tags of a repository: $STUB_DIR/tags/<repo> lists them, tagcommits/<repo>/<tag, / as _> holds a commit
  shift; [ "$1" != --tags ] || { tags=1; shift; }
  repo=${1##*/}; shift
  if [ -n "${tags:-}" ]; then pre=${1#refs/tags/}; pre=${pre%v\*}
    while read -r t; do case "$t" in "$pre"v*) printf '%s\trefs/tags/%s\n' "$(cat "$STUB_DIR/tagcommits/$repo/${t//\//_}")" "$t" ;; esac; done <"$STUB_DIR/tags/$repo"
  else t=${1#refs/tags/}; c=$(cat "$STUB_DIR/tagcommits/$repo/${t//\//_}" 2>/dev/null) && printf '%s\t%s\n' "$c" "$1"; fi
  exit 0
fi
[ "$1" = -C ] || exit 0
d=$2; shift 2
case "$1" in
  rev-parse) if [ "$2" = --show-toplevel ]; then echo "${d%/report/viewer}"; elif [ "$2" = --show-prefix ]; then echo report/viewer/
    elif [ "$2" = HEAD ] && [ "${d%/report/viewer}" != "$d" ]; then cat "${d%/report/viewer}/.git/HEAD-stub"
    elif [ "$2" = HEAD ]; then cat "$d/.git/HEAD-stub"; elif [ "$2" = --short=7 ]; then cut -c1-7 "$d/.git/HEAD-stub"; else cat "$d/.git/main-stub" 2>/dev/null || echo "$STUB_MAIN"; fi ;;
  status) cat "$d/.git/dirty" 2>/dev/null; true ;;
  checkout) echo "${!#}" >"$d/.git/HEAD-stub" ;;
  worktree) if [ "$2" = add ]; then t=${@: -2:1}; mkdir -p "$t/report/viewer/go" "$t/report/viewer/scripts"
    echo "module github.com/action-state-group/capsule-viewer/go" >"$t/report/viewer/go/go.mod"
    printf '#!/bin/sh\necho "pageruntime $* in $(pwd)" >>"$STUB_LOG"\n' >"$t/report/viewer/scripts/pageruntime.sh"
    chmod +x "$t/report/viewer/scripts/pageruntime.sh"; fi ;;
esac''',
}
FORMULA = {"node": "node npm", "rust": "cargo", "tmux": "tmux", "gnu-tar": "gtar"}
EXTENSIONS = ("developer", "computercontroller", "skills")


def _exe(path: Path, body: str) -> None:
    path.write_text("#!/bin/bash\n" + body + "\n")
    path.chmod(path.stat().st_mode | stat.S_IXUSR)


def _core(version: str, commit: str) -> str:
    """A capsulectl stand-in: its version, an empty plugin list, and `plugin install`, which copies the plugin into the
    plugin folder, executable (capsule-cli cli/plugin_install.go stages it 0755), under its name without the version
    and platform."""
    return f'''case "$1" in
  --version) echo "capsulectl {version} (commit {commit})" ;;
  plugin) case "$2" in
    ls) echo '{{"plugins": [], "refused": []}}' ;;
    install) echo "capsulectl $*" >>"$STUB_LOG"; n=$(basename "$3"); n=${{n%%-v[0-9]*}}
             install -m 0755 "$3" "$HOME/.local/lib/capsulectl/plugins/$n" ;;
  esac ;;
esac'''


def _plugin(name: str, version: str, commit: str) -> str:
    return f'echo "capsulectl-{name} {version} (commit {commit})"'


def _tgz(top: str) -> bytes:
    """A view tarball: one folder with one file, as the release's standard-history and deal-view tarballs hold."""
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w:gz") as tar:
        d = tarfile.TarInfo(top)
        d.type, d.mode = tarfile.DIRTYPE, 0o755
        tar.addfile(d)
        f = tarfile.TarInfo(f"{top}/view.css")
        f.size = 4
        tar.addfile(f, io.BytesIO(b"x{}\n"))
    return buf.getvalue()


def _engine_body(v: str) -> str:
    return f"#!/bin/bash\n# capsule-engine asset of capsulectl {v}\n"


def _launcher_body(v: str) -> str:
    return f"#!/bin/bash\n# capsulectl-actionstate asset of capsulectl {v}\n"


def _engine_digest(v: str = CORE_V) -> str:
    """The SHA-256 the stand-in release's SHA256SUMS lists for its darwin-arm64 capsule-engine asset."""
    return hashlib.sha256(_engine_body(v).encode()).hexdigest()


def _release(stubs: Path, v: str = CORE_V, cli: str = PIN["CAPSULE_CLI_PIN"], eb: str = PIN["EVIDENCEBOOK_PIN"]) -> dict[str, Path]:
    """The stand-in release at the pins: capsule-cli's and evidencebook's, each with its SHA256SUMS; returns each
    file's path by name."""
    files = {
        ("capsule-cli", v): {f"capsulectl-{v}-darwin-arm64": "#!/bin/bash\n" + _core(v, cli) + "\n"},
        ("evidencebook", f"capsulectl/{v}"): {
            # the release carries the core too (capsule-cli's releases stop attaching it, capsule-cli#885); the READMEs take it from here
            f"capsulectl-{v}-darwin-arm64": "#!/bin/bash\n" + _core(v, cli) + "\n",
            **{f"capsulectl-{n}-{v}-darwin-arm64": "#!/bin/bash\n" + _plugin(n, v, eb) + "\n"
               for n in ("book", "deal")},
            f"standard-history-{v}.tar.gz": _tgz("standard-history-module"),
            f"deal-view-{v}.tar.gz": _tgz("capsulectl-deal.d"),
            f"deal-skill-{v}.tar.gz": _tgz("skills"),  # in the release, not installed
            f"capsulectl-actionstate-{v}-darwin-arm64": _launcher_body(v),
            f"capsule-engine-{v}-darwin-arm64": _engine_body(v),
            f"capsule-engine-{v}-linux-amd64": "#!/bin/bash\n# not this machine's\n",
        },
    }
    paths = {}
    for (repo, tag), named in files.items():
        d = stubs / "releases" / repo / tag
        d.mkdir(parents=True)
        sums = []
        for name, body in named.items():
            data = body.encode() if isinstance(body, str) else body
            (d / name).write_bytes(data)
            sums.append(f"{hashlib.sha256(data).hexdigest()}  {name}")
            paths[name] = d / name
        (d / "SHA256SUMS").write_text("\n".join(sums) + "\n")
        paths[f"{repo}/SHA256SUMS"] = d / "SHA256SUMS"
    return paths


VIEWER_VERSION = "0.35.0"


def _viewer_body(v: str) -> bytes:
    return f"/* History script of capsulectl {v}'s set */\n".encode()


def _set(stubs: Path, number: int, v: str, cli: str, eb: str) -> None:
    """The stand-in release set naming that release: the sha256 of every file the stand-in release holds, and the
    stand-in capsule-viewer npm package's History script."""
    def assets(repo: str, tag: str) -> dict:
        return {f.name: hashlib.sha256(f.read_bytes()).hexdigest() for f in (stubs / "releases" / repo / tag).iterdir()}
    (stubs / "npm-registry").mkdir(exist_ok=True)
    body = _viewer_body(v)
    with tarfile.open(stubs / "npm-registry" / f"capsule-viewer-{VIEWER_VERSION}.tgz", "w:gz") as tar:
        info = tarfile.TarInfo("package/dist/history-view.iife.js")
        info.size = len(body)
        tar.addfile(info, io.BytesIO(body))
    (stubs / "set.json").write_text(json.dumps({"release_set": number, "components": {
        "capsule-cli": {"commit": cli, "tag": v, "assets": assets("capsule-cli", v)},
        "capsulectl": {"commit": eb, "tag": f"capsulectl/{v}", "assets": assets("evidencebook", f"capsulectl/{v}")},
        "capsule-viewer-ts": {"npm": {"package": "@action-state-group/capsule-viewer", "version": VIEWER_VERSION,
                                      "files": {"dist/history-view.iife.js": hashlib.sha256(body).hexdigest()}}}}}))


def _config(provider: str | None, on: bool) -> str:
    lines = ["extensions:"]
    for name in EXTENSIONS:
        lines += [f"  {name}:", f"    enabled: {'true' if on else 'false'}", "    type: builtin"]
    # the scheduler sits among the extensions, as in Goose's own file, so the tests see set-up leave it on (#1898 F2)
    lines += ["  scheduler:", "    enabled: true"]
    if provider:
        lines.append(f"active_provider: {provider}")
    return "\n".join(lines) + "\n"


@pytest.fixture
def mac(tmp_path):
    """A set-up Mac: every tool on PATH, every checkout and build at its pin, the demo Goose on an API-key provider
    with every extension off."""
    home = tmp_path / "home with space"
    stubs = tmp_path / "stubs"
    (stubs / "templates").mkdir(parents=True)
    log = tmp_path / "calls.log"
    log.touch()
    for name, body in STUBS.items():
        _exe(stubs / name, body)
    for name in ("git", "jq", "node", "npm", "tmux", "go", "cargo"):
        _exe(stubs / "templates" / name, STUBS.get(name, "exit 0"))
    for formula, cmds in FORMULA.items():
        (stubs / "templates" / f"formula-{formula}").write_text(cmds)
    for name in ("node", "tmux", "gtar"):
        _exe(stubs / name, "exit 0")
    (stubs / "core-body").write_text(_core("@V@", "@C@"))
    (stubs / "goose-version").write_text(PIN["GOOSE_VERSION"] + "\n")

    demo = home / "ard-demo"
    skills = demo / "evidencebook-skills"
    (skills / ".git").mkdir(parents=True)
    (skills / ".git" / "HEAD-stub").write_text(MAIN + "\n")
    (skills / "examples").symlink_to(HERE.parent)  # the checkout's copy of the script is the one under test
    (skills / "scripts").symlink_to(HERE.parents[1] / "scripts")  # and the helper it sources for the latest release
    (skills / ".venv" / "bin").mkdir(parents=True)
    # with $STUB_DIR/venv-cut the venv was cut short: no pip and no packages, until pip installs them
    # the witness check (witness_check.py) says $STUB_DIR/witness-out and exits with $STUB_DIR/witness-rc
    _exe(skills / ".venv" / "bin" / "python", f'''case "${{1:-}}" in */testbed.py) echo "testbed.py $*" >>"$STUB_LOG"
  echo "marker pid=$$ $(cat "${{ARD_DEMO_DIR:-$HOME/ard-demo}}/.main-resolved" 2>/dev/null)" >>"$STUB_LOG"; exit 0 ;; */witness_check.py)
  echo "witness-check $ARD_EVIDENCEBOOK $CAPSULECTL_DEAL" >>"$STUB_LOG"
  cat "$STUB_DIR/witness-out" 2>/dev/null || echo "Action State's witness took a test stamp."
  exit "$(cat "$STUB_DIR/witness-rc" 2>/dev/null || echo 0)" ;;
esac
if [ -f "$STUB_DIR/venv-cut" ]; then
  case "$1 ${{2:-}}" in
    "-m pip") echo "venv pip $3" >>"$STUB_LOG"; [ "$3" != --version ] || exit 1; rm -f "$STUB_DIR/venv-cut"; exit 0 ;;
    "- "*) exit 1 ;;
  esac
fi
exec {sys.executable} "$@"''')
    for repo, pin in (("evidencebook", "EVIDENCEBOOK_PIN"), ("capsule-engine", "CAPSULE_ENGINE_PIN")):
        (demo / repo / ".git").mkdir(parents=True)
        (demo / repo / ".git" / "HEAD-stub").write_text(PIN[pin] + "\n")
    (demo / "bin").mkdir()
    # a release set-up's engine is the release's asset: this file is that asset's content (the digest is what is compared)
    (demo / "bin" / "capsule-engine").write_text(_engine_body(CORE_V))
    (demo / "bin" / "capsule-engine").chmod(0o755)
    # and the rules-check launcher is the release's asset beside it, never one of the plugins
    (demo / "bin" / "capsulectl-actionstate").write_text(_launcher_body(CORE_V))
    (demo / "bin" / "capsulectl-actionstate").chmod(0o755)
    (demo / "viewer-set").mkdir()  # the History script a release set-up put there, from the set at the start
    (demo / "viewer-set" / "history-view.iife.js").write_bytes(_viewer_body(CORE_V))
    (demo / "viewer-set" / "history-view.iife.js.sha256").write_text(
        f"{hashlib.sha256(_viewer_body(CORE_V)).hexdigest()}  history-view.iife.js\n")
    (demo / "viewer-set" / "set").write_text("2\n")
    words = demo / "viewer-words" / "node_modules"  # the viewer's words command a release set-up installed (evidencebook#1780)
    (words / ".bin").mkdir(parents=True)
    (words / "@action-state-group" / "capsule-viewer").mkdir(parents=True)
    (words / "@action-state-group" / "capsule-viewer" / "package.json").write_text(f'{{"version": "{VIEWER_VERSION}"}}')
    (words / ".bin" / "capsule-viewer-words").write_text("#!/bin/sh\necho words\n")
    (words / ".bin" / "capsule-viewer-words").chmod(0o755)
    acp = demo / "acp" / "node_modules"
    (acp / "@agentclientprotocol" / "claude-agent-acp").mkdir(parents=True)
    (acp / "@agentclientprotocol" / "claude-agent-acp" / "package.json").write_text(
        json.dumps({"version": PIN["ACP_VERSION"]}))
    (acp / ".bin").mkdir()
    _exe(acp / ".bin" / "claude-agent-acp", "exit 0")

    local_bin, plugins = home / ".local" / "bin", home / ".local" / "lib" / "capsulectl" / "plugins"
    local_bin.mkdir(parents=True)
    plugins.mkdir(parents=True)
    _exe(local_bin / "capsulectl", _core(CORE_V, PIN["CAPSULE_CLI_PIN"]))
    for name in ("book", "deal"):
        _exe(plugins / f"capsulectl-{name}", _plugin(name, CORE_V, PIN["EVIDENCEBOOK_PIN"]))
    (plugins / "standard-history-module").mkdir()
    (plugins / "capsulectl-deal.d").mkdir()

    goose = home / ".config" / "ard-commerce-goose" / "config"
    goose.mkdir(parents=True)
    (goose / "config.yaml").write_text(_config("openai", on=False))

    # The system directories come in as links, without the tools the stand-ins replace: a runner's own go or git in
    # /usr/bin must not make a "missing" tool look installed (evidencebook-skills#365's main run on Linux).
    system = tmp_path / "system"
    system.mkdir()
    replaced = set(STUBS) | {"git", "jq", "node", "npm", "tmux", "go", "cargo"}
    for d in ("/usr/bin", "/bin", "/usr/sbin", "/sbin"):
        for tool in sorted(Path(d).iterdir()) if Path(d).is_dir() else ():
            link = system / tool.name
            if tool.name not in replaced and not link.exists() and not link.is_symlink():
                link.symlink_to(tool)

    env = {"HOME": str(home), "PATH": f"{stubs}:{system}", "STUB_LOG": str(log),
           "STUB_DIR": str(stubs), "STUB_MAIN": MAIN, "TMPDIR": str(tmp_path),
           "RS_TOOL": str(HERE / "tests" / "fake_release_set")}

    class Mac:
        pass
    m = Mac()
    m.home, m.demo, m.stubs, m.log, m.env, m.goose_config = home, demo, stubs, log, env, goose / "config.yaml"
    m.local_bin, m.plugins, m.release = local_bin, plugins, _release(stubs)
    _set(stubs, 2, CORE_V, PIN["CAPSULE_CLI_PIN"], PIN["EVIDENCEBOOK_PIN"])

    def tag(repo: str, name: str, commit: str | None = None) -> None:
        """A tag the stand-in GitHub lists for ``repo``, and the commit it names (none: listed, but no commit)."""
        (stubs / "tags").mkdir(exist_ok=True)
        with (stubs / "tags" / repo).open("a") as f:
            f.write(name + "\n")
        if commit:
            (stubs / "tagcommits" / repo).mkdir(parents=True, exist_ok=True)
            (stubs / "tagcommits" / repo / name.replace("/", "_")).write_text(commit + "\n")
    m.tag = tag
    v = CORE_V
    tag("evidencebook", f"capsulectl/{v}", PIN["EVIDENCEBOOK_PIN"])
    tag("evidencebook", "capsulectl/v0.1.6", "6" * 40)  # older, not wanted
    tag("evidencebook", "capsulectl/v0.1.8-rc1", "8" * 40)  # a pre-release is never the latest
    tag("evidencebook", "v9.9.9", "9" * 40)  # not a capsulectl tag
    tag("capsule-cli", v, PIN["CAPSULE_CLI_PIN"])
    tag("capsule-engine", PIN["CAPSULE_ENGINE_TAG"], PIN["CAPSULE_ENGINE_PIN"])
    tag("capsule-engine", "go/v0.8.0", "8" * 40)
    tag("capsule-engine", "go/v1.0.0-rc2", "2" * 40)
    tag("capsule-engine", "v7.7.7", "7" * 40)  # not a go/ tag
    def add_release(ver: str, cli: str, eb: str, number: int = 3) -> None:
        _release(stubs, ver, cli, eb)
        tag("evidencebook", f"capsulectl/{ver}", eb)
        tag("capsule-cli", ver, cli)
        _set(stubs, number, ver, cli, eb)  # a newer set that carries it
    m.add_release = add_release

    def run(stdin: str | None = None, *args: str, script: Path = SCRIPT, extra_env: dict | None = None, **kw) -> subprocess.CompletedProcess:
        log.write_text("")
        return subprocess.run(["/bin/bash", str(script), *args], env={**env, **(extra_env or {})}, capture_output=True, text=True, timeout=120,
                              input=stdin if stdin is not None else "", **kw)
    m.run = run
    m.calls = lambda: log.read_text().splitlines()
    return m


@pytest.fixture
def fresh(mac):
    """A Mac with no capsulectl yet (so the next run installs what is latest), everything else set up."""
    shutil.rmtree(mac.home / ".local")
    return mac


# (a lookup of a release's SHA256SUMS, printed and not saved, is a read like the probes, not a download)
CHANGES = re.compile(r"^(brew install|git clone|git -C \S+ checkout|go build|curl (?!-sSIL |-fsSL \S+/SHA256SUMS$)|npm install|npm ci|npm run|osascript|ditto"
                     r"|capsulectl plugin install)")


def test_shellcheck():
    if not shutil.which("shellcheck"):
        pytest.skip("shellcheck is not installed")
    # setup.sh sources examples/latest_release.sh from its checkout (#515), so the helper is checked here as well, and so is main_viewer.sh (#525)
    run = subprocess.run(["shellcheck", str(SCRIPT), str(HERE / "main_viewer.sh"), str(HERE / "release_set.sh"),
                          str(HERE.parents[1] / "examples" / "latest_release.sh")],
                         capture_output=True, text=True)
    assert run.returncode == 0, run.stdout


@pytest.mark.parametrize("version_line, exit_code, at_pin", [
    ("capsulectl v1 (commit abc)", 0, True),
    ("capsulectl v0 (commit abc)", 0, False),
    ("capsulectl v1 (commit abc)", 7, False),
])
def test_a_version_check_reads_all_of_the_output_under_pipefail(tmp_path, version_line, exit_code, at_pin):
    """capsulectl_at_pin (#1129): a match followed by more output than a pipe holds still matches, since grep reads to
    the end and the producer is not cut off by SIGPIPE; no match, or a producer that fails after a match, does not."""
    function = re.search(r"^capsulectl_at_pin\(\) \{$.*?^\}$", TEXT, re.M | re.S).group(0)
    bin_dir, plugins = tmp_path / "bin", tmp_path / "plugins"
    for d in (bin_dir, plugins / "standard-history-module", plugins / "capsulectl-deal.d"):
        d.mkdir(parents=True)
    more = "head -c 200000 /dev/zero | tr '\\0' x"
    _exe(bin_dir / "capsulectl", f"""case "$1" in
  --version) echo "{version_line}" && {more} && exit {exit_code} ;;
  plugin) echo '{{"refused": []}}' ;;
esac""")
    for name in ("book", "deal"):
        _exe(plugins / f"capsulectl-{name}", f'echo "capsulectl-{name} v1 (commit def)" && {more}')
    env = {**os.environ, "LOCAL_BIN": str(bin_dir), "PLUGINS": str(plugins), "CORE_V": "v1", "PLUGIN_V": "v1",
           "CAPSULE_CLI_COMMIT": "abc", "EVIDENCEBOOK_COMMIT": "def",
           "MAIN_MODE": "1"}  # main's core is not a release file, so no digest is compared
    run = subprocess.run(["/bin/bash", "-c", f"set -euo pipefail\n{function}\ncapsulectl_at_pin"], env=env,
                         capture_output=True, text=True)
    assert (run.returncode == 0) is at_pin, run.stderr


def test_a_set_up_mac_is_left_as_it_is(mac):
    before = mac.goose_config.read_bytes()
    run = mac.run()  # no keyboard: if it asked anything, it would stop
    assert run.returncode == 0, run.stdout + run.stderr
    assert [c for c in mac.calls() if CHANGES.match(c)] == []
    # evidencebook-skills follows main, so it is fetched to see where main is; the pinned ones are not even fetched
    assert [c for c in mac.calls() if " fetch" in c] == [f"git -C {mac.demo}/evidencebook-skills fetch -q --prune origin"]
    assert mac.goose_config.read_bytes() == before
    assert "Installing" not in run.stdout and "Building" not in run.stdout
    assert f"already installed ({CORE_V})" in run.stdout and "Goose extensions: already all off except the scheduler" in run.stdout
    assert (f"Set-up is done at evidencebook-skills {MAIN[:7]}, capsulectl {CORE_V} (capsule-cli "
            f"{PIN['CAPSULE_CLI_PIN'][:7]}, plugins built from evidencebook {PIN['EVIDENCEBOOK_PIN'][:7]}), capsule-engine asset "
            f"capsule-engine-{CORE_V}-darwin-arm64 (sha256 {_engine_digest()[:7]}), Goose Desktop {PIN['GOOSE_VERSION']}, provider OpenAI.") in run.stdout
    assert run.stdout.rstrip().endswith('Next: "In every terminal" in the RUNBOOK.')
    # the checks of "What you need" are printed once, before the hand-over to the checkout's copy
    assert run.stdout.count("jq: already installed") == 1


def test_a_missing_tool_is_installed_once(mac):
    (mac.stubs / "go").unlink()
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    assert "Installing Go with Homebrew (brew install go) ..." in run.stdout
    assert "brew install go" in mac.calls()
    assert "upgrades nothing you have" in run.stdout
    assert "brew may upgrade" not in mac.calls()
    run = mac.run()
    assert run.returncode == 0 and not [c for c in mac.calls() if c.startswith("brew install")]


def test_a_repository_off_its_pin_is_moved(mac):
    head = mac.demo / "evidencebook" / ".git" / "HEAD-stub"
    head.write_text("b" * 40 + "\n")
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    assert f"Setting evidencebook to {PIN['EVIDENCEBOOK_PIN'][:7]} ..." in run.stdout
    assert head.read_text().strip() == PIN["EVIDENCEBOOK_PIN"]


# ---- capsulectl from its release (#435) -------------------------------------------------------------------------------
def _downloads(mac) -> list[str]:
    # the lookup of the release's SHA256SUMS (curl -fsSL <url>, printed, no -o) is a read, not a download
    return [c.split()[-1] for c in mac.calls() if c.startswith("curl ") and "/releases/download/" in c and " -w " not in c and " -o " in c]


def _release_urls() -> list[str]:
    cli, eb = f"{ORG}/capsule-cli/releases/download/{CORE_V}", f"{ORG}/evidencebook/releases/download/capsulectl/{CORE_V}"
    return [f"{cli}/capsulectl-{CORE_V}-darwin-arm64"] + [
        f"{eb}/{f}" for f in (f"capsulectl-book-{CORE_V}-darwin-arm64", f"capsulectl-deal-{CORE_V}-darwin-arm64",
                              f"capsulectl-actionstate-{CORE_V}-darwin-arm64", f"standard-history-{CORE_V}.tar.gz", f"deal-view-{CORE_V}.tar.gz")]


def _installed(mac) -> list[str]:
    out = [subprocess.run([str(mac.local_bin / "capsulectl"), "--version"], capture_output=True, text=True).stdout]
    out += [subprocess.run([str(mac.plugins / f"capsulectl-{n}"), "--version"], capture_output=True, text=True).stdout
            for n in ("book", "deal")]
    return [line.strip() for line in out]


def _unlist(mac, component: str, name: str) -> None:
    f = mac.stubs / "set.json"
    doc = json.loads(f.read_text())
    del doc["components"][component]["assets"][name]
    f.write_text(json.dumps(doc))


def _old_pins(mac) -> None:
    """A Mac set up at the pins before #435: capsulectl and its plugins built from commits, a capsule-cli checkout."""
    _exe(mac.local_bin / "capsulectl", _core(OLD_V, OLD_CLI))
    for n in ("book", "deal"):
        _exe(mac.plugins / f"capsulectl-{n}", _plugin(n, OLD_V, OLD_EB))
    (mac.demo / "capsule-cli" / ".git").mkdir(parents=True)
    (mac.demo / "capsule-cli" / ".git" / "HEAD-stub").write_text(OLD_CLI + "\n")


def test_a_mac_at_the_old_pins_gets_the_release_and_a_rerun_downloads_nothing(mac):
    _old_pins(mac)
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    assert f"  Downloading the {CORE_V} release ...\n  Installed {CORE_V}." in run.stdout
    assert _downloads(mac) == _release_urls()  # deal-skill is in the release, not downloaded
    assert _installed(mac) == [f"capsulectl {CORE_V} (commit {PIN['CAPSULE_CLI_PIN']})"] + [
        f"capsulectl-{n} {CORE_V} (commit {PIN['EVIDENCEBOOK_PIN']})" for n in ("book", "deal")]
    assert (mac.plugins / "standard-history-module" / "view.css").is_file()
    assert (mac.plugins / "capsulectl-deal.d" / "view.css").is_file()
    # nothing is built, and capsule-cli's old checkout is neither moved nor needed
    assert not [c for c in mac.calls() if c.startswith("go build") or "capsule-cli" in c and c.startswith("git") and "ls-remote" not in c]
    run = mac.run()
    assert run.returncode == 0 and _downloads(mac) == [] and f"already installed ({CORE_V})" in run.stdout


def test_a_fresh_mac_gets_the_release(mac):
    shutil.rmtree(mac.home / ".local")
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    assert _downloads(mac) == _release_urls()
    assert _installed(mac)[0] == f"capsulectl {CORE_V} (commit {PIN['CAPSULE_CLI_PIN']})"
    assert not (mac.demo / "capsule-cli").exists()


SPLIT_CORE_V, SPLIT_CORE_COMMIT = "v0.1.99", "9" * 40


def _split_set(mac) -> Path:
    """The release set from set 6 (evidencebook#1928): the capsulectl core is capsule-evidence's own release with its own
    version, listed under capsule-evidence-capsulectl; capsule-cli no longer carries it. Returns the core's file."""
    d = mac.stubs / "releases" / "capsule-evidence" / f"capsulectl/{SPLIT_CORE_V}"
    d.mkdir(parents=True)
    core = d / f"capsulectl-{SPLIT_CORE_V}-darwin-arm64"
    core.write_text("#!/bin/bash\n" + _core(SPLIT_CORE_V, SPLIT_CORE_COMMIT) + "\n")
    f = mac.stubs / "set.json"
    doc = json.loads(f.read_text())
    del doc["components"]["capsule-cli"]
    doc["components"]["capsule-evidence-capsulectl"] = {
        "commit": SPLIT_CORE_COMMIT, "tag": f"capsulectl/{SPLIT_CORE_V}",
        "assets": {core.name: hashlib.sha256(core.read_bytes()).hexdigest()}}
    f.write_text(json.dumps(doc))
    return core


def test_a_split_set_takes_the_core_from_capsule_evidence_and_checks_its_digest(mac):
    shutil.rmtree(mac.home / ".local")
    core = _split_set(mac)
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    core_url = f"{ORG}/capsule-evidence/releases/download/capsulectl/{SPLIT_CORE_V}/{core.name}"
    assert _downloads(mac) == [core_url] + _release_urls()[1:]  # the plugins and views stay evidencebook's, at its own version
    assert not [c for c in mac.calls() if "/capsule-cli/releases/" in c], "nothing from capsule-cli's release"
    assert _installed(mac) == [f"capsulectl {SPLIT_CORE_V} (commit {SPLIT_CORE_COMMIT})"] + [
        f"capsulectl-{n} {CORE_V} (commit {PIN['EVIDENCEBOOK_PIN']})" for n in ("book", "deal")]
    assert f"capsulectl {CORE_V}, core {SPLIT_CORE_V} (capsule-evidence {SPLIT_CORE_COMMIT[:7]})" in run.stdout
    run = mac.run()
    assert run.returncode == 0 and _downloads(mac) == [] and f"already installed ({CORE_V}, core {SPLIT_CORE_V})" in run.stdout


def test_a_company_release_set_downloads_from_the_actionstate_release(mac):
    """A set whose capsulectl tag is actionstate/vX.Y.Z (evidencebook#1297): the plugins, views and engine come from that
    release of actionstate, and nothing is asked of capsule-cli or a capsulectl/ release of evidencebook."""
    shutil.rmtree(mac.home / ".local")
    core = _split_set(mac)
    shutil.copytree(mac.stubs / "releases" / "evidencebook" / f"capsulectl/{CORE_V}",
                    mac.stubs / "releases" / "actionstate" / f"actionstate/{CORE_V}")
    f = mac.stubs / "set.json"
    doc = json.loads(f.read_text())
    doc["components"]["capsulectl"]["tag"] = f"actionstate/{CORE_V}"
    f.write_text(json.dumps(doc))
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    company = f"{ORG}/actionstate/releases/download/actionstate/{CORE_V}/"
    assert _downloads(mac)[0].endswith(core.name)
    assert all(u.startswith(company) for u in _downloads(mac)[1:]), _downloads(mac)
    assert not [c for c in mac.calls() if "/capsule-cli/releases/" in c or "/evidencebook/releases/download/capsulectl/" in c]


def test_an_installed_core_that_is_not_the_file_the_set_names_is_replaced(mac):
    """Same version and commit are not enough: the installed core is the set's file by digest, or it is downloaded again."""
    shutil.rmtree(mac.home / ".local")
    core = _split_set(mac)
    assert mac.run().returncode == 0
    (mac.local_bin / "capsulectl").write_text(core.read_text() + "# same version and commit, other bytes\n")
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    assert core.name in " ".join(_downloads(mac)) and (mac.local_bin / "capsulectl").read_bytes() == core.read_bytes()


def test_a_split_sets_core_that_does_not_match_its_digest_installs_nothing(mac):
    shutil.rmtree(mac.home / ".local")
    core = _split_set(mac)
    doc = json.loads((mac.stubs / "set.json").read_text())
    doc["components"]["capsule-evidence-capsulectl"]["assets"][core.name] = "0" * 64  # the set names another file
    (mac.stubs / "set.json").write_text(json.dumps(doc))
    run = mac.run()
    assert run.returncode == 1 and not (mac.local_bin / "capsulectl").exists()
    assert "release set 2 lists" in run.stdout + run.stderr + "".join(Path(m).read_text() for m in re.findall(r"details are in (\S+);", run.stderr))


@pytest.mark.parametrize("fault", ["missing", "not-listed", "changed"])
def test_a_release_file_that_does_not_check_out_installs_nothing(mac, fault):
    """A file that cannot be downloaded, that its release's SHA256SUMS does not list, or whose checksum differs stops
    the set-up before anything is installed: the old capsulectl and plugins stay as they were."""
    _old_pins(mac)
    deal = mac.release[f"capsulectl-deal-{CORE_V}-darwin-arm64"]
    if fault == "missing":
        deal.unlink()
    elif fault == "not-listed":
        _unlist(mac, "capsulectl", deal.name)
    else:
        deal.write_text(deal.read_text() + "# changed\n")
    before = _installed(mac)
    run = mac.run()
    assert run.returncode == 1
    m = re.search(rf"Set-up stopped while downloading the capsulectl {CORE_V} release\.\nThe details are in (\S+);",
                  run.stderr)
    assert m, run.stderr
    details = Path(m.group(1)).read_text()
    assert {"missing": "Could not resolve host", "not-listed": f"release set 2 does not list {deal.name}",
            "changed": f"{deal.name}: FAILED"}[fault] in details
    assert _installed(mac) == before
    assert not [c for c in mac.calls() if c.startswith("capsulectl plugin install")]
    assert not (mac.plugins / "standard-history-module" / "view.css").exists()


@pytest.mark.parametrize("status", ["130", "1", "0"])  # the command dies of the signal, fails on it, or swallows it
def test_ctrl_c_during_set_up_says_it_was_interrupted_and_keeps_no_log_to_send(mac, status):
    """A person who stops the set-up (the step's command exits 130) is told it was interrupted, not that a step failed or
    that a main may not build, and is not asked to send a log to a helper."""
    _old_pins(mac)
    (mac.stubs / "curl-interrupt").write_text(f"capsulectl-deal-{CORE_V}-darwin-arm64")
    (mac.stubs / "curl-interrupt-status").write_text(status)
    run = mac.run(start_new_session=True)  # its own process group: the stub's SIGINT to the group reaches the script, not pytest
    assert run.returncode == 130, run.stderr
    assert f"Set-up was interrupted while downloading the capsulectl {CORE_V} release." in run.stderr, run.stderr
    assert "Run this again when you are ready" in run.stderr
    assert "send that file" not in run.stderr and "does not build" not in run.stderr and "Set-up stopped" not in run.stderr


@pytest.mark.parametrize("body, code", [("kill -INT $$; return 0", 130), ("kill -INT $$; return 1", 130), ("return 143", 1), ("return 1", 1),
                                         ("return 0", 0)])
def test_run_counts_a_sigint_that_a_step_swallowed_as_an_interruption(tmp_path, body, code):
    """setup.sh's run() itself: the SIGINT a step receives and then returns 0 or 1 on still ends the set-up as interrupted; a
    bare 143 (a kill that was not Ctrl-C) and ordinary failures are failures; success is silent."""
    src = SCRIPT.read_text().split("\nrun() {\n", 1)[1].split("\n}\n", 1)[0]
    prog = f"run() {{\n{src}\n}}\nLOG={tmp_path}/log; DOING=probing\nprobe() {{ {body}; }}\nrun probe\n"
    done = subprocess.run(["/bin/bash", "-c", prog], capture_output=True, text=True, timeout=30)
    assert done.returncode == code, done.stderr
    assert ("Set-up was interrupted while probing." in done.stderr) == (code == 130)
    assert ("Set-up stopped while probing." in done.stderr) == (code == 1)


def test_a_release_set_up_gets_the_engine_from_the_release_and_never_clones_or_builds_it(mac):
    """capsulectl, its plugins and capsule-engine come from the same release, each checked against its SHA256SUMS (#939): a
    machine at the release's capsulectl with an engine built from source (a file whose digest is not the release's) is migrated,
    and a rerun then downloads nothing."""
    (mac.demo / "bin" / "capsule-engine").write_text(PIN["CAPSULE_ENGINE_PIN"])  # the engine an earlier set-up built, at a commit
    shutil.rmtree(mac.demo / "capsule-engine")  # and the checkout it was built from, which a release set-up no longer keeps or needs
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    engine = mac.demo / "bin" / "capsule-engine"
    assert hashlib.sha256(engine.read_bytes()).hexdigest() == _engine_digest() and os.access(engine, os.X_OK)
    eb = f"{ORG}/evidencebook/releases/download/capsulectl/{CORE_V}"
    assert _downloads(mac) == [f"{eb}/capsule-engine-{CORE_V}-darwin-arm64"]
    assert not [c for c in mac.calls() if c.startswith("go build") or c.startswith("git clone") and "capsule-engine" in c]
    assert not (mac.demo / "capsule-engine").exists()
    assert f"Downloading capsule-engine-{CORE_V}-darwin-arm64" in run.stdout
    run = mac.run()
    assert run.returncode == 0 and _downloads(mac) == [] and f"already installed (capsule-engine-{CORE_V}-darwin-arm64)" in run.stdout


def test_a_new_mac_is_told_the_engine_was_installed_not_that_it_was_already_there(mac):
    """capsulectl's update installs the engine with the rest, so the engine step of that same run says it installed the release's
    asset, and only a later run says already installed."""
    shutil.rmtree(mac.home / ".local")
    (mac.demo / "bin" / "capsule-engine").unlink()
    asset = f"capsule-engine-{CORE_V}-darwin-arm64"
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    assert f"  Installed {asset} from the capsulectl {CORE_V} release." in run.stdout
    assert f"already installed ({asset})" not in run.stdout
    run = mac.run()
    assert run.returncode == 0 and f"already installed ({asset})" in run.stdout and f"Installed {asset}" not in run.stdout


def test_a_release_set_up_repairs_an_engine_that_is_not_the_releases_file(mac):
    engine = mac.demo / "bin" / "capsule-engine"
    engine.write_text(engine.read_text() + "# edited\n")  # same version, other bytes
    assert mac.run().returncode == 0
    assert hashlib.sha256(engine.read_bytes()).hexdigest() == _engine_digest()
    engine.chmod(0o644)  # not executable: not the installed file either
    assert mac.run().returncode == 0 and os.access(engine, os.X_OK)


@pytest.mark.parametrize("fault", ["missing", "not-listed", "changed"])
def test_an_engine_asset_that_does_not_check_out_stops_the_set_up_and_keeps_the_old_engine(mac, fault):
    engine = mac.demo / "bin" / "capsule-engine"
    engine.write_text(PIN["CAPSULE_ENGINE_PIN"])
    asset = mac.release[f"capsule-engine-{CORE_V}-darwin-arm64"]
    if fault == "missing":
        asset.unlink()
    elif fault == "not-listed":
        _unlist(mac, "capsulectl", asset.name)
    else:
        asset.write_text(asset.read_text() + "# changed\n")
    run = mac.run()
    assert run.returncode == 1, run.stdout + run.stderr
    if fault == "not-listed":  # the set does not name the asset: nothing is installed
        assert f"lists no capsule-engine-{CORE_V}-darwin-arm64" in run.stderr
    else:
        assert "downloading and installing capsule-engine-" in run.stderr
    assert engine.read_text() == PIN["CAPSULE_ENGINE_PIN"]  # the engine in place is not replaced by a file that did not check out


@pytest.mark.parametrize("fault", ["missing", "changed"])
def test_an_engine_that_does_not_check_out_stops_an_update_before_anything_is_installed(mac, fault):
    """The update from an older capsulectl downloads and checks everything first: a bad engine leaves the old capsulectl, plugins and
    engine as they were, not a mix of new and old."""
    _old_pins(mac)
    engine = mac.demo / "bin" / "capsule-engine"
    engine.write_text(PIN["CAPSULE_ENGINE_PIN"])
    asset = mac.release[f"capsule-engine-{CORE_V}-darwin-arm64"]
    if fault == "missing":
        asset.unlink()
    else:
        asset.write_text(asset.read_text() + "# changed\n")
    before = _installed(mac)
    run = mac.run()
    assert run.returncode == 1, run.stdout + run.stderr
    assert "Set-up stopped while downloading the capsulectl" in run.stderr
    assert _installed(mac) == before and engine.read_text() == PIN["CAPSULE_ENGINE_PIN"]
    assert not [c for c in mac.calls() if c.startswith("capsulectl plugin install")]


def test_a_release_set_up_takes_the_sets_history_script(mac):
    """The History page's script is the set's capsule-viewer release, checked against the set's digest; a rerun
    downloads nothing and a changed copy is fetched again."""
    assert mac.run().returncode == 0
    script = mac.demo / "viewer-set" / "history-view.iife.js"
    assert script.read_bytes() == _viewer_body(CORE_V)
    npm = lambda: [c for c in mac.calls() if c.startswith("curl ") and "registry.npmjs.org" in c]
    assert mac.run().returncode == 0 and not npm()
    script.write_text("changed")
    assert mac.run().returncode == 0 and npm() and script.read_bytes() == _viewer_body(CORE_V)


def test_a_history_script_that_cannot_be_downloaded_leaves_the_old_set_up(mac):
    """The set's History script is downloaded before anything is installed: when npm cannot give it, the old capsulectl
    and plugins stay."""
    _old_pins(mac)
    shutil.rmtree(mac.stubs / "npm-registry")
    (mac.demo / "viewer-set" / "set").write_text("1\n")  # an earlier set's copy
    (mac.demo / "evidencebook" / ".git" / "HEAD-stub").write_text("b" * 40 + "\n")  # an earlier set's checkout
    before = _installed(mac)
    run = mac.run()
    assert run.returncode == 1 and "History page's script" in run.stderr, run.stdout + run.stderr
    assert (mac.demo / "evidencebook" / ".git" / "HEAD-stub").read_text() == "b" * 40 + "\n"
    assert _installed(mac) == before and not [c for c in mac.calls() if c.startswith("capsulectl plugin install")]


def test_a_checkout_with_changes_of_its_own_is_not_moved(mac):
    (mac.demo / "evidencebook" / ".git" / "HEAD-stub").write_text("b" * 40 + "\n")
    (mac.demo / "evidencebook" / ".git" / "dirty").write_text(" M README.md\n")
    run = mac.run()
    assert run.returncode == 1
    assert "evidencebook has changes of its own" in run.stderr
    assert not [c for c in mac.calls() if " checkout" in c]
    # evidencebook-skills follows main: one with changes of its own is used where it is, not moved
    (mac.demo / "evidencebook" / ".git" / "dirty").unlink()
    (mac.demo / "evidencebook-skills" / ".git" / "HEAD-stub").write_text("b" * 40 + "\n")
    (mac.demo / "evidencebook-skills" / ".git" / "dirty").write_text(" M README.md\n")
    run = mac.run()
    assert run.returncode == 1 and "has changes of its own, so it was not moved" in run.stderr
    assert not [c for c in mac.calls() if " checkout" in c]


def test_a_checkout_at_its_pin_with_changes_of_its_own_is_not_built_from(mac):
    (mac.demo / "evidencebook" / ".git" / "dirty").write_text(" M capsulectl/main.go\n")
    (mac.home / ".local" / "lib" / "capsulectl" / "plugins" / "capsulectl-book").unlink()  # so it would rebuild
    run = mac.run()
    assert run.returncode == 1
    assert "has changes of its own, and the demo is built only from" in run.stderr
    assert not [c for c in mac.calls() if CHANGES.match(c)]


def test_a_python_environment_cut_short_is_made_again(mac):
    (mac.stubs / "venv-cut").touch()
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    calls = mac.calls()
    assert calls.index(f"python3 -m venv --clear {mac.demo}/evidencebook-skills/.venv") < calls.index("venv pip install")
    run = mac.run()
    assert run.returncode == 0 and not [c for c in mac.calls() if c.startswith(("python3 -m venv", "venv pip"))]


def test_settings_that_cannot_be_written_stop_plainly(mac):
    mac.goose_config.write_text(_config("openai", on=True))
    mac.goose_config.parent.chmod(0o555)
    try:
        run = mac.run()
    finally:
        mac.goose_config.parent.chmod(0o755)
    assert run.returncode == 1
    assert f"Set-up stopped: {mac.goose_config} could not be written (Permission denied)" in run.stderr
    assert "Traceback" not in run.stderr
    assert [p.name for p in mac.goose_config.parent.iterdir()] == ["config.yaml"]


def test_another_provider_is_chosen_in_goose_with_a_second_try(mac):
    mac.goose_config.write_text(_config(None, on=True))
    (mac.stubs / "choose-on").write_text("2")  # the first time, the person presses Return before choosing
    run = mac.run(stdin="3\n2\n\n\n")
    assert run.returncode == 0, run.stdout + run.stderr
    assert "Pick your provider and follow its screens" in run.stdout
    # #1898 F3: the window opens at 676x400, below which step 2's Continue sits: maximizing comes first
    assert ("The Goose window that just opened is small and hides some buttons. Make it bigger first by dragging a bottom "
            "corner. Then, in that window:") in run.stdout
    assert "  Not yet: no model is chosen in the demo's Goose." in run.stdout and "open-windows" not in run.stdout
    # the choice's own check turned the extensions off, and the run says so rather than "already all off"
    assert ("Turned off every Goose extension in the demo's Goose except the scheduler, which stays on."
            in run.stdout and "already all off" not in run.stdout)
    # Goose is quit before its settings are read or written, every time
    assert [c.split()[0] for c in mac.calls() if c.startswith(("open", "osascript"))] == \
        ["open", "osascript", "open", "osascript"]
    assert "Claude Code" not in "".join(c for c in mac.calls() if c.startswith(("npm", "claude", "brew")))
    import yaml
    doc = yaml.safe_load(mac.goose_config.read_text())
    assert doc["active_provider"] == "google" and not any(doc["extensions"][e]["enabled"] for e in EXTENSIONS)
    assert "provider Google." in run.stdout
    after = mac.goose_config.read_bytes()
    run = mac.run()  # and a second run leaves it as it is
    assert run.returncode == 0 and mac.goose_config.read_bytes() == after
    assert not [c for c in mac.calls() if CHANGES.match(c) or c.startswith("open")]


def test_extensions_still_on_are_turned_off_once(mac):
    mac.goose_config.write_text(_config("openai", on=True) + "GOOSE_MODEL: gpt-5\n")
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    assert "Turned off every Goose extension in the demo's Goose except the scheduler, which stays on." in run.stdout
    import yaml
    doc = yaml.safe_load(mac.goose_config.read_text())
    assert all(doc["extensions"][e]["enabled"] is False for e in EXTENSIONS)
    assert doc["extensions"]["scheduler"]["enabled"] is True
    assert doc["active_provider"] == "openai" and doc["GOOSE_MODEL"] == "gpt-5"
    after = mac.goose_config.read_bytes()
    run = mac.run()
    assert run.returncode == 0 and mac.goose_config.read_bytes() == after


@pytest.mark.parametrize("provider", [None, "claude-code"])
def test_the_model_choice_asks_and_stops_plainly_without_a_keyboard(mac, provider):
    # no provider yet, or one that runs its own agent: the person's step, which needs an answer
    mac.goose_config.write_text(_config(provider, on=False))
    run = mac.run()
    assert run.returncode == 1
    assert "One step is yours: choose the model the demo's Goose windows use." in run.stdout
    assert "Set-up stopped: no answer was typed." in run.stderr
    assert "Traceback" not in run.stderr


def test_claude_code_gets_the_pinned_adapter_and_a_sign_in_check(mac):
    mac.goose_config.write_text(_config("claude-acp", on=False))
    shutil.rmtree(mac.demo / "acp")
    run = mac.run()
    # the stand-in npm installs nothing, so the provider check then names the missing adapter and stops
    assert f"npm install --prefix {mac.demo}/acp @agentclientprotocol/claude-agent-acp@{PIN['ACP_VERSION']}" in mac.calls()
    assert not [c for c in mac.calls() if c.startswith("npm") and " -g" in c]
    assert "claude auth status" in mac.calls()
    assert run.returncode == 1 and "Claude Code adapter is not installed" in run.stderr


@pytest.mark.parametrize("failing", ["login", "status"])
def test_a_sign_in_that_does_not_finish_says_to_try_again(mac, failing):
    mac.goose_config.write_text(_config("claude-acp", on=False))
    login = "exit 1" if failing == "login" else "exit 0"
    _exe(mac.stubs / "claude", f'case "$1 $2" in "auth login") {login} ;; "auth status") echo \'{{"loggedIn": false}}\' ;; esac')
    run = mac.run()
    assert run.returncode == 1
    want = "sign-in did not finish." if failing == "login" else "still not signed in."
    assert want in run.stderr and "Run this again to try once more." in run.stderr
    assert "cannot read a login keychain" not in run.stderr


def test_with_no_login_keychain_the_set_up_stops_before_the_sign_in(mac):
    # #1126 and the PR 1162 hand run: the sign-in would open a browser page and macOS its "Keychain Not Found" dialog
    mac.goose_config.write_text(_config("claude-acp", on=False))
    _exe(mac.stubs / "claude", 'echo "claude $*" >>"$STUB_LOG"; [ "$2" != status ] || echo \'{"loggedIn": false}\'')
    (mac.stubs / "no-keychain").touch()
    run = mac.run()
    assert run.returncode == 1
    assert "Claude Code is not signed in. This macOS session cannot read a login keychain" in run.stderr
    assert "claude auth status" in mac.calls() and "claude auth login" not in mac.calls()
    assert "a browser page opens" not in run.stdout


def test_a_signed_in_claude_code_needs_no_login_keychain(mac):
    mac.goose_config.write_text(_config("claude-acp", on=False))
    _exe(mac.stubs / "claude", '[ "$2" != status ] || echo \'{"loggedIn": true}\'')
    (mac.stubs / "no-keychain").touch()
    run = mac.run()
    assert "Claude Code: already signed in" in run.stdout and "cannot read a login keychain" not in run.stderr


def _goose(mac, version: str | None) -> Path:
    """The Goose in the tests' own Applications folder, of this version (None: no Goose at all), and a download that
    delivers the pinned one."""
    app = mac.home / "Applications" / "Goose.app"
    mac.env["ARD_GOOSE_APP"] = str(app)
    if version is None:
        app.parent.mkdir(parents=True)
        (mac.stubs / "goose-version").unlink()
    else:
        app.mkdir(parents=True)
        (app / "which").write_text("the person's own")
        (mac.stubs / "goose-version").write_text(version + "\n")
    (mac.stubs / "running").touch()
    (mac.stubs / "curl").rename(mac.stubs / "curl-release")
    _exe(mac.stubs / "curl", 'case "${!#}" in *aaif-goose*) while [ $# -gt 0 ]; do [ "$1" != -o ] || : >"$2"; shift; done '
                             '; exit 0 ;; esac\nexec "$STUB_DIR/curl-release" "$@"')
    _exe(mac.stubs / "ditto", 'mkdir -p "${!#}/Goose.app"; echo pinned >"${!#}/Goose.app/which"')
    return app


def test_the_pinned_goose_is_asked_nothing(mac):
    app = _goose(mac, PIN["GOOSE_VERSION"])
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    assert "Replace it?" not in run.stdout and (app / "which").read_text() == "the person's own"


@pytest.mark.parametrize("answer", ["n\n", "\n", ""])  # no, just Return, nobody to ask
def test_a_newer_goose_stays_without_a_yes(mac, answer):
    app = _goose(mac, "99.0.0")
    run = mac.run(stdin=answer)
    assert run.returncode == 1, run.stdout + run.stderr
    assert f"Applications has Goose 99.0.0. The demo needs Goose {PIN['GOOSE_VERSION']}." in run.stdout
    assert "Goose was not quit or changed." in run.stderr
    assert json.loads(run.stdout.splitlines()[-1])["error_class"] == "not_set_up"
    assert (app / "which").read_text() == "the person's own" and not (mac.home / "ard-goose-before").exists()
    assert not any(c.startswith("osascript") for c in mac.calls()) and (mac.stubs / "running").exists()


def test_a_newer_goose_is_replaced_on_a_yes_and_kept(mac):
    app = _goose(mac, "99.0.0")
    run = mac.run(stdin="y\n")
    assert run.returncode == 0, run.stdout + run.stderr
    kept = mac.home / "ard-goose-before" / "Goose-99.0.0.app"
    assert (app / "which").read_text() == "pinned\n" and (kept / "which").read_text() == "the person's own"
    assert f"Your earlier Goose is in {kept}." in run.stdout
    assert run.stdout.index("Replace it?") < run.stdout.index("Quitting Goose")


def test_no_goose_is_installed_without_a_question(mac):
    app = _goose(mac, None)
    # the version is readable once the pinned one is in place
    _exe(mac.stubs / "ditto", 'mkdir -p "${!#}/Goose.app"; echo pinned >"${!#}/Goose.app/which"')
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    assert "Replace it?" not in run.stdout and (app / "which").read_text() == "pinned\n"


def test_a_failed_download_names_the_step_and_keeps_the_details(mac):
    (mac.stubs / "goose-version").write_text("1.58.0\n")
    mac.env["ARD_GOOSE_APP"] = str(mac.home / "Goose.app")
    run = mac.run()
    assert run.returncode == 1
    m = re.search(r"Set-up stopped while downloading and installing Goose Desktop [0-9.]+\.\nThe details are in (\S+);",
                  run.stderr)
    assert m, run.stderr
    assert "Could not resolve host" in Path(m.group(1)).read_text()
    assert "curl:" not in run.stdout + run.stderr.replace(m.group(1), "")


def test_the_script_runs_its_checkouts_copy_with_the_same_arguments(mac):
    run = subprocess.run(["/bin/bash", str(SCRIPT), "--no-such"], env=mac.env, capture_output=True, text=True)
    assert run.returncode == 1 and "unknown option --no-such" in run.stderr
    run = subprocess.run(["/bin/bash", str(SCRIPT), "--real-rail"], env=mac.env, capture_output=True, text=True,
                         input="")
    assert run.returncode == 0, run.stdout + run.stderr
    assert "brew install rust" in mac.calls()


def test_the_witness_takes_a_real_stamp_last(mac):
    """The set-up ends with the witness check (evidencebook-skills#359), run with the demo's pinned checkout and
    capsulectl-deal."""
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    assert (f"witness-check {mac.demo}/evidencebook {mac.home}/.local/lib/capsulectl/plugins/capsulectl-deal"
            in mac.calls())
    assert "Action State's witness: one test stamp (it can take up to a minute) ...\n  Action State's witness took a test stamp.\n" in run.stdout


def test_the_testbed_takes_the_witness_check_over(mac):
    """testbed.sh runs the set-up with ARD_SETUP_WITNESS=testbed: a refusing witness does not stop it, since the
    testbed measures the witness next and offers the local one (evidencebook-skills#382)."""
    (mac.stubs / "witness-rc").write_text("1")
    mac.env["ARD_SETUP_WITNESS"] = "testbed"
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    assert not any(c.startswith("witness-check") for c in mac.calls())
    assert "Witness: no test stamp here. The testbed sets up the witness next." in run.stdout
    assert "Action State's witness" not in run.stdout
    # the testbed brings everything up by itself: no line sends the reader to another page (evidencebook-skills#542)
    assert "Set-up is done" in run.stdout and "Next:" not in run.stdout and "RUNBOOK" not in run.stdout


def test_a_witness_that_takes_no_stamp_stops_the_set_up(mac):
    """A witness whose home page answers but that refuses stamps stops the set-up with the check's own words."""
    (mac.stubs / "witness-out").write_text("Action State's witness answered but refused a test stamp (HTTP 409).\n"
                                           "The details are in /tmp/x.log.\n")
    (mac.stubs / "witness-rc").write_text("1")
    run = mac.run()
    assert run.returncode == 1
    assert "Set-up stopped: Action State's witness answered but refused a test stamp (HTTP 409)." in run.stderr
    assert "The details are in /tmp/x.log." in run.stderr
    assert "Set-up is done" not in run.stdout


# ---- --main: our own runs build from main of evidencebook and capsule-evidence (#513) ----------------------------------------------
MAIN_SHA = {"evidencebook": "1" * 40, "capsule-evidence": "2" * 40}
DEPS = ("evidencebook",)  # the checkout; capsulectl is capsule-evidence's main, no checkout


def _digest(evidencebook_sha: str) -> str:
    """The digest of the stand-in History script the stand-in npm builds in the evidencebook checkout at that commit."""
    return hashlib.sha256(f"script-{evidencebook_sha}".encode()).hexdigest()


def _release_build_stub(mac) -> None:
    """evidencebook's plugin/go/scripts/release-build.sh as a stand-in: it writes the launchers and the two view
    archives at VERSION, stamped with COMMIT, as the real one does; $STUB_DIR/fail-build-evidencebook makes it fail."""
    d = mac.demo / "evidencebook" / "capsulectl" / "scripts"
    d.mkdir(parents=True, exist_ok=True)
    out = mac.stubs / "views"
    out.mkdir(exist_ok=True)
    (out / "standard-history.tgz").write_bytes(_tgz("standard-history-module"))
    (out / "deal-view.tgz").write_bytes(_tgz("capsulectl-deal.d"))
    _exe(d / "release-build.sh", r'''echo "release-build $*" >>"$STUB_LOG"
echo "release-build MODFILES=${RELEASE_BUILD_MODFILES:-}" >>"$STUB_LOG"
[ ! -f "$STUB_DIR/fail-build-evidencebook" ] || { echo "release-build: does not compile" >&2; exit 1; }
# with the viewer replaced (RELEASE_BUILD_MODFILES names the folder of alternate modfiles, one per launcher module), the
# build fails when the viewer of that evidencebook commit does not compile
[ ! -f "$STUB_DIR/fail-build-capsule-viewer" ] || [ -z "${RELEASE_BUILD_MODFILES:-}" ] || { echo "release-build: capsule-viewer/go does not compile with evidencebook" >&2; exit 1; }
v=$1; c=$2; o=$3; mkdir -p "$o"
for n in book deal actionstate; do printf '#!/bin/bash\necho "capsulectl-%s %s (commit %s)"\n' $n "$v" "$c" >"$o/capsulectl-$n-$v-darwin-arm64"
  chmod +x "$o/capsulectl-$n-$v-darwin-arm64"; done
cp "$STUB_DIR/views/standard-history.tgz" "$o/standard-history-$v.tar.gz"; cp "$STUB_DIR/views/deal-view.tgz" "$o/deal-view-$v.tar.gz"''')


@pytest.fixture
def mainmac(mac):
    """A Mac whose repositories' mains are ahead of the pins and that has not built them yet (capsule-evidence, whose
    main the core is built at, is not cloned at all)."""
    for repo, sha in MAIN_SHA.items():
        if repo != "capsule-evidence":
            (mac.demo / repo / ".git" / "main-stub").write_text(sha + "\n")
    # the viewer is a folder of the evidencebook checkout, with its ts/ folder; evidencebook's capsulectl module files are what the
    # alternate modfile copies
    (mac.demo / "evidencebook" / "report" / "viewer" / "ts").mkdir(parents=True)
    (mac.demo / "evidencebook" / "report" / "viewer" / "scripts").mkdir()
    _exe(mac.demo / "evidencebook" / "report" / "viewer" / "scripts" / "pageruntime.sh", "exit 0")
    # the three launcher modules of evidencebook#1293: capsulectl's own go.mod is copied, deal/go's and report/go's get the replace
    for module in ("capsulectl", "deal/go", "report/go"):
        (mac.demo / "evidencebook" / module).mkdir(parents=True, exist_ok=True)
        for f in ("go.mod", "go.sum"):
            (mac.demo / "evidencebook" / module / f).write_text(f"stand-in {f}\n")
    mac.set_main = lambda repo, sha: (_set_core_main(mac, sha) if repo == "capsule-evidence"
                                      else (mac.demo / repo / ".git" / "main-stub").write_text(sha + "\n"))
    (mac.demo / "evidencebook" / "engine" / "go").mkdir(parents=True, exist_ok=True)
    _release_build_stub(mac)
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    mac.viewer_script = lambda: (mac.demo / "viewer-main" / "history-view.iife.js").read_text()
    # the clone stand-in leaves a checkout whose main is MAIN_SHA's (the stub's origin/main for a new clone)
    return mac


def _resolved(mac) -> dict[str, str]:
    return dict(line.split(": ") for line in (mac.demo / "resolved.txt").read_text().splitlines())


def _go_main(mac) -> None:
    mac.stubs.joinpath("core-body").write_text(_core("@V@", "@C@"))


def _set_core_main(mac, sha: str) -> None:
    """capsule-evidence's main, which git ls-remote names and the core is built at (it is not cloned)."""
    (mac.stubs / "mains").mkdir(exist_ok=True)
    (mac.stubs / "mains" / "capsule-evidence").write_text(sha + "\n")


def test_main_builds_from_each_repositorys_main_and_records_the_commits(mainmac):
    mac = mainmac
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    run = mac.run(None, "--main")
    assert run.returncode == 0, run.stdout + run.stderr
    assert _resolved(mac) == {"mode": "main", **MAIN_SHA, "capsule-engine": MAIN_SHA["evidencebook"],
                              "capsule-viewer-history-sha256": _digest(MAIN_SHA["evidencebook"])}
    assert not [c for c in mac.calls() if c.startswith("git clone") and "capsule-engine" in c]  # the retired repository
    for repo, sha in MAIN_SHA.items():
        if repo in DEPS:
            assert (mac.demo / repo / ".git" / "HEAD-stub").read_text().strip() == sha
        assert sha in run.stdout  # printed in full
    # the viewer in the evidencebook checkout is what the receipt page and the History page are built from (#525, #1629): the
    # plugins are built with capsule-viewer/go replaced by its folder (an alternate modfile, so evidencebook's own go.mod is
    # never written) in a work tree of the same commit whose page runtime is built from its ts/, and the History script is
        # built from the same commit
    for module in ("deal-go", "report-go"):  # one replacement manifest per module that links the viewer; capsulectl's is a copy
        assert any(re.fullmatch(re.escape(f"go mod edit -modfile={mac.demo}/dist/modfile.partial.") + r"\d+/" + module + r"\.partial\.\d+/go\.mod -replace "
                                + re.escape(f"github.com/action-state-group/capsule-viewer/go={mac.demo}/dist/modfile.viewer/report/viewer/go"), c)
                   for c in mac.calls()), (module, mac.calls())
    assert any(c == f"release-build MODFILES={mac.demo}/dist/modfile" for c in mac.calls())
    for module in ("capsulectl", "deal/go", "report/go"):
        assert (mac.demo / "evidencebook" / module / "go.mod").read_text() == "stand-in go.mod\n"
    assert mac.viewer_script() == f"script-{MAIN_SHA['evidencebook']}"
    assert (mac.demo / "viewer-main" / "built").read_text().strip() == MAIN_SHA["evidencebook"]
    short = MAIN_SHA["capsule-evidence"][:7]
    assert _installed(mac)[0] == f"capsulectl main-{short} (commit {MAIN_SHA['capsule-evidence']})"
    assert _installed(mac)[1:] == [f"capsulectl-{n} main-{MAIN_SHA['evidencebook'][:7]} (commit {MAIN_SHA['evidencebook']})"
                                   for n in ("book", "deal")]
    assert (mac.demo / "bin" / "capsule-engine").read_text().strip() == MAIN_SHA["evidencebook"]
    assert not [c for c in mac.calls() if c.startswith("curl ") and "/releases/download/" in c], "no release download"
    assert run.stdout.rstrip().endswith('Next: "In every terminal" in the RUNBOOK.')


def test_main_builds_the_viewers_words_command_from_the_checkout_never_from_npm(mainmac):
    mac = mainmac
    shutil.rmtree(mac.demo / "viewer-words", ignore_errors=True)
    (mac.stubs / "words-version").write_text(VIEWER_VERSION)
    (mac.stubs / "stop-words-install").write_text("")
    assert mac.run(None, "--main").returncode != 0
    assert (mac.demo / "viewer-words" / "built-from").read_text() == ""
    release = mac.run()
    assert release.returncode == 0 and "Installing the viewer's words command" in release.stdout, release.stdout + release.stderr
    (mac.stubs / "stop-words-install").unlink()
    shutil.rmtree(mac.demo / "viewer-words")
    run = mac.run(None, "--main")
    assert run.returncode == 0, run.stdout + run.stderr
    installs = lambda: [c for c in mac.calls() if c.startswith("npm install") and "/viewer-words " in c]
    assert [c.endswith("/dist/viewer-words/words.tgz") for c in installs()] == [True], mac.calls()
    again = mac.run(None, "--main")
    assert again.returncode == 0 and "words command: already built" in again.stdout, again.stdout + again.stderr
    assert not installs()


def test_main_run_again_builds_nothing_and_a_moved_main_is_built(mainmac):
    mac = mainmac
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    assert mac.run(None, "--main").returncode == 0
    run = mac.run(None, "--main")
    assert run.returncode == 0, run.stdout + run.stderr
    assert not [c for c in mac.calls() if CHANGES.match(c) and not c.startswith("git -C") and "checkout" not in c]
    assert "already built" in run.stdout
    # main moves: every moved repository is rebuilt and the record names the new commits
    moved = {"evidencebook": "4" * 40, "capsule-evidence": "5" * 40}
    for repo, sha in moved.items():
        mac.set_main(repo, sha)
    run = mac.run(None, "--main")
    assert run.returncode == 0, run.stdout + run.stderr
    assert _resolved(mac) == {"mode": "main", **moved, "capsule-engine": moved["evidencebook"],
                              "capsule-viewer-history-sha256": _digest(moved["evidencebook"])}
    assert mac.viewer_script() == f"script-{moved['evidencebook']}"
    assert _installed(mac)[0].endswith(f"(commit {moved['capsule-evidence']})")
    assert (mac.demo / "bin" / "capsule-engine").read_text().strip() == moved["evidencebook"]


TRIED = "c" * 40  # a branch's commit that ARD_SKILLS_REF names


def _skills_head(mac) -> str:
    return (mac.demo / "evidencebook-skills" / ".git" / "HEAD-stub").read_text().strip()


def test_a_plain_main_set_up_follows_origin_main_and_records_no_skills_ref(mainmac):
    """evidencebook-skills#669: with no ARD_SKILLS_REF, set-up and reset both follow origin/main, as before."""
    mac = mainmac
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    mac.demo.joinpath("evidencebook-skills", ".git", "HEAD-stub").write_text("b" * 40 + "\n")
    run = mac.run(None, "--main")
    assert run.returncode == 0, run.stdout + run.stderr
    assert _skills_head(mac) == MAIN and "evidencebook-skills-ref" not in _resolved(mac)
    assert f"evidencebook-skills {MAIN[:7]}, evidencebook" in run.stdout  # the Built from line names it
    assert f"Set-up is done at evidencebook-skills {MAIN[:7]}" in run.stdout
    run = mac.run(None, "--main", "--update")
    assert run.returncode == 0, run.stdout + run.stderr
    assert _skills_head(mac) == MAIN and "evidencebook-skills-ref" not in _resolved(mac)


def test_a_tried_skills_ref_is_recorded_and_kept_by_the_reset(mainmac):
    """evidencebook-skills#669: setup.sh --main with ARD_SKILLS_REF records the commit; --update in a terminal without the
    variable stays on it; another ARD_SKILLS_REF replaces it; a plain --main set-up drops it again."""
    mac = mainmac
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    run = mac.run(None, "--main", extra_env={"ARD_SKILLS_REF": TRIED})
    assert run.returncode == 0, run.stdout + run.stderr
    assert _skills_head(mac) == TRIED and _resolved(mac)["evidencebook-skills-ref"] == TRIED
    assert f"Set-up is done at evidencebook-skills {TRIED[:7]}" in run.stdout
    # the reset (--update, the variable unset): still at the tried commit, and the line says so
    run = mac.run(None, "--main", "--update")
    assert run.returncode == 0, run.stdout + run.stderr
    assert _skills_head(mac) == TRIED and _resolved(mac)["evidencebook-skills-ref"] == TRIED
    assert f"evidencebook-skills {TRIED[:7]}, evidencebook" in run.stdout
    # another ref named in the variable wins and is what is kept next
    other = "d" * 40
    assert mac.run(None, "--main", "--update", extra_env={"ARD_SKILLS_REF": other}).returncode == 0
    assert _skills_head(mac) == other and _resolved(mac)["evidencebook-skills-ref"] == other
    assert mac.run(None, "--main", "--update").returncode == 0
    assert _skills_head(mac) == other
    # a set-up by hand with no variable is a deliberate return to main
    assert mac.run(None, "--main").returncode == 0
    assert _skills_head(mac) == MAIN and "evidencebook-skills-ref" not in _resolved(mac)


def test_a_tried_evidencebook_ref_builds_the_plugins_and_is_kept_by_the_reset(mainmac):
    """evidencebook#2160: setup.sh --main with ARD_EVIDENCEBOOK_REF builds the plugins at that commit and records it;
    --update with the variable unset keeps it; a plain --main set-up returns to main."""
    mac = mainmac
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    run = mac.run(None, "--main", extra_env={"ARD_EVIDENCEBOOK_REF": TRIED})
    assert run.returncode == 0, run.stdout + run.stderr
    assert _resolved(mac)["evidencebook"] == TRIED and _resolved(mac)["evidencebook-ref"] == TRIED
    assert f"from evidencebook {TRIED[:7]}" in run.stdout
    run = mac.run(None, "--main", "--update")
    assert run.returncode == 0, run.stdout + run.stderr
    assert _resolved(mac)["evidencebook"] == TRIED and _resolved(mac)["evidencebook-ref"] == TRIED
    assert mac.run(None, "--main").returncode == 0
    assert _resolved(mac)["evidencebook"] != TRIED and "evidencebook-ref" not in _resolved(mac)


def test_an_evidencebook_ref_without_main_stops_the_set_up(mainmac):
    run = mainmac.run(None, extra_env={"ARD_EVIDENCEBOOK_REF": TRIED})
    assert run.returncode != 0 and "ARD_EVIDENCEBOOK_REF is for --main only" in run.stdout + run.stderr


@pytest.mark.parametrize("repo,named", [("capsulectl", "capsulectl from capsule-evidence main"),
                                        ("evidencebook", "the book and deal plugins from evidencebook main"),
                                        ("engine", "capsule-engine")])
def test_a_main_that_does_not_build_stops_the_set_up_and_never_falls_back(mainmac, repo, named):
    mac = mainmac
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    assert mac.run(None, "--main").returncode == 0  # a warm cache: the previous binaries are there
    before = (mac.local_bin / "capsulectl").read_text(), (mac.demo / "bin" / "capsule-engine").read_text()
    for r, sha in (("evidencebook", "7" * 40), ("capsule-evidence", "8" * 40)):
        mac.set_main(r, sha)
    (mac.stubs / f"fail-build-{repo}").write_text("")
    run = mac.run(None, "--main")
    assert run.returncode != 0
    assert f"Set-up stopped while " in run.stderr and named in run.stderr, run.stderr
    assert not [c for c in mac.calls() if c.startswith("curl ") and "/releases/download/" in c]
    assert "Set-up is done" not in run.stdout
    # the record still names the last good run's commits, never the failed ones
    assert _resolved(mac)["mode"] == "main" and "7" * 40 not in (mac.demo / "resolved.txt").read_text()


def _evidencebook_moves(mac) -> None:
    """A first main set-up is done; then only evidencebook's main moves, and the viewer with it (a folder of that checkout)."""
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    assert mac.run(None, "--main").returncode == 0
    mac.set_main("evidencebook", "e" * 40)


def test_a_moved_evidencebook_is_built_into_the_plugins_and_the_page_script(mainmac):
    """The viewer is part of the evidencebook checkout: when only evidencebook moves, both the plugins and the page script follow."""
    mac = mainmac
    _evidencebook_moves(mac)
    run = mac.run(None, "--main")
    assert run.returncode == 0, run.stdout + run.stderr
    assert any(c.startswith("release-build MODFILES=") and not c.endswith("MODFILES=") for c in mac.calls()), "the plugins were not rebuilt"
    assert mac.viewer_script() == f"script-{'e' * 40}"
    assert _resolved(mac)["evidencebook"] == "e" * 40 and "capsule-viewer" not in _resolved(mac)
    assert _resolved(mac)["capsule-viewer-history-sha256"] == _digest("e" * 40)
    assert (mac.demo / "viewer-main" / "built").read_text().strip() == "e" * 40


def test_a_build_stopped_midway_is_built_again_and_a_script_without_its_stamp_is_never_cached(mainmac):
    mac = mainmac
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    assert mac.run(None, "--main").returncode == 0
    (mac.demo / "viewer-main" / "built").unlink()  # a rebuild removes the stamp first and writes it last
    run = mac.run(None, "--main")
    assert run.returncode == 0, run.stdout + run.stderr
    assert any(c.startswith("release-build ") for c in mac.calls()) and "already built (capsule-evidence" not in run.stdout
    assert (mac.demo / "viewer-main" / "built").read_text().strip() == MAIN_SHA["evidencebook"]


def test_a_modfile_edit_that_fails_leaves_no_modfile_and_stops_the_set_up(mainmac):
    mac = mainmac
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    (mac.stubs / "fail-modedit").write_text("")
    run = mac.run(None, "--main")
    assert run.returncode != 0 and "with its viewer" in run.stderr
    assert not (mac.demo / "dist" / "modfile").exists() and not list((mac.demo / "dist").glob("modfile.partial*"))  # none of the three modules' manifests is left
    assert not list((mac.demo / "dist").rglob("*.partial*"))
    assert not [c for c in mac.calls() if c.startswith("release-build")], "no plugin was built without the replacement"


@pytest.mark.skipif(not shutil.which("go"), reason="needs the real go")
def test_the_viewer_modfile_is_checked_with_real_go_in_a_folder_with_spaces(tmp_path):
    """Go writes a path with spaces quoted in go.mod; the check reads the replacement through `go mod edit -json`."""
    ctl, viewer, out = tmp_path / "ctl dir", tmp_path / "viewer dir", tmp_path / "out dir" / "modfile"
    ctl.mkdir()
    (ctl / "go.mod").write_text("module example.com/ctl\n\ngo 1.21\n\nrequire github.com/action-state-group/capsule-viewer/go v0.1.0\n")
    (ctl / "go.sum").write_text("")
    run = subprocess.run(["/bin/bash", "-c", f'. "{HERE / "main_viewer.sh"}" && viewer_modfile "{ctl}" "{viewer}" "{out}"'],
                         capture_output=True, text=True)
    assert run.returncode == 0, run.stderr
    assert str(viewer / "go") in (out / "go.mod").read_text()
    assert "replace" not in (ctl / "go.mod").read_text(), "the checkout's own go.mod is never written"
    assert not list(out.parent.glob("*.partial*"))


def test_a_viewer_the_caller_staged_is_not_staged_again(tmp_path):
    """install_capsulectl.sh --main stages its own work tree and then checks the binary links that folder."""
    viewer = tmp_path / "viewer"
    (viewer / "scripts").mkdir(parents=True)
    _exe(viewer / "scripts" / "pageruntime.sh", "exit 1")
    run = subprocess.run(["/bin/bash", "-c", f'. "{HERE / "main_viewer.sh"}" && VIEWER_ALREADY_STAGED=1 viewer_staged "{viewer}" "{tmp_path / "t"}"'],
                         capture_output=True, text=True)
    assert run.returncode == 0 and run.stdout.strip() == str(viewer), run.stderr


@pytest.mark.parametrize("fault", ["corrupted script", "checksum gone"])
def test_a_history_script_that_no_longer_matches_its_checksum_is_built_again(mainmac, fault):
    """The recovery pages.py names (setup.sh --main --update) must really rebuild, not trust the stamp alone."""
    mac = mainmac
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    assert mac.run(None, "--main").returncode == 0
    d = mac.demo / "viewer-main"
    if fault == "corrupted script":
        (d / "history-view.iife.js").write_text("truncated")
    else:
        (d / "history-view.iife.js.sha256").unlink()
    run = mac.run(None, "--main", "--update")
    assert run.returncode == 0, run.stdout + run.stderr
    assert mac.viewer_script() == f"script-{MAIN_SHA['evidencebook']}"
    assert _resolved(mac)["capsule-viewer-history-sha256"] == _digest(MAIN_SHA["evidencebook"])


def test_a_viewer_that_does_not_build_with_evidencebook_stops_the_set_up_naming_it(mainmac):
    mac = mainmac
    _evidencebook_moves(mac)
    before = mac.viewer_script(), (mac.demo / "resolved.txt").read_text()
    (mac.stubs / "fail-build-capsule-viewer").write_text("")
    run = mac.run(None, "--main")
    assert run.returncode != 0 and "Set-up stopped while " in run.stderr
    assert "(" + "e" * 7 + ") with its viewer" in run.stderr, run.stderr
    assert not [c for c in mac.calls() if c.startswith("curl ") and "/releases/download/" in c], "no fallback to a release"
    assert "Set-up is done" not in run.stdout
    assert not (mac.demo / "viewer-main" / "built").exists(), "a stopped build must not read as built"
    assert (mac.demo / "resolved.txt").read_text() == before[1], "the record still names the last good run"


@pytest.mark.skipif(shutil.which("go") is None or shutil.which("jq") is None, reason="needs go and jq")
def test_the_page_runtime_is_built_from_the_commits_own_ts_in_a_work_tree(tmp_path):
    """asg-agent-team-ethan#1553: the committed runtime is refreshed only per release, so a build from a checkout whose
    committed runtime is older than ts/ replaces the viewer with a work tree holding the current one."""
    eb, out = tmp_path / "eb", tmp_path / "out dir" / "modfile"
    viewer, ctl = eb / "report" / "viewer", tmp_path / "ctl"
    for d in (viewer / "ts", viewer / "go" / "pageruntime", viewer / "scripts", ctl):
        d.mkdir(parents=True)
    (ctl / "go.mod").write_text("module example.com/ctl\n\ngo 1.21\n\nrequire github.com/action-state-group/capsule-viewer/go v0.1.0\n")
    (ctl / "go.sum").write_text("")
    (viewer / "go" / "go.mod").write_text("module github.com/action-state-group/capsule-viewer/go\n\ngo 1.21\n")
    (viewer / "ts" / "page.txt").write_text("current page\n")
    (viewer / "go" / "pageruntime" / "page.js").write_text("old page\n")
    _exe(viewer / "scripts" / "pageruntime.sh", '[ "$1" = --stage ] && cp ts/page.txt go/pageruntime/page.js')
    env = {**os.environ, "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@x", "GIT_COMMITTER_NAME": "t",
           "GIT_COMMITTER_EMAIL": "t@x", "GIT_CONFIG_GLOBAL": "/dev/null"}
    for args in (["init", "-q"], ["add", "-A"], ["commit", "-qm", "one"]):
        subprocess.run(["git", "-C", str(eb), *args], env=env, check=True)
    script = f'. "{HERE / "main_viewer.sh"}" && viewer_modfile "{ctl}" "{viewer}" "{out}"'
    staged = Path(f"{out}.viewer") / "report" / "viewer"
    for _ in (1, 2):  # a second build reuses the staged tree
        run = subprocess.run(["/bin/bash", "-c", script], env=env, capture_output=True, text=True)
        assert run.returncode == 0, run.stderr
    assert str(staged / "go") in (out / "go.mod").read_text()
    assert (staged / "go" / "pageruntime" / "page.js").read_text() == "current page\n"
    assert (viewer / "go" / "pageruntime" / "page.js").read_text() == "old page\n", "the checkout is never written"
    status = subprocess.run(["git", "-C", str(eb), "status", "--porcelain"], env=env, capture_output=True, text=True)
    assert status.stdout == ""


def test_main_builds_the_plugins_against_the_staged_viewer(mainmac):
    mac = mainmac
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    run = mac.run(None, "--main")
    assert run.returncode == 0, run.stdout + run.stderr
    staged = [c for c in mac.calls() if c.startswith("pageruntime --stage in ")]
    assert staged and staged[0].endswith("/dist/modfile.viewer/report/viewer"), mac.calls()


def test_a_history_script_that_does_not_build_stops_the_set_up_naming_the_viewer(mainmac):
    mac = mainmac
    _evidencebook_moves(mac)
    (mac.stubs / "fail-npm").write_text("")
    run = mac.run(None, "--main")
    assert run.returncode != 0
    assert "building the History page's script from the viewer in evidencebook (" + "e" * 7 + ")" in run.stderr, run.stderr
    assert "Set-up is done" not in run.stdout and not (mac.demo / "viewer-main" / "built").exists()
    assert _resolved(mac)["evidencebook"] == MAIN_SHA["evidencebook"]


def test_an_evidencebook_ref_from_before_the_viewer_moved_in_stops_naming_it(mainmac):
    """ARD_EVIDENCEBOOK_REF tries a branch; one cut before evidencebook#1629 has no report/viewer, so the build would fail resolving a path."""
    mac = mainmac
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    shutil.rmtree(mac.demo / "evidencebook" / "report" / "viewer")
    run = mac.run(None, "--main")
    assert run.returncode != 0 and "has no report/viewer" in run.stderr, run.stdout + run.stderr
    assert not [c for c in mac.calls() if c.startswith("release-build")], "nothing was built"


def test_update_follows_main_and_does_nothing_else(mainmac):
    """--main --update is what `demo.py reset` runs: resolve, build what moved, record; no Goose, no witness, no summary."""
    mac = mainmac
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    assert mac.run(None, "--main").returncode == 0
    for repo, sha in (("evidencebook", "4" * 40), ("capsule-evidence", "5" * 40)):
        mac.set_main(repo, sha)
    run = mac.run(None, "--main", "--update")
    assert run.returncode == 0, run.stdout + run.stderr
    assert _resolved(mac)["evidencebook"] == "4" * 40
    assert "Main is followed" in run.stdout and "Set-up is done" not in run.stdout
    assert not [c for c in mac.calls() if c.startswith(("open ", "osascript", "witness-check", "claude "))]


def test_update_is_for_main_only(mainmac):
    run = mainmac.run(None, "--update")
    assert run.returncode != 0 and "--update is for --main only" in run.stderr
    assert not [c for c in mainmac.calls() if CHANGES.match(c)]


def test_a_release_set_up_removes_the_main_history_script(mac):
    (mac.demo / "viewer-main").mkdir()
    (mac.demo / "viewer-main" / "history-view.iife.js").write_text("main's")
    assert mac.run().returncode == 0
    assert not (mac.demo / "viewer-main").exists()


@pytest.mark.parametrize("at_tip", [True, False])
def test_main_never_builds_from_a_checkout_with_changes_of_its_own(mainmac, at_tip):
    mac = mainmac
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    assert mac.run(None, "--main").returncode == 0
    for r, sha in (("evidencebook", "4" * 40), ("capsule-evidence", "5" * 40)):
        mac.set_main(r, sha)
    if at_tip:  # the checkout already is at main's tip, with an edit: the early "already at" exit must not skip the guard
        (mac.demo / "evidencebook" / ".git" / "HEAD-stub").write_text("4" * 40 + "\n")
    (mac.demo / "evidencebook" / ".git" / "dirty").write_text(" M engine/go/cmd/capsule-engine/main.go\n")
    (mac.demo / "bin" / "capsule-engine").unlink()  # a missing binary is what would send it to the build
    run = mac.run(None, "--main")
    assert run.returncode != 0 and "has changes of its own" in run.stderr, run.stdout + run.stderr
    assert not [c for c in mac.calls() if c.startswith("go build")]


def test_the_default_is_the_latest_release_and_says_so_in_its_record(mac):
    assert mac.run().returncode == 0
    assert _resolved(mac) == {"mode": "release", "release-set": "2", "capsulectl": CORE_V, "capsule-engine-asset": f"capsule-engine-{CORE_V}-darwin-arm64",
                              "capsule-engine-sha256": _engine_digest(), "evidencebook": PIN["EVIDENCEBOOK_PIN"],
                              "capsule-cli": PIN["CAPSULE_CLI_PIN"], "capsulectl-actionstate-asset": f"capsulectl-actionstate-{CORE_V}-darwin-arm64",
                              "capsulectl-actionstate-sha256": hashlib.sha256(_launcher_body(CORE_V).encode()).hexdigest()}


def test_a_set_file_that_is_not_published_yet_is_used_instead_of_the_newest_one(mac, tmp_path):
    unpublished = json.loads((mac.stubs / "set.json").read_text())
    unpublished["release_set"] = 9
    path = tmp_path / "next set.json"
    path.write_text(json.dumps(unpublished))
    run = mac.run(extra_env={"ARD_RELEASE_SET_FILE": str(path)})
    assert run.returncode == 0, run.stdout + run.stderr
    assert f"Using the release set in {path} (not the newest published one)." in run.stdout
    assert _resolved(mac)["release-set"] == "9"


@pytest.mark.parametrize("content", [None, "{}"])
def test_a_set_file_that_is_missing_or_invalid_stops_the_set_up_and_never_takes_the_published_set(mac, tmp_path, content):
    path = tmp_path / "set-file.json"
    if content is not None:
        path.write_text(content)
    run = mac.run(extra_env={"ARD_RELEASE_SET_FILE": str(path)})
    assert run.returncode != 0 and f"the release set in {path} could not be used." in run.stderr, run.stdout + run.stderr
    assert not (mac.demo / "resolved.txt").exists() or _resolved(mac)["release-set"] != "2"


def test_a_set_file_with_main_stops(mac, tmp_path):
    run = mac.run(None, "--main", extra_env={"ARD_RELEASE_SET_FILE": str(tmp_path / "x.json")})
    assert run.returncode != 0 and "ARD_RELEASE_SET_FILE is for a release set-up only" in run.stderr, run.stdout + run.stderr


def test_the_newest_release_set_is_resolved_when_it_runs(fresh):
    mac = fresh
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    assert _resolved(mac)["capsulectl"] == CORE_V and _resolved(mac)["release-set"] == "2"
    # a newer set is published: the next run takes it, with its commits, without any change to this repository
    mac.add_release("v0.1.8", "a" * 40, "b" * 40)
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    assert _resolved(mac)["capsulectl"] == "v0.1.8" and _resolved(mac)["capsule-cli"] == "a" * 40
    assert _resolved(mac)["evidencebook"] == "b" * 40 and "capsule-engine" not in _resolved(mac)
    assert "Release set 3: capsulectl v0.1.8" in run.stdout


def test_a_release_set_that_cannot_be_read_stops_the_set_up_and_changes_nothing(fresh):
    mac = fresh
    (mac.stubs / "curl-fail").write_text("github.com")
    run = mac.run()
    assert run.returncode != 0 and "could not resolve the newest release set" in run.stderr, run.stderr
    assert not (mac.demo / "resolved.txt").exists() and not [c for c in mac.calls() if CHANGES.match(c)]


def test_the_tau2_readme_finds_the_same_common_release(fresh):
    """examples/tau2-live/README.md's release block, run on the stand-in GitHub: the newest published release, a company
    one when there is one."""
    readme = (HERE.parent / "tau2-live" / "README.md").read_text()
    start = readme.index("    REL=$(for r in")
    block = readme[start:readme.index("    V=${TAG##*/}", start) + len("    V=${TAG##*/}")]
    mac = fresh
    mac.tag("evidencebook", "capsulectl/v0.1.8", "8" * 40)  # tagged by evidencebook only, nothing published

    def resolved() -> str:
        run = subprocess.run(["/bin/bash", "-c", "(\n" + block + '\necho "V=$V"\n)'], env=mac.env,
                             capture_output=True, text=True)
        return run.stdout.strip()

    assert resolved() == f"V={CORE_V}"
    mac.add_release("v0.1.8", "a" * 40, "b" * 40)
    assert resolved() == "V=v0.1.8"
    (mac.stubs / "curl-fail").write_text("capsulectl/v0.1.8/")
    assert "V=v0" not in resolved(), "a failed probe stops, never an older version"


@pytest.mark.parametrize("shell", ["bash", "zsh"])
@pytest.mark.parametrize("failure", ["no-network", "nothing-published", "bad-checksum"])
def test_the_tau2_readme_installs_nothing_when_no_release_is_found(fresh, shell, failure, tmp_path):
    """The README's whole install block, run in a shell as a person pastes it: when the release cannot be found it
    exits non-zero and installs nothing (no capsule-engine, no capsulectl), where an empty V once let it go on."""
    sh = shutil.which(shell, path="/bin:/usr/bin:/opt/homebrew/bin")
    if not sh:
        pytest.skip(f"no {shell}")
    readme = (HERE.parent / "tau2-live" / "README.md").read_text()
    start = readme.index("  (\n    REL=$(for r in")
    end = readme.index("\n", readme.index("  && export PATH", start))
    block = readme[start:end]  # the subshell and the `&& export` that follows it, as pasted
    mac = fresh
    if failure == "no-network":
        (mac.stubs / "curl-fail").write_text("github.com")
    elif failure == "nothing-published":
        shutil.rmtree(mac.stubs / "releases")
    else:  # bad-checksum: the probes succeed, a downloaded plugin does not match its release's SHA256SUMS
        deal = mac.release[f"capsulectl-deal-{CORE_V}-darwin-arm64"]
        deal.write_text(deal.read_text() + "# changed\n")
    work = tmp_path / "tau2"
    work.mkdir()
    flags = ["-f", "-i"] if shell == "zsh" else []  # a Mac's interactive zsh has comments switched off (Sherlock2, #516)
    run = subprocess.run([sh, *flags, "-c", block + "\necho done-rc=$?"], cwd=work, env=mac.env, capture_output=True, text=True)
    assert "command not found: #" not in run.stderr and "number expected" not in run.stderr, run.stderr
    assert "done-rc=0" not in run.stdout, run.stdout + run.stderr
    assert "PATH" not in run.stdout and not [c for c in mac.calls() if c.startswith("go install")]
    assert not (work / ".tools" / "bin" / "capsulectl").exists() and not (work / ".tools" / "plugins" / "capsulectl-deal").exists()


def test_the_tau2_readme_block_has_no_comment_lines():
    """Interactive zsh, a Mac's default shell, has comments switched off: a `#` line pasted into it runs as a command
    (and a backticked word in it runs too), so the block's explanations are in the prose above it (Sherlock2, #516)."""
    readme = (HERE.parent / "tau2-live" / "README.md").read_text()
    block = readme[readme.index("  cd examples/tau2-live\n"):readme.index("\n  ```", readme.index("  cd examples/tau2-live\n"))]
    assert not [l for l in block.splitlines() if l.lstrip().startswith("#") or re.search(r"\s#\s", l)], block


def test_the_tau2_readme_installs_the_releases_own_engine_and_records_both_versions(fresh, tmp_path):
    readme = (HERE.parent / "tau2-live" / "README.md").read_text()
    start = readme.index("  (\n    REL=$(for r in")
    block = readme[start:readme.index("\n", readme.index("  && export PATH", start))]
    work = tmp_path / "tau2ok"
    work.mkdir()
    run = subprocess.run(["/bin/bash", "-c", block + "\necho done-rc=$?"], cwd=work, env=fresh.env, capture_output=True,
                         text=True)
    assert "done-rc=0" in run.stdout, run.stdout + run.stderr
    assert (work / ".tools" / "resolved.txt").read_text() == f"capsulectl {CORE_V}\ncapsule-engine from capsulectl release {CORE_V}\n"
    assert (work / ".tools" / "bin" / "capsule-engine").read_text() == _engine_body(CORE_V)
    assert not [c for c in fresh.calls() if c.startswith("go install")]


def test_the_tau2_readme_installs_nothing_when_the_engine_does_not_match_its_checksum(fresh, tmp_path):
    readme = (HERE.parent / "tau2-live" / "README.md").read_text()
    start = readme.index("  (\n    REL=$(for r in")
    block = readme[start:readme.index("\n", readme.index("  && export PATH", start))]
    engine = fresh.release[f"capsule-engine-{CORE_V}-darwin-arm64"]
    engine.write_text(engine.read_text() + "# changed\n")
    work = tmp_path / "tau2bad"
    work.mkdir()
    run = subprocess.run(["/bin/bash", "-c", block + "\necho done-rc=$?"], cwd=work, env=fresh.env, capture_output=True,
                         text=True)
    assert "done-rc=0" not in run.stdout and "PATH" not in run.stdout, run.stdout + run.stderr
    assert not (work / ".tools" / "bin" / "capsule-engine").exists()
    # and nothing else of the release: an upgrade is never left with new plugins beside an old engine
    assert not (work / ".tools" / "bin" / "capsulectl").exists() and not (work / ".tools" / "plugins" / "capsulectl-deal").exists()


def test_the_testbed_passes_main_to_the_set_up(mainmac):
    mac = mainmac
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    run = mac.run(None, "--main", "--witness", "local", script=HERE / "testbed.sh")
    assert run.returncode == 0, run.stdout + run.stderr
    assert _resolved(mac)["mode"] == "main" and _resolved(mac)["evidencebook"] == MAIN_SHA["evidencebook"]
    assert any(c.endswith("testbed.py up --witness local") for c in mac.calls())
    # the set-up prints once: the reset that starts the run is told main was just resolved and does not set up again (#542)
    assert run.stdout.count("Checking what the demo needs") == 1 and "Next:" not in run.stdout
    run = mac.run(None, "--witness", "local", script=HERE / "testbed.sh")  # without it: back to the pins, as before
    assert run.returncode == 0, run.stdout + run.stderr
    assert _resolved(mac)["mode"] == "release"


# The testbed.sh of 7c361a2, before #542: it sets no flag for the reset and runs the set-up, then testbed.py, from its own old text.
OLD_TESTBED_SH = r"""#!/bin/bash
set -euo pipefail
main() {
  local demo="${ARD_DEMO_DIR:-$HOME/ard-demo}"
  local skills="$demo/evidencebook-skills"
  local setup_args=()
  if [ "${1:-}" = --main ]; then setup_args=(--main); shift; fi
  ARD_SETUP_WITNESS=testbed /bin/bash "$skills/examples/ard/setup.sh" ${setup_args[@]+"${setup_args[@]}"}
  export ARD_EVIDENCEBOOK="$demo/evidencebook" \
    CAPSULECTL_DEAL="$HOME/.local/lib/capsulectl/plugins/capsulectl-deal" \
    CAPSULE_ENGINE="$demo/bin/capsule-engine"
  cd "$skills"
  exec "$skills/.venv/bin/python" "$skills/examples/ard/testbed.py" up "$@"
}
main "$@"
"""


def _marker(mac):
    """The marker line the stand-in testbed.py saw (its own process id, then the file's text), or None."""
    lines = [c for c in mac.calls() if c.startswith("marker pid=")]
    assert len(lines) == 1, lines
    pid, _, rest = lines[0].removeprefix("marker pid=").partition(" ")
    return pid, rest.split()


def test_the_set_up_vouches_for_its_main_in_a_marker_naming_the_testbed_process_and_commit(mainmac):
    """#542: testbed.py is the process testbed.sh became by exec, so the marker's process id is testbed.py's own."""
    mac = mainmac
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    run = mac.run(None, "--main", "--witness", "local", script=HERE / "testbed.sh")
    assert run.returncode == 0, run.stdout + run.stderr
    pid, (commit, stamp, parent) = _marker(mac)
    assert parent == pid and len(commit) == 40 and abs(int(stamp) - time.time()) < 300
    assert not (mac.demo / ".main-resolved.tmp").exists()


def test_a_testbed_sh_from_before_the_fix_still_prints_the_set_up_once_through_the_marker(mainmac, tmp_path):
    """#542, the reported case: the old text keeps running after the set-up moved the checkout and sets no flag; the set-up's
    marker, which names the old text's process, is what the new testbed.py reads."""
    mac = mainmac
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    old = tmp_path / "old-testbed.sh"
    old.write_text(OLD_TESTBED_SH)
    run = mac.run(None, "--main", "--witness", "local", script=old)
    assert run.returncode == 0, run.stdout + run.stderr
    pid, (commit, stamp, parent) = _marker(mac)
    assert parent == pid
    assert run.stdout.count("Checking what the demo needs") == 1 and "Next:" not in run.stdout


@pytest.mark.parametrize("args, marker", [(("--main",), True), ((), False)])
def test_only_a_testbed_main_set_up_leaves_a_marker(mainmac, args, marker):
    mac = mainmac
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    assert mac.run(None, *args, "--witness", "local", script=HERE / "testbed.sh").returncode == 0
    assert (mac.demo / ".main-resolved").exists() is marker  # the stand-in testbed.py leaves it where the real one deletes it


def test_a_set_up_run_alone_leaves_no_marker_and_a_failed_one_clears_an_old_marker(mainmac):
    mac = mainmac
    _set_core_main(mac, MAIN_SHA["capsule-evidence"])
    marker = mac.demo / ".main-resolved"
    marker.write_text("0" * 40 + " 1 1\n")  # left by some earlier run
    (mac.stubs / "witness-rc").write_text("1\n")  # outside testbed mode a refusing witness stops the set-up
    run = mac.run(None, "--main")
    assert run.returncode != 0 and not marker.exists()
    (mac.stubs / "witness-rc").write_text("0\n")
    assert mac.run(None, "--main").returncode == 0 and not marker.exists()  # not in testbed mode: nothing to vouch for


@pytest.mark.parametrize("ref", ["claude/a-branch", "origin/claude/a-branch", "deadbeef", "the commit"])
def test_a_branch_is_tried_by_its_name_alone_as_well(tmp_path, ref):
    """evidencebook-skills#1194: ARD_SKILLS_REF with a bare branch name stopped with git's
    "'--detach' cannot be used with '-b/-B/--orphan'"."""
    env = {**os.environ, "GIT_CONFIG_GLOBAL": os.devnull, "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid",
           "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.invalid"}

    def git(where, *args):
        return subprocess.run(["git", "-C", str(where), *args], env=env, check=True, capture_output=True, text=True).stdout.strip()
    origin = tmp_path / "origin"
    origin.mkdir()
    git(origin, "init", "-q", "-b", "main")
    git(origin, "commit", "-q", "--allow-empty", "-m", "one")
    git(tmp_path, "clone", "-q", str(origin), str(tmp_path / "examples" / "repo"))
    branch = "deadbeef" if ref == "deadbeef" else "claude/a-branch"  # a name that looks like a commit's
    git(origin, "checkout", "-q", "-b", branch)
    git(origin, "commit", "-q", "--allow-empty", "-m", "two")
    tip = git(origin, "rev-parse", "HEAD")
    text = (HERE / "setup.sh").read_text()
    at_commit = text[text.index("at_commit() {"):]
    at_commit = at_commit[:at_commit.index("\n}\n") + 3]
    script = ('set -eu\nsay() { :; }\nalready() { :; }\nstop() { echo "$*" >&2; exit 1; }\nrun() { "$@"; }\n'
              f'DEMO={tmp_path / "examples"}\n{at_commit}\nat_commit repo "$1"\n')
    if ref == "the commit":
        git(tmp_path / "examples" / "repo", "fetch", "-q", "origin")
        ref = tip
    done = subprocess.run(["bash", "-c", script, "bash", ref], env=env, capture_output=True, text=True)
    assert done.returncode == 0, done.stderr
    assert git(tmp_path / "examples" / "repo", "rev-parse", "HEAD") == tip


@pytest.mark.parametrize("ref", ["claude/a-branch", "origin/claude/a-branch", "origin/main~1", "main~1"])
def test_a_branch_deleted_on_origin_is_not_built_from_its_old_tracking_ref(tmp_path, ref):
    env = {**os.environ, "GIT_CONFIG_GLOBAL": os.devnull, "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid",
           "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.invalid"}

    def git(where, *args):
        return subprocess.run(["git", "-C", str(where), *args], env=env, check=True, capture_output=True, text=True).stdout.strip()
    origin = tmp_path / "origin"
    origin.mkdir()
    git(origin, "init", "-q", "-b", "main")
    git(origin, "commit", "-q", "--allow-empty", "-m", "one")
    git(origin, "commit", "-q", "--allow-empty", "-m", "one more")  # so main~1 names a commit
    git(origin, "branch", "claude/a-branch")
    git(tmp_path, "clone", "-q", str(origin), str(tmp_path / "examples" / "repo"))  # holds origin/claude/a-branch
    git(origin, "branch", "-q", "-D", "claude/a-branch")
    git(origin, "tag", "claude/a-branch")  # a tag of the same name is not the branch
    git(tmp_path / "examples" / "repo", "tag", "origin/claude/a-branch")  # nor a local one spelled like its tracking ref
    text = (HERE / "setup.sh").read_text()
    at_commit = text[text.index("at_commit() {"):]
    at_commit = at_commit[:at_commit.index("\n}\n") + 3]
    script = ('set -eu\nsay() { :; }\nalready() { :; }\nstop() { echo "$*" >&2; exit 1; }\nrun() { "$@"; }\n'
              f'DEMO={tmp_path / "examples"}\n{at_commit}\nat_commit repo "$1"\n')
    done = subprocess.run(["bash", "-c", script, "bash", ref], env=env, capture_output=True, text=True)
    assert done.returncode != 0, done.stdout


# evidencebook#1816: the rules-check launcher (capsulectl-actionstate) is installed beside the engine, checked against the
# release set's digest, and never put in the plugin root, where the actionstate.ai plugin of the same name lives.
def _launcher(mac) -> Path:
    return mac.demo / "bin" / "capsulectl-actionstate"


def test_a_release_set_up_installs_the_launcher_checked_against_the_set_and_leaves_a_plugin_of_that_name_alone(mac):
    _launcher(mac).unlink()
    other = mac.plugins / "capsulectl-actionstate"
    other.write_bytes(b"the actionstate.ai plugin\n")  # a person's own plugin of the same name: never replaced
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    assert hashlib.sha256(_launcher(mac).read_bytes()).hexdigest() == hashlib.sha256(_launcher_body(CORE_V).encode()).hexdigest()
    assert os.access(_launcher(mac), os.X_OK)
    assert other.read_bytes() == b"the actionstate.ai plugin\n"
    assert any(u.endswith(f"capsulectl-actionstate-{CORE_V}-darwin-arm64") for u in _downloads(mac))
    run = mac.run()
    assert run.returncode == 0 and _downloads(mac) == [] and f"already installed ({CORE_V})" in run.stdout


def test_a_launcher_that_is_not_the_one_the_set_names_is_replaced(mac):
    _launcher(mac).write_text("#!/bin/bash\n# another build\n")
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    assert _launcher(mac).read_text() == _launcher_body(CORE_V)


def test_a_launcher_the_set_does_not_list_stops_the_set_up(mac):
    _unlist(mac, "capsulectl", f"capsulectl-actionstate-{CORE_V}-darwin-arm64")
    run = mac.run()
    assert run.returncode != 0 and f"lists no capsulectl-actionstate-{CORE_V}-darwin-arm64" in run.stderr


def test_main_installs_the_launcher_the_plugin_build_made_and_repairs_a_missing_one(mainmac):
    mac = mainmac
    other = mac.plugins / "capsulectl-actionstate"
    other.write_bytes(b"the actionstate.ai plugin\n")
    assert mac.run(None, "--main").returncode == 0
    built = next((mac.demo / "dist").glob("main-*/capsulectl-actionstate-main-*-darwin-arm64"))
    assert _launcher(mac).read_bytes() == built.read_bytes() and os.access(_launcher(mac), os.X_OK)
    assert other.read_bytes() == b"the actionstate.ai plugin\n"
    _launcher(mac).unlink()  # a missing launcher sends the next run back to the build
    run = mac.run(None, "--main")
    assert run.returncode == 0 and "Building the book and deal plugins" in run.stdout, run.stdout + run.stderr
    assert _launcher(mac).read_bytes() == built.read_bytes()


def test_a_checkout_just_downloaded_is_not_said_to_be_already_at_its_commit(tmp_path):
    """#1898 F4: a fresh folder printed "Downloading ..." and then "already at <commit>"; the second run, which downloads
    nothing, still says "already at"."""
    env = {**os.environ, "GIT_CONFIG_GLOBAL": os.devnull, "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid",
           "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.invalid"}
    origin = tmp_path / "origin"
    origin.mkdir()
    subprocess.run(["git", "-C", str(origin), "init", "-q", "-b", "main"], env=env, check=True)
    subprocess.run(["git", "-C", str(origin), "commit", "-q", "--allow-empty", "-m", "one"], env=env, check=True)
    tip = subprocess.run(["git", "-C", str(origin), "rev-parse", "HEAD"], env=env, check=True, capture_output=True,
                         text=True).stdout.strip()
    text = (HERE / "setup.sh").read_text()
    at_commit = text[text.index("at_commit() {"):]
    at_commit = at_commit[:at_commit.index("\n}\n") + 3]
    script = ('set -eu\nsay() { echo "$*"; }\nalready() { echo "  $*"; }\nstop() { echo "$*" >&2; exit 1; }\nrun() { "$@"; }\n'
              f'DEMO={shlex.quote(str(tmp_path / "examples"))}\nORG={shlex.quote(str(tmp_path))}\n{at_commit}\n'
              'at_commit origin "$1"\n')
    first = subprocess.run(["bash", "-c", script, "bash", tip], env=env, capture_output=True, text=True)
    assert first.returncode == 0, first.stderr
    assert "Downloading origin" in first.stdout and "already at" not in first.stdout, first.stdout
    again = subprocess.run(["bash", "-c", script, "bash", tip], env=env, capture_output=True, text=True)
    assert again.returncode == 0 and f"origin: already at {tip[:7]}" in again.stdout, again.stdout + again.stderr


@pytest.mark.parametrize("name", ["evidencebook-skills", "evidencebook"])
def test_both_checkouts_are_cloned_without_the_historys_files(mac, name):
    """#3371: each of the two clones is blobless. (The run after the first clone stops: the stand-in clone is empty.)"""
    shutil.rmtree(mac.demo / name)
    out = mac.run()
    clones = [c for c in mac.calls() if c.startswith("git clone")]
    assert [c.rsplit("/", 1)[1] for c in clones] == [name], out.stdout + out.stderr
    assert clones[0].startswith("git clone -q --filter=blob:none ") and "/evidencebook " in clones[0], clones


def test_a_blobless_checkout_still_moves_to_a_branch_and_to_a_commit(tmp_path):
    """#3371: what --update and a ref override do (at_commit), on a checkout cloned without the history's files."""
    env = {**os.environ, "GIT_CONFIG_GLOBAL": os.devnull, "GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.invalid",
           "GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.invalid"}

    def git(where, *args):
        return subprocess.run(["git", "-C", str(where), *args], env=env, check=True, capture_output=True, text=True).stdout.strip()
    origin = tmp_path / "origin"
    origin.mkdir()
    git(origin, "init", "-q", "-b", "main")
    git(origin, "config", "uploadpack.allowFilter", "true")
    git(origin, "config", "uploadpack.allowAnySHA1InWant", "true")

    def commit(text):
        (origin / "f").write_text(text)
        git(origin, "add", "f")
        git(origin, "commit", "-q", "-m", text)
        return git(origin, "rev-parse", "HEAD")
    first, second = commit("one"), commit("two")
    text = (HERE / "setup.sh").read_text()
    at_commit = text[text.index("at_commit() {"):]
    at_commit = at_commit[:at_commit.index("\n}\n") + 3]
    script = ('set -eu\nsay() { :; }\nalready() { :; }\nstop() { echo "$*" >&2; exit 1; }\nrun() { "$@"; }\n'
              f'DEMO={shlex.quote(str(tmp_path / "examples"))}\nORG={shlex.quote("file://" + str(tmp_path))}\n{at_commit}\n'
              'at_commit origin "$1"\n')
    checkout = tmp_path / "examples" / "origin"

    def move(ref):
        done = subprocess.run(["bash", "-c", script, "bash", ref], env=env, capture_output=True, text=True)
        assert done.returncode == 0, done.stderr
        return git(checkout, "rev-parse", "HEAD"), (checkout / "f").read_text()
    assert move("origin/main") == (second, "two")
    assert git(checkout, "config", "remote.origin.partialclonefilter") == "blob:none"
    assert move(first) == (first, "one")  # a ref override to an older commit: its files are fetched then
    git(origin, "checkout", "-q", "-b", "claude/a-branch")
    third = commit("three")
    assert move("claude/a-branch") == (third, "three")  # --update to what a branch now holds


def test_the_viewers_words_command_is_installed_at_the_sets_npm_version_and_only_once(mac):
    shutil.rmtree(mac.demo / "viewer-words")
    run = mac.run()
    assert run.returncode == 0, run.stdout + run.stderr
    installs = lambda: [c for c in mac.calls() if c.startswith("npm install") and c.endswith(f"/viewer-words @action-state-group/capsule-viewer@{VIEWER_VERSION}")]
    assert len(installs()) == 1 and "Installing the viewer's words command" in run.stdout
    assert not [c for c in mac.calls() if c.startswith("npm") and " -g" in c]
    again = mac.run()
    assert again.returncode == 0 and "the viewer's words command: already installed" in again.stdout
    assert not installs()  # the second run's calls: nothing is installed again


@pytest.mark.parametrize(("pgrep", "ps", "code"), [
    ("echo {pid}", "echo /Applications/Goose.app/Contents/MacOS/Goose", 0),
    ("echo {pid}", "echo /bin/zsh", 1),
    ("exit 1", "exit 0", 1),
    ("echo {pid}", "exit 1", 9),
    ("echo 1", "exit 1", 9),  # another user's live process: kill -0 is refused, not "no such process"
    ("echo 999999", "exit 1", 1),  # gone between pgrep and ps
    ("exit 3", "exit 0", 9),
])
def test_only_goose_itself_counts_as_a_running_goose(tmp_path, pgrep, ps, code):
    """actionstate#4527: a shell whose command line names Goose's program read as "Goose did not quit". A check that
    cannot be made stops the set-up, as reset.py's does."""
    _exe(tmp_path / "pgrep", pgrep.format(pid=os.getpid()))
    _exe(tmp_path / "ps", ps)
    text = (HERE / "setup.sh").read_text()
    start = text.index("goose_running() {")
    function = text[start:text.index("\n}\n", start) + 3]
    run = subprocess.run(["bash", "-c", f"set -euo pipefail\nstop() {{ echo \"$*\" >&2; exit 9; }}\n{function}goose_running"],
                         env={"PATH": f"{tmp_path}:/usr/bin:/bin"}, capture_output=True, text=True)
    assert run.returncode == code, run.stderr
    assert ("Could not check whether Goose runs" in run.stderr) == (code == 9)
