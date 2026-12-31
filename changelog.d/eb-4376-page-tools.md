### Added

- `capsulectl deal shop browser`, `deal shop page` and `deal shop submit`: at a test shop on this machine whose page
  offers its checkout as tools to an agent in the browser (WebMCP), record the purchase from the first read to the
  receipt. The payment is recorded as sent before the first submit; a second submit is made only after the shop's review
  step, an unchanged checkout and the person's yes to that very answer (`--review N --yes "WORDS"`), which is sealed; and
  never after a lost or unclear answer. Payment
  data in an answer is never kept. Money is simulated, and no real shop is reached. (#4376)
- `capsulectl deal settle --no-order "THEIR WORDS"`: a test shop's payment is no longer recorded as failed when the shop
  has the order, after `deal shop order` too. When it is not known whether it has, `--status failed` needs the person's
  own word that the shop has none, which is sealed and named in the report. (#4376)
