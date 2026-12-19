# Defence Before Fix report: a plan script's throwaway git repository left inside the checkout (issue #697)

## Specification followed

The project's hard rule (`CLAUDE.md`, "Defence Before Fix") and the layout of the earlier
records in this directory. The `defence-before-fix:dbf` skill is enabled in the project
settings but not installed in the session that did this work, so its method text, its
independent searcher and its conformance reviewer were not available; the search below is the
author's own, and no independent review has been run (see "Not verified").

## Toolchain

Language: bash (plan-folder scripts). Rule host: `.semgrep/bash-conventions.yml`, the rule file
of the `qa-patterns` gate (`src-go/qa/patterns`), which already holds plan-scoped rules
(`deploy-defers-and-passes`) and is blocking in `qa-all.bash`, in CI and in `qa-changed`
(check `patterns`, and the per-file `semgrep` check for each changed shell file). Harness: the
annotated fixture `.semgrep/bash-conventions.bash`, proven on every gate run
(`semgrepreport.SelfTest`). No new gate, routing row or `qa-gates.tsv` row is needed: the rule
is one more rule of a gate those tables already route.

## Defect and class

Originating instance: Plan 00194's fake acceptance (`acceptance.bash --fake`, run by
`qa-changed` in a linked worktree), whose `gb_fake_signing` ran
`git init -- "${dir}/project"` with `dir` printed by `gb_ev` under `PLAN_RUN_DIR`
(`untracked/plan-runs/<plan>/<script>/<timestamp>/`). The nested `.git` blocked
`git worktree remove` and the deletion of the merged branch.

Class: a plan script makes a throwaway git repository (`git init`, `git clone`,
`git worktree add`, `git submodule add`) where a run can leave it inside the checkout.

Hazard: every worktree that runs the script keeps a nested repository in ignored space, which
only the hooks daemon's nested-repository route may remove, so the worktree cannot be removed
and its merged branch keeps its slot in the branch pool.

## Rule

`plan-git-repo-in-checkout`, documented in `CLAUDE/QA.md` § plan-git-repo-in-checkout and in
`CLAUDE/PlanScriptStandards.md`. Positive form: a git repository-making command at a command
position in a file under `CLAUDE/Plan/` (active and `Completed/`; documents, journals and
subagent reports excluded) must name `PLAN_GIT_TMP`, or call `plan_git_cache`, on its line,
before any `#`. A positive form
because the path reaches git through variables (00139), a variable built from another (00169),
a function that prints it (00194's `gb_ev`) and an argument to another script (00111's
`insulation-steps.bash`), none of which a pattern follows; a negative rule on `PLAN_RUN_DIR`
would have missed four of the eleven in-checkout instances.

Helpers, each in its own file sourced after the plan library (`_planlib.inc.bash` is on the
bash-limits ratchet and may not grow, and one file holding both would be over the bash limits: 64 code lines and 108 statements),
tested in `scripts/test-planlib.bash`:

- `plan_git_tmp` (`CLAUDE/Plan/_git-tmp.inc.bash`): a throwaway repository, in a fresh
  directory under the system temp removed on the way out.
- `plan_git_cache <name>` (`CLAUDE/Plan/_git-cache.inc.bash`): a repository kept between runs, at
  `${XDG_CACHE_HOME:-~/.cache}/fedora-desktop/plan-<NNNNN>/<name>`, outside the checkout. It
  makes the directory the repository sits in, never the repository, so an existence guard still
  works, and it refuses a cache inside the checkout.

Widening. The first form of the rule exempted a repository made only when absent (an existence
guard on the same path), and so left two repositories kept between runs inside the checkout with
the same hazard. The exemption is removed: an existence guard says nothing about where the
repository is. Red on commit `152c79708` (the widened rule, its fixture and the `plan_git_cache`
tests): `./scripts/qa-patterns.bash` exit 1, `2/621 files failed`:
`CLAUDE/Plan/00270-go-repo-split/_extract-steps.inc.bash:301` and
`CLAUDE/Plan/00276-lightning-local-build/_lightning-local-build.inc.bash:346`;
`scripts/test-planlib.bash` 207 passed, 14 failed (every `plan_git_cache` test).

Not read, by design: a git run through a command that is not listed (a container entry, which
makes the repository inside the container: Plan 00203's `lt_attach ... runuser -- git init`);
and a single-quoted string, which includes a git command run through one, such as
`bash -c 'git init x'` (in the fixture as clean). The rule is a lower bound: a clean run does
not prove that no plan script makes a repository in the checkout.

## Proof

Red, on commit `c32a4fc3c` (the rule and fixture alone):
`./scripts/qa-patterns.bash` exit 1, `14/620 files failed`, 18 findings of
`plan-git-repo-in-checkout`:
00128 probe-gate-census.bash:62; 00139 acceptance.bash:196, :304; 00161
\_acceptance-steps.inc.bash:541; 00169 acceptance.bash:154; 00194 \_acceptance-goodbye.inc.bash:306,
:900; 00201 \_acceptance-consent.inc.bash:145; 00232 \_acceptance-sessions.inc.bash:128; 00254
build-test.bash:101; 00262 measure-qa-changed.bash:85; Completed 00081 acceptance.bash:147, :337;
Completed 00111 insulation-steps.bash:261, :365; Completed 00138 ranker-timing.bash:80; Completed
00167 check-cc-project-dir.bash:127; Completed 00183 check-fetch-age.bash:70.

Fixture: every rule passes its annotations, including a `PLAN_GIT_TMP` named only in a trailing
comment (red), a leg runner's `fn "label" git ... worktree add` (red), both existence-guard
forms on a path in the checkout (red), a container entry and `"$(plan_git_cache <name>)"`
(clean).

Green after the sweep: no finding of the rule over `git ls-files CLAUDE/Plan`; Plan 00194's
`acceptance.bash --fake` exits 0 (FAKE ACCEPTED) and leaves no `.git` under
`untracked/plan-runs` and no `plan-git.*` directory in the system temp.

## Sweep

20 found, 20 fixed, 0 left, no exemption.

Throwaway repositories, moved to `PLAN_GIT_TMP` (18). Inside the checkout before the fix:
00139 (2), 00161, 00169, 00194 (2, one in the retired host legs' checkout maker), 00232, 00254,
00262, 00111 (2), 00138. Already under `mktemp -d`, moved so the line itself shows it: 00128,
00201, 00081 (2), 00167, 00183.

Repositories kept between runs, moved to `plan_git_cache` (2), with every reader of their old
paths:

- Plan 00270's extraction clone (`untracked/split/<repo>`): `extract.bash` sets `CLONE` from
  `plan_git_cache "${REPO_NAME}"` and `_extract-steps.inc.bash` clones there; its header,
  `PLAN.md` and `PHASE-2-extract-kit.md` name the new place. The clone line assigns the path
  before git runs (`if ! dest="$(plan_git_cache ...)" || ! git clone ... "${dest}"`): a failing
  call inside git's own arguments would hand git an empty destination, which `set -e` does not
  stop. Clones an earlier run left under
  `untracked/split/` in some worktree are not moved: the plan's extractions are done, and a
  clone worked in by hand is not a script's to move.
- Plan 00276's build mirror (`untracked/lightning-local-build/lightning-lts.git`): the include
  sets `llbSrcGit` from `plan_git_cache lightning-lts.git` when it is sourced (every script and
  test harness that sources it runs `plan_init` first: `deploy`, `remove`, `restart`,
  `rollback`, `start-check`, `switch` and the six tests; nothing outside the plan sources it;
  sourced before `plan_init` it stops on plan_git_cache's refusal), and makes it there,
  assigning the path before git runs as 00270 does. A mirror an earlier run left in the old
  place is moved there by the next run: copied to `lightning-lts.git.partial` beside it (the
  checkout and the cache may be on different filesystems, where a move is a copy and a delete),
  renamed into place only when complete, and the old one removed only then. A copy interrupted
  half way is redone from the start, and an old mirror left after the rename is removed
  (both tested). The rest of the build cache
  (the flatpak-builder state and build dirs, the local Flatpak repository, the ledgers) stays
  under `untracked/lightning-local-build/`: it holds no repository a script makes. The builder
  is the `org.flatpak.Builder` app, so `llb_builder` now runs it with
  `--filesystem=<the cache directory>:ro`. The manifest still points at the mirror through
  `file://`; flatpak-builder's own mirrors are in its state dir, keyed by URL, so nothing needs
  the mirror in the checkout. `deploy.bash`, `remove.bash` and `PLAN.md` name the new place;
  `PLAN.md` Task 2.5 makes the first host build after the move the proof that the sandbox reads
  it there. The tests copy the new include into their fake checkout and assert the grant, the
  mirror in the cache, none in the checkout, and the move of an old one.

Python plan scripts are not read by this rule; the ones found use `tempfile`.

## Not verified

- No independent search or conformance review (the plugin that dispatches them is not
  installed).
- The host scripts changed by the sweep (00139, 00161, 00169, 00201, 00232, 00254, 00262 and the
  completed 00081, 00111, 00138, 00167, 00183) were linted (`shellcheck -x`, `bash -n`) but not
  run; in particular ccy launched from a project under the system temp (00169, 00232, 00111) has
  not been tried on the host.
- Plan 00276's real build after the move (no flatpak here): whether the builder app reads the
  mirror in the user's cache through its grant is proven only by the first host build (Task
  2.5). Its legs ran against real git and a flatpak stub.
- Plan 00270's clone leg: `extract.bash kit <F44> --check` stops at step 1 (F44's `table.go` no
  longer has the kit rows: that extraction is done), before the clone leg, so the new path was
  linted but not run.
