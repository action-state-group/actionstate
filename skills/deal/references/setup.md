# Setup (once)

Read this before the first deal on a profile, as the
[deal skill](../SKILL.md) says. Its commands sit outside the skill's five
verbs and are kept here as they were taught before; each step that is the
user's, not yours, says so.

`capsulectl deal` runs in the `capsulectl-deal` plugin. If a `capsulectl deal`
command says the plugin is not installed, stop and show the user what it
prints: it says to download the plugin file built for their capsulectl from
the plugin's release and install it with `capsulectl plugin install <file>`.
Installing it is the user's step: never run `plugin install` yourself.

Tell the user this before you make the profile, in these words:

> Sellers you deal with can tell, by comparing their records, that you are the same buyer. Your agent uses the same keys with all of them. To prevent this, use a separate profile for each seller.

```sh
capsulectl --profile deal deal init --dir ~/.local/share/capsule-deal
```

This creates a local SQLite store and two signing seeds (mode 0600), and
turns on the public witness by default (`--no-witness` turns it off; [ASSURANCE.md](../ASSURANCE.md) compares it with a countersignature). It
prints `public_key`: the other side names it in an offer's `to`, so give it
to them when they make the offer. Raw names, numbers, addresses and message
text stay in this local store: each sealed step is an x-deal-v1 record (see
EvidenceBook's
[`dealprofile/x-deal-v1/PROFILE.md`](https://github.com/action-state-group/actionstate/blob/main/deal/go/dealprofile/x-deal-v1/PROFILE.md)).
Your journal stays on this device, and only what the deal needs (the offer,
your agreement, your acts and statements) goes to the other side, as files
the user sends.

A profile made before x-deal-v1 was the default refuses x-deal-v1 commands
until its store is moved, once: `capsulectl --profile deal deal set-version
x-deal-v1 --migrate` (a backup is kept beside the store). That is the user's
step: show them the message and never run it yourself.

**Admission.** Before agreeing, each side seals an admission decision on the
other ([references/purchase.md](purchase.md#purchase), Purchase, step 5), made
with `deal admission evaluate` or, under the retail rules pack, by
`deal admit --pack`. No other program is needed.
The user also needs an admission rules pack of their own: with none, a purchase
stops before the offer ([Purchase](purchase.md#purchase), step 1), and you never
write or pick one for them.

**The retail rules: the person's approver key.** Under the retail rules pack
([Purchase](purchase.md#purchase), step 1), the person approves the pack with
their own key, which the agent never holds. These are the person's steps, on
their own machine, never yours:

1. Make the key: `capsulectl key generate -o person.key`. It prints the
   public key.
2. Make their own profile, which trusts the deal profile's key (the
   `public_key` `deal init` printed) and their own:
   `capsulectl profile create --name person --type jsonl --jsonl-path ./pstore
   --signing-key-file person.key --operator me --namespace person --log cll
   --log-id person --trusted-key DEAL_PUBLIC_KEY --trusted-key
   PERSON_PUBLIC_KEY`, then `capsulectl store init --profile person`.

   A deal store made with `--record-key ml-dsa-65` has an ML-DSA key, which
   `--trusted-key` refuses. There, write `--trusted-cose-key DEAL_COSE_KEY` in
   place of `--trusted-key DEAL_PUBLIC_KEY`, with the `cose_key` value of
   `record-key.json` in the deal folder ([Record key](record-key.md)).
3. Set up the rules check (pin the check that runs before each payment),
   with their key as its approver. These three commands do it, with the key from step 1 in place of
   PERSON_PUBLIC_KEY. The first two write the pin's files and compute the
   hashes in them; the third sets the pin.

   These commands are for a deal profile with no check pinned yet. If it
   already has one, don't run them: they would replace it. Add the person's
   key to that pin's `approver_keys` and keep the rest as it is. An older pin,
   one with no `protocol`, can't hold an approver key. To keep its check, save
   that pin as `rules-check.json` in the deal folder and run only the second
   and third commands. Give it the `sha256` the profile holds, unless you
   upgraded the program it runs: then use the new file's hash.

   ```sh
   P=~/.local/lib/capsulectl/plugins; D=~/.local/share/capsule-deal; printf '{"command":["%s/capsulectl-actionstate","check","--emit","external-check-result/v0","--unchecked-caps","per_action,window"],"sha256":"%s","definition_digest":"80bc800585d2c5e7953e019c51a07c1b709208ed773e2a92466a19b18172c493","roles":{"buyer":{"pack":"asg/everyday/0.4.0","definition_digest":"80bc800585d2c5e7953e019c51a07c1b709208ed773e2a92466a19b18172c493"},"seller":{"pack":"asg/seller/0.1.6","definition_digest":"5e112a7f5136e2193adb177605dfad10b7b0753a2de93ed72e446695b7acc56a"}}}\n' "$P" "$( (sha256sum "$P/capsulectl-actionstate" 2>/dev/null || shasum -a 256 "$P/capsulectl-actionstate") | cut -c1-64)" > "$D/rules-check.json"
   P=~/.local/lib/capsulectl/plugins; D=~/.local/share/capsule-deal; printf '{"protocol":"check-plugin/v0","command":["%s/capsulectl-deal","check-adapter","--inner-pin","%s/rules-check.json","--inner-pin-sha256","%s"],"send_payload":true,"approver_keys":["%s"]}\n' "$P" "$D" "$( (sha256sum "$D/rules-check.json" 2>/dev/null || shasum -a 256 "$D/rules-check.json") | cut -c1-64)" PERSON_PUBLIC_KEY > "$D/check-pin.json"
   D=~/.local/share/capsule-deal; capsulectl --profile deal profile update --rules-checker "$D/check-pin.json"
   ```

   The pin names the rules of each side: the everyday rules when the user
   buys, the selling rules when they sell. Keep `--pack` out of the command:
   it would check both sides against one set of rules. One of the selling
   rules refuses a second buyer for an item that has an item reference
   ([Selling](sale.md)). For a pin set before it named `roles`, run the three
   commands again with the same key, unless its `rules-check.json` was changed
   from what the first command writes (its own `--limits`, say): then keep that
   file, take `--pack` out of its command, add `definition_digest` and `roles`
   as above, and run only the second and third commands. If it named another
   buying pack than the first command does, keep that one: the buyer role and
   the top `definition_digest` take that pack and its digest.

   This check compares no spending cap. The limit you state for each order is
   checked separately: when the order is admitted, and again before each
   payment.

   The commands need the `actionstate` plugin (`capsulectl plugin ls` lists
   it), and its folder and the deal folder in the places used here: if either is
   elsewhere, change `P` or `D` in each command. `approver_keys` holds the
   person's key only, never the agent's. Keep both files where they are; the
   pin reads the first one at every payment.

**Their yes to the rules, at set-up.** When they have given you an admission rules
pack that they approve (the retail or the business rules, after any approver key of
their own is set up above,
[Purchase](purchase.md#purchase), step 1), ask for that approval now, with the
card and commands of that step, not inside the first purchase. It stands for
every later order; ask again only when `deal pack approve --show-card` shows
no standing `approval` (they withdrew it, or the rules, the words or their key
changed).

**A held payment that needs a signature.** When a held send says it needs the
person's signed approval, a yes in chat doesn't count. Only if they want to go
ahead:

1. Save the output's `check_answer` to a file, `answer.json`, and tell the
   person where it is.
2. They answer on their own profile, with their own key, never you:
   `capsulectl record answer --profile person --check answer.json --allow
   --reason "WHY" --out approval.json` (or `--refuse`).
3. Run the held `deal settle --sent` command again with `--approval
   approval.json`. The approval counts once, for that payment only.

If no key of theirs is set up, they first do steps 1 and 2 above and add its
public key to the pin (step 3), and you run the held command again for a new
`check_answer`.

**After an upgrade.** The pin holds the hash of each plugin, so a new version
of either no longer matches it, and payments are refused until the person
sets the pin again. The one exception is a payment that stopped for their
approval before the upgrade: it can still go out once if they approve it with
their own key. If they set it with the three commands of step 3, they
run those again with the same key; with a different key, their earlier
approval no longer counts. Their approval of the rules stays, unless the
rules or the words they approved changed. Then orders are refused until they
approve again with `deal pack approve`.

   **A pin that can never pay.** Only a pin that runs `capsulectl-deal
   check-adapter` and has `"send_payload": true` lets a payment pass. A pin
   that runs `capsulectl-actionstate check-plugin`, or lacks `"send_payload":
   true`, refuses every payment after the person has said yes (`deal pack
   approve` and `deal admit` stop at it and say so). For such a profile do not
   just add the key: replace the pin, and keep the old rules checker as the
   adapter's inner pin:

   An inner pin never runs `check-plugin`: it does not read a deal's input. If
   the old command was `capsulectl-actionstate check-plugin`, the inner command
   is the `check --emit external-check-result/v0` command of step 3 instead,
   with that file's `sha256`. If the old command was itself `capsulectl-deal
   check-adapter` (only `send_payload` was missing), keep its `--inner-pin`
   file and `--inner-pin-sha256` as they are and skip step 1: never put an
   adapter inside an adapter.

   1. Put the rules checker the profile pinned before (its `command`, its
      `sha256`, and its `definition_digest` or `definition_digests`, `timeout`
      and `roles` if it had them) in a file, `inner-pin.json`, at an absolute
      path.
   2. Write the new pin, `PIN`, with the absolute path of `capsulectl-deal`
      and the SHA-256 of `inner-pin.json` (`shasum -a 256 inner-pin.json`):
      `{"protocol": "check-plugin/v0", "command": ["/abs/capsulectl-deal",
      "check-adapter", "--inner-pin", "/abs/inner-pin.json",
      "--inner-pin-sha256", "SHA256_OF_INNER_PIN"], "send_payload": true,
      "approver_keys": ["PERSON_PUBLIC_KEY"]}`.
   3. Run `capsulectl --profile deal profile update --rules-checker PIN`. The
      approval already given stands when the approver key is unchanged. If the
      key changed, or the pin was refused before the rules were ever approved,
      run `deal pack approve`.

Which of your own picks (a size, a delivery option the user never named)
pause a check is set by a materiality predicate the profile pins:
`deal init --materiality builtin:neutral` (the predicate built into
capsulectl: a quantity of 1 does not pause, a size, variant, delivery or other
quantity does) or a FILE of the user's own, or later `deal pin
--materiality` (see EvidenceBook's
[`dealprofile/x-deal-v0/materiality-predicate/`](https://github.com/action-state-group/evidencebook/tree/v0.10.0/dealprofile/x-deal-v0/materiality-predicate)). With none configured, every attribute you
picked pauses the check and the user is asked about it. **Setting or changing
the predicate is the user's policy: never do it yourself.** If a check refuses
because the predicate changed since it was pinned, tell the user; re-pinning is
theirs to run.

A machine that runs **many profiles** (a server's sellers, a node) can stamp
them through one host, so the witness gets one request per interval, not one
per profile: `capsulectl deal host init --dir D --witness-url U --witness-key K`
once, then `capsulectl --profile deal deal host join --host-dir D
--accept-witness U` for each profile. Joining is **the user's choice, never the
default**: tell the user what `capsulectl --profile deal deal host join --help`
says before you run it. For a profile that joined, `deal tick --unless-scheduled`
still sends right away, even while the schedule is running. A profile that joined has no witness checking its own log for forks, and
its stamps mean something only when the host's witness is run separately from
the host. A profile that has not joined is set up as below.

Then set up the **checkpoint cadence**: schedule
`capsulectl --profile deal cll checkpoint cadence --wait-up-to 5m` **every 5
minutes** on this machine (a cron line `*/5 * * * *`, or the host's scheduler
at a five-minute interval). Each run is a poll: it waits for a tick due within
its 5 minutes and publishes it on time, on the profile's own clock (every 5m,
give or take 1m, by default), and a run with no tick due publishes nothing. A
run stays alive up to 5 minutes; if the host caps how long a scheduled job may
run, schedule more often with a matching smaller `--wait-up-to`. Never drop
`--wait-up-to`: without it a scheduled run publishes on the scheduler's grid,
which hides the cadence's jitter. Deal steps never publish anything
themselves: only `deal tick` sends right away, with `--now`, or with
`--unless-scheduled` while no schedule is running. If your agent host asks before a program reaches a website, the
first tick raises that question for the witness's site: tell the user to
choose **"Always allow this site"**, not "allow once", because later ticks
run on the schedule, when nobody is there to answer, and an allow-once grant
leaves every later tick pending. Say plainly that the grant covers the
witness's whole site: for the default witness, witness.agentactioncapsule.org,
that is agentactioncapsule.org and all its subdomains.
A tick that could not reach the witness says so: "pending: network consent
needed, or no network". A tick that reached the witness but got no answer in
time says "pending: the witness was reached but its answer did not come in
time" (reason `witness_timeout`): the witness or the network to it is slow,
and it is tried again on a later run; never ask the user for a network grant
for it. A
tick refused with HTTP 403 says "pending: the
request was refused (HTTP 403), by the witness or by a network gate on this
host": on an agent host that asks before network access, that too is most
likely a missing standing grant, and the tick names the site. It is tried
again on a later capsulectl run, after a wait that grows up to an hour.

For a profile made with `--no-witness` that joined no host, tell the user that
their deal steps are sealed on this device and the checkpoints stay on it too.
Nothing from their record leaves the device by itself; only the files they or
their agent choose to send do. Without a witness, nobody outside can confirm when a step was
recorded.

For a profile with a witness:

Tell the user, in one message, exactly what this does: their deal steps are
sealed on this device; about every 5 minutes, whether or not anything happened, one
checkpoint of hashes goes to the witness; the witness never sees content. The
size of each send shows how many parts of their record changed since the one
before, and each deal is one part or more, so the witness can tell that something
was recorded in those minutes, and how many of their deals it touched, but not
what it was. A few steps also add a stamp with its own
time, off the schedule: agreeing a deal with someone who keeps signed records
too, ruling on a dispute, and completing a purchase while the scheduled task
isn't running. The stamp goes to the witness with the next send, and from it
the witness can see when such a step happened, and count them. Ask once, up
front, if they would rather have no witness.

For either profile: a remote checker (minimal deal fields, never message text)
stays off unless they turn it on. Ask once, up front, before turning the remote
checker on.
