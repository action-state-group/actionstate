- Go, Rust and Python read the payment check reason `pending_window`: a status row whose payee
  record is still pending counts the payment check as failed once its `window_end` has passed, and
  not before. While `window_end` is unset it waits until the `latest` date of the record it hangs on.
  Nothing writes the reason yet (actionstate#713).
  A report has the sentences for a seller's record still pending.
  A report has the sentences for a seller's record still pending.
