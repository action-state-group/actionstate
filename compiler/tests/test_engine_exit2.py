#!/usr/bin/env python3
"""capsule-engine's exit 2 prints a failure object on stdout (actionstate#3141): the two readers that took stdout first
take the reason from stderr."""

from __future__ import annotations

import os
import pathlib
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[1]))
sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

import check_catalog  # noqa: E402
import test_compiled_bytes  # noqa: E402

STUB = """#!/bin/sh
echo '{"spec_version":"capsule-cli-result/v1","error_class":"invalid_input"}'
echo 'capsule-engine: no such source' >&2
exit 2
"""


class Exit2(unittest.TestCase):
    def setUp(self):
        tmp = tempfile.TemporaryDirectory()
        self.addCleanup(tmp.cleanup)
        stub = pathlib.Path(tmp.name) / "engine"
        stub.write_text(STUB)
        stub.chmod(0o755)
        env = mock.patch.dict(os.environ, {"CAPSULE_ENGINE": str(stub)})
        env.start()
        self.addCleanup(env.stop)

    def test_the_catalog_check_says_the_reason_not_the_object(self):
        _, problems = check_catalog.derive(names=["everyday-rules"])
        self.assertIn("does not compile: capsule-engine: no such source", "".join(problems))
        self.assertNotIn("spec_version", "".join(problems))

    def test_the_compiled_bytes_helper_raises_the_reason(self):
        with self.assertRaisesRegex(ValueError, "capsule-engine: no such source"):
            test_compiled_bytes.go_files({"pack_id": "a/b/1.0.0"}, "out")


if __name__ == "__main__":
    unittest.main()
