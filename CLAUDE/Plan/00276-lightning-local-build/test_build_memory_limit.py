"""Tests for the build's memory limit (issue #463): the build runs in Lightning's own Flatpak
scope name, so Plan 00268's cap on those scopes caps it too. llb_build_legs reads the build's
limit from host_vars, places a runtime drop-in that sorts after the cap's file name for the
build only, and removes it on every exit path.

The legs run for real, in a throwaway copy of the repository layout, with flatpak, systemctl,
journalctl and ansible replaced by recording stubs on PATH. Nothing here touches systemd.

Run from this folder: python3 -m unittest test_build_memory_limit
"""

import os
import re
import shutil
import subprocess
import tempfile
import unittest
from pathlib import Path

PLAN_DIR = Path(__file__).resolve().parent
REPO = PLAN_DIR.parents[2]
APP_ID = "org.lightning_matrix.Lightning"
CAP_PLAY = REPO / "playbooks/imports/optional/common/play-agent-bus-element.yml"
OOM_MESSAGE_ID = "fe6faa94e7774663a0da52717891d8ef"
GIB_IN_KIB = 1024 * 1024

STUBS = {
    # The builder records whether the build's drop-in is in place while it "builds".
    "flatpak": r"""#!/usr/bin/env bash
set -euo pipefail
if [[ " $* " == *" org.flatpak.Builder "* ]]; then
    dropin="${XDG_RUNTIME_DIR}/systemd/user/app-flatpak-org.lightning_matrix.Lightning-.scope.d"
    found=""
    if compgen -G "${dropin}/*.conf" >/dev/null; then
        found="$(cat "${dropin}"/*.conf | tr '\n' ' ')"
    fi
    printf 'build dropin=[%s]\n' "${found}" >>"${STUB_EVENTS}"
    printf 'builder %s\n' "$*" >>"${STUB_EVENTS}"
    printf 'Building module lightning\n'
    if [[ -n "${STUB_KILL_MAIN:-}" ]]; then
        kill -TERM "${STUB_MAIN_PID}"
        sleep 1
    fi
    printf '%s\n' "${STUB_BUILD_OUTPUT:-}"
    exit "${STUB_BUILD_RC:-0}"
fi
printf 'flatpak %s\n' "$*" >>"${STUB_EVENTS}"
""",
    "systemctl": r"""#!/usr/bin/env bash
printf 'systemctl %s\n' "$*" >>"${STUB_EVENTS}"
""",
    "journalctl": r"""#!/usr/bin/env bash
printf 'journalctl %s\n' "$*" >>"${STUB_EVENTS}"
printf '%s' "${STUB_JOURNAL:-}"
""",
    # Plays the ad-hoc copy: writes the host_vars value to the dest= it is given. The build's
    # free-disk value (test_build_disk_space.py tests it) is a small one, so it never decides.
    "ansible": r"""#!/usr/bin/env bash
set -euo pipefail
printf 'ansible %s\n' "$*" >>"${STUB_EVENTS}"
[[ "$*" =~ dest=([^[:space:]]+) ]]
if [[ "$*" == *agent_bus_lightning_build_disk_free* ]]; then
    printf '1G' >"${BASH_REMATCH[1]}"
else
    printf '%s' "${STUB_BUILD_MEM}" >"${BASH_REMATCH[1]}"
fi
""",
    # A filesystem with room to spare, so the free-disk check never decides here.
    "df": r"""#!/usr/bin/env bash
printf 'Filesystem 1024-blocks Used Available Capacity Mounted on\n/dev/root 1048576000 0 1048576000 0%% /\n'
""",
}

HARNESS = r"""set -euo pipefail
source "${FAKE_REPO}/CLAUDE/Plan/_planlib.inc.bash"
plan_init "${FAKE_REPO}/CLAUDE/Plan/00276-lightning-local-build/deploy.bash"
plan_mode deploy
source "${PLAN_SCRIPT_DIR}/_lightning-local-build.inc.bash"
plan_start_log "${RUN_LOG}"
export STUB_MAIN_PID=$$
llbManifestDir="${FAKE_REPO}/manifest"
llbMeminfo="${STUB_MEMINFO}"
mkdir -p "${llbManifestDir}"
llb_build_legs
llb_say "AFTER THE BUILD LEGS"
plan_finish
"""


def cap_file_name() -> str:
    found = re.search(
        r"app-flatpak-\{\{[^}]*\}\}-\.scope\.d/([^\s\"']+\.conf)", CAP_PLAY.read_text()
    )
    assert found, f"no cap drop-in path in {CAP_PLAY}"
    return found.group(1)


class BuildMemoryLimitTest(unittest.TestCase):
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
        self.runtime = self.tmp / "run-user"
        self.runtime.mkdir()
        self.events = self.tmp / "events"
        self.events.touch()
        self.harness = self.tmp / "harness.bash"
        self.harness.write_text(HARNESS)
        self.dropin_dir = self.runtime / f"systemd/user/app-flatpak-{APP_ID}-.scope.d"
        self.meminfo = self.tmp / "meminfo"
        self.free_kib(66 * GIB_IN_KIB)

    def free_kib(self, kib: int) -> None:
        self.meminfo.write_text(
            f"MemTotal:       {96 * GIB_IN_KIB} kB\nMemFree:        1024 kB\n"
            f"MemAvailable:   {kib} kB\nBuffers:        0 kB\n"
        )

    def tearDown(self) -> None:
        self._dir.cleanup()

    def run_legs(self, **stub_env: str) -> subprocess.CompletedProcess[str]:
        env = {
            "PATH": f"{self.bin}:{os.environ['PATH']}",
            "HOME": str(self.tmp / "home"),
            "XDG_RUNTIME_DIR": str(self.runtime),
            "FAKE_REPO": str(self.repo),
            "RUN_LOG": str(self.tmp / "run/run.log"),
            "STUB_EVENTS": str(self.events),
            "STUB_BUILD_MEM": "32G",
            "STUB_MEMINFO": str(self.meminfo),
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

    def event_lines(self) -> list[str]:
        return self.events.read_text().splitlines()

    def assert_placed_then_removed(self, limit: str) -> None:
        lines = self.event_lines()
        reloads = [
            i
            for i, line in enumerate(lines)
            if line == "systemctl --user daemon-reload"
        ]
        builds = [i for i, line in enumerate(lines) if line.startswith("build dropin=")]
        self.assertEqual(len(builds), 1, lines)
        self.assertEqual(len(reloads), 2, lines)
        self.assertLess(reloads[0], builds[0], lines)
        self.assertGreater(reloads[1], builds[0], lines)
        self.assertIn(f"MemoryMax={limit}", lines[builds[0]])
        self.assertIn("MemorySwapMax=infinity", lines[builds[0]])
        self.assertEqual(
            list(self.dropin_dir.glob("*.conf")) if self.dropin_dir.exists() else [], []
        )

    def test_the_drop_in_sorts_after_the_caps_file_name(self) -> None:
        self.run_legs()
        names = [
            line for line in self.event_lines() if line.startswith("build dropin=")
        ]
        self.assertEqual(len(names), 1)
        inc = (PLAN_DIR / "_lightning-local-build.inc.bash").read_text()
        found = re.search(r"llbBuildDropInName=\"([^\"]+)\"", inc)
        assert found, "no llbBuildDropInName in the inc file"
        self.assertGreater(found.group(1), cap_file_name())

    def test_success_places_the_drop_in_before_the_build_and_removes_it_after(
        self,
    ) -> None:
        res = self.run_legs()
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assert_placed_then_removed("32G")
        self.assertIn("AFTER THE BUILD LEGS", res.stdout)

    def test_the_limit_comes_from_host_vars(self) -> None:
        res = self.run_legs(STUB_BUILD_MEM="24G")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assert_placed_then_removed("24G")
        adhoc = [
            line
            for line in self.event_lines()
            if line.startswith("ansible ") and "build_memory_max" in line
        ]
        self.assertEqual(len(adhoc), 1)
        self.assertIn("agent_bus_lightning_build_memory_max", adhoc[0])
        self.assertIn('default("32G")', adhoc[0])

    def test_a_failed_build_removes_the_drop_in_and_stops_the_run(self) -> None:
        res = self.run_legs(
            STUB_BUILD_RC="1", STUB_BUILD_OUTPUT="error: linking failed"
        )
        self.assertNotEqual(res.returncode, 0)
        self.assertNotIn("AFTER THE BUILD LEGS", res.stdout)
        self.assert_placed_then_removed("32G")
        self.assertIn("flatpak-builder exited 1", res.stdout)
        self.assertNotIn("killed for memory", res.stdout)

    def test_an_oom_killed_build_names_the_cap_and_the_variable(self) -> None:
        journal = (
            f"Dec 01 10:00:00 host systemd[1234]: app-flatpak-{APP_ID}-42.scope: "
            "The kernel OOM killer killed some processes in this unit.\n"
        )
        res = self.run_legs(STUB_BUILD_RC="1", STUB_JOURNAL=journal)
        self.assertNotEqual(res.returncode, 0)
        self.assert_placed_then_removed("32G")
        self.assertIn("killed for memory", res.stdout)
        self.assertIn("agent_bus_lightning_build_memory_max", res.stdout)
        self.assertIn("agent_bus_lightning_memory_max", res.stdout)
        journal_calls = [
            line for line in self.event_lines() if line.startswith("journalctl ")
        ]
        self.assertEqual(len(journal_calls), 1)
        self.assertIn(f"MESSAGE_ID={OOM_MESSAGE_ID}", journal_calls[0])

    def test_a_sigkill_in_the_build_log_is_read_as_a_memory_kill(self) -> None:
        res = self.run_legs(
            STUB_BUILD_RC="1",
            STUB_BUILD_OUTPUT="error: could not compile `ruma` (lib)\nCaused by:\n  process didn't exit successfully: (signal: 9, SIGKILL: kill)",
        )
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("killed for memory", res.stdout)

    def test_a_signal_mid_build_still_removes_the_drop_in(self) -> None:
        res = self.run_legs(STUB_KILL_MAIN="1")
        self.assertNotEqual(res.returncode, 0)
        self.assertNotIn("AFTER THE BUILD LEGS", res.stdout)
        lines = self.event_lines()
        self.assertIn(
            "MemoryMax=32G",
            next(line for line in lines if line.startswith("build dropin=")),
        )
        self.assertEqual(lines.count("systemctl --user daemon-reload"), 2, lines)
        self.assertFalse(
            self.dropin_dir.exists() and list(self.dropin_dir.glob("*.conf"))
        )

    def test_a_bad_value_stops_before_the_build_and_places_nothing(self) -> None:
        res = self.run_legs(STUB_BUILD_MEM="lots")
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("agent_bus_lightning_build_memory_max", res.stdout)
        lines = self.event_lines()
        self.assertFalse(
            [line for line in lines if line.startswith("build dropin=")], lines
        )
        self.assertNotIn("systemctl --user daemon-reload", lines)

    def test_infinity_lifts_the_limit(self) -> None:
        res = self.run_legs(STUB_BUILD_MEM="infinity")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assert_placed_then_removed("infinity")

    def test_the_default_limit_is_32g(self) -> None:
        inc = (PLAN_DIR / "_lightning-local-build.inc.bash").read_text()
        self.assertIn('llbBuildMemoryDefault="32G"', inc)

    def test_the_build_exports_nothing(self) -> None:
        res = self.run_legs()
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        builds = [line for line in self.event_lines() if line.startswith("builder ")]
        self.assertEqual(len(builds), 1)
        self.assertNotIn("--repo", builds[0])

    def test_too_little_free_memory_stops_before_anything_is_placed(self) -> None:
        self.free_kib(36 * GIB_IN_KIB - 1)
        res = self.run_legs(STUB_BUILD_MEM="32G")
        self.assertNotEqual(res.returncode, 0)
        out = res.stdout + res.stderr
        self.assertIn("agent_bus_lightning_build_memory_max", out)
        self.assertIn(f"MemAvailable {36 * GIB_IN_KIB - 1} kB", out)
        self.assertIn(f"MemoryMax=32G ({32 * GIB_IN_KIB} kB)", out)
        self.assertNotIn("AFTER THE BUILD LEGS", res.stdout)
        lines = self.event_lines()
        self.assertFalse([line for line in lines if line.startswith("build")], lines)
        self.assertNotIn("systemctl --user daemon-reload", lines)

    def test_the_limit_plus_the_4g_margin_free_is_enough(self) -> None:
        self.free_kib(36 * GIB_IN_KIB)
        res = self.run_legs(STUB_BUILD_MEM="32G")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assert_placed_then_removed("32G")

    def test_megabytes_are_compared_in_kib(self) -> None:
        self.free_kib(4 * GIB_IN_KIB + 2048 * 1024 - 1)
        res = self.run_legs(STUB_BUILD_MEM="2048M")
        self.assertNotEqual(res.returncode, 0)
        self.free_kib(4 * GIB_IN_KIB + 2048 * 1024)
        res = self.run_legs(STUB_BUILD_MEM="2048M")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)

    def test_no_mem_available_line_stops_the_run(self) -> None:
        self.meminfo.write_text("MemTotal: 1 kB\n")
        res = self.run_legs()
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("MemAvailable", res.stdout + res.stderr)
        self.assertNotIn("systemctl --user daemon-reload", self.event_lines())


if __name__ == "__main__":
    unittest.main()
