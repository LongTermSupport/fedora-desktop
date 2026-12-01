"""Tests for _lightning-local-build-manifest-check.py, run as the deploy runs it (a subprocess).

Run: pytest -q CLAUDE/Plan/00276-lightning-local-build/test_lightning_manifest_check.py
"""

import json
import subprocess
import sys
from pathlib import Path

CHECKER = Path(__file__).with_name("_lightning-local-build-manifest-check.py")
URL = "https://github.com/lightning-matrix/lightning.git"
SHA = "58b90b7e7b0aaa343a7066c9ee8059d20932c279"


def run(args: list[str], stdin: str = "") -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [sys.executable, "-I", str(CHECKER), *args],
        input=stdin,
        capture_output=True,
        text=True,
        check=False,
    )


def manifest(sources: list[object], name: str = "lightning") -> str:
    return json.dumps(
        {
            "modules": [
                "shared/x.json",
                {"name": "dep", "sources": []},
                {"name": name, "sources": sources},
            ]
        }
    )


def test_manifest_accepts_one_git_source_at_the_commit() -> None:
    res = run(
        ["manifest", URL, SHA],
        manifest(
            [{"type": "git", "url": URL, "commit": SHA}, {"type": "file", "path": "x"}]
        ),
    )
    assert res.returncode == 0, res.stderr
    assert SHA in res.stdout


def test_manifest_refuses_a_leftover_tag() -> None:
    res = run(
        ["manifest", URL, SHA],
        manifest([{"type": "git", "url": URL, "commit": SHA, "tag": "v0.10.7"}]),
    )
    assert res.returncode == 1
    assert "expected" in res.stderr


def test_manifest_refuses_another_commit() -> None:
    res = run(
        ["manifest", URL, SHA],
        manifest([{"type": "git", "url": URL, "commit": "0" * 40}]),
    )
    assert res.returncode == 1


def test_manifest_refuses_a_missing_lightning_module() -> None:
    res = run(["manifest", URL, SHA], manifest([], name="other"))
    assert res.returncode == 1
    assert "found 0" in res.stderr


def test_manifest_refuses_two_git_sources() -> None:
    src = {"type": "git", "url": URL, "commit": SHA}
    res = run(["manifest", URL, SHA], manifest([src, src]))
    assert res.returncode == 1


def test_crates_returns_the_upstream_checkers_status(tmp_path: Path) -> None:
    ok = tmp_path / "ok.py"
    ok.write_text("import sys\nsys.exit(0 if len(sys.argv) == 3 else 9)\n")
    bad = tmp_path / "bad.py"
    bad.write_text("import sys\nsys.exit(4)\n")
    assert run(["crates", str(ok), "lock", "list"]).returncode == 0
    assert run(["crates", str(bad), "lock", "list"]).returncode == 4


def test_bad_usage_exits_2() -> None:
    assert run(["nonsense"]).returncode == 2
