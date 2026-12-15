### Changed: capsulectl pages are built with capsule-viewer 0.40.0

- Report and receipt pages carry the capsule-viewer 0.40.0 runtime (it moves the pin from 0.38.0; 0.39.0 was never pinned here). Pages say "capsule-viewer 0.40.0 at 38e9317cc335". The receipt's "Checked by" and "Rules" headings no longer appear twice, the technical-details headings are readable, and the print view keeps its heading contrast (capsule-viewer#1526).
- A value band reads as its floor and "tier" (for example "Size: 100 sat tier.") where it read "Size: 0.000001 to under 0.00001 BTC.", and an amount reads in one unit, "1,500 sat" (capsule-viewer#844).
- A report's summary line says "0 not applicable, no verdict" where it said "0 did not apply", and a requirement with no claim for a conversation reads "no claim" where it read "did not apply" (capsule-viewer#1494).
