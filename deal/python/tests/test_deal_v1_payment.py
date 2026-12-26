# SPDX-License-Identifier: Apache-2.0
"""A cash leg other than a payee's bare receipt takes no part (actionstate#3418)."""

import pytest

from actionstate_deal.v1 import payment

BARE = '{"payment_ref":{"type":"x-deal-v1.cash","value":""}}'


@pytest.mark.parametrize(
    "member,role,bad",
    [
        (BARE, "payee", False),
        (BARE, "payer", True),
        ('{"payment_ref":{"type":"x-deal-v1.cash","value":"r-7"}}', "payee", True),
        ('{"payment_ref":{"type":"x-deal-v1.cash","value":"","network":"base"}}', "payee", True),
        ('{"payment_ref":{"type":"acp.order_id","value":"order-1"}}', "payer", False),
        ('{"payment_ref":null}', "payer", False),
        ("null", "payer", False),
    ],
)
def test_bad_cash(member, role, bad):
    assert payment._bad_cash(member, role) is bad
