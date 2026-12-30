### Added

- `capsulectl deal shop browser`, `deal shop page` and `deal shop submit`: at a test shop on this machine whose page
  offers its checkout as tools to an agent in the browser (WebMCP), record the purchase from the first read to the
  receipt. The payment is recorded as sent before the first submit; a second submit is made only after the shop's review
  step, an unchanged checkout and the person's yes, which is sealed; and never after a lost or unclear answer. Payment
  data in an answer is never kept. Money is simulated, and no real shop is reached. (#4376)
