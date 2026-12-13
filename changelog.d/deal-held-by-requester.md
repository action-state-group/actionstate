- `capsulectl deal respond` keeps a held request per requester, so two requesters
  sending identical bytes have two holds, each with its own decision (#1699).
  `deal decline` takes `--requester KEY`, needed only when more than one
  requester has held those bytes. A requester asking again for what was declined
  gets the same signed refusal, byte for byte, instead of an error; a refusal
  recorded by an earlier release is signed again.
