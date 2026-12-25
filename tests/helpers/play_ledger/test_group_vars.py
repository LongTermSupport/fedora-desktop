"""Tests for helpers.play_ledger.group_vars — which variables of the group_vars file changed,
and which of them a play reads (Plan 00192 Task 3.11).

A change to `environment/localhost/group_vars/desktop.yml` is not a change to any one play's
inputs: every play loads the file, so counting it would rerun every play. A play is to run
again for it when a variable that changed is one the play reads, by name, in its own files.
"""

from __future__ import annotations

import os
import subprocess
import sys
import tempfile
import unittest

sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "..", ".."))

from helpers.play_ledger import group_vars
from helpers.self_update.affected_plays import Inputs
from tests.helpers.git_pair import GitPair

REPO_ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", ".."))

BASE = (
    "---\n"
    "# The profile.\n"
    "_target: \"{{ lookup('ansible.builtin.pipe', 'systemctl get-default') }}\"\n"
    "profile: \"{{ 'desktop' if _target == 'graphical.target' else 'server' }}\"\n"
    "\n"
    "# Who uses it.\n"
    "audience: developer\n"
    "packages:\n"
    "  - git\n"
    "  - vim\n"
)


def _isolated_git_env() -> dict[str, str]:
    env = {key: value for key, value in os.environ.items()
           if key not in ("GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS")}
    env["GIT_CONFIG_GLOBAL"] = os.devnull
    env["GIT_CONFIG_NOSYSTEM"] = "1"
    return env


def _git(root: str, *args: str) -> str:
    return subprocess.run(["git", "-C", root, *args], check=True, capture_output=True,
                          text=True, env=_isolated_git_env()).stdout


def _write(root: str, path: str, text: str | bytes) -> None:
    full = os.path.join(root, path)
    os.makedirs(os.path.dirname(full), exist_ok=True)
    mode = "wb" if isinstance(text, bytes) else "w"
    with open(full, mode, **({} if isinstance(text, bytes) else {"encoding": "utf-8"})) as handle:
        handle.write(text)


class TestTopLevel(unittest.TestCase):
    def test_each_top_level_key_is_read_with_its_block(self) -> None:
        found = group_vars.top_level(BASE)
        self.assertEqual(sorted(found), ["_target", "audience", "packages", "profile"])
        self.assertIn("vim", found["packages"])

    def test_a_line_it_cannot_read_raises_rather_than_drop_a_variable(self) -> None:
        with self.assertRaises(ValueError) as caught:
            group_vars.top_level("audience: developer\n{{ odd }}\n")
        self.assertIn(":2:", str(caught.exception))

    def test_a_key_set_twice_raises(self) -> None:
        with self.assertRaises(ValueError):
            group_vars.top_level("audience: a\naudience: b\n")


class TestChangedNames(unittest.TestCase):
    def test_one_changed_value_names_that_variable(self) -> None:
        self.assertEqual(group_vars.changed_names(BASE, BASE.replace("developer", "consumer")),
                         {"audience"})

    def test_a_change_inside_a_block_names_its_key(self) -> None:
        self.assertEqual(group_vars.changed_names(BASE, BASE.replace("  - vim\n", "")), {"packages"})

    def test_a_comment_or_blank_line_names_nothing(self) -> None:
        edited = BASE.replace("# Who uses it.\n", "# Who uses the machine.\n\n")
        self.assertEqual(group_vars.changed_names(BASE, edited), set())

    def test_an_added_variable_is_named(self) -> None:
        self.assertEqual(group_vars.changed_names(BASE, BASE + "extra: 1\n"), {"extra"})

    def test_a_removed_variable_is_named(self) -> None:
        self.assertEqual(group_vars.changed_names(BASE, BASE.replace("audience: developer\n", "")),
                         {"audience"})

    def test_a_variable_whose_value_uses_a_changed_one_is_named_too(self) -> None:
        """`profile` is computed from `_target`: a play reading `profile` reads the change."""
        edited = BASE.replace("systemctl get-default", "systemctl --user get-default")
        self.assertEqual(group_vars.changed_names(BASE, edited), {"_target", "profile"})

    def test_a_file_added_or_removed_names_every_variable(self) -> None:
        every = {"_target", "profile", "audience", "packages"}
        self.assertEqual(group_vars.changed_names(None, BASE), every)
        self.assertEqual(group_vars.changed_names(BASE, None), every)


class TestNamesRead(unittest.TestCase):
    def test_a_name_is_read_where_it_stands_as_a_whole_word(self) -> None:
        text = "when: audience == 'developer'\nx: \"{{ hostvars['localhost']['profile'] }}\"\n"
        self.assertEqual(group_vars.names_read({"audience", "profile", "packages"}, text),
                         ["audience", "profile"])

    def test_a_longer_name_holding_it_is_not_a_read(self) -> None:
        self.assertEqual(group_vars.names_read({"audience"}, "install_audience_extra: 1\naudiences\n"), [])


class TestPlayText(unittest.TestCase):
    """`play_text` lists a play's input directories through git (issue #198), so each test root
    is a git checkout; a file not yet committed and not ignored is still an input."""

    def test_reads_its_exact_files_and_the_files_under_its_directories(self) -> None:
        with tempfile.TemporaryDirectory() as root:
            _git(root, "init", "-q")
            _write(root, "playbooks/imports/play-a.yml", "when: audience\n")
            _write(root, "files/etc/a.conf.j2", "{{ profile }}\n")
            _write(root, "files/blob.bin", b"\xff\xfe\x00 packages")
            inputs = Inputs(exact={"playbooks/imports/play-a.yml", "files/gone.txt"},
                            prefixes={"files/"})
            text = group_vars.play_text(root, inputs)
            self.assertIn("audience", text)
            self.assertIn("profile", text)
            self.assertNotIn("packages", text)

    def test_a_named_pipe_under_a_directory_is_skipped_not_opened(self) -> None:
        """Issue #191: opening a named pipe for reading blocks until a writer comes, so a walk
        that opened one never returned. The call runs in a child with a time limit, so a
        regression fails here instead of hanging the suite."""
        with tempfile.TemporaryDirectory() as root:
            _git(root, "init", "-q")
            _write(root, "files/etc/a.conf.j2", "{{ profile }}\n")
            os.mkfifo(os.path.join(root, "files", "etc", "evidence.fifo"))
            child = (
                "import sys\n"
                f"sys.path.insert(0, {REPO_ROOT!r})\n"
                "from helpers.play_ledger import group_vars\n"
                "from helpers.self_update.affected_plays import Inputs\n"
                "sys.stdout.write(group_vars.play_text(sys.argv[1], Inputs(prefixes={'files/'})))\n"
            )
            try:
                done = subprocess.run([sys.executable, "-I", "-c", child, root], capture_output=True,
                                      text=True, timeout=60, check=False)
            except subprocess.TimeoutExpired:
                self.fail("play_text opened the named pipe and blocked")
            self.assertEqual(done.returncode, 0, done.stderr)
            self.assertIn("profile", done.stdout)

    def test_bytecode_git_ignores_under_a_directory_is_not_read(self) -> None:
        """Issue #198: the `__pycache__/*.pyc` beside a play's helper modules changes with the
        interpreter that last ran them and is no input; nor is any other ignored file."""
        with tempfile.TemporaryDirectory() as root:
            _git(root, "init", "-q")
            _write(root, ".gitignore", "__pycache__/\n*.local\n")
            _write(root, "helpers/tool/main.py", "audience = 1\n")
            _write(root, "helpers/tool/__pycache__/main.cpython-313.pyc", "profile packages\n")
            _write(root, "helpers/tool/notes.local", "packages\n")
            _git(root, "add", "helpers/tool/main.py")
            _write(root, "helpers/tool/new_module.py", "_target = 2\n")
            text = group_vars.play_text(root, Inputs(prefixes={"helpers/tool/"}))
            self.assertEqual(group_vars.names_read({"audience", "profile", "packages", "_target"}, text),
                             ["_target", "audience"])

    def test_a_root_git_cannot_list_is_refused_never_walked(self) -> None:
        with tempfile.TemporaryDirectory() as root:
            _write(root, "files/etc/a.conf.j2", "{{ profile }}\n")
            with self.assertRaisesRegex(ValueError, "git rev-parse"):
                group_vars.play_text(root, Inputs(prefixes={"files/"}))


class TestTextAt(unittest.TestCase):
    def test_the_file_at_a_commit_or_none_where_it_is_absent(self) -> None:
        with tempfile.TemporaryDirectory() as root:
            _git(root, "init", "-q")
            _git(root, "config", "user.email", "test@example.com")
            _git(root, "config", "user.name", "test")
            _git(root, "config", "commit.gpgsign", "false")
            _write(root, "README", "x\n")
            _git(root, "add", ".")
            _git(root, "commit", "-q", "-m", "first")
            first = _git(root, "rev-parse", "HEAD").strip()
            _write(root, group_vars.GROUP_VARS, BASE)
            _git(root, "add", ".")
            _git(root, "commit", "-q", "-m", "second")
            second = _git(root, "rev-parse", "HEAD").strip()
            env = _isolated_git_env()
            self.assertIsNone(group_vars.text_at(root, first, env=env))
            self.assertEqual(group_vars.text_at(root, second, env=env), BASE)
            self.assertEqual(group_vars.text_now(root), BASE)
            os.remove(os.path.join(root, group_vars.GROUP_VARS))
            self.assertIsNone(group_vars.text_now(root))

    def test_a_commit_git_cannot_read_raises(self) -> None:
        with tempfile.TemporaryDirectory() as root:
            _git(root, "init", "-q")
            with self.assertRaises(ValueError):
                group_vars.text_at(root, "c" * 40, env=_isolated_git_env())

    def test_it_reads_its_own_root_and_refuses_a_directory_in_another_repository(self) -> None:
        with tempfile.TemporaryDirectory() as scratch:
            pair = GitPair(scratch, {group_vars.GROUP_VARS: BASE})
            for variables in pair.environments():
                with self.subTest(variables=sorted(variables)), pair.named(variables):
                    for env in (None, dict(os.environ)):
                        self.assertEqual(group_vars.text_at(pair.own, pair.commits[pair.own][0], env=env), BASE)
                        with self.assertRaisesRegex(ValueError, "not the top of one"):
                            group_vars.text_at(pair.copy, pair.commits[pair.copy][0], env=env)


if __name__ == "__main__":
    unittest.main()
