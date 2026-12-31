# deal note --kind couldnt

Something stopped you.

Arguments: `--deal ID` `--kind couldnt` `--input FILE`

`reason` (required): sign_in_required, out_of_stock, cannot_ship_here, blocked, payment_declined, site_error or other. `detail`: required with other, not allowed otherwise. `who` (optional).

File `couldnt.json`:
```json
{"reason":"other","detail":"the order form rejected the billing address","who":{"name":"Oakfield Supply","domain":"oakfield.example"}}
```
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind couldnt --input couldnt.json
```

Other kinds: `capsulectl deal note --help`. All arguments: `capsulectl deal note --help all`
