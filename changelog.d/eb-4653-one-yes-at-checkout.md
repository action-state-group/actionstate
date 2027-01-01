- `deal shop checkout --input` no longer asks a second time for a yes the person
  gave, when the assistant wrote the disclosure note first: it uses that note if
  it is the deal's last step, holds the same details, gives its `channel` as
  the web (`web checkout`, `web_form`, `checkout` and `online` in such a note now count as `web`) or
  not at all, and opened no checkout yet. `deal shop order` takes no note
  with another channel either.
  The help, `deal shop open` and the skill say that the command writes the note.
- `deal shop checkout --check` prints the whole `deal settle --sent` command, with
  the payment reference type and the shop's origin, and refuses a check that holds
  a payment reference, as no payment link can be given for it.
