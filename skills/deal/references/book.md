# Evidence requests and separate books

## Deal evidence

Use the deal profile's evidence commands for requests about deals. Establish the other party's identity independently of the request.

```sh
capsulectl --profile deal deal request --request REQUEST --responder NAME --output FILE
```

Show the exact outgoing material before transmission. These file-writing steps don't authorize sending. The person sends it unless they ask you to.

Record the response with the request record id and the expected keys.

```sh
capsulectl --profile deal deal request --for ID --response FILE --responder-key KEY --responder-checkpoint-key KEY
```

Use `--witness-directory FILE` when the copy carries witness receipts. Record an actual absence through the end of the response window with `--for ID --absent-until TIME`. A reply that failed verification isn't an absence. Never claim an unwitnessed answer was witnessed or fully checked.

For an authenticated incoming request, use `deal respond --request FILE --requester ID --output FILE` within the person's sharing policy. A referee's request for the deal belongs to the person. Show the actual material to be shared. Never transmit a private policy reason, diagnostic output or an unapproved disclosure.

`deal held` lists requests awaiting the person. `deal decline --request-digest DIGEST --output FILE` records a decline. `deal refuse` signs a refusal for a request that wasn't run and leaves no book record. Don't confuse them.

`deal compose --deal ID --member REQUEST_ID --member REQUEST_ID --output FILE` gathers the recorded outcomes. Verify copies before treating them as authentic. Preserve verification output exactly.

## Separate evidence books

A standalone evidence book requires its own trusted JSONL book profile. Never operate it on the deal profile. A request over remote book transport requires a human. Its separate command syntax isn't supplied with these deal commands. Keep that work in its authorized book environment.

Keep these boundaries when working with its inputs or results.

- Use only its documented operations. Never invent a workflow or treat basic record operations as judgments about business meaning.
- Never create or modify a scope file, Evidence Contract or licence. Never invent a relationship between a requirement and a source.
- Never write, edit or complete an Evidence Result. Preserve the judging step's document. Verify cited records and signers. A stated identity alone doesn't verify a signature.
- Never modify, summarize, reinterpret or restate verification output. Never promote a self-attestation into outside verification.
- Show the exact bytes or material to be transmitted before letting anything leave the machine. Never pass along private diagnostics.
- Acknowledge or rebut a period's Close only on the person's instruction after showing the comparison. Use their own reason and tell them the other side reads it.
- Stop for a human on an authorization, licence or plugin failure. Never install or remove a plugin yourself.
- Report `evidence unavailable` when consequential work failed to produce evidence. Stop before the next consequential action. Never infer that the underlying act failed or hide an empty record id.

A period comparison uses held records. It doesn't query the other side. A book's own link cannot establish another party's agreement. A contested Close cannot count as met. Don't combine periods across journal windows that cannot contain them.

Plan and dataset references require their actual plan. A stored digest isn't the original text. Keep private conduct Results out of bundles. Treat unsupported claims as unsupported. Give counts with denominators, not percentages.

A diagnostic page is not a sealed report and gets no public link. A dry run creates no page seal. Verify page bytes against the book separately from the embedded evidence. The page cannot check its own bytes.

Demonstrations belong on throwaway profiles only.
