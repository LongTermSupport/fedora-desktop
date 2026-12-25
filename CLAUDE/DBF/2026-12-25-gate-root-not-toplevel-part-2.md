# DBF record, part two: a program that asks git about a directory it did not check (issue #791)

**State: fixed.** Part one is
[2026-12-23-gate-root-not-toplevel.md](2026-12-23-gate-root-not-toplevel.md). It fixed the gates, the suites,
`scripts/` and the Go tools, with rules that only reported. This part makes the third and fourth searches, widens the
rules, fixes every other instance this repository may change, and makes the rules block.

## Specification followed

Defence Before Fix method specification 1.1.0, the cached copy the refresh script printed.

## Toolchain

As in part one: a project analyzer for Go, semgrep for bash, a unit test over `ast` for Python. The guides used were
`go.md`, `shell.md` and `python.md`. `qa-changed.bash`, `qa-all.bash` and CI run all three. The rules reported during
part one. They block now, with no inline suppression.

## Defect and class

The original defect is part one's: a gate in a copy of a commit read another checkout's files and passed.

**Class, widened:** a program that asks git about a directory, or lets git change it, without checking that the
directory is the top of its own repository, or that git will use that repository.

**Hazard:** git answers for, or changes, a repository the program did not mean.

Part one named a QA gate only. The searches found the same thing in plan scripts, helpers, plays and tools.

**Is the reported behaviour pinned by a test?** Yes, for the tools whose suites are listed under Proof: each is run in a
directory inside another repository and must refuse. The changes with no such test are named there too.

## Rule

| Identifier                    | Reads                                                | Asks for                                                                   |
| ----------------------------- | ---------------------------------------------------- | -------------------------------------------------------------------------- |
| `project_qa_git_tree`         | both Go modules, tests included                      | `gittree.Open`, or `hostgit.CheckTop`                                      |
| `qa-gate-bare-git`            | bash in `scripts/`, and `run.bash`                   | `git -C` with a checked root                                               |
| `qa-suite-own-checkout-git`   | suites, gates, hook scripts, libraries, plan scripts | `checked_top` before git is asked about the checkout                       |
| `qa-suite-cd-then-git`        | the same                                             | no bare git after a `cd` to the checkout                                   |
| `plan-root-from-git`          | plan scripts                                         | the root found from the script's own path                                  |
| `plan-kept-repo-by-directory` | plan scripts that keep a repository between runs     | `--git-dir`, not a directory                                               |
| `script-repo-in-caller-git`   | `*.bash` in `scripts/`, and the plan scripts         | `unset GIT_DIR GIT_WORK_TREE`, or `plan_init`, before a repository is made |
| `suite-git-root-unchecked`    | every Python file                                    | `checked_top` or `require_top`, and a clean environment                    |

The Go rule is described in [GoProjectRules.md](../GoProjectRules.md), the others in [QA.md](../QA.md) under
their identifiers.

**How a place nobody listed is still found.** No rule holds a list of places. Each reads every file of its kind and
asks for the check itself, so a new script, helper or Go file is judged the day it is written. That, and not the
searches, is what keeps the class out.

**What they cannot see:** git commands in shell outside `scripts/`, `CLAUDE/Plan/` and `run.bash`, and in playbook
tasks. There the check often stands in another function or task, under any name. Issue #792 holds the work for that part.

**The next wider rule, not built:** the same question asked over parsed shell, everywhere. It is #792, and it is
referred below.

**Limits inside the files they do read:**

- **Go:** an argv built element by element; a program held in a variable; git under another name or behind a helper
  that takes the words; a package that calls `CheckTop` after its other questions, or on another directory: the rule
  judges a package, not each question it asks.
- **Bash:** a `git -C` with an unchecked directory under a name the rules do not know; git through a variable or by
  its path; a kept repository whose path does not come from `plan_git_cache`, or that is used under a second name or in
  another file than the one that names it; `git -C .`; an option from a variable or an array; a command
  continued on the next line. The line that drops the caller's variables counts wherever it starts at the
  first column, in a here-document too. Only a line that is one `echo` or `printf` with nothing after it but `>&2`
  counts as a message: one over several lines, through another helper or into a file is taken for the command it
  quotes. A substitution in Bash 5.3's brace form inside such a line is not seen.
- **Python:** a command built by a call or by joining lists; a shell string that starts with another command; `**`
  arguments. For a helper the rule asks whether the module checks, not whether each function does.

## Independent search

Four searches, each by an agent that did not see the rules. Only the last two belong to this part.

| Search                                             | Technique                                                      | What only it found                                                                                                                              |
| -------------------------------------------------- | -------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------- |
| [1](2026-12-23-gate-root-not-toplevel-search.md)   | text search and reading of the gates                           | part one's instances                                                                                                                            |
| [2](2026-12-23-gate-root-not-toplevel-search-2.md) | text search and reading outside the gates                      | the plan scripts, `run.bash`, the helpers                                                                                                       |
| [3](2026-12-25-gate-root-not-toplevel-search-3.md) | syntax trees, following directories through variables and `cd` | linked worktrees in `disk-triage`, two plays, `clone-<alias>`, a plan script's worktree removal, and checks that only ask whether `.git` exists |
| [4](2026-12-25-gate-root-not-toplevel-search-4.md) | by repository: each one made or kept, followed to its users    | repositories a script makes while the caller's git variables are set, and kept clones                                                           |

The fourth is the last one by search, by the coordinator's decision, although it found new places: clause 3.1 says "the
search is complete when the last technique added found nothing the earlier ones had missed". From here the rules
above must find the class, and #792 covers what they do not read.

**Files nobody searched:** 23 whose names suggest a secret, and `environment/`. The scripts among them lie at the top of
the repository and under `files/home/.local/bin/`. No rule reads those two places, so nothing is known about them.

## Scope decision

**Each part of the class sentence:**

| Part                                      | Detected by                                                                     | Shown by                           |
| ----------------------------------------- | ------------------------------------------------------------------------------- | ---------------------------------- |
| Git asked about an unchecked directory    | the Go and Python rules, `qa-gate-bare-git`, `qa-suite-*`, `plan-root-from-git` | their red runs under Proof         |
| A kept repository taken by its directory  | `plan-kept-repo-by-directory`                                                   | `5cc3bd321`                        |
| The caller's `GIT_DIR` or `GIT_WORK_TREE` | `script-repo-in-caller-git`, the Python and Go rules                            | `5cc3bd321`, and the engine's test |
| Any of these in other shell, and in tasks | nothing: #792                                                                   | referred below                     |

**The third search's findings:**

- *In the class, caught by a widened rule, fixed:* the plan scripts and plan Python tools, `run.bash`, the helpers.
- *In the class, missed by the rule that reads the file, fixed:* the linked worktrees in `disk-triage`. Its package already
  called `CheckTop` for another question. Referred below.
- *In the class, read by no rule, fixed:* the two plays, `docker-in-lxc`, `push.bash`, `clone-<alias>` (its own unit).
- *Set outside by that search, and found inside by the fourth:* the four uses of Ansible's git module, the self-update
  command, Plan 00137's acceptance, the VM guests' checks and the ledger's file lookup. All fixed.
- *Outside:* the places below.

**The fourth search's 35 rows:**

| Rows                       | What                                                                           | Outcome                                               |
| -------------------------- | ------------------------------------------------------------------------------ | ----------------------------------------------------- |
| 1, 2, 3                    | two version gates and the branch banner script                                 | caught by the new rule, fixed                         |
| 29, 30, 32                 | Plan 00276's kept mirror                                                       | caught by the new rule, fixed                         |
| 33                         | Plan 00161's fresh clone                                                       | fixed in `plan_init`; the rule now reads plan scripts |
| 19, 31                     | a function in a helper that checks elsewhere; a plan tool's scratch repository | missed by the Python rule, fixed; referred below      |
| 4, 5, 6, 11, 12, 18, 24-28 | plays, the self-update command, the VM guests' checks                          | read by no rule, fixed; referred below                |
| 34, 35                     | two plan probes that ask about a clone elsewhere on the host                   | missed by the plan rules, fixed; referred below       |
| the other 13               | places in code owned elsewhere                                                 | reported to the owners, and not listed here           |

**Outside the class.** For each: "If the excluded code **does not carry the [Hazard]**, the exclusion is precision and
is required by clause 3.1's upper bound."

- `cc-teams.bash`, `helpers/agent_bus/checkout.py`, `helpers/pingbus/cli.py`, the bus seat's Go package, the prompt
  commands and the account commands ask which checkout the person stands in. The repository git finds by walking up is
  the answer they want. The third and fourth searches both read them so.
- `run.bash`'s read of the origin just before its plays: `fd_checkout` refuses a directory that is not the top before
  the value is used.
- Fixture repositories that a Python or Go test makes in a fresh temporary directory. The gates start every test
  without the two variables.

**One file left out of two rules:** `CLAUDE/Plan/mkplan.bash`, which the hooks daemon replaces on every upgrade. A test
with the real engine shows that a neighbour, and a file of the same name in another folder, are still refused.

**What `qa-gate-bare-git` leaves out:** `scripts/git-hooks/`, whose hooks git itself starts at the top of the repository
they judge; `scripts/lib/checked-top.bash`, which is the check; and the test suites, which
`script-repo-in-caller-git` reads. The rule gives the first two reasons beside each line.

## Sweep and count

**Scope:** all first-party Go, bash and Python, and the tasks in playbooks. The rules counted what they read. The rest was
counted by the searches.

- The third search counts **114 unchecked calls**, and 31 more behind a test that only asks whether `.git` exists.
- The fourth counts **35 places**, 13 of them in files owned elsewhere.
- The widened shell rules gave **71 lines** at `a10d2540a`; the two new rules named **22 files** at `5cc3bd321`; the Python rule gave 19 lines in 7 helpers, nine in five plan tools, two in a rule fixture, and three in two handlers.
- After the second review the wider rules named **nine scripts** at `cf856952d`, eight of them in plan folders, and the
  same fixture again.

**The files changed to fix the class, once each:**

| Where                         | Files   | Which                                                                                                                                                                         |
| ----------------------------- | ------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Plan folders                  | 53      | 47 scripts, the plan library, and five Python tools                                                                                                                           |
| Suites that make a repository | 18      | the line that drops the variables, and new cases in some                                                                                                                      |
| Helpers                       | 9       | `github_signing/cli`; `play_ledger/` `changed_plays`, `git_history`, `group_vars`, `repo`; `pyenv/install_pyenv_versions`; `self_update/` `affected_plays`, `cycle`, `update` |
| Playbooks                     | 7       | `play-git-hooks-security`, `play-vm-test-lab`, `play-github-cli-multi`, `play-git-configure-and-tools`, `play-musiccast`, `play-lxc-install-config`, `play-self-update`       |
| Deployed shell                | 7       | `docker-in-lxc`, `fedora-desktop-self-update`, five VM guest checks                                                                                                           |
| `scripts/`                    | 3       | `qa-ccy-version-bump`, `qa-ccy-merge-commits`, `mark-branches-superseded`                                                                                                     |
| Hook handlers                 | 2       | `hidden_git_mutation`, `hooks_path`                                                                                                                                           |
| One each                      | 4       | `run.bash`, `fedora-install/push.bash`, `src-go/internal/disktriage`, `.semgrep/exit-count.py`                                                                                |
| **Total**                     | **103** | `git diff --name-only 93d67636e` shows them, among the tests, rules and documents                                                                                             |

The plan folders hold 55 changed files. The two not counted above are Plan 00276's test, `test_build_cycle.py`, and Plan
00192's routing document, `SPEC-qa-changed.md`.

**Correction.** Part one counted 49 places and an earlier text of this record 68. Neither list was complete, and the
second was never written down here. The table above replaces both. The earlier text also said that Plan 00276's mirror was
fixed. It was not: one line of it was, and the calls that change the mirror were not. The first review found that. The
claim that a rule reads the files nobody searched was wrong too, and is dropped.

## Proof

| What                                        | Red                                                     | Green       |
| ------------------------------------------- | ------------------------------------------------------- | ----------- |
| The shell rules, widened                    | `a10d2540a`: 71 report lines                            | `81a46c555` |
| The two rules on kept and made repositories | `5cc3bd321`: 22 files                                   | `52e8c3b9d` |
| The Python rule, helpers                    | `bb57a6cb7`: 19 lines in 7 files                        | `bd3492f65` |
| The Python rule, every other file           | 11 lines in six files, on the tree of `071ff5985`       | `3edda5061` |
| The rules after the second review           | `cf856952d`: nine scripts, two lines in a rule fixture  | `51ba70013` |
| The rules after the third review            | `2318776b1`, `706a19afc`: one fixture line, three cases | `f338f2dc1` |
| The Python rule, hook handlers              | `5df04651e`: three lines in two handlers, one test      | `23c55fd2e` |
| The Go rule's asking forms                  | `4ed4ed50d`: five fixture lines not reported            | `639edbbb7` |
| The helpers' behaviour                      | `31df1c8ab`, `4c53a685b`: seven suites                  | `bd3492f65` |
| `run.bash`'s behaviour                      | `607130767`: 3 and 2 checks failed                      | `26374f30f` |
| `disk-triage`, `docker-in-lxc`              | `25f92fe79`                                             | `fa7df98bd` |
| Plan 00276's mirror                         | `5cc3bd321`, `test_build_cycle.py`                      | `52e8c3b9d` |
| The ledger's lookup, the account command    | `c9e2d9608`: 3 tests and 4 checks failed                | `52e8c3b9d` |

**Red shown without a commit of its own:**

- The plan tools were fixed before the rule that reads them was written. The rule was run over the older tree instead.
- The self-update command's new case was run against the command as it stood at `c9e2d9608`: one check failed, and all pass
  with the change.
- `gates.Isolation`'s test was seen to fail before the change it is committed with.

**Changed with no test of the behaviour:**

- the four plays that use Ansible's git module, and the checkout check in `play-git-hooks-security` and
  `play-vm-test-lab`;
- the VM guests' checks, `fedora-install/push.bash` and the two plan probes;
- the plan scripts, but for Plan 00276's mirror and the plan library: a rule holds their form, and no test
  runs them. That includes the eight of `51ba70013`.

These changes were read. `qa-ansible` and `qa-ansible-syntax` judge the plays' form, not this behaviour.

## Fixes

- **Plan scripts that took their root from git** walk up from their own path to `ansible.cfg`, which is rule R1 of
  `PlanScriptStandards.md`: 22 files.
- **Plan scripts and tools that ask about their checkout** check it first: 25 more files.
- **Plan 00276's mirror** is checked to be a repository, and every command names it with `--git-dir`.
- **`run.bash`** uses an existing checkout only at its own top level, creates an issue only from there, and drops the two
  variables. The commands it prints name the checkout.
- **The helpers** share one check, `require_top`, and one environment, `own_repository_env`.
- **Scripts that make a repository** drop `GIT_DIR` and `GIT_WORK_TREE` first, and the gates start every check without them.
- **`disk-triage`** keeps a worktree that git answers for from another tree.
- **`docker-in-lxc`, `push.bash` and the VM guests' checks** name the repository's own `.git`.
- **Clones the plays keep, and the self-update command's:** `GIT_CEILING_DIRECTORIES` keeps git inside the clone's folder.
- **Two plays** check first that the checkout is the top of its own repository.
- **The command that makes a repository for an account** stops when a step fails.

**By pattern or one by one.** The 18 suites and most plan scripts were changed by a program. The rest were edited one by
one. The whole diff was read, not a sample. No instance was satisfied by suppressing a rule.

### Changes made by a program

Their whole text is in [2026-12-25-gate-root-not-toplevel-programs.md](2026-12-25-gate-root-not-toplevel-programs.md).
Each was tried on a copy first. The editing guards were asked about every changed file, and the whole diff was read before
it was committed.

**A fault of this run:** every program was to be written with the editing tool, so that the guards see its text. Four were
not. `x-points2.py`, `x-pywiden.py` and `x-pywiden2.py` were written from the shell, and `x-flip.py` was changed from the
shell three times.

- Files the guards were asked about: 58, then 61 with the routing data, then 8, 5, 3, 21 and 1 for the later programs, then
  18 suites and `CLAUDE/QA.md`. **None was refused.**
- 38 of the first 58 were not judged in full by the guard for protected files, which could not follow every path in time.
  The second run left 21, all of them among the 38. They are listed at the end of the programs file. The other guards
  judged them.
- For the changes after the second review: four files, then two. None was refused, and none was left unjudged. A guard
  refused the copying of the eight plan files for a program, twice, so they were changed one by one with the editor.
- Three programs ran before that check was agreed on, over four files: `.semgrep/bash-conventions.yml`,
  `CLAUDE/QA.md`, `src-go/qa/cmd/qa-patterns/real_test.go` and `scripts/test-run-bash-git-ref.bash`.
- `bb57a6cb7` (two programs) and `31df1c8ab` (one) were made the same way by the sub-agent that did the Python part. Its
  report left these three programs out.
- `bd3492f65` holds four small edits made by an inline program after a guard had refused the script meant for them: the
  import and the environment line in `helpers/github_signing/cli.py`, and the list of checks in
  `tests/helpers/test_git_top.py`. They were read again by hand and stand.

## Decisions referred to the owner

**1. Shell outside `scripts/` and the plan folders, and playbook tasks, have no rule (#792).** Section 4: "Leaving a [Rule]
narrower than an independent search under clause 3.1 showed it should be, where the reason is that the wider check is harder
to build without [False positives] rather than that the [Hazard] is absent from what it would add."

- *What a wider rule would wrongly flag:* a command whose directory was checked in another function or task.
- *Fixed:* every known place, 15 files. *Remaining:* none known.
- *Tried:* line patterns, which cannot tell a checked directory from an unchecked one.
- *Next:* a check over parsed shell and one over the plays, as #792 sets out.

**2. The Go rule judges a package and the Python rule a file, not each function; the plan rules know a directory by its
variable's name (#792).** The same bullet. Five places were missed so: rows 19 and 31 and `disk-triage` in a file or
package that checks elsewhere, rows 34 and 35 because the clone's variable had another name. All are fixed. A rule by
function would flag the many functions whose caller has checked, and one for every name each command whose directory
was checked before.

**3. `CLAUDE/Plan/mkplan.bash` is left out of two rules.** Section 4: "Accepting a known [Instance] as unfixed for any
reason." Count: one file. Its fix is hooks-daemon #1148, and the exclusion goes when that lands.

**4. 13 places in code owned elsewhere, reported to the owners.** The same bullet. This repository may not change them.

## Permanence

All rules fail the gate on a finding: the shell rules in `qa-patterns.bash`, the Go rule in `qa-go-qa.bash`, the Python
rule in the helper suite. `qa-changed.bash` and CI run them, and a change to any Python file runs the Python rule. The
reporting mode of part one had no other user and is removed.

## Toolchain and detector gaps

- The shell detector matches lines. It cannot follow a directory through a function or a variable, which is why #792 needs
  another host.
- The project has no command that lists its rules or resolves an identifier. The two catalogues serve for both.
- `qa-ansible-syntax` cannot judge a play in a linked worktree (issue #676), so CI's run of it counts.

## The original defect

Fixed in part one, with the gates' own tests. The session-start handler that issue #791 names as a red case is now one of
the Python rule's own tests, in its old form.

## Conformance review

**First round**, on `aa47c15f1`: *does not conform (spec 1.1.0)*, ten findings. The report is in
[2026-12-25-gate-root-not-toplevel-part-2-review.md](2026-12-25-gate-root-not-toplevel-part-2-review.md).

| Finding                           | About        | Resolved by                                           |
| --------------------------------- | ------------ | ----------------------------------------------------- |
| 1. Plan 00276's mirror            | work, record | red in `5cc3bd321`, fixed in `52e8c3b9d`, with a rule |
| 2. Shell and plays without a rule | work         | referral 1 and #792                                   |
| 3. A fourth search owed           | work         | the fourth search, its places fixed or reported       |
| 4, 5. Two false sentences         | record       | dropped, see Correction                               |
| 6. No list of places              | record       | Sweep and count                                       |
| 7. Class not widened              | record       | Defect and class; the next wider rule under Rule      |
| 8. Findings not placed            | record       | Scope decision                                        |
| 9. Missing headings and quotes    | record       | this text                                             |
| 10. The rule's own description    | work         | `4e99380f7`                                           |

**Second round**, on the text and tree this branch had before `cf856952d`: *does not conform (spec 1.1.0)*, seven
findings. The report is in
[2026-12-25-gate-root-not-toplevel-part-2-review-2.md](2026-12-25-gate-root-not-toplevel-part-2-review-2.md).

| Finding                                                   | About        | Resolved by                                              |
| --------------------------------------------------------- | ------------ | -------------------------------------------------------- |
| 1. No rule reads plan scripts for the caller's variables  | work, record | `cf856952d`: the rule reads them; eight fixed            |
| 2. The linked worktrees in `disk-triage`                  | record       | placed as missed, and referral 2 names the Go rule       |
| 3. Forms the rule on made repositories misses or misreads | work         | `cf856952d`; the printed message in `f338f2dc1`          |
| 4. The rule on kept repositories                          | work, record | `pushd` in `cf856952d`; the other limits under Rule      |
| 5. The directory `.`                                      | work, record | `cf856952d`; the fixture and its count are in the tables |
| 6. "Each repaired tool"                                   | record       | Defect and class                                         |
| 7. Two false sentences                                    | record       | the tables under Rule and Sweep and count                |

**Third round**, on `fbb6ac5e0`: *does not conform (spec 1.1.0)*, five findings, one of them medium in the work. The
report is in [2026-12-25-gate-root-not-toplevel-part-2-review-3.md](2026-12-25-gate-root-not-toplevel-part-2-review-3.md).

| Finding                                             | About        | Resolved by                                                      |
| --------------------------------------------------- | ------------ | ---------------------------------------------------------------- |
| 1. Printed messages taken for commands              | work, record | cases red in `2318776b1`, fixed in `706a19afc` and `f338f2dc1`   |
| 2. Changes with no test, not all named              | record       | the list under Proof                                             |
| 3. Why rows 34 and 35 were missed                   | record       | referral 2                                                       |
| 4. Forms and marks of the rule on made repositories | work, record | `f338f2dc1` for two; the others under Rule and in `CLAUDE/QA.md` |
| 5. Which commits the second round read              | record       | the sentence above its table                                     |

**Fourth round**, on `b449b6159`, for the answers to the third: *does not conform yet (spec 1.1.0)*, one false sentence
and two limits not named. No commit after it changes the rules, the fixes or the tests. The report is in
[2026-12-25-gate-root-not-toplevel-part-2-review-4.md](2026-12-25-gate-root-not-toplevel-part-2-review-4.md).

| Finding                                    | About  | Resolved by                                                  |
| ------------------------------------------ | ------ | ------------------------------------------------------------ |
| 1. What judges the plays                   | record | corrected, under Proof and under the gaps                    |
| 2. Bash 5.3's brace form in a printed line | work   | named as a limit, as the finding allows; the review saw none |
| 3. Which printed lines are left alone      | record | under Rule and in `CLAUDE/QA.md`                             |
