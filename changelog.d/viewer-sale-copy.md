- The page no longer tells a reader that `capsulectl deal verify` reports an honest sale copy as INVALID
  (sealed_report_not_named), as v0.51.0 does: a sale's section names no sealed report. The page draws such a copy's
  records without a receipt and, since it does not check a sale's threads, never as "Checks passed"
  (actionstate#4259).
