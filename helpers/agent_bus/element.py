"""Element Desktop team profiles for a human's desktop user (Plan 00161, DESIGN.md section 8).

Per team, the Flatpak `im.riot.Riot` reads `--profile <team>`'s config from
`~/.var/app/im.riot.Riot/config/Element-<team>/config.json`. This module writes that file
with the locked-down keys of the clients research (subagent-reports/
261006-research-clients-opus-5-5.md §1.4): Element merges a profile's top-level keys over
the bundled element.io config shallowly, so every outbound feature is overridden
explicitly rather than omitted. It also seeds `electron-config.json` with the spell checker
off when that store is absent (Chromium otherwise fetches dictionaries from Google), and
writes a launcher per team.

A human's Element session token lives in that profile, and any process of the same user
can read it. So a user who holds pingbus bundles (`~/.config/pingbus/`, the default
`PINGBUS_HOME`) is refused here, just as `pingbus config check` and `agent-bus-claude`
refuse a `host` member beside a Matrix client profile (`config.MATRIX_CLIENTS`).

Usage, as the human's desktop user, the profiles as JSON on stdin
(`[{"team": ..., "base_url": ..., "server_name": ..., "ca_file": ..., "client": ...,
"lightning_diagnostics": ..., "lightning_look_from": ..., "lightning_tripwire": ...}]`, all
but `team` and `base_url` optional; `lightning_diagnostics`, true only for a Lightning team,
`lightning_look_from`, another Lightning team whose look a new Lightning team's settings are
seeded with, and `lightning_tripwire`, a traced team's memory trip line and limit, are read by
agent-bus-lightning, not here (Plan 00268 Tasks 1.4 and 1.8, Plan 00276); `ca_file` names the team CA on this machine,
for an https team whose homeserver is elsewhere, and is read by the CA tasks, not here;
`client`, `element` (the default) or `lightning`, is the client the team opens in. Only an
Element team gets a profile and launcher; a team declared for Lightning keeps its Element
profile, the human's session, and loses its Element launcher, because a team has one
(Plan 00254 DESIGN-client-choice.md)). Each profile written here holds a marker file naming its
team, which is how a profile is known to be this module's and not the human's own. A marked
profile of a team no longer declared that has no launcher (the team was last declared for
another client) is never removed, as it may hold a signed-in session: apply names it on a
KEPT<TAB><path> line for the owner to delete (issue #299):

    python3 -m helpers.agent_bus.element check   # validate and refuse; writes nothing
    python3 -m helpers.agent_bus.element apply   # write; prints CHANGED<TAB><path>, KEPT<TAB><path>

Exit 78 on any refusal, with the reason on stderr.
"""

from __future__ import annotations

import argparse
import ipaddress
import json
import os
import pathlib
import pwd
import re
import shutil
import stat
import sys
import urllib.parse
from collections.abc import Callable, Sequence
from dataclasses import dataclass

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[2]))

from helpers.agent_bus import teamfile
from helpers.pingbus import config, protocol
from helpers.stdin_text import stdin_text

FLATPAK_APP = "im.riot.Riot"
PROFILE_PARENT = pathlib.PurePosixPath(config.ELEMENT_FLATPAK_DIR) / "config"
PROFILE_PREFIX = "Element-"
CONFIG_FILE = "config.json"
#: The file in each profile this module writes, holding its team's name and a newline.
MARKER_FILE = "agent-bus-team"
ELECTRON_STORE_FILE = "electron-config.json"
SPELLCHECK_SEED = {"spellCheckerEnabled": False}
APPLICATIONS_DIR = pathlib.PurePosixPath(".local/share/applications")

PROFILE_KEYS = frozenset({"team", "base_url", "server_name", "ca_file", "client",
                          "lightning_diagnostics", "lightning_look_from", "lightning_tripwire"})
REQUIRED_PROFILE_KEYS = ("team", "base_url")
#: The Matrix client a team opens in (Plan 00254 DESIGN-client-choice.md). Only an Element team
#: is written here; a Lightning team's is src-go/cmd/agent-bus-lightning's.
CLIENT_ELEMENT = "element"
CLIENT_LIGHTNING = "lightning"
CLIENTS = (CLIENT_ELEMENT, CLIENT_LIGHTNING)

DIR_MODE = 0o700
PRIVATE_MODE = 0o600
LAUNCHER_MODE = 0o644
CHANGED_MARKER = "CHANGED\t"
KEPT_MARKER = "KEPT\t"


class ElementError(Exception):
    """Refused: the message names the team and key at fault, never a value."""

    EXIT_CODE = 78


@dataclass(frozen=True)
class Profile:
    team: str
    base_url: str
    server_name: str
    # Where this machine holds the team's CA when the homeserver is elsewhere (Plan 00254 Task
    # 4.4). The CA tasks read it; Element's own config does not change.
    ca_file: str | None = None
    client: str = CLIENT_ELEMENT
    # The Lightning team whose look a new instance of this one is seeded with (Plan 00276);
    # agent-bus-lightning reads it.
    lightning_look_from: str | None = None

    @property
    def host(self) -> str:
        """The homeserver's host, unbracketed: where an accidental Jitsi call stays."""
        return urllib.parse.urlsplit(self.base_url).hostname or ""


def _ip_hosts(value: str) -> tuple[str, ...]:
    """The URL's host when it is a canonical IP literal: plain HTTP is allowed only to
    an address (`<bus_ip>` or `<wg_ip>`, DESIGN.md section 3.3), never to a name."""
    try:
        host = urllib.parse.urlsplit(value).hostname
    except ValueError:
        return ()
    if not host or "%" in host:
        return ()
    try:
        return (str(ipaddress.ip_address(host)),)
    except ValueError:
        return ()


def _parse_one(position: int, data: object) -> Profile:
    if not isinstance(data, dict):
        raise ElementError(f"profile {position}: must be an object")
    if set(data) - PROFILE_KEYS:
        raise ElementError(f"profile {position}: the only keys are {', '.join(sorted(PROFILE_KEYS))}")
    for key in REQUIRED_PROFILE_KEYS:
        if key not in data:
            raise ElementError(f"profile {position}: {key} is required")
    team = data["team"]
    if not protocol.is_team_name(team):
        raise ElementError(f"profile {position}: team must match {protocol.TEAM_NAME_PATTERN}")

    def refuse(key: str, why: str) -> ElementError:
        return ElementError(f"team {team}: {key} {why}")

    base_url = data["base_url"]
    try:
        config.check_base_url(base_url, _ip_hosts(base_url) if isinstance(base_url, str) else (),
                              refuse)
    except ValueError:
        raise refuse("base_url", "is not a URL") from None
    try:
        server_name = teamfile.check_server_name(
            data.get("server_name", team + teamfile.SERVER_NAME_SUFFIX))
    except teamfile.TeamFileError as exc:
        raise ElementError(f"team {team}: {exc}") from None
    ca_file = data.get("ca_file")
    if ca_file is not None:
        _check_ca_file(ca_file, base_url, refuse)
    client = data.get("client", CLIENT_ELEMENT)
    if not isinstance(client, str) or client not in CLIENTS:
        raise refuse("client", f"must be one of {', '.join(CLIENTS)}")
    _check_diagnostics(data, client, refuse)
    look_from = _check_look_from(data, team, client, refuse)
    _check_tripwire(data, _diagnostics_of(data, client), refuse)
    return Profile(team=team, base_url=base_url, server_name=server_name, ca_file=ca_file,
                   client=client, lightning_look_from=look_from)


def _check_look_from(data: dict, team: str, client: str,
                     refuse: Callable[[str, str], ElementError]) -> str | None:
    """lightning_look_from (Plan 00276), when named, is another team's name, on a Lightning
    team; that the team is listed for Lightning is parse_profiles' check."""
    if "lightning_look_from" not in data:
        return None
    named = data["lightning_look_from"]
    if not protocol.is_team_name(named):
        raise refuse("lightning_look_from", f"must name a team ({protocol.TEAM_NAME_PATTERN})")
    if client != CLIENT_LIGHTNING:
        raise refuse("lightning_look_from", f"is only for a team whose client is {CLIENT_LIGHTNING}")
    if named == team:
        raise refuse("lightning_look_from", "must name another team")
    return named


_TEAM_DEFAULTS = pathlib.Path(__file__).resolve().parents[2] / "vars" / "lightning-team-defaults.json"


def default_diagnostics() -> bool:
    """The shared default of lightning_diagnostics for a Lightning team that names none: the
    value in vars/lightning-team-defaults.json, the one home the plays and the Go tests read too
    (issue 604)."""
    value = json.loads(_TEAM_DEFAULTS.read_text(encoding="utf-8")).get("lightning_diagnostics")
    if not isinstance(value, bool):
        raise ElementError(f"{_TEAM_DEFAULTS}: lightning_diagnostics must be true or false")
    return value


def _diagnostics_of(data: dict, client: str) -> bool:
    """A team's lightning_diagnostics as the Go validator reads it: its own key, else the shared
    default for a Lightning team and false for an Element team."""
    if "lightning_diagnostics" in data:
        return data["lightning_diagnostics"] is True
    return client == CLIENT_LIGHTNING and default_diagnostics()


def _check_diagnostics(data: dict, client: str,
                       refuse: Callable[[str, str], ElementError]) -> None:
    """lightning_diagnostics (Plan 00268 Task 1.4), the shared default when absent on a Lightning
    team, is true or false, and true only for a Lightning team: agent-bus-lightning reads it, so
    nothing here acts on it."""
    if "lightning_diagnostics" not in data:
        return
    on = data["lightning_diagnostics"]
    if not isinstance(on, bool):
        raise refuse("lightning_diagnostics", "must be true or false")
    if on and client != CLIENT_LIGHTNING:
        raise refuse("lightning_diagnostics", f"is only for a team whose client is {CLIENT_LIGHTNING}")


# A tripwire size: a whole number of M or G (src-go/internal/lightning/watch ParseSize).
_TRIPWIRE_SIZE = re.compile(r"([1-9][0-9]{0,6})([MG])")
_TRIPWIRE_MIN_MARGIN = 1 << 30


def _tripwire_size(value: object) -> int | None:
    if not isinstance(value, str):
        return None
    m = _TRIPWIRE_SIZE.fullmatch(value)
    if m is None:
        return None
    return int(m.group(1)) << (30 if m.group(2) == "G" else 20)


def _check_tripwire(data: dict, diagnostics: bool,
                    refuse: Callable[[str, str], ElementError]) -> None:
    """lightning_tripwire (Plan 00268 Task 1.8), when named, is an object of exactly trip and
    max, each a whole number of M or G, max at least 1G above trip, on a team whose
    lightning_diagnostics is true: agent-bus-lightning reads it (entries.go checkTripwire)."""
    if "lightning_tripwire" not in data:
        return
    if not diagnostics:
        raise refuse("lightning_tripwire", "is only for a team whose lightning_diagnostics is true")
    tripwire = data["lightning_tripwire"]
    if not isinstance(tripwire, dict) or set(tripwire) != {"trip", "max"}:
        raise refuse("lightning_tripwire", "must be an object of exactly trip and max")
    trip = _tripwire_size(tripwire["trip"])
    if trip is None:
        raise refuse("lightning_tripwire", "trip must be a whole number of M or G, such as 3G")
    hard = _tripwire_size(tripwire["max"])
    if hard is None:
        raise refuse("lightning_tripwire", "max must be a whole number of M or G, such as 4G")
    if hard - trip < _TRIPWIRE_MIN_MARGIN:
        raise refuse("lightning_tripwire",
                     "max must be at least 1G above trip, so the capture is done before the kill")


def _check_ca_file(ca_file: object, base_url: str,
                   refuse: Callable[[str, str], ElementError]) -> None:
    """A team's CA file is an absolute, plain path to a file, and only an https team has one."""
    if urllib.parse.urlsplit(base_url).scheme != "https":
        raise refuse("ca_file", "is only for a team whose base_url is https")
    if not isinstance(ca_file, str) or not ca_file.startswith("/") or ca_file.endswith("/"):
        raise refuse("ca_file", "must be an absolute path to a file")
    if any(ch in ca_file for ch in "\x00\n\r") or ".." in pathlib.PurePosixPath(ca_file).parts:
        raise refuse("ca_file", "must be a plain path, with no parent step or control character")


def parse_profiles(data: object) -> tuple[Profile, ...]:
    """Validate the decoded profile list; raise ElementError at the first broken rule."""
    if not isinstance(data, list):
        raise ElementError("profiles: must be a JSON array")
    profiles = tuple(_parse_one(position, entry) for position, entry in enumerate(data, start=1))
    teams = [p.team for p in profiles]
    if len(set(teams)) != len(teams):
        raise ElementError("profiles: a team is listed more than once")
    lightning = {p.team for p in profiles if p.client == CLIENT_LIGHTNING}
    for p in profiles:
        if p.lightning_look_from is not None and p.lightning_look_from not in lightning:
            raise ElementError(f"team {p.team}: lightning_look_from must name a team listed for "
                               f"{CLIENT_LIGHTNING}")
    return profiles


def config_json(profile: Profile) -> dict:
    """The profile's `config.json`: the clients research §1.4, key for key."""
    return {
        "default_server_config": {
            "m.homeserver": {"base_url": profile.base_url, "server_name": profile.server_name},
        },
        "disable_custom_urls": True,
        "disable_guests": True,
        "disable_3pid_login": True,
        "disable_login_language_selector": True,
        "enable_client_well_known_lookups": False,
        "update_base_url": None,
        "integrations_ui_url": None,
        "integrations_rest_url": None,
        "integrations_widgets_urls": [],
        "bug_report_endpoint_url": None,
        "posthog": None,
        "sentry": None,
        "privacy_policy_url": None,
        "terms_and_conditions_links": [],
        "map_style_url": None,
        # An object default that cannot be nulled; pointed at the homeserver's host.
        "jitsi": {"preferred_domain": profile.host},
        "element_call": {"disable": True},
        "features": {
            "feature_video_rooms": False,
            "feature_group_calls": False,
            "feature_element_call_video_rooms": False,
        },
        "room_directory": {"servers": [profile.server_name]},
        "show_labs_settings": False,
        "mobile_guide_toast": False,
        "setting_defaults": {
            "UIFeature.urlPreviews": False,
            "UIFeature.voip": False,
            "UIFeature.widgets": False,
            "UIFeature.locationSharing": False,
            "UIFeature.identityServer": False,
            "UIFeature.thirdPartyId": False,
            "UIFeature.registration": False,
            "UIFeature.passwordReset": False,
            "UIFeature.deactivate": False,
            "UIFeature.feedback": False,
            "UIFeature.shareSocial": False,
            "UIFeature.allowCreatingPublicRooms": False,
            "UIFeature.allowCreatingPublicSpaces": False,
            "fallbackICEServerAllowed": False,
        },
    }


def launcher_text(profile: Profile) -> str:
    return (
        "[Desktop Entry]\n"
        "Type=Application\n"
        f"Name={profile.team} team (Element)\n"
        f"Comment=Watch and command the {profile.team} agent team\n"
        f"{_exec_line(profile.team)}"
        f"Icon={FLATPAK_APP}\n"
        "Terminal=false\n"
        "Categories=Network;InstantMessaging;\n"
    )


def profile_dir(home: pathlib.Path, team: str) -> pathlib.Path:
    return home / PROFILE_PARENT / f"{PROFILE_PREFIX}{team}"


def launcher_path(home: pathlib.Path, team: str) -> pathlib.Path:
    return home / APPLICATIONS_DIR / f"agent-bus-{team}-element.desktop"


def pingbus_dir(home: pathlib.Path) -> pathlib.Path:
    return config.resolve_home({"HOME": str(home)})


def check_user(home: pathlib.Path) -> None:
    """Refuse a user who holds pingbus bundles. Anything at the path counts, a dangling
    symlink included; a path that cannot be looked at is a refusal, not a pass. The one
    exception is what `cc --teams` leaves there: the owner's acceptance of a seat beside
    Element and nothing else, judged as pingbus judges it (its seats' bundles live in the
    checkout, not here)."""
    path = pingbus_dir(home)
    try:
        os.lstat(path)
        entries = os.listdir(path) if path.is_dir() and not path.is_symlink() else None
    except FileNotFoundError:
        return
    except OSError as exc:
        raise ElementError(f"{path} cannot be checked for pingbus bundles ({exc.strerror})") from None
    if entries == [config.ELEMENT_ACCEPTED_FILE]:
        if config.accepted_clients(home, os.getuid()) is not None:
            return
        raise ElementError(
            f"{path} holds only the Matrix consent record, and the acceptance record is not valid "
            "(it must be a regular file owned by this user, readable by no one else, in a "
            "directory this user owns, holding a consent record pingbus can read); remove it and rerun "
            "cc --teams to write it again"
        )
    raise ElementError(
        f"{path} exists: this user holds pingbus bundles, so no Element session may live "
        "beside them; configure Element for a human user, never an agent user"
    )


def _dumps(value: object) -> bytes:
    return (json.dumps(value, indent=2) + "\n").encode("utf-8")


def _ensure_dir(path: pathlib.Path, mode: int, changed: list[pathlib.Path]) -> None:
    try:
        st = os.lstat(path)
    except FileNotFoundError:
        path.mkdir(mode=mode, parents=True)
        os.chmod(path, mode)
        return
    if not stat.S_ISDIR(st.st_mode):
        raise ElementError(f"{path} is not a directory")
    if stat.S_IMODE(st.st_mode) != mode:
        os.chmod(path, mode)
        changed.append(path)


def _write(path: pathlib.Path, content: bytes, mode: int, changed: list[pathlib.Path],
           *, only_if_absent: bool = False) -> None:
    """Write atomically, and only when the content or mode differs. A symlink or other
    non-regular file at the path is refused, never followed."""
    try:
        st = os.lstat(path)
    except FileNotFoundError:
        st = None
    if st is not None:
        if not stat.S_ISREG(st.st_mode):
            raise ElementError(f"{path} is not a regular file")
        if only_if_absent:
            return
        if stat.S_IMODE(st.st_mode) == mode and path.read_bytes() == content:
            return
    tmp = path.with_name(f".{path.name}.tmp-{os.getpid()}")
    fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_EXCL | os.O_NOFOLLOW, mode)
    try:
        with os.fdopen(fd, "wb") as handle:
            os.fchmod(handle.fileno(), mode)
            handle.write(content)
        os.replace(tmp, path)
    except BaseException:
        tmp.unlink(missing_ok=True)
        raise
    changed.append(path)


_LAUNCHER_NAME = re.compile(r"agent-bus-(.+)-element\.desktop")


def _exec_line(team: str) -> str:
    return f"Exec=flatpak run {FLATPAK_APP} --profile {team}\n"


def stale_teams(home: pathlib.Path, declared: Sequence[str]) -> list[str]:
    """The teams whose launcher this module wrote (its name, a team name, a regular file holding
    the Exec line launcher_text writes) that are not declared. A profile with no such launcher,
    the human's own, is never one; a declared team never is."""
    apps = home / APPLICATIONS_DIR
    if not apps.is_dir():
        return []
    stale = []
    for path in sorted(apps.iterdir()):
        match = _LAUNCHER_NAME.fullmatch(path.name)
        if match is None or match.group(1) in declared or not protocol.is_team_name(match.group(1)):
            continue
        if _is_ours(path, match.group(1)):
            stale.append(match.group(1))
    return stale


def _is_ours(launcher: pathlib.Path, team: str) -> bool:
    """A regular file, never through a link, holding the Exec line launcher_text writes."""
    if launcher.is_symlink() or not launcher.is_file():
        return False
    return _exec_line(team) in launcher.read_text(encoding="utf-8")


def prune(home: pathlib.Path, declared: Sequence[str]) -> list[pathlib.Path]:
    """Remove the launcher and the profile of every stale team; return the paths removed. Every
    profile is checked before anything is removed: one that is not a real directory is refused."""
    stale = stale_teams(home, declared)
    for team in stale:
        pdir = profile_dir(home, team)
        if pdir.is_symlink() or (pdir.exists() and not pdir.is_dir()):
            raise ElementError(f"{pdir} is not a directory; team {team} is no longer declared, so remove it by hand")
    removed: list[pathlib.Path] = []
    for team in stale:
        launcher = launcher_path(home, team)
        launcher.unlink()
        removed.append(launcher)
        pdir = profile_dir(home, team)
        if pdir.exists():
            shutil.rmtree(pdir)
            removed.append(pdir)
    return removed


def _marker_text(team: str) -> bytes:
    return f"{team}\n".encode("utf-8")


def _is_marked(pdir: pathlib.Path, team: str) -> bool:
    """A real profile directory holding the marker, a regular file naming team; never through
    a link."""
    if pdir.is_symlink() or not pdir.is_dir():
        return False
    marker = pdir / MARKER_FILE
    if marker.is_symlink() or not marker.is_file():
        return False
    return marker.read_bytes() == _marker_text(team)


def _adopt(home: pathlib.Path, profile: Profile, changed: list[pathlib.Path]) -> None:
    """Mark the profile of a team declared for another client when it holds no marker and its
    config.json is the one this module writes for the team: a profile written before the marker
    existed. Any other profile is left as it is."""
    pdir = profile_dir(home, profile.team)
    config_path = pdir / CONFIG_FILE
    if pdir.is_symlink() or not pdir.is_dir() or (pdir / MARKER_FILE).exists():
        return
    if config_path.is_symlink() or not config_path.is_file():
        return
    if config_path.read_bytes() == _dumps(config_json(profile)):
        _write(pdir / MARKER_FILE, _marker_text(profile.team), PRIVATE_MODE, changed)


def kept_profiles(home: pathlib.Path, declared: Sequence[str]) -> list[pathlib.Path]:
    """The marked profiles of teams not declared, in name order. prune has already removed
    those that had this module's launcher, so these are kept for the owner to delete."""
    parent = home / PROFILE_PARENT
    if not parent.is_dir():
        return []
    kept = []
    for pdir in sorted(parent.iterdir()):
        if not pdir.name.startswith(PROFILE_PREFIX):
            continue
        team = pdir.name[len(PROFILE_PREFIX):]
        if team in declared or not protocol.is_team_name(team):
            continue
        if _is_marked(pdir, team):
            kept.append(pdir)
    return kept


def apply(home: pathlib.Path, profiles: Sequence[Profile]) -> list[pathlib.Path]:
    """Write the profile, marker and launcher of every Element team, then remove those of teams
    no longer declared (prune), and the launcher of each team declared for another client, whose
    profile is kept (and marked, when it is ours from before the marker); return the paths
    changed, in order."""
    check_user(home)
    changed: list[pathlib.Path] = []
    for profile in profiles:
        if profile.client != CLIENT_ELEMENT:
            continue
        pdir = profile_dir(home, profile.team)
        _ensure_dir(pdir, DIR_MODE, changed)
        _write(pdir / CONFIG_FILE, _dumps(config_json(profile)), PRIVATE_MODE, changed)
        _write(pdir / ELECTRON_STORE_FILE, _dumps(SPELLCHECK_SEED), PRIVATE_MODE, changed,
               only_if_absent=True)
        _write(pdir / MARKER_FILE, _marker_text(profile.team), PRIVATE_MODE, changed)
        launcher = launcher_path(home, profile.team)
        launcher.parent.mkdir(parents=True, exist_ok=True)
        _write(launcher, launcher_text(profile).encode("utf-8"), LAUNCHER_MODE, changed)
    changed.extend(prune(home, [profile.team for profile in profiles]))
    for profile in profiles:
        if profile.client == CLIENT_ELEMENT:
            continue
        _adopt(home, profile, changed)
        launcher = launcher_path(home, profile.team)
        if _is_ours(launcher, profile.team):
            launcher.unlink()
            changed.append(launcher)
    return changed


def _running_home() -> pathlib.Path:
    return pathlib.Path(pwd.getpwuid(os.geteuid()).pw_dir)


def main(argv: Sequence[str] | None = None) -> int:
    parser = argparse.ArgumentParser(prog="python3 -m helpers.agent_bus.element")
    parser.add_argument("action", choices=("check", "apply"))
    args = parser.parse_args(argv)
    try:
        if os.geteuid() == 0:
            raise ElementError("run as the human's desktop user, not root")
        home = _running_home()
        try:
            data = teamfile.decode_strict_json(stdin_text.read(sys.stdin, prog=parser.prog))
        except ValueError as exc:
            raise ElementError(f"profiles: not valid JSON ({exc})") from None
        profiles = parse_profiles(data)
        if args.action == "check":
            check_user(home)
            return 0
        for path in apply(home, profiles):
            print(f"{CHANGED_MARKER}{path}")
        for path in kept_profiles(home, [profile.team for profile in profiles]):
            print(f"{KEPT_MARKER}{path}")
    except ElementError as exc:
        print(f"agent-bus element: {exc}", file=sys.stderr)
        return ElementError.EXIT_CODE
    return 0


if __name__ == "__main__":
    sys.exit(main())
