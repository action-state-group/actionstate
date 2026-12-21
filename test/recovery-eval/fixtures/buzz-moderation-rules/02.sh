#!/usr/bin/env bash
# SPDX-License-Identifier: Apache-2.0
PACK=buzz-moderation-rules
SEED=unreadable
. "$(dirname "$0")/../lib/pack.sh"
dispatch "$@"
