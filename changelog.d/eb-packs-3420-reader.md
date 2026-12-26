- `deal/go/readiness` (actionstate#3420): reads the facts a dispute readiness pack asks for from a deal file (a
  sealed report and its x-deal-v1 extension, verified, offline) and answers, for one dispute reason and side,
  ready, missing (each fact with what to get), not evaluable or "does not apply to this payment". No command
  calls it yet.
