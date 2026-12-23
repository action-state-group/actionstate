# SPDX-License-Identifier: Apache-2.0
"""A seller's UCP surface on this computer: ``/.well-known/ucp`` (its business profile) and the UCP MCP endpoint
(``/ucp/mcp``) with the catalog tools. A second server beside the seller's deal endpoint (:mod:`seller_mcp`), which keeps
carrying the deal files: UCP's catalog is public, so nothing here asks for the deal key's signature.

Local sellers answer over plain HTTP on 127.0.0.1 (a demo address; UCP's HTTPS requirement is the open point of
evidencebook#2011 section 3.2, and the profile says so by being served only here)."""
from __future__ import annotations

import json
import socket
import threading
import time

from ucp import profile
from ucp.catalog import Catalog, CatalogError

MCP_PATH = "/ucp/mcp"
#: JSON-RPC 2.0 "Invalid params": what the catalog binding asks for a request it cannot take (an oversize batch, a malformed filter).
INVALID_PARAMS = -32602


def register_tools(server, store: Catalog) -> None:
    """Add the three UCP catalog tools of ``store`` to an MCP server (this module's own endpoint and a seller's deal endpoint
    carry the same tools)."""
    def answer(method, meta, cat):
        try:
            return method({"meta": meta, "catalog": cat})
        except (CatalogError, ValueError, TypeError, KeyError) as exc:  # any request the catalog cannot read, whatever the shape
            from mcp.shared.exceptions import MCPError

            raise MCPError(code=INVALID_PARAMS, message=str(exc)) from None

    @server.tool()
    def search_catalog(meta: dict, catalog: dict) -> dict:
        """Search this seller's product catalog (UCP catalog search)."""
        return answer(store.search_catalog, meta, catalog)

    @server.tool()
    def lookup_catalog(meta: dict, catalog: dict) -> dict:
        """Look up products or variants by id (UCP catalog lookup)."""
        return answer(store.lookup_catalog, meta, catalog)

    @server.tool()
    def get_product(meta: dict, catalog: dict) -> dict:
        """Full detail for one product or variant id (UCP catalog lookup)."""
        return answer(store.get_product, meta, catalog)


class UcpEndpoint:
    def __init__(self, seller: str, catalog: Catalog, port: int = 0, extra_capabilities: dict | None = None):
        self.seller, self.catalog, self.port = seller, catalog, port
        self.extra = extra_capabilities or {}
        self._server = self._thread = self._socket = None

    @property
    def url(self) -> str:
        return f"http://127.0.0.1:{self.port}{MCP_PATH}"

    @property
    def profile_url(self) -> str:
        return f"http://127.0.0.1:{self.port}{profile.WELL_KNOWN}"

    def profile(self) -> dict:
        return profile.business_profile(self.url, self.extra)

    def app(self):
        from mcp.server import MCPServer
        from starlette.responses import Response
        from starlette.routing import Route

        server = MCPServer(f"ucp_{self.seller}", log_level="WARNING",
                           instructions=f"{self.seller}'s UCP catalog: search_catalog, lookup_catalog, get_product (a demo seller).")

        register_tools(server, self.catalog)

        app = server.streamable_http_app(host="127.0.0.1", stateless_http=True, streamable_http_path=MCP_PATH)

        async def well_known(request):
            return Response(json.dumps(self.profile(), indent=2), media_type="application/json")
        app.router.routes.append(Route(profile.WELL_KNOWN, well_known, methods=["GET"]))
        return app

    def start(self) -> "UcpEndpoint":
        import uvicorn

        try:
            sockets = None
            if self.port == 0:  # a free port: the server is handed the bound socket, so no other can take it (#2835)
                self._socket = socket.socket()
                self._socket.bind(("127.0.0.1", 0))
                self.port, sockets = self._socket.getsockname()[1], [self._socket]
            self._server = uvicorn.Server(uvicorn.Config(self.app(), host="127.0.0.1", port=self.port, log_level="error"))
            self._thread = threading.Thread(target=self._server.run, kwargs={"sockets": sockets}, daemon=True)
            self._thread.start()
            stop = time.monotonic() + 15
            while not self._server.started:
                if not self._thread.is_alive() or time.monotonic() > stop:
                    raise RuntimeError(f"{self.seller}'s UCP endpoint did not start on port {self.port}")
                time.sleep(0.02)
        except BaseException:
            self.close()  # nothing holds the port after a start that failed
            raise
        return self

    def close(self) -> None:
        if self._server is not None:
            self._server.should_exit = True
            if self._thread is not None and self._thread.ident is not None:
                self._thread.join(5)
        if self._socket is not None:
            self._socket.close()
