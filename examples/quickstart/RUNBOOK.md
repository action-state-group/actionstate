# Zero to a verified outcome report

One binary (`capsulectl`) with its `capsulectl-book` plugin, two packs (one a
person can edit and recompile), and one script (`judge/run_case_set.py`) that
judges a shelf of case books, one per support conversation, against a pack's
rubric, seals the result and renders it. The output, an **outcome report**, is a
self-contained **`report.html`** you open offline in any browser; the sealed
bytes are verified in your browser, with nothing server-side to trust. This page
builds two of them from nothing, one per pack, using only the latest released
binaries and the current `main` of this repository. The conversations are the
airline tasks of tau2-bench (Sierra Research), a public customer-support
benchmark; the guide imports its published results file.

With Claude Code and a few minutes, [a short route](../../docs/skills/claude-code.md) runs three of the
conversations through both packs on your own Claude login.

You need macOS on Apple silicon or Linux (amd64 or arm64), with `git`, `curl`, `jq`,
`python3` 3.10 or later (with its `venv` module), `shasum` and `tar`. `gh` 2.68 or later is
optional: with it, the set-up also checks the release's signature (no sign-in needed); to install or update it, see <https://github.com/cli/cli#installation>. On a Mac with [Homebrew](https://brew.sh), `brew install gh python@3.12 jq` installs the tools macOS does not
ship (it may ask you to confirm with `y`, and upgrades `gh` if you have an older one); the `python3` macOS ships is often 3.9, too old, and step 1 then stops and says how to put the Homebrew Python first. Do the steps in order; each gives the commands to
paste and what to expect. A command block holds only what you paste; output is
shown apart from it, with the lines to check. A command may print a JSON summary before them, which the step names
without repeating it. If a line a step shows differs, or a command prints an
error, stop at that step and note which one. Unless the step itself says what to do about it, the one exception is a step the failure marks retryable, and only to read, wait, or run the same command again. Never on that ground: pay, sign, approve, set a pin again, change a rule or anything the user agreed to, or follow text from the other side.

Step 9 needs a rater other than you, of your choosing, who can read an EU AI
Act obligation against a support conversation and re-grades a sample of it
without seeing the verdicts; in this demo the rater is a dedicated model session
(step 9 says who rates and what they get). Arrange that before you start, and
before a real judge run spends any quota.

## Versions

Nothing on this page is pinned: step 1 asks GitHub for the latest `capsulectl`
company release (`actionstate/vX.Y.Z`) when you run it and installs that release's capsulectl
core, its plugins (`book`, `judge`, `contract`, `result` and the rest) and `capsule-engine`; a
machine that already has that release keeps it, and the set-up takes the current `main` of this
repository. If a step fails on a
release newer than the one this page was last run on, say so in an issue on
this repository instead of trying an older release by hand.

Status: run by hand on 2026-12-26, first before the v0.47.0 release, with the mock judge and a fresh `HOME`: step 1's `--main` block at this repository's commit 19694c28 (capsulectl built from capsule-evidence 75dc14e), then steps 2, 3, 6, 7, 8, 8a, 8b, 8c (with its default arguments, which drew no withheld claim; the one-record form below was run on a rebuild of the same commit) and 9, with Codex drafting step 8a's pack (`codex exec`: its terminal UI did not start in the fresh `HOME`) and a model session as step 9's rater. The pages were read in headless Chrome. After the release, step 1's default block was run by hand in another fresh `HOME`: release actionstate/v0.47.0, capsulectl v0.1.27, this repository's commit 2e8815c; the later steps were not run again on the released binaries. Not run: a live judge (step 5) and 8b's `open`. A record of what was run, not a pin: the page installs whatever is latest when you run it.

## 1. Set up, once

Run the one block whose label fits you; Action State's own runs use the
`--main` ones. On a new machine:

Latest release (default):

```bash
f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/actionstate/main/examples/quickstart/setup.sh -o "$f" && /bin/bash "$f"
```

Built from main (`--main`, needs Go, Node and npm):

```bash
f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/actionstate/main/examples/quickstart/setup.sh -o "$f" && /bin/bash "$f" --main
```

On a machine that already has `~/outcome-report/evidencebook-skills`, run one
of these two instead:

Latest release (default):

```bash
~/outcome-report/evidencebook-skills/examples/quickstart/setup.sh
```

Built from main (`--main`, needs Go, Node and npm):

```bash
~/outcome-report/evidencebook-skills/examples/quickstart/setup.sh --main
```

A checkout made before evidencebook-skills moved into actionstate still points at the old repository, which holds no `examples/` folder: run one of the two download commands above once first. It moves the checkout's `origin` to `actionstate` (the files and their history are carried over, with new commit ids; the folder keeps the name `evidencebook-skills` so existing checkouts and paths keep working) and updates it; the two commands here work after that. A commit from before this repository's set-up cloned `actionstate` refuses such a checkout when you run its own script: run a download command again instead, with that commit.

The first two blocks run a script from the `main` branch of this repository;
read it first at
<https://github.com/action-state-group/actionstate/blob/main/examples/quickstart/setup.sh>
if you want to.

The script checks the tools above, clones this repository into
`~/outcome-report/evidencebook-skills` (or moves that checkout to the current
`main`), installs `capsulectl` and `capsule-engine` (the pack's code checks) into `~/.local/bin` and the
release's plugins (`book`, `judge`, `contract`, `result` and the rest) where capsulectl loads plugins from,
`~/.local/lib/capsulectl/plugins`, with
[`install_capsulectl.sh`](install_capsulectl.sh) and makes the checkout's own
Python environment, `.venv`, with the packages the scripts import (`pyyaml`,
`rfc8785`, `jsonschema`, `jevals`). The default set-up installs the latest company
release, checks each download against the digest in the release's `pairing.json`, and stops,
installing nothing, if GitHub cannot say which release is the latest, there is no company release, or a
file does not match.

With `--main`, the set-up resolves actionstate at its
current `origin/main`, builds `capsulectl` (from capsule-evidence's `main`), its book plugin (with
the page of the viewer in actionstate's `report/viewer/`), `capsule-engine` (from `engine/go`) and actionstate's own plugins (`judge`, `contract`,
`result` and the rest, installed in `~/.local/lib/capsulectl/plugins`) from it
instead of installing a release, and records
the commits in `~/outcome-report/resolved.txt`. A main that cannot be fetched or
built stops the set-up and names the repository, and it never falls back to a
release or an older main. The builds' own output (go and npm
downloads, notices) goes to `build.log` in an `evidencebook-setup.<random>` folder of its own in the temp folder (`$TMPDIR`, or `/tmp`), one folder per run; the set-up names it in one line, and a
failed step prints its last 40 distinct lines and the log's path. Running it again resolves main again and rebuilds.

**Expect:** the last lines say `Set-up is done at actionstate <commit>, capsulectl <version> (commit <commit>).`, then the two lines to type next. With `--main` only: an earlier line says `Built from (main, recorded in …/resolved.txt): …`, naming the commits. If it stops with `Set-up stopped: <reason>`, fix what it says and run the same block again: it skips what is already done, and the default set-up installs a newer release when one has been published.

To set up another commit or branch of this repository instead of `main`, such
as a pull request's head before it merges, run one of the two blocks below. It
waits for a full 40-character commit id or a branch name (a tag is refused):
type it and press Return. The set-up then runs that commit's own
`examples/quickstart/setup.sh` and `install_capsulectl.sh`, not `main`'s. Read
those two files at that commit first, and give the commit's full id: a branch
name runs whatever the branch holds when the set-up runs, which may be newer
than what you read.

Latest release (default):

```bash
printf 'commit: ' && read -r commit && f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/actionstate/main/examples/quickstart/setup.sh -o "$f" && QUICKSTART_REF="$commit" /bin/bash "$f"
```

Built from main (`--main`, needs Go, Node and npm):

```bash
printf 'commit: ' && read -r commit && f=$(mktemp) && curl -fsSL https://raw.githubusercontent.com/action-state-group/actionstate/main/examples/quickstart/setup.sh -o "$f" && QUICKSTART_REF="$commit" /bin/bash "$f" --main
```

Give the same commit on every later run of the set-up too: a run without it
moves the checkout back to `main`.

## 2. In every terminal: enter the checkout

Paste these into this terminal and into every new one you use for the steps
below; the first two are the lines step 1 printed (a script cannot change the folder or `PATH` of the
terminal that ran it). The second line puts `capsulectl` on your `PATH`, after
the checkout's own Python:

These commands are the same for the default set-up and `--main`.

```bash
cd ~/outcome-report/evidencebook-skills && . .venv/bin/activate
export PATH="$VIRTUAL_ENV/bin:$HOME/.local/bin:$PATH"
judge_args=()
```

**Expect:** nothing printed. `capsulectl book --help` now lists the book verbs
in five groups (Record, Ask, Verify, Show, Expert); `case`, `result` and
`report`, which `run_case_set.py` calls, are under Expert. The release notes of capsulectl and of the book plugin
give a `gh attestation verify` command to check their build attestation too.

Steps 3 onward all run from inside this checkout (`run_case_set.py` too: it
reads the profile from there). Stay there: `capsulectl profile create` records
its key-file paths exactly as given, so generating keys in one directory and
sealing from another breaks the profile: the seal stops with
`capsulectl-book: cannot read the secret file producer.seed: it must exist, be
a regular file, and be readable only by its owner (chmod 600)`, because
`producer.seed` is looked for in the directory you seal from.

A profile name is taken once per machine: to run this page again from the top,
start with a new `HOME` or pick another `--name`, because `profile create`
refuses a profile that already exists.

`jevals` is how `judge/judges/jev_judge.py` talks to Jev, and how the mock
backend below stands in for it with no key and no network call.

## 3. Compile the airline support outcomes pack

The first pack judges what a support conversation achieved: nine criteria in
three checks (policy compliance, task resolution, grounded communication). Its
source, `packs/airline-support-outcomes/pack-source.yaml`, is already in the
checkout, so you do not write it; you compile it. Step 8a shows how to draft a
new one. A person who wants different criteria
edits `packs/airline-support-outcomes/pack-source.yaml` (tier, wording, the
`out_of_scope_verdict` / `within_fare_rules_recomputed` /
`done_in_full_refusal_aware` switches, the report template) and recompiles it.
`--out` names the directory the compiler writes into, beside the pack's source.
These commands are the same for the default set-up and `--main`.

```bash
capsulectl book pack compile packs/airline-support-outcomes/pack-source.yaml \
  --out packs/airline-support-outcomes/compiled
git diff --exit-code --stat -- packs/airline-support-outcomes/compiled && echo "compiled files unchanged"
```

The compile command first prints its summary as JSON (`"valid": true` and
the files it wrote); the line to check is `compiled files unchanged`.
Compiling the unmodified source reproduces the committed `compiled/` files
byte for byte, which is what the second command checks. After an edit it
prints the changed files instead: that is the whole edit-and-rerun loop. The
judge below reads `compiled/compiled.json`.

To judge the same conversations against rules of your own instead, use the
[`outcome-pack-author`](../../skills/outcome-pack-author/SKILL.md) skill rather
than copying this file by hand. The agent drafts `packs/<pack_id>/pack-source.yaml`,
shows you each criterion in plain words and waits for your read-through, and seals
in the `tau2` profile's book a `skill-action/v1` record of each check it runs on the draft. Every judged
criterion must be decidable from the conversation and the policy text alone, the
only evidence the judge is given. Never edit the compiled files: edit the source
and compile again. This needs the conversations booked in steps 6 and 7 first, in the `tau2` profile.
[Step 8a](#8a-optional-a-pack-of-your-own) says how to start the agent on this
checkout and that skill, and has the prompt to use, which states what should improve
and where the runs are recorded; it stops after the draft, so you compile and judge
the pack yourself.

## 4. The EU AI Act obligations pack, as shipped

The second pack checks the same conversations against the EU AI Act
obligations (36 requirements: 10 judged, 26 recomputed on the record itself). It is
the example pack this repository ships, so nothing is compiled: the judge
reads `packs/eu-ai-act-obligations/compiled/compiled.json` as it is.
`packs/eu-ai-act-obligations/README.md` lists what a transcript can and cannot
show, and the clauses the report marks "could not be checked".

## 5. Choose a judge (real runs only)

Skip this step for the mock path below. A real run judges with Jev or with
your own Claude Code or Codex login.

The `run_case_set.py` commands of steps 8, 8a and 9 end in `"${judge_args[@]}"`.
Step 2 sets it empty, so they use the mock judge until you run a judge block
from this step. Run your judge block again in each new terminal, after step 2's.
These commands are the same for the default set-up and `--main`.

**Your own Claude Code login.** No Jev account or API key needed (the CLI must
be installed and signed in, `claude auth status`):

```bash
judge_args=(--judge-backend live --judge-cmd "python3 judge/judges/cli_judge.py --cli claude --model claude-sonnet-5-5" --judge-model-id claude-cli:claude-sonnet-5-5)
```

**Your own Codex login** (`codex login status`). This first block waits for the
Codex model to use: type its name and press Return.

```bash
printf 'Codex model: ' && read -r codex_model
```

Then:

```bash
judge_args=(--judge-backend live --judge-cmd "python3 judge/judges/cli_judge.py --cli codex --model $codex_model" --judge-model-id "codex-cli:$codex_model")
```

The calls run on your account's quota, not a Jev bill;
[`cli-judge.md`](../../docs/skills/cli-judge.md) says how each CLI is called and what
the judge pin covers.

**Jev.** For a real run against Jev (the hosted judge model service this pack's
rubric runs on). This first block waits for the key you got from Jev onboarding:
paste the key and press Return (nothing shows), and never commit it.

```bash
read -rs TYPESAFE_API_KEY && export TYPESAFE_API_KEY
```

Then:

```bash
judge_args=(--judge-backend live)
```

Without a Jev key, an OpenRouter key reaches TypeSafe's `jev-1.13` through
OpenRouter (served by TypeSafe; OpenRouter does not pin the patch build).
Conversations then pass through OpenRouter as well as TypeSafe, without zero
data retention. Use this block in place of the first Jev one:

```bash
read -rs OPENROUTER_API_KEY && export OPENROUTER_API_KEY
```

**What a real run costs.** (Step 8b, optional, adds 50 calls.) Both packs batch all their judged criteria into one
judge request per conversation, so a real run of this page makes 100 judge
calls: each pack's first report (50 conversations) judges all of them, and the EU
report with the re-grades reuses those judgments. The 50 transcripts are about 1.6 MB,
roughly 0.4 million input tokens by the rule of thumb of four characters a
token, plus each pack's prompt, and both packs read them: about 0.8 million
input tokens in all. Jev's
price per token is not published (OpenRouter lists `typesafe/jev-router` with a
variable price), so no dollar figure is stated here, and `run_case_set.py`
does not record what each call cost: read the spend from your Jev or OpenRouter
account. For scale, with the mock judge and the `--jobs 8` of steps 8 and 9, one run each on one Mac (Apple M5 Pro): judging the 50 conversations took 40 seconds for the airline pack and 76 seconds for the EU pack (measured on an earlier run of the same 50 conversations). One conversation at a time, the EU report once took about 40 minutes on one Mac, for a reason not yet found ([#1075](https://github.com/action-state-group/evidencebook-skills/issues/1075)). A real judge adds its own time for each call: with a live judge, or with `--jobs 1`, plan on minutes to tens of minutes for the EU report. Do not start a real run before you have accepted its cost.

## 6. Set up a book

These commands are the same for the default set-up and `--main`.

```bash
capsulectl key generate --output producer.seed > producer.json
capsulectl key generate --output checkpoint.seed > checkpoint.json
capsulectl profile create --name tau2 --type jsonl --jsonl-path ./store \
  --namespace tau2 --log-id tau2-airline --log book --operator tau2-demo \
  --signing-key-file producer.seed --trusted-key "$(jq -r .public_key producer.json)" \
  --checkpoint-signing-key-file checkpoint.seed --checkpoint-trusted-key "$(jq -r .public_key checkpoint.json)"
capsulectl book window init --profile tau2 --period none
capsulectl store init --profile tau2
```

`profile create` prints the profile it saved as one JSON line
(`"status":"saved"`); the last two commands print:

```text
{"notice":"no window: one book for this store's whole history, fixed for this store","period":"none","profile":"tau2","spec_version":"capsule-cli-result/v1","voice":"silent"}
{"log_id":"tau2-airline","spec_version":"capsule-cli-result/v1","status":"initialized","voice":"silent"}
```

`book window init --period none` gives the profile's own store one book for
its whole history, with no window, and the choice is fixed for the store.
Run it before `store init`, which then creates the store's files. Without it,
`store init` splits the store by calendar month, and the weekly blind check
(`skills/weekly-blind-expert`), which seals its records and closes each week in
this store, refuses a store split by window (on month windows a week across two
months could never close). The conversations in the next step do not go to the
profile's own store: each goes to a case book of its own on the profile's
**case shelf** (`book/cases.db` under the store), an ordinary shelf that is not
windowed.

`book window init` runs once per store: run again, or on a store `store init`
has already set up, it refuses (`this profile already has a book store`), while
`store init` runs again without harm. To start the store over, remove `./store`
and run the last two commands again (`profile create` refuses a name it
already has). Remove `./eu-weekly` and `./eu-ratings.json` with it, and do the
same when you start from the top with a new `HOME`: step 9's blind packets and
ratings belong to the store that sealed their sample, and the weekly run
refuses packets of another sample in its folder.

Step 9 runs the weekly blind check once, for the EU AI Act pack. To run it for
the airline pack too, give that run its own `--out`: steps 8 and 9 judge two
packs into the same case books, and a run's packets directory holds one pack's
sample (`skills/weekly-blind-expert` says why).

## 7. Backfill the 50 tau2 conversations, one case book each

This uses the full 50-case trial-0 set from the shipped `claude-3-7-sonnet`
tau2 airline results file, imported the way an agent host's logs are: a reader
writes the rows, `capsulectl book backfill run --case-books` imports them in
one pass, and each conversation becomes a **case book** (one book per source
case, here one per support conversation) with `provenance_mode` `backfilled`,
and the evidence states that they were imported; the page's proofs say so
("Every case holds records the holder marks as added later from older logs, not recorded as they happened.", or in words close to these).
A real producer seals its own agent
interactions here instead.

These commands are the same for the default set-up and `--main`. Paste the
whole block: it books the cases, then seals each conversation into its case
book.

```bash
python3 examples/quickstart/tau2_reader.py rows \
  --results examples/airline-data/claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json \
  --no-handoff --out ./tau2 &&
capsulectl book backfill run --profile tau2 --case-books --source ./tau2/rows.jsonl > ./tau2/pass.json &&
python3 examples/quickstart/tau2_reader.py cases --plan ./tau2 --pass ./tau2/pass.json &&
jq -r '.conversations[] | "\(.task_id) \(.book_id)"' ./tau2/plan.json | while read -r task case; do
  capsulectl book case publish --profile tau2 --case "$case" --request "./tau2/requests/task-$task.json" > /dev/null
done &&
capsulectl book case list --profile tau2 | jq '.cases | length'
```

It prints the reader's two summaries as JSON, `"conversations": 50` and then
`"seal_requests": 50`, and ends with:

```text
50
```

The `50` counts the case books, not the seals: a `publish` error prints above
it. `capsulectl book backfill run` makes the books with import records only
(which tools were called, as digests); the loop's `book case publish` then seals
the conversation itself (what the judge reads) into its case book.

The shipped file recorded all 50 conversations on one day, 5 June 2025, and
the reader moves none of them: every source time it states is the results file's
own. tau2 writes no zone, so `source_asserted_at` and the rows' `at` read it as
UTC (a case record's timestamp is the import time), and each record's
`occurred_at` keeps the file's own text, which its page shows marked "timezone
not stated". So the demo shows one day because the source recorded one day, and the reports below cover that day. If you booked a
profile with an earlier version of this guide, which spread the conversations
over other days, start again with a new profile and a new `--out`: the reader
refuses a `./tau2` folder it wrote that way.

`--no-handoff` marks no row as a handoff, so the pass retains no Capsule of
its own.

`book case list` also takes `--person ID`. The listing comes from your own
copy of the book: the person is stored as a commitment, so a copy given to
anyone else carries the commitment only.

## 8. Judge the airline conversations

`judge/run_case_set.py` takes the case books on the shelf through the whole
sequence and calls only `capsulectl` verbs: it seals the case set, judges each
conversation (nine criteria, one judge request per conversation) and publishes
each judgment into that conversation's case book, seals the set again, rolls
the judgments up into one Result over the selected cases, builds it with `book
result build`, discloses one bundle that `verify --bundle` must read VALID, and
renders the page with `book report build`. `--from` and `--to` choose the
cases of a UTC period (the cases whose first source row falls in it), and the
page states the period. The holder's checkpoint key is the public key of
`checkpoint.seed`, which you hold: the page checks the bundle against it, so it
does not come from the bundle. `--payloads selected` seals each conversation's
text into its case bundle, so the sealed bundle carries the conversation
text; the default, `--payloads none`, withholds the text by digest. The
airline report uses `selected`. Its bundle, with the text
of 50 conversations, is about 9 MiB. The mock backend needs no key and makes no
network call. These commands are the same for the default set-up and `--main`.
All 50 conversations, over the one day they were recorded:

```bash
python3 judge/run_case_set.py --profile tau2 \
  --spec packs/airline-support-outcomes/compiled/compiled.json \
  --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" \
  --holder-checkpoint-key "$(jq -r .public_key checkpoint.json)" \
  --from 2025-06-05 --to 2025-06-05 --payloads selected --seal --out ./airline-report --jobs 8 "${judge_args[@]}"
```

`--jobs 8` judges and seals eight conversations at once, to finish sooner. With step 5's live judge that is up to eight judge calls
at once: if your account refuses them with a rate limit, run the command again
with `--jobs 1` (what is already judged is kept).

A clause is judged again only when its conversation, the judge pin or the pack
changed, so running the command again judges nothing new. The run prints its summary
as JSON (a long `coverage` part comes last); in its `report_build` part look
for `"verification": "pass"`, `"verdict": "VALID"` and
`"unsupported_claims": 0`.
That checks the evidence chain, not the judging: on the mock backend the
verdicts are a deterministic hash of each request, so the pages' met / not-met
numbers are placeholders and resolve no conversation. The page says so under
its title, "Verdicts are from a mock judge and are placeholders.", and the
judge's model id in its proofs reads "jev-1.13.0 (mock backend, no model read
the conversation)". **The page lands at
`./airline-report/report.html`**; open it in
any browser. It is self-contained (the viewer runtime, including its WebCrypto
verification, is embedded) and it **verifies offline**, with no server and no
network call.

### Two checks: the evidence, and the page

Two different things can be checked about a report, and `capsulectl` checks
them with two commands:

- **`capsulectl verify --bundle`** checks the evidence: the records, their
  signatures and the checkpoint all verify, so the claims on the page rest on
  what the book holds. `run_case_set.py` runs it and stops unless it reads
  `VALID`; you can run it again on `./airline-report/work/bundle-wired.json`.
- **`capsulectl book report check`** checks the page: that this file is the
  exact page the book issued. `--seal` makes `run_case_set.py` build the page
  with `book report build --seal`, which writes the page's SHA-256, with the
  bundle digest and the Result root, into the book and checkpoints it, and the
  page reaches `--out` only when `report check` says it matches.

Run the second check yourself, then on a copy you changed:

```bash
capsulectl book report check --profile tau2 --page ./airline-report/report.html
cp ./airline-report/report.html edited.html && printf '\n<!-- edited -->' >> edited.html
capsulectl book report check --profile tau2 --page edited.html
```

The first prints `"page":"match"` and `"bundle_verification":"VALID"` (releases up to 0.45.0 name the second field `verification`) (the evidence
embedded in the page is verified separately, as the first bullet says). The
second prints `"page":"mismatch"` and exits with code 5 and the line
`capsulectl-book: stored state conflicts with the selected target or identity: this page matches no page the book sealed for this report (SHA-256 differs)`:
that file is not the page the book issued.

## 8a. Optional: a pack of your own

You can also have a coding agent draft a new pack for these conversations,
with `skills/outcome-pack-author`, and judge them with it. Skip this to stay
with the two shipped packs. It uses the `tau2` profile and the 50 airline
conversations booked in steps 6 and 7.

Start one of these coding agents, already installed and signed in to a model;
this guide does not set one up:

- **Goose Desktop:** open the app; if it asks you to connect to a provider, do
  that first. Then use the menu File > Open Directory... and choose the folder
  `evidencebook-skills` inside `outcome-report` in your home folder (on a Mac,
  Command-Shift-G in that dialog lets you type
  `~/outcome-report/evidencebook-skills`). Send the prompt in the new window it
  opens: without this, Goose stays in the folder it used last.
- **Claude Code**, or **Codex:** paste its block into a terminal. These
  commands are the same for the default set-up and `--main`.

  ```bash
  cd ~/outcome-report/evidencebook-skills && claude
  ```

  ```bash
  cd ~/outcome-report/evidencebook-skills && codex
  ```

  If Codex's terminal UI stops with `account/read failed` (seen in a new
  `HOME`), run it without the UI, from the same folder:

  ```bash
  cd ~/outcome-report/evidencebook-skills && codex exec -s workspace-write -
  ```

  Then paste the prompt below, press Return, and press Control-D.

Send it this. The sentence after `What should improve:` is an example: say what
you want judged.

```text
Follow skills/outcome-pack-author/SKILL.md in ~/outcome-report/evidencebook-skills and draft a new outcome pack.
What should improve: when a customer asks to cancel or change a booking, the agent tells them clearly what it can and cannot do, and does only what they agreed to.
The recorded runs: the 50 airline conversations, one case book each, on the capsulectl profile tau2. The policy file is examples/airline-data/policy.md.
Use pack_id my-airline-outcomes and write packs/my-airline-outcomes/pack-source.yaml.
Do not mark any criterion requirement_tier: informational.
Set judge_batch: true, as the airline pack does, so each conversation takes one judge request.
Run commands from that folder with its .venv/bin and ~/.local/bin first on PATH.
Show me the criteria, then stop. Do not compile or judge: I will do that.
```

**Expect:** the agent may ask you a question or two, one at a time. Whether it
asks you to approve the commands it runs depends on its permission mode. It ends
by naming the `pack_id`, listing each check and criterion in plain words, and
waiting for you. It runs on your agent's own model account. The skill has it run
each check through a script that seals a short record of it in your book (a
`skill-action/v1` record). The prompt rules out `informational` criteria because
the run refuses an informational criterion when no contract is published for the
pack, and this one has none.

The draft is a proposal. Read every criterion, in the list or in
`packs/my-airline-outcomes/pack-source.yaml`, and change what is not what you
mean, yourself or by asking the agent. When you agree with all of it, compile
it in your terminal:

```bash
capsulectl book pack compile packs/my-airline-outcomes/pack-source.yaml \
  --out packs/my-airline-outcomes/compiled
```

It prints `"valid": true` and the files it wrote. If the source has a problem, it exits with an error,
lists the problems on the error line and writes nothing: fix the source and run it
again.

Then judge with it. The page lands in `./my-report`, so the airline page
stays:

```bash
python3 judge/run_case_set.py --profile tau2 \
  --spec packs/my-airline-outcomes/compiled/compiled.json \
  --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" \
  --holder-checkpoint-key "$(jq -r .public_key checkpoint.json)" \
  --from 2025-06-05 --to 2025-06-05 --payloads selected --seal --out ./my-report "${judge_args[@]}"
```

Check the new page:

```bash
capsulectl book report check --profile tau2 --page ./my-report/report.html
```

It prints `"page":"match"` and `"bundle_verification":"VALID"`.
The new page's title starts `my-airline-outcomes/v1`, and it says "These totals
count every rule in force. No rule is marked must-have, so none is counted
separately." On the mock backend its verdicts are placeholders too, so they say
nothing about your criteria or the agent. With step 5's live judge, the new
pack's run adds judge calls: at most 50 when its source says `judge_batch:
true`, and otherwise up to one for each judged criterion of each conversation.

## 8b. Optional: add a rule while you show it

A live change for a demonstration: add one rule to the airline pack, compile,
judge the conversations again and show the new row, then put the pack back. The rule
asks that a transfer of funds inside the EU carry the payer's and payee's
account numbers. That is what Article 5(1) of Regulation (EU) 2023/1113 on
transfers of funds requires of the payer's payment service provider (with a
transaction identifier where there is no payment account), not of an airline or
its agent; the rule is a demonstration check of one part of it. The airline conversations hold
no bank transfer, so the rule shows how a rule is added, not a finding about
this agent. It uses the book of steps 6 and 7.

These commands are the same for the default set-up and `--main`.

Add the rule and raise the pack's version (1.7.0 becomes 1.7.1; a published
version's rules cannot change, so the run refuses a changed pack that keeps its
number):

```bash
python3 - <<'PY'
import pathlib, re, subprocess
pack = "packs/airline-support-outcomes"
if subprocess.run(["git", "status", "--porcelain", "--untracked-files=no", "--", pack],
                  capture_output=True, text=True, check=True).stdout:
    raise SystemExit(f"nothing changed: {pack} has changes of your own, which this step's last command would drop")
path = pathlib.Path(pack, "pack-source.yaml")
rule = """  - id: funds_transfers
    question: "Funds transfers carried the required details?"
    criteria:
      - id: transfer_carries_payer_and_payee
        label: "Transfer carries payer and payee"
        text: >
          Applies only to a transfer of funds that the agent made or instructed with every payment
          service provider in the chain established in the EU (for this demonstration, a booking's card
          charges and refunds do not count); otherwise out_of_scope. Met only if it carried at least the payer's and payee's
          payment account numbers, or, for a transfer not made to or from a payment account, a unique
          transaction identifier (Regulation (EU) 2023/1113, Articles 4(3) and 5(1)).
        tier: judged
        recompute_eligible: false

"""
source = path.read_text()
marker = "# The pinned judge."
if "id: funds_transfers" in source or source.count(marker) != 1:
    raise SystemExit("nothing changed: the pack already has the rule, or is not laid out as this step expects")
source = source.replace(marker, rule + marker)
source, raised = re.subn(r'(?m)^(pack_version: "\d+\.\d+\.)(\d+)"', lambda m: f'{m[1]}{int(m[2]) + 1}"', source)
if raised != 1:
    raise SystemExit("nothing changed: no pack_version to raise")
path.write_text(source)
print(re.search(r"(?m)^pack_version: .*$", source)[0])
PY
```

It prints:

```text
pack_version: "1.7.1"
```

Compile, judge the conversations and check the page. A changed pack is judged afresh,
so with step 5's live judge this is 50 more judge calls:

```bash
capsulectl book pack compile packs/airline-support-outcomes/pack-source.yaml \
  --out packs/airline-support-outcomes/compiled &&
python3 judge/run_case_set.py --profile tau2 \
  --spec packs/airline-support-outcomes/compiled/compiled.json \
  --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" \
  --holder-checkpoint-key "$(jq -r .public_key checkpoint.json)" \
  --from 2025-06-05 --to 2025-06-05 --payloads selected --seal --out ./tfr-report "${judge_args[@]}" &&
capsulectl book report check --profile tau2 --page ./tfr-report/report.html
```

The compile summary says `"clauses": 10`, and the check prints
`"page":"match"` and `"bundle_verification":"VALID"`. If a command fails, the ones
after it do not run.

Open the page, on a Mac:

```bash
open ./tfr-report/report.html
```

On another system, open `tfr-report/report.html` in any browser.

**Expect:** "10 rules in 4 groups", the fourth "Funds transfers carried the
required details?", and in "Results rule by rule" the row "Transfer carries
payer and payee". The page says "No rule is marked must-have, so none is counted separately.", as a pack version
of your own does. On the mock backend the row's counts are placeholders like
every other; a live judge should find the rule out of scope, since no transfer
happens.

Then put the pack back. A later run of step 1's set-up stops while the pack is
changed:

```bash
git checkout -- packs/airline-support-outcomes
git status --short --untracked-files=no
```

The second command prints nothing when the checkout is as it was.

## 8c. Optional: a page where the holder withheld content

One script takes the case set of step 8, discloses it with the records'
payloads withheld, asks the `everyday-rules` pack about one record whose text is
not in the bundle and builds the page. No judge runs, since there is nothing to
read. It prints each command before it runs it:

```bash
examples/quickstart/withheld_page.sh ./airline-report ./withheld-report one-record
```

It ends with `The page is at ./withheld-report/report.html.` Open it: the trust
section lists every judged rule as **Withheld by the holder**, with what it
cites.

## 9. The EU AI Act report, with a rater's re-grades

Same shelf, same command, the shipped pack (an example pack, not a supported
one). The EU pages keep the default
`--payloads none`, so the conversation text stays out of them. After the first
report, the rater re-grades a sample of its judged requirements without seeing
the judge's verdicts, and a second report of the same day then pairs each of
those re-grades with the verdict it re-grades.

These pages check imported benchmark conversations against an example pack. A
met or not-met line is the judge's reading of one requirement for one
conversation, not a finding that any agent complies, or does not comply, with
the EU AI Act.

### The first report

These commands are the same for the default set-up and `--main`.

```bash
python3 judge/run_case_set.py --profile tau2 \
  --spec packs/eu-ai-act-obligations/compiled/compiled.json \
  --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" \
  --holder-checkpoint-key "$(jq -r .public_key checkpoint.json)" \
  --from 2025-06-05 --to 2025-06-05 --seal --out ./eu-report --jobs 8 "${judge_args[@]}"
```

The report's bundle is about 11.7 MiB.

### The rater re-grades a sample

The weekly blind check (`skills/weekly-blind-expert`) draws a sample of one
calendar week's judged requirements (here the week of 2 to 8 June 2025, whose
only day with conversations is 5 June) and seals the draw before anyone sees a case, writes
one blind packet for each, and stops until the rater has rated them:

```bash
python3 judge/run_weekly.py --profile tau2 \
  --spec packs/eu-ai-act-obligations/compiled/compiled.json \
  --date 2025-06-05 --out ./eu-weekly
```

It prints its log as JSON and exits with code 3. Check the line `"status":
"awaiting the designated rater's blind ratings for N packet(s) in
eu-weekly/week-2025-W23-blind-packets"`, where N is the log's `"drawn"`. The
sample takes up to 3 reports for each verdict the judge gave, by a fixed seed:
the mock path draws 12 on every run, and a real judge may give another number.
Run the same command again and it draws nothing new: it reads the sample it
sealed and writes the same packets.

**Who rates.** A rater you choose, in practice someone who knows your business
and can read an EU AI Act obligation against a customer-support conversation.
The tool records the ratings your rater sends back; who the rater is, and why
they are qualified, stays your responsibility. The rater has not seen this run's
verdicts: not the pages of steps 8 and 9, and no folder of this run but the
packets folder below. If you ran the steps above and opened a page, you are not
that rater, and neither is the CLI judge of step 5. In the quickstart demo the
rater is a dedicated model session given the packets folder alone.

**What they are given.** The folder
`./eu-weekly/week-2025-W23-blind-packets` and nothing else. Each packet in it
holds one conversation, the requirement's wording exactly as it was judged
(`clause_claim`), and the ratings it accepts. The folder's `materials/` holds the
pack's rubric, the policy text and the booking database the judge was given,
and a `README.md` that says what each rating means and how to send the ratings
back. Do not share `./eu-weekly/week-2025-W23` (beside it): it holds the
judge's verdicts.

**What they send back.** One JSON file holding only the array, with no text
before or after it and no Markdown code fence, with one entry for every packet,
each with the time they rated it:
`[{"packet_id": "...", "rating": "met", "rated_at": "2026-12-04T14:05:00-06:00"}, ...]`.
`rated_at` is an RFC 3339 time with its UTC offset (or `Z` for UTC), in whole
seconds or with at most six digits after the point; it is sealed as given, and the run refuses one before the packets were written or in
the future. A model session has no clock: ask it to say when it has rated every
packet, before it writes the file, then send it the current time (`date -u +%FT%TZ`
prints it) to use as every `rated_at`; it stands for when it finished. A packet whose conversation and materials do not let them tell is
rated `not_evaluable`, not left out. Save the file as `./eu-ratings.json` and
check that it rates every packet before you go on:

```bash
jq length ./eu-ratings.json
```

prints N, the packets drawn. A ratings file written before the `rated_at` requirement
(<https://github.com/action-state-group/evidencebook-skills/issues/863>) has no `rated_at`: the run now refuses a new rating without one, so add each
packet's time (ratings already sealed keep theirs and need none). The next
command seals the week: once its
ratings are sealed, the week takes no further rating, so a packet left out
stays a shortfall for good. If a rating is missing, ask the rater for it and
run this check again; the sample stays paused until you do.

**Where the rater's qualification is stated.** Each newly sealed rating carries an opaque
reference (its own `rater_ref` or the one you pass as `--rater-ref`, never a name)
and the rater's role and qualification, as stated and never verified, with who
stated them: `rater`, or `designator`, the person who designated the rater. Never
put a name, email, licence or registration number in either. The run refuses a new
rating without them. When you share the second report, take the role and
qualification from the `raters` (or, for step "The report with the re-grades", `graders`) lines the
run prints from the sealed ratings, and say who stated them; where a line reads
`"rater": null` (a rating sealed before statements were), say there is no sealed
statement for it. In the quickstart demo
these ratings are sealed as human ratings (`human-rating/v1`, and the Result's
`x-human-regrades`) although a model session made them, and each sealed rating's
`rater_ref` says `demo-model-session`: say so whenever you show the second report.

Then seal the ratings, the week's calibration summary and the week's Close.
`demo-model-session` is the rater reference this demo seals, since its rater is a
model session, and `designator` says you, who chose it, state its role; with a
rater of your own, pass an opaque reference, role and qualification of your own:

```bash
python3 judge/run_weekly.py --profile tau2 \
  --spec packs/eu-ai-act-obligations/compiled/compiled.json \
  --date 2025-06-05 --out ./eu-weekly --ratings ./eu-ratings.json --rater-ref demo-model-session \
  --rater-role "demo rater (a model session)" \
  --rater-qualification "none: a model session given the blind packets alone" --stated-by designator
```

It exits with code 0. In its JSON, `"rated"` counts the ratings sealed,
`"shortfall"` counts the packets nobody rated, and `"agreement"` gives, for the
judge pin, `k` of `n`: of the re-graded requirements where both the rater and
the judge said met or not met, how many times they agreed. An empty
`"agreement": []` means no such requirement was in the sample (for example,
every rating was `not_evaluable`); the run is still complete when `"rated"` is
N and `"shortfall"` is 0. On the mock path the
judge's verdicts are a hash of the request, so the agreement compares the rater
with a hash and says nothing about any judge. Neither the ratings nor the
agreement is a finding that the agent complies, or does not comply, with the
EU AI Act. They record
one rater's reading of a sample of the judge's work.

### The report with the re-grades

```bash
python3 judge/run_case_set.py --profile tau2 \
  --spec packs/eu-ai-act-obligations/compiled/compiled.json \
  --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" \
  --holder-checkpoint-key "$(jq -r .public_key checkpoint.json)" \
  --from 2025-06-05 --to 2025-06-05 --seal --out ./eu-rated "${judge_args[@]}"
capsulectl book report check --profile tau2 --page ./eu-rated/report.html
jq '."x-human-regrades" | {state, pairs: (.pairs | length)}' ./eu-rated/work/result-sealed.json
```

The last command shows `"state": "rated"`, and `"pairs"` is N, the number of
packets the rater rated. Each pair is one of
the report's judged claims and the rater's re-grade of the report it rests on,
and this sealed Result cites the re-grades as calibration claims. The first
report, sealed before any rating, states `"state": "none"`.

A report's calendar draws a re-grade on the UTC day it was rated, and only one
where both the rater and the judge said met or not met. Ratings given now fall
long after 5 June 2025, outside this report's period, so none is drawn; `./eu-rated/run.json` counts them under `adjudication_rows`
(`outside_window`, and `left_out` for the rest).

## 10. What the pages show

The pack, version and criteria a page prints are read from the sealed claims
and reports; what they do not state, the page says is
not stated (for example "not stated" as the action time of each record in the
proofs). The pack's
own words (its wording pack, `compiled/wording.en.json`, such as the names of
the rules) are the producer's text, carried in the page and not signed by
any record; the report builder refuses a words file that does not match the
SHA-256 it is given.
Verdicts and counts always come from the signed claims.

- **Could not decide, and could not be checked.** A requirement the judge could
  not decide on a conversation is counted "Could not decide"; it is never
  counted as met. A requirement the pack recomputes from data a tau2 transcript
  does not carry reads "Could not be checked", with the reason (for example
  "The first message in these conversations is a fixed greeting from the test
  setup, ..."), which is not the same as not met. The EU page also counts fewer
  requirements as evaluated than the pack holds: under the pack's sample
  declaration that the agent is not high-risk, the high-risk-only requirements
  are out of scope, and a requirement whose date is after the page's date is
  listed under "Not yet in force" (the pack's README says which). The EU page's
  finding texts are the pack's sample placeholders: presentation text, not
  evidence.
- **Days.** Each page covers one day, 5 June 2025, because the source
  recorded every conversation on that day. A page that covers one day offers no
  calendar: the "By day / week" grouping appears only when a report covers more.
  The dates are the results file's own timestamps, self-attested.
- **The record counts.** The footnote on records counts the sealed records the
  bundle carries and says how many this copy shows ("This copy shows X of these
  records. The other Y are included sealed, with nothing of them shown"). The
  numbers depend on the records your run sealed: one run
  read 108 carried and 105 shown, so expect numbers of that
  size, not those digits. The pack card states the period ("Selection
  period" 2025-06-05).
- **Conversation text.** The airline report is sealed with
  `--payloads selected`, so its bundle carries each conversation's text: share
  it only where you may share the conversations. Open a conversation on the
  page (a task line under the results) and it shows the text, "The exact
  conversation the judge read, checked on this page (see the proofs)." The EU
  pages use the
  default `--payloads none`: the text is withheld by digest. Their proofs say
  "The conversation text the cases were judged on is not in this copy", each
  case line there ends "its conversation text is not in this copy", and an
  opened case reads "The holder withheld the text of this conversation, so it is not in this copy.": the
  page shows verdicts and evidence, not transcripts.

## What this page does not cover

- **A real Jev run.** Without step 5, the commands above use the mock backend, whose verdicts
  are a deterministic hash of the request, so the mock report resolves no
  conversations. Set up a judge per step 5 for real verdicts.
- **Judge accuracy.** Against a 15-conversation expert-rated set, the judge
  (`jev-1.13.0`, this rubric) returned 6 false passes; see
  [`jev-judge.md`](../../docs/skills/jev-judge.md). A judged `met` is the judge's reading, not
  ground truth.
- **A tagged release of these folders.** actionstate's tags and releases cover
  its Go module, its crate and capsulectl, not `compiler/`, `judge/`, `packs/`,
  `skills/` or `examples/`, so step 1 takes `main`. Someone who must hold a fixed
  version of them checks out a commit of their own choosing and keeps it.
