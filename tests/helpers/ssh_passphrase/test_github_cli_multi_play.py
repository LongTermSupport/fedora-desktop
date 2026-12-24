"""The GitHub SSH passphrase in play-github-cli-multi.yml: on a task's stdin, never elsewhere.

Issue #220: the play wrote the vault passphrase to the fixed path /tmp/.github_ssh_pp (any
local user could pre-create, race or read a predictable name in a shared directory) and then
put it back on the key tool's command line, reading that file into the old-passphrase option
and rendering the vault variable into the new-passphrase option. The secret-in-argv gate pins the command-line half for
every file; this test pins both halves for this play, reading its text (stdlib only, so line
by line, comments skipped):

- no line names a path under /tmp;
- the passphrase is rendered only on a `stdin:` line, and the task holding it has no_log.

    python3 -m unittest tests.helpers.ssh_passphrase.test_github_cli_multi_play
"""

from __future__ import annotations

import os
import pathlib
import re
import subprocess
import tempfile
import textwrap
import unittest

REPO_ROOT = pathlib.Path(__file__).resolve().parents[3]
PLAY = REPO_ROOT / "playbooks" / "imports" / "play-github-cli-multi.yml"

RENDERED_SECRET = re.compile(r"\{\{[^}]*\bgithub_ssh_passphrase\b[^}]*\}\}")
FIXED_TMP = re.compile(r"(?<![\w.$}-])/tmp/[\w.-]")
STDIN_LINE = re.compile(r"^\s*stdin:\s")
TASK_START = re.compile(r"^(\s*)- name:")

# The secret-in-argv fixture holds the issue #220 tasks as they were (882dd13c0): the red
# case. It lives there because the gate excludes only that file; a copy here would be a finding.
DEFECT = REPO_ROOT / ".semgrep" / "argv-leak.fixture.yml"


def task_of(lines: list[str], index: int) -> tuple[int, int]:
    """The (start, end) line range of the task holding line index."""
    start = index
    while start >= 0 and not TASK_START.match(lines[start]):
        start -= 1
    if start < 0:
        return index, index + 1
    indent = len(TASK_START.match(lines[start]).group(1))
    end = start + 1
    while end < len(lines):
        line = lines[end]
        if line.strip() and len(line) - len(line.lstrip()) <= indent:
            break
        end += 1
    return start, end


def findings(text: str) -> list[str]:
    lines = text.splitlines()
    out = []
    for number, line in enumerate(lines):
        if line.lstrip().startswith("#"):
            continue
        if FIXED_TMP.search(line):
            out.append(f"line {number + 1}: a path under /tmp")
        if RENDERED_SECRET.search(line):
            if not STDIN_LINE.match(line):
                out.append(f"line {number + 1}: the passphrase rendered outside stdin:")
                continue
            start, end = task_of(lines, number)
            if not any(re.match(r"^\s*no_log:\s*true\s*$", t) for t in lines[start:end]):
                out.append(f"line {number + 1}: the passphrase on stdin without no_log")
    return out


class TestThePassphraseStaysOnStdin(unittest.TestCase):
    def test_the_play_has_no_finding(self):
        self.assertEqual(findings(PLAY.read_text(encoding="utf-8")), [])

    def test_the_play_still_hands_the_passphrase_over(self):
        # A play that dropped the passphrase altogether would pass the test above vacuously.
        text = PLAY.read_text(encoding="utf-8")
        on_stdin = [line for line in text.splitlines()
                    if STDIN_LINE.match(line) and RENDERED_SECRET.search(line)]
        self.assertGreaterEqual(len(on_stdin), 3)

    def test_the_issue_220_shape_is_found(self):
        kinds = {f.split(": ", 1)[1] for f in findings(DEFECT.read_text(encoding="utf-8"))}
        self.assertEqual(
            kinds,
            {
                "a path under /tmp",
                "the passphrase rendered outside stdin:",
                "the passphrase on stdin without no_log",
            },
        )


class TestTheKeyAudit(unittest.TestCase):
    """The audit's own shell text, run with stand-ins for gh and ssh-keygen (issue #719)."""

    KEY = "AAAAlocal"

    def audit(self, listing: str, *, gh_status: int = 0,
              keygen_status: int = 0) -> subprocess.CompletedProcess[str]:
        text = PLAY.read_text(encoding="utf-8")
        body = text.partition("- name: Audit local SSH pubkey vs keys installed on GitHub\n")[2]
        body = body.partition("shell: |\n")[2].partition("          args:\n")[0]
        with tempfile.TemporaryDirectory() as tmp:
            home = pathlib.Path(tmp)
            (home / "key.pub").write_text(f"ssh-ed25519 {self.KEY} made by a test\n", encoding="utf-8")
            (home / "listing").write_text(listing, encoding="utf-8")
            script = textwrap.dedent(body)
            script = script.replace("/home/{{ user_login }}/.ssh/github_{{ item.key }}.pub", str(home / "key.pub"))
            script = script.replace("{{ item.value }}", "someone")
            self.assertNotIn("{{", script)
            fakes = {
                "gh": f'[ "$1" = api ] || exit 0\ncat "{home}/listing"\nexit {gh_status}\n',
                # It reads the local key, and no key given on stdin.
                "ssh-keygen": '[ "$2" != - ] || exit 255\n'
                              f'[ {keygen_status} = 0 ] || exit {keygen_status}\n'
                              'echo "256 SHA256:local made by a test (ED25519)"\n',
            }
            for name, lines in fakes.items():
                (home / name).write_text(f"#!/usr/bin/env bash\n{lines}", encoding="utf-8")
                (home / name).chmod(0o755)
            return subprocess.run(["bash", "-c", script], capture_output=True, text=True, check=False, timeout=30,
                                  env={**os.environ, "PATH": f"{home}:{os.environ['PATH']}"})

    def test_a_key_on_github_is_present_though_ssh_keygen_reads_no_listed_key(self):
        done = self.audit(f"ssh-rsa AAAAother\nssh-ed25519 {self.KEY}\n")
        self.assertEqual((done.returncode, done.stdout), (0, "PRESENT:SHA256:local\n"), done.stderr)

    def test_a_key_not_on_github_is_missing(self):
        for listing in ("", "ssh-rsa AAAAother\n", f"ssh-ed25519 {self.KEY}longer\n"):
            with self.subTest(listing=listing):
                self.assertEqual(self.audit(listing).stdout, "MISSING:SHA256:local\n")

    def test_a_listing_that_failed_is_no_answer(self):
        for listing in ("", "ssh-rsa AAAAother\n"):
            with self.subTest(listing=listing):
                done = self.audit(listing, gh_status=1)
                self.assertNotEqual(done.returncode, 0)
                self.assertEqual(done.stdout, "")

    def test_a_local_key_that_cannot_be_read_is_no_answer(self):
        done = self.audit("ssh-rsa AAAAother\n", keygen_status=255)
        self.assertNotEqual(done.returncode, 0)
        self.assertEqual(done.stdout, "")


if __name__ == "__main__":
    unittest.main()
