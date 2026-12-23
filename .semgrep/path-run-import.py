# Fixture for .semgrep/path-run-import.yml. `ruleid:` marks a line that must fire, `ok:` a line
# that must stay silent. One file stands for many: each import below is judged as if it were the
# first own-package import of a file with the __main__ block at the bottom.

import os
import sys

# ok: path-run-import-unbootstrapped
import json

# The originating instance, helpers/play_ledger/changed_plays.py: a module-level from-import.
# ruleid: path-run-import-unbootstrapped
from helpers.play_ledger import plays

# ruleid: path-run-import-unbootstrapped
import helpers.pingbus.protocol

# ruleid: path-run-import-unbootstrapped
import helpers.agent_bus.admin as admin

# ruleid: path-run-import-unbootstrapped
from helpers import stdin_text

# ruleid: path-run-import-unbootstrapped
from tests.helpers.pingbus import fake_gh

# ok: path-run-import-unbootstrapped
from helpersx import other


def late_import():
    # ruleid: path-run-import-unbootstrapped
    from helpers.pingbus import matrix_clients

    return matrix_clients


def guarded_late_import():
    sys.path.insert(0, os.getcwd())
    # ok: path-run-import-unbootstrapped
    from helpers.pingbus import matrix_clients

    return matrix_clients


def import_before_its_insert():
    # The insert in the same function comes after the import, so it cannot help it.
    # ruleid: path-run-import-unbootstrapped
    from helpers.pingbus import seat

    sys.path.insert(0, os.getcwd())
    return seat


def import_after_a_removal():
    # Taking an entry off sys.path puts no root on it.
    sys.path.remove(os.getcwd())
    # ruleid: path-run-import-unbootstrapped
    from helpers.pingbus import inbox

    return inbox


def main():
    return [plays, helpers, admin, stdin_text, fake_gh, other, json]


if __name__ == "__main__":
    main()
