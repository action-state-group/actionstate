# capsule-engine

The thin single-node enforcement layer for AI agent actions: the guard, append-only fold
compute, the Terms Packs runtime, policy activation, and the report computation
(pages are drawn by capsule-viewer).

```
pip install capsule-engine
```

It installs the `capsule_engine` package, the `capsule-engine-py` command and `capsulectl-engine`, a
capsulectl plugin (`capsulectl engine check --ruleset FILE`). The older command name
`capsule-engine` still works and says it will go (not before actionstate 0.54.0): it is the name of
the repository's Go program, which has `admission`. Its dependencies,
`agent-action-capsule`, `checkpointed-local-log`, `capsule-emit`, `jsonschema` and `pyyaml`, come
from PyPI.

The documentation, the Go module and the shared conformance vectors are in the repository:
<https://github.com/action-state-group/capsule-engine>.
