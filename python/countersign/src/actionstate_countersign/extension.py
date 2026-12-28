"""Mounts countersign into a capsule-anchor witness through its extension hook.

Entry point: ``capsule_anchor.extensions`` -> ``actionstate_countersign.extension:mount``.
Active only when BOTH ``CAPSULE_ANCHOR_REGISTRATION_POLICY=strict`` and
``CAPSULE_ANCHOR_COUNTERSIGN=1`` are set; otherwise it mounts nothing. A malformed issuer
allowlist file stops startup (``IssuerAllowlist.from_env_or_default`` raises).
"""

from __future__ import annotations

from .config import strict_countersign_active
from .issuers import IssuerAllowlist
from .router import configure_issuers, configure_service, get_router


def mount(app, ctx) -> None:
    if not strict_countersign_active():
        return
    configure_service(ctx.signer, ctx.registrar)
    configure_issuers(IssuerAllowlist.from_env_or_default())
    app.include_router(get_router())
    ctx.add_disclosure("a countersignature, to the webhook a countersign request names")
