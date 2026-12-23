"""Tests for acceptance_check.py, the pure logic behind this plan's acceptance.bash (U17).

Nothing here touches the network, a homeserver or the host: every function takes text or
decoded JSON and returns a value or a list of problems.

Run from anywhere:
    python3 CLAUDE/Plan/00161-agent-team-bus-matrix/test_acceptance_check.py
"""

from __future__ import annotations

import importlib.util
import io
import json
import pathlib
import sys
import tempfile
import unittest
from contextlib import redirect_stderr, redirect_stdout

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[3]))

_MODULE_PATH = pathlib.Path(__file__).resolve().parent / "acceptance_check.py"
_SPEC = importlib.util.spec_from_file_location("acceptance_check", _MODULE_PATH)
if _SPEC is None or _SPEC.loader is None:
    raise ImportError(f"cannot load {_MODULE_PATH}")
ac = importlib.util.module_from_spec(_SPEC)
sys.modules["acceptance_check"] = ac
_SPEC.loader.exec_module(ac)

TEAM = "acceptance"
SN = "acceptance.agent-bus.internal"
A = "acceptance.1+acceptance.host"
B = "acceptance.2+acceptance.host"
EV1 = "$" + "a" * 43
EV2 = "$" + "b" * 43
SHA = "0123456789abcdef0123456789abcdef01234567"
REF = f"path:example-org/project@{SHA}:CLAUDE/Plan/x/DESIGN.md"


def line(*fields: str) -> str:
    return "\t".join(fields)


def reply_line(event: str, name: str, re: str | None = None) -> str:
    """`recv`'s REPLY line: the command threads the answer under the message (`--re`)."""
    return line("REPLY", "1", TEAM, event, f"pingbus --team {TEAM} say --to {name} --re '{re or event}'")


def human_item(event: str, body: str) -> str:
    """What `recv` prints for a human message: the HUMAN line, then its REPLY line."""
    return (line("HUMAN", "1", TEAM, event, "tester", "1791234567890", json.dumps(body), "-")
            + "\n" + reply_line(event, "tester"))


def peer_item(event: str, sender: str, body: str) -> str:
    return (line("PEER", "1", TEAM, event, sender, "1791234567890", json.dumps(body), "-")
            + "\n" + reply_line(event, sender))


def run_main(*argv: str, stdin: str = "") -> tuple[int, str, str]:
    out, err = io.StringIO(), io.StringIO()
    old_stdin = sys.stdin
    sys.stdin = io.StringIO(stdin)
    try:
        with redirect_stdout(out), redirect_stderr(err):
            status = ac.main(list(argv))
    finally:
        sys.stdin = old_stdin
    return status, out.getvalue(), err.getvalue()


class GithubRepoTest(unittest.TestCase):
    def test_every_github_remote_form_gives_lowercase_owner_and_repo(self) -> None:
        for url in ("https://github.com/Example-Org/Project.git", "https://github.com/example-org/project",
                    "https://github.com/example-org/project/", "git@github.com:Example-Org/project.git",
                    "ssh://git@github.com/example-org/Project.git"):
            with self.subTest(url=url):
                self.assertEqual(ac.github_repo(url), "example-org/project")

    def test_a_remote_elsewhere_or_malformed_is_refused(self) -> None:
        for url in ("https://example.com/example-org/project.git", "git@example.com:a/b.git",
                    "https://github.com/example-org", "https://github.com/a/b/c", "",
                    "https://user:pw" + "@github.com/a/b.git"):  # credentials in the URL
            with self.subTest(url=url), self.assertRaises(ValueError):
                ac.github_repo(url)


class TeamFileTest(unittest.TestCase):
    def test_the_team_file_names_the_bus_address_the_repo_and_the_human(self) -> None:
        data = ac.team_file(TEAM, 45001, "203.0.113.9", "tester", "example-org/project", "main",
                            "CLAUDE/Plan/", "https://api.github.com")
        self.assertEqual(data, {
            "team": TEAM, "port": 45001, "listen": ["203.0.113.9"], "allow_from": ["192.0.2.0/24"],
            "humans": ["tester"], "repos": [{"repo": "example-org/project", "branches": ["main"]}],
            "path_prefixes": ["CLAUDE/Plan/"], "forge_api": "https://api.github.com",
        })

    def test_an_org_team_lists_no_repository(self) -> None:
        """D64: the acceptance team trusts its org, every repository of it, none listed."""
        from helpers.agent_bus import teamfile

        data = ac.team_file(TEAM, 45001, "203.0.113.9", "tester", None, None, "CLAUDE/Plan/",
                            "https://api.github.com", "example-org")
        self.assertEqual((data["org"], "repos" in data), ("example-org", False))
        self.assertEqual(teamfile.parse_team_file(data).org, "example-org")
        with self.assertRaises(ValueError):
            ac.team_file(TEAM, 45001, "203.0.113.9", "tester", "example-org/project", None, "CLAUDE/Plan/",
                         "https://api.github.com")

    def test_it_passes_the_admin_tool_validator(self) -> None:
        from helpers.agent_bus import teamfile

        for forge_api in ("https://api.github.com",):
            with self.subTest(forge_api=forge_api):
                data = ac.team_file(TEAM, 45001, "203.0.113.9", "tester", "example-org/project", "F44",
                                    "CLAUDE/Plan/", forge_api)
                self.assertEqual(teamfile.parse_team_file(data).team, TEAM)

    def test_the_command_takes_dash_as_pingbus_github_api(self) -> None:
        args = ("team-file", TEAM, "45001", "203.0.113.9", "owner", "example/project", "main", "CLAUDE/Plan/")
        status, out, _ = run_main(*args, "-", "-")
        self.assertEqual((status, json.loads(out)["forge_api"]), (0, ac.forge.GITHUB_API))
        status, out, _ = run_main(*args, "https://api.example.com", "-")
        self.assertEqual((status, json.loads(out)["forge_api"]), (0, "https://api.example.com"))
        status, out, _ = run_main("team-file", TEAM, "45001", "203.0.113.9", "owner", "-", "-", "CLAUDE/Plan/",
                                  "-", "example")
        self.assertEqual((status, json.loads(out)["org"], "repos" in json.loads(out)), (0, "example", False))


class TrustMarksTest(unittest.TestCase):
    """D64: an external reference arrives marked; a refusal says its code."""

    def test_expect_marked(self) -> None:
        ext = "commit:someone/project@" + SHA
        out = line("PING", "1", TEAM, EV1, A, "review", ext, "-", "external", "-", "-") + "\n"
        self.assertEqual(ac.expect_marked(out, TEAM, EV1, A, "review", ext, "external", None), [])
        self.assertTrue(ac.expect_marked(out, TEAM, EV1, A, "review", ext, "trusted", None))
        on_branch = line("PING", "1", TEAM, EV1, A, "review", ext, "-", "trusted", "feature/x", "-") + "\n"
        self.assertEqual(ac.expect_marked(on_branch, TEAM, EV1, A, "review", ext, "trusted", "feature/x"), [])
        self.assertTrue(ac.expect_marked(on_branch, TEAM, EV1, A, "review", ext, "trusted", None))

    def test_refused_as(self) -> None:
        said = f"pingbus: {ac.cli.FORGE_REFUSED}: provenance: commit:x/y@{SHA}: a fork\n"
        self.assertEqual(ac.refused_as(5, said, "provenance"), [])
        self.assertTrue(ac.refused_as(0, "", "provenance"))
        self.assertTrue(ac.refused_as(5, said, "not-found"))
        self.assertEqual(ac.refused_as(4, "pingbus: refused: allowlist\n", "allowlist"), [])

    def test_room_creation_refused_only_as_403_forbidden(self) -> None:
        refused = {"status": 403, "errcode": "M_FORBIDDEN", "error": "Room creation has been disabled.",
                   "room_id": None, "cleanup": []}
        self.assertEqual(ac.expect_room_refused(refused), [])
        created = {"status": 200, "errcode": None, "error": None, "room_id": "!r:example.org",
                   "cleanup": [200, 200]}
        self.assertIn("NOT refused", ac.expect_room_refused(created)[0])
        self.assertTrue(ac.expect_room_refused({**refused, "status": 401, "errcode": "M_UNKNOWN_TOKEN"}))
        self.assertTrue(ac.expect_room_refused({**refused, "errcode": "M_LIMIT_EXCEEDED"}))
        self.assertTrue(ac.expect_room_refused([]))

    def test_room_refusal_command_prints_status_and_errcode(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "create-room.out"
            path.write_text(json.dumps({"status": 403, "errcode": "M_FORBIDDEN", "room_id": None}))
            out = io.StringIO()
            with redirect_stdout(out):
                self.assertEqual(ac.main(["room-refusal", str(path)]), 0)
            self.assertEqual(out.getvalue(), "403\tM_FORBIDDEN\n")
            path.write_text(json.dumps({"status": 200, "errcode": None, "room_id": "!r:example.org"}))
            with redirect_stderr(io.StringIO()):
                self.assertEqual(ac.main(["room-refusal", str(path)]), 1)


class MemberTest(unittest.TestCase):
    def test_a_limit_is_added_without_touching_the_rest(self) -> None:
        member = {"team": TEAM, "user_id": f"@{A}:{SN}"}
        self.assertEqual(ac.with_limit(member, "ack_timeout_s", 60),
                         {"team": TEAM, "user_id": f"@{A}:{SN}", "limits": {"ack_timeout_s": 60}})
        self.assertNotIn("limits", member)

    def test_a_limit_pingbus_does_not_know_or_out_of_bounds_is_refused(self) -> None:
        for key, value in (("no_such_limit", 60), ("ack_timeout_s", 59)):
            with self.subTest(key=key), self.assertRaises(ValueError):
                ac.with_limit({}, key, value)

    def test_the_handle_is_the_localpart_of_an_agent_user_id(self) -> None:
        self.assertEqual(ac.handle_of(f"@{A}:{SN}"), A)
        for bad in (f"@tester:{SN}", "acceptance.1+acceptance.host", f"@{A}"):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                ac.handle_of(bad)


class HumanApiTest(unittest.TestCase):
    def test_the_login_body_is_a_password_login(self) -> None:
        self.assertEqual(ac.login_body("tester", "pw"), {
            "type": "m.login.password", "identifier": {"type": "m.id.user", "user": "tester"},
            "password": "pw", "initial_device_display_name": "agent-bus acceptance",
        })

    def test_the_access_token_is_read_from_the_login_response(self) -> None:
        self.assertEqual(ac.access_token({"access_token": "syt_abc", "device_id": "D"}), "syt_abc")
        for bad in ({}, {"access_token": ""}, {"access_token": "a b"}, {"access_token": 5}):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                ac.access_token(bad)

    def test_the_human_message_mentions_only_the_addressed_member(self) -> None:
        self.assertEqual(ac.human_message("hello", [f"@{A}:{SN}"]), {
            "msgtype": "m.text", "body": "hello", "m.mentions": {"user_ids": [f"@{A}:{SN}"]},
        })

    def test_the_event_id_is_read_from_a_send_response(self) -> None:
        self.assertEqual(ac.event_id_of({"event_id": EV1}), EV1)
        for bad in ({}, {"event_id": "$short"}):
            with self.subTest(bad=bad), self.assertRaises(ValueError):
                ac.event_id_of(bad)

    def test_a_room_id_is_quoted_for_a_url_path(self) -> None:
        room = "!" + "R" * 43
        self.assertEqual(ac.room_path(room), "%21" + "R" * 43)
        with self.assertRaises(ValueError):
            ac.room_path("!short")


class LinesTest(unittest.TestCase):
    def test_sent_gives_the_one_event_id(self) -> None:
        self.assertEqual(ac.sent_event(line("SENT", "1", TEAM, EV1) + "\n", TEAM), EV1)

    def test_sent_refuses_anything_but_exactly_one_sent_line(self) -> None:
        for text in ("", line("SENT", "1", "other", EV1) + "\n",
                     line("SENT", "1", TEAM, EV1) + "\n" + line("SENT", "1", TEAM, EV2) + "\n"):
            with self.subTest(text=text), self.assertRaises(ValueError):
                ac.sent_event(text, TEAM)

    def test_a_malformed_line_is_refused(self) -> None:
        for text in ("NOPE\t1\tx\n", line("SENT", "1", TEAM) + "\n", line("SENT", "2", TEAM, EV1) + "\n"):
            with self.subTest(text=text), self.assertRaises(ValueError):
                ac.parse_lines(text)

    def test_the_expected_ping_alone_passes(self) -> None:
        text = line("PING", "1", TEAM, EV1, A, "review", REF, "-", "trusted", "-", "-") + "\n"
        self.assertEqual(ac.expect_ping(text, TEAM, EV1, A, "review", REF, None), [])

    def test_a_ping_with_any_field_different_fails(self) -> None:
        good = ("PING", "1", TEAM, EV1, A, "review", REF, "-", "trusted", "-", "-")
        for index, value in ((2, "other"), (3, EV2), (4, B), (5, "fetch"), (7, EV2)):
            fields = list(good)
            fields[index] = value
            with self.subTest(index=index):
                self.assertTrue(ac.expect_ping(line(*fields) + "\n", TEAM, EV1, A, "review", REF, None))

    def test_an_extra_line_or_none_fails(self) -> None:
        ping = line("PING", "1", TEAM, EV1, A, "review", REF, "-", "trusted", "-", "-")
        timeout = line("TIMEOUT", "1", TEAM, EV2, B, "review", REF)
        self.assertTrue(ac.expect_ping(f"{ping}\n{timeout}\n", TEAM, EV1, A, "review", REF, None))
        self.assertTrue(ac.expect_ping("", TEAM, EV1, A, "review", REF, None))

    def test_an_ack_names_its_re_and_no_ref(self) -> None:
        text = line("PING", "1", TEAM, EV2, B, "ack", "-", EV1, "-", "-", "-") + "\n"
        self.assertEqual(ac.expect_ping(text, TEAM, EV2, B, "ack", None, EV1), [])
        self.assertTrue(ac.expect_ping(text, TEAM, EV2, B, "ack", None, EV2))

    def test_the_expected_human_line_and_its_reply_pass_with_the_text_decoded(self) -> None:
        text = human_item(EV1, "hi\tthere") + "\n"
        self.assertEqual(ac.expect_human(text, TEAM, EV1, "tester", "hi\tthere"), [])
        self.assertTrue(ac.expect_human(text, TEAM, EV1, "tester", "hi there"))
        self.assertTrue(ac.expect_human(text, TEAM, EV1, "other", "hi\tthere"))

    def test_a_human_line_with_a_bad_timestamp_or_text_fails(self) -> None:
        for ts, body in (("-1", json.dumps("hi")), ("x", json.dumps("hi")), ("1", "hi")):
            text = line("HUMAN", "1", TEAM, EV1, "tester", ts, body, "-") + "\n" + reply_line(EV1, "tester") + "\n"
            with self.subTest(ts=ts, body=body):
                self.assertTrue(ac.expect_human(text, TEAM, EV1, "tester", "hi"))

    def test_a_human_or_peer_line_without_its_reply_fails(self) -> None:
        human = line("HUMAN", "1", TEAM, EV1, "tester", "1", json.dumps("hi"), "-") + "\n"
        self.assertTrue(ac.expect_human(human, TEAM, EV1, "tester", "hi"))
        peer = line("PEER", "1", TEAM, EV1, A, "1", json.dumps("hi"), "-") + "\n"
        self.assertTrue(ac.expect_peer(peer, TEAM, EV1, A, "hi"))

    def test_a_reply_for_another_event_team_or_sender_fails(self) -> None:
        for reply in (reply_line(EV2, "tester"), reply_line(EV1, "other"),
                      line("REPLY", "1", "other", EV1, f"pingbus --team {TEAM} say --to tester --re '{EV1}'")):
            text = line("HUMAN", "1", TEAM, EV1, "tester", "1", json.dumps("hi"), "-") + "\n" + reply + "\n"
            with self.subTest(reply=reply):
                self.assertTrue(ac.expect_human(text, TEAM, EV1, "tester", "hi"))

    def test_a_reply_must_thread_under_the_message_it_answers(self) -> None:
        human = line("HUMAN", "1", TEAM, EV1, "tester", "1", json.dumps("hi"), "-") + "\n"
        self.assertEqual(ac.expect_human(human + reply_line(EV1, "tester") + "\n", TEAM, EV1, "tester", "hi"), [])
        for reply in (reply_line(EV1, "tester", re=EV2),
                      line("REPLY", "1", TEAM, EV1, f"pingbus --team {TEAM} say --to tester")):
            with self.subTest(reply=reply):
                self.assertTrue(ac.expect_human(human + reply + "\n", TEAM, EV1, "tester", "hi"))

    def test_a_ping_has_no_reply_line_and_a_reply_after_it_fails(self) -> None:
        ping = line("PING", "1", TEAM, EV1, A, "review", REF, "-", "trusted", "-", "-") + "\n"
        self.assertEqual(ac.expect_ping(ping, TEAM, EV1, A, "review", REF, None), [])
        self.assertTrue(ac.expect_ping(ping + reply_line(EV1, A) + "\n", TEAM, EV1, A, "review", REF, None))

    def test_the_expected_peer_line_and_its_reply_pass_with_the_text_decoded(self) -> None:
        text = peer_item(EV1, A, "hi\tthere") + "\n"
        short = peer_item(EV1, A, "x").replace(f"say --to {A}", "say --to acceptance.1") + "\n"
        self.assertEqual(ac.expect_peer(short, TEAM, EV1, A, "x"), [])
        self.assertEqual(ac.expect_peer(text, TEAM, EV1, A, "hi\tthere"), [])
        self.assertTrue(ac.expect_peer(text, TEAM, EV1, A, "hi there"))
        self.assertTrue(ac.expect_peer(text, TEAM, EV1, B, "hi\tthere"))
        human = human_item(EV1, "hi\tthere") + "\n"
        self.assertTrue(ac.expect_peer(human, TEAM, EV1, "tester", "hi\tthere"))
        other = peer_item(EV2, A, "x") + "\n"
        self.assertTrue(ac.expect_peer(text + other, TEAM, EV1, A, "hi\tthere"))

    def test_the_expected_timeout_alone_passes(self) -> None:
        text = line("TIMEOUT", "1", TEAM, EV2, B, "review", REF) + "\n"
        self.assertEqual(ac.expect_timeout(text, TEAM, EV2, B, "review", REF), [])
        both = text + line("TIMEOUT", "1", TEAM, EV1, B, "review", REF) + "\n"
        self.assertTrue(ac.expect_timeout(both, TEAM, EV2, B, "review", REF))

    def test_absent_passes_when_no_line_names_the_event_and_no_human_line(self) -> None:
        self.assertEqual(ac.expect_absent("", EV1), [])
        other = line("PING", "1", TEAM, EV2, A, "review", REF, "-", "trusted", "-", "-") + "\n"
        self.assertEqual(ac.expect_absent(other, EV1), [])
        self.assertTrue(ac.expect_absent(line("PING", "1", TEAM, EV2, A, "ack", "-", EV1, "-", "-", "-") + "\n", EV1))
        human = line("HUMAN", "1", TEAM, EV2, "tester", "1", json.dumps("x"), "-") + "\n"
        self.assertTrue(ac.expect_absent(human, EV1))
        peer = line("PEER", "1", TEAM, EV2, A, "1", json.dumps("x"), "-") + "\n"
        self.assertTrue(ac.expect_absent(peer, EV1))


class SendOutcomeTest(unittest.TestCase):
    def test_success_is_zero(self) -> None:
        self.assertEqual(ac.send_outcome(0, ""), 0)

    def test_an_unreachable_or_rate_limited_forge_could_not_be_established(self) -> None:
        for code, err in ((5, "pingbus: forge check refused: forge-unreachable: compare: URLError\n"),
                          (9, "pingbus: forge check refused: forge-rate: compare: rate limited by the forge\n")):
            with self.subTest(err=err):
                self.assertEqual(ac.send_outcome(code, err), 2)

    def test_pingbus_own_message_for_an_unanswered_forge_is_recognised(self) -> None:
        for code in (ac.forge.UNREACHABLE_REFUSAL, ac.forge.RATE_REFUSAL):
            with self.subTest(code=code):
                status, message = ac.cli.failure(ac.forge.ForgeError(code, "compare: x"))
                self.assertEqual(ac.send_outcome(status, f"pingbus: {message}\n"), 2)
        status, message = ac.cli.failure(ac.forge.ForgeError("provenance", "x"))
        self.assertEqual(ac.send_outcome(status, f"pingbus: {message}\n"), 1)

    def test_every_other_refusal_fails(self) -> None:
        for code, err in ((5, "pingbus: forge check refused: provenance: x\n"), (9, "pingbus: rate limited: duplicate\n"),
                          (10, "pingbus: the team room is not trusted: x\n"), (5, "")):
            with self.subTest(err=err):
                self.assertEqual(ac.send_outcome(code, err), 1)


#: `ip -j -4 addr show` as the host prints it (trimmed to the keys read): loopback, an uplink,
#: the bus address on its dummy, and two bridges. Example ranges only (CLAUDE/ExampleValues.md).
IP_ADDR = [
    {"ifname": "lo", "addr_info": [{"family": "inet", "local": "127.0.0.1", "prefixlen": 8}]},
    {"ifname": "uplink0", "addr_info": [{"family": "inet", "local": "192.0.2.10", "prefixlen": 24}]},
    {"ifname": "agentbus0", "addr_info": [{"family": "inet", "local": "203.0.113.9", "prefixlen": 32}]},
    {"ifname": "bridge0", "addr_info": [{"family": "inet", "local": "198.51.100.1", "prefixlen": 25}]},
    {"ifname": "bridge1", "addr_info": [{"family": "inet", "local": "198.51.100.129", "prefixlen": 26}]},
    {"ifname": "down0", "addr_info": []},
]


class U23HostSubnetTest(unittest.TestCase):
    def test_the_interface_whose_network_holds_the_source_is_named_with_that_network(self) -> None:
        self.assertEqual(ac.host_subnet(IP_ADDR, "198.51.100.77"), ("bridge0", "198.51.100.0/25"))
        self.assertEqual(ac.host_subnet(IP_ADDR, "198.51.100.130"), ("bridge1", "198.51.100.128/26"))

    def test_a_source_that_is_a_host_address_names_its_own_interface(self) -> None:
        # A guest whose traffic leaves from the host's own address (passt) is not routed
        # through a bridge; the caller refuses it once it sees the interface.
        self.assertEqual(ac.host_subnet(IP_ADDR, "203.0.113.9"), ("agentbus0", "203.0.113.9/32"))

    def test_a_source_on_no_host_network_is_refused(self) -> None:
        with self.assertRaises(ValueError):
            ac.host_subnet(IP_ADDR, "198.51.100.200")

    def test_a_source_on_two_host_networks_is_refused(self) -> None:
        twice = [*IP_ADDR, {"ifname": "bridge2",
                            "addr_info": [{"family": "inet", "local": "198.51.100.2", "prefixlen": 24}]}]
        with self.assertRaises(ValueError):
            ac.host_subnet(twice, "198.51.100.77")

    def test_a_malformed_source_or_listing_is_refused(self) -> None:
        for addrs, src in ((IP_ADDR, "not-an-ip"), (IP_ADDR, "2001:db8::1"), ({}, "198.51.100.77"),
                           ([{"ifname": "x"}], "198.51.100.77")):
            with self.subTest(src=src, addrs=addrs), self.assertRaises(ValueError):
                ac.host_subnet(addrs, src)

    def test_the_command_reads_the_listing_on_stdin_and_prints_name_tab_network(self) -> None:
        status, out, _ = run_main("host-subnet", "198.51.100.77", stdin=json.dumps(IP_ADDR))
        self.assertEqual((status, out), (0, "bridge0\t198.51.100.0/25\n"))
        status, out, err = run_main("host-subnet", "198.51.100.200", stdin=json.dumps(IP_ADDR))
        self.assertEqual((status, out), (1, ""))
        self.assertIn("198.51.100.200", err)


class U23AllowFromTest(unittest.TestCase):
    def team(self) -> dict:
        return ac.team_file(TEAM, 45001, "203.0.113.9", "tester", "example-org/project", "main",
                            "CLAUDE/Plan/", "https://api.github.com")

    def test_the_networks_are_added_after_the_existing_ones_once_each(self) -> None:
        team = self.team()
        widened = ac.with_allow_from(team, ["198.51.100.0/25", "198.51.100.128/26", "198.51.100.0/25"])
        self.assertEqual(widened["allow_from"], ["192.0.2.0/24", "198.51.100.0/25", "198.51.100.128/26"])
        self.assertEqual(team["allow_from"], ["192.0.2.0/24"])
        self.assertEqual({k: v for k, v in widened.items() if k != "allow_from"},
                         {k: v for k, v in team.items() if k != "allow_from"})

    def test_a_network_already_listed_is_not_repeated(self) -> None:
        self.assertEqual(ac.with_allow_from(self.team(), ["192.0.2.0/24"])["allow_from"], ["192.0.2.0/24"])

    def test_the_widened_file_passes_the_admin_tool_validator(self) -> None:
        from helpers.agent_bus import teamfile

        widened = ac.with_allow_from(self.team(), ["198.51.100.0/25"])
        self.assertEqual(teamfile.parse_team_file(widened).team, TEAM)

    def test_a_malformed_or_host_bits_network_is_refused(self) -> None:
        for cidr in ("198.51.100.1/25", "198.51.100.0", "nope", "198.51.100.0/33", ""):
            with self.subTest(cidr=cidr), self.assertRaises(ValueError):
                ac.with_allow_from(self.team(), [cidr])

    def test_the_command_rewrites_the_team_file_in_place(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "team.json"
            path.write_text(json.dumps(self.team()), encoding="utf-8")
            status, out, _ = run_main("allow-from", str(path), "198.51.100.0/25", "198.51.100.128/26")
            self.assertEqual((status, out), (0, ""))
            self.assertEqual(json.loads(path.read_text(encoding="utf-8"))["allow_from"],
                             ["192.0.2.0/24", "198.51.100.0/25", "198.51.100.128/26"])

    def test_the_command_needs_a_network(self) -> None:
        self.assertEqual(run_main("allow-from", "team.json")[0], 64)


class U23SuggestedArgsTest(unittest.TestCase):
    def test_the_three_arguments_are_returned_when_the_type_is_the_one_expected(self) -> None:
        for member_type in ("lxc", "docker", "vm"):
            text = f"--repo=acceptance --host=acceptance --type={member_type}\n"
            with self.subTest(member_type=member_type):
                self.assertEqual(ac.suggested_args(text, member_type),
                                 ["--repo=acceptance", "--host=acceptance", f"--type={member_type}"])

    def test_another_type_is_refused(self) -> None:
        for got in ("host", "podman", "docker"):
            with self.subTest(got=got), self.assertRaises(ValueError):
                ac.suggested_args(f"--repo=acceptance --host=acceptance --type={got}\n", "lxc")

    def test_anything_but_exactly_that_one_line_is_refused(self) -> None:
        for text in ("", "--repo=acceptance --host=acceptance\n",
                     "--host=acceptance --repo=acceptance --type=lxc\n",
                     "--repo=acceptance --host=acceptance --type=lxc\n--repo=x --host=y --type=lxc\n",
                     "--repo=acceptance --host=acceptance --type=lxc --extra\n",
                     "--repo= --host=acceptance --type=lxc\n",
                     "--repo=acceptance --host=acceptance --type=lxc"):
            with self.subTest(text=text), self.assertRaises(ValueError):
                ac.suggested_args(text, "lxc")

    def test_the_command_prints_one_argument_per_line(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "suggest.out"
            path.write_text("--repo=acceptance --host=acceptance --type=vm\n", encoding="utf-8")
            status, out, _ = run_main("suggested-args", str(path), "vm")
            self.assertEqual((status, out), (0, "--repo=acceptance\n--host=acceptance\n--type=vm\n"))
            self.assertEqual(run_main("suggested-args", str(path), "lxc")[0], 1)


BUS = "203.0.113.9"
SS_SAMPLES = (
    # Both ends of the bus port (dport and sport). The guest through passt connects, is
    # accepted, and the homeserver closes first (its side keeps the TIME-WAIT); the host
    # member over loopback closes first (its side keeps it); an LXC member's accepted socket.
    f"SYN-SENT 0 1 {BUS}:51234 {BUS}:45001\n"
    f"ESTAB 0 0 {BUS}:45001 {BUS}:51234\n"
    f"TIME-WAIT 0 0 {BUS}:45001 {BUS}:51234\n"
    f"TIME-WAIT 0 0 {BUS}:45001 {BUS}:51234\n"
    "TIME-WAIT 0 0 127.0.0.1:40000 127.0.0.1:45001\n"
    "ESTAB 0 0 127.0.0.1:45001 127.0.0.1:40002\n"
    f"ESTAB 0 0 {BUS}:45001 198.51.100.57:41000\n"
    f"LISTEN 0 4096 {BUS}:45001 0.0.0.0:*\n"
)


class U23PasstSourcesTest(unittest.TestCase):
    def test_each_client_end_state_and_address_is_listed_once_in_order(self) -> None:
        self.assertEqual(ac.passt_sources(SS_SAMPLES, 45001),
                         [("SYN-SENT", BUS), ("ESTAB", BUS), ("TIME-WAIT", BUS), ("ESTAB", "198.51.100.57")])

    def test_a_connection_the_homeserver_closed_is_seen_from_its_end(self) -> None:
        # The second run of 2026-10-12 sampled only the client end and saw nothing of the guest.
        text = f"TIME-WAIT 0 0 {BUS}:45001 {BUS}:37494\nTIME-WAIT 0 0 127.0.0.1:39400 127.0.0.1:45001\n"
        self.assertEqual(ac.passt_sources(text, 45001), [("TIME-WAIT", BUS)])

    def test_a_connection_the_guest_closed_is_seen_from_its_end(self) -> None:
        # The first run of 2026-10-12: passt's end in TIME-WAIT, with no owner.
        text = f"TIME-WAIT 0 0 {BUS}:37494 {BUS}:45001\n"
        self.assertEqual(ac.passt_sources(text, 45001), [("TIME-WAIT", BUS)])

    def test_a_netid_column_and_ipv6_are_read(self) -> None:
        text = "tcp ESTAB 0 0 [2001:db8::9]:45001 [2001:db8::5]:51234\n"
        self.assertEqual(ac.passt_sources(text, 45001), [("ESTAB", "2001:db8::5")])

    def test_a_connection_from_the_bus_address_passes(self) -> None:
        self.assertEqual(ac.passt_problems(ac.passt_sources(SS_SAMPLES, 45001), BUS), [])

    def test_no_connection_from_the_bus_address_is_a_problem_naming_what_was_seen(self) -> None:
        seen = ac.passt_sources("TIME-WAIT 0 0 127.0.0.1:40000 127.0.0.1:45001\n"
                                f"ESTAB 0 0 {BUS}:45001 198.51.100.57:41000\n", 45001)
        problems = ac.passt_problems(seen, BUS)
        self.assertEqual(len(problems), 1)
        self.assertIn(f"no connection from {BUS}", problems[0])
        self.assertIn("198.51.100.57", problems[0])

    def test_a_malformed_line_is_refused(self) -> None:
        for text in ("ESTAB 0 0\n", "ESTAB 0 0 nope 203.0.113.9:1\n", "BOGUS 0 0 1.2.3.4:1 1.2.3.4:2\n"):
            with self.subTest(text=text), self.assertRaises(ValueError):
                ac.passt_sources(text, 45001)

    def test_the_command_prints_state_tab_source_and_exits_with_the_verdict(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "bus-sockets.txt"
            path.write_text(SS_SAMPLES, encoding="utf-8")
            status, out, _ = run_main("passt-sources", BUS, "45001", str(path))
            self.assertEqual((status, out),
                             (0, f"SYN-SENT\t{BUS}\nESTAB\t{BUS}\nTIME-WAIT\t{BUS}\nESTAB\t198.51.100.57\n"))
            status, out, err = run_main("passt-sources", "198.51.100.1", "45001", str(path))
            self.assertEqual(status, 1)
            self.assertIn("no connection from 198.51.100.1", err)
            self.assertEqual(run_main("passt-sources", BUS, "port", str(path))[0], 1)

    def test_team_port_prints_the_team_file_port(self) -> None:
        team = ac.team_file(TEAM, 45001, BUS, "tester", "example-org/project", "main",
                            "CLAUDE/Plan/", "https://api.github.com")
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "team.json"
            path.write_text(json.dumps(team), encoding="utf-8")
            self.assertEqual(run_main("team-port", str(path))[:2], (0, "45001\n"))
            path.write_text(json.dumps({**team, "port": "45001"}), encoding="utf-8")
            self.assertEqual(run_main("team-port", str(path))[0], 1)


class MainTest(unittest.TestCase):
    def test_login_body_reads_the_password_from_stdin_only(self) -> None:
        status, out, err = run_main("login-body", "tester", stdin="pw-from-stdin\n")
        self.assertEqual(status, 0)
        self.assertEqual(json.loads(out)["password"], "pw-from-stdin")
        self.assertNotIn("pw-from-stdin", err)

    def test_set_limit_rewrites_the_member_file_in_place(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "member.json"
            path.write_text(json.dumps({"team": TEAM}), encoding="utf-8")
            path.chmod(0o600)
            self.assertEqual(run_main("set-limit", str(path), "ack_timeout_s", "60")[0], 0)
            self.assertEqual(json.loads(path.read_text(encoding="utf-8"))["limits"], {"ack_timeout_s": 60})
            self.assertEqual(path.stat().st_mode & 0o777, 0o600)

    def test_an_expectation_that_fails_exits_1_and_says_why_on_stderr(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "out"
            path.write_text("", encoding="utf-8")
            status, out, err = run_main("expect-ping", str(path), TEAM, EV1, A, "review", REF, "-")
        self.assertEqual((status, out), (1, ""))
        self.assertIn("PING", err)

    def test_send_outcome_exits_with_the_verdict(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "err"
            path.write_text("pingbus: forge check refused: forge-rate: x\n", encoding="utf-8")
            self.assertEqual(run_main("send-outcome", "9", str(path))[0], 2)

    def test_a_bad_command_is_usage(self) -> None:
        self.assertEqual(run_main("no-such-command")[0], 64)


if __name__ == "__main__":
    unittest.main()
