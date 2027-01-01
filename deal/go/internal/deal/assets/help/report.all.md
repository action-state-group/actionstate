# deal report: the other arguments

`--deal` and `--html` are on `capsulectl deal report --help`. `--profile NAME` (global); `-h`, `--help`. Output files must not exist yet. Run `deal tick --unless-scheduled` first if asked.

## Your own records

| argument | use |
|---|---|
| `--out FILE` | also seal the report and write it signed |
| `--bundle FILE` | write the Evidence Bundle (for `deal verify --bundle`) |
| `--withheld` | with `--bundle`: the form without contents, to ask a countersigner to sign |
| `--read-only` | write nothing: no file, nothing sealed |
| `--guest-run` | with `--html`: only where the host takes no disputes; the page says so |
| `--witness-directory FILE` | with `--html`: a `witnesses.json` to check your witness time against |
| `--terms-pack FILE` | a deal pack's compiled.json, only when the offer names a terms pack |
| `--judged FILE` + `--judged-pack FILE` | with `--html`, settled deal: add the rows of an Evidence Result, judged with that compiled pack |

```sh
capsulectl --profile deal deal report --deal DEAL_ID --out report.signed.json
capsulectl --profile deal deal report --deal DEAL_ID --bundle mine.bundle.json
capsulectl --profile deal deal report --deal DEAL_ID --withheld --bundle withheld.json
capsulectl --profile deal deal report --deal DEAL_ID --html guest.html --guest-run
capsulectl --profile deal deal report --deal DEAL_ID --read-only
```
File `witnesses.json`:
```json
{"witnesses":[]}
```
```sh
capsulectl --profile deal deal report --deal DEAL_ID --html witnessed.html --witness-directory witnesses.json
```

## A copy for someone else (only when the person asks)

| argument | form |
|---|---|
| `--share` | keep (default), counterparty, adjudicator, audit |
| `--shop-address-told URL` | with `--share audit`: the address of the shop's refund page the person was told this copy shows its reader; without it such a copy is not written |
| `--to NAME` | who the copy is for; needed with a shared copy, which also needs `--bundle` or `--out` |
| `--copy BUNDLE` | with `--html` and no `--deal`: draw the page of such a shared bundle |

```sh
capsulectl --profile deal deal report --deal DEAL_ID --share counterparty --to "Oakfield Supply" --bundle shared.json
capsulectl --profile deal deal report --copy shared.json --html shared.html
```

## Disputes

| argument | form |
|---|---|
| `--dispute-readiness REASON` | 10.4 or fraud, 13.1 or not-received, 13.3 or not-as-described, 13.6 or credit-not-processed, 13.7 or cancelled. Writes nothing |
| `--json` | with it: one JSON object |

```sh
capsulectl --profile deal deal report --deal DEAL_ID --dispute-readiness not-received --json
```
With a referee named in the agreement:

| argument | form |
|---|---|
| `--include-tracking-numbers` | with `--share adjudicator`: the person agrees the copy may carry them |
| `--referee-account yes\|no` | referee's copy: may it show the account number in a payment reference (the person's answer) |
| `--ruling FILE` | a ruling file as received; repeatable |
| `--binding FILE` | with `--ruling`: a controller-binding record for the adjudicator's key; repeatable |
| `--revocation FILE` | with `--ruling`: a revocation of such a binding; repeatable |

## Old deals only (x-deal-v0); refused on a current deal

| argument | use |
|---|---|
| `--email FILE` | write the receipt as a ready-to-send `.eml` |
| `--from-bundle FILE` | render from an earlier bundle file |
| `--directory URL_OR_FILE` | with `--from-bundle`: countersigner directory |
| `--include-agent-claims` (also `--include-unauthorized-claims`) | with `--share adjudicator`: show every claim your agent made |
