### Changed

- The Result card now refuses a claim whose `reason` breaks spec 4.4: a value that is not one lowercase token, a reason on a claim that is not a requirement claim or whose sufficiency and grade leave nothing for it to explain, and a registered reason code on a claim its row does not name. An unregistered token that fits the pattern still renders. (#1505)
