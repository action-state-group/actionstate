#!/usr/bin/env python3
# SPDX-License-Identifier: Apache-2.0
"""The demo's judge command: the repository's one Goose judge, scripts/judges/goose_judge.py.

Arguments pass through unchanged. With none, the judge runs as an experiment on the
model your own Goose configuration names: every answer is labelled an experiment,
the verdict record names EXPERIMENT_MODEL_ID, and no judge pin or Result can be built
from it. Pin it with ``--provider``, ``--model`` and ``--goose-version`` (and
``evaluate.py --judge-cmd ... --judge-model-id goose:<provider>:<model>``); see
docs/goose-judge.md.
"""
from __future__ import annotations

import importlib.util
import sys
from pathlib import Path

# Loaded under its own name: this file is also called goose_judge, so a plain import would find itself.
_PATH = Path(__file__).resolve().parents[2] / "scripts" / "judges" / "goose_judge.py"
_spec = importlib.util.spec_from_file_location("scripts_goose_judge", _PATH)
judge = importlib.util.module_from_spec(_spec)
_spec.loader.exec_module(judge)

MODEL_ID = judge.EXPERIMENT_MODEL_ID


if __name__ == "__main__":
    sys.exit(judge.main(sys.argv[1:]))
