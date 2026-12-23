"""The teamchat play's two command links, and the strays that would shadow them (issues 632, 769).

The play links teamchat-admin in /usr/local/sbin and teamchat in /usr/local/bin, and removes a file
of either name from the other directory. On a system whose sbin is merged into bin the two
directories are one, so "the other directory's" file IS the managed link: removing it makes the
play change the host on every run and leaves a moment with no command there.

The tasks are read out of tasks/teamchat-release-install.yml, which the play imports, with the values
of vars/teamchat-release.yml, which it loads. Their paths and conditions are templated by ansible's
own Templar, given what a stat of the directories in a temporary tree says; the file operations are
then done in that tree. No playbook runs.
"""

from __future__ import annotations

import json
import os
import pathlib
import subprocess
import sys
import tempfile
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[3]))

from tests.helpers.agent_bus.test_play_lightning_defaults import REPO_ROOT, _ansible_python
from tests.helpers.agent_bus.test_play_teamchat_element_client_ca import PROBE, _import_of

PLAY = os.path.join(REPO_ROOT, "playbooks", "imports", "play-teamchat.yml")
INSTALL = os.path.join(REPO_ROOT, "tasks", "teamchat-release-install.yml")
VALUES = os.path.join(REPO_ROOT, "vars", "teamchat-release.yml")
BIN, SBIN = "/usr/local/bin", "/usr/local/sbin"
ADMIN_LINK, MEMBER_LINK = f"{SBIN}/teamchat-admin", f"{BIN}/teamchat"
ADMIN_STRAY, MEMBER_STRAY = f"{BIN}/teamchat-admin", f"{SBIN}/teamchat"
#: What a file task's path or dest holds when it is one of the two directories' names.
NAMED = (f"{BIN}/", f"{SBIN}/", "tc_admin_link", "tc_member_link")


def ansible(renders: list[dict]) -> dict:
    """The three files as YAML data, and each render templated by ansible over the play's vars."""
    docs = [PLAY, INSTALL, VALUES]
    result = subprocess.run(
        [_ansible_python(), "-I", "-c", PROBE],
        input=json.dumps({"play": PLAY, "docs": docs, "host_vars": "{}", "root_dir": REPO_ROOT, "renders": renders}),
        capture_output=True,
        text=True,
        check=False,
        # Not the checkout: its ansible.cfg names a password file this test has no use for.
        cwd=os.path.dirname(__file__),
        env={k: v for k, v in os.environ.items() if not k.startswith("ANSIBLE_")},
    )
    if result.returncode != 0:
        raise AssertionError(f"the probe could not run under the real ansible interpreter:\n{result.stderr.strip()}")
    out = json.loads(result.stdout)
    for request, answer in zip(renders, out["rendered"], strict=True):
        if "error" in answer:
            raise AssertionError(f"templating {request['expr']!r} failed: {answer['error']}")
    return out


def conditions(task: dict) -> list[str]:
    when = task.get("when", [])
    return [str(c) for c in when] if isinstance(when, list) else [str(when)]


def target(task: dict) -> str:
    body = task["ansible.builtin.file"]
    return body.get("path") or body.get("dest") or ""


class Host:
    """A temporary tree with the two directories, and the install's command tasks bound to it."""

    def __init__(self, root: str, tasks: list[dict], values: dict, merged: bool) -> None:
        self.root = root
        os.makedirs(self.at(BIN))
        if merged:
            os.symlink("bin", self.at(SBIN))
        else:
            os.makedirs(self.at(SBIN))
        facts = {t["register"]: {"results": [self.stat(t, d) for d in t["loop"]]} for t in directory_probes(tasks)}
        self.files = [t for t in tasks if "ansible.builtin.file" in t and any(n in target(t) for n in NAMED)]
        data = {**facts, "tc_digest": "0123abcd"}
        given = {"vars": data, "tvars": {k: v for k, v in values.items() if k not in data}}
        renders = []
        for task in self.files:
            renders.append({"expr": target(task), **given})
            renders.append({"expr": task["ansible.builtin.file"].get("src", ""), **given})
            renders.append({"expr": "{{ [" + ", ".join(f"({c}) | bool" for c in conditions(task)) + "] }}", **given})
        out = [r["value"] for r in ansible(renders)["rendered"]]
        self.bound = list(zip(self.files, out[0::3], out[1::3], out[2::3], strict=True))

    def at(self, path: str) -> str:
        return self.root + path

    def stat(self, task: dict, directory: str) -> dict:
        """What ansible.builtin.stat registers for one directory, following a link only when told to."""
        follow = task["ansible.builtin.stat"].get("follow", False)
        st = os.stat(self.at(directory), follow_symlinks=follow)
        return {"item": directory, "stat": {"exists": True, "dev": st.st_dev, "inode": st.st_ino}}

    def write(self, path: str) -> None:
        with open(self.at(path), "w", encoding="utf-8") as handle:
            handle.write("a stray copy\n")

    def run(self) -> list[str]:
        """Does the tasks once, in the play's order, and names those that changed the tree."""
        changed = []
        for task, path, src, holds in self.bound:
            if not all(holds):
                continue
            where, state = self.at(path), task["ansible.builtin.file"]["state"]
            if state == "absent":
                if not os.path.lexists(where):
                    continue
                os.unlink(where)
            elif state == "link":
                if os.path.islink(where) and os.readlink(where) == src:
                    continue
                if os.path.lexists(where):
                    os.unlink(where)
                os.symlink(src, where)
            else:
                raise AssertionError(f"{task['name']}: this test does not know state {state!r}")
            changed.append(task["name"])
        return changed


def directory_probes(tasks: list[dict]) -> list[dict]:
    """The stat tasks that read exactly the two command directories, one item each."""
    return [
        t
        for t in tasks
        if t.get("ansible.builtin.stat", {}).get("path") == "{{ item }}" and sorted(t.get("loop", [])) == [BIN, SBIN]
    ]


class CommandLinks(unittest.TestCase):
    @classmethod
    def setUpClass(cls) -> None:
        docs = ansible([])["docs"]
        play = next(p for p in docs[PLAY] if "hosts" in p)
        _import_of(play["tasks"], os.path.basename(INSTALL))
        if not any(path.endswith("/vars/" + os.path.basename(VALUES)) for path in play["vars_files"]):
            raise AssertionError(f"the play does not load vars/{os.path.basename(VALUES)}")
        cls.tasks, cls.values = docs[INSTALL], docs[VALUES]

    def host(self, merged: bool) -> Host:
        scratch = tempfile.TemporaryDirectory()
        self.addCleanup(scratch.cleanup)
        return Host(scratch.name, self.tasks, self.values, merged)

    def assert_linked(self, host: Host) -> None:
        for link, program in ((ADMIN_LINK, "teamchat-admin-0123abcd"), (MEMBER_LINK, "current/bin/teamchat")):
            self.assertTrue(os.path.islink(host.at(link)), f"{link} is not a link")
            self.assertTrue(os.readlink(host.at(link)).endswith("/" + program), os.readlink(host.at(link)))

    def test_a_second_run_changes_nothing_where_sbin_is_a_link_to_bin(self) -> None:
        host = self.host(merged=True)
        host.run()
        self.assert_linked(host)
        self.assertEqual([], host.run())
        self.assert_linked(host)

    def test_a_second_run_changes_nothing_where_the_directories_are_separate(self) -> None:
        host = self.host(merged=False)
        host.run()
        self.assert_linked(host)
        self.assertEqual([], host.run())
        self.assert_linked(host)

    def test_a_stray_of_either_name_is_removed_where_the_directories_are_separate(self) -> None:
        host = self.host(merged=False)
        for stray in (ADMIN_STRAY, MEMBER_STRAY):
            host.write(stray)
        host.run()
        for stray in (ADMIN_STRAY, MEMBER_STRAY):
            self.assertFalse(os.path.lexists(host.at(stray)), f"{stray} still shadows the managed command")
        self.assert_linked(host)

    def test_the_directories_are_read_under_every_tag_that_uses_the_answer(self) -> None:
        """A run with one --tags must not meet a condition whose facts were never registered."""
        probes = directory_probes(self.tasks)
        self.assertEqual(1, len(probes), "one task reads the two directories")
        removals = [t for t in self.tasks if target_state(t) == "absent" and target(t) in (ADMIN_STRAY, MEMBER_STRAY)]
        self.assertEqual({ADMIN_STRAY, MEMBER_STRAY}, {target(t) for t in removals})
        for task in removals:
            self.assertLessEqual(set(task["tags"]), set(probes[0]["tags"]), task["name"])


def target_state(task: dict) -> str:
    return task.get("ansible.builtin.file", {}).get("state", "")


if __name__ == "__main__":
    unittest.main()
