"""The v2 Element play on a desktop that is only a client (issue 766), templated by the REAL ansible.

On a machine that is not a team's homeserver there is no approved record for the team, so
tasks/https-team-ca.yml counts only the teams the play gives it (`https_team_ca_given`), and
tasks/lightning-team-ca.yml removes every file in Lightning's CA folder that is not a counted
team's CA. A play that gives none empties the folder on such a host, the CAs the v1 play placed
included. So the play must give each entry that names `base_url` and `ca_file`, and refuse, before
any CA is placed or removed, a Lightning team that has neither an approved record here nor both
keys. The per-team command takes only an entry's own keys, so those two are kept off its input.

The expressions are read out of the play and the task files and templated by ansible's own
Templar over host_vars text, with the run-time facts (a probe's result, the files found) given as
data; no playbook runs. Every team name and url here is invented.
"""

from __future__ import annotations

import json
import os
import subprocess
import textwrap
import unittest

from tests.helpers.agent_bus.test_play_lightning_defaults import PLAYS, REPO_ROOT, _ansible_python

PLAY = os.path.join(PLAYS, "play-teamchat-element.yml")
LIGHTNING_CA = os.path.join(REPO_ROOT, "tasks", "lightning-team-ca.yml")
HTTPS_CA = os.path.join(REPO_ROOT, "tasks", "https-team-ca.yml")

#: The keys the per-team command teamchat-lightning takes (src-go/internal/lightning/v2.go v2Keys).
COMMAND_KEYS = {"team", "client", "lightning_diagnostics", "lightning_look_from", "lightning_tripwire"}

#: A desktop that serves none of its teams: no teamchat_teams, so no approved record for any.
CLIENT_HOST = textwrap.dedent(
    """\
    teamchat_element_teams:
      - team: kestrel
        client: lightning
      - team: heron
        client: lightning
        base_url: https://heron.example.com
        ca_file: /srv/team-ca/heron.pem
      - team: wren
        client: lightning
        base_url: https://wren.example.com
      - team: otter
        base_url: https://otter.example.com
        ca_file: /srv/team-ca/otter.pem
    """
)

#: Runs inside the ansible venv: reads {play, docs, host_vars, root_dir, renders} on stdin and
#: prints {docs, rendered}. A render is {expr, vars, tvars}: vars are data, tvars templates.
PROBE = textwrap.dedent(
    r"""
    import json, sys
    import yaml
    from ansible.parsing.dataloader import DataLoader
    from ansible.plugins.loader import init_plugin_loader
    from ansible.template import Templar, trust_as_template

    init_plugin_loader()
    req = json.load(sys.stdin)
    docs = {}
    for path in req["docs"]:
        with open(path, encoding="utf-8") as handle:
            docs[path] = yaml.safe_load(handle)
    play = next(p for p in docs[req["play"]] if "hosts" in p)
    loader = DataLoader()
    base = loader.load(req["host_vars"]) or {}
    for name, value in play["vars"].items():
        base[name] = trust_as_template(value) if isinstance(value, str) else value
    base["root_dir"] = req["root_dir"]

    def trusted(value):
        return trust_as_template(value) if isinstance(value, str) else value

    rendered = []
    for r in req["renders"]:
        variables = dict(base)
        variables.update(r.get("vars", {}))
        variables.update({k: trusted(v) for k, v in r.get("tvars", {}).items()})
        templar = Templar(loader=loader, variables=variables)
        rendered.append(templar.template(trust_as_template(r["expr"])))
    print(json.dumps({"docs": docs, "rendered": rendered}))
    """
)


def probe(host_vars: str, renders: list[dict]) -> dict:
    """The play and the two CA task files as YAML data, and each render templated by ansible."""
    result = subprocess.run(
        [_ansible_python(), "-I", "-c", PROBE],
        input=json.dumps(
            {
                "play": PLAY,
                "docs": [PLAY, LIGHTNING_CA, HTTPS_CA],
                "host_vars": host_vars,
                "root_dir": REPO_ROOT,
                "renders": renders,
            }
        ),
        capture_output=True,
        text=True,
        check=False,
        # Not the checkout: its ansible.cfg names a password file this test has no use for.
        cwd=os.path.dirname(__file__),
        env={k: v for k, v in os.environ.items() if not k.startswith("ANSIBLE_")},
    )
    if result.returncode != 0:
        raise AssertionError(f"the probe could not run under the real ansible interpreter:\n{result.stderr.strip()}")
    return json.loads(result.stdout)


def _import_of(tasks: list[dict], task_file: str) -> tuple[int, dict]:
    """The position and task of the play's import of tasks/<task_file>."""
    for index, task in enumerate(tasks):
        target = task.get("ansible.builtin.import_tasks", "")
        if target.endswith("/tasks/" + task_file):
            return index, task
    raise AssertionError(f"the play imports no tasks/{task_file}")


def _task(tasks: list[dict], name_start: str) -> dict:
    for task in tasks:
        if task.get("name", "").startswith(name_start):
            return task
    raise AssertionError(f"no task named {name_start!r}")


class ClientOnlyHost(unittest.TestCase):
    """A desktop that is only a client: no approved record for any of its teams."""

    @classmethod
    def setUpClass(cls) -> None:
        docs = probe(CLIENT_HOST, [])["docs"]
        cls.tasks = next(p for p in docs[PLAY] if "hosts" in p)["tasks"]
        cls.lightning_ca = docs[LIGHTNING_CA]
        cls.https_ca = docs[HTTPS_CA]

    def render(self, expr: str, data: dict | None = None, templates: dict | None = None):
        return probe(CLIENT_HOST, [{"expr": expr, "vars": data or {}, "tvars": templates or {}}])["rendered"][0]

    def given(self, task_file: str, var: str) -> list[dict]:
        """The list the play gives tasks/<task_file> as <var>, or the file's own default."""
        _, task = _import_of(self.tasks, task_file)
        return self.render(task.get("vars", {}).get(var, "{{ [] }}"))

    def test_lightning_s_given_list_is_each_lightning_entry_naming_its_ca_file(self) -> None:
        given = self.given("lightning-team-ca.yml", "lightning_team_ca_given")
        self.assertEqual(
            [{k: e[k] for k in ("team", "base_url", "ca_file")} for e in given],
            [{"team": "heron", "base_url": "https://heron.example.com", "ca_file": "/srv/team-ca/heron.pem"}],
        )

    def test_element_s_given_list_is_each_element_entry_naming_its_ca_file(self) -> None:
        given = self.given("element-team-ca.yml", "element_team_ca_given")
        self.assertEqual([e["team"] for e in given], ["otter"])
        self.assertEqual(given[0]["ca_file"], "/srv/team-ca/otter.pem")

    def test_lightning_s_ca_folder_keeps_a_given_team_s_ca_when_no_team_is_approved_here(self) -> None:
        """The keep list as tasks/lightning-team-ca.yml builds it, from what the play gives."""
        _, play_import = _import_of(self.tasks, "lightning-team-ca.yml")
        https_import = next(t for t in self.lightning_ca if "https-team-ca.yml" in t.get("ansible.builtin.import_tasks", ""))
        names = _task(self.https_ca, "Name the teams whose CA the caller gives")["ansible.builtin.set_fact"]
        https = _task(self.https_ca, "Name the https teams")["ansible.builtin.set_fact"]
        remove = _task(self.lightning_ca, "Remove every file there")
        templates = {
            "lightning_team_ca_given": play_import.get("vars", {}).get("lightning_team_ca_given", "{{ [] }}"),
            "https_team_ca_given": https_import["vars"]["https_team_ca_given"],
            "https_team_ca_given_https": names["https_team_ca_given_https"],
            "https_team_ca_https": https["https_team_ca_https"],
            "lightning_team_ca_keep": remove["vars"]["lightning_team_ca_keep"],
        }
        data = {
            # No approved record on this host, so the probe of approved fields found none.
            "https_team_ca_approved": {"results": []},
            "lightning_team_ca_dir": "/ca",
            "lightning_team_ca_found": {"files": [{"path": "/ca/heron.pem"}, {"path": "/ca/stale.pem"}]},
        }
        removed = self.render(remove["loop"], data, templates)
        self.assertEqual(removed, ["/ca/stale.pem"], "Lightning's CA folder would lose a given team's CA")

    def guard(self) -> tuple[dict, dict]:
        """The probe of each Lightning team's approved record, and the refusal that reads it, both
        before the play's import of tasks/lightning-team-ca.yml, which removes files."""
        index, _ = _import_of(self.tasks, "lightning-team-ca.yml")
        before = self.tasks[:index]
        stats = [t for t in before if "approved.json" in str(t.get("ansible.builtin.stat", {}).get("path", ""))]
        self.assertTrue(stats, "no probe of a Lightning team's approved record before its CA folder is emptied")
        stat = stats[0]
        refusals = [
            t
            for t in before[before.index(stat) + 1 :]
            if "ansible.builtin.assert" in t and stat["register"] in str(t.get("loop", ""))
        ]
        self.assertTrue(refusals, "no refusal that reads the approved-record probe")
        return stat, refusals[0]

    def probed_teams(self, stat: dict) -> dict:
        """Each loop item of the probe, by the team its path names."""
        items = self.render(stat["loop"])
        out = {}
        for item in items:
            path = self.render(stat["ansible.builtin.stat"]["path"], {"item": item})
            self.assertRegex(path, r"^/var/lib/teamchat-status/teams/[^/]+/approved\.json$")
            out[path.split("/")[-2]] = item
        return out

    def test_the_probe_reads_each_lightning_team_lacking_base_url_or_ca_file(self) -> None:
        stat, _ = self.guard()
        self.assertEqual(sorted(self.probed_teams(stat)), ["kestrel", "wren"])

    def test_a_lightning_team_with_no_record_and_no_ca_file_is_refused_naming_the_keys(self) -> None:
        stat, refusal = self.guard()
        item = self.probed_teams(stat)["kestrel"]
        result = {"item": item, "stat": {"exists": False}}
        conditions = refusal["ansible.builtin.assert"]["that"]
        verdicts = [self.render("{{ (" + c + ") | bool }}", {"item": result}) for c in conditions]
        self.assertIn(False, verdicts, "a team with no approved record and no ca_file is let through")
        message = self.render(refusal["ansible.builtin.assert"]["fail_msg"], {"item": result})
        for word in ("kestrel", "base_url", "ca_file"):
            self.assertIn(word, message)

    def test_a_lightning_team_with_an_approved_record_passes(self) -> None:
        stat, refusal = self.guard()
        item = self.probed_teams(stat)["kestrel"]
        result = {"item": item, "stat": {"exists": True}}
        conditions = refusal["ansible.builtin.assert"]["that"]
        verdicts = [self.render("{{ (" + c + ") | bool }}", {"item": result}) for c in conditions]
        self.assertEqual(verdicts, [True] * len(conditions))

    def test_the_per_team_command_is_given_only_the_keys_it_takes(self) -> None:
        apply = _task(self.tasks, "Write each team's Lightning instance and launcher")
        entries = json.loads(self.render(apply["ansible.builtin.command"]["stdin"]))
        self.assertEqual(sorted(e["team"] for e in entries), ["heron", "kestrel", "otter", "wren"])
        for entry in entries:
            self.assertLessEqual(set(entry), COMMAND_KEYS, entry["team"])


if __name__ == "__main__":
    unittest.main()
