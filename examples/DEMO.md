# Outcome pack demo

One reproduction of the `outcome-pack-author` workflow. The source is a **book** (a CLL,
Capsule Ledger Log) of recorded agent interactions, read through the Capsule CLI. A plain
dataset (tau2) is first **backfilled** into a local **JSONL** book. An agent then drafts
one editable `pack-source.yaml` from a value proposition, `scripts/pack_compile.py` and
`scripts/evidence_contract.py` compile it, and `scripts/report.sh` judges it.

## Prerequisites

The shell blocks in this file carry no `#` comment, so pasting one into a stock macOS zsh (where
`interactive_comments` is off) prints no `command not found: #`; what a block does is said in the prose around it.
`tests/test_demo_md.py` fails on any comment in a shell block.

```sh
EC=~/GitHub/evidencebook-skills
bash "$EC/demo/quickstart/install_capsulectl.sh" && export PATH=~/.local/bin:$PATH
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

  `EC` is this repo. `VENV` sits outside B1's `$DEMO`, which B1 clears.

  (The `capsule-engine` line of `requirements.txt` is the tests' optional extra and is left out: its pinned
  commit asks `capsule-emit` for an extra, `ledger-io`, that `capsule-emit` no longer has, which made pip warn.)

- Claude Code, for B3's first step, with the skill installed where Claude Code finds user skills:
  `mkdir -p ~/.claude/skills && ln -s "$EC/skills/outcome-pack-author" ~/.claude/skills/outcome-pack-author`.
- Go, only for `demo/quickstart/closed_day_book.sh` (it builds `tests/bookfixture`).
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
compile → judge**. B1–B2 create the CLL and load the interactions that the
**judge** (B3) reads; the authoring step reads the *dataset* and needs no CLL, so it may
come before or after the backfill. B1
and B2 are verified/reproducible against the shipped airline results; the B3
authoring step is presenter-driven.

### B1. Create a local CLL (a JSONL profile)

**To judge today, skip B1 and B2.** `report.sh` judges only a day that has ended, and B1 and B2 commit the
cases at the wall clock, so on their path B3 waits for the next day. To get a book with the same 50 cases on
a closed day in one step (it needs a new folder, and no profile named `airlinedemo` or `tau2-pass`; it
deletes none), run this instead and go on to B3:

```sh
EC=~/GitHub/evidencebook-skills
DEMO=~/.local/share/evaluation-runs/tau2-airline-eval-closed
TAU2=~/GitHub/tau2-bench
RES="$TAU2/data/tau2/results/final/claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json"
"$EC/demo/quickstart/closed_day_book.sh" "$RES" "$DEMO"
```

`EC` is this repo, `DEMO` is a new folder, and `TAU2` is your tau2-bench clone. The script needs Go and prints
`DAY=YYYY-MM-DD` for B3.

Otherwise go on with B1:

```sh
DEMO=~/.local/share/evaluation-runs/tau2-airline-eval
(
set -euo pipefail
umask 077
capsulectl plugin ls | jq -e '.plugins[] | select(.name == "book")' >/dev/null \
  || { echo "Stop: the capsulectl-book plugin is not installed (Prerequisites)"; exit 1; }
rm -rf "$DEMO"
rm -f "${XDG_CONFIG_HOME:-$HOME/.config}/capsule/profiles/airlinedemo.yaml"
mkdir -p "$DEMO/keys"
PUB=$(capsulectl key generate --output "$DEMO/keys/airline.ed25519" \
      | python3 -c 'import sys,json;print(json.load(sys.stdin)["public_key"])')
CKEY="$DEMO/keys/airline-checkpoint.ed25519"
CPUB=$(capsulectl key generate --output "$CKEY" \
       | python3 -c 'import sys,json;print(json.load(sys.stdin)["public_key"])')

capsulectl profile create --name airlinedemo --type jsonl --jsonl-path "$DEMO/store" \
  --namespace tau2 --log-id tau2-airline-20260910 --log book --operator tau2-demo \
  --signing-key-file "$DEMO/keys/airline.ed25519" --trusted-key "$PUB" \
  --checkpoint-signing-key-file "$CKEY" --checkpoint-trusted-key "$CPUB"
capsulectl book window init --profile airlinedemo --period none
capsulectl store init --profile airlinedemo

cat "${XDG_CONFIG_HOME:-$HOME/.config}/capsule/profiles/airlinedemo.yaml"
)
```

What the block does:

- It runs in a subshell that stops at the first failure, so a missing plugin or a failed step is not passed
  over, and `umask 077` makes the new key and config files owner-only.
- It is re-runnable: `store init` and `profile create` are not idempotent, so it first deletes the old airline
  CLL (`$DEMO`: keys, tau2, any prior run) and the `airlinedemo` profile.
- It generates the producer signing key (the CLI writes the seed file 0600 and prints the public key) and a
  second key, distinct from the producer key, that the book signs its checkpoints with.
- The JSONL profile is what `capsulectl book backfill run` (B2) commits its import records to.
  `book window init --period none` makes one book over the store's whole history (a `store init` alone splits a
  new store by month), and `store init` generates and pins `store_id` into the profile.
- The last line prints what the profile stored, which is safe to print: name, type, `log_id`, `namespace`,
  `connection.database` (the store folder), `signing.file` (the path to the 0600 seed, not the secret),
  `trusted_keys` (the producer public key) and `checkpoint.*` (the checkpoint key; the witness endpoint is
  added in C2).

The JSONL store keeps the artifacts, the CLL log and the evidence book (where the
import records go) in one folder. The profile holds
only identity, the store path, and key-file **paths** plus trusted **public** keys —
the ed25519 seed stays in its own `0600` file, never in the profile.

### B2. Import tau2 interactions as backfilled Capsules

The import reads **only shipped tau2 results**: no agent run, no user simulator,
**no model/LLM API key**, and nothing synthesized. tau2-bench is a runnable
benchmark and ships its recorded runs under `data/tau2/results/final/*.json`;
each file holds `simulations[]` for every `(task_id, trial)`, with the real agent
+ user-simulator transcript. It goes in the way an agent host's own logs do
(`docs/quickstart.md`): `demo/quickstart/tau2_reader.py rows` writes the
`backfill-source-record/v0` rows, `capsulectl book backfill run` imports them in
one pass (the import record declares the pass's window and any gap), and
`tau2_reader.py cases` writes one `capsule-seal-request/v1` per task (its trial-0
run) as `task-<id>.json`, each carrying `provenance_mode` `backfilled` with the
host's `source_asserted_at` and the pass's `import_batch` and `imported_at`.
The bound `payload` carries the real `agent_interaction` (transcript + tool
calls, with each call's `requestor` attribution), a `case` block, and
`provenance`. Domain is read from the results file; the Capsule's
operator/developer are fixed labels. The reader also names each ticket's book id
(the Capsule's ActionID) and its person (the task's own user id) in `plan.json`.

B2 puts all fifty tickets in one book, which the evaluation in B3 onward reads as
one set. With a capsulectl that has case books (on evidencebook `main`; an older release refuses the flag), `tau2_reader.py rows --case-books`
and `capsulectl book backfill run --case-books` put each ticket in its own book
instead and `capsulectl book case list --person ID` lists one person's tickets
(`docs/quickstart.md`, One book per ticket); the evaluation here stays on the one book
until one Result over many case books exists (evidencebook#1210).

```sh
TAU2=~/GitHub/tau2-bench
EC=~/GitHub/evidencebook-skills
RES="$TAU2/data/tau2/results/final/claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json"
python3 "$EC/demo/quickstart/tau2_reader.py" rows --results "$RES" --no-handoff --out "$DEMO/tau2"
capsulectl book backfill run --profile airlinedemo --source "$DEMO/tau2/rows.jsonl" > "$DEMO/tau2/pass.json"
python3 "$EC/demo/quickstart/tau2_reader.py" cases --plan "$DEMO/tau2" \
  --import-batch "$(jq -r .import_batch "$DEMO/tau2/pass.json")" --imported-at "$(jq -r .imported_at "$DEMO/tau2/pass.json")"
for f in "$DEMO"/tau2/requests/*.json; do capsulectl publish --profile airlinedemo --request "$f" >/dev/null; done
capsulectl cll list --profile airlinedemo --after 0 --limit 1000 \
  | python3 -c 'import sys,json;print("CLL entries:",len(json.load(sys.stdin)["entries"]))'
```

`TAU2` is the cloned tau2-bench repo and `EC` is this repo. The loop publishes every imported interaction (one
per task) as one CLL entry.

The airline file imports **50 tasks** → 50 CLL entries (sequence 2 to 51: the pass's import record is sequence 1 and is listed only with `--all`). A Capsule's ID is
content-addressed (JCS over the metadata and payload digest), and its metadata now
carries the pass's `import_batch` and `imported_at`, so the IDs belong to this
import: another pass makes other IDs for the same simulations. CLL sequence follows
the publish order — the shell glob over `task-*.json`, which is lexical (`task-0`,
`task-1`, `task-10`, …, `task-2`), **not** `task_id` order — so the sequence number
is not the task number; select a specific case by its capsule/`case.task_id`,
not by assuming `seq == task`. `payload` is bound
(`agent_input_digest`) and therefore authenticated. The judge reads the conversation and
`airline-data/policy.md`; it is not given the task's declared `user_scenario.instructions`
or tau2's own `reward_info`, and neither (the benchmark's score, which the pack does not consume) is placed
in the bound payload.

### B3. Author, compile and judge the pack

Step 1 is presenter-driven: it runs inside **Claude Code** with the `outcome-pack-author`
skill (agent host + model access), in a **fresh** context. You lead with the value
proposition; the skill derives what it can, asks one focused question at a time for what it
cannot infer (where the runs are recorded: the book profile `airlinedemo`), writes
`packs/<pack_id>/pack-source.yaml`, naming the pack from the value proposition (it prints the
name), and shows its criteria in plain words for you to read and edit. Start Claude Code in
`$EC`, in a fresh context, and type: *Use the outcome-pack-author skill. Value proposition: ...
The runs are already in the book `airlinedemo`.* The draft carries
`counterparty: SAMPLE-PLACEHOLDER-no-counterparty`: the pack has no counterparty and `capsulectl close`
requires the field today, so it is a marked placeholder, not a party. The value proposition used here: *"Give the customer a clear,
empathetic service experience that fully resolves their request in a single interaction
with minimal effort."* The judge sees each case's conversation and the airline policy
(`airline-data/policy.md`), so the criteria ask only what those can decide;
it is not given the task's declared scenario, and tau2's own `reward_info` is not used.

Everything after step 1 is a command. `report.sh` judges only a day that has ended. If you took the
closed-day path at the top of B1, `closed_day_book.sh` printed the `DAY` to use; on the B1 and B2 path the
cases are committed today, so run the commands below the next day with `DAY` set to the day B2 ran (UTC).

Then check the source, compile it and judge the 50 cases. `PACK` is the `pack_id` the skill printed; type it into the block, since a guess from file times could pick another pack:

```sh
cd "$EC"
ls -t packs/*/pack-source.yaml | head -3
PACK=
DAY=YYYY-MM-DD
(
set -euo pipefail
: "${PACK:?set PACK to the pack_id the skill printed}"
[ -f "packs/$PACK/pack-source.yaml" ] || { echo "no packs/$PACK/pack-source.yaml (run from $EC)"; exit 1; }
python3 "$EC/scripts/pack_compile.py" validate "packs/$PACK/pack-source.yaml"
python3 "$EC/scripts/pack_compile.py" compile "packs/$PACK/pack-source.yaml" --out "packs/$PACK/compiled"
python3 "$EC/scripts/evidence_contract.py" compile "packs/$PACK/pack-source.yaml"
"$EC/scripts/report.sh" --spec "packs/$PACK/compiled/compiled.json" \
    --profile airlinedemo --date "$DAY" --out report.html --capsulectl capsulectl
)
```

`ls -t` lists the newest pack sources: the skill printed the pack it wrote, normally the first line. Type that
`pack_id` after `PACK=` and paste the rest. `DAY` is the day `closed_day_book.sh` printed, or the day B2 ran.
Everything in the parentheses stops at the first failure.

Run these from `$EC` (the pack folder is under it). Run `report.sh` only for a day that has ended: today it
judges and seals every case before it refuses a day that has not (tracked with `report.sh`, not here).

`validate` prints `{"valid": true, "issues": []}` or every issue; a failing source stops
here. `report.sh` runs the mock judge unless `--judge-backend live` is passed, which spends
money on the pinned judge; a mock verdict is a hash, not a judgment. To change a
criterion, edit `pack-source.yaml` and run the four commands again: the judge pin covers the
source's digest, so the new rubric's judgments are told apart from the old ones.

The retired agent-run evaluation bundles (`case-evaluation/v1`, `evaluation-summary/v1`)
are named in [`docs/retired-evaluation-records.md`](../docs/retired-evaluation-records.md).

---

## Checkpointing and witnessing the CLL

`publish`/`cll append` only append entries — they do not witness or checkpoint.
Anchoring the log is a separate, explicit `cll checkpoint` step. (The sizes and sequence numbers quoted from
C2 on are from the earlier run of this demo on a SQLite CLL, 50 entries and MMR size 97; the same steps on the
JSONL CLL of B1 give the sizes C1 prints.) This applies to
any CLL (JSONL `airlinedemo` here, or the MySQL `investigations` profile).

### C1. Local checkpoint (offline, no witness)

A checkpoint needs a *checkpoint* signing key (distinct from the producer signing
key), and that key must be trusted. B1 gave the profile one; for another profile,
generate it and add it with `capsulectl profile update --profile NAME
--checkpoint-signing-key-file KEY --checkpoint-trusted-key PUBLIC`.

```sh
CP=$(capsulectl cll checkpoint create --profile airlinedemo); echo "$CP"
```

After B1 and B2 (the import record and 50 entries) it prints
`{"checkpoint":102,"indexed_sequence":53,"statement":"<base64 COSE>", ...}`. The checkpoint is the MMR size
(2*n - popcount(n)) over the log's leaves (the 50 entries, the import record and the index roots), not the entry
count; running B3 appends more and makes it larger.

With no endpoint configured, `create` is fully local: it builds and COSE-signs the
checkpoint over the current MMR and stores it; no network, no witness. Verify it
offline (optionally with a Capsule inclusion proof):

```sh
STMT=$(echo "$CP" | python3 -c "import sys,json;print(json.load(sys.stdin)['statement'])")
mkdir -p "$DEMO/run"
python3 -c "import json,sys;open(sys.argv[1],'w').write(json.dumps({'checkpoint':sys.argv[2]}))" "$DEMO/run/proof.json" "$STMT"
capsulectl cll verify --profile airlinedemo --proof "$DEMO/run/proof.json"
```

`$STMT` reuses the `create` above, and `$DEMO/run` is owner-only (umask 077), which avoids a shared `/tmp`
symlink target. The check answers:

```text
checkpoint_signature_and_trust=passed, log_id=passed, embedded_consistency=passed
inclusion=not_performed (exit 3, partial) unless the proof includes capsule_id + path
```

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

A witness delivery is enqueued only by the **first `create` at a given MMR size
after the endpoint is configured**. C1 already created a checkpoint offline at the
50-entry size (97); so to witness, either target a *fresh* size — running B3 appends
seq 51, making size 98 new — or, if the size you want was already created offline,
append one more entry (`cll append`, or run B3) before this `create`. With the
endpoint configured (C2) and a fresh size, deliver by MMR size:

```sh
CP=$(capsulectl cll checkpoint create --profile airlinedemo)
SIZE=$(echo "$CP" | python3 -c "import sys,json;print(json.load(sys.stdin)['checkpoint'])")
STMT=$(echo "$CP" | python3 -c "import sys,json;print(json.load(sys.stdin)['statement'])")
capsulectl cll checkpoint publish --profile airlinedemo --checkpoint "$SIZE"
capsulectl cll checkpoint status  --profile airlinedemo --checkpoint "$SIZE"
```

The `create` is the only one at this size, and `$STMT` is reused in C4. `status` answers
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
consistency, not the fetched receipt):

```sh
LOG=tau2-airline-20260910
curl -s "https://witness.agentactioncapsule.org/checkpoints/$LOG"

mkdir -p "$DEMO/run"
python3 -c "import json,sys;open(sys.argv[1],'w').write(json.dumps({'checkpoint':sys.argv[2]}))" "$DEMO/run/proof.json" "$STMT"
capsulectl cll verify --profile airlinedemo --proof "$DEMO/run/proof.json"
```

The `curl` prints the witness's countersigned checkpoint(s) for this log (it only prints them), populated once
C3's publish has run. The shape, from the retail run:

```text
{"log_id":"<LOG>","mmr_size":98,"prev_size":97,
 "root":"<hex>", "prev_root":"<hex>",
 "key_id":"<this log's checkpoint signing key, distinct from the authority key>",
 "receipt_b64":"0oRH…",   (the COSE receipt)
 "leaf_index":<witness tree pos>,"tree_size":<witness tree size>,"equivocations":[]}
```

The second half verifies the checkpoint offline against the trusted checkpoint key (no network), reusing `$STMT`
captured from the single C3 `create` (do not create again at this size). It answers:

```text
checkpoint_signature_and_trust=passed, embedded_consistency=passed, log_id=passed
inclusion=not_performed (exit 3, partial): this CLI build has no per-Capsule
audit-path emitter, so a single Capsule's inclusion against the checkpointed
root is not proven here; the checkpoint (hence the whole MMR) is.
```

The witness `root` is the bagged MMR root; the local checkpoint `statement` carries
the raw peaks and the 97→98 consistency proof (which `embedded_consistency` checks).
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
permanent public record. If a checkpoint at the current MMR size already exists
locally, append/observe a new entry before `create` so a fresh witness delivery is
enqueued.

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
signature regardless. Uses the airline CLL from B1/B2.

### D1. Positive — a genuine Capsule verifies

```sh
ID=$(capsulectl cll list --profile airlinedemo --after 0 --limit 1 \
     | python3 -c 'import sys,json;print(json.load(sys.stdin)["entries"][0]["capsule_id"])')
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
