# deal note --kind evidence

Something that came in or that you saw: an email, a document, a page, a date that takes effect.

Arguments: `--deal ID` `--kind evidence` and one of `--input FILE`, `--email FILE`, `--object FILE`, `--object-digest HEX` (`--input` may accompany the other three).

## Members of `--input`

| member | form |
|---|---|
| `about` | required text (has a default with `--email` or `--object`) |
| `source` | required short word, such as merchant_email, seller_message, whois (with `--object` leave it out) |
| `detail` | text |
| `who` | `name`, `domain`, `phone`, `email`, `payee`, `relay_address`, `profile_id`, `domain_age_days` |
| `verified` | true or false; for an email the program sets it |
| `obligation` | `kind`: trial_conversion, renewal, cancel_window, payment_due (these need `cancel_by`), deliver_by, perform_by (these need `due_by`). Dates YYYY-MM-DD: `cancel_by` or `due_by`, `takes_effect`. `amount_minor`, `currency`, `period` (week, month, year, once), `terms` (the seller's words) |
| `resolves_step` or `resolves` | the step number (the `step` an earlier note printed) or record id of the obligation this settles |

## Other arguments

| argument | form |
|---|---|
| `--email FILE` | raw RFC 822 `.eml` with headers |
| `--key-record FILE` | with `--email` of a DKIM-signed message: the key's TXT value `v=DKIM1; k=rsa; p=...`, read instead of DNS (marked supplied) |
| `--dmarc-record FILE` | with `--key-record`: `v=DMARC1; p=...` |
| `--object FILE` | a document exactly as received, at most 4 MiB; the file is kept on this device and its fingerprint (SHA-256) is recorded |
| `--object-digest HEX` | only the SHA-256, 64 lowercase hex, when you do not hold the file |
| `--object-type NAME` | required with either: lowercase, digits, `.` and `-`, such as delivery.proof |
| `--octets` | as-transmitted (default) or jcs; delivery.proof takes as-transmitted |
| `--headers FILE` | the carrier's status line and header lines as received |
| `--html FILE` | with `--email`: also write the updated receipt page, a new file |

Objects are for a deal where the person buys.

## Example: the seller's invoice email

Save the email with all its headers, as received.

File `invoice.eml`:
```
From: Oakfield Supply <billing@oakfield.example>
To: buyer@buyer.example
Subject: Invoice INV-7302
Date: Wed, 30 Dec 2026 15:00:00 +0000
Message-ID: <inv-7302@oakfield.example>
Content-Type: text/plain; charset=utf-8

Invoice INV-7302
12 chairs at 45.00 USD
Total: 540.00 USD
Payment term: net 14
```

File `invoice.json`:
```json
{"about":"invoice INV-7302","source":"merchant_email","detail":"540.00 USD, net 14"}
```
- `about` (required): what it is. `source` (required): a short word, such as merchant_email. `detail` (optional): text. Other members: `who`, `verified`, `obligation`, `resolves_step`, `resolves`.

```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind evidence --email invoice.eml --input invoice.json
```

A delivery note that came by email is the same call with its own `.eml` and `about`. `--input` is optional with `--email`. The output's `dkim`, `merchant_signed` and `merchant_says` say whether the seller's domain signed the email; an unsigned email is still recorded. An email that confirms an order also needs `--read-as` with your reading of it; the refusal prints the shape. If DNS cannot be reached, the answer says whether the email was held or nothing was recorded.

## Example: a date to watch

File `window.json`:
```json
{"about":"free cancellation of order OF-5190","source":"seller_message","detail":"free until 6 January","who":{"name":"Oakfield Supply","domain":"oakfield.example"},"verified":false,"obligation":{"kind":"cancel_window","cancel_by":"2027-01-06","takes_effect":"2027-01-06","amount_minor":54000,"currency":"USD","period":"once","terms":"Free cancellation until 6 January"}}
```
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind evidence --input window.json
```
The date is recorded, not enforced. To settle it later, put the printed `step` in `resolves_step` (STEP):

File `resolved.json`:
```json
{"about":"order OF-5190 kept, nothing to cancel","source":"seller_message","resolves_step":STEP}
```
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind evidence --input resolved.json
```

## Example: a signed delivery note as a file

File `delivery-note.txt`:
```
Delivery note DN-5519: 12 chairs received.
```
File `dn.json`:
```json
{"about":"delivery note DN-5519"}
```
File `headers.txt`:
```
HTTP/1.1 200 OK
Content-Type: text/plain
```
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind evidence --object delivery-note.txt --object-type delivery.proof --octets as-transmitted --headers headers.txt --input dn.json
```
Only the hash known:
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind evidence --object-digest 9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08 --object-type delivery.proof
```

## Example: a signed email checked against a supplied key

`signed-invoice.eml` is the seller's DKIM-signed message as received.

File `dmarc.txt`:
```
v=DMARC1; p=reject
```
`dkim.txt` holds the TXT value of the signer's key record.
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind evidence --email signed-invoice.eml --key-record dkim.txt --dmarc-record dmarc.txt
```

Other kinds: `capsulectl deal note --help`. All arguments: `capsulectl deal note --help all`
