"""play-python.yml clears links that resolve to nothing before pipx installs a tool (issue 701).

A symlink in the user's local bin directory that points at itself (or at nothing) is an entry
point pipx will not replace: the tool is installed and its command is still missing. The play
lists such links with `find -xtype l` and removes exactly them with `file: state: absent`, which
removes a link and never what it points at. This text-reading test pins that the two tasks exist
and run before the first pipx task that installs, so every pipx tool in the play is covered.
"""

from __future__ import annotations

import os
import re
import unittest

PLAY = os.path.join(
    os.path.dirname(__file__), "..", "..", "..", "playbooks", "imports", "play-python.yml"
)
INSTALLING = re.compile(r"state:\s*(latest|install|present)\b")


def tasks() -> list[str]:
    """The play's task blocks, each from its `- name:` line to the next one."""
    with open(PLAY, encoding="utf-8") as handle:
        text = handle.read()
    return re.split(r"(?m)^    - name:", text)[1:]


def index_of(blocks: list[str], needle: str) -> int:
    for i, block in enumerate(blocks):
        if needle in block:
            return i
    raise AssertionError(f"no task of play-python.yml contains {needle!r}")


def first_installing_pipx(blocks: list[str]) -> int:
    for i, block in enumerate(blocks):
        if "community.general.pipx:" in block and INSTALLING.search(block):
            return i
    raise AssertionError("play-python.yml has no installing pipx task")


class UnresolvedLinks(unittest.TestCase):
    def test_a_probe_lists_links_that_resolve_to_nothing_in_the_users_bin(self) -> None:
        blocks = tasks()
        probe = blocks[index_of(blocks, "-xtype l")]
        self.assertIn("/.local/bin", probe)
        self.assertIn("-maxdepth 1", probe)
        self.assertIn("changed_when: false", probe)
        self.assertIn("check_mode: false", probe)

    def test_only_those_links_are_removed_and_nothing_they_point_at(self) -> None:
        blocks = tasks()
        removal = blocks[self.removal_index(blocks)]
        self.assertIn("ansible.builtin.file:", removal)
        self.assertIn("state: absent", removal)
        self.assertIn("stdout_lines", removal)

    def removal_index(self, blocks: list[str]) -> int:
        probe = index_of(blocks, "-xtype l")
        for i in range(probe + 1, len(blocks)):
            if "ansible.builtin.file:" in blocks[i] and "stdout_lines" in blocks[i]:
                return i
        raise AssertionError("no task removes the links the probe listed")

    def test_both_run_before_the_first_installing_pipx_task(self) -> None:
        blocks = tasks()
        probe = index_of(blocks, "-xtype l")
        self.assertLess(self.removal_index(blocks), first_installing_pipx(blocks))
        self.assertLess(probe, self.removal_index(blocks))


if __name__ == "__main__":
    unittest.main()
