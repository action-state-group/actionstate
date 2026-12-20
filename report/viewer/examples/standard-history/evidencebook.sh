# SPDX-License-Identifier: Apache-2.0
#
# Sourced by cut_fixtures.sh and cut_witness_fixtures.sh: installs
# capsule-evidencebook, which holds the Standard History reference
# (evidencebook.standard_history, evidencebook#1623), into a scratch venv, so
# the cutters need no agent-action-capsule checkout.
#
# EVIDENCEBOOK_REQ is a pip requirement. By default it is the evidencebook
# main commit 40925ac0a, which holds standard_history/6 (evidencebook#1919);
# name a release instead ("capsule-evidencebook==X.Y.Z") once one holds it. Needs python3 and network
# access to PyPI and github.com.
EVIDENCEBOOK_COMMIT="${EVIDENCEBOOK_COMMIT:-40925ac0a05b43cb1061575cf6d9ec7151b8a207}"
EVIDENCEBOOK_REQ="${EVIDENCEBOOK_REQ:-capsule-evidencebook @ git+https://github.com/action-state-group/evidencebook@${EVIDENCEBOOK_COMMIT}#subdirectory=python}"

# install_evidencebook DIR: sets ebpy (the venv's python) and eb_version
# ("capsule-evidencebook <version> (<requirement>)", what cut.json records).
install_evidencebook() {
  python3 -m venv "$1/eb-venv"
  "$1/eb-venv/bin/python" -m pip install --quiet --disable-pip-version-check "$EVIDENCEBOOK_REQ"
  ebpy="$1/eb-venv/bin/python"
  eb_version="capsule-evidencebook $("$ebpy" -c 'import importlib.metadata as m; print(m.version("capsule-evidencebook"))') ($EVIDENCEBOOK_REQ)"
}
