"""Tests for files/home/.local/lib/clean-paste/register-shortcut.py: which keybinding slot it keeps.

The registrar finds its GNOME custom keybinding by the command the slot runs. When the helper is
renamed (Plan 00286: clean-paste became _fd-clean-paste), the slot still runs the old path, so a
search for the new path alone would miss it, allocate a second slot with the same Ctrl+Alt+V, and
leave the old one behind. The former path is therefore searched too, and that slot is rewritten.
The script is deployed as a file, not a helper package, so it is loaded by path.
"""

from __future__ import annotations

import importlib.util
import io
import os
import sys
import unittest
from pathlib import Path
from types import ModuleType
from unittest import mock

SCRIPT = (
    Path(__file__).resolve().parents[3] / "files" / "home" / ".local" / "lib" / "clean-paste" / "register-shortcut.py"
)
BASE = "/org/gnome/settings-daemon/plugins/media-keys/custom-keybindings"
NEW = "/home/user/.local/bin/_fd-clean-paste"
OLD = "/home/user/.local/bin/clean-paste"


def load_script() -> ModuleType:
    name = "register_shortcut_under_test"
    spec = importlib.util.spec_from_file_location(name, SCRIPT)
    if spec is None or spec.loader is None:
        raise ImportError(f"cannot load {SCRIPT}")
    module = importlib.util.module_from_spec(spec)
    sys.modules[name] = module
    spec.loader.exec_module(module)
    return module


rs = load_script()


def slot(n: int) -> str:
    return f"{BASE}/custom{n}/"


class TestTheSlotKept(unittest.TestCase):
    def test_the_slot_running_the_former_path_is_reused(self) -> None:
        commands = {slot(0): "/usr/bin/other", slot(1): OLD}
        self.assertEqual(rs.find_slot(list(commands), commands.get, [NEW, OLD], BASE), slot(1))

    def test_the_slot_running_the_current_path_wins_over_the_former(self) -> None:
        commands = {slot(0): OLD, slot(1): NEW}
        self.assertEqual(rs.find_slot(list(commands), commands.get, [NEW, OLD], BASE), slot(1))

    def test_a_new_slot_is_the_first_unused_one(self) -> None:
        commands = {slot(0): "/usr/bin/other", slot(2): "/usr/bin/another"}
        self.assertEqual(rs.find_slot(list(commands), commands.get, [NEW, OLD], BASE), slot(1))

    def test_no_free_slot_is_none(self) -> None:
        commands = {slot(n): "/usr/bin/other" for n in range(100)}
        self.assertIsNone(rs.find_slot(list(commands), commands.get, [NEW, OLD], BASE))

    def test_an_empty_former_path_matches_nothing(self) -> None:
        commands = {slot(0): ""}
        self.assertEqual(rs.find_slot(list(commands), commands.get, [NEW, ""], BASE), slot(1))


class FakeGsettings:
    """gsettings over a dict: the list key and each slot's keys, as `gsettings get` prints them."""

    def __init__(self, values: dict[tuple[str, str], str]) -> None:
        self.values = values

    def get(self, schema: str, key: str) -> str:
        return self.values.get((schema, key), "''")

    def set(self, schema: str, key: str, value: str) -> None:
        self.values[(schema, key)] = value if key == "custom-keybindings" else repr(value)


class TestTheRenamedHelpersSlotIsRewritten(unittest.TestCase):
    """main() as the play runs it after the rename: the old slot is rewritten, none is added."""

    def test_the_slot_running_the_old_path_now_runs_the_new_one(self) -> None:
        schema = "org.gnome.settings-daemon.plugins.media-keys"
        fake = FakeGsettings(
            {
                (schema, "custom-keybindings"): repr([slot(0)]),
                (rs.slot_schema(slot(0)), "name"): repr("Clean Paste"),
                (rs.slot_schema(slot(0)), "command"): repr(OLD),
                (rs.slot_schema(slot(0)), "binding"): repr("<Primary><Alt>v"),
            }
        )
        env = {
            "CP_BINARY": NEW,
            "CP_FORMER_BINARY": OLD,
            "CP_NAME": "Clean Paste",
            "CP_BINDING": "<Primary><Alt>v",
            "CP_SCHEMA": schema,
            "CP_BASE": BASE,
        }
        with (
            mock.patch.dict(os.environ, env),
            mock.patch.object(rs, "gsettings_get", fake.get),
            mock.patch.object(rs, "gsettings_set", fake.set),
            mock.patch("sys.stdout", new_callable=io.StringIO),
        ):
            self.assertEqual(rs.main(), 0)
        self.assertEqual(fake.values[(schema, "custom-keybindings")], repr([slot(0)]))
        self.assertEqual(fake.values[(rs.slot_schema(slot(0)), "command")], repr(NEW))


if __name__ == "__main__":
    unittest.main()
