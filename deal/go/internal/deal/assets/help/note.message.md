# deal note --kind message

One message of the conversation about the deal.

Arguments: `--deal ID` `--kind message` `--input FILE`

| member | form |
|---|---|
| `from` | required: counterparty, user or agent |
| `text` | required: the message |
| `channel` | marketplace, web, sms, phone_call, email, app_chat, whatsapp, telegram, signal, in_person, other; default: the deal's |
| `who` | `name`, `domain`, `phone`, `email`, `payee`, `relay_address`, `profile_id`, `domain_age_days` |
| `sent_at` | when it was sent, UTC RFC 3339, not in the future |

A message from `agent` that states the person's limit or floor is refused.

File `message.json`:
```json
{"from":"counterparty","channel":"email","text":"Your 12 chairs ship on 5 January.","sent_at":"2026-12-30T15:00:00Z","who":{"name":"Oakfield Supply","email":"billing@oakfield.example"}}
```
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind message --input message.json
```

Other kinds: `capsulectl deal note --help`. All arguments: `capsulectl deal note --help all`
