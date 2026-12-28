- `capsulectl deal`: `bundle --deal` writes an x-deal-v1 deal's own copy as an Evidence Bundle: the deal book up to its
  latest checkpoint, with every payload. `disclose --deal` stays refused for such a deal and names
  `deal report --share` instead (#3884).
