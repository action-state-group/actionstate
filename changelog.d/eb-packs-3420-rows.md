- `packs/dispute-readiness` (actionstate#3420): the dispute readiness pack for Visa reasons 13.1, 13.3, 13.6, 13.7
  and 10.4, cardholder and merchant side. Each row cites its section of the 24 October 2026 rules in our own words.
  Scripted deals with their expected answers are in `testdata/dispute-readiness/`.
  A side can be answered in more than one way (a row's `answer`): a settled refund answers 13.1, 13.3 and 13.7,
  and under 13.7 either policy fact is enough. The 10.4 earlier purchases need the same card and a description of
  each, and a device ID and its fingerprint count as one identifier.
