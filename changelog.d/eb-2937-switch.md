### Changed

- The quickstart runbook and the airline-support, everyday-rules and outcome-pack-author skills check and compile
  after-the-fact pack sources with `capsulectl book pack validate|compile`, not `compiler/pack_compile.py`
  (actionstate#2937).

### Removed

- `compiler/pack_compile.py compile` no longer compiles after-the-fact or `conduct` pack sources: use
  `capsulectl book pack compile`. It still validates them, and still compiles live, admission, deal and disclosure
  packs (actionstate#2937).
- `capsulectl book pack` accepts `scope: {kind: conduct}` sources. That needs the capsulectl release after
  actionstate/v0.45.0: until it is out, a `conduct` pack needs a build from main.
