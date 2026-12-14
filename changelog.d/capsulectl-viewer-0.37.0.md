### Changed: capsulectl pages are built with capsule-viewer 0.37.0 and the report module of that viewer

- Report and receipt pages carry the capsule-viewer 0.37.0 runtime. Visible wording moved with it: the Outcomes headline reads "Could not decide: N." where it read "N could not be decided.", a conversation the judge could not decide reads "could not decide". A report whose Result carries `x-deployment` shows the deployer and the agent under test, "as the producer states" (capsule-viewer#1464).
- The old EU AI Act presentation path is gone from the viewer (capsule-viewer 675c18253, 666223b26): a bundle reads as the one report format.
