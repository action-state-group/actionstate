- A failed `compiler/pack_compile.py validate` or `compile`, `compiler/check_catalog.py` and `capsule-engine pack`
  print one `capsule-cli-result/v1` failure object on stdout; a refused pack keeps `valid` and `issues` in it. Exit
  statuses and stderr messages are unchanged.
