# Stores written by v0.51.0

The stores `honestScenario` (`../../honest_store_scenario_test.go`) writes when it
runs on the released tag `actionstate/v0.51.0`: each `side*` directory is one
profile, its config and its store, with the store's own path written as
`@STORE@`, and `deals.json` names each side's deal. The keys are test keys.
`materiality.json` is that release's materiality predicate, which each config
names as `@PREDICATE@`.
`TestAnUntouchedV0510StoreIsNeverRefused` opens a copy of them.

To write them again, check out the tag, copy the scenario file into its
`deal/go/internal/deal`, and run a test that calls `honestScenario` and copies
each side's config and store here.

The Lightning payment received with its proof is not among them, so that no
proof is committed.
