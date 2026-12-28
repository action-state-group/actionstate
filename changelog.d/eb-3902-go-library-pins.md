- **Go programs take agent-action-capsule/go v0.39.0, checkpointed-local-log/go v0.18.0 and capsule-evidence/go v0.19.0** (#3902). The table lists every input whose answer changes; it was made by running both library versions over the 178 record vectors and the record signature cases of agent-action-capsule, and the 289 checkpoint cases of `test/interop`.

  **BEHAVIOUR CHANGES**

  | Input | Before | Now |
  | --- | --- | --- |
  | A record with verdict `errored` whose effect is `confirmed` or was only planned | passes | fails, `verdict_effect_conflict` |
  | A record with verdict `errored` and no effect | passes | passes, with the note `errored_effect_unknown`: whether the action took effect is not known |
  | A record with an unknown `domain` or `provenance` value | passes | passes, with a note that names the unknown value |
  | A record signature where the record declares a `digest_alg` that does not fit its id, or one the draft does not define (`SHA-256` written out, `SHA-512`, null) | the signature check alone passes | the signature check fails |
  | A checkpoint whose issuer claim is not a plain identifier | refused by Go, taken by Python | taken by both |

  **What does not change:** a book, a deal copy, a shop's card or a witness receipt whose checkpoint is in the current form reads as before, and one in the earlier form of draft -01, as older releases wrote it, still reads the same as one in the current form.
