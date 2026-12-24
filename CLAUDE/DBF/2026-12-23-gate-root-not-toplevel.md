# DBF record: a gate that asks git about a root it did not check (issue #752)

## Specification followed

Defence Before Fix method specification 1.1.0, the cached copy the refresh script printed.

## Toolchain

| Language | Guide | Rule host | Run by |
| -------- | ----- | --------- | ------ |
| Go | `go.md` | a project analyzer in `src-go/qa/rules` | the Go gate's `analyzers` stage, `scripts/qa-go-qa.bash` |
| Bash | `shell.md` | semgrep, `.semgrep/bash-conventions.yml` | `scripts/qa-patterns.bash` |
| Python | `python.md` | a unit test that reads the suites with `ast`; the project has two such rules already | `scripts/qa-helper-tests.bash` |

- **Entry point:** `qa-changed.bash` and `qa-all.bash` run all three, and so does CI.
- **Toolchain specification versions:** the project declares none.
- **Listing and identifier resolution:** no command. The catalogues are `CLAUDE/GoProjectRules.md` and
  `CLAUDE/QA.md`, with a heading per rule id.
- **Single-rule harness:** Go: `go test ./rules/ -run GitTree` in `src-go/qa`. Bash: the fixture
  `.semgrep/bash-conventions.bash`, which the gate checks before each run. Python:
  `python3 -m unittest tests.helpers.test_git_top`.
- **Calibration:** blocking, no inline suppression.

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

**A test suite counts as a gate.** Some suites judge the checkout they lie in, and they block.

## Rule

| Identifier | Reads | Flags | Documented in |
| ---------- | ----- | ----- | ------------- |
| `project_qa_git_tree` | both Go modules, tests included | git asked outside the seam that checks the root (`gittree.Open`, or `hostgit.CheckTop` in the main module) | `CLAUDE/GoProjectRules.md` |
| `qa-gate-bare-git` | the 83 scripts in `scripts/` that are not test suites | git with no `-C` | `CLAUDE/QA.md` |
| `qa-suite-own-checkout-git` | the gates, the 78 bash suites, `scripts/git-hooks/`, `scripts/lib/` | git asked about `$REPO_ROOT`, and the list form `["git", "-C", X]` | `CLAUDE/QA.md` |
| `suite-git-root-unchecked` | every Python file under `tests/`, 219 at this commit | git asked in a directory worked out from `__file__` | `CLAUDE/QA.md` |

**What each prints:**

- `project_qa_git_tree`: "git command built outside qa/internal/gittree: git answers for the work tree it
  finds from the directory, which is the root's only when the root is its top level; open the root with
  gittree.Open and build the command with the Tree's Cmd". A suite and a main-module package get the
  same reason and their own seam.
- `qa-gate-bare-git`: "git answers for the work tree it finds from the current directory, which may be
  another checkout around the one to judge. Take the root from checked_top …"
- `qa-suite-own-checkout-git`: "git asked about the script's own checkout, which nobody checked is its
  work tree's top level …"
- `suite-git-root-unchecked`: the file, line and directory, then "take the directory from
  tests.helpers.git_top.checked_top".

### Not caught

This list is closed. It is the last widening made here: what a later search finds goes to an issue with a
red case.

- **Go, the QA module:** an argv built element by element; a program held in a variable; git under
  another name.
- **Go, the main module:** a package that calls `CheckTop` on another directory, or after its other
  questions.
- **Go suites:** git behind a helper that takes the words, or in a command held in a variable; a top level
  asked for and not compared.
- **Bash:** a `git -C` with an unchecked directory under a name other than `REPO_ROOT`; git through a
  variable or by its path; git handed to another program than `xargs`; a line that starts with `> `.
- **Python suites:** a directory under a name not worked out from `__file__`; a command built elsewhere
  than in the call.
- **Not read by any rule:** Python outside `tests/`, plan scripts and `run.bash` (issue #791).

**The next wider rule, not built:** the plan scripts and `run.bash`. They are not QA gates, and most plan
scripts belong to finished plans.

## Proof

| Rule | Red | Command |
| ---- | --- | ------- |
| `project_qa_git_tree`, first form | `a4304bbfb`: 32 findings in 29 files, and the fixture's six | `scripts/qa-go-qa.bash -t analyzers` |
| `project_qa_git_tree`, `checkout-gate` | the gate as it stood before `96e5ba3d4`: 7 findings | `go vet -overlay … -vettool=<driver> -project_qa_git_tree ./internal/checkoutgate/` |
| `project_qa_git_tree`, suites and every main package | `f7a7c05fa`: 5 findings in the QA module, 26 in the main module | `go vet -vettool=<driver> -project_qa_git_tree ./...` in each module |
| `qa-gate-bare-git` | `203249f4e`: ten commands in 3 of the 63 gate scripts | `scripts/qa-patterns.bash` |
| `qa-gate-bare-git`, every script | `f7a7c05fa`: 3 of the 83 scripts | the same |
| `qa-suite-own-checkout-git` | `b765f27d3`: 3 lines in 2 suites; `f7a7c05fa`: 1 line, Python inside bash | the same |
| `suite-git-root-unchecked` | `f7a7c05fa`: 5 suites | `python3 -m unittest tests.helpers.test_git_top` |

Each red commit stands alone, with one exception. `checkout-gate` was fixed first, so its first red run
used the old file and no commit shows it.

**Tests seen red before their fix:** `qa-ansible`, `qa-bash-limits`, `discovery`, `qaverdict`, the new
case in each of the three gates' shell suites, `checkout-gate`, the zero `Tree`, the secret scanner's
copy inside another checkout, the ledger's commit and the freshness fetch. The other tests were written
with their fixes. For those the rule's finding is the red proof.

## Independent search

**First,** [2026-12-23-gate-root-not-toplevel-search.md](2026-12-23-gate-root-not-toplevel-search.md), made
by the independent searcher before any rule existed. It found one shape the Go rule's first draft missed:
git as the first word of a variadic argv (`ghscopes`). The rule was widened before its red commit.

**Second,** [2026-12-23-gate-root-not-toplevel-search-2.md](2026-12-23-gate-root-not-toplevel-search-2.md),
made by another independent searcher, who was given no rule. It covers the areas the first left open. My
own searches of them had missed the Go and Python suites and `release.bash`, so their result was wrong.

| Technique | What only it found, in the second search |
| --------- | ---------------------------------------- |
| Text search | the literal git calls, over areas too large to read |
| Reading | the ledger's two questions, whose call site has no word "git"; the fetch that runs before any check; that `--git-dir` and a derived `--show-toplevel` check nothing; the nine callers behind one site |

**Where the search stopped.** The second search is the last. It read every hit outside `CLAUDE/Plan/` and
says its own result is weaker for that folder.

## Scope decision

**The class sentence,** unchanged: a QA gate that asks git about a directory it did not check is the top of
its work tree.

| Part of the sentence | Detected | Shown by |
| -------------------- | -------- | -------- |
| A Go gate handed a root, or run in its own directory | yes, in the forms not listed under Not caught | fixture `testdata/qagittree`, and the 32 findings |
| A gate of the main module | yes, the same | fixtures, and the 26 findings |
| A shell gate | in part | the fixtures, and the scripts found. Not an unchecked directory under another name |
| A suite, in Go, bash or Python | in part, the same | the fixtures, and the findings of `f7a7c05fa` |

**Findings of the first search**

| Finding | Decision |
| ------- | -------- |
| Rows 1 to 22, `privatenames`, `pushgate`, `nestedscratch`, `ciscope`, `unsigned`, `ccyversionbase` | Caught by the Go rule |
| Row 23, the `qa-bash-limits` wrapper | Outside: it runs no git. The gate it calls refuses a root git does not top |
| `qa-ccy-merge-commits`, `qa-ccy-version-bump`, `qa-gitleaks` | Missed by the Go rule. `qa-gate-bare-git` was written for them |
| `pre-commit`, `commit-msg` and the libraries only they source | Outside: git starts a hook at the top level of the repository it judges |

**Findings of the second search**

| Finding | Decision |
| ------- | -------- |
| Six Go suites | In class, missed. The Go rule reads suites since `f7a7c05fa` |
| `release-plan` | In class, missed. The Go rule reads every main package since `f7a7c05fa` |
| Four Python suites, and a fifth it had set aside | In class, missed. `suite-git-root-unchecked` was written for them |
| `release.bash`, `mark-branches-superseded.bash`, `check-pinned-versions.bash` | Caught since `qa-gate-bare-git` reads every script |
| The play ledger, the freshness fetch, the hooks-path handler | Not gates, but they record or judge by git's answer. Fixed by hand, with a test each |
| 46 places in plan scripts, and two in `run.bash` | Not gates. Left, and listed in issue #791 |
| Its section "Outside the class" | Outside, each for the reason given there |

**Two more, from the reviews and the issue tracker**

- `secret-scan.bash` holds Python inside bash. `qa-suite-own-checkout-git` now reads that list form there.
- `checkout-gate` (issue #789) is read with the rest of the main module.

The clause relied on for each widening (3.1): "If an independent search finds [Instances] the [Rule]
missed, the [Class] was drawn too narrowly and the [Rule] MUST be widened until it catches them."

For each row marked Outside (3.3, Part B): "If the excluded code **does not carry the [Hazard]**, the exclusion is
precision and is required by clause 3.1's upper bound."

The last two rows of the second table do carry the hazard. They are outside because the class is QA
gates, and where a class ends is the practitioner's decision (section 4).

## Sweep and count

| Rule or search | Read | Found | Left |
| -------------- | ---- | ----- | ---- |
| `project_qa_git_tree` | every package of both Go modules, tests included | 32, 7 and 31 | 0 |
| `qa-gate-bare-git` | the 83 scripts | 10 commands, then 3 more scripts | 0 |
| `qa-suite-own-checkout-git` | gates, suites, hook scripts and libraries | 4 lines | 0 |
| `suite-git-root-unchecked` | every Python file under `tests/` | 5 suites | 0 |
| Reading | `secret-scan.bash`, the ledger, the freshness fetch, the hooks-path handler | 4 | 0 |
| The second search | plan scripts and `run.bash` | 48 | 48, issue #791 |

The 7 of `checkout-gate` are counted again in the 31: the wider rule asks for `CheckTop`, which it did not
call yet. The message of `203249f4e` says "3 of 644" and is wrong in that: it was 3 of 63.

## Fixes

Each gate, suite and tool was examined and changed by hand. In `release.bash` and
`mark-branches-superseded.bash` one pattern gave every git command its `-C`, and I read the whole result.
No finding was suppressed.

**What a tool does now in a copy inside another checkout:**

- `release.bash`, `mark-branches-superseded.bash`, `release-plan` and `disk-triage --repo` refuse, and name
  both directories.
- `watchlist` refuses a clone whose `.git` git cannot read. Its clones lie inside this checkout, so git
  would have fetched and moved this checkout instead.
- The play ledger records a failure, not the other checkout's commit.
- `check-pinned-versions.bash` asks git nothing. It reads its own checkout.

**`mark-branches-superseded.bash` changed for its caller:** it works on the checkout it lies in, no longer
on the one the caller stands in. It has no suite.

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

None. An earlier form of this record referred the packages of the main module that no rule read. The Go
rule now reads all of them but the prompt's two, so nothing is left to decide.

## Permanence

All four rules block in `qa-changed.bash` and `qa-all.bash`. CI runs those two:
`.github/workflows/qa.yml` starts `qa-changed.bash` in diff mode on a `ci/` branch, and `qa-all.bash` on a
release or on a change to what judges everything. A change to `checked-top.bash` runs the suites that
name it, and a change to any Python suite runs `suite-git-root-unchecked`.

**Green through the entry point:** `qa-patterns.bash`, `qa-go-qa.bash -t analyzers` and the Python rule
find nothing at the commit that holds this text. The landing merge's CI run is the full one.

## Toolchain and detector gaps

- The project has no command that lists its rules or resolves an identifier.
- What each rule cannot see is under Rule, "Not caught".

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

**Second review,** of the work at `9c64275f0`
([2026-12-23-gate-root-not-toplevel-review-2.md](2026-12-23-gate-root-not-toplevel-review-2.md)): the green
runs pass, and the remediation did not conform yet.

| Finding | What resolved it |
| ------- | ---------------- |
| V1 | `f7a7c05fa` reads the Go and Python suites, red. The next commit fixes each |
| V2 | The same for `release.bash` and every other script. The false sentence is gone |
| V3 | No referral is left: the rule reads the whole main module |
| V4 | `qa-suite-own-checkout-git` reads the list form in the hook libraries |
| V5 | The four forms are fixture lines, and match |
| P1 | A second independent search replaces my own |
| P2, P3, P4, P5 | The counts, the three sentences, the scope table and the headings are rewritten |

**Third review:** pending.
