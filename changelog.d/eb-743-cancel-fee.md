- A cancellation fee is taken from a refund only when the buyer cancelled: with the buyer's accepted
  cancel request on record, a refund on a cancel check that states a fee sends the amount less the fee.
  Both the request, held, and the seller's acceptance are needed; `deal settle --sent` shows the sum
  before it sends, and a refund above the amount before the fee is refused.
  With no accepted request no such refund is sent; refund in full with a check that states no fee
  (actionstate#743).
  A report says both sums when a refund gave back more than was owed.
