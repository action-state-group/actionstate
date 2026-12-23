### Added

- `capsulectl deal found-later add`, `list` and `show` record a payment from the host's own list that
  no deal holds, as its own `found_later` record marked found later, and print its card (#2712).
- `deal audit-host` reads two more `status` values in its execution records, `declined` and `expired`,
  and lists such rows under `failed_attempts` with the failed ones (#2712).
