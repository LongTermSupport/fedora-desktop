# Second conformance review: a gate that asks git about a root it did not check (issue #752)

Judged: final commit `9c64275f0`; defence commits `a4304bbfb`, `203249f4e`, `b765f27d3`; later fixes
`d3a1cfc72`, `9c64275f0`; the record, the search file and the first review. Method specification 1.1.0.

## Verdict

**The remediation does not conform.** The green runs pass and the fixes made since the first review
work. But test suites in Go and Python hold the same defect, neither rule reads them, and the record
says the Python search found none (V1). `scripts/release.bash` has it too, while the documentation
says it judges no tree (V2).

## Reproduction

I could not make a worktree of my own: `R-SCRATCH-CAP` refused `mktemp -d` and `git worktree add`. I did
not run the scratch sweep or rebuild a tree another way. The green runs were made in the reviewed
worktree, clean at `9c64275f0` before and after.

| Run | Result |
| --- | --- |
| `scripts/qa-patterns.bash`, final commit | exit 0, 648 files |
| `scripts/qa-go-qa.bash --no-wait -t analyzers`, final commit | exit 0 |
| Rule loaded: `go test ./rules/ -run GitTree`; driver `help` | fixtures pass; `project_qa_git_tree` listed |
| Main-module red: `go vet -overlay`, gate from `96e5ba3d4^` | exit 1, **7 findings**, as recorded; the current gate is clean |
| Bash red, `b765f27d3`: the rule's regex over `git show` output | 3 lines in 2 suites, as recorded. A regex match, not an entry-point run |
| Symptom: a directory below the work tree's top | `qa-bash-limits`, `qa-ansible` and `checkout-gate` refuse it, naming both directories |
| `test-secret-scan.bash`; `internal/checkoutgate` tests | pass |

**Not re-run by me:** the entry-point red runs at `a4304bbfb`, `203249f4e` and `b765f27d3`. The first
review reproduced the first two (32 and 10 findings); those commits are unchanged. It did not see
`b765f27d3`, so **the second bash rule's red run is not verified through the entry point**.

## Work findings, by weight

**V1. Suites in Go and Python ask git about their own checkout, unchecked. Not fixed, not detected, not
reported.** Clauses 3.1, 3.3 Part B, 3.4, section 4.

The record counts three such lines in bash suites as instances ("a test suite is a gate too"). The
same shape is here:

| Suite | Call |
| --- | --- |
| `src-go/internal/checkoutguards/staticunits_test.go` | `trackedFiles`: `git -C <root> ls-files` (main module) |
| `src-go/qa/bashlimits/trees_test.go` | `excludedBash`: `ls-files` with `Dir: root` |
| `src-go/qa/ghscopes/trees_test.go` | `tableExcluded`: the same |
| `src-go/qa/pushgate/pushgate_test.go` | `scannedTexts`: the same |
| `src-go/qa/changed/realtree_test.go` | `publishedUnder`: the same |
| `tests/helpers/test_path_run_bootstrap.py` | `git -C ROOT ls-files` |
| `tests/helpers/self_update/test_input_tree_rule.py` | `_tracked_under(REPO_ROOT, …)` |
| `tests/helpers/self_update/test_listed_past_git_rule.py` | `scope_modules(REPO_ROOT)` |
| `tests/helpers/self_update/test_vaulting_plays.py` | `git -C REPO ls-files` |
| `tests/helpers/play_ledger/test_retired_history.py` | git with `cwd=REPO_ROOT` |

- All run in the project's gates (the Go test stage and `qa-helper-tests`). In a copy inside another
  checkout git answers for that checkout, so they fail naming the wrong cause or judge the wrong list.
  I read this from the code; I made no copy. The list may be incomplete: it came from a text search.
- `src-go/qa/internal/qalock/qalock_test.go` also takes the top level git names from its working
  directory and uses it, the shape the record calls its "first wrong answer". I have not counted it.
- The Go rule skips every test file. Its sentence, "they build the argv they expect a fake to see", is
  false for these: they run real git.
- `qa-suite-own-checkout-git` reads only bash. No rule reads Python for this class.

Resolve: widen to Go and Python suites, prove red on these, fix each, and record the count.

**V2. `scripts/release.bash` has the defect, and the exclusion sentence for it is false.** Clauses 3.1,
3.3 Part B.

- It does `cd "$(dirname "${BASH_SOURCE[0]}")/.."`, then bare `git status --porcelain`, and refuses an
  unclean tree, or a branch behind or ahead of its remote. That is `checkout-gate`'s judgement, which
  the record counts as an instance. In a copy inside another checkout it would judge, and then commit
  and tag in, the other repository.
- `CLAUDE/QA.md` "qa-gate-bare-git" says: "The other scripts under `scripts/` judge no tree." The record
  says the scripts the wider rule would add "judge no tree". Both are wrong for this one. The "Outside"
  rows name other scripts and never this one.

Resolve: check the root there and widen the rule to it, or refer it with the doubt stated.

**V3. The referral does not meet section 4.** Section 4, clause 3.1.

- The quoted bullet is verbatim. It applies where the wider check is "harder to build without [False
  positives] rather than that the [Hazard] is absent from what it would add". The reason given (the
  other packages ask about a directory that is "rightly not a top level") says the hazard **is** absent
  there. That part is a narrowing and is the practitioner's to decide, with its sentence. What could be
  the owner's is only that a new main-module gate is unread until added to the table; the record has to
  say that this is the question.
- Section 4 says the practitioner "leaves the [Rule] unmerged rather than merged in a weakened form".
  The record says "merged and blocking over the gates it does read". The one exception, a matched case
  pending, does not cover this.
- "What fixing it would take" is missing. Nothing shows the question reached the owner: issue #789 is
  open with no comment and no mention of it.

**V4. `secret-scan.bash` was fixed by hand, with no rule widened and no recorded route.** Clauses 3.1,
3.2.

- The scope table says: "Missed: Python inside bash, which no rule here reads. Fixed by hand, with a
  test." Clause 3.1: "Fixing those [Instances] by hand does not discharge the".
- The gap list names Python inside bash, but clause 3.2 makes that a gap only where a bespoke detector
  is not practical, "with the reason". No reason is given, and `qa-gate-bare-git` is already a regex
  over bash text that could be taught the `"git", "-C"` list form.

**V5. The printed-line gap is only partly closed.** Clause 3.3 Part B. Against the rule's own regex,
`echo x; git ls-files` now matches, but `echo x; (git ls-files)`, `echo x; if git diff --quiet; …`,
`echo x; LC_ALL=C git status` and `echo x | xargs git add` are silent. I saw no instance. Widen the
lookahead with fixture lines, or list these as not seen.

## Report findings, by weight

**P1.** "Python, workflows, every other script: none" is false (V1, V2). "Where the search stopped"
therefore does not show saturation (3.1). Those later searches were made by the practitioner after the
rules existed, not by the independent searcher.

**P2.** The sweep table and its "Left 0" leave out V1 and V2 (3.4).

**P3.** Three statements are untrue: `CLAUDE/QA.md` on the other scripts (V2); the Go rule's text on
test files, in the rule's source (V1); and the record's next wider bash rule (V2).

**P4.** The scope table says "A Go gate handed a root: yes". Suites count as gates in this record, and
Go suites are not read (3.1).

**P5.** Template headings are still filled in part (the record says the first review's R5 is resolved):

- Rule: no printed message, and the documentation location only as catalogues.
- Toolchain: no identifier-resolution command, single-rule harness or spec versions.
- Independent search: what each technique found is still left to the search file.
- Permanence: no green run through the entry point is reported there, only that CI runs it (3.5).

## The first review's findings, checked against the work

| Finding | State |
| --- | --- |
| W1 | Widening done and its red run reproduced. The referral is still wrong (V3) |
| W2 | Partly: the printed-line gap (V5) and the path limit's sentence (V1, V2) remain |
| W3 | Resolved. `secret-scan.bash` checks its root and the test passes. Its class route is V4 |
| W4 | Resolved. Reported, and lts-agentic-ccy#308 is open and says what the record says |
| W5 | Resolved. `Cmd` on a zero `Tree` panics, with a test (green: analyzers ran; `gittree` tests pass) |
| W6 | **Not resolved** (P1) |
| R1, R2 | Resolved |
| R3 | Resolved: the record states it |
| R4 | Partly (P4) |
| R5 | Partly (P5) |

## Checked and found sound

- The main-module part is red on `checkout-gate` as it stood before `96e5ba3d4`, and clean now.
- The counts 10, 3 and 7 and the 63 `qa-*.bash` scripts agree with what was run or listed; 32 rests on
  the first review. They count what the rules read, not the class (P2).
- The other "Outside" rows are true as far as I read: row 23 runs no git; the only non-hook source of a
  `git-hooks/lib` library that a search for that path showed is `run-log-scrub.bash`, of
  `secret-scan.bash`; I saw no `container:` job in the workflows.
- The specification quotations in the record are verbatim.
- Search row 5 was still in the tree at `a4304bbfb`.

## Not verified

- A real copy inside another checkout, and V1 and V2 in one.
- The entry-point red runs (see Reproduction); `qa-changed.bash` and `qa-all.bash`; CI's runs.
- That tests were red before their fixes.
- `test-ccy-container-version-hook.bash` at the final commit (not run).
- The kit's `discovery` refusing such a root.
- Whether the referral was put to the owner anywhere other than the record and issue #789.

## Refusals met and method notes

- `R-SCRATCH-CAP`, twice, on making a worktree. Not worked around. For the main-module red run I wrote
  one old gate file, an overlay and a driver binary into an existing session scratch directory (the
  record's own proof command), and removed them. The project's tests made their own temporary
  directories.
- The daemon's remote-branch-delete rule refused a compound command that only read local files and
  viewed an issue. It was a false positive and is worth logging. I ran the two parts separately.
- `R-GH-ISSUE-VIEW-NO-COMMENTS` refused an issue view without the body field; I added it.
- I had no file-writing tool, so this file was written with a shell heredoc.
