### Changed

- ARD demo: from a purchase's first deal step on, nothing is stamped on demand. A step that needs its records stamped
  waits for the next scheduled checkpoint (at most about a minute) and says so, and a seller's agent no longer stops its
  scheduled checkpoints after 2 idle hours, so close the demo when finished (evidencebook#2033).
