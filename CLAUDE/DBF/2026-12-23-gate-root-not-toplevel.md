# DBF record: a gate that asks git about a root it did not check (issue #752)

**State: part one of two, finished with [part two](2026-12-25-gate-root-not-toplevel-part-2.md).** The
specification lets a remediation come in several changes (section 4). This part fixed the gates, the suites,
`scripts/` and the Go tools, with rules that reported and did not block. Part two (issue #791) widened the
rules, fixed every other instance and made the rules block. The text below is as it was when part one landed;
its count of 49 was too low, as part two shows.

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
- **Calibration:** reporting until issue #791, then blocking. No inline suppression.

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

What is known to be missed. Each form is a case of issue #791, where the rules are widened to it. The third
review found the ones marked (3) with probe files, and saw no live instance behind them.

- **Go, the QA module:** an argv built element by element; a program held in a variable; git under
  another name.
- **Go, the main module:** a package that calls `CheckTop` on another directory, or after its other
  questions.
- **Go suites:** git behind a helper that takes the words, or in a command held in a variable; a top level
  asked for and not compared; the reading forms of `config`, `tag`, `branch`, `remote` and `worktree` (3).
- **Bash:** a `git -C` with an unchecked directory under a name other than `REPO_ROOT`; git through a
  variable or by its path; git handed to another program than `xargs`; a line that starts with `> `; git
  in backticks, in a `case` arm after its `)`, or written `'git'` (3); git with no `-C` in a suite after a
  `cd` (3).
- **Python suites:** a directory under a name not worked out from `__file__`, or worked out from it in a
  function, a class or an `if`, or imported (3); a command built elsewhere than in the call; `args=`, a
  shell string, `--git-dir`, and no directory at all (3).
- **Not read by any rule:** Python outside `tests/`; plan scripts; `run.bash`; the extensionless scripts in
  `scripts/`, for git with no `-C` (none runs git today); bare git in the 22 bash
  files below `scripts/`, except what `qa-suite-own-checkout-git` reads (3).

**The next wider rule, not built yet:** the plan scripts, `run.bash` and Python outside `tests/`. That is
issue #791, the next unit of work.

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
says its own result is weaker for that folder. It still found new instances, so a third technique is owed
(3.1). It is part of issue #791. Until then the count of 49 is not corroborated.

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
| The play ledger, the freshness fetch, the hooks-path handler | They carry the hazard and no rule reads them. Fixed by hand, with a test each; the rule is issue #791 |
| 46 places in plan scripts, and two in `run.bash` | They carry the hazard. Fixed, and the rules widened to them, in issue #791 |
| `checkout_files` in `helpers/self_update/affected_plays.py` | Set aside there as a check. It is none with `GIT_DIR` set, as the fifth review showed. Fixed in issue #791, with the rule for Python outside `tests/` |
| Its section "Outside the class" | Outside, each for the reason given there |

**Two more, from the reviews and the issue tracker**

- `secret-scan.bash` holds Python inside bash. `qa-suite-own-checkout-git` now reads that list form there.
- `checkout-gate` (issue #789) is read with the rest of the main module.

The clause relied on for each widening (3.1): "If an independent search finds [Instances] the [Rule]
missed, the [Class] was drawn too narrowly and the [Rule] MUST be widened until it catches them."

For each row marked Outside (3.3, Part B): "If the excluded code **does not carry the [Hazard]**, the exclusion is
precision and is required by clause 3.1's upper bound."

The rows sent to issue #791 are not outside. An earlier form of this record called them so, and that
was wrong: "If the excluded code **carries the [Hazard]**, the exclusion is [Suppression] and is forbidden
to the [Practitioner]" (3.3, Part B). The clause relied on is section 4's: "A remediation MAY be delivered
across several changes where the volume warrants it, **provided the [Rule] does not become [Blocking] until
every [Instance] is fixed**". There is one class, so that holds for the four rules here as well as for the
wider ones: none blocks before issue #791 has fixed the last instance.

## Sweep and count

| Rule or search | Read | Found | Left |
| -------------- | ---- | ----- | ---- |
| `project_qa_git_tree` | every package of both Go modules, tests included | 32, 7 and 31 | 0 |
| `qa-gate-bare-git` | the 83 scripts | 10 commands, then 3 more scripts | 0 |
| `qa-suite-own-checkout-git` | gates, suites, hook scripts and libraries | 4 lines | 0 |
| `suite-git-root-unchecked` | every Python file under `tests/` | 5 suites | 0 |
| Reading | `secret-scan.bash`, the ledger, the freshness fetch, the hooks-path handler | 4 | 0 |
| The second search | plan scripts and `run.bash` | 48 | 48, issue #791 |
| The fifth review | `helpers/self_update/affected_plays.py` | 1 | 1, issue #791 |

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
- The play ledger records a failure, not the other checkout's commit. It, the freshness fetch, the
  hooks-path handler and `secret-scan.bash` ask git without `GIT_DIR` and `GIT_WORK_TREE`.
- `check-pinned-versions.bash` asks git nothing. It reads its own checkout.

**`mark-branches-superseded.bash` changed for its caller:** it works on the checkout it lies in, no longer
on the one the caller stands in. `test-release.bash` checks that it refuses a copy.

**`disk-triage` and `release-plan` refuse a plain subdirectory** of their own repository, where git's answer
was right before. Both say so in their help. The release workflow starts `release-plan` at the top.

**A checked root with `GIT_DIR` set.** With `GIT_DIR` or `GIT_WORK_TREE` in the environment git calls any
directory the top level, so `checked_top` and `gittree.Open` accepted a copy. git sets `GIT_DIR` itself for
a hook in a linked worktree. Both now ask again without the two variables and refuse when git finds
another repository, test first. The main module's `gitx` drops them for every command.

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

One instance is in code this project may not change: `CLAUDE/Plan/mkplan.bash` belongs to the hooks daemon,
which replaces it on every upgrade. Its fix belongs there, as hooks-daemon #1148. "An [Instance] in code the [Practitioner] is not
permitted to change is reported the same way, as a blocked decision with its count" (section 4). Count: 1.

The other 48 are to be fixed in issue #791, not accepted. Leaving any of them there would need the owner:
"Accepting a known [Instance] as unfixed for any reason" (section 4).

## Permanence

**Not permanent yet: the four rules report.** Each prints one `REPORT` line per finding and fails nothing.
`qa-changed.bash` and `qa-all.bash` show those lines under the passing line of the check:

| Rule | Where it reports | What makes it block |
| ---- | ---------------- | ------------------- |
| `qa-gate-bare-git`, `qa-suite-own-checkout-git` | `qa-patterns.bash`, and the semgrep check of `qa-changed.bash` | its row leaves `reportingRules` (`src-go/qa/internal/semgrepreport`) |
| `project_qa_git_tree` | `qa-go-qa.bash`, after the blocking run and under the same lock | it moves from `Reporting` to `All` (`src-go/qa/rules/table.go`) |
| `suite-git-root-unchecked` | the unit test's error output | its sweep asserts that it found nothing |

The rules' own fixtures and tests do block: a rule that stops finding what it should fails the gate.

All four run in `qa-changed.bash` and `qa-all.bash`. CI runs those two:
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

**Third review,** of the work at `f8ddec32f`
([2026-12-23-gate-root-not-toplevel-review-3.md](2026-12-23-gate-root-not-toplevel-review-3.md)): every red and
green run reproduces, every check it switched off failed its own tests, and the remediation did not
conform.

| Finding | What resolved it |
| ------- | ---------------- |
| 1, the 48 sites | This record claims part one only, and its rules report. Issue #791 fixes the sites |
| 2, Python outside `tests/` | The same issue, by name |
| 3, the list of what is missed | Every form the review found is listed, and the two false sentences are gone |
| 4, `GIT_DIR` | The commit after `e150795cf`, test first |
| 5, `disk-triage` and `release-plan` | Said in their help and under Fixes |
| 6, the release tools | The refusal's text, `--help`, and a test of `mark-branches-superseded.bash` |
| 7, saturation | A third technique is owed in issue #791, and the count is called uncorroborated |
| 8, the late scope decision | Cannot be repaired |

**Fourth review,** of the work at `27b00afad`
([2026-12-23-gate-root-not-toplevel-review-4.md](2026-12-23-gate-root-not-toplevel-review-4.md)): the new
tests are red and green as recorded, the three shared checks could not be fooled, and part one did not
conform with rules that block.

| Finding | What resolved it |
| ------- | ---------------- |
| 1, blocking rules beside 48 open sites | The four rules report until issue #791 |
| N1, four checks that `GIT_DIR` fools | Red in `4edb1127f`: head_commit, fetch, the handler and the secret scan each accepted a copy. The next commit fixes them |
| N2, `mkplan.bash` | Listed as a blocked decision |
| N3, two sentences that claim too much | Reworded. No rule reads the extensionless scripts in `scripts/` for git with no `-C`; none runs git |

**Fifth review,** of the work at `2c3a6666a`
([2026-12-23-gate-root-not-toplevel-review-5.md](2026-12-23-gate-root-not-toplevel-review-5.md)): section 4 allows
the form, no rule blocks, and nothing that blocked before is weaker. It asked for two corrections before the
landing.

| Finding | What resolved it |
| ------- | ---------------- |
| F1, a passing run hides what the rules found | Red in `59629e84e`. Both runners now show the `REPORT` lines |
| F2, `checkout_files` accepts a copy when `GIT_DIR` is set | Older than this work, so it joins issue #791 with its red case. The count is 49 |
| F3, the Go reporting run was outside the lock and the pinned toolchain | It runs under both, and has tests |
| N3, the extensionless scripts | Named under Not caught |

**Sixth review, confirming,** of the work at `2fbb099f2`
([2026-12-23-gate-root-not-toplevel-review-6.md](2026-12-23-gate-root-not-toplevel-review-6.md)): "Part one may
land as part one." Its one finding, a wrong function name in issue #791, is corrected there.

**After the sixth review** the first CI run of the landing was red: the linter named five faults in this work,
one of them real (a report line that could not be printed still exited 0), and the gate
`path-run-import-unbootstrapped` named three suites. The tests had been run before the push; the linter and that
gate had not. What stops it: every part of the gate that a branch changes is run whole before its landing is
pushed.
