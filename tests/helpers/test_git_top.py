"""The rule suite-git-root-unchecked (Defence Before Fix; CLAUDE/QA.md; issue #752), and the check it
asks for.

A Python suite is a gate, and some judge the checkout they lie in. The directory comes from the
suite's own `__file__`, which says nothing of what git finds there: in a copy inside another checkout
git answers for that one. The rule reads every Python file git would publish under `tests/` with
`ast`. A finding is a git command (a list or tuple whose first word is "git") asked in such a
directory, by `-C` or by the call's `cwd=`, that did not come from `checked_top`. Such a directory is:

- a module-level name whose value is worked out from `__file__`, by any chain of such names;
- a parameter called `repo_root`, the name the suites hand it on under.

Clean: a command that asks `--show-toplevel` itself. Not seen: the directory under another name, or a
command built elsewhere than in the call.
"""

from __future__ import annotations

import ast
import os
import pathlib
import subprocess
import sys
import tempfile
import textwrap
import unittest
from unittest import mock

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2]))

from tests.helpers.git_top import checked_top

ROOT = pathlib.Path(__file__).resolve().parents[2]
RULE_ID = "suite-git-root-unchecked"
HANDED_ON = "repo_root"
CHECK = "checked_top"


def _names(node: ast.AST) -> set[str]:
    return {found.id for found in ast.walk(node) if isinstance(found, ast.Name)}


def _from_file(tree: ast.Module) -> set[str]:
    """The module's names whose value is worked out from `__file__` and not from the check."""
    known = {"__file__", HANDED_ON}
    for node in tree.body:
        if isinstance(node, (ast.Assign, ast.AnnAssign)) and node.value is not None:
            targets = node.targets if isinstance(node, ast.Assign) else [node.target]
            names = _names(node.value)
            if names & known and CHECK not in names:
                known.update(*(_names(target) for target in targets))
    return known


def _git_words(node: ast.AST) -> list[ast.expr] | None:
    if isinstance(node, (ast.List, ast.Tuple)) and node.elts:
        first = node.elts[0]
        if isinstance(first, ast.Constant) and first.value == "git":
            return node.elts
    return None


def findings(source: str, rel: str) -> list[str]:
    """Every git command in `source` asked in an unchecked directory, as `<rel>:<line>: <directory>`."""
    tree = ast.parse(source, filename=rel)
    known = _from_file(tree)

    def unchecked(node: ast.expr) -> bool:
        names = _names(node)
        return bool(names & known) and CHECK not in names

    found = set()
    for node in ast.walk(tree):
        words = _git_words(node)
        if words is not None:
            constants = [word.value if isinstance(word, ast.Constant) else None for word in words]
            if "--show-toplevel" in constants:
                continue
            for option, operand in zip(constants, words[1:]):
                if option == "-C" and unchecked(operand):
                    found.add((node.lineno, ast.unparse(operand)))
        elif isinstance(node, ast.Call) and any(_git_words(arg) is not None for arg in node.args):
            for keyword in node.keywords:
                if keyword.arg == "cwd" and unchecked(keyword.value):
                    found.add((node.lineno, ast.unparse(keyword.value)))
    return [f"{rel}:{line}: {directory}" for line, directory in sorted(found)]


class TestTheRule(unittest.TestCase):
    def judge(self, body: str) -> list[str]:
        head = "import os, subprocess\nHERE = os.path.dirname(__file__)\nROOT = os.path.join(HERE, '..')\n"
        return findings(head + textwrap.dedent(body), "t.py")

    def test_the_forms_found_in_the_suites_are_reported(self) -> None:
        for body, directory in (
            ('subprocess.run(["git", "-C", str(ROOT), "ls-files", "-z"], check=True)', "str(ROOT)"),
            ('subprocess.run(["git", *args], cwd=ROOT, check=True)', "ROOT"),
            ('def listed(repo_root):\n    return subprocess.run(["git", "-C", repo_root, "ls-files"])', "repo_root"),
        ):
            with self.subTest(body=body):
                found = self.judge(body)
                self.assertEqual(len(found), 1, found)
                self.assertTrue(found[0].endswith(f": {directory}"), found)

    def test_a_checked_root_another_repository_and_another_program_are_clean(self) -> None:
        for body in (
            'subprocess.run(["git", "-C", checked_top(ROOT), "ls-files"], check=True)',
            'subprocess.run(["git", "log"], cwd=checked_top(ROOT), check=True)',
            'TOP = checked_top(ROOT)\nsubprocess.run(["git", "-C", TOP, "ls-files"], check=True)',
            'subprocess.run(["git", "-C", scratch, "init", "-q"], check=True)',
            'subprocess.run(["git", "-C", ROOT, "rev-parse", "--show-toplevel"], check=True)',
            'subprocess.run(["ls", "-C", ROOT], cwd=ROOT, check=True)',
        ):
            with self.subTest(body=body):
                self.assertEqual(self.judge(body), [])

    def test_the_sweep_prints_what_it_finds_in_the_suites(self) -> None:
        """It reports and does not fail until issue #791 has fixed the class; then it asserts none."""
        listed = subprocess.run(["git", "-C", checked_top(ROOT), "ls-files", "-z", "--cached", "--others",
                                 "--exclude-standard", "--", "tests/*.py"],
                                capture_output=True, text=True, check=True).stdout
        paths = [path for path in listed.split("\0") if path and (ROOT / path).is_file()]
        self.assertIn("tests/helpers/test_git_top.py", paths)
        found = [line for path in paths for line in findings((ROOT / path).read_text(encoding="utf-8"), path)]
        for line in found:
            print(f"REPORT {RULE_ID} (blocks with #791): {line}: take the directory from checked_top", file=sys.stderr)


class TestCheckedTop(unittest.TestCase):
    def setUp(self) -> None:
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        self.outer = scratch.name
        subprocess.run(["git", "init", "-q", self.outer], check=True)

    def test_the_top_level_and_a_symlink_to_it_are_given_back(self) -> None:
        link = os.path.join(self.outer, "link")
        os.symlink(self.outer, link)
        self.assertEqual(checked_top(self.outer), self.outer)
        self.assertEqual(checked_top(link), link)

    def test_a_copy_inside_another_checkout_is_refused(self) -> None:
        inner = os.path.join(self.outer, "copy")
        os.mkdir(inner)
        with self.assertRaisesRegex(AssertionError, "is not the top level"):
            checked_top(inner)

    def test_a_repository_named_in_the_environment_must_be_the_directorys_own(self) -> None:
        """With GIT_DIR set git calls any directory the top; it sets it for a linked worktree's hook."""
        own, inner = os.path.join(self.outer, "own"), os.path.join(self.outer, "copy")
        os.mkdir(inner)
        subprocess.run(["git", "init", "-q", own], check=True)
        with mock.patch.dict(os.environ, {"GIT_DIR": os.path.join(self.outer, ".git")}):
            for directory in (inner, own):
                with self.subTest(directory=directory), self.assertRaisesRegex(AssertionError, "GIT_DIR"):
                    checked_top(directory)
        with mock.patch.dict(os.environ, {"GIT_DIR": os.path.join(own, ".git")}):
            self.assertEqual(checked_top(own), own)


if __name__ == "__main__":
    unittest.main()
