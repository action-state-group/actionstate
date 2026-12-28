"""A stand-in capsulectl for the judge's command-line tests, whose made-up bundles carry no signatures.
FAKE_VERIFY_EXIT and FAKE_VERIFY_OUT choose its answer; FAKE_VERIFY_LOG records how it was asked."""

import atexit
import os
import pathlib
import shutil
import sys
import tempfile

SCRIPT = """#!{python}
import os, sys
# Anything but a verify goes to the capsulectl that was there before.
if "verify" not in sys.argv and "--version" not in sys.argv:
    os.execv({real!r}, [{real!r}, *sys.argv[1:]])
if "--version" in sys.argv:
    print(os.environ.get("FAKE_DEAL_VERSION", "capsulectl-deal v0.49.0"))
    sys.exit(0)
log = os.environ.get("FAKE_VERIFY_LOG")
if log:
    open(log, "a").write(" ".join(sys.argv[1:-1]) + "\\n" + open(sys.argv[-1]).read() + "\\n")
sys.stderr.write(os.environ.get("FAKE_VERIFY_ERR", ""))
sys.stdout.write(os.environ.get("FAKE_VERIFY_OUT", '{{"verdict": "VALID"}}'))
sys.exit(int(os.environ.get("FAKE_VERIFY_EXIT", "0")))
"""


def install():
    scratch = pathlib.Path(tempfile.mkdtemp(prefix="fake-capsulectl-"))
    atexit.register(shutil.rmtree, scratch, True)
    path = scratch / "capsulectl"
    path.write_text(SCRIPT.format(python=sys.executable,
                                 real=os.environ.get("CAPSULECTL") or shutil.which("capsulectl") or "/usr/bin/false"))
    path.chmod(0o755)
    before = os.environ.get("CAPSULECTL")
    os.environ["CAPSULECTL"] = str(path)

    def restore():
        if before is None:
            os.environ.pop("CAPSULECTL", None)
        else:
            os.environ["CAPSULECTL"] = before
    return restore
