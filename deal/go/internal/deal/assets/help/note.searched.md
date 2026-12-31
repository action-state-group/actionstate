# deal note --kind searched

You searched a site or app for the person.

Arguments: `--deal ID` `--kind searched` `--input FILE`

`where` (required text: the site or app), `results` (required whole number, 0 or more: how many it found).

File `searched.json`:
```json
{"where":"oakfield.example","results":8}
```
```sh
capsulectl --profile deal deal note --deal DEAL_ID --kind searched --input searched.json
```

Other kinds: `capsulectl deal note --help`. All arguments: `capsulectl deal note --help all`
