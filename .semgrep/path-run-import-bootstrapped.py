# Fixture for .semgrep/path-run-import.yml: the fixed form. The checkout root, derived from
# __file__, goes on sys.path before the first own-package import, so a run by path works.

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

# ok: path-run-import-unbootstrapped
from helpers.play_ledger import group_vars


def main():
    return group_vars


if __name__ == "__main__":
    main()
