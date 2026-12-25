"""Tests for the build cycle: the source is a lightning-lts ref, which must contain the latest
upstream main; a build is exported to the local Flatpak repository only when it is about to be
installed; only a build that installed is tagged installed/<YYYYMMDD>-<n>, signed, and pushed;
the last three installed builds are kept; and rollback installs one of them.

The legs run for real, in a throwaway copy of the repository layout, against real git
repositories on disk (a fake upstream and a fake lightning-lts, tags signed with a throwaway
ssh key) and a flatpak stub on PATH that plays an ostree repository by its files: one object
file per commit and the ref file holding the head.

Run from this folder: python3 -m unittest test_build_cycle
"""

import os
import re
import shutil
import signal
import subprocess
import tempfile
import time
import unittest
from pathlib import Path

from test_install_deferred import TEAMCHAT_LIGHTNING_STUB

PLAN_DIR = Path(__file__).resolve().parent
REPO = PLAN_DIR.parents[2]
APP_ID = "org.lightning_matrix.Lightning"
ARCH = os.uname().machine
APP_REF = f"app/{APP_ID}/{ARCH}/lts-local"
OLDER = "4189a7b32ba35e99047eaa9784f30001f1f92381"

# STUB_DEPLOY is the installed deploy: files/manifest.json (as flatpak-builder writes it) names
# the lightning commit, and commit holds the repository commit it was installed from.
FLATPAK_STUB = r"""#!/usr/bin/env bash
set -euo pipefail
printf 'flatpak %s\n' "$*" >>"${STUB_EVENTS}"
ref="app/org.lightning_matrix.Lightning/$(uname -m)/lts-local"
deploy_manifest() {
    mkdir -p "${STUB_DEPLOY}/files"
    printf '{"modules": [{"name": "lightning", "sources": [{"type": "git", "url": "u", "commit": "%s"}]}]}\n' \
        "$1" >"${STUB_DEPLOY}/files/manifest.json"
}
case "$*" in
    "ps --columns=application")
        if [[ "${STUB_RUNNING:-0}" == "1" && ! -e "${STUB_EVENTS}.closed" ]]; then
            printf '%s\n' org.lightning_matrix.Lightning
        fi ;;
    "list --user --app --columns=ref")
        if [[ -e "${STUB_DEPLOY}/files/manifest.json" ]]; then
            printf 'org.lightning_matrix.Lightning/%s/lts-local\n' "$(uname -m)"
        fi ;;
    "list --user --app --columns=application")
        if [[ "${STUB_BUILDER_INSTALLED:-0}" == "1" ]]; then printf '%s\n' org.flatpak.Builder; fi ;;
    "remotes --user --columns=name") printf 'flathub\nlightning-local\n' ;;
    "info --user --show-location org.lightning_matrix.Lightning//lts-local") printf '%s\n' "${STUB_DEPLOY}" ;;
    "info --user --show-commit org.lightning_matrix.Lightning//lts-local") cat "${STUB_DEPLOY}/commit" ;;
    "info --user org.lightning_matrix.Lightning//lts-local") printf 'Ref: lts-local\n' ;;
    "run --user org.flatpak.Builder --run "*)
        # The smoke start: with STUB_SMOKE_RC the client exits with it at once; otherwise it
        # stays up, as a build that started does, until it is signalled.
        if [[ -n "${STUB_SMOKE_RC:-}" ]]; then exit "${STUB_SMOKE_RC}"; fi
        while :; do command sleep 0.05; done ;;
    "run --user --filesystem="*":ro org.flatpak.Builder"*"--export-only"*)
        [[ "$*" =~ --repo=([^[:space:]]+) ]]
        repo="${BASH_REMATCH[1]}"
        n=0
        if [[ -e "${repo}/chain" ]]; then mapfile -t chain <"${repo}/chain"; n="${#chain[@]}"; fi
        commit="$(printf 'export-%s-%s' "${n}" "${STUB_BUILT}" | sha256sum)"
        commit="${commit%% *}"
        mkdir -p "${repo}/objects/${commit:0:2}" "$(dirname "${repo}/refs/heads/${ref}")"
        : >"${repo}/objects/${commit:0:2}/${commit:2}.commit"
        printf '%s %s\n' "${commit}" "${STUB_BUILT}" >>"${repo}/chain"
        printf '%s\n' "${commit}" >"${repo}/refs/heads/${ref}" ;;
    install*)
        if [[ "${STUB_INSTALL_RC:-0}" != "0" ]]; then exit "${STUB_INSTALL_RC}"; fi
        tags="$(git -C "${STUB_LTS_REMOTE}" tag --list 'installed/*')"
        printf 'install tags=[%s]\n' "${tags}" >>"${STUB_EVENTS}"
        backups="$(find "${HOME}/lightning-data-backups" -mindepth 1 -maxdepth 1 2>/dev/null | wc -l)"
        printf 'install backups=%s\n' "${backups}" >>"${STUB_EVENTS}"
        deploy_manifest "${STUB_BUILT}"
        cp "${STUB_REPO}/refs/heads/${ref}" "${STUB_DEPLOY}/commit" ;;
    "update --user --noninteractive --commit="*)
        [[ "$*" =~ --commit=([0-9a-f]+) ]]
        commit="${BASH_REMATCH[1]}"
        while read -r c sha; do
            if [[ "${c}" == "${commit}" ]]; then deploy_manifest "${sha}"; fi
        done <"${STUB_REPO}/chain"
        printf '%s\n' "${commit}" >"${STUB_DEPLOY}/commit" ;;
    "build-update-repo --prune --prune-depth="*)
        [[ "$*" =~ --prune-depth=([0-9]+)[[:space:]]+([^[:space:]]+) ]]
        depth="${BASH_REMATCH[1]}"
        repo="${BASH_REMATCH[2]}"
        mapfile -t chain <"${repo}/chain"
        for ((i = 0; i < ${#chain[@]} - depth - 1; i++)); do
            c="${chain[i]%% *}"
            rm -f "${repo}/objects/${c:0:2}/${c:2}.commit"
        done ;;
esac
"""

HARNESS = r"""set -euo pipefail
source "${FAKE_REPO}/CLAUDE/Plan/_planlib.inc.bash"
plan_init "${FAKE_REPO}/CLAUDE/Plan/00276-lightning-local-build/deploy.bash"
plan_mode deploy
source "${PLAN_SCRIPT_DIR}/_lightning-local-build.inc.bash"
llb_teamchat_lightning() { teamchat-lightning "$@"; }
plan_start_log "${RUN_LOG}"
llbLtsUrl="${STUB_LTS_URL:-}"
llbUpstreamUrl="${STUB_UPSTREAM_URL}"
llbFixSha="${STUB_FIX_SHA}"
if [[ -n "${STUB_REF:-}" ]]; then llbRef="${STUB_REF}"; fi
case "${STUB_STEP}" in
    source)
        plan_deploy_leg "fetch lightning-lts" llb_fetch_source
        plan_deploy_leg "verify" llb_verify_commit
        llb_say "BUILT=${llbSha} UPSTREAM=${llbUpstreamSha}" ;;
    install)
        plan_deploy_leg "fetch lightning-lts" llb_fetch_source
        plan_deploy_leg "verify" llb_verify_commit
        llb_install_legs ;;
    rerun)
        # deploy.bash's legs after the manifest checks: the build, then the install.
        plan_deploy_leg "fetch lightning-lts" llb_fetch_source
        plan_deploy_leg "verify" llb_verify_commit
        llb_build_legs
        llb_install_legs ;;
    check)
        # deploy.bash --check. The tool check refuses root, which the container runs as. With
        # STUB_CHECK_STUBS the gates this fake lightning-lts cannot feed (it holds no manifest,
        # crate list or Cargo.lock) and those that read host_vars or this machine's memory and
        # disk only name themselves, so the test sees which gates --check runs.
        llb_check_tools() { llb_say "STUB llb_check_tools"; }
        if [[ "${STUB_CHECK_STUBS:-0}" == "1" ]]; then
            llb_write_manifest() { llb_say "STUB ${FUNCNAME[0]}"; }
            llb_check_manifest() { llb_say "STUB ${FUNCNAME[0]}"; }
            llb_check_crates() { llb_say "STUB ${FUNCNAME[0]}"; }
            llb_read_build_memory_max() { llb_say "STUB ${FUNCNAME[0]}"; }
            llb_check_free_memory() { llb_say "STUB ${FUNCNAME[0]}"; }
            llb_read_build_disk_free() { llb_say "STUB ${FUNCNAME[0]}"; }
            llb_check_free_disk() { llb_say "STUB ${FUNCNAME[0]}"; }
        fi
        llb_check_legs
        llb_say "AFTER THE LEGS"
        llb_check_finish ;;
    list) llb_list_kept ;;
    rollback) llb_rollback_legs "${STUB_CHOICE}" ;;
    url) llb_lts_url_from "${STUB_ORIGIN}" ;;
esac
llb_say "AFTER THE LEGS"
plan_finish
"""


def git(*args: str, cwd: Path, env: dict[str, str]) -> str:
    return subprocess.run(
        ["git", *args],
        cwd=cwd,
        env=env,
        capture_output=True,
        text=True,
        check=True,
    ).stdout.strip()


class BuildCycleTest(unittest.TestCase):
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
        (self.home / f".var/app/{APP_ID}/data").mkdir(parents=True)
        # The lightning-lts mirror is kept in the user's cache, outside the checkout (issue
        # #697), and the builder app is granted that directory, read-only.
        self.cache = self.home / ".cache/fedora-desktop/plan-00276"
        self.builder = f"flatpak run --user --filesystem={self.cache}:ro org.flatpak.Builder"
        self.runtime = self.tmp / "runtime"
        self.runtime.mkdir()
        self.work = self.repo / "untracked/lightning-local-build"
        self.flatpak_repo = self.work / "repo"
        self.ledger = self.work / "installed-builds.tsv"
        self.deploy = self.tmp / "deploy"
        self.events = self.tmp / "events"
        self.events.touch()
        self.harness = self.tmp / "harness.bash"
        self.harness.write_text(HARNESS)
        key = self.tmp / "signing-key"
        subprocess.run(
            ["ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-f", str(key)],
            check=True,
            stdin=subprocess.DEVNULL,
        )
        gitconfig = self.tmp / "gitconfig"
        gitconfig.write_text(
            "[user]\n\tname = Test\n\temail = test@example.com\n"
            f"\tsigningkey = {key}\n[gpg]\n\tformat = ssh\n"
            "[init]\n\tdefaultBranch = main\n"
        )
        self.git_env = {
            "PATH": os.environ["PATH"],
            "HOME": str(self.home),
            "GIT_CONFIG_GLOBAL": str(gitconfig),
            "GIT_CONFIG_NOSYSTEM": "1",
        }
        self.upstream = self.tmp / "upstream.git"
        self.lts = self.tmp / "lightning-lts.git"
        self.clone = self.tmp / "clone"
        git("init", "-q", "--bare", str(self.upstream), cwd=self.tmp, env=self.git_env)
        git("init", "-q", "--bare", str(self.lts), cwd=self.tmp, env=self.git_env)
        git("init", "-q", str(self.clone), cwd=self.tmp, env=self.git_env)
        self.fix = self.commit("the thread fix")
        self.upstream_tip = self.commit("upstream work")
        git(
            "push",
            "-q",
            str(self.upstream),
            "HEAD:main",
            cwd=self.clone,
            env=self.git_env,
        )
        self.lts_tip = self.commit_with_marker(
            "our commit on lts", self.marker(self.upstream_tip)
        )
        git("push", "-q", str(self.lts), "HEAD:lts", cwd=self.clone, env=self.git_env)

    def tearDown(self) -> None:
        self._dir.cleanup()

    def commit_with_marker(self, subject: str, text: str | None) -> str:
        """A commit whose docs/last-resync.txt is text (the file removed when text is None)."""
        path = self.clone / "docs/last-resync.txt"
        if text is None:
            path.unlink(missing_ok=True)
        else:
            path.parent.mkdir(exist_ok=True)
            path.write_text(text)
        git("add", "-A", "docs", cwd=self.clone, env=self.git_env)
        return self.commit(subject)

    def marker(self, sha: str, date: str | None = None) -> str:
        """docs/last-resync.txt as the Lightning seat writes it: two key=value lines, the date
        being the floor commit's own committer date unless date says otherwise."""
        when = date or git("log", "-1", "--format=%cI", sha, cwd=self.clone, env=self.git_env)
        return f"upstream_sha={sha}\nupstream_date={when}\n"

    def move_lts(self, sha: str) -> None:
        """Make sha the tip of lts, so the run builds it."""
        git("push", "-q", "-f", str(self.lts), f"{sha}:lts", cwd=self.clone, env=self.git_env)

    def advance_upstream(self, seconds_after_floor: int = 0) -> str:
        """A new upstream main commit, dated exactly seconds_after_floor after the floor commit."""
        floor_time = int(git("log", "-1", "--format=%ct", self.upstream_tip, cwd=self.clone, env=self.git_env))
        git("checkout", "-q", "-b", f"up{seconds_after_floor}", self.upstream_tip, cwd=self.clone, env=self.git_env)
        when = f"{floor_time + seconds_after_floor} +0000"
        env = {**self.git_env, "GIT_COMMITTER_DATE": when, "GIT_AUTHOR_DATE": when}
        git("commit", "-q", "--allow-empty", "-m", "newer upstream work", cwd=self.clone, env=env)
        newer = git("rev-parse", "HEAD", cwd=self.clone, env=self.git_env)
        git("push", "-q", "-f", str(self.upstream), f"{newer}:main", cwd=self.clone, env=self.git_env)
        return newer

    def commit(self, subject: str) -> str:
        git(
            "commit",
            "-q",
            "--allow-empty",
            "-m",
            subject,
            cwd=self.clone,
            env=self.git_env,
        )
        return git("rev-parse", "HEAD", cwd=self.clone, env=self.git_env)

    def installed(self, sha: str) -> None:
        (self.deploy / "files").mkdir(parents=True, exist_ok=True)
        (self.deploy / "files/manifest.json").write_text(
            '{"modules": [{"name": "lightning", "sources": '
            f'[{{"type": "git", "url": "u", "commit": "{sha}"}}]}}]}}\n'
        )
        (self.deploy / "commit").write_text("0" * 64 + "\n")

    def run_step(self, step: str, **env: str) -> subprocess.CompletedProcess[str]:
        full = {
            **self.git_env,
            "PATH": f"{self.bin}:{os.environ['PATH']}",
            "XDG_DATA_HOME": str(self.home / ".local/share"),
            # The build legs take the user's run lock there (llb_lock_run).
            "XDG_RUNTIME_DIR": str(self.runtime),
            "FAKE_REPO": str(self.repo),
            "RUN_LOG": str(self.tmp / f"run/{time.monotonic_ns()}.log"),
            "STUB_EVENTS": str(self.events),
            "STUB_DEPLOY": str(self.deploy),
            "STUB_REPO": str(self.flatpak_repo),
            "STUB_LTS_REMOTE": str(self.lts),
            "STUB_LTS_URL": str(self.lts),
            "STUB_UPSTREAM_URL": str(self.upstream),
            "STUB_FIX_SHA": self.fix,
            "STUB_BUILT": self.lts_tip,
            "STUB_STEP": step,
            "LLB_SMOKE_SECONDS": "1",
            **env,
        }
        return subprocess.run(
            ["bash", str(self.harness)],
            stdin=subprocess.DEVNULL,
            capture_output=True,
            text=True,
            env=full,
            check=False,
            timeout=60,
        )

    def events_matching(self, prefix: str) -> list[str]:
        return [
            line
            for line in self.events.read_text().splitlines()
            if line.startswith(prefix)
        ]

    def builder_runs(self) -> list[str]:
        """Every run of the builder app: the build, the export and the smoke start."""
        return [
            line
            for line in self.events.read_text().splitlines()
            if line.startswith("flatpak run --user ") and " org.flatpak.Builder " in line
        ]

    def remote_tags(self) -> list[str]:
        out = git("tag", "--list", "installed/*", cwd=self.lts, env=self.git_env)
        return out.splitlines() if out else []

    def ledger_lines(self) -> list[list[str]]:
        if not self.ledger.exists():
            return []
        return [line.split("\t") for line in self.ledger.read_text().splitlines()]

    # The source

    def test_the_default_is_the_tip_of_lts(self) -> None:
        res = self.run_step("source")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertIn(f"BUILT={self.lts_tip} UPSTREAM={self.upstream_tip}", res.stdout)

    def test_the_mirror_is_kept_in_the_user_cache_not_the_checkout(self) -> None:
        # A repository under untracked/ is a nested .git that keeps a worktree from being
        # removed (issue #697): the mirror goes to the user's cache, and a second run reuses it.
        for _ in range(2):
            res = self.run_step("source")
            self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertTrue((self.cache / "lightning-lts.git/HEAD").is_file())
        self.assertEqual(list(self.repo.rglob("lightning-lts.git")), [])
        self.assertEqual(list(self.repo.rglob("HEAD")), [])

    def test_a_mirror_an_earlier_run_kept_in_the_checkout_moves_to_the_cache(self) -> None:
        old = self.work / "lightning-lts.git"
        git("clone", "-q", "--mirror", str(self.lts), str(old), cwd=self.tmp, env=self.git_env)
        res = self.run_step("source")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertIn("moved the lightning-lts mirror out of the checkout", res.stdout)
        self.assertFalse(old.exists())
        self.assertTrue((self.cache / "lightning-lts.git/HEAD").is_file())
        self.assertIn(f"BUILT={self.lts_tip}", res.stdout)

    def test_a_move_interrupted_during_the_copy_is_done_again_from_the_start(self) -> None:
        # The copy (another filesystem) went to the temporary name and stopped half way: the
        # next run must not take it for the mirror, and copies again from the old one.
        old = self.work / "lightning-lts.git"
        git("clone", "-q", "--mirror", str(self.lts), str(old), cwd=self.tmp, env=self.git_env)
        partial = self.cache / "lightning-lts.git.partial"
        (partial / "objects").mkdir(parents=True)
        (partial / "HEAD").write_text("half a copy\n")
        res = self.run_step("source")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertIn("moved the lightning-lts mirror out of the checkout", res.stdout)
        self.assertFalse(partial.exists())
        self.assertFalse(old.exists())
        self.assertIn(f"BUILT={self.lts_tip}", res.stdout)

    def test_a_move_interrupted_before_the_old_mirror_was_removed_finishes_it(self) -> None:
        # The mirror is in place in the cache but the old one was not removed yet: the next run
        # keeps the mirror, removes what is left of the old one, and copies nothing.
        res = self.run_step("source")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        old = self.work / "lightning-lts.git"
        (old / "objects").mkdir(parents=True)
        res = self.run_step("source")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertNotIn("moved the lightning-lts mirror", res.stdout)
        self.assertFalse(old.exists())
        self.assertIn(f"BUILT={self.lts_tip}", res.stdout)

    def test_a_mirror_that_is_no_repository_stops_and_leaves_the_one_above_alone(self) -> None:
        # The user keeps their home under git, and the mirror's directory holds no repository.
        git("init", "-q", str(self.home), cwd=self.tmp, env=self.git_env)
        git("remote", "add", "origin", "https://example.com/home.git", cwd=self.home, env=self.git_env)
        mirror = self.cache / self.lts.name
        mirror.mkdir(parents=True)
        res = self.run_step("source")
        self.assertNotEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertNotIn("BUILT=", res.stdout)
        self.assertIn(f"{mirror} is not a git repository", res.stdout + res.stderr)
        origin = git("remote", "get-url", "origin", cwd=self.home, env=self.git_env)
        self.assertEqual(origin, "https://example.com/home.git")
        self.assertEqual(git("for-each-ref", cwd=self.home, env=self.git_env), "")

    def test_a_ref_given_is_built(self) -> None:
        git("tag", "pinned", self.lts_tip, cwd=self.clone, env=self.git_env)
        git(
            "push",
            "-q",
            str(self.lts),
            "refs/tags/pinned",
            cwd=self.clone,
            env=self.git_env,
        )
        res = self.run_step("source", STUB_REF="pinned")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertIn(f"BUILT={self.lts_tip} ", res.stdout)

    # The upstream gate: lts must hold the floor docs/last-resync.txt records (an upstream sha and
    # a date); live upstream main being ahead of it is a warning, unless the floor is itself
    # more than three days older than live main.

    def test_lts_behind_live_upstream_main_but_holding_the_floor_goes_on_with_a_warning(self) -> None:
        self.advance_upstream()
        res = self.run_step("source")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        out = res.stdout + res.stderr
        self.assertIn(f"lts is 1 commits behind live upstream main (floor {self.upstream_tip})", out)
        self.assertIn("BUILT=", res.stdout)

    def test_lts_holding_live_upstream_main_has_no_warning(self) -> None:
        res = self.run_step("source")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertNotIn("commits behind", res.stdout + res.stderr)

    def test_lts_without_the_floor_stops(self) -> None:
        newer = self.advance_upstream()
        git("checkout", "-q", "main", cwd=self.clone, env=self.git_env)
        marker_sha = self.commit_with_marker("resync marker moves", self.marker(newer))
        self.move_lts(marker_sha)
        res = self.run_step("source")
        self.assertNotEqual(res.returncode, 0)
        out = res.stdout + res.stderr
        self.assertIn(f"does not contain the floor {newer}", out)
        self.assertIn("merges upstream", out)
        self.assertNotIn("BUILT=", res.stdout)

    def test_a_floor_more_than_three_days_older_than_live_upstream_main_stops(self) -> None:
        self.advance_upstream(seconds_after_floor=120 * 3600)
        res = self.run_step("source")
        self.assertNotEqual(res.returncode, 0)
        out = res.stdout + res.stderr
        self.assertIn("more than 3 days older than live upstream main", out)
        self.assertNotIn("BUILT=", res.stdout)

    def test_a_floor_exactly_three_days_older_goes_on(self) -> None:
        self.advance_upstream(seconds_after_floor=72 * 3600)
        res = self.run_step("source")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)

    def test_a_floor_one_second_over_three_days_stops(self) -> None:
        self.advance_upstream(seconds_after_floor=72 * 3600 + 1)
        res = self.run_step("source")
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("more than 3 days older than live upstream main", res.stdout + res.stderr)

    def test_a_fresh_marker_date_over_an_old_floor_stops(self) -> None:
        self.advance_upstream(seconds_after_floor=5 * 86400)
        fresh = time.strftime("%Y-%m-%dT%H:%M:%S+00:00", time.gmtime(time.time() + 5 * 86400))
        sha = self.commit_with_marker("marker lies", self.marker(self.upstream_tip, fresh))
        self.move_lts(sha)
        res = self.run_step("source")
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("disagrees with the commit time of the floor", res.stdout + res.stderr)
        self.assertNotIn("BUILT=", res.stdout)

    def test_a_floor_that_is_not_an_upstream_commit_stops(self) -> None:
        lts_only = self.commit("lts only work")
        sha = self.commit_with_marker("marker names lts work", self.marker(lts_only))
        self.move_lts(sha)
        res = self.run_step("source")
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("is not a commit of upstream main", res.stdout + res.stderr)
        self.assertNotIn("BUILT=", res.stdout)

    def test_a_missing_marker_stops_closed(self) -> None:
        sha = self.commit_with_marker("marker removed", None)
        self.move_lts(sha)
        res = self.run_step("source")
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("docs/last-resync.txt", res.stdout + res.stderr)
        self.assertNotIn("BUILT=", res.stdout)

    def test_a_marker_naming_no_sha_or_no_date_stops_closed(self) -> None:
        for text in (
            "",
            "no floor here\n",
            f"upstream_sha={self.upstream_tip}\n",
            "upstream_date=2026-01-01T00:00:00+00:00\n",
            f"{self.upstream_tip} 2026-12-10\n",
            "upstream_sha=zz\nupstream_date=2026-01-01T00:00:00+00:00\n",
            f"upstream_sha={self.upstream_tip}\nupstream_date=yesterday\n",
        ):
            with self.subTest(text=text):
                sha = self.commit_with_marker("marker garbled", text)
                self.move_lts(sha)
                res = self.run_step("source")
                self.assertNotEqual(res.returncode, 0)
                self.assertIn("docs/last-resync.txt", res.stdout + res.stderr)
                self.assertNotIn("BUILT=", res.stdout)

    # --check runs every gate the real run runs that neither compiles nor touches the
    # installation (issue #703): it once described the upstream gate and passed a ref the real
    # run then refused.

    CHECK_GATES = (
        "STUB llb_write_manifest",
        "STUB llb_check_manifest",
        "STUB llb_check_crates",
        "STUB llb_read_build_memory_max",
        "STUB llb_check_free_memory",
        "STUB llb_read_build_disk_free",
        "STUB llb_check_free_disk",
    )

    def assert_check_changed_nothing(self) -> None:
        self.assertEqual(self.builder_runs(), [])
        self.assertEqual(self.events_matching("flatpak install"), [])
        self.assertEqual(self.events_matching("flatpak remote-add"), [])
        self.assertEqual(self.remote_tags(), [])
        self.assertFalse((self.work / "built-commit").exists())

    def test_check_refuses_a_ref_lacking_upstream_main_as_the_real_run_does(self) -> None:
        newer = self.advance_upstream()
        git("checkout", "-q", "main", cwd=self.clone, env=self.git_env)
        marker_sha = self.commit_with_marker("resync marker moves", self.marker(newer))
        self.move_lts(marker_sha)
        real = self.run_step("source")
        self.assertNotEqual(real.returncode, 0)
        refusal = f"does not contain the floor {newer}"
        self.assertIn(refusal, real.stdout + real.stderr)
        res = self.run_step("check", STUB_BUILDER_INSTALLED="1", STUB_CHECK_STUBS="1")
        out = res.stdout + res.stderr
        self.assertNotEqual(res.returncode, 0, out)
        self.assertIn(refusal, out)
        self.assertIn("contains upstream main and the #111 fix\" failed", out)
        self.assertNotIn("all legs OK", out)
        self.assertNotIn("AFTER THE LEGS", out)
        self.assertNotIn("STUB llb_write_manifest", out)
        self.assert_check_changed_nothing()

    def test_check_refuses_a_ref_lacking_the_thread_fix(self) -> None:
        res = self.run_step("check", STUB_FIX_SHA="0" * 40, STUB_BUILDER_INSTALLED="1", STUB_CHECK_STUBS="1")
        out = res.stdout + res.stderr
        self.assertNotEqual(res.returncode, 0, out)
        self.assertIn("lacks the #111 fix", out)
        self.assertNotIn("all legs OK", out)

    def test_check_of_a_good_ref_runs_every_gate_short_of_the_build_and_passes(self) -> None:
        res = self.run_step("check", STUB_BUILDER_INSTALLED="1", STUB_CHECK_STUBS="1")
        out = res.stdout + res.stderr
        self.assertEqual(res.returncode, 0, out)
        self.assertIn(f"{self.lts_tip} contains upstream main and the #111 fix", out)
        for gate in self.CHECK_GATES:
            self.assertIn(gate, out)
        self.assertIn("all legs OK", out)
        self.assertNotIn("NOT RUN", out)
        self.assert_check_changed_nothing()

    def test_check_names_a_gate_it_cannot_run_and_does_not_claim_ok(self) -> None:
        res = self.run_step("check", STUB_CHECK_STUBS="1")
        out = res.stdout + res.stderr
        self.assertNotEqual(res.returncode, 0, out)
        self.assertIn("[NOT RUN] flatpak-builder reads the manifest as intended", out)
        self.assertIn("org.flatpak.Builder is not installed", out)
        self.assertNotIn("STUB llb_check_manifest", out)
        self.assertIn("STUB llb_check_crates", out)
        self.assertNotIn("all legs OK", out)
        self.assert_check_changed_nothing()

    def test_check_with_the_commit_installed_runs_no_build_gate(self) -> None:
        self.installed(self.lts_tip)
        res = self.run_step("check", STUB_BUILDER_INSTALLED="1", STUB_CHECK_STUBS="1")
        out = res.stdout + res.stderr
        self.assertEqual(res.returncode, 0, out)
        self.assertIn("is installed already: a real run builds nothing", out)
        self.assertNotIn("STUB llb_check_free_memory", out)
        self.assertIn("all legs OK", out)

    def test_check_stops_while_another_run_holds_the_lock(self) -> None:
        lock = self.runtime / "lightning-local-build.lock"
        lock.touch()
        # The holder writes nothing and gets a group of its own, ended whole below: flock's
        # child sleep would otherwise outlive flock, holding the test runner's output open.
        holder = subprocess.Popen(
            ["flock", str(lock), "sleep", "30"],
            stdin=subprocess.DEVNULL,
            stdout=subprocess.DEVNULL,
            stderr=subprocess.DEVNULL,
            start_new_session=True,
        )
        try:
            deadline = time.monotonic() + 5
            while (
                subprocess.run(
                    ["flock", "--nonblock", str(lock), "true"],
                    check=False,
                    stdout=subprocess.DEVNULL,
                    stderr=subprocess.DEVNULL,
                ).returncode
                == 0
            ):
                self.assertLess(time.monotonic(), deadline, "the holder never took the lock")
                time.sleep(0.05)
            res = self.run_step("check", STUB_BUILDER_INSTALLED="1", STUB_CHECK_STUBS="1")
        finally:
            os.killpg(holder.pid, signal.SIGTERM)
            holder.wait(timeout=10)
        out = res.stdout + res.stderr
        self.assertNotEqual(res.returncode, 0, out)
        self.assertIn("another run holds", out)
        self.assertNotIn("all legs OK", out)
        # The lock is taken before anything is written (issue #703): a --check during a real
        # build must not move the mirror or rewrite the manifest under the run holding the lock.
        self.assertFalse((self.cache / "lightning-lts.git/HEAD").exists(), out)
        self.assertNotIn("STUB llb_write_manifest", out)
        self.assertNotIn("STUB llb_read_build_memory_max", out)
        self.assertNotIn("STUB llb_read_build_disk_free", out)
        self.assertEqual(list(self.work.rglob("*")) if self.work.exists() else [], [], out)
        self.assert_check_changed_nothing()

    def run_deploy_check(self, stub_gates: bool) -> subprocess.CompletedProcess[str]:
        """deploy.bash --check itself, not the harness: deploy.bash is copied into the fake
        layout and its copy of the library file gains the overrides the harness sets (the
        repositories on disk, no container refusal, the tool check that refuses root), so the
        entry point's own --check path is what runs."""
        plan = self.repo / "CLAUDE/Plan/00276-lightning-local-build"
        shutil.copy(PLAN_DIR / "deploy.bash", plan)
        overrides = (
            "\n# test_build_cycle.py: run deploy.bash in the fake layout.\n"
            "PLAN_CONTAINER_MARKERS=()\n"
            f'llbLtsUrl="{self.lts}"\n'
            f'llbUpstreamUrl="{self.upstream}"\n'
            f'llbFixSha="{self.fix}"\n'
            'llb_check_tools() { llb_say "STUB llb_check_tools"; }\n'
        )
        if stub_gates:
            overrides += "".join(
                f'{gate.removeprefix("STUB ")}() {{ llb_say "{gate}"; }}\n' for gate in self.CHECK_GATES
            )
        with (plan / "_lightning-local-build.inc.bash").open("a") as inc:
            inc.write(overrides)
        return subprocess.run(
            ["bash", str(plan / "deploy.bash"), "--check"],
            stdin=subprocess.DEVNULL,
            capture_output=True,
            text=True,
            env={
                **self.git_env,
                "PATH": f"{self.bin}:{os.environ['PATH']}",
                "XDG_DATA_HOME": str(self.home / ".local/share"),
                "XDG_RUNTIME_DIR": str(self.runtime),
                "STUB_EVENTS": str(self.events),
                "STUB_DEPLOY": str(self.deploy),
                "STUB_REPO": str(self.flatpak_repo),
                "STUB_LTS_REMOTE": str(self.lts),
                "STUB_BUILT": self.lts_tip,
                "STUB_BUILDER_INSTALLED": "1",
            },
            check=False,
            timeout=60,
        )

    def test_deploy_check_itself_refuses_a_ref_lacking_upstream_main(self) -> None:
        # The entry point, not llb_check_legs alone: a deploy.bash whose --check went back to
        # read-only probes would pass this ref, and every harness test would still pass.
        newer = self.advance_upstream()
        git("checkout", "-q", "main", cwd=self.clone, env=self.git_env)
        self.move_lts(self.commit_with_marker("resync marker moves", self.marker(newer)))
        res = self.run_deploy_check(stub_gates=True)
        out = res.stdout + res.stderr
        self.assertNotEqual(res.returncode, 0, out)
        self.assertIn(f"does not contain the floor {newer}", out)
        self.assertIn("contains upstream main and the #111 fix\" failed", out)
        self.assertNotIn("all legs OK", out)
        self.assertNotIn("STUB llb_write_manifest", out)
        self.assertNotIn("the steps a real run takes", out)
        self.assert_check_changed_nothing()

    def test_deploy_check_itself_of_a_good_ref_runs_every_gate_and_passes(self) -> None:
        res = self.run_deploy_check(stub_gates=True)
        out = res.stdout + res.stderr
        self.assertEqual(res.returncode, 0, out)
        self.assertIn(f"{self.lts_tip} contains upstream main and the #111 fix", out)
        for gate in self.CHECK_GATES:
            self.assertIn(gate, out)
        self.assertIn("the steps a real run takes", out)
        self.assertIn("all legs OK", out)
        self.assert_check_changed_nothing()

    def test_an_unreadable_lightning_lts_fails_naming_it(self) -> None:
        missing = str(self.tmp / "no-such-repo.git")
        res = self.run_step("source", STUB_LTS_URL=missing)
        self.assertNotEqual(res.returncode, 0)
        out = res.stdout + res.stderr
        self.assertIn(f"could not fetch {missing}", out)
        self.assertIn("LongTermSupport/lightning-lts", out)

    def test_an_unknown_ref_fails_naming_it(self) -> None:
        res = self.run_step("source", STUB_REF="no-such-ref")
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("no-such-ref", res.stdout + res.stderr)

    def test_the_url_follows_this_checkouts_origin(self) -> None:
        for origin, want in [
            (
                "git@github.com-x:LongTermSupport/fedora-desktop.git",
                "git@github.com-x:LongTermSupport/lightning-lts.git",
            ),
            (
                "git@github.com:LongTermSupport/fedora-desktop",
                "git@github.com:LongTermSupport/lightning-lts.git",
            ),
            (
                "https://github.com/LongTermSupport/fedora-desktop.git",
                "https://github.com/LongTermSupport/lightning-lts.git",
            ),
        ]:
            res = self.run_step("url", STUB_ORIGIN=origin)
            self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
            self.assertIn(want, res.stdout.splitlines())

    def test_an_origin_of_another_repository_fails(self) -> None:
        res = self.run_step("url", STUB_ORIGIN="git@github.com:someone/fork.git")
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("LongTermSupport/fedora-desktop", res.stdout + res.stderr)

    # Export, install, tag, keep three

    def test_the_built_commit_installed_and_tagged_changes_nothing(self) -> None:
        self.installed(OLDER)
        res = self.run_step("install")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        shutil.rmtree(self.home / "lightning-data-backups")
        for running in ("0", "1"):
            res = self.run_step("install", STUB_RUNNING=running)
            self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
            self.assertIn(f"{self.lts_tip[:12]} is the installed lts-local", res.stdout)
        self.assertEqual(len(self.events_matching("flatpak install")), 1)
        self.assertEqual(len(self.builder_runs()), 1)
        self.assertFalse((self.home / "lightning-data-backups").exists())
        self.assertEqual(len(self.remote_tags()), 1)

    def test_a_rerun_with_the_build_installed_builds_nothing(self) -> None:
        # The 7 Dec run installed the build and stopped before its tag: a rerun must not build
        # again, and runs only the reopen, the tag and the prune.
        self.installed(OLDER)
        res = self.run_step("install")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        tags = self.remote_tags()
        res = self.run_step("rerun", STUB_RUNNING="1")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        builds = f"{self.builder} --user --install-deps-from"
        self.assertEqual(self.events_matching(builds), [])
        self.assertIn("no build", res.stdout)
        self.assertIn(f"{self.lts_tip[:12]} is the installed lts-local", res.stdout)
        self.assertEqual(len(self.events_matching("flatpak install")), 1)
        self.assertEqual(self.remote_tags(), tags)

    def test_a_closed_lightning_is_exported_installed_then_tagged(self) -> None:
        self.installed(OLDER)
        res = self.run_step("install")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        exports = self.builder_runs()
        self.assertEqual(len(exports), 1)
        self.assertTrue(exports[0].startswith(self.builder), exports[0])
        self.assertIn("--export-only", exports[0])
        self.assertIn(f"--repo={self.flatpak_repo}", exports[0])
        self.assertNotIn("--force-clean", exports[0])
        self.assertEqual(len(self.events_matching("flatpak install")), 1)
        self.assertIn("install tags=[]", self.events.read_text().splitlines())
        self.assertIn("install backups=1", self.events.read_text().splitlines())
        self.assertIn(f"LIGHTNING {self.lts_tip[:12]} INSTALLED", res.stdout)
        day = time.strftime("%Y%m%d")
        self.assertEqual(self.remote_tags(), [f"installed/{day}-1"])
        tag = git(
            "cat-file", "tag", f"installed/{day}-1", cwd=self.lts, env=self.git_env
        )
        self.assertIn(f"object {self.lts_tip}", tag)
        self.assertIn("-----BEGIN SSH SIGNATURE-----", tag)
        repo_commit = (self.deploy / "commit").read_text().strip()
        self.assertIn(self.upstream_tip, tag)
        self.assertIn(repo_commit, tag)
        self.assertIn(os.uname().nodename, tag)
        prunes = self.events_matching("flatpak build-update-repo")
        self.assertEqual(
            prunes,
            [f"flatpak build-update-repo --prune --prune-depth=2 {self.flatpak_repo}"],
        )
        self.assertEqual(len(self.ledger_lines()), 1)
        self.assertEqual(
            self.ledger_lines()[0][1:],
            [self.lts_tip, repo_commit, f"installed/{day}-1"],
        )

    def test_an_open_lightning_is_closed_installed_tagged_and_reopened(self) -> None:
        self.installed(OLDER)
        res = self.run_step("install", STUB_RUNNING="1")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertIn(f"LIGHTNING {self.lts_tip[:12]} INSTALLED", res.stdout)
        events = self.events.read_text().splitlines()
        # Everything slow comes before the close; the tag (network) comes after the reopen.
        order = [
            next(i for i, e in enumerate(events) if e.startswith(p))
            for p in (
                f"{self.builder} --user --disable-rofiles-fuse --export-only",
                "flatpak run --user org.flatpak.Builder --run ",
                "teamchat-lightning close --record ",
                "install backups=1",
                "teamchat-lightning reopen --record ",
                "flatpak build-update-repo",
            )
        ]
        self.assertEqual(order, sorted(order), events)
        # The reopen waits for each team to run again on the repository commit just installed.
        installed_commit = (self.deploy / "commit").read_text().strip()
        self.assertEqual(
            self.events_matching("teamchat-lightning reopen"),
            [
                "teamchat-lightning reopen --record "
                f"{self.work / 'closed-lightning-teams.tsv'} --commit {installed_commit}"
            ],
        )
        self.assertEqual(len(self.remote_tags()), 1)

    def test_an_open_lightning_that_cannot_close_installs_nothing_and_fails(
        self,
    ) -> None:
        self.installed(OLDER)
        res = self.run_step("install", STUB_RUNNING="1", STUB_CLOSE_RC="78")
        self.assertNotEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertNotIn("AFTER THE LEGS", res.stdout)
        self.assertIn(
            "quit every Lightning window, then run ./CLAUDE/Plan/meta-deploy.bash again",
            res.stdout + res.stderr,
        )
        # The export and the smoke start run while Lightning is open; nothing after the close.
        self.assertEqual(len(self.builder_runs()), 2)
        self.assertEqual(self.events_matching("flatpak install"), [])
        self.assertEqual(self.events_matching("flatpak build-update-repo"), [])
        self.assertEqual(self.remote_tags(), [])
        self.assertEqual(self.ledger_lines(), [])

    def test_a_failed_install_after_closing_reopens_the_teams(self) -> None:
        self.installed(OLDER)
        res = self.run_step("install", STUB_RUNNING="1", STUB_INSTALL_RC="1")
        self.assertNotEqual(res.returncode, 0)
        self.assertEqual(len(self.events_matching("teamchat-lightning reopen")), 1)
        self.assertEqual(self.remote_tags(), [])

    def assert_reopen_tried_again(self, fails: str) -> None:
        # Whether the reopen failed launching a team or before launching anything, the exit
        # cleanup runs it once more: a team it never launched is retried (one already running is
        # only checked, never launched again: internal/lightning L26). It claims nothing per team.
        self.installed(OLDER)
        res = self.run_step("install", STUB_RUNNING="1", STUB_REOPEN_FAILS=fails)
        out = res.stdout + res.stderr
        self.assertNotEqual(res.returncode, 0, out)
        self.assertEqual(len(self.events_matching("teamchat-lightning reopen")), 2, out)
        self.assertIn("running the reopen again", out)
        self.assertNotIn("a second time", out)
        self.assertFalse((self.work / "closed-lightning-teams.tsv").exists())
        self.assertEqual(self.remote_tags(), [])

    def test_a_reopen_whose_launch_failed_is_tried_again_on_the_way_out(self) -> None:
        self.assert_reopen_tried_again("launch")

    def test_a_reopen_that_launched_nothing_is_tried_again_on_the_way_out(
        self,
    ) -> None:
        self.assert_reopen_tried_again("build")

    def test_a_failed_install_tags_and_prunes_nothing(self) -> None:
        self.installed(OLDER)
        res = self.run_step("install", STUB_INSTALL_RC="1")
        self.assertNotEqual(res.returncode, 0)
        self.assertNotIn("AFTER THE LEGS", res.stdout)
        self.assertEqual(self.events_matching("flatpak build-update-repo"), [])
        self.assertEqual(self.remote_tags(), [])
        self.assertEqual(self.ledger_lines(), [])
        self.assertIn(OLDER, (self.deploy / "files/manifest.json").read_text())

    def test_the_build_installed_before_the_first_cycle_is_kept(self) -> None:
        # The install made before this cycle existed: in the repository, not in the ledger.
        previous = "ab" + "c" * 62
        (self.flatpak_repo / "objects/ab").mkdir(parents=True)
        (self.flatpak_repo / f"objects/ab/{previous[2:]}.commit").touch()
        (self.flatpak_repo / "chain").write_text(f"{previous} {self.upstream_tip}\n")
        git(
            "tag",
            "running/20261203",
            self.upstream_tip,
            cwd=self.clone,
            env=self.git_env,
        )
        git(
            "push",
            "-q",
            str(self.lts),
            "refs/tags/running/20261203",
            cwd=self.clone,
            env=self.git_env,
        )
        self.installed(self.upstream_tip)
        (self.deploy / "commit").write_text(previous + "\n")
        res = self.run_step("install")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        kept = self.ledger_lines()
        self.assertEqual(len(kept), 2)
        self.assertEqual(kept[0][1:], [self.upstream_tip, previous, "running/20261203"])
        self.assertEqual(kept[1][1], self.lts_tip)
        self.assertEqual(len(self.remote_tags()), 1)

    def test_the_last_three_installs_are_kept_and_each_tagged(self) -> None:
        commits = []
        for _ in range(4):
            self.installed(OLDER)
            res = self.run_step("install")
            self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
            commits.append((self.deploy / "commit").read_text().strip())
        day = time.strftime("%Y%m%d")
        self.assertEqual(
            sorted(self.remote_tags()), [f"installed/{day}-{n}" for n in (1, 2, 3, 4)]
        )
        kept = self.ledger_lines()
        self.assertEqual([line[2] for line in kept], commits[1:])
        self.assertEqual(
            [line[3] for line in kept], [f"installed/{day}-{n}" for n in (2, 3, 4)]
        )
        gone = commits[0]
        self.assertFalse(
            (self.flatpak_repo / f"objects/{gone[:2]}/{gone[2:]}.commit").exists()
        )

    def test_installed_and_untagged_is_tagged_once(self) -> None:
        self.installed(OLDER)
        res = self.run_step("install", STUB_LTS_URL=str(self.lts))
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        git(
            "push",
            "-q",
            "--delete",
            str(self.lts),
            self.remote_tags()[0],
            cwd=self.clone,
            env=self.git_env,
        )
        self.ledger.unlink()
        for _ in range(2):
            res = self.run_step("install")
            self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
            self.assertIn("is the installed lts-local", res.stdout)
        self.assertEqual(len(self.events_matching("flatpak install")), 1)
        self.assertEqual(len(self.remote_tags()), 1)
        self.assertEqual(len(self.ledger_lines()), 1)

    # Rollback

    def test_rollback_lists_the_kept_builds_and_installs_the_one_chosen(self) -> None:
        for _ in range(2):
            self.installed(OLDER)
            res = self.run_step("install")
            self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        first, second = self.ledger_lines()
        res = self.run_step("list")
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertIn(first[3], res.stdout)
        self.assertIn(second[3], res.stdout)
        self.assertIn(self.lts_tip[:12], res.stdout)
        self.assertRegex(res.stdout, re.escape(second[3]) + r".*installed now")
        res = self.run_step("rollback", STUB_CHOICE=first[3])
        self.assertEqual(res.returncode, 0, res.stdout + res.stderr)
        self.assertEqual((self.deploy / "commit").read_text().strip(), first[2])
        updates = self.events_matching("flatpak update")
        self.assertEqual(
            updates,
            [
                f"flatpak update --user --noninteractive --commit={first[2]} "
                f"{APP_ID}//lts-local"
            ],
        )
        self.assertTrue(list((self.home / "lightning-data-backups").iterdir()))

    def test_rollback_refuses_a_build_that_is_not_kept(self) -> None:
        self.installed(OLDER)
        self.run_step("install")
        res = self.run_step("rollback", STUB_CHOICE="installed/19990101-1")
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("installed/19990101-1", res.stdout + res.stderr)
        self.assertEqual(self.events_matching("flatpak update"), [])

    def test_rollback_refuses_while_lightning_runs(self) -> None:
        self.installed(OLDER)
        self.run_step("install")
        tag = self.ledger_lines()[0][3]
        res = self.run_step("rollback", STUB_CHOICE=tag, STUB_RUNNING="1")
        self.assertNotEqual(res.returncode, 0)
        self.assertIn("quit Lightning", res.stdout + res.stderr)
        self.assertEqual(self.events_matching("flatpak update"), [])


if __name__ == "__main__":
    unittest.main()
