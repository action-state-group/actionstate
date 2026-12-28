`scripts/build-core-main.sh` fetches capsule-evidence from GitHub, not through the Go module proxy and checksum database, so a proxy timeout on a commit version no longer fails the build (#3874).
