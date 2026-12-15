### Changed: capsulectl links capsule-cli 0.1.15

- `capsulectl deal verify --bundle --countersign-directory` no longer reports `"independent": true` for a countersignature whose signer matches no record key: the entry omits `independent` and carries `detail` "signed by a key not tied to any record key in this Bundle" (capsule-cli 0.1.15, agent-action-capsule#929). Read `state`, and never treat an absent `independent` as false or true. The fixture the report is tested against is refreshed to match (capsule-viewer#1547).
- A deal receipt page embeds the verifier's report, which now records that the bundle was checked against `draft-mih-zhang-agent-disclosure-bundle-03` where it recorded `-01` (capsule-cli 0.1.15). That is the only change in the pages' text; the page goldens are regenerated for it.
- The pin moves from capsule-cli `v0.1.15-0.20261213084936-f34d7ab3e3e4` to the released `v0.1.15`; capsule-cli's own changelog lists the rest of the release.
