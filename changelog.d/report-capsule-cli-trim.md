### Changed: the report module reads `CheckResult` and `DiscriminatorValues` from capsule-cli's plugin packages (capsule-cli#837)

- The report module builds against capsule-cli's trimmed base package: `CheckResult` now comes from `capsule-cli/resultplugin` and `DiscriminatorValues` from `capsule-cli/contractplugin`. No behaviour change.
