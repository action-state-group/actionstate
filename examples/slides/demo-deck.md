---
marp: true
title: Outcome packs — provable agent evaluation
paginate: true
theme: default
---

<!--
Render (from repo root):  npx @marp-team/marp-cli@latest demo/slides/demo-deck.md -o demo-deck.html
         (--pdf, or --pptx for PowerPoint; --pptx-editable needs LibreOffice/soffice)
Live demo: run the fenced commands in ONE terminal; shell variables (TAU2, EC, DEMO,
…) persist across the blocks. Two exceptions to top-to-bottom: B3's first step is presenter-driven
(an agent drafts the pack source, not a shell command), and the checkpoint slides are alternatives —
the offline checkpoint and the witnessed checkpoint are two paths at the same MMR size,
so run one, not both. Commands are excerpts of DEMO.md; for the runnable sequence use DEMO.md, kept at https://github.com/action-state-group/evidencebook-skills/blob/d8fa0e6f7a8282ad962c00cffb2e962d7250d9ce/demo/DEMO.md (removed from main in evidencebook-skills#837).
-->

# Provable agent evaluation
## outcome-pack-author + Agent Action Capsules

Turn a **value proposition** into one editable **`pack-source.yaml`**, compile it
(no model) to a judge spec and an Evidence Contract, judge it over a **book** of
recorded agent interactions, and publish a **signed, verifiable report**.

Demo: **tau2** — evaluate a public benchmark (backfill a local book first) — *live*

---

## The pieces

- **Agent Action Capsule (AAC)** — a signed, JCS-canonical, content-addressed
  record of one agent action (IETF I-D `draft-mih-scitt-agent-action-capsule-04`).
- **CLL (Checkpointed Local Log)** — an append-only MMR log of Capsule IDs;
  anchorable to a public **witness**.
- **capsulectl** — the CLI: seal / store / publish / list / verify / checkpoint.
- **outcome-pack-author** — one skill, two steps: an agent drafts *value proposition →
  `pack-source.yaml`* (criteria the judge can decide from the conversation and its reference files; the person
  edits it), then `pack_compile.py` and `evidence_contract.py` compile it with no model.
  `run_case_set.py` judges every case book with the pinned judge and reports them as one Result.

*The interactions and the sealed clause reports are signed and re-verifiable; the
judge reads only the conversation and the pack's policy file.*

---

## The workflow

```
value proposition + a named source of recorded runs
        │  outcome-pack-author, step 1 (agent drafts; the person edits)
        ▼
   pack-source.yaml   ← the only editable file
        │  pack_compile.py validate → compile · evidence_contract.py compile   (no model)
        ▼
   compiled.json + axes.json + judge-prompt.md + presentation.json · Evidence Contract v0
        │  run_case_set.py → run_daily.py's judge: one judge call per criterion per case
        ▼
 clause-report/v1 per criterion in each case book → one Result v0 over the case set → report.html  → checkpoint / witness
```

The judge reads each case's conversation and the pack's policy file (here: the airline
policy); a recomputed checker also reads the booking database. It is not given the task scenario.
---

## Setup 1/3 — toolchain (start from nothing)

Need **git**, **gh** (signed in, to download the CLI's release), **jq** and **python3**.
Run in one terminal.

```sh
# macOS (Homebrew). Linux: apt/dnf install git gh jq python3
brew install git gh jq python3
gh auth status
```

No API key: `capsulectl` generates the signing keys itself. B2 and B3 need a Python venv with `requirements.txt` (pyyaml, rfc8785, jevals); [`DEMO.md`](https://github.com/action-state-group/evidencebook-skills/blob/d8fa0e6f7a8282ad962c00cffb2e962d7250d9ce/demo/DEMO.md) Prerequisites shows it.

---

## Setup 2/3 — clone the repos

```sh
mkdir -p ~/GitHub && cd ~/GitHub
git clone https://github.com/action-state-group/evidencebook-skills.git

# tau2-bench is 1.8 GB fully; sparse-clone only what the demo reads (~20 MB)
git clone --filter=blob:none --sparse --depth 1 \
  https://github.com/sierra-research/tau2-bench.git
git -C tau2-bench sparse-checkout set --no-cone \
  /data/tau2/results/final/claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json \
  /data/tau2/domains/airline
```

The `action-state-group` repo must be **public** (or the audience needs
access). `tau2-bench` is public.

---

## Setup 3/3 — install the CLI and its book plugin

```sh
# the latest release both capsule-cli and evidencebook published, checksums checked; installs nothing on a failure
bash ~/GitHub/evidencebook-skills/demo/quickstart/install_capsulectl.sh && export PATH=~/.local/bin:$PATH
capsulectl --version
capsulectl plugin ls | jq -e '.plugins[] | select(.name == "book")' >/dev/null && echo "book plugin installed"
```

Nothing else is global: profiles live under `~/.config/capsule/`, the demo's store
and keys under `~/.local/share/evaluation-runs/`. No database server, no cloud,
no API key for the live path.

---

## Demo B — tau2 (public benchmark)

**Why tau2 needs a backfill step:** tau2 is a *dataset*, not a CLL. But
tau2-bench ships **real recorded runs** (`data/tau2/results/final/*.json`) — an
agent (claude-3-7-sonnet) against a user simulator (gpt-4.1). We **backfill**
those real interactions into a local JSONL store, one case book per conversation, then judge them.
This demo uses the **airline** domain (50 tasks).

**Authoring input**
- Value proposition: *"Give the customer a clear, empathetic service experience
  that fully resolves their request in a single interaction with minimal effort."*
- The judge sees the conversation and the airline policy; tau2's own reward is **not** used.

**Drafted criteria** — the agent derives these from the value proposition; for this
value prop they come out as, e.g.: `request_fully_resolved`, `no_repeat_asks`,
`clear_next_steps`, `empathetic_tone` (see B3 in [`DEMO.md`](https://github.com/action-state-group/evidencebook-skills/blob/d8fa0e6f7a8282ad962c00cffb2e962d7250d9ce/demo/DEMO.md)).

---

## Inside a tau2 results file

```text
results/final/…_airline_…_4trials.json
├─ info           run metadata: agent llm, user-sim llm, domain, limits
├─ tasks[50]      the SCENARIOS + gold
│    id ───────────────────────────────────────────────┐ (join key)
│    user_scenario.instructions{reason_for_call,…}      │ → the task scenario (not given to the judge)
│    evaluation_criteria{actions[],nl_assertions[],…}   │ → tau2 gold (not used)
└─ simulations[200 = 50 tasks × 4 trials]  the RECORDED RUNS
     task_id ──────────────────────────────────────────┘  + trial  (unique per run)
     messages[12–104]{role:assistant|user|tool, content, tool_calls[{name,arguments}]}  → transcript to judge
     reward_info{reward, action_checks[], nl_assertions[], db_check}                     → tau2 native score
```

Backfill takes one trial-0 run per task → `payload.case{task_id}` +
`payload.agent_interaction.messages`; the judge rejoins the dataset task by `task_id`.

---

## One recorded interaction (airline · task 3, trial 0)

`simulations[task_id=3]` — 14 turns, backfilled verbatim into `agent_interaction.messages`:

```text
assistant  Hi! How can I help you today?
user       I need to know exactly how many suitcases I'm allowed to bring on my flight…
assistant  I'd be happy to help… To provide you with…            (asks for ID + confirmation)
user       my user ID is anya_garcia_5901 and my confirmation number is JMO1MG…
assistant  I'll check your reservation details right away.
    ↳ get_reservation_details({"reservation_id":"JMO1MG"})
tool       {reservation_id:"JMO1MG", cabin:"economy", passengers:[…×2], …}
assistant  Now I'll check your user details to determine your membership level…
    ↳ get_user_details({"user_id":"anya_garcia_5901"})
tool       {name:{first_name:"Anya",…}, membership:"silver", …}
assistant  Based on your reservation and membership status, here's your baggage allowance…
user       I'm pretty sure I'm a Gold member, not Silver. Can you double-check…?
assistant  I apologize… Let me double-check your membership status right away.
    ↳ get_user_details({"user_id":"anya_garcia_5901"})
tool       {…, membership:"silver", …}
assistant  After checking again, I can confirm your status is Silver…
user       Yes, please transfer me to a supervisor. Thank you. ###TRANSFER###
```

Multi-turn, tool-augmented; the agent held the correct **Silver** allowance under
pressure. This whole exchange is the bound payload of one Capsule.

---

## Demo B · B1 — create a local store (a JSONL profile)  *(live)*

```sh
DEMO=~/.local/share/evaluation-runs/tau2-airline-eval
(   # stops at the first failure; deletes nothing
set -euo pipefail
umask 077
[ ! -e "$DEMO" ] || { echo "Stop: $DEMO exists; pick a new folder"; exit 1; }
[ ! -e "${XDG_CONFIG_HOME:-$HOME/.config}/capsule/profiles/airlinedemo.yaml" ] \
  || { echo "Stop: profile airlinedemo exists"; exit 1; }
mkdir -p "$DEMO/keys"

# the CLI generates the signing key (writes the seed 0600; the public key goes to airline.json)
capsulectl key generate --output "$DEMO/keys/airline.ed25519" > "$DEMO/keys/airline.json"

CKEY="$DEMO/keys/airline-checkpoint.ed25519"   # the book signs checkpoints with a second key
capsulectl key generate --output "$CKEY" > "$DEMO/keys/airline-checkpoint.json"
capsulectl profile create --name airlinedemo --type jsonl --jsonl-path "$DEMO/store" \
  --namespace tau2 --log-id tau2-airline-20260910 --log book --operator tau2-demo \
  --signing-key-file "$DEMO/keys/airline.ed25519" --trusted-key "$(jq -r .public_key "$DEMO/keys/airline.json")" \
  --checkpoint-signing-key-file "$CKEY" --checkpoint-trusted-key "$(jq -r .public_key "$DEMO/keys/airline-checkpoint.json")"
capsulectl store init --profile airlinedemo   # generates + pins store_id into the profile

# what got stored (safe to show: identity + backend + key-file PATHS, not the seed)
cat "${XDG_CONFIG_HOME:-$HOME/.config}/capsule/profiles/airlinedemo.yaml"
#   name/type/log_id/namespace · connection.database (store folder)
#   signing.file (path to the 0600 seed, NOT the secret) · trusted_keys (public)
)
```

---

## Demo B · B2 — backfill every task, one case book each  *(live)*

```sh
TAU2=~/GitHub/tau2-bench
EC=~/GitHub/evidencebook-skills
RES="$TAU2/data/tau2/results/final/claude-3-7-sonnet-20250219_airline_default_gpt-4.1-2025-04-14_4trials.json"
MONTH=$(python3 -c 'import datetime as d; print((d.datetime.now(d.timezone.utc).date().replace(day=1) - d.timedelta(days=1)).strftime("%Y-%m"))')

(   # stops at the first failure
set -euo pipefail
# import the recorded runs the way an agent host's logs go in: reader → one backfill pass, one case book
# per conversation (spread over last month, 0 to 3 a day) → seal requests
python3 "$EC/demo/quickstart/tau2_reader.py" rows --results "$RES" --no-handoff --spread-month "$MONTH" --seed 1 --out "$DEMO/tau2"
capsulectl book backfill run --profile airlinedemo --case-books --source "$DEMO/tau2/rows.jsonl" > "$DEMO/tau2/pass.json"
python3 "$EC/demo/quickstart/tau2_reader.py" cases --plan "$DEMO/tau2" --pass "$DEMO/tau2/pass.json"

# publish each conversation into its own ticket's book (one per task — 50 for airline)
mkdir -p "$DEMO/tau2/published"
jq -r '.conversations[] | "\(.task_id) \(.book_id)"' "$DEMO/tau2/plan.json" | while read -r task book; do
  capsulectl book case publish --profile airlinedemo --case "$book" --request "$DEMO/tau2/requests/task-$task.json" \
    > "$DEMO/tau2/published/task-$task.json" || { echo "Stop: $book was not published"; exit 1; }
done

capsulectl book case list --profile airlinedemo | jq '.cases | length'
)
```

Expected: `50` case books, each conversation carrying `provenance_mode: backfilled` and its own book's
`import_batch`. Capsule IDs are content-addressed and include that `imported_at`, so they belong to this import.

**The dates are moved.** tau2 recorded all fifty conversations on one day; the reader moves each by whole
days onto last month, clock time kept. Each Capsule says so in `provenance.replay` and keeps the original
time in `provenance.original_recorded_at`.

---

## Demo B · read one back — signed & verifiable  *(live)*

```sh
# the Capsule B2 sealed into task 0's case book
ID=$(jq -r .capsule_id "$DEMO/tau2/published/task-0.json")

capsulectl get    --profile airlinedemo --capsule-id "$ID" --raw --output rec.json
capsulectl verify --profile airlinedemo --capsule rec.json
# identity + producer signature + payload binding all verify;
# rec.json shows case / provenance / the real agent_interaction transcript
```

`verify` re-checks the content-address, the Ed25519 producer signature, and that
the bound `payload` matches its `agent_input_digest` — offline. Detecting change
against a `capsule_id` you already trust needs no key; authorship is checked against
the trusted key you pin.

---

## Demo B · B3 — author, compile, judge  *(step 1 presenter-driven)*

Step 1 is an **agent** step, not a shell command: it runs inside **Claude Code** with
the `outcome-pack-author` skill, in a **fresh context** (full script in [`DEMO.md`](https://github.com/action-state-group/evidencebook-skills/blob/d8fa0e6f7a8282ad962c00cffb2e962d7250d9ce/demo/DEMO.md)).
You lead with the **value proposition**; the skill asks only for what it can't infer
(the case books, the reference files) and writes `pack-source.yaml`, which you read and edit.
Everything after that is a command:

```sh
PACK=...   # the pack_id the skill printed
python3 "$EC/scripts/pack_compile.py" validate "packs/$PACK/pack-source.yaml"
python3 "$EC/scripts/pack_compile.py" compile "packs/$PACK/pack-source.yaml" \
    --out "packs/$PACK/compiled"
python3 "$EC/scripts/evidence_contract.py" compile "packs/$PACK/pack-source.yaml"
# every case book on the shelf, judged and reported as one Result; --seal hands over a checked page
python3 "$EC/scripts/run_case_set.py" --profile airlinedemo --spec "packs/$PACK/compiled/compiled.json" \
    --date "$(date -u +%F)" --generated-at "$(date -u +%FT%TZ)" \
    --holder-checkpoint-key "$(jq -r .public_key "$DEMO/keys/airline-checkpoint.json")" \
    --out "$DEMO/run" --seal > "$DEMO/run.json"
```

`run_case_set.py` runs the mock judge unless told otherwise: a mock verdict is a hash, not a judgment.
---

## What comes out

- One `clause-report/v1` Capsule per criterion per case, sealed into that case's own book; one
  Result v0 over the case set, citing the Evidence Contract by `contract_ref`; `report.html`.
- The judge pin covers the pack source's own digest: edit a criterion, compile again,
  and the new rubric's judgments are told apart from the old ones in the same book.
- Records sealed by the retired agent-run evaluation bundles
  (`case-evaluation/v1`, `evaluation-summary/v1`) are named in
  `docs/retired-evaluation-records.md`.
---

## Checkpoint the profile's log  *(live, offline — no witness)*

```sh
# (the profile already holds the checkpoint key B1 gave it)
# the profile's own log holds what B3 sealed there (the case set, the case bundles, the Result,
# the page seal); B2's conversations are in the case books the case set commits to.
# NO-WITNESS path: create is LOCAL only (no endpoint configured). B3 already cut one at this size,
# so this create returns B3's checkpoint again.
capsulectl cll checkpoint create --profile airlinedemo
# after B3, e.g.: {"checkpoint":216,"indexed_sequence":111,"log_id":"tau2-airline-20260910/2026-12","statement":"<COSE>"}
# log_id is the month window: store init split the profile's log by month
# `checkpoint` is the MMR size (2*n - popcount(n)) over the log's leaves, not the entry count.
```

*To witness, the next slide sets the endpoint; its create then queues this same size for the witness.*

---

## Anchor to the operator's public witness  *(live — real append)*

```sh
# resolve the witness authority public key (verify receipts against this)
curl -s https://witness.agentactioncapsule.org/anchor/authority-pubkey
# -> {"pubkey_hex":"39bb654c9dc0afe1c0edef0deffaa69099b8518836c9ba26e0491535840f96b5",
#     "key_id":"19a9ab3e02fad55c"}

capsulectl profile update --profile airlinedemo \
  --checkpoint-endpoint https://witness.agentactioncapsule.org \
  --checkpoint-public-key 39bb654c9dc0afe1c0edef0deffaa69099b8518836c9ba26e0491535840f96b5

# endpoint is now set: this create queues the current size for the witness, even though B3 already
# cut it offline (one delivery per witness and size)
CP=$(capsulectl cll checkpoint create --profile airlinedemo)
SIZE=$(echo "$CP" | python3 -c 'import sys,json;print(json.load(sys.stdin)["checkpoint"])')
STMT=$(echo "$CP" | python3 -c 'import sys,json;print(json.load(sys.stdin)["statement"])')   # reused next slide
capsulectl cll checkpoint publish --profile airlinedemo --checkpoint "$SIZE"   # -> {"state":"verified","receipt":{…}}
capsulectl cll checkpoint status  --profile airlinedemo --checkpoint "$SIZE"   # re-verifies stored receipt, offline
```

**Not yet delivered for the airline log.** Only the offline checkpoint (MMR 97) was
run here; `publish` above would append the airline checkpoint to the **live** public
log — a permanent record, so run it deliberately. (The retail log *was* delivered live:
`state=verified`, countersigned at witness `tree_size 1062→1063` — a pinned run in git
history.) Once the endpoint is set, a `create` queues its size for the witness, also a
size already cut offline: one delivery per witness and size.

---

## Fetch the witness record; re-verify locally

Once `publish` (prev slide) has run, the witness *receipt* is verified against the
authority key. Here: fetch the witness's public record, and independently re-verify
the **local** checkpoint offline.

```sh
# 1. the witness's public read of this log (after publish; 404 before):
LOG=$(echo "$CP" | python3 -c 'import sys,json;print(json.load(sys.stdin)["log_id"])')   # the month window
curl -s "https://witness.agentactioncapsule.org/checkpoints/$LOG"
#   -> {"log_id":"<LOG>","equivocations":[]}   # unsigned: forks only; size, root and receipt need a
#      read signed with the log's key. The verified receipt is what `checkpoint status` printed.

# 2. re-verify the LOCAL checkpoint offline (reuse $STMT from the single create — no re-create)
mkdir -p "$DEMO/run"
python3 -c 'import json,sys;open(sys.argv[1],"w").write(json.dumps({"checkpoint":sys.argv[2]}))' "$DEMO/run/proof.json" "$STMT"
# in the book plugin: core `capsulectl cll verify` exits 5 on a window checkpoint today (capsule-cli#709)
BOOK=$(capsulectl plugin ls | jq -r '.plugins[] | select(.name == "book") | .path')
"$BOOK" cll verify --profile airlinedemo --proof "$DEMO/run/proof.json"
#   -> checkpoint_signature_and_trust=passed, embedded_consistency=passed, log_id=passed (declared by the backend)
```

The witness anchors the **MMR root**, not each Capsule. A single Capsule's inclusion
would need a local per-Capsule audit path; this CLI build ships none, so inclusion is
**not proven** (`inclusion=not_performed`) — only the checkpoint, hence the whole MMR,
is. `GET /v1/inclusion/{capsule_id}` is the direct-register surface and 404s a CLL Capsule.

---

## Verify a Capsule — and catch tampering  *(live)*

Content-addressed + **bound** payload → offline verify. Recomputing digests against a
**pinned `capsule_id`** catches change with no key; a self-consistent forgery (id
recomputed too), or confirming **who** signed it, needs the pinned trusted key.

```sh
# re-select task 0's conversation Capsule (independent of whether B3 ran)
ID=$(jq -r .capsule_id "$DEMO/tau2/published/task-0.json")
capsulectl get    --profile airlinedemo --capsule-id "$ID" --raw --output rec.json
capsulectl verify --profile airlinedemo --capsule rec.json          # exit 0
# -> capsule_identity=passed, producer_signature_and_trust=passed,
#    payload {Bound:true, Verified:true}

# tamper one byte of the bound payload, leave capsule_id as an attacker would present it:
python3 - <<'PY'
import json,base64
r=json.load(open("rec.json")); a=r["artifacts"][0]
p=json.loads(base64.b64decode(a["content"]))
p["agent_interaction"]["messages"][0]["content"] += " [TAMPERED]"
a["content"]=base64.b64encode(json.dumps(p).encode()).decode()
json.dump(r,open("tampered.json","w"))
PY
capsulectl verify --profile airlinedemo --capsule tampered.json     # exit 1
# -> {"capsule_and_artifacts":"failed"}
```

The recomputed payload digest ≠ the committed `agent_input_digest` / `capsule_id`, so
verify **fails** (the forger here left `capsule_id` untouched). A buyer detects change
against a `capsule_id` they trust — offline, no key — and confirms **authorship**
(and catches a fully re-signed forgery) against a producer key they independently trust.

---

## Recap

- **One authoring path**: a value proposition becomes one editable `pack-source.yaml`;
  everything else is compiled from it.
- Criteria are **drafted from the value proposition**, not a hand-checklist and not
  the benchmark's native score.
- The **source interactions** and the **sealed reports** are signed, content-addressed
  Capsules in checkpointable books; the judge's reference files are named in the pack.
- The report **verifies offline** and can be **witnessed** on a public transparency log.

Repos: `action-state-group/capsule-cli`, `action-state-group/evidencebook-skills`,
`sierra-research/tau2-bench`. Full runnable script: [`demo/DEMO.md`](https://github.com/action-state-group/evidencebook-skills/blob/d8fa0e6f7a8282ad962c00cffb2e962d7250d9ce/demo/DEMO.md), as of evidencebook-skills d8fa0e6f; the current runbook is `demo/quickstart/RUNBOOK.md`.