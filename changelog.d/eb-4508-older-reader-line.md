### Changed

- In the commands of this repository's plugins (the core `capsulectl bundle` still prints it), writing a bundle, page or History no longer prints "Readers older than capsulectl v0.1.27 or actionstate v0.47.0 will call this file invalid", and the result has no `reader_notice` for it. A reader older than those versions needs an update, as the page for such files says.
