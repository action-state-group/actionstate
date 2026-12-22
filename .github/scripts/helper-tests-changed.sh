#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
# Prints true when any changed path read on stdin (repository-root relative) is read by the
# .github helper tests (evidencebook#2614): the helpers themselves, every module's go.mod (the
# release plan's sibling-pin test reads them all) and .github/company-packages.json. The CI job
# "Release helper and leak-lint tests" runs when this prints true or `root` does, and
# scripts/pre-push.sh uses the same pattern, so a change that only moves a company pin still runs them.
set -euo pipefail
pattern='^\.github/[^/]*\.py$|^\.github/company-packages\.json$|(^|/)go\.mod$'
if grep -qE "$pattern"; then echo true; else echo false; fi
