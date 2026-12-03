# Outcome pack demo

One reproduction of the `outcome-pack-author` workflow. The source is recorded agent interactions in
**case books** (each a CLL, Capsule Ledger Log, of its own), read through the Capsule CLI. A plain
dataset (tau2) is first **backfilled** into a local **JSONL** store, one case book per conversation. An
agent then drafts one editable `pack-source.yaml` from a value proposition, `scripts/pack_compile.py` and
`scripts/evidence_contract.py` compile it, and `scripts/run_case_set.py` judges the case books and reports
them as one Result.

## Prerequisites

The shell blocks in this file carry no `#` comment, so pasting one into a stock macOS zsh (where
`interactive_comments` is off) prints no `command not found: #`; what a block does is said in the prose around it.
`tests/test_demo_md.py` fails on any comment in a shell block.

```sh
EC=~/GitHub/evidencebook-skills
bash "$EC/demo/quickstart/install_capsulectl.sh" </dev/null && export PATH=~/.local/bin:$PATH
capsulectl --version
```

`EC` is this repo. The script installs capsulectl and its capsulectl-book plugin from the latest release both
capsule-cli and evidencebook have published (it needs `gh` signed in), and stops, installing nothing, if GitHub
cannot say which release or a checksum fails.

- The scripts need Python packages (pyyaml, rfc8785, jevals), and B2 already needs rfc8785, so
  install them first, in one terminal that stays open for B1 on:

  ```sh
  EC=~/GitHub/evidencebook-skills
  VENV=~/.local/share/evaluation-runs/venv
  mkdir -p "$VENV" && python3 -m venv "$VENV" && grep -v '^capsule-engine' "$EC/requirements.txt" | "$VENV/bin/pip" install -q -r /dev/stdin
  export PATH="$VENV/bin:$PATH"
  ```

  `EC` is this repo. `VENV` sits outside B1's `$DEMO`, which must not exist yet.

  (The `capsule-engine` line of `requirements.txt` is the tests' optional extra and is left out: its pinned
  commit asks `capsule-emit` for an extra, `ledger-io`, that `capsule-emit` no longer has, which made pip warn.)

- Claude Code, for B3's first step, with the skill installed where Claude Code finds user skills:
  `mkdir -p ~/.claude/skills && ln -s "$EC/skills/outcome-pack-author" ~/.claude/skills/outcome-pack-author`.
- No database server — the JSONL store is a local folder. tau2 dataset at
  `~/GitHub/tau2-bench/data/tau2/domains/…` and the shipped benchmark runs at
  `~/GitHub/tau2-bench/data/tau2/results/final/…` (plain-tracked JSON; the airline
  results file used here is ~10 MB and its `domains/airline/` scenarios are needed
  by the judge, so a full clone is simplest, not a sparse `domains/` one).

---

## Demo B — tau2 (import into a local JSONL CLL, then evaluate)

tau2 supplies the dataset (customer-service task scenarios and gold criteria) and
its own recorded benchmark runs under `data/tau2/results/final/`. The criteria are drafted by the
agent from the value proposition. Value proposition used here: **customer experience** — *"give the
customer a clear, empathetic service experience that fully resolves their request
in one interaction with minimal effort."*

This demo uses the tau2 **airline** domain. Logical pipeline: **backfill → author →
compile → judge**. B1–B2 create the store and load the interactions, one case book each, that the
**judge** (B3) reads. The authoring step (B3's first) comes after B2: the skill reads one
recorded case for its shape before it drafts. B1
and B2 are verified/reproducible against the shipped airline results; the B3
authoring step is presenter-driven.

### B1. Create a local store (a JSONL profile)

```sh
DEMO=~/.local/share/evaluation-runs/tau2-airline-eval
(
set -euo pipefail
umask 077
capsulectl plugin ls | jq -e '.plugins[] | select(.name == "book")' >/dev/null \
  || { echo "Stop: the capsulectl-book plugin is not installed (Prerequisites)"; exit 1; }
PROFILE="${XDG_CONFIG_HOME:-$HOME/.config}/capsule/profiles/airlinedemo.yaml"
[ ! -e "$DEMO" ] || { echo "Stop: $DEMO exists. To start over, delete it and $PROFILE yourself"; exit 1; }
[ ! -e "$PROFILE" ] || { echo "Stop: the profile airlinedemo exists. To start over, delete $PROFILE yourself"; exit 1; }
mkdir -p "$DEMO/keys"
capsulectl key generate --output "$DEMO/keys/airline.ed25519" > "$DEMO/keys/airline.json"
CKEY="$DEMO/keys/airline-checkpoint.ed25519"
capsulectl key generate --output "$CKEY" > "$DEMO/keys/airline-checkpoint.json"

capsulectl profile create --name airlinedemo --type jsonl --jsonl-path "$DEMO/store" \
  --namespace tau2 --log-id tau2-airline-20260910 --log book --operator tau2-demo \
  --signing-key-file "$DEMO/keys/airline.ed25519" --trusted-key "$(jq -r .public_key "$DEMO/keys/airline.json")" \
  --checkpoint-signing-key-file "$CKEY" --checkpoint-trusted-key "$(jq -r .public_key "$DEMO/keys/airline-checkpoint.json")"
capsulectl store init --profile airlinedemo

cat "$PROFILE"
)
```

What the block does:

- It runs in a subshell that stops at the first failure, so a missing plugin or a failed step is not passed
  over, and `umask 077` makes the new key and config files owner-only.
- It deletes nothing: `store init` and `profile create` are not idempotent, so it stops when `$DEMO` or the
  `airlinedemo` profile already exists, and names the path to delete to start over.
- It generates the producer signing key (the CLI writes the seed file 0600 and its public key to
  `$DEMO/keys/airline.json`) and a second key, distinct from the producer key, that the book signs its
  checkpoints with (public key in `$DEMO/keys/airline-checkpoint.json`; B3 reads it).
- `store init` generates and pins `store_id` into the profile. The profile's case shelf takes B2's case books,
  and its own log takes B3's Result and checkpoints.
- The last line prints what the profile stored, which is safe to print: name, type, `log_id`, `namespace`,
  `connection.database` (the store folder), `signing.file` (the path to the 0600 seed, not the secret),
  `trusted_keys` (the producer public key) and `checkpoint.*` (the checkpoint key; the witness endpoint is
  added in C2). The file also carries connection fields a JSONL store does not use (a port, `tls`,
  credentials); they are the profile format's defaults and stay unused.

The JSONL store keeps the artifacts, the profile's own log and every case book (where the
import records go) in one folder. The profile holds
only identity, the store path, and key-file **paths** plus trusted **public** keys —
the ed25519 seed stays in its own `0600` file, never in the profile.

### B2. Import tau2 interactions as backfilled Capsules, one case book each

The import reads **only shipped tau2 results**: no agent run, no user simulator,
**no model/LLM API key**, and nothing synthesized. tau2-bench is a runnable
benchmark and ships its recorded runs under `data/tau2/results/final/*.json`;
each file holds `simulations[]` for every `(task_id, trial)`, with the real agent
+ user-simulator transcript. It goes in the way an agent host's own logs do
(`docs/quickstart.md`), each conversation a support ticket with a book of its own:
`demo/quickstart/tau2_reader.py rows` writes the `backfill-source-record/v0` rows,
one case per task (its trial-0 run) with its book id (the Capsule's ActionID) and
its person (the task's own user id); `capsulectl book backfill run --case-books`
imports them in one pass, each case into its own case book with its own import
record (its window and any gap); `tau2_reader.py cases --pass` writes one
`capsule-seal-request/v1` per task as `task-<id>.json`, each carrying
`provenance_mode` `backfilled` with the host's `source_asserted_at` and its own
book's `import_batch` and `imported_at`; and `capsulectl book case publish`
seals each into its ticket's book. The bound `payload` carries the real
`agent_interaction` (transcript + tool calls, with each call's `requestor`
attribution), a `case` block, and `provenance`. Domain is read from the results
file; the Capsule's operator/developer are fixed labels.

Every tau2 run was recorded on one day, so the reader moves each of the fifty by whole
days onto last month, a month that has ended: 0 to 3 a day, the same days for the same
seed, clock time kept. These dates are not when the runs happened. Each conversation's
bound payload says so: `provenance.replay` reads, for example, "Replay schedule:
originally recorded 2025-06-05, moved 514 days onto 2026-11-01, clock time kept. The
date is the replay schedule's, not when the run happened.", and
`provenance.original_recorded_at` keeps the original time.

```sh
TAU2=~/GitHub/tau2-bench
EC=~/GitHub/evidencebook-skills
RES="$TAU2/data/tau2/results/final/claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json"
MONTH=$(python3 -c 'import datetime as d; print((d.datetime.now(d.timezone.utc).date().replace(day=1) - d.timedelta(days=1)).strftime("%Y-%m"))')
(
set -euo pipefail
python3 "$EC/demo/quickstart/tau2_reader.py" rows --results "$RES" --no-handoff --spread-month "$MONTH" --seed 1 --out "$DEMO/tau2"
capsulectl book backfill run --profile airlinedemo --case-books --source "$DEMO/tau2/rows.jsonl" > "$DEMO/tau2/pass.json"
python3 "$EC/demo/quickstart/tau2_reader.py" cases --plan "$DEMO/tau2" --pass "$DEMO/tau2/pass.json"
mkdir -p "$DEMO/tau2/published"
jq -r '.conversations[] | "\(.task_id) \(.book_id)"' "$DEMO/tau2/plan.json" | while read -r task book; do
  capsulectl book case publish --profile airlinedemo --case "$book" --request "$DEMO/tau2/requests/task-$task.json" \
    > "$DEMO/tau2/published/task-$task.json" || { echo "Stop: $book was not published"; exit 1; }
done
capsulectl book case list --profile airlinedemo | jq '.cases | length'
capsulectl book case list --profile airlinedemo --person sophia_silva_7557 | jq -c '.cases[].case'
)
```

`TAU2` is the cloned tau2-bench repo and `EC` is this repo. Everything in the parentheses stops at the first
failure, so a conversation that was not published stops the block before it counts the shelf. The airline file imports **50 tasks** into
**50 case books**: the first count prints `50`, and `sophia_silva_7557` has five of them. Each case book
holds its import record, its index root and the conversation's Capsule. A Capsule's ID is content-addressed
(JCS over the metadata and payload digest), and its metadata carries its book's `import_batch` and
`imported_at`, so the IDs belong to this import: another import makes other IDs for the same simulations.
Select a case by its book id (`urn:tau2:airline:task-<id>:trial-0`), not by a position in a listing;
`$DEMO/tau2/published/task-<id>.json` keeps the id of the Capsule each publish sealed.
`payload` is bound (`agent_input_digest`) and therefore authenticated. The judge reads the conversation and
`airline-data/policy.md`; it is not given the task's declared `user_scenario.instructions` or tau2's own
`reward_info`, and neither (the benchmark's score, which the pack does not consume) is placed in the bound
payload.

### B3. Author, compile and judge the pack

Step 1 is presenter-driven: it runs inside **Claude Code** with the `outcome-pack-author`
skill (agent host + model access), in a **fresh** context. You lead with the value
proposition; the skill derives what it can, asks one focused question at a time for what it
cannot infer (where the runs are recorded: the case books of the profile `airlinedemo`), writes
`packs/<pack_id>/pack-source.yaml`, naming the pack from the value proposition (it prints the
`pack_id`, which is also the folder name under `packs/`), and shows its criteria in plain words for you to read and edit. Start Claude Code in
`$EC`, in a fresh context, and type: *Use the outcome-pack-author skill. Value proposition: ...
The runs are already in case books on the profile `airlinedemo`.* The draft carries
`counterparty: SAMPLE-PLACEHOLDER-no-counterparty`: the pack has no counterparty and `capsulectl close`
requires the field today, so it is a marked placeholder, not a party. The value proposition used here: *"Give the customer a clear,
empathetic service experience that fully resolves their request in a single interaction
with minimal effort."* The judge sees each case's conversation and the airline policy
(`airline-data/policy.md`), so the criteria ask only what those can decide;
it is not given the task's declared scenario, and tau2's own `reward_info` is not used.

Then check the source, compile it and judge the 50 cases. `PACK` is the `pack_id` the skill printed; type it into the block, since a guess from file times could pick another pack:

```sh
cd "$EC"
ls -t packs/*/pack-source.yaml | head -3
PACK=
(
set -euo pipefail
: "${PACK:?set PACK to the pack_id the skill printed}"
[ -f "packs/$PACK/pack-source.yaml" ] || { echo "no packs/$PACK/pack-source.yaml (run from $EC)"; exit 1; }
[ ! -e "$DEMO/run" ] || { echo "Stop: $DEMO/run exists; delete it yourself to judge again"; exit 1; }
python3 "$EC/scripts/pack_compile.py" validate "packs/$PACK/pack-source.yaml"
python3 "$EC/scripts/pack_compile.py" compile "packs/$PACK/pack-source.yaml" --out "packs/$PACK/compiled"
python3 "$EC/scripts/evidence_contract.py" compile "packs/$PACK/pack-source.yaml" > "$DEMO/evidence-contract.json"
python3 "$EC/scripts/run_case_set.py" --profile airlinedemo --spec "packs/$PACK/compiled/compiled.json" \
    --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" \
    --holder-checkpoint-key "$(jq -r .public_key "$DEMO/keys/airline-checkpoint.json")" \
    --out "$DEMO/run" --seal --capsulectl capsulectl > "$DEMO/run.json"
jq -c '{cases, judge_backend, report_build: .report_build | {verdict, verification, page}}' "$DEMO/run.json"
)
```

`ls -t` lists the newest pack sources: the skill printed the pack it wrote, normally the first line. Type that
`pack_id` after `PACK=` and paste the rest. Everything in the parentheses stops at the first failure.

Run these from `$EC` (the pack folder is under it). `run_case_set.py` judges every case book on the shelf,
publishes each judgment into its own case book, and reports them all as one Result: it seals the case books
into one set, builds the Result over them, cuts a checkpoint, discloses one bundle and, with `--seal`, hands
over `$DEMO/run/report.html` only once `capsulectl book report check` says it is the page the book sealed.
The last line prints `{"cases":50,"judge_backend":"mock","report_build":{"verdict":"VALID","verification":"pass","page":"written"}}`.

`validate` prints `{"valid": true, "issues": []}` or every issue; a failing source stops
here. `evidence_contract.py compile` writes the pack's evidence contract, which conversation facts each
criterion reads, to `$DEMO/evidence-contract.json` instead of the screen. `run_case_set.py` runs the mock judge unless `--judge-backend live` is passed, which spends
money on the pinned judge; a mock verdict is a hash, not a judgment. To change a
criterion, edit `pack-source.yaml`, delete `$DEMO/run` and run the block again: the judge pin covers the
source's digest, so the new rubric's judgments are told apart from the old ones, and a case is judged
again only under a pin or pack digest it has no judgment for.

The retired agent-run evaluation bundles (`case-evaluation/v1`, `evaluation-summary/v1`)
are named in [`docs/retired-evaluation-records.md`](../docs/retired-evaluation-records.md).

---

## Checkpointing and witnessing the CLL

`publish`/`cll append` only append entries — they do not witness or checkpoint.
Anchoring the log is a separate, explicit `cll checkpoint` step. The log checkpointed here is the profile's
own log, which holds what B3 sealed there: the case set, each case's case_bundle, the Result, its disclosure
and the page seal. (B2's imports and conversations are in the case books, which B3's case set commits to.)
The sizes quoted from C2 on are from an earlier run of this demo on a SQLite CLL (MMR size 97); the same steps
here give the sizes C1 prints. This applies to any CLL (JSONL `airlinedemo` here, or the MySQL
`investigations` profile).

### C1. Local checkpoint (offline, no witness)

A checkpoint needs a *checkpoint* signing key (distinct from the producer signing
key), and that key must be trusted. B1 gave the profile one; for another profile,
generate it and add it with `capsulectl profile update --profile NAME
--checkpoint-signing-key-file KEY --checkpoint-trusted-key PUBLIC`.

```sh
CP=$(capsulectl cll checkpoint create --profile airlinedemo); echo "$CP"
```

After B3 it prints `{"checkpoint":216,"indexed_sequence":111,"log_id":"tau2-airline-20260910/2026-12","statement":"<base64 COSE>", ...}`
(the sizes depend on what B3 sealed). The checkpoint is the MMR size (2*n - popcount(n)) over the log's leaves,
not the entry count. `log_id` names the month window: `store init` split the profile's log by month. B3
already cut a checkpoint at this size, so this `create` returns it again.

With no endpoint configured, `create` is fully local: it builds and COSE-signs the
checkpoint over the current MMR and stores it; no network, no witness. Verify it
offline (optionally with a Capsule inclusion proof):

```sh
STMT=$(echo "$CP" | python3 -c "import sys,json;print(json.load(sys.stdin)['statement'])")
mkdir -p "$DEMO/run"
python3 -c "import json,sys;open(sys.argv[1],'w').write(json.dumps({'checkpoint':sys.argv[2]}))" "$DEMO/run/proof.json" "$STMT"
BOOK=$(capsulectl plugin ls | jq -r '.plugins[] | select(.name == "book") | .path')
"$BOOK" cll verify --profile airlinedemo --proof "$DEMO/run/proof.json"
```

`$STMT` reuses the `create` above, and `$DEMO/run` is owner-only (umask 077), which avoids a shared `/tmp`
symlink target. The verify runs in the book plugin itself, which `capsulectl plugin ls` locates. `capsulectl cll verify`
refuses this checkpoint today: it exits 5 with "stored state conflicts with the selected target or identity",
because the checkpoint names the profile's month window (`tau2-airline-20260910/2026-12`) and the core
command does not ask the book plugin about its window logs (capsule-cli#709). The plugin's own verb runs the
same checks. The check answers:

```text
checkpoint_signature_and_trust=passed, embedded_consistency=passed
log_id=passed (declared by the backend), checkpoint_log_id=tau2-airline-20260910/2026-12
inclusion=not_performed (exit 3, partial) unless the proof includes capsule_id + path
capsulectl-book: verification incomplete or required originals unavailable
```

The last line, `capsulectl-book: verification incomplete or required originals unavailable`, is the CLI's one
fixed line for exit 3 (partial). Here it means only that the proof carries no Capsule, so inclusion is not
checked, and `cll verify` never checks a witness receipt; nothing is missing from the case books or the log.

### C2. Configure the Action State Group witness endpoint

The operator's witness is `capsule-anchor` at
`https://witness.agentactioncapsule.org`; its `/checkpoints` route is public and
unauthenticated for a non-enrolled `log_id` (no token). Resolve its authority key
and add the endpoint + key to the profile:

```sh
curl -s https://witness.agentactioncapsule.org/anchor/authority-pubkey

capsulectl profile update --profile airlinedemo \
  --checkpoint-endpoint https://witness.agentactioncapsule.org \
  --checkpoint-public-key 39bb654c9dc0afe1c0edef0deffaa69099b8518836c9ba26e0491535840f96b5
```

The first command resolves the witness authority public key; do not trust a hardcoded copy blindly. It prints
`{"pubkey_hex":"39bb654c9dc0afe1c0edef0deffaa69099b8518836c9ba26e0491535840f96b5","key_id":"19a9ab3e02fad55c"}`,
and the same key is at `/.well-known/did.json` as `publicKeyJwk.x` (base64url)
`ObtlTJ3Ar-HA7e8N7_qmkJm4UYg2ybom4EkVNYQPlrU`.

The pinned authority public key is
`39bb654c9dc0afe1c0edef0deffaa69099b8518836c9ba26e0491535840f96b5` (`key_id`
`19a9ab3e02fad55c`); re-resolve from `/anchor/authority-pubkey` or
`/.well-known/did.json` if it rotates. For an *enrolled* production log, e.g.
`investigations`, set the same checkpoint endpoint and public-key fields here with your
enrolled witness key (alongside the checkpoint signing/trusted keys from C1).

### C3. Publish the checkpoint to the witness and check status

With the endpoint configured (C2), a `create` records its checkpoint as due for the
witness, also at a size B3 and C1 already created offline: the book keeps one delivery per
witness and size. So no new entry is needed; deliver by MMR size:

```sh
CP=$(capsulectl cll checkpoint create --profile airlinedemo)
SIZE=$(echo "$CP" | python3 -c "import sys,json;print(json.load(sys.stdin)['checkpoint'])")
STMT=$(echo "$CP" | python3 -c "import sys,json;print(json.load(sys.stdin)['statement'])")
capsulectl cll checkpoint publish --profile airlinedemo --checkpoint "$SIZE"
capsulectl cll checkpoint status  --profile airlinedemo --checkpoint "$SIZE"
```

`$STMT` is reused in C4. `status` answers
`{"state":"verified","receipt":{...}}` (`pending` or `failed` otherwise).

`--checkpoint` is the MMR size (not the entry count). On `publish` the witness
verifies the checkpoint's COSE signature against its embedded `key_id`, grades it
`mmr-verified` (it understands the CLL MMR scheme), timestamps + countersigns, and
returns a receipt; the CLI verifies that receipt against the witness authority key
from C2 and stores it. `status` re-verifies the STORED receipt locally and makes no
network call. Note: `publish` appends to the live, append-only public transparency
log.

**Not yet executed for `tau2-airline-20260910`.** Only the offline checkpoint (C1,
MMR 97) has been run for the airline log; C2–C5 here are the procedure. `publish`
would append this log's checkpoint to the **live** public witness — a permanent
record — so run it only when you mean to. (The retail `tau2-retail-20260909` log was
delivered live and returned `state=verified`, countersigned at witness
`tree_size=1063`; git history holds that pinned run.)

### C4. Fetch the witness record; re-verify the local checkpoint offline

The witness anchors the **checkpoint (the log's MMR root)**, not individual
Capsules. The witness *receipt* was already cryptographically verified against the
authority key during `publish`/`status` (C3). Here you fetch the witness's public
record of the checkpoint and independently re-verify the **local** checkpoint
statement offline (this step checks the local checkpoint's signature/trust/
consistency; the public read carries no receipt):

```sh
LOG=$(echo "$CP" | python3 -c "import sys,json;print(json.load(sys.stdin)['log_id'])")
curl -s "https://witness.agentactioncapsule.org/checkpoints/$LOG"

mkdir -p "$DEMO/run"
python3 -c "import json,sys;open(sys.argv[1],'w').write(json.dumps({'checkpoint':sys.argv[2]}))" "$DEMO/run/proof.json" "$STMT"
BOOK=$(capsulectl plugin ls | jq -r '.plugins[] | select(.name == "book") | .path')
"$BOOK" cll verify --profile airlinedemo --proof "$DEMO/run/proof.json"
```

`LOG` is the log C3's checkpoint names, the profile's month window (C1), which is the log id the witness
records it under. The verify runs in the book plugin, as in C1 (capsule-cli#709).

The `curl` is the witness's public read of this log, once C3's publish has run (before, it answers 404,
"never been witnessed"). An unsigned read like this one shows only whether the witness saw two different
roots at one size:

```text
{"log_id":"<LOG>","equivocations":[]}
```

The size, root and receipt are not public: they come back only to a read signed with the log's own key. The
verified receipt is what C3's `capsulectl cll checkpoint status` printed.

The second half verifies the checkpoint offline against the trusted checkpoint key (no network), reusing `$STMT`
captured from the single C3 `create` (do not create again at this size). It answers:

```text
checkpoint_signature_and_trust=passed, embedded_consistency=passed, log_id=passed (declared by the backend)
inclusion=not_performed (exit 3, partial): this CLI build has no per-Capsule
audit-path emitter, so a single Capsule's inclusion against the checkpointed
root is not proven here; the checkpoint (hence the whole MMR) is.
capsulectl-book: verification incomplete or required originals unavailable
```

The last line is C1's exit-3 line: nothing is missing.

The root a signed read returns is the bagged MMR root; the local checkpoint `statement` carries
the raw peaks and the consistency proof from the previous size (which `embedded_consistency` checks).
The `GET /v1/inclusion/{capsule_id}` route is for statements registered directly to
the transparency log, not for CLL-checkpoint capsules, so it returns `not found` for
an `airlinedemo` Capsule id.

### C5. Query the witness endpoint directly

```sh
curl -s https://witness.agentactioncapsule.org/health
curl -s https://witness.agentactioncapsule.org/.well-known/did.json
```

The first prints `{"ok":true,"key_id":...,"tree_size":...,"latest_root_hash":...}`, the second the authority
Ed25519 key (JWK). Interactive API docs: https://witness.agentactioncapsule.org/docs

Network vs local: `create` (C1) and `status` (C3) are local — only `publish` (C3)
and the curls (C4/C5) contact the witness. `status`/`publish` both require the
endpoint configured (they derive the service id from it) and error with "checkpoint
service not configured" if it is unset, but only `publish` sends bytes over the
network.

Executed here: for the airline log only C1 (offline checkpoint, MMR 97 / indexed 50)
was run — no bytes left the machine. C2–C5 are the documented procedure and have not
been delivered to the live witness for `tau2-airline-20260910`. The retail log
`tau2-retail-20260909` was the live-executed example (C3 `state=verified`,
countersigned at witness `tree_size=1063`); git history holds that pinned run.
Because `publish` appends to a public, append-only log, only run it when you intend a
permanent public record. A checkpoint already cut offline at the current MMR size
needs no new entry: C3's `create` queues it for the witness.

---

## D. Verify a Capsule — and catch tampering

Every Capsule is content-addressed and its `payload` is **bound**, so verification is
offline — but be precise about what each check buys. Given the **expected `capsule_id`**
(the one you already trust, from the CLL or a permalink), recomputing the content
address and payload digest catches **any** change to the bytes, no key needed. That
only works against an id you pinned independently: hand someone an arbitrary record
with no trusted `capsule_id` and a forger can recompute a self-consistent id for a
tampered payload — so genuineness ultimately rests on the **producer signature** checked
against a key you independently trust (the profile's `--trusted-key`). Tampering with
the payload breaks the content-address chain against the pinned id, and breaks the
signature regardless. Uses the conversation Capsule of task 0 that B2 sealed into its case book.

### D1. Positive — a genuine Capsule verifies

```sh
ID=$(jq -r .capsule_id "$DEMO/tau2/published/task-0.json")
capsulectl get    --profile airlinedemo --capsule-id "$ID" --raw --output rec.json
capsulectl verify --profile airlinedemo --capsule rec.json ; echo "exit=$?"
```

It answers, with exit 0:

```text
{"artifacts":{"payload":{"State":"present","Bound":true,"Verified":true}},
 "capsule_identity":"passed","producer_signature_and_trust":"passed",
 "cll_inclusion":"not_performed","business_truth":"not_performed", ...}
```

Identity, the producer signature/trust, and the bound payload all pass.
`cll_inclusion` and `business_truth` are `not_performed`: a Capsule verify proves
**integrity and authorship**, not ledger inclusion (that's `cll verify`) or business
correctness.

### D2. Negative — tamper the payload, verification fails

Edit one byte of the bound payload (append `[TAMPERED]` to the first message), leaving
the `capsule_id` and stored digest exactly as an attacker would re-present them:

```sh
python3 - rec.json tampered.json <<'PY'
import json,sys,base64
rec=json.load(open(sys.argv[1])); art=rec["artifacts"][0]
p=json.loads(base64.b64decode(art["content"]))
p["agent_interaction"]["messages"][0]["content"] += " [TAMPERED]"
art["content"]=base64.b64encode(json.dumps(p).encode()).decode()  # capsule_id left untouched
json.dump(rec,open(sys.argv[2],"w"))
PY

capsulectl verify --profile airlinedemo --capsule tampered.json ; echo "exit=$?"
```

It answers, with exit 1:

```text
{"capsule_and_artifacts":"failed","cll_inclusion":"not_performed", ...}
capsulectl: operation failed; ...
```

The recomputed payload digest no longer matches the `agent_input_digest` the Capsule
committed to (nor the content-addressed `capsule_id`), so `capsule_and_artifacts`
**fails** and the CLI exits non-zero. This catch is naive-tamper only — the forger
here left `capsule_id` untouched. Against a `capsule_id` you already trust, detecting
change needs no key; a forger who also recomputes a matching `capsule_id` is caught
only by the producer signature checked against a trusted key. So a buyer recomputes
the content address against the `capsule_id` they trust to detect tampering, and
checks the signature against a producer key they independently trust.
