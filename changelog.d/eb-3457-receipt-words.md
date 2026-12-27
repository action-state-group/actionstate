<!-- changelog: CHANGELOG.md -->
### Changed
- **A deal receipt says who recorded each line** (actionstate#3457): the Checks
  list puts what failed or was not checked above the passed rows, Technical
  details counts its tests in one line, and a shared copy says whose file it is
  from and what it leaves out. A refund, money the seller pays by the deal and a
  balance left are said as what each side recorded, and a cashback step is not
  worded as a payment for the purchase (actionstate#3476).
- **A buyer's own copy says that sellers can match them** (actionstate#3567):
  one set of keys signs for every seller. The deal skill's setup says so before
  a profile is made, with the way out: a separate profile for each seller.
- **A fee on receipt is said as reported** (actionstate#3457): where the page
  does not know whose payment system reported it, the line reads "Fees reported
  as deducted from the amount sent". A fee of zero draws no line.
