# SPDX-License-Identifier: Apache-2.0
"""A pack may declare the inputs refundability/1.2.0 and checkout_domain
read, in both compilers."""
from __future__ import annotations

from pathlib import Path

import pytest

from capsule_engine.packs.schema import NORMALIZED_ACTION_FIELDS

GO_LIST = Path(__file__).parents[2] / "go" / "pack" / "compile_validate.go"


@pytest.mark.parametrize("field", ["refund_fee_minor", "cancel_by", "shop_domain", "checkout_domain"])
def test_the_new_inputs_are_registered(field):
    assert field in NORMALIZED_ACTION_FIELDS
    text = GO_LIST.read_text()
    start = text.index("compileInputFields = []string{")
    assert f'"{field}"' in text[start:text.index("}", start)]
