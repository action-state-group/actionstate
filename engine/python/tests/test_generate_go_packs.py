# SPDX-License-Identifier: Apache-2.0
"""``scripts/generate_go_packs.py``: the Go module's embedded pack tree is what
the generator writes from this repo's catalog, and a missing current version is
written exactly as the hand-vendored copy before it was."""
from __future__ import annotations

import importlib.util
import json
import re
import shutil
from pathlib import Path

import pytest

ROOT = Path(__file__).resolve().parents[2]
GENERATOR = ROOT / "scripts" / "generate_go_packs.py"


def _generator():
    spec = importlib.util.spec_from_file_location("generate_go_packs", GENERATOR)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


@pytest.fixture
def gen_copy(tmp_path, monkeypatch):
    """The generator, pointed at a copy of go/."""
    gen = _generator()
    shutil.copytree(ROOT / "go" / "packs", tmp_path / "go" / "packs")
    (tmp_path / "go" / "pack").mkdir()
    shutil.copyfile(ROOT / "go" / "pack" / "registry_gen.go", tmp_path / "go" / "pack" / "registry_gen.go")
    shutil.copytree(gen.CATALOG, tmp_path / "catalog")
    monkeypatch.setattr(gen, "CATALOG", tmp_path / "catalog")
    shutil.copytree(gen.PACK_HOME, tmp_path / "packs")
    monkeypatch.setattr(gen, "PACK_HOME", tmp_path / "packs")
    monkeypatch.setattr(gen, "GO", tmp_path / "go")
    monkeypatch.setattr(gen, "PACKS", tmp_path / "go" / "packs")
    monkeypatch.setattr(gen, "EMBED_GO", tmp_path / "go" / "packs" / "embed.go")
    monkeypatch.setattr(gen, "REGISTRY_GO", tmp_path / "go" / "pack" / "registry_gen.go")
    (tmp_path / "go" / "guard" / "testdata").mkdir(parents=True)
    shutil.copyfile(gen.DEFINITIONS_JSON, tmp_path / "go" / "guard" / "testdata" / "engine-definitions.json")
    monkeypatch.setattr(gen, "DEFINITIONS_JSON", tmp_path / "go" / "guard" / "testdata" / "engine-definitions.json")
    return gen


def _files(directory: Path) -> dict[str, bytes]:
    return {p.relative_to(directory).as_posix(): p.read_bytes() for p in directory.rglob("*") if p.is_file()}


def test_the_tree_is_what_the_generator_writes():
    assert _generator().main(["--check"]) == 0


@pytest.mark.parametrize("name", ["everyday", "seller"])
def test_a_missing_current_version_is_written_as_it_was_vendored(gen_copy, tmp_path, name):
    version = gen_copy.load_pack_dir(gen_copy.PACK_HOME / name).pack_id.rsplit("/", 1)[1]
    target = gen_copy.PACKS / f"{name}-{version}"
    vendored = tmp_path / "vendored"
    shutil.copytree(target, vendored)
    shutil.rmtree(target)
    assert gen_copy.main(["--check"]) == 1
    assert gen_copy.main([]) == 0
    written, before = _files(target), _files(vendored)
    assert sorted(written) == sorted(before)
    assert {k: v for k, v in written.items() if k != "PROVENANCE.json"} == {
        k: v for k, v in before.items() if k != "PROVENANCE.json"
    }
    new, old = json.loads(written["PROVENANCE.json"]), json.loads(before["PROVENANCE.json"])
    for key in ("pack_id", "engine_definition_digest", "wicket_digests", "fold_digests"):
        assert new[key] == old[key], key
    assert new["source"] == f"packs/{name}"
    assert new["catalog_only"] == {k: old.get("catalog_only", {}).get(k, {}) for k in ("wicket_digests", "fold_digests")}
    assert gen_copy.main(["--check"]) == 0


def test_an_edited_definition_is_found(gen_copy):
    held = next((gen_copy.PACKS / "seller-0.1.5" / "wickets").glob("*.yaml"))
    held.write_bytes(held.read_bytes() + b"\n# edited\n")
    assert gen_copy.main(["--check"]) == 1


@pytest.mark.parametrize("name", ["everyday", "seller"])
@pytest.mark.parametrize("side", ["home", "go"])
def test_an_edited_current_pack_is_found(gen_copy, name, side):
    version = gen_copy.load_pack_dir(gen_copy.PACK_HOME / name).pack_id.rsplit("/", 1)[1]
    assert gen_copy.main(["--check"]) == 0
    directory = gen_copy.PACK_HOME / name if side == "home" else gen_copy.PACKS / f"{name}-{version}"
    edited = directory / "pack-source.yaml"
    edited.write_bytes(edited.read_bytes() + b"\n# edited\n")
    assert gen_copy.main(["--check"]) == 1


def test_every_frozen_fixture_go_packs_holds_is_checked(gen_copy):
    held = sorted(d.name for d in gen_copy._version_dirs() if (gen_copy.FIXTURE_PACKS / d.name / "pack-source.yaml").is_file())
    assert held == ["everyday-0.3.10"] + [f"everyday-0.3.{v}" for v in range(4, 10)] + [f"seller-0.1.{v}" for v in range(6)]


def test_an_edited_frozen_fixture_is_found(gen_copy, tmp_path, monkeypatch):
    shutil.copytree(gen_copy.FIXTURE_PACKS, tmp_path / "fixture-packs")
    monkeypatch.setattr(gen_copy, "FIXTURE_PACKS", tmp_path / "fixture-packs")
    assert gen_copy.main(["--check"]) == 0
    edited = gen_copy.FIXTURE_PACKS / "seller-0.1.4" / "pack-source.yaml"
    edited.write_bytes(edited.read_bytes() + b"\n# edited\n")
    assert gen_copy.main(["--check"]) == 1


def test_a_hand_edited_registry_is_found(gen_copy):
    gen_copy.REGISTRY_GO.write_text(gen_copy.REGISTRY_GO.read_text() + "\n// edited\n")
    assert gen_copy.main(["--check"]) == 1


def test_the_taxonomy_is_written_from_the_engines(gen_copy):
    vendored = gen_copy.PACKS / "engine" / "action_taxonomy.json"
    vendored.write_bytes(vendored.read_bytes() + b"\n")
    (gen_copy.PACKS / "engine" / "PROVENANCE.json").unlink()
    assert gen_copy.main(["--check"]) == 1
    assert gen_copy.main([]) == 0
    assert vendored.read_bytes() == gen_copy.TAXONOMY.read_bytes()
    provenance = json.loads((gen_copy.PACKS / "engine" / "PROVENANCE.json").read_text())
    assert provenance["taxonomy_version"] == gen_copy.TAXONOMY_VERSION
    assert provenance["jcs_digest"] == gen_copy.TAXONOMY_DIGEST
    assert gen_copy.main(["--check"]) == 0


@pytest.mark.parametrize("change", ["edited", "added", "removed", "provenance"])
def test_a_python_copy_that_differs_from_the_pack_home_is_found(gen_copy, change):
    copy = gen_copy.CATALOG / "standard-vendor" / "pack-source.yaml"
    if change == "edited":
        copy.write_bytes(copy.read_bytes() + b"\n# edited\n")
    elif change == "added":
        (copy.parent / "extra.yaml").write_text("x: 1\n")
    elif change == "removed":
        copy.unlink()
    else:
        (gen_copy.CATALOG / "PROVENANCE.json").write_text("{}\n")
    assert gen_copy.main(["--check"]) == 1
    assert gen_copy.main([]) == 0
    assert gen_copy.main(["--check"]) == 0


def test_the_ard_demo_pin_resolves_to_a_frozen_copy():
    limits = (ROOT.parent / "examples" / "ard" / "limits.py").read_text()
    pack_id = re.search(r'^PACK_ID = "([^"]+)"$', limits, re.M)[1]
    digest = re.search(r'^DEFINITION_DIGEST = "([0-9a-f]{64})"$', limits, re.M)[1]
    _, name, version = pack_id.split("/")
    frozen = ROOT / "go" / "packs" / f"{name}-{version}"
    provenance = json.loads((frozen / "PROVENANCE.json").read_text())
    assert provenance["pack_id"] == pack_id
    assert provenance["engine_definition_digest"] == digest
    assert _generator().pack_digest(frozen) == digest
    assert f"engine/go/packs/{name}-<version>/" in (ROOT.parent / "packs" / name / "README.md").read_text()


def test_the_report_picker_leaves_out_the_live_packs(monkeypatch):
    monkeypatch.syspath_prepend(str(ROOT.parent / "compiler"))
    spec = importlib.util.spec_from_file_location("compiler_packs", ROOT.parent / "compiler" / "packs.py")
    picker = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(picker)
    home = ROOT.parent / "packs"
    for name in _generator().AUTHORED:
        assert not picker.is_report_pack(home / name / "pack-source.yaml"), name
    assert picker.is_report_pack(home / "everyday-rules" / "pack-source.yaml")


def test_a_committed_compiled_digest_that_is_not_the_copies_is_found(tmp_path, monkeypatch):
    monkeypatch.syspath_prepend(str(ROOT / "scripts"))
    spec = importlib.util.spec_from_file_location("check_pack_sources", ROOT / "scripts" / "check_pack_sources.py")
    check = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(check)
    shutil.copytree(check.PACK_HOME / "everyday", tmp_path / "everyday")
    assert check.check_compiled("everyday") == []
    monkeypatch.setattr(check, "PACK_HOME", tmp_path)
    compiled = tmp_path / "everyday" / "compiled" / "pack-definition.json"
    data = json.loads(compiled.read_text())
    data["definition_digest"] = "0" * 64
    compiled.write_text(json.dumps(data))
    problems = check.check_compiled("everyday")
    assert len(problems) == 2, problems  # the Python copy and the Go copy
