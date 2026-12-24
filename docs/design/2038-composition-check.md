# The composition capsule check (actionstate#2038)

**Result: not passed. PR 10b is not filed; the build ships without a composition capsule** (design note 3.5).

Checked: the seller's signed `commerce.deal` record of one completed UCP purchase against the WHAT slot rule of
[draft-mih-sato-agent-accountability-composition-02](https://www.ietf.org/archive/id/draft-mih-sato-agent-accountability-composition-02.txt):
"the signed payload MUST cover the adjacent profile's label, the referenced record's identifier, and a digest of the
exact referenced bytes". The tests are `examples/ard/tests/test_composition_check.py`.

| The rule asks | Completed checkout | AP2 checkout mandate |
| --- | --- | --- |
| Signed | yes: the signature covers `capsule_id`, which covers `references` | yes, the same |
| Profile label | partly: `type` `ucp.checkout`, no version | partly: `type` `ap2.checkout_mandate`, no version |
| Record identifier | no: only the digest (the checkout's id is inside the digested object) | no: only the digest |
| Digest of the exact bytes | partly: over the JCS form of the answer, and no bytes are kept as the referenced ones | no: over the mandate string's quoted JSON form, not the mandate's bytes |

By slot (the mapping is provisional):

| Slot | State | What would carry it |
| --- | --- | --- |
| WHAT | partly met | the deal record; it signs both references, without identifiers |
| CAN | partly met | the checkout mandate, named by the deal record as above |
| WHO | open | Maya's approval record; the seller's deal record does not name it |
| AUDIT | open | a witness stamp or a ruling says when a record existed or how a dispute ended, not that a limit was enforced at run time |

What would change the result: each reference gains the cited record's identifier, the mandate is digested over its own
bytes, and each label carries its version. Those are changes to the record's form (AAC UCP extension section 6), not to
the demo alone.
