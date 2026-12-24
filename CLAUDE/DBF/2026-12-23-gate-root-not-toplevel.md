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
in a copy of a commit that lay inside another checkout, and git had answered for that checkout. The
originating lines are `src-go/qa/bashlimits/gitrun.go:61` and `src-go/qa/ansible/run.go:111`, as they
stood before `a4304bbfb`.

**Class:** a QA gate that asks git about a directory it did not check is the top of its work tree.

**Hazard:** git answers for the work tree it finds from that directory. The gate passes over files it
never read, or fails and names the wrong cause.

**The reported behaviour is pinned too:** the gates' tests run them on a root inside another checkout and
expect a refusal that names both directories.

## Rule

- `project_qa_git_tree` (Go). In the QA module only `qa/internal/gittree` builds a git command. Its
  `Open` refuses a root that is not the top level git names, and names both. In the main module it
  judges the gate, `checkout-gate`: a package that asks `gitx`'s `Git` about a checkout and never for
  its top level is flagged.
- `qa-gate-bare-git` (bash). `scripts/qa-*.bash` runs no git without `-C`. The root comes from
  `checked_top` (`scripts/lib/checked-top.bash`), which refuses in the same way.
- `qa-suite-own-checkout-git` (bash). A test suite or gate does not ask git about `$REPO_ROOT`, the
  checkout it lies in, until `checked_top` has checked it.

**The next wider Go rule, not built:** every package of the main module. See "Decisions referred to
the owner".

**The next wider bash rule, not built:** every script. The scripts it would add judge no tree. "Scope
decision" gives the reason for each group.

## Proof

| Rule                              | Red                                                              | Command                                       |
| --------------------------------- | ---------------------------------------------------------------- | --------------------------------------------- |
| `project_qa_git_tree`, QA module  | `a4304bbfb`: 32 findings in 29 files, and the fixture's six      | `scripts/qa-go-qa.bash -t analyzers`          |
| `project_qa_git_tree`, main module | the gate as it stood before `96e5ba3d4`: 7 findings              | `go vet -overlay … -vettool=<driver> -project_qa_git_tree ./internal/checkoutgate/` |
| `qa-gate-bare-git`                | `203249f4e`: ten commands in 3 of the 63 scripts it reads        | `scripts/qa-patterns.bash`                    |
| `qa-suite-own-checkout-git`       | `b765f27d3`: 3 lines in 2 suites                                 | `scripts/qa-patterns.bash`                    |

Each red commit stands alone. The main module's part is the exception: `checkout-gate` was fixed first,
so its red run used the old file, and no commit of the tree shows it. Its fixture is kept.

**Green:** no rule finds anything at the tip, and every fixture still fires.

**Tests seen red before their fix:** `qa-ansible`, `qa-bash-limits`, `discovery`, `qaverdict`, the new
case in each of the three gates' shell suites, `checkout-gate`, the zero `Tree`, and the secret scanner's
copy inside another checkout. The other gates' tests were written with their fixes. For those the rule's
finding is the red proof.

## Independent search

[2026-12-23-gate-root-not-toplevel-search.md](2026-12-23-gate-root-not-toplevel-search.md), made by the
independent searcher before any rule existed. Its section "Which technique found what" says what
text search and reading each found that the other could not.

It found one shape the Go rule's first draft missed: git as the first word of a variadic argv
(`ghscopes`). The rule was widened to catch it before its red commit. The draft is not in the history.

**It left three areas open,** and the first conformance review added a fourth. Each was searched
afterwards, by text and then by reading what the text found:

| Area                                          | Instances found                                                       |
| --------------------------------------------- | --------------------------------------------------------------------- |
| The main Go module                            | `checkout-gate`                                                       |
| The test suites                               | `test-secret-scan.bash` once, `test-ccy-container-version-hook.bash` twice |
| The hook libraries' other callers             | `secret-scan.bash`, whose caller hands it a root                      |
| Python, workflows, every other script         | none                                                                  |

**Where the search stopped.** The last row is the last pass. Text search listed each git command there,
and reading each one added nothing new.

## Scope decision

| Part of the class sentence               | Detected                | Shown by                                                      |
| ---------------------------------------- | ----------------------- | ------------------------------------------------------------- |
| A Go gate handed a root                  | yes                     | fixture `testdata/qagittree`, and the 32 findings             |
| A Go gate that runs in its own directory | yes                     | the same: the rule does not ask where the directory came from |
| A shell gate                             | in part, by the bash rules | the fixtures, and the 13 lines. Not a `git -C` with an unchecked directory under another name |
| A gate of the main module                | yes, those the rule's table names | the fixtures, and the old `checkout-gate`            |
| git started in a form neither rule reads | no                      | listed under Toolchain and detector gaps                      |

| Finding of the search                                                                | Decision                                                                                                   |
| ------------------------------------------------------------------------------------ | ---------------------------------------------------------------------------------------------------------- |
| Rows 1 to 22                                                                         | Caught by the Go rule                                                                                      |
| Row 23, the `qa-bash-limits` wrapper                                                 | Outside: it runs no git. The gate it calls now refuses a root git does not top                             |
| `qa-ccy-merge-commits`, `qa-ccy-version-bump`, `qa-gitleaks`                         | Missed by the Go rule. The bash rule was written for them                                                  |
| `privatenames`, `pushgate`, `nestedscratch`, `ciscope`, `unsigned`, `ccyversionbase` | Caught by the Go rule                                                                                      |
| `pre-commit`, `commit-msg` and the libraries only they source                        | Outside: git starts a hook at the top level of the repository it judges, so the directory is the right one |
| `secret-scan.bash`, which other code also sources                                    | Missed: Python inside bash, which no rule here reads. Fixed by hand, with a test                           |
| `checkout-gate` in the main module (issue #789)                                      | Missed by the first Go rule. The rule was widened to it                                                    |
| The suites that ask about their own checkout                                         | Missed by the first bash rule. `qa-suite-own-checkout-git` was written for them                            |
| Deploy tools in `helpers/`, and `check-pinned-versions.bash`                         | Outside: they judge no tree. One deploys from the checkout it was started in, the other prints a report    |
| Workflow steps                                                                       | Outside: a step runs at the top of the checkout the runner made                                            |
| Suites' git in a repository they made themselves                                     | Outside: the suite made the directory a work tree's top level                                              |

The clause relied on (3.1): "If an independent search finds [Instances] the [Rule] missed, the [Class]
was drawn too narrowly and the [Rule] MUST be widened until it catches them."

For each row marked Outside (3.3, Part B): "If the excluded code **does not carry the [Hazard]**, the exclusion is
precision and is required by clause 3.1's upper bound."

## Sweep and count

| Rule or search                                  | Read                                         | Found | Left |
| ----------------------------------------------- | -------------------------------------------- | ----- | ---- |
| `project_qa_git_tree`                           | every package of the QA module               | 32    | 0    |
| `project_qa_git_tree`                           | `checkout-gate`, before its fix              | 7     | 0    |
| `qa-gate-bare-git`                              | the 63 `scripts/qa-*.bash`                   | 10    | 0    |
| `qa-suite-own-checkout-git`                     | those, and every `scripts/test-*.bash`       | 3     | 0    |
| Reading                                         | `secret-scan.bash`                           | 1     | 0    |

`qa-patterns` walks every shell file, but each rule reads only the files its `paths` name. The message of
`203249f4e` says "3 of 644" and is wrong in that: it was 3 of 63.

## Fixes

Each gate was examined and changed by hand, in small commits. None was changed by pattern, and no
finding was suppressed.

**One instance left without a fix here.** `qa-nokill-containerwatch` moved to the ccy repository, and its
copy here was deleted with the move. Read there, it still does not check its root:
LongTermSupport/lts-agentic-ccy#308. The kit's `discovery` had the same defect and now refuses such a
root.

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

**The next wider rule**, over every package of the main Go module. It would match the tools that ask git
about a directory that is rightly not a top level, such as the shell prompt's. The bullet of section 4:
"Leaving a [Rule] narrower than an independent search under clause 3.1 showed it should be, where the
reason is that the wider check is harder to build without [False positives] rather than that the
[Hazard] is absent from what it would add."

- **Fixed there:** 1. **Remaining:** 0.
- **Cost of the narrower rule:** a new gate in the main module is read only once its package is added to
  the rule's table.
- **The rule's state:** merged and blocking over the gates it does read. Nothing it reads is excused.
- **What to try next:** a gate type in the main module that holds a checked directory, as `gittree` does
  in the QA module. The rule could then ask for the type, not for a table.

## Permanence

All three rules block in `qa-changed.bash` and `qa-all.bash`. CI runs those two:
`.github/workflows/qa.yml` starts `qa-changed.bash` in diff mode on a `ci/` branch, and `qa-all.bash` on a
release or on a change to what judges everything. A change to `checked-top.bash` runs the suites that
name it.

## Toolchain and detector gaps

- **Not seen by the Go rule:** an argv built element by element, a program held in a variable, git run
  under another name, and in the main module a gate missing from its table or one that asks for the top
  level without comparing it.
- **Not seen by the bash rules:** a `git -C` with a directory nobody checked under a name other than
  `REPO_ROOT`, git run through a variable or by its path, git handed to another program, and Python
  inside bash.

## The original defect

`qa-bash-limits` and `qa-ansible` now refuse a root inside another checkout, exit 2, naming both
directories. Their tests reproduce the report.

## Conformance review

**The order of work.** This record was first committed after the Go fixes, in `df7a2a418`. The search did
come before the rules, but the scope decision was written after the sweep. That cannot be repaired.

**First review,** of the work at `59d371ad2`
([2026-12-23-gate-root-not-toplevel-review.md](2026-12-23-gate-root-not-toplevel-review.md)): the red and
green runs reproduce, and the remediation did not conform yet.

| Finding | What resolved it                                                                                     |
| ------- | ---------------------------------------------------------------------------------------------------- |
| W1      | The Go rule widened to `checkout-gate`, red on its old file. The referral says what remains          |
| W2      | The printed-line gap closed; `qa-suite-own-checkout-git` added; the other scripts classified         |
| W3      | `secret-scan.bash` checks the root it is given, test first. The sentence now covers hooks only       |
| W4      | Reported under Fixes                                                                                 |
| W5      | `d3a1cfc72`: `Cmd` on a zero `Tree` panics, test first                                               |
| W6      | The areas left open were searched, and the last pass is named under Independent search               |
| R1, R2  | The counts say what each rule reads                                                                  |
| R3      | Stated above                                                                                         |
| R4      | The scope table says "in part"                                                                       |
| R5      | The headings are filled                                                                              |

**Second review:** pending.
