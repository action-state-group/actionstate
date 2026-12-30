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

## Try ACP on a published fixture

The fixtures come with the module, so this needs only Go and Python 3:

```bash
dir=$(go mod download -json github.com/action-state-group/capsule-evidence/go@latest | python3 -c 'import json,sys; print(json.load(sys.stdin)["Dir"])')/store/adapter/acp/testdata
go run github.com/action-state-group/capsule-evidence/go/cmd/capsule-adapt@latest adapt acp -policy $dir/trust-policy.json $dir/checkout-session.json
```

It prints three properties:

- `octets_digest` is `PASS`: the SHA-256 of the file's bytes equals the digest
  the policy pins (`acp.carried_digest`). Without a pinned or carried digest it
  is `NOT_PRESENT`.
- `object_form` is `PASS`: the bytes are a checkout session that fits ACP's
  published schema. It says nothing about who wrote them.
- `native_check` is `NOT_PRESENT`: ACP 2026-04-17 defines no signature by the
  issuer over a checkout session, so there is none to check.
