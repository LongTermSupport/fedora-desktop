"""Unit tests for helpers/ccy_failover_inputs/cli.py: the play's entry point.

Run from the repo root with no third-party deps:

    python3 -m unittest tests.helpers.ccy_failover_inputs.test_cli
"""

from __future__ import annotations

import contextlib
import io
import json
import pathlib
import sys
import tempfile
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[3]))

from helpers.ccy_failover_inputs import cli

CONFIG = {
    "tokens": {"shared": ["shared1"], "group": ["grpa"], "reserve": []},
    "sessions": [
        {
            "name": "ccy-a",
            "in_group": False,
            "dir": "/srv/a",
            "running": True,
            "fresh_if_no_conversation": False,
            "args": [],
        },
    ],
}


def _run(pool: pathlib.Path, stdin_text: str) -> tuple[int, dict | None, str]:
    out, err = io.StringIO(), io.StringIO()
    with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
        try:
            code = cli.main(["--pool-dir", str(pool)], io.StringIO(stdin_text))
        except SystemExit as exc:
            code = exc.code
    return (
        code,
        (json.loads(out.getvalue()) if out.getvalue() else None),
        err.getvalue(),
    )


class TestMain(unittest.TestCase):
    def setUp(self) -> None:
        self._tmp = tempfile.TemporaryDirectory()
        self.pool = pathlib.Path(self._tmp.name)
        for name in ("shared1.2027-01-31.token", "grpa.2027-02-01.token"):
            (self.pool / name).write_text("value is never read\n")

    def tearDown(self) -> None:
        self._tmp.cleanup()

    def test_prints_both_files_as_json_on_stdout_only(self):
        code, payload, err = _run(self.pool, json.dumps(CONFIG))
        self.assertEqual((code, err), (0, ""))
        self.assertIn("ccy-a shared1 grpa\n", payload["lists"])
        self.assertEqual(json.loads(payload["declarations"])["schema"], 1)

    def test_reads_only_the_pools_file_names_never_a_value(self):
        _, payload, _ = _run(self.pool, json.dumps(CONFIG))
        self.assertNotIn("value is never read", json.dumps(payload))

    def test_a_missing_token_file_exits_2_naming_it(self):
        (self.pool / "grpa.2027-02-01.token").unlink()
        code, payload, err = _run(self.pool, json.dumps(CONFIG))
        self.assertEqual((code, payload), (2, None))
        self.assertIn("grpa", err)

    def test_empty_input_exits_2_saying_stdin_was_empty(self):
        code, payload, err = _run(self.pool, "")
        self.assertEqual((code, payload), (2, None))
        self.assertIn("stdin", err)

    def test_input_that_is_not_json_exits_2(self):
        code, payload, err = _run(self.pool, "{not json")
        self.assertEqual((code, payload), (2, None))
        self.assertIn("not JSON", err)

    def test_a_refusal_names_no_other_input(self):
        """The play prints the helper's stderr on failure, so it names only what is wrong."""
        (self.pool / "grpa.2027-02-01.token").unlink()
        _, _, err = _run(self.pool, json.dumps(CONFIG))
        self.assertNotIn("shared1", err)
        self.assertNotIn("ccy-a", err)

    def test_input_that_is_not_an_object_exits_2(self):
        code, payload, _ = _run(self.pool, "[]")
        self.assertEqual((code, payload), (2, None))

    def test_a_missing_pool_directory_exits_2_naming_it(self):
        code, payload, err = _run(self.pool / "absent", json.dumps(CONFIG))
        self.assertEqual((code, payload), (2, None))
        self.assertIn("absent", err)


if __name__ == "__main__":
    unittest.main()
