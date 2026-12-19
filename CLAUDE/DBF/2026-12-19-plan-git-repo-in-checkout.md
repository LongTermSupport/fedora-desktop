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
subagent reports excluded) must name `PLAN_GIT_TMP` on its line, before any `#`. A positive form
because the path reaches git through variables (00139), a variable built from another (00169),
a function that prints it (00194's `gb_ev`) and an argument to another script (00111's
`insulation-steps.bash`), none of which a pattern follows; a negative rule on `PLAN_RUN_DIR`
would have missed four of the eleven in-checkout instances.

Helper: `plan_git_tmp` in `CLAUDE/Plan/_git-tmp.inc.bash`, sourced after the plan library (its
own file: `_planlib.inc.bash` is on the bash-limits ratchet and may not grow), tested in
`scripts/test-planlib.bash`.

Not read, by design: a git run through a command that is not listed (a container entry, which
makes the repository inside the container: Plan 00203's `lt_attach ... runuser -- git init`);
a single-quoted string; and a repository made only when it is absent and reused otherwise, kept
between runs on purpose (see "Referred to the owner").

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

Fixture: 29/29 rules pass their annotations, including a `PLAN_GIT_TMP` named only in a trailing
comment (red), a leg runner's `fn "label" git ... worktree add` (red), a container entry and a
repository kept between runs (clean).

Green after the sweep: no finding of the rule over `git ls-files CLAUDE/Plan`; Plan 00194's
`acceptance.bash --fake` exits 0 (FAKE ACCEPTED) and leaves no `.git` under
`untracked/plan-runs` and no `plan-git.*` directory in the system temp.

## Sweep

18 found, 18 fixed, 0 left. Inside the checkout before the fix: 00139 (2), 00161, 00169,
00194 (2, one in the retired host legs' checkout maker), 00232, 00254, 00262, 00111 (2), 00138.
Already under `mktemp -d`, moved so the line itself shows it: 00128, 00201, 00081 (2), 00167,
00183\.

## Referred to the owner

- Repositories kept between runs inside the checkout, which the rule exempts by their
  existence guard: Plan 00270's extraction clone (`untracked/split/<repo>`) and Plan 00276's
  build mirror (`untracked/lightning-local-build/lightning-lts.git`, beside flatpak-builder's own
  source mirrors). They carry the same hazard when run in a worktree. Moving them out of the
  checkout, or widening the rule to them, is the owner's decision.
- Python plan scripts are not read by this rule; the ones found use `tempfile`.

## Not verified

- No independent search or conformance review (the plugin that dispatches them is not
  installed).
- The host scripts changed by the sweep (00139, 00161, 00169, 00201, 00232, 00254, 00262 and the
  completed 00081, 00111, 00138, 00167, 00183) were linted (`shellcheck -x`, `bash -n`) but not
  run; in particular ccy launched from a project under the system temp (00169, 00232, 00111) has
  not been tried on the host.
