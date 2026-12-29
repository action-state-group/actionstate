"""make_cards.py reproduces the checked-in card vectors (#2312)."""
import importlib.util
import pathlib

GENERATOR = pathlib.Path(__file__).resolve().parents[1] / "vectors" / "history-view" / "make_cards.py"


def test_a_rerun_changes_nothing(monkeypatch):
    spec = importlib.util.spec_from_file_location("make_cards", GENERATOR)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    written = {}
    monkeypatch.setattr(pathlib.Path, "write_text", lambda self, text, *a, **k: written.__setitem__(self, text))
    module.main()
    assert sorted(p.name for p in written) == ["cases.json", "refusals.json"]
    for path, text in written.items():
        assert text == path.read_text(), path.name
