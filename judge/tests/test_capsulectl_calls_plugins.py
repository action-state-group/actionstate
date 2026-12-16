"""judge/capsulectl_calls.py starts the core verbs `get` and `verify` with no plugin roots, and every other verb
with the caller's (evidencebook#1992, #1993): each capsulectl start handshakes every plugin on its roots."""
import os
import pathlib
import subprocess
import sys
import unittest
from unittest import mock

ROOT = pathlib.Path(__file__).resolve().parent.parent.parent
sys.path[:0] = [str(ROOT / "compiler"), str(ROOT / "judge")]

import capsulectl_calls as calls  # noqa: E402


def done(stdout="{}", returncode=0, stderr=""):
    return subprocess.CompletedProcess([], returncode, stdout, stderr)


class PluginRoots(unittest.TestCase):
    def seen(self, call):
        with mock.patch.dict(os.environ, {"CAPSULECTL_PLUGIN_ROOTS": "/callers/roots"}), \
                mock.patch.object(calls.subprocess, "run", return_value=done()) as run:
            call()
        return run.call_args.kwargs.get("env")

    def test_get_runs_with_an_empty_plugin_root(self):
        env = self.seen(lambda: calls.run("ctl", "get", "--profile", "p", "--capsule-id", "c"))
        root = env["CAPSULECTL_PLUGIN_ROOTS"]
        self.assertNotEqual(root, "/callers/roots")
        self.assertEqual(os.listdir(root), [])

    def test_verify_file_runs_with_an_empty_plugin_root(self):
        env = self.seen(lambda: calls.verify_file("ctl", "p", "x.json", "c"))
        self.assertEqual(os.listdir(env["CAPSULECTL_PLUGIN_ROOTS"]), [])

    def test_other_verbs_keep_the_callers_environment(self):
        for argv in (("book", "result", "build"), ("cll", "list"), ("disclose",), ("judge", "pin"), ("profile", "show"), ("store", "init")):
            self.assertIsNone(self.seen(lambda: calls.run("ctl", *argv)), argv)

    def test_verify_file_still_tells_its_three_failures_apart(self):
        def raises(result):
            with mock.patch.object(calls.subprocess, "run", return_value=result):
                calls.verify_file("ctl", "p", "x.json", "c")

        with self.assertRaises(calls.UntrustedSigner):
            raises(done(returncode=3, stderr="not among the profile's trusted keys"))
        with self.assertRaises(calls.CapsuleDoesNotVerify):
            raises(done(returncode=3, stderr="capsule verification failed"))
        with self.assertRaises(calls.EvidenceUnavailable):
            raises(done(returncode=1, stderr="boom"))


if __name__ == "__main__":
    unittest.main()
