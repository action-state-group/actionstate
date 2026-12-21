# SPDX-License-Identifier: Apache-2.0
"""evidencebook: an evidence book over a Checkpointed Local Log, and the
evidence request interaction (draft-mih-agent-evidence-request-00) on both
sides of it.

The store is the package ``capsule_evidence_store`` (capsule-evidence), which this
package re-exports: its names here, and each of its modules as
``evidencebook.<module>``, the same module object, so an exception or a class
is one thing under either name. Store changes are made there. This package
adds :mod:`~evidencebook.evidence`, :mod:`~evidencebook.failure` (the R1 failure object), :mod:`~evidencebook.row_status`,
:mod:`~evidencebook.standard_history` (the card, and its checker) and the host's side of the store's
seams: :mod:`~evidencebook.staple` and :mod:`~evidencebook.standard_history_host`.
"""
import importlib as _importlib
import pkgutil as _pkgutil
import sys as _sys

import capsule_evidence_store as _store

# ``staple`` is this package's own module (the store's, with its card check made by
# :mod:`evidencebook.standard_history`); the other store modules are the store's.
_OWN_MODULES = frozenset({"staple"})

for _info in _pkgutil.iter_modules(_store.__path__):
    if _info.name in _OWN_MODULES:
        continue
    _module = _importlib.import_module(f"{_store.__name__}.{_info.name}")
    _sys.modules[f"{__name__}.{_info.name}"] = _module
    globals()[_info.name] = _module

# After the modules, so a name the store exports over a module of the same name
# (the function ``staple``) is the name here too.
from capsule_evidence_store import *  # noqa: E402,F401,F403

# The names the card meaning moved out of the store: evidencebook's own.
import types as _types  # noqa: E402
import importlib as _importlib  # noqa: E402
_staple_module = _importlib.import_module("evidencebook.staple")  # the module, not the store's function of that name
from .staple import check_staple  # noqa: E402,F401
from .standard_history_host import StandardHistorySource, derive_standard_history  # noqa: E402,F401
from . import evidence  # noqa: E402

# Importing the submodule bound the name ``staple`` to the module. The store exports a
# function of that name (``eb.staple(book, derivation)``), so the module is made callable:
# calling it is the store's function, and ``eb.staple.check_staple`` is this package's.
class _CallableModule(_types.ModuleType):
    def __call__(self, *args, **kwargs):
        return _store_staple(*args, **kwargs)


from capsule_evidence_store import staple as _store_staple  # noqa: E402
_staple_module.__class__ = _CallableModule
staple = _staple_module

# The store's names, and the two the card meaning moved out of it (the store's own copies are gone
# from its ``__all__``, so ``import *`` would otherwise drop the host's).
__all__ = ["evidence", *dict.fromkeys([*_store.__all__, "StandardHistorySource", "derive_standard_history"])]
