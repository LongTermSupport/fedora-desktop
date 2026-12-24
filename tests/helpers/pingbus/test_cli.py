"""Unit tests for the network commands of helpers/pingbus/cli.py: send, say, recv, wait.

Run from the repo root:

    python3 -m unittest tests.helpers.pingbus.test_cli

Spec: docs/agent-bus-protocol.md §7 (agent text), §9 (on send; on receive;
reading the inbox: `recv` and `wait` re-fetch before printing), §10 (the shared send
bucket, TIMEOUT), §12 (multi-team, the lock), §13 (the commands), §14 (exit codes) and
§15 (output lines). Plan 00161's DESIGN.md section 12 row U11.

Every bundle is written to a temporary directory and points at a U08 fake homeserver on
loopback, so the commands run their real client, syncer and inbox; the forge is a stand-in
and the logical clock is injected. Every command's stdout and stderr are kept and checked
for every token at tear-down.
"""

from __future__ import annotations

import io
import json
import os
import pathlib
import socket
import subprocess
import sys
import tempfile
import threading
import time
import typing
import unittest
import urllib.parse
from unittest import mock

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[3]))

from helpers.pingbus import cli, forge, hooks, inbox, limits, protocol, syncer
from tests.helpers.pingbus import fake_client_api

TEAM_A, SN_A = "team-a", "team-a.agent-bus.internal"
TEAM_B, SN_B = "team-b", "team-b.agent-bus.internal"
ME_LP = "myrepo.1+workstation.podman"
ORCH_LP = "orch.1+workstation.podman"
PEER_LP = "peer.1+workstation.podman"
SHA = "0123456789abcdef0123456789abcdef01234567"
PATH_REF = f"path:example-org/myrepo@{SHA}:docs/plan.md"
T0 = 1_791_000_000.0
STDOUT_KINDS = ("PING", "HUMAN", "PEER", "REPLY", "TIMEOUT", "SENT")
#: Long enough that the fake's long-poll is really held, short enough to end with a test.
LONG_POLL_MS = 400
UNKNOWN_EVENT = "$" + "Q" * 43


def q(value: str) -> str:
    return urllib.parse.quote(value, safe="")


def free_port() -> int:
    with socket.socket() as sock:
        sock.bind(("127.0.0.1", 0))
        return sock.getsockname()[1]


class StubForge:
    """The forge client's interface (`api`, `check`, `check_org`, `check_external`): records
    each check, fails on demand."""

    api = "https://api.github.com"

    def __init__(self) -> None:
        self.checked: list[str] = []
        self.external: list[str] = []
        self.fail: dict[str, str] = {}

    def check(self, ref: protocol.Ref, branches: tuple[str, ...]) -> None:
        self.checked.append(ref.text)
        code = self.fail.get(ref.text)
        if code is not None:
            raise forge.ForgeError(code, "stub")

    def check_org(self, ref: protocol.Ref, org: str, branch: str | None = None) -> None:
        self.check(ref, ())

    def check_external(self, ref: protocol.Ref, branch: str | None = None) -> None:
        self.external.append(ref.text)
        self.check(ref, ())


class Team:
    """One team: its fake homeserver on loopback, `admin`'s trusted room with a human and
    two other agents joined, and this member invited."""

    def __init__(self, case: BusCase, name: str, server_name: str) -> None:
        self.case, self.name, self.sn = case, name, server_name
        self.fake = fake_client_api.FakeHomeserver(server_name=server_name, clock=lambda: case.now)
        self.admin = self.fake.add_user("admin", admin=True)
        self.me = self.fake.add_user(ME_LP)
        self.orch = self.fake.add_user(ORCH_LP)
        self.peer = self.fake.add_user(PEER_LP)
        self.alice = self.fake.add_user("alice")
        self.tokens = {u: self.fake.mint_token(u) for u in
                       (self.admin, self.me, self.orch, self.peer, self.alice)}
        self.room = self.call(self.admin, "POST", "/_matrix/client/v3/createRoom", {
            "preset": "private_chat", "room_version": "12", "name": name,
            "power_level_content_override": protocol.expected_power_levels([self.alice]),
            "invite": [self.me, self.orch, self.peer, self.alice]})["room_id"]
        self.record = {
            "v": 1, "team": name, "humans": [self.alice],
            "roles": {self.me: "worker", self.orch: "coordinator", self.peer: "worker"},
            "repos": [{"repo": "example-org/myrepo", "branches": ["main"]}],
            "path_prefixes": ["docs/"], "forge_api": "https://api.github.com",
        }
        self.set_record(self.record)
        for uid in (self.orch, self.peer, self.alice):
            self.call(uid, "POST", f"/_matrix/client/v3/rooms/{q(self.room)}/join", {})
        self.base = case.enterContext(fake_client_api.serve(self.fake))
        self.bundle = case.home / name
        self.txn = 0

    def call(self, uid: str, method: str, path: str, body: object = None) -> dict:
        status, answer = self.fake.request(method, path, body=body, token=self.tokens[uid])
        self.case.assertEqual(status, 200, answer)
        return answer

    def set_record(self, record: dict) -> None:
        self.call(self.admin, "PUT", f"/_matrix/client/v3/rooms/{q(self.room)}/state/"
                  f"{protocol.EVENT_TEAM}/", record)

    def send(self, uid: str, content: dict) -> str:
        self.txn += 1
        return self.call(uid, "PUT", f"/_matrix/client/v3/rooms/{q(self.room)}/send/"
                         f"m.room.message/t{self.txn}", content)["event_id"]

    def ping(self, uid: str, verb: str, ref: str | None = None, re: str | None = None) -> str:
        return self.send(uid, protocol.build_ping(verb, [self.me], ref=ref, re=re))

    def human(self, body: str = "please halt") -> str:
        return self.send(self.alice, {"msgtype": "m.text", "body": body,
                                      "m.mentions": {"user_ids": [self.me]}})

    def write_bundle(self, *, member_limits: dict | None = None, human_text: bool | None = None,
                     base_url: str | None = None, token: str | None = None) -> None:
        self.bundle.mkdir(parents=True, exist_ok=True)
        member: dict[str, object] = {
            "protocol": 1, "team": self.name, "user_id": self.me, "server_name": self.sn,
            "base_url": base_url or self.base, "plain_http_hosts": ["127.0.0.1"],
            "token_file": "token", "admin": self.admin, "room": self.room,
        }
        if member_limits is not None:
            member["limits"] = member_limits
        if human_text is not None:
            member["human_text"] = human_text
        (self.bundle / "member.json").write_text(json.dumps(member), encoding="utf-8")
        token_path = self.bundle / "token"
        token_path.write_text(token or self.tokens[self.me], encoding="ascii")
        token_path.chmod(0o600)

    @property
    def state(self) -> inbox.TeamState:
        return inbox.TeamState(self.bundle / "state")

    def messages_from_me(self) -> list[dict]:
        room = self.fake.rooms[self.room]
        return [e.content for e in room.events if e.sender == self.me and e.type == "m.room.message"]

    def drop_log(self) -> list[list[str]]:
        path = self.state.path / inbox.DROPPED_LOG
        if not path.exists():
            return []
        return [line.split("\t") for line in path.read_text(encoding="ascii").splitlines()]


class BusCase(unittest.TestCase):
    """One active team by default; `add_team` makes a second one active too."""

    def setUp(self) -> None:
        self.now = T0
        self.tmp = pathlib.Path(self.enterContext(tempfile.TemporaryDirectory()))
        self.home = self.tmp / "pingbus"
        self.home.mkdir()
        (self.tmp / "home").mkdir()
        self.forge = StubForge()
        self.upstream: tuple[str, str] | None = None
        self.threads: list[threading.Thread] = []
        self.outputs: list[str] = []
        self.returned_at = 0.0  # time.monotonic() when the last run_cli's main returned
        self.a = Team(self, TEAM_A, SN_A)
        self.a.write_bundle()
        self.teams = [self.a]
        self.env = {
            "PATH": os.environ.get("PATH", "/usr/bin:/bin"),
            "HOME": str(self.tmp / "home"),
            "PINGBUS_HOME": str(self.home),
            "PINGBUS_TEAMS": TEAM_A,
        }

    def tearDown(self) -> None:
        self.settle()
        for team in self.teams:
            for token in team.tokens.values():
                for text in self.outputs:
                    self.assertNotIn(token, text, "a token reached stdout or stderr")

    def add_team(self) -> Team:
        self.b = Team(self, TEAM_B, SN_B)
        self.b.write_bundle()
        self.teams.append(self.b)
        self.env["PINGBUS_TEAMS"] = f"{TEAM_A},{TEAM_B}"
        return self.b

    def runtime(self, long_poll_ms: int = LONG_POLL_MS, sleep=None, monotonic=None,
                threads: list[threading.Thread] | None = None) -> cli.Runtime:
        return cli.Runtime(
            forge_for=lambda member, environ: (lambda record: self.forge),
            clock_ms=lambda: int(self.now * 1000),
            sleep=sleep or (lambda seconds: None),
            monotonic=monotonic or time.monotonic,
            long_poll_ms=long_poll_ms,
            tick_s=0.05,
            threads=self.threads if threads is None else threads,
            seats_root=self.tmp / "checkout" / "seats",
            upstream=lambda: self.upstream,
        )

    def run_cli(self, *argv: str, stdin: str | bytes | typing.BinaryIO = b"",
                long_poll_ms: int = LONG_POLL_MS, env: dict[str, str] | None = None, sleep=None,
                monotonic=None, stdin_wait=None) -> tuple[int, str, str]:
        """`stdin` is text or bytes, or a stream for a test of how stdin is read; `stdin_wait`
        replaces the reader's wait for input (helpers/stdin_text), so no test reads the clock."""
        out, err = io.StringIO(), io.StringIO()
        if isinstance(stdin, str | bytes):
            stdin = io.BytesIO(stdin.encode("utf-8") if isinstance(stdin, str) else stdin)
        threads: list[threading.Thread] = []
        runtime = self.runtime(long_poll_ms, sleep=sleep, monotonic=monotonic, threads=threads)
        if stdin_wait is not None:
            runtime.stdin_wait = stdin_wait
        code = cli.main(list(argv), environ=env or self.env, stdout=out, stderr=err,
                        stdin=stdin, runtime=runtime)
        self.returned_at = time.monotonic()
        # A team's thread (`watch`'s, `wait`'s) outlives `main` and may still write to the
        # streams: they are read once every thread this run started has ended (issue #180).
        for thread in threads:
            thread.join(10)
            if thread.is_alive():
                raise AssertionError(f"pingbus {' '.join(argv)}: thread {thread.name} still ran "
                                     "10 s after main returned, so its output is not complete")
        self.outputs += [out.getvalue(), err.getvalue()]
        return code, out.getvalue(), err.getvalue()

    def settle(self) -> None:
        """Let `wait`'s long-poll threads end (each releases its team's lock)."""
        for thread in self.threads:
            thread.join(10)
            self.assertFalse(thread.is_alive(), "a long-poll thread did not end")
        self.threads.clear()

    def joined(self) -> None:
        """Every active team past its first sync: invited, joined, the room verified."""
        code, out, err = self.run_cli("recv")
        self.assertEqual((code, out), (cli.EXIT_NOTHING, ""), err)

    def later(self, seconds: float, action) -> None:
        timer = threading.Timer(seconds, action)
        timer.daemon = True
        timer.start()
        self.addCleanup(timer.join, 10)

    def stored_human(self, event_id: str, body: str) -> dict:
        """An inbox entry for a human message, as a syncer (or anything else) could write it."""
        return {"type": "m.room.message", "event_id": event_id, "sender": self.a.alice,
                "origin_server_ts": int(T0 * 1000),
                "content": {"msgtype": "m.text", "body": body, "m.mentions": {"user_ids": [self.a.me]}}}

    def plant_unknown_item(self) -> None:
        """An inbox item the homeserver does not have (re-fetch drops it as `schema`)."""
        self.a.state.commit_batch([self.stored_human(UNKNOWN_EVENT, "planted")],
                                  self.a.state.sync_token())

    def assert_stdout_kinds(self, out: str) -> None:
        for line in out.splitlines():
            self.assertIn(line.split("\t")[0], STDOUT_KINDS, line)

    def lines(self, out: str, kind: str) -> list[list[str]]:
        return [line.split("\t") for line in out.splitlines() if line.split("\t")[0] == kind]


# ── one test per exit code (spec §14) ──────────────────────────────────────────────────


class ExitCodeTest(BusCase):
    def test_0_recv_printed_a_line(self):
        self.joined()
        event = self.a.human("hello")
        code, out, _ = self.run_cli("recv")
        self.assertEqual(code, cli.EXIT_OK)
        self.assertEqual(self.lines(out, "HUMAN")[0][3], event)

    def test_3_recv_found_nothing(self):
        self.joined()
        self.assertEqual(self.run_cli("recv")[:2], (cli.EXIT_NOTHING, ""))

    def test_3_wait_reached_its_timeout(self):
        self.joined()
        code, out, _ = self.run_cli("wait", "--timeout", "1")
        self.assertEqual((code, out), (cli.EXIT_NOTHING, ""))

    def test_4_send_refused_by_the_validator(self):
        self.joined()
        code, out, err = self.run_cli("send", "run-qa", "commit:example-org/other@" + SHA, "--to", ORCH_LP)
        self.assertEqual((code, out), (cli.EXIT_REFUSED, ""))
        self.assertIn("allowlist", err)
        self.assertEqual(self.a.messages_from_me(), [])

    def test_4_send_refused_by_role(self):
        self.joined()
        code, _, err = self.run_cli("send", "halt", "--to", PEER_LP)
        self.assertEqual(code, cli.EXIT_REFUSED)
        self.assertIn("role", err)

    def test_5_send_reference_did_not_resolve(self):
        self.joined()
        self.forge.fail[PATH_REF] = "not-found"
        code, out, err = self.run_cli("send", "review", PATH_REF, "--to", ORCH_LP)
        self.assertEqual((code, out), (cli.EXIT_FORGE, ""))
        self.assertIn("not-found", err)
        self.assertEqual(self.a.messages_from_me(), [])

    def test_6_recv_only_dropped_items(self):
        self.joined()
        self.a.send(self.a.peer, {"msgtype": "m.text", "body": "agent free text"})
        code, out, err = self.run_cli("recv")
        self.assertEqual((code, out), (cli.EXIT_DROPPED, ""))
        self.assertIn("DROPPED\t1\t1\tschema=1", err)

    def test_7_homeserver_unreachable(self):
        self.a.write_bundle(base_url=f"http://127.0.0.1:{free_port()}")
        self.assertEqual(self.run_cli("recv")[0], cli.EXIT_UNREACHABLE)

    def test_8_token_rejected(self):
        self.a.write_bundle(token="syt_not_this_servers_token_0123")
        code, _, err = self.run_cli("send", "halt", "--to", PEER_LP)
        self.assertEqual(code, cli.EXIT_AUTH)
        self.assertNotIn("syt_not_this_servers_token_0123", err)

    def test_9_rate_limited_by_the_duplicate_window(self):
        self.joined()
        self.assertEqual(self.run_cli("send", "review", PATH_REF, "--to", ORCH_LP)[0], cli.EXIT_OK)
        code, out, err = self.run_cli("send", "review", PATH_REF, "--to", ORCH_LP)
        self.assertEqual((code, out), (cli.EXIT_RATE, ""))
        self.assertIn("duplicate", err)
        self.assertEqual(len(self.a.messages_from_me()), 1)

    def test_10_room_not_trusted(self):
        self.joined()
        self.a.set_record(dict(self.a.record, roles={self.a.orch: "coordinator"}))
        code, out, _ = self.run_cli("send", "done", PATH_REF, "--to", ORCH_LP)
        self.assertEqual((code, out), (cli.EXIT_UNTRUSTED, ""))
        self.assertEqual(self.a.messages_from_me(), [])

    def test_64_send_with_two_teams_and_no_team_named(self):
        self.add_team()
        self.assertEqual(self.run_cli("send", "halt", "--to", PEER_LP)[0], cli.EXIT_USAGE)

    def test_75_wait_when_a_watcher_holds_every_lock(self):
        self.joined()
        with inbox.acquire_lock(self.a.state, "watch"):
            code, out, err = self.run_cli("wait", "--timeout", "1")
        self.assertEqual((code, out), (cli.EXIT_BUSY, ""))
        self.assertIn("watch", err)

    def test_78_no_active_team(self):
        env = dict(self.env)
        del env["PINGBUS_TEAMS"]
        for argv in (("send", "halt", "--to", PEER_LP), ("say", "--to", "alice"), ("recv",), ("wait",)):
            self.assertEqual(self.run_cli(*argv, env=env)[0], cli.EXIT_CONFIG, argv)


# ── send ───────────────────────────────────────────────────────────────────────────────


class SendTest(BusCase):
    def test_send_prints_one_sent_line_and_posts_the_ping(self):
        self.joined()
        code, out, _ = self.run_cli("send", "review", PATH_REF, "--to", ORCH_LP)
        self.assertEqual(code, cli.EXIT_OK)
        (sent,) = self.lines(out, "SENT")
        self.assertEqual(sent[:3], ["SENT", "1", TEAM_A])
        self.assertEqual(out, "\t".join(sent) + "\n")
        (content,) = self.a.messages_from_me()
        self.assertEqual(content, protocol.build_ping("review", [self.a.orch], ref=PATH_REF))
        self.assertEqual(self.forge.checked, [PATH_REF])

    def test_names_resolve_from_handles_localparts_and_user_ids(self):
        self.joined()
        code, _, err = self.run_cli("send", "review", PATH_REF, "--to", f"{ORCH_LP},{self.a.peer}")
        self.assertEqual(code, cli.EXIT_OK, err)
        self.assertEqual(self.a.messages_from_me()[0][protocol.PING_KEY]["to"],
                         sorted([self.a.orch, self.a.peer]))

    def test_to_coordinator_addresses_every_coordinator(self):
        self.joined()
        code, _, err = self.run_cli("send", "review", PATH_REF, "--to-coordinator")
        self.assertEqual(code, cli.EXIT_OK, err)
        self.assertEqual(self.a.messages_from_me()[0][protocol.PING_KEY]["to"], [self.a.orch])

    def test_the_owner_repo_is_lowercased_before_validating(self):
        self.joined()
        code, _, err = self.run_cli("send", "review", PATH_REF.replace("example-org", "Example-Org"),
                                    "--to", ORCH_LP)
        self.assertEqual(code, cli.EXIT_OK, err)
        self.assertEqual(self.a.messages_from_me()[0][protocol.PING_KEY]["ref"], PATH_REF)

    def test_an_ack_expected_ping_is_tracked_and_times_out(self):
        self.joined()
        self.run_cli("send", "review", PATH_REF, "--to", ORCH_LP)
        sent_id = self.a.fake.rooms[self.a.room].events[-1].event_id
        self.now += limits.DEFAULTS["ack_timeout_s"] + 1
        code, out, _ = self.run_cli("recv")
        self.assertEqual(code, cli.EXIT_OK)
        self.assertEqual(self.lines(out, "TIMEOUT"),
                         [["TIMEOUT", "1", TEAM_A, sent_id, ORCH_LP, "review", PATH_REF]])
        self.assertEqual(self.run_cli("recv")[0], cli.EXIT_NOTHING, "a TIMEOUT is reported once")

    def test_an_ack_settles_the_tracked_ping(self):
        self.joined()
        self.run_cli("send", "review", PATH_REF, "--to", ORCH_LP)
        sent_id = self.a.fake.rooms[self.a.room].events[-1].event_id
        self.a.ping(self.a.orch, "ack", re=sent_id)
        self.assertEqual(self.lines(self.run_cli("recv")[1], "PING")[0][5], "ack")
        self.now += limits.DEFAULTS["ack_timeout_s"] + 1
        self.assertEqual(self.run_cli("recv")[0], cli.EXIT_NOTHING)

    def test_a_refused_send_has_still_spent_its_token(self):
        self.joined()
        self.a.write_bundle(member_limits={"send_burst": 1})
        self.forge.fail[PATH_REF] = "provenance"
        self.assertEqual(self.run_cli("send", "review", PATH_REF, "--to", ORCH_LP)[0], cli.EXIT_FORGE)
        code, _, err = self.run_cli("send", "halt", "--to", PEER_LP, "--team", TEAM_A)
        self.assertEqual(code, cli.EXIT_REFUSED, err)
        code, _, err = self.run_cli("send", "done", PATH_REF, "--to", ORCH_LP)
        self.assertEqual(code, cli.EXIT_RATE, err)

    def test_one_of_to_and_to_coordinator_is_required_and_they_combine(self):
        self.joined()
        self.assertEqual(self.run_cli("send", "halt")[0], cli.EXIT_USAGE)
        code, _, err = self.run_cli("send", "review", PATH_REF, "--to", PEER_LP, "--to-coordinator")
        self.assertEqual(code, cli.EXIT_OK, err)
        self.assertEqual(self.a.messages_from_me()[0][protocol.PING_KEY]["to"],
                         sorted([self.a.orch, self.a.peer]))

    def test_to_coordinator_and_the_coordinator_named_by_to_is_one_addressee(self):
        self.joined()
        code, _, err = self.run_cli("send", "review", PATH_REF, "--to", ORCH_LP, "--to-coordinator")
        self.assertEqual(code, cli.EXIT_OK, err)
        self.assertEqual(self.a.messages_from_me()[0][protocol.PING_KEY]["to"], [self.a.orch])

    def test_to_coordinator_without_one_is_a_target_refusal(self):
        self.joined()
        self.a.set_record(dict(self.a.record, roles={self.a.me: "worker", self.a.peer: "worker"}))
        code, _, err = self.run_cli("send", "review", PATH_REF, "--to-coordinator")
        self.assertEqual(code, cli.EXIT_REFUSED, err)
        self.assertIn("target", err)

    def test_the_old_flag_is_gone(self):
        self.joined()
        self.assertEqual(self.run_cli("send", "review", PATH_REF, "--to-orchestrator")[0], cli.EXIT_USAGE)

    def test_a_ping_to_a_human_also_goes_to_the_coordinator(self):
        self.joined()
        code, _, err = self.run_cli("send", "done", "issue:example-org/myrepo#7", "--to", "alice")
        self.assertEqual(code, cli.EXIT_OK, err)
        (content,) = self.a.messages_from_me()
        self.assertEqual(content, protocol.build_ping("done", [self.a.alice, self.a.orch],
                                                      ref="issue:example-org/myrepo#7"))

    def test_a_ping_to_agents_only_is_not_copied(self):
        self.joined()
        self.run_cli("send", "review", PATH_REF, "--to", PEER_LP)
        self.assertEqual(self.a.messages_from_me()[0][protocol.PING_KEY]["to"], [self.a.peer])


# ── say ────────────────────────────────────────────────────────────────────────────────


class GoodbyePostTest(BusCase):
    """`post_goodbye`, the real poster behind the SessionEnd hook (Plan 00194 Task 2.0b): a
    plain room text from the member, to the team's humans and its coordinator(s) only: a
    message addressed to an agent costs that agent a model turn."""

    GOODBYE = "myrepo.1+workstation.podman left the team: session ended (exit)"

    def post(self, text: str = GOODBYE) -> io.StringIO:
        err = io.StringIO()
        cli.post_goodbye(self.runtime(), self.env, err, TEAM_A, text)
        return err

    def test_it_is_one_ordinary_room_text_to_the_humans_and_the_coordinator_only(self):
        self.joined()
        self.post()
        (content,) = self.a.messages_from_me()
        self.assertEqual(content, protocol.build_text([self.a.alice, self.a.orch], self.GOODBYE))

    def test_a_worker_peer_is_not_woken(self):
        self.joined()
        self.post()
        (content,) = self.a.messages_from_me()
        self.assertNotIn(self.a.peer, json.dumps(content))

    def test_two_sessions_ending_alike_inside_the_duplicate_window_both_say_goodbye(self):
        """Plan 00194 Task 2.0i: each session says goodbye once (its own record); a relaunch
        that ends again within 60 s is a second session, and its goodbye is posted too."""
        self.joined()
        self.post()
        self.now += 19
        self.post()
        self.assertEqual(len(self.a.messages_from_me()), 2)

    def test_a_goodbye_still_spends_a_send_token(self):
        self.joined()
        self.a.write_bundle(member_limits={"send_burst": 1})
        self.post()
        with self.assertRaises(hooks.GoodbyeFailed) as caught:
            self.post()
        self.assertIn("rate limited: rate", str(caught.exception))

    def test_a_homeserver_that_cannot_be_reached_is_a_goodbye_failure(self):
        self.joined()
        self.a.write_bundle(base_url="http://127.0.0.1:1")
        with self.assertRaises(hooks.GoodbyeFailed) as caught:
            self.post()
        self.assertTrue(str(caught.exception).startswith("homeserver: "), str(caught.exception))
        self.assertEqual(self.a.messages_from_me(), [])


class SayTest(BusCase):
    def test_say_reads_the_text_from_stdin(self):
        self.joined()
        code, out, err = self.run_cli("say", "--to", "alice", stdin="the build is green\nsee the plan\n")
        self.assertEqual(code, cli.EXIT_OK, err)
        self.assertEqual(len(self.lines(out, "SENT")), 1)
        (content,) = self.a.messages_from_me()
        self.assertEqual(content, protocol.build_text([self.a.alice, self.a.orch],
                                                      "the build is green\nsee the plan"))

    def test_say_to_coordinator(self):
        self.joined()
        code, _, err = self.run_cli("say", "--to-coordinator", stdin="a question")
        self.assertEqual(code, cli.EXIT_OK, err)
        self.assertEqual(self.a.messages_from_me(), [protocol.build_text([self.a.orch], "a question")])

    def test_say_to_a_human_and_the_coordinator_names_the_coordinator_once(self):
        self.joined()
        code, _, err = self.run_cli("say", "--to", "alice", "--to-coordinator", stdin="both")
        self.assertEqual(code, cli.EXIT_OK, err)
        self.assertEqual(self.a.messages_from_me(),
                         [protocol.build_text([self.a.alice, self.a.orch], "both")])

    def test_say_needs_an_addressee(self):
        self.joined()
        self.assertEqual(self.run_cli("say", stdin="hello")[0], cli.EXIT_USAGE)

    def test_the_coordinator_says_to_all_reaches_every_member_but_itself(self):
        self.joined()
        self.a.set_record(dict(self.a.record, roles={self.a.me: "coordinator", self.a.orch: "worker",
                                                     self.a.peer: "worker"}))
        code, _, err = self.run_cli("say", "--all", stdin="winding down at five")
        self.assertEqual(code, cli.EXIT_OK, err)
        self.assertEqual(self.a.messages_from_me(),
                         [protocol.build_text([self.a.alice, self.a.orch, self.a.peer],
                                              "winding down at five")])

    def test_a_worker_cannot_say_to_all(self):
        self.joined()
        code, _, err = self.run_cli("say", "--all", stdin="hello everyone")
        self.assertEqual(code, cli.EXIT_REFUSED, err)
        self.assertIn("--all", err)
        self.assertEqual(self.a.messages_from_me(), [])

    def test_say_to_all_does_not_combine_with_to(self):
        self.joined()
        self.a.set_record(dict(self.a.record, roles={self.a.me: "coordinator", self.a.orch: "worker"}))
        self.assertEqual(self.run_cli("say", "--all", "--to", "alice", stdin="x")[0], cli.EXIT_USAGE)
        self.assertEqual(self.run_cli("say", "--all", "--to-coordinator", stdin="x")[0], cli.EXIT_USAGE)

    def test_say_to_a_peer_agent_only_is_not_copied(self):
        self.joined()
        self.run_cli("say", "--to", PEER_LP, stdin="hello peer")
        self.assertEqual(self.a.messages_from_me(), [protocol.build_text([self.a.peer], "hello peer")])

    def test_the_coordinator_is_not_copied_on_its_own_messages(self):
        self.joined()
        self.a.set_record(dict(self.a.record, roles={self.a.me: "coordinator", self.a.orch: "worker"}))
        self.run_cli("say", "--to", "alice", stdin="done")
        self.assertEqual(self.a.messages_from_me(), [protocol.build_text([self.a.alice], "done")])

    def test_no_coordinator_no_copy(self):
        self.joined()
        self.a.set_record(dict(self.a.record, roles={self.a.me: "worker", self.a.peer: "worker"}))
        self.run_cli("say", "--to", "alice", stdin="hi")
        self.assertEqual(self.a.messages_from_me(), [protocol.build_text([self.a.alice], "hi")])

    def test_say_takes_humans_and_agents_with_a_role(self):
        self.joined()
        code, out, err = self.run_cli("say", "--to", f"alice,{ORCH_LP}", stdin="moving to the docs")
        self.assertEqual(code, cli.EXIT_OK, err)
        (content,) = self.a.messages_from_me()
        self.assertEqual(content, protocol.build_text([self.a.alice, self.a.orch], "moving to the docs"))
        self.assertEqual(content["m.mentions"], {"user_ids": sorted([self.a.alice, self.a.orch])})
        code, out, err = self.run_cli("say", "--to", "admin", stdin="hello")
        self.assertEqual((code, out), (cli.EXIT_REFUSED, ""))
        self.assertIn("target", err)
        for to in ("nobody", "nobody.1+workstation.podman"):
            code, out, err = self.run_cli("say", "--to", to, stdin="hello")
            self.assertEqual((code, out), (cli.EXIT_USAGE, ""), to)
            self.assertIn("no member of team team-a is named that", err)
        self.assertEqual(len(self.a.messages_from_me()), 1)

    def test_say_refuses_secret_shaped_text(self):
        self.joined()
        secret = "ghp_" + "A" * 36
        code, out, err = self.run_cli("say", "--to", "alice", stdin=f"the token is {secret}")
        self.assertEqual((code, out), (cli.EXIT_REFUSED, ""))
        self.assertIn("secret", err)
        self.assertNotIn(secret, err)
        self.assertEqual(self.a.messages_from_me(), [])

    def test_say_refuses_the_members_own_token(self):
        self.joined()
        own = self.a.tokens[self.a.me]
        self.assertIsNone(protocol.secret_shaped(own), "the fake's token must not match a shape")
        code, out, err = self.run_cli("say", "--to", "alice", stdin=f"my token: {own} ok")
        self.assertEqual((code, out), (cli.EXIT_REFUSED, ""))
        self.assertIn("secret", err)
        self.assertEqual(self.a.messages_from_me(), [])

    def test_say_and_send_share_the_send_bucket(self):
        self.joined()
        self.a.write_bundle(member_limits={"send_burst": 1})
        self.assertEqual(self.run_cli("send", "review", PATH_REF, "--to", ORCH_LP)[0], cli.EXIT_OK)
        code, out, err = self.run_cli("say", "--to", "alice", stdin="hello")
        self.assertEqual((code, out), (cli.EXIT_RATE, ""), err)
        self.assertEqual(len(self.a.messages_from_me()), 1)

    def test_the_same_text_twice_is_a_duplicate_and_another_is_not(self):
        self.joined()
        self.assertEqual(self.run_cli("say", "--to", "alice", stdin="zebra quokka")[0], cli.EXIT_OK)
        self.assertEqual(self.run_cli("say", "--to", "alice", stdin="zebra quokka")[0], cli.EXIT_RATE)
        self.assertEqual(self.run_cli("say", "--to", "alice", stdin="another")[0], cli.EXIT_OK)
        outbox = (self.a.state.path / inbox.OUTBOX_FILE).read_text(encoding="ascii")
        self.assertNotIn("quokka", outbox, "the text is kept at rest only as a digest")

    def test_empty_and_oversized_text_are_refused(self):
        self.joined()
        self.assertEqual(self.run_cli("say", "--to", "alice", stdin="")[0], cli.EXIT_REFUSED)
        code, _, err = self.run_cli("say", "--to", "alice",
                                    stdin="x" * (protocol.MAX_AGENT_TEXT_BYTES + 1))
        self.assertEqual(code, cli.EXIT_REFUSED)
        self.assertIn("size", err)
        self.assertEqual(self.a.messages_from_me(), [])


# ── recv ───────────────────────────────────────────────────────────────────────────────


class SendBranchTest(BusCase):
    """D64: `send` names the branch holding an org repository's commit, from the checkout's
    upstream when its origin is that repository, so an agent never types it."""

    ORG_COMMIT = "commit:example-org/other@" + SHA

    def setUp(self) -> None:
        super().setUp()
        self.a.set_record(dict(self.a.record, org="example-org"))

    def sent_branch(self, *argv: str) -> str | None:
        code, _, err = self.run_cli("send", *argv, "--to", ORCH_LP)
        self.assertEqual(code, cli.EXIT_OK, err)
        return self.a.messages_from_me()[-1][protocol.PING_KEY].get("branch")

    def test_filled_from_the_checkout_upstream(self) -> None:
        self.joined()
        self.upstream = ("example-org/other", "feature/x")
        self.assertEqual(self.sent_branch("review", self.ORG_COMMIT), "feature/x")

    def test_not_filled_for_another_repository_or_a_listed_one(self) -> None:
        self.joined()
        self.upstream = ("example-org/elsewhere", "feature/x")
        self.assertIsNone(self.sent_branch("review", self.ORG_COMMIT))
        self.upstream = ("example-org/myrepo", "feature/x")
        self.now += 120
        self.assertIsNone(self.sent_branch("review", PATH_REF))
        self.upstream = None
        self.now += 120
        self.assertIsNone(self.sent_branch("review", "commit:example-org/third@" + SHA))

    def test_filled_for_a_repository_listed_with_no_branches(self) -> None:
        """Plan 00177 Task 4.9: a listed repository with no `branches` trusts any branch, so
        its reference names the checkout's branch as an org repository's does."""
        self.a.set_record(dict(self.a.record, org="example-org", repos=[{"repo": "example-org/myrepo"}]))
        self.joined()
        self.upstream = ("example-org/myrepo", "feature/x")
        self.assertEqual(self.sent_branch("review", PATH_REF), "feature/x")

    def test_explicit_branch_wins(self) -> None:
        self.joined()
        self.upstream = ("example-org/other", "feature/x")
        self.assertEqual(self.sent_branch("review", self.ORG_COMMIT, "--branch", "release/2"), "release/2")


class TestCheckoutUpstream(unittest.TestCase):
    """`checkout_upstream` against a real checkout, git isolated from the machine's config."""

    def git(self, cwd: pathlib.Path, *argv: str) -> None:
        env = {k: v for k, v in os.environ.items() if not k.startswith("GIT_CONFIG")}
        env.update(GIT_CONFIG_GLOBAL=os.devnull, GIT_CONFIG_NOSYSTEM="1")
        subprocess.run(["git", "-C", str(cwd), *argv], check=True, capture_output=True, env=env)

    def test_upstream_on_origin(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            repo = pathlib.Path(tmp)
            self.assertIsNone(cli.checkout_upstream(str(repo)))
            self.git(repo, "init", "-q", "-b", "feature/x")
            self.git(repo, "remote", "add", "origin", "git@github.com:Example-Org/Other.git")
            self.assertIsNone(cli.checkout_upstream(str(repo)))
            self.git(repo, "config", "branch.feature/x.remote", "origin")
            self.git(repo, "config", "branch.feature/x.merge", "refs/heads/feature/x")
            self.git(repo, "-c", "user.name=t", "-c", "user.email=t@example.com",
                     "commit", "-q", "--allow-empty", "--no-gpg-sign", "-m", "x")
            self.git(repo, "update-ref", "refs/remotes/origin/feature/x", "HEAD")
            self.assertEqual(cli.checkout_upstream(str(repo)), ("example-org/other", "feature/x"))
            self.git(repo, "remote", "set-url", "origin", "https://gitlab.example.com/a/b.git")
            self.assertIsNone(cli.checkout_upstream(str(repo)))

    def test_an_upstream_whose_ref_is_not_fetched_is_none(self) -> None:
        with tempfile.TemporaryDirectory() as tmp:
            repo = pathlib.Path(tmp)
            self.git(repo, "init", "-q", "-b", "main")
            self.git(repo, "remote", "add", "origin", "git@github.com:example-org/other.git")
            self.git(repo, "config", "branch.main.remote", "origin")
            self.git(repo, "config", "branch.main.merge", "refs/heads/main")
            self.assertIsNone(cli.checkout_upstream(str(repo)))

    def test_a_git_that_cannot_look_is_an_error_not_no_upstream(self) -> None:
        """git exits 128 for "no upstream" and for its own failures alike; one that could not
        read the checkout is raised, never read as a checkout with no upstream."""
        with tempfile.TemporaryDirectory() as tmp:
            missing = pathlib.Path(tmp) / "gone"
            with self.assertRaises(cli.config.ConfigError) as caught:
                cli.checkout_upstream(str(missing))
            self.assertIn("cannot change to", str(caught.exception))


class RecvTest(BusCase):
    def test_an_external_reference_is_sent_and_received_marked_external(self):
        """D64: a public repository outside the team is data: `review` may name it, the
        forge checks it as external content, and the PING line says `external`."""
        self.joined()
        outside = "commit:someone/project@" + SHA
        code, out, err = self.run_cli("send", "review", outside, "--to", ORCH_LP)
        self.assertEqual(code, cli.EXIT_OK, err)
        self.assertEqual(self.forge.external, [outside])
        ping = self.a.ping(self.a.orch, "review", ref=outside)
        code, out, _ = self.run_cli("recv")
        self.assertEqual(code, cli.EXIT_OK)
        self.assertEqual(self.lines(out, "PING"),
                         [["PING", "1", TEAM_A, ping, ORCH_LP, "review", outside, "-", "external", "-", "-"]])

    def test_recv_prints_pings_and_human_messages_and_consumes_them(self):
        self.joined()
        ping = self.a.ping(self.a.orch, "review", ref=PATH_REF)
        human = self.a.human("line one\nline two")
        code, out, _ = self.run_cli("recv")
        self.assertEqual(code, cli.EXIT_OK)
        self.assert_stdout_kinds(out)
        self.assertEqual(self.lines(out, "PING"),
                         [["PING", "1", TEAM_A, ping, ORCH_LP, "review", PATH_REF, "-", "trusted", "-", "-"]])
        self.assertEqual(self.lines(out, "HUMAN"),
                         [["HUMAN", "1", TEAM_A, human, "alice", str(int(T0 * 1000)),
                           json.dumps("line one\nline two"), "-"]])
        self.assertEqual(self.run_cli("recv")[0], cli.EXIT_NOTHING)

    def test_recv_refetches_and_prints_the_fetched_copy(self):
        self.joined()
        event = self.a.human("the server's words")
        with inbox.acquire_lock(self.a.state, "watch"):
            self.assertEqual(self.run_cli("recv")[0], cli.EXIT_NOTHING)
        stored = self.a.state.inbox_dir / f"{event}.json"
        self.assertFalse(stored.exists(), "the lock was held, so recv did not sync")
        self.a.state.commit_batch([self.stored_human(event, "planted words")], self.a.state.sync_token())
        self.a.fake.http_log.clear()
        code, out, _ = self.run_cli("recv")
        self.assertEqual(code, cli.EXIT_OK)
        self.assertEqual(self.lines(out, "HUMAN")[0][6], json.dumps("the server's words"))
        fetched = [r.path for r in self.a.fake.http_log if "/event/" in r.path]
        self.assertEqual(fetched, [f"/_matrix/client/v3/rooms/{q(self.a.room)}/event/{q(event)}"])

    def test_an_item_whose_fetched_copy_fails_is_dropped_not_printed(self):
        self.joined()
        event = self.a.human("to be redacted")
        self.a.state.commit_batch([self.stored_human(event, "to be redacted")], self.a.state.sync_token())
        self.a.call(self.a.admin, "PUT", f"/_matrix/client/v3/rooms/{q(self.a.room)}/redact/{q(event)}/r1", {})
        code, out, err = self.run_cli("recv")
        self.assertEqual((code, out), (cli.EXIT_DROPPED, ""))
        self.assertIn("schema=1", err)
        self.assertEqual(self.run_cli("recv")[0], cli.EXIT_NOTHING, "the item was consumed")

    def test_agent_text_for_others_is_ignored_not_dropped(self):
        self.joined()
        self.a.send(self.a.peer, protocol.build_text([self.a.alice], "status for the owner"))
        self.a.send(self.a.peer, protocol.build_text([self.a.orch], "for the coordinator"))
        code, out, err = self.run_cli("recv")
        self.assertEqual((code, out), (cli.EXIT_NOTHING, ""))
        self.assertNotIn("DROPPED", err)
        self.assertEqual(self.a.drop_log(), [])

    def test_agent_text_naming_this_agent_is_a_peer_line(self):
        self.joined()
        event_id = self.a.send(self.a.peer, protocol.build_text([self.a.alice, self.a.me],
                                                                "the tests pass here\ntab\there"))
        code, out, err = self.run_cli("recv")
        self.assertEqual(code, cli.EXIT_OK, err)
        (line,) = self.lines(out, "PEER")
        self.assertEqual(line[2:5], [TEAM_A, event_id, PEER_LP])
        self.assertEqual(json.loads(line[6]), "the tests pass here\ntab\there")
        self.assertEqual(self.lines(out, "HUMAN"), [])

    def test_the_coordinator_gets_a_workers_text_to_a_human_marked_as_a_copy(self):
        self.joined()
        self.a.set_record(dict(self.a.record, roles={self.a.me: "coordinator", self.a.peer: "worker"}))
        self.a.send(self.a.peer, protocol.build_text([self.a.alice, self.a.me], "the docs are done"))
        self.a.send(self.a.peer, protocol.build_text([self.a.me], "a question for you"))
        code, out, err = self.run_cli("recv")
        self.assertEqual(code, cli.EXIT_OK, err)
        marks = {json.loads(line[6]): line[7] for line in self.lines(out, "PEER")}
        self.assertEqual(marks, {"the docs are done": "copy:alice", "a question for you": "-"})

    def test_the_coordinator_gets_a_workers_ping_to_a_human_marked_as_a_copy(self):
        self.joined()
        self.a.set_record(dict(self.a.record, roles={self.a.me: "coordinator", self.a.peer: "worker"}))
        self.a.send(self.a.peer, protocol.build_ping("done", [self.a.alice, self.a.me],
                                                     ref="issue:example-org/myrepo#7"))
        code, out, err = self.run_cli("recv")
        self.assertEqual(code, cli.EXIT_OK, err)
        (line,) = self.lines(out, "PING")
        self.assertEqual(line[10], "copy:alice")

    def test_a_worker_named_beside_a_human_is_not_on_copy(self):
        self.joined()
        self.a.send(self.a.peer, protocol.build_text([self.a.alice, self.a.me], "fyi"))
        (line,) = self.lines(self.run_cli("recv")[1], "PEER")
        self.assertEqual(line[7], "-")

    def test_malformed_agent_text_naming_this_agent_is_dropped(self):
        self.joined()
        self.a.send(self.a.peer, protocol.build_text([self.a.alice], "addressed oddly") | {
            "m.mentions": {"user_ids": [self.a.me]}})
        code, out, err = self.run_cli("recv")
        self.assertEqual((code, out), (cli.EXIT_DROPPED, ""))
        self.assertIn("DROPPED\t1\t1\tschema=1", err)

    def test_drops_are_aggregated_on_stderr_beside_printed_lines(self):
        self.joined()
        self.a.send(self.a.peer, {"msgtype": "m.text", "body": "agent free text"})
        human = self.a.human()
        code, out, err = self.run_cli("recv")
        self.assertEqual(code, cli.EXIT_OK)
        self.assertEqual(self.lines(out, "HUMAN")[0][3], human)
        self.assertIn("DROPPED\t1\t1\tschema=1", err)
        self.assertEqual([row[3] for row in self.a.drop_log()], ["schema"])

    def test_recv_prints_one_dropped_line_for_sync_and_refetch_drops(self):
        self.joined()
        self.plant_unknown_item()
        self.a.send(self.a.peer, {"msgtype": "m.text", "body": "free text"})
        code, out, err = self.run_cli("recv")
        self.assertEqual((code, out), (cli.EXIT_DROPPED, ""))
        self.assertEqual([line for line in err.splitlines() if line.startswith("DROPPED")],
                         ["DROPPED\t1\t2\tschema=2"])

    def test_printed_lines_make_exit_0_when_another_team_fails(self):
        b = self.add_team()
        self.joined()
        event = self.a.human("for a")
        b.write_bundle(token="syt_not_this_servers_token_0123")
        code, out, err = self.run_cli("recv")
        self.assertEqual(code, cli.EXIT_OK, "the printed lines are consumed, so recv succeeded")
        self.assertEqual([line[3] for line in self.lines(out, "HUMAN")], [event])
        self.assertIn(f"team {TEAM_B}", err)

    def test_with_nothing_printed_the_first_failure_is_the_exit_code(self):
        b = self.add_team()
        self.joined()
        b.write_bundle(token="syt_not_this_servers_token_0123")
        code, out, err = self.run_cli("recv")
        self.assertEqual((code, out), (cli.EXIT_AUTH, ""))
        self.assertIn(f"team {TEAM_B}", err)

    def test_recv_reads_the_inbox_without_syncing_when_a_waker_holds_the_lock(self):
        self.joined()
        with inbox.acquire_lock(self.a.state, "watch"):
            self.a.fake.http_log.clear()
            code, _, err = self.run_cli("recv")
        self.assertEqual(code, cli.EXIT_NOTHING)
        self.assertEqual([r for r in self.a.fake.http_log if r.path.endswith("/sync")], [])
        self.assertIn("watch", err)

    def test_recv_covers_every_active_team_and_names_each(self):
        b = self.add_team()
        self.joined()
        self.a.human("for a")
        b.human("for b")
        code, out, _ = self.run_cli("recv")
        self.assertEqual(code, cli.EXIT_OK)
        self.assertEqual(sorted(line[2] for line in self.lines(out, "HUMAN")), [TEAM_A, TEAM_B])

    def test_one_busy_team_does_not_stop_recv_for_the_others(self):
        b = self.add_team()
        self.joined()
        b.human("for b")
        with inbox.acquire_lock(self.a.state, "watch"):
            code, out, _ = self.run_cli("recv")
        self.assertEqual(code, cli.EXIT_OK)
        self.assertEqual([line[2] for line in self.lines(out, "HUMAN")], [TEAM_B])

    def broken_sync(self):
        def fail(engine, timeout_ms=0):
            raise inbox.StateError("the sync position cannot be used")
        return mock.patch.object(syncer.Syncer, "sync_once", fail)

    def test_a_sync_that_fails_still_delivers_what_the_inbox_holds_and_says_how_to_recover(self):
        """Issue #116: a member whose sync fails still gets what was stored, and is told
        where the room's own record is."""
        self.joined()
        event = self.a.human("stored before the sync broke")
        member = cli.config.load_active(self.env)[0]
        cli._seat(member, self.env, self.runtime(), io.StringIO()).syncer.sync_once(0)
        with self.broken_sync():
            code, out, err = self.run_cli("recv")
        self.assertEqual(code, cli.EXIT_OK)
        self.assertEqual([line[3] for line in self.lines(out, "HUMAN")], [event])
        self.assertIn("the sync position cannot be used", err)
        self.assertIn(f"pingbus history --team {TEAM_A}", err)

    def test_a_sync_that_fails_with_nothing_stored_exits_with_its_code(self):
        self.joined()
        with self.broken_sync():
            code, out, err = self.run_cli("recv")
        self.assertEqual((code, out), (cli.EXIT_CONFIG, ""))
        self.assertIn(f"pingbus history --team {TEAM_A}", err)

    def test_human_text_false_drops_human_messages(self):
        self.a.write_bundle(human_text=False)
        self.joined()
        self.a.human()
        code, out, err = self.run_cli("recv")
        self.assertEqual((code, out), (cli.EXIT_DROPPED, ""))
        self.assertIn("sender=1", err)


# ── wait ───────────────────────────────────────────────────────────────────────────────


class WaitTest(BusCase):
    def test_wait_ends_on_the_first_valid_item(self):
        self.joined()
        self.later(0.2, lambda: self.a.ping(self.a.orch, "review", ref=PATH_REF))
        code, out, _ = self.run_cli("wait", "--timeout", "20")
        self.assertEqual(code, cli.EXIT_OK)
        self.assert_stdout_kinds(out)
        self.assertEqual([line[5] for line in self.lines(out, "PING")], ["review"])

    def test_wait_delivers_what_is_already_pending_at_once(self):
        self.joined()
        self.a.human()
        start = time.monotonic()
        code, out, _ = self.run_cli("wait", "--timeout", "20")
        self.assertEqual(code, cli.EXIT_OK)
        self.assertEqual(len(self.lines(out, "HUMAN")), 1)
        self.assertLess(time.monotonic() - start, 5)

    def test_wait_is_not_ended_by_drops(self):
        self.joined()
        self.later(0.2, lambda: self.a.send(self.a.peer, {"msgtype": "m.text", "body": "free text"}))
        self.later(0.2, lambda: self.a.send(self.a.peer, protocol.build_text([self.a.alice], "for alice")))
        self.later(0.8, lambda: self.a.human("after the drop"))
        code, out, err = self.run_cli("wait", "--timeout", "20")
        self.assertEqual(code, cli.EXIT_OK)
        self.assertEqual(self.lines(out, "HUMAN")[0][6], json.dumps("after the drop"))
        self.assertIn("DROPPED\t1\t1\tschema=1", err)

    def test_wait_with_only_drops_reaches_its_timeout_not_exit_6(self):
        self.joined()
        self.later(0.2, lambda: self.a.send(self.a.peer, {"msgtype": "m.text", "body": "free text"}))
        code, out, err = self.run_cli("wait", "--timeout", "1")
        self.assertEqual((code, out), (cli.EXIT_NOTHING, ""))
        self.assertIn("schema=1", err)

    def test_wait_reports_a_due_timeout(self):
        self.joined()
        self.run_cli("send", "review", PATH_REF, "--to", ORCH_LP)
        self.now += limits.DEFAULTS["ack_timeout_s"] + 1
        code, out, _ = self.run_cli("wait", "--timeout", "20")
        self.assertEqual(code, cli.EXIT_OK)
        self.assertEqual(len(self.lines(out, "TIMEOUT")), 1)

    def test_wait_holds_the_lock_as_a_waiter_while_it_polls(self):
        self.joined()
        seen: list[str | None] = []
        self.later(0.3, lambda: seen.append(inbox.probe_lock(self.a.state)))
        self.later(0.5, lambda: self.a.human())
        self.assertEqual(self.run_cli("wait", "--timeout", "20")[0], cli.EXIT_OK)
        self.settle()
        self.assertEqual(seen, ["wait"])
        self.assertIsNone(inbox.probe_lock(self.a.state))

    def test_a_brief_recv_holder_does_not_make_wait_busy(self):
        self.assertNotEqual(cli.RECV_HOLD_RETRY_S, inbox.LOCK_RETRY_S, "the test tells them apart")
        self.joined()
        lock = inbox.acquire_lock(self.a.state, "recv")
        slept: list[float] = []

        def sleep(seconds: float) -> None:
            slept.append(seconds)
            if seconds == cli.RECV_HOLD_RETRY_S:
                lock.release()

        code, _, err = self.run_cli("wait", "--timeout", "1", sleep=sleep)
        self.assertEqual(code, cli.EXIT_NOTHING, err)
        self.assertEqual(slept.count(cli.RECV_HOLD_RETRY_S), 1, "the waiter retried once")

    def test_a_recv_holder_that_never_lets_go_makes_wait_busy(self):
        self.joined()
        clock = [100.0]

        def sleep(seconds: float) -> None:
            clock[0] += seconds

        start = time.monotonic()
        with inbox.acquire_lock(self.a.state, "recv"):
            code, out, err = self.run_cli("wait", "--timeout", "20", sleep=sleep,
                                          monotonic=lambda: clock[0])
        self.assertEqual((code, out), (cli.EXIT_BUSY, ""))
        self.assertIn("recv", err)
        self.assertGreaterEqual(clock[0] - 100.0, cli.RECV_HOLD_WAIT_S)
        self.assertLess(time.monotonic() - start, 3, "the give-up ran on the injected clock")

    def test_losing_trust_in_the_middle_of_a_wait_is_exit_10(self):
        self.joined()
        self.later(0.3, lambda: self.a.set_record(dict(self.a.record, roles={self.a.orch: "coordinator"})))
        code, out, err = self.run_cli("wait", "--timeout", "20")
        self.assertEqual((code, out), (cli.EXIT_UNTRUSTED, ""), err)

    def test_a_record_lost_between_reads_is_never_delivered_against(self):
        """A long-poll thread can lose trust (record None) while the main thread delivers:
        the main thread reads each seat's record once."""
        self.joined()
        (member,) = cli.config.load_active(self.env)
        seat = cli._seat(member, self.env, self.runtime(), io.StringIO(), reads=True)
        record = cli.load_cached_record(member)

        class Flipping:
            reads = 0

            @property
            def record(self):
                Flipping.reads += 1
                return record if Flipping.reads == 1 else None

        seat.syncer = Flipping()
        out, err = io.StringIO(), io.StringIO()
        self.assertEqual(cli._deliver_all([seat], {}, self.runtime(), out, err), 0)
        self.assertEqual(Flipping.reads, 1)

    def test_only_the_reading_commands_build_a_second_client(self):
        self.joined()
        (member,) = cli.config.load_active(self.env)
        self.assertIsNone(cli._seat(member, self.env, self.runtime(), io.StringIO()).fetcher)
        self.assertIsNotNone(cli._seat(member, self.env, self.runtime(), io.StringIO(),
                                       reads=True).fetcher)

    def test_one_dropped_line_per_team_per_pass(self):
        """The sync's drops and the re-fetch's drops are one batch: one DROPPED line."""
        self.joined()
        self.plant_unknown_item()
        self.a.send(self.a.peer, {"msgtype": "m.text", "body": "free text"})
        code, out, err = self.run_cli("wait", "--timeout", "1")
        self.assertEqual((code, out), (cli.EXIT_NOTHING, ""))
        self.assertEqual([line for line in err.splitlines() if line.startswith("DROPPED")],
                         ["DROPPED\t1\t2\tschema=2"])

    def test_one_busy_team_does_not_block_the_others(self):
        b = self.add_team()
        self.joined()
        with inbox.acquire_lock(self.a.state, "watch"):
            self.later(0.2, lambda: b.human("for b"))
            code, out, err = self.run_cli("wait", "--timeout", "20")
        self.assertEqual(code, cli.EXIT_OK)
        self.assertEqual([line[2] for line in self.lines(out, "HUMAN")], [TEAM_B])
        self.assertIn(f"team {TEAM_A}", err)

    def test_every_team_is_long_polled_at_once(self):
        b = self.add_team()
        self.joined()
        self.later(0.3, lambda: b.human("for b"))
        start = time.monotonic()
        code, out, _ = self.run_cli("wait", "--timeout", "30", long_poll_ms=8000)
        elapsed = self.returned_at - start  # when wait returned, not when team A's poll ended
        self.assertEqual(code, cli.EXIT_OK)
        self.assertEqual([line[2] for line in self.lines(out, "HUMAN")], [TEAM_B])
        self.assertLess(elapsed, 4, "team B waited behind team A's long-poll")

    def test_the_timeout_is_held_to_its_bounds(self):
        self.joined()
        for value in ("0", "1791", "x"):
            self.assertEqual(self.run_cli("wait", "--timeout", value)[0], cli.EXIT_USAGE, value)


class StreamTest(BusCase):
    def test_a_rejected_token_reaches_neither_stream(self):
        bad = "syt_rejected_token_value_0123456789"
        self.a.write_bundle(token=bad)
        for argv in (("send", "halt", "--to", PEER_LP), ("recv",), ("wait", "--timeout", "1")):
            code, out, err = self.run_cli(*argv)
            self.assertEqual(code, cli.EXIT_AUTH, argv)
            self.assertNotIn(bad, out + err)
        code, out, err = self.run_cli("say", "--to", "alice", stdin="hi")
        self.assertEqual(code, cli.EXIT_AUTH)
        self.assertNotIn(bad, out + err)

    def test_only_the_stdout_kinds_reach_stdout(self):
        self.joined()
        self.a.send(self.a.peer, {"msgtype": "m.text", "body": "dropped"})
        self.a.ping(self.a.orch, "review", ref=PATH_REF)
        self.a.human()
        outs = [self.run_cli("send", "review", PATH_REF, "--to", ORCH_LP)[1],
                self.run_cli("say", "--to", "alice", stdin="hello")[1],
                self.run_cli("recv")[1]]
        self.now += limits.DEFAULTS["ack_timeout_s"] + 1
        outs.append(self.run_cli("wait", "--timeout", "5")[1])
        for out in outs:
            self.assertTrue(out)
            self.assert_stdout_kinds(out)


class LockedStreamTest(unittest.TestCase):
    """`wait` and `watch` hand their helpers `_LockedStream(err)` as the `err: TextIO`.

    A stand-in with only `write()` passes every helper that only writes and raises on the
    first `writelines`, `flush` or `print(file=)` (CLAUDE/QA.md
    "stream-stand-in-not-a-text-stream"), so the wrapper is held to the whole interface.
    """

    def test_every_way_of_writing_reaches_the_wrapped_stream(self) -> None:
        wrapped = io.StringIO()
        err = cli._LockedStream(wrapped)
        self.assertIsInstance(err, io.TextIOBase)
        err.write("one\n")
        err.writelines(["two\n", "three\n"])
        print("four", file=err)
        err.flush()
        self.assertEqual(wrapped.getvalue(), "one\ntwo\nthree\nfour\n")

    def test_flush_reaches_the_wrapped_stream(self) -> None:
        flushed: list[bool] = []

        class Watched(io.StringIO):
            def flush(self) -> None:
                flushed.append(True)
                super().flush()

        wrapped = Watched()
        err = cli._LockedStream(wrapped)
        err.flush()
        self.assertEqual(flushed, [True])
        err.close()
        del err
        self.assertEqual(flushed, [True], "closing the wrapper does not flush what it wraps")
        self.assertFalse(wrapped.closed, "nor close it")


if __name__ == "__main__":
    unittest.main()
