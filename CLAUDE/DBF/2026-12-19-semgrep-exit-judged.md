# Defence Before Fix report: a JSON-mode semgrep run judged by its exit status (issue #706)

## Specification followed

The `defence-before-fix:dbf` skill could not be loaded: the plugin is enabled in the project
settings but is not installed in this session. The method followed is the one CLAUDE.md states
(name the class and its hazard, write the rule, prove it red, sweep, fix every instance, make it
blocking, then fix the original) and the shape of the project's earlier reports in this
directory (`2026-12-15-semgrep-raw-check-id.md`).

## Toolchain

Language: Go. Every program in this repository that runs semgrep is Go under `src-go/qa` (see
the search). Rule host: a `go/analysis` analyzer in `src-go/qa/rules`, registered in
`rules.All()` and run by go-qa-ci's `analyzers` stage of the Go gate (`scripts/qa-go-qa.bash`),
which `qa-changed.bash`, `qa-all.bash` and CI run, so a finding fails the gate. Harness:
`analysistest` over `testdata/semgrepexit`. Listing: `CLAUDE/GoProjectRules.md` (table row and
section `project_semgrep_exit_judged`) and the rule's doc string.

## Defect and class

Originating instance: `src-go/qa/ghscopes/scan.go`, `scan`: on `res.Code >= 2` it returned
`semgrep failed (exit %d)\n%s` with stderr only. qa-changed's argv-leak gate failed once with
the bare line `semgrep failed (exit 2)` and passed on a rerun.

Class: a function that runs semgrep in JSON mode and judges the run's exit status itself, so an
abnormal exit is reported by its status and stderr while the cause, which semgrep wrote into
the report's `errors`, is dropped.

Hazard: a gate failure that cannot be diagnosed. A transient fault (the issue's case) leaves no
trace, and a lasting one (a rule semgrep cannot load) sends the reader to rerun with flags
instead of reading the cause the run already produced.

## Rule

`project_semgrep_exit_judged` (`src-go/qa/rules/semgrepexit.go`). In a function holding the
constant `"semgrep"` and a JSON output flag constant, outside `semgrepreport` and test files, it
flags a comparison with, a switch on, or a copy into a variable of `proc.Result.Code`. Drawn at
the judgement, not at one spelling: either operand side, pointers, parentheses, tagless switch
cases, `--json`, `--json-output` and `--json-output=<file>`. Handing the status on as a value is
allowed, which is how `semgrepreport.ExitError` takes it.

Not caught, listed in the doc string and the catalogue: a run whose argv and judgement are in
different functions, a computed program name or flag, a status read through another type, and a
non-Go semgrep consumer (none exists). The next wider rule considered was package scope (any
`Code` comparison in a package that runs semgrep in JSON mode). It was rejected because the same
packages run git and judge git's status, which would be flagged with no hazard.

## Search

Every Go string constant `"semgrep"` used as a program name and every `--json` flag in Go
(`grep -rn '"--json'` over `src-go`), and every mention of semgrep in `scripts/`, `helpers/`,
`files/` and the workflows. Six JSON-mode runs, all in `src-go/qa`: `changed/checks.go`
(`runSemgrep`), `ghscopes/scan.go` (`scan`), `patterns/semgrep.go` (`scanIn`),
`readywait/scan.go` (`scanPython`), `sttrules/scan.go` (`scanLanguage`) and
`internal/semgrepreport/selftest.go` (`argv` and `judge`). The bash `scripts/qa-*.bash` that name
semgrep only build and run Go tools, and the two Python helpers that mention it run nothing. The
remaining semgrep runs are `--version`, in text mode, which the rule leaves alone.

## Proof

- Fixture: `go test ./rules/ -run TestSemgrepExitJudged` in `src-go/qa`, 6 expected findings,
  clean forms silent; passed.
- Real tree, red: `go vet -vettool=<driver> -project_semgrep_exit_judged ./...` gave 5 findings
  in `src-go/qa` (`changed/checks.go:679`, `ghscopes/scan.go:169`, `patterns/semgrep.go:121`,
  `readywait/scan.go:208`, `sttrules/scan.go:77`) and 0 in `src-go`. The red is preserved in
  the rule's own commit on `fix-706-semgrep-errors`.
- The self-test (`semgrepreport`, the owner, not judged) printed the report's errors when it
  decoded, but a report with errors and no `paths` failed `Decode` and was reported by stderr
  only. That is the same hazard, so it was fixed too
  (`TestSelfTestWithoutAReportNamesTheErrorsSemgrepGave`).
- Green: `semgrepreport.ExitError` (0 and 1 pass) and `NonzeroExitError` (only 0 passes, for
  `patterns`, whose spec B6 refuses exit 1) name the status (or a kill by a signal, the runner's
  -1, which the old `>= 2` tests passed on to the report reader), each `errors` entry with its
  level, the report as written when it is not JSON (cut at 4 KiB), and stderr. Every run uses
  one of them. Each gate has a test whose fake semgrep exits 2 with empty stderr and a report
  holding one error, which the message must name. `ghscopes` (the original) and `patterns` were
  seen red on the missing error line before their fix. The rule reports 0 findings over both
  modules after the fix.

## Scope decision

Class sentence unchanged. Instances found: 5 judged by the rule, plus 1 in the owner, all 6
fixed. Nothing was suppressed, baselined or narrowed, and no instance is left.

## Faults met while dogfooding

- The hooks-daemon's block messages tell an agent to run `.claude/hooks-daemon/bin/hooks-daemon`
  by a relative path. That path does not exist in a linked agent worktree, only in the main
  checkout. The daemon is not this repository's code, so the fault goes to the coordinator to
  report upstream.
