- The company release builds every `capsulectl` launcher from this repository, the eight that were capsule-cli's
  included; only the capsulectl core is carried from capsule-evidence (#1297, #1917).
- The install script and guides take a company release (`actionstate/vX.Y.Z`) once one is published, checking every file
  against its `pairing.json`; a release set may name one, and `scripts/release_set_cut.py` writes that set from it (#1297).
