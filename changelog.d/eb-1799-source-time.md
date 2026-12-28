### Fixed

- The tau2 reader and the backfill builder keep the source's own time as given in a sealed record's `occurred_at`: a time with no zone stays one, and the record's page shows "timezone not stated". The record's own time fields, which must be RFC 3339, still read it as UTC.
