"""Tests for PlanDriftHandler: a session starts told which plans another line has moved on.

Plan 00284 (hooks-daemon issue #342): the judgement is the Go detector's (src-go/qa/plandrift,
proven on fixture repositories there); the handler only runs scripts/plan-drift.bash and turns
its exit status into advice. Each test runs a stand-in for the script that answers as told.
"""

import sys
from pathlib import Path

sys.path.insert(0, str(Path(__file__).parent.parent))

from plan_drift import Decision, PlanDriftHandler, advice

REPORT = "PLAN DRIFT: another line holds a newer copy of 1 plan(s).\n  Plan 00007 (00007-thing): origin/F44-arm: ..."


def _script(tmp_path: Path, body: str) -> list[str]:
    script = tmp_path / "plan-drift-standin.bash"
    script.write_text("#!/usr/bin/env bash\n" + body + "\n")
    script.chmod(0o700)
    return [str(script)]


def test_no_drift_says_nothing(tmp_path: Path) -> None:
    assert advice(_script(tmp_path, "exit 0"), tmp_path) == []


def test_drift_is_shown_with_what_to_do(tmp_path: Path) -> None:
    lines = advice(_script(tmp_path, f"printf '%s\\n' '{REPORT}'; exit 1"), tmp_path)
    text = "\n".join(lines)
    assert "Plan 00007 (00007-thing): origin/F44-arm" in text
    assert "before dispatching" in text
    assert "./scripts/plan-drift.bash" in text


def test_a_detector_that_could_not_look_is_a_loud_warning(tmp_path: Path) -> None:
    lines = advice(_script(tmp_path, "echo 'ERROR: git said no' >&2; exit 2"), tmp_path)
    assert lines[0].startswith("WARNING: plan drift could not be checked")
    assert "git said no" in lines[0]


def test_drift_exit_with_no_report_is_a_warning_not_silence(tmp_path: Path) -> None:
    lines = advice(_script(tmp_path, "exit 1"), tmp_path)
    assert lines and lines[0].startswith("WARNING: plan drift could not be checked")


def test_a_missing_script_is_a_warning(tmp_path: Path) -> None:
    lines = advice([str(tmp_path / "absent.bash")], tmp_path)
    assert lines and lines[0].startswith("WARNING: plan drift could not be checked")


def test_a_hung_script_is_a_warning(tmp_path: Path) -> None:
    lines = advice(_script(tmp_path, "sleep 5"), tmp_path, timeout=0.2)
    assert lines and "did not finish" in lines[0]


def test_the_handler_only_advises(tmp_path: Path, monkeypatch) -> None:
    monkeypatch.setenv("CLAUDE_PROJECT_DIR", str(tmp_path))
    (tmp_path / "scripts").mkdir()
    script = tmp_path / "scripts" / "plan-drift.bash"
    script.write_text(f"#!/usr/bin/env bash\nprintf '%s\\n' '{REPORT}'\nexit 1\n")
    script.chmod(0o700)
    handler = PlanDriftHandler()
    assert handler.matches({})
    result = handler.handle({})
    assert result.decision == Decision.ALLOW
    assert any("00007-thing" in line for line in result.context)
