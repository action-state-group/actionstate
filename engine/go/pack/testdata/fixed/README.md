# Fixed bytes of the pack compiler

`fixed_bytes_compile_test.go` compiles every source of `in/` and compares, in
`want.json`, what each gives: the refusals in order, or the SHA-256 of every
file written and of the summary. The model cards come from the test's stub, not
from a capsulectl.

`in/`: copies of pack sources as they stood when this test was written, so an
edit to a pack changes nothing here. `eu-broken.yaml`, `eu-broken-shapes.yaml`
and `eu-words.yaml` are variants of the EU AI Act one, made to reach its field
checks and optional words.

`want.json` was written by the compiler of git tag `engine/go/v0.51.0`, whose
`engine/go/pack` is the one this test was written against. A deliberate change
of output rewrites it with `EB_WRITE_FIXED=1 go test ./pack`.
