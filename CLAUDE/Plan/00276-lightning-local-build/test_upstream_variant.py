"""Tests for the upstream variant (issue #474): clean upstream main installed as upstream-local
beside lts-local, and switch.bash moving the teams between them.

The legs run for real in a throwaway copy of the repository layout, with flatpak as a stub on
PATH that keeps one directory per installed branch and the branch a bare app id resolves to.
Nothing here touches flatpak, and no build runs.

Run from this folder: python3 -m unittest test_upstream_variant
"""

import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

from test_install_deferred import TEAMCHAT_LIGHTNING_STUB

PLAN_DIR = Path(__file__).resolve().parent
REPO = PLAN_DIR.parents[2]
APP_ID = "org.lightning_matrix.Lightning"
ARCH = os.uname().machine
BUILT = "58b90b7e7b0aaa343a7066c9ee8059d20932c279"
LTS_COMMIT = "a" * 64
UP_COMMIT = "b" * 64

# STUB_STATE/installed/<branch>/{commit,files/manifest.json}; STUB_STATE/current names the branch
# a bare app id resolves to. An install of a branch makes it current only when none is.
FLATPAK_STUB = r"""#!/usr/bin/env bash
set -euo pipefail
printf 'flatpak %s\n' "$*" >>"${STUB_EVENTS}"
app=org.lightning_matrix.Lightning
inst="${STUB_STATE}/installed"
case "$*" in
    "ps --columns=application")
        if [[ "${STUB_RUNNING:-0}" == "1" && ! -e "${STUB_EVENTS}.closed" ]]; then printf '%s\n' "${app}"; fi ;;
    "list --user --app --columns=ref")
        for b in "${inst}"/*; do
            [[ -d "${b}" ]] && printf '%s/%s/%s\n' "${app}" "$(uname -m)" "$(basename "${b}")"
        done || true ;;
    "remotes --user --columns=name") printf 'flathub\nlightning-local\n' ;;
    "info --user --show-location "*) b="${4##*//}"; printf '%s\n' "${inst}/${b}" ;;
    "info --user --show-commit "*) b="${4##*//}"; cat "${inst}/${b}/commit" ;;
    "info --user --show-ref ${app}")
        printf 'app/%s/%s/%s\n' "${app}" "$(uname -m)" "$(<"${STUB_STATE}/current")" ;;
    "info --user "*) printf 'Ref: %s\n' "$3" ;;
    "make-current --user ${app} "*)
        [[ -d "${inst}/$4" ]] || exit 1
        if [[ "${STUB_MAKE_CURRENT_IGNORED:-0}" != "1" ]]; then printf '%s\n' "$4" >"${STUB_STATE}/current"; fi ;;
    "install --user --noninteractive --reinstall lightning-local app/"*)
        b="${6##*/}"
        mkdir -p "${inst}/${b}/files"
        printf '{"commit": "%s"}\n' "${STUB_BUILT}" >"${inst}/${b}/files/manifest.json"
        if [[ "${b}" == upstream-local ]]; then c="${STUB_UP_COMMIT}"; else c="${STUB_LTS_COMMIT}"; fi
        printf '%s\n' "${c}" >"${inst}/${b}/commit"
        if [[ ! -e "${STUB_STATE}/current" ]]; then printf '%s\n' "${b}" >"${STUB_STATE}/current"; fi ;;
esac
"""

HARNESS = r"""set -euo pipefail
source "${FAKE_REPO}/CLAUDE/Plan/_planlib.inc.bash"
plan_init "${FAKE_REPO}/CLAUDE/Plan/00276-lightning-local-build/deploy.bash"
plan_mode deploy
source "${PLAN_SCRIPT_DIR}/_lightning-local-build.inc.bash"
llb_teamchat_lightning() { teamchat-lightning "$@"; }
# Tagging reaches lightning-lts with git: test_build_cycle.py. Here it records that it ran.
llb_tag_installed() { printf 'tagged\n' >>"${STUB_EVENTS}"; llbTag="installed/20261209-1"; }
llb_tag_if_untagged() { llb_tag_installed; }
plan_start_log "${RUN_LOG}"
llbSha="${STUB_BUILT}"
mkdir -p "${llbWorkDir}"
case "${STUB_STEP}" in
    variant)
        llb_set_variant "${STUB_VARIANT}" "${STUB_REF:-}" || exit 3
        llb_say "variant=${llbVariant} branch=${llbBranch} ref=${llbRef} ledger=${llbLedger##*/}" ;;
    install)
        llb_set_variant "${STUB_VARIANT}" ""
        llb_install_legs ;;
    switch)
        llb_set_variant "${STUB_VARIANT}" ""
        plan_deploy_leg "target" llb_switch_target
        plan_deploy_leg "close" llb_switch_close
        plan_deploy_leg "current" llb_switch_make_current
        plan_deploy_leg "reopen" llb_reopen_instances ;;
esac
llb_say "AFTER THE LEGS"
plan_finish
"""


class UpstreamVariantTest(unittest.TestCase):
    def setUp(self) -> None:
        self._dir = tempfile.TemporaryDirectory()
        self.tmp = Path(self._dir.name)
        self.repo = self.tmp / "repo"
        plan = self.repo / "CLAUDE/Plan/00276-lightning-local-build"
        plan.mkdir(parents=True)
        (self.repo / ".git").mkdir()
        (self.repo / "ansible.cfg").write_text("[defaults]\n")
        shutil.copy(REPO / "CLAUDE/Plan/_planlib.inc.bash", self.repo / "CLAUDE/Plan/")
        shutil.copy(REPO / "CLAUDE/Plan/_git-cache.inc.bash", self.repo / "CLAUDE/Plan/")
        shutil.copy(PLAN_DIR / "_lightning-local-build.inc.bash", plan)
        self.bin = self.tmp / "bin"
        self.bin.mkdir()
        for name, text in (
            ("flatpak", FLATPAK_STUB),
            ("teamchat-lightning", TEAMCHAT_LIGHTNING_STUB),
        ):
            stub = self.bin / name
            stub.write_text(text)
            stub.chmod(0o755)
        self.home = self.tmp / "home"
        (self.home / f".var/app/{APP_ID}/data").mkdir(parents=True)
        self.state = self.tmp / "state"
        (self.state / "installed").mkdir(parents=True)
        self.events = self.tmp / "events"
        self.events.touch()
        self.harness = self.tmp / "harness.bash"
        self.harness.write_text(HARNESS)

    def tearDown(self) -> None:
        self._dir.cleanup()

    def installed(self, branch: str, commit: str, current: bool = False) -> None:
        deploy = self.state / "installed" / branch
        (deploy / "files").mkdir(parents=True)
        (deploy / "files/manifest.json").write_text('{"commit": "old"}\n')
        (deploy / "commit").write_text(commit + "\n")
        if current:
            (self.state / "current").write_text(branch + "\n")

    def current(self) -> str:
        return (self.state / "current").read_text().strip()

    def run_step(self, step: str, variant: str, **env: str) -> subprocess.CompletedProcess[str]:
        full = {
            **env,
            "PATH": f"{self.bin}:{os.environ['PATH']}",
            "HOME": str(self.home),
            "XDG_DATA_HOME": str(self.home / ".local/share"),
            "FAKE_REPO": str(self.repo),
            "RUN_LOG": str(self.tmp / "run/run.log"),
            "STUB_EVENTS": str(self.events),
            "STUB_STATE": str(self.state),
            "STUB_BUILT": BUILT,
            "STUB_LTS_COMMIT": LTS_COMMIT,
            "STUB_UP_COMMIT": UP_COMMIT,
            "STUB_STEP": step,
            "STUB_VARIANT": variant,
        }
        return subprocess.run(
            ["bash", str(self.harness)],
            stdin=subprocess.DEVNULL,
            capture_output=True,
            text=True,
            env=full,
            check=False,
            timeout=30,
        )

    def lines(self, prefix: str) -> list[str]:
        return [x for x in self.events.read_text().splitlines() if x.startswith(prefix)]

    def test_the_variants_name_their_branch_ref_and_ledger(self) -> None:
        up = self.run_step("variant", "upstream")
        self.assertEqual(up.returncode, 0, up.stderr)
        self.assertIn(
            "variant=upstream branch=upstream-local ref=refs/upstream/main "
            "ledger=installed-builds-upstream.tsv",
            up.stdout,
        )
        lts = self.run_step("variant", "lts")
        self.assertIn("variant=lts branch=lts-local ref=lts ledger=installed-builds.tsv", lts.stdout)
        ref = self.run_step("variant", "lts", STUB_REF="v1")
        self.assertIn("ref=v1", ref.stdout)

    def test_a_ref_with_the_upstream_variant_and_an_unknown_variant_are_refused(self) -> None:
        both = self.run_step("variant", "upstream", STUB_REF="lts")
        self.assertNotEqual(both.returncode, 0)
        self.assertIn("--ref and --variant upstream together", both.stdout + both.stderr)
        unknown = self.run_step("variant", "nightly")
        self.assertNotEqual(unknown.returncode, 0)
        self.assertIn("it is lts or upstream", unknown.stdout + unknown.stderr)

    def test_upstream_installs_beside_lts_and_touches_nothing_running(self) -> None:
        self.installed("lts-local", LTS_COMMIT, current=True)
        res = self.run_step("install", "upstream", STUB_RUNNING="1")
        out = res.stdout + res.stderr
        self.assertEqual(res.returncode, 0, out)
        self.assertIn("AFTER THE LEGS", res.stdout)
        installs = self.lines("flatpak install")
        self.assertEqual(len(installs), 1, installs)
        self.assertIn(f"app/{APP_ID}/{ARCH}/upstream-local", installs[0])
        self.assertEqual(self.lines("teamchat-lightning"), [], "an instance was closed")
        self.assertFalse(
            (self.home / "lightning-data-backups").exists(), "a data copy was taken"
        )
        self.assertEqual(self.lines("flatpak ps"), [], "running instances were looked at")
        self.assertEqual(self.current(), "lts-local")
        self.assertIn(f"flatpak make-current --user {APP_ID} lts-local", self.events.read_text())
        self.assertIn("a bare 'flatpak run", res.stdout)

    def test_a_bare_run_stays_on_lts_even_when_the_install_moved_it(self) -> None:
        self.installed("lts-local", LTS_COMMIT)
        (self.state / "current").write_text("upstream-local\n")
        res = self.run_step("install", "upstream")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertEqual(self.current(), "lts-local")

    def test_a_make_current_that_flatpak_ignores_fails_naming_both_branches(self) -> None:
        self.installed("lts-local", LTS_COMMIT)
        (self.state / "current").write_text("upstream-local\n")
        res = self.run_step("install", "upstream", STUB_MAKE_CURRENT_IGNORED="1")
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("resolves to 'app/", res.stdout + res.stderr)
        self.assertNotIn("AFTER THE LEGS", res.stdout)

    def test_the_upstream_commit_already_installed_installs_nothing(self) -> None:
        self.installed("lts-local", LTS_COMMIT, current=True)
        self.installed("upstream-local", UP_COMMIT)
        (self.state / "installed/upstream-local/files/manifest.json").write_text(
            f'{{"commit": "{BUILT}"}}\n'
        )
        res = self.run_step("install", "upstream")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertEqual(self.lines("flatpak install"), [])
        self.assertIn("nothing to install", res.stdout)

    def test_the_lts_install_puts_lts_back_as_the_bare_run_when_upstream_is_installed(
        self,
    ) -> None:
        self.installed("lts-local", LTS_COMMIT)
        self.installed("upstream-local", UP_COMMIT, current=True)
        res = self.run_step("install", "lts")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertEqual(self.current(), "lts-local")

    def test_the_lts_install_with_no_upstream_branch_makes_no_extra_call(self) -> None:
        self.installed("lts-local", LTS_COMMIT, current=True)
        res = self.run_step("install", "lts")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertNotIn("make-current", self.events.read_text())

    def test_switch_closes_then_switches_then_opens_on_the_chosen_commit(self) -> None:
        self.installed("lts-local", LTS_COMMIT, current=True)
        self.installed("upstream-local", UP_COMMIT)
        res = self.run_step("switch", "upstream", STUB_RUNNING="1")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertEqual(self.current(), "upstream-local")
        events = [x for x in self.events.read_text().splitlines() if "make-current" in x or x.startswith("teamchat-lightning")]
        self.assertTrue(events[0].startswith("teamchat-lightning close"), events)
        self.assertIn("make-current", events[1])
        self.assertTrue(events[2].startswith("teamchat-lightning reopen"), events)
        self.assertIn(f"--commit {UP_COMMIT}", events[2])

    def test_switch_with_an_instance_that_will_not_close_changes_nothing(self) -> None:
        self.installed("lts-local", LTS_COMMIT, current=True)
        self.installed("upstream-local", UP_COMMIT)
        res = self.run_step("switch", "upstream", STUB_RUNNING="1", STUB_CLOSE_RC="1")
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("nothing was switched", res.stdout + res.stderr)
        self.assertEqual(self.current(), "lts-local")
        self.assertNotIn("make-current", self.events.read_text())

    def test_switch_to_a_branch_that_is_not_installed_fails_naming_the_deploy(self) -> None:
        self.installed("lts-local", LTS_COMMIT, current=True)
        res = self.run_step("switch", "upstream")
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("upstream-local is not installed", res.stdout + res.stderr)
        self.assertIn("deploy-upstream.bash", res.stdout + res.stderr)
        self.assertEqual(self.lines("teamchat-lightning"), [])


if __name__ == "__main__":
    unittest.main()
