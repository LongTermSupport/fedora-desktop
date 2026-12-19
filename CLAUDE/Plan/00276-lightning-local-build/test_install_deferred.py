"""Tests for the install legs while Lightning is open and cannot be closed: a run never prompts.

A different (or no) installed commit while Lightning runs, and teamchat-lightning close refuses
or Lightning is still running after it: no export, no install and no data copy, and the run
FAILS (issue #543): a build it could not install is not a pass. It names the one step, quit
every Lightning window and run meta-deploy again, on its output and in meta-deploy's owner
steps; teams it did close are opened again on the way out.

The built commit already installed, and a different commit installed with Lightning closed or
closed by the run and opened again (the export, the data copy, the install, the tag), reach
lightning-lts with git: test_build_cycle.py.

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
STEP = "quit every Lightning window, then run ./CLAUDE/Plan/meta-deploy.bash again"

# STUB_DEPLOY is the fake installed deploy: files/manifest.json names its commit. An install
# writes the built commit there and records whether a data copy already existed.
FLATPAK_STUB = r"""#!/usr/bin/env bash
set -euo pipefail
printf 'flatpak %s\n' "$*" >>"${STUB_EVENTS}"
case "$*" in
    "ps --columns=application")
        if [[ "${STUB_RUNNING}" == "1" && ! -e "${STUB_EVENTS}.closed" ]]; then
            printf '%s\n' org.lightning_matrix.Lightning
        fi ;;
    "list --user --app --columns=ref")
        if [[ -e "${STUB_DEPLOY}/files/manifest.json" ]]; then
            printf 'org.lightning_matrix.Lightning/%s/lts-local\n' "$(uname -m)"
        fi ;;
    "remotes --user --columns=name") printf 'flathub\n' ;;
    "info --user --show-location org.lightning_matrix.Lightning//lts-local")
        printf '%s\n' "${STUB_DEPLOY}" ;;
    "info --user org.lightning_matrix.Lightning//lts-local") printf 'Ref: lts-local\n' ;;
    "run --user org.flatpak.Builder --run "*)
        # The smoke start: it writes STUB_SMOKE_LOG into Lightning's --log-file. With
        # STUB_SMOKE_LEAVES=1 a Lightning runs in the sandbox: pid 4242 in the fake /proc, with
        # the throwaway profile's XDG_DATA_HOME. With STUB_SMOKE_RC set the client exits with it
        # at once; otherwise it stays up, as a build that started does, until it is signalled.
        [[ "$*" =~ --log-file\ ([^[:space:]]+) ]]
        printf '%s\n' "${STUB_SMOKE_LOG:-started}" >"${BASH_REMATCH[1]}"
        if [[ "${STUB_SMOKE_LEAVES:-0}" == "1" ]]; then
            [[ "$*" =~ (XDG_DATA_HOME=[^[:space:]]+) ]]
            mkdir -p "${STUB_PROC}/4242"
            printf '%s\0' HOME=/h "${BASH_REMATCH[1]}" QT_QPA_PLATFORM=offscreen >"${STUB_PROC}/4242/environ"
            printf 'lightning-matri\n' >"${STUB_PROC}/4242/comm"
        fi
        : >"${STUB_EVENTS}.smoke-up"
        if [[ -n "${STUB_SMOKE_RC:-}" ]]; then exit "${STUB_SMOKE_RC}"; fi
        while :; do command sleep 0.05; done ;;
    install*)
        backups="$(find "${HOME}/lightning-data-backups" -mindepth 1 -maxdepth 1 2>/dev/null | wc -l)"
        printf 'install backups=%s\n' "${backups}" >>"${STUB_EVENTS}"
        mkdir -p "${STUB_DEPLOY}/files"
        printf '{"commit": "%s"}\n' "${STUB_BUILT}" >"${STUB_DEPLOY}/files/manifest.json" ;;
esac
"""

# teamchat-lightning's close and reopen (internal/lightning L21-L24): close exits
# STUB_CLOSE_RC; on 0 it records a team and, unless STUB_CLOSE_LEAVES=1, Lightning stops
# running. reopen removes the record, except that the first reopen fails, the record kept, when
# STUB_REOPEN_FAILS is "launch" (gio launch failed for a team) or "build" (the command was never
# built, so nothing was launched).
TEAMCHAT_LIGHTNING_STUB = r"""#!/usr/bin/env bash
set -euo pipefail
printf 'teamchat-lightning %s\n' "$*" >>"${STUB_EVENTS}"
case "$1" in
    close)
        if [[ "${STUB_CLOSE_RC:-0}" != "0" ]]; then
            printf 'teamchat-lightning: refused\n' >&2
            exit "${STUB_CLOSE_RC}"
        fi
        if [[ "${STUB_RUNNING:-0}" == "1" ]]; then printf 'team-a\t/launcher\n' >>"$3"; fi
        if [[ "${STUB_CLOSE_LEAVES:-0}" != "1" ]]; then : >"${STUB_EVENTS}.closed"; fi ;;
    reopen)
        if [[ ! -e "${STUB_EVENTS}.reopened" ]]; then
            : >"${STUB_EVENTS}.reopened"
            case "${STUB_REOPEN_FAILS:-}" in
                launch)
                    printf 'teamchat-lightning: could not open again: team team-a (gio launch: exit 1); open each from its launcher\n' >&2
                    exit 1 ;;
                build)
                    printf 'go: build failed\n' >&2
                    exit 1 ;;
            esac
        fi
        rm -f "$3" ;;
esac
"""

HARNESS = r"""set -euo pipefail
source "${FAKE_REPO}/CLAUDE/Plan/_planlib.inc.bash"
plan_init "${FAKE_REPO}/CLAUDE/Plan/00276-lightning-local-build/deploy.bash"
plan_mode deploy
source "${PLAN_SCRIPT_DIR}/_lightning-local-build.inc.bash"
llb_teamchat_lightning() { teamchat-lightning "$@"; }
# The fake /proc; a signal ends the process (its entry goes) unless STUB_SMOKE_HANGS=1. The
# clock reads 0 at the smoke start's beginning and STUB_SMOKE_ELAPSED_US at its end.
llbProc="${STUB_PROC}"
llbSmokeReapSteps=2
llbSmokeGraceSteps="${STUB_GRACE_STEPS:-0}"
llb_kill() {
    printf 'kill %s %s\n' "$1" "$2" >>"${STUB_EVENTS}"
    if [[ "${STUB_SMOKE_HANGS:-0}" != "1" ]]; then rm -rf -- "${STUB_PROC:?}/$2"; fi
}
# With STUB_SMOKE_REUSED=1 the second wait after a signal ends with pid 4242 another process's:
# a team's window.
sleep() {
    local waits="${STUB_EVENTS}.waits" n=0
    if [[ -e "${waits}" ]]; then n="$(<"${waits}")"; fi
    printf '%s\n' "$((n + 1))" >"${waits}"
    if [[ "${STUB_SMOKE_LINGERS:-0}" == "1" && "${n}" == "1" ]]; then rm -rf -- "${STUB_PROC:?}/4242"; fi
    if [[ "${STUB_SMOKE_REUSED:-0}" == "1" && "${n}" == "1" ]]; then
        printf '%s\0' HOME=/h XDG_DATA_HOME=/h/teams/team-b/data >"${STUB_PROC}/4242/environ"
    fi
}
# With STUB_GREP_FAULTS=1 reading the environ of pid 3300 is refused, of 3400 finds the process
# gone, and of 3500 fails with an I/O error, as grep reports each (the tests run as root, which
# no file mode refuses).
grep() {
    local last="${*: -1}"
    if [[ "${STUB_GREP_FAULTS:-0}" == "1" && "${last}" =~ /(3300|3400|3500)/environ$ ]]; then
        case "${BASH_REMATCH[1]}" in
            3300) printf 'grep: %s: Permission denied\n' "${last}" >&2 ;;
            3400) printf 'grep: %s: No such process\n' "${last}" >&2 ;;
            3500) printf 'grep: %s: Input/output error\n' "${last}" >&2 ;;
        esac
        return 2
    fi
    command grep "$@"
}
llb_clock() {
    local clock="${STUB_EVENTS}.clock" now=0
    if [[ -e "${clock}" ]]; then now="$(<"${clock}")"; fi
    # A client that exits at once is judged early, one that stays up is judged at the deadline.
    local elapsed="${STUB_SMOKE_ELAPSED_US:-20000000}"
    if [[ -n "${STUB_SMOKE_RC:-}" && -z "${STUB_SMOKE_ELAPSED_US:-}" ]]; then elapsed=3000000; fi
    # The client starts a moment after the check backgrounds it, and its Lightning appears with
    # it: the deadline is not reached before the stub has logged its start and made its process.
    if [[ -e "${clock}" ]]; then
        for _ in $(seq 400); do [[ -e "${STUB_EVENTS}.smoke-up" ]] && break; command sleep 0.05; done
    fi
    printf '%s\n' "${elapsed}" >"${clock}"
    printf '%s\n' "${now}"
}
plan_start_log "${RUN_LOG}"
llbSha="${STUB_BUILT}"
mkdir -p "${llbWorkDir}"
case "${STUB_LEGS:-install}" in
    start-check) llb_start_check_legs ;;
    *) llb_install_legs ;;
esac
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
        shutil.copy(REPO / "CLAUDE/Plan/_git-cache.inc.bash", self.repo / "CLAUDE/Plan/")
        shutil.copy(PLAN_DIR / "_lightning-local-build.inc.bash", plan)
        shutil.copy(PLAN_DIR / "_lightning-local-build-manifest-check.py", plan)
        self.bin = self.tmp / "bin"
        self.bin.mkdir()
        stub = self.bin / "flatpak"
        stub.write_text(FLATPAK_STUB)
        stub.chmod(0o755)
        tcl = self.bin / "teamchat-lightning"
        tcl.write_text(TEAMCHAT_LIGHTNING_STUB)
        tcl.chmod(0o755)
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
        self.steps_dir = self.tmp / "owner-steps"
        self.steps_dir.mkdir()
        # A fake /proc holding one team's Lightning, which the start check must never touch.
        self.proc = self.tmp / "proc"
        team = self.proc / "3100"
        team.mkdir(parents=True)
        (team / "environ").write_bytes(
            f"XDG_DATA_HOME={data}/teams/team-a/data\0".encode()
        )
        (team / "comm").write_text("lightning-matri\n")

    def tearDown(self) -> None:
        self._dir.cleanup()

    def fake_lightning(self, pid: str) -> None:
        (self.proc / pid).mkdir()
        (self.proc / pid / "comm").write_text("lightning-matri\n")

    def installed(self, sha: str) -> None:
        (self.deploy / "files").mkdir(parents=True)
        (self.deploy / "files/manifest.json").write_text(f'{{"commit": "{sha}"}}\n')

    def owner_steps(self) -> Path:
        return self.steps_dir / "00276-lightning-not-installed.txt"

    def run_legs(
        self, running: bool, meta_deploy: bool = True, **stub: str
    ) -> subprocess.CompletedProcess[str]:
        env = {
            **stub,
            "PATH": f"{self.bin}:{os.environ['PATH']}",
            "HOME": str(self.home),
            "XDG_DATA_HOME": str(self.home / ".local/share"),
            "FAKE_REPO": str(self.repo),
            "RUN_LOG": str(self.tmp / "run/run.log"),
            "STUB_EVENTS": str(self.events),
            "STUB_DEPLOY": str(self.deploy),
            "STUB_PROC": str(self.proc),
            "STUB_BUILT": BUILT,
            "STUB_RUNNING": "1" if running else "0",
        }
        if meta_deploy:
            env["META_DEPLOY_OWNER_STEPS"] = str(self.steps_dir)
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
        return self.events_starting("flatpak install")

    def events_starting(self, prefix: str) -> list[str]:
        return [
            line
            for line in self.events.read_text().splitlines()
            if line.startswith(prefix)
        ]

    def record(self) -> Path:
        return self.repo / "untracked/lightning-local-build/closed-lightning-teams.tsv"

    def assert_not_installed_and_failed(
        self, res: subprocess.CompletedProcess[str]
    ) -> None:
        out = res.stdout + res.stderr
        self.assertNotEqual(res.returncode, 0, out)
        self.assertNotIn("AFTER THE INSTALL LEGS", res.stdout)
        self.assertNotIn("all legs OK", res.stdout)
        self.assertEqual(self.installs(), [])
        self.assertFalse(self.backups.exists(), "a data copy was taken")
        self.assertIn(f"{BUILT[:12]} IS BUILT BUT NOT INSTALLED", out)
        self.assertIn(STEP, out)
        self.assertEqual(
            self.owner_steps().read_text().count(STEP), 1, "the owner step"
        )

    def test_other_commit_installed_and_close_refused_fails_not_installed(
        self,
    ) -> None:
        self.installed(OLDER)
        res = self.run_legs(running=True, STUB_CLOSE_RC="78")
        self.assert_not_installed_and_failed(res)
        self.assertIn("could not be closed", res.stdout + res.stderr)
        self.assertIn(OLDER, (self.deploy / "files/manifest.json").read_text())
        self.assertEqual(
            self.events_starting("teamchat-lightning close"),
            [f"teamchat-lightning close --record {self.record()}"],
        )
        self.assertEqual(self.events_starting("teamchat-lightning reopen"), [])

    def test_nothing_installed_and_close_refused_fails_not_installed(self) -> None:
        res = self.run_legs(running=True, STUB_CLOSE_RC="1")
        self.assert_not_installed_and_failed(res)

    def test_lightning_still_running_after_close_fails_and_reopens(self) -> None:
        self.installed(OLDER)
        res = self.run_legs(running=True, STUB_CLOSE_LEAVES="1")
        self.assert_not_installed_and_failed(res)
        self.assertIn("still running", res.stdout + res.stderr)
        self.assertEqual(
            self.events_starting("teamchat-lightning reopen"),
            [f"teamchat-lightning reopen --record {self.record()}"],
        )
        self.assertFalse(self.record().exists())

    def test_a_new_build_that_does_not_start_closes_nothing(self) -> None:
        self.installed(OLDER)
        res = self.run_legs(running=True, STUB_SMOKE_RC="1")
        self.assertNotEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertIn("did not stay up", res.stdout + res.stderr)
        self.assertIn("no window was closed", res.stdout + res.stderr)
        self.assertEqual(self.events_starting("teamchat-lightning"), [])
        self.assertEqual(self.installs(), [])
        self.assertFalse(self.backups.exists(), "a data copy was taken")
        self.assertIn(OLDER, (self.deploy / "files/manifest.json").read_text())
        smoke = self.events_starting("flatpak run --user org.flatpak.Builder --run ")
        self.assertEqual(len(smoke), 1)
        profile = f"{self.home}/.var/app/{APP_ID}/smoke-start-profile"
        self.assertIn(f"XDG_CONFIG_HOME={profile}/config", smoke[0])
        self.assertIn("QT_QPA_PLATFORM=offscreen", smoke[0])
        self.assertFalse(Path(profile).exists(), "the throwaway profile was left")

    def test_a_new_build_with_a_qml_error_closes_nothing(self) -> None:
        self.installed(OLDER)
        res = self.run_legs(
            running=True,
            STUB_SMOKE_LOG="QQmlApplicationEngine failed to load component",
        )
        self.assertNotEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertIn("QQmlApplicationEngine failed", res.stdout + res.stderr)
        self.assertEqual(self.events_starting("teamchat-lightning"), [])
        self.assertEqual(self.installs(), [])

    def test_a_build_that_stays_up_passes_without_any_signal_to_the_client(
        self,
    ) -> None:
        # The flatpak client is never signalled for the Lightning inside: a signal sent to it
        # does not reach the sandbox (issue #593). Nothing is left to stop, so nothing is killed.
        self.installed(OLDER)
        res = self.run_legs(running=True)
        out = res.stdout + res.stderr
        self.assertIn("stayed up 20 s", out)
        self.assertNotIn("outlived", out)
        self.assertEqual(self.events_starting("kill "), [])
        self.assertEqual(len(self.events_starting("teamchat-lightning close")), 1)

    def test_a_build_killed_before_the_end_fails_the_start_check(self) -> None:
        # 137 before the 20 s is up is a kill from elsewhere (the OOM killer): not up.
        self.installed(OLDER)
        res = self.run_legs(
            running=True, STUB_SMOKE_RC="137", STUB_SMOKE_ELAPSED_US="3000000"
        )
        self.assertNotEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertIn("did not stay up", res.stdout + res.stderr)
        self.assertEqual(self.events_starting("teamchat-lightning"), [])

    def test_the_sandboxed_lightning_is_sent_the_stop_itself_and_nothing_is_warned(
        self,
    ) -> None:
        self.installed(OLDER)
        res = self.run_legs(running=True, STUB_SMOKE_LEAVES="1")
        out = res.stdout + res.stderr
        self.assertEqual(self.events_starting("kill "), ["kill TERM 4242"])
        self.assertFalse((self.proc / "4242").exists())
        self.assertTrue((self.proc / "3100").exists(), "a team's Lightning was touched")
        self.assertIn("stayed up 20 s", out)
        self.assertNotIn("outlived", out)
        self.assertEqual(len(self.events_starting("teamchat-lightning close")), 1)

    def test_a_start_check_lightning_that_cannot_be_stopped_fails_by_pid(
        self,
    ) -> None:
        self.installed(OLDER)
        res = self.run_legs(running=True, STUB_SMOKE_LEAVES="1", STUB_SMOKE_HANGS="1")
        out = res.stdout + res.stderr
        self.assertNotEqual(res.returncode, 0, out)
        self.assertIn("pid 4242", out)
        self.assertIn("no window was closed", out)
        self.assertEqual(
            self.events_starting("kill "), ["kill TERM 4242", "kill KILL 4242"]
        )
        self.assertEqual(out.count("outlived it"), 1, "only the KILL is a warning")
        self.assertEqual(self.events_starting("teamchat-lightning"), [])
        self.assertEqual(self.installs(), [])

    def test_a_start_check_pid_given_to_another_process_is_never_killed(
        self,
    ) -> None:
        # 4242 outlives TERM; by the KILL its pid is a team's window: it is read again first.
        self.installed(OLDER)
        res = self.run_legs(
            running=True,
            STUB_SMOKE_LEAVES="1",
            STUB_SMOKE_HANGS="1",
            STUB_SMOKE_REUSED="1",
        )
        self.assertEqual(self.events_starting("kill "), ["kill TERM 4242"])
        self.assertTrue((self.proc / "4242").exists())
        self.assertIn("stayed up 20 s", res.stdout + res.stderr)

    def test_unreadable_and_ended_pids_are_skipped_silently(self) -> None:
        # The 7 Dec run printed a "Permission denied" or "No such process" line for each pid it
        # could not read: such a pid is not the start check's, and is skipped without a word.
        for pid in ("3200", "3300", "3400"):
            self.fake_lightning(pid)
        self.installed(OLDER)
        res = self.run_legs(running=True, STUB_SMOKE_LEAVES="1", STUB_GREP_FAULTS="1")
        out = res.stdout + res.stderr
        self.assertEqual(self.events_starting("kill "), ["kill TERM 4242"])
        self.assertIn("stayed up 20 s", out)
        self.assertEqual(len(self.events_starting("teamchat-lightning close")), 1)
        for said in ("Permission denied", "No such process", "No such file"):
            self.assertNotIn(said, out)

    def test_any_other_environ_read_failure_fails_by_pid(self) -> None:
        self.fake_lightning("3500")
        self.installed(OLDER)
        res = self.run_legs(running=True, STUB_SMOKE_LEAVES="1", STUB_GREP_FAULTS="1")
        out = res.stdout + res.stderr
        self.assertNotEqual(res.returncode, 0, out)
        self.assertIn("pid 3500 could not be read", out)
        self.assertIn("Input/output error", out)
        self.assertEqual(self.events_starting("teamchat-lightning"), [])
        self.assertEqual(self.installs(), [])

    def test_not_under_meta_deploy_still_fails_and_names_the_step(self) -> None:
        res = self.run_legs(running=True, meta_deploy=False, STUB_CLOSE_RC="78")
        self.assertNotEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertIn(STEP, res.stdout + res.stderr)
        self.assertEqual(list(self.steps_dir.iterdir()), [])

    # The start check on its own (issue #593): start-check.bash runs llb_start_check_legs.

    def installed_build(self, sha: str, cached: str | None = "") -> None:
        """The installed deploy as flatpak-builder writes it, and the cached build of cached
        (the same commit when it is "", none when None)."""
        (self.deploy / "files").mkdir(parents=True)
        (self.deploy / "files/manifest.json").write_text(
            '{"modules": [{"name": "lightning", "sources": '
            f'[{{"type": "git", "url": "u", "commit": "{sha}"}}]}}]}}\n'
        )
        if cached is None:
            return
        work = self.repo / "untracked/lightning-local-build"
        built = cached or sha
        (work / "build-dir/files").mkdir(parents=True)
        (work / "build-dir/files/manifest.json").write_text(f'{{"commit": "{built}"}}\n')
        (work / f"manifest-{sha}").mkdir(parents=True)
        (work / f"manifest-{sha}/org.lightning_matrix.Lightning.yaml").write_text("x\n")

    def test_the_start_check_alone_never_touches_a_team_instance(self) -> None:
        self.installed_build(BUILT)
        res = self.run_legs(running=True, STUB_LEGS="start-check")
        out = res.stdout + res.stderr
        self.assertEqual(res.returncode, 0, out)
        self.assertIn("stayed up 20 s", out)
        self.assertNotIn("outlived it", out)
        self.assertEqual(len(self.events_starting("flatpak run --user org.flatpak.Builder --run")), 1)
        for never in ("teamchat-lightning", "flatpak install", "flatpak ps", "kill "):
            self.assertEqual(self.events_starting(never), [], never)
        self.assertFalse(self.backups.exists(), "a data copy was taken")
        self.assertFalse(self.record().exists(), "a team was recorded")

    def test_the_start_check_alone_stops_the_sandboxed_lightning_itself(self) -> None:
        self.installed_build(BUILT)
        res = self.run_legs(running=True, STUB_LEGS="start-check", STUB_SMOKE_LEAVES="1")
        out = res.stdout + res.stderr
        self.assertEqual(res.returncode, 0, out)
        self.assertNotIn("outlived it", out)
        self.assertEqual(self.events_starting("kill "), ["kill TERM 4242"])
        self.assertEqual(self.events_starting("teamchat-lightning"), [])

    def test_the_start_check_alone_fails_on_a_build_that_does_not_start(self) -> None:
        self.installed_build(BUILT)
        res = self.run_legs(running=True, STUB_LEGS="start-check", STUB_SMOKE_RC="1")
        self.assertNotEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertIn("did not stay up", res.stdout + res.stderr)
        self.assertEqual(self.events_starting("teamchat-lightning"), [])

    def test_the_start_check_alone_needs_an_installed_build(self) -> None:
        res = self.run_legs(running=True, STUB_LEGS="start-check")
        self.assertNotEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertIn("is not installed", res.stdout + res.stderr)
        self.assertEqual(self.events_starting("flatpak run"), [])

    def test_the_start_check_alone_needs_the_cached_build_of_the_installed_commit(
        self,
    ) -> None:
        for cached in (None, OLDER):
            with self.subTest(cached=cached):
                if self.deploy.exists():
                    shutil.rmtree(self.deploy)
                    shutil.rmtree(self.repo / "untracked", ignore_errors=True)
                self.installed_build(BUILT, cached)
                res = self.run_legs(running=True, STUB_LEGS="start-check")
                self.assertNotEqual(res.returncode, 0, res.stdout + res.stderr)
                self.assertIn("is not the installed", res.stdout + res.stderr)
                self.assertEqual(self.events_starting("flatpak run"), [])


if __name__ == "__main__":
    unittest.main()
