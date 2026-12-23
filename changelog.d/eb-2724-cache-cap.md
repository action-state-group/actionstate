- The local checks no longer fill the disk: `scripts/skills-check.sh` keeps its cache under 40 GB (`CHECK_CACHE_MB`),
  least recently used first, and it and `scripts/pre-push.sh` remove the work folders that killed runs left (#2724).
