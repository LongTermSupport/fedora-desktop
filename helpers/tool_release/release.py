"""Which release of one of our own tools a play installs (Plan 00299 Task 2.3).

While `tool_ranges_enabled` in vars/tool-ranges.yml is false, or that file does not exist, it is
the tool's `.pin` file and the lock is never opened. When it is true, it is the host's lock,
written by `scripts/tool-versions.bash`, given back in the pin's own shape so the tasks that read
it are the same in both states.

Only an entry whose probes passed is installed. The update command sets PENDING_ENV for the play
runs that install the entry it is trying, and nothing else may.
"""

from __future__ import annotations

import json
import re
from collections.abc import Callable, Mapping
from pathlib import Path
from typing import Any

PENDING_ENV = "TOOL_VERSIONS_PENDING"
RANGES = "vars/tool-ranges.yml"
SWITCH = "tool_ranges_enabled"

LOCK = Path("/var/local/fedora-desktop/tool-lock.json")

# Per tool: the pin's keys for what a lock entry holds under one name for every tool; and
# the pin's other keys, which the plays read and an entry's facts must therefore all give. A pin's
# path is named by the plays only: named here, both pins would be inputs of every play.
TOOLS = {
    "ccy": (
        {"version": "ccy_version", "commit": "ccy_source_commit", "sums": "ccy_sha256"},
        ("ccy_container_version", "ccy_image_go", "ccy_lib_commands", "ccy_libs", "ccy_teamchat_version"),
    ),
    "teamchat": (
        {"version": "teamchat_version", "commit": "teamchat_source_commit", "sums": "teamchat_sha256"},
        ("teamchat_source_digest",),
    ),
}

_VERSION = re.compile(r"[0-9]+\.[0-9]+\.[0-9]+")


class ToolReleaseError(Exception):
    """The release to install cannot be told; the play must stop."""


def for_pin(
    pin: Path, root: Path, env: Mapping[str, str], load_yaml: Callable[[str], Any], lock: Path = LOCK
) -> dict[str, Any]:
    """The release, in the pin's shape, of the tool whose pin this is: `<tool>-release.pin`."""
    tool = pin.name.removesuffix("-release.pin")
    if tool not in TOOLS or tool == pin.name or not pin.resolve().is_relative_to(root.resolve()):
        raise ToolReleaseError(f"{pin} is no tool's pin in {root}; the tools are {', '.join(sorted(TOOLS))}")
    names, wanted = TOOLS[tool]
    if _switched_on(root / RANGES, load_yaml):
        entry = _entry(lock, tool, _pending_wanted(env))
        if entry is not None:
            missing = sorted(set(wanted) - set(entry.get("facts", {})))
            if missing:
                raise ToolReleaseError(f"{lock}: {tool} {entry['version']} does not say {', '.join(missing)}")
            return _in_pin_shape(entry, names, lock)
    text = _read(pin)
    if text is None:
        raise ToolReleaseError(f"{tool} has no entry in {lock} and no {pin}: nothing says which release to install")
    return _mapping(text, pin, load_yaml)


def _switched_on(path: Path, load_yaml: Callable[[str], Any]) -> bool:
    text = _read(path)
    if text is None:
        return False
    value = _mapping(text, path, load_yaml).get(SWITCH)
    if not isinstance(value, bool):
        raise ToolReleaseError(f"{path}: {SWITCH} must be true or false")
    return value


def _pending_wanted(env: Mapping[str, str]) -> bool:
    value = env.get(PENDING_ENV, "")
    if value not in ("", "1"):
        raise ToolReleaseError(f"{PENDING_ENV} is {value!r}; only the update command sets it, to 1")
    return value == "1"


def _entry(lock: Path, tool: str, pending_wanted: bool) -> dict[str, Any] | None:
    text = _read(lock)
    if text is None:
        return None
    states = _mapping(text, lock, json.loads)
    if tool not in states:
        return None
    state = states[tool]
    if not isinstance(state, dict):
        raise ToolReleaseError(f"{lock}: {tool} is not an object")
    wanted = ("pending", "confirmed") if pending_wanted else ("confirmed",)
    for name in wanted:
        if name in state:
            return _checked(state[name], f"{lock}: {tool}'s {name} entry")
    return None


def _checked(entry: Any, where: str) -> dict[str, Any]:
    if not isinstance(entry, dict):
        raise ToolReleaseError(f"{where} is not an object")
    version, sums, facts = entry.get("version"), entry.get("sums"), entry.get("facts", {})
    if not isinstance(version, str) or not _VERSION.fullmatch(version):
        raise ToolReleaseError(f"{where} has no version")
    if not isinstance(entry.get("commit"), str) or not isinstance(sums, dict) or not sums:
        raise ToolReleaseError(f"{where} has no commit or no sums")
    if not isinstance(facts, dict):
        raise ToolReleaseError(f"{where}: its facts are not an object")
    return entry


def _in_pin_shape(entry: dict[str, Any], names: dict[str, str], lock: Path) -> dict[str, Any]:
    shaped = {names["version"]: "v" + entry["version"], names["commit"]: entry["commit"], names["sums"]: entry["sums"]}
    facts = entry.get("facts", {})
    clash = sorted(set(facts) & set(shaped))
    if clash:
        raise ToolReleaseError(f"{lock}: a fact may not replace {', '.join(clash)}")
    return {**shaped, **facts}


def _read(path: Path) -> str | None:
    """The file's text, None only when there is no such file."""
    try:
        return path.read_text(encoding="utf-8")
    except FileNotFoundError:
        return None
    except (OSError, UnicodeDecodeError) as err:
        raise ToolReleaseError(f"{path} cannot be read: {err}") from err


def _mapping(text: str, path: Path, load: Callable[[str], Any]) -> dict[str, Any]:
    try:
        value = load(text)
    except ValueError as err:
        raise ToolReleaseError(f"{path} cannot be parsed ({SWITCH} and the lock are read strictly): {err}") from err
    if not isinstance(value, dict):
        raise ToolReleaseError(f"{path} is not a mapping (a range file holds {SWITCH}, a lock its tools)")
    return value
