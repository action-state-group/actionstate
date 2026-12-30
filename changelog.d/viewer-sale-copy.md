- The page no longer tells a reader that `capsulectl deal verify` reports an honest sale copy as INVALID
  (sealed_report_not_named), as v0.51.0 does: a sale's section names no sealed report. The page draws such a copy's
  records without a receipt and, since it does not check a sale's threads in full, never as "Checks passed". It
  fails a sale copy whose carried threads are not the ones it lists as present, as `deal verify` does; the other
  checks of a sale's threads are not made on the page (actionstate#4259).
