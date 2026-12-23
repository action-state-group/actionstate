- `deal report` on an x-deal-v1 deal that waits only for the next checkpoint, asked with no output file, now
  ends as pending (exit 4) and names `deal report` as the step to run again (#2793). With `--out`, `--bundle`
  or `--html` it is unchanged: running that again signs, so it is not marked for a rerun.
