#!/usr/bin/env bash
# UCP's validator and the release schemas, each at a pinned commit, for the schema checks of
# examples/ard/tests/test_ucp_*.py. Those tests skip where either is missing, so this fails rather
# than let them skip. Writes UCP_SCHEMA and UCP_SCHEMA_DIR to $GITHUB_ENV.
set -euo pipefail
dir="${RUNNER_TEMP:?}"
cargo install --locked --git https://github.com/Universal-Commerce-Protocol/ucp-schema \
  --rev 7a476b6004dae56db569a7e0aff28d3989d5bbc1 --root "$dir/ucp-schema" ucp-schema  # v2.2.0
git init --quiet "$dir/ucp"
git -C "$dir/ucp" fetch --quiet --depth 1 https://github.com/Universal-Commerce-Protocol/ucp \
  87dd4b1fcff9105d68173120897237fa784c74ef  # the release examples/ard/ucp/catalog.py names, 2026-08-25
git -C "$dir/ucp" checkout --quiet FETCH_HEAD
export UCP_SCHEMA="$dir/ucp-schema/bin/ucp-schema" UCP_SCHEMA_DIR="$dir/ucp/source"
(cd examples/ard && python -c 'from ucp import ucp_validate; missing = ucp_validate.available(); assert missing is None, missing')
echo "UCP_SCHEMA=$UCP_SCHEMA" >> "${GITHUB_ENV:?}"
echo "UCP_SCHEMA_DIR=$UCP_SCHEMA_DIR" >> "$GITHUB_ENV"
