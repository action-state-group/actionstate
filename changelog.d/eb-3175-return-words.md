- Deals (#3175): `deal perform` of a return or a receipt needs no `--check`. A buyer's return then rests on the person's
  own words, sealed first as their message (`deal note --kind message`, from user) a plain answer that it is used or
  unused (anything else is asked again); one message covers one return, and the return record commits to its words. A seller's receipt needs neither.
  The ARD demo returns this way (`ard_return_item` takes the person's words), so a receipt no longer shows a pause
  or a "Confirm" about a return the person asked for.
