# Port parity

Go is the full implementation. The Rust crate follows the Go APIs the Mesh
plugin calls, and the Python package is frozen (no new verbs except the
shelf's; see [#191](https://github.com/action-state-group/evidencebook/issues/191)).
[PORT-PARITY.tsv](PORT-PARITY.tsv) lists, for every exported top-level Go func,
type and var of `dealprofile`, `dealprofile/xdealv1` and `rowstatus`, where
its Rust and Python twin stands. Constants and methods belong to their type's
or feature's row. The store core (the former root package) and the `adapter`
packages are capsule-evidence's, and their rows are in its
[docs/store/PORT-PARITY.tsv](https://github.com/action-state-group/capsule-evidence/blob/main/docs/store/PORT-PARITY.tsv).

| Status | Meaning |
|---|---|
| `ported` | A public twin exists, possibly under another name (an associated constructor, a constant, an enum variant, one trait standing for several Go interfaces, or a Python dict form). A private or crate-internal item is not a twin. The first pass was a name match, then checked by hand; it can still be wrong in either direction, so confirm before relying on a row. |
| `frozen #N` | No twin. Issue #N, labelled `frozen-port:rust` or `frozen-port:python`, (or its "Port" comment, for the issues that predate this table: #131, #140, #192, #618, #619) names the Go entry points, the vectors a port must replay and the frozen status. |
| `needed-by-mesh #N` | No twin, and the Mesh plugin (`Mesh-LLM/capsules-plugin`) calls it. Not frozen. |
| `not needed` | No twin is wanted: a Go sentinel error that each language reports through its own error type, or a Go struct type for data that Python reads as plain dicts (`dealprofile`, `dealprofile/xdealv1`, `rowstatus`). |

## A case one reader does not have

A case of a shared set (a vector, a transcript, a fixture, a differential input)
may carry `"readers": ["go","python"]`, the readers that have it: `go`, always
listed, `python` and `rust`. Without the member every reader has the case. Where
a case is a whole file with no object to hold the member, the list is the
content of `<file>.readers` beside it. A set Go writes is marked in the Go code
that writes it.

A reader that is not listed still reads the case and must refuse it, naming what
it refuses; a case is never skipped, and a "valid" from that reader fails.

- Rust's replay tests read a marked case through
  `deal/rust/tests/support/readers.rs`, which checks every x-deal-v1 record the
  case holds and then makes the set's own call, and print how many cases of each
  list are not Rust's. They cover the x-deal-v1 fixtures, the `testdata/deal-v1`
  sets the integration tests replay, `testdata/x-deal-v1-mldsa` and
  `testdata/row-status`. A marked holder transcript is replayed until Rust
  refuses a record it seals or a receive Go took. A marker in any other set fails
  `deal/rust/tests/shared_readers.rs` until its Rust replay requires the refusal,
  except in a file Rust does not read at all, which that helper names
  (`NOT_READ`). Nothing requires Rust to read a new shared file.
- The x-deal-v1 and subject differentials (`test/interop/readers.py`) ask a
  marked case as written, never mutated, and print the count. The row status
  differential draws no input from a shared set.

The x-deal-v1 schema Rust vendors is the last one Rust reads, pinned by its
digest in `deal/rust/tests/deal_v1_fixtures.rs`, not compared with Go's: there
is no Rust port of new function until Go's simplification, hardening and
adoption are done.

One scoped exception to that freeze: the optional `received_history` member of
an x-deal-v1 `verdict` body (evidencebook#666) is read by Go, Rust and Python
alike, schema copies and types table included, so a release of one language
never refuses a verdict another writes (Ethan, 2026-11-25: "所有需要都修了吧，
没必要留一个雷", fix every place that needs it and leave no landmine). It
covers that member only. The same holds, for the same reason, for the optional
`seller` member of an x-deal-v1 `intent` body (evidencebook#1031): the vendored
schema copies then had to match Go's byte for byte, so a Rust or Python reader that
took the schema without the type would refuse an intent its own schema admits.
And for the optional `rules_input` member of an x-deal-v1 `verdict` body
(evidencebook#1379), read by all three before any writer emits it.

The two members `selling_rules` and `selling_rules_note` that Go writes into a v1
report's `report` object (actionstate#4589) need no port: Rust and Python already
return that object whole (`Report.text`, `ReportRead.report["report"]`), and
neither draws a report. A program that draws one from them says the sentence, as
the profile's PROFILE.md has it.

`TestPortParity` (`test/interop/port-parity`, run by `go test ./...` in `test/interop`) fails when an
exported API has no row, a row names an API Go no longer exports, or a status
is not one of the four forms. When you add a Go API, add its row; when you port
one, change the status to `ported` and close its issue's entry.
