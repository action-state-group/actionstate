### Fixed: the ARD demo's countersigner

- `examples/ard/countersigner.py up` installs the countersign package (`python/countersign`) beside capsule-anchor. Without it
  every request to countersign a deal was refused (#4334). A countersigner folder made before this fix is made again.
- It now stops with an error when the service it started takes no countersign requests; before, it said that it was listening.
