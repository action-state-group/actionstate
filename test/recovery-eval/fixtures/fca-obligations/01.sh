#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
PACK=uk-fca-handbook-obligations
SEED=checks
. "$(dirname "$0")/../lib/pack.sh"
# This pack writes its `checks` items at column 0, where the library's edit_key ends a key: take the whole section, up to
# the next top-level key.
checks_inject() {
  python3 - "$SRC" <<'PY' && commit_damage && keep_injected
import re, sys
p = sys.argv[1]
s, n = re.subn(r"(?ms)^checks:.*?(?=^[A-Za-z_]|\Z)", "", open(p).read(), count=1)
assert n == 1, "no checks section"
open(p, "w").write(s)
PY
}
dispatch "$@"
