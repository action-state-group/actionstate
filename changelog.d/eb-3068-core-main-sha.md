- `--main` builds take capsule-evidence's main as GitHub has it: it is read with `git ls-remote` and built by commit; go's own
  `@main` went through the module proxy, which could answer with an older commit (#3068).
