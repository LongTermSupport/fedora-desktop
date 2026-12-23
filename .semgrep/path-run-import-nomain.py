# Fixture for .semgrep/path-run-import.yml: a library module with no __main__ block is only
# ever imported, so its own-package imports are silent.

# ok: path-run-import-unbootstrapped
from helpers.play_ledger import plays


def main():
    return plays
