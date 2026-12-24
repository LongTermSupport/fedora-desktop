# Sixth review, confirming: the reporting form (issue #752)

## Verdict

**Part one may land as part one.** The fifth review's F1, F2 and F3 are resolved. One low report finding remains, in #791; it does not hold the landing. Part one still claims no conformance, and #791 carries the rest.

Judged: `2fbb099f2`, with red commit `59629e84e`.

## 1. F1: a passing run now shows the findings

- At `59629e84e`, the named `go test` fails in `all`, `changed` and `patterns`. `reportdriver` has no tests there, and `internal/semgrepreport` passes.
- At `2fbb099f2`, all five packages pass. The `reportdriver` tests arrived with the fix, so they have no red run.
- By reading, `qa-changed` takes report lines from merged stdout and stderr. `qa-all` takes them from the Go gate's output and the helper tests' stderr, and streams the patterns stage. The helper runner does not buffer test output.
- I found no lost finding in a passing check. A failing `go-qa` stops the script before the reporting run, which the texts describe as running after it.
- I found no forged verdict: each extracted line starts with two spaces and `REPORT`, and stops at a newline.

## 2. F3: the Go reporting run

With one violation planted in each language, `reportdriver --over` printed one `REPORT project_qa_git_tree` line and exited 0. `test_git_top` printed one `REPORT suite-git-root-unchecked` line and passed. Both plants are removed.

`scripts/qa-go-qa.bash`, read only: the binary directory outlives `run_go_tool`, so the second `qa-lock` call has its binary. The reporting run is under the lock and the pinned toolchain, and its failure exits 2.

## 3. F2: moved to #791

**Permitted.** Section 4 allows delivery across several changes, "provided the [Rule] does not become [Blocking] until every [Instance] is fixed". No rule blocks, and the site is listed to be fixed, not accepted. The line's age is not what permits this.

The record, `CLAUDE/QA.md` and #791 agree on 49 (48 from the second search and 1 from the fifth review). `CLAUDE/GoProjectRules.md` gives no number and says nothing that conflicts.

## 4. Other checks

`2fbb099f2` changes nothing that another check blocks on. The changes to output are the reporting rules' line format and the lines shown under a passing check. A failing semgrep check that also has reporting findings shows them in the new format.

## Finding

**R1. Report. Low. #791, section 5, second box.** It says that `semgrepreport.Reports` goes once nothing reports. No such symbol exists. The functions are `ReportLine` and `ReportLines` in `src-go/qa/internal/semgrepreport/reporting.go`, and both runners call `ReportLines`. Correct the name in the issue.

## Not checked

- `qa-go-qa.bash`, `qa-patterns.bash`, `qa-changed.bash`, `qa-all.bash` and CI were not run.
- No whole Go module was tested.
- A control character such as a carriage return in a file name was not tried against the report lines.
- What the fifth review reproduced was not repeated.
