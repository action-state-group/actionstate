### Fixed: `deal verify --bundle` no longer calls a report it checked uninterpreted

The `x-deal-report/v0` entry now reads `pass` or `fail`, with `read_by` `capsulectl-deal` and `"report": "standalone"`, and is not listed in `not_read`. The help says what that `pass` covers: the report is signed by the party, not fixed in the deal's log, so the same key could sign a different report for the same deal.
