### Changed: `deal verify --bundle` states its result in words

Its report now carries `say` (and `voice`), the sentence `capsulectl verify --bundle` gives for the same outcome, without the "not checked" clause for a report the deal section decided. On a changed file `say` and `reason` read "This file was changed after it was locked. Do not rely on this file." instead of "Something went wrong on this device." No verdict or exit code changes.
