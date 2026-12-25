#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
#
# run.sh runs every command of docs/THIRD-PARTY-VERIFIER.md from public URLs
# only, and checks every value that page states. It is the page's own test:
# when it passes, a tester who follows the page gets the inputs the page
# describes. It verifies nothing for the tester; that is their verifier's job.
#
#   test/cleanroom/run.sh
#
# Environment:
#   WORK      the working directory the page uses (default ~/eb-verifier-test)
#   EB_REF    the evidencebook commit or branch to clone (default main)
#   EB_DIR    use this evidencebook checkout instead of cloning (CI does)
#   VERIFIER  a command to run once all inputs are in place, as
#             `$VERIFIER "$WORK"`; its output is saved to $WORK/verifier.out
#
# It needs bash, git, curl and Go 1.27.5 or newer, and nothing else. The
# Dockerfile next to it builds a container with exactly those, and nothing
# from this repository: the container clones it like any tester would.
set -euo pipefail

AAC=9d653f41419d2d2bac4714137b763315947ec754
CLL=0f74297761f3a0b81d27a116f32ac556c0ecb59d
LOOP=cfeaf098bde73d31ed9b08a0ba38a56cd8c333f8
DEAL=5905bf0970c76e8bf419a47e86a1b151b018d47a
WORK=${WORK:-$HOME/eb-verifier-test}
EB_REF=${EB_REF:-main}

fail() { echo "run.sh: FAIL: $*" >&2; exit 1; }
step() { echo "== $*"; }
sha256() { (sha256sum "$1" 2>/dev/null || shasum -a 256 "$1") | cut -d' ' -f1; }
checksums() { (cd "$1" && { sha256sum -c SHA256SUMS 2>/dev/null || shasum -a 256 -c SHA256SUMS; }); }
# GitHub refuses hosted runners for minutes at a time (503 from raw, actionstate#3374): every error is retried with
# doubling waits, no attempt over a minute, about five minutes a file at most, and a file that still fails ends the run.
fetch() { # repository commit path destination
  local url="https://raw.githubusercontent.com/$1/$2/$3" code
  code=$(curl -fsSL --connect-timeout 20 --max-time 60 --retry 8 --retry-all-errors --retry-max-time 240 --create-dirs -o "$4" -w '%{http_code}' "$url") ||
    fail "could not fetch $url: HTTP status ${code:-none}, after retries"
}
want_sha() { # file sha
  got=$(sha256 "$1")
  [ "$got" = "$2" ] || fail "$1: SHA-256 $got, the page says $2"
}

step "§1 the normative inputs (agent-action-capsule $AAC)"
mkdir -p "$WORK"
cd "$WORK"
WORK=$(pwd)
for f in spec/interop-profile-v0.md spec/draft-mih-agent-evidence-request-00.md \
  vectors/interop-profile-v0/README.md vectors/interop-profile-v0/manifest.json \
  vectors/interop-profile-v0/vectors.json vectors/interop-profile-v0/SHA256SUMS; do
  fetch action-state-group/agent-action-capsule "$AAC" "$f" "aac/$f"
done
checksums aac/vectors/interop-profile-v0 || fail "§1 checksums"

step "§2 Go and evidencebook"
go version
v=$(go env GOVERSION | sed 's/^go//')
go_new_enough() {  # go_new_enough VERSION: 1.27.5 or newer, the go line of the modules the page builds
  [[ "$1" =~ ^([0-9]+)\.([0-9]+)(\.([0-9]+))? ]] || return 1
  local major=${BASH_REMATCH[1]} minor=${BASH_REMATCH[2]} patch=${BASH_REMATCH[4]:-0}
  ((major > 1 || minor > 27 || (minor == 27 && patch >= 5)))
}
go_new_enough "$v" || fail "Go $v; the page needs 1.27.5 or newer"
if [ -n "${EB_DIR:-}" ]; then
  EB=$(cd "$EB_DIR" && pwd)
else
  [ -d evidencebook ] || git clone -q https://github.com/action-state-group/evidencebook.git
  git -C evidencebook checkout -q "$EB_REF"
  EB=$WORK/evidencebook
fi
cd "$EB"
echo "evidencebook $(git rev-parse HEAD)"
# The page writes its requests and replies to run/. A run/ from an earlier
# attempt may hold a tester's own files, so move it aside, never delete it.
[ -e run ] && mv run "run.$(date +%Y%m%dT%H%M%S)"

step "§3 the test responder"
go -C test/interop build -o "$EB/answer" ./answer
info=$(./answer -info)
for v in e84fed8190a6116016bf68ef2fc1780a919e9ed2d9f88efb895a954ffd7f0117 \
  c82acf66ef2bdc106017544b91873dfbdc92f0963b099d49b0f621bedf76e2af \
  9e0276b16c7b286c95fd5c91d2b149122c025110ba0099b82d97133b835a9bf5 \
  a81e7c98a40568ccd47789bc63fa16e96d8d4594c1bd32412bd338a8c375944b \
  9ee397aff9224efcd4e1f2dfbd2cc09b7764e676bc4d1ac37ada9d156fb7a116 \
  a5a6a3a8edbaf8b84808e36cf7020b11136126620bef4f5b6174790de8b0c6d4 \
  19477cb8d49e03ee5cbca2d40d3dde694dcfe78fbf6d7f586ed76e185fe1961a \
  39a9bbc033c5e4e4add0601b9c3fa70f53b30c184c791cb7e54b66f1fac3833c \
  dfa50c357cf7e08998c8dc3f6ddd0e7819fe653534f5726c60edbd5733c786d4 \
  ead1f97e9710a7c2bb1ab2a83964433f26ce12b2ee845517a02b4a539caea691 \
  1767d96492dc2c22c5d648cd9077b131e1a28fef6a69d119693ecd94c8a61487; do
  grep -q "\"$v\"" <<<"$info" || fail "-info does not print $v"
done

step "§4 requests"
mkdir -p run
PIN=a81e7c98a40568ccd47789bc63fa16e96d8d4594c1bd32412bd338a8c375944b
REC=19477cb8d49e03ee5cbca2d40d3dde694dcfe78fbf6d7f586ed76e185fe1961a
printf '%s' '{"coverage":{"expected_pin":"'$PIN'"},"nonce":"alice-1","profile":"evidence-interop/0","subject":{"record":"'$REC'"}}' > run/positive.req.json
./answer -media-type application/json -requester alice -in run/positive.req.json -out run/positive.reply.json
printf '%b' '\xa4\x65nonce\x65again\x67profile\x72evidence-interop/0\x67subject\xa1\x66record\x78\x40'$REC'\x68coverage\xa1\x6cexpected_pin\x78\x40'$PIN > run/invariance.req.cbor
n=$(wc -c < run/invariance.req.cbor | tr -d ' ')
[ "$n" = 211 ] || fail "the CBOR request is $n bytes, the page says 211"
want_sha run/invariance.req.cbor 3d7532a0791bae2ab513929533e410777ee43fef29f64b180f4732f88d9b83f9
./answer -media-type application/cbor -requester alice -in run/invariance.req.cbor -out run/invariance.reply.cbor
./answer -media-type application/json -requester alice -decline -in run/positive.req.json -out run/declined.reply.json
printf '%s' '{"coverage":{"expected_pin":"'$PIN'"},"nonce":"alice-2","profile":"evidence-interop/0","subject":{"record":"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"}}' > run/missing.req.json
./answer -media-type application/json -requester alice -in run/missing.req.json -out run/missing.reply.json
printf '%s' '{"coverage":{"expected_pin":"'$PIN'"},"nonce":"alice-3","profile":"evidence-interop/9","subject":{"record":"'$REC'"}}' > run/unsupported.req.json
./answer -media-type application/json -requester alice -in run/unsupported.req.json -out run/unsupported.reply.json
printf '%s' '{"coverage":{"expected_pin":"'$PIN'"},"nonce":"alice-4","profile":"evidence-interop/0","subject":{"record":"'$REC'"}}' > run/absence.req.json
D=$(sha256 run/absence.req.json)
printf '%s' '{"outcome":"recorded_absence","recorded_at":"2026-10-12T00:01:10Z","request_digest":"'$D'","window":{"closed":"2026-10-12T00:01:10Z","opened":"2026-10-12T00:00:10Z"}}' > run/absence.record.json
n=$(ls run | wc -l | tr -d ' ')
[ "$n" = 11 ] || fail "run/ holds $n files, the page says 11"
for f in positive declined missing unsupported; do
  grep -q '"request_digest"' "run/$f.reply.json" || fail "run/$f.reply.json is not a reply"
done

step "§6.1 the personal-evidence inputs"
cd "$WORK"
first=$(sha256 aac/spec/interop-profile-v0.md) # §1's copy, which §6.1 must not replace
AAC_PH=2e33a13d1c92ebeaa3c4cd5341600bf2f5039f3c # the Evidence Result document of §6.1; §1 to §5 stay on the earlier pin
fetch action-state-group/agent-action-capsule "$AAC_PH" spec/evidence-result-v0.md aac/spec/evidence-result-v0.md
AAC_IP=1456285979bd759b7828fd3ccc4a24296074e552 # the interop profile the host profile pins
fetch action-state-group/agent-action-capsule "$AAC_IP" spec/interop-profile-v0.md aac/personal/spec/interop-profile-v0.md
want_sha aac/personal/spec/interop-profile-v0.md ca1502f0812cfbf8a0bc6d9adc6dcd01846ec7006a63dfb233c6261d9e4249e6
want_sha aac/spec/interop-profile-v0.md "$first"
[ -s "$EB/spec/personal-agent-history-profile-v0.md" ] || fail "§6.1: no host profile in the clone"
PH=$EB/testdata/personal-history-basic-v0
checksums "$PH" || fail "§6.1 checksums"
want_sha "$PH/vectors.json" abc36decf0ceed546d5edceeea9404b6653991983cba85b3898bda9a5b765050

step "§6.2 reproduce the responder run"
cd "$EB"
go -C test/interop build -o "$EB/personal-history" ./personal-history
./personal-history > run/responder-run.json
cmp "$PH/responder-run.json" run/responder-run.json || fail "the responder run differs from the corpus"
want_sha run/responder-run.json c65753e375e77eeaa477590500c03f2f21ac38fa60a55dbdde6be3b81fc975e7

step "§7 a node's bundle (evidence-network/loop $LOOP)"
cd "$WORK"
for f in spec/draft-mih-zhang-agent-disclosure-bundle-01.md spec/draft-mih-scitt-agent-action-capsule-05.md \
  spec/draft-mih-agent-disclosure-envelope-00.md; do
  fetch action-state-group/agent-action-capsule "$AAC" "$f" "aac/$f"
done
for f in spec/draft-mih-scitt-checkpointed-local-log-01.md mmr-conformance-vectors/README.md \
  mmr-conformance-vectors/vectors.json checkpoint-conformance-vectors/README.md \
  checkpoint-conformance-vectors/vectors.json; do
  fetch action-state-group/checkpointed-local-log "$CLL" "$f" "cll/$f"
done
NODE=findings/2026-10-28-live/02-book/stevenmih-1
for f in "$NODE/bundle.json" "$NODE/verify.json" \
  nodes/16a607c33006dd4243cb2347c4bdbaa5129a590b5257eea62ac5047abcf87864.json \
  lab/runs/2026-10-28/join/stevenmih-1/book.json; do
  fetch evidence-network/loop "$LOOP" "$f" "loop/$f"
done
XD=findings/2026-10-30-live/05-deal
for f in nodes/91abddbcdf24bfa5920edb467fa125a4506f8a7bad204880b68f92675f62e2d9.json \
  $XD/stevenmih-1/{held-18,held-18-inclusion,held-18-citing,checks}.json \
  $XD/stevenmih-2/{held-11,held-11-inclusion,held-11-citing,checks}.json; do
  fetch evidence-network/loop "$DEAL" "$f" "loop/$f"
done
want_sha "loop/$NODE/bundle.json" aba8bc0f6792a355f1fc8c34d8994b5c204a18d1fa978b40e26f5a7d0f14dbb0
want_sha "loop/$NODE/verify.json" 9a1ad3b2c39c7d7862d259cce52dab46df9eb686b1a6f915816f9d6597b5e244
grep -q '"key_id": "1dd25d9938ba4841f5e127e39e8dcc71df82b2072d9186ece75e431063ab26d9"' \
  loop/nodes/16a607c33006dd4243cb2347c4bdbaa5129a590b5257eea62ac5047abcf87864.json ||
  fail "the node listing does not name the node key"
grep -q '"checkpoint_key": "dbcc770a60a673668470b1a8083d88f00fd290b92234f9fbb610eec52a689922"' \
  loop/lab/runs/2026-10-28/join/stevenmih-1/book.json || fail "book.json does not name the checkpoint key"

# Every §7 value the page tells a tester to expect is the value the
# downloaded bundle and the published key files carry.
GUIDE=$EB/docs/THIRD-PARTY-VERIFIER.md
B="loop/$NODE/bundle.json"
for v in "$(sha256 "$B")" \
  "$(grep -o '"range_root":"[0-9a-f]*"' "$B" | cut -d'"' -f4)" \
  "$(grep -o '"public_key":"[0-9a-f]*"' "$B" | cut -d'"' -f4)" \
  "$(grep -o '"checkpoint_key": "[0-9a-f]*"' loop/lab/runs/2026-10-28/join/stevenmih-1/book.json | cut -d'"' -f4)"; do
  [ -n "$v" ] && grep -qF "$v" "$GUIDE" || fail "§7 does not state the bundle's value '$v'"
done
# The bundle's own root (its keys are sorted, so the last "root" is the
# top-level one, after checkpoint.root), named like the records below.
r=$(grep -o '"root":"[0-9a-f]*"' "$B" | tail -1 | cut -d'"' -f4)
grep -qF "\`root\` is \`${r:0:8}…\`" "$GUIDE" || fail "§7 does not name the bundle's root $r"
# The page names the three records by their first eight hex digits.
for id in $(grep -o '"body_digests":\[[^]]*\]' "$B" | grep -o '[0-9a-f]\{64\}'); do
  grep -qF "\`${id:0:8}…\`" "$GUIDE" || fail "§7 does not name record $id"
done
grep -q '"missing":\[\]' "$B" || fail "the bundle declares missing records; §7 says none"
grep -q '"countersignatures"' "$B" && fail "the bundle carries countersignatures; §7 says none"
for f in first_seq last_seq mmr_size; do
  v=$(grep -o "\"$f\":[0-9]*" "$B" | head -1 | cut -d: -f2)
  echo "  bundle $f $v"
done
grep -q 'sequences 4 to 6' "$GUIDE" && grep -q '"first_seq":4' "$B" && grep -q '"last_seq":6' "$B" ||
  fail "§7's sequence range is not the bundle's"
grep -q '`log_size` is 10' "$GUIDE" && grep -q '"mmr_size":10' "$B" || fail "§7's log size is not the bundle's"

step "§7.4 two nodes, one exchange (evidence-network/loop $DEAL)"
X=loop/findings/2026-10-30-live/05-deal
H1=held-18 H2=held-11 # the held file of stevenmih-1 and of stevenmih-2
want_sha $X/stevenmih-1/$H1.json f071d026fead89237d7a49b5a571ecb6beda1ab497425cde3a9f5e9fd32df603
want_sha $X/stevenmih-1/$H1-inclusion.json f19085f0bfa48450378ee450702d80bf2ab10840537965c36b9299fcebd78cea
want_sha $X/stevenmih-1/$H1-citing.json fe87de94db7c28b88e59b7a0f433bd29568b7cfcc9deef2fdb6ac4e6c3b70639
want_sha $X/stevenmih-1/checks.json 63b5ffd93a7ffb5e3400b705fef7689e74b178219fa0066baca50260fa031132
want_sha $X/stevenmih-2/$H2.json 54f021f1ae9c1dbb775dc455f7b59d2645ceedbd08acfcdbf8c828218cd7c683
want_sha $X/stevenmih-2/$H2-inclusion.json b8f9e03c820003aab00b059dde6f06dff4c98e801999c7ed2cf5f4baade7abfd
want_sha $X/stevenmih-2/$H2-citing.json 8631e3937fc7f23f9ff8d1795696c48f113e7f699b911bb4821a151b2aa64d7b
want_sha $X/stevenmih-2/checks.json 50cdd2af9aa9d15e197557124be178aadfc1461cc54b8913cbab501f85a64112
grep -q '"key_id": "6216dcc48158cdb961a544f30201796aa3401ea58a295f359fc2000c040b9e26"' \
  loop/nodes/91abddbcdf24bfa5920edb467fa125a4506f8a7bad204880b68f92675f62e2d9.json ||
  fail "stevenmih-2's listing does not name its key"
file() { echo $X/stevenmih-$1/$([ "$1" = 1 ] && echo $H1 || echo $H2)$2.json; } # SIDE SUFFIX
# Every value §7.4 states is the files' own.
for n in 1 2; do
  # Full values for the checkpoint and the nonce; the page names records by their first eight hex digits.
  for v in $(grep -o '"\(checkpoint_digest\|log_id\)": *"[^"]*"' "$(file $n -inclusion)" | cut -d'"' -f4) \
    $(grep -o '"half_capsule_id": *"[0-9a-f]*"' "$(file $n -inclusion)" | cut -d'"' -f4 | cut -c1-8) \
    $(grep -o '"capsule_id": *"[0-9a-f]*"' "$(file $n -citing)" | head -1 | cut -d'"' -f4 | cut -c1-8) \
    $(grep -o '"own_half_capsule_id": *"[0-9a-f]*"' "$(file $n -citing)" | cut -d'"' -f4 | cut -c1-8) \
    $(grep -o '"client_nonce": *"[^"]*"' "$(file $n '')" | cut -d'"' -f4); do
    grep -qF "$v" "$GUIDE" || fail "§7.4 does not state $v (stevenmih-$n)"
  done
  grep -q '"citation_purpose": *"counterparty_half"' "$(file $n -citing)" || fail "stevenmih-$n's record does not cite counterparty_half"
  grep -q '"accepted_via": *"host_announced"' "$(file $n -citing)" || fail "stevenmih-$n's acceptance is not host_announced"
done
# The leaf_index and mmr_size the page states are each side's own, in its own column of the row that states them.
num() { grep -o "\"$2\": *[0-9]*" "$1" | head -1 | grep -o '[0-9]*$'; }
row_nums() { # ROW-PREFIX KEY
  local got want
  got=$(grep -F "| $1" "$GUIDE" | head -1 | grep -o "\`$2\` [0-9]*" | grep -o '[0-9]*$' | tr '\n' ' ')
  want="$(num "$(file 1 -inclusion)" $2) $(num "$(file 2 -inclusion)" $2) "
  [ "$got" = "$want" ] || fail "§7.4 row '$1' states $2 '$got', the files say '$want' (stevenmih-1 first)"
}
row_nums "Inclusion" leaf_index
row_nums "The checkpoint it was pushed under" mmr_size
# Each side's values sit in its own column: on the table row that states them,
# stevenmih-1's value comes before stevenmih-2's.
side() { grep -o "\"$2\": *\"[0-9a-f]*\"" "$1" | head -1 | cut -d'"' -f4; }
row_order() { # ROW-PREFIX SUFFIX FIELD WIDTH
  local a b line
  a=$(side "$(file 1 $2)" $3 | cut -c1-$4) b=$(side "$(file 2 $2)" $3 | cut -c1-$4)
  line=$(grep -F "| $1" "$GUIDE" | head -1)
  [ -n "$line" ] || fail "§7.4 has no row '$1'"
  grep -q "$a.*$b" <<<"$line" || fail "§7.4 row '$1' does not put $a (stevenmih-1) before $b (stevenmih-2)"
}
row_order "The held half" -inclusion half_capsule_id 8
row_order "The checkpoint it was pushed under" -inclusion checkpoint_digest 64
row_order "The holder's own record" -citing capsule_id 8
row_order "The holder's own record" -inclusion half_capsule_id 8
row_order "The holder's own half" -citing own_half_capsule_id 8
K1=1dd25d9938ba4841f5e127e39e8dcc71df82b2072d9186ece75e431063ab26d9
K2=6216dcc48158cdb961a544f30201796aa3401ea58a295f359fc2000c040b9e26
[ "$(side "$(file 1 -inclusion)" key_id)" = "$K2" ] || fail "stevenmih-1 holds a checkpoint not signed by stevenmih-2's key"
[ "$(side "$(file 2 -inclusion)" key_id)" = "$K1" ] || fail "stevenmih-2 holds a checkpoint not signed by stevenmih-1's key"
grep -q '"received_from": *"91abddbcdf24bfa5920edb467fa125a4506f8a7bad204880b68f92675f62e2d9"' "$(file 1 -inclusion)" ||
  fail "stevenmih-1's half did not come from stevenmih-2"
grep -q '"received_from": *"16a607c33006dd4243cb2347c4bdbaa5129a590b5257eea62ac5047abcf87864"' "$(file 2 -inclusion)" ||
  fail "stevenmih-2's half did not come from stevenmih-1"
# The tie: each record's own half is the half the other side holds, and each names the half it holds.
cited() { grep -o '"cited_capsule_id": *"[0-9a-f]*"' "$(file $1 -citing)" | cut -d'"' -f4; }
own() { grep -o '"own_half_capsule_id": *"[0-9a-f]*"' "$(file $1 -citing)" | cut -d'"' -f4; }
[ -n "$(cited 1)" ] && [ "$(own 1)" = "$(cited 2)" ] && [ "$(own 2)" = "$(cited 1)" ] || fail "the two records do not name each other's halves"
for n in 1 2; do
  [ "$(side "$(file $n -inclusion)" half_capsule_id)" = "$(cited $n)" ] || fail "stevenmih-$n's record does not cite the half it holds"
  # The third link: the record chains to its own half.
  [ "$(side "$(file $n -citing)" parent_capsule_id)" = "$(own $n)" ] || fail "stevenmih-$n's record does not chain to its own half"
done

echo "run.sh: every input the page names is in place under $WORK"
if [ -n "${VERIFIER:-}" ]; then
  step "your verifier: $VERIFIER $WORK"
  $VERIFIER "$WORK" | tee "$WORK/verifier.out"
fi
