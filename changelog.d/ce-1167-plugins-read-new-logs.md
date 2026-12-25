- **The plugins read files and pages from logs in the newer format** (`mmr-profile-01`). Update `capsulectl` to v0.1.27
  and the plugins together, on every machine that checks files you receive, before anyone sends you one from a newer
  log. `capsulectl` v0.1.26 installs these plugins only with `--allow-version-mismatch`. After an update of `capsulectl` alone, installed plugins
  of 0.45.0 and earlier keep running with a warning and still report such a file as changed after it was locked, even
  when nobody changed it. Files made by earlier versions are read as before; nothing has to be converted.
  A deal copy with the holder's witnessed chain is checked in the format the chain names. Logs these plugins start are
  in the older format, so older versions still read files from them (action-state-group/capsule-evidence#1167).
- **`capsulectl disclose` and `permalink` hand over less** (`capsulectl` v0.1.27): the originals of the root and of the
  records it cites, two levels deep unless `--closure-depth` says otherwise, not of every record in the log. In
  `References`, spell `DigestAlg` exactly `SHA-256`: a record reachable only through references spelled `sha256` goes out
  without its originals (action-state-group/capsule-evidence#1210). A deal copy still carries the originals of the
  deal's own steps and reports that its reader may see.
