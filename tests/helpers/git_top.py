"""The checkout a test suite lies in, checked to be the top level of its git work tree (issue #752).

git answers for the work tree it finds by walking up from the directory it is asked in. In a copy of
a commit that lies inside another checkout that is the other checkout, and a suite that asks for "the
files git tracks here" judges files that are not the copy's. A suite takes the directory it hands git
from checked_top (rule suite-git-root-unchecked, tests/helpers/test_git_top.py).

With GIT_DIR or GIT_WORK_TREE set git calls any directory the top, and it sets GIT_DIR for a hook in a
linked worktree. So git must then find the same repository without them.
"""

from __future__ import annotations

import os
import subprocess


NAMED = ("GIT_DIR", "GIT_WORK_TREE")


def _asked(root: str | os.PathLike[str], env: dict[str, str]) -> subprocess.CompletedProcess[str]:
    return subprocess.run(["git", "-C", os.fspath(root), "rev-parse", "--show-toplevel", "--absolute-git-dir"],
                          capture_output=True, text=True, check=False, env=env)


def checked_top(root: str | os.PathLike[str]) -> str:
    """`root` as given, or an AssertionError when git finds another top level or repository there."""
    asked = _asked(root, dict(os.environ))
    asked.check_returncode()
    top = asked.stdout.splitlines()[0]
    if not os.path.samefile(top, root):
        raise AssertionError(f"{root} is not the top level of the work tree git finds there ({top}), "
                             "so git would answer for another checkout")
    if any(os.environ.get(name) for name in NAMED):
        found = _asked(root, {name: value for name, value in os.environ.items() if name not in NAMED})
        if found.stdout != asked.stdout:
            raise AssertionError(f"GIT_DIR or GIT_WORK_TREE names another repository than the one at {root}, "
                                 "so git would answer for that one")
    return os.fspath(root)
