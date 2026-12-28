#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# viewer-goproxy.sh on a made-up repository: no network. usage: bash .github/scripts/viewer-goproxy_test.sh
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
t=$(mktemp -d)
trap 'rm -rf "$t"' EXIT
fail() { echo "FAIL: $*" >&2; exit 1; }
export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@example.com GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@example.com
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null GITHUB_REPOSITORY=action-state-group/actionstate
unset GITHUB_ENV GITHUB_TOKEN

mod=github.com/action-state-group/actionstate/report/viewer/go
git init -q -b main "$t/origin"
cd "$t/origin"
mkdir -p report/viewer/go/sub/nested report/viewer/go/vendor/x app internal/plugin .github/scripts
printf 'module %s\n' "$mod" > report/viewer/go/go.mod
echo 'package v // pinned' > report/viewer/go/v.go
printf 'module nested\n' > report/viewer/go/sub/nested/go.mod
echo 'package n' > report/viewer/go/sub/nested/n.go
echo 'package x' > report/viewer/go/vendor/x/x.go
echo 'kept, as Go keeps it' > report/viewer/go/vendor/README
echo 'root licence' > LICENSE
git add -A && git commit -qm pinned
pinned=$(git rev-parse HEAD)
short=${pinned:0:12}
version=v0.45.1-0.20261225135446-$short
cp "$here/viewer-goproxy.sh" .github/scripts/
printf 'module app\nrequire (\n\t%s %s\n\tgithub.com/action-state-group/actionstate/engine/go v0.46.0\n)\n' "$mod" "$version" > app/go.mod
# a go.mod two folders down, as internal/plugin's, pins a version of its own (actionstate#3873)
deep=v0.45.1-0.20261225135447-$short
printf 'module plugin\nrequire %s %s\n' "$mod" "$deep" > internal/plugin/go.mod
echo 'package v // working tree, later' > report/viewer/go/v.go
git add -A && git commit -qm later
git config uploadpack.allowReachableSHA1InWant true

mkdir -p "$t/api/repos/action-state-group/actionstate/commits"
printf '%s' "$pinned" > "$t/api/repos/action-state-group/actionstate/commits/$short"
export GITHUB_API_URL="file://$t/api"

# A shallow clone, as actions/checkout makes: the pinned commit is fetched alone, and its files are what is served.
git clone -q --depth=1 "file://$t/origin" "$t/clone"
env_file="$t/env"
GITHUB_ENV="$env_file" bash "$t/clone/.github/scripts/viewer-goproxy.sh" "$t/proxy" >/dev/null 2>"$t/log" || fail "$(cat "$t/log")"
at="$t/proxy/$mod/@v"
grep -qx "GOPROXY=file://.*/proxy,https://proxy.golang.org,direct" "$env_file" || fail "GOPROXY not set: $(cat "$env_file")"
[ "$(cat "$at/$version.mod")" = "module $mod" ] || fail ".mod"
[ -f "$at/$deep.zip" ] || fail "a go.mod two folders down was not read"
grep -q "\"Version\": \"$version\"" "$at/$version.info" || fail ".info"
prefix="$mod@$version"
names=$(python3 -c 'import sys,zipfile; print(*sorted(zipfile.ZipFile(sys.argv[1]).namelist()), sep="\n")' "$at/$version.zip")
want=$(printf '%s\n' "$prefix/LICENSE" "$prefix/go.mod" "$prefix/v.go" "$prefix/vendor/README")
[ "$names" = "$want" ] || fail "zip holds: $names"
[ "$(python3 -c 'import sys,zipfile; print(zipfile.ZipFile(sys.argv[1]).read(sys.argv[2]).decode().strip())' "$at/$version.zip" "$prefix/v.go")" = "package v // pinned" ] \
  || fail "the working tree was served, not the pinned commit"
[ ! -e "$t/proxy/github.com/action-state-group/actionstate/engine" ] || fail "a tagged version is the public proxy's"
[ "$(git -C "$t/clone" rev-list --all --count)" = 1 ] || fail "more than the two commits was fetched"

# A pin whose commit cannot be had fails with one sentence, and no GOPROXY is set.
printf 'module app\nrequire %s v0.45.1-0.20261225135446-0123456789ab\n' "$mod" > "$t/clone/app/go.mod"
printf '%s' 0123456789ab0123456789ab0123456789ab0123 > "$t/api/repos/action-state-group/actionstate/commits/0123456789ab"
: > "$env_file"
if GITHUB_ENV="$env_file" bash "$t/clone/.github/scripts/viewer-goproxy.sh" "$t/proxy2" >/dev/null 2>"$t/log"; then
  fail "a missing commit passed"
fi
grep -q "cannot fetch the pinned commit 0123456789ab" "$t/log" || fail "message: $(cat "$t/log")"
[ ! -s "$env_file" ] || fail "GOPROXY set after a failure"
# A fetch that hangs holding shallow.lock is stopped so that git can remove its lock, and the retry passes
# (actionstate#3705). The stand-in git hangs on the first fetch only; $STUCK says what it does on SIGTERM.
mkdir "$t/bin"
cat > "$t/bin/git" <<'STUB'
#!/usr/bin/env bash
if [[ " $* " == *" fetch "* && ! -e "$MARK" ]]; then
  : > "$MARK"
  lock=$2/.git/shallow.lock  # the script calls git -C <checkout> ...
  # The handler is set before the lock exists, so a stop at any moment finds it.
  if [ "$STUCK" = ignores ]; then trap '' TERM; else trap 'rm -f "$lock"; exit 143' TERM; fi
  : > "$lock"
  if [ "$STUCK" = orphans ]; then  # a helper that ignores SIGTERM and holds none of the pipes
    (trap '' TERM; exec sleep 60) >/dev/null 2>&1 &
  elif [ "$STUCK" = tidies ]; then  # a helper that lets go of the pipes and needs a moment to clean up
    (trap 'sleep 1; : > "$MARK.tidied"; exit 0' TERM; sleep 60 & wait $!) >/dev/null 2>&1 &
  else
    sleep 60 &
  fi
  echo $! > "$MARK.helper"
  wait $!
fi
exec "$REAL_GIT" "$@"
STUB
chmod +x "$t/bin/git"
REAL_GIT=$(command -v git)
printf 'module app\nrequire %s %s\n' "$mod" "$version" > "$t/origin/app/go.mod"
gone() {  # gone <clone>: the stand-in's helper is not running any more (a zombie nobody has reaped yet is not)
  local pid; pid=$(cat "$1.fetched.helper")
  for _ in 1 2 3 4 5 6 7 8 9 10; do case "$(ps -o stat= -p "$pid" 2>/dev/null)" in ""|Z*) return 0 ;; esac; sleep 0.5; done
  return 1
}
stuck() {  # stuck <cleans|orphans|tidies|ignores> <clone> <proxy>
  git clone -q --depth=1 "file://$t/origin" "$2"
  printf 'module app\nrequire %s %s\n' "$mod" "$version" > "$2/app/go.mod"
  PATH="$t/bin:$PATH" REAL_GIT="$REAL_GIT" MARK="$2.fetched" STUCK="$1" VIEWER_GOPROXY_GIT_TIMEOUT=15 VIEWER_GOPROXY_GIT_GRACE=6 \
    bash "$2/.github/scripts/viewer-goproxy.sh" "$3" >/dev/null 2>"$t/log"
}
stuck cleans "$t/clone3" "$t/proxy3" || fail "the retry after a stopped fetch failed: $(cat "$t/log")"
[ -e "$t/clone3.fetched" ] || fail "the stand-in git was never asked to fetch"
[ -f "$t/proxy3/$mod/@v/$version.zip" ] || fail "no zip after the retry"
gone "$t/clone3" || fail "the stopped fetch left its helper running"
stuck orphans "$t/clone5" "$t/proxy5" || fail "the retry after an orphaned helper failed: $(cat "$t/log")"
gone "$t/clone5" || fail "a helper that ignored SIGTERM was left running"
stuck tidies "$t/clone6" "$t/proxy6" || fail "the retry after a tidying helper failed: $(cat "$t/log")"
[ -e "$t/clone6.fetched.tidied" ] || fail "a helper was killed before the grace was up"
if stuck ignores "$t/clone4" "$t/proxy4"; then fail "a left-over lock passed"; fi
gone "$t/clone4" || fail "SIGKILL did not follow"
grep -q "attempt 1: git ran past 15 s and was stopped" "$t/log" || fail "first error not printed: $(cat "$t/log")"
grep -q "attempt 2: .*shallow.lock.*File exists" "$t/log" || fail "second error not printed: $(cat "$t/log")"
grep -q "shallow.lock is still there; this script does not remove it" "$t/log" || fail "lock not reported: $(cat "$t/log")"
[ -e "$t/clone4/.git/shallow.lock" ] || fail "the lock was removed"
echo "viewer-goproxy_test: ok"
