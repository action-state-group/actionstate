# Zero to a verified outcome report

One binary (`capsulectl`) with its `capsulectl-book` plugin, a pack a person
can edit and recompile, and one command (`scripts/report.sh`) that judges a
day's recorded conversations against that pack's rubric, seals the result and
renders it. The output, an **outcome report**, is a
self-contained **`report.html`** you open offline in any browser; the sealed
bytes are verified in your browser, with nothing server-side to trust. This page builds it
from nothing, using only the latest released binaries and the current `main` of this
repository.

## Versions

Nothing on this page is pinned: step 1 asks GitHub for the latest `capsulectl`
release when you run it (the newest one that both capsule-cli and evidencebook
have published) and installs that, and step 2 takes the current `main` of this
repository. `capsulectl` and the book
plugin must be the same release: `plugin install` refuses a mismatch, and the
steps below use one variable, `V`, for both. If a step fails on a release newer
than the one this page was last run on, say so in an issue on this repository
instead of trying an older release by hand.

Status (last run by hand, evidencebook-skills#707, on its branch before merge): 2026-12-01, capsulectl v0.1.3 (capsule-cli 5db6adb, evidencebook af2a845), on macOS arm64, every command of this page typed in order. A record of what was run, not a pin: the page installs whatever is latest when you run it.

## Prerequisites

The commands below use `darwin-arm64` (Apple silicon). On another platform,
replace `darwin-arm64` with `linux-amd64` or `linux-arm64` in every download
and checksum command.

`go` (to build one test fixture in step 5), `python3` with `venv`, `git`, `jq`,
`gh` for the downloads. The scripts' few non-stdlib Python packages (`jevals`,
`rfc8785`, `pyyaml`, `jsonschema`) are listed in the repository's
`requirements.txt`; step 2 installs them into their own virtualenv.

## 1. Install `capsulectl` and the book plugin

Find the latest release, download both binaries for your platform
(`darwin-arm64`, `linux-amd64` or `linux-arm64`), check them against the
release's `SHA256SUMS` (the plugin's lists other binaries too, so the check
names the one file), and install the plugin. If GitHub cannot be asked, or has
no release that both repositories published, the block says which and prints
"Stop:", and downloads and installs nothing; stop there instead of picking a
version yourself. If any line after `capsulectl <version>` prints `FAILED` or an
error, stop there too and install nothing that was downloaded.

```sh
V=$(
  tags=$(git ls-remote --tags https://github.com/action-state-group/evidencebook 'refs/tags/capsulectl/v*') \
    || { echo "could not list evidencebook's capsulectl tags" >&2; exit 1; }
  for t in $(printf '%s\n' "$tags" | sed -n 's#.*refs/tags/capsulectl/\(v[0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\)$#\1#p' | sort -V -r); do
    a=$(curl -sSIL -o /dev/null -w '%{http_code}' "https://github.com/action-state-group/evidencebook/releases/download/capsulectl/$t/SHA256SUMS") \
      || { echo "could not ask GitHub about evidencebook capsulectl/$t" >&2; exit 1; }
    [ "$a" = 404 ] && continue
    [ "$a" = 200 ] || { echo "GitHub answered $a about evidencebook capsulectl/$t" >&2; exit 1; }
    b=$(curl -sSIL -o /dev/null -w '%{http_code}' "https://github.com/action-state-group/capsule-cli/releases/download/$t/SHA256SUMS") \
      || { echo "could not ask GitHub about capsule-cli $t" >&2; exit 1; }
    [ "$b" = 404 ] && continue
    [ "$b" = 200 ] || { echo "GitHub answered $b about capsule-cli $t" >&2; exit 1; }
    echo "$t"; exit 0
  done
  echo "no release that both capsule-cli and evidencebook have published was found" >&2
)
[ -n "$V" ] || echo "Stop: could not find a capsulectl release that both capsule-cli and evidencebook have published (any line above says why)." >&2
[ -n "$V" ] && echo "capsulectl $V" \
  && gh release download "$V" --repo action-state-group/capsule-cli \
      -p "capsulectl-$V-darwin-arm64" -p SHA256SUMS \
  && grep " capsulectl-$V-darwin-arm64\$" SHA256SUMS | shasum -a 256 -c \
  && mkdir -p ~/.local/bin && export PATH="$HOME/.local/bin:$PATH" \
  && install -m 0755 "capsulectl-$V-darwin-arm64" ~/.local/bin/capsulectl \
  && gh release download "capsulectl/$V" --repo action-state-group/evidencebook \
      -p "capsulectl-book-$V-darwin-arm64" -p SHA256SUMS --clobber \
  && grep " capsulectl-book-$V-darwin-arm64\$" SHA256SUMS | shasum -a 256 -c \
  && install -m 0755 "capsulectl-book-$V-darwin-arm64" ./capsulectl-book \
  && capsulectl plugin install ./capsulectl-book
```

`plugin install` prints `"version_check":"matches capsulectl <the version V
printed>"`. The release notes of each give a `gh attestation verify` command to
check the build attestation too. `capsulectl book --help` now lists the book
verbs (`book result build`, `book report build`, ...) that `report.sh` calls.

## 2. Get the skill and pack

```console
$ git clone https://github.com/action-state-group/evidencebook-skills.git
$ cd evidencebook-skills
$ python3 -m venv .venv && . .venv/bin/activate
$ pip install --quiet -r requirements.txt
```

Steps 2 onward all run from inside this checkout. Stay there:
`capsulectl profile create` records its key-file paths exactly as given, so
generating keys in one directory and sealing from another breaks the profile
(seal fails with "invalid input or profile configuration").

`jevals` is how `scripts/judges/jev_judge.py` talks to Jev, and how the mock
backend below stands in for it with no key and no network call.

A person who wants different criteria edits
`packs/airline-support-outcomes/pack-source.yaml` (tier, wording, the
`not_applicable_verdict` / `within_fare_rules_recomputed` /
`done_in_full_refusal_aware` switches, the report template) and recompiles it.
`--out` names the directory the compiler writes into, beside the pack's source:

```console
$ python3 scripts/pack_compile.py compile packs/airline-support-outcomes/pack-source.yaml \
    --out packs/airline-support-outcomes/compiled
```

Recompiling the unmodified pack source reproduces the committed `compiled/` files
byte for byte. That is the whole edit-and-rerun loop.

## 3. Set the Jev key (real runs only)

Skip this step for the mock path below. For a real run against Jev (the
hosted judge model service this pack's rubric runs on), set the key you got
from Jev onboarding, and never commit it:

```console
$ export TYPESAFE_API_KEY=<your-jev-api-key>
```

and add `--judge-backend live` to the `report.sh` call in step 6. Without a Jev key, an `OPENROUTER_API_KEY` reaches TypeSafe's `jev-1.13` through OpenRouter (served by TypeSafe; OpenRouter does not pin the patch build). Conversations then pass through OpenRouter as well as TypeSafe, without zero data retention.

## 4. Set up a book

```console
$ capsulectl key generate --output producer.seed > producer.json
$ capsulectl key generate --output checkpoint.seed > checkpoint.json
$ capsulectl profile create --name tau2 --type jsonl --jsonl-path ./store \
    --namespace tau2 --log-id tau2-airline --log book --operator tau2-demo \
    --signing-key-file producer.seed --trusted-key "$(jq -r .public_key producer.json)" \
    --checkpoint-signing-key-file checkpoint.seed --checkpoint-trusted-key "$(jq -r .public_key checkpoint.json)"
```

`store init` comes after the cases are seeded (step 5): it makes a new store a
windowed shelf, and the fixture writes the single book log that `store init`
then reads.

## 5. Seal the 50 tau2 scenarios

This uses the full 50-case trial-0 set from the shipped `claude-3-7-sonnet`
tau2 airline results file, imported the way an agent host's logs are: a reader
writes the rows, `capsulectl book backfill run` imports them in one pass (its
import record declares the window and any gap), and each case is sealed with
`provenance_mode` `backfilled`, so the report reads as imported. The report reads all fifty
cases as one set, so this guide keeps them in one book; one book per ticket
(`tau2_reader.py rows --case-books`, `docs/quickstart.md`) waits on one Result
over many case books (evidencebook#1210). A real producer
seals its own agent interactions here instead. `capsulectl seal` writes a sealed artifact; `tests/bookfixture`
(this repo's test fixture) places the sealed cases in the book at an exact
time, which is how step 6's `--date` finds them. It is its own Go module, so
build it from inside its directory:

```console
$ (cd tests/bookfixture && go build -o ../../bookfixture .)
$ python3 demo/quickstart/tau2_reader.py rows \
    --results airline-data/claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json \
    --no-handoff --out ./tau2
$ DAY=$(python3 -c 'import datetime as d; t=d.date.today(); m=t-d.timedelta(days=t.weekday()+7); print(m+d.timedelta(days=2))')
$ # the pass stamps imported_at with the clock, and step 6 needs the cases in a week that has ended, so it
$ # runs in a scratch profile (same keys, namespace, log and operator) and its import record is seeded below
$ capsulectl profile create --name tau2-pass --type jsonl --jsonl-path ./pass-store \
    --namespace tau2 --log-id tau2-airline --log book --operator tau2-demo \
    --signing-key-file producer.seed --trusted-key "$(jq -r .public_key producer.json)" \
    --checkpoint-signing-key-file checkpoint.seed --checkpoint-trusted-key "$(jq -r .public_key checkpoint.json)"
$ ./bookfixture seed --store ./pass-store --log-id tau2-airline --operator tau2-demo --namespace tau2 \
    --signing-key-file producer.seed --checkpoint-key-file checkpoint.seed --at "${DAY}T12:00:00Z"
$ capsulectl store init --profile tau2-pass
$ capsulectl book backfill run --profile tau2-pass --source ./tau2/rows.jsonl > ./tau2/pass.json
$ jq 'del(.summary, .import_record_id)' ./tau2/pass.json > ./tau2/import-record.json
$ python3 demo/quickstart/tau2_reader.py cases --plan ./tau2 \
    --import-batch "$(jq -r .import_batch ./tau2/pass.json)" --imported-at "$(jq -r .imported_at ./tau2/pass.json)"
$ mkdir -p ./cases
$ for request in $(ls ./tau2/requests/task-*.json | sort | head -n 50); do
    capsulectl seal --profile tau2 --request "$request" --output "./cases/$(basename "$request")"
  done
$ ./bookfixture seed --store ./store --log-id tau2-airline --operator tau2-demo --namespace tau2 \
    --signing-key-file producer.seed --checkpoint-key-file checkpoint.seed \
    --at "${DAY}T12:00:00Z" --import-record ./tau2/import-record.json ./cases/*.json
$ capsulectl store init --profile tau2
$ capsulectl book cll list --profile tau2 --limit 1000 | jq '[.entries[] | select(.record_type=="published_capsule")] | length'
50
```

`$DAY` is the previous ISO week's Wednesday: a day that has ended.

## 6. Judge, roll up, seal and render, in one command

`scripts/report.sh` runs `run_daily.py` (nine criteria per case,
one judge request per conversation), `rollup_day.py`, `capsulectl book result
build`, a fresh checkpoint, `disclose`, and `book report build`. Mock backend,
no key, no network call:

```console
$ scripts/report.sh --spec packs/airline-support-outcomes/compiled/compiled.json \
    --profile tau2 --date "$DAY" --out report.html --capsulectl capsulectl \
    --attach-input-originals
```

`run_daily.py` closes the day it judges. On the release this page was last run against, a second run of the
same day finds the day already closed and seals nothing new; `report.sh` then stops at the last
step only because `report.html` already exists and is never overwritten, so give
it another `--out` path. To judge the same conversations afresh, redo steps 4
and 5 for a new book.

The last lines show `"verification":"pass"`, `"verdict":"VALID"` and
`"unsupported_claims":0`. That checks the evidence chain, not the judging:
on the mock backend the verdicts are a deterministic hash of each request, so
the page's met / not-met numbers are placeholders and resolve no conversation.
Swap in a key (step 3) for real verdicts. **`report.html` lands at the `--out` path**: here
`./report.html` inside your checkout. Open it in any browser. It is
self-contained (the viewer runtime, including its WebCrypto verification, is
embedded) and it **verifies offline**, with no server and no network call.
`report.sh --help` documents `--title`, `--seal` (writes the page's own digest
into the book and checks it back) and the other options.

## 7. What `--attach-input-originals` does

It is opt-in: it passes the same flag to `capsulectl disclose`, which reads
each published capsule's retained input original from the book's **artifact
store**, checks it against the capsule's `agent_input_digest`, and carries it
in the bundle (extension `capsulectl/agent-input-originals/v1`). The Result v0
that `rollup_day.py` writes cites each conversation's case record beside its
reports, so the page's drill-down shows each conversation's full transcript.
Leave the flag off and the bundle carries digests only: the page then shows
verdicts and evidence but no transcripts. The flag discloses the raw
conversations, not just their digests; use it only when that is intended.

## 8. What the page shows

Every term the page prints (pack, version, criteria and their wording) is read
from the sealed claims and reports, or marked "not stated". The pack's
`presentation.json` block (wording of the questions and criteria) is the
producer's text, carried outside the signed records; the sealed Result pins
its SHA-256, so a block changed after sealing reads as unsigned producer text.
Verdicts and counts always come from the signed claims.
The cases here were imported (each case record states `provenance_mode` `backfilled`),
so the Result carries a coverage report counting them and the page opens with the line
"Imported: the records behind this result were all backfilled after the fact; none was
recorded at the time."

## What this page does not cover

- **A real Jev run.** The commands above use the mock backend, whose verdicts
  are a deterministic hash of the request, so the mock report resolves no
  conversations. Swap in a key per step 3 for real verdicts.
- **Judge accuracy.** Against a 15-conversation expert-rated set, the judge
  (`jev-1.13.0`, this rubric) returned 6 false passes; see
  [`jev-judge.md`](jev-judge.md). A judged `met` is the judge's reading, not
  ground truth.
- **A tagged `evidencebook-skills`.** This repository has no tags or release
  process, so step 2 takes `main`. Someone who must hold a fixed version of it
  checks out a commit of their own choosing and keeps it.
