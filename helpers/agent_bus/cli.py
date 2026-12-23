"""The `agent-bus` command line: team administration on the homeserver host.

Plan 00161's DESIGN.md section 4 lists the commands; `render` is the installer's
(sections 3.4, 3.6, 3.3). Run as the `agent-bus` user through the root wrapper
`files/usr/local/bin/agent-bus`, which places a bundle under `--out` itself: this tool
never takes `--out` and writes a bundle only as a tar on stdout, never to a terminal.
Every value comes from arguments (`--opt=value`) or, for `render`, the team file on
stdin; nothing prompts.

Streams (CLAUDE/StderrHygiene.md): stdout is the payload only: `CHANGED <what>` marker
lines, `list` / `human devices` lines, `check-rooms`' `PROBLEM <what>` and `OFFLINE <who>` lines, the `render` output, the bundle tar, or the
password `human password` prints once. On a terminal that password is shown on the alternate
screen and cleared on Enter (screen.show_secret), so it stays in no scrollback; piped or
redirected it is printed plainly. Diagnostics go to stderr and hold no secret.

Exit codes: 0 done; 1 `check-rooms` found a problem; 64 usage; 69 homeserver unreachable; 70 refused (by the homeserver,
or because the team's state does not allow it); 74 the new password was shown on the terminal but no Enter
was read from it; 78 configuration (team file, team
directory, secret files, registry).
"""

from __future__ import annotations

import argparse
import json
import pathlib
import sys
from collections.abc import Callable, Sequence
from typing import BinaryIO, TextIO

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2]))

from helpers.agent_bus import admin, checkout, health, registry, render, screen, teamfile
from helpers.pingbus import config, inbox, protocol
from helpers.stdin_text import stdin_text

PROG = "agent-bus"
TOOL_VERSION = "0.1.0"
STATE_ROOT = pathlib.Path(render.STATE_ROOT)

EXIT_OK = 0
EXIT_PROBLEM = 1
EXIT_USAGE = 64
EXIT_UNREACHABLE = 69
EXIT_REFUSED = 70
EXIT_IO = 74
EXIT_BUSY = 75
EXIT_CONFIG = 78

HUMAN_ACTIONS = ("password", "devices", "logout-all", "lock", "unlock")


class UsageError(Exception):
    """Bad arguments: exit 64."""


class _ParserExit(Exception):
    def __init__(self, status: int) -> None:
        super().__init__(status)
        self.status = status


class _Io:
    def __init__(self, stdin: TextIO, stdout: BinaryIO, stderr: TextIO) -> None:
        self.stdin, self.stdout, self.stderr = stdin, stdout, stderr

    def lines(self, lines: Sequence[str]) -> None:
        self.stdout.write("".join(f"{line}\n" for line in lines).encode())

    def say(self, text: str) -> None:
        self.stderr.write(f"{PROG}: {text}\n")

    def tar(self, data: bytes) -> None:
        self.stdout.write(data)


def _changed(changes: Sequence[str]) -> list[str]:
    return [f"CHANGED\t{change}" for change in changes]


def _refuse_terminal(io: _Io) -> None:
    if io.stdout.isatty():
        raise UsageError("the bundle is a tar on stdout, not for a terminal: run sudo agent-bus "
                         "with --out=DIR, which places it")


# ---------------------------------------------------------------- team commands


def cmd_bootstrap(args: argparse.Namespace, team: admin.Team, transport: admin.Transport, io: _Io) -> int:
    io.lines(_changed(admin.bootstrap(team, transport)))
    return EXIT_OK


def cmd_add_member(args: argparse.Namespace, team: admin.Team, transport: admin.Transport, io: _Io) -> int:
    _refuse_terminal(io)
    try:
        host = registry.resolve_host(args.host, None)
    except registry.HandleError as exc:
        raise UsageError(str(exc)) from None
    if args.seat is not None and not protocol.is_seat_name(args.seat):
        raise UsageError(f"--seat {args.seat!r} must match {protocol.HANDLE_SEAT_PATTERN}")
    bundle = admin.add_member(team, transport, repo=args.repo, host=host, type_=args.type,
                              role=args.role, address=args.address, human_text=args.human_text,
                              seat=args.seat)
    io.tar(bundle.tar)
    if bundle.returned:
        io.say(f"returned {bundle.handle} to team {team.name} as {bundle.role}, with a new token")
    else:
        io.say(f"added {bundle.handle} to team {team.name} as {bundle.role}")
    return EXIT_OK


def cmd_park_member(args: argparse.Namespace, team: admin.Team, transport: admin.Transport, io: _Io) -> int:
    io.lines(_changed(admin.park_member(team, transport, args.handle)))
    return EXIT_OK


def cmd_remove_member(args: argparse.Namespace, team: admin.Team, transport: admin.Transport, io: _Io) -> int:
    io.lines(_changed(admin.remove_member(team, transport, args.handle)))
    return EXIT_OK


def cmd_set_role(args: argparse.Namespace, team: admin.Team, transport: admin.Transport, io: _Io) -> int:
    io.lines(_changed(admin.set_role(team, transport, args.handle, args.role)))
    return EXIT_OK


def cmd_rotate_token(args: argparse.Namespace, team: admin.Team, transport: admin.Transport, io: _Io) -> int:
    _refuse_terminal(io)
    io.tar(admin.rotate_token(team, transport, args.handle))
    io.say(f"{args.handle}: every device logged out, a new token written")
    return EXIT_OK


def cmd_list(args: argparse.Namespace, team: admin.Team, transport: admin.Transport, io: _Io) -> int:
    io.lines(admin.list_members(team, transport))
    return EXIT_OK


def cmd_check_rooms(args: argparse.Namespace, team: admin.Team, transport: admin.Transport, io: _Io) -> int:
    check = admin.check_rooms(team, transport)
    io.lines([f"PROBLEM\t{problem}" for problem in check.problems] + [f"OFFLINE\t{line}" for line in check.offline])
    return EXIT_PROBLEM if check.problems else EXIT_OK


def cmd_human(args: argparse.Namespace, team: admin.Team, transport: admin.Transport, io: _Io) -> int:
    if args.action == "password":
        screen.show_secret(admin.human_password(team, transport, args.name) + "\n", io.stdout)
        io.say(f"{args.name}: new password set and printed once; it is stored nowhere, and "
               "every other session was logged out")
        io.say(health.login_limits_text())
    elif args.action == "devices":
        io.lines(admin.human_devices(team, transport, args.name))
    elif args.action == "logout-all":
        admin.human_logout_all(team, transport, args.name)
        io.say(f"{args.name}: every session ended; run human password for a new password")
    else:
        admin.human_lock(team, transport, args.name, args.action == "lock")
        io.say(f"{args.name}: account {args.action}ed")
    return EXIT_OK


# ---------------------------------------------------------------- render


def _stdin_team_file(io: _Io) -> teamfile.TeamFile:
    try:
        data = teamfile.decode_strict_json(stdin_text.read(io.stdin, prog=PROG, err=io.stderr))
    except ValueError as exc:
        raise teamfile.TeamFileError(f"team file: not valid JSON: {exc}") from None
    return teamfile.parse_team_file(data)


def cmd_render_check(args: argparse.Namespace, io: _Io) -> int:
    tf = _stdin_team_file(io)
    # The installer leaves --previous out on a first install; a named file must exist, or a
    # wrong path would skip the server-name guard.
    previous = None
    if args.previous is not None:
        try:
            previous = teamfile.load_team_file(pathlib.Path(args.previous))
        except FileNotFoundError:
            raise teamfile.TeamFileError(f"--previous {args.previous}: no such file") from None
    render.check_unchanged(tf, previous)
    io.stdout.write(teamfile.dump_team_file(tf).encode())
    return EXIT_OK


def cmd_render_toml(args: argparse.Namespace, io: _Io) -> int:
    io.stdout.write(render.render_toml(_stdin_team_file(io)).encode())
    return EXIT_OK


def cmd_render_dropin(args: argparse.Namespace, io: _Io) -> int:
    interfaces = render.parse_interfaces(args.interface or [])
    io.stdout.write(render.render_dropin(_stdin_team_file(io), interfaces).encode())
    return EXIT_OK


def cmd_render_stamp(args: argparse.Namespace, io: _Io) -> int:
    """The applied stamp of the canonical team.json on stdin, run by the admin zipapp at
    `--zipapp` with Tuwunel `--tuwunel` (DESIGN.md D65)."""
    software = teamfile.software_digest(pathlib.Path(args.zipapp).read_bytes(), args.tuwunel,
                                        args.installer_sha256)
    io.stdout.write((json.dumps(teamfile.stamp(_stdin_team_file(io), software), sort_keys=True) + "\n").encode())
    return EXIT_OK


def cmd_render_stamp_group(args: argparse.Namespace, io: _Io) -> int:
    """The stamps' group as play-agent-bus.yml recorded it in `--file`, owned by `--owner`."""
    io.stdout.write(f"{teamfile.read_stamp_group(pathlib.Path(args.file), args.owner)}\n".encode())
    return EXIT_OK


# ---------------------------------------------------------------- a ccy checkout's seats


def cmd_seat_check(args: argparse.Namespace, system: checkout.System, io: _Io) -> int:
    io.lines([checkout.check(args.seats, system, resolved=args.resolved)])
    return EXIT_OK


def cmd_seat_choose(args: argparse.Namespace, system: checkout.System, io: _Io) -> int:
    io.lines(checkout.choose(args.team, system, member_type=args.type))
    return EXIT_OK


def _emitter(io: _Io) -> Callable[[str], None]:
    def emit(line: str) -> None:
        io.lines([line])
        io.stdout.flush()
    return emit


def cmd_seat_take(args: argparse.Namespace, system: checkout.System, io: _Io) -> int:
    checkout.take(args.seats, system, no_prompt=args.no_prompt, say=io.say, emit=_emitter(io),
                  member_type=args.type, alloc_held=args.alloc_held)
    return EXIT_OK


def cmd_seat_list(args: argparse.Namespace, system: checkout.System, io: _Io) -> int:
    """SEAT lines for a program; on a terminal, a table the owner reads."""
    lines, failures = checkout.seat_list(system)
    io.lines(checkout.seat_table(lines) if io.stdout.isatty() else lines)
    for failure in failures:
        io.say(failure)
    return EXIT_CONFIG if failures else EXIT_OK


def cmd_seat_remove(args: argparse.Namespace, system: checkout.System, io: _Io) -> int:
    checkout.remove(args.seats, system, say=io.say, emit=_emitter(io))
    return EXIT_OK


# ---------------------------------------------------------------- a team homeserver's health


def cmd_health_check(args: argparse.Namespace, system: health.HealthSystem, io: _Io) -> int:
    if not protocol.is_team_name(args.team):
        raise UsageError(f"--team {args.team!r} is not a team name")
    health.check(args.team, system)
    return EXIT_OK


def cmd_health_status(args: argparse.Namespace, system: health.HealthSystem, io: _Io) -> int:
    lines, problems = health.status(args.teams, system)
    io.lines(lines)
    return health.EXIT_PROBLEM if problems else EXIT_OK


def cmd_version(args: argparse.Namespace, io: _Io) -> int:
    io.lines([f"{PROG} {TOOL_VERSION} protocol {protocol.PROTOCOL_VERSION}"])
    return EXIT_OK


# ---------------------------------------------------------------- dispatch


def build_parser(stdout: BinaryIO) -> argparse.ArgumentParser:
    class Parser(argparse.ArgumentParser):
        def error(self, message: str) -> None:
            raise UsageError(f"{self.prog}: {message}")

        def exit(self, status: int = 0, message: str | None = None) -> None:
            if message:
                raise UsageError(message.strip())
            raise _ParserExit(status)

        def print_help(self, file: TextIO | None = None) -> None:
            stdout.write(self.format_help().encode())

    parser = Parser(prog=PROG, description="Agent team bus administration (run as sudo agent-bus).")
    commands = parser.add_subparsers(dest="command", metavar="COMMAND", required=True)

    def team_command(name: str, handler: Callable, help_text: str) -> argparse.ArgumentParser:
        sub = commands.add_parser(name, help=help_text)
        sub.add_argument("team", metavar="TEAM")
        sub.set_defaults(team_handler=handler)
        return sub

    team_command("bootstrap", cmd_bootstrap, "create or update the team's accounts and room")
    add = team_command("add-member", cmd_add_member, "add an agent; its bundle goes to --out")
    add.add_argument("--repo", required=True)
    add.add_argument("--seat", help="the handle's seat (a number or a name); a parked one returns")
    add.add_argument("--host", required=True, help="the member install's role")
    add.add_argument("--type", required=True, choices=registry.TYPES)
    add.add_argument("--role", required=True, choices=registry.ROLES)
    add.add_argument("--address", required=True, help="the homeserver address the member uses")
    add.add_argument("--no-human-text", dest="human_text", action="store_false",
                     help="the member accepts pings only")
    park = team_command("park-member", cmd_park_member,
                        "revoke an agent's token, keeping its account, role and room; add-member --seat returns it")
    park.add_argument("handle", metavar="HANDLE")
    remove = team_command("remove-member", cmd_remove_member, "remove an agent for good")
    remove.add_argument("handle", metavar="HANDLE")
    role = team_command("set-role", cmd_set_role, "change an agent's role")
    role.add_argument("handle", metavar="HANDLE")
    role.add_argument("--role", required=True, choices=registry.ROLES)
    rotate = team_command("rotate-token", cmd_rotate_token, "log a member out; a new token to --out")
    rotate.add_argument("handle", metavar="HANDLE")
    team_command("list", cmd_list, "members, roles, room membership, parked or not, and whether each is "
                 "listening now (LIVE); no tokens")
    team_command("check-rooms", cmd_check_rooms,
                 "the side rooms' drift and membership, read-only; a PROBLEM line each, exit 1 on any; "
                 "an OFFLINE line for each coordinator not running, which passes")
    human = commands.add_parser("human", help="a team human's account")
    human.add_argument("action", choices=HUMAN_ACTIONS)
    human.add_argument("team", metavar="TEAM")
    human.add_argument("name", metavar="NAME")
    human.set_defaults(team_handler=cmd_human)

    render_parser = commands.add_parser("render", help="the installer's renders (team file on stdin)")
    renders = render_parser.add_subparsers(dest="render", metavar="WHAT", required=True)
    check = renders.add_parser("check", help="validate; print the canonical team.json")
    check.add_argument("--previous", metavar="TEAM_JSON", help="the installed team.json, if any")
    check.set_defaults(handler=cmd_render_check)
    renders.add_parser("toml", help="tuwunel.toml").set_defaults(handler=cmd_render_toml)
    dropin = renders.add_parser("dropin", help="the unit's network.conf drop-in")
    dropin.add_argument("--interface", action="append", metavar="ADDR=IFACE",
                        help="the interface carrying each listen address")
    dropin.set_defaults(handler=cmd_render_dropin)
    stamp = renders.add_parser("stamp", help="the applied stamp: config and software digests")
    stamp.add_argument("--zipapp", required=True, metavar="PYZ", help="the installed agent-bus zipapp")
    stamp.add_argument("--tuwunel", required=True, metavar="VERSION", help="the Tuwunel version running")
    stamp.add_argument("--installer-sha256", required=True, metavar="HEX",
                       help="the sha256 of the agent-bus-install that ran")
    stamp.set_defaults(handler=cmd_render_stamp)
    stamp_group = renders.add_parser("stamp-group", help="the stamps' group, as the play recorded it")
    stamp_group.add_argument("--file", required=True, metavar="PATH", help="the record, /etc/agent-bus/stamp-group")
    stamp_group.add_argument("--owner", required=True, metavar="USER", help="the record's only writer")
    stamp_group.set_defaults(handler=cmd_render_stamp_group)
    commands.add_parser("version", help="print the versions").set_defaults(handler=cmd_version)

    seat_parser = commands.add_parser(
        "seat", help="a ccy checkout's seats: run as yourself (not through sudo), in the checkout")
    seats = seat_parser.add_subparsers(dest="seat", metavar="WHAT", required=True)
    seat_list_help = "<seat>@<team>[,<seat>@<team>...], one seat per team"
    type_help = "the member type: podman (a ccy session, the default) or host (a desktop session)"
    seat_check = seats.add_parser("check", help="check a list; print it in canonical form; change nothing")
    seat_check.add_argument("seats", metavar="LIST",
                            help=f"{seat_list_help}; an item may be a team alone, its seat still to choose")
    seat_check.add_argument("--resolved", action="store_true",
                            help="every item names its seat (a launch with nobody to choose one)")
    seat_check.set_defaults(seat_handler=cmd_seat_check)
    seat_choose = seats.add_parser(
        "choose", help="CHOICE lines for a chooser: this checkout's seats in TEAM and a new one; change nothing")
    seat_choose.add_argument("team", metavar="TEAM")
    seat_choose.add_argument("--type", choices=("podman", "host"), default=checkout.MEMBER_TYPE, help=type_help)
    seat_choose.set_defaults(seat_handler=cmd_seat_choose)
    seat_take = seats.add_parser("take", help="create each named seat this checkout lacks; refuse a held one")
    seat_take.add_argument("seats", metavar="LIST", help=seat_list_help)
    seat_take.add_argument("--no-prompt", action="store_true",
                           help="run sudo with -n: only its cached credential (a headless launch)")
    seat_take.add_argument("--type", choices=("podman", "host"), default=checkout.MEMBER_TYPE, help=type_help)
    seat_take.add_argument("--alloc-held", action="store_true",
                           help="the caller holds this checkout's seat allocation lock (ccy-teams session add)")
    seat_take.set_defaults(seat_handler=cmd_seat_take)
    seats.add_parser("list", help="this checkout's seats: SEAT lines, or a table on a terminal").set_defaults(
        seat_handler=cmd_seat_list)
    seat_remove = seats.add_parser("remove", help="park each named seat and delete its directory")
    seat_remove.add_argument("seats", metavar="LIST", help=seat_list_help)
    seat_remove.set_defaults(seat_handler=cmd_seat_remove)

    health_parser = commands.add_parser(
        "health", help="a team homeserver's health: status as yourself; check is its timer's, as root")
    healths = health_parser.add_subparsers(dest="health", metavar="WHAT", required=True)
    health_status = healths.add_parser(
        "status", help="each team's homeserver, health check, backups and sign-in limits; exit 1 on a problem")
    health_status.add_argument("teams", metavar="TEAM", nargs="*", help="the teams (default: every team built here)")
    health_status.set_defaults(health_handler=cmd_health_status)
    health_check = healths.add_parser(
        "check", help="probe, restart a homeserver that does not answer, record (agent-bus-hs-health@.timer)")
    health_check.add_argument("--team", required=True)
    health_check.set_defaults(health_handler=cmd_health_check)
    return parser


def _run(args: argparse.Namespace, root: pathlib.Path,
         transport_factory: Callable[[str], admin.Transport], io: _Io,
         checkout_system: checkout.System | None, health_system: health.HealthSystem | None) -> int:
    if hasattr(args, "seat_handler"):
        system = checkout.real_system() if checkout_system is None else checkout_system
        return args.seat_handler(args, system, io)
    if hasattr(args, "health_handler"):
        return args.health_handler(args, health.real_system() if health_system is None else health_system, io)
    if hasattr(args, "team_handler"):
        team = admin.load_team(root, args.team)
        return args.team_handler(args, team, transport_factory(team.base_url()), io)
    return args.handler(args, io)


def main(
    argv: Sequence[str] | None = None,
    *,
    root: pathlib.Path = STATE_ROOT,
    transport_factory: Callable[[str], admin.Transport] = admin.http_transport,
    stdin: TextIO | None = None,
    stdout: BinaryIO | None = None,
    stderr: TextIO | None = None,
    checkout_system: checkout.System | None = None,
    health_system: health.HealthSystem | None = None,
) -> int:
    io = _Io(sys.stdin if stdin is None else stdin, sys.stdout.buffer if stdout is None else stdout,
             sys.stderr if stderr is None else stderr)
    try:
        args = build_parser(io.stdout).parse_args(argv)
        return _run(args, pathlib.Path(root), transport_factory, io, checkout_system, health_system)
    except _ParserExit as done:
        return done.status
    except (UsageError, config.UsageError) as exc:
        io.say(str(exc))
        return EXIT_USAGE
    except inbox.Busy as exc:
        io.say(str(exc))
        return EXIT_BUSY
    except (checkout.CheckoutError, config.ConfigError, inbox.StateError, health.HealthError) as exc:
        io.say(str(exc))
        return EXIT_CONFIG
    except admin.Unreachable as exc:
        io.say(str(exc))
        return EXIT_UNREACHABLE
    except (admin.ConfigError, teamfile.TeamFileError, teamfile.StampGroupError, render.RenderError,
            registry.RegistryError) as exc:
        io.say(str(exc))
        return EXIT_CONFIG
    except admin.AdminError as exc:
        io.say(str(exc))
        return EXIT_REFUSED
    except screen.NoEnterError as exc:
        io.say(f"{exc}; the password is set: run human password again for a new one")
        return EXIT_IO
    finally:
        io.stdout.flush()


if __name__ == "__main__":
    sys.exit(main())
