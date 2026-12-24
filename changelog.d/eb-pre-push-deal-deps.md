### Fixed

- `scripts/pre-push.sh` also runs `deal/go/internal/deal`'s plain tests when a change selects a package it imports, not only when it touches the package (#3262).
