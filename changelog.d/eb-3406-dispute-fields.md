### Added

- x-deal-v1 records can carry what a dispute needs: `carrier` and `tracking` on `perform`; `reached_by` and `answer_by` on a claim (a `not_met` statement or a dispute); `names.claim` for the answer to a claim; `cancel_request` and its `accepted` or `refused` answer on `statement`. A reader from before refuses a record that carries any of them; a record without them is unchanged (evidencebook#3406).
