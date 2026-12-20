### Changed

- Breaking input change: a History deal row's host-formatted `money` string is refused by name ("is retired: send amount ({value, assetCode, assetScale}), which the view says itself"), alone or beside an `amount`, and is no longer drawn. Send the raw `amount` (with `amount_is_floor: true` for a band's floor); the view says it itself, so no host formats a History amount (#925, step 4 of #841).
