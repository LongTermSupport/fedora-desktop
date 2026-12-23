"""Tests for placing the fedora-desktop host seat on the laptop (Plan 00279).

The legs run for real against a throwaway layout: a fake checkout of this repository (its
ansible.cfg, .git, the plan library, Plan 00277's include, which owns the team-admin checkout's
discovery, and this plan's include) in a parent directory with a sibling team-admin checkout.
ansible is a stub on PATH that plays the ad-hoc read of team_admin_checkout from host_vars;
shellscripts/bus-seats-place-laptop.bash is a stub that records where and how it was run.
Nothing real is run.

Run from this folder: python3 -m unittest test_place_laptop_seat
"""

import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

PLAN_DIR = Path(__file__).resolve().parent
REPO = PLAN_DIR.parents[2]
DISCOVERY_PLAN = "00277-owner-lightning-team-account"
DISCOVERY_INC = "_owner-lightning-team-account.inc.bash"
THIS_INCS = ("_laptop-host-seat.inc.bash", "_laptop-host-seat-run.inc.bash")
PLACE_REL = "shellscripts/bus-seats-place-laptop.bash"
DISCOVERY_MARKER_REL = "shellscripts/owner-lightning.bash"

ANSIBLE_STUB = r"""#!/usr/bin/env bash
set -euo pipefail
[[ "$*" =~ dest=([^[:space:]]+) ]]
printf 'checkout:%s' "${STUB_OVERRIDE}" >"${BASH_REMATCH[1]}"
"""

PLACE_STUB = r"""#!/usr/bin/env bash
set -euo pipefail
printf 'cwd=%s\n' "$(pwd -P)" >>"${STUB_EVENTS}"
printf 'args=%s\n' "$*" >>"${STUB_EVENTS}"
if IFS= read -r line; then stdin="read:${line}"; else stdin=closed; fi
printf 'stdin=%s\n' "${stdin}" >>"${STUB_EVENTS}"
printf 'planlib-env=%s\n' "${PLAN_MODE:-}${PLAN_REPO_ROOT:-}${PLAN_ASSUME_YES:-}${PLAN_RUN_DIR:-}" >>"${STUB_EVENTS}"
if [[ -n "${STUB_ALREADY_PLACED:-}" && "$*" == *--check* ]]; then
    printf "the seat is already in this user's pool (%s); nothing was pulled or placed\n" "${STUB_ALREADY_PLACED}"
    if [[ "${STUB_RC:-0}" -ne 0 ]]; then exit "${STUB_RC}"; fi
    exit 1
fi
printf 'placed the seat\n'
exit "${STUB_RC:-0}"
"""

HARNESS = r"""set -euo pipefail
source "${FAKE_REPO}/CLAUDE/Plan/_planlib.inc.bash"
plan_init "${FAKE_REPO}/CLAUDE/Plan/${PLAN_NAME}/deploy.bash"
plan_mode deploy
PLAN_ASSUME_YES=1
export PLAN_ASSUME_YES
source "${PLAN_SCRIPT_DIR}/_laptop-host-seat.inc.bash"
printf 'SOURCED\n'
plan_deploy_leg "read" olt_read_override
plan_deploy_leg "find" olt_find_checkout
printf 'FOUND=%s\n' "${oltCheckout}"
plan_deploy_leg "${LEG}" "lhs_${LEG}" "${OUTPUT}"
printf 'LEG-PASSED\n'
lhs_start_box
"""


def write_exec(path: Path, text: str) -> None:
    path.parent.mkdir(parents=True, exist_ok=True)
    path.write_text(text)
    path.chmod(0o755)


COMPLETED = "CLAUDE/Plan/Completed"


def discovery_inc_source() -> Path:
    return REPO / COMPLETED / DISCOVERY_PLAN / DISCOVERY_INC


class PlaceLaptopSeat(unittest.TestCase):
    def setUp(self) -> None:
        # Under untracked/, not the system temp directory: it is this repository's scratch place.
        scratch = REPO / "untracked" / "scratch"
        scratch.mkdir(parents=True, exist_ok=True)
        self.tmp = Path(tempfile.mkdtemp(prefix="test-lhs-", dir=scratch)).resolve()
        self.addCleanup(shutil.rmtree, self.tmp)
        self.parent = self.tmp / "parent"
        self.repo = self.parent / "this-checkout"
        plan = self.repo / "CLAUDE" / "Plan" / PLAN_DIR.name
        plan.mkdir(parents=True)
        (self.repo / ".git").mkdir()
        (self.repo / "ansible.cfg").write_text("[defaults]\n")
        shutil.copy(REPO / "CLAUDE/Plan/_planlib.inc.bash", self.repo / "CLAUDE/Plan")
        for name in THIS_INCS:
            shutil.copy(PLAN_DIR / name, plan)
        self.place_discovery(self.repo / COMPLETED)
        self.bin = self.tmp / "bin"
        write_exec(self.bin / "ansible", ANSIBLE_STUB)
        self.events = self.tmp / "events"
        self.output = self.tmp / "place-output.txt"

    def place_discovery(self, folder: Path) -> None:
        target = folder / DISCOVERY_PLAN
        target.mkdir(parents=True)
        shutil.copy(discovery_inc_source(), target)

    def admin(self, with_place: bool = True) -> Path:
        path = self.parent / "admin"
        write_exec(path / DISCOVERY_MARKER_REL, "#!/usr/bin/env bash\nexit 99\n")
        if with_place:
            write_exec(path / PLACE_REL, PLACE_STUB)
        return path

    def run_harness(self, leg: str, rc: int = 0, already_placed: str = ""):
        env = dict(os.environ)
        for name in ("PLAN_MODE", "PLAN_CHECK", "PLAN_ASSUME_YES", "PLAN_REPO_ROOT", "PLAN_RUN_DIR"):
            env.pop(name, None)
        env.update(
            PATH=f"{self.bin}:{env['PATH']}",
            FAKE_REPO=str(self.repo),
            PLAN_NAME=PLAN_DIR.name,
            STUB_OVERRIDE="",
            STUB_EVENTS=str(self.events),
            STUB_RC=str(rc),
            STUB_ALREADY_PLACED=already_placed,
            LEG=leg,
            OUTPUT=str(self.output),
            HOME=str(self.tmp / "home"),
        )
        # Input is offered on stdin: a script that could read it would record it.
        return subprocess.run(
            ["bash", "-c", HARNESS],
            env=env,
            input="yes\n",
            capture_output=True,
            text=True,
            timeout=60,
            check=False,
        )

    def test_place_runs_from_the_checkout_with_team_and_yes(self) -> None:
        admin = self.admin()
        result = self.run_harness("place")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn(f"FOUND={admin}\n", result.stdout)
        self.assertIn("LEG-PASSED", result.stdout)
        events = self.events.read_text()
        self.assertIn(f"cwd={admin}\n", events)
        self.assertIn("args=--team fedora-desktop -y\n", events)
        self.assertIn("stdin=closed\n", events, "the place script could read the terminal")
        self.assertIn("planlib-env=\n", events, "this run's planlib state leaked into the script")
        self.assertIn("placed the seat", self.output.read_text(), "the output was not kept")
        self.assertIn("placed the seat", result.stdout, "the output was not shown live")

    def test_check_runs_the_script_with_check_and_never_yes(self) -> None:
        admin = self.admin()
        result = self.run_harness("check")
        self.assertEqual(result.returncode, 0, result.stderr)
        events = self.events.read_text()
        self.assertIn(f"cwd={admin}\n", events)
        self.assertIn("args=--team fedora-desktop --check\n", events)
        # The flag is looked for among the arguments: the record also names a scratch
        # directory whose random part can hold any short token.
        args_line = next(line for line in events.splitlines() if line.startswith("args="))
        self.assertNotIn("-y", args_line.removeprefix("args=").split())
        self.assertIn("stdin=closed\n", events)

    def test_a_failing_place_script_fails_the_leg(self) -> None:
        self.admin()
        result = self.run_harness("place", rc=1)
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertNotIn("LEG-PASSED", result.stdout)
        self.assertIn("exited 1", result.stderr)

    def test_a_failing_check_fails_the_leg(self) -> None:
        self.admin()
        result = self.run_harness("check", rc=64)
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertNotIn("LEG-PASSED", result.stdout)
        self.assertIn("exited 64", result.stderr)
        self.assertNotIn("already placed", result.stdout + result.stderr)

    def test_a_check_saying_the_seat_is_already_placed_passes_the_leg(self) -> None:
        self.admin()
        result = self.run_harness("check", already_placed="seat-x")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("LEG-PASSED", result.stdout)
        self.assertIn("already placed in this user's pool: nothing to place", result.stdout + result.stderr)

    def test_an_already_placed_line_does_not_rescue_another_exit_status(self) -> None:
        self.admin()
        result = self.run_harness("check", rc=64, already_placed="seat-x")
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertNotIn("LEG-PASSED", result.stdout)
        self.assertIn("exited 64", result.stderr)

    def test_a_checkout_without_the_place_script_refuses(self) -> None:
        self.admin(with_place=False)
        result = self.run_harness("place")
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertIn(PLACE_REL, result.stderr)
        self.assertIn("update that checkout", result.stderr)
        self.assertFalse(self.events.exists())

    def test_the_box_names_the_start_command(self) -> None:
        self.admin()
        result = self.run_harness("place")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("cc --teams fedora-desktop", result.stdout)
        self.assertIn("outside ccy's tmux", result.stdout)

    def test_missing_discovery_fails_before_anything_runs(self) -> None:
        shutil.rmtree(self.repo / COMPLETED / DISCOVERY_PLAN)
        self.admin()
        result = self.run_harness("place")
        self.assertNotEqual(result.returncode, 0, result.stdout)
        self.assertNotIn("SOURCED", result.stdout)
        self.assertIn(DISCOVERY_INC, result.stderr)
        self.assertFalse(self.events.exists())

    def test_deploy_places_and_triage_only_checks(self) -> None:
        deploy = (PLAN_DIR / "deploy.bash").read_text()
        triage = (PLAN_DIR / "triage.bash").read_text()
        self.assertIn("lhs_place ", deploy)
        self.assertIn("lhs_start_box", deploy)
        self.assertNotIn("lhs_check", deploy)
        self.assertIn("lhs_check ", triage)
        self.assertNotIn("lhs_place", triage)
        for text in (deploy, triage):
            self.assertIn("plan_require_host", text)
            self.assertIn("olt_find_checkout", text)


if __name__ == "__main__":
    unittest.main()
