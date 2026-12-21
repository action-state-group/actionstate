#!/usr/bin/env bash
# R4.3 (evidencebook#2427): every link an llms.txt names resolves.
#
#   scripts/check-llms-links.sh                 the two live files (nightly)
#   scripts/check-llms-links.sh URL [URL...]    the given llms.txt files
#   scripts/check-llms-links.sh --self-test     the checker against a local
#                                               fixture server (pull requests)
#
# A link resolves when a GET, redirects followed, ends in 2xx within two
# tries. Every failing link is named; the exit status is 1 if any failed, or
# if an llms.txt itself cannot be read or names no link.
set -euo pipefail

default_files=(https://agentactioncapsule.org/llms.txt https://actionstate.ai/llms.txt)
timeout_s=20

# fetch_ok URL: GET with one retry; prints the status, returns 0 on 2xx.
fetch_ok() {
  local url=$1 code=000
  for _ in 1 2; do
    code=$(curl -sS -L -m "$timeout_s" -o /dev/null -w '%{http_code}' "$url" 2>/dev/null) || code=000
    [[ $code == 2?? ]] && { echo "$code"; return 0; }
    sleep 1
  done
  echo "$code"
  return 1
}

# links_of FILE ORIGIN: absolute URLs and /-rooted links of an llms.txt, each
# once, with the trailing punctuation of prose stripped.
links_of() {
  local file=$1 origin=$2 dir=$3 target
  {
    grep -Eo 'https?://[^][ )>"<`]+' "$file" || true
    # Markdown links with a relative target: /-rooted ones against the origin,
    # the others against the directory of the llms.txt itself.
    { grep -Eo '\]\([^)[:space:]]+' "$file" || true; } | sed -E 's/^\]\(//' | while IFS= read -r target; do
      case $target in
        http://* | https://* | mailto:* | '#'*) ;;
        /*) echo "$origin$target" ;;
        *) echo "$dir/${target#./}" ;;
      esac
    done
  } | sed -E 's/[.,;:]+$//' | sort -u
}

check_file() {
  local src=$1 tmp origin dir code bad=0 n=0 link
  tmp=$(mktemp)
  local out final
  if ! out=$(curl -sS -L -m "$timeout_s" -o "$tmp" -w '%{http_code} %{url_effective}' "$src" 2>/dev/null); then out="000 $src"; fi
  code=${out%% *}
  final=${out#* }
  if [[ $code != 2?? ]]; then
    echo "FAIL: $src itself did not load (HTTP ${code:-000})" >&2
    rm -f "$tmp"
    return 1
  fi
  # Relative links resolve against where the file was served from, after redirects.
  origin=$(sed -E 's#^(https?://[^/]+).*#\1#' <<<"$final")
  dir=${final%/*}
  while IFS= read -r link; do
    [[ -n $link ]] || continue
    n=$((n + 1))
    if ! code=$(fetch_ok "$link"); then
      echo "FAIL: $src links $link, which answers HTTP $code" >&2
      bad=$((bad + 1))
    fi
  done < <(links_of "$tmp" "$origin" "$dir")
  rm -f "$tmp"
  if [[ $n -eq 0 ]]; then
    echo "FAIL: $src names no link" >&2
    return 1
  fi
  echo "$src: $n links, $bad failing"
  [[ $bad -eq 0 ]]
}

self_test() {
  local dir port pid status=0 out
  dir=$(mktemp -d)
  cat >"$dir/server.py" <<'PY'
import http.server, sys
class H(http.server.BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def do_HEAD(self):
        self.send_response(405 if self.path == "/head405" else 200); self.end_headers()
    def do_GET(self):
        if self.path == "/redir":
            self.send_response(302); self.send_header("Location", "/ok"); self.end_headers(); return
        if self.path in ("/gone", "/missing.txt", "/dir/gone.md"):
            self.send_response(404); self.end_headers(); return
        body = b"ok"
        if self.path == "/good.txt":
            body = b"# Site\n- [a](/ok)\n- [b](/redir)\n- [c](/head405)\n"
        if self.path == "/bad.txt":
            body = b"# Site\n- [a](/ok)\n- [x](/gone)\n"
        if self.path == "/moved.txt":
            self.send_response(302); self.send_header("Location", "/dir/mixed.txt"); self.end_headers(); return
        if self.path == "/dir/mixed.txt":
            body = b"# Site\n- [ok](ok)\n- [broken](gone.md \"a title\")\n"
        if self.path == "/dir/ok":
            body = b"ok"
        if self.path == "/empty.txt":
            body = b"# Site\nno links here\n"
        self.send_response(200); self.send_header("Content-Length", str(len(body))); self.end_headers(); self.wfile.write(body)
srv = http.server.HTTPServer(("127.0.0.1", 0), H)
print(srv.server_address[1], flush=True)
srv.serve_forever()
PY
  python3 -B "$dir/server.py" >"$dir/port" &
  pid=$!
  trap 'kill "$pid" 2>/dev/null || true; rm -rf "$dir"' RETURN
  for _ in $(seq 50); do [[ -s $dir/port ]] && break; sleep 0.1; done
  port=$(cat "$dir/port")
  [[ -n $port ]] || { echo "self-test: fixture server did not start" >&2; return 1; }
  local base=http://127.0.0.1:$port
  timeout_s=5
  check_file "$base/good.txt" >/dev/null || { echo "self-test FAIL: a file whose links all resolve was rejected" >&2; status=1; }
  if out=$(check_file "$base/bad.txt" 2>&1); then
    echo "self-test FAIL: a 404 link was accepted" >&2; status=1
  elif ! grep -q "links $base/gone, which answers HTTP 404" <<<"$out"; then
    echo "self-test FAIL: the 404 link was not named: $out" >&2; status=1
  fi
  if out=$(check_file "$base/dir/mixed.txt" 2>&1); then
    echo "self-test FAIL: a broken relative link was accepted" >&2; status=1
  elif ! grep -q "links $base/dir/gone.md, which answers HTTP 404" <<<"$out"; then
    echo "self-test FAIL: the broken relative link was not named: $out" >&2; status=1
  fi
  if out=$(check_file "$base/moved.txt" 2>&1); then
    echo "self-test FAIL: a redirected file's broken relative link was accepted" >&2; status=1
  elif ! grep -q "links $base/dir/gone.md, which answers HTTP 404" <<<"$out"; then
    echo "self-test FAIL: relative links of a redirected file were not resolved at its final URL: $out" >&2; status=1
  fi
  check_file "$base/empty.txt" >/dev/null 2>&1 && { echo "self-test FAIL: a file with no link was accepted" >&2; status=1; }
  if out=$(check_file "$base/missing.txt" 2>&1); then
    echo "self-test FAIL: a file that does not load was accepted" >&2; status=1
  elif ! grep -q "did not load (HTTP 404)" <<<"$out"; then
    echo "self-test FAIL: the unreadable file was not named: $out" >&2; status=1
  fi
  [[ $status -eq 0 ]] && echo "self-test passed"
  return "$status"
}

case "${1:-}" in
  --self-test) self_test ;;
  *)
    files=("$@")
    [[ ${#files[@]} -gt 0 ]] || files=("${default_files[@]}")
    rc=0
    for f in "${files[@]}"; do check_file "$f" || rc=1; done
    exit "$rc"
    ;;
esac
