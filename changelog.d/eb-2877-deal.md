- `capsule-engine pack validate` and `compile` take `scope.kind: deal` pack sources: the same refusals and the
  same four files, byte for byte, as `compiler/deal_pack.py` wrote, so no definition or contract digest changes.
- `compiler/pack_compile.py compile` no longer compiles deal packs: use `capsule-engine pack compile`, built from
  `engine/go`. It still validates them. `capsulectl book pack` takes them once a release carries this engine.
- `compiler/check_catalog.py` prints the failure object when a check fails.
