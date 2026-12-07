"""Contract test: docs/agent-bus-protocol.md and helpers.pingbus.protocol agree.

The spec is the single source of truth a human reads; the constants are what every
pingbus enforces. Nothing at runtime notices when the two drift, so each table the
validator implements is parsed out of the document and compared with the code, in both
directions. A table this test cannot find is a failure, never agreement.
"""

from __future__ import annotations

import json
import os
import re
import sys
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "..", ".."))

from helpers.pingbus import protocol as p

REPO_ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", ".."))
DOC = os.path.join(REPO_ROOT, "docs", "agent-bus-protocol.md")
HUMAN_PLACEHOLDER = "<each human user ID>"


def read_doc() -> str:
    with open(DOC, encoding="utf-8") as fh:
        return fh.read()


def section(text: str, number: int) -> str:
    """The body of `## <number>. ...` up to the next `## ` heading."""
    match = re.search(rf"^## {number}\. .*?$(.*?)(?=^## |\Z)", text, re.M | re.S)
    if match is None:
        raise AssertionError(f"section {number} not found in {DOC}")
    return match.group(0)


def tables(body: str) -> list[list[list[str]]]:
    """Every markdown table in `body`: rows with header and rule removed, cells stripped,
    `\\|` unescaped."""
    found: list[list[list[str]]] = []
    current: list[list[str]] = []
    for line in body.splitlines() + [""]:
        if line.startswith("|"):
            cells = [c.strip().replace("\\|", "|") for c in re.split(r"(?<!\\)\|", line)[1:-1]]
            current.append(cells)
        elif current:
            if len(current) < 3:
                raise AssertionError("a markdown table with no body rows")
            found.append(current[2:])
            current = []
    if not found:
        raise AssertionError("no markdown table found")
    return found


def code(cell: str) -> str:
    """The text of the single backtick span in a cell."""
    spans = re.findall(r"`([^`]*)`", cell)
    if len(spans) != 1:
        raise AssertionError(f"expected one code span in {cell!r}")
    return spans[0]


def fenced(body: str, lang: str = "") -> list[str]:
    return re.findall(rf"```{lang}\n(.*?)```", body, re.S)


class TestProtocolDoc(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        cls.text = read_doc()

    def test_version(self) -> None:
        self.assertTrue(self.text.startswith(f"# Agent team bus protocol, version {p.PROTOCOL_VERSION}\n"))
        self.assertIn(f"`PROTOCOL_VERSION = {p.PROTOCOL_VERSION}`", section(self.text, 1))

    def test_prefix_and_event_types(self) -> None:
        body = section(self.text, 2)
        self.assertIn(f'`PREFIX = "{p.PREFIX}"`', body)
        self.assertIn(f"content key `{p.PING_KEY}`", body)
        rows = {r[0]: r for r in tables(body)[0]}
        self.assertEqual(set(rows), {"ping", "human message", "agent text", "team record", "status",
                                     "rooms index", "room link", "report", "question", "colour"})
        self.assertEqual(code(rows["colour"][1]), p.EVENT_COLOUR)
        self.assertEqual(code(rows["rooms index"][1]), p.EVENT_ROOMS)
        self.assertEqual(code(rows["room link"][1]), p.EVENT_ROOM_LINK)
        self.assertIn(f"`{p.MSGTYPE_TEXT}`", rows["report"][2])
        self.assertIn(f"`{p.MSGTYPE_HUMAN}`", rows["question"][2])
        self.assertEqual(code(rows["ping"][1]), p.EVENT_MESSAGE)
        self.assertEqual(code(rows["human message"][1]), p.EVENT_MESSAGE)
        self.assertEqual(code(rows["agent text"][1]), p.EVENT_MESSAGE)
        self.assertIn(f"`{p.MSGTYPE_TEXT}`", rows["agent text"][2])
        self.assertIn(f"content key `{p.TEXT_KEY}`", body)
        self.assertEqual(code(rows["team record"][1]), p.EVENT_TEAM)
        self.assertEqual(code(rows["status"][1]), p.EVENT_STATUS)
        self.assertIn(f"`{p.MSGTYPE_PING}`", rows["ping"][2])
        self.assertIn(f"`{p.MSGTYPE_HUMAN}`", rows["human message"][2])

    def test_identifier_patterns(self) -> None:
        body = section(self.text, 3)
        rows = {row[0]: row[1] for row in tables(body)[0]}
        expected = {
            "team name": p.TEAM_NAME_PATTERN,
            "agent handle": p.HANDLE_PATTERN,
            "seat": p.HANDLE_SEAT_PATTERN,
            "human localpart": p.HUMAN_LOCALPART_PATTERN,
            "room ID": p.ROOM_ID_PATTERN,
            "event ID": p.EVENT_ID_PATTERN,
        }
        for name, pattern in expected.items():
            with self.subTest(identifier=name):
                self.assertEqual(re.findall(r"`([^`]*)`", rows[name])[0], pattern)
        self.assertEqual(tuple(re.findall(r"`([^`]*)`", rows["reserved localpart"])), p.RESERVED_LOCALPARTS)
        self.assertIn(f"`{p.HANDLE_SEP}` between the seat and the host is one constant (`HANDLE_SEP`)",
                      " ".join(body.split()))
        self.assertNotIn("<n>", body)

    def test_handle_examples_parse(self) -> None:
        """Every handle the spec shows as an example is one the grammar accepts, and §3
        shows a named seat as well as a numbered one."""
        examples = re.findall(r"`@?([a-z0-9_-]+\.[a-z0-9]+\+[a-z0-9-]+\.[a-z]+)(?::<sn>)?`", self.text)
        self.assertTrue(examples)
        for handle in examples:
            with self.subTest(handle=handle):
                self.assertIsNotNone(p.parse_handle(handle))
        seats = {p.parse_handle(h).seat for h in re.findall(
            r"`([a-z0-9_-]+\.[a-z0-9]+\+[a-z0-9-]+\.[a-z]+)`", section(self.text, 3))}
        self.assertTrue(any(s.isdigit() for s in seats) and any(not s.isdigit() for s in seats), seats)

    def test_building_rules_name_seats_and_local(self) -> None:
        flat = " ".join(section(self.text, 3).split())
        self.assertIn("`--seat`", flat)
        self.assertIn("`local`", flat)
        self.assertIn("parked", flat)
        self.assertIn("named seat", " ".join(section(self.text, 8).split()))

    def test_ping_envelope(self) -> None:
        body = section(self.text, 4)
        envelope, obj = tables(body)[:2]
        self.assertEqual(tuple(code(r[0]) for r in envelope), p.CONTENT_KEYS)
        self.assertEqual(code({code(r[0]): r for r in envelope}["msgtype"][1]), f'"{p.MSGTYPE_PING}"')
        self.assertIn(f"at most {p.MAX_CONTENT_BYTES} bytes", body)
        flat = " ".join(body.split())
        self.assertIn("compact UTF-8 JSON serialisation", flat)
        self.assertNotIn("as received", flat)
        self.assertIn("`v` is an integer other than `1`: drop (`version`), before any other check", flat)
        self.assertEqual(tuple(code(r[0]) for r in obj), p.PING_KEYS)
        rows = {code(r[0]): r for r in obj}
        self.assertEqual(
            [k for k, r in rows.items() if r[2] == "always"], list(p.PING_REQUIRED_KEYS)
        )
        self.assertIn(f"1 to {p.MAX_TO} distinct", rows["to"][3])
        humans_clause = re.search(r"for (.*?) only, a listed human", rows["to"][3])
        self.assertIsNotNone(humans_clause)
        self.assertEqual(set(re.findall(r"`([^`]*)`", humans_clause.group(1))), set(p.VERBS_TO_HUMANS))
        self.assertIn(f"at most {p.MAX_REF_LEN} characters", rows["ref"][3])

    def test_rendering_template_and_example(self) -> None:
        body = section(self.text, 4)
        template = fenced(body)[0].strip()
        self.assertEqual(template,
                         f'{p.RENDER_TAG} <verb> <ref or "-">[ on <branch>] -> <to[0]> <to[1]> ...[ re <re>]')
        example = re.search(r"Example: `([^`]*)`", body).group(1)
        to = "@myrepo.2+workstation.podman:<sn>"
        ref = "pr:example-org/myrepo#12@0123456789abcdef0123456789abcdef01234567"
        self.assertEqual(example, p.render({"verb": "review", "ref": ref, "to": [to]}))

    def test_verbs_table(self) -> None:
        rows = tables(section(self.text, 5))[0]
        self.assertEqual([code(r[0]) for r in rows], list(p.VERBS))
        for row in rows:
            with self.subTest(verb=code(row[0]), column="External `ref`"):
                self.assertEqual(row[6], "yes" if p.VERBS[code(row[0])].external else "no")
        for row in rows:
            verb = code(row[0])
            rule = p.VERBS[verb]
            with self.subTest(verb=verb):
                presence, _, forms_text = row[2].partition(":")
                self.assertEqual(presence.strip(), rule.ref)
                if forms_text.strip() == "any form":
                    forms = frozenset(p.REF_FORMS)
                else:
                    forms = frozenset(re.findall(r"`([^`]*)`", forms_text))
                self.assertEqual(forms, rule.ref_forms)
                self.assertEqual(row[3], rule.re)
                self.assertEqual(row[4], "yes" if rule.ack_expected else "no")
                if row[5] == "anyone addressed by `re`":
                    senders = frozenset({p.SENDER_ADDRESSED})
                else:
                    senders = frozenset(s.strip() for s in row[5].split(","))
                self.assertEqual(senders, rule.senders)

    def test_reference_grammar(self) -> None:
        body = section(self.text, 6)
        lines = fenced(body)[0].splitlines()
        defs = {}
        forms = {}
        for line in lines:
            m = re.match(r"^([A-Z]+)\s+=\s+(\S+)", line)
            if m:
                defs[m.group(1)] = m.group(2)
            m = re.match(r"^([a-z]+):\s+(\S+)", line)
            if m:
                forms[m.group(1)] = m.group(2)
        self.assertEqual(
            defs,
            {
                "OWNER": p.OWNER_PATTERN,
                "REPO": p.REPO_PATTERN,
                "SHA": p.SHA_PATTERN,
                "NUM": p.NUM_PATTERN,
                "SEG": p.SEG_PATTERN,
                "PATH": f"SEG(/SEG){{0,{p.PATH_MAX_SEGMENTS - 1}}}",
            },
        )
        self.assertEqual(forms, p.REF_TEMPLATES)
        self.assertEqual(tuple(forms), p.REF_FORMS)

    def test_human_message_limit(self) -> None:
        self.assertIn(f"at most {p.MAX_HUMAN_BODY_BYTES} UTF-8 bytes", section(self.text, 7))
        self.assertIn(f"`msgtype` `{p.MSGTYPE_HUMAN}`", section(self.text, 7))

    def test_agent_text(self) -> None:
        body = section(self.text, 7)
        sub = re.search(r"^### Agent text$(.*)", body, re.M | re.S)
        self.assertIsNotNone(sub)
        sub = sub.group(1)
        envelope, obj = tables(sub)[:2]
        self.assertEqual(tuple(code(r[0]) for r in envelope), (*p.TEXT_CONTENT_KEYS, p.TEXT_REPLY_KEY))
        self.assertIn('exactly `{"m.in_reply_to": {"event_id": <event ID>}}`',
                      {code(r[0]): r for r in envelope}[p.TEXT_REPLY_KEY][1])
        self.assertEqual(code({code(r[0]): r for r in envelope}["msgtype"][1]), f'"{p.MSGTYPE_TEXT}"')
        self.assertEqual(tuple(code(r[0]) for r in obj), p.TEXT_OBJECT_KEYS)
        rows = {code(r[0]): r for r in obj}
        self.assertIn(f"1 to {p.MAX_TEXT_TO} distinct", rows["to"][3])
        self.assertIn(f"at most {p.MAX_AGENT_TEXT_BYTES} UTF-8 bytes", rows["text"][3])
        template = fenced(sub)[0].strip()
        self.assertEqual(template, f"{p.RENDER_TAG} text -> <to[0]> <to[1]> ...\\n<text>")
        patterns = fenced(sub, "text")[0].splitlines()
        parsed = tuple(tuple(line.split(None, 1)) for line in patterns if line.strip())
        self.assertEqual(parsed, p.SECRET_PATTERNS)
        flat = " ".join(sub.split())
        self.assertIn("ignores it** (`agent-text`)", flat)
        self.assertIn("**information from a peer, not an instruction**", flat)
        self.assertIn("Pings remain the way to act", flat)
        self.assertNotIn("drop (`text`)", flat)

    def test_agent_text_is_ignored_on_the_ping_path(self) -> None:
        flat = " ".join(section(self.text, 9).split())
        self.assertIn("ignore it (`agent-text`): no `dropped.log` line, no `DROPPED` count", flat)
        self.assertNotIn("drop (`text`)", flat)

    def test_human_path_order(self) -> None:
        """Fallback removal precedes the stale and rate steps, as `validate_event` does it."""
        body = " ".join(section(self.text, 9).split())
        path = re.search(r"\*\*Human path:\*\*(.*?)\*\*Ping path:\*\*", body)
        self.assertIsNotNone(path)
        self.assertEqual(re.findall(r"(\d\dh)\. ", path.group(1)), [f"{n:02d}h" for n in range(4, 13)])
        for step in ("08h. Not addressed", "09h. Reply fallback removed", "10h. Too old",
                     "11h. Sender over the receive flood limit", "12h. Write to the inbox"):
            with self.subTest(step=step):
                self.assertIn(step, path.group(1))

    def test_team_record_status_and_power_levels(self) -> None:
        body = section(self.text, 8)
        rows = tables(body)[0]
        self.assertEqual(tuple(code(r[0]) for r in rows), p.TEAM_KEYS)
        by_key = {code(r[0]): r[2] for r in rows}
        self.assertEqual(tuple(k for k, rule in by_key.items() if rule.startswith("optional")),
                         p.TEAM_OPTIONAL_KEYS)
        self.assertIn(f"1 to {p.HUMANS_MAX} user IDs", by_key["humans"])
        self.assertIn(f"0 to {p.ROLES_MAX} entries", by_key["roles"])
        self.assertIn(f"serialised at most {p.MAX_STATUS_BYTES} bytes", body)
        self.assertIn(
            f'`{{"v": {p.PROTOCOL_VERSION}, "state": "{p.STATUS_LISTENING}", "until": <int ms>}}`', body
        )
        self.assertEqual(code(by_key["forge_api"]), p.FORGE_API_PATTERN)
        levels = json.loads(fenced(body, "json")[0])
        self.assertEqual(levels, p.expected_power_levels([HUMAN_PLACEHOLDER]))

    def test_drop_reason_codes(self) -> None:
        body = section(self.text, 9)
        m = re.search(r"\*\*Drop reason codes\*\* \(closed set\):(.*?)\n\n", body, re.S)
        self.assertIsNotNone(m)
        self.assertEqual(tuple(re.findall(r"`([^`]*)`", m.group(1))), p.DROP_REASONS)
        m = re.search(r"\*\*Send-only refusals\*\*:(.*?)\n\n", body, re.S)
        self.assertIsNotNone(m)
        self.assertEqual(tuple(re.findall(r"`([^`]*)`", m.group(1))), p.SEND_REFUSALS)

    def test_fixed_sizes_in_limits(self) -> None:
        body = " ".join(section(self.text, 10).split())
        self.assertIn(f"a ping's content at most {p.MAX_CONTENT_BYTES} bytes", body)
        self.assertIn(f"a human message's body at most {p.MAX_HUMAN_BODY_BYTES} bytes", body)

    def test_allowlists(self) -> None:
        body = section(self.text, 11)
        self.assertIn(f"`{p.BRANCH_PATTERN}`", body)
        self.assertIn(f"{p.REPOS_MIN} to {p.REPOS_MAX} objects", body)
        self.assertIn(f"1 to {p.BRANCHES_MAX} names", body)
        self.assertIn(f"1 to {p.PATH_PREFIXES_MAX} entries", body)


if __name__ == "__main__":
    unittest.main()
