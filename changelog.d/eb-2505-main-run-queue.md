- CI: `skills` and `engine` keep one running and one waiting run on main instead of one per push; a main push now checks
  everything (the engine's race on every package, the hosted image build), so a replaced run leaves nothing unchecked
  (evidencebook#2505).
