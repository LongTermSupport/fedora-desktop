"""The Lightning plays' copy-look assert, templated by the REAL ansible (issue 709).

Each play runs `copy-look` with its failure tolerated, so that an older command's usage error (exit
64) reaches an assert naming the play to run first. With `failed_when: false` a result that has no
rc at all (an unreachable host, a module error) also arrives as not failed, so the assert's list of
failed calls must count it, and must not count a call skipped by its `when`. The list is the
assert task's own vars; what only Ansible can show is how its Jinja resolves over loop results, so
the expression is read out of the play file and templated by ansible's own Templar. No playbook runs.
"""

from __future__ import annotations

import importlib.util
import json
import os
import subprocess
import textwrap
import unittest

HERE = os.path.dirname(__file__)
REPO_ROOT = os.path.abspath(os.path.join(HERE, "..", "..", ".."))
PLAYS = os.path.join(REPO_ROOT, "playbooks", "imports", "optional", "common")
ASSERT_TASK = "Assert each Lightning team's look was copied or skipped"


def _defaults_module():
    """The sibling test that owns how the real ansible interpreter is found."""
    spec = importlib.util.spec_from_file_location(
        "lightning_defaults_probe",
        os.path.join(HERE, "test_play_lightning_defaults.py"),
    )
    if spec is None or spec.loader is None:
        raise RuntimeError("test_play_lightning_defaults.py cannot be loaded")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


#: Runs inside the ansible venv: reads {play, task, register, failed, results} on stdin, prints the
#: teams of the calls the assert counts as failed.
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
    task = next(t for t in play["tasks"] if t.get("name") == req["task"])
    variables = {req["register"]: {"results": req["results"]}}
    for name, value in task["vars"].items():
        variables[name] = trust_as_template(value) if isinstance(value, str) else value
    templar = Templar(loader=DataLoader(), variables=variables)
    failed = templar.template(trust_as_template("{{ " + req["failed"] + " }}"))
    that = templar.template(trust_as_template("{{ " + task["ansible.builtin.assert"]["that"] + " }}"))
    print(json.dumps({"failed": [r["item"]["team"] for r in failed], "passes": that}))
    """
)


def _result(team: str, **fields) -> dict:
    return {"item": {"team": team}, "changed": False, "failed": False, **fields}


class LookAssertCases(unittest.TestCase):
    """The cases each play must pass; deleted after the subclasses are made."""

    play = ""
    register = ""
    failed_var = ""

    def judge(self, *results: dict) -> dict:
        probe = subprocess.run(
            [_defaults_module()._ansible_python(), "-I", "-c", PROBE],
            input=json.dumps(
                {
                    "play": self.play,
                    "task": ASSERT_TASK,
                    "register": self.register,
                    "failed": self.failed_var,
                    "results": list(results),
                }
            ),
            capture_output=True,
            text=True,
            check=False,
            # Not the checkout: its ansible.cfg names a vault this test has no password for.
            cwd=HERE,
            env={k: v for k, v in os.environ.items() if not k.startswith("ANSIBLE_")},
        )
        if probe.returncode != 0:
            raise AssertionError(
                f"the probe could not run under the real ansible interpreter:\n{probe.stderr.strip()}"
            )
        return json.loads(probe.stdout)

    def test_every_call_exiting_zero_passes(self) -> None:
        verdict = self.judge(_result("team-a", rc=0), _result("team-b", rc=0))
        self.assertEqual(verdict, {"failed": [], "passes": True})

    def test_a_usage_error_fails_naming_its_team(self) -> None:
        verdict = self.judge(
            _result("team-a", rc=0), _result("team-b", rc=64, stderr="unknown verb")
        )
        self.assertEqual(verdict, {"failed": ["team-b"], "passes": False})

    def test_a_result_with_no_rc_fails(self) -> None:
        verdict = self.judge(
            _result("team-a", rc=0),
            _result("team-b", unreachable=True, msg="host down"),
        )
        self.assertEqual(verdict, {"failed": ["team-b"], "passes": False})

    def test_a_skipped_call_is_not_a_failure(self) -> None:
        verdict = self.judge(
            _result("team-a", skipped=True, skip_reason="Conditional result was False")
        )
        self.assertEqual(verdict, {"failed": [], "passes": True})


class AgentBusLookAssert(LookAssertCases):
    play = os.path.join(PLAYS, "play-agent-bus-element.yml")
    register = "agent_bus_lightning_look"
    failed_var = "agent_bus_lightning_look_failed"


class TeamchatLookAssert(LookAssertCases):
    play = os.path.join(PLAYS, "play-teamchat-element.yml")
    register = "teamchat_lightning_look"
    failed_var = "teamchat_lightning_look_failed"


del LookAssertCases
