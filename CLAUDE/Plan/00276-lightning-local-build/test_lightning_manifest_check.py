"""Tests for _lightning-local-build-manifest-check.py, run as the deploy runs it (a subprocess).

Run from this folder: python3 -m unittest test_lightning_manifest_check
"""

import json
import subprocess
import sys
import tempfile
import unittest
from pathlib import Path

CHECKER = Path(__file__).resolve().with_name("_lightning-local-build-manifest-check.py")
URL = "https://github.com/lightning-matrix/lightning.git"
SHA = "58b90b7e7b0aaa343a7066c9ee8059d20932c279"


def run(args: list[str]) -> subprocess.CompletedProcess[str]:
    return subprocess.run(
        [sys.executable, "-I", str(CHECKER), *args],
        stdin=subprocess.DEVNULL,
        capture_output=True,
        text=True,
        check=False,
    )


class ManifestCheckTest(unittest.TestCase):
    def setUp(self) -> None:
        self._dir = tempfile.TemporaryDirectory()
        self.tmp = Path(self._dir.name)

    def tearDown(self) -> None:
        self._dir.cleanup()

    def check(
        self, sources: list[object], name: str = "lightning"
    ) -> subprocess.CompletedProcess[str]:
        parsed = self.tmp / "show-manifest.json"
        parsed.write_text(
            json.dumps(
                {
                    "modules": [
                        "shared/x.json",
                        {"name": "dep", "sources": []},
                        {"name": name, "sources": sources},
                    ]
                }
            )
        )
        return run(["manifest", URL, SHA, str(parsed)])

    def test_accepts_one_git_source_at_the_commit(self) -> None:
        res = self.check(
            [{"type": "git", "url": URL, "commit": SHA}, {"type": "file", "path": "x"}]
        )
        self.assertEqual(res.returncode, 0, res.stderr)
        self.assertIn(SHA, res.stdout)

    def test_refuses_a_leftover_tag(self) -> None:
        res = self.check([{"type": "git", "url": URL, "commit": SHA, "tag": "v0.10.7"}])
        self.assertEqual(res.returncode, 1)
        self.assertIn("expected", res.stderr)

    def test_refuses_another_commit(self) -> None:
        self.assertEqual(
            self.check([{"type": "git", "url": URL, "commit": "0" * 40}]).returncode, 1
        )

    def test_refuses_a_missing_lightning_module(self) -> None:
        res = self.check([], name="other")
        self.assertEqual(res.returncode, 1)
        self.assertIn("found 0", res.stderr)

    def test_refuses_two_git_sources(self) -> None:
        src = {"type": "git", "url": URL, "commit": SHA}
        self.assertEqual(self.check([src, src]).returncode, 1)

    def test_crates_returns_the_upstream_checkers_status(self) -> None:
        ok = self.tmp / "ok.py"
        ok.write_text("import sys\nsys.exit(0 if len(sys.argv) == 3 else 9)\n")
        bad = self.tmp / "bad.py"
        bad.write_text("import sys\nsys.exit(4)\n")
        self.assertEqual(run(["crates", str(ok), "lock", "list"]).returncode, 0)
        self.assertEqual(run(["crates", str(bad), "lock", "list"]).returncode, 4)

    def installed(self, sources: list[object]) -> subprocess.CompletedProcess[str]:
        built = self.tmp / "manifest.json"
        built.write_text(
            json.dumps(
                {
                    "modules": [
                        {
                            "name": "dep",
                            "sources": [{"type": "git", "commit": "1" * 40}],
                        },
                        {"name": "lightning", "sources": sources},
                    ]
                }
            )
        )
        return run(["lightning-commit", str(built)])

    def test_lightning_commit_prints_the_lightning_modules_commit(self) -> None:
        res = self.installed([{"type": "git", "url": URL, "commit": SHA}])
        self.assertEqual(res.returncode, 0, res.stderr)
        self.assertEqual(res.stdout, f"{SHA}\n")

    def test_lightning_commit_refuses_a_source_without_one_commit(self) -> None:
        res = self.installed([{"type": "git", "url": URL, "tag": "v0.10.7"}])
        self.assertEqual(res.returncode, 1)
        self.assertEqual(res.stdout, "")

    def test_bad_usage_exits_2(self) -> None:
        self.assertEqual(run(["nonsense"]).returncode, 2)
        self.assertEqual(run(["manifest", URL, SHA]).returncode, 2)
        self.assertEqual(run(["lightning-commit"]).returncode, 2)


if __name__ == "__main__":
    unittest.main()
