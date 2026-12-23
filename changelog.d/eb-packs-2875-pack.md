### Changed

- Everyday rules: a rule with two parts (rules 2, 11, 12 and 27) reads `met` only when the code check and the judge both say so, and the result names both. A code "does not apply" skips the judge on rules 11 and 12 and leaves its part to it on rules 2 and 27 (`on_code_not_applicable`). A pack names the code checks that answer it first with `code_check_ruleset`, and each claim on a deal's bundle carries `x-judged-book` (#2875).
- Everyday rules: an action the person said yes to no longer reads "not met" on an "Asked before" rule (`asks_first`, and `approval` on the code check's answer) (#2875).
