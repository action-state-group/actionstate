- ARD scenario B sellers no longer tell a buyer their limits (actionstate#2167): a "held" answer carries no terms, a
  counter past a limit uses the terms file's new `counter_at` value or declines, and a `counter_at` at or past its
  limit is refused. Sparrow's battery limit is now 89% and it counters at 88%.
