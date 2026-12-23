- The demo prints each ruling entry in capsulectl's words, which now name the witness and give the
  checkpoint time in the reader's zone (#1787).
- The copies whose owner has an export are gone (#1790): the demo reads the hosted witness from
  `deal witness`, the report cards come from `book report cards`, and a live or admission pack is
  checked by its evaluator's loader (`capsule-engine packs validate` and `admission validate`).
  `pack_compile.py` therefore needs capsule-engine to validate or compile those two kinds: the Go
  command on PATH or in `CAPSULE_ENGINE`, and the Python package (`engine/python`) or
  `CAPSULE_LIVE_ENGINE`.
