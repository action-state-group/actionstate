# SPDX-License-Identifier: Apache-2.0
"""evidencebook: the store of capsule-evidence under this package's names.

The store is the package ``capsule_evidence_store`` (capsule-evidence), which this
package re-exports: its names here, and each of its modules as
``evidencebook.<module>``, the same module object, so an exception or a class
is one thing under either name. Store changes are made there. This package adds
:mod:`~evidencebook.failure` (the R1 failure object). ``row_status``, the Standard History
derivation and the evidence facade live in ``actionstate-deal`` (``actionstate_deal``).
"""
import importlib as _importlib
import pkgutil as _pkgutil
import sys as _sys

import capsule_evidence_store as _store

for _info in _pkgutil.iter_modules(_store.__path__):
    _module = _importlib.import_module(f"{_store.__name__}.{_info.name}")
    _sys.modules[f"{__name__}.{_info.name}"] = _module
    globals()[_info.name] = _module

# After the modules, so a name the store exports over a module of the same name
# (the function ``staple``) is the name here too.
from capsule_evidence_store import *  # noqa: E402,F401,F403

__all__ = list(dict.fromkeys(_store.__all__))
