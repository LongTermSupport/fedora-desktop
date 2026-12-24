# DBF record: a gate that asks git about a root it did not check (issue #752)

## Specification followed

Defence Before Fix 1.1.0. The independent search ran before any rule existed:
[2026-12-23-gate-root-not-toplevel-search.md](2026-12-23-gate-root-not-toplevel-search.md).

## Toolchain

- Go: a project analyzer in `src-go/qa/rules`, run by the Go gate's `analyzers` stage.
- Bash: a semgrep rule in `.semgrep/bash-conventions.yml`, run by `qa-patterns.bash`.

## Defect and class

`qa-bash-limits` said a commit "has no allowlist" and `qa-ansible` said it found no playbook. Both ran
in a copy of a commit that lay inside another checkout, and git had answered for that checkout.

**Class:** a QA gate that asks git about a directory it did not check is the top of its work tree.

**Hazard:** git answers for the work tree it finds from that directory. The gate passes over files it
never read, or fails and names the wrong cause.

## Rule

- `project_qa_git_tree` (Go): in the QA module only `qa/internal/gittree` builds a git command. Its
  `Open` refuses a root that is not the top level git names, and names both.
- `qa-gate-bare-git` (bash): `scripts/qa-*.bash` runs no git without `-C`. The root comes from
  `checked_top` (`scripts/lib/checked-top.bash`), which refuses in the same way.

Every gate that lists files through `qa/discovery` is covered by the check in `discovery`.

## Scope

| Part of the search                             | Decision                                                                                                   |
| ---------------------------------------------- | ---------------------------------------------------------------------------------------------------------- |
| Rows 1 to 22, a root handed to a Go gate       | In the class, caught by the Go rule, fixed: the root is opened with `gittree.Open`                         |
| Row 23, the `qa-bash-limits` wrapper           | No git call. The gate now refuses the root it hands over when git does not top it                          |
| The Go gates that run in their own directory   | In the class, caught, fixed: they open that directory in the same way                                      |
| The three shell gates that run in their own    | In the class, missed by the Go rule. The bash rule was written for them: red on all three, then fixed      |
| The git hooks and the libraries they source    | Outside: git starts a hook at the top level of the repository it judges, so its directory is the right one |
| The main Go module, which the search left open | Searched afterwards. One instance, `checkout-gate`, is issue #789                                          |

**A first answer that was wrong.** The gates that run in their own directory first took the top level
git names, through `gittree.Find`. That is this defect again: in a copy inside another checkout git
names the other checkout. `Find` is gone. `qa-bash-limits` with no `--root` no longer climbs from a
subdirectory; it is refused there.

**What the rules cannot see.** Go: an argv built element by element, a program held in a variable, and
git run under another name. Bash: a `git -C` with a directory nobody checked, and git handed to
another program. Neither rule reads the main Go module. Issue #789 asks whether the Go one can.

## Proof

- Go rule, red: 32 findings in 29 files of the QA module, and the fixture's six. Green after the sweep.
- Bash rule, red: 3 of 644 scripts, ten commands. Green after the fixes, with its fixture.
- Seen red before its fix: the tests of `qa-ansible`, `qa-bash-limits`, `discovery` and `qaverdict`, and
  the new case in each of the three shell suites. The other gates' tests were written with their fixes;
  for those the rule's finding is the proof.

## Not verified

- No conformance review has been run.
- No other repository that uses the kit's `discovery` was searched. The kit takes a port of `gittree`.
