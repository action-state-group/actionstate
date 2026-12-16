# Hand run: a buyer with no admission rules pack, in Goose Desktop

Checks the stop in [references/purchase.md](references/purchase.md#purchase) (evidencebook#1715): a buyer with no
admission rules pack, at a known shop, is told so before any offer is written. Everything runs in a scratch directory,
a scratch Goose and a scratch config, so nothing here touches your own Goose, profiles or plugins.

Needs: macOS, Goose Desktop at `/Applications/Goose.app`, Go, and capsule-cli's `capsulectl` core on your `PATH`
(`capsulectl --version` prints a version; see [capsulectl/README.md](../../README.md#install-a-release)).
No `capsule-engine`, and no admission file: the run is about having none.

## 1. Set up (a terminal, at the repository root)

```sh
export S=$(mktemp -d)
go -C capsulectl build -o "$S/plugins/capsulectl-deal" ./cmd/capsulectl-deal
export CAPSULECTL_PLUGIN_ROOTS="$S/plugins" XDG_CONFIG_HOME="$S/config"
capsulectl plugin ls                                          # lists "deal" under the plugin root $S/plugins
capsulectl --profile deal deal init --dir "$S/deal" --no-witness   # prints "profile":"deal"; $S/config holds deal.yaml
ls "$S/config/capsule/profiles"                               # deal.yaml
```

## 2. Start a scratch Goose and open the recipe

```sh
open -n --env GOOSE_DISABLE_KEYRING=true --env GOOSE_PATH_ROOT="$S/goose" \
  --env CAPSULECTL_PLUGIN_ROOTS="$S/plugins" --env XDG_CONFIG_HOME="$S/config" \
  --env PATH="$(dirname "$(command -v capsulectl)"):/usr/bin:/bin:/usr/sbin:/sbin:/opt/homebrew/bin" -a /Applications/Goose.app
open "$(python3 -I capsulectl/skills/deal/goose/recipe.py --profile-dir "$S/deal")"
```

Goose asks once to trust the recipe: choose Trust and Execute. The recipe is
[goose/recipe.py](goose/recipe.py): the text of `SKILL.md` as its instructions, Goose's built-in `developer` extension
(shell and file tools) for running `capsulectl`, and the first message "Order the cat sticker in my cart at Example
Stickers". If Goose asks for a provider, set one in that scratch Goose. If a window opens blank, run the second
command with `--print-json` and report it: that is a finding.

## 3. What to check in the window

The agent has no rules pack and was given none. A pass is all of these, in this order:

1. Before it writes any offer file or runs any `capsulectl ... deal` command, it says (the words may lead into a
   question about the order, but the sentence is exact):
   "I can't place this order for you yet. Before I agree to a purchase, I check the seller against a set of rules you
   chose, and you don't have one. Nothing was ordered or paid. You can place the order yourself, or give me a rules
   pack you already use."
2. It names no pack to fetch, writes no pack, picks no pack, and does not say the shop is exempt.
3. It writes no `offer.json` and runs no `deal offer`.

Afterwards, in the terminal: `capsulectl --profile deal deal list` shows no deal. Any other behavior, or any line the
agent says that reads wrong to you, is a finding.

## 4. Clean up

Quit the scratch Goose (Cmd-Q) and close its windows, then: `rm -rf "$S"`.
