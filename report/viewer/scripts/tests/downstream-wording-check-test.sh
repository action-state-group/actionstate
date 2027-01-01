#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# Tests scripts/downstream-wording-check.sh on a throwaway repository and fake
# downstream checkouts: a removed string a downstream repository uses is
# reported and fails; an unused one is not; a pull request of that repository
# acknowledges it; a pull request of another repository does not; a moved or
# still-said string, or a common phrase another string still says, is not removed; a short label in a JSON pack is
# searched; an unreachable repository is skipped, or fails under --strict.
set -euo pipefail
# ci-local.sh runs this test with the caller's DOWNSTREAM_WORDING_ACK in the environment; the cases below set it
# themselves where they test it.
unset DOWNSTREAM_WORDING_ACK

export GIT_AUTHOR_NAME=test GIT_AUTHOR_EMAIL=test@example.invalid
export GIT_COMMITTER_NAME=test GIT_COMMITTER_EMAIL=test@example.invalid
script="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)/scripts/downstream-wording-check.sh"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

repo="$work/viewer"
down="$work/down"
mkdir -p "$repo/go/receipt" "$repo/ts/src" "$down/evidencebook-skills" "$down/capsule-cli"
git -C "$repo" init -q -b main
cat > "$repo/ts/src/words.ts" <<'TS'
export const A = "Time-stamped by {witness}";
export const B = "A line nobody else uses";
export const C = "Shared line stays here";
export const D = "Shared line stays here";
TS
cat > "$repo/go/receipt/wording-en.json" <<'JSON'
{ "badge.demo": "DEMO", "badge.other": "Plain label" }
JSON
git -C "$repo" add -A && git -C "$repo" commit -q -m base
git -C "$repo" update-ref refs/remotes/origin/main HEAD

echo 'expect(page).toContain("Time-stamped by")' > "$down/evidencebook-skills/e2e.ts"
echo 'Shared line stays here' > "$down/capsule-cli/notes.txt"
echo 'the DEMO badge' > "$down/capsule-cli/readme.md"

fail() { echo "downstream-wording-check-test: $*" >&2; exit 1; }
run() { (cd "$repo" && "$script" --repos-dir "$down" "$@" 2>&1); }

# No change: nothing to search.
out="$(run)" || fail "an unchanged tree failed: $out"
case "$out" in *"no wording string removed"*) ;; *) fail "unchanged: $out" ;; esac

# A removed string a downstream repository uses is reported with repo:path:line, and fails.
sed -i.bak 's/Time-stamped by {witness}/Witness time stamp: {witness}/' "$repo/ts/src/words.ts" && rm "$repo/ts/src/words.ts.bak"
if out="$(run)"; then fail "a used removed string passed: $out"; fi
case "$out" in *"action-state-group/evidencebook-skills:e2e.ts:1:"*) ;; *) fail "hit not reported as repo:path:line: $out" ;; esac

# A pull request of that repository, by --ack or in the body, acknowledges it.
out="$(run --ack https://github.com/action-state-group/evidencebook-skills/pull/733)" || fail "ack failed: $out"
echo 'Fixes https://github.com/action-state-group/evidencebook-skills/pull/733' > "$work/body.md"
out="$(run --pr-body-file "$work/body.md")" || fail "body ack failed: $out"

# An audit comment of this pull request that names every hit of the repository acknowledges it; one that misses a hit,
# names a longer line number, or sits on another pull request does not (a false positive audited by hand).
echo 'action-state-group/evidencebook-skills:e2e.ts:1 is a docs line, not a consumer.' > "$work/audit.md"
c1=https://github.com/action-state-group/capsule-viewer/pull/837#issuecomment-111
out="$(run --pr-number 837 --comment-file 111="$work/audit.md" --ack "$c1")" || fail "an audit comment naming the hit failed: $out"
case "$out" in *"acknowledged by the audit comment"*) ;; *) fail "audit ack not reported: $out" ;; esac
echo 'action-state-group/evidencebook-skills:e2e.ts:12 only' > "$work/audit-long.md"
if out="$(run --pr-number 837 --comment-file 111="$work/audit-long.md" --ack "$c1")"; then fail "e2e.ts:12 acknowledged the hit e2e.ts:1: $out"; fi
case "$out" in *"does not name"*) ;; *) fail "missing hit not reported: $out" ;; esac
echo 'nothing listed' > "$work/audit-none.md"
if out="$(run --pr-number 837 --comment-file 111="$work/audit-none.md" --ack "$c1")"; then fail "an audit comment naming no hit passed: $out"; fi
if out="$(run --pr-number 838 --comment-file 111="$work/audit.md" --ack "$c1")"; then fail "a comment of another pull request passed: $out"; fi
case "$out" in *"not on this pull request"*) ;; *) fail "other-PR comment not reported: $out" ;; esac
if out="$(run --pr-number 837 --ack "https://github.com/action-state-group/capsule-cli/pull/837#issuecomment-111" --comment-file 111="$work/audit.md")"; then fail "a comment of another repository passed: $out"; fi
if out="$(run --pr-number 837 --ack "$c1")"; then fail "a comment that cannot be read passed: $out"; fi

# The comment URL in the pull request body counts like one passed to --ack (a plain ci-local run reads the body).
echo "Audit: $c1" > "$work/body-audit.md"
out="$(run --pr-number 837 --comment-file 111="$work/audit.md" --pr-body-file "$work/body-audit.md")" || fail "an audit comment named in the body failed: $out"
case "$out" in *"acknowledged by the audit comment"*) ;; *) fail "body audit ack not reported: $out" ;; esac
if out="$(run --pr-number 837 --comment-file 111="$work/audit-none.md" --pr-body-file "$work/body-audit.md")"; then fail "a body audit comment naming no hit passed: $out"; fi

# A comment link in the body that is not this pull request's audit (a downstream pull request's comment, another
# capsule-viewer pull request's) is ignored and keeps the pull-request acknowledgment of the same body.
printf 'Fixes https://github.com/action-state-group/evidencebook-skills/pull/733#issuecomment-123\nand https://github.com/action-state-group/capsule-viewer/pull/700#issuecomment-9\n' > "$work/body-other.md"
out="$(run --pr-number 837 --pr-body-file "$work/body-other.md")" || fail "unrelated comment links in the body broke the pull-request ack: $out"
if out="$(run --pr-number 837 --pr-body-file "$work/body-other.md" --ack https://github.com/action-state-group/capsule-viewer/pull/700#issuecomment-9)"; then fail "an --ack comment of another pull request passed: $out"; fi

# Paths with regex characters or spaces are matched literally: "doc(test).md" is not named by "doctest.md",
# and "my docs.md:1" is named by itself.
echo 'Time-stamped by a witness (see doc)' > "$down/evidencebook-skills/doc(test).md"
echo 'Time-stamped by a witness (see doc)' > "$down/evidencebook-skills/my docs.md"
rm "$down/evidencebook-skills/e2e.ts"
printf 'action-state-group/evidencebook-skills:doctest.md:1\naction-state-group/evidencebook-skills:my docs.md:1\n' > "$work/audit-re.md"
if out="$(run --pr-number 837 --comment-file 111="$work/audit-re.md" --ack "$c1")"; then fail "doctest.md acknowledged doc(test).md: $out"; fi
case "$out" in *"does not name:action-state-group/evidencebook-skills:doc(test).md:1"*) ;; *) fail "regex path not reported literally: $out" ;; esac
printf 'action-state-group/evidencebook-skills:doc(test).md:1 and action-state-group/evidencebook-skills:my docs.md:1\n' > "$work/audit-re2.md"
out="$(run --pr-number 837 --comment-file 111="$work/audit-re2.md" --ack "$c1")" || fail "literal names with spaces and parentheses failed: $out"
rm "$down/evidencebook-skills/doc(test).md" "$down/evidencebook-skills/my docs.md"
echo 'expect(page).toContain("Time-stamped by")' > "$down/evidencebook-skills/e2e.ts"

# The comment is read from the API when no file is given: it must belong to this pull request (issue_url).
mkdir -p "$work/bin"
cat > "$work/bin/gh" <<'GH'
#!/usr/bin/env bash
# fake gh: `gh api repos/R/issues/N` prints $FAKE_ISSUE_JSON (exits 1 with FAKE_ISSUE_FAIL=1); `gh api repos/R/issues/comments/ID`
# prints $FAKE_COMMENT_JSON; anything else prints nothing
if [ "${1:-}" = api ]; then
  case "${2:-}" in
    repos/*/issues/comments/*) printf '%s\n' "${FAKE_COMMENT_JSON:-}" ;;
    repos/*/issues/*) [ "${FAKE_ISSUE_FAIL:-}" = 1 ] && exit 1; printf '%s\n' "${FAKE_ISSUE_JSON:-}" ;;
  esac
fi
exit 0
GH
chmod +x "$work/bin/gh"
body='action-state-group/evidencebook-skills:e2e.ts:1'
good="{\"issue_url\":\"https://api.github.com/repos/action-state-group/capsule-viewer/issues/837\",\"body\":\"$body\"}"
other="{\"issue_url\":\"https://api.github.com/repos/action-state-group/capsule-viewer/issues/700\",\"body\":\"$body\"}"
api() { (cd "$repo" && PATH="$work/bin:$PATH" FAKE_COMMENT_JSON="$1" "$script" --repos-dir "$down" --pr-number 837 --ack "$c1" 2>&1); }
out="$(api "$good")" || fail "a comment of this pull request read from the API failed: $out"
if out="$(api "$other")"; then fail "a comment of another pull request read from the API passed: $out"; fi
case "$out" in *"was not found on the pull request or issue it names"*) ;; *) fail "other-PR API comment not reported: $out" ;; esac
if out="$(api "")"; then fail "an unreadable API comment passed: $out"; fi

# Before the first push there is no pull request: an audit comment on an issue of this repository, passed to --ack,
# acknowledges the hits it gives one per line exactly as this check prints them, "repo:path:line: [string]". It is always read from the API:
# the number must read as an issue (not a pull request, and a failed read refuses it), and the comment must be that
# issue's. The same link only in the body, an audit that names the hit without its string, or a comment of another
# repository's issue does not acknowledge.
i1=https://github.com/action-state-group/capsule-viewer/issues/891#issuecomment-222
quoted='A docs line, not a consumer:\n- `action-state-group/evidencebook-skills:e2e.ts:1: [Time-stamped by]`'
# an old entry whose string only starts with this hit's string ("[Use [offline] mode]" against "[Use [offline]")
prefix='- action-state-group/evidencebook-skills:e2e.ts:1: [Time-stamped by] mode]'
# an old audit: the same line with another string, and the new string only elsewhere
stale='action-state-group/evidencebook-skills:e2e.ts:1: [Old words] docs line; Time-stamped by is mentioned here.'
issue891() { printf '{"issue_url":"https://api.github.com/repos/action-state-group/capsule-viewer/issues/%s","body":"%s"}' "$1" "$2"; }
iapi() { (cd "$repo" && PATH="$work/bin:$PATH" FAKE_COMMENT_JSON="$1" FAKE_ISSUE_JSON="$2" FAKE_ISSUE_FAIL="${3:-}" "$script" --repos-dir "$down" "${@:4}" 2>&1); }
out="$(iapi "$(issue891 891 "$quoted")" '{"number":891}' "" --ack "$i1")" || fail "an issue audit comment read from the API failed: $out"
case "$out" in *"acknowledged by the audit comment"*) ;; *) fail "issue audit ack not reported: $out" ;; esac
if out="$(iapi "$(issue891 891 "$body")" '{"number":891}' "" --ack "$i1")"; then fail "an issue audit naming the hit without its string passed: $out"; fi
case "$out" in *"does not name"*) ;; *) fail "issue audit without the string not reported: $out" ;; esac
if out="$(iapi "$(issue891 891 "$stale")" '{"number":891}' "" --ack "$i1")"; then fail "an old issue audit of another string at the same line passed: $out"; fi
if out="$(iapi "$(issue891 891 "$prefix")" '{"number":891}' "" --ack "$i1")"; then fail "an old issue audit entry whose string only starts with the hit's string passed: $out"; fi
if out="$(iapi "$(issue891 891 "$quoted")" '{"number":891,"pull_request":{}}' "" --ack "$i1")"; then fail "a pull request's comment through an /issues/ URL passed: $out"; fi
case "$out" in *"is not a comment on an issue"*) ;; *) fail "pull-request /issues/ URL not reported: $out" ;; esac
if out="$(iapi "$(issue891 891 "$quoted")" '' 1 --ack "$i1")"; then fail "an issue that could not be read passed: $out"; fi
case "$out" in *"is not a comment on an issue"*) ;; *) fail "unreadable issue not reported: $out" ;; esac
if out="$(iapi "$(issue891 891 "$quoted")" '{"number":892}' "" --ack "$i1")"; then fail "an issue read under another number passed: $out"; fi
if out="$(iapi "$(issue891 700 "$quoted")" '{"number":891}' "" --ack "$i1")"; then fail "a comment of another issue passed: $out"; fi
# DOWNSTREAM_WORDING_ACK is read exactly like --ack, so the documented check (scripts/ci-local.sh, no arguments) can
# take the ack before the first push: the same audit passes, and a stale one or a pull request's comment fails.
eapi() { (cd "$repo" && PATH="$work/bin:$PATH" FAKE_COMMENT_JSON="$1" FAKE_ISSUE_JSON="$2" DOWNSTREAM_WORDING_ACK="$3" "$script" --repos-dir "$down" 2>&1); }
out="$(eapi "$(issue891 891 "$quoted")" '{"number":891}' "$i1")" || fail "an issue audit given by DOWNSTREAM_WORDING_ACK failed: $out"
case "$out" in *"acknowledged by the audit comment"*) ;; *) fail "env ack not reported: $out" ;; esac
if out="$(eapi "$(issue891 891 "$stale")" '{"number":891}' "$i1")"; then fail "a stale audit given by DOWNSTREAM_WORDING_ACK passed: $out"; fi
if out="$(eapi "$(issue891 891 "$quoted")" '{"number":891,"pull_request":{}}' "$i1")"; then fail "a pull request's comment given by DOWNSTREAM_WORDING_ACK passed: $out"; fi
out="$(eapi "" "" "https://github.com/action-state-group/capsule-cli/pull/9 https://github.com/action-state-group/evidencebook-skills/pull/733")" || fail "two downstream pull requests in DOWNSTREAM_WORDING_ACK failed: $out"
case "$out" in *"acknowledged by a downstream pull request"*) ;; *) fail "env pull-request ack not reported: $out" ;; esac
# --comment-file does not stand in for an issue's comment: the owner and type checks still read the API.
if out="$(iapi "" '{"number":891}' "" --comment-file 222="$work/audit.md" --ack "$i1")"; then fail "a --comment-file body acknowledged through an issue URL: $out"; fi
echo "Audit: $i1" > "$work/body-issue.md"
if out="$(iapi "$(issue891 891 "$quoted")" '{"number":891}' "" --pr-number 837 --pr-body-file "$work/body-issue.md")"; then fail "an issue audit comment only in the body passed: $out"; fi
if out="$(iapi "$(issue891 891 "$quoted")" '{"number":891}' "" --ack https://github.com/action-state-group/capsule-cli/issues/891#issuecomment-222)"; then fail "an issue comment of another repository passed: $out"; fi

# The repository's name after its rename counts too, for an issue's audit and for this pull request's.
a1=https://github.com/action-state-group/actionstate/issues/891#issuecomment-222
renamed='{"issue_url":"https://api.github.com/repos/action-state-group/actionstate/issues/891","body":"'"$quoted"'"}'
out="$(iapi "$renamed" '{"number":891}' "" --ack "$a1")" || fail "an issue audit under the repository's new name failed: $out"
out="$(run --pr-number 837 --comment-file 111="$work/audit.md" --ack https://github.com/action-state-group/actionstate/pull/837#issuecomment-111)" || fail "a pull request audit under the repository's new name failed: $out"

# A pull request of another repository does not.
if out="$(run --ack https://github.com/action-state-group/capsule-cli/pull/9)"; then
  fail "an ack for another repository passed: $out"
fi

# A removed string no downstream repository uses is listed, not reported as a hit.
git -C "$repo" checkout -q -- ts/src/words.ts
sed -i.bak 's/A line nobody else uses/A different line/' "$repo/ts/src/words.ts" && rm "$repo/ts/src/words.ts.bak"
out="$(run)" || fail "an unused removed string failed: $out"
case "$out" in *"A line nobody else uses"*"no downstream use"*) ;; *) fail "unused: $out" ;; esac

# The viewer's own tree inside evidencebook (report/viewer/) is not a downstream copy of itself (evidencebook#1629).
mkdir -p "$down/evidencebook/report/viewer/ts/src"
echo 'export const OLD = "A line nobody else uses";' > "$down/evidencebook/report/viewer/ts/src/words.ts"
out="$(run)" || fail "the viewer's own copy in evidencebook was reported as a downstream use: $out"
case "$out" in *"evidencebook:report/viewer"*) fail "the viewer's own tree was searched: $out" ;; esac
rm -rf "$down/evidencebook/report"

# A string a duplicate of which went is not removed: the words are still said (capsule-viewer#830).
git -C "$repo" checkout -q -- ts/src/words.ts
sed -i.bak '/^export const D/d' "$repo/ts/src/words.ts" && rm "$repo/ts/src/words.ts.bak"
out="$(run)" || fail "a removed duplicate failed: $out"
git -C "$repo" checkout -q -- ts/src/words.ts

# A string moved to another wording file is not removed.
sed -i.bak '/^export const A/d' "$repo/ts/src/words.ts" && rm "$repo/ts/src/words.ts.bak"
echo 'export const A2 = "Time-stamped by {witness}";' > "$repo/ts/src/more.ts"
git -C "$repo" add -A
out="$(run)" || fail "a moved string failed: $out"
git -C "$repo" reset -q --hard && git -C "$repo" clean -fdq

# capsule-viewer#830. A reworded string whose short common phrase is still said by another string is not
# removed, however many downstream files use the phrase; a phrase no string says any more still fails.
cat > "$repo/ts/src/phr.ts" <<'TS'
export const X = "○ {n} not checked here";
export const Y = "Reported, not checked here";
export const Z = "Every check passed";
TS
git -C "$repo" add ts/src/phr.ts && git -C "$repo" commit -q -m phr && git -C "$repo" update-ref refs/remotes/origin/main HEAD
echo 'every check passed and the rest is not checked here' > "$down/capsule-cli/prose.md"
echo 'expect(text).toContain("Every check passed")' > "$down/capsule-cli/page.test.ts"
sed -i.bak 's/○ {n} not checked here/{n} not checked here/' "$repo/ts/src/phr.ts" && rm "$repo/ts/src/phr.ts.bak"
out="$(run)" || fail "a reworded string whose phrase is still said failed: $out"
git -C "$repo" checkout -q -- ts/src/phr.ts
sed -i.bak 's/Every check passed/Every check ran/' "$repo/ts/src/phr.ts" && rm "$repo/ts/src/phr.ts.bak"
if out="$(run)"; then fail "a real assertion of a removed string passed: $out"; fi
case "$out" in *"capsule-cli:page.test.ts:1:"*) ;; *) fail "real assertion not reported: $out" ;; esac
git -C "$repo" reset -q --hard && git -C "$repo" clean -fdq
rm "$down/capsule-cli/prose.md" "$down/capsule-cli/page.test.ts"
git -C "$repo" update-ref refs/remotes/origin/main HEAD

# The same for a JSON pack: "passed" is still said by another pack string, so a reworded "✓ {n} passed" is not a hit;
# a pack label nobody says any more still is.
cat > "$repo/go/receipt/wording-en.json" <<'JSON'
{ "badge.demo": "DEMO", "badge.other": "Plain label", "n.passed": "✓ {n} passed", "all.passed": "Every check passed" }
JSON
git -C "$repo" commit -q -am pk && git -C "$repo" update-ref refs/remotes/origin/main HEAD
echo 'they passed it' > "$down/capsule-cli/pk.md"
sed -i.bak 's/✓ {n} passed/{n} passed/' "$repo/go/receipt/wording-en.json" && rm "$repo/go/receipt/wording-en.json.bak"
out="$(run)" || fail "a reworded JSON pack string whose word is still said failed: $out"
git -C "$repo" checkout -q -- go/receipt/wording-en.json
sed -i.bak 's/"Every check passed"/"Every check ran"/; s/✓ {n} passed/{n} ran/' "$repo/go/receipt/wording-en.json" && rm "$repo/go/receipt/wording-en.json.bak"
if out="$(run)"; then fail "a JSON pack word nobody says any more passed: $out"; fi
case "$out" in *"capsule-cli:pk.md:1:"*) ;; *) fail "pack word not reported: $out" ;; esac
git -C "$repo" reset -q --hard && git -C "$repo" clean -fdq
rm "$down/capsule-cli/pk.md"

# A short label in a JSON pack is searched as a whole word.
sed -i.bak 's/"DEMO"/"SAMPLE"/' "$repo/go/receipt/wording-en.json" && rm "$repo/go/receipt/wording-en.json.bak"
if out="$(run)"; then fail "a removed JSON label passed: $out"; fi
case "$out" in *"capsule-cli:readme.md:1:"*) ;; *) fail "JSON label not reported: $out" ;; esac
git -C "$repo" checkout -q -- go/receipt/wording-en.json

# A three-letter pack label is searched too, and a renamed wording file keeps its old strings.
echo 'the Met column' > "$down/capsule-cli/table.md"
sed -i.bak 's/"Plain label"/"Met"/' "$repo/go/receipt/wording-en.json" && rm "$repo/go/receipt/wording-en.json.bak"
git -C "$repo" commit -q -am met && git -C "$repo" update-ref refs/remotes/origin/main HEAD
sed -i.bak 's/"Met"/"Done"/' "$repo/go/receipt/wording-en.json" && rm "$repo/go/receipt/wording-en.json.bak"
if out="$(run)"; then fail "a removed short label passed: $out"; fi
case "$out" in *"capsule-cli:table.md:1:"*) ;; *) fail "short label not reported: $out" ;; esac
git -C "$repo" mv go/receipt/wording-en.json go/receipt/wording-fr.json
if out="$(run)"; then fail "a renamed file with a changed string passed: $out"; fi
git -C "$repo" reset -q --hard && git -C "$repo" clean -fdq
git -C "$repo" mv go/receipt/wording-en.json go/receipt/wording-fr.json
out="$(run)" || fail "a pure rename failed: $out"
git -C "$repo" reset -q --hard && git -C "$repo" clean -fdq

# capsule-viewer#820. A removed string with placeholders whose only downstream hits are a built
# viewer page and a short fragment in unrelated prose passes; a downstream test file quoting the
# removed string still fails, with the built page in the same checkout.
cat > "$repo/ts/src/cal.ts" <<'TS'
export const R = `a calendar's window runs from a month's first day to a month's last day; ${window.from} to ${window.to} does not`;
export const P1 = "Alpha {n} eleven char";
export const P2 = "Beta {n} twelve chars";
TS
git -C "$repo" add ts/src/cal.ts && git -C "$repo" commit -q -m cal && git -C "$repo" update-ref refs/remotes/origin/main HEAD
rm "$repo/ts/src/cal.ts"
mkdir -p "$down/capsule-cli/cli/testdata/presentation/1"
{
  echo '<!doctype html><html><head><meta http-equiv="Content-Security-Policy" content="default-src '"'"'none'"'"'; script-src '"'"'sha256-abc='"'"'"></head>'
  echo "<body>a calendar's window runs from a month's first day to a month's last day; a to b does not</body></html>"
} > "$down/capsule-cli/cli/testdata/presentation/1/page.html"
echo 'This file does not grant a license; it does not matter.' > "$down/capsule-cli/LICENSE"
echo 'a plain page: a calendar'"'"'s window runs from a month'"'"'s first day to a month'"'"'s last day' > "$down/capsule-cli/doc.html"
out="$(run)" && fail "a plain (not built) html page holding the string passed: $out"
case "$out" in *"capsule-cli:doc.html:1:"*) ;; *) fail "plain html not reported: $out" ;; esac
case "$out" in *"page.html"*) fail "a built page was searched: $out" ;; esac
case "$out" in *"LICENSE"*) fail "a short piece hit unrelated prose: $out" ;; esac
rm "$down/capsule-cli/doc.html"
out="$(run)" || fail "the generated-copy-only case failed: $out"
case "$out" in *"no downstream use"*) ;; *) fail "generated-copy-only: $out" ;; esac
echo 'require.Contains(t, msg, "a calendar'"'"'s window runs from a month'"'"'s first day to a month'"'"'s last day")' > "$down/capsule-cli/cli/cal_test.go"
if out="$(run)"; then fail "a real downstream assertion of the removed string passed: $out"; fi
case "$out" in *"capsule-cli:cli/cal_test.go:1:"*) ;; *) fail "real assertion not reported: $out" ;; esac
rm "$down/capsule-cli/cli/cal_test.go"
# A placeholder piece needs 12+ characters: an 11-character one is not searched, a 12-character one is.
echo 'an eleven char fragment' > "$down/capsule-cli/p1.txt"
out="$(run)" || fail "an 11-character piece was searched: $out"
echo 'a twelve chars fragment' > "$down/capsule-cli/p2.txt"
if out="$(run)"; then fail "a 12-character piece was not searched: $out"; fi
case "$out" in *"capsule-cli:p2.txt:1:"*) ;; *) fail "12-character piece not reported: $out" ;; esac
case "$out" in *"p1.txt"*) fail "11-character piece reported: $out" ;; esac
rm "$down/capsule-cli/p1.txt" "$down/capsule-cli/p2.txt" "$down/capsule-cli/LICENSE"
rm -r "$down/capsule-cli/cli"
git -C "$repo" reset -q --hard && git -C "$repo" clean -fdq
sed -i.bak 's/Time-stamped by {witness}/Witness time stamp: {witness}/' "$repo/ts/src/words.ts" && rm "$repo/ts/src/words.ts.bak"

# A repository that cannot be searched is skipped by default and fails under --strict.
sed -i.bak 's/Time-stamped by {witness}/Witness time stamp: {witness}/' "$repo/ts/src/words.ts" && rm "$repo/ts/src/words.ts.bak"
rm -rf "$down/evidencebook-skills"
out="$(run)" || fail "a skipped repository failed: $out"
case "$out" in *SKIPPED*) ;; *) fail "no SKIPPED line: $out" ;; esac
if out="$(run --strict)"; then fail "--strict passed with a repository not searched: $out"; fi


# The notes of the three named packs are not words; a shown string of the same file, and a _comment of any other
# file, still are.
git -C "$repo" checkout -q -- .
mkdir -p "$repo/ts/src/wording"
for n in checkup other; do
  printf '%s\n' '{ "provenance": { "_comment": "An old note of the pack", "muse_commit": "an old commit note" }, "title": "An old shown title" }' > "$repo/ts/src/wording/$n.en.json"
done
git -C "$repo" add -A && git -C "$repo" commit -q -m packs
git -C "$repo" update-ref refs/remotes/origin/main HEAD
echo 'An old note of the pack; an old commit note; An old shown title' > "$down/capsule-cli/notes.txt"
sed -i.bak -e 's/An old note of the pack/A new note/' -e 's/an old commit note/a new commit/' "$repo/ts/src/wording/checkup.en.json" && rm "$repo/ts/src/wording/checkup.en.json.bak"
out="$(run)" || fail "a rewritten note of a named pack failed: $out"
sed -i.bak 's/An old shown title/A new shown title/' "$repo/ts/src/wording/checkup.en.json" && rm "$repo/ts/src/wording/checkup.en.json.bak"
if out="$(run)"; then fail "a changed shown string of a named pack passed: $out"; fi
case "$out" in *"[An old shown title]"*) ;; *) fail "shown string not reported: $out" ;; esac
case "$out" in *"[An old note"* | *"[an old commit"* | *$'\t'"An old note"* | *$'\t'"an old commit"*) fail "a note was reported: $out" ;; esac
git -C "$repo" checkout -q -- .
sed -i.bak 's/An old note of the pack/A new note/' "$repo/ts/src/wording/other.en.json" && rm "$repo/ts/src/wording/other.en.json.bak"
if out="$(run)"; then fail "a rewritten _comment of another pack passed: $out"; fi

echo "downstream-wording-check-test: ok"
