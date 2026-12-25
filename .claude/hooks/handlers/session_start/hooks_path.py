"""HooksPathHandler - every session start is told when the repository's git hooks do not run here.

Plan 00265 R84 (issue #427): a checkout with no core.hooksPath runs none of scripts/git-hooks
(the secret and private-name scans, the ccy version gates, commit-msg, the pre-push gate), and
git says nothing; commits went in unscanned for days. The judgement is the Go detector's
(src-go/qa/hookspath, H1-H5, which qa-changed runs); this handler holds the same one at session
start, where a Go build would be too slow. A session start cannot block, so it warns loudly.
"""

from __future__ import annotations

import os
import stat
import subprocess
import sys
from pathlib import Path
from typing import Any

sys.path.insert(0, str(Path(__file__).parent.parent.parent / "hooks-daemon/src"))

from claude_code_hooks_daemon.core import AdvisoryResult, Decision
from claude_code_hooks_daemon.core.acceptance_test import AcceptanceTest, TestType
from claude_code_hooks_daemon.core.handler_bases import SessionStartHandlerBase

HOOKS_DIR = "scripts/git-hooks"
FIX = (
    "Fix: run playbooks/imports/play-git-hooks-security.yml on the host through "
    "./CLAUDE/Plan/meta-deploy.bash (queue it in CLAUDE/Plan/meta-deploy.list); "
    "never a hand git config (IaC). Check again with ./scripts/qa-hooks-path.bash."
)
_GIT_TIMEOUT_SECONDS = 10


def own_repository_env() -> dict[str, str]:
    """Without GIT_DIR and GIT_WORK_TREE: with either set git calls any directory the top."""
    return {name: value for name, value in os.environ.items() if name not in ("GIT_DIR", "GIT_WORK_TREE")}


def _git(root: Path, *args: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(["git", *args], cwd=root, check=False, capture_output=True, text=True,
                          timeout=_GIT_TIMEOUT_SECONDS, env=own_repository_env())


def _hooks_path(root: Path) -> str | None:
    """core.hooksPath as a hook run in the checkout reads it, or None when it is not set.

    Raises when root is inside another checkout and not its top: the value read would be that
    checkout's (issue #752)."""
    top = _git(root, "rev-parse", "--show-prefix")
    if top.returncode != 0:
        raise RuntimeError(f"git rev-parse exited {top.returncode}: {top.stderr.strip()}")
    if top.stdout.strip():
        raise RuntimeError(f"{root} is inside a git checkout, not the top of one")
    done = _git(root, "config", "--get", "core.hooksPath")
    if done.returncode == 0:
        return done.stdout.rstrip("\n")
    if done.returncode == 1 and not (done.stdout + done.stderr).strip():
        return None
    raise RuntimeError(f"git config exited {done.returncode}: {done.stderr.strip()}")


def findings(root: Path) -> list[str]:
    """Every reason the git hooks do not run in the checkout at root (H1-H4)."""
    hooks_dir = root / HOOKS_DIR
    hooks = sorted(p for p in hooks_dir.iterdir() if p.is_file() and "." not in p.name) if hooks_dir.is_dir() else []
    if not hooks:
        return [f"{HOOKS_DIR} holds no hook, so nothing can be judged"]
    found: list[str] = []
    value = _hooks_path(root)
    if value is None:
        found.append(f"core.hooksPath is not set, so git runs none of {HOOKS_DIR} (it looks in .git/hooks)")
    else:
        named = value
        if not os.path.isabs(named):
            named = os.path.join(root, named)
        if not (os.path.isdir(named) and os.path.samefile(named, hooks_dir)):
            found.append(f"core.hooksPath is {value}, which is not this checkout's {HOOKS_DIR}")
    for hook in hooks:
        if not hook.stat().st_mode & stat.S_IXUSR:
            found.append(f"{HOOKS_DIR}/{hook.name} is not executable, so git skips it")
    return found


def _project_root() -> Path:
    """CLAUDE_PROJECT_DIR when set (it must be absolute), else the checkout holding this file."""
    env_root = os.environ.get("CLAUDE_PROJECT_DIR", "").strip()
    if env_root:
        if not os.path.isabs(env_root):
            raise RuntimeError(f"CLAUDE_PROJECT_DIR={env_root!r} is not absolute")
        return Path(env_root)
    return Path(__file__).resolve().parents[4]


class HooksPathHandler(SessionStartHandlerBase):
    """Warn at a new session's start when the repository's git hooks do not run."""

    def __init__(self) -> None:
        super().__init__(name="hooks-path", priority=30, terminal=False)

    def matches(self, hook_input: dict[str, Any]) -> bool:
        # A resumed or compacted session commits too, so every start is checked.
        return True

    def handle(self, hook_input: dict[str, Any]) -> AdvisoryResult:
        try:
            found = findings(_project_root())
        except (OSError, RuntimeError, subprocess.SubprocessError) as err:
            return AdvisoryResult(
                decision=Decision.ALLOW,
                context=[f"WARNING: could not check that the git hooks run in this checkout: {err}", FIX],
            )
        if not found:
            return AdvisoryResult(decision=Decision.ALLOW, context=[])
        lines = ["WARNING: the git hooks do not run in this checkout, so every commit skips the secret,"]
        lines.append("private-name and version gates, and every push the protected-branch gate:")
        lines.extend(f"  - {f}" for f in found)
        lines.append(FIX)
        lines.append("Until then run ./scripts/git-hooks/pre-commit yourself before each commit.")
        return AdvisoryResult(decision=Decision.ALLOW, context=lines)

    def get_claude_md(self) -> str | None:
        return None

    def get_acceptance_tests(self) -> list[AcceptanceTest]:
        return [
            AcceptanceTest(
                title="Session start says nothing while the git hooks run",
                command='echo "session start"',
                description="A checkout whose core.hooksPath is scripts/git-hooks gets no warning",
                expected_decision=Decision.ALLOW,
                expected_message_patterns=[],
                safety_notes="Advisory only; reads git config",
                test_type=TestType.CONTEXT,
                requires_event="SessionStart event (new session only)",
            ),
        ]
