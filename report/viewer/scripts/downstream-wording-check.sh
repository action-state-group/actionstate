#!/usr/bin/env bash
# Downstream wording check (#808, AGENTS.md "Changing shipped wording").
#
# A change that removes or rewrites a shipped wording string can break a
# downstream repository's tests that assert the old words (capsule-viewer#796
# changed "Time-stamped by" and evidencebook-skills' e2e went red, #729/#732).
# This script lists every wording string the working tree removes or changes
# against the merge base with origin/main, searches the downstream
# repositories at their main for each, prints each hit as repo:path:line, and
# fails unless the pull request names a pull request of every hit repository.
#
#   scripts/downstream-wording-check.sh [--base REF] [--ack PR_URL]...
#                                       [--pr-body-file FILE] [--repos-dir DIR]
#                                       [--strict]
#
#   --base REF           compare against REF (default: merge base with origin/main)
#   --ack COMMENT_URL    (or the URL anywhere in this pull request's body) a comment of THIS pull request (.../pull/N#issuecomment-ID,
#                        N the branch's pull request) that lists each hit of a
#                        repository as repo:path:line with why it does not
#                        consume the viewer string; every hit of that repository
#                        must be named in it, else it does not acknowledge it
#                        (a false positive audited by hand, #837); passed to
#                        --ack, a comment on an issue of this repository
#                        (.../issues/N#issuecomment-ID, N not a pull request)
#                        counts the same way, since a branch has no pull
#                        request before its first push and the push needs
#                        this check to pass (the wording change's issue); it
#                        is read from the API, and must give each hit on a
#                        line of its own, exactly as this check prints it,
#                        "repo:path:line: [string]" (a "- " list marker or
#                        backticks around it are allowed), so an old audit
#                        of another change does not carry over
#   DOWNSTREAM_WORDING_ACK  space-separated URLs, each read exactly like one
#                        --ack (the documented check takes no arguments)
#   --pr-number N        this branch's pull request number (default: gh pr view)
#   --comment-file ID=FILE  read comment ID's body from FILE (tests)
#   --ack PR_URL         a downstream pull request for the hit repository; the
#                        pull request body's own links count too (read with
#                        `gh pr view`, or from --pr-body-file)
#   --repos-dir DIR      use DIR/<repo> checkouts instead of cloning (tests)
#   --strict             a downstream repository that cannot be searched fails
#                        the check; by default it is reported as SKIPPED and
#                        the check passes, so an offline run still works
#
# Wording files: go/receipt/*.js and *.json, ts/src/*.ts and *.json. A string
# counts as removed when the changed wording files hold fewer copies of it
# after the change than before and no string they still say contains it, so a
# string moved between files, or a common phrase ("passed", "not checked
# here") that another string still says, is not removed (#830). This is a
# heuristic: an assertion on one element's exact text can still break while
# a longer string elsewhere keeps the phrase, so review such assertions by hand. Code strings must have 8+ characters and a space; strings in JSON
# wording packs need 3+ characters. The _comment and muse_commit values of the
# checkup, history-selection and history-view packs are notes, not words, and are skipped. A string with placeholders ({x}, ${x},
# %s) is searched by each literal piece; a code-string piece (not a JSON pack
# piece) needs 12+ characters and a space, so "does not" is not searched.
# A built viewer page (HTML holding the viewer's own CSP) in a downstream
# checkout is not searched: its words are the pinned runtime's and refresh with
# the repository's viewer pin bump, so no pull request beside this one can change
# them (capsule-viewer#820).
#
# Exit: 0 clean, acknowledged or skipped; 1 an unacknowledged hit; 2 usage.
set -euo pipefail
# The viewer directory: the nearest one above the caller's holding ts/ and go/ (the
# repository root standalone, report/viewer/ in evidencebook).
root="$PWD"
while ! { [ -d "$root/ts" ] && [ -d "$root/go" ]; } && [ "$root" != / ]; do root="$(dirname "$root")"; done
cd "$root"

# owner/name of each downstream repository, searched at its default branch.
downstream=(
  action-state-group/evidencebook-skills
  action-state-group/evidencebook
  action-state-group/capsule-cli
  action-state-group/actionstate-site
  Mesh-LLM/capsules-plugin
)

base=""
acks=()
# DOWNSTREAM_WORDING_ACK: space-separated URLs, each read exactly like one --ack. It lets the documented check
# (`scripts/ci-local.sh`, with no arguments: .asg-local-check) take an ack before a branch has a pull request whose
# body could carry it, so the pass can be recorded before the first push.
read -r -a env_acks <<< "${DOWNSTREAM_WORDING_ACK:-}" || true
acks+=("${env_acks[@]+"${env_acks[@]}"}")
body_file=""
pr_number=""
comment_files=()
repos_dir=""
strict=0
while [ $# -gt 0 ]; do
  case "$1" in
    --base) base="${2:?--base needs a ref}"; shift 2 ;;
    --ack) acks+=("${2:?--ack needs a URL}"); shift 2 ;;
    --pr-number) pr_number="${2:?--pr-number needs a number}"; shift 2 ;;
    --comment-file) comment_files+=("${2:?--comment-file needs ID=FILE}"); shift 2 ;;
    --pr-body-file) body_file="${2:?--pr-body-file needs a file}"; shift 2 ;;
    --repos-dir) repos_dir="${2:?--repos-dir needs a directory}"; shift 2 ;;
    --strict) strict=1; shift ;;
    *) echo "usage: scripts/downstream-wording-check.sh [--base REF] [--ack PR_URL|COMMENT_URL]... [--pr-number N] [--comment-file ID=FILE]... [--pr-body-file FILE] [--repos-dir DIR] [--strict]" >&2; exit 2 ;;
  esac
done

if [ -z "$base" ]; then
  base="$(git merge-base HEAD origin/main 2>/dev/null)" || {
    echo "downstream-wording-check: no origin/main to compare against; fetch it or pass --base" >&2
    exit 2
  }
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

# 1. The removed or changed wording strings, one "file<TAB>string" per line.
python3 -I - "$base" > "$tmp/strings.tsv" <<'PY'
import collections, re, subprocess, sys

base = sys.argv[1]
SPECS = ["go/receipt/*.js", "go/receipt/*.json", "ts/src/*.ts", "ts/src/*.json"]
QUOTED = re.compile(r'"((?:[^"\\\n]|\\.)*)"|\'((?:[^\'\\\n]|\\.)*)\'|`((?:[^`\\\n]|\\.)*)`')
PLACEHOLDER = re.compile(r'\$\{[^}]*\}|\{[^{}]*\}|%[sdv]')
PIECE_MIN = 12  # characters a code-string piece beside a placeholder needs (a whole string: 8)


def git(*args):
    return subprocess.run(["git", *args], check=True, capture_output=True, text=True).stdout


def unescape(s):
    return re.sub(r"\\(.)", lambda m: {"n": "\n", "t": "\t"}.get(m.group(1), m.group(1)), s)


def counts(text):
    c = collections.Counter()
    for m in QUOTED.finditer(text):
        c[unescape(next(g for g in m.groups() if g is not None))] += 1
    return c


def show(rev, path):
    try:
        return git("show", f"{rev}:./{path}")
    except subprocess.CalledProcessError:
        return ""


def said(path, text):
    """The strings a file says: a JSON pack's keys are names, not words a reader sees."""
    out = []
    for m in QUOTED.finditer(text):
        if path.endswith(".json") and text[m.end():].lstrip().startswith(":"):
            continue
        out.append(unescape(next(g for g in m.groups() if g is not None)))
    return out


# The notes three wording packs keep about themselves. No page shows them (each pack's page test holds that:
# ts/test/helpers/wording-notes.ts), so rewriting one removes no shown string. Only these keys of these files.
NOTED = {f"ts/src/wording/{n}.en.json" for n in ("checkup", "history-selection", "history-view")}
NOTE = re.compile(r'"(?:_comment|muse_commit)"\s*:\s*"(?:[^"\\\n]|\\.)*"')


def words(path, text):
    return NOTE.sub("", text) if path in NOTED else text


corpus_parts = []
changed = [p for p in git("diff", "--relative", "--name-only", "--no-renames", base, "--", *SPECS).splitlines() if p]
before, after = collections.Counter(), collections.Counter()
origin = {}
for path in changed:
    old = counts(words(path, show(base, path)))
    try:
        with open(path, encoding="utf-8") as f:
            text_after = f.read()
    except FileNotFoundError:
        text_after = ""
    text_after = words(path, text_after)
    new = counts(text_after)
    before.update(old)
    after.update(new)
    corpus_parts.extend(said(path, text_after))
    for s in old:
        origin.setdefault(s, path)

# The words the changed wording files still say. A removed string's piece that one of them still says (a short common
# phrase such as "passed", or "not checked here" beside a mark that went) is not removed: a downstream page text or test
# that asserts it still finds it (capsule-viewer#830, 81 false hits in five repositories).
corpus = "\n".join(corpus_parts)
seen = set()
for s, n in before.items():
    if after[s] >= n:
        continue
    json_pack = origin[s].endswith(".json")
    pieces = PLACEHOLDER.split(s)
    for seg in pieces:
        seg = seg.strip(" \t,.;:")
        if not any(ch.isalpha() for ch in seg) or "\n" in seg:
            continue
        if len(seg) < (3 if json_pack else 8) or (not json_pack and " " not in seg):
            continue
        # A piece cut out beside a placeholder is a fragment ("does not" after
        # ${to}), common in unrelated prose: it needs more than a whole string does.
        if len(pieces) > 1 and not json_pack and len(seg) < PIECE_MIN:
            continue
        if seg in corpus:
            continue
        if seg not in seen:
            seen.add(seg)
            print(f"{origin[s]}\t{seg}")
PY

if [ ! -s "$tmp/strings.tsv" ]; then
  echo "downstream-wording-check: no wording string removed or changed against ${base:0:12}"
  exit 0
fi
echo "downstream-wording-check: $(wc -l < "$tmp/strings.tsv" | tr -d ' ') removed or changed wording string(s) against ${base:0:12}:"
sed 's/^/  /' "$tmp/strings.tsv"

# 2. Downstream checkouts at main: shallow clones kept in a cache, refreshed
# on each run. A repository that cannot be fetched is SKIPPED (or fails under
# --strict); a stale cached copy is never searched.
cache="${CAPSULE_VIEWER_DOWNSTREAM_CACHE:-${XDG_CACHE_HOME:-$HOME/.cache}/capsule-viewer-downstream}"
searched=()
skipped=()
dirs=()
for repo in "${downstream[@]}"; do
  name="${repo#*/}"
  if [ -n "$repos_dir" ]; then
    if [ -d "$repos_dir/$name" ]; then
      searched+=("$repo"); dirs+=("$repo=$repos_dir/$name")
    else
      skipped+=("$repo")
    fi
    continue
  fi
  dir="$cache/$repo"
  if [ -d "$dir/.git" ]; then
    if git -C "$dir" fetch -q --depth 1 origin HEAD 2>/dev/null \
      && git -C "$dir" reset -q --hard FETCH_HEAD 2>/dev/null; then
      :
    else
      skipped+=("$repo"); continue
    fi
  else
    mkdir -p "$(dirname "$dir")"
    if ! git clone -q --depth 1 "https://github.com/$repo.git" "$dir" 2>/dev/null; then
      rm -rf "$dir"; skipped+=("$repo"); continue
    fi
  fi
  searched+=("$repo@$(git -C "$dir" rev-parse --short=12 HEAD)")
  dirs+=("$repo=$dir")
done

if [ "${#skipped[@]}" -gt 0 ]; then
  echo "downstream-wording-check: SKIPPED (could not fetch; offline or no access): ${skipped[*]}" >&2
  if [ "$strict" -eq 1 ]; then
    echo "downstream-wording-check: --strict: a repository was not searched" >&2
    exit 1
  fi
fi
[ "${#searched[@]}" -gt 0 ] && echo "downstream-wording-check: searched ${searched[*]}"

# 3. Search them. Prints "HIT repo:path:line: text" and "REPO owner/name".
python3 -I - "$tmp/strings.tsv" "${dirs[@]+"${dirs[@]}"}" > "$tmp/hits.txt" <<'PY'
import json, os, re, sys

BUILT_MARK = "default-src 'none'; script-src 'sha256-"


def built_page(text, name):
    # The head of a built viewer page: doctype plus the CSP the emitter writes.
    head = text[:4096].lower()
    return name.endswith(".html") and "<!doctype html>" in head and BUILT_MARK in text[:8192]


segments = [line.rstrip("\n").split("\t", 1) for line in open(sys.argv[1], encoding="utf-8")]
hit_repos = set()
for spec in sys.argv[2:]:
    repo, root = spec.split("=", 1)
    pats = []
    for src, seg in segments:
        # A single word is matched as a whole word, so a short label does not hit inside others.
        rx = re.compile(r"\b" + re.escape(seg) + r"\b") if re.fullmatch(r"[\w-]+", seg) else None
        pats.append((src, seg, rx))
    shown = {}
    for dp, dn, fn in os.walk(root):
        dn[:] = [d for d in dn if d not in (".git", "node_modules")]
        for name in fn:
            path = os.path.join(dp, name)
            try:
                if os.path.getsize(path) > 2_000_000:
                    continue
                with open(path, encoding="utf-8") as f:
                    text = f.read()
            except (UnicodeDecodeError, OSError):
                continue
            if built_page(text, name):
                continue
            # Look in the whole file first; only a file that holds a segment is scanned by line.
            present = [p for p in pats if (p[2].search(text) if p[2] else p[1] in text)]
            if not present:
                continue
            rel = os.path.relpath(path, root)
            # The viewer's own tree in evidencebook (report/viewer/) is the change being checked, not a downstream
            # copy: the old strings stay there at main until this change lands.
            if repo == "action-state-group/evidencebook" and rel.startswith("report/viewer/"):
                continue
            for i, line in enumerate(text.split("\n"), 1):
                for src, seg, rx in present:
                    if (rx.search(line) if rx else seg in line):
                        if shown.get(seg, 0) >= 5:
                            continue
                        shown[seg] = shown.get(seg, 0) + 1
                        hit_repos.add(repo)
                        print(f"HIT {repo}:{rel}:{i}: [{seg}] {line.strip()[:160]}")
                        # the hit and its whole string, for an issue's audit to quote exactly (a string may hold "] ")
                        print("PAIR " + json.dumps([f"{repo}:{rel}:{i}", seg]))
for r in sorted(hit_repos):
    print(f"REPO {r}")
PY

if ! grep -q '^REPO ' "$tmp/hits.txt"; then
  echo "downstream-wording-check: no downstream use of the removed or changed strings"
  exit 0
fi
grep '^HIT ' "$tmp/hits.txt" | sed 's/^HIT //'

# 4. A hit repository passes only when a pull request of it is named: by
# --ack, or in this branch's pull request body.
{
  [ "${#acks[@]}" -gt 0 ] && printf '%s\n' "${acks[@]}"
  if [ -n "$body_file" ]; then
    cat "$body_file"
  else
    gh pr view --json body -q .body 2>/dev/null || true
  fi
} > "$tmp/ack-text.txt" || true
grep -Eio 'https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+/pull/[0-9]+' "$tmp/ack-text.txt" \
  | sed -E 's#https://github.com/([^/]+/[^/]+)/pull/.*#\1#' | tr 'A-Z' 'a-z' | sort -u > "$tmp/acked.txt" || true
# An audit comment URL named in the pull request body counts like one passed to --ack (a plain scripts/ci-local.sh run,
# the documented pre-push check, reads the body).
grep -Eo 'https://github\.com/[A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+/(pull|issues)/[0-9]+#issuecomment-[0-9]+' "$tmp/ack-text.txt" \
  | sort -u > "$tmp/comment-urls.txt" || true

# An audit comment of this pull request (--ack .../pull/N#issuecomment-ID): the comment must be on this branch's own
# pull request and name every hit of a repository as repo:path:line; then that repository is acknowledged without a
# downstream pull request (the hits were read and none consumes the viewer string).
: > "$tmp/audit.txt"
: > "$tmp/audit-issue.txt"
while IFS= read -r a; do
  if [[ "$a" =~ ^https://github\.com/([A-Za-z0-9_.-]+/[A-Za-z0-9_.-]+)/(pull|issues)/([0-9]+)#issuecomment-([0-9]+)$ ]]; then
    crepo="${BASH_REMATCH[1]}"; cpr="${BASH_REMATCH[3]}"; cid="${BASH_REMATCH[4]}"
    # A comment passed to --ack must be this pull request's audit; one only linked in the body (a downstream pull
    # request's comment, another pull request's audit) is ignored here and keeps its pull-request acknowledgment.
    strict=0
    for x in "${acks[@]+"${acks[@]}"}"; do [ "$x" = "$a" ] && strict=1; done
    # An audit comment on an issue of this repository, passed to --ack, counts too: a branch has no pull request
    # before its first push, and the push needs this check to pass, so the audit goes on the wording change's issue.
    on_issue=0
    if [ "$strict" = 1 ] && [ "${BASH_REMATCH[2]}" = issues ] && { [ "$crepo" = "action-state-group/capsule-viewer" ] || [ "$crepo" = "action-state-group/evidencebook" ] || [ "$crepo" = "action-state-group/actionstate" ]; }; then
      on_issue=1
    fi
    if [ "$on_issue" = 0 ]; then
      if [ -z "$pr_number" ]; then pr_number="$(gh pr view --json number -q .number 2>/dev/null || true)"; fi
      if [ -z "$pr_number" ] || [ "$cpr" != "$pr_number" ] || { [ "$crepo" != "action-state-group/capsule-viewer" ] && [ "$crepo" != "action-state-group/evidencebook" ] && [ "$crepo" != "action-state-group/actionstate" ]; }; then
        [ "$strict" = 0 ] && continue
        echo "downstream-wording-check: FAIL: comment $a is not on this pull request (${pr_number:-no pull request found} of action-state-group/capsule-viewer) or on an issue of it" >&2
        exit 1
      fi
    fi
    cbody=""
    if [ "$on_issue" = 1 ]; then
      # The number must be an issue, read from the API (a failed read refuses it): an /issues/N URL that names a pull
      # request is not an issue's audit. Its comment is always read from the API, never from --comment-file, so the
      # owner check below applies to it.
      issue_json="$(gh api "repos/$crepo/issues/$cpr" 2>/dev/null </dev/null)" || issue_json=""
      if ! printf '%s' "$issue_json" | python3 -I -c '
import json, sys
try:
    i = json.load(sys.stdin)
except ValueError:
    sys.exit(1)
ok = isinstance(i, dict) and str(i.get("number")) == sys.argv[1] and "pull_request" not in i
sys.exit(0 if ok else 1)
' "$cpr"; then
        echo "downstream-wording-check: FAIL: $a is not a comment on an issue of action-state-group/capsule-viewer" >&2
        exit 1
      fi
    else
      for cf in "${comment_files[@]+"${comment_files[@]}"}"; do
        [ "${cf%%=*}" = "$cid" ] && cbody="$(cat "${cf#*=}")"
      done
    fi
    if [ -z "$cbody" ]; then
      # The comment must belong to the pull request or issue its URL names: its issue_url ends in /issues/N.
      cbody="$(gh api "repos/$crepo/issues/comments/$cid" 2>/dev/null </dev/null | python3 -I -c '
import json, sys
try:
    c = json.load(sys.stdin)
except ValueError:
    sys.exit(0)
if str(c.get("issue_url", "")).endswith("/issues/" + sys.argv[1]):
    sys.stdout.write(c.get("body") or "")
' "$cpr" || true)"
    fi
    if [ -z "$cbody" ]; then
      [ "$strict" = 0 ] && continue
      echo "downstream-wording-check: FAIL: comment $a was not found on the pull request or issue it names" >&2
      exit 1
    fi
    # An issue's audit is not tied to this branch the way this pull request's is, so for each hit it names it must
    # also quote the removed or changed string the hit was found for: an old audit of another change does not carry
    # over to the same line.
    if [ "$on_issue" = 1 ]; then
      printf '%s\n' "$cbody" >> "$tmp/audit-issue.txt"
    else
      printf '%s\n' "$cbody" >> "$tmp/audit.txt"
    fi
  fi
done < "$tmp/comment-urls.txt"

status=0
while read -r _ repo; do
  if grep -qxF "$(printf '%s' "$repo" | tr 'A-Z' 'a-z')" "$tmp/acked.txt"; then
    echo "downstream-wording-check: $repo acknowledged by a downstream pull request"
    continue
  fi
  missing="$(python3 -I - "$tmp/hits.txt" "$tmp/audit.txt" "$tmp/audit-issue.txt" "$repo" <<'PYM'
import json, re, sys

hits, audit, audit_issue, repo = sys.argv[1:5]
text = open(audit, encoding="utf-8").read()
# an issue's audit names a hit on a line of its own: the line, without a list marker, backticks and surrounding
# space, is exactly "repo:path:line: [string]" (no substring match, so "[Use [offline] mode]" never covers
# "[Use [offline]")
entries = set()
for raw in open(audit_issue, encoding="utf-8").read().splitlines():
    entry = raw.strip()
    if entry[:2] in ("- ", "* "):
        entry = entry[2:].strip()
    if len(entry) >= 2 and entry.startswith("`") and entry.endswith("`"):
        entry = entry[1:-1]
    entries.add(entry)
for line in open(hits, encoding="utf-8"):
    if not line.startswith("PAIR "):
        continue
    hit, seg = json.loads(line[5:])
    if not hit.startswith(repo + ":"):
        continue
    # the line number ends the hit: "repo:file:1" is not named by "repo:file:12"
    if re.search(re.escape(hit) + r"(?![0-9])", text):
        continue
    # an issue's audit quotes the hit as this check prints it, with its whole string, as one entry
    if f"{hit}: [{seg}]" in entries:
        continue
    print(hit, end=" ")
PYM
)"
  if { [ -s "$tmp/audit.txt" ] || [ -s "$tmp/audit-issue.txt" ]; } && [ -z "$missing" ]; then
    echo "downstream-wording-check: $repo acknowledged by the audit comment"
  else
    if { [ -s "$tmp/audit.txt" ] || [ -s "$tmp/audit-issue.txt" ]; } && [ -n "$missing" ]; then
      echo "downstream-wording-check: the audit comment does not name:$missing" >&2
    fi
    echo "downstream-wording-check: FAIL: $repo uses a removed or changed string; open its pull request and link it in this pull request's body (or pass --ack <url>)" >&2
    status=1
  fi
done < <(grep '^REPO ' "$tmp/hits.txt")
exit "$status"
