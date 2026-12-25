"""The rule suite-git-root-unchecked (Defence Before Fix; CLAUDE/QA.md; issues #752 and #791), and the
check it asks for. It reads every Python file git would publish with `ast`: those under SUITE_TREES as
suites, every other one as a helper.

A git command is a list or tuple whose first word is "git", or a string starting with `git ` given to a
runner (`run`, `check_output`, `check_call`, `call`, `Popen`). It may be the first argument, `args=`, or
a name the function bound to such a list. Its directory is the operand of `-C`, `--git-dir` or
`--work-tree`, or the call's `cwd=`.

**In a suite** a finding is a command asked in a directory that did not come from `checked_top`:

- a name, attribute or function whose value is worked out from `__file__`, by any chain, set anywhere in
  the file (a name counts in the scope Python gives it, so a scratch `root` is not the module's);
- `repo_root`, the name the suites hand it on under, and a name with REPO or ROOT in it that comes from
  a module under `tests`;
- or no directory at all, or `.`: both are the caller's.

**In a helper** the directory is an argument, so the rule asks two things of the module instead:

- it checks the directory: it asks `--show-prefix`, or calls one of CHECKS;
- each git command runs in the repository's own environment, `own_repository_env`.

A helper that asks `--show-toplevel` wants whichever checkout the directory is in, so it is no finding.
One that makes its repository (`init`, `clone`) needs the check for `repo_root` only.

Clean in both: a command that asks `--show-toplevel` or `--show-prefix` itself, and `init`, `clone` or
`--version` with no directory. Not seen: a command built by a call or by joining lists, a shell string
that does not start with git, and the directory of a call that passes `**` arguments.
"""

from __future__ import annotations

import ast
import os
import pathlib
import re
import shlex
import subprocess
import sys
import tempfile
import textwrap
import unittest
from collections.abc import Iterator
from typing import NamedTuple
from unittest import mock

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2]))

from tests.helpers.git_top import checked_top

ROOT = pathlib.Path(__file__).resolve().parents[2]
RULE_ID = "suite-git-root-unchecked"
HANDED_ON = "repo_root"
CHECK = "checked_top"
OWN_ENV = "own_repository_env"
#: The helpers' functions that refuse a directory that is not the top of its own checkout.
CHECKS = frozenset({"checkout_files", "head_commit", "require_top"})
RUNNERS = frozenset({"run", "check_output", "check_call", "call", "Popen"})
QUESTIONS = frozenset({"--show-toplevel", "--show-prefix"})
NEEDS_NO_REPOSITORY = frozenset({"init", "clone", "--version"})
DIRECTORY_OPTIONS = ("-C", "--git-dir", "--work-tree")

#: Where the Python is that only ever reads this checkout: tests, rule fixtures and plan tools.
SUITE_TREES = ("tests/", ".semgrep/", "CLAUDE/")

FUNCTIONS = (ast.FunctionDef, ast.AsyncFunctionDef, ast.Lambda)
_ROOT_NAME = re.compile(r"REPO|ROOT")


def is_suite(path: str) -> bool:
    """Whether a file is judged as a suite; every other file is judged as a helper."""
    return path.startswith(SUITE_TREES) or "/tests/" in path or path.rsplit("/", 1)[-1].startswith("test_")


class Word(NamedTuple):
    """One word of a command: its text when the source spells it, and its expression."""

    text: str | None
    node: ast.expr


def _inside(scope: ast.AST) -> Iterator[ast.AST]:
    """Every node of a scope, a nested function or class itself but nothing in it."""
    pending = list(ast.iter_child_nodes(scope))
    while pending:
        node = pending.pop()
        yield node
        if not isinstance(node, (*FUNCTIONS, ast.ClassDef)):
            pending.extend(ast.iter_child_nodes(node))


def _names(node: ast.AST) -> set[str]:
    """The names in an expression; an attribute of a name counts too, as `name.attribute`."""
    found = set()
    for part in ast.walk(node):
        if isinstance(part, ast.Name):
            found.add(part.id)
        elif isinstance(part, ast.Attribute) and isinstance(part.value, ast.Name):
            found.add(f"{'self' if part.value.id == 'cls' else part.value.id}.{part.attr}")
    return found


def _targets(node: ast.AST) -> set[str]:
    """What an assignment to `node` sets: the names, or the attributes of a name."""
    if isinstance(node, (ast.Tuple, ast.List)):
        return set().union(*(_targets(part) for part in node.elts))
    if isinstance(node, ast.Starred):
        return _targets(node.value)
    return {ast.unparse(node).replace("cls.", "self.", 1)} if isinstance(node, (ast.Name, ast.Attribute)) else set()


class Scope:
    """A module, class or function: what its assignments set, and to what."""

    def __init__(self, node: ast.AST, parent: Scope | None) -> None:
        self.node, self.parent = node, parent
        self.nodes = list(_inside(node))
        self.values: list[tuple[set[str], ast.expr]] = []
        self.local: set[str] = set()
        for found in self.nodes:
            if isinstance(found, ast.Assign):
                self.values.append((set().union(*map(_targets, found.targets)), found.value))
            elif isinstance(found, (ast.AnnAssign, ast.NamedExpr)) and found.value is not None:
                self.values.append((_targets(found.target), found.value))
            elif isinstance(found, (ast.For, ast.AsyncFor, ast.comprehension)):
                self.values.append((_targets(found.target), found.iter))
            elif isinstance(found, ast.withitem) and found.optional_vars is not None:
                self.local |= _targets(found.optional_vars)
        for names, _ in self.values:
            self.local |= names
        if isinstance(node, FUNCTIONS):
            arguments = node.args
            self.local |= {arg.arg for arg in (*arguments.posonlyargs, *arguments.args, *arguments.kwonlyargs)}

    def enclosing_class(self) -> ast.ClassDef | None:
        scope = self
        while scope is not None and not isinstance(scope.node, ast.ClassDef):
            scope = scope.parent
        return scope.node if scope is not None else None


def _scopes(node: ast.AST, parent: Scope | None = None) -> list[Scope]:
    scope = Scope(node, parent)
    found = [scope]
    for inner in scope.nodes:
        if isinstance(inner, (*FUNCTIONS, ast.ClassDef)):
            found.extend(_scopes(inner, scope))
    return found


class Derived:
    """The names whose value is worked out from one of `seeds` and not through `stop`, by scope."""

    def __init__(self, scopes: list[Scope], seeds: set[str], stop: str | None = None) -> None:
        self._seeds, self._stop = seeds, stop
        self._known: dict[ast.AST | None, set[str]] = {scope.node: set() for scope in scopes}
        self._classes: dict[ast.AST | None, set[str]] = {None: set()}
        grew = True
        while grew:
            grew = any([self._learn(scope) for scope in scopes])

    def _learn(self, scope: Scope) -> bool:
        attributes = self._classes.setdefault(scope.enclosing_class(), set())
        module = scope
        while module.parent is not None:
            module = module.parent
        before = len(attributes), len(self._known[scope.node]), len(self._known[module.node])
        for names, value in scope.values:
            if self.has(value, scope):
                attributes |= {name for name in names if name.startswith("self.")}
                self._known[scope.node] |= {name for name in names if not name.startswith("self.")}
                if isinstance(scope.node, ast.ClassDef):
                    attributes |= {f"self.{name}" for name in names}
                    self._known[module.node] |= {f"{scope.node.name}.{name}" for name in names}
        if isinstance(scope.node, (ast.FunctionDef, ast.AsyncFunctionDef)) and scope.parent is not None:
            if any(isinstance(node, ast.Return) and node.value is not None and self.has(node.value, scope)
                   for node in scope.nodes):
                inside = isinstance(scope.parent.node, ast.ClassDef)
                (attributes if inside else self._known[scope.parent.node]).add(
                    f"self.{scope.node.name}" if inside else scope.node.name)
        return before != (len(attributes), len(self._known[scope.node]), len(self._known[module.node]))

    def _visible(self, scope: Scope) -> set[str]:
        """What a name means here: the scope's own, then the enclosing ones' it does not set itself."""
        known, hidden = set(self._known[scope.node]), set(scope.local)
        outer = scope.parent
        while outer is not None:
            if not isinstance(outer.node, ast.ClassDef):
                known |= self._known[outer.node] - hidden
                hidden |= outer.local
            outer = outer.parent
        return known | self._classes.get(scope.enclosing_class(), set()) | self._seeds

    def has(self, node: ast.AST, scope: Scope) -> bool:
        names = _names(node)
        if self._stop is not None and any(name.split(".")[-1] == self._stop for name in names):
            return False
        return bool(names & self._visible(scope)) or any(name.split(".")[-1] in self._seeds for name in names)


class Command(NamedTuple):
    """A git command in a scope. `call` is the call it is given to, None for the list on its own."""

    line: int
    words: list[Word]
    scope: Scope
    call: ast.Call | None

    @property
    def texts(self) -> set[str | None]:
        return {word.text for word in self.words}

    def directories(self) -> list[ast.expr]:
        found = []
        for index, word in enumerate(self.words):
            if word.text in DIRECTORY_OPTIONS and index + 1 < len(self.words):
                found.append(self.words[index + 1].node)
            elif word.text is not None and word.text.startswith(("--git-dir=", "--work-tree=")):
                found.append(word.node)
        return found

    def verb(self) -> str | None:
        words = iter(self.words[1:])
        for word in words:
            if word.text in ("-c", *DIRECTORY_OPTIONS):
                next(words, None)
            elif word.text is None or not word.text.startswith("-") or word.text in NEEDS_NO_REPOSITORY:
                return word.text
        return None

    def handed_directory(self) -> list[ast.expr]:
        """The call's `cwd=`, or what follows the list in a call of the module's own runner: `sh([...], top)`."""
        cwd = self.keyword("cwd")
        if cwd is not None:
            return [cwd]
        return self.call.args[1:2] if self.call and _callee(self.call) not in RUNNERS else []

    def keyword(self, name: str) -> ast.expr | None:
        return next((keyword.value for keyword in self.call.keywords if keyword.arg == name), None) if self.call else None


def _text(node: ast.expr) -> str | None:
    """The text of a string; in an f-string each `{}` part is its number between two NULs."""
    if isinstance(node, ast.Constant):
        return node.value if isinstance(node.value, str) else None
    if isinstance(node, ast.JoinedStr):
        return "".join(str(part.value) if isinstance(part, ast.Constant) else f"\0{index}\0"
                       for index, part in enumerate(node.values))
    return None


def _shell_words(node: ast.expr) -> list[Word] | None:
    text = _text(node)
    if text is None or not text.lstrip().startswith("git "):
        return None
    words = []
    for word in shlex.split(text):
        parts = [node.values[int(index)].value for index in re.findall("\0([0-9]+)\0", word)]
        expression = parts[0] if len(parts) == 1 else ast.Tuple(elts=parts) if parts else ast.Constant(word)
        words.append(Word(word, expression))
    return words


def _list_words(node: ast.AST, scope: Scope) -> Iterator[list[Word]]:
    """Every git command `node` can be: a list of its own, or what a name of this function was set to."""
    if isinstance(node, (ast.List, ast.Tuple)) and node.elts:
        words = [Word(_text(word), word) for word in node.elts]
        if words[0].text == "git":
            yield words
        elif isinstance(node.elts[0], ast.Starred):
            for start in _list_words(node.elts[0].value, scope):
                yield start + words[1:]
    elif isinstance(node, ast.Name):
        for names, value in scope.values:
            if node.id in names and node.id not in _names(value):
                inner = value.elts if isinstance(value, (ast.List, ast.Tuple)) else []
                for candidate in (value, *inner):
                    if isinstance(candidate, (ast.List, ast.Tuple)):
                        yield from _list_words(candidate, scope)


def _callee(call: ast.Call) -> str:
    return ast.unparse(call.func).split(".")[-1]


def commands(scopes: list[Scope]) -> Iterator[Command]:
    for scope in scopes:
        for node in scope.nodes:
            if isinstance(node, (ast.List, ast.Tuple)) and node.elts and _text(node.elts[0]) == "git":
                yield from (Command(node.lineno, words, scope, None) for words in _list_words(node, scope))
            elif isinstance(node, ast.Call):
                given = [*node.args, *(keyword.value for keyword in node.keywords if keyword.arg == "args")]
                for argument in given:
                    for words in _list_words(argument, scope):
                        yield Command(node.lineno, words, scope, node)
                    shell = _shell_words(argument) if _callee(node) in RUNNERS else None
                    if shell is not None:
                        yield Command(node.lineno, shell, scope, node)
                        yield Command(node.lineno, shell, scope, None)


def _without_directory(command: Command) -> bool:
    call = command.call
    here = all(_text(directory) == "." for directory in command.directories())
    return (call is not None and _callee(call) in RUNNERS and here
            and command.keyword("cwd") is None and all(keyword.arg is not None for keyword in call.keywords)
            and command.verb() not in NEEDS_NO_REPOSITORY)


def _imported_roots(tree: ast.Module) -> set[str]:
    found, modules = set(), set()
    for node in ast.walk(tree):
        if isinstance(node, ast.ImportFrom) and (node.module or "").split(".")[0] == "tests":
            names = {name.asname or name.name for name in node.names}
            found |= {name for name in names if _ROOT_NAME.search(name)}
            modules |= names - found
    for node in ast.walk(tree):
        if isinstance(node, ast.Attribute) and isinstance(node.value, ast.Name) and node.value.id in modules:
            if _ROOT_NAME.search(node.attr):
                found.add(f"{node.value.id}.{node.attr}")
    return found


def _shown(rel: str, found: set[tuple[int, str]]) -> list[str]:
    return [f"{rel}:{line}: {what}" for line, what in sorted(found)]


def findings(source: str, rel: str) -> list[str]:
    """Every git command of a suite asked in an unchecked directory, as `<rel>:<line>: <directory>`."""
    tree = ast.parse(source, filename=rel)
    scopes = _scopes(tree)
    asked = list(commands(scopes))
    if not asked:
        return []
    roots = Derived(scopes, {"__file__", HANDED_ON} | _imported_roots(tree), CHECK)
    found = set()
    for command in asked:
        if command.texts & QUESTIONS:
            continue
        given = command.directories() if command.call is None else command.handed_directory()
        found |= {(command.line, ast.unparse(directory)) for directory in given if roots.has(directory, command.scope)}
        if _without_directory(command):
            found.add((command.line, "no directory"))
    return _shown(rel, found)


def _wrappers(scopes: list[Scope], own: Derived) -> dict[str, bool]:
    """The module's functions that run a command they are given, and whether each one's runs all have
    the repository's own environment."""
    found = {}
    for scope in scopes:
        if isinstance(scope.node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            runs = [node for node in scope.nodes if isinstance(node, ast.Call) and _callee(node) in RUNNERS]
            if runs:
                found[scope.node.name] = all(
                    any(keyword.arg == "env" and own.has(keyword.value, scope) for keyword in run.keywords)
                    for run in runs)
    return found


def helper_findings(source: str, rel: str) -> list[str]:
    """Every git command of a helper whose module checks no directory, or that runs in the caller's
    environment, as `<rel>:<line>: <what>`."""
    tree = ast.parse(source, filename=rel)
    scopes = _scopes(tree)
    asked = list(commands(scopes))
    if not asked:
        return []
    constants = {node.value for node in ast.walk(tree) if isinstance(node, ast.Constant) and isinstance(node.value, str)}
    if "--show-toplevel" in constants:
        return []
    checks = "--show-prefix" in constants or any(
        isinstance(node, ast.Call) and _callee(node) in CHECKS for node in ast.walk(tree))
    makes = any(command.verb() in ("init", "clone") for command in asked)
    handed_on = Derived(scopes, {"__file__", HANDED_ON})
    own = Derived(scopes, {OWN_ENV})
    wrappers = _wrappers(scopes, own)
    found = set()
    for command in asked:
        call = command.call
        if call is None or command.keyword("cwd") is not None:
            cwd = command.keyword("cwd")
            for directory in command.directories() if call is None else [cwd]:
                if not checks and (not makes or handed_on.has(directory, command.scope)):
                    found.add((command.line, f"{ast.unparse(directory)} is not checked"))
        if _without_directory(command):
            found.add((command.line, "no directory"))
        if call is not None and (_callee(call) in RUNNERS or _callee(call) in wrappers):
            env = command.keyword("env")
            if not (own.has(env, command.scope) if env is not None else wrappers.get(_callee(call), False)):
                found.add((command.line, "not in the repository's own environment"))
    return _shown(rel, found)


class TestTheRule(unittest.TestCase):
    def judge(self, body: str) -> list[str]:
        head = "import os, subprocess\nHERE = os.path.dirname(__file__)\nROOT = os.path.join(HERE, '..')\n"
        return findings(head + textwrap.dedent(body), "t.py")

    def reported(self, cases: tuple[tuple[str, str], ...]) -> None:
        self.assertTrue(cases, "no case to judge")
        for body, directory in cases:
            with self.subTest(body=body):
                found = self.judge(body)
                self.assertEqual(len(found), 1, found)
                self.assertTrue(found[0].endswith(f": {directory}"), found)

    def clean(self, bodies: tuple[str, ...]) -> None:
        self.assertTrue(bodies, "no case to judge")
        for body in bodies:
            with self.subTest(body=body):
                self.assertEqual(self.judge(body), [])

    def test_the_forms_found_in_the_suites_are_reported(self) -> None:
        self.reported((
            ('subprocess.run(["git", "-C", str(ROOT), "ls-files", "-z"], check=True)', "str(ROOT)"),
            ('subprocess.run(["git", *args], cwd=ROOT, check=True)', "ROOT"),
            ('def listed(repo_root):\n    return subprocess.run(["git", "-C", repo_root, "ls-files"])', "repo_root"),
        ))

    def test_a_checked_root_another_repository_and_another_program_are_clean(self) -> None:
        self.clean((
            'subprocess.run(["git", "-C", checked_top(ROOT), "ls-files"], check=True)',
            'subprocess.run(["git", "log"], cwd=checked_top(ROOT), check=True)',
            'subprocess.run(["git", "log"], cwd=git_top.checked_top(ROOT), check=True)',
            'TOP = checked_top(ROOT)\nsubprocess.run(["git", "-C", TOP, "ls-files"], check=True)',
            'subprocess.run(["git", "-C", scratch, "init", "-q"], check=True)',
            'subprocess.run(["git", "-C", ROOT, "rev-parse", "--show-toplevel"], check=True)',
            'subprocess.run(["git", "rev-parse", "--show-prefix"], cwd=ROOT, check=True)',
            'subprocess.run(["ls", "-C", ROOT], cwd=ROOT, check=True)',
        ))

    def test_a_name_set_in_a_function_a_class_or_an_if_is_reported(self) -> None:
        self.reported((
            ('def f():\n    top = os.path.dirname(__file__)\n    subprocess.run(["git", "-C", top, "log"])', "top"),
            ('def f():\n    for top in (ROOT, HERE):\n        subprocess.run(["git", "-C", top, "log"])', "top"),
            ('if True:\n    top = HERE\nsubprocess.run(["git", "-C", top, "log"])', "top"),
            ('class T:\n    TOP = HERE\n    def f(self):\n        subprocess.run(["git", "-C", self.TOP, "log"])',
             "self.TOP"),
            ('class T:\n    TOP = HERE\nsubprocess.run(["git", "-C", T.TOP, "log"])', "T.TOP"),
            ('class T:\n    def setUp(self):\n        self.top = ROOT\n    def f(self):\n'
             '        subprocess.run(["git", "log"], cwd=self.top)', "self.top"),
            ('def top():\n    return os.path.dirname(__file__)\nsubprocess.run(["git", "-C", top(), "log"])', "top()"),
        ))

    def test_a_name_counts_only_in_its_own_scope(self) -> None:
        self.clean((
            'def f(ROOT):\n    subprocess.run(["git", "-C", ROOT, "log"])',
            'def f():\n    with scratch() as ROOT:\n        subprocess.run(["git", "-C", ROOT, "log"])',
            'def f():\n    top = ROOT\ndef g(top):\n    subprocess.run(["git", "-C", top, "log"])',
            'class A:\n    top = ROOT\nclass B:\n    def f(self):\n        subprocess.run(["git", "-C", self.top, "log"])',
        ))

    def test_an_imported_root_is_reported(self) -> None:
        self.reported((
            ('from tests.helpers.other import REPO_ROOT\nsubprocess.run(["git", "-C", REPO_ROOT, "log"])', "REPO_ROOT"),
            ('from tests.helpers import other\nsubprocess.run(["git", "log"], cwd=other.ROOT)', "other.ROOT"),
        ))
        self.clean(('from tests.helpers.other import SCRATCH\nsubprocess.run(["git", "-C", SCRATCH, "log"])',))

    def test_a_command_given_as_args_or_by_name_is_reported(self) -> None:
        self.reported((
            ('subprocess.run(args=["git", "log"], cwd=ROOT)', "ROOT"),
            ('argv = ["git", "log"]\nsubprocess.run(argv, cwd=ROOT)', "ROOT"),
            ('git = ["git", "--no-pager"]\nsubprocess.run([*git, "log"], cwd=ROOT)', "ROOT"),
        ))

    def test_the_callers_directory_by_its_name_is_reported(self) -> None:
        self.reported((
            ('subprocess.run(["git", "-C", ".", "log"], check=True)', "no directory"),
            ('argv = ["git", "-C", "."]\nsubprocess.run([*argv, "log"], check=True)', "no directory"),
        ))
        self.clean(('subprocess.run(["git", "-C", ".", "log"], cwd=scratch, check=True)',))

    def test_a_directory_given_to_the_modules_own_runner_is_reported(self) -> None:
        self.reported((
            ('def sh(args, cwd):\n    pass\nsh(["git", "log"], ROOT)', "ROOT"),
            ('sh(["git", "log"], str(ROOT))', "str(ROOT)"),
        ))
        self.clean(('sh(["git", "log"], checked_top(ROOT))', 'sh(["git", "log"], scratch)'))

    def test_a_shell_string_is_reported(self) -> None:
        self.reported((
            ('subprocess.run("git ls-files", shell=True, cwd=ROOT)', "ROOT"),
            ('subprocess.run(f"git -C {ROOT} ls-files", shell=True)', "ROOT"),
            ('subprocess.check_output("git ls-files", shell=True)', "no directory"),
        ))
        self.clean((
            'subprocess.run(f"git -C {checked_top(ROOT)} ls-files", shell=True)',
            'print("git log", ROOT)',
        ))

    def test_a_repository_named_by_option_is_reported(self) -> None:
        self.reported((
            ('subprocess.run(["git", "--git-dir", ROOT, "log"])', "ROOT"),
            ('subprocess.run(["git", f"--git-dir={ROOT}/.git", "log"])', "f'--git-dir={ROOT}/.git'"),
            ('subprocess.run(f"git --git-dir={ROOT}/.git log", shell=True)', "ROOT"),
        ))

    def test_a_command_with_no_directory_is_reported(self) -> None:
        self.reported((
            ('subprocess.run(["git", "ls-files"], check=True)', "no directory"),
            ('subprocess.run(["git", "-c", "a.b=c", "commit", "-m", "clone"], check=True)', "no directory"),
        ))
        self.clean((
            'subprocess.run(["git", "init", "-q", scratch], check=True)',
            'subprocess.run(["git", "-c", "a.b=c", "clone", url, scratch], check=True)',
            'subprocess.run(["git", "--version"], check=True)',
            'raise subprocess.CalledProcessError(128, ["git", "fetch"])',
            'subprocess.CompletedProcess(args=["git"], returncode=0)',
            'subprocess.run(["git", "log"], **where)',
        ))


class TestTheRuleForHelpers(unittest.TestCase):
    CHECKED = 'run(["git", "-C", repo_root, "rev-parse", "--show-prefix"], env=own_repository_env())\n'
    UNCHECKED = "{} is not checked"
    ENVIRONMENT = "not in the repository's own environment"

    def judge(self, source: str) -> list[str]:
        return [line.split(": ", 1)[1] for line in helper_findings(textwrap.dedent(source), "h.py")]

    def test_a_directory_nobody_checked_is_reported_whatever_its_name(self) -> None:
        for source, directory in (
            ('def f(repo_root):\n    run(["git", "-C", repo_root, "log"], env=own_repository_env())', "repo_root"),
            ('def f(self):\n    run(["git", "log"], cwd=self._clone, env=own_repository_env())', "self._clone"),
            ('def f(top):\n    git = ["git", "-C", top]\n    run([*git, "log"], env=own_repository_env())', "top"),
        ):
            with self.subTest(source=source):
                self.assertEqual(self.judge(source), [self.UNCHECKED.format(directory)])

    def test_a_root_handed_in_is_reported_where_nobody_checks_it(self) -> None:
        """The session-start handler's form of issue #791."""
        source = ('def _hooks_path(root):\n    return subprocess.run(["git", "config", "--get", "core.hooksPath"],\n'
                  '                          cwd=root, check=False, capture_output=True, text=True)')
        self.assertEqual(sorted(self.judge(source)), [self.ENVIRONMENT, self.UNCHECKED.format("root")])

    def test_a_command_in_the_callers_environment_is_reported(self) -> None:
        for body in (
            'run(["git", "-C", repo_root, "log"])',
            'run(["git", "-C", repo_root, "log"], env=env)',
            'run(["git", "-C", repo_root, "log"], env={**os.environ, "A": "b"})',
            'git = ["git", "-C", repo_root]\nrun([*git, "log"])',
            'def _run(argv):\n    return subprocess.run(argv, check=True)\n_run(["git", "-C", repo_root, "log"])',
        ):
            with self.subTest(body=body):
                self.assertEqual(self.judge(self.CHECKED + body), [self.ENVIRONMENT])

    def test_a_module_that_checks_and_gives_the_own_environment_is_clean(self) -> None:
        for body in (
            'run(["git", "-C", repo_root, "log"], env=own_repository_env())',
            'run(["git", "-C", repo_root, "log"], env={**own_repository_env(), "A": "b"})',
            'def _env():\n    env = own_repository_env()\n    env["A"] = "b"\n    return env\n'
            'run(["git", "-C", repo_root, "log"], env=_env())',
            'def _run(argv):\n    return subprocess.run(argv, env=own_repository_env())\n_run(["git", "-C", repo_root, "log"])',
            'class G:\n    def __init__(self, env):\n        self._env = own_repository_env(env)\n'
            '    def f(self):\n        run(["git", "-C", self._top, "log"], env=self._env)',
        ):
            with self.subTest(body=body):
                self.assertEqual(self.judge(self.CHECKED + body), [])

    def test_a_call_of_a_function_that_checks_counts_as_the_check(self) -> None:
        for name in CHECKS:
            source = f'{name}(repo_root)\nrun(["git", "-C", repo_root, "log"], env=own_repository_env())'
            with self.subTest(name=name):
                self.assertEqual(self.judge(source), [])

    def test_the_checkout_a_directory_is_in_may_be_asked_for(self) -> None:
        self.assertEqual(self.judge('run(["git", "-C", cwd, "rev-parse", "--show-toplevel"])\n'
                                    'run(["git", "-C", cwd, "log"])'), [])

    def test_a_repository_the_module_makes_needs_the_environment_and_no_check(self) -> None:
        made = 'run(["git", "-C", scratch, "init", "-q"], env=own_repository_env())\n'
        self.assertEqual(self.judge(made + 'run(["git", "-C", scratch, "log"], env=own_repository_env())'), [])
        self.assertEqual(self.judge(made + 'run(["git", "-C", scratch, "log"])'), [self.ENVIRONMENT])
        self.assertEqual(self.judge(made + 'run(["git", "-C", repo_root, "log"], env=own_repository_env())'),
                         [self.UNCHECKED.format("repo_root")])

    def test_a_command_with_no_directory_is_reported(self) -> None:
        self.assertEqual(self.judge(self.CHECKED + 'run(["git", "log"], env=own_repository_env())'), ["no directory"])


class TestTheSweep(unittest.TestCase):
    def test_tests_fixtures_and_plan_tools_are_suites_and_all_else_is_a_helper(self) -> None:
        for path in ("tests/helpers/x.py", ".semgrep/x.py", "CLAUDE/Plan/00001-x/capture.py",
                     ".claude/hooks/handlers/session_start/tests/conftest.py", "scripts/test_x.py"):
            self.assertTrue(is_suite(path), path)
        for path in ("helpers/x/y.py", ".claude/hooks/handlers/session_start/x.py", "callback_plugins/x.py",
                     "files/usr/local/bin/x.py", "scripts/x.py"):
            self.assertFalse(is_suite(path), path)

    def test_no_python_file_asks_git_about_a_directory_nobody_checked(self) -> None:
        listed = subprocess.run(["git", "-C", checked_top(ROOT), "ls-files", "-z", "--cached", "--others",
                                 "--exclude-standard", "--", "*.py"],
                                capture_output=True, text=True, check=True).stdout
        paths = sorted({path for path in listed.split("\0") if path and (ROOT / path).is_file()})
        helpers = [path for path in paths if not is_suite(path)]
        for under, judge, fix in (
            ([path for path in paths if path not in helpers], findings, "take the directory from checked_top"),
            (helpers, helper_findings, f"check the directory with --show-prefix and give git {OWN_ENV}()"),
        ):
            self.assertGreater(len(under), 10)
            found = [line for path in under for line in judge((ROOT / path).read_text(encoding="utf-8"), path)]
            self.assertEqual(found, [], f"{RULE_ID} (CLAUDE/QA.md): {fix}")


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
