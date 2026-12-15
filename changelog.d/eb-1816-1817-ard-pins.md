### Changed: the ARD demo runs a spending limit's rules check through the public launcher, and pins one release set (#1816, #1817)

- `examples/ard/setup.sh` installs `capsulectl-actionstate` from the release set's capsulectl release (manifest digest checked; `--main` takes the release-build.sh build) into `~/ard-demo/bin`, never into the plugin root, and `examples/ard/limits.py` pins that launcher as the buyer's rules checker with `--pack asg/everyday/0.3.8` explicit, the pack's definition digest pinned, and `--unchecked-caps` kept for one limit set alone. `deal check` still seals each finding with its ruleset, definition digest and tier, and the input record.
- `examples/release-set.pin` names release set 4 (capsulectl v0.1.15), the one place the demo's capsulectl version is set.
