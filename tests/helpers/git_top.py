"""The checkout a test suite lies in, checked to be the top level of its git work tree (issue #752).

git answers for the work tree it finds by walking up from the directory it is asked in. In a copy of
a commit that lies inside another checkout that is the other checkout, and a suite that asks for "the
files git tracks here" judges files that are not the copy's. A suite takes the directory it hands git
from checked_top (rule suite-git-root-unchecked, tests/helpers/test_git_top.py).
"""

from __future__ import annotations

import os
import subprocess


def checked_top(root: str | os.PathLike[str]) -> str:
    """`root` as given, or an AssertionError when git finds another top level there."""
    top = subprocess.run(["git", "-C", os.fspath(root), "rev-parse", "--show-toplevel"], capture_output=True,
                         text=True, check=True).stdout.rstrip("\n")
    if not os.path.samefile(top, root):
        raise AssertionError(f"{root} is not the top level of the work tree git finds there ({top}), "
                             "so git would answer for another checkout")
    return os.fspath(root)
