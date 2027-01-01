# Reports and copies

Use the receipt offer in [SKILL.md](../SKILL.md). Otherwise show a report when requested. Use the current deal id and the appropriate audience.

## The person's copy

`deal report --deal ID --html FILE` writes the existing private receipt page. `--bundle FILE` keeps the Evidence Bundle. `--out FILE` also seals the signed report on v1. For an inspection that must write nothing use `--read-only`.

Read the result before presenting it. Give `say` unchanged through its final details line. Deliver `attach` next with only `attach.label`. Never combine the page with buttons.

For a request to list deals, use the returned `say` lines in order. Use `--since` and `--until` for a requested range and give the range summary first. Find a particular deal by its description. Never use a remembered outcome, show journal ids as deal names or add your own explanation of a seal.

A report reads the records held by this side. The other side may hold different records. A payment check compares recorded legs, not the payment service itself. No signed second side means a one-sided record. A settled v1 deal means settled as the agent's records show. A row's `not_due` is about its date, not about money: when `row_notes` says the payment is recorded as settled, say that, never that it isn't due yet. Where the note calls it a test payment, say no money moved. The person's recorded answer is not their signature.

Report what the particular record establishes. Don't guarantee safety, fraud prevention, legal proof or complete coverage of the agent's actions. Using this skill is advisory, not enforced: the record cannot make an agent record or check anything. A locally signed record cannot establish who typed the words. A witnessed checkpoint establishes existence by its verified time. Never claim witnessing at the moment of purchase.

For a missing checkpoint use [Stops and answers](stops.md). For assurance and countersignatures see [Expert work](expert.md).

## Someone else's copy

Only on request, for the other party:

```sh
capsulectl --profile deal deal report --deal ID --share counterparty --to NAME --bundle shared.json
```

For a page of that shared bundle use `deal report --copy shared.json --html shared.html`. Verify a deal copy with `deal verify --bundle FILE` before treating it as authentic. A generic presentation isn't a substitute for deal verification.

Never send the private page or bundle. Never publish or host a copy yourself. A file for the other party goes to the person to send unless they explicitly ask you to send it. Give `share.item_name_notice` before delivery when present. A copy for a dispute is run by the person, not you. Make an auditor's copy only when the person asks for one: the same command with `--share audit`. When the offer names the shop's refund page, it writes nothing the first time, answers `proceed: false` and gives a sentence under `say`: this reader will see where the person bought. Tell the person that sentence and stop until they answer. If they object, make no copy. If they are fine with it, run it again with `--shop-address-told` and the address in `shop_address`.

The person's own email receipt, when explicitly requested, can be written with `deal report --deal ID --email FILE`. Use only the host's own email tool and the person's own address. Never paste it elsewhere or send it through another service.

`deal disclosures --deal ID` is for private inspection only. Leave its output out of any share.

## History

Use `deal history --deal ID --to NAME --out FILE`, repeating the selected ids. Before including payments, tell the person the file would disclose amounts and payment references. Show the returned question. Only on their yes repeat with `--with-payments`, excluding any deal the answer refuses. On a no give `ask.hold_say`. Don't seal a separate approval for this question.

The commerce card is the History card. Use `deal standard-history show` to read the profile's declaration. Do not ask for another service's inference card.
