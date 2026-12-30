- `deal.Store.Agree` of an offer other than the one agreed is refused (`CodeAgreeOtherOffer`, a
  `ConflictError`): an offerer can reuse a deal id, and the call returned the first offer's agreement as
  if it were the second's. The deal's row now names the offer agreed to, also when another was received
  first (actionstate#3791).
