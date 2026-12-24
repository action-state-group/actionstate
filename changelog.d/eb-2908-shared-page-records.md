- **Security: a settlement report no longer carries the deal records.** Earlier `settlement.html`
  files hold every deal's amounts, model and the other side's node id inside the file, even where
  the page does not show them and even with receipts off. Do not forward an earlier one; build the
  report again. The page now embeds each record's Capsule, header and digests only, and says so at
  its top; with receipts, only what the receipts show is carried. `judge/report.sh` also writes
  `<out>-owner.html`, your own page with the full records and each exchange named; do not forward it.
  `judge/report.sh` refuses, before writing anything, a capsulectl that would still put the records
  into an inference-deals page. `book report build` takes `--owner-page` and `--exchanges`, and gives
  a settlement report no permalink. The wording pack says the sender's node did the checks
  (actionstate#2908). The draft Mesh settlement spec no longer puts earned or paid amounts in its
  title, and a cited pack digest that is not a digest is named as such, never copied into the Result.
