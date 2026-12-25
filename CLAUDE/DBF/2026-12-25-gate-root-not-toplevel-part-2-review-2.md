# Conformance review of part two, second round (issue #791)

The reviewer's report, word for word, without its lists of programs and of its own refused call. It read the text and
tree this branch had before its last two commits; `fccc26a6c` is that state and was not published. What was done about
each finding is in the [record](2026-12-25-gate-root-not-toplevel-part-2.md).

**Verdict: does not conform (spec 1.1.0): two High findings, and the Go runs are unverified (hook refusal).**

Record = `CLAUDE/DBF/2026-12-25-gate-root-not-toplevel-part-2.md`.

**Findings**

1. High, work+record, 3.1/§4. Record:93,112. No rule reads plan scripts for the caller's `GIT_DIR`:
   `script-repo-in-caller-git` covers only `scripts/**/*.bash` (`.semgrep/bash-conventions.yml:1406`). Row 33 is fixed in
   `_planlib.inc.bash:294`, not referred. Resolve: add the rule, or refer it.
2. High, work+record, 3.1. Record:98-99 says `disk-triage` linked worktrees are caught by a widened rule. They are not:
   `src-go/qa/rules/gittree.go` reports only a package that never calls `CheckTop`, and
   `internal/disktriage/worktrees.go:53` already did. Resolve: widen or refer the Go rule; correct the placing.
3. Medium, work, 3.1. `bash-conventions.yml:1398` misses `git --git-dir="$r" init`, a quoted `-c` value, and an unset only
   inside a function. It wrongly flags `git commit -qm init >…`, an `echo` naming `git clone`, and the two variables unset
   in the other order.
4. Medium, work+record, 3.1. `bash-conventions.yml:1374` misses `pushd`, a second variable name, and use in another file
   than the assignment. It flags a message naming `git -C $r`. Record:62 and `CLAUDE/QA.md` do not give the one-file limit.
5. Medium, work+record, 3.1/3.4. The Python rule accepts `-C "."`. `3edda5061` used that to turn
   `.semgrep/exit-count.py:59,108` green. It is a fixture, but no sentence says so. The record gives 9 lines in 5 files
   (found: 11 in 6) and omits that file from the 98.
6. Medium, record. Record:29-30 says suites test "each repaired tool"; record:184 says several have no test.
7. Low, record. Record:147 "one line each" is false (`test-self-update-cycle.bash` gained about 26). Record:42 "every
   script in `scripts/`" is only `*.bash`.

**Round one**

- Resolved: 1 (mirror fixed, red and green seen), 3 (fourth search; its end is settled), 4, 5, 7, 9 (quotes verbatim), 10.
- 2: referred (#792); owner decision pending.
- 6: list added and sums to 98; see finding 5.
- 8: partly; see findings 1 and 2.

**Runs (red → green at `fccc26a6c`)**

- `test_git_top`: `bb57a6cb7` 19 report lines in 7 files (OK, report-only); `5df04651e` 1 of 23 FAILED, 3 lines → 23 OK.
- `071ff5985`: its own test 20 OK; `3edda5061`'s rule over that tree, 11 lines.
- `qa-patterns.bash`: `5cc3bd321` 22/651 files failed → 651 OK.
- `test_build_cycle`: 1 of 44 failed → 44 OK.
- `test_git_history`: `c9e2d9608` 3 of 12 failed → 12 OK.
- `test-gh-alias-wrappers.bash`: 4 failed → 70 passed, 0 failed.
- Go `4ed4ed50d` and Go green: **not run, unverified**.
- Also unverified: the other behaviour reds, `a10d2540a` (run in round one), #792 and the upstream reports.

**Note:** the record discloses that `bd3492f65` used an inline program after a guard refusal.
