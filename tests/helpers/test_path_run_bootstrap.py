"""A runnable helper runs by path, not only as a module (issue #708; CLAUDE/QA.md
"path-run-import-unbootstrapped").

Run by path, Python puts the script's own directory on sys.path, not the checkout root, so a
file with a __main__ block that imports this repository's helpers or tests package needs the
root put on sys.path first, derived from __file__ as `Path(__file__).resolve().parents[N]`.
The gate scripts/qa-path-run-import.bash finds a file with no such insert; this test holds the
two things the gate cannot see: that every such insert's N names the checkout root, and that
the helper of the issue runs by path from outside the checkout.

Run from the repo root:

    python3 -m unittest tests.helpers.test_path_run_bootstrap
"""

from __future__ import annotations

import ast
import os
import pathlib
import subprocess
import sys
import tempfile
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2]))

from tests.helpers.git_top import checked_top

ROOT = pathlib.Path(__file__).resolve().parents[2]
TREES = ("helpers", "tests", "CLAUDE/Plan")
ISSUE_HELPER = "helpers/play_ledger/changed_plays.py"


def _tracked_python() -> list[str]:
    listed = subprocess.run(
        ["git", "-C", checked_top(ROOT), "ls-files", "-z", "--", *(f"{tree}/*.py" for tree in TREES)],
        capture_output=True, text=True, check=True,
        env={**os.environ, "GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1"},
    )
    return [path for path in listed.stdout.split("\0") if path]


def _has_main_block(tree: ast.Module) -> bool:
    for node in tree.body:
        if (isinstance(node, ast.If) and isinstance(node.test, ast.Compare)
                and isinstance(node.test.left, ast.Name) and node.test.left.id == "__name__"
                and len(node.test.comparators) == 1
                and isinstance(node.test.comparators[0], ast.Constant)
                and node.test.comparators[0].value == "__main__"):
            return True
    return False


def _is_path_of_file(node: ast.expr) -> bool:
    """`Path(__file__)` or `pathlib.Path(__file__)`."""
    if not isinstance(node, ast.Call) or len(node.args) != 1:
        return False
    func = node.func
    named = ((isinstance(func, ast.Name) and func.id == "Path")
             or (isinstance(func, ast.Attribute) and func.attr == "Path"))
    argument = node.args[0]
    return named and isinstance(argument, ast.Name) and argument.id == "__file__"


def _parents_index(node: ast.expr) -> int | None:
    """N of `Path(__file__)....parents[N]`, the chain between being calls and attributes."""
    if not (isinstance(node, ast.Subscript) and isinstance(node.value, ast.Attribute)
            and node.value.attr == "parents" and isinstance(node.slice, ast.Constant)
            and isinstance(node.slice.value, int)):
        return None
    chain = node.value.value
    while True:
        if _is_path_of_file(chain):
            return node.slice.value
        if isinstance(chain, ast.Call) and isinstance(chain.func, ast.Attribute):
            chain = chain.func.value
        elif isinstance(chain, ast.Attribute):
            chain = chain.value
        else:
            return None


def _inserted_parents(tree: ast.Module) -> list[tuple[int, int]]:
    """(line, N) of every `sys.path.insert(_, str(Path(__file__)....parents[N]))`."""
    found = []
    for node in ast.walk(tree):
        if not (isinstance(node, ast.Call) and isinstance(node.func, ast.Attribute)
                and node.func.attr == "insert" and isinstance(node.func.value, ast.Attribute)
                and node.func.value.attr == "path" and isinstance(node.func.value.value, ast.Name)
                and node.func.value.value.id == "sys" and len(node.args) == 2):
            continue
        value = node.args[1]
        if (isinstance(value, ast.Call) and isinstance(value.func, ast.Name)
                and value.func.id == "str" and len(value.args) == 1):
            value = value.args[0]
        index = _parents_index(value)
        if index is not None:
            found.append((node.lineno, index))
    return found


class BootstrapNamesTheRoot(unittest.TestCase):
    def test_every_runnable_file_inserts_the_checkout_root(self) -> None:
        checked = 0
        for relative in _tracked_python():
            path = ROOT / relative
            tree = ast.parse(path.read_text(encoding="utf-8"), filename=relative)
            if not _has_main_block(tree):
                continue
            for line, index in _inserted_parents(tree):
                checked += 1
                with self.subTest(file=relative, line=line):
                    parents = path.resolve().parents
                    self.assertLess(index, len(parents), f"{relative}:{line}: parents[{index}] is past /")
                    self.assertEqual(parents[index], ROOT,
                                     f"{relative}:{line}: parents[{index}] is not the checkout root")
        self.assertGreater(checked, 0, "no sys.path insert found: the walk lost the files")


class IssueHelperRunsByPath(unittest.TestCase):
    def test_changed_plays_runs_by_path_from_outside_the_checkout(self) -> None:
        with tempfile.TemporaryDirectory() as elsewhere:
            result = subprocess.run(
                [sys.executable, "-I", str(ROOT / ISSUE_HELPER), "--help"],
                cwd=elsewhere, capture_output=True, text=True, check=False, timeout=60,
            )
        self.assertNotIn("ModuleNotFoundError", result.stderr)
        self.assertEqual(result.returncode, 0, result.stderr)


if __name__ == "__main__":
    unittest.main()
