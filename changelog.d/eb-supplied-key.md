- `deal note` no longer takes `--key-record` or `--dmarc-record`: a mail's keys are read from DNS.
  A record sealed with a supplied key is named as supplied and does not confirm the sender.
