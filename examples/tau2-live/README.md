# tau² live: an airline support case, sealed as it happens

A live role-play between two agents on the tau² airline benchmark, recorded on the
`x-deal-v1` deal profile in one windowed deal store, carried on OpenTelemetry spans by
reference, judged by an evaluator with its own key and books (run by the demo operator, like
both agents) into an Evidence Result with its report page, and the airline's deal reported at two
disclosure levels whose bundles both verify. Tracking issue: evidencebook-skills#219.

- **Live, not replayed.** A Goose agent plays a fictional airline's customer service with
  tau²'s policy and its 14 airline tools (tau2-bench, MIT). A second Goose session plays the
  customer from one tau² scenario. `roleplay.py` relays the turns and seals each one as it is
  said. Nothing comes from tau²'s shipped transcripts.
- **One case, one deal.** The airline offers to a customer who keeps no signed records of its own
  (`to: null`) and agrees alone. The rows are the three checks of the airline pack
  (`packs/airline-support-outcomes/compiled`), owed by the airline. Every turn is a `message` in the airline's
  journal.
- **The policy gate.** tau²'s policy needs the customer's explicit "yes" before any booking
  change. The agent's first call to a write tool changes nothing: it records the exact action
  (tool and arguments) as pending, and the agent reads it to the customer. The write runs only
  when it is called again with exactly those arguments and the customer's latest message,
  sealed after the proposal, is an unconditional "yes" not yet used for another write. The
  airline's `deal check` reads that "yes", and the act is then sealed as a `perform`. The "yes"
  is a received message, never an approval: an approval is the airline's own principal's word.
- **One windowed deal store.** The airline keeps one capsulectl deal store, created with
  `deal init --window month` (the default; `--window` on `roleplay.py` also takes `day`, `week`,
  `quarter` and `year`, chosen when the store is created and fixed after). capsulectl splits its journal into calendar windows in UTC, and each
  case's deal book stays whole in the window its agreement is sealed in, even if the case runs
  past the window's end. `roleplay.py` reads that window from `deal window list` (`case.json`
  records it). Only the deal book is placed that way: the offer, the messages, the policy check
  and the evaluator's citation are journal records, each in the window it was sealed in, so a case
  that crosses a month end has its conversation in two journal windows. `deal window roll` closes ended windows and `deal window chain`
  writes the chain a report over a range of windows is checked against.
- **OpenTelemetry.** One trace per case: a span per turn and a child span per tool call. The only
  link from a span to a record is a capsule reference, set while the span is open: the AAC
  telemetry-binding profile's `receipt.digest` (the record's capsule id) and `action.verb` (the
  tool name for an act, `message` for a turn), set by capsule-emit's `stamp_capsule_reference`.
  With capsule-emit 0.18.0, which has no `stamp_capsule_reference`, it is `aac.capsule_id`, set
  by `stamp_reverse_join`; the recorded sample carries `receipt.digest`. No span carries the profile's `decision`:
  the policy check says `pass`, which is not one of the profile's decision values (`ALLOW`,
  `DENY`, `MODIFY`, `STEP_UP`, `DEFER`). So each span carries a partial reference: it finds the
  record, but it is not a conforming profile event. The record stays in the book. Spans also
  carry plain attributes such as the tool name and the gate's outcome.
- **The evaluator signs its own Evidence Result**, with its own key, in a book of its own for
  each deal. It judges the pack's nine criteria, builds the Result through `capsulectl book result
  build`, checks the bundle and writes capsule-viewer's report page. It judges only a case whose
  offer cites that pack's digest. The airline's journal cites the Result; it is cited, not applied
  to the airline's rows. The citation, like
  the airline's check before a write, names no record id: the case's `evaluations.jsonl` (one line
  per citation) and `tool_calls.jsonl` join the records by capsule id (#911).
- **Two disclosure levels** of the airline's sealed report: its own view (`keep`) and the
  judge's copy (`adjudicator`, rows withheld). Each is checked by `capsulectl deal verify --bundle`.
  A bundle carries the sealed report and the deal-book records it cites (the agreement and the
  acts). The conversation, the customer's "yes", the policy check and the evaluator's verdict sit
  in the books, outside these bundles, so VALID does not cover them. The evaluator's Result is
  checked on its own, by its page and bundle.

## What you need

- macOS or Linux, [uv](https://docs.astral.sh/uv/), Go 1.27+ (to build capsule-engine and the judge plugin).
- [Goose](https://block.github.io/goose/) 1.59 or later, with a working provider. The demo was
  run with the `claude-acp` provider (`goose configure`), which needs the `claude-agent-acp` command
  on `PATH` (`npm install -g @agentclientprotocol/claude-agent-acp`). The `goose` command must be on
  `PATH`, or Goose Desktop must be installed at `/Applications/Goose.app`.
- capsulectl, its deal and book plugins, and capsule-engine (the admission decision a deal
  opens under). The commands below download capsulectl and both plugins from the newest published capsulectl release,
  check each against that release's `SHA256SUMS`, and only then install them in this directory's
  `.tools`, so nothing outside it changes; the `export` line is needed in every shell you run
  the demo from. Use `P=linux-amd64` or `P=linux-arm64` on Linux. The block finds the newest published release (the core inside it has its own version, read from its
  `SHA256SUMS`) and installs capsule-engine at its newest `go/` tag (go checks the
  module against the public checksum database, and the version the binary reports must be that tag); a failed lookup,
  download or check, such as no network, stops everything after it. The last command prints `"book"` and `"deal"`
  when both plugins are found. For an `actionstate/` release the engine is that release's own `capsule-engine-$V-$P`, and every file is also
  held to the release's `pairing.json` (needs `jq`; its signature is not checked here: run
  `gh attestation verify pairing.json --repo action-state-group/actionstate --signer-workflow
  action-state-group/actionstate/.github/workflows/release.yml --source-ref refs/tags/actionstate/vX.Y.Z` in
  `.tools/dl/eb`, with the release's tag, to check it). The commands print the capsulectl and capsule-engine
  versions they installed and keep them in `.tools/resolved.txt`. The last recorded engine for this demo is capsule-engine
  v0.6.0, the version this README installed before it followed the latest tag (evidencebook-skills#513); if a screen or
  a result differs from this guide, compare those two versions first. For an `actionstate/` release this is the
  release's version, not the engine's own, so don't compare it with v0.6.0.

  ```sh
  cd examples/tau2-live
  (
    REL=$(for r in actionstate/actionstate/ evidencebook/capsulectl/; do
        repo=${r%%/*} prefix=${r#*/}
        tags=$(git ls-remote --tags https://github.com/action-state-group/$repo "refs/tags/${prefix}v*") || exit 1
        for t in $(printf '%s\n' "$tags" | sed -n "s#.*refs/tags/${prefix}\(v[0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\)\$#\1#p" | sort -V -r); do
          f=SHA256SUMS; if [ "$prefix" = actionstate/ ]; then f=pairing.json; fi
          a=$(curl -sSIL -o /dev/null -w '%{http_code}' https://github.com/action-state-group/$repo/releases/download/$prefix$t/$f) || exit 1
          if [ "$a" = 404 ] && [ "$f" = pairing.json ]; then a=$(curl -sSIL -o /dev/null -w '%{http_code}' https://github.com/action-state-group/$repo/releases/download/$prefix$t/SHA256SUMS) || exit 1; fi
          [ "$a" = 404 ] && continue; [ "$a" = 200 ] || exit 1
          echo "$repo $prefix$t"; exit 0
        done
      done)
    [ -n "$REL" ] || { echo "no published capsulectl release was found"; exit 1; }
    REPO=${REL%% *} TAG=${REL#* }
    V=${TAG##*/}
    P=darwin-arm64
    EB=https://github.com/action-state-group/$REPO/releases/download/$TAG
    mkdir -p .tools/bin .tools/plugins .tools/dl/eb || exit 1
    (cd .tools/dl/eb && curl -fsSLO $EB/SHA256SUMS) || exit 1
    CORE_V=$(awk -v suf="-$P" 'NF == 2 && substr($2, 1, 12) == "capsulectl-v" && substr($2, length($2) - length(suf) + 1) == suf {
        v = substr($2, 12, length($2) - 11 - length(suf)); if (v ~ /^v[0-9]+\.[0-9]+\.[0-9]+$/) print v }' .tools/dl/eb/SHA256SUMS)
    [ -n "$CORE_V" ] && [ "$(printf '%s\n' "$CORE_V" | wc -l)" -eq 1 ] \
      || { echo "$TAG lists no single capsulectl core for $P"; exit 1; }
    (cd .tools/dl/eb && curl -fsSLO $EB/capsulectl-$CORE_V-$P && curl -fsSLO $EB/capsulectl-deal-$V-$P \
      && curl -fsSLO $EB/capsulectl-book-$V-$P \
      && grep " capsulectl-$CORE_V-$P\$" SHA256SUMS | shasum -a 256 -c - \
      && grep " capsulectl-deal-$V-$P\$" SHA256SUMS | shasum -a 256 -c - \
      && grep " capsulectl-book-$V-$P\$" SHA256SUMS | shasum -a 256 -c -) \
    || exit 1
    if [ "$REPO" = actionstate ]; then
      (cd .tools/dl/eb && curl -fsSLO $EB/pairing.json && curl -fsSLO $EB/capsule-engine-$V-$P \
        && jq -e --arg t "$TAG" '.schema == "actionstate-pairing/1" and .tag == $t and .company_version == ($t | split("/v")[1])
          and .signer == {repository: "action-state-group/actionstate", workflow: ".github/workflows/release.yml"}
          and .core.repository == "action-state-group/capsule-evidence"' pairing.json >/dev/null \
        && [ "$(jq -r .core.version pairing.json)" = "$CORE_V" ] \
        && for f in capsulectl-$CORE_V-$P capsulectl-deal-$V-$P capsulectl-book-$V-$P capsule-engine-$V-$P; do
             [ "$(shasum -a 256 "$f" | cut -d' ' -f1)" = "$(jq -r --arg n "$f" '.assets[] | select(.name == $n) | .sha256' pairing.json)" ] || exit 1
           done) || { echo "the downloads do not match $TAG's pairing.json"; exit 1; }
    fi
    install -m 755 .tools/dl/eb/capsulectl-$CORE_V-$P .tools/bin/capsulectl \
    && install -m 755 .tools/dl/eb/capsulectl-deal-$V-$P .tools/plugins/capsulectl-deal \
    && install -m 755 .tools/dl/eb/capsulectl-book-$V-$P .tools/plugins/capsulectl-book \
    || exit 1
    chmod 755 .tools/plugins || exit 1
    if [ "$REPO" = actionstate ]; then
      install -m 755 .tools/dl/eb/capsule-engine-$V-$P .tools/bin/capsule-engine || exit 1
      printf 'capsulectl %s\ncapsule-engine from actionstate release %s\n' "$CORE_V" "$V" | tee .tools/resolved.txt; exit
    fi
    E=$(git ls-remote --tags https://github.com/action-state-group/capsule-engine 'refs/tags/go/v*' \
          | sed -n 's#.*refs/tags/go/\(v[0-9][0-9]*\.[0-9][0-9]*\.[0-9][0-9]*\)$#\1#p' | sort -V -r | head -1)
    [ -n "$E" ] || { echo "capsule-engine has no go/vX.Y.Z tag"; exit 1; }
    GOBIN=$PWD/.tools/bin go install github.com/action-state-group/capsule-engine/go/cmd/capsule-engine@$E || exit 1
    go version -m .tools/bin/capsule-engine | grep -F "$E" > /dev/null || { echo "capsule-engine is not $E"; exit 1; }
    printf 'capsulectl %s\ncapsule-engine %s\n' "$CORE_V" "$E" | tee .tools/resolved.txt || exit 1
  ) \
  && export PATH=$PWD/.tools/bin:$PATH CAPSULECTL_PLUGIN_ROOTS=$PWD/.tools/plugins
  capsulectl plugin ls | grep -o '"name":"[a-z]*"'
  ```

- The judge plugin, which `evaluate.py` also needs, built from this checkout (the releases so far
  carry none), in the same shell; `capsulectl plugin ls` then lists `"judge"` too:

  ```sh
  (cd ../../judge/go && go build -o ../../examples/tau2-live/.tools/plugins/capsulectl-judge ./cmd/capsulectl-judge)
  ```

The demo keeps its own capsulectl profiles under `state/config` (it sets `XDG_CONFIG_HOME`),
so it never touches your own profiles.

## Run it

From `examples/tau2-live`, in a shell with the `export` line above:

```sh
uv sync
(set -e
  uv run python roleplay.py --task 40
  CASE=$(ls -dt state/cases/* | head -1)
  uv run python evaluate.py "$CASE" --model claude-sonnet-5-5
  uv run python deal_report.py "$CASE"
  capsulectl deal verify --bundle "$CASE/report/bundle-keep.json"
  capsulectl deal verify --bundle "$CASE/report/bundle-adjudicator.json"
  open "$CASE/evaluation/report.html"
  open "$CASE/report/receipt-keep.html"
  uv run python export_walkthrough.py "$CASE"
)
```

`roleplay.py` runs one live case and prints its directory; `evaluate.py` judges it and writes the
evaluator's Result and its page (`evaluation/report.html`). `--model` is the model the `claude-acp`
provider is asked for, sealed in the pin with the installed Goose version; use one your provider
serves. In the parenthesized block one failure stops the rest, so an earlier case or report is never verified
or opened as this one. `deal_report.py` stamps the store, then seals and verifies the airline's deal
report. Each `deal verify` prints one JSON line whose top-level `"verdict":"VALID"` sits near the end.
After the export, open `walkthrough/index.html`.
(The notes are here, not in the block: a default macOS zsh passes a pasted `#` comment to the command.)

`--task` takes any tau² airline task id from 0 to 49. Task 40 (a passenger name change) has
one confirmed write, so it shows the gate, the act and the span join. A live run differs each
time: the agents are models.

`report/receipt-keep.html` is capsulectl's own report page for the deal (`deal report --html`),
a separate snapshot with its own verifier built in.

`deal_report.py` stamps the store first, because a report rests on a checkpoint that covers the
whole case; the store is made with `--no-witness`, so the stamp is a local checkpoint only and no outside party sees it. Ctrl-C during `roleplay.py` (or a Goose error) stops the case: the turns said so far stay sealed, the case is
marked `stopped` or `error` in its `case.json`, and the next run opens a new case. `evaluate.py`
and `deal_report.py` refuse a case that did not complete unless given `--allow-incomplete`. Goose
keeps each run's two sessions (`<case>-airline`, `<case>-customer`) in its own session store;
`goose session remove` deletes them. Keep the checkout path free of spaces.

## The walkthrough

`walkthrough/index.html` plays one recorded case step by step: the deal store and its window, the deal, each
turn sealed with its span, the confirmation, the check and the act, the checkpoint, the
evaluator's signed Result when the case has one, the two disclosure levels, and both verify results. It reads only
`walkthrough/data.js`, which `export_walkthrough.py` writes from a case directory. The page
checks nothing itself: `capsulectl deal verify` is the check. Keys: Right and Left arrows to step,
Space to play, Home to restart.

## A report over a range of windows

capsulectl has no external clock, so a store made today has one open window. `range_report.py`
instead runs on a fixture store with two ended months and one deal placed in each
(`range/fixture`, copied unchanged from evidencebook#853: `git archive
3d55909f860e166f065ae854eb4cf2ec57627a3a capsulectl/internal/deal/testdata/deal/window-store`;
its `PROVENANCE.md` says how it was made). It follows evidencebook's
`capsulectl/cmd/window_store_cli_test.go` with the binaries installed above only, on a copy of the
store. From `examples/tau2-live`, in a shell with the `export` line above:

```sh
uv run python range_report.py "$(mktemp -d)/range"
```

It runs `deal window chain` over 2026-09 to 2026-10, then for each window and each placed deal a
`book request`, `deal window respond` and `book request --response`, then `book report derive
--chain` and `book report coverage`, and prints the chain and one line per placed deal:

```
chain: 2 windows, 2026-09 to 2026-10
covered: True
   deal/…, placed in window 2026-09, is answered over its whole book, through its checkpoint of 1 records issued 2026-09-14T15:00:00Z, records after the window included
   deal/…, placed in window 2026-10, is answered over its whole book, …
```

`--without-deal-answers` answers the windows only: `derive` refuses, names each deal with no
answer (`deal/… of window 2026-09 has no answer`) and writes no bundle. `tests/e2e_range.py`
checks both. What it does not show:

- The fixture's two deals are synthetic, not tau² cases, and its seeds protect nothing.
- The Evidence Result `derive` signs is written by the script (one claim, `has-records`, citing
  the answers), as evidencebook's test does; no evaluator ran. The requester is a throwaway book
  with fresh keys.
- The checkpoint key that `coverage` trusts is the holder's, read from the fixture's profile. With
  no witness, the windows' continuity is as the holder signed it, and a deal's answer covers its
  whole book, records after its window included.

## What this demo does not do

- **No witness.** The book's checkpoints and a report's `as_of` are the airline's own word. A
  record changed after a checkpoint shows only to someone who already holds that checkpoint;
  with no witness, the airline could sign a different history.
- **VALID is narrow.** It means the bundle's records are the airline's, unaltered and consistent
  at the checkpoint, and the report follows the deal rules. It does not mean the airline handled
  the case well (that is the evaluator's Result), and it does not cover the records outside the
  bundle (above).
- **The records show the gate's order, not its effect.** The policy check comes before the
  perform. Nothing here proves that the tool server's database change matches the perform.
  The gate ties the write to the proposed action by its exact arguments, and the customer's
  "yes" to that proposal only by order (sealed after it). It does not check that the agent read
  the action back; the transcript shows whether it did, and the judge reads that.
- **The customer is a model, not a person, and signs nothing.** Its words are as the airline's
  agent recorded them.
- **The evaluator is not independent.** The demo operator runs it, the airline agent and the
  customer. Its Result shows how the rubric reads this case, not an outside party's judgment.
- **The report's rows are not due yet.** Each row falls due a week after the case opens, so a
  report cut right after the case reads `not_due`, beside the evaluator's Result. The Result is
  cited, not applied to the rows.
- **No range report over the demo's own cases.** The report in "Run it" is about one case, in one
  window. A report over a range of windows needs windows that have ended, so a run on the same
  day has only the open window (`deal window chain` refuses it). "A report over a range of
  windows" below runs that report on a fixture store, not on a tau² case. The demo has not run
  `deal report` on a deal placed in a window that has since closed. A store made by an earlier
  version of this demo (one profile per window) is not converted: delete `state/`.
- **No person's signature.** Every act shows `person_signature: missing`. No format exists
  yet for a person to sign an act (agent-action-capsule#627).
- **Core verify does not run the deal rule.** `capsulectl deal verify --bundle` runs core's checks
  (signatures, record identity, the checkpoint, the disclosures) and the x-deal-v1 report rule;
  that is the check this demo reports. Core `capsulectl verify --bundle` alone does not run
  that rule: at the pinned capsulectl it answers VALID for the generic checks only (signatures, record identity, the checkpoint, the disclosures), with a "Not checked here" note naming
  x-deal-v1; `deal_report.py` keeps its result too.
- **A Result needs a pinned judge.** `evaluate.py` runs the repository's Goose judge
  (`judge/judges/goose_judge.py`, through `goose_judge.py`) pinned to the installed Goose version, the
  `claude-acp` provider and `--model`; the Result names that pin (`docs/skills/goose-judge.md`). The
  judge's session gets no tools and checks that first (one extra call per request). The pack's
  jev-1.13.0 judge (`judge/judges/jev_judge.py`) costs money per case; run it with `--judge-cmd` and
  `--judge-model-id`. `--judge mock` uses that script's mock backend, a hash with no model, and the
  page says the verdicts are placeholders.
- **A case is judged under the rules its offer cites.** A case recorded under another rules digest,
  such as one recorded before the pack's version changed, is refused: it has no evaluator Result here.
- **No counterparty copy.** The customer keeps no signed records of its own.
- **The judge reads untrusted text.** The conversation goes to the judge as data, fenced and
  marked untrusted, but a transcript can still try to steer it. The Result's signature shows
  who signed it, not that the judgment is sound.
- **No collector.** Nothing reads OTel back into books yet. Spans
  carry references only.
- **The airline is fictional.** No real carrier is named. This is not a customer engagement.

## Files

| File | What it does |
|---|---|
| `roleplay.py` | Opens the case's deal and relays the two Goose sessions turn by turn, sealing each turn and tracing it. |
| `airline_mcp.py` | The airline tool server (MCP, stdio): tau²'s tools over the case's database copy, with the policy gate and the tool spans. |
| `records.py` | The airline's windowed deal store and its x-deal-v1 records through capsulectl: offer, admission, intent, agreement, messages, check, perform. |
| `telemetry.py` | OpenTelemetry setup: spans as JSON lines, the capsule reference on a span. |
| `evaluate.py` | The evaluator: the airline pack on the case through `judge/run_case_set.py`, an Evidence Result and its report page in the evaluator's own book, cited by the airline. |
| `deal_report.py` | The airline's sealed deal report, the two bundles, verify, and the deal's own report page (`receipt-keep.html`). |
| `export_walkthrough.py`, `walkthrough/` | The walkthrough's data file and page. |
| `goose_judge.py` | The judge command `evaluate.py` pins: `judge/judges/goose_judge.py`. |
| `sample/task-40-2026-12-23/` | One recorded case from a run of the steps above, laid out as the scripts write it (the Result and bundle under `evaluation/` are copied up from `evaluation/work/`; the other work files are left out): the offer and agreement, the rules the offer cites (`rubric.json`), transcript, tool calls, spans, under `report/` the airline's sealed report, both bundles and their verify results, and under `evaluation/` the evaluator's Evidence Result, judged by a pinned Goose model (`evaluation.json`), its page (`report.html`) and its bundle (`capsulectl verify --bundle` reads `VALID`). `walkthrough/data.js` is exported from it. |
| `../../packs/airline-support-admission/compiled/pack-definition.json` | The demo admission pack: one row, the customer is not deny-listed. Demo only. |
| `tests/` | Unit tests (`uv run --group dev pytest -q tests`). |
