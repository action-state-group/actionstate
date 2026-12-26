### Fixed

- A `reconcile` or `close` claim whose body the page cannot read, and a claim of
  another known type that carries such a body, is drawn and counted as failed,
  with its stated sufficiency and verdict withheld; before, it read as met
  (#3541).
- A claim of a type the page does not know reads as "could not be checked" and
  "evidence: unknown", and is never drawn or counted as met or satisfied
  (#3541).
- A report with such a claim reads as failed: the banner and a failed page
  check say "This part of the report cannot be read, so its numbers are not
  shown.", and the reason is under Technical details (#3541).
- The first screen's one-key sentence and the evidence fold's title without a
  command take their confirmed words (#3307).
