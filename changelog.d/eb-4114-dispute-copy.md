- **`deal report --share dispute` makes a copy of one deal for one named decider**
  (actionstate#4114). With `--to NAME` (and `--reader-key HEX` when the person has one),
  `--reason CODE` and `--bundle FILE`, it first shows who the copy is for, what it will hold
  and what it will say about each point of the card rules, and writes nothing. After the
  person's yes, the same command with `--confirm ID` records the yes and writes the file.
  A changed reader, reason, file or record needs a new yes, and the other party of the deal
  is refused as the reader.
