# ACP extension schemas, pinned (the runtime check and the tests)

Unmodified copies of `schemas/acp-extension-v1.json` and `schemas/ucp-extension-v1.json` (the shapes the ACP extension shares with the UCP
one) from `action-state-group/agent-action-capsule` at `e9dbfe3f` (the commit of PR 1080, `docs/interop/acp-extension.md`). `acp/evidence.py` checks the evidence profile and a session's `evidence_link` against them at run time (jsonschema, which the demo's `mcp` pin brings), and `test_acp_schema.py`
validates the demo's payloads against them. ACP's own published schema (about 120 KB, Apache-2.0) is not copied here: the test that checks
a message against it reads `$AAC_CHECKOUT/schemas/vendor/acp/` and is skipped when no checkout is given.
