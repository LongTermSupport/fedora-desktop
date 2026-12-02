"""Tests for the install legs while Lightning may be open: a run must neither fail nor prompt.

- The installed lts-local branch already at the commit just built: nothing to install and no
  data copy, whether Lightning runs or not; the run passes and says so.
- A different (or no) installed commit while Lightning runs: no install and no data copy; the
  run passes and says the build installs on the next run with Lightning closed.
- A different commit with Lightning closed: the data copy, then the install, then the verify.

llb_install_legs runs for real, in a throwaway copy of the repository layout, with flatpak as
a recording stub on PATH that keeps a fake installed deploy. Nothing here touches flatpak.

Run from this folder: python3 -m unittest test_install_deferred
"""

import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

PLAN_DIR = Path(__file__).resolve().parent
REPO = PLAN_DIR.parents[2]
APP_ID = "org.lightning_matrix.Lightning"
BUILT = "58b90b7e7b0aaa343a7066c9ee8059d20932c279"
OLDER = "4189a7b32ba35e99047eaa9784f30001f1f92381"

# STUB_DEPLOY is the fake installed deploy: files/manifest.json names its commit. An install
# writes the built commit there and records whether a data copy already existed.
FLATPAK_STUB = r"""#!/usr/bin/env bash
set -euo pipefail
printf 'flatpak %s\n' "$*" >>"${STUB_EVENTS}"
case "$*" in
    "ps --columns=application")
        if [[ "${STUB_RUNNING}" == "1" ]]; then printf '%s\n' org.lightning_matrix.Lightning; fi ;;
    "list --user --app --columns=ref")
        if [[ -e "${STUB_DEPLOY}/files/manifest.json" ]]; then
            printf 'org.lightning_matrix.Lightning/%s/lts-local\n' "$(uname -m)"
        fi ;;
    "remotes --user --columns=name") printf 'flathub\n' ;;
    "info --user --show-location org.lightning_matrix.Lightning//lts-local")
        printf '%s\n' "${STUB_DEPLOY}" ;;
    "info --user org.lightning_matrix.Lightning//lts-local") printf 'Ref: lts-local\n' ;;
    install*)
        backups="$(find "${HOME}/lightning-data-backups" -mindepth 1 -maxdepth 1 2>/dev/null | wc -l)"
        printf 'install backups=%s\n' "${backups}" >>"${STUB_EVENTS}"
        mkdir -p "${STUB_DEPLOY}/files"
        printf '{"commit": "%s"}\n' "${STUB_BUILT}" >"${STUB_DEPLOY}/files/manifest.json" ;;
esac
"""

HARNESS = r"""set -euo pipefail
source "${FAKE_REPO}/CLAUDE/Plan/_planlib.inc.bash"
plan_init "${FAKE_REPO}/CLAUDE/Plan/00276-lightning-local-build/deploy.bash"
plan_mode deploy
source "${PLAN_SCRIPT_DIR}/_lightning-local-build.inc.bash"
plan_start_log "${RUN_LOG}"
llbSha="${STUB_BUILT}"
llb_install_legs
llb_say "AFTER THE INSTALL LEGS"
plan_finish
"""


class InstallDeferredTest(unittest.TestCase):
    def setUp(self) -> None:
        self._dir = tempfile.TemporaryDirectory()
        self.tmp = Path(self._dir.name)
        self.repo = self.tmp / "repo"
        plan = self.repo / "CLAUDE/Plan/00276-lightning-local-build"
        plan.mkdir(parents=True)
        (self.repo / ".git").mkdir()
        (self.repo / "ansible.cfg").write_text("[defaults]\n")
        shutil.copy(REPO / "CLAUDE/Plan/_planlib.inc.bash", self.repo / "CLAUDE/Plan/")
        shutil.copy(PLAN_DIR / "_lightning-local-build.inc.bash", plan)
        self.bin = self.tmp / "bin"
        self.bin.mkdir()
        stub = self.bin / "flatpak"
        stub.write_text(FLATPAK_STUB)
        stub.chmod(0o755)
        self.home = self.tmp / "home"
        data = self.home / f".var/app/{APP_ID}"
        (data / "data").mkdir(parents=True)
        (data / "data/store").write_text("rooms\n")
        (data / "cache").mkdir()
        self.backups = self.home / "lightning-data-backups"
        self.deploy = self.tmp / "deploy"
        self.events = self.tmp / "events"
        self.events.touch()
        self.harness = self.tmp / "harness.bash"
        self.harness.write_text(HARNESS)

    def tearDown(self) -> None:
        self._dir.cleanup()

    def installed(self, sha: str) -> None:
        (self.deploy / "files").mkdir(parents=True)
        (self.deploy / "files/manifest.json").write_text(f'{{"commit": "{sha}"}}\n')

    def run_legs(self, running: bool) -> subprocess.CompletedProcess[str]:
        env = {
            "PATH": f"{self.bin}:{os.environ['PATH']}",
            "HOME": str(self.home),
            "XDG_DATA_HOME": str(self.home / ".local/share"),
            "FAKE_REPO": str(self.repo),
            "RUN_LOG": str(self.tmp / "run/run.log"),
            "STUB_EVENTS": str(self.events),
            "STUB_DEPLOY": str(self.deploy),
            "STUB_BUILT": BUILT,
            "STUB_RUNNING": "1" if running else "0",
        }
        return subprocess.run(
            ["bash", str(self.harness)],
            stdin=subprocess.DEVNULL,
            capture_output=True,
            text=True,
            env=env,
            check=False,
            timeout=20,
        )

    def installs(self) -> list[str]:
        return [
            line
            for line in self.events.read_text().splitlines()
            if line.startswith("flatpak install")
        ]

    def assert_nothing_changed(self, res: subprocess.CompletedProcess[str]) -> None:
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertIn("AFTER THE INSTALL LEGS", res.stdout)
        self.assertEqual(self.installs(), [])
        self.assertFalse(self.backups.exists(), "a data copy was taken")

    def test_built_commit_installed_and_lightning_open_passes_with_nothing_to_do(
        self,
    ) -> None:
        self.installed(BUILT)
        res = self.run_legs(running=True)
        self.assert_nothing_changed(res)
        self.assertIn(f"{BUILT[:12]} is the installed lts-local", res.stdout)

    def test_built_commit_installed_and_lightning_closed_passes_with_nothing_to_do(
        self,
    ) -> None:
        self.installed(BUILT)
        res = self.run_legs(running=False)
        self.assert_nothing_changed(res)
        self.assertIn(f"{BUILT[:12]} is the installed lts-local", res.stdout)

    def test_other_commit_installed_and_lightning_open_defers_the_install(
        self,
    ) -> None:
        self.installed(OLDER)
        res = self.run_legs(running=True)
        self.assert_nothing_changed(res)
        self.assertIn(
            f"built {BUILT[:12]}; installs on the next run with Lightning closed",
            res.stdout,
        )
        self.assertIn(OLDER, (self.deploy / "files/manifest.json").read_text())

    def test_nothing_installed_and_lightning_open_defers_the_install(self) -> None:
        res = self.run_legs(running=True)
        self.assert_nothing_changed(res)
        self.assertIn(
            f"built {BUILT[:12]}; installs on the next run with Lightning closed",
            res.stdout,
        )

    def test_other_commit_and_lightning_closed_copies_the_data_then_installs(
        self,
    ) -> None:
        self.installed(OLDER)
        res = self.run_legs(running=False)
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertEqual(len(self.installs()), 1)
        self.assertIn("install backups=1", self.events.read_text().splitlines())
        copies = list(self.backups.iterdir())
        self.assertEqual(len(copies), 1)
        self.assertTrue(copies[0].name.endswith(f"-before-{BUILT[:12]}"))
        self.assertTrue((copies[0] / "data/store").is_file())
        self.assertFalse((copies[0] / "cache").exists())
        self.assertIn(f"LIGHTNING {BUILT[:12]} INSTALLED", res.stdout)
        self.assertIn(BUILT, (self.deploy / "files/manifest.json").read_text())


if __name__ == "__main__":
    unittest.main()
