# Expert work

## Record keys

`deal init --record-key ml-dsa-65` selects an ML-DSA-65 record key at creation. The default is Ed25519. Keep `record-mldsa65.seed` private and backed up.

For ML-DSA records the public COSE key is in `record-key.json`. Use the public COSE form where required for trust, preserving existing trusted keys. A candidate public key file can resolve a signature without establishing whose key it is.

A shop's History card still needs its Ed25519 signer listed among the published record keys on the shop's own domain. The ML-DSA record key alone doesn't tie that card to the shop.

## Checkpoints

A report that writes makes a missing checkpoint itself, on this computer, and sends nothing. Its `witnessed` says whether a witness has signed: only `"status": "verified"` means yes; otherwise pass on `say` and never call the report witnessed. With `--read-only` or `--dispute-readiness` a missing checkpoint is refused.

`deal checkpoint status` reads the latest checkpoint and stored witness state. `deal checkpoint proof` reads the proof. Neither contacts the witness.

For a report blocked by newer records, use [Stops and answers](stops.md). The special `tick --unless-scheduled` path is for advancing the record with consent, not a test for whether a scheduled tick is due.

A profile with journal windows uses `deal window list`, `roll`, `chain` and `respond` for inspecting placement, closing elapsed windows, producing a chain and answering requests. Use the authenticated requester and the actual pinned window.

## Daily audit

Once a day compare the host's executed tool calls, including delegated tasks, with the deals.

```sh
capsulectl --profile deal deal audit-host --executions FILE
```

Follow [AUDIT-HOST.md](../AUDIT-HOST.md) for the input and matching rules. Give `summary`, `unrecorded` and the limits of coverage. Exit 3 identifies gaps. The audit cannot prove that nothing else happened or establish the person's authority.

Use `deal found-later add --executions FILE --id ID --source SOURCE` only for an unmatched payment in that same audit period. Keep its returned card separate from deals and receipts. Its page belongs to the person alone.

## Assurance

A witness receives hashes, size and time, never deal contents. A verified receipt establishes existence by the signed time. Distinguish pending, partial, absent and failed witness evidence.

A countersignature covers one particular bundle up to its covered step. Only initiate an exchange when requested and the person accepts the chosen service's retention and publication policy.

```sh
capsulectl --profile deal deal report --deal ID --bundle FILE --withheld
```

The withheld file still identifies the operator, log, signing key, positions, times, digests, proofs and payment metadata including amounts, fees, references and status. Never include a payment preimage. A guessed record can be checked against its digest. Show what would leave before the person decides.

For a signature already obtained use

```sh
capsulectl --profile deal deal countersign --deal ID --bundle FILE --entry ENTRY --directory DIRECTORY
```

Use the command without `--entry` to inspect an existing signature. A later report refers to the original bundle. Never move the signature to a later one or imply it covers later steps. The report's grade uses the profile's trusted directory, regardless of a one-off directory used for inspection.

Name the signer the report actually resolves. Never identify them automatically as the seller, call them independent or describe the result as notarization. Self-signatures, unresolved signers and unchecked entries don't establish an outside check. Give partial coverage as “through step k of n”.

A page shows the verification available when it was written. Read the report's own assurance and what the individual copy carries separately.
