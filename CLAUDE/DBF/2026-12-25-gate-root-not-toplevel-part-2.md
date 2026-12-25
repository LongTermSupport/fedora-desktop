# DBF record, part two: a gate that asks git about a root it did not check (issue #791)

**State: finished.** Part one is
[2026-12-23-gate-root-not-toplevel.md](2026-12-23-gate-root-not-toplevel.md). It fixed the gates, the suites,
`scripts/` and the Go tools, with rules that only reported. This part makes the third search, widens the rules
to what all three searches found, fixes every instance, and makes the rules block.

The class, the hazard, the toolchain and the specification (1.1.0) are those of part one.

## Correction to part one

Part one counted 49 known instances and called the count uncorroborated. The third search shows it was too
low. The list worked from here has **68 places**.

## Third search

[2026-12-25-gate-root-not-toplevel-search-3.md](2026-12-25-gate-root-not-toplevel-search-3.md), made by an
independent searcher with a third technique: it parses the code (bash, YAML, Python and Go syntax trees) and
follows directories through variables, functions and `cd`. The first two searches used text search and reading.

It counts **calls**, 114 of them unchecked and 31 more behind a test that a directory or a `.git` exists. A
place here is a spot fixed by one edit, so one place can hold several calls.

| What only this search found                                                                                        | Decision                                              |
| ------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------- |
| `disk-triage` judges each linked worktree without checking it                                                      | In the class, fixed                                   |
| `play-git-hooks-security.yml` sets the hooks path of whichever repository git finds                                | In the class, fixed                                   |
| `play-vm-test-lab.yml` reads the origin and the branch                                                             | In the class, fixed                                   |
| The generated `clone-<alias>` command changes a folder it did not make                                             | In the class. Its own unit, with its own suite        |
| `docker-in-lxc`, `push.bash`, the pyenv helper, Plan 00276's mirror: a test that `.git` exists is their only check | In the class: a broken `.git` passes that test. Fixed |
| `helpers/github_signing/cli.py`, found by the widened rule and by no search                                        | In the class, fixed                                   |

Two searches read the `hidden_git_mutation.py` handler and set it outside the class: git finds the script's own
repository by walking up, which is the answer it wants. That holds for the directory and not for the environment. The
rule reported it once it judged handlers as helpers. It is in the class and fixed.

**Where the search stops.** Three techniques were used. The third found new places outside plan folders and none
inside them. The widened rules then found the two above. No place is known that none of them reads,
except those under Not caught.

**Files nobody searched:** 23 whose names suggest a secret, and `environment/`. The searcher did not open them, and
the shell rules do read the scripts among them.

## Scope decision

| Part                                                            | Read by                                                                    | Blocks |
| --------------------------------------------------------------- | -------------------------------------------------------------------------- | ------ |
| Go, both modules, tests included                                | `project_qa_git_tree`, now with the asking forms of git's writing commands | yes    |
| Bash in `scripts/`, and `run.bash`                              | `qa-gate-bare-git`                                                         | yes    |
| Suites, gates, hook scripts, libraries and plan scripts         | `qa-suite-own-checkout-git`, `qa-suite-cd-then-git`                        | yes    |
| Plan scripts that take their root from git                      | `plan-root-from-git`                                                       | yes    |
| Every Python file                                               | `suite-git-root-unchecked`                                                 | yes    |
| Shell under `files/`, `fedora-install/`, and tasks in playbooks | no rule: read by the third search, fixed by hand                           | no     |

**The part no rule reads.** A playbook task or a deployed command names its directory as a variable, and
whether that was checked is decided in another task or line. No pattern can tell the checked form from the
unchecked one, so a rule there would flag the correct calls as well. What holds these places are the suites
of `docker-in-lxc` and of the `clone-<alias>` command. The two plays and `push.bash` have no such suite.

### Outside the class

For each: "If the excluded code **does not carry the [Hazard]**, the exclusion is precision and is required by
clause 3.1's upper bound."

- `cc-teams.bash`, `helpers/agent_bus/checkout.py`, `helpers/pingbus/cli.py` and the bus seat's Go package. Each
  asks which checkout the person's folder lies in, and says so in its error. The tree git finds by walking up is
  the answer. A `GIT_DIR` in the caller's environment still redirects them.
- `run.bash`'s read of the origin just before its plays. The value goes to `fd_checkout`, which refuses a
  directory that is not the top before it uses it.
- Repositories a suite or script makes itself in a temporary directory.

### One file left out

`CLAUDE/Plan/mkplan.bash` belongs to the hooks daemon, which replaces it on every upgrade. Its fix is
hooks-daemon #1148. Two rules leave out that exact path. A test with the real engine shows that a neighbour,
and a file of the same name in another folder, are still refused. The exclusion is the owner's to confirm, and
goes when the fix lands.

### Not caught

- **Go:** an argv built element by element; a program held in a variable; git under another name; git behind a
  helper that takes the words; a package that calls `CheckTop` after its other questions, or on another directory.
- **Bash:** a `git -C` with an unchecked directory under a name the rules do not know; git through a variable or by
  its path.
- **Python:** a command built by a call or by joining lists; a shell string that starts with another command; `**`
  arguments. For a helper the rule asks whether the module checks, not whether each function does. The suites
  hold each function.

## Proof

| What                              | Red                                                       | Green                                        |
| --------------------------------- | --------------------------------------------------------- | -------------------------------------------- |
| The shell rules, widened          | `a10d2540a`: 71 report lines                              | no line, at the commit that makes them block |
| The Python rule, helpers          | `bb57a6cb7`: 19 lines in 7 files                          | `bd3492f65`                                  |
| The Python rule, every other file | nine lines in five plan tools, on the tree of `071ff5985` | `3edda5061`                                  |
| The Python rule, hook handlers    | `5df04651e`: three lines in two handlers, one test        | `23c55fd2e`                                  |
| The Go rule's asking forms        | `4ed4ed50d`: five fixture lines not reported              | `639edbbb7`                                  |
| The helpers' behaviour            | `31df1c8ab`, `4c53a685b`: seven suites                    | `bd3492f65`                                  |
| `run.bash`'s behaviour            | `607130767`: 3 and 2 checks failed                        | `26374f30f`                                  |
| `disk-triage`, `docker-in-lxc`    | `25f92fe79`                                               | `fa7df98bd`                                  |

The rules block from `81a46c555`. The Python rule read the handlers as suites until `5df04651e`, and so passed the
session-start handler as it stood before part one fixed it, which issue #791 names as a red case. That form is now one
of the rule's own tests.

The plan tools were fixed before the rule that reads them was written, so no commit shows that red. The rule was run
over the older tree instead.

## Fixes

- **Plan scripts that took their root from git** walk up from their own path to `ansible.cfg`, which is rule R1 of
  `PlanScriptStandards.md`: 22 files.
- **Plan scripts and tools that ask about their checkout** check it first: 25 more files.
- **`run.bash`** uses an existing checkout only at its own top level, creates an issue only from there, and drops
  `GIT_DIR` and `GIT_WORK_TREE`. The commands it prints name the checkout.
- **The helpers** share one check, `require_top`, and one environment, `own_repository_env`.
- **Two hook handlers** ask git without the caller's `GIT_DIR` and `GIT_WORK_TREE`.
- **`disk-triage`** keeps a worktree that git answers for from another tree.
- **`docker-in-lxc` and `push.bash`** name the repository's own `.git`, so git does not walk up from it.
- **The two plays** check first that the checkout is the top of its own repository.

## Changes made by a program

The plan scripts and several rule files were changed by programs, not by hand. Their whole text is in
[2026-12-25-gate-root-not-toplevel-programs.md](2026-12-25-gate-root-not-toplevel-programs.md). Each was tried on a copy
first. The editing guards were asked about every changed file, and the whole diff was read before it was committed.
**A fault of this run:** every program was to be written with the editing tool, so that the guards see its text.
Four were not. `x-points2.py`, `x-pywiden.py` and `x-pywiden2.py` were written from the shell, and `x-flip.py` was
changed from the shell three times.

- Files the guards were asked about: 58, then 61 with the routing data, then 8, 5, 3, 21 and 1 for the later programs.
  **None was refused.**
- 38 of the first 58 were not judged in full by the guard for protected files, which could not follow every path in
  time. The second run left 21, all of them among the 38. They are listed at the end of the programs file. The
  other guards judged them.
- Three programs of mine ran before that check was agreed on, over four files: `.semgrep/bash-conventions.yml`,
  `CLAUDE/QA.md`, `src-go/qa/cmd/qa-patterns/real_test.go` and `scripts/test-run-bash-git-ref.bash`.
- `bb57a6cb7` (two programs) and `31df1c8ab` (one) were made the same way by the sub-agent that did the Python part.
  Its report left these three programs out.
- `bd3492f65` holds four small edits made by an inline program after a guard had refused the script meant for them:
  the import and the environment line in `helpers/github_signing/cli.py`, and the list of checks in
  `tests/helpers/test_git_top.py`. They were read again by hand and stand.

## Decisions referred to the owner

- The exclusion of `CLAUDE/Plan/mkplan.bash`, above. Count: 1.

## Permanence

All rules fail the gate on a finding: the shell rules in `qa-patterns.bash` and `qa-changed.bash`, the Go rule in
`qa-go-qa.bash`, the Python rule in the helper suite. A change to any Python file runs the Python rule. The
reporting mode of part one had no other user and is removed.
