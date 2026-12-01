"""Unit tests for helpers/agents_slice/cli.py — the play's entry point.

Run from the repo root with no third-party deps:

    python3 -m unittest tests.helpers.agents_slice.test_cli
"""

from __future__ import annotations

import contextlib
import io
import json
import pathlib
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[3]))

from helpers.agents_slice import cli


def _run(*argv: str) -> tuple[int, dict | None, str]:
    out, err = io.StringIO(), io.StringIO()
    with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
        try:
            code = cli.main(list(argv))
        except SystemExit as exc:
            code = exc.code
    return code, (json.loads(out.getvalue()) if out.getvalue() else None), err.getvalue()


class TestMain(unittest.TestCase):
    def test_prints_the_caps_as_json_on_stdout_only(self):
        code, payload, err = _run("--ram-mb", "26000", "--profile", "server")
        self.assertEqual((code, payload, err), (0, {"max_mb": 23952, "high_mb": 22928}, ""))

    def test_a_desktop_keeps_16_gib(self):
        _, payload, _ = _run("--ram-mb", "65536", "--profile", "desktop")
        self.assertEqual(payload, {"max_mb": 49152, "high_mb": 48128})

    def test_takes_the_extra_reserve(self):
        _, payload, _ = _run("--ram-mb", "65536", "--profile", "desktop", "--extra-reserve-mb", "8192")
        self.assertEqual(payload["max_mb"], 40960)

    def test_an_empty_override_is_no_override(self):
        """The play passes `| default('')` for a host that sets none."""
        _, payload, _ = _run("--ram-mb", "26000", "--profile", "server", "--override-mb", "")
        self.assertEqual(payload["max_mb"], 23952)

    def test_an_override_wins(self):
        _, payload, _ = _run("--ram-mb", "26000", "--profile", "server", "--extra-reserve-mb", "4096",
                             "--override-mb", "12000")
        self.assertEqual(payload, {"max_mb": 12000, "high_mb": 10976})

    def test_takes_the_host_reserve(self):
        _, payload, _ = _run("--ram-mb", "26000", "--profile", "server", "--reserve-mb", "8192")
        self.assertEqual(payload["max_mb"], 17808)

    def test_an_empty_host_reserve_is_the_profiles(self):
        """The play passes `| default('')` for a host that sets none."""
        _, payload, _ = _run("--ram-mb", "65536", "--profile", "desktop", "--reserve-mb", "")
        self.assertEqual(payload["max_mb"], 49152)

    def test_a_negative_host_reserve_fails_naming_its_setting(self):
        code, payload, err = _run("--ram-mb", "26000", "--profile", "server", "--reserve-mb", "-1")
        self.assertEqual((code, payload), (2, None))
        self.assertIn("ccy_agents_slice_reserve_mb", err)

    def test_an_unknown_profile_fails_naming_it(self):
        code, payload, err = _run("--ram-mb", "26000", "--profile", "headless")
        self.assertEqual((code, payload), (2, None))
        self.assertIn("headless", err)

    def test_a_negative_extra_reserve_fails(self):
        code, payload, err = _run("--ram-mb", "26000", "--profile", "server", "--extra-reserve-mb", "-1")
        self.assertEqual((code, payload), (2, None))
        self.assertIn("ccy_agents_slice_extra_reserve_mb", err)

    def test_a_non_number_fails(self):
        code, payload, _ = _run("--ram-mb", "26000", "--profile", "server", "--override-mb", "12G")
        self.assertEqual((code, payload), (2, None))


if __name__ == "__main__":
    unittest.main()
