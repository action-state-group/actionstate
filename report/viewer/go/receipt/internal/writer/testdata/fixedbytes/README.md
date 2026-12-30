# Fixed bytes of the receipt writer

`fixedbytes_test.go` runs `Outputs` on `in/` and compares every file it returns
with `want/`, byte for byte.

`in/`: synthetic sources written for this test. They are not the live
`receipt_core.js`, wording packs or stylesheets, so an edit to those changes
nothing here.

`want/`, every file (all 16: five `receipt_<kind>.js`, five
`manifest-<kind>.json`, `kit.css`, `kit-dark.css` and the four under `ts/`):
written by the released writer, git tag `actionstate/v0.47.0` (19694c28d), run
on `in/`. The writers at tag `actionstate/v0.49.0` and at main b9b94ac6 wrote
the same bytes. `ts/<name>` is the output `../../ts/src/<name>`.

The refusal's message (`in/refusal/dealing.en.json`) is the v0.47.0 writer's too.

Some of the pinned bytes record what the writer does, not what is wanted: a lone
surrogate escape (`\ud800`) in an input comes out as U+FFFD, and a member of a
manifest's input `executable` block is dropped with the block. A deliberate
change to either updates `want/`.

Do not regenerate `want/` from the code under test to make a failure pass. A
difference means the written or digested bytes changed.

`edge/`: what `StripLicence`, `Fill` (values holding `$`) and `DefaultSources`
(paths written with `/`) give for the inputs written in the test. All three
files are what the same test writes at **actionstate/v0.47.0**; the branch
writes the same bytes. `strip-licence.txt` records, among the rest, that a
`/* SPDX-License-Identifier: …` comment closed on a later line loses its first
line only; a header is meant to be one line.
