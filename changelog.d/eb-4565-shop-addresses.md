- `deal shop fetch` reads a shop that names its pages in its own way:
  - no address is refused for the names in its query any more. A read carries no
    cookie of the held cart, at a test shop too, so it can't change that cart;
  - it goes to where the shop sends the reader on, within the same shop;
  - once a deal is recorded, it reads the front page, links of the pages it read
    here and addresses the person gave (at a test shop also the product list),
    and asks about any other. An address that stands in a message filed in a deal
    asks, unless a page of the shop links it or it is the front page of a seller
    of an earlier deal;
  - the deal's record commits to where each address was found and to the digest
    of the full address, and the card of a check says how many were neither on the shop's
    pages nor in the person's words.
- `deal shop cart` says when a shop doesn't offer its simulated payment, and
  `deal shop order` checks it again before it sends the address.
