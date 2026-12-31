### Fixed

- A bank's name written before an account number no longer makes the check say the account is not the same one
  (actionstate#4513). `deal offer` now refuses the name, as `deal check` does. An offer already sealed with it is
  compared by its number. A text that reads as no single account is reported as not compared.
