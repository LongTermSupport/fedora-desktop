"""lookup('tool_release', <pin>) templated by the real ansible, which finds it through ansible.cfg.

No playbook runs: ansible's own Templar evaluates the plays' expression over a checkout made here.
What the switched-on state gives is test_release.py's: it reads the host's lock.
"""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import sys
import tempfile
import textwrap
import unittest
from pathlib import Path

sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "..", ".."))

from helpers.self_update import affected_plays

CHECKOUT = Path(__file__).resolve().parents[3]
PINS = {
    "ccy": "files/usr/local/share/ccy/ccy-release.pin",
    "teamchat": "files/usr/local/share/teamchat/teamchat-release.pin",
}
READER = ("lookup_plugins/tool_release.py", "helpers/tool_release/release.py")
PLAYS = (
    "play-claude-yolo.yml", "play-claude-code-consumer.yml", "play-teamchat.yml",
    "optional/common/play-podfreeze.yml", "optional/common/play-lxcfreeze.yml",
)

PROBE = textwrap.dedent(
    """
    import json, sys
    from ansible.parsing.dataloader import DataLoader
    from ansible.plugins.loader import init_plugin_loader
    from ansible.template import Templar, trust_as_template

    init_plugin_loader()
    root = sys.argv[1]
    templar = Templar(loader=DataLoader(), variables={"root_dir": root})
    out = []
    for expression in json.load(sys.stdin):
        try:
            out.append({"value": templar.template(trust_as_template(expression))})
        except Exception as err:
            out.append({"error": f"{type(err).__name__}: {err}"})
    print(json.dumps(out))
    """
)


def ansible_python() -> str:
    """The interpreter ansible-playbook runs under, from its shebang."""
    launcher = shutil.which("ansible-playbook")
    if launcher is None:
        raise RuntimeError("ansible-playbook is not on PATH: an IaC gap to fix, not a reason to skip")
    with open(launcher, encoding="utf-8") as handle:
        return handle.readline().strip().removeprefix("#!").split()[0]


def release_of(pin: str) -> str:
    return "{{ lookup('tool_release', root_dir ~ '/" + pin + "') }}"


class LookupTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.root = Path(folder.name).resolve()
        for name in ("ansible.cfg", *READER, *PINS.values()):
            (self.root / name).parent.mkdir(parents=True, exist_ok=True)
            shutil.copyfile(CHECKOUT / name, self.root / name)
        (self.root / "vars").mkdir()

    def templated(self, *expressions):
        result = subprocess.run(
            [ansible_python(), "-I", "-c", PROBE, str(self.root)],
            input=json.dumps(expressions),
            capture_output=True,
            text=True,
            check=False,
            cwd=self.root,
            env={k: v for k, v in os.environ.items() if not k.startswith("ANSIBLE_")}
            | {"ANSIBLE_CONFIG": str(self.root / "ansible.cfg")},
        )
        self.assertEqual(result.returncode, 0, result.stderr)
        return json.loads(result.stdout)

    def test_off_gives_what_the_plays_read_from_the_pin_today(self):
        for switch in (None, "tool_ranges_enabled: false\n"):
            if switch is not None:
                (self.root / "vars/tool-ranges.yml").write_text(switch, encoding="utf-8")
            for pin in PINS.values():
                today = "{{ lookup('ansible.builtin.file', root_dir ~ '/" + pin + "') | from_yaml }}"
                now, before = self.templated(release_of(pin), today)
                self.assertIn("value", now, now)
                self.assertEqual(now, before)

    def test_a_value_inside_is_read_as_the_plays_read_it(self):
        sums = "{{ (lookup('tool_release', root_dir ~ '/" + PINS["ccy"] + "')).ccy_sha256['claude-yolo-linux-arm64'] }}"
        (got,) = self.templated(sums)
        self.assertRegex(got.get("value", ""), "^[0-9a-f]{64}$")

    def test_a_refusal_stops_the_play_and_says_why(self):
        (self.root / "vars/tool-ranges.yml").write_text("tool_ranges_enabled: soon\n", encoding="utf-8")
        (got,) = self.templated(release_of(PINS["ccy"]))
        self.assertIn("tool_ranges_enabled must be true or false", got.get("error", ""))

    def test_a_file_that_is_no_tools_pin_is_refused(self):
        (got,) = self.templated(release_of("vars/other.pin"))
        self.assertIn("is no tool's pin", got.get("error", ""))

    def test_a_change_to_the_reader_runs_the_plays_that_use_it_again(self):
        for play in PLAYS:
            inputs = affected_plays.play_inputs(str(CHECKOUT), f"playbooks/imports/{play}")
            for path in READER:
                self.assertTrue(affected_plays.affects(inputs, path), f"{play}: {path}")


if __name__ == "__main__":
    unittest.main()
