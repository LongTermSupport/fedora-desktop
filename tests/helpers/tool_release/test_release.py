"""What a play reads as a tool's release: the pin while the switch is off, the host's lock when on."""

from __future__ import annotations

import json
import os
import sys
import tempfile
import unittest
from pathlib import Path

sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "..", ".."))

from helpers.tool_release.release import PENDING_ENV, TOOLS, ToolReleaseError, for_pin

SUM = "a" * 64
COMMIT = "b" * 40
PIN = {
    "ccy": {"ccy_version": "v0.1.75", "ccy_source_commit": COMMIT, "ccy_sha256": {"ccy-linux-arm64": SUM}},
    "teamchat": {"teamchat_version": "v0.2.0", "teamchat_source_digest": COMMIT},
}
ON = '{"tool_ranges_enabled": true}'
PIN_PATHS = {
    "ccy": "files/usr/local/share/ccy/ccy-release.pin",
    "teamchat": "files/usr/local/share/teamchat/teamchat-release.pin",
}


CHECKOUT = Path(__file__).resolve().parents[3]
# What each tool's pin says beyond version, commit and sums.
FACTS = {
    "ccy": {
        "ccy_container_version": "2.84.744",
        "ccy_image_go": "1.27.5",
        "ccy_lib_commands": {},
        "ccy_libs": ["a.bash"],
        "ccy_teamchat_version": "v0.2.0",
    },
    "teamchat": {"teamchat_source_digest": COMMIT},
}


def entry(version, tool="ccy", **more):
    facts = {**FACTS[tool], **more}
    return {"version": version, "commit": COMMIT, "key": "release", "sums": {"ccy-linux-arm64": SUM}, "facts": facts}


class ToolReleaseTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.root = Path(folder.name)
        self.lock = self.root / "lock.json"
        for tool, path in PIN_PATHS.items():
            (self.root / path).parent.mkdir(parents=True)
            (self.root / path).write_text(json.dumps(PIN[tool]), encoding="utf-8")

    def ranges(self, text):
        (self.root / "vars").mkdir(exist_ok=True)
        (self.root / "vars/tool-ranges.yml").write_text(text, encoding="utf-8")

    def write_lock(self, tools):
        self.lock.write_text(json.dumps(tools), encoding="utf-8")

    def read(self, tool="ccy", env=None):
        return for_pin(self.root / PIN_PATHS[tool], self.root, env or {}, json.loads, self.lock)

    def refused(self, words, **kwargs):
        with self.assertRaises(ToolReleaseError) as caught:
            self.read(**kwargs)
        self.assertIn(words, str(caught.exception))

    def test_no_range_file_reads_the_pin_and_never_the_lock(self):
        self.lock.write_text("not json", encoding="utf-8")
        self.assertEqual(self.read()["ccy_version"], "v0.1.75")
        self.assertEqual(self.read("teamchat")["teamchat_version"], "v0.2.0")

    def test_switch_off_reads_the_pin_and_never_the_lock(self):
        self.ranges('{"tool_ranges_enabled": false, "tools": []}')
        self.write_lock({"ccy": {"confirmed": entry("0.1.80")}})
        self.assertEqual(self.read()["ccy_version"], "v0.1.75")

    def test_a_switch_that_is_not_true_or_false_is_refused(self):
        for text in ('{"tools": []}', '{"tool_ranges_enabled": "false"}', '{"tool_ranges_enabled": null}', "[]", "{"):
            with self.subTest(text=text):
                self.ranges(text)
                self.refused("tool_ranges_enabled")

    def test_switch_on_reads_the_confirmed_entry_in_the_pins_shape(self):
        self.ranges(ON)
        self.write_lock({"ccy": {"confirmed": entry("0.1.80", ccy_libs=["b.bash"])}})
        self.assertEqual(
            self.read(),
            {
                "ccy_version": "v0.1.80",
                "ccy_source_commit": COMMIT,
                "ccy_sha256": {"ccy-linux-arm64": SUM},
                **FACTS["ccy"],
                "ccy_libs": ["b.bash"],
            },
        )

    def test_an_entry_that_lacks_a_value_the_plays_read_is_refused_by_name(self):
        self.ranges(ON)
        short = entry("0.2.1", tool="teamchat")
        del short["facts"]
        self.write_lock({"teamchat": {"confirmed": short}})
        self.refused("teamchat 0.2.1 does not say teamchat_source_digest", tool="teamchat")

    def test_a_pin_is_known_by_its_path_in_this_checkout_only(self):
        pin = self.root / PIN_PATHS["ccy"]
        self.assertEqual(for_pin(pin, self.root, {}, json.loads, self.lock)["ccy_version"], "v0.1.75")
        others = [self.root / name for name in ("else.pin", "fzf-release.pin", "ccy")]
        for other in (*others, Path("/elsewhere") / PIN_PATHS["ccy"]):
            with self.subTest(pin=other), self.assertRaises(ToolReleaseError):
                for_pin(other, self.root, {}, json.loads, self.lock)

    def test_a_checkout_reached_through_a_link_is_this_checkout(self):
        link = self.root / "link"
        link.symlink_to(self.root)
        read = for_pin(link / PIN_PATHS["ccy"], self.root, {}, json.loads, self.lock)
        self.assertEqual(read["ccy_version"], "v0.1.75")

    def test_every_key_of_the_real_pins_has_its_place_in_a_lock_entry(self):
        for tool, (names, wanted) in TOOLS.items():
            text = (CHECKOUT / PIN_PATHS[tool]).read_text(encoding="utf-8")
            keys = {line.split(":")[0] for line in text.splitlines() if line[:1].isalpha()}
            known = {*names.values(), *wanted} - ({"teamchat_source_commit"} if tool == "teamchat" else set())
            self.assertEqual(keys, known, tool)

    def test_a_pending_entry_is_read_only_when_the_update_command_says_so(self):
        self.ranges(ON)
        self.write_lock({"ccy": {"confirmed": entry("0.1.80"), "pending": entry("0.1.81")}})
        self.assertEqual(self.read()["ccy_version"], "v0.1.80")
        self.assertEqual(self.read(env={PENDING_ENV: "1"})["ccy_version"], "v0.1.81")
        self.refused(PENDING_ENV, env={PENDING_ENV: "yes"})

    def test_under_the_update_command_a_tool_with_nothing_pending_keeps_its_confirmed_entry(self):
        self.ranges(ON)
        self.write_lock({"ccy": {"confirmed": entry("0.1.80")}})
        self.assertEqual(self.read(env={PENDING_ENV: "1"})["ccy_version"], "v0.1.80")

    def test_switch_on_with_no_lock_or_no_entry_reads_the_pin(self):
        self.ranges(ON)
        self.assertEqual(self.read()["ccy_version"], "v0.1.75")
        self.write_lock({"teamchat": {"confirmed": entry("0.2.1")}})
        self.assertEqual(self.read()["ccy_version"], "v0.1.75")
        self.write_lock({"ccy": {"held": ["0.1.79"]}})
        self.assertEqual(self.read()["ccy_version"], "v0.1.75")

    def test_only_a_pending_entry_is_never_installed_by_a_plain_play_run(self):
        self.ranges(ON)
        self.write_lock({"ccy": {"pending": entry("0.1.81")}})
        self.assertEqual(self.read()["ccy_version"], "v0.1.75")

    def test_neither_lock_entry_nor_pin_is_an_error_naming_the_tool(self):
        self.ranges(ON)
        (self.root / PIN_PATHS["ccy"]).unlink()
        self.refused("ccy")

    def test_a_damaged_lock_is_refused_and_never_read_as_no_lock(self):
        self.ranges(ON)
        broken = [
            "not json",
            "[]",
            "null",
            '{"ccy": null}',
            '{"ccy": {"confirmed": []}}',
            '{"ccy": {"confirmed": {"version": "0.1.80"}}}',
        ]
        for text in broken:
            with self.subTest(text=text):
                self.lock.write_text(text, encoding="utf-8")
                self.refused(str(self.lock))

    def test_an_unreadable_lock_is_an_error(self):
        self.ranges(ON)
        self.lock.mkdir()
        self.refused(str(self.lock))

    def test_a_fact_may_not_replace_what_was_verified(self):
        self.ranges(ON)
        self.write_lock({"ccy": {"confirmed": entry("0.1.80", ccy_version="v9.9.9")}})
        self.refused("ccy_version")


if __name__ == "__main__":
    unittest.main()
