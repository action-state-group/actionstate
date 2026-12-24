# A witnessed copy over logs in the newer format

`bundle.json` is a deal copy whose own log and whose cadence log are both in the `mmr-profile-01` leaf format, with the holder's witnessed chain (`parent-log-witness/v1`). `directory.json` names the test witness that signed the receipt. No release writes such a copy yet. It was written on 2026-12-24 by `TestDealWitnessStatesAreShownAsTheyAre` of the evidence-interop/3 migration branch (action-state-group/actionstate commit `1697d11ea7a53f583de804a3793a4d83924cd439`), with keys made for that run and not kept.
