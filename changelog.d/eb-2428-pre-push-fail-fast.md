- `scripts/pre-push.sh` stops at the first failed step (the skills check at its first failed job) and lists the failing tests
  last; `--keep-going` runs everything. Steps whose own files changed run first (#2428).
