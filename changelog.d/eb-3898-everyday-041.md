<!-- changelog: engine/go/CHANGELOG.md -->
- `asg/everyday/0.4.1`. Rule 5 asks above 200 USD per purchase and above 500 USD over seven days (`caps/5.2.0`; 0.4.0 asks above 25 and 100).
- A payment of an amount the agreed offer lists twice or more is always asked about (`dedupe/1.2.0`).
- A deal or profile pinned to `asg/everyday/0.4.0` keeps its limits and behavior until it takes 0.4.1; a check that names no pack runs 0.4.1.
- With both spending limits switched off, an act that states no amount is no longer held over the spending rule.
