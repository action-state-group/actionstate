# Judging a deal

Only when the person requests a report, the deal's report says `settled:true`, and they have named the judging model, consider adding judged rows. Never judge before payment or as a condition of paying. Do not introduce judging into an ordinary receipt offer.

Use the authorized judging workflow only when the matching project checkout and the person's login are available.

1. Make a new private working directory for this run. Obtain this deal's own bundle with `deal report --deal ID --bundle FILE`.
2. Stop if the bundle cannot be written. Verify it with `deal verify --bundle FILE`. Give the verification result unchanged. Never skip verification or judge a different bundle.
3. Have the authorized judging workflow use that exact bundle, the requested model and the matching compiled rules pack. Preserve its Result unchanged. The supplied deal command set provides a way to display a Result, not a command to run a model judge.
4. Show the report's own rows first. Under “How a model judged this deal” separate the following.

| Section | Include |
|---|---|
| The model's answers | Rows with `x-judge-pin.pin_digest`, with their verdicts |
| Answered by code checks | Recomputed rows with their verdicts |
| Not judged | Other rows, with their rationale and no verdict |

Use the verdicts Met, Not met, Could not tell or Does not apply as the Result warrants.

Add the same rows to a new private receipt page.

```sh
capsulectl --profile deal deal report --deal ID --html FILE --judged RESULT --judged-pack PACK
```

If page generation fails, the list in chat stands. If judging fails, give the original report and say “The model couldn't judge this deal. Your report is complete without it.”

Judged rows never change the agreement, report rows, outcome or sealed evidence. Never send the judged private page as a shared copy.
