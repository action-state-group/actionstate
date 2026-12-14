### Changed: the skills tree follows the evidencebook-skills commits merged after the import pin (#1705)

- Weekly calibration: the run passes every drawn report and rating to `capsulectl calibration summarize`, which scores the pairs (capsule-cli#702), instead of filtering them by label first; it calls the verb once per judge pin and clause for the sealed per-clause k of n, checks every answer before sealing the ratings, summaries or Close, and its log counts the not_evaluable, out_of_scope and unrecognized pairs the verb leaves out (#787).
- Pack chart views: the local list of chart wording keys is gone; which keys are drawn is capsule-viewer's (#780).
- ARD demo: the countersign line prints capsulectl's own sentence of what the countersignature covers, in place of the
  demo's wording (#785).
- ARD demo: `reset` also checks the sellers' MCP ports, and the DNS-AID zone is read in one place (#788).
- tau2-live: a case is rolled up by the shared all-of rule, so a criterion with no verdict or an unknown one is refused
  (#788).
- Backfill: `source_ref.digest_alg` is now written `SHA-256`. Runs written before say `sha256`; both are the same
  digest, and a resumed run skips what either imported (#788).
- tau2-live: `report.py` writes capsulectl's own report page for the deal and the airline's column links it, and the
  report page's notes match what the demo does (#779).
- `terms studio`: the Studio input gives each pack's entry `result_sha256` (the SHA-256 of its result.json) instead of `bundle_digest`, so the switch reads "result SHA-256", not a false "bundle digest" (a terms Result has no sealed bundle). This needs capsule-viewer 0.38.0 or later (capsule-viewer#1483): `--viewer` refuses an older build, or one whose version it cannot read, saying so (#1237).
- Skills tree: the plugin install script for capsule-cli's own plugins, the legacy rules checker pin verb, the terms checker install path under capsulectl's trusted plugin root, backfill-only vectors from capsule-viewer, a one-day period title, a quieter `--main` quickstart set-up and the Chrome-read guide check (evidencebook-skills 7a0e7ef, 48c36f4, 702182c, 4fdebd2, 9161896, 101507f, 796cd14).
- Pack chart wording: the words a pack declares for its calendar and timeline (`calendar.activity.*`, `calendar.class.*`, `calendar.legend.*`, `lane.<id>.title`) are now entries of the pack's own wording pack (`compiled/wording.en.json`), the only place the viewer reads them, so the report page says "conversations" or "sessions" in place of its default "cases". `chart-views/v1` in `presentation.json` carries the charts alone; a block that still carries `wording` is refused, so recompile an older pack. A declared key that collides with a different template entry, or that the page would refuse, fails the compile (and `validate`) before any file is written (evidencebook#1845).
