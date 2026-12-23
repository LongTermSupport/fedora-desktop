"""PlanDriftHandler - every session start is told which plans another long-lived line has moved on.

Plan 00284 (hooks-daemon issue #342): each long-lived line carries its own copy of every plan, and a
coordinator once dispatched agents from a copy that showed phases open which another line had
built. The judgement is the Go detector's (src-go/qa/plandrift); this handler runs
scripts/plan-drift.bash and shows its report. A session start cannot block, so it only advises,
and a detector that could not look is a loud warning, never silence.
"""

from __future__ import annotations

import os
import signal
import subprocess
import sys
from pathlib import Path
from typing import Any

sys.path.insert(0, str(Path(__file__).parent.parent.parent / "hooks-daemon/src"))

from claude_code_hooks_daemon.core import AdvisoryResult, Decision
from claude_code_hooks_daemon.core.acceptance_test import AcceptanceTest, TestType
from claude_code_hooks_daemon.core.handler_bases import SessionStartHandlerBase

__all__ = ["Decision", "PlanDriftHandler", "advice"]

SCRIPT = "scripts/plan-drift.bash"
EXIT_DRIFT = 1
# Above the detector's own bound on each git call (10 s; no fetch here), so a slow git is named by
# the detector itself.
_TIMEOUT_SECONDS = 20.0
_COULD_NOT = "WARNING: plan drift could not be checked, so nothing is known about it"
_WHAT_TO_DO = (
    "A coordinator reads that line's copy (the git show line) before dispatching work from one of "
    f"these plans, and runs ./{SCRIPT} again before each dispatch: this check used origin as last "
    "fetched, that run fetches first."
)


def advice(command: list[str], root: Path, timeout: float = _TIMEOUT_SECONDS) -> list[str]:
    """The context lines for the detector's answer: none when no line is ahead."""
    try:
        # Its own process group, so a timeout ends the Go build or the detector it started too.
        proc = subprocess.Popen(
            command,
            cwd=root,
            stdin=subprocess.DEVNULL,
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
            text=True,
            start_new_session=True,
        )
    except OSError as err:
        return [f"{_COULD_NOT}: {err}"]
    try:
        stdout, stderr = proc.communicate(timeout=timeout)
    except subprocess.TimeoutExpired:
        os.killpg(proc.pid, signal.SIGKILL)
        proc.communicate()
        return [f"{_COULD_NOT}: ./{SCRIPT} did not finish within {timeout:g}s. Run it yourself."]
    report = stdout.strip()
    if proc.returncode == 0:
        return []
    if proc.returncode == EXIT_DRIFT and report:
        return [*report.splitlines(), _WHAT_TO_DO]
    reason = stderr.strip() or f"exit {proc.returncode} with no report"
    return [f"{_COULD_NOT}: {reason}", f"Run ./{SCRIPT} yourself to see why."]


def _project_root() -> Path:
    """CLAUDE_PROJECT_DIR when set (it must be absolute), else the checkout holding this file."""
    env_root = os.environ.get("CLAUDE_PROJECT_DIR", "").strip()
    if env_root:
        if not os.path.isabs(env_root):
            raise RuntimeError(f"CLAUDE_PROJECT_DIR={env_root!r} is not absolute")
        return Path(env_root)
    return Path(__file__).resolve().parents[4]


class PlanDriftHandler(SessionStartHandlerBase):
    """Advise at a session's start when another line holds a newer copy of a plan."""

    def __init__(self) -> None:
        super().__init__(name="plan-drift", priority=35, terminal=False)

    def matches(self, hook_input: dict[str, Any]) -> bool:
        # A resumed or compacted coordinator dispatches too, so every start is checked.
        return True

    def handle(self, hook_input: dict[str, Any]) -> AdvisoryResult:
        try:
            root = _project_root()
        except RuntimeError as err:
            return AdvisoryResult(decision=Decision.ALLOW, context=[f"{_COULD_NOT}: {err}"])
        # --no-fetch: a session start must not wait on the network. It compares origin as last
        # fetched (the daemon's upstream check fetches at session start); the coordinator's own
        # run before a dispatch fetches.
        return AdvisoryResult(decision=Decision.ALLOW, context=advice([str(root / SCRIPT), "--no-fetch"], root))

    def get_claude_md(self) -> str | None:
        return None

    def get_acceptance_tests(self) -> list[AcceptanceTest]:
        return [
            AcceptanceTest(
                title="Session start says nothing while the plan copies agree",
                command='echo "session start"',
                description="No long-lived line holds a newer copy of any plan, so no advice is given",
                expected_decision=Decision.ALLOW,
                expected_message_patterns=[],
                safety_notes="Advisory only; reads git refs and the plan folders",
                test_type=TestType.CONTEXT,
                requires_event="SessionStart event (new session only)",
            ),
        ]
