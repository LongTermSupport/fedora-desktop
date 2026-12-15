"""The laptop's two ccy failover input files, from one private host_vars input (pure, no I/O).

ccy's token failover reads `~/.local/state/ccy/session-token-lists` (one `<session> <token>...`
line per session, the first token the launch token) and `session-declarations.json` (schema 1).
On the laptop nothing else writes them, so play-claude-yolo.yml renders both from host_vars:

    ccy_failover_tokens:            # token names by role; the names are private
      shared: [<token>]             # first choice of every seat outside the group
      group: [<token>, ...]         # the group's tokens, in the order they are tried
      reserve: [<token>]            # listed nowhere: ccy has no reserve handling yet
    ccy_failover_sessions:          # in the order the failover reports them
      - {name: ccy-<name>, in_group: <bool>, dir: /abs/path, running: <bool>,
         fresh_if_no_conversation: <bool>, args: [<arg>, ...]}

The order is the owner's rule: a seat outside the group takes the shared tokens, then the group's;
a group seat takes the group's only. Every rule ccy's reader enforces (its tokenfailover
input.go) is checked here first, so a file the reader would refuse is never written; and a
listed token must have a `<token>.<YYYY-MM-DD>.token` file in the host's pool, because a list
naming a token the host does not hold is false.
"""

from __future__ import annotations

import json
import re
from typing import NamedTuple

SESSION_NAME = re.compile(r"ccy-[A-Za-z0-9][A-Za-z0-9_.-]*")
TOKEN_NAME = re.compile(r"[A-Za-z0-9][A-Za-z0-9_.]*")
POOL_FILE = re.compile(r"(?P<name>.+)\.\d{4}-\d{2}-\d{2}\.token")
ROLES = ("shared", "group", "reserve")
SESSION_FIELDS = (
    "name",
    "in_group",
    "dir",
    "running",
    "fresh_if_no_conversation",
    "args",
)
BOOL_FIELDS = ("in_group", "running", "fresh_if_no_conversation")
# A declaration that names a token or chooses a conversation makes ccy's reader refuse the file.
REFUSED_ARGS = ("--token", "-c", "--continue", "-r", "--resume", "--session-id")

HEADER = "# Written by fedora-desktop's play-claude-yolo.yml from ccy_failover_sessions; edits are overwritten.\n"


class Rendered(NamedTuple):
    lists: str
    declarations: str


def order_tokens(in_group: bool, shared: list[str], group: list[str]) -> list[str]:
    return list(group) if in_group else [*shared, *group]


def _token_roles(tokens: object) -> dict[str, list[str]]:
    if not isinstance(tokens, dict):
        raise ValueError(
            "ccy_failover_tokens must be a mapping of shared, group and reserve"
        )
    unknown = sorted(set(tokens) - set(ROLES))
    if unknown:
        raise ValueError(
            f"ccy_failover_tokens has unknown role(s) {', '.join(unknown)}: the roles are {', '.join(ROLES)}"
        )
    roles: dict[str, list[str]] = {}
    seen: dict[str, str] = {}
    for role in ROLES:
        names = tokens.get(role, [])
        if not isinstance(names, list) or not all(isinstance(n, str) for n in names):
            raise ValueError(
                f"ccy_failover_tokens.{role} must be a list of token names"
            )
        for name in names:
            if not TOKEN_NAME.fullmatch(name):
                raise ValueError(
                    f"token {name!r} in ccy_failover_tokens.{role} is not a name ccy accepts ({TOKEN_NAME.pattern})"
                )
            if name in seen:
                where = (
                    "twice"
                    if seen[name] == role
                    else f"in both {seen[name]} and {role}"
                )
                raise ValueError(
                    f"token {name!r} is listed {where} in ccy_failover_tokens"
                )
            seen[name] = role
        roles[role] = names
    if not roles["group"]:
        raise ValueError(
            "ccy_failover_tokens.group names no token, so a group seat would have an empty list"
        )
    return roles


def _check_session(entry: object) -> dict:
    if not isinstance(entry, dict):
        raise ValueError("each ccy_failover_sessions entry must be a mapping")
    name = entry.get("name")
    if not isinstance(name, str) or not SESSION_NAME.fullmatch(name):
        raise ValueError(
            f"session name {name!r} is not one ccy accepts ({SESSION_NAME.pattern})"
        )
    missing = [f for f in SESSION_FIELDS if f not in entry]
    unknown = sorted(set(entry) - set(SESSION_FIELDS))
    if missing or unknown:
        raise ValueError(
            f"session {name}: missing {missing or 'nothing'}, unknown {unknown or 'nothing'}; the fields are {', '.join(SESSION_FIELDS)}"
        )
    for field in BOOL_FIELDS:
        if not isinstance(entry[field], bool):
            raise ValueError(
                f"session {name}: {field} must be true or false, not {entry[field]!r}"
            )
    if not isinstance(entry["dir"], str) or not entry["dir"].startswith("/"):
        raise ValueError(
            f"session {name}: dir must be an absolute path, not {entry['dir']!r}"
        )
    args = entry["args"]
    if not isinstance(args, list) or not all(isinstance(a, str) for a in args):
        raise ValueError(f"session {name}: args must be a list of strings")
    for arg in args:
        flag = arg.split("=", 1)[0]
        if flag in REFUSED_ARGS:
            raise ValueError(
                f"session {name}: args may not hold {flag}: ccy refuses a declaration that names a token or a conversation"
            )
    return entry


def render(config: dict, pool_files: list[str]) -> Rendered:
    roles = _token_roles(config.get("tokens"))
    sessions = config.get("sessions")
    if not isinstance(sessions, list) or not sessions:
        raise ValueError("ccy_failover_sessions declares no session")
    held = {m.group("name") for f in pool_files if (m := POOL_FILE.fullmatch(f))}
    for token in [*roles["shared"], *roles["group"]]:
        if token not in held:
            raise ValueError(
                f"token {token!r} has no <name>.<YYYY-MM-DD>.token file in the token pool: list only tokens this host holds"
            )
    lines: list[str] = []
    declared: dict[str, dict] = {}
    for raw in sessions:
        entry = _check_session(raw)
        name = entry["name"]
        if name in declared:
            raise ValueError(
                f"session {name} is declared twice in ccy_failover_sessions"
            )
        lines.append(
            " ".join(
                [
                    name,
                    *order_tokens(entry["in_group"], roles["shared"], roles["group"]),
                ]
            )
        )
        declared[name] = {
            f: entry[f] for f in ("dir", "running", "fresh_if_no_conversation", "args")
        }
    lists = HEADER + "".join(f"{line}\n" for line in lines)
    declarations = json.dumps({"schema": 1, "sessions": declared}, indent=2) + "\n"
    return Rendered(lists, declarations)
