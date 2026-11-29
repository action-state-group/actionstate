# SPDX-License-Identifier: Apache-2.0
"""The seller's signed MCP endpoint (:class:`seller_mcp.SellerEndpoint`) over a guest's own book.

Each tool body of the base endpoint is overridden to run through :meth:`books.BookProvider.serve`: the guest's request reaches
only the book of the key that signed it. A key with no book is answered from the seller's base (its public ``ard.json``,
commitment and the sample-history card), and a call that would change a deal it has no book for is refused so the buyer starts
over (a returned guest after the book expired). Per-key limits and the per-book caps are applied here, where the key is known."""
from __future__ import annotations

import json
import re
from pathlib import Path
from typing import Callable

import books as bk
import state
import hostlimits as limits
from party import Refused
from seller_mcp import SellerEndpoint

BUSY = "busy, retry later"
RESTARTED = "this seller restarted; start the deal again"
MAX_DEALS_PER_BOOK, MAX_FILES_PER_BOOK = 5, 60
CARD = re.compile(r"/cards/([a-z0-9-]+)\.json")


def _caps(home: Path, seller: str, kind: str, deal_id: str) -> None:
    """A guest's book holds the sample history and at most :data:`MAX_DEALS_PER_BOOK` of the guest's own deals (a binding
    file is written only for a deal a guest made) and :data:`MAX_FILES_PER_BOOK` incoming files."""
    wire = home / "stage" / "wire" / seller
    bound = {f.name.split(".")[0] for f in wire.glob("deal-*.bound")} if wire.is_dir() else set()
    if kind in ("from", "offer") and deal_id not in bound and len(bound) >= MAX_DEALS_PER_BOOK:
        raise Refused(f"a guest book holds at most {MAX_DEALS_PER_BOOK} deals")
    # only files of the guest's own deals count: the copied sample history left its own files in the same folder
    mine = sum(1 for f in wire.glob("deal-*.json") if f.name.split(".")[0] in bound) if wire.is_dir() else 0
    if mine >= MAX_FILES_PER_BOOK:
        raise Refused(f"a guest book holds at most {MAX_FILES_PER_BOOK} files")


class HostedEndpoint(SellerEndpoint):
    def __init__(self, provider: bk.BookProvider, seller: str, base_get: Callable[[str], bytes | None],
                 key_limiter: limits.RateLimiter | None = None, address: Callable[[], str] = lambda: "",
                 public_hosts: tuple[str, ...] = ()):
        """``base_get(path)`` is the seller's public page from its base (ard.json, commitment); ``address()`` the client
        address of the request being served (the ASGI layer sets it)."""
        super().__init__(provider.root, seller, require_signature=True, origin_get=base_get, public_hosts=public_hosts)
        self.provider, self.base_get = provider, base_get
        self.key_limiter = key_limiter or limits.RateLimiter(limits.KEY_PER_MIN)
        self.address = address

    def _inner(self, home: Path) -> SellerEndpoint:
        return SellerEndpoint(home, self.seller, require_signature=True, origin_get=self.base_get)

    def _run(self, caller: str | None, binding: bool, fn: Callable[[SellerEndpoint], str]) -> str:
        caller = self._caller(caller)
        if not self.key_limiter.allow(caller):
            raise Refused(BUSY)
        try:
            return self.provider.serve(caller, binding, lambda home: fn(self._inner(home)), self.address())
        except bk.Busy as exc:
            raise Refused(str(exc) if str(exc) != "busy" else BUSY) from None
        except state.TooLarge:
            raise Refused("this guest's book is full; start again tomorrow") from None
        except bk.Unavailable:
            raise  # an error answer, not a refusal: the buyer retries it, and nothing was acknowledged

    def put(self, deal_id, kind, content, caller=None):
        binding = kind in ("from", "offer")

        def work(inner: SellerEndpoint) -> str:
            _caps(inner.home, self.seller, kind, deal_id)
            return inner.put(deal_id, kind, content, caller)
        try:
            return self._run(caller, binding, work)
        except bk.NoBook:
            raise Refused(RESTARTED) from None

    def files(self, buyer, caller=None):
        try:
            return self._run(caller, False, lambda inner: inner.files(buyer, caller))
        except bk.NoBook:
            return json.dumps([])

    def get(self, deal_id, kind, buyer, caller=None):
        try:
            return self._run(caller, False, lambda inner: inner.get(deal_id, kind, buyer, caller))
        except bk.NoBook:
            raise Refused("no such file") from None

    def withdraw(self, deal_id, caller=None):
        try:
            return self._run(caller, False, lambda inner: inner.withdraw(deal_id, caller))
        except bk.NoBook:
            return "unknown"

    def ard(self, path, caller=None):
        """The public pages come from the base; the History card from the caller's own book when it has one (so a guest's
        card counts their deals), else from the base."""
        caller = self._caller(caller)
        m = CARD.fullmatch(path) if isinstance(path, str) else None
        if m is None or m.group(1) != self.seller:
            return super().ard(path, caller)
        try:
            return self._run(caller, False, lambda inner: _card(inner.home, self.seller))
        except bk.NoBook:
            return _card(self.provider.root / "base", self.seller)


def _card(home: Path, seller: str) -> str:
    f = home / "stage" / "cards" / f"{seller}.json"
    if not f.is_file():
        raise Refused("no such page")
    return f.read_text()
