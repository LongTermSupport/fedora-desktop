# Fifth review, confirming: a gate that asks git about a root it did not check (issue #752)

Judged: final commit `2c3a6666a` on `fix-752-gate-root-not-toplevel`, the commits since the fourth review
(`4edb1127f`, `5cafe4038`, `2acf8d2fc`, `44f66503f`, `2c3a6666a`), the record and issue #791. Method
specification 1.1.0. What the third and fourth reviews reproduced stands and was not repeated.

## Verdict

**The form is permitted. Part one should not land as written yet.**

Section 4 allows it: "A remediation MAY be delivered across several changes where the volume warrants it,
**provided the [Rule] does not become [Blocking] until every [Instance] is fixed**". None of the four rules
blocks, and nothing that blocked before this remediation was weakened. Part one claims no conformance, which
is right: "A report that does not block is a **[Warning]**, and a [Rule] that only warns is not a [Defence]."
(section 1).

Two things should be corrected first:

1. The record, `QA.md` and #791 say the rules print what they find. In the two entry points that is mostly
   false (F1).
2. A fifth root check that `GIT_DIR` fools is in no list (F2).

Both are small. Neither needs the owner.

## Earlier findings

| # | State | Evidence |
| - | ----- | -------- |
| 1, blocking rules beside open sites | **Resolved** | All four report in every host (below). F1 is about where the report is seen |
| 2, Python outside `tests/` | Open, recorded for #791 | Named there with its three red cases. Permitted while the rules do not block |
| N1, four checks `GIT_DIR` fools | **Resolved for the four.** A fifth remains (F2) | Red and green below |
| N2, `mkplan.bash` | **Resolved, small gap** | Listed as a blocked decision with count 1. No upstream issue is named |
| N3, two sentences claiming too much | **Resolved, small gap** | "defends" is gone. The unread extensionless scripts in `scripts/` are named only in the fourth review's row of the record, not under "Not caught" or in `QA.md` |
| 7, saturation | Open, disclosed | The record says the count is not corroborated and owes a third technique in #791 (3.4) |
| 8, late scope decision | Open, disclosed | The record says the order cannot be repaired. "Proof" still gives commands without output |

### N1 reproduced

| Test | `4edb1127f` | `2c3a6666a` |
| ---- | ----------- | ----------- |
| `python3 -m unittest` on `test_repo` and `test_git_history` | 35 run, 2 failures (the two new ones) | pass (41 run with `test_git_top`) |
| `test_hooks_path.py`, under the daemon's interpreter as the gate runs it | 1 failed (the new one), 9 passed | 10 passed |
| `scripts/test-secret-scan.bash` | 81 passed, 1 failed (the new one) | 82 passed, 0 failed |

## Do the rules report and not block?

One violation per rule was planted in a detached worktree and removed afterwards.

| Host | Result |
| ---- | ------ |
| `scripts/qa-patterns.bash` | both bash rules printed as notes, `650 files OK`, exit 0 |
| `python3 -m unittest tests.helpers.test_git_top` | `REPORT suite-git-root-unchecked ...`, OK, exit 0 |
| `reportdriver` under `go vet -json`, go 1.27.5 and go1.26.12 | finding on stdout, exit 0 under both, so the wrapper's `"message":` match sees it |
| the semgrep check of `qa/changed` | its new test passes: a reporting finding gives code 0, a blocking one beside it code 1 |
| `scripts/qa-go-qa.bash` | read only, not run (the QA lock) |

Nothing is still blocking. The rules' fixtures and tests still block: the fixture self-test does not go
through the code that sets reporting findings aside, and `TestTheRule` and the analyzer tests still assert.

**Nothing that blocked before is weakened.** `rules.All()` holds the same 98 names as on `origin/F44`.
`.semgrep/bash-conventions.yml` differs from `origin/F44` only by the two added rules, and `reportingRules`
names only those two. A merge of the branch into `origin/F44` computes without conflict.

## New findings

### F1. Work and report. Medium. In the entry points a passing run drops the report

A wrapper run by hand prints. The two commands that accept a change mostly do not:

| Rule | `qa-changed.bash`, check passes | `qa-all.bash`, gate passes |
| ---- | ------------------------------- | -------------------------- |
| `qa-gate-bare-git`, `qa-suite-own-checkout-git` | dropped | shown (the patterns stage streams its output) |
| `project_qa_git_tree` | dropped | dropped |
| `suite-git-root-unchecked` | dropped | dropped |

- `src-go/qa/changed/run.go:358-362`: a passed check prints its summary line and the stage times only.
- `src-go/qa/all/gate.go:104-118` (`runHard`, the go gate) and `:151-177` (`runHelpers`): the captured
  output is used only on failure.

Reproduced with a temporary test in each package, since removed. `report(..., passed)` with a semgrep note
and with a go note printed `✓ semgrep: bash conventions` and `✓ go: go-qa` and nothing else. A full fake
`qa-all` run whose gate printed `⚠ go: reporting note PROBE` and passed showed `✓ suite-a: passed: 1`, with
the probe text on neither stream. The helper-test path was read, not run.

So a CI run in diff mode shows none of the four, and a full one shows only the bash two.

False as written:

- the record, "Permanence": "Each prints what it finds and fails nothing", and the table's "a note of
  `qa-patterns.bash` and of `qa-changed.bash`";
- `CLAUDE/QA.md:2608`: "A finding is printed as a note and fails nothing", true of a direct run only;
- #791, section 5: "they print what they find and fail nothing".

"**Why**: a [Message] that teaches nobody, because nobody sees it, is the same as no [Message]." (8.2).

Resolve, either way: have both runners show these notes under a passing line, with a test; or say in the
three places that a note is seen only when a wrapper is run by hand, in the patterns stage of `qa-all`, or
when the check fails for another reason.

### F2. Work and report. Medium. A fifth root check accepts a copy when `GIT_DIR` is set

`helpers/self_update/affected_plays.py:1087`, `checkout_files`, asks `--show-prefix` with an environment
(`_git_env`, line 1061) that keeps `GIT_DIR` and `GIT_WORK_TREE`. In a throwaway repository:

```text
plain    refused: is inside a git checkout, not the top of one
GIT_DIR  accepted: ['f']
```

The line is older than this branch. The second search accepted it as a check, before the third review showed
that `GIT_DIR` defeats that form, and the remediation did not return to it. The play ledger's `group_vars`,
`coupled_pins` and several suites read through it. It is not among the 48, not in #791 and not in the record.
No current caller was found that runs it with `GIT_DIR` set; that was not searched hard.

"Where the independent search finds [Instances] the [Rule] did not, **clause 3.1 governs**" (3.4), and "No
[Instance] may be knowingly left unfixed at the end without the [Owner]'s decision." (section 4).

Resolve: drop the two variables in `_git_env`, with a test as for the other four; or add the site to #791
and correct the count to 49.

### F3. Work. Low. The new step of `qa-go-qa.bash` runs outside the gate's controls

`scripts/qa-go-qa.bash:49-59` builds `reportdriver` and vets both modules after `qa-lock` has returned: no
QA lock, no reduced priority, and the machine's `go` instead of the toolchain line the script's own comment
says the gate runs on. It runs both modules whole even in diff mode. No test covers these lines, including
the exit 2 branches. No clause of the method turns on this.

## What I ran, and what I did not check

Ran: the four N1 tests at both commits; the plants above; `go test` for `qa/internal/semgrepreport`,
`qa/patterns`, `qa/changed` and, filtered, `qa/rules` (all pass); the probes for F1 and F2; comparisons with
`origin/F44`.

Not checked: `qa-go-qa.bash`, `qa-changed.bash`, `qa-all.bash` and CI; a whole-module run of `reportdriver`,
so "Green through the entry point" is not reconfirmed for the go rule here (the fourth review found no
finding in either module at `27b00afad`); `qa-hook-handlers.bash` as a whole; the earlier red runs; that
#791's sites are all there are.

No file-writing tool was available, so this file was written with a shell heredoc.
