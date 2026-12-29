- The own-log report now says how many rows its import passes read from the log, as the producer states. The
  `goose-record-keeping` pack is 0.2.0 for it: it asks the holder for `statement.rows_read`, so its digest changed
  (actionstate#4186).
