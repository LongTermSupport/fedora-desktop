"""The organisations play-git-configure-and-tools.yml trusts for each GitHub account (#471).

The owner's answer to which private repositories the shell prompt's background fetch may use
their logins for was "trust by org": every organisation an account is an active member of,
whatever its role, is trusted; an invitation not yet accepted is not. The play's own shell
block is read out of the play and run by bash against a fake gh on PATH, which answers the
memberships call by applying the play's own --jq filter (with jq) to a recorded-shape reply.
Nothing reaches GitHub. Every name here is invented.

The play file is parsed under the interpreter from `ansible-playbook`'s shebang (its venv has
PyYAML), as test_play_pinned_list.py does; this file stays stdlib-only.
"""

from __future__ import annotations

import json
import os
import shutil
import subprocess
import tempfile
import textwrap
import unittest

from helpers.github_scopes.scopes import load_required

REPO_ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", ".."))
PLAY = os.path.join(
    REPO_ROOT, "playbooks", "imports", "play-git-configure-and-tools.yml"
)
SCOPES = os.path.join(REPO_ROOT, "vars", "github-required-scopes.yml")

#: The task is found by what it registers, so a renamed task still meets this test.
REGISTER = "git_trusted_account_orgs"

#: Runs under the ansible interpreter: prints the shell block of the task registering argv[1].
PROBE = textwrap.dedent(
    r"""
    import json, sys
    import yaml
    with open(sys.argv[2], encoding="utf-8") as handle:
        play = next(p for p in yaml.safe_load(handle) if "hosts" in p)
    found = [t for t in play["tasks"] if t.get("register") == sys.argv[1]]
    if len(found) != 1:
        sys.exit(f"expected one task registering {sys.argv[1]}, found {len(found)}")
    print(json.dumps(found[0]))
    """
)

#: GET /user/memberships/orgs, in the shape GitHub answers it.
MEMBERSHIPS = [
    {"state": "active", "role": "admin", "organization": {"login": "lanternworks"}},
    {"state": "active", "role": "member", "organization": {"login": "quill-and-ferry"}},
    {"state": "pending", "role": "member", "organization": {"login": "invited-only"}},
    {"state": "pending", "role": "admin", "organization": {"login": "invited-admin"}},
]

#: The fake gh: a token for the login, and the memberships call answered through the play's --jq.
FAKE_GH = textwrap.dedent(
    """\
    #!/usr/bin/env bash
    set -euo pipefail
    printf '%s\\n' "$*" >> "$FAKE_GH_LOG"
    if [ "$1 $2" = "auth token" ]; then
        printf 'fake-token-for-test\\n'
        exit 0
    fi
    if [ "$1" = "api" ] && [ "$2" = "--paginate" ] && [ "$3" = "user/memberships/orgs" ] && [ "$4" = "--jq" ]; then
        jq -r "$5" "$FAKE_GH_REPLY"
        exit 0
    fi
    echo "fake gh: unexpected call: $*" >&2
    exit 64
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


def _task(test: unittest.TestCase) -> dict:
    result = subprocess.run(
        [_ansible_python(), "-I", "-c", PROBE, REGISTER, PLAY],
        capture_output=True,
        text=True,
        check=False,
        env={k: v for k, v in os.environ.items() if not k.startswith("ANSIBLE_")},
    )
    if result.returncode != 0:
        test.fail(
            f"the play could not be read under the ansible interpreter:\n{result.stderr.strip()}"
        )
    return json.loads(result.stdout)


class TestTrustedOrganisations(unittest.TestCase):
    def setUp(self) -> None:
        if shutil.which("jq") is None:
            self.fail(
                "jq is not on PATH: the fake gh applies the play's --jq filter with it"
            )
        self.task = _task(self)
        self.work = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.work)
        bindir = os.path.join(self.work, "bin")
        os.mkdir(bindir)
        gh = os.path.join(bindir, "gh")
        with open(gh, "w", encoding="utf-8") as handle:
            handle.write(FAKE_GH)
        os.chmod(gh, 0o755)
        self.reply = os.path.join(self.work, "reply.json")
        with open(self.reply, "w", encoding="utf-8") as handle:
            json.dump(MEMBERSHIPS, handle)
        self.log = os.path.join(self.work, "gh.log")
        self.path = bindir + os.pathsep + os.environ.get("PATH", "")

    def _run_block(self) -> subprocess.CompletedProcess[str]:
        shell = self.task["ansible.builtin.shell"]
        self.assertEqual(self.task["args"]["executable"], "/bin/bash")
        env = {
            "PATH": self.path,
            "HOME": self.work,
            "FAKE_GH_LOG": self.log,
            "FAKE_GH_REPLY": self.reply,
            "GH_LOGIN": "example-user",
        }
        return subprocess.run(
            ["/bin/bash", "-c", shell],
            capture_output=True,
            text=True,
            check=False,
            env=env,
        )

    def test_every_active_membership_is_trusted_whatever_its_role(self) -> None:
        result = self._run_block()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(
            result.stdout.splitlines(), ["lanternworks", "quill-and-ferry"]
        )

    def test_the_query_is_asked_as_the_account_itself(self) -> None:
        result = self._run_block()
        self.assertEqual(result.returncode, 0, result.stderr)
        with open(self.log, encoding="utf-8") as handle:
            calls = handle.read().splitlines()
        self.assertEqual(
            calls[0], "auth token --hostname github.com --user example-user"
        )

    def test_the_memberships_call_needs_a_scope_gh_account_setup_grants(self) -> None:
        # GET /user/memberships/orgs needs read:org; scripts/gh-account-setup.bash grants each
        # login the scopes vars/github-required-scopes.yml names.
        with open(SCOPES, encoding="utf-8") as handle:
            self.assertIn("read:org", load_required(handle.read()))


if __name__ == "__main__":
    unittest.main()
