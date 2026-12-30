"""A seller window says nothing after a watch that changed nothing: the tool and the recipe name the same line (#3996)."""

import pathlib

ARD = pathlib.Path(__file__).resolve().parents[1]
LINE = "Nothing has changed."


def test_the_seller_recipe_names_the_line_an_empty_watch_prints():
    assert f'NOTHING_CHANGED = "{LINE}"' in (ARD / "desktop_server.py").read_text()
    recipe = (ARD / "goose" / "open-windows.py").read_text()
    prompt = recipe[recipe.index("SELLER_B_PROMPT = ("):recipe.index("PARTIES_B = {")]
    said = "".join(prompt.split('"\n                   "'))
    assert f'a call whose only line is \\"{LINE}\\" shows nothing new' in said
    assert "write no text at all" in said
    assert "even where you are told to narrate each step" in said  # ARD_NARRATE=1 adds that to a seller's facts
