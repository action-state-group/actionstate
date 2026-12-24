### Added

- **A release scans every Go module for reachable vulnerabilities before it builds its assets** (#3053). The release workflow runs the same `govulncheck` script as CI, on the commit being released, and stops when a scan finds one or cannot run.
