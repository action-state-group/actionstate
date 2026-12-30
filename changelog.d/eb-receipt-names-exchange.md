### Changed

- `book report build --receipts`: some older receipt copies are no longer carried. The page is still written with no receipt for that deal, the command lists it under `receipts_not_carried` and exits 11. It says ``Receipt not carried for <deal>, exchange <id>: this older receipt cannot be carried in a report; saved to a file, it still verifies by itself with `capsulectl deal verify --bundle FILE`.``, or, for a copy that command does not pass, `Receipt not carried for <deal>, exchange <id>: this older receipt cannot be carried in a report.`
