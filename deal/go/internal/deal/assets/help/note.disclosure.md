# deal note --kind disclosure

Something about the person that you are about to tell, or told, someone.

Arguments: `--deal ID` `--kind disclosure` `--input FILE`

| member | form |
|---|---|
| `to` | counterparty (default), platform or other |
| `who` | required for platform and other: `name`, `domain`, `email`, ... |
| `channel` | optional, as for messages |
| `fields` | required list of `{"class":...,"value":...}`; the value stays on this device |

`class`: name, phone, email, home_address, address, pickup_location, pickup_area, other_contact, credential, verification_code, payment_card, id_document. Contact details and credentials go in separate notes.

A first telling is held (exit 7, `proceed: false`): do not send it. Check it, record the answer, then note it again.

File `telling.json`:
```json
{"to":"counterparty","who":{"name":"Oakfield Supply"},"channel":"email","fields":[{"class":"email","value":"buyer@buyer.example"}]}
```
File `share.json`:
```json
{"action":"share_contact","who":{"name":"Oakfield Supply","domain":"oakfield.example"},"disclosing":["email"],"disclosing_to":"counterparty"}
```
```sh
capsulectl --profile deal deal check --deal DEAL_ID --input share.json --summary
capsulectl --profile deal deal note --deal DEAL_ID --kind approval --check CHECK_ID --choice proceed --said "Yes, give them that address." --shown-card card.txt
capsulectl --profile deal deal note --deal DEAL_ID --kind disclosure --input telling.json
```
Write the check's `card` text to `card.txt` first. If the check passed, skip the approval line.

Other kinds: `capsulectl deal note --help`. All arguments: `capsulectl deal note --help all`
