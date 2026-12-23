"""The Lightning plays' per-team defaults, templated by the REAL ansible (Plan 00268, issue 541).

A Lightning team runs with diagnostics on and an armed memory tripwire (trip 3G, max 4G) unless its
own entry says otherwise, so arming needs no settings edit. The defaults are the play's own vars;
what only Ansible can show is how the play's Jinja resolves each entry: the list it hands the
command, whether the watch runs, and which tripwires the cap check sees. So the expressions are read
out of the play file and templated by ansible's own Templar over host_vars text. No playbook runs.

`ansible` lives in its own pipx venv, so the templating runs in a SUBPROCESS under the interpreter
from `ansible-playbook`'s shebang, as test_play_pinned_list.py does; this file stays stdlib-only.
Every team name here is invented.
"""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import textwrap
import unittest

REPO_ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", ".."))
PLAYS = os.path.join(REPO_ROOT, "playbooks", "imports", "optional", "common")

#: Each play, its own variable names: the list it hands its command, whether its watch runs, the
#: Lightning teams the cap check loops over, and the host_vars list of teams.
V1 = {
    "play": os.path.join(PLAYS, "play-agent-bus-element.yml"),
    "list": "agent_bus_element_teams",
    "profiles": "agent_bus_element_profiles",
    "watch_on": "agent_bus_lightning_diagnostics_on",
    "lightning": "agent_bus_element_lightning_teams",
}
V2 = {
    "play": os.path.join(PLAYS, "play-teamchat-element.yml"),
    "list": "teamchat_element_teams",
    "profiles": "teamchat_element_profiles",
    "watch_on": "teamchat_lightning_diagnostics_on",
    "lightning": "teamchat_element_lightning_teams",
}

#: Runs inside the ansible venv: reads {play, host_vars, names} on stdin, prints the templated results.
PROBE = textwrap.dedent(
    r"""
    import json, sys
    import yaml
    from ansible.parsing.dataloader import DataLoader
    from ansible.plugins.loader import init_plugin_loader
    from ansible.template import Templar, trust_as_template

    init_plugin_loader()
    req = json.load(sys.stdin)
    with open(req["play"], encoding="utf-8") as handle:
        play = next(p for p in yaml.safe_load(handle) if "hosts" in p)
    loader = DataLoader()
    variables = loader.load(req["host_vars"]) or {}
    for name, value in play["vars"].items():
        variables[name] = trust_as_template(value) if isinstance(value, str) else value
    # The checkout, as the play's own root_dir (its ansible.cfg) would name it.
    variables["root_dir"] = req["root_dir"]
    templar = Templar(loader=loader, variables=variables)

    def render(name):
        return templar.template(trust_as_template("{{ " + name + " }}"))

    print(json.dumps({key: render(req[key]) for key in ("profiles", "watch_on", "lightning")}))
    """
)


def _ansible_python() -> str:
    """The interpreter `ansible-playbook` itself runs under, from its shebang."""
    launcher = shutil.which("ansible-playbook")
    if launcher is None:
        raise RuntimeError(
            "ansible-playbook is not on PATH. This repository's entire job is running "
            "Ansible, so that is an IaC gap to fix, not a reason to skip this gate."
        )
    with open(launcher, encoding="utf-8") as handle:
        first = handle.readline().strip()
    if not first.startswith("#!"):
        raise RuntimeError(f"{launcher} has no shebang, so its interpreter is unknown")
    return first[2:].split()[0]


def template_play(names: dict, host_vars: str) -> dict:
    """The play's resolved list, whether its watch runs, and its Lightning teams, as the real
    ansible templates them over host_vars text. Plan 00254's acceptance test calls it too."""
    result = subprocess.run(
        [_ansible_python(), "-I", "-c", PROBE],
        input=json.dumps({**names, "host_vars": host_vars, "root_dir": REPO_ROOT}),
        capture_output=True,
        text=True,
        check=False,
        # Not the checkout: its ansible.cfg names a vault this test has no password for.
        cwd=os.path.dirname(__file__),
        env={k: v for k, v in os.environ.items() if not k.startswith("ANSIBLE_")},
    )
    if result.returncode != 0:
        raise AssertionError(f"the probe could not run under the real ansible interpreter:\n{result.stderr.strip()}")
    return json.loads(result.stdout)


#: The defaults' one home, read by both plays, the Go tests and Plan 00254's acceptance.
TEAM_DEFAULTS = os.path.join(REPO_ROOT, "vars", "lightning-team-defaults.json")
DEFAULT_TRIPWIRE = {"trip": "3G", "max": "4G"}


class LightningDefaultsCases(unittest.TestCase):
    """The cases each play must pass; a subclass names the play and the shape of its entries.

    Deleted from the module after the subclasses are made, so the loader runs it only through them.
    """

    names: dict = {}
    #: The keys every entry of this play carries besides team and client (v1's base_url).
    extra = ""

    def entries(self, *lines: str) -> str:
        """host_vars text listing each team; a line is `team|key: value|...`."""
        out = self.names["list"] + ":\n"
        for line in lines:
            team, *keys = line.split("|")
            out += "  - team: " + team + "\n" + self.extra + "".join("    " + key + "\n" for key in keys)
        return out

    def resolved(self, host_vars: str) -> dict:
        """The play's resolved list, whether its watch runs, and its Lightning teams."""
        return template_play(self.names, host_vars)

    @staticmethod
    def by_team(probed: dict) -> dict:
        return {e["team"]: e for e in probed["profiles"]}

    def test_a_lightning_team_with_no_keys_gets_diagnostics_and_the_default_tripwire(self) -> None:
        probed = self.resolved(self.entries("kestrel|client: lightning"))
        entry = self.by_team(probed)["kestrel"]
        self.assertIs(entry["lightning_diagnostics"], True)
        self.assertEqual(entry["lightning_tripwire"], DEFAULT_TRIPWIRE)
        self.assertIs(probed["watch_on"], True)
        self.assertEqual([e["team"] for e in probed["lightning"]], ["kestrel"])

    def test_the_defaults_are_the_shared_file_s_not_the_play_s_own(self) -> None:
        with open(TEAM_DEFAULTS, encoding="utf-8") as handle:
            defaults = json.load(handle)
        self.assertEqual(defaults, {"lightning_diagnostics": True, "lightning_tripwire": DEFAULT_TRIPWIRE})
        with open(self.names["play"], encoding="utf-8") as handle:
            play = handle.read()
        self.assertIn("/vars/lightning-team-defaults.json", play)
        self.assertNotRegex(play, r"(?m)^\s+\w+_(diagnostics|tripwire)_default:", "a default of the play's own")

    def test_an_element_team_gets_neither_key(self) -> None:
        probed = self.resolved(self.entries("otter|client: element"))
        entry = self.by_team(probed)["otter"]
        self.assertNotIn("lightning_diagnostics", entry)
        self.assertNotIn("lightning_tripwire", entry)
        self.assertIs(probed["watch_on"], False)

    def test_diagnostics_false_on_a_team_turns_both_defaults_off_for_it_alone(self) -> None:
        probed = self.resolved(
            self.entries("kestrel|client: lightning|lightning_diagnostics: false", "heron|client: lightning")
        )
        teams = self.by_team(probed)
        self.assertIs(teams["kestrel"]["lightning_diagnostics"], False)
        self.assertNotIn("lightning_tripwire", teams["kestrel"])
        self.assertEqual(teams["heron"]["lightning_tripwire"], DEFAULT_TRIPWIRE)

    def test_only_untraced_teams_leave_the_watch_off(self) -> None:
        probed = self.resolved(self.entries("kestrel|client: lightning|lightning_diagnostics: false"))
        self.assertIs(probed["watch_on"], False)

    def test_a_team_s_own_tripwire_wins_over_the_default(self) -> None:
        probed = self.resolved(self.entries("kestrel|client: lightning|lightning_tripwire: {trip: 2G, max: 4G}"))
        entry = self.by_team(probed)["kestrel"]
        self.assertEqual(entry["lightning_tripwire"], {"trip": "2G", "max": "4G"})
        self.assertIs(entry["lightning_diagnostics"], True)

    def test_tripwire_false_on_a_team_disarms_it_and_keeps_its_diagnostics(self) -> None:
        probed = self.resolved(self.entries("kestrel|client: lightning|lightning_tripwire: false"))
        entry = self.by_team(probed)["kestrel"]
        self.assertNotIn("lightning_tripwire", entry)
        self.assertIs(entry["lightning_diagnostics"], True)
        self.assertIs(probed["watch_on"], True)

    def test_the_declared_order_is_kept(self) -> None:
        probed = self.resolved(self.entries("otter", "kestrel|client: lightning", "heron"))
        self.assertEqual([e["team"] for e in probed["profiles"]], ["otter", "kestrel", "heron"])


class TestV1Defaults(LightningDefaultsCases):
    names = V1
    extra = "    base_url: https://matrix.example.com\n"

    def test_the_home_level_client_makes_a_team_lightning_and_gives_it_the_defaults(self) -> None:
        probed = self.resolved("agent_bus_matrix_client: lightning\n" + self.entries("kestrel"))
        entry = self.by_team(probed)["kestrel"]
        self.assertEqual(entry["client"], "lightning")
        self.assertEqual(entry["lightning_tripwire"], DEFAULT_TRIPWIRE)

    def test_a_team_on_a_host_that_sets_no_client_opens_in_lightning(self) -> None:
        probed = self.resolved(self.entries("kestrel"))
        entry = self.by_team(probed)["kestrel"]
        self.assertEqual(entry["client"], "lightning")
        self.assertIs(entry["lightning_diagnostics"], True)
        self.assertEqual([e["team"] for e in probed["lightning"]], ["kestrel"])

    def test_the_home_level_client_element_keeps_a_team_in_element(self) -> None:
        probed = self.resolved("agent_bus_matrix_client: element\n" + self.entries("kestrel"))
        entry = self.by_team(probed)["kestrel"]
        self.assertEqual(entry["client"], "element")
        self.assertNotIn("lightning_diagnostics", entry)


class TestV2Defaults(LightningDefaultsCases):
    names = V2

    def test_a_team_taken_down_gets_nothing(self) -> None:
        probed = self.resolved(
            "teamchat_teams:\n  - team: kestrel\n    state: absent\n" + self.entries("kestrel|client: lightning")
        )
        self.assertEqual(probed["profiles"], [])
        self.assertIs(probed["watch_on"], False)


del LightningDefaultsCases

if __name__ == "__main__":
    unittest.main()
