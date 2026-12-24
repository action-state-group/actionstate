- **A seller's second buyer for one item reference is now refused** (#2716), at that buyer's `deal check`
  of the commit, once `capsulectl-deal` and the rules checker it runs (`capsulectl-actionstate`) are built with
  the engine pinned here; with the earlier pin, `deal offer --item-ref` did not stop the second sale. A profile
  that pins the checker's hash has to pin the new checker again after the upgrade.
