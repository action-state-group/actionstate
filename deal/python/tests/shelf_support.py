# SPDX-License-Identifier: Apache-2.0
"""The shelf interlock script's keys and database helpers
(test/interop/python-evidencebook/shelf.py), for the holder tests."""
import importlib.util
from pathlib import Path


def _load_script():
    path = Path(__file__).resolve().parents[3] / "test" / "interop" / "python-evidencebook" / "shelf.py"
    spec = importlib.util.spec_from_file_location("shelfscript_deal", path)
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


script = _load_script()
