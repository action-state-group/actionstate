- `deal shop open` says in `order.payment` how an order is paid at the shop: the ways
  to pay that the shop's UCP profile lists, or that the payment at a test shop
  this tool can order from is simulated. Else it says that no page was read that says it,
  and names the pages to read before the person is asked.
  It also tells the assistant how to read a checkout page that a "Buy" button's GET
  form leads to, and to stop and tell the person if that page says that an order was
  placed. These are words to the assistant: the tool doesn't notice such a page itself.
- The card no longer counts such a page among those whose address came neither from
  the shop's pages nor from the person.
