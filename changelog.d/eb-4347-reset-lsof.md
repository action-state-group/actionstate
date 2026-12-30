### Changed

- The ARD demo's reset looks for listeners on all of its ports with one `lsof` call instead of one per port, so it finishes sooner.
