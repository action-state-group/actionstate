- The page fails an x-deal-v0 copy that `capsulectl deal verify` refuses because its report is gone: a section naming
  a deal report the file does not carry, or naming none where a report was sealed or the copy holds deal steps. Such a
  copy could read "Checks passed" or "Incomplete" (actionstate#4165).
- A file claiming a sale section its records do not support (no sale record and sale task authority) no longer reads
  "Checks passed", and draws no checked receipt. The page does not check a sale's threads.
