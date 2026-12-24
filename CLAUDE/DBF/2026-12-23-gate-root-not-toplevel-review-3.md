# Third conformance review: a gate that asks git about a root it did not check (issue #752)

Judged: final commit `f8ddec32f`, base `origin/F44` (`7d5378f0e`); red commits `a4304bbfb`, `203249f4e`,
`b765f27d3`, `f7a7c05fa`; fixes `fab18fa9c`, `f8ddec32f`; the record, both search files, both earlier
reviews, issue #791. Method specification 1.1.0.

## Verdict

**The remediation does not conform.** Every red run and the green runs reproduce, and the checks I
mutated are covered by tests. It fails on what is left and how it is recorded: instances that carry the
hazard are left without an owner's decision (1), instances fixed by hand have no rule (2), and the list
of what the rules do not read is incomplete although the record calls it closed (3).

## Reproduction

In a detached worktree of my own, through the entry points.

| Commit | Run | Result |
| --- | --- | --- |
| `a4304bbfb` | `qa-go-qa.bash --no-wait -t analyzers` | exit 1, 32 findings in 29 files, as recorded |
| `203249f4e` | `qa-patterns.bash` | exit 1, 10 commands in 3 gate scripts, as recorded |
| `b765f27d3` | `qa-patterns.bash` | exit 1, 3 lines in 2 suites, as recorded |
| `f7a7c05fa` | analyzers | exit 1, 31 findings: 26 in the main module, 5 in QA suites (7 of the 26 in `checkoutgate`) |
| `f7a7c05fa` | `qa-patterns.bash` | exit 1, 3 scripts (`check-pinned-versions`, `mark-branches-superseded`, `release`) and 1 suite line |
| `f7a7c05fa` | `python3 -m unittest tests.helpers.test_git_top` | exit 1, 5 suites |
| `f8ddec32f` | analyzers; `qa-patterns.bash`; the Python rule | all exit 0; 648 files; 5 tests |
| `f8ddec32f` | `go test ./rules/ -run GitTree` | pass, so the Go fixtures fire |

Answer to "red with those counts, green at the end": yes.

## Findings

### 1. Work. Blocking. 48 sites that carry the hazard are left, with no owner's decision

`CLAUDE/DBF/2026-12-23-gate-root-not-toplevel.md`, "Scope decision" (the row for plan scripts and
`run.bash`, and the paragraph "The last two rows ... do carry the hazard"), "Sweep and count" (48 left)
and "Decisions referred to the owner: None".

**The specification does not permit this.** The independent search lists these sites as "In class". The
record says they carry the hazard. No clause 3.3 Part B sentence exists or can be written:

> If the excluded code **carries the [Hazard]**, the exclusion is [Suppression] and is forbidden to
> the [Practitioner], however many or few [Instances] it removes. (3.3 Part B)

Section 4 lists among the decisions that MUST go to whoever owns the codebase:

> Accepting a known [Instance] as unfixed for any reason.

and says "No [Instance] may be knowingly left unfixed at the end without the [Owner]'s decision."

- The record relies on "where a class ends is the practitioner's decision". That covers naming the class,
  not leaving known hazard-carrying instances. The boundary "QA gate" is also not held: `release.bash`,
  the Go tools, the play ledger and the hooks handler are not gates, and were widened to or fixed.
- "Not QA gates, and most plan scripts belong to finished plans" is not a hazard sentence. `run.bash` is
  not a plan script: by the search and the issue, `fd_checkout` changes a clone's remote, branch and files
  (the search marks both `run.bash` sites "unsure", needing an enclosing repository).
- No clause 3.2 gap applies: the same semgrep and unit-test hosts can read these files.
- Issue #791 is open with no comment. Its body asks "To decide first: whether finished plans' scripts are
  worth changing at all". That is an open question, not a decision. A snippet in an issue is a record of
  the case, not a rule seen red.

Resolve: fix the sites and widen the rules to them; or put the section 4 bullet to the owner with the
count, what stopped the fixing and its cost, record the answer, and until then do not claim conformance.

### 2. Work. High. Instances fixed by hand, and Python outside `tests/` has no rule and no route

`helpers/play_ledger/repo.py:57`, `helpers/play_ledger/git_history.py:43`,
`.claude/hooks/handlers/session_start/hooks_path.py:44`. The record: "Not gates, but they record or judge
by git's answer. Fixed by hand, with a test each."

> Fixing those [Instances] by hand does not discharge the
> widening: they are still [Instances] the [Rule] missed (3.1)

No rule reads any of the three: `suite-git-root-unchecked` reads `tests/` only. No owner decision and no
clause 3.2 gap is recorded. "Not caught" reads "Python outside `tests/`, plan scripts and `run.bash`
(issue #791)", but issue #791 does not mention Python outside `tests/` (apart from the plan folder's
sites). Resolve: widen to first-party Python, prove red on these originals, or refer it.

### 3. Work and report. High. "Not caught" is not complete, and two documented sentences are wrong

The record says "This list is closed". I fed the rules probe files; none of the following is reported and
none is listed.

| Rule | Not reported |
| --- | --- |
| `project_qa_git_tree`, test files (`src-go/qa/rules/gittree.go`, `gitWrites`) | `config --get`, `tag --list`, `branch --show-current`, `remote get-url` through `proc.OS`, in an unchecked root (`ls-files` in the same function was reported) |
| `qa-gate-bare-git` | git in backticks; in a `case` arm after `)`; the quoted word `'git'` |
| `qa-gate-bare-git`, paths | everything below `scripts/`: `scripts/lib/`, the hook libraries, and extensionless scripts |
| `suite-git-root-unchecked` | a local variable or class attribute worked out from `__file__`; a name assigned under a module-level `if`; an imported root; `args=[...]` with `cwd=`; a shell string; `--git-dir` with `--work-tree`; no `cwd` at all |
| `qa-suite-own-checkout-git` | plain `git` in a bash suite after a `cd` to its checkout: no rule reads bare git in a suite |

- The `gitWrites` exemption rests on "a test only does that in one it made". For the read forms of
  `config`, `tag`, `branch`, `remote` and `worktree` that is false. "A sentence that cannot be confirmed
  is a sentence that cannot be written" (3.3 Part B).
- `CLAUDE/QA.md` "suite-git-root-unchecked" says only a name "not worked out from `__file__`" is missed. A
  function-local name worked out from `__file__` is missed too (`tests/helpers/test_git_top.py`,
  `_from_file` reads module-level statements only).
- The record's "the 83 scripts in `scripts/` that are not test suites" is the top level only; 22 more
  `.bash` files lie below it.

I saw no live instance behind these rows in the narrow searches I made; that is not a sweep. Resolve:
widen with fixture lines, or list each form with its sentence (3.3 Part B) and drop "closed".

### 4. Work. Medium. The checks pass in a copy when `GIT_DIR` is exported

`scripts/lib/checked-top.bash:13`, `tests/helpers/git_top.py`, `src-go/qa/internal/gittree`. With
`GIT_DIR` set and no `GIT_WORK_TREE`, `rev-parse --show-toplevel` answers with the current directory.
Reproduced with a directory inside an outer repository:

| Check | plain | `GIT_DIR` = the outer repository's |
| --- | --- | --- |
| `checked_top` (bash) | refused, exit 2 | accepted, exit 0 |
| `checked_top` (Python) | refused | accepted |
| `qa-bash-limits --root` (gittree) | refused | accepted; it went on to read the allowlist |

git itself sets `GIT_DIR` for a `pre-commit` hook run in a linked worktree (seen). `hostgit.CheckTop` was
not tried. It is not in "Not caught". "Each fix MUST address the [Hazard] rather than the [Rule]." (3.4)
Resolve: drop `GIT_DIR` for the question and what follows, or refuse when it is set and names another
repository, with a test; or record it under 3.3 Part B or section 4.

### 5. Work and report. Medium. `disk-triage` now refuses a subdirectory, and so should `release-plan`

`src-go/internal/disktriage/worktrees.go:56` (the current directory is the default `--repo`, `app.go`);
`src-go/internal/release/release.go:106`. Reproduced for `disk-triage`: in `repo/docs` of a repository
with nothing around it, it exits 1, "is not the top level of its work tree"; at the top it goes on.
Worktrees are its only listing, so the whole command stops. `release-plan` asks the same check about its
current directory (read, not run). git's answer in a plain subdirectory is for the right repository, so
this is a change beyond refusing a wrong root. "Who starts a gate below the top level" names only
`qa-bash-limits` and `qa-gitleaks`, and "What a tool does now" speaks only of `--repo` and of a copy inside
another checkout. The report's Fixes heading has to say what was changed. Resolve: resolve the default to
the repository's top when nothing encloses it, or say in the usage text and the record that both must be
run at the top.

### 6. Work. Low. Refusal text, `--help`, and an untested check in the release tools

- `release.bash` and `mark-branches-superseded.bash` change to their own checkout first, yet the refusal
  says "run it from the top level of the tree to judge" and speaks of "the gate". Running it from
  elsewhere cannot help.
- `release.bash --help` now needs a git top level; in a plain directory it exits 1.
- `mark-branches-superseded.bash:299` has no suite. Replacing `checked_top` with `$PWD` there would leave
  every suite and rule green (reasoned: no suite runs it, and `git -C "${TOP}"` is a listed blind spot). I
  ran it once by hand: in a copy it refuses, in its own checkout it lists the retired branch. Clause 3.1
  asks the record to state whether the behaviour "is also pinned by a check a [Runner] executes".

### 7. Report. Medium. The search did not reach saturation

The second search found many new instances, and reading found some the text search had not.

> A
> second technique that turns up new [Instances] means a third is owed (3.1)

The record says "The second search is the last", and its own limit says the result is weaker for
`CLAUDE/Plan/`. No third technique is recorded. Resolve: run one, or state that the count is not
corroborated (3.4: "The count MUST be corroborated independently").

### 8. Report. Low

- The scope decision was written after the sweep. The record says so; it cannot be repaired.
- "Proof" gives commands but no output, and "Independent search" gives the per-technique split for the
  second search only (report template, clause 3.1).

## The second review's findings

| Finding | State |
| --- | --- |
| V1 suites | Resolved: red at `f7a7c05fa`, green now. The new rules' blind spots are finding 3 |
| V2 `release.bash` | Resolved; side effects in finding 6 |
| V3 referral | The main-module referral is gone. A referral is now owed for #791 (finding 1) |
| V4 `secret-scan.bash` | Resolved: the rule fires at line 242 of the file as it stood before `9c64275f0` |
| V5 printed lines | Resolved by the widened expression and fixture lines (not re-probed) |
| P1 search | A second independent search exists; saturation is finding 7 |
| P2, P3 counts and sentences | The sentences named there are gone; new ones are in finding 3 |
| P4 scope table | Resolved |
| P5 headings | Largely resolved (finding 8) |

## What else behaves differently, and was found sound

- `release.bash`, `mark-branches-superseded.bash`: git commands got `-C` on the checked root; in the diff
  I saw no other change of effect beyond those above and the dropped "probe.bash missing" line. That
  `mark-branches-superseded` and `check-pinned-versions` now act on their own checkout is more than a
  refusal; the record states it.
- `hostgit.CheckTop`: the code passes a symlink to the top; in the callers I read it comes before the
  other questions on that directory.
- `play_ledger`: `--show-prefix HEAD` refuses a subdirectory; `check_freshness.py` catches the new
  `ValueError` (its `except Exception` around `fetch`).
- `hooks_path.py`: it now reports "could not check" for a directory below a top.

## Mutations

Each check was switched off and its own tests run; all failed, and the unmodified bash suites passed:
`checkoutgate`, `release` (`Decide` and `notes`), `watchlist` (sync and runs), `disktriage`,
`hostgit`'s same-file comparison, `release.bash`, `qa-gitleaks`, `qa-ccy-version-bump`,
`qa-ccy-merge-commits`, `secret-scan`, `head_commit`, `fetch`, and `tests/helpers/git_top.py`.

## What I ran, and what I did not check

Ran: the table under Reproduction; the mutations; `test-check-pinned-versions.bash` (pass); probe files for
the rules; the `GIT_DIR`, `disk-triage` and release-tool probes in temporary repositories.

Not checked:

- The `hooks_path.py` tests and `test_hidden_git_mutation.py`: my worktree has no hooks-daemon
  dependencies and I did not install any. That the first pins its guard is from reading it.
- `qa-changed.bash`, `qa-all.bash`, CI runs, and the routing claims under "Permanence" beyond the
  `tests/*.py` row.
- That tests were red before their fixes; the kit's `discovery` and `lts-agentic-ccy#308`.
- One process-substitution probe line for the bare-git rule (refused by a guard and dropped).

Guard refusals met: a switch of commit written inside a compound command, re-run as one plain command;
the secret-path guard on probe commands it could not parse, rewritten or split as it advised; a relative
output path, replaced by an absolute one; and the first attempt to write this file, whose prose quoted a
git command, reworded. No file-writing tool was available, so this file was written with a shell heredoc.

My worktree `untracked/worktrees/rev3-752` is left detached at `f8ddec32f`: tracked files unchanged, eight
untracked `untracked-*.txt` run logs at its root and probe files under its `untracked/` directory.
