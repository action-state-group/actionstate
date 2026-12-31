- `deal shop order` without `--input` reads the order of a check again, at any
  shop, before and after the payment settled, and keeps the order's status page.
  It never places an order, and an answer with payment data is not kept. A
  settled shop folder stays for 120 days, without its session, and only reads.
- An answer over a shop's UCP interface is kept with its status line and, when
  it is signed, with the headers its signature is checked with. No other header
  is kept, and a copy of the deal for others holds none of them.
