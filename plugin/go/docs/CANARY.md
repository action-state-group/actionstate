# The canary

`canary` is a deal verb: install the deal plugin; `capsulectl canary` no longer exists.

A scheduled DEMO deal, and a watcher that raises the alarm from the public
witness alone. When the canary stops, nobody has to notice an error message:
the log stops advancing at the witness, and the watcher sees that. Watching
needs no access to the host, the account or the agent, only the canary
profile's checkpoint key: the witness shows a log's size, root and time only
to a read signed with the log's own key (capsule-anchor#110).

## How it works

- `capsulectl --profile canary deal canary run` plays one scripted DEMO
  x-deal-v1 purchase on the canary profile alone: the deal skill's desk lamp
  demo from a shop that keeps no signed records (Lamp Shop, never real
  money), so no second party is needed. `deal offer` (to no key), `deal
  admit` (capsule-engine's real decision for the demo, built in), `deal note
  --kind intent` (which opens the deal), `deal agree`, `deal note --kind
  evidence` (the binary version and the skill file's sha256), `deal check`
  (it pauses on the payment, and the run answers it `hold`, as a user would
  on a DEMO deal; a pass carries the standing intent's approval), `deal
  report`, and finally `deal tick --now`, a stamp of the checkpoint cadence
  delivered to the witness. **It ticks only if every step before it
  succeeded.** Any step that fails stops the run with one line naming the
  verb and its message, and nothing reaches the witness: `deal agree` stamps
  a checkpoint locally, but only the tick delivers it.
- The run reports `"canary": "ok"` only when the witness took this run's own
  checkpoint (`delivered` lists it). When the flow succeeded but the
  checkpoint is still pending (the witness down or slow), it prints the
  result with `"canary": "pending"` and exits as pending, saying the next run
  delivers it. The watcher may stay green meanwhile: it sees the log advance
  as soon as the witness takes any checkpoint, such as the agreement's, so
  whether a run's own flow reached the witness is what `run` reports, and
  `watch` alarms only when the log stops advancing. A run's tick spends up
  to two minutes delivering, enough for its two checkpoints and a backlog
  behind them.
- On a store whose cadence has not been migrated, a deal profile's cadence log
  grows by one entry per tick, whether or not anything happened (that is what
  keeps a witness from learning how many deals there are). On a current store
  the log's size tells how many deals changed. So the canary needs **a profile of its own whose only ticker is
  `deal canary run`**. On a profile that another timer also ticks, the log would keep
  advancing while every canary deal fails, and nothing could be seen.
- `capsulectl --profile canary deal canary watch --witness <url> --expect-every <duration>`
  reads the witness's last checkpoint for the profile's cadence log
  (`GET <witness>/checkpoints/<log id>`, read-only, signed with the profile's
  checkpoint key; `--log-id` defaults to that log and must name it) and compares it with the
  previous observation, kept in a small state file it owns. It exits 0 while
  the log advances, and with exit code 6 and one plain line when:
  - the log has not advanced for longer than `--expect-every` (by the
    checkpoint's time, or because its size has not changed since this watcher
    first saw it);
  - the history was rewritten: the size went back; the same size has a
    different root; the checkpoint that directly follows the last one seen
    names a different root for it; the checkpoints are signed by a different
    key, or the witness refuses the read's key for the log; or the witness has
    flagged conflicting checkpoints for the log;
  - the log was never witnessed at all.
- It reads only over HTTPS: `--witness` must be an https URL (plain http only
  for a witness on the same machine), and it follows no redirect at all, since
  the signed read could be replayed for a few minutes by whoever received it.
- A witness it cannot read at all is not an alarm: `watch` exits 1 and says it
  cannot tell. So is a refusal for another reason: this machine's clock more
  than 5 minutes from the witness's, or an answer without the checkpoint (the
  read's headers did not arrive). Run it from more than one place if that matters.
- Between two polls the log usually moves by more than one checkpoint. `watch`
  checks the direct link when there is one; across a gap it relies on the
  witness, which refuses a checkpoint that does not chain from the last one it
  accepted for the log.

## The expected time

`--expect-every` is the canary's schedule plus slack for a slow witness. A
run stamps its tick on demand (`deal tick --now`), whether or not the cadence
is due, so every run that gets through its flow cuts a checkpoint and tries
to deliver it; one still pending is retried at the next tick. `watch` alarms
when the latest checkpoint the witness holds is older than `--expect-every`
(with the canary run once a day, `--expect-every 26h`), which catches runs
that stop before their tick. It cannot tell whether a run's own last
checkpoint arrived, since the agreement's may have: that is what `run`
reports, as `"canary": "pending"` and its pending exit.

Every deal stays in every tick's tree (up to 65535), so once a day is the
sensible schedule; hourly would make each tick slower year by year.

## What it catches

The five things that broke on 2026-10-04, and how each one ends up as an alarm:

| What broke | What the canary does | Caught? |
|---|---|---|
| A stale skill backup path: the agent loaded a skill file that was no longer there | `--skill` names the SKILL.md the agent loads. A missing or unreadable file stops the run before anything is sealed, so the log stalls. | Yes, if `--skill` is the same path the agent uses. |
| A profile setting that made a deal verb fail closed (in 2026-10-04's case, `deal open`, since removed) | The run stops at that verb with its message, before the tick. | Yes, when the canary profile carries the same setting (make it from the same template, and change both together). A setting only the agent's profile has is not seen. |
| A verb failing with an opaque message | The run stops at that verb and prints `canary: \`deal <verb>\` failed: <message>; stopped before the tick` on the host, and the log stalls. | Yes: the alarm comes from outside, the line on the host names the verb. |
| The egress consent prompt reverting to asking on every call | A run that waits on a prompt nobody answers never ticks. | Only if the canary is started **through the agent** (its scheduled task runs `deal canary run` through the same tool path). Run straight from cron, the canary bypasses the agent and does not see this. |
| The binary or the skill drifting behind the release tag | `--expect-version <version>` (the capsulectl-deal release version: the `capsulectl/vX.Y.Z` tag without its `capsulectl/` prefix) and `--expect-skill-sha256 <digest of the tag's SKILL.md>` stop the run before anything is sealed when either differs. Every run also seals the version and the digest (in the evidence note, as a commitment, like every value a deal record holds) and prints them on the host. | Yes, in `deal canary run`. `watch` cannot compare them itself: the witness holds only the log's roots, by design. |

## Setting it up (the host is the operator's)

The canary's scripted deal is x-deal-v1, which a new profile writes. A canary profile deployed earlier is set to the legacy x-deal-v0 (earlier canaries set it on their first run), which can no longer start a deal: `deal canary run` refuses it before sealing anything and names the one step, yours to run once on the host:

```bash
capsulectl --profile canary deal set-version x-deal-v1 --migrate
```

It moves the canary's deal store to the layout x-deal-v1 needs (one-way; a backup is kept beside the store, and `deal set-version --help` says more) and sets the profile to x-deal-v1. Until you run it the log stalls and the watcher alarms. The canary never runs it itself.

```bash
# A profile of its own, witnessed by default; nothing else ticks it.
capsulectl --profile canary deal init --dir ~/.local/share/capsule/canary
# The cadence log id to watch from outside:
capsulectl --profile canary deal canary run --skill /path/to/the/agent/skills/deal/SKILL.md | jq -r .cadence_log
```

A cron line for the host (once a day, at an odd minute):

```cron
17 6 * * * capsulectl --profile canary deal canary run --skill /path/to/the/agent/skills/deal/SKILL.md --expect-version v0.1.0 --expect-skill-sha256 <sha256 of that tag's SKILL.md> >>"$HOME/.local/state/capsule-canary.log" 2>&1
```

To catch the consent prompt too, have the agent's own scheduler start the same
command instead of cron.

Run `watch` from somewhere that is not the host, for example GitHub Actions on
a schedule (`examples/canary-watch.yml`), or any other machine. Off the host it
signs with the canary profile's checkpoint seed (32 bytes, hex), from a file
of mode 0600 (`--read-key-file`) or an environment variable (`--read-key-env`),
and needs `--log-id`. That seed also signs the canary log's checkpoints, so
keep it as a secret, give it only to the watcher, and use it for the canary
profile alone, whose log holds nothing but DEMO deals. An unsigned read shows
only the log's flagged conflicts, and that the log was witnessed at all, not
whether it advanced.

```bash
CANARY_CHECKPOINT_SEED=... capsulectl deal canary watch --log-id deal-cadence/<16 hex> \
  --witness https://witness.agentactioncapsule.org --expect-every 26h \
  --read-key-env CANARY_CHECKPOINT_SEED
```
