#!/usr/bin/env bash
# test-release-settings.sh -- release-settings.sh, run without --apply, prints what it would set:
# the company environments take the company tag, engine-go-release the main branch, only that tag is creation-restricted (the release workflow
# pushes the per-package tags itself), and every package and module tag prefix of both package files,
# the company tag and the old capsulectl tags are immutable. `gh` is a stub: nothing is read or written.
set -euo pipefail
here=$(cd "$(dirname "$0")" && pwd)
root=$(cd "$here/../../.." && pwd)
work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT

mkdir "$work/bin"
cat > "$work/bin/gh" <<'STUB'
#!/usr/bin/env bash
# users/<login> answers an id; anything else would be a read or write the dry run must not make.
case "$*" in
  "api users/"*) echo 1000 ;;
  *) echo "gh stub: unexpected call: $*" >&2; exit 99 ;;
esac
STUB
chmod +x "$work/bin/gh"

out="$work/out.txt"
PATH="$work/bin:$PATH" "$here/release-settings.sh" > "$out" 2> "$work/err.txt" || { cat "$work/err.txt"; echo "FAIL: the dry run exited nonzero" >&2; exit 1; }

grep -q '"name": "actionstate/v\*", "type": "tag"' "$out" || { echo "FAIL: capsulectl-release does not take actionstate/v*" >&2; exit 1; }
grep -q '"name": "actionstate/v\*-\*", "type": "tag"' "$out" || { echo "FAIL: the candidate environment does not take actionstate/v*-*" >&2; exit 1; }
if grep -q '"name": "capsulectl/v' "$out"; then echo "FAIL: an environment still takes capsulectl tags" >&2; exit 1; fi

# The engine tag workflow's environment takes the main branch alone.
grep -qF 'environments/engine-go-release/deployment-branch-policies {"name": "main", "type": "branch"}' "$out" || { echo "FAIL: engine-go-release does not take the main branch" >&2; exit 1; }
test "$(grep -c '"type": "branch"' "$out")" = 1 || { echo "FAIL: another environment takes a branch" >&2; exit 1; }

# The creation rule names the company tag alone.
creation=$(awk '/"name": "company release tags: maintainers create"/{f=1} f&&/"include"/{g=1} g{print} g&&/\]/{exit}' "$out" | grep -o 'refs/tags/[^"]*' | tr '\n' ' ')
test "$creation" = "refs/tags/actionstate/v* " || { echo "FAIL: the creation rule covers: $creation" >&2; exit 1; }

# Every tag prefix of the package files, and the company and old capsulectl tags, is in the immutable rule.
immutable=$(awk '/"name": "release tags: immutable"/{f=1} f&&/"include"/{g=1} g{print} g&&/\]/{exit}' "$out" | grep -o 'refs/tags/[^"]*')
want=$(jq -r '[to_entries[] | select(.value | type == "object") | .value.tag_prefix // empty] | .[]' "$root/.github/company-packages.json" "$root/.github/releases.json")
for prefix in $want actionstate/v capsulectl/v v report/v; do
  grep -qxF "refs/tags/$prefix*" <<<"$immutable" || { echo "FAIL: the immutable rule lacks $prefix*" >&2; exit 1; }
done
test -n "$want" || { echo "FAIL: no tag prefix read from the package files" >&2; exit 1; }

# An unknown argument is refused.
if PATH="$work/bin:$PATH" "$here/release-settings.sh" --bogus > /dev/null 2>&1; then echo "FAIL: --bogus was accepted" >&2; exit 1; fi
echo "ok   release-settings.sh dry run"
