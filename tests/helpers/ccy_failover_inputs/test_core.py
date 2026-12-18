"""Unit tests for helpers/ccy_failover_inputs/core.py: the laptop's two failover input files.

Run from the repo root with no third-party deps:

    python3 -m unittest tests.helpers.ccy_failover_inputs.test_core

Every token and session name here is a placeholder; the real ones are private host_vars.
"""

from __future__ import annotations

import json
import pathlib
import sys
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[3]))

from helpers.ccy_failover_inputs import core

POOL = [
    "shared1.2027-01-31.token",
    "grpa.2027-02-01.token",
    "grpb.2026-12-20.token",
    "spare.2027-03-01.token",
]


def _session(name: str, *, in_group: object, **extra: object) -> dict:
    entry: dict = {
        "name": name,
        "in_group": in_group,
        "dir": f"/srv/{name}",
        "running": True,
        "fresh_if_no_conversation": False,
        "args": [],
    }
    entry.update(extra)
    return entry


def _config(sessions: list[dict] | None = None, **tokens: object) -> dict:
    roles: dict[str, object] = {
        "shared": ["shared1"],
        "group": ["grpa", "grpb"],
        "reserve": ["spare"],
    }
    roles.update(tokens)
    if sessions is None:
        sessions = [
            _session("ccy-outside", in_group=False),
            _session("ccy-inside", in_group=True),
        ]
    return {"tokens": roles, "sessions": sessions}


class TestOrder(unittest.TestCase):
    def test_a_seat_outside_the_group_takes_the_shared_tokens_first_then_the_groups(
        self,
    ):
        self.assertEqual(
            core.order_tokens(False, ["shared1"], ["grpa", "grpb"]),
            ["shared1", "grpa", "grpb"],
        )

    def test_a_group_seat_takes_the_groups_tokens_only(self):
        self.assertEqual(
            core.order_tokens(True, ["shared1"], ["grpa", "grpb"]), ["grpa", "grpb"]
        )

    def test_the_group_order_is_kept_as_declared(self):
        self.assertEqual(
            core.order_tokens(True, [], ["grpb", "grpa"]), ["grpb", "grpa"]
        )


class TestRender(unittest.TestCase):
    def test_the_lists_file_has_one_line_per_session_in_declared_order(self):
        rendered = core.render(_config(), POOL)
        lines = [
            line for line in rendered.lists.splitlines() if not line.startswith("#")
        ]
        self.assertEqual(
            lines, ["ccy-outside shared1 grpa grpb", "ccy-inside grpa grpb"]
        )
        self.assertTrue(rendered.lists.endswith("\n"))

    def test_the_reserve_is_in_no_line(self):
        rendered = core.render(_config(), POOL)
        self.assertNotIn("spare", rendered.lists)

    def test_the_lists_file_has_no_carriage_return_tab_or_double_space(self):
        lists = core.render(_config(), POOL).lists
        for bad in ("\r", "\t", "  "):
            self.assertNotIn(bad, lists)
        self.assertFalse(any(line != line.strip() for line in lists.splitlines()))

    def test_the_declarations_file_is_schema_1_keyed_by_session(self):
        declarations = json.loads(core.render(_config(), POOL).declarations)
        self.assertEqual(declarations["schema"], 1)
        self.assertEqual(
            declarations["sessions"]["ccy-inside"],
            {
                "dir": "/srv/ccy-inside",
                "running": True,
                "fresh_if_no_conversation": False,
                "args": [],
            },
        )
        self.assertEqual(list(declarations["sessions"]), ["ccy-outside", "ccy-inside"])

    def test_the_declarations_carry_no_token_and_no_group_mark(self):
        text = core.render(_config(), POOL).declarations
        for word in ("shared1", "grpa", "in_group", "tokens"):
            self.assertNotIn(word, text)

    def test_args_are_kept_in_order(self):
        sessions = [_session("ccy-a", in_group=False, args=["--model", "opus"])]
        declarations = json.loads(core.render(_config(sessions), POOL).declarations)
        self.assertEqual(declarations["sessions"]["ccy-a"]["args"], ["--model", "opus"])

    def test_empty_shared_gives_an_outside_seat_the_group_tokens(self):
        rendered = core.render(_config(shared=[]), POOL)
        self.assertIn("ccy-outside grpa grpb\n", rendered.lists)


class TestRefusals(unittest.TestCase):
    def assertRefused(
        self, config: dict, *words: str, pool: list[str] | None = None
    ) -> None:
        with self.assertRaises(ValueError) as caught:
            core.render(config, POOL if pool is None else pool)
        for word in words:
            self.assertIn(word, str(caught.exception))

    def test_a_session_name_the_reader_refuses(self):
        self.assertRefused(
            _config([_session("not-ccy", in_group=False)]), "not-ccy", "ccy-"
        )

    def test_a_session_listed_twice(self):
        self.assertRefused(
            _config(
                [_session("ccy-a", in_group=False), _session("ccy-a", in_group=True)]
            ),
            "ccy-a",
            "twice",
        )

    def test_no_session(self):
        self.assertRefused(_config([]), "no session")

    def test_a_token_name_the_reader_refuses(self):
        self.assertRefused(_config(group=["bad-name"]), "bad-name")

    def test_a_token_in_two_roles(self):
        self.assertRefused(_config(shared=["grpa"]), "grpa", "shared", "group")

    def test_a_token_listed_twice_in_one_role(self):
        self.assertRefused(_config(group=["grpa", "grpa"]), "grpa", "twice")

    def test_no_group_token(self):
        self.assertRefused(_config(group=[]), "group")

    def test_a_listed_token_with_no_file_in_the_pool(self):
        self.assertRefused(
            _config(),
            "grpb",
            "pool",
            pool=[p for p in POOL if not p.startswith("grpb.")],
        )

    def test_a_file_of_a_longer_name_does_not_count_for_a_token(self):
        pool = [p for p in POOL if not p.startswith("grpb.")] + [
            "grpbx.2027-01-01.token"
        ]
        self.assertRefused(_config(), "grpb", pool=pool)

    def test_an_undated_file_does_not_count_for_a_token(self):
        pool = [p for p in POOL if not p.startswith("grpb.")] + ["grpb.token"]
        self.assertRefused(_config(), "grpb", pool=pool)

    def test_the_reserve_needs_no_file(self):
        core.render(_config(), [p for p in POOL if not p.startswith("spare.")])

    def test_a_relative_dir(self):
        self.assertRefused(
            _config([_session("ccy-a", in_group=False, dir="srv/a")]),
            "ccy-a",
            "absolute",
        )

    def test_a_flag_that_is_not_a_boolean(self):
        self.assertRefused(
            _config([_session("ccy-a", in_group=False, running="yes")]),
            "ccy-a",
            "running",
        )

    def test_in_group_that_is_not_a_boolean(self):
        self.assertRefused(
            _config([_session("ccy-a", in_group="no")]), "ccy-a", "in_group"
        )

    def test_args_that_are_not_a_list_of_strings(self):
        self.assertRefused(
            _config([_session("ccy-a", in_group=False, args="--model opus")]),
            "ccy-a",
            "args",
        )
        self.assertRefused(
            _config([_session("ccy-a", in_group=False, args=[1])]), "ccy-a", "args"
        )

    def test_a_token_in_args(self):
        for args in (["--token", "x"], ["--token=x"]):
            self.assertRefused(
                _config([_session("ccy-a", in_group=False, args=args)]),
                "ccy-a",
                "--token",
            )

    def test_a_conversation_selector_in_args(self):
        for flag in (
            "-c",
            "--continue",
            "-r",
            "--resume",
            "--resume=abc",
            "--session-id",
            "--session-id=abc",
        ):
            self.assertRefused(
                _config([_session("ccy-a", in_group=False, args=[flag])]),
                "ccy-a",
                flag.split("=")[0],
            )

    def test_a_missing_field(self):
        entry = _session("ccy-a", in_group=False)
        del entry["fresh_if_no_conversation"]
        self.assertRefused(_config([entry]), "ccy-a", "fresh_if_no_conversation")

    def test_an_unknown_field(self):
        self.assertRefused(
            _config([_session("ccy-a", in_group=False, token="x")]), "ccy-a", "token"
        )

    def test_an_unknown_token_role(self):
        config = _config()
        config["tokens"]["extra"] = ["x"]
        self.assertRefused(config, "extra")


if __name__ == "__main__":
    unittest.main()
