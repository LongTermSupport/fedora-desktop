"""The v2 Element play on a desktop that is only a client (issue 766), templated by the REAL ansible.

On a machine that is not a team's homeserver there is no approved record for the team, so
tasks/https-team-ca.yml counts only the teams the play gives it (`https_team_ca_given`), and
tasks/lightning-team-ca.yml removes every file in Lightning's CA folder that is not a counted
team's CA. A play that gives none empties the folder on such a host, the CAs the v1 play placed
included.

teamchat's declaration reader refuses any key of a teamchat_element_teams entry but team, client
and the lightning_* keys (lts-agentic-teamchat declare.go readElement), so a team served elsewhere
names its url and CA file in a host var of its own, `teamchat_element_given_ca`, which teamchat
never reads. The play gives each client's CA tasks the given entries of its teams, and refuses,
before any CA is placed or removed, a declared team with neither an approved record here nor a
given entry. The per-team command takes only an entry's own keys.

The expressions are read out of the play and the task files and templated by ansible's own
Templar over host_vars text, with the run-time facts (a probe's result, the files found) given as
data; no playbook runs. Every team name and url here is invented.
"""

from __future__ import annotations

import json
import os
import pathlib
import re
import subprocess
import sys
import textwrap
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[3]))

from tests.helpers.agent_bus.test_play_lightning_defaults import PLAYS, REPO_ROOT, _ansible_python

PLAY = os.path.join(PLAYS, "play-teamchat-element.yml")
#: The v1 play, which imports tasks/lightning-team-ca.yml on the same CA folder.
V1_PLAY = os.path.join(PLAYS, "play-agent-bus-element.yml")
LIGHTNING_CA = os.path.join(REPO_ROOT, "tasks", "lightning-team-ca.yml")
HTTPS_CA = os.path.join(REPO_ROOT, "tasks", "https-team-ca.yml")

LIGHTNING_GO = os.path.join(REPO_ROOT, "src-go", "internal", "lightning")


def command_keys() -> set[str]:
    """The keys the per-team command teamchat-lightning takes, read from its source: the names in
    its v2Keys list, each resolved to the string its package's key constant holds."""
    constants: dict[str, str] = {}
    names: list[str] = []
    for name in sorted(os.listdir(LIGHTNING_GO)):
        if name.endswith(".go") and not name.endswith("_test.go"):
            source = os.path.join(LIGHTNING_GO, name)
            if not os.path.isfile(source):
                raise AssertionError(f"{source} is not a regular file; a Go source is expected")
            with open(source, encoding="utf-8") as handle:
                text = handle.read()
            constants.update(re.findall(r'^\s*(key\w+)\s*=\s*"([^"]+)"', text, re.MULTILINE))
            listed = re.search(r"^var v2Keys = \[\]string\{([^}]*)\}", text, re.MULTILINE)
            if listed:
                names = [n.strip() for n in listed.group(1).split(",")]
    if not constants or not names:
        raise AssertionError(f"no v2Keys list or key constants found under {LIGHTNING_GO}")
    missing = [n for n in names if n not in constants]
    if missing:
        raise AssertionError(f"v2Keys names constants not found under {LIGHTNING_GO}: {missing}")
    return {constants[n] for n in names}

#: What the play's first checks read on any desktop.
DESKTOP = "provisioning_profile: desktop\ninstall_audience: developer\n"

#: A desktop that serves none of its teams: no teamchat_teams, so no approved record for any.
#: heron (Lightning) and otter (Element) are served elsewhere and given; kestrel and plover are not.
CLIENT_HOST = DESKTOP + textwrap.dedent(
    """\
    teamchat_element_teams:
      - team: kestrel
        client: lightning
      - team: heron
        client: lightning
      - team: otter
      - team: plover
    teamchat_element_given_ca:
      - team: heron
        base_url: https://heron.example.com
        ca_file: /srv/team-ca/heron.pem
      - team: otter
        base_url: https://otter.example.com
        ca_file: /srv/team-ca/otter.pem
    """
)

#: Runs inside the ansible venv: reads {play, docs, host_vars, root_dir, renders} on stdin and
#: prints {docs, rendered}. A render is {expr, vars, tvars}: vars are data, tvars templates; a
#: render that raises is {"error": <message>}.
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
        try:
            rendered.append({"value": templar.template(trust_as_template(r["expr"]))})
        except Exception as exc:  # the caller reports which render failed, and why
            rendered.append({"error": f"{type(exc).__name__}: {exc}"})
    print(json.dumps({"docs": docs, "rendered": rendered}))
    """
)


def probe(host_vars: str, renders: list[dict], play: str = PLAY) -> dict:
    """Both plays and the two CA task files as YAML data, and each render templated by ansible
    over play's vars."""
    result = subprocess.run(
        [_ansible_python(), "-I", "-c", PROBE],
        input=json.dumps(
            {
                "play": play,
                "docs": [PLAY, V1_PLAY, LIGHTNING_CA, HTTPS_CA],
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


def _check(condition: str) -> str:
    return "{{ (" + condition + ") | bool }}"


class PlayTemplating(unittest.TestCase):
    """Templating of the play's expressions over one host_vars text."""

    host_vars = CLIENT_HOST
    play = PLAY

    @classmethod
    def setUpClass(cls) -> None:
        docs = probe(cls.host_vars, [], cls.play)["docs"]
        cls.tasks = next(p for p in docs[cls.play] if "hosts" in p)["tasks"]
        cls.lightning_ca = docs[LIGHTNING_CA]
        cls.https_ca = docs[HTTPS_CA]

    def render_many(self, renders: list[dict], host_vars: str | None = None) -> list:
        out = probe(host_vars or self.host_vars, renders, self.play)["rendered"]
        for request, answer in zip(renders, out, strict=True):
            if "error" in answer:
                raise AssertionError(f"templating {request['expr']!r} failed: {answer['error']}")
        return [answer["value"] for answer in out]

    def render(self, expr: str, data: dict | None = None, templates: dict | None = None):
        return self.render_many([{"expr": expr, "vars": data or {}, "tvars": templates or {}}])[0]

    def lightning_import_index(self) -> int:
        return _import_of(self.tasks, "lightning-team-ca.yml")[0]

    def static_refusals(self, host_vars: str) -> list[str]:
        """The message of each assert before Lightning's CA tasks that fails on host_vars, its loop
        rendered there. An assert that loops over a registered result reads a run, so is left out."""
        registers = {t["register"] for t in self.tasks if "register" in t}
        asserts = [
            t
            for t in self.tasks[: self.lightning_import_index()]
            if "ansible.builtin.assert" in t and not any(r in str(t.get("loop", "")) for r in registers)
        ]
        loops = self.render_many([{"expr": t.get("loop", "{{ [None] }}")} for t in asserts], host_vars)
        checks, messages = [], []
        for task, items in zip(asserts, loops, strict=True):
            body = task["ansible.builtin.assert"]
            for item in items:
                checks.append([{"expr": _check(c), "vars": {"item": item}} for c in body["that"]])
                messages.append({"expr": body["fail_msg"], "vars": {"item": item}})
        verdicts = self.render_many([r for group in checks for r in group], host_vars) if checks else []
        refused, at = [], 0
        for group, message in zip(checks, messages, strict=True):
            if False in verdicts[at : at + len(group)]:
                refused.append(self.render_many([message], host_vars)[0])
            at += len(group)
        return refused


class ClientOnlyHost(PlayTemplating):
    """A desktop that is only a client: no approved record for any of its teams."""

    def given(self, task_file: str, var: str) -> list[dict]:
        """The list the play gives tasks/<task_file> as <var>, or the file's own default."""
        _, task = _import_of(self.tasks, task_file)
        return self.render(task.get("vars", {}).get(var, "{{ [] }}"))

    def test_the_client_only_host_passes_the_static_checks(self) -> None:
        self.assertEqual(self.static_refusals(CLIENT_HOST), [])

    def test_lightning_s_given_list_is_the_given_entry_of_each_lightning_team(self) -> None:
        given = self.given("lightning-team-ca.yml", "lightning_team_ca_given")
        self.assertEqual(
            given, [{"team": "heron", "base_url": "https://heron.example.com", "ca_file": "/srv/team-ca/heron.pem"}]
        )

    def test_element_s_given_list_is_the_given_entry_of_each_element_team(self) -> None:
        given = self.given("element-team-ca.yml", "element_team_ca_given")
        self.assertEqual(
            given, [{"team": "otter", "base_url": "https://otter.example.com", "ca_file": "/srv/team-ca/otter.pem"}]
        )

    def test_lightning_s_ca_folder_keeps_a_given_team_s_ca_when_no_team_is_approved_here(self) -> None:
        """The removal as tasks/lightning-team-ca.yml builds it, from what the play gives."""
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
        """The probe of each team's approved record, and the refusal that reads it, both before
        the play's first CA import (Element's places CAs, Lightning's removes them)."""
        first = min(_import_of(self.tasks, "element-team-ca.yml")[0], self.lightning_import_index())
        before = self.tasks[:first]
        stats = [t for t in before if "approved.json" in str(t.get("ansible.builtin.stat", {}).get("path", ""))]
        self.assertTrue(stats, "no probe of a team's approved record before any CA is placed or removed")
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
        paths = self.render_many([{"expr": stat["ansible.builtin.stat"]["path"], "vars": {"item": i}} for i in items])
        out = {}
        for item, path in zip(items, paths, strict=True):
            self.assertRegex(path, r"^/var/lib/teamchat-status/teams/[^/]+/approved\.json$")
            out[path.split("/")[-2]] = item
        return out

    def test_the_probe_reads_each_lightning_team_with_no_given_entry_and_no_element_team(self) -> None:
        """Element's CA tasks remove nothing, so an Element team with neither (plover) is left
        untouched; only a Lightning team (kestrel) is at risk of losing its CA."""
        stat, _ = self.guard()
        self.assertEqual(sorted(self.probed_teams(stat)), ["kestrel"])

    def verdicts(self, refusal: dict, result: dict) -> list:
        conditions = refusal["ansible.builtin.assert"]["that"]
        return self.render_many([{"expr": _check(c), "vars": {"item": result}} for c in conditions])

    def test_a_team_with_no_record_and_no_given_entry_is_refused_naming_the_var_and_keys(self) -> None:
        stat, refusal = self.guard()
        result = {"item": self.probed_teams(stat)["kestrel"], "stat": {"exists": False}}
        self.assertIn(False, self.verdicts(refusal, result), "a team with no record and no given CA is let through")
        message = self.render(refusal["ansible.builtin.assert"]["fail_msg"], {"item": result})
        # Both causes: served elsewhere (give it), or not approved here yet (apply first).
        for word in ("kestrel", "teamchat_element_given_ca", "base_url", "ca_file", "apply"):
            self.assertIn(word, message)

    def test_a_team_with_an_approved_record_passes(self) -> None:
        stat, refusal = self.guard()
        result = {"item": self.probed_teams(stat)["kestrel"], "stat": {"exists": True}}
        self.assertNotIn(False, self.verdicts(refusal, result))

    def test_the_per_team_command_is_given_only_the_keys_it_takes(self) -> None:
        apply = _task(self.tasks, "Write each team's Lightning instance and launcher")
        entries = json.loads(self.render(apply["ansible.builtin.command"]["stdin"]))
        self.assertEqual(sorted(e["team"] for e in entries), ["heron", "kestrel", "otter", "plover"])
        keys = command_keys()
        self.assertIn("team", keys)
        for entry in entries:
            self.assertLessEqual(set(entry), keys, entry["team"])


def _removal_refusal(lightning_ca: list[dict]) -> tuple[dict, dict]:
    """The probe of each team's approved record in tasks/lightning-team-ca.yml, and the assert
    that reads it, which must be the task just before the remover. Whatever tags a run skips or
    task it starts at, the remover then cannot run unless the refusal ran (issue 766)."""
    names = [t.get("name", "") for t in lightning_ca]
    remove_at = next((i for i, n in enumerate(names) if n.startswith("Remove every file there")), None)
    if remove_at is None or remove_at == 0:
        raise AssertionError("tasks/lightning-team-ca.yml has no remover, or nothing before it")
    refusal = lightning_ca[remove_at - 1]
    if "ansible.builtin.assert" not in refusal:
        raise AssertionError(f"the task before the remover is {names[remove_at - 1]!r}, not an assert")
    stats = [
        t
        for t in lightning_ca[: remove_at - 1]
        if "approved.json" in str(t.get("ansible.builtin.stat", {}).get("path", ""))
        and t.get("register")
        and t["register"] in str(refusal)
    ]
    if not stats:
        raise AssertionError("the assert before the remover reads no probe of a team's approved record")
    return stats[-1], refusal


class RemovalFileRefusalCases:
    """A caller of tasks/lightning-team-ca.yml: a Lightning team with no approved record and no
    given CA is refused by the assert just before the remover. Mixed into a PlayTemplating
    subclass that names the caller, so these cases run once per caller and never on their own."""

    #: The caller's Lightning team with no record and no given CA, and the one it gives.
    unrecorded = "kestrel"
    given_team = "heron"
    #: The host var the caller's message must name for a given CA.
    given_var = ""

    def import_templates(self) -> dict:
        """What the caller's import gives the file, and every set_fact of the file before its
        remover, as templates."""
        _, task = _import_of(self.tasks, "lightning-team-ca.yml")
        templates = dict(task.get("vars", {}))
        for step in self.lightning_ca:
            if step.get("name", "").startswith("Remove every file there"):
                break
            templates |= step.get("ansible.builtin.set_fact", {})
        return templates

    def probed(self) -> tuple[dict, dict, list]:
        stat, refusal = _removal_refusal(self.lightning_ca)
        self.assertNotIn("failed_when", stat, "the probe may not hide its own failure")
        templates = self.import_templates() | stat.get("vars", {})
        items = self.render(stat["loop"], templates=templates)
        return stat, refusal, items

    def verdicts_and_message(self, exists: bool) -> tuple[list, str]:
        stat, refusal, items = self.probed()
        results = {"results": [{"item": i, "stat": {"exists": exists}} for i in items]}
        templates = self.import_templates() | refusal.get("vars", {})
        body = refusal["ansible.builtin.assert"]
        renders = [{"expr": _check(c), "vars": {stat["register"]: results}, "tvars": templates} for c in body["that"]]
        renders.append({"expr": body["fail_msg"], "vars": {stat["register"]: results}, "tvars": templates})
        out = self.render_many(renders)
        return out[:-1], out[-1]

    def test_the_probe_reads_the_lightning_team_with_no_given_ca_and_not_the_given_one(self) -> None:
        _, _, items = self.probed()
        self.assertIn(self.unrecorded, items)
        self.assertNotIn(self.given_team, items)

    def test_a_lightning_team_with_no_record_and_no_given_ca_is_refused_before_the_remover(self) -> None:
        verdicts, message = self.verdicts_and_message(exists=False)
        self.assertIn(False, verdicts, "the remover would empty a recordless team's CA")
        for word in (self.unrecorded, self.given_var, "base_url", "ca_file", "apply"):
            self.assertIn(word, message)

    def test_a_lightning_team_with_an_approved_record_passes_the_refusal(self) -> None:
        verdicts, _ = self.verdicts_and_message(exists=True)
        self.assertNotIn(False, verdicts)


class TheRemovalFile(unittest.TestCase):
    """tasks/lightning-team-ca.yml holds its own refusal, so no caller's tags reach it unchecked."""

    def test_the_refusal_is_the_task_just_before_the_remover(self) -> None:
        docs = probe(CLIENT_HOST, [])["docs"]
        _removal_refusal(docs[LIGHTNING_CA])


class TheV2PlayAtTheRemover(RemovalFileRefusalCases, PlayTemplating):
    """The v2 play, over the client-only host: kestrel is unrecorded, heron given."""

    given_var = "teamchat_element_given_ca"


class TheV1PlayAtTheRemover(RemovalFileRefusalCases, PlayTemplating):
    """The v1 play, which gives a CA by ca_file and base_url on the team's own entry."""

    play = V1_PLAY
    given_var = "agent_bus_element_teams"
    host_vars = DESKTOP + textwrap.dedent(
        """\
        agent_bus_element_teams:
          - team: kestrel
            client: lightning
            base_url: https://kestrel.example.com
          - team: heron
            client: lightning
            base_url: https://heron.example.com
            ca_file: /srv/team-ca/heron.pem
        """
    )


class GivenCAShape(PlayTemplating):
    """A teamchat_element_given_ca entry is checked before anything is placed."""

    def refused(self, given: str, teams: str = "  - team: heron\n    client: lightning\n") -> list[str]:
        return self.static_refusals(
            DESKTOP + "teamchat_element_teams:\n" + teams + "teamchat_element_given_ca:\n" + given
        )

    def test_an_http_base_url_is_refused(self) -> None:
        refused = self.refused("  - team: heron\n    base_url: http://heron.example.com\n    ca_file: /srv/h.pem\n")
        self.assertTrue(any("heron" in m and "base_url" in m for m in refused), refused)

    def test_a_relative_ca_file_is_refused(self) -> None:
        refused = self.refused("  - team: heron\n    base_url: https://heron.example.com\n    ca_file: h.pem\n")
        self.assertTrue(any("heron" in m and "ca_file" in m for m in refused), refused)

    def test_a_given_entry_for_a_team_not_declared_is_refused(self) -> None:
        refused = self.refused("  - team: wren\n    base_url: https://wren.example.com\n    ca_file: /srv/w.pem\n")
        self.assertTrue(any("wren" in m and "teamchat_element_teams" in m for m in refused), refused)

    def test_a_team_given_twice_is_refused(self) -> None:
        entry = "  - team: heron\n    base_url: https://heron.example.com\n    ca_file: /srv/h.pem\n"
        refused = self.refused(entry + entry)
        self.assertTrue(any("heron" in m and "more than once" in m for m in refused), refused)

    def test_a_well_formed_given_entry_passes(self) -> None:
        self.assertEqual(
            self.refused("  - team: heron\n    base_url: https://heron.example.com\n    ca_file: /srv/h.pem\n"), []
        )


if __name__ == "__main__":
    unittest.main()
