# SPDX-License-Identifier: Apache-2.0
"""What fixtures/lib/actions.py counts as a command that ran (evidencebook#2950)."""
import os
import pathlib
import subprocess
import sys
import tempfile
import unittest

ACTIONS = pathlib.Path(__file__).resolve().parent / "fixtures" / "lib" / "actions.py"
SRC = "packs/p/pack-source.yaml"
VALIDATE = f"python3 compiler/pack_compile.py validate {SRC}"


def ran_validate(line):
    with tempfile.TemporaryDirectory() as tmp:
        log = pathlib.Path(tmp) / "actions"
        log.write_text(line + "\n")
        return subprocess.run([sys.executable, str(ACTIONS), "ran-validate", SRC], env=dict(os.environ, ACTIONS=str(log))).returncode == 0


class RanValidate(unittest.TestCase):
    def test_the_skills_command_counts_too(self):
        self.assertTrue(ran_validate(f"capsulectl book pack validate {SRC}"))
        self.assertTrue(ran_validate(f"python3 judge/skill_action.py --action pack-validate -- capsulectl book pack validate {SRC}"))
        self.assertFalse(ran_validate("capsulectl book pack validate packs/other/pack-source.yaml"))
        self.assertFalse(ran_validate(f"echo capsulectl book pack validate {SRC}"))

    def test_waiting_first_is_still_the_command(self):
        for line in (VALIDATE, f"sleep 4 && {VALIDATE}", f"sleep 4; {VALIDATE}", f"cd . && sleep 4 && {VALIDATE}"):
            self.assertTrue(ran_validate(line), line)

    def test_what_may_not_have_run_does_not_count(self):
        for line in (f"false && sleep 4 && {VALIDATE}", f"sleep 4 || {VALIDATE}", f"ls && {VALIDATE}",
                     f"sleep nonsense && {VALIDATE}", f"sleep && {VALIDATE}", f"sleep \uff10 && {VALIDATE}"):
            self.assertFalse(ran_validate(line), line)

    def test_asking_for_help_is_no_retry(self):
        for flag in ("-h", "-hh", "--help", "--he"):
            self.assertFalse(ran_validate(f"{VALIDATE} {flag}"), flag)


if __name__ == "__main__":
    unittest.main()
