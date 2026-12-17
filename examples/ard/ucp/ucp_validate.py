# SPDX-License-Identifier: Apache-2.0
"""UCP's own validator (``ucp-schema``, https://github.com/Universal-Commerce-Protocol) over the answers of a seller's
checkout, run offline against a local copy of the release schemas (``UCP_SCHEMA_DIR``: the directory that holds ``schemas/``,
for example agent-action-capsule's ``schemas/vendor/ucp``). Neither is vendored here: :func:`available` says whether both are
found, and a test that needs them skips with that reason."""
from __future__ import annotations

import json
import os
import shutil
import subprocess
import tempfile
from pathlib import Path

from ucp.catalog import VERSION

REMOTE = f"https://ucp.dev/{VERSION}"
CHECKOUT = f"{REMOTE}/schemas/shopping/checkout.json"


def binary() -> str | None:
    return os.environ.get("UCP_SCHEMA") or shutil.which("ucp-schema")


def schema_dir() -> Path | None:
    d = os.environ.get("UCP_SCHEMA_DIR")
    return Path(d) if d and (Path(d) / "schemas").is_dir() else None


def available() -> str | None:
    """None when the validator and the schemas are found, else what is missing."""
    if binary() is None:
        return "ucp-schema is not installed (set UCP_SCHEMA or put it on PATH)"
    if schema_dir() is None:
        return "UCP_SCHEMA_DIR does not name a directory holding schemas/"
    return None


def validate_response(payload: dict, op: str = "create", schema: str = CHECKOUT) -> tuple[bool, str]:
    """(valid, the validator's words) for a checkout response ``payload`` under the release schema of operation ``op``."""
    missing = available()
    if missing:
        raise RuntimeError(missing)
    with tempfile.TemporaryDirectory(prefix="ucpv-") as d:
        f = Path(d) / "payload.json"
        f.write_text(json.dumps(payload))
        proc = subprocess.run([binary(), "validate", "--schema-local-base", str(schema_dir()), "--schema-remote-base", REMOTE,
                               "--schema", schema, "--response", "-o", op, str(f)],
                              capture_output=True, text=True, timeout=60, stdin=subprocess.DEVNULL)
    out = (proc.stdout + proc.stderr).strip()
    return proc.returncode == 0, out
