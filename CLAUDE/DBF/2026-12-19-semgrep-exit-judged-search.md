# Independent search: semgrep JSON-mode exit judged outside the shared judge (issue #706)

Codebase searched: the fix706 worktree, read-only. Branch `fix-706-semgrep-errors` at `114a21e49`.

## The class and the hazard (as dispatched)

- Class: a program that runs semgrep in JSON mode (`--json` or `--json-output`) and judges the
  run's exit status itself, rather than through one shared judge that names the report's errors.
- Hazard: an abnormal exit (2 or more, or killed by a signal) is reported with a bare status and
  stderr only (empty under `--quiet`), while the cause sits in the JSON report's errors and is
  lost; or a killed run is taken as a pass.
- Shared judge: `src-go/qa/internal/semgrepreport/exit.go`, `ExitError` (0 and 1 pass) and
  `NonzeroExitError` (only 0 passes). Read to know what "through the judge" means.

## Independence disclosure

The dispatch prompt did not contain the rule or its pattern. One lapse: my first Go text search
filtered out `rules/semgrepexit` but not `rules/testdata/semgrepexit`, so about ten grep result
lines from the rule's fixture files (`badexit/bad.go`, `goodexit/good.go`,
`internal/semgrepreport/report.go` under that testdata tree) appeared in my output. I did not open
those files, the rule or its test, and no finding below comes from them; all later searches
excluded every `testdata` tree.

## Forms expected, written before searching

- Go: an argv holding `"semgrep"` with `--json`/`--json-output`, run by `proc.Run`/`Runner.Run`,
  or `exec.Command`; the status read by `res.Code ==`/`!=`/`>=`, a `switch`, `slices.Contains`
  over allowed codes, a map from code to verdict, a closure, a helper that returns or stores the
  code, a code rewritten before it is judged; tests that run real semgrep.
- Bash: `semgrep --json ...; rc=$?`, `|| rc=$?`, `case $rc`, `if ! semgrep`, `set -e` reliance.
- Python: `subprocess.run([... "semgrep" ...])` with `.returncode` or `check=`.
- Workflows: a `run:` step invoking semgrep.
- Plan-folder scripts and golden-capture stubs.

## Technique 1: text search

Searches run (all excluding `.git`, `untracked/`, `.semgrep/` fixtures, `CLAUDE/DBF/`, and the
named keep-out paths):

1. every file naming semgrep, then restricted to code files;
2. Go, Python, bash, YAML: `"semgrep"`, `semgrep +(-|scan|--|$)`, `semgrep_bin|semgrepBin|SEMGREP`;
3. `-w semgrep` over `scripts files .github .claude/hooks helpers tests CLAUDE/Plan playbooks run.bash`;
4. Go: `"--json"`, `--json-output`, `semgrepreport.(TimeoutFlag|...)`, `toolSemgrep`;
5. Go: `ExitError(` and every `semgrepreport.` use outside tests;
6. Go files naming semgrep that use `proc.OS{}`, `exec.Command`, `os/exec`, `execx.`;
7. `(res|run|r|result).Code` in every semgrep gate package;
8. bash/Python/YAML: semgrep at a command position; files holding `--json`/`json-output` and semgrep.

Result: semgrep runs in JSON mode at exactly seven places in the tree, all Go. No bash, Python
or workflow code runs semgrep: every `scripts/qa-*.bash` names semgrep only in comments and
`exec`s a Go binary; `.github/workflows/qa.yml:303`, `.claude/ccy/Dockerfile:117,272` and
`playbooks/imports/play-python.yml:154` install or version-check it; `run.bash` names it only in
comments. Each rule gate command (`qa/cmd/qa-*`) delegates to `ghscopes` or `sttrules` (or
`readywait`, `patterns`), so it has no run site of its own.

| #   | Site                                               | Form                                                                     | Shared judge?                                  | In class?                                                                                                                                                                                                                              |
| --- | -------------------------------------------------- | ------------------------------------------------------------------------ | ---------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| T1  | `src-go/qa/ghscopes/scan.go:162-169`               | `ExitError(res.Code, res.Stdout, res.Stderr)`                            | yes                                            | out: judged by the shared judge; the `exit %d` at 173/175 is reached only for 0/1                                                                                                                                                      |
| T2  | `src-go/qa/sttrules/scan.go:69-82`                 | `ExitError`                                                              | yes                                            | out: same; the `exit %d` at 81 is only for 0/1 with an empty report                                                                                                                                                                    |
| T3  | `src-go/qa/readywait/scan.go:200-213`              | `ExitError`                                                              | yes                                            | out: same; 212 as above                                                                                                                                                                                                                |
| T4  | `src-go/qa/patterns/semgrep.go:117-127`            | `NonzeroExitError(run.Code, data, run.Stderr)`                           | yes                                            | out: judged by the shared judge                                                                                                                                                                                                        |
| T5  | `src-go/qa/changed/checks.go:664-685`              | `ExitError(res.Code, raw, res.Stdout)` (streams merged)                  | yes, plus a `res.TimedOut` branch (675)        | out for the judge call; see D1 and D2                                                                                                                                                                                                  |
| T6  | `src-go/qa/internal/semgrepreport/selftest.go:169` | direct compare `res.Code != 0` after the report decoded with no errors   | no (inside the judge's own package, beside it) | in by form, hazard weak: reached only when the report decoded and gave no errors, so no error is lost, but a nonzero status there is reported as bare status plus stderr (empty under `--quiet`)                                       |
| T7  | `src-go/qa/changed/rulegate_test.go:322-326`       | test, direct compare `res.Code >= 2 \|\| res.TimedOut \|\| res.Leftover` | no                                             | **in**: an exit of 2+ is reported as status plus stderr only (`--quiet` set), losing the report's errors; a signal kill (Code -1, not TimedOut) passes the check and fails later only as "no paths in its report", with the cause lost |

Also matched by text and judged out of class: the `semgrep --version` probes
(`ghscopes/scan.go:25`, `patterns/semgrep.go:25`, `readywait/scan.go:26`, `sttrules/rules.go:60`)
are not JSON mode. Test fakes that produce semgrep results without judging them
(`changed/checks_test.go:40-60`, `changed/golden_test.go:317-457`, `readywait/run_test.go:34`,
`sttrules/helpers_test.go:68`, `semgrepreport/selftestfake`) and the shell stub in
`CLAUDE/Plan/00192-bash-line-in-the-sand-go-for-tooling/qa-changed-golden/capture.py:292-303`
emit a status, they do not judge one. `res.Code != 0` in `qa/cmd/*/main_test.go` and
`readywait/run_test.go:123`, `sttrules/helpers_test.go:192` judge `git`, not semgrep.

## Technique 2: reading by data flow

Each run's `proc.Result` was followed from the runner through every wrapper it passes, into
every place its `Code`, `TimedOut` or `Leftover` is compared, rewritten, stored or returned.

- R1 (all four gate wrappers): `runTool` in `ghscopes/run.go:564`, `readywait/run.go:214`,
  `sttrules/run.go:417`, `patterns/run.go:187` turns `TimedOut` and `Leftover` into errors before
  the status reaches the judge, so a deadline kill never reaches `ExitError` as a pass. A signal
  kill that is not a deadline arrives as Code -1 and the judge names it. Out of class.
- R2 (self-test closures): `SelfTest.Prove(run)` is handed a closure at `ghscopes/scan.go:55`,
  `readywait/scan.go:65`, `sttrules/rules.go:240`, `patterns/semgrep.go:54`, each over `runTool`;
  the result reaches `selftest.go:149 judge`: Decode fails -> `ExitError` (153), else report
  errors -> `FixtureError`, else `res.Code != 0` (169, T6). Closure form, judged as T6.
- D1 (cross-function, status rewritten before the judge): `src-go/qa/changed/run.go:607-610`,
  `runCmd` sets `res.Code = 1` when `res.Leftover && res.Code == 0` and appends a "left a process
  running ... (killed)" line to `Stdout`. For the semgrep check that status then reaches
  `ExitError(1, ...)` at `checks.go:680`, which reads 1 as "findings" and returns nil; the run
  goes on to `semgrepFindings` (695-730), which ignores the status and the appended line, and a
  clean report returns code 0. A run whose leftover process was killed is taken as a pass. It
  goes through the shared judge, so it is outside the class as drawn, but it carries the class's
  second hazard by a route the shared judge cannot see (a fabricated status in semgrep's
  vocabulary). Confident it carries the hazard.
- D2 (stored and returned): `checks.go:675-676` returns `res.Code` (-1) for a `TimedOut` run
  without the judge, and `checks.go:684` stores the raw status after the judge failed. Followed
  into `run.go:328-349 timed`: the deadline case is decided by the context (`timedOut`, named "timed
  out after ...", 367) and any other nonzero code is `failed`. Out of class: the timeout is the
  runner's own deadline, named by the caller, and nothing takes it as a pass.
- T7 re-read: confirmed `proc.OS{}` real run, `--quiet` in argv, the `>= 2` compare, and that
  Code -1 without `TimedOut` falls through to `json.Unmarshal`.
- Stored or returned elsewhere: no semgrep `Code` is returned to a caller or kept in a map or
  slice in the gate packages; `ExitCode` values in `ghscopes` are the gate's own verdicts.

## What each technique found that the other could not have checked

- Text search alone established the negative space: that bash, Python, workflows and plan
  scripts hold no semgrep run at all (each wrapper only `exec`s Go), that every rule gate
  command routes through one of four packages, and that the `--version` probes are the only
  other semgrep calls. Reading follows values from known run sites and cannot show that no
  other run site exists.
- Reading alone found D1: the status is rewritten in `runCmd`, a function that never names
  semgrep, before it reaches a call that does go through the shared judge, so no text search
  for semgrep, JSON flags or exit compares points at it. Reading also showed that T1-T5's
  `exit %d` messages are reached only for 0/1 (not judging), and that T6 is reachable only with an
  error-free report, which grading the hazard needed.

Saturation: the data-flow reading added D1 and D2, neither an in-class instance (both go
through the judge or are the runner's deadline); it added no in-class instance the text search
had missed. A third pass (the `.Code` sweep, search 7) found nothing new.

## Counts

- Technique 1: 7 JSON-mode run sites (T1-T7); 2 judge exit status outside the shared judge
  (T6 weak hazard, T7 full hazard); 5 go through it.
- Technique 2: 4 more paths read (R1, R2, D1, D2); 0 new in-class instances; 1 adjacent hazard
  (D1, killed leftover taken as a pass via a rewritten status, through the shared judge).
- In-class instances not using the shared judge: 2 —
  `src-go/qa/changed/rulegate_test.go:324` (test, direct compare, confident) and
  `src-go/qa/internal/semgrepreport/selftest.go:169` (direct compare, in the judge's package,
  hazard weak: unsure it carries the hazard).
