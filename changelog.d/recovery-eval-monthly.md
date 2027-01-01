- The agent-recovery eval no longer has a release gate: `scripts/check-release-set.sh` does not take `RECOVERY_EVAL`
  (no workflow set it), and the loop repository runs the eval monthly. Three decline seeds also accept an answer that
  says in its own words what is wrong and that the person decides (#3171, #2428).
