### Changed: the capsulectl release notes and README say not to install `capsulectl-actionstate` over the actionstate.ai plugin (#1298)

- The launcher's handshake name `actionstate` is the name of the plugin the actionstate.ai install page places, so installing one into the same plugin folder replaces the other, and the public launcher answers only `check-plugin/v0`. The release notes and `capsulectl/README.md` now say so.
