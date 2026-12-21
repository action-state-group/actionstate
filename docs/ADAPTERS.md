# Adapters

The x402, ACP and UCP adapters, their fixtures, their vendored schemas and the
`capsule-adapt` command that runs them on your own files live in
capsule-evidence, under `go/store/adapter` and `go/cmd/capsule-adapt`. Their
documentation is
[docs/store/ADAPTERS.md](https://github.com/action-state-group/capsule-evidence/blob/main/docs/store/ADAPTERS.md).
This repository no longer carries them (capsule-evidence#537).

```bash
go run github.com/action-state-group/capsule-evidence/go/cmd/capsule-adapt@latest adapt ucp -policy trust-policy.json checkout.json
go run github.com/action-state-group/capsule-evidence/go/cmd/capsule-adapt@latest adapt ucp -declare
```
