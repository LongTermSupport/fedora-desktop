"""Tests for HooksPathHandler: a session starts told when the git hooks do not run here.

Plan 00265 R84: the checkout had no core.hooksPath, so no hook ran and nothing said so. Each test
builds a real git repository under tmp_path with the machine's git configuration kept out.
"""

import os
import subprocess
import sys
from pathlib import Path

import pytest

sys.path.insert(0, str(Path(__file__).parent.parent))

from hooks_path import HOOKS_DIR, HooksPathHandler, findings

_ISOLATED = {"GIT_CONFIG_GLOBAL": os.devnull, "GIT_CONFIG_NOSYSTEM": "1"}


@pytest.fixture(autouse=True)
def _isolated_git(monkeypatch: pytest.MonkeyPatch) -> None:
    for key, value in _ISOLATED.items():
        monkeypatch.setenv(key, value)


def _git(root: Path, *args: str) -> None:
    subprocess.run(["git", *args], cwd=root, check=True, capture_output=True, text=True)


def _checkout(tmp_path: Path) -> Path:
    """R84's checkout: an executable hook in scripts/git-hooks, no core.hooksPath."""
    hooks = tmp_path / HOOKS_DIR
    hooks.mkdir(parents=True)
    (hooks / "pre-commit").write_text("#!/bin/sh\n")
    (hooks / "pre-commit").chmod(0o700)
    (hooks / "README.md").write_text("x\n")
    _git(tmp_path, "init", "-q")
    return tmp_path


def test_an_unset_hooks_path_is_a_finding(tmp_path: Path) -> None:
    root = _checkout(tmp_path)
    found = findings(root)
    assert len(found) == 1
    assert "core.hooksPath is not set" in found[0]


def test_the_value_the_play_sets_is_no_finding(tmp_path: Path) -> None:
    root = _checkout(tmp_path)
    _git(root, "config", "--local", "core.hooksPath", "scripts/git-hooks")
    assert findings(root) == []


def test_another_checkouts_path_is_a_finding(tmp_path: Path) -> None:
    root = _checkout(tmp_path)
    _git(root, "config", "--local", "core.hooksPath", "/elsewhere/scripts/git-hooks")
    found = findings(root)
    assert found == [f"core.hooksPath is /elsewhere/scripts/git-hooks, which is not this checkout's {HOOKS_DIR}"]


def test_a_hook_that_is_not_executable_is_a_finding(tmp_path: Path) -> None:
    root = _checkout(tmp_path)
    _git(root, "config", "--local", "core.hooksPath", "scripts/git-hooks")
    (root / HOOKS_DIR / "pre-commit").chmod(0o600)
    assert findings(root) == [f"{HOOKS_DIR}/pre-commit is not executable, so git skips it"]


def test_no_hooks_directory_is_said_so(tmp_path: Path) -> None:
    _git(tmp_path, "init", "-q")
    assert findings(tmp_path) == [f"{HOOKS_DIR} holds no hook, so nothing can be judged"]


def test_the_handler_warns_at_every_session_start_naming_the_play(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    root = _checkout(tmp_path)
    monkeypatch.setenv("CLAUDE_PROJECT_DIR", str(root))
    handler = HooksPathHandler()
    assert handler.matches({"source": "startup"})
    assert handler.matches({"source": "resume", "transcript_path": str(Path(__file__))})
    text = "\n".join(handler.handle({"source": "startup"}).context)
    assert "WARNING: the git hooks do not run in this checkout" in text
    assert "play-git-hooks-security.yml" in text
    assert "never a hand git config" in text


def test_the_handler_is_silent_when_the_hooks_run(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    root = _checkout(tmp_path)
    _git(root, "config", "--local", "core.hooksPath", "scripts/git-hooks")
    monkeypatch.setenv("CLAUDE_PROJECT_DIR", str(root))
    assert HooksPathHandler().handle({"source": "startup"}).context == []


def test_a_copy_inside_another_checkout_is_not_judged_by_that_checkouts_config(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    outer = _checkout(tmp_path)
    _git(outer, "config", "--local", "core.hooksPath", "scripts/git-hooks")
    inner = outer / "copy"
    (inner / HOOKS_DIR).mkdir(parents=True)
    (inner / HOOKS_DIR / "pre-commit").write_text("#!/bin/sh\n")
    monkeypatch.setenv("CLAUDE_PROJECT_DIR", str(inner))
    text = "\n".join(HooksPathHandler().handle({}).context)
    assert "could not check that the git hooks run" in text
    assert "is inside a git checkout, not the top of one" in text


def test_a_copy_inside_the_repository_named_in_the_environment_is_not_judged_by_its_config(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    """With GIT_DIR set git calls any directory the top, so its prefix is empty."""
    outer = _checkout(tmp_path)
    _git(outer, "config", "--local", "core.hooksPath", "scripts/git-hooks")
    inner = outer / "copy"
    (inner / HOOKS_DIR).mkdir(parents=True)
    (inner / HOOKS_DIR / "pre-commit").write_text("#!/bin/sh\n")
    monkeypatch.setenv("GIT_DIR", str(outer / ".git"))
    assert findings(outer) == []
    with pytest.raises(RuntimeError, match="not the top of one"):
        findings(inner)


def test_a_relative_project_dir_is_refused(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("CLAUDE_PROJECT_DIR", "relative/dir")
    text = "\n".join(HooksPathHandler().handle({"source": "startup"}).context)
    assert "could not check" in text
