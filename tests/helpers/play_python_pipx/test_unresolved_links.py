"""play-python.yml clears dangling pipx entry-point links before pipx installs a tool (issue 701).

A symlink in the user's local bin directory that points back into that directory (a self-pointing
link, a loop) or into the pipx venvs directory, and resolves to nothing, is an entry point pipx
will not replace. The play lists such links with `find -xtype l -lname ...` and removes exactly
them. A link that resolves to nothing for another reason (an unmounted drive) belongs to the user
and is kept. These tests run the play's own find commands on a temporary home, so they fail for
the right reason if a probe is wrong, and read the task order from the play text.
"""

from __future__ import annotations

import os
import re
import subprocess
import tempfile
import unittest

PLAY = os.path.join(
    os.path.dirname(__file__), "..", "..", "..", "playbooks", "imports", "play-python.yml"
)
INSTALLING = re.compile(r"state:\s*(latest|install|present)\b")
USER_HOME = "/home/{{ user_login }}"


def tasks() -> list[str]:
    """The play's task blocks, each from its `- name:` line to the next one."""
    with open(PLAY, encoding="utf-8") as handle:
        text = handle.read()
    return re.split(r"(?m)^    - name:", text)[1:]


def probe_indexes(blocks: list[str]) -> list[int]:
    return [i for i, block in enumerate(blocks) if "- -xtype" in block]


def argv_of(block: str, home: str) -> list[str]:
    """The probe's argv with the user's home replaced by a temporary one."""
    lines = block.split("argv:", 1)[1].split("register:", 1)[0].splitlines()
    items = [re.sub(r"^\s*-\s+", "", ln).strip().strip('"') for ln in lines if ln.strip()]
    return [item.replace(USER_HOME, home) for item in items]


def removal_index(blocks: list[str], after: int) -> int:
    for i in range(after + 1, len(blocks)):
        if "ansible.builtin.file:" in blocks[i] and "stdout_lines" in blocks[i]:
            return i
    raise AssertionError("no task removes the links the probe listed")


def first_installing_pipx(blocks: list[str]) -> int:
    for i, block in enumerate(blocks):
        if "community.general.pipx:" in block and INSTALLING.search(block):
            return i
    raise AssertionError("play-python.yml has no installing pipx task")


def make_link(bin_dir: str, name: str, target: str) -> None:
    os.symlink(target, os.path.join(bin_dir, name))


class UnresolvedLinks(unittest.TestCase):
    def listed(self, home: str) -> tuple[set[str], bool]:
        """What the play's probes list under `home` (names inside its local bin directory), and
        whether this find cannot judge a link loop.

        GNU find before 4.10 reports a link that points at itself, or into a loop, as an error
        (exit 1, "Too many levels of symbolic links") and does not list it, so on such a find
        the loop cases cannot be shown; the host's find (Fedora, 4.10) lists them. That one
        message is the only failure accepted; any other failure fails the test with its text.
        """
        blocks = tasks()
        found: set[str] = set()
        loops_unjudged = False
        for i in probe_indexes(blocks):
            run = subprocess.run(
                argv_of(blocks[i], home), check=False, capture_output=True, text=True
            )
            if run.returncode != 0:
                if "Too many levels of symbolic links" not in run.stderr:
                    self.fail(f"probe failed with {run.returncode}: {run.stderr}")
                loops_unjudged = True
            found.update(os.path.basename(line) for line in run.stdout.splitlines())
        return found, loops_unjudged

    def test_the_probes_list_exactly_the_unresolved_links_into_bin_and_venvs(self) -> None:
        with tempfile.TemporaryDirectory() as home:
            bin_dir = os.path.join(home, ".local", "bin")
            venvs = os.path.join(home, ".local", "share", "pipx", "venvs")
            os.makedirs(bin_dir)
            os.makedirs(os.path.join(venvs, "live", "bin"))
            real = os.path.join(venvs, "live", "bin", "tool")
            with open(real, "w", encoding="utf-8") as handle:
                handle.write("#!/bin/sh\n")
            make_link(bin_dir, "self", os.path.join(bin_dir, "self"))
            make_link(bin_dir, "loop-a", os.path.join(bin_dir, "loop-b"))
            make_link(bin_dir, "loop-b", os.path.join(bin_dir, "loop-a"))
            make_link(bin_dir, "gone-venv", os.path.join(venvs, "gone", "bin", "gone-venv"))
            make_link(bin_dir, "rel-self", "rel-self")
            make_link(bin_dir, "dot-self", "./dot-self")
            make_link(bin_dir, "rel-loop-a", "rel-loop-b")
            make_link(bin_dir, "rel-loop-b", "./rel-loop-a")
            make_link(bin_dir, "working", real)
            make_link(bin_dir, "rel-working", "../share/pipx/venvs/live/bin/tool")
            make_link(bin_dir, "foreign", "/mnt/not-mounted/tool")
            make_link(bin_dir, "rel-foreign", "../../mnt/not-mounted/tool")
            make_link(bin_dir, "deep-rel", "sub/dir/missing")
            with open(os.path.join(bin_dir, "regular"), "w", encoding="utf-8") as handle:
                handle.write("plain file\n")
            loops = {"self", "loop-a", "loop-b", "rel-self", "dot-self", "rel-loop-a", "rel-loop-b"}
            found, loops_unjudged = self.listed(home)
            self.assertEqual({"gone-venv"} if loops_unjudged else loops | {"gone-venv"}, found)

    def test_a_home_without_a_bin_directory_is_not_probed(self) -> None:
        blocks = tasks()
        stat_index = next(i for i, b in enumerate(blocks) if "register: local_bin_dir" in b)
        self.assertIn("ansible.builtin.stat:", blocks[stat_index])
        self.assertIn(".local/bin", blocks[stat_index])
        for i in probe_indexes(blocks):
            self.assertLess(stat_index, i)
            self.assertIn("when: local_bin_dir.stat.exists", blocks[i])
            self.assertIn("default([])", blocks[removal_index(blocks, i)])
        with tempfile.TemporaryDirectory() as home:
            probe = argv_of(blocks[probe_indexes(blocks)[0]], home)
            missing = subprocess.run(probe, check=False, capture_output=True, text=True)
            self.assertNotEqual(0, missing.returncode)

    def test_each_probe_has_a_removal_task_that_removes_the_link_only(self) -> None:
        blocks = tasks()
        indexes = probe_indexes(blocks)
        self.assertEqual(2, len(indexes))
        for i in indexes:
            removal = blocks[removal_index(blocks, i)]
            self.assertIn("state: absent", removal)

    def test_both_pairs_run_before_the_first_installing_pipx_task(self) -> None:
        blocks = tasks()
        last = max(removal_index(blocks, i) for i in probe_indexes(blocks))
        self.assertLess(last, first_installing_pipx(blocks))


if __name__ == "__main__":
    unittest.main()
