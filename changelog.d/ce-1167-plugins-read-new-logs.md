- **The plugins read files and pages from logs in the newer format** (`mmr-profile-01`). Update every machine that
  checks files you receive before anyone sends you one from a newer log. Plugins of 0.45.0 and earlier report such a
  file as changed after it was locked, even when nobody changed it, and refuse to make a page from it.
  A deal copy with the holder's witnessed chain is checked in the format the chain names. Logs these plugins start are
  in the older format, so older versions still read files from them. The plugins are built with `capsulectl` v0.1.27
  (action-state-group/capsule-evidence#1167).
- **A report or bundle carries less** (`capsulectl` v0.1.27): the originals of the root and the records it cites, not
  of every record in the log. In `References`, spell `DigestAlg` exactly `SHA-256`: a record reachable only through
  references spelled `sha256` goes out without its originals (action-state-group/capsule-evidence#1210). A deal copy
  still carries the originals of the deal's own steps and reports that its reader may see.
