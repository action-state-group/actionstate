### Changed

- `book report build --receipts`: an older receipt copy that names no exchange is left off the page, which is still written, and the deal has no receipt on it. The command says ``Receipt not carried for <deal>, exchange <id>: this older receipt cannot be carried in a report; saved to a file, it still verifies by itself with `capsulectl deal verify --bundle FILE`.``, lists it under `receipts_not_carried`, and exits 11. A receipt that names a different exchange, or fails another check, still stops the build.
