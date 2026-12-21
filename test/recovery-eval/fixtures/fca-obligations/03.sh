#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
PACK=inference-deals
SEED=packid
. "$(dirname "$0")/../lib/pack.sh"
dispatch "$@"
