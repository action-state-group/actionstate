### Changed

- A deal receipt copy that does not verify says, above its headline, which receipt it is, that it was not verified and, as the file says, whether it is the holder's private copy and when it was made (actionstate#3985, actionstate#3992).
- On that page the trust word is "Checks failed" and the record count reads "{n} records in this file", naming, as the file says, the other side's signed agreement where the copy carries records for it (actionstate#3984).
- "Checked on this page" there lists every check the page ran with its result, the failed ones included (actionstate#3987).
- A contract report's passed requirement reads "Met in {met} of {n} conversations", and a clean conversation "Met in {met} of {n} requirements", not "0 Not met" (actionstate#3994).

### Fixed

- That page says when some values shown in the file do not match what was sealed (actionstate#3986).
- Its completeness statement no longer shows a file's stated "complete" as a value where the checks did not confirm it (actionstate#3983).
- A failed deal copy that names one altered step now also says, where the file's own payload for that step is a payment, "The file says step {n} was the payment. This page's checks did not confirm that." (#4038)
