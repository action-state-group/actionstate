- `capsulectl book backfill run` writes into each import pass how many entries it committed for the first time
  (`newly_recorded`), and refuses to read a pass whose number is not the entries it lists. The `goose-record-keeping`
  pack is 0.2.0 and asks for that number only, so its digest changed; the own-log report says how many entries of the
  log it covers, in the owner's name, when every pass carries one (actionstate#4186).
  An older version of the import timeline page refuses a record with a member it does not know, so it can't show
  new imports.
