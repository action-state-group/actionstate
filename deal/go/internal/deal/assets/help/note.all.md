# deal note: rare and old-deal arguments

The usual arguments are on `capsulectl deal note --help` and `capsulectl deal note --kind KIND --help`. `--profile NAME` (global) names the profile; `-h`, `--help` prints help.

## On a current (x-deal-v1) deal

| argument | use |
|---|---|
| `--out FILE` | An order note (`--kind evidence` with `source` ucp_order or acp_checkout, `detail` the order) on a deal that names an adjudicator: writes the file to send the other side. Send it: they count none of your later records without it |
| `--left-open bank_account`, `--confirms bank_account` | An approval: what a yes leaves open or covers of the account a card names (`capsulectl deal note --kind approval --help`) |

## Old deals only (x-deal-v0)

A current deal refuses these kinds; use the command shown instead. Their arguments work only on a deal made by an old version.

| kind | on a current deal |
|---|---|
| act, delivered | `deal perform` |
| payment_received | `deal settle` |
| dispute | `deal dispute` |
| ruling | the adjudicator records it |
| acceptance | `deal agree` |
| platform_approval | none (and `deal offer decline` for other buyers) |

### act
`--input FILE`: `action`, `description`, `amount_minor`, `currency`, `payee`, `rail`, `reference`, `fee_minor`. `--html FILE` writes the updated receipt page.

### platform_approval
| argument | form |
|---|---|
| `--check ID` | the check of the same action (required) |
| `--platform NAME`, `--mechanism NAME` | required; lowercase letters, digits, `. _ -` |
| `--displayed-text TEXT` | required; exactly as the platform showed it |
| `--user-text TEXT` | the user's text as returned |
| `--observed-at TIME` | UTC RFC 3339; default now |
| `--amount-minor N` | amount shown, minor units |
| `--currency CUR` | currency of that amount; default the deal's |

### acceptance
`--check ID` (the offer's check), `--words TEXT` (their words, exactly), `--channel NAME`, `--observed-at TIME`.

### payment_received
| argument | form |
|---|---|
| `--terms FILE` | the buyer's settlement terms leg (a capsule file) |
| `--candidate-key-file FILE` | ML-DSA signer's public COSE_Key; repeatable |
| `--requirements FILE` | your x402 payment requirements |
| `--settle-response FILE` | x402 settlement response, unchanged |
| `--receipt FILE` | the x402 signed receipt you issued |
| `--receive-fee N` | fee deducted on receipt, atomic units |
| `--asset-scale N` | the asset's decimals, when unknown |
| `--ln-invoice FILE` | JSON with payment_hash, payee, amount_msat |
| `--ln-transaction FILE` | your wallet's inbound transaction, JSON |

### delivered
| argument | form |
|---|---|
| `--terms FILE`, `--candidate-key-file FILE` | as above |
| `--content FILE` | exactly what you handed over |
| `--content-digest HEX` | its SHA-256, when you hold only that |
| `--carrier NAME` | carrier |
| `--tracking-number TEXT` | sealed as a salted commitment |
| `--delivery-status` | pending, in_transit, delivered, failed, returned |
| `--shipped-at TIME`, `--delivered-at TIME` | UTC RFC 3339 |
| `--proof FILE` | carrier's proof-of-delivery document |
| `--resolves N` | step holding the deliver_by or perform_by obligation |

### dispute and ruling
| argument | form |
|---|---|
| `--row ID` | both: the pack row, such as price_as_offered |
| `--words TEXT` | dispute: what the buyer says was wrong |
| `--finding` | ruling: for_buyer or for_seller |
| `--referee NAME` | ruling: who rules |
| `--dispute-digest HEX` | ruling: printed by the dispute note |
| `--copy FILE` | ruling: each party's adjudicator copy (twice) |
| `--ruling-digest HEX` | ruling in the second store: printed by the first |
