### Fixed

- A page opened as a file names that file in its re-check command, also after it was renamed or copied (actionstate#3331).

### Changed

- The technical details section leads with the result (what failed, the counts, what was not checked), then the bundle digest and the re-check command with Copy; every other part is folded under its heading (actionstate#3307).
- A verifier's failure is counted when no other check failed, so the totals never say none failed over it; a page with failures of its own says the file's and the page's apart under the totals; the re-check command wraps at its spaces on a narrow screen (actionstate#3307).
