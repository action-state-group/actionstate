"""A seller window is told that the watch's own empty-handed line is nothing to report (#3996)."""

import pathlib

ARD = pathlib.Path(__file__).resolve().parents[1]
EMPTY = "No counter is waiting for your yes."


def test_the_seller_recipe_names_the_line_an_empty_watch_prints():
    assert f'print("{EMPTY}")' in (ARD / "desktop_server.py").read_text()
    recipe = (ARD / "goose" / "open-windows.py").read_text()
    prompt = recipe[recipe.index("SELLER_B_PROMPT = ("):recipe.index("PARTIES_B = {")]
    said = "".join(prompt.split('"\n                   "'))
    assert f'a call whose only line is \\"{EMPTY}\\" shows nothing new' in said
    assert "write no text at all" in said
