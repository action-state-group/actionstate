<!-- SPDX-License-Identifier: Apache-2.0 -->
# The ARD run's receipts (capsule-viewer#680, #682)

Maya's three receipt pages from Steven's ARD Goose run of 2026-11-29 (Joes-Mac-mini, `setup.sh --main`, capsule-viewer `99c6fc0b`),
as the pages carried them: each `*.bundle.json` is the page's bundle and each `*.verify.json` is the verifier report
(`capsule-cli-result/v1`) the page was given. Test data and keys; no real money. The pages came from the page copies the run
kept (`~/.config/ard-commerce-demo/pages/`), read from Sherlock2's share `research/ard-goose-run-2026-11-29/party-pages/`.

| File | The page | What it shows |
|---|---|---|
| `kestrel-paid-short` | the Kestrel deal (dde508ff) at 18:14, after Maya's payment and Kestrel's 150-of-200 delivery record, before the dispute | the seller said delivery was not met, the holder has not said; the payment row reads "not due" in the report |
| `kestrel-ruled` | the same deal at 18:32, after the adjudicator's ruling | a final ruling of not met; the payment row reads "waiting" |
| `alder-clean` | the Alder deal (954bfe25) at 18:37 | the seller said delivery and payment were met, the holder has not; both rows read "waiting" |

They live apart from `../deal-v1/`: the anti-hardcode test keeps every literal of that directory out of the receipt's code and
pack, and these records carry words (`delivered`, the verifier's name) the code legitimately says. The tests that read them are
`ts/test/receipt-deal-v1-headline.test.ts` and `ts/test/receipt-page-checks-headline.test.ts`.

## Both parties' copies of one ruled deal (actionstate#2404)

`kestrel-replay-buyer` and `kestrel-replay-seller` are the buyer's (Maya) and the seller's (Kestrel) own keep copies of one
two-party replay of the same deal, taken after the adjudicator's final ruling of not met: `examples/ard`'s `demo.Script`
as `test/recovery-eval/fixtures/ard/gen.py disputed` runs it (simulated rail, offline, no witness, test keys), with the
`capsulectl-deal` built from that checkout (repository commit d884d64e0), then `deal report --bundle` in each party's home
and `deal verify --bundle` for the `*.verify.json`. No export of the 2026-11-29 run holds the seller's side, so these are
a new run with their own deal id and digests. The page calls the ruling provisional, as it does while the 7-day
challenge window it states is open at the report's `as_of` (evidencebook#2557); `kestrel-ruled` is unchanged. `ts/test/receipt-ruling-line.test.ts` reads them.

