- Security fix: a pack source, pack or fold file whose YAML aliases expand past 200000 values or 16 MiB of
  text is refused. A few hundred bytes of nested aliases could exhaust the memory of the command reading it
  (`capsulectl book pack validate` and `capsule-engine pack validate`, for instance).
