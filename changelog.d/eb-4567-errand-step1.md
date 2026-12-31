### Added

- `capsulectl deal note --from person --words "..."` records what a person asked for before there is any offer, under an `errand-` id; `--deal ERRAND` adds to it. `deal list` shows each errand, and `deal list --json` what was said for it. `--from shop` with `--words` or `--email` files a paper from a shop: under the errand `--deal` names or whose id the paper carries, else under none.
