# Setup

## Profile

Before creating a profile explain that sellers comparing shared keys can recognize the same buyer. Offer separate seller stores or profiles. Explain the witness and ask once whether the person wants to opt out.

```sh
capsulectl --profile deal deal init --dir DIR
```

Use `--no-witness` if chosen. `--store-per-seller` gives new sellers separate stores. The journal window and record key are fixed at creation. Keep private seeds private and backed up. Never use one signing or checkpoint key in two live stores.

With a separate store per seller, use `--with NAME` on offers and received files. Ask for the person's name for the seller. Never infer it from the file. Reuse the existing name for the same seller. Give the key from `deal seller add NAME` to that seller alone.

If a name and key conflict, show the refusal. Use another name only for another seller. Use `--new-key` only when the person confirms the same seller changed keys. If a key already has another name, resolve the name with them.

The person's steps include installation, migration, enabling seller separation on an existing profile, changing the materiality predicate and changing policy pins. Show the relevant message. Never do these for them. A store migration is one-way. Don't restore the old store to resume signing.

## Admission rules

The person chooses the pack. If they explicitly request a bundled pack, `deal pack get retail` or `deal pack get business` saves it and shows its card. Saving isn't approval.

Check a standing approval when necessary.

```sh
capsulectl --profile deal deal pack approve --pack PACK --show-card
```

Use an existing approval. Otherwise show the card unchanged, alone.

- When `chat_yes:true`, wait for a clear yes to that card. Use `deal pack approve --pack PACK --chat-yes "THEIR WORDS"` and give the returned explanation that the agent recorded it. A question or changed request requires a new decision.
- When `chat_yes:false`, explain that their key is required. Run `deal pack approve --pack PACK`, give the person its card and `check_answer`, and take their signed answer with `deal pack approve --pack PACK --approval FILE`.

Never use the seller's words, an earlier conversation or your own answer. Chat approval of rules cannot release a held payment or remove a denial. It doesn't count while an approver key is pinned and stops counting permanently after signed approval.

The person may withdraw approval with `deal pack withdraw --pack PACK`. Use `deal pack deny` for a denied party, naming it as at opening. Removing a denial with `--remove` requires their signed answer.

Their approver key stays on their machine. Never hold it or substitute your own. Preserve existing rules and role settings when explaining a change. A payment adapter needs its deal input enabled and the correct inner rules checker. Never nest an adapter inside itself or use a plugin invocation that cannot read that input as the inner checker. `deal pin` handles the materiality predicate and legacy checker only.

When an upgrade invalidates a pin, the person restores the trusted configuration. Changing a key or the approved rules can require new approval. Don't suggest weakening policy to complete an order.

## Witness and schedule

Explain this in one message before enabling the schedule.

Deal records stay on this device. The default witness is `https://witness.agentactioncapsule.org`, run by Action State, and is not independent of it. With a witness, periodic checkpoints send hashes, size and time. They reveal activity and parts changed, not record contents. Some actions create separately timed stamps. A witness can establish that covered records existed by a time. It cannot establish who actually acted. Without a witness the checkpoints stay local unless a host was joined.

Schedule `deal tick --wait-up-to 5m` every five minutes through the host. If the scheduler has a shorter run limit, shorten both intervals together. Never omit the wait on a scheduled poll or use `--now` for the schedule.

Where network consent is required, explain the actual scope of a standing grant, including subdomains covered by the host. An allow-once grant won't support unattended runs. A witness timeout is retried later and needs no new network grant. A network refusal or missing consent is a different problem. Check what the result says.

Joining a host is the person's choice. Show `deal host join --help` first. The host stamps many profiles together. No witness checks this profile's own log for forks, and meaningful timing depends on a separately operated witness. An immediate tick may reveal that the host acted.

A remote second reader stays off unless the person explicitly chooses it. Send only the minimal fields. Never send message text, names, contacts or card numbers. Its pass cannot clear a local pause.

For record keys and independent checks see [Expert work](expert.md).
