- `capsule-engine`: a command that exits 2 now also prints one `capsule-cli-result/v1` failure object on stdout
  (`invalid_input`, or `operation_failed` for a failure of the engine's own step). The exit status and the stderr
  line are unchanged, and nothing from the request is in the object. (actionstate#3141)
