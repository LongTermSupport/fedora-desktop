"""Tests for the build-only run (issue #663): deploy.bash --build-only builds the Flatpak into the
build directory the install exports from, then stops with nothing installed, closed, copied or
tagged; and a build that finished is recorded, so a later run (an install) does not build it
again, while a build that failed, a build of another commit, or a build directory that is gone
is built again.

The legs run for real, in a throwaway copy of the repository layout, with flatpak, systemctl,
journalctl, ansible and df replaced by recording stubs on PATH (those of test_build_memory_limit).

Run from this folder: python3 -m unittest test_build_only
"""

import fcntl
import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

from test_build_memory_limit import GIB_IN_KIB, STUBS

PLAN_DIR = Path(__file__).resolve().parent
REPO = PLAN_DIR.parents[2]
SHA = "a" * 40
OTHER_SHA = "b" * 40

# The builder stub of test_build_memory_limit, which also fills the build directory the way a
# finished build does: the directory is the last but one argument of flatpak-builder, and its
# manifest names the commit built. With STUB_DEPLOY set, lts-local is installed from that
# directory (a deploy whose manifest names the commit it was built from).
BUILDER = r"""#!/usr/bin/env bash
set -euo pipefail
if [[ " $* " == *" org.flatpak.Builder "* ]]; then
    printf 'builder %s\n' "$*" >>"${STUB_EVENTS}"
    if [[ "${STUB_BUILD_RC:-0}" == "0" ]]; then
        args=("$@")
        dir="${args[${#args[@]}-2]}"
        mkdir -p "${dir}/files"
        printf '{"commit": "%s"}\n' "${STUB_SHA}" >"${dir}/files/manifest.json"
    fi
    exit "${STUB_BUILD_RC:-0}"
fi
printf 'flatpak %s\n' "$*" >>"${STUB_EVENTS}"
case "$*" in
    "list --user --app --columns=ref")
        if [[ -n "${STUB_DEPLOY:-}" ]]; then
            printf 'org.lightning_matrix.Lightning/%s/lts-local\n' "$(uname -m)"
        fi ;;
    "info --user --show-location org.lightning_matrix.Lightning//lts-local")
        printf '%s\n' "${STUB_DEPLOY}" ;;
esac
"""

HARNESS = r"""set -euo pipefail
source "${FAKE_REPO}/CLAUDE/Plan/_planlib.inc.bash"
plan_init "${FAKE_REPO}/CLAUDE/Plan/00276-lightning-local-build/deploy.bash"
plan_mode deploy
source "${PLAN_SCRIPT_DIR}/_lightning-local-build.inc.bash"
plan_start_log "${RUN_LOG}"
llbManifestDir="${FAKE_REPO}/manifest"
llbMeminfo="${STUB_MEMINFO}"
llbSha="${STUB_SHA-}"
llbReplaceBuild="${STUB_REPLACE_BUILD:-0}"
mkdir -p "${llbManifestDir}"
"${STUB_CALL:-llb_build_legs}"
# Another open file description than the run's own: flock says whether the run still holds it.
if [[ "${STUB_PROBE_LOCK:-0}" == "1" ]] && flock --nonblock "${llbRunLock}" true; then
    llb_say "THE RUN LOCK IS FREE AFTER THE BUILD LEGS"
fi
if [[ "${STUB_BUILD_ONLY:-0}" == "1" ]]; then
    llb_build_only_stop
    plan_finish
fi
llb_say "AFTER THE BUILD LEGS"
plan_finish
"""


class BuildOnlyTest(unittest.TestCase):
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
        for name, body in {**STUBS, "flatpak": BUILDER}.items():
            stub = self.bin / name
            stub.write_text(body)
            stub.chmod(0o755)
        self.runtime = self.tmp / "run-user"
        self.runtime.mkdir()
        self.events = self.tmp / "events"
        self.events.touch()
        self.harness = self.tmp / "harness.bash"
        self.harness.write_text(HARNESS)
        self.meminfo = self.tmp / "meminfo"
        self.meminfo.write_text(
            f"MemTotal:       {96 * GIB_IN_KIB} kB\nMemAvailable:   {66 * GIB_IN_KIB} kB\n"
        )
        self.work = self.repo / "untracked/lightning-local-build"

    def tearDown(self) -> None:
        self._dir.cleanup()

    def run_legs(self, sha: str = SHA, **stub_env: str) -> subprocess.CompletedProcess[str]:
        env = {
            "PATH": f"{self.bin}:{os.environ['PATH']}",
            "HOME": str(self.tmp / "home"),
            "XDG_RUNTIME_DIR": str(self.runtime),
            "FAKE_REPO": str(self.repo),
            "RUN_LOG": str(self.tmp / "run/run.log"),
            "STUB_EVENTS": str(self.events),
            "STUB_BUILD_MEM": "32G",
            "STUB_MEMINFO": str(self.meminfo),
            "STUB_SHA": sha,
            **stub_env,
        }
        return subprocess.run(
            ["bash", str(self.harness)],
            stdin=subprocess.DEVNULL,
            capture_output=True,
            text=True,
            env=env,
            check=False,
            timeout=30,
        )

    def builds(self) -> list[str]:
        return [line for line in self.events.read_text().splitlines() if line.startswith("builder ")]

    def flatpak_calls(self) -> list[str]:
        return [line for line in self.events.read_text().splitlines() if line.startswith("flatpak ")]

    def test_a_build_only_run_builds_and_stops_with_nothing_installed(self) -> None:
        res = self.run_legs(STUB_BUILD_ONLY="1")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertEqual(len(self.builds()), 1)
        self.assertIn("BUILT, NOT INSTALLED", res.stdout)
        self.assertNotIn("AFTER THE BUILD LEGS", res.stdout)
        # The app is read (is it installed), never changed: no install, update or export.
        for call in self.flatpak_calls():
            self.assertNotRegex(call, r"flatpak (install|update|uninstall|remote-add)", call)
            self.assertNotIn("--export-only", call)
        self.assertFalse((self.tmp / "home/lightning-data-backups").exists())

    def test_a_build_that_finished_is_not_built_again(self) -> None:
        self.assertEqual(self.run_legs(STUB_BUILD_ONLY="1").returncode, 0)
        res = self.run_legs()
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertEqual(len(self.builds()), 1, self.builds())
        self.assertIn("already built", res.stdout)
        self.assertIn("AFTER THE BUILD LEGS", res.stdout)

    def test_a_second_build_only_run_builds_nothing_and_still_stops(self) -> None:
        self.assertEqual(self.run_legs(STUB_BUILD_ONLY="1").returncode, 0)
        res = self.run_legs(STUB_BUILD_ONLY="1")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertEqual(len(self.builds()), 1, self.builds())
        self.assertIn("BUILT, NOT INSTALLED", res.stdout)

    def test_a_failed_build_leaves_no_record_so_the_next_run_builds(self) -> None:
        res = self.run_legs(STUB_BUILD_RC="1")
        self.assertNotEqual(res.returncode, 0)
        res = self.run_legs()
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertEqual(len(self.builds()), 2, self.builds())

    def test_a_failed_rebuild_takes_the_record_of_the_earlier_build_away(self) -> None:
        self.assertEqual(self.run_legs().returncode, 0)
        shutil.rmtree(self.work / "build-dir", ignore_errors=True)
        # Another commit builds and fails: nothing says the build directory holds SHA any more.
        self.assertNotEqual(self.run_legs(sha=OTHER_SHA, STUB_BUILD_RC="1").returncode, 0)
        self.assertEqual(self.run_legs().returncode, 0)
        self.assertEqual(len(self.builds()), 3, self.builds())

    def install(self, sha: str) -> str:
        """A deploy of lts-local built from sha, for STUB_DEPLOY."""
        deploy = self.tmp / f"deploy-{sha[:4]}"
        (deploy / "files").mkdir(parents=True)
        (deploy / "files/manifest.json").write_text(f'{{"commit": "{sha}"}}\n')
        return str(deploy)

    def test_a_build_of_another_commit_is_built_once_the_last_is_installed(self) -> None:
        self.assertEqual(self.run_legs().returncode, 0)
        res = self.run_legs(sha=OTHER_SHA, STUB_DEPLOY=self.install(SHA))
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertEqual(len(self.builds()), 2, self.builds())

    # Issue #665: one build directory and one record serve every ref, so a build of another
    # commit would empty the directory of a finished build still waiting for its install.
    def test_a_finished_build_not_installed_is_kept_from_a_build_of_another_commit(self) -> None:
        self.assertEqual(self.run_legs(STUB_BUILD_ONLY="1").returncode, 0)
        res = self.run_legs(sha=OTHER_SHA, STUB_BUILD_ONLY="1")
        self.assertNotEqual(res.returncode, 0, res.stdout)
        self.assertEqual(len(self.builds()), 1, self.builds())
        self.assertIn(SHA[:12], res.stdout + res.stderr)
        self.assertIn("--replace-build", res.stdout + res.stderr)
        self.assertEqual((self.work / "built-commit").read_text(), f"lts-local {SHA}\n")
        self.assertIn(SHA, (self.work / "build-dir/files/manifest.json").read_text())

    def test_a_finished_build_installed_from_another_deploy_is_still_kept(self) -> None:
        self.assertEqual(self.run_legs(STUB_BUILD_ONLY="1").returncode, 0)
        res = self.run_legs(sha=OTHER_SHA, STUB_DEPLOY=self.install("c" * 40))
        self.assertNotEqual(res.returncode, 0, res.stdout)
        self.assertEqual(len(self.builds()), 1, self.builds())

    # A rollback (or a remove) leaves the installed deploy on another commit, but the waiting
    # build was installed before: its branch's ledger of installed builds names it.
    def test_a_finished_build_once_installed_is_built_over_after_a_rollback(self) -> None:
        self.assertEqual(self.run_legs(STUB_BUILD_ONLY="1").returncode, 0)
        (self.work / "installed-builds.tsv").write_text(
            f"2026-12-01 10:00\t{'c' * 40}\t{'1' * 64}\tinstalled/20261201-1\n"
            f"2026-12-02 10:00\t{SHA}\t{'2' * 64}\tinstalled/20261202-1\n"
        )
        res = self.run_legs(sha=OTHER_SHA, STUB_DEPLOY=self.install("c" * 40))
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertEqual(len(self.builds()), 2, self.builds())

    def test_a_build_only_in_the_other_variants_ledger_is_still_kept(self) -> None:
        self.assertEqual(self.run_legs(STUB_BUILD_ONLY="1").returncode, 0)
        (self.work / "installed-builds-upstream.tsv").write_text(
            f"2026-12-02 10:00\t{SHA}\t{'2' * 64}\t-\n"
        )
        res = self.run_legs(sha=OTHER_SHA)
        self.assertNotEqual(res.returncode, 0, res.stdout)
        self.assertEqual(len(self.builds()), 1, self.builds())

    # Two runs at once would share the drop-in, the record and the build directory: a second
    # run stops before it touches any of them, the stale drop-in clear included. The drop-in is
    # the user's (XDG_RUNTIME_DIR), shared by every checkout, so the lock is the user's too: a
    # run from another checkout, with a work dir of its own, is kept out as well.
    def test_a_run_while_another_holds_the_run_lock_stops_and_touches_nothing(self) -> None:
        dropin_dir = self.runtime / "systemd/user/app-flatpak-org.lightning_matrix.Lightning-.scope.d"
        dropin_dir.mkdir(parents=True)
        live = dropin_dir / "zz-lightning-local-build-memory.conf"
        live.write_text("[Scope]\nMemoryMax=32G\n")
        with (self.runtime / "lightning-local-build.lock").open("a") as lock:
            fcntl.flock(lock, fcntl.LOCK_EX | fcntl.LOCK_NB)
            res = self.run_legs()
        self.assertNotEqual(res.returncode, 0, res.stdout)
        self.assertIn("another run", res.stdout + res.stderr)
        self.assertTrue(live.exists())
        self.assertEqual(self.builds(), [])
        self.assertFalse(self.work.exists(), "the refused run made the work dir")

    def test_the_run_lock_is_released_when_the_build_legs_end(self) -> None:
        res = self.run_legs(STUB_PROBE_LOCK="1")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertIn("THE RUN LOCK IS FREE AFTER THE BUILD LEGS", res.stdout)

    def test_the_run_lock_is_released_when_nothing_is_built(self) -> None:
        self.assertEqual(self.run_legs().returncode, 0)
        res = self.run_legs(STUB_PROBE_LOCK="1")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertIn("already built", res.stdout)
        self.assertIn("THE RUN LOCK IS FREE AFTER THE BUILD LEGS", res.stdout)

    # --check runs no fetch, so it does not know the commit a real run would build: the report
    # says what is cached and what a run of each kind would do, and claims nothing about this one.
    def test_the_report_under_check_claims_nothing_about_a_commit_it_does_not_know(self) -> None:
        self.assertEqual(self.run_legs(STUB_BUILD_ONLY="1").returncode, 0)
        res = self.run_legs(sha="", STUB_CALL="llb_report_waiting_build")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertIn(SHA[:12], res.stdout)
        self.assertIn(f"a real run of {SHA[:12]} installs it", res.stdout)
        self.assertIn("--replace-build", res.stdout)

    # --check's read-only report of the cache: which build waits, and whether a run would stop.
    def test_the_report_names_a_waiting_build_that_would_stop_a_run(self) -> None:
        self.assertEqual(self.run_legs(STUB_BUILD_ONLY="1").returncode, 0)
        res = self.run_legs(sha=OTHER_SHA, STUB_CALL="llb_report_waiting_build")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertIn(SHA[:12], res.stdout)
        self.assertIn("--replace-build", res.stdout)
        self.assertEqual(len(self.builds()), 1, self.builds())
        self.assertTrue((self.work / "built-commit").exists())

    def test_the_report_says_an_installed_build_is_free_to_replace(self) -> None:
        self.assertEqual(self.run_legs(STUB_BUILD_ONLY="1").returncode, 0)
        res = self.run_legs(sha=OTHER_SHA, STUB_DEPLOY=self.install(SHA), STUB_CALL="llb_report_waiting_build")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertIn("installed before", res.stdout)
        self.assertNotIn("--replace-build", res.stdout)

    def test_replace_build_builds_over_a_finished_build_not_installed(self) -> None:
        self.assertEqual(self.run_legs(STUB_BUILD_ONLY="1").returncode, 0)
        res = self.run_legs(sha=OTHER_SHA, STUB_REPLACE_BUILD="1")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertEqual(len(self.builds()), 2, self.builds())
        self.assertEqual((self.work / "built-commit").read_text(), f"lts-local {OTHER_SHA}\n")

    # Issue #665: a run ended by SIGKILL (or a power cut) runs no cleanup, so its drop-in stays on
    # Lightning's scopes; the next run clears it before anything else, whether it builds or not.
    def test_a_drop_in_an_earlier_run_left_is_removed_by_a_run_that_builds_nothing(self) -> None:
        self.assertEqual(self.run_legs(STUB_BUILD_ONLY="1").returncode, 0)
        dropin_dir = self.runtime / "systemd/user/app-flatpak-org.lightning_matrix.Lightning-.scope.d"
        dropin_dir.mkdir(parents=True, exist_ok=True)
        stale = dropin_dir / "zz-lightning-local-build-memory.conf"
        stale.write_text("[Scope]\nMemoryMax=32G\n")
        res = self.run_legs()
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertEqual(len(self.builds()), 1, self.builds())
        self.assertFalse(stale.exists(), res.stdout)
        self.assertIn("an earlier run left", res.stdout)

    def test_a_build_directory_that_is_gone_is_built_again(self) -> None:
        self.assertEqual(self.run_legs().returncode, 0)
        built = [p for p in self.work.rglob("manifest.json") if p.parent.name == "files"]
        self.assertEqual(len(built), 1, built)
        shutil.rmtree(built[0].parent.parent)
        self.assertEqual(self.run_legs().returncode, 0)
        self.assertEqual(len(self.builds()), 2, self.builds())


if __name__ == "__main__":
    unittest.main()
