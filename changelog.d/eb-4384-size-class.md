- x-deal-v1: a History card's size class now comes from the deal's total (the smaller of price times
  quantity and what the buyer's rows owe), not from one unit's price. Size classes are corrected at
  the first stamp after the update; a new card is needed to show them. Cards already made still
  verify and read as before. A deal whose offer states no price can now
  get a size class, from what the buyer's rows owe (actionstate#4384).
