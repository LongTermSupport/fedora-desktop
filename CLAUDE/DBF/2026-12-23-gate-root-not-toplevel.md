# DBF record: a gate that asks git about a root it did not check (issue #752)

## Specification followed

Defence Before Fix method specification 1.1.0, the cached copy the refresh script printed.

## Toolchain

- **Go**, the rule's main host: a project analyzer in `src-go/qa/rules`, run by the Go gate's
  `analyzers` stage (`scripts/qa-go-qa.bash`).
- **Bash:** a semgrep rule in `.semgrep/bash-conventions.yml`, run by `scripts/qa-patterns.bash`.
- **Entry point:** `qa-changed.bash` and `qa-all.bash` run both, and so does CI.
- **Listing:** the catalogues in `CLAUDE/GoProjectRules.md` and `CLAUDE/QA.md`. Calibration: blocking,
  no inline suppression.

## Defect and class

`qa-bash-limits` said a commit "has no allowlist" and `qa-ansible` said it found no playbook. Both ran
in a copy of a commit that lay inside another checkout, and git had answered for that checkout.

**Class:** a QA gate that asks git about a directory it did not check is the top of its work tree.

**Hazard:** git answers for the work tree it finds from that directory. The gate passes over files it
never read, or fails and names the wrong cause.

**The reported behaviour is pinned too:** the gates' tests run them on a root inside another checkout and
expect a refusal that names both directories.

## Rule

- `project_qa_git_tree` (Go): in the QA module only `qa/internal/gittree` builds a git command. Its
  `Open` refuses a root that is not the top level git names, and names both.
- `qa-gate-bare-git` (bash): `scripts/qa-*.bash` runs no git without `-C`. The root comes from
  `checked_top` (`scripts/lib/checked-top.bash`), which refuses in the same way.

**The next wider rule, not built:** one that reads the main Go module as well. See
"Decisions referred to the owner".

## Proof

- **Go rule, red:** `a4304bbfb`, a commit of its own: 32 findings in 29 files of the QA module, and the
  fixture's six.
- **Bash rule, red:** `203249f4e`, a commit of its own: 3 of 644 scripts, ten commands, and its fixture.
- **Green:** both rules find nothing at the tip, and both fixtures still fire.
- **Tests seen red before their fix:** `qa-ansible`, `qa-bash-limits`, `discovery`, `qaverdict`, the new
  case in each of the three shell suites, and `checkout-gate`. The other gates' tests were written with
  their fixes. For those the rule's finding is the red proof.

## Independent search

[2026-12-23-gate-root-not-toplevel-search.md](2026-12-23-gate-root-not-toplevel-search.md), made by the
independent searcher before any rule existed. Its section "Which technique found what" says what
text search and reading each found that the other could not.

It found one shape the Go rule's first draft missed: git as the first word of a variadic argv
(`ghscopes`). The rule was widened to catch it before its red commit.

## Scope decision

| Part of the class sentence               | Detected                | Shown by                                                      |
| ---------------------------------------- | ----------------------- | ------------------------------------------------------------- |
| A Go gate handed a root                  | yes                     | fixture `testdata/qagittree`, and the 32 findings             |
| A Go gate that runs in its own directory | yes                     | the same: the rule does not ask where the directory came from |
| A shell gate                             | yes, by the second rule | the bash fixture, and the ten commands                        |
| git started in a form neither rule reads | no                      | listed under Toolchain and detector gaps                      |

| Finding of the search                                                                | Decision                                                                                                   |
| ------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------- |
| Rows 1 to 22                                                                         | Caught by the Go rule                                                                                      |
| Row 23, the `qa-bash-limits` wrapper                                                 | Outside: it runs no git. The gate it calls now refuses a root git does not top                             |
| `qa-ccy-merge-commits`, `qa-ccy-version-bump`, `qa-gitleaks`                         | Missed by the Go rule. The bash rule was written for them                                                  |
| `privatenames`, `pushgate`, `nestedscratch`, `ciscope`, `unsigned`, `ccyversionbase` | Caught by the Go rule                                                                                      |
| `pre-commit`, `commit-msg` and the libraries they source                             | Outside: git starts a hook at the top level of the repository it judges, so the directory is the right one |
| The main Go module, which the search left open                                       | Searched afterwards. One gate there had the defect: `checkout-gate`, issue #789, fixed here                |

The clause relied on (3.1): "If an independent search finds [Instances] the [Rule] missed, the [Class]
was drawn too narrowly and the [Rule] MUST be widened until it catches them."

For the hooks (3.3, Part B): "If the excluded code **does not carry the [Hazard]**, the exclusion is
precision and is required by clause 3.1's upper bound."

## Sweep and count

- Both Go modules' QA code by the Go rule: 32 instances, 0 left.
- All 644 shell files by the bash rule: 10 commands in 3 gates, 0 left.
- The main Go module by reading each user of the kit's `gitx`: 1 instance, 0 left. The others ask about
  the prompt's own directory by design, list repositories they found themselves, ask a remote, or only
  propose a tag.

## Fixes

Each gate was changed by hand, in small commits. No finding was suppressed.

**A first answer that was wrong.** The gates that run in their own directory first took the top level git
names, through `gittree.Find`. That is this defect again: in a copy inside another checkout git names
the other checkout. `Find` is gone. `qa-bash-limits` with no `--root` no longer climbs from a
subdirectory; it is refused there.

**A `Tree` nobody opened.** The type is exported, so any package can write a zero `Tree`, and its `Cmd`
ran git in the gate's own directory: the defect again, which the rule does not see. Three gates start
from one and open it at their first question. `Cmd` on a zero `Tree` now panics, with a test that was red
without it. Every package that uses the seam passes with it.

**Who starts a gate below the top level.** `qa-bash-limits` without `--root` and `qa-gitleaks` now refuse
there. A search of the scripts, hooks, workflows and Go code for both names found no caller that does it:

- `scripts/qa-bash-limits.bash` always passes its own checkout as `--root`.
- `qa-all` and `qa-changed` start every gate script in the root.
- git starts the pre-push hook at the top level, and `gitleaks.yml` runs at the checkout.

## Decisions referred to the owner

**The next wider rule**, over the main Go module. It would match the tools that ask git about a
directory that is rightly not a top level, such as the shell prompt's. The bullet of section 4: "Leaving
a [Rule] narrower than an independent search under clause 3.1 showed it should be, where the reason is
that the wider check is harder to build without [False positives] rather than that the [Hazard] is
absent from what it would add." Fixed there: 1. Remaining: 0.

## Permanence

Both rules block in `qa-changed.bash`, `qa-all.bash` and CI. A change to `checked-top.bash` runs the three
gates' suites.

## Toolchain and detector gaps

Not seen by the Go rule: an argv built element by element, a program held in a variable, git run under
another name. Not seen by the bash rule: a `git -C` with a directory nobody checked, git run through a
variable or by its path, git handed to another program.

## The original defect

`qa-bash-limits` and `qa-ansible` now refuse a root inside another checkout, exit 2, naming both
directories. Their tests reproduce the report.

## Conformance review

Pending.
