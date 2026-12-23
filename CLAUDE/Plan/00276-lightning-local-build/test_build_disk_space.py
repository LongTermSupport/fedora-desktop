"""Tests for the build's free-disk check: a run stops before the build unless the work dir's
filesystem holds ostree's min-free-space-percent floor (3%) plus the free space the build needs
(agent_bus_lightning_build_disk_free, 40G by default), and the user Flatpak installation's
filesystem, when it is another one, holds the floor plus the installed app. A build that ran
for its whole length and then failed at the export on that floor is what this prevents. The
build logs are pruned to the newest few.

The legs run for real, in a throwaway copy of the repository layout, with flatpak, systemctl,
journalctl, ansible and df replaced by recording stubs on PATH.

Run from this folder: python3 -m unittest test_build_disk_space
"""

import os
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

PLAN_DIR = Path(__file__).resolve().parent
REPO = PLAN_DIR.parents[2]
GIB_IN_KIB = 1024 * 1024
TOTAL_KIB = 1000 * GIB_IN_KIB
FLOOR_KIB = TOTAL_KIB * 3 // 100

STUBS = {
    "flatpak": r"""#!/usr/bin/env bash
set -euo pipefail
if [[ " $* " == *" org.flatpak.Builder "* ]]; then
    printf 'builder %s\n' "$*" >>"${STUB_EVENTS}"
    printf 'Building module lightning\n'
    exit 0
fi
printf 'flatpak %s\n' "$*" >>"${STUB_EVENTS}"
""",
    "systemctl": r"""#!/usr/bin/env bash
printf 'systemctl %s\n' "$*" >>"${STUB_EVENTS}"
""",
    "journalctl": r"""#!/usr/bin/env bash
printf 'journalctl %s\n' "$*" >>"${STUB_EVENTS}"
""",
    # Plays the ad-hoc copy: writes the host_vars value of the variable it names to dest=.
    "ansible": r"""#!/usr/bin/env bash
set -euo pipefail
printf 'ansible %s\n' "$*" >>"${STUB_EVENTS}"
[[ "$*" =~ dest=([^[:space:]]+) ]]
dest="${BASH_REMATCH[1]}"
if [[ "$*" == *agent_bus_lightning_build_disk_free* ]]; then
    printf '%s' "${STUB_BUILD_DISK}" >"${dest}"
else
    printf '%s' "${STUB_BUILD_MEM}" >"${dest}"
fi
""",
    # df -Pk PATH: the row of the longest prefix in STUB_DF_TABLE (prefix, fs, total, avail,
    # mount, tab-separated), in POSIX format.
    "df": r"""#!/usr/bin/env bash
set -euo pipefail
printf 'df %s\n' "$*" >>"${STUB_EVENTS}"
if [[ -n "${STUB_DF_FAIL:-}" ]]; then
    printf 'df: cannot read the filesystem\n' >&2
    exit 1
fi
path="${*: -1}"
best="" row=""
while IFS=$'\t' read -r prefix fs total avail mount; do
    if [[ "${path}" == "${prefix}"* ]] && (( ${#prefix} > ${#best} )); then
        best="${prefix}"
        row="${fs} ${total} $((total - avail)) ${avail} 50% ${mount}"
    fi
done <"${STUB_DF_TABLE}"
[[ -n "${row}" ]]
printf 'Filesystem 1024-blocks Used Available Capacity Mounted on\n%s\n' "${row}"
""",
}

HARNESS = r"""set -euo pipefail
source "${FAKE_REPO}/CLAUDE/Plan/_planlib.inc.bash"
plan_init "${FAKE_REPO}/CLAUDE/Plan/00276-lightning-local-build/deploy.bash"
plan_mode deploy
source "${PLAN_SCRIPT_DIR}/_lightning-local-build.inc.bash"
plan_start_log "${RUN_LOG}"
llbManifestDir="${FAKE_REPO}/manifest"
llbMeminfo="${STUB_MEMINFO}"
mkdir -p "${llbManifestDir}"
llb_build_legs
llb_say "AFTER THE BUILD LEGS"
plan_finish
"""


class BuildDiskSpaceTest(unittest.TestCase):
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
        for name, body in STUBS.items():
            stub = self.bin / name
            stub.write_text(body)
            stub.chmod(0o755)
        self.home = self.tmp / "home"
        self.home.mkdir()
        self.runtime = self.tmp / "run-user"
        self.runtime.mkdir()
        self.events = self.tmp / "events"
        self.events.touch()
        self.harness = self.tmp / "harness.bash"
        self.harness.write_text(HARNESS)
        self.meminfo = self.tmp / "meminfo"
        self.meminfo.write_text(f"MemAvailable:   {66 * GIB_IN_KIB} kB\n")
        self.work_dir = self.repo / "untracked/lightning-local-build"
        self.df_table = self.tmp / "df-table"
        self.filesystems(("/", "/dev/root", TOTAL_KIB, 100 * GIB_IN_KIB, "/"))

    def tearDown(self) -> None:
        self._dir.cleanup()

    def filesystems(self, *rows: tuple[str, str, int, int, str]) -> None:
        self.df_table.write_text(
            "".join(
                f"{prefix}\t{fs}\t{total}\t{avail}\t{mount}\n"
                for prefix, fs, total, avail, mount in rows
            )
        )

    def run_legs(self, **stub_env: str) -> subprocess.CompletedProcess[str]:
        env = {
            "PATH": f"{self.bin}:{os.environ['PATH']}",
            "HOME": str(self.home),
            "XDG_RUNTIME_DIR": str(self.runtime),
            "FAKE_REPO": str(self.repo),
            "RUN_LOG": str(self.tmp / "run/run.log"),
            "STUB_EVENTS": str(self.events),
            "STUB_BUILD_MEM": "32G",
            "STUB_BUILD_DISK": "40G",
            "STUB_MEMINFO": str(self.meminfo),
            "STUB_DF_TABLE": str(self.df_table),
            **stub_env,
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

    def events_starting(self, prefix: str) -> list[str]:
        return [line for line in self.events.read_text().splitlines() if line.startswith(prefix)]

    def assert_stopped_before_the_build(self, res: subprocess.CompletedProcess[str]) -> None:
        self.assertNotEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertNotIn("AFTER THE BUILD LEGS", res.stdout)
        self.assertEqual(self.events_starting("builder "), [])
        self.assertEqual(self.events_starting("systemctl --user daemon-reload"), [])

    # With no filesystem of its own in the table, the user installation is on the work dir's,
    # so that one filesystem needs the floor, the build's 40G and the app's 4G.
    def test_the_floor_plus_the_need_free_is_enough(self) -> None:
        self.filesystems(("/", "/dev/root", TOTAL_KIB, FLOOR_KIB + 44 * GIB_IN_KIB, "/"))
        res = self.run_legs()
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertEqual(len(self.events_starting("builder ")), 1)
        self.assertIn("AFTER THE BUILD LEGS", res.stdout)

    def test_one_kib_short_stops_before_anything_is_placed(self) -> None:
        avail = FLOOR_KIB + 44 * GIB_IN_KIB - 1
        self.filesystems(("/", "/dev/root", TOTAL_KIB, avail, "/"))
        res = self.run_legs()
        self.assert_stopped_before_the_build(res)
        out = res.stdout + res.stderr
        self.assertIn(f"{avail} kB free", out)
        self.assertIn(f"3% floor ({FLOOR_KIB} kB)", out)
        self.assertIn("min-free-space-percent", out)
        self.assertIn("agent_bus_lightning_build_disk_free", out)
        self.assertIn(f"40G ({40 * GIB_IN_KIB} kB)", out)
        self.assertIn("mounted on /", out)

    def test_the_need_comes_from_host_vars(self) -> None:
        self.filesystems(("/", "/dev/root", TOTAL_KIB, FLOOR_KIB + 14 * GIB_IN_KIB, "/"))
        res = self.run_legs(STUB_BUILD_DISK="10G")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        adhoc = [line for line in self.events_starting("ansible ") if "disk_free" in line]
        self.assertEqual(len(adhoc), 1)
        self.assertIn('default("40G")', adhoc[0])

    def test_megabytes_are_compared_in_kib(self) -> None:
        app = 4 * GIB_IN_KIB
        self.filesystems(("/", "/dev/root", TOTAL_KIB, FLOOR_KIB + app + 2048 * 1024 - 1, "/"))
        self.assert_stopped_before_the_build(self.run_legs(STUB_BUILD_DISK="2048M"))
        self.filesystems(("/", "/dev/root", TOTAL_KIB, FLOOR_KIB + app + 2048 * 1024, "/"))
        res = self.run_legs(STUB_BUILD_DISK="2048M")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)

    def test_a_bad_value_stops_the_run_naming_the_variable(self) -> None:
        res = self.run_legs(STUB_BUILD_DISK="plenty")
        self.assert_stopped_before_the_build(res)
        self.assertIn("agent_bus_lightning_build_disk_free", res.stdout + res.stderr)

    def test_the_flatpak_installation_on_another_filesystem_needs_its_floor_and_the_app(
        self,
    ) -> None:
        flatpak = self.home / ".local/share/flatpak"
        flatpak.mkdir(parents=True)
        short = FLOOR_KIB + 4 * GIB_IN_KIB - 1
        self.filesystems(
            ("/", "/dev/root", TOTAL_KIB, 500 * GIB_IN_KIB, "/"),
            (str(self.home), "/dev/home", TOTAL_KIB, short, "/home"),
        )
        res = self.run_legs()
        self.assert_stopped_before_the_build(res)
        out = res.stdout + res.stderr
        self.assertIn("mounted on /home", out)
        self.assertIn(f"{short} kB free", out)
        self.assertIn(f"4G ({4 * GIB_IN_KIB} kB)", out)

    def test_one_filesystem_for_both_needs_the_sum(self) -> None:
        (self.home / ".local/share/flatpak").mkdir(parents=True)
        self.filesystems(("/", "/dev/root", TOTAL_KIB, FLOOR_KIB + 44 * GIB_IN_KIB - 1, "/"))
        self.assert_stopped_before_the_build(self.run_legs())
        self.filesystems(("/", "/dev/root", TOTAL_KIB, FLOOR_KIB + 44 * GIB_IN_KIB, "/"))
        res = self.run_legs()
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)

    # Fedora's default: / and /home are btrfs subvolumes of one device, so one free space under
    # two mount points; the two needs are summed, as for one filesystem.
    def test_btrfs_subvolumes_on_one_device_need_the_sum(self) -> None:
        (self.home / ".local/share/flatpak").mkdir(parents=True)
        for avail in (FLOOR_KIB + 44 * GIB_IN_KIB - 1, FLOOR_KIB + 44 * GIB_IN_KIB):
            self.filesystems(
                ("/", "/dev/nvme0n1p3", TOTAL_KIB, avail, "/"),
                (str(self.home), "/dev/nvme0n1p3", TOTAL_KIB, avail, "/home"),
            )
            res = self.run_legs()
            if avail < FLOOR_KIB + 44 * GIB_IN_KIB:
                self.assert_stopped_before_the_build(res)
            else:
                self.assertEqual(res.returncode, 0, res.stdout + res.stderr)

    def test_the_floor_is_rounded_up(self) -> None:
        total = 100 * GIB_IN_KIB + 1
        floor = -(-total * 3 // 100)
        self.assertNotEqual(floor, total * 3 // 100)
        self.filesystems(("/", "/dev/root", total, floor + 44 * GIB_IN_KIB - 1, "/"))
        res = self.run_legs()
        self.assert_stopped_before_the_build(res)
        self.assertIn(f"3% floor ({floor} kB)", res.stdout + res.stderr)

    def test_the_work_dir_alone_short_on_its_own_filesystem_stops_the_run(self) -> None:
        (self.home / ".local/share/flatpak").mkdir(parents=True)
        short = FLOOR_KIB + 40 * GIB_IN_KIB - 1
        self.filesystems(
            ("/", "/dev/root", TOTAL_KIB, short, "/"),
            (str(self.home), "/dev/home", TOTAL_KIB, 500 * GIB_IN_KIB, "/home"),
        )
        res = self.run_legs()
        self.assert_stopped_before_the_build(res)
        out = res.stdout + res.stderr
        self.assertIn(f"{short} kB free", out)
        self.assertIn(f"40G ({40 * GIB_IN_KIB} kB) for the build.", out)

    def test_an_absent_flatpak_dir_is_judged_by_its_nearest_existing_parent(self) -> None:
        self.filesystems(
            ("/", "/dev/root", TOTAL_KIB, 500 * GIB_IN_KIB, "/"),
            (str(self.home), "/dev/home", TOTAL_KIB, FLOOR_KIB, "/home"),
        )
        res = self.run_legs()
        self.assert_stopped_before_the_build(res)
        self.assertIn(f"df -Pk {self.home}", self.events.read_text())

    def test_a_df_that_fails_stops_the_run(self) -> None:
        res = self.run_legs(STUB_DF_FAIL="1")
        self.assert_stopped_before_the_build(res)
        self.assertIn("df", res.stdout + res.stderr)

    def test_the_default_need_is_40g(self) -> None:
        inc = (PLAN_DIR / "_lightning-local-build.inc.bash").read_text()
        self.assertIn('llbBuildDiskDefault="40G"', inc)

    def test_the_build_logs_are_pruned_to_the_newest_five(self) -> None:
        self.work_dir.mkdir(parents=True)
        old = [f"build-2026120{day}-100000.log" for day in range(1, 8)]
        for name in old:
            (self.work_dir / name).write_text("old\n")
        res = self.run_legs()
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        logs = sorted(path.name for path in self.work_dir.glob("build-*.log"))
        self.assertEqual(len(logs), 5, logs)
        self.assertEqual(logs[:4], old[-4:])


if __name__ == "__main__":
    unittest.main()
