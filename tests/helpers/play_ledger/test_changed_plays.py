"""Tests for helpers.play_ledger.changed_plays — which plays `run.bash --changed` runs.

A play run here is to run again when any of its inputs (its own file, and everything it
deploys from the checkout) changed between the commit it last ran from and the working
tree, or when its last run did not succeed. Every other answer is a named line, never a
silent omission, and a question that cannot be answered prints nothing and exits 2.
"""

from __future__ import annotations

import contextlib
import io
import os
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "..", ".."))

from helpers.play_ledger import changed_plays, group_vars, ledger, store
from helpers.self_update import affected_plays
from helpers.self_update.affected_plays import Inputs
from tests.helpers.git_pair import GitPair

COMMIT_A = "a" * 40
COMMIT_B = "b" * 40
SHA = "1" * 64
STAMP = "2026-09-25T09:00:00Z"

YOLO = "playbooks/imports/play-claude-yolo.yml"
GIT = "playbooks/imports/play-git-configure-and-tools.yml"
BASIC = "playbooks/imports/play-basic-configs.yml"
OPT_B = "playbooks/imports/optional/common/play-b-optional.yml"
OPT_A = "playbooks/imports/optional/common/play-a-optional.yml"
SCRATCH = "untracked/scratch/probe.yml"
DEV = "playbooks/dev/play-repo-tool.yml"
FREEZE = "playbooks/imports/optional/common/play-podfreeze.yml"
#: Plays with no ledger record on the stubbed host (issue #323).
DARKROOM = "playbooks/imports/optional/common/play-darkroom.yml"
VENDOR_GPU = "playbooks/imports/optional/hardware-specific/play-vendor-gpu.yml"
TEMPLATED = "playbooks/imports/optional/common/play-templated.yml"
#: A play that only installs packages: no dest at all.
PACKAGES_ONLY = "playbooks/imports/optional/common/play-packages-only.yml"
#: A play that installs a driver's packages and deploys a file (play-nvidia's shape, issue #711).
DRIVER = "playbooks/imports/optional/hardware-specific/play-driver.yml"
#: Two plays that both deploy /opt/shared-tool/run.
SHARED_A = "playbooks/imports/optional/common/play-shared-a.yml"
SHARED_B = "playbooks/imports/optional/common/play-shared-b.yml"

OLD = "playbooks/imports/play-claude-code.yml"

GROUP_VARS = "environment/localhost/group_vars/desktop.yml"

#: The order playbook-main.yml imports the core plays in, for the stubbed cases.
MAIN_ORDER = [BASIC, GIT, YOLO]


def _retired_history(root: str, commit: str, play: str) -> bool:
    """OLD was in the tree at COMMIT_A and removed by COMMIT_B; every other play is always there."""
    if play == OLD:
        return commit == COMMIT_A
    return play in INPUTS


def _seed(base: str, runs: list[tuple[str, str, str]], *, dirty: frozenset[str] = frozenset(),
          dirty_paths: dict[str, list[str]] | None = None, truncated: frozenset[str] = frozenset(),
          legacy: frozenset[str] = frozenset()) -> None:
    """runs: (play, commit, outcome). A play named in `dirty` ran with its own file uncommitted;
    `dirty_paths` gives a play's run the paths that were uncommitted instead. A play in
    `truncated` ran with more uncommitted paths than were kept; one in `legacy` has a record
    from before the paths were kept: `dirty: true` and nothing else."""
    store.ensure_ledger(base, commit=COMMIT_A, at=STAMP)
    named = {play: [play] for play in dirty} | (dirty_paths or {})
    for play, commit, outcome in runs:
        paths = named.get(play, [])
        record = ledger.build_record(
            play=play, name=play, commit=commit, dirty=bool(paths) or play in truncated,
            dirty_paths=paths, dirty_paths_truncated=play in truncated, play_sha256=SHA,
            outcome=outcome, changed=0, started=STAMP, finished=STAMP,
        )
        if play in legacy:
            record = {key: value for key, value in record.items()
                      if key not in ("dirty_paths", "dirty_paths_truncated")} | {"dirty": True}
        store.append_record(base, record)


INPUTS = {
    YOLO: Inputs(exact={YOLO, "files/home/.config/systemd/user/ccy-sessions-restore.service"},
                 prefixes={"files/var/local/claude-yolo/"}),
    GIT: Inputs(exact={GIT}, unresolved=[f"{GIT}:12: {{{{ root_dir }}}}/vars/git-signing.yml"]),
    BASIC: Inputs(exact={BASIC}),
    OPT_A: Inputs(exact={OPT_A}),
    OPT_B: Inputs(exact={OPT_B}),
    FREEZE: Inputs(exact={FREEZE}, go_packages={"src-go/internal/ui", "src-go/cmd/podfreeze"},
                   go_builders={"src-go/internal/ui": {"podfreeze"}, "src-go/cmd/podfreeze": {"podfreeze"}}),
    DARKROOM: Inputs(exact={DARKROOM}, dests=["/var/lib/{{ user_login }}/bin/darkroom-tidy",
                                             "/etc/darkroom.conf"]),
    VENDOR_GPU: Inputs(exact={VENDOR_GPU}, dests=["/etc/modprobe.d/vendor-gpu.conf"]),
    TEMPLATED: Inputs(exact={TEMPLATED}, dests=["{{ user_bin_dir }}/templated-tool",
                                               "/var/lib/{{ user_login }}/{{ item }}"]),
    PACKAGES_ONLY: Inputs(exact={PACKAGES_ONLY}),
    DRIVER: Inputs(exact={DRIVER}, dests=["/etc/modprobe.d/driver.conf"]),
    SHARED_A: Inputs(exact={SHARED_A}, dests=["/opt/shared-tool/run"]),
    SHARED_B: Inputs(exact={SHARED_B}, dests=["/opt/shared-tool/run", "/etc/shared-b.conf"]),
}

#: The login the stubbed cases run as, and the paths "deployed" on their stubbed host.
LOGIN = "alice"
TIDY = "/var/lib/alice/bin/darkroom-tidy"


def _isolated_git_env() -> dict[str, str]:
    """The environment helpers/CLAUDE.md requires of a test that runs git."""
    env = {key: value for key, value in os.environ.items()
           if key not in ("GIT_CONFIG_COUNT", "GIT_CONFIG_PARAMETERS")}
    env["GIT_CONFIG_GLOBAL"] = os.devnull
    env["GIT_CONFIG_NOSYSTEM"] = "1"
    return env


def _git(root: str, *args: str) -> str:
    return subprocess.run(["git", "-C", root, *args], check=True, capture_output=True,
                          text=True, env=_isolated_git_env()).stdout


def _init_repo(root: str) -> None:
    _git(root, "init", "-q")
    _git(root, "config", "user.email", "test@example.com")
    _git(root, "config", "user.name", "test")
    _git(root, "config", "commit.gpgsign", "false")


def _write(root: str, path: str, text: str) -> None:
    full = os.path.join(root, path)
    os.makedirs(os.path.dirname(full), exist_ok=True)
    with open(full, "w", encoding="utf-8") as handle:
        handle.write(text)


class _Case(unittest.TestCase):
    def _run(self, base: str, *, changed: dict[str, list[str]], present=None, tracked=None,
             diff_error: Exception | None = None, main_order: list[str] | None = None,
             tracked_at=None, retired: dict[str, str] | None = None, list_all: bool = False,
             candidates: list[str] | None = None, deployed: set[str] | None = None,
             packages: dict[str, str] | None = None, order_at: dict[str, list[str]] | None = None,
             order_at_error: Exception | None = None):
        """changed: commit -> paths changed from it to the working tree. `candidates` are
        the host plays the checkout has (none by default), `deployed` the host paths that
        exist, as seen by the login LOGIN, and `packages` what rpm says of a deployed path
        (no package owns one it does not name). `order_at` is the plays playbook-main.yml
        imported at a commit; a commit it does not name imported what it imports now."""
        present = set(INPUTS) if present is None else present
        tracked = set(INPUTS) if tracked is None else tracked
        order = MAIN_ORDER if main_order is None else main_order
        tracked_at = tracked_at or (lambda root, commit, play: play in tracked)
        retired_map = {} if retired is None else retired
        self.diffs: list[str] = []

        def changed_since(root: str, commit: str) -> list[str]:
            self.diffs.append(commit)
            if diff_error is not None:
                raise diff_error
            return changed.get(commit, [])

        def main_order_at(root: str, commit: str) -> list[str]:
            if order_at_error is not None:
                raise order_at_error
            return (order_at or {}).get(commit, order)

        out, err = io.StringIO(), io.StringIO()
        code = changed_plays.run(
            base=base, repo_root="/repo", stdout=out, stderr=err,
            changed_since=changed_since, main_order_at=main_order_at,
            exists_now=lambda root, play: play in present,
            tracked_at=tracked_at,
            inputs_of=lambda root, play: INPUTS[play],
            main_order=lambda root: order,
            retired_plays=lambda root: retired_map,
            candidates=lambda root: list(candidates or []),
            exists=lambda path: path in (deployed or set()),
            package_state=lambda path: (packages or {}).get(path, changed_plays.PACKAGE_UNOWNED),
            login=lambda: LOGIN,
            list_all=list_all,
        )
        return code, out.getvalue(), err.getvalue()


class TestWhatRuns(_Case):
    def test_a_play_whose_own_file_changed_runs(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(BASIC, COMMIT_A, "ok")])
            code, out, _ = self._run(base, changed={COMMIT_A: [BASIC]})
            self.assertEqual(code, changed_plays.EXIT_OK)
            self.assertEqual(out, f"RUN {BASIC}\n")

    def test_a_play_whose_deployed_file_changed_runs(self) -> None:
        """The case the ledger alone misses: the play's own file is untouched."""
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(YOLO, COMMIT_A, "ok")])
            code, out, _ = self._run(base, changed={COMMIT_A: ["files/home/.config/systemd/user/ccy-sessions-restore.service"]})
            self.assertEqual(out, f"RUN {YOLO}\n")

    def test_a_change_under_a_deployed_directory_runs_the_play(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(YOLO, COMMIT_A, "ok")])
            _, out, _ = self._run(base, changed={COMMIT_A: ["files/var/local/claude-yolo/lib/common.bash"]})
            self.assertEqual(out, f"RUN {YOLO}\n")

    def test_an_unrelated_change_runs_nothing(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(YOLO, COMMIT_A, "ok"), (BASIC, COMMIT_A, "ok")])
            code, out, _ = self._run(base, changed={COMMIT_A: ["docs/ccy.md"]})
            self.assertEqual(code, changed_plays.EXIT_OK)
            self.assertEqual(out, "")

    def test_a_last_run_that_did_not_succeed_runs_again_unchanged(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(BASIC, COMMIT_A, "failed"), (YOLO, COMMIT_A, "unreachable")])
            _, out, _ = self._run(base, changed={})
            self.assertEqual(out, f"RUN {BASIC}\nRUN {YOLO}\n")

    def test_each_play_is_judged_from_its_own_last_commit(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(YOLO, COMMIT_A, "ok"), (BASIC, COMMIT_B, "ok")])
            _, out, _ = self._run(base, changed={COMMIT_A: [BASIC], COMMIT_B: []})
            self.assertEqual(out, "")

    def test_one_diff_per_distinct_commit(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(YOLO, COMMIT_A, "ok"), (BASIC, COMMIT_A, "ok"), (GIT, COMMIT_B, "ok")])
            self._run(base, changed={})
            self.assertEqual(sorted(self.diffs), [COMMIT_A, COMMIT_B])

    def test_plays_are_listed_in_the_order_the_main_playbook_runs_them(self) -> None:
        """Not by name: play-ZZ-repo-cleanup must come after the plays that add COPRs."""
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(BASIC, COMMIT_A, "ok"), (YOLO, COMMIT_A, "ok")])
            _, out, _ = self._run(base, changed={COMMIT_A: [YOLO, BASIC]}, main_order=[YOLO, BASIC])
            self.assertEqual(out, f"RUN {YOLO}\nRUN {BASIC}\n")

    def test_plays_outside_the_main_playbook_come_after_it_by_path(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(OPT_B, COMMIT_A, "ok"), (OPT_A, COMMIT_A, "ok"), (YOLO, COMMIT_A, "ok")])
            _, out, _ = self._run(base, changed={COMMIT_A: [OPT_B, OPT_A, YOLO]})
            self.assertEqual(out, f"RUN {YOLO}\nRUN {OPT_A}\nRUN {OPT_B}\n")

    def test_a_run_from_a_dirty_checkout_runs_again(self) -> None:
        """What it deployed may be an edit since reverted, which no diff can show."""
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(YOLO, COMMIT_A, "ok"), (BASIC, COMMIT_A, "ok")], dirty=frozenset({YOLO}))
            _, out, _ = self._run(base, changed={})
            self.assertEqual(out, f"RUN {YOLO}\n")

    def test_an_uncommitted_file_no_play_reads_stales_nothing(self) -> None:
        """The defect of 2026-10-31: one stray file under CLAUDE/Plan/ staled every play."""
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(YOLO, COMMIT_A, "ok"), (BASIC, COMMIT_A, "ok")],
                  dirty_paths={YOLO: ["CLAUDE/Plan/stray"], BASIC: ["CLAUDE/Plan/stray"]})
            code, out, _ = self._run(base, changed={})
            self.assertEqual((code, out), (changed_plays.EXIT_OK, ""))

    def test_an_uncommitted_input_stales_only_the_play_that_reads_it(self) -> None:
        deployed = "files/var/local/claude-yolo/lib/x.bash"
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(YOLO, COMMIT_A, "ok"), (BASIC, COMMIT_A, "ok")],
                  dirty_paths={YOLO: ["CLAUDE/Plan/stray", deployed], BASIC: ["CLAUDE/Plan/stray", deployed]})
            _, out, err = self._run(base, changed={})
            self.assertEqual(out, f"RUN {YOLO}\n")
            self.assertIn(f"changed-plays: {YOLO}: it last ran with uncommitted changes to its inputs: "
                          f"{deployed}\n", err)
            self.assertNotIn("CLAUDE/Plan/stray", err)

    def test_an_uncommitted_group_vars_file_stales_every_play(self) -> None:
        """Every play loads it, and which variable the edit touched is not recorded."""
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(YOLO, COMMIT_A, "ok"), (BASIC, COMMIT_A, "ok")],
                  dirty_paths={YOLO: [GROUP_VARS], BASIC: [GROUP_VARS]})
            _, out, _ = self._run(base, changed={})
            self.assertEqual(out, f"RUN {BASIC}\nRUN {YOLO}\n")

    def test_a_record_that_cannot_name_every_dirty_path_stales_the_play(self) -> None:
        """A record from before the paths were kept, or a cut list: today's meaning, stale."""
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(YOLO, COMMIT_A, "ok"), (BASIC, COMMIT_A, "ok")],
                  dirty_paths={YOLO: ["CLAUDE/Plan/stray"]}, truncated=frozenset({YOLO}),
                  legacy=frozenset({BASIC}))
            _, out, err = self._run(base, changed={})
            self.assertEqual(out, f"RUN {BASIC}\nRUN {YOLO}\n")
            for play in (BASIC, YOLO):
                self.assertIn(f"changed-plays: {play}: it last ran from a checkout with uncommitted "
                              "changes, and the ledger does not name them all\n", err)


class TestDroppedPlays(_Case):
    """A play playbook-main.yml imported when it last ran and no longer imports is not run,
    however stale or failed (issue 639); an optional play it never imported is."""

    def test_a_play_main_dropped_is_named_and_not_run_though_its_input_changed(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(YOLO, COMMIT_A, "ok"), (BASIC, COMMIT_A, "ok")])
            code, out, err = self._run(
                base, changed={COMMIT_A: [YOLO, BASIC]}, main_order=[BASIC, GIT],
                order_at={COMMIT_A: [BASIC, YOLO]})
            self.assertEqual(code, changed_plays.EXIT_OK)
            self.assertEqual(out, f"RUN {BASIC}\n")
            self.assertIn(f"changed-plays: {YOLO}: playbook-main.yml no longer imports it (it did "
                          f"when it last ran, at {COMMIT_A[:12]}), so it is not run\n", err)

    def test_a_dropped_play_whose_last_run_failed_is_not_run_either(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(YOLO, COMMIT_A, "failed")])
            _, out, err = self._run(base, changed={}, main_order=[BASIC], order_at={COMMIT_A: [YOLO]})
            self.assertEqual(out, "")
            self.assertIn(f"changed-plays: {YOLO}: playbook-main.yml no longer imports it", err)

    def test_an_optional_play_main_never_imported_still_runs(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(OPT_A, COMMIT_A, "ok")])
            _, out, _ = self._run(base, changed={COMMIT_A: [OPT_A]}, order_at={COMMIT_A: [BASIC]})
            self.assertEqual(out, f"RUN {OPT_A}\n")

    def test_a_play_main_still_imports_runs_as_before(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(YOLO, COMMIT_A, "ok")])
            _, out, _ = self._run(base, changed={COMMIT_A: [YOLO]}, order_at={COMMIT_A: [YOLO]})
            self.assertEqual(out, f"RUN {YOLO}\n")

    def test_a_dropped_play_is_named_but_not_offered_in_the_list_of_every_play(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(YOLO, COMMIT_A, "ok"), (BASIC, COMMIT_A, "ok")])
            _, out, err = self._run(
                base, changed={}, list_all=True, main_order=[BASIC],
                order_at={COMMIT_A: [BASIC, YOLO]})
            self.assertEqual(out, f"PLAY current {BASIC}\n")
            self.assertIn(f"changed-plays: {YOLO}: playbook-main.yml no longer imports it", err)

    def test_main_that_cannot_be_read_at_a_commit_gives_no_answer(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(YOLO, COMMIT_A, "ok")])
            code, out, err = self._run(base, changed={}, order_at_error=ValueError("no such commit"))
            self.assertEqual((code, out), (changed_plays.EXIT_NO_ANSWER, ""))
            self.assertIn("no such commit", err)


class TestMainOrderAt(unittest.TestCase):
    def test_main_order_at_reads_the_imports_of_that_commit_not_of_the_working_tree(self) -> None:
        with tempfile.TemporaryDirectory() as root:
            _init_repo(root)
            _write(root, changed_plays.MAIN_PLAYBOOK,
                   "- import_playbook: imports/play-one.yml\n- import_playbook: imports/play-two.yml\n")
            _git(root, "add", ".")
            _git(root, "commit", "-q", "-m", "first")
            first = _git(root, "rev-parse", "HEAD").strip()
            _write(root, changed_plays.MAIN_PLAYBOOK, "- import_playbook: imports/play-two.yml\n")
            with mock.patch.dict(os.environ, _isolated_git_env(), clear=True):
                self.assertEqual(changed_plays.main_order_at(root, first),
                                 ["playbooks/imports/play-one.yml", "playbooks/imports/play-two.yml"])

    def test_a_commit_with_no_main_playbook_imported_nothing(self) -> None:
        with tempfile.TemporaryDirectory() as root:
            _init_repo(root)
            _write(root, "a.txt", "x\n")
            _git(root, "add", ".")
            _git(root, "commit", "-q", "-m", "first")
            first = _git(root, "rev-parse", "HEAD").strip()
            with mock.patch.dict(os.environ, _isolated_git_env(), clear=True):
                self.assertEqual(changed_plays.main_order_at(root, first), [])

    def test_it_reads_its_own_root_and_refuses_a_directory_in_another_repository(self) -> None:
        with tempfile.TemporaryDirectory() as scratch:
            pair = GitPair(scratch, {changed_plays.MAIN_PLAYBOOK: "- import_playbook: imports/play-one.yml\n"})
            for variables in pair.environments():
                with self.subTest(variables=sorted(variables)), pair.named(variables):
                    self.assertEqual(changed_plays.main_order_at(pair.own, pair.commits[pair.own][0]),
                                     ["playbooks/imports/play-one.yml"])
                    with self.assertRaisesRegex(ValueError, "not the top of one"):
                        changed_plays.main_order_at(pair.copy, pair.commits[pair.copy][0])


def _append_run(base: str, play: str, *, outcome: str, finished: str,
                narrowed: dict | None = None) -> None:
    store.append_record(base, ledger.build_record(
        play=play, name=play, commit=COMMIT_A, dirty=False, play_sha256=SHA, outcome=outcome,
        changed=0, started=finished, finished=finished, narrowed=narrowed,
    ))


class TestNarrowedRuns(_Case):
    """Issue #278: a tagged run that failed made the whole play due for ever, on a host
    where the full play cannot pass either. Only a full run decides a play."""

    def test_a_failed_narrowed_run_after_a_good_full_run_runs_nothing_and_says_so(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            store.ensure_ledger(base, commit=COMMIT_A, at=STAMP)
            _append_run(base, BASIC, outcome="ok", finished="2026-09-25T09:00:00Z")
            _append_run(base, BASIC, outcome="failed", finished="2026-09-26T09:00:00Z",
                        narrowed={"tags": ["member"]})
            code, out, err = self._run(base, changed={})
            self.assertEqual((code, out), (changed_plays.EXIT_OK, ""))
            self.assertIn(f"changed-plays: {BASIC}: its last run here, narrowed by --tags member, "
                          "did not succeed; only a full run decides the play, so it is not run "
                          "for that\n", err)

    def test_a_play_only_ever_run_narrowed_is_not_judged(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            store.ensure_ledger(base, commit=COMMIT_A, at=STAMP)
            _append_run(base, BASIC, outcome="failed", finished=STAMP, narrowed={"limit": "h"})
            _, out, _ = self._run(base, changed={COMMIT_A: [BASIC]})
            self.assertEqual(out, "")

    def test_a_good_narrowed_run_does_not_clear_a_failed_full_run(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            store.ensure_ledger(base, commit=COMMIT_A, at=STAMP)
            _append_run(base, BASIC, outcome="failed", finished="2026-09-25T09:00:00Z")
            _append_run(base, BASIC, outcome="ok", finished="2026-09-26T09:00:00Z",
                        narrowed={"tags": ["member"]})
            _, out, _ = self._run(base, changed={})
            self.assertEqual(out, f"RUN {BASIC}\n")

    def test_a_failed_play_names_how_to_clear_it_where_it_does_not_apply(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(BASIC, COMMIT_A, "failed")])
            _, _, err = self._run(base, changed={})
            self.assertIn(f"changed-plays: {BASIC}: its last full run here did not succeed; if "
                          "it cannot apply on this host, clear it with: cd /repo && python3 -m "
                          f"helpers.play_ledger.check_freshness --forget-play {BASIC}\n", err)

    def test_a_forgotten_play_is_not_run(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(BASIC, COMMIT_A, "failed")])
            store.append_record(base, ledger.forget_record(play=BASIC, at="2026-09-26T09:00:00Z"))
            _, out, _ = self._run(base, changed={})
            self.assertEqual(out, "")


class TestNoLedgerRecord(_Case):
    """Issue #323: a host play with no ledger record here is never dropped without a word.

    Its files deployed here (a run from before the ledger, or not through run.bash) make it
    run; with nothing of it found, it is named UNSEEN and not run, because running every
    play this host never chose would install what the owner never asked for.
    """

    def test_a_play_with_no_record_whose_files_are_deployed_runs_and_says_why(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(BASIC, COMMIT_A, "ok")])
            code, out, err = self._run(base, changed={}, candidates=[BASIC, DARKROOM], deployed={TIDY})
            self.assertEqual((code, out), (changed_plays.EXIT_OK, f"RUN {DARKROOM}\n"))
            self.assertEqual(err, f"changed-plays: {DARKROOM}: no run of it is recorded here; "
                                  f"files it deploys show it ran: {TIDY}\n")

    def test_every_deployed_file_found_is_named(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [])
            _, _, err = self._run(base, changed={}, candidates=[DARKROOM],
                                  deployed={TIDY, "/etc/darkroom.conf"})
            self.assertIn(f"files it deploys show it ran: {TIDY}, /etc/darkroom.conf\n", err)

    def test_a_play_with_no_record_and_nothing_deployed_is_named_unseen_and_not_run(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(BASIC, COMMIT_A, "ok")])
            code, out, _ = self._run(base, changed={}, candidates=[BASIC, VENDOR_GPU], deployed={TIDY})
            self.assertEqual((code, out), (changed_plays.EXIT_OK, f"UNSEEN {VENDOR_GPU}\n"))

    def test_the_rerun_list_gives_each_its_own_state(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(BASIC, COMMIT_A, "ok")])
            _, out, _ = self._run(base, changed={}, candidates=[BASIC, DARKROOM, VENDOR_GPU],
                                  deployed={TIDY}, list_all=True)
            self.assertEqual(out, f"PLAY current {BASIC}\nPLAY unrecorded {DARKROOM}\n"
                                  f"PLAY unseen {VENDOR_GPU}\n")

    def test_a_play_whose_dests_are_all_templated_past_the_login_is_unjudged(self) -> None:
        """It names no file that can be looked for, so whether it ran here cannot be told."""
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [])
            _, out, _ = self._run(base, changed={}, candidates=[TEMPLATED],
                                  deployed={"{{ user_bin_dir }}/templated-tool", "/var/lib/alice/{{ item }}"})
            self.assertEqual(out, f"UNJUDGED {TEMPLATED}\n")

    def test_a_play_that_only_installs_packages_is_unjudged_not_unseen(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [])
            code, out, _ = self._run(base, changed={}, candidates=[PACKAGES_ONLY, VENDOR_GPU])
            self.assertEqual((code, out), (changed_plays.EXIT_OK,
                                           f"UNSEEN {VENDOR_GPU}\nUNJUDGED {PACKAGES_ONLY}\n"))
            _, out, _ = self._run(base, changed={}, candidates=[PACKAGES_ONLY, VENDOR_GPU], list_all=True)
            self.assertEqual(out, f"PLAY unseen {VENDOR_GPU}\nPLAY unjudged {PACKAGES_ONLY}\n")


class TestNoEvidenceIsNotAbsence(_Case):
    """Issue #711: a play that installs packages and deploys files, on a host where only its
    packages are present (it ran before the ledger, or they came another way). The check
    looks at ledger records and deployed files only, so it has no evidence either way, and
    what it prints says that and never that the play did not run."""

    #: The driver's packages are installed on this host; the check does not look at them.
    PACKAGES_PRESENT = {"/usr/lib/modules/extra/driver.ko": changed_plays.PACKAGE_PRISTINE}

    def _out(self, *, list_all: bool) -> str:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [])
            code, out, _ = self._run(base, changed={}, candidates=[DRIVER], deployed=set(),
                                     packages=self.PACKAGES_PRESENT, list_all=list_all)
            self.assertEqual(code, changed_plays.EXIT_OK)
            return out

    def test_the_marker_names_the_missing_evidence_not_a_run_that_never_was(self) -> None:
        self.assertEqual(self._out(list_all=False), f"UNSEEN {DRIVER}\n")

    def test_the_rerun_list_label_names_the_missing_evidence(self) -> None:
        self.assertEqual(self._out(list_all=True), f"PLAY unseen {DRIVER}\n")
        self.assertEqual(changed_plays.STATE_UNSEEN, "unseen")
        self.assertFalse(hasattr(changed_plays, "STATE_NEVER"))

    def test_the_help_says_no_evidence_either_way_and_never_not_run(self) -> None:
        legend = next(line for line in (changed_plays.__doc__ or "").splitlines()
                      if line.strip().startswith("UNSEEN <play>"))
        self.assertIn("no evidence either way", legend)
        self.assertNotIn("NEVER <play>", changed_plays.__doc__ or "")
        self.assertNotIn("PLAY never", changed_plays.__doc__ or "")

    def test_the_judgement_names_the_play_unseen(self) -> None:
        judgement = changed_plays.judge(
            {}, repo_root="/repo", candidates=lambda root: [DRIVER],
            inputs_of=lambda root, play: INPUTS[play], main_order=lambda root: [],
            exists=lambda path: False,
            package_state=lambda path: self.PACKAGES_PRESENT.get(path, changed_plays.PACKAGE_UNOWNED),
            login=lambda: LOGIN)
        self.assertEqual(judgement.unseen, (DRIVER,))


class TestPackageOwnedDests(_Case):
    """A deployed file an RPM owns shows a run only when its content differs from the
    package's own; a pristine one is there because the package is (play-ftp-camera's
    /etc/vsftpd/vsftpd.conf belongs to vsftpd)."""

    CONF = "/etc/modprobe.d/vendor-gpu.conf"

    def _out(self, state: str) -> str:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [])
            _, out, _ = self._run(base, changed={}, candidates=[VENDOR_GPU], deployed={self.CONF},
                                  packages={self.CONF: state})
            return out

    def test_a_pristine_package_file_is_no_evidence(self) -> None:
        self.assertEqual(self._out(changed_plays.PACKAGE_PRISTINE), f"UNSEEN {VENDOR_GPU}\n")

    def test_a_package_file_whose_digest_changed_is_evidence(self) -> None:
        self.assertEqual(self._out(changed_plays.PACKAGE_MODIFIED), f"RUN {VENDOR_GPU}\n")

    def test_a_file_rpm_cannot_answer_for_is_no_evidence(self) -> None:
        self.assertEqual(self._out(changed_plays.PACKAGE_UNKNOWN), f"UNSEEN {VENDOR_GPU}\n")

    def test_a_file_no_package_owns_is_evidence(self) -> None:
        self.assertEqual(self._out(changed_plays.PACKAGE_UNOWNED), f"RUN {VENDOR_GPU}\n")


class TestSharedDests(_Case):
    """A file two candidate plays both deploy cannot say which of them put it there."""

    SHARED = "/opt/shared-tool/run"

    def test_a_shared_file_is_no_evidence_for_the_unrecorded_play(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(SHARED_A, COMMIT_A, "ok")])
            _, out, _ = self._run(base, changed={}, candidates=[SHARED_A, SHARED_B], deployed={self.SHARED})
            self.assertEqual(out, f"UNSEEN {SHARED_B}\n")

    def test_a_shared_file_is_no_evidence_when_neither_is_recorded(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [])
            _, out, _ = self._run(base, changed={}, candidates=[SHARED_A, SHARED_B], deployed={self.SHARED})
            self.assertEqual(out, f"UNSEEN {SHARED_A}\nUNSEEN {SHARED_B}\n")

    def test_a_file_of_its_own_still_counts_and_only_it_is_named(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [])
            _, out, err = self._run(base, changed={}, candidates=[SHARED_A, SHARED_B],
                                    deployed={self.SHARED, "/etc/shared-b.conf"})
            self.assertEqual(out, f"RUN {SHARED_B}\nUNSEEN {SHARED_A}\n")
            self.assertIn("show it ran: /etc/shared-b.conf\n", err)


class _Rpm:
    """A stand-in rpm: argv -> (returncode, stdout, stderr), or an OSError to raise."""

    def __init__(self, answers: dict[str, tuple[int, str, str] | OSError]) -> None:
        self.answers = answers
        self.calls: list[list[str]] = []

    def __call__(self, args: list[str]) -> subprocess.CompletedProcess:
        self.calls.append(args)
        answer = self.answers[args[0]]
        if isinstance(answer, OSError):
            raise answer
        code, out, err = answer
        return subprocess.CompletedProcess(["rpm", *args], code, out, err)


class TestPackageState(unittest.TestCase):
    """What `rpm -qf` and `rpm -Vf` say of one deployed path, read strictly."""

    PATH = "/etc/vsftpd/vsftpd.conf"
    OWNED = (0, "vsftpd-3.0.5-1.fc44.x86_64\n", "")

    def _state(self, **answers) -> str:
        rpm = _Rpm({"-qf": answers.get("qf", self.OWNED), "-Vf": answers.get("vf", (0, "", ""))})
        self.rpm = rpm
        return changed_plays.package_state(self.PATH, rpm=rpm)

    def test_a_file_no_package_owns(self) -> None:
        self.assertEqual(self._state(qf=(1, f"file {self.PATH} is not owned by any package\n", "")),
                         changed_plays.PACKAGE_UNOWNED)
        self.assertEqual([call[0] for call in self.rpm.calls], ["-qf"])

    def test_a_package_file_that_verifies_clean_is_pristine(self) -> None:
        self.assertEqual(self._state(), changed_plays.PACKAGE_PRISTINE)
        self.assertEqual(self.rpm.calls, [["-qf", self.PATH], ["-Vf", "--nodeps", "--noscripts", self.PATH]])

    def test_other_files_of_the_package_differing_leave_it_pristine(self) -> None:
        self.assertEqual(self._state(vf=(1, "S.5....T.  c /etc/vsftpd/ftpusers\n", "")),
                         changed_plays.PACKAGE_PRISTINE)

    def test_a_changed_digest_is_modified(self) -> None:
        self.assertEqual(self._state(vf=(1, f"S.5....T.  c {self.PATH}\n", "")), changed_plays.PACKAGE_MODIFIED)
        self.assertEqual(self._state(vf=(1, f"..5......    {self.PATH}\n", "")), changed_plays.PACKAGE_MODIFIED)

    def test_only_the_digest_flag_counts(self) -> None:
        self.assertEqual(self._state(vf=(1, f"S.?....T.  c {self.PATH}\n", "")), changed_plays.PACKAGE_UNKNOWN)
        self.assertEqual(self._state(vf=(1, f".M.......  c {self.PATH}\n", "")), changed_plays.PACKAGE_PRISTINE)

    def test_rpm_that_cannot_run_or_answers_oddly_is_unknown(self) -> None:
        for answers in ({"qf": FileNotFoundError("rpm")},
                        {"qf": (1, "", "error: cannot open Packages database\n")},
                        {"qf": (0, "", "")},
                        {"vf": FileNotFoundError("rpm")},
                        {"vf": (1, "", "error: rpmdb open failed\n")},
                        {"vf": (2, "", "")}):
            with self.subTest(answers=answers):
                self.assertEqual(self._state(**answers), changed_plays.PACKAGE_UNKNOWN)

    def test_the_real_runner_asks_rpm_in_the_c_locale_and_checks_nothing_itself(self) -> None:
        with mock.patch.object(changed_plays.subprocess, "run") as run:
            changed_plays._run_rpm(["-qf", self.PATH])
        args, kwargs = run.call_args
        self.assertEqual(args[0], ["rpm", "-qf", self.PATH])
        self.assertEqual((kwargs["check"], kwargs["env"]["LC_ALL"]), (False, "C"))


class TestRecordedPlaysAreNotUnrecorded(_Case):
    """Any record at all, a forgotten or a narrowed one too, keeps a play out of #323's rules."""

    def test_a_recorded_plays_judgement_is_unchanged(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(BASIC, COMMIT_A, "ok"), (YOLO, COMMIT_A, "ok")])
            _, out, err = self._run(base, changed={COMMIT_A: [BASIC]}, candidates=[BASIC, YOLO],
                                    deployed={TIDY})
            self.assertEqual(out, f"RUN {BASIC}\n")
            self.assertEqual(err, f"changed-plays: {BASIC}: changed: {BASIC}\n")

    def test_a_forgotten_play_is_not_judged_as_never_recorded(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(DARKROOM, COMMIT_A, "failed")])
            store.append_record(base, ledger.forget_record(play=DARKROOM, at="2026-09-26T09:00:00Z"))
            _, out, _ = self._run(base, changed={}, candidates=[DARKROOM], deployed={TIDY})
            self.assertEqual(out, "")

    def test_a_play_only_ever_run_narrowed_is_not_judged_as_never_recorded(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [])
            _append_run(base, DARKROOM, outcome="ok", finished=STAMP, narrowed={"tags": ["x"]})
            _, out, _ = self._run(base, changed={}, candidates=[DARKROOM], deployed={TIDY})
            self.assertEqual(out, "")


class TestDeployedPath(unittest.TestCase):
    """Issue #323: which `dest:` values name a host path, as the login running the helper."""

    def test_a_literal_absolute_path_is_itself(self) -> None:
        self.assertEqual(changed_plays.deployed_path("/etc/darkroom.conf", LOGIN), "/etc/darkroom.conf")

    def test_the_user_login_is_filled_in(self) -> None:
        self.assertEqual(changed_plays.deployed_path("/var/lib/{{ user_login }}/bin/x", LOGIN),
                         "/var/lib/alice/bin/x")
        self.assertEqual(changed_plays.deployed_path("/var/lib/{{user_login}}/x", LOGIN), "/var/lib/alice/x")

    def test_any_other_template_is_no_evidence(self) -> None:
        for dest in ("{{ user_bin_dir }}/x", "/home/{{ user_login }}/{{ item }}",
                     "/home/{{ user_login | lower }}/x", "/etc/{% if a %}x{% endif %}"):
            self.assertIsNone(changed_plays.deployed_path(dest, LOGIN), dest)

    def test_a_relative_path_or_a_directory_is_no_evidence(self) -> None:
        for dest in ("x.conf", "~/.config/x", "/usr/local/bin/", ""):
            self.assertIsNone(changed_plays.deployed_path(dest, LOGIN), dest)


class TestReasons(_Case):
    """Plan 00192 Task 3.8: why each play runs, for a person, on stderr; stdout stays markers."""

    GO_CHANGE = ["src-go/internal/ui/ui.go", "src-go/internal/ui/list.go", "src-go/internal/ui/ui_test.go"]

    def test_the_judgement_names_the_changed_go_packages_and_their_commands(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(FREEZE, COMMIT_A, "ok")])
            judgement = changed_plays.judge(
                ledger.fold_latest(store.read_lines(base)), repo_root="/repo",
                changed_since=lambda root, commit: self.GO_CHANGE,
                exists_now=lambda root, play: True,
                inputs_of=lambda root, play: INPUTS[play],
                main_order=lambda root: MAIN_ORDER,
                main_order_at=lambda root, commit: MAIN_ORDER,
                candidates=lambda root: [],
            )
            self.assertEqual(judgement.states[FREEZE], changed_plays.STATE_STALE)
            self.assertEqual(judgement.changed_go[FREEZE], {"src-go/internal/ui": frozenset({"podfreeze"})})
            self.assertEqual(changed_plays.reasons(judgement, FREEZE),
                             ["changed Go packages: src-go/internal/ui (built into podfreeze)"])

    def test_each_play_run_is_given_its_reason_on_stderr(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(FREEZE, COMMIT_A, "ok"), (BASIC, COMMIT_A, "failed")])
            code, out, err = self._run(base, changed={COMMIT_A: self.GO_CHANGE})
            self.assertEqual(code, changed_plays.EXIT_OK)
            self.assertEqual(out, f"RUN {BASIC}\nRUN {FREEZE}\n")
            self.assertEqual(err, f"changed-plays: {BASIC}: its last full run here did not "
                                  "succeed; if it cannot apply on this host, clear it with: "
                                  f"{changed_plays.forget_command('/repo', BASIC)}\n"
                                  f"changed-plays: {FREEZE}: changed Go packages: src-go/internal/ui"
                                  " (built into podfreeze)\n")

    def test_the_rerun_list_gives_no_reasons(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(FREEZE, COMMIT_A, "ok")])
            _, _, err = self._run(base, changed={COMMIT_A: self.GO_CHANGE}, list_all=True)
            self.assertEqual(err, "")


class TestGroupVars(unittest.TestCase):
    """Plan 00192 Task 3.11: a change to the group_vars file reruns the plays reading what changed."""

    OLD_VARS = "---\naudience: developer\nprofile: desktop\nunread: 1\n"
    TEXTS = {BASIC: "when: audience == 'consumer'\n", YOLO: "state: \"{{ profile }}\"\n", GIT: "nothing\n"}

    def _judge(self, new_vars: str | None, *, changed: list[str] | None = None,
               old_vars: str | None = OLD_VARS, plays=(BASIC, GIT, YOLO)):
        self.read_at: list[str] = []

        def group_vars_at(root: str, commit: str) -> str | None:
            self.read_at.append(commit)
            return old_vars

        latest = {play: {"play": play, "commit": COMMIT_A, "outcome": "ok", "dirty": False} for play in plays}
        return changed_plays.judge(
            latest, repo_root="/repo",
            changed_since=lambda root, commit: [GROUP_VARS] if changed is None else changed,
            exists_now=lambda root, play: True,
            inputs_of=lambda root, play: INPUTS[play],
            main_order=lambda root: MAIN_ORDER,
            main_order_at=lambda root, commit: MAIN_ORDER,
            group_vars_at=group_vars_at,
            group_vars_now=lambda root: new_vars,
            play_text=lambda root, inputs: next(text for play, text in self.TEXTS.items() if INPUTS[play] is inputs),
            candidates=lambda root: [],
        )

    def _stale(self, judgement) -> list[str]:
        return [play for play in judgement.order if judgement.states[play] == changed_plays.STATE_STALE]

    def test_a_changed_variable_reruns_the_plays_reading_it_and_no_other(self) -> None:
        judgement = self._judge(self.OLD_VARS.replace("developer", "consumer"))
        self.assertEqual(self._stale(judgement), [BASIC])
        self.assertEqual(judgement.changed_vars, {BASIC: ["audience"]})

    def test_a_changed_variable_no_play_reads_reruns_none(self) -> None:
        judgement = self._judge(self.OLD_VARS.replace("unread: 1", "unread: 2"))
        self.assertEqual(self._stale(judgement), [])
        self.assertEqual(judgement.states[BASIC], changed_plays.STATE_CURRENT)

    def test_an_added_variable_reruns_the_plays_reading_it(self) -> None:
        judgement = self._judge("---\nunread: 1\n", old_vars="---\nunread: 1\n")
        self.assertEqual(self._stale(judgement), [])
        judgement = self._judge(self.OLD_VARS, old_vars="---\nunread: 1\n")
        self.assertEqual(self._stale(judgement), [BASIC, YOLO])

    def test_a_removed_variable_reruns_the_plays_reading_it(self) -> None:
        judgement = self._judge(self.OLD_VARS.replace("profile: desktop\n", ""))
        self.assertEqual(self._stale(judgement), [YOLO])
        self.assertEqual(changed_plays.reasons(judgement, YOLO),
                         [f"changed variables of {GROUP_VARS}: profile"])

    def test_the_file_is_read_once_a_commit_and_only_when_it_changed(self) -> None:
        self._judge(self.OLD_VARS.replace("developer", "consumer"))
        self.assertEqual(self.read_at, [COMMIT_A])
        self._judge(self.OLD_VARS, changed=[BASIC])
        self.assertEqual(self.read_at, [])

    def test_a_play_stale_for_a_path_also_names_the_variables(self) -> None:
        judgement = self._judge(self.OLD_VARS.replace("developer", "consumer"), changed=[GROUP_VARS, BASIC])
        self.assertEqual(changed_plays.reasons(judgement, BASIC),
                         [f"changed: {BASIC}", f"changed variables of {GROUP_VARS}: audience"])

    def test_a_file_it_cannot_read_answers_nothing(self) -> None:
        with self.assertRaises(changed_plays.NoAnswer) as caught:
            self._judge("---\n{{ odd }}\n")
        self.assertIn(GROUP_VARS, " ".join(caught.exception.lines))


class TestGroupVarsRealGit(unittest.TestCase):
    """End to end: the real mapper reading the play text, the real git, the real ledger."""

    def test_main_reruns_only_the_play_reading_the_changed_variable(self) -> None:
        play_text = (
            "- hosts: desktop\n  tasks:\n    - name: Say\n      ansible.builtin.debug:\n"
            "        msg: \"{{{{ {var} }}}}\"\n"
        )
        with tempfile.TemporaryDirectory() as root, tempfile.TemporaryDirectory() as state:
            _init_repo(root)
            _write(root, changed_plays.MAIN_PLAYBOOK,
                   "- import_playbook: imports/play-one.yml\n- import_playbook: imports/play-two.yml\n")
            _write(root, "playbooks/imports/play-one.yml", play_text.format(var="first_var"))
            _write(root, "playbooks/imports/play-two.yml", play_text.format(var="second_var"))
            _write(root, GROUP_VARS, "---\nfirst_var: a\nsecond_var: b\n")
            _git(root, "add", ".")
            _git(root, "commit", "-q", "-m", "first")
            first = _git(root, "rev-parse", "HEAD").strip()

            env = {**_isolated_git_env(), "XDG_STATE_HOME": state}
            base = ledger.ledger_dir(env, state)
            os.makedirs(base)
            store.ensure_ledger(base, commit=first, at=STAMP)
            for name in ("one", "two"):
                store.append_record(base, ledger.build_record(
                    play=f"playbooks/imports/play-{name}.yml", name=name, commit=first, dirty=False,
                    play_sha256=SHA, outcome="ok", changed=0, started=STAMP, finished=STAMP,
                ))
            _write(root, GROUP_VARS, "---\nfirst_var: a\nsecond_var: c\n")

            out, err = io.StringIO(), io.StringIO()
            with (mock.patch.dict(os.environ, env, clear=True), contextlib.redirect_stdout(out),
                  contextlib.redirect_stderr(err)):
                code = changed_plays.main(["--repo-root", root])
            self.assertEqual((code, out.getvalue()), (changed_plays.EXIT_OK, "RUN playbooks/imports/play-two.yml\n"))
            self.assertIn(f"changed variables of {GROUP_VARS}: second_var", err.getvalue())


class TestListAll(_Case):
    """`--all` (run.bash --rerun): every play run here with the state --changed judged for it."""

    def test_every_play_is_listed_with_its_state_in_run_order(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(BASIC, COMMIT_A, "failed"), (YOLO, COMMIT_A, "ok"), (OPT_A, COMMIT_A, "ok")],
                  dirty=frozenset({OPT_A}))
            code, out, _ = self._run(base, changed={COMMIT_A: ["files/home/.config/systemd/user/ccy-sessions-restore.service"]},
                                     list_all=True)
            self.assertEqual(code, changed_plays.EXIT_OK)
            self.assertEqual(out, f"PLAY failed {BASIC}\nPLAY stale {YOLO}\nPLAY stale {OPT_A}\n")

    def test_an_unchanged_successful_play_is_current(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(BASIC, COMMIT_A, "ok")])
            _, out, _ = self._run(base, changed={}, list_all=True)
            self.assertEqual(out, f"PLAY current {BASIC}\n")

    def test_a_play_that_cannot_be_judged_is_listed_as_such(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(GIT, COMMIT_A, "ok")])
            _, out, _ = self._run(base, changed={}, list_all=True)
            self.assertEqual(out, f"PLAY unresolved {GIT}\n")

    def test_a_gone_play_is_named_not_offered_as_a_play(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(BASIC, COMMIT_A, "ok"), (YOLO, COMMIT_A, "ok")])
            _, out, _ = self._run(base, changed={}, present={BASIC})
            self.assertEqual(out, f"GONE {YOLO}\n")
            _, out, _ = self._run(base, changed={}, present={BASIC}, list_all=True)
            self.assertEqual(out, f"PLAY current {BASIC}\nGONE {YOLO}\n")

    def test_a_retired_plays_successor_is_listed_stale(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(OLD, COMMIT_A, "ok")])
            _, out, _ = self._run(base, changed={}, present={YOLO}, retired={OLD: YOLO},
                                  tracked_at=_retired_history, list_all=True)
            self.assertEqual(out, f"PLAY stale {YOLO}\n")

    def test_nothing_ever_run_is_a_clean_empty_answer(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [])
            code, out, _ = self._run(base, changed={}, list_all=True)
            self.assertEqual((code, out), (changed_plays.EXIT_OK, ""))

    def test_a_broken_ledger_still_answers_nothing(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(BASIC, COMMIT_A, "ok")])
            store.mark_broken(base, error="a run could not be recorded", at=STAMP)
            code, out, err = self._run(base, changed={}, list_all=True)
            self.assertEqual((code, out), (changed_plays.EXIT_NO_ANSWER, ""))
            self.assertIn("could not be recorded", err)

    def test_main_accepts_all(self) -> None:
        with mock.patch.object(changed_plays, "run", return_value=0) as run:
            changed_plays.main(["--repo-root", "/repo", "--all"])
        self.assertTrue(run.call_args.kwargs["list_all"])


class TestNamedNotRun(_Case):
    def test_a_play_that_cannot_be_followed_is_named_when_it_would_not_run(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(GIT, COMMIT_A, "ok")])
            code, out, _ = self._run(base, changed={})
            self.assertEqual(code, changed_plays.EXIT_OK)
            self.assertEqual(out, f"UNRESOLVED {GIT} {INPUTS[GIT].unresolved[0]}\n")

    def test_a_play_that_runs_anyway_is_not_also_named_unresolved(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(GIT, COMMIT_A, "ok")])
            _, out, _ = self._run(base, changed={COMMIT_A: [GIT]})
            self.assertEqual(out, f"RUN {GIT}\n")

    def test_a_deleted_play_the_repo_tracked_is_gone(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(BASIC, COMMIT_A, "ok")])
            _, out, _ = self._run(base, changed={}, present=set())
            self.assertEqual(out, f"GONE {BASIC}\n")

    def test_a_play_the_repo_never_tracked_is_not_mentioned(self) -> None:
        """A scratch probe: it was never the repo's to run again."""
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(SCRATCH, COMMIT_A, "ok")])
            code, out, _ = self._run(base, changed={}, present=set(), tracked=set())
            self.assertEqual(code, changed_plays.EXIT_OK)
            self.assertEqual(out, "")

    def test_a_failed_scratch_play_still_on_disk_is_not_offered(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(SCRATCH, COMMIT_A, "failed")])
            code, out, _ = self._run(base, changed={COMMIT_A: [SCRATCH]}, present={SCRATCH})
            self.assertEqual((code, out), (changed_plays.EXIT_OK, ""))

    def test_a_retired_play_its_successor_has_absorbed_is_not_mentioned(self) -> None:
        """The successor ran, successfully, at a commit that no longer has the old play."""
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(OLD, COMMIT_A, "ok"), (YOLO, COMMIT_B, "ok")])
            code, out, _ = self._run(base, changed={COMMIT_B: []}, present=set(INPUTS),
                                     tracked_at=_retired_history, retired={OLD: YOLO})
            self.assertEqual((code, out), (changed_plays.EXIT_OK, ""))

    def test_a_retired_play_runs_its_successor_until_absorbed(self) -> None:
        """Not GONE on every run for ever: the successor is what takes it over."""
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(OLD, COMMIT_A, "ok"), (YOLO, COMMIT_A, "ok")])
            _, out, _ = self._run(base, changed={COMMIT_A: []}, present=set(INPUTS),
                                  tracked_at=_retired_history, retired={OLD: YOLO})
            self.assertEqual(out, f"RUN {YOLO}\n")

    def test_a_retired_play_whose_successor_never_ran_here_runs_the_successor(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(OLD, COMMIT_A, "ok"), (BASIC, COMMIT_A, "ok")])
            _, out, _ = self._run(base, changed={COMMIT_A: []}, present=set(INPUTS),
                                  tracked_at=_retired_history, retired={OLD: YOLO})
            self.assertEqual(out, f"RUN {YOLO}\n")

    def test_a_retired_map_that_disagrees_with_head_answers_nothing(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(OLD, COMMIT_A, "ok")])
            code, out, err = self._run(base, changed={}, present=set(INPUTS),
                                       tracked_at=_retired_history, retired={OLD: "playbooks/imports/play-nope.yml"})
            self.assertEqual((code, out), (changed_plays.EXIT_NO_ANSWER, ""))
            self.assertIn("play-nope.yml", err)

    def test_a_dev_play_is_not_offered(self) -> None:
        """playbooks/dev/ works on the repo, not the host, so it is never a host catch-up."""
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(DEV, COMMIT_A, "failed")])
            code, out, _ = self._run(base, changed={COMMIT_A: [DEV]}, present={DEV}, tracked={DEV})
            self.assertEqual((code, out), (changed_plays.EXIT_OK, ""))


class TestNoAnswer(_Case):
    def test_nothing_ever_run_is_a_clean_empty_answer(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            store.ensure_ledger(base, commit=COMMIT_A, at=STAMP)
            code, out, _ = self._run(base, changed={})
            self.assertEqual((code, out), (changed_plays.EXIT_OK, ""))

    def test_a_broken_ledger_answers_nothing(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(BASIC, COMMIT_A, "ok")])
            store.mark_broken(base, error="a run could not be recorded", at=STAMP)
            code, out, err = self._run(base, changed={COMMIT_A: [BASIC]})
            self.assertEqual(code, changed_plays.EXIT_NO_ANSWER)
            self.assertEqual(out, "")
            self.assertIn("could not be recorded", err)

    def test_a_corrupt_ledger_answers_nothing(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(BASIC, COMMIT_A, "ok")])
            with open(ledger.runs_path(base), "a", encoding="utf-8") as handle:
                handle.write("{not json\n")
            code, out, _ = self._run(base, changed={COMMIT_A: [BASIC]})
            self.assertEqual((code, out), (changed_plays.EXIT_NO_ANSWER, ""))

    def test_a_git_failure_answers_nothing_not_a_partial_list(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(BASIC, COMMIT_A, "failed"), (YOLO, COMMIT_A, "ok")])
            code, out, err = self._run(base, changed={}, diff_error=RuntimeError("bad object"))
            self.assertEqual((code, out), (changed_plays.EXIT_NO_ANSWER, ""))
            self.assertIn("bad object", err)

    def test_a_git_failure_names_the_play_and_how_to_run_it(self) -> None:
        with tempfile.TemporaryDirectory() as base:
            _seed(base, [(BASIC, COMMIT_A, "ok")])
            _, _, err = self._run(base, changed={}, diff_error=RuntimeError("bad object"))
            self.assertIn(BASIC, err)
            self.assertIn(f"./run.bash {BASIC}", err)


class TestMainOrder(unittest.TestCase):
    def test_reads_the_imports_in_order_as_repo_paths(self) -> None:
        with tempfile.TemporaryDirectory() as root:
            _write(root, changed_plays.MAIN_PLAYBOOK,
                   "# a comment\n- import_playbook: imports/play-b.yml\n"
                   "# - import_playbook: imports/play-commented.yml\n"
                   "- import_playbook: imports/play-a.yml\n")
            self.assertEqual(changed_plays.main_order(root),
                             ["playbooks/imports/play-b.yml", "playbooks/imports/play-a.yml"])

    def test_a_trailing_comment_and_the_long_module_name_are_read(self) -> None:
        with tempfile.TemporaryDirectory() as root:
            _write(root, changed_plays.MAIN_PLAYBOOK,
                   "- import_playbook: imports/play-b.yml  # why it is here\n"
                   "- ansible.builtin.import_playbook: imports/play-a.yml\n")
            self.assertEqual(changed_plays.main_order(root),
                             ["playbooks/imports/play-b.yml", "playbooks/imports/play-a.yml"])

    def test_an_import_line_it_cannot_read_raises_rather_than_reorder(self) -> None:
        """A play dropped from the order would run after the main playbook's last play, silently."""
        with tempfile.TemporaryDirectory() as root:
            _write(root, changed_plays.MAIN_PLAYBOOK,
                   "- import_playbook: imports/play-b.yml\n"
                   "- import_playbook: \"{{ somewhere }}/play-a.yml\" extra\n")
            with self.assertRaises(ValueError) as caught:
                changed_plays.main_order(root)
            self.assertIn("play-a.yml", str(caught.exception))

    def test_a_missing_main_playbook_raises(self) -> None:
        with tempfile.TemporaryDirectory() as root, self.assertRaises(OSError):
            changed_plays.main_order(root)

    def test_the_real_main_playbook_is_read_whole(self) -> None:
        """Every import line in this checkout's playbook-main.yml, in order, each naming a real play.

        The order's ends are the file's own first and last import lines, read here, not play names
        written into the test: which play runs last is the playbook's to decide.
        """
        repo_root = os.path.join(os.path.dirname(__file__), "..", "..", "..")
        with open(os.path.join(repo_root, changed_plays.MAIN_PLAYBOOK), encoding="utf-8") as handle:
            imports = [line.split("#", 1)[0] for line in handle if "import_playbook" in line.split("#", 1)[0]]
        order = changed_plays.main_order(repo_root)
        self.assertEqual(len(order), len(imports))
        self.assertIn(os.path.basename(order[0]), imports[0])
        self.assertIn(os.path.basename(order[-1]), imports[-1])
        for play in order:
            self.assertTrue(os.path.isfile(os.path.join(repo_root, play)), play)


class TestRealGit(unittest.TestCase):
    """Against a real repository, with git's own config shut out."""

    def test_committed_and_working_tree_changes_are_both_seen(self) -> None:
        with tempfile.TemporaryDirectory() as root:
            _init_repo(root)
            for name in ("a.txt", "b.txt", "c.txt"):
                _write(root, name, "one\n")
            _git(root, "add", ".")
            _git(root, "commit", "-q", "-m", "first")
            first = _git(root, "rev-parse", "HEAD").strip()
            _write(root, "a.txt", "two\n")
            _git(root, "commit", "-q", "-am", "second")
            _write(root, "b.txt", "uncommitted\n")
            with mock.patch.dict(os.environ, _isolated_git_env(), clear=True):
                self.assertEqual(sorted(changed_plays.changed_since(root, first)), ["a.txt", "b.txt"])

    def test_changed_since_reads_its_own_root_and_refuses_a_directory_in_another_repository(self) -> None:
        with tempfile.TemporaryDirectory() as scratch:
            pair = GitPair(scratch)
            for variables in pair.environments():
                with self.subTest(variables=sorted(variables)), pair.named(variables):
                    self.assertEqual(changed_plays.changed_since(pair.own, pair.commits[pair.own][0]), ["own.txt"])
                    with self.assertRaisesRegex(ValueError, "not the top of one"):
                        changed_plays.changed_since(pair.copy, pair.commits[pair.copy][0])

    def test_main_runs_the_play_whose_deployed_file_changed(self) -> None:
        """The success criterion end to end: the real mapper, the real ledger, the real git."""
        copy_task = (
            "- hosts: desktop\n  tasks:\n    - name: Copy\n      ansible.builtin.copy:\n"
            '        src: "{{{{ root_dir }}}}/files/home/{name}.conf"\n        dest: /tmp/{name}.conf\n'
        )
        with tempfile.TemporaryDirectory() as root, tempfile.TemporaryDirectory() as state:
            _init_repo(root)
            _write(root, changed_plays.MAIN_PLAYBOOK,
                   "- import_playbook: imports/play-two.yml\n- import_playbook: imports/play-one.yml\n")
            for name in ("one", "two"):
                _write(root, f"playbooks/imports/play-{name}.yml", copy_task.format(name=name))
                _write(root, f"files/home/{name}.conf", "v1\n")
            _git(root, "add", ".")
            _git(root, "commit", "-q", "-m", "first")
            first = _git(root, "rev-parse", "HEAD").strip()

            env = {**_isolated_git_env(), "XDG_STATE_HOME": state}
            base = ledger.ledger_dir(env, state)
            os.makedirs(base)
            store.ensure_ledger(base, commit=first, at=STAMP)
            for name in ("one", "two"):
                play = f"playbooks/imports/play-{name}.yml"
                store.append_record(base, ledger.build_record(
                    play=play, name=name, commit=first, dirty=False, play_sha256=SHA,
                    outcome="ok", changed=0, started=STAMP, finished=STAMP,
                ))
            _write(root, "files/home/one.conf", "v2\n")

            out = io.StringIO()
            with mock.patch.dict(os.environ, env, clear=True), contextlib.redirect_stdout(out):
                code = changed_plays.main(["--repo-root", root])
            self.assertEqual((code, out.getvalue()), (changed_plays.EXIT_OK, "RUN playbooks/imports/play-one.yml\n"))

            # Both changed: they come out in playbook-main.yml's order, not by name.
            _write(root, "files/home/two.conf", "v2\n")
            out = io.StringIO()
            with mock.patch.dict(os.environ, env, clear=True), contextlib.redirect_stdout(out):
                code = changed_plays.main(["--repo-root", root])
            self.assertEqual(
                (code, out.getvalue()),
                (changed_plays.EXIT_OK,
                 "RUN playbooks/imports/play-two.yml\nRUN playbooks/imports/play-one.yml\n"),
            )


class TestRealPlayInputs(unittest.TestCase):
    """This checkout's plays, with their inputs read from the play text (Plan 00229, Task 1.5).

    A change to a file a play does not deploy does not make it run again. The wsi scripts are
    play-speech-to-text.yml's; play-network-tools.yml copies files from the same directory, but
    names them in a loop.
    """

    NETWORK = "playbooks/imports/optional/common/play-network-tools.yml"
    SPEECH = "playbooks/imports/optional/common/play-speech-to-text.yml"
    WSI = ["files/home/.local/bin/wsi-stream", "files/home/.local/bin/_wsi-stream-server"]
    REPO_ROOT = os.path.abspath(os.path.join(os.path.dirname(__file__), "..", "..", ".."))

    def _states(self, changed: list[str]) -> dict[str, str]:
        latest = {
            play: {"play": play, "commit": COMMIT_A, "outcome": "ok", "dirty": False}
            for play in (self.NETWORK, self.SPEECH)
        }
        judgement = changed_plays.judge(
            latest, repo_root=self.REPO_ROOT,
            changed_since=lambda root, commit: changed,
            main_order=lambda root: [], main_order_at=lambda root, commit: [],
            candidates=lambda root: [],
        )
        return judgement.states

    def test_a_change_to_the_wsi_scripts_reruns_only_the_speech_to_text_play(self) -> None:
        states = self._states(self.WSI)
        self.assertEqual(states[self.SPEECH], changed_plays.STATE_STALE)
        self.assertNotIn(states[self.NETWORK], changed_plays.RUN_STATES)

    def test_a_change_to_a_file_the_play_loops_over_still_reruns_it(self) -> None:
        self.assertEqual(self._states(["files/home/.local/bin/lan-scan"])[self.NETWORK],
                         changed_plays.STATE_STALE)

    def test_the_ftp_camera_play_is_not_run_for_a_pristine_vsftpd_conf(self) -> None:
        """Issue #323 review: vsftpd's own /etc/vsftpd/vsftpd.conf, unedited, is there
        because the package is, and says nothing about play-ftp-camera having run."""
        ftp = "playbooks/imports/optional/common/play-ftp-camera.yml"
        conf = "/etc/vsftpd/vsftpd.conf"
        self.assertIn(conf, affected_plays.play_inputs(self.REPO_ROOT, ftp).dests)

        def judged(state: str) -> changed_plays.Judgement:
            return changed_plays.judge(
                {}, repo_root=self.REPO_ROOT, main_order=lambda root: [],
                main_order_at=lambda root, commit: [],
                candidates=lambda root: [ftp], exists=lambda path: path == conf,
                package_state=lambda path: state, login=lambda: LOGIN,
            )

        self.assertEqual(judged(changed_plays.PACKAGE_PRISTINE).unseen, (ftp,))
        self.assertEqual(judged(changed_plays.PACKAGE_MODIFIED).deployed, {ftp: [conf]})

    def test_the_group_vars_file_is_an_input_of_no_play(self) -> None:
        """Else a change to it reruns that play whatever changed: the helpers that judge
        variables name the file, and not-play-inputs.json says they only judge it."""
        for play in affected_plays.candidate_plays(self.REPO_ROOT):
            inputs = affected_plays.play_inputs(self.REPO_ROOT, play)
            self.assertFalse(affected_plays.affects(inputs, GROUP_VARS), play)

    def test_the_real_group_vars_file_is_judged_a_variable_at_a_time(self) -> None:
        """Task 3.11 on this checkout's plays: a variable none reads reruns none of them."""
        basic = "playbooks/imports/play-basic-configs.yml"
        fonts = "playbooks/imports/play-fonts.yml"
        now = group_vars.text_now(self.REPO_ROOT)
        self.assertIsNotNone(now)

        def states(new: str) -> dict[str, str]:
            latest = {play: {"play": play, "commit": COMMIT_A, "outcome": "ok", "dirty": False}
                      for play in (basic, fonts)}
            return changed_plays.judge(
                latest, repo_root=self.REPO_ROOT,
                changed_since=lambda root, commit: [GROUP_VARS], main_order=lambda root: [],
                main_order_at=lambda root, commit: [],
                group_vars_at=lambda root, commit: now, group_vars_now=lambda root: new,
                candidates=lambda root: [],
            ).states

        unread = states(f"{now}\nnot_read_by_any_play_3_11: 1\n")
        self.assertEqual(set(unread.values()), {changed_plays.STATE_CURRENT})
        audience = states(now.replace("install_audience: developer", "install_audience: consumer"))
        self.assertEqual(audience[basic], changed_plays.STATE_STALE)
        self.assertEqual(audience[fonts], changed_plays.STATE_CURRENT)


if __name__ == "__main__":
    unittest.main()
