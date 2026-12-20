### Fixed: a deal's counted counterparty book no longer depends on log id order

- The x-deal-v1 profile reads the other side's book from the agreement the holder's own records name in `seen`, else the one it received first, instead of the lowest log id. A second agreement for the same offer therefore no longer replaces a finished deal in the holder's report, in the exported counterparty half or in the adjudicator's full answer.
- `capsulectl deal receive` says, for a second agreement for an offer and for two different records for one place in a book, that the record is kept and not counted and that a resend is not what to ask for, in place of "ask them to send it again". Whether the report also shows a second agreement is a separate change.
