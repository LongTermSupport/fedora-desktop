"""Tests for finding the team-admin checkout and running its owner-lightning.bash (Plan 00277).

The legs run for real against a throwaway layout: a fake checkout of this repository (its
ansible.cfg, .git and the two sourced files) in a parent directory with zero, one or two sibling
checkouts holding shellscripts/owner-lightning.bash. ansible is a stub on PATH that plays the
ad-hoc copy of team_admin_checkout from host_vars; owner-lightning.bash is a stub that records
where and how it was run. Nothing real is run.

Run from this folder: python3 -m unittest test_find_team_admin_checkout
"""

import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

PLAN_DIR = Path(__file__).resolve().parent
REPO = PLAN_DIR.parents[2]
SCRIPT_REL = "shellscripts/owner-lightning.bash"

ANSIBLE_STUB = r"""#!/usr/bin/env bash
set -euo pipefail
[[ "$*" =~ dest=([^[:space:]]+) ]]
printf 'checkout:%s' "${STUB_OVERRIDE}" >"${BASH_REMATCH[1]}"
"""

CHILD_STUB = r"""#!/usr/bin/env bash
set -euo pipefail
printf 'cwd=%s\n' "$(pwd -P)" >>"${STUB_EVENTS}"
printf 'args=%s\n' "$*" >>"${STUB_EVENTS}"
printf 'planlib-env=%s\n' "${PLAN_MODE:-}${PLAN_REPO_ROOT:-}${PLAN_ASSUME_YES:-}" >>"${STUB_EVENTS}"
printf '==> NEXT, by hand: sign in\n'
exit "${STUB_RC:-0}"
"""

HARNESS = r"""set -euo pipefail
source "${FAKE_REPO}/CLAUDE/Plan/_planlib.inc.bash"
plan_init "${FAKE_REPO}/CLAUDE/Plan/${PLAN_NAME}/deploy.bash"
plan_mode deploy
PLAN_ASSUME_YES=1
export PLAN_ASSUME_YES
source "${PLAN_SCRIPT_DIR}/_owner-lightning-team-account.inc.bash"
plan_deploy_leg "read" olt_read_override
plan_deploy_leg "find" olt_find_checkout
printf 'FOUND=%s\n' "${oltCheckout}"
if [[ -n "${RUN_CA:-}" ]]; then
    plan_deploy_leg "ca" olt_run_bus_ca_first_pass
    printf 'CA-PASSED\n'
fi
if [[ -n "${RUN_CHILD:-}" ]]; then
    plan_deploy_leg "run" olt_run_owner_lightning "${CHILD_OUTPUT}" -y --add-entry
    printf 'CHILD-PASSED\n'
    plan_deploy_leg "hand" olt_hand_steps_to_meta_deploy "${CHILD_OUTPUT}"
    printf 'HANDED\n'
fi
if [[ -n "${RUN_TRIAGE:-}" ]]; then
    plan_deploy_leg "triage" olt_check_after_a_deploy "${CHILD_OUTPUT}"
    printf 'TRIAGE-PASSED\n'
fi
"""

ANSIBLE_RUN_STUB = r"""#!/usr/bin/env bash
set -euo pipefail
printf 'ca-cwd=%s\n' "$(pwd -P)" >>"${STUB_EVENTS}"
printf 'ca-args=%s\n' "$*" >>"${STUB_EVENTS}"
if [[ -t 0 ]]; then stdin=terminal; else stdin=not-a-terminal; fi
printf 'ca-stdin=%s\n' "${stdin}" >>"${STUB_EVENTS}"
printf 'ca-planlib-env=%s\n' "${PLAN_MODE:-}${PLAN_REPO_ROOT:-}${PLAN_ASSUME_YES:-}" >>"${STUB_EVENTS}"
exit "${STUB_CA_RC:-0}"
"""


def command_output(*argv: str) -> str:
    return subprocess.run(argv, capture_output=True, text=True, check=True).stdout.strip()


def write_exec(path: Path, text: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text)
    path.chmod(0o755)


class FindTeamAdminCheckout(unittest.TestCase):
    def setUp(self) -> None:
        # Under untracked/, not the system temp directory: it is this repository's scratch place.
        scratch = REPO / "untracked" / "scratch"
        scratch.mkdir(parents=True, exist_ok=True)
        self.tmp = Path(tempfile.mkdtemp(prefix="test-olt-", dir=scratch)).resolve()
        self.addCleanup(shutil.rmtree, self.tmp)
        self.parent = self.tmp / "parent"
        self.repo = self.parent / "this-checkout"
        plan = self.repo / "CLAUDE" / "Plan" / PLAN_DIR.name
        plan.mkdir(parents=True)
        (self.repo / ".git").mkdir()
        (self.repo / "ansible.cfg").write_text("[defaults]\n")
        shutil.copy(REPO / "CLAUDE/Plan/_planlib.inc.bash", self.repo / "CLAUDE/Plan")
        shutil.copy(PLAN_DIR / "_owner-lightning-team-account.inc.bash", plan)
        self.bin = self.tmp / "bin"
        write_exec(self.bin / "ansible", ANSIBLE_STUB)
        self.events = self.tmp / "events"

    def sibling(self, name: str, with_script: bool = True) -> Path:
        path = self.parent / name
        path.mkdir(parents=True)
        if with_script:
            write_exec(path / SCRIPT_REL, CHILD_STUB)
            write_exec(path / "shellscripts" / "ansible-run.bash", ANSIBLE_RUN_STUB)
        return path

    def deploy_record(self) -> Path:
        return self.repo / "untracked/owner-lightning-team-account/last-deploy-output"

    def run_harness(
        self,
        override: str = "",
        run_child: bool = False,
        rc: int = 0,
        run_ca: bool = False,
        ca_rc: int = 0,
        run_triage: bool = False,
        owner_steps: str = "",
    ):
        env = dict(os.environ)
        for name in (
            "PLAN_MODE",
            "PLAN_CHECK",
            "PLAN_ASSUME_YES",
            "PLAN_REPO_ROOT",
            "META_DEPLOY_OWNER_STEPS",
        ):
            env.pop(name, None)
        if owner_steps:
            env["META_DEPLOY_OWNER_STEPS"] = owner_steps
        env.update(
            PATH=f"{self.bin}:{env['PATH']}",
            FAKE_REPO=str(self.repo),
            PLAN_NAME=PLAN_DIR.name,
            STUB_OVERRIDE=override,
            STUB_EVENTS=str(self.events),
            STUB_RC=str(rc),
            CHILD_OUTPUT=str(self.tmp / "child-output.txt"),
            RUN_CHILD="1" if run_child else "",
            RUN_CA="1" if run_ca else "",
            STUB_CA_RC=str(ca_rc),
            RUN_TRIAGE="1" if run_triage else "",
            HOME=str(self.tmp / "home"),
        )
        return subprocess.run(
            ["bash", "-c", HARNESS],
            env=env,
            capture_output=True,
            text=True,
            timeout=60,
            check=False,
        )

    def test_zero_matches_refuses_naming_the_remedy(self) -> None:
        self.sibling("unrelated", with_script=False)
        self.sibling("group/unrelated", with_script=False)
        # Three levels down is out of reach.
        self.sibling("a/b/too-deep")
        result = self.run_harness()
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn("no directory in", result.stderr)
        self.assertIn("team_admin_checkout", result.stderr)
        self.assertNotIn("FOUND=", result.stdout)

    def test_one_match_at_depth_one_is_found(self) -> None:
        admin = self.sibling("admin")
        self.sibling("unrelated", with_script=False)
        result = self.run_harness()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn(f"FOUND={admin}\n", result.stdout)

    def test_one_match_at_depth_two_is_found(self) -> None:
        admin = self.sibling("group/admin")
        self.sibling("group/unrelated", with_script=False)
        self.sibling("unrelated", with_script=False)
        result = self.run_harness()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn(f"FOUND={admin}\n", result.stdout)

    def test_this_checkout_and_its_contents_never_match(self) -> None:
        write_exec(self.repo / SCRIPT_REL, CHILD_STUB)
        write_exec(self.repo / "inner" / SCRIPT_REL, CHILD_STUB)
        result = self.run_harness()
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn("no directory in", result.stderr)

    def test_two_matches_at_depth_one_refuse_and_name_both(self) -> None:
        first = self.sibling("admin-a")
        second = self.sibling("admin-b")
        result = self.run_harness()
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn("2 directories in", result.stderr)
        self.assertIn(str(first), result.stderr)
        self.assertIn(str(second), result.stderr)
        self.assertNotIn("FOUND=", result.stdout)

    def test_one_match_at_each_depth_refuses_and_names_both(self) -> None:
        first = self.sibling("admin")
        second = self.sibling("group/admin")
        result = self.run_harness()
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn("2 directories in", result.stderr)
        self.assertIn(str(first), result.stderr)
        self.assertIn(str(second), result.stderr)
        self.assertNotIn("FOUND=", result.stdout)

    def test_override_wins_over_two_matches(self) -> None:
        self.sibling("admin-a")
        self.sibling("admin-b")
        elsewhere = self.tmp / "elsewhere" / "admin"
        write_exec(elsewhere / SCRIPT_REL, CHILD_STUB)
        result = self.run_harness(override=str(elsewhere))
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn(f"FOUND={elsewhere}\n", result.stdout)

    def test_override_without_the_script_refuses(self) -> None:
        self.sibling("admin")
        empty = self.tmp / "empty"
        empty.mkdir()
        result = self.run_harness(override=str(empty))
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn("is not an absolute path to a directory holding", result.stderr)

    def test_relative_override_refuses(self) -> None:
        self.sibling("admin")
        result = self.run_harness(override="admin")
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn("is not an absolute path", result.stderr)

    def test_the_script_runs_from_its_checkout_with_the_deploy_arguments(self) -> None:
        admin = self.sibling("admin")
        result = self.run_harness(run_child=True)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("CHILD-PASSED", result.stdout)
        events = self.events.read_text()
        self.assertIn(f"cwd={admin}\n", events)
        self.assertIn(
            f"args=--team fedora-desktop --fedora-desktop {self.repo} -y --add-entry\n", events
        )
        self.assertIn("planlib-env=\n", events, "this run's planlib state leaked into the child")
        self.assertIn("NEXT, by hand", (self.tmp / "child-output.txt").read_text())

    def test_under_meta_deploy_the_sign_in_steps_go_to_its_owner_steps(self) -> None:
        self.sibling("admin")
        steps = self.tmp / "owner-steps"
        steps.mkdir()
        result = self.run_harness(run_child=True, owner_steps=str(steps))
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("HANDED", result.stdout)
        handed = (steps / "00277-owner-lightning-sign-in.txt").read_text()
        self.assertIn("NEXT, by hand", handed)
        self.assertIn("NOW SIGN IN to fedora-desktop", handed)

    def test_outside_meta_deploy_nothing_is_handed_on(self) -> None:
        self.sibling("admin")
        result = self.run_harness(run_child=True)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("HANDED", result.stdout)

    def test_a_failing_script_fails_the_leg(self) -> None:
        self.sibling("admin")
        result = self.run_harness(run_child=True, rc=3)
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertNotIn("CHILD-PASSED", result.stdout)
        self.assertIn("exited 3", result.stderr)

    def test_the_bus_ca_play_runs_from_the_checkout_for_this_desktop(self) -> None:
        admin = self.sibling("admin")
        result = self.run_harness(run_ca=True)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("CA-PASSED", result.stdout)
        events = self.events.read_text()
        self.assertIn(f"ca-cwd={admin}\n", events)
        desktop = f"{command_output('id', '-un')}@{command_output('hostname', '-s')}"
        self.assertIn(
            "ca-args=home-server -- ansible-playbook "
            "playbooks/home-server/guests/play-home-server-operator-bus-ca.yml "
            f"-e operator_desktop_id={desktop}\n",
            events,
        )
        self.assertIn("ca-stdin=not-a-terminal\n", events, "the play could wait on a prompt")
        self.assertIn("ca-planlib-env=\n", events, "this run's planlib state leaked into the play")

    def test_a_failing_bus_ca_play_fails_the_leg(self) -> None:
        self.sibling("admin")
        result = self.run_harness(run_ca=True, ca_rc=2)
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertNotIn("CA-PASSED", result.stdout)
        self.assertIn("exited 2", result.stderr)

    def test_triage_before_any_deploy_says_the_deploy_installs_the_ca(self) -> None:
        self.sibling("admin")
        result = self.run_harness(run_triage=True)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("TRIAGE-PASSED", result.stdout)
        self.assertIn("deploy.bash installs the team's CA first", result.stdout)
        self.assertFalse(self.events.exists(), "owner-lightning.bash --check ran before any deploy")

    def test_triage_after_a_deploy_runs_the_check_and_its_failure_fails(self) -> None:
        self.sibling("admin")
        self.deploy_record().parent.mkdir(parents=True)
        self.deploy_record().write_text("/nowhere/owner-lightning-output.txt\n")
        result = self.run_harness(run_triage=True)
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("args=--team fedora-desktop", self.events.read_text())
        self.assertIn("--check\n", self.events.read_text())
        failed = self.run_harness(run_triage=True, rc=1)
        self.assertNotEqual(failed.returncode, 0, failed.stdout)
        self.assertNotIn("TRIAGE-PASSED", failed.stdout)

    def test_deploy_runs_the_ca_play_before_owner_lightning(self) -> None:
        text = (PLAN_DIR / "deploy.bash").read_text()
        ca_leg = text.index("olt_run_bus_ca_first_pass")
        child_leg = text.index("olt_run_owner_lightning")
        self.assertLess(ca_leg, child_leg, "the CA's first pass must run before owner-lightning.bash")


if __name__ == "__main__":
    unittest.main()
