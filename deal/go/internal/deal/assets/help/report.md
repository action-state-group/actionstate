Usage:
  capsulectl deal report [flags]

Writes your receipt of one deal: what was asked, what was done, what does not match. It contacts nobody; give the file to the person.

## Before

A deal (`deal offer` printed DEAL_ID), your agreement sealed (x-deal-v1); a payment is not needed.

## Example: the receipt for the 12 chairs

```sh
capsulectl --profile deal deal report --deal DEAL_ID --html receipt.html
```
`receipt.html` is new: one page for the person alone, with private details. There is no input file. Then give them the file.

## The arguments most orders need

| argument | use |
|---|---|
| `--deal ID` | always, except with `--copy` (the page of a shared copy), which refuses it |
| `--html FILE` | the person's page; a new file |

Never send the person's own page to anyone else.

All arguments (a copy for the seller, signed or bundled records, disputes): `capsulectl deal report --help all`
