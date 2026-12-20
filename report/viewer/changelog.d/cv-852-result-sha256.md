### Changed

- The Studio switch no longer labels an unsealed rehearsal's result hash "bundle digest": a pack entry gives exactly one of `bundle_digest` (a sealed bundle's digest, drawn as before) and the new `result_sha256` (drawn as "result SHA-256"), so evidencebook-skills' `terms run` packs can say what the value is (#852).
