# AGENTS.md

For a coding agent that is **adopting** actionstate: setting it up for a person, or using it from their code.
If you are changing this repository, read [`CLAUDE.md`](CLAUDE.md) and [`CONTRIBUTING.md`](CONTRIBUTING.md) instead.

## What it is

Records of what an AI agent did, as
[Agent Action Capsules](https://github.com/action-state-group/agent-action-capsule), with checks and reports over them:

- **check:** rules run before an act ([`engine/`](engine/), [`packs/`](packs/)).
- **evaluate:** rows judged after the fact by a pinned judge ([`judge/`](judge/)).
- **deal:** terms and records between two parties ([`deal/`](deal/), skill [`skills/deal/`](skills/deal/)).
- **report:** the pages a person reads ([`report/`](report/)).

## Limits to tell the person

- Follow the limits on <https://actionstate.ai/install.md>, which is the current copy: today the checkout (UCP and ACP)
  works with test shops only, you can't raise a dispute on a purchase made through it, and the one-step install that
  connects the check to an agent is for Linux x86_64 only. A Mac with Apple silicon or ARM Linux turns it on by hand
  (<https://actionstate.ai/install#mac>).
- A check advises; it does not block. Calling it is up to the agent
  ([`skills/deal/SKILL.md`](skills/deal/SKILL.md#invocation-is-advisory)).

## Money

- The install and the first record below make no payment.
- The `capsulectl` plugins built here record and check payments; they do not send them. `deal settle --sent` writes
  down that a payment is about to be handed to a payment rail (`Store.SendPayment`, [`deal/go/payer.go`](deal/go/payer.go));
  the caller, not the command, makes the payment. An agent that follows the deal skill's
  [purchase steps](skills/deal/SKILL.md#buy-pay-or-book) can go on to pay, after those steps' own checks.
- One part of this repository can move real Lightning funds: the buyer and seller demo in [`examples/ard/`](examples/ard/),
  and only with the rail set to `lightning` or `local` (`--rail` on `demo.py` and `goose/open-windows.py`, or `ARD_RAIL`
  for `desktop_server.py`) against wallets set up for it ([`examples/ard/pay.py`](examples/ard/pay.py)). On those rails
  a pick or a pay step the person confirms sends real money. By default the payments are simulated. Do not set either
  rail on a person's behalf unless they ask for a real payment.

## Install and make a first verified record

1. Read <https://actionstate.ai/install.md> and run the block under "Install capsulectl" in an empty folder. It takes the
   version from the release and checks each download.
2. In that folder:

```bash
key() { ./capsulectl key generate --output "$1" | sed -n 's/.*"public_key":"\([0-9a-f]*\)".*/\1/p'; }
./capsulectl profile create --name first-record --type sqlite --sqlite-path "$PWD/capsules.db" \
  --namespace first-record --log-id first-record-log \
  --signing-key-file "$PWD/producer.seed" --trusted-key "$(key producer.seed)" \
  --checkpoint-signing-key-file "$PWD/checkpoint.seed" --checkpoint-trusted-key "$(key checkpoint.seed)"
./capsulectl store init --profile first-record
echo '{"spec_version":"capsule-seal-request/v1","capsule":{"ActionID":"order-1","ActionType":"fyi","Operator":"me","Developer":"me","Timestamp":"2026-11-29T12:00:00Z"},"payload":{"order":1}}' > request.json
./capsulectl seal --profile first-record --request request.json --output receipt.json
./capsulectl verify --profile first-record --capsule receipt.json
```

The last line reports `"capsule_identity":"passed"` and `"producer_signature_and_trust":"passed"`. It writes keys, a store
and the record into that folder, and a profile under `~/.config/capsule/`. Never print or send the `.seed` files.

## More

- Skills your agent can load: [`skills/`](skills/).
- Using the store from Go: [`README.md`](README.md) and [`docs/GUIDE.md`](docs/GUIDE.md).
- A vulnerability: [`SECURITY.md`](SECURITY.md).
