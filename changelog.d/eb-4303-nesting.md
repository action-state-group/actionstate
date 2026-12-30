- The `actionstate-deal` crate reads an x-deal-v1 record nested 128 levels deep, as the Go and Python readers
  do, and refuses 129 (actionstate#4303).
