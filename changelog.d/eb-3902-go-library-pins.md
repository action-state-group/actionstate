- **Go programs take agent-action-capsule/go v0.39.0, checkpointed-local-log/go v0.18.0 and capsule-evidence/go v0.19.0** (#3902). The table lists every input whose answer changes; it was made by running both library versions over the 178 record vectors and the record signature cases of agent-action-capsule, and the 289 checkpoint cases of `test/interop`; the row on the earlier form comes from the deal tests, the one on MySQL from the log library's source.

  **BEHAVIOUR CHANGES**

  | Input | Before | Now |
  | --- | --- | --- |
  | A record with verdict `errored` whose effect is `confirmed` or was only planned | passes | fails, `verdict_effect_conflict` |
  | A record with verdict `errored` and no effect | passes | passes, with the note `errored_effect_unknown`: whether the action took effect is not known |
  | A record with an unknown `domain` or `provenance` value | passes | passes, with a note that names the unknown value |
  | A record signature where the record declares a `digest_alg` that does not fit its id, or one the draft does not define (`SHA-256` written out, `SHA-512`, null) | the signature check alone passes | the signature check fails |
  | A checkpoint whose issuer claim is not a plain identifier | refused by Go, taken by Python | taken by both |
  | A deal copy, a card or a page whose checkpoint is in the earlier claims form of draft -01, as older releases wrote it | no remark | the same verdict; the checkpoint, the coverage, the membership of each record and a passing witness claim carry the finding `checkpoint_earlier_form`. An older Mesh receipt is admitted as before |
  | A MySQL book opened under a log name that matches the stored one only without upper and lower case | opened | refused, and the message names both |

  **Bytes that change:** a page made again from a copy in the earlier form differs from the one made before by that finding in the verifier's report it carries, and by the hash of that script in its content policy. The four sample pages under `plugin/go/testdata/presentation` show it. A page made from a copy in the current form is the same as before.

  **What does not change:** the verdict, the witness time and the age of a book, a deal copy, a shop's card or a witness receipt, in either form.
