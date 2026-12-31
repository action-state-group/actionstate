### Added

- `capsulectl deal note --from person --words "..."` records what a person asked for before there is any offer, under an `errand-` id; `--deal ERRAND` adds to it. `deal list` shows each errand, and `deal list --json` what was said for it. `--from shop` with `--words` or `--email` files a paper from a shop: under the errand `--deal` names, else under none. With `--input` (the item, price, currency, how it is paid and any pay-by date the shop stated) and `--deal ERRAND`, `note` writes the shop's offer under the rules the person approved, and seals no agreement.
