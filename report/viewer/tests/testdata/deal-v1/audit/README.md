<!-- SPDX-License-Identifier: Apache-2.0 -->
# x-deal-v1 audit copies

Written for capsule-viewer#539 (evidencebook#1058 items 2 and 3) by a throwaway test in evidencebook at `8c2a51c8` (main with #1113 and #1115), kept here as `generator.go.txt` (`CV539_OUT=<dir> go test ./internal/deal/ -run TestCV539` in `capsulectl/internal/deal`). Each `*.bundle.json` is what `capsulectl deal report --share audit --to <reader> --bundle FILE` wrote for the buyer's deal; each `*.verify.json` is what `capsulectl verify --bundle` printed for it (VALID). Synthetic parties, generated keys, so record ids and keys differ between files.

| File | What it is |
|---|---|
| `clean.*` | A deal both sides said met, settled (4500 USD minor, "Oak desk lamp", quantity 1). The offer names no `ask`, so the copy carries the offer (item and quantity). |
| `ask.*` | The same deal whose offer names an `ask` (a way to contact whoever made the offer): the audit copy leaves `book.offer` out. |
| `ruled.*` | A disputed deal with the adjudicator's final ruling against the seller (`paid_as_agreed` not met). |
| `ard-ruled.*` | The ARD demo's ruled deal (Maya, the buyer, against Kestrel Print: delivery not met, ruled against the seller), paid on the simulated Lightning rail. The copy carries the settle leg's `payment_ref` whole, as signed (evidencebook#1120, PR #1122). Made as the paragraph below says. |

`clean`, `ask` and `ruled` have no payment leg: when they were made, `--share audit` refused any deal with one (evidencebook#1120, fixed by evidencebook PR #1122 at `5e231e2a`).

`ard-ruled.*` was made on 2026-12-01 with `capsulectl-deal` and `capsule-engine` built from evidencebook main `15a30d9e` and capsule-engine main `6513c44e`, and the ARD demo at evidencebook-skills main `95c18368` on the simulated rail (`ARD_WITNESS=off`; scratch home `$H`, other variables as `demo.py --help` lists them):

```
python demo/ard/demo.py seed --home $H
python demo/ard/demo.py run --auto --home $H
HOME=$H/maya XDG_CONFIG_HOME=$H/maya/.config capsulectl-deal --profile ard-maya report --deal deal-caf9ab2698387685 --share audit --to "Outside Auditor" --bundle ard-ruled.bundle.json
capsulectl-deal verify --bundle ard-ruled.bundle.json > ard-ruled.verify.json   # VALID
```

`run --auto` ends at its countersign step, which this needs no part of (the countersigner was not started); both deals are complete before it. The deal id is this run's own. Each signed record carries the holder's capsulectl profile name as `operator` (`ard-maya`, `ard-kestrel`, `ard-adjudicator`), which the page's record view shows; that is capsulectl's output, kept byte for byte (evidencebook#1194).
