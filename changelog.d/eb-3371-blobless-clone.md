<!-- changelog: CHANGELOG.md -->
- The ARD demo set-up clones its two checkouts without the history's files (`--filter=blob:none`), which git
  fetches as they are needed: a fresh set-up no longer downloads about 1.7 GB twice (#3371).
