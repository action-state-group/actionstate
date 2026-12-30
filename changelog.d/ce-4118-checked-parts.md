### Added (deal): `deal verify --bundle` says which other parts of a file each check read ([#4118](https://github.com/action-state-group/actionstate/issues/4118))

When `capsulectl verify --bundle` hands it a file (`CAPSULECTL_VERIFY_FORWARDED`), each entry the deal reader reads carries `checked_parts`, and a sale or History entry carries `unchecked_parts` for the bundles nested in it. `capsulectl verify --bundle` reads them from the plugin it ran. Verdicts and exit codes of `deal verify` are unchanged.
