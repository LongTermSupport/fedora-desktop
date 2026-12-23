"""What play-git-configure-and-tools.yml trusts for the host's git logins (#471).

Two parts of the play, each read out of the real play file:

1. The organisations each GitHub account administers: the play's own shell block is run by
   bash against a fake gh on PATH, which answers the memberships call by applying the play's
   own --jq filter (with jq) to a recorded-shape reply. Only an active admin membership is
   trusted automatically; an organisation the account is only a member of is listed by hand.
2. The git_trusted_remotes entries, in the owner's three forms ("I'd suggest trust can be
   org/* or org/name* or org/name"): the play's assert conditions are templated by the real
   ansible over each entry, so a malformed one fails the play.

Nothing reaches GitHub. Every name here is invented. The play file is parsed under the
interpreter from `ansible-playbook`'s shebang (its venv has PyYAML and ansible), as
test_play_pinned_list.py does; this file stays stdlib-only.
"""

from __future__ import annotations

import json
import os
import pathlib
import shutil
import subprocess
import sys
import tempfile
import textwrap
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parents[3]))

from helpers.github_scopes.scopes import ORG_MEMBERSHIPS_READ, load_required, missing

REPO_ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", ".."))
PLAY = os.path.join(
    REPO_ROOT, "playbooks", "imports", "play-git-configure-and-tools.yml"
)
SCOPES = os.path.join(REPO_ROOT, "vars", "github-required-scopes.yml")

#: The org query is found by what it registers, so a renamed task still meets this test.
REGISTER = "git_trusted_account_orgs"

#: The entry check is found by what it loops over.
ENTRY_LOOP = "{{ git_trusted_remotes | default([]) }}"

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

#: Runs under the ansible interpreter: reads {play, loop, entries} on stdin and prints, for each
#: entry, whether every condition of the assert looping over `loop` holds for it.
ASSERT_PROBE = textwrap.dedent(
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
    found = [t["ansible.builtin.assert"] for t in play["tasks"] if t.get("loop") == req["loop"] and "ansible.builtin.assert" in t]
    if not found:
        sys.exit(f"no assert loops over {req['loop']}")
    out = {}
    for entry in req["entries"]:
        templar = Templar(loader=DataLoader(), variables={"item": entry})
        out[entry] = [
            a["fail_msg"] for a in found
            if not all(bool(templar.template(trust_as_template("{{ " + c + " }}"))) for c in a["that"])
        ]
    print(json.dumps(out))
    """
)

#: GET /user/memberships/orgs, in the shape GitHub answers it.
MEMBERSHIPS = [
    {"state": "active", "role": "admin", "organization": {"login": "lanternworks"}},
    {
        "state": "active",
        "role": "member",
        "organization": {"login": "quill-and-ferry"},
    },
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

#: Entries the play accepts: each form over ssh:// (with a port) and scp-like ssh, and org/* and
#: org/name over https.
GOOD_ENTRIES = [
    "https://github.com/quill-and-ferry/*",
    "https://github.com/quill-and-ferry/",  # the older form, read as org/*
    "git@github.com:quill-and-ferry/",
    "ssh://git@git.example.com:2222/team/",
    "https://github.com/quill-and-ferry/app",
    "https://git.example.com:8443/team/app.git",
    "git@github.com:quill-and-ferry/*",
    "git@github.com-work:quill-and-ferry/tool*",
    "ssh://git@git.example.com:2222/team/*",
    "ssh://git@git.example.com/team/app",
]

#: Entries the play refuses, each naming what is wrong with it.
BAD_ENTRIES = [
    "https://github.com/quill-and-ferry",  # no repository part
    "https://github.com/*",  # every organisation
    "https://github.com/quill*/app",  # a * in the organisation
    "https://github.com/quill-and-ferry/a*b",  # a * not at the end
    "https://github.com/quill-and-ferry/**",  # two *
    "https://github.com/quill-and-ferry/app/sub",  # deeper than org/name
    "https://github.com/../app",  # a .. segment
    "https://github.com/quill-and-ferry/..*",  # a .. name prefix
    "http://github.com/quill-and-ferry/*",  # not https
    "git@github.com:/quill-and-ferry/*",  # scp-like with a leading /
    "git@github.com:2222/team/*",  # a port in scp-like form
    "file:///srv/repo",
    "https://github.com/quill and ferry/*",
    "https://github.com/quill-and-ferry/tool*",  # a name prefix over https
]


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


def _under_ansible(test: unittest.TestCase, argv: list[str], stdin: str = "") -> dict:
    result = subprocess.run(
        [_ansible_python(), "-I", "-c", *argv],
        input=stdin,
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
        self.task = _under_ansible(self, [PROBE, REGISTER, PLAY])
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

    def test_only_an_active_admin_membership_is_trusted_automatically(self) -> None:
        result = self._run_block()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(result.stdout.splitlines(), ["lanternworks"])

    def test_the_query_is_asked_as_the_account_itself(self) -> None:
        result = self._run_block()
        self.assertEqual(result.returncode, 0, result.stderr)
        with open(self.log, encoding="utf-8") as handle:
            calls = handle.read().splitlines()
        self.assertEqual(
            calls[0], "auth token --hostname github.com --user example-user"
        )

    def test_the_memberships_call_needs_a_scope_gh_account_setup_grants(self) -> None:
        # GET /user/memberships/orgs needs ORG_MEMBERSHIPS_READ; scripts/gh-account-setup.bash
        # grants each login the scopes vars/github-required-scopes.yml names.
        with open(SCOPES, encoding="utf-8") as handle:
            required = load_required(handle.read())
        self.assertEqual(missing([ORG_MEMBERSHIPS_READ], set(required)), [])


class TestTrustedRemoteEntries(unittest.TestCase):
    def test_each_form_passes_and_each_malformed_entry_fails_the_play(self) -> None:
        request = {
            "play": PLAY,
            "loop": ENTRY_LOOP,
            "entries": GOOD_ENTRIES + BAD_ENTRIES,
        }
        verdicts = _under_ansible(self, [ASSERT_PROBE], json.dumps(request))
        for entry in GOOD_ENTRIES:
            self.assertEqual(verdicts[entry], [], f"refused a good entry: {entry}")
        for entry in BAD_ENTRIES:
            self.assertNotEqual(
                verdicts[entry], [], f"accepted a malformed entry: {entry}"
            )

    def test_an_https_name_prefix_is_refused_saying_it_is_ssh_only(self) -> None:
        entry = "https://github.com/quill-and-ferry/tool*"
        request = {"play": PLAY, "loop": ENTRY_LOOP, "entries": [entry]}
        verdicts = _under_ansible(self, [ASSERT_PROBE], json.dumps(request))
        said = " ".join(verdicts[entry])
        for words in (
            "org/name* is matched only for ssh remotes",
            "list each https repo, or use org/*",
        ):
            self.assertIn(words, said)


if __name__ == "__main__":
    unittest.main()
